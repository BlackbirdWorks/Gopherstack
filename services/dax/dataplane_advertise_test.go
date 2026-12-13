package dax_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"testing"

	daxv2 "github.com/aws/aws-dax-go-v2/dax"
	"github.com/aws/aws-sdk-go-v2/aws"
	v2dynamodb "github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	daxgo "github.com/aws/aws-dax-go/dax"
	v1creds "github.com/aws/aws-sdk-go/aws/credentials"     //nolint:staticcheck // SA1019: aws-dax-go is v1-only.
	v1dynamodb "github.com/aws/aws-sdk-go/service/dynamodb" //nolint:staticcheck // SA1019: aws-dax-go is v1-only.

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/services/dax"
	ddb "github.com/blackbirdworks/gopherstack/services/dynamodb"
)

var errBlockedDial = errors.New("dial blocked: only the published port is reachable")

// startForwarder listens on a random port and relays each connection to target.
func startForwarder(t *testing.T, target string) *net.TCPAddr {
	t.Helper()

	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}

			go func() {
				defer c.Close()

				up, derr := (&net.Dialer{}).DialContext(context.Background(), "tcp", target)
				if derr != nil {
					return
				}
				defer up.Close()

				go func() { _, _ = io.Copy(up, c) }()
				_, _ = io.Copy(c, up)
			}()
		}
	}()

	return ln.Addr().(*net.TCPAddr)
}

// TestDataPlaneAdvertisedEndpoint models a container whose data-plane port is
// published on a different host port: only the forwarder is dialable, so the
// client works only if the server advertises the forwarder's port.
func TestDataPlaneAdvertisedEndpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		host      string
		wantError string
		useFwd    bool

		dialsListener bool
	}{
		{name: "default advertises unreachable listener", dialsListener: true},
		{name: "ip override", host: "127.0.0.1", useFwd: true},
		{name: "hostname override", host: "localhost", useFwd: true},
		{name: "port only override", useFwd: true},
		{name: "unresolvable host", host: "nonexistent.invalid", useFwd: true, wantError: "cannot resolve"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handler := dax.NewHandler(dax.NewInMemoryBackend("000000000000", "us-east-1"))
			dp := handler.EnableDataPlane(context.Background(), "127.0.0.1:0")
			require.NoError(t, handler.StartWorker(context.Background()))
			t.Cleanup(func() { handler.Shutdown(context.Background()) })
			createIntegrationTable(t, handler.DataPlaneBackend())

			fwdPort := startForwarder(t, dp.Addr().String()).Port
			if tt.useFwd {
				handler.SetAdvertise(tt.host, fwdPort)
			}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			blocked := make(chan string, 1)

			cfg := daxgo.DefaultConfig()
			cfg.HostPorts = []string{"dax://127.0.0.1:" + strconv.Itoa(fwdPort)}
			cfg.Region = "us-east-1"
			cfg.Credentials = v1creds.NewStaticCredentials("AKID", "SECRET", "")
			cfg.WriteRetries = 0
			cfg.ReadRetries = 0
			cfg.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				if address != "127.0.0.1:"+strconv.Itoa(fwdPort) {
					select {
					case blocked <- address:
					default:
					}

					cancel()

					return nil, errBlockedDial
				}

				return (&net.Dialer{}).DialContext(ctx, network, address)
			}

			client, err := daxgo.New(cfg)
			if err == nil {
				t.Cleanup(func() { _ = client.Close() })

				_, err = client.PutItemWithContext(ctx, &v1dynamodb.PutItemInput{
					TableName: new(integrationTable),
					Item:      map[string]*v1dynamodb.AttributeValue{"pk": {S: new("adv")}},
				})
			}

			if tt.dialsListener {
				require.Error(t, err)

				select {
				case got := <-blocked:
					assert.Equal(t, dp.Addr().String(), got, "the client must dial the advertised data-plane listener")
				default:
					t.Fatal("the client never dialed the advertised data-plane listener")
				}

				return
			}

			if tt.wantError != "" {
				require.ErrorContains(t, err, tt.wantError)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestDataPlaneAdvertisedEndpointV2(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		host      string
		wantError string
		useFwd    bool

		dialsListener bool
	}{
		{name: "default advertises unreachable listener", dialsListener: true},
		{name: "port only override", useFwd: true},
		{name: "ip override", host: "127.0.0.1", useFwd: true},
		{name: "unresolvable host", host: "nonexistent.invalid", useFwd: true, wantError: "no routes found"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			endpoint, db := newSharedFixtureHandler(t)
			createV2Table(t, db.db)

			fwdPort := startForwarder(t, endpoint).Port
			if tt.useFwd {
				db.handler.SetAdvertise(tt.host, fwdPort)
			}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			blocked := make(chan string, 1)

			client := newDaxV2Client(t, "dax://127.0.0.1:"+strconv.Itoa(fwdPort), func(c *daxv2.Config) {
				c.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
					if address != "127.0.0.1:"+strconv.Itoa(fwdPort) {
						select {
						case blocked <- address:
						default:
						}

						cancel()

						return nil, errBlockedDial
					}

					return (&net.Dialer{}).DialContext(ctx, network, address)
				}
			})

			_, err := client.GetItem(ctx, &v2dynamodb.GetItemInput{
				TableName: aws.String(v2Table), Key: v2Key("a", "b"),
			})
			if tt.dialsListener {
				require.Error(t, err)

				select {
				case got := <-blocked:
					assert.Equal(t, endpoint, got, "the client must dial the advertised data-plane listener")
				default:
					t.Fatal("the client never dialed the advertised data-plane listener")
				}

				return
			}

			if tt.wantError != "" {
				require.ErrorContains(t, err, tt.wantError)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestClusterEndpointsReflectAdvertise(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		host     string
		wantAddr string
		wantURL  string
		port     int
		wantPort float64
	}{
		{name: "unset keeps synthetic", wantPort: 8111},
		{
			name: "host and port", host: "10.1.2.3", port: 18111,
			wantAddr: "10.1.2.3", wantPort: 18111, wantURL: "dax://10.1.2.3:18111",
		},
		{name: "port only", port: 18111, wantPort: 18111},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler()
			h.SetAdvertise(tt.host, tt.port)

			rec := daxRequest(t, h, "CreateCluster", validClusterBody("adv"))
			require.Equal(t, http.StatusOK, rec.Code)

			var resp struct {
				Cluster struct {
					ClusterDiscoveryEndpoint map[string]any
					Nodes                    []struct{ Endpoint map[string]any }
				}
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp, jsonx.V1()))

			eps := make([]map[string]any, 0, 1+len(resp.Cluster.Nodes))
			eps = append(eps, resp.Cluster.ClusterDiscoveryEndpoint)
			for _, n := range resp.Cluster.Nodes {
				eps = append(eps, n.Endpoint)
			}

			require.Len(t, eps, 2)

			for _, ep := range eps {
				assert.InDelta(t, tt.wantPort, ep["Port"], 0)

				if tt.wantAddr != "" {
					assert.Equal(t, tt.wantAddr, ep["Address"])
					assert.Equal(t, tt.wantURL, ep["URL"])
				} else {
					assert.NotEqual(t, "10.1.2.3", ep["Address"])
				}
			}
		})
	}
}

func TestClusterEndpointsAdvertiseHomeRegionOnly(t *testing.T) {
	t.Parallel()

	const advertisedHost = "10.1.2.3"

	tests := []struct {
		name          string
		region        string
		wantAdvertise bool
	}{
		{name: "home region rewritten", region: mrHome, wantAdvertise: true},
		{name: "peer region not rewritten", region: "eu-west-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newRegionHandler(t)
			h.SetAdvertise(advertisedHost, 18111)

			body, err := json.Marshal(validClusterBody("adv"), jsonx.V1())
			require.NoError(t, err)

			out := regionCall(t, h, tt.region, "AmazonDAXV3.CreateCluster", string(body))

			cluster, ok := out["Cluster"].(map[string]any)
			require.True(t, ok)

			disc, ok := cluster["ClusterDiscoveryEndpoint"].(map[string]any)
			require.True(t, ok)

			if tt.wantAdvertise {
				assert.Equal(t, advertisedHost, disc["Address"])
				assert.InDelta(t, 18111, disc["Port"], 0)

				return
			}

			assert.NotEqual(t, advertisedHost, disc["Address"])
			assert.InDelta(t, 8111, disc["Port"], 0)
		})
	}
}

type sharedHandlerFixture struct {
	handler *dax.Handler
	db      *ddb.InMemoryDB
}

// newSharedFixtureHandler is newSharedFixture that also returns the handler and the bare listener address.
func newSharedFixtureHandler(t *testing.T) (string, sharedHandlerFixture) {
	t.Helper()

	handler := dax.NewHandler(dax.NewInMemoryBackend("000000000000", "us-east-1"))
	dp := handler.EnableDataPlane(context.Background(), "127.0.0.1:0")
	db := ddb.NewInMemoryDB()
	handler.SetDynamoDBBackend(db)
	require.NoError(t, handler.StartWorker(context.Background()))
	t.Cleanup(func() { handler.Shutdown(context.Background()) })

	return dp.Addr().String(), sharedHandlerFixture{handler: handler, db: db}
}
