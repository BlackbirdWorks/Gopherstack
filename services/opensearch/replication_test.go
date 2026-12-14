package opensearch_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	opensearchsdk "github.com/aws/aws-sdk-go-v2/service/opensearch"
	"github.com/aws/aws-sdk-go-v2/service/opensearch/types"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/awsmeta"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
	"github.com/blackbirdworks/gopherstack/services/opensearch"
)

const (
	replEast = "arn:aws:es:us-east-1:123456789012:domain/east"
	replWest = "arn:aws:es:us-west-2:123456789012:domain/west"
)

type replFixture struct {
	west    *opensearch.InMemoryBackend
	east    *opensearch.InMemoryBackend
	client  *opensearchsdk.Client
	clients map[string]*opensearchsdk.Client
}

func newRegionClients(t *testing.T, h *opensearch.Handler) map[string]*opensearchsdk.Client {
	t.Helper()

	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if _, rest, ok := strings.Cut(c.Request().Header.Get("Authorization"), "Credential="); ok {
				if parts := strings.Split(rest, "/"); len(parts) > 2 {
					ctx := awsmeta.Set(
						c.Request().Context(),
						&awsmeta.Metadata{Region: parts[2], Account: "123456789012"},
					)
					c.SetRequest(c.Request().WithContext(ctx))
				}
			}

			return next(c)
		}
	})

	registry := service.NewRegistry()
	require.NoError(t, registry.Register(h))
	e.Use(service.NewServiceRouter(registry).RouteHandler())

	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)

	out := map[string]*opensearchsdk.Client{}

	for _, region := range []string{"us-east-1", "us-west-2"} {
		cfg, err := awscfg.LoadDefaultConfig(t.Context(), awscfg.WithRegion(region),
			awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")))
		require.NoError(t, err)

		out[region] = opensearchsdk.NewFromConfig(cfg, func(o *opensearchsdk.Options) {
			o.BaseEndpoint = aws.String(srv.URL)
		})
	}

	return out
}

func (f *replFixture) in(domain string) *opensearchsdk.Client {
	if domain == "west" {
		return f.clients["us-west-2"]
	}

	return f.clients["us-east-1"]
}

func newReplFixture(t *testing.T) *replFixture {
	t.Helper()

	east, h := newTestHandlerAndBackend()
	h.EnableRegions()

	west, ok := h.BackendFor("us-west-2").(*opensearch.InMemoryBackend)
	require.True(t, ok)

	_, err := east.CreateDomain(opensearch.CreateDomainInput{Name: "east"})
	require.NoError(t, err)
	_, err = west.CreateDomain(opensearch.CreateDomainInput{Name: "west"})
	require.NoError(t, err)

	clients := newRegionClients(t, h)

	return &replFixture{west: west, east: east, client: clients["us-east-1"], clients: clients}
}

func (f *replFixture) describe(t *testing.T, domain string) *opensearchsdk.DescribeDomainReplicationOutput {
	t.Helper()

	out, err := f.in(domain).DescribeDomainReplication(t.Context(), &opensearchsdk.DescribeDomainReplicationInput{
		DomainName: aws.String(domain),
	})
	require.NoError(t, err)

	return out
}

func TestReplication_Lifecycle(t *testing.T) {
	t.Parallel()

	f := newReplFixture(t)

	empty := f.describe(t, "east")
	assert.Empty(t, empty.Peers)
	assert.Empty(t, empty.Role)

	_, err := f.east.CreateIndex("east", "idx", nil, nil, nil, nil)
	require.NoError(t, err)
	_, _, _, err = f.east.IndexDocument("east", "idx", "1", map[string]any{"a": 1})
	require.NoError(t, err)

	dry, err := f.client.AddReplicationPeer(t.Context(), &opensearchsdk.AddReplicationPeerInput{
		DomainName: aws.String("east"), PeerDomainArn: aws.String(replWest), DryRun: aws.Bool(true),
	})
	require.NoError(t, err)
	assert.Equal(t, types.ReplicationStatusPendingSetup, dry.Status)
	assert.Empty(t, f.describe(t, "east").Peers)

	add, err := f.client.AddReplicationPeer(t.Context(), &opensearchsdk.AddReplicationPeerInput{
		DomainName: aws.String("east"), PeerDomainArn: aws.String(replWest),
	})
	require.NoError(t, err)
	assert.Equal(t, replEast, aws.ToString(add.DomainArn))

	d := f.describe(t, "east")
	assert.Equal(t, types.ReplicationRolePrimary, d.Role)
	require.Len(t, d.Peers, 1)
	assert.Equal(t, types.ReplicationStatusActive, d.Peers[0].Status)
	assert.Equal(t, types.ReplicationRoleSecondary, d.Peers[0].PeerRole)

	w := f.describe(t, "west")
	assert.Equal(t, types.ReplicationRoleSecondary, w.Role)

	copied, err := f.west.GetIndex("west", "idx")
	require.NoError(t, err)
	assert.Equal(t, 1, copied.DocumentCount)

	_, err = f.client.AddReplicationPeer(t.Context(), &opensearchsdk.AddReplicationPeerInput{
		DomainName: aws.String("east"), PeerDomainArn: aws.String(replWest),
	})
	require.ErrorAs(t, err, new(*types.ConflictException))

	sw, err := f.in("west").SwitchoverReplication(t.Context(), &opensearchsdk.SwitchoverReplicationInput{
		DomainName: aws.String("west"), PeerDomainArn: aws.String(replEast),
	})
	require.NoError(t, err)
	assert.Equal(t, types.ReplicationStatusSwitchingOver, sw.Status)
	assert.Equal(t, types.ReplicationRolePrimary, f.describe(t, "west").Role)
	assert.Equal(t, types.ReplicationRoleSecondary, f.describe(t, "east").Role)

	_, err = f.client.FailoverReplication(t.Context(), &opensearchsdk.FailoverReplicationInput{
		DomainName: aws.String("east"), PeerDomainArn: aws.String(replWest), AllowDataLoss: aws.Bool(false),
	})
	require.ErrorAs(t, err, new(*types.ValidationException))

	fo, err := f.client.FailoverReplication(t.Context(), &opensearchsdk.FailoverReplicationInput{
		DomainName: aws.String("east"), PeerDomainArn: aws.String(replWest), AllowDataLoss: aws.Bool(true),
	})
	require.NoError(t, err)
	assert.Equal(t, types.ReplicationStatusFailingOver, fo.Status)
	assert.Equal(t, types.ReplicationStatusEjected, f.describe(t, "west").Peers[0].Status)

	rm, err := f.client.RemoveReplicationPeer(t.Context(), &opensearchsdk.RemoveReplicationPeerInput{
		DomainName: aws.String("east"), PeerDomainArn: aws.String(replWest),
	})
	require.NoError(t, err)
	assert.Equal(t, types.ReplicationStatusPendingRemoval, rm.Status)
	assert.Empty(t, f.describe(t, "west").Peers)
	assert.Empty(t, f.describe(t, "east").Peers)
}

func TestReplication_Errors(t *testing.T) {
	t.Parallel()

	f := newReplFixture(t)

	tests := []struct {
		want any
		call func() error
		name string
	}{
		{name: "unknown domain", call: func() error {
			_, err := f.client.DescribeDomainReplication(t.Context(), &opensearchsdk.DescribeDomainReplicationInput{
				DomainName: aws.String("ghost"),
			})

			return err
		}, want: new(*types.ResourceNotFoundException)},
		{name: "same region peer", call: func() error {
			_, err := f.east.CreateDomain(opensearch.CreateDomainInput{Name: "east2"})
			require.NoError(t, err)
			_, err = f.client.AddReplicationPeer(t.Context(), &opensearchsdk.AddReplicationPeerInput{
				DomainName: aws.String(
					"east",
				), PeerDomainArn: aws.String("arn:aws:es:us-east-1:123456789012:domain/east2"),
			})

			return err
		}, want: new(*types.ValidationException)},
		{name: "other account peer", call: func() error {
			_, err := f.client.AddReplicationPeer(t.Context(), &opensearchsdk.AddReplicationPeerInput{
				DomainName: aws.String(
					"east",
				), PeerDomainArn: aws.String("arn:aws:es:us-west-2:999999999999:domain/west"),
			})

			return err
		}, want: new(*types.ValidationException)},
		{name: "missing peer domain", call: func() error {
			_, err := f.client.AddReplicationPeer(t.Context(), &opensearchsdk.AddReplicationPeerInput{
				DomainName: aws.String(
					"east",
				), PeerDomainArn: aws.String("arn:aws:es:us-west-2:123456789012:domain/none"),
			})

			return err
		}, want: new(*types.ResourceNotFoundException)},
		{name: "remove without peer", call: func() error {
			_, err := f.client.RemoveReplicationPeer(t.Context(), &opensearchsdk.RemoveReplicationPeerInput{
				DomainName: aws.String("east"), PeerDomainArn: aws.String(replWest),
			})

			return err
		}, want: new(*types.ResourceNotFoundException)},
		{name: "switchover without peer", call: func() error {
			_, err := f.in("west").SwitchoverReplication(t.Context(), &opensearchsdk.SwitchoverReplicationInput{
				DomainName: aws.String("west"), PeerDomainArn: aws.String(replEast),
			})

			return err
		}, want: new(*types.ValidationException)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.ErrorAs(t, tt.call(), tt.want)
		})
	}
}

func TestCompareDomainConfiguration(t *testing.T) {
	t.Parallel()

	f := newReplFixture(t)

	_, err := f.east.CreateIndex(
		"east",
		"i1",
		nil,
		nil,
		map[string]any{"both": map[string]any{}, "eonly": map[string]any{}},
		nil,
	)
	require.NoError(t, err)
	_, err = f.west.CreateIndex(
		"west",
		"i1",
		nil,
		nil,
		map[string]any{"both": map[string]any{}, "wonly": map[string]any{}},
		nil,
	)
	require.NoError(t, err)

	out, err := f.client.CompareDomainConfiguration(t.Context(), &opensearchsdk.CompareDomainConfigurationInput{
		SourceDomainArn: aws.String(replEast), TargetDomainArn: aws.String(replWest),
		Categories: []string{"aliases", "ism_policies", "security_roles"},
	})
	require.NoError(t, err)

	al := out.Categories["aliases"]
	assert.EqualValues(t, 1, al.InSync)
	assert.EqualValues(t, 1, al.SourceOnly)
	assert.EqualValues(t, 1, al.TargetOnly)
	assert.Equal(t, []string{"eonly"}, al.Items.SourceOnly)
	assert.Equal(t, types.DiffStatusCompared, al.Status)

	assert.Equal(t, types.DiffStatusCompared, out.Categories["ism_policies"].Status)
	assert.Equal(t, types.DiffStatusCompared, out.Categories["security_roles"].Status)

	_, err = f.client.CompareDomainConfiguration(t.Context(), &opensearchsdk.CompareDomainConfigurationInput{
		SourceDomainArn: aws.String(replEast), TargetDomainArn: aws.String(replWest), Categories: []string{"bogus"},
	})
	require.ErrorAs(t, err, new(*types.ValidationException))

	_, err = f.client.CompareDomainConfiguration(t.Context(), &opensearchsdk.CompareDomainConfigurationInput{
		SourceDomainArn: aws.String(
			replEast,
		), TargetDomainArn: aws.String("arn:aws:es:us-west-2:123456789012:domain/none"),
		Categories: []string{"aliases"},
	})
	require.ErrorAs(t, err, new(*types.ResourceNotFoundException))
}
