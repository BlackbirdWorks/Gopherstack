package azuretable_test

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/data/aztables"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/azureauth"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/azuretable"
)

func noRetryOptions() *aztables.ClientOptions {
	return &aztables.ClientOptions{Retry: policy.RetryOptions{MaxRetries: -1}}
}

func newAuthServer(t *testing.T, verify bool) (*httptest.Server, *azuretable.Handler) {
	t.Helper()

	h := azuretable.NewHandler(azuretable.NewInMemoryBackend())
	h.VerifySignatures = verify

	e := echo.New()
	e.Any("/*", h.Handler())

	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)

	return srv, h
}

func sharedKeyService(t *testing.T, srv *httptest.Server, key string) *aztables.ServiceClient {
	t.Helper()

	cred, err := aztables.NewSharedKeyCredential(testAccount, key)
	require.NoError(t, err)

	svc, err := aztables.NewServiceClientWithSharedKey(srv.URL+"/"+testAccount, cred, noRetryOptions())
	require.NoError(t, err)

	return svc
}

func seedTable(t *testing.T, svc *aztables.ServiceClient, table string) *aztables.Client {
	t.Helper()

	_, err := svc.CreateTable(t.Context(), table, nil)
	require.NoError(t, err)

	c := svc.NewClient(table)

	for _, rk := range []string{"a", "b", "c"} {
		body, mErr := json.Marshal(map[string]any{"PartitionKey": "p1", "RowKey": rk, "Val": rk}, jsonx.V1())
		require.NoError(t, mErr)

		_, err = c.AddEntity(t.Context(), body, nil)
		require.NoError(t, err)
	}

	return c
}

func TestSelectIsLiteral(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		selectEx string
		want     []string
		absent   []string
	}{
		{
			name:     "custom_only",
			selectEx: "Val",
			want:     []string{"Val"},
			absent:   []string{"PartitionKey", "RowKey", "Timestamp"},
		},
		{
			name:     "with_keys",
			selectEx: "PartitionKey,Val",
			want:     []string{"PartitionKey", "Val"},
			absent:   []string{"RowKey", "Timestamp"},
		},
		{name: "none", want: []string{"PartitionKey", "RowKey", "Timestamp", "Val"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, _ := newAuthServer(t, false)
			svc := sharedKeyService(t, srv, azureauth.DefaultAccountKey)
			c := seedTable(t, svc, "seltab")

			opts := &aztables.ListEntitiesOptions{}
			if tt.selectEx != "" {
				opts.Select = new(tt.selectEx)
			}

			pg, err := c.NewListEntitiesPager(opts).NextPage(t.Context())
			require.NoError(t, err)
			require.Len(t, pg.Entities, 3)

			var got map[string]any
			require.NoError(t, json.Unmarshal(pg.Entities[0], &got, jsonx.V1()))

			for _, k := range tt.want {
				assert.Contains(t, got, k)
			}

			for _, k := range tt.absent {
				assert.NotContains(t, got, k)
			}
		})
	}
}

func TestListTablesFilter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		filter string
		want   []string
		bad    bool
	}{
		{name: "eq", filter: "TableName eq 'beta'", want: []string{"beta"}},
		{name: "ge", filter: "TableName ge 'beta'", want: []string{"beta", "gamma"}},
		{name: "and", filter: "TableName ge 'alpha' and TableName lt 'gamma'", want: []string{"alpha", "beta"}},
		{name: "no_match", filter: "TableName eq 'zeta'", want: nil},
		{name: "other_property", filter: "Other eq 'x'", want: nil},
		{name: "invalid", filter: "TableName eq", bad: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, _ := newAuthServer(t, false)
			svc := sharedKeyService(t, srv, azureauth.DefaultAccountKey)

			for _, n := range []string{"alpha", "beta", "gamma"} {
				_, err := svc.CreateTable(t.Context(), n, nil)
				require.NoError(t, err)
			}

			pg, err := svc.NewListTablesPager(&aztables.ListTablesOptions{Filter: new(tt.filter)}).NextPage(t.Context())
			if tt.bad {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)

			var got []string
			for _, tp := range pg.Tables {
				got = append(got, *tp.Name)
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSDKServicePropertiesAndStats(t *testing.T) {
	t.Parallel()

	srv, h := newAuthServer(t, false)
	svc := sharedKeyService(t, srv, azureauth.DefaultAccountKey)

	before, err := svc.GetProperties(t.Context(), nil)
	require.NoError(t, err)
	require.NotNil(t, before.HourMetrics)

	_, err = svc.SetProperties(t.Context(), aztables.ServiceProperties{
		Logging: &aztables.Logging{
			Version: new("1.0"), Read: new(true), Write: new(false), Delete: new(true),
			RetentionPolicy: &aztables.RetentionPolicy{Enabled: new(true), Days: new(int32(5))},
		},
		Cors: []*aztables.CorsRule{{
			AllowedOrigins: new("*"), AllowedMethods: new("GET"), AllowedHeaders: new("*"),
			ExposedHeaders: new("*"), MaxAgeInSeconds: new(int32(30)),
		}},
	}, nil)
	require.NoError(t, err)

	after, err := svc.GetProperties(t.Context(), nil)
	require.NoError(t, err)
	assert.True(t, *after.Logging.Read)
	assert.Equal(t, int32(5), *after.Logging.RetentionPolicy.Days)
	require.Len(t, after.Cors, 1)
	assert.True(t, *after.HourMetrics.Enabled)

	stats, err := svc.GetStatistics(t.Context(), nil)
	require.NoError(t, err)
	assert.Equal(t, aztables.GeoReplicationStatusLive, *stats.GeoReplication.Status)

	restored := azuretable.NewInMemoryBackend()
	require.NoError(t, restored.Restore(context.Background(), h.Snapshot(context.Background())))
	assert.Len(t, restored.GetServiceProperties().Cors.Rules, 1)
}

func TestSharedKeyEnforcement(t *testing.T) {
	t.Parallel()

	wrong := base64.StdEncoding.EncodeToString(make([]byte, 64))

	tests := []struct {
		name    string
		key     string
		wantErr bool
	}{
		{name: "default_key", key: azureauth.DefaultAccountKey},
		{name: "wrong_key", key: wrong, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, _ := newAuthServer(t, true)
			svc := sharedKeyService(t, srv, tt.key)

			_, err := svc.CreateTable(t.Context(), "enforced", nil)
			assert.Equal(t, tt.wantErr, err != nil, "create: %v", err)

			if !tt.wantErr {
				_, err = svc.NewListTablesPager(nil).NextPage(t.Context())
				require.NoError(t, err)
			}
		})
	}
}

func TestSharedKeyEnforcementRefusesAnonymous(t *testing.T) {
	t.Parallel()

	srv, _ := newAuthServer(t, true)

	resp, err := testclient.New(t).Get(srv.URL + "/" + testAccount + "/Tables")
	require.NoError(t, err)

	defer resp.Body.Close()

	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestSharedKeyDisabledAcceptsUnsigned(t *testing.T) {
	t.Parallel()

	srv, _ := newAuthServer(t, false)

	resp, err := testclient.New(t).Get(srv.URL + "/" + testAccount + "/Tables")
	require.NoError(t, err)

	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func tableSAS(t *testing.T, srv *httptest.Server, table string, vals aztables.SASSignatureValues) *aztables.Client {
	t.Helper()

	cred, err := aztables.NewSharedKeyCredential(testAccount, azureauth.DefaultAccountKey)
	require.NoError(t, err)

	vals.TableName = table
	vals.Protocol = aztables.SASProtocolHTTPSandHTTP

	qp, err := vals.Sign(cred)
	require.NoError(t, err)

	// aztables signs the entity range but never adds it to the query, so the test sends it itself.
	var qpSb277 strings.Builder
	for name, v := range map[string]string{
		"spk": vals.StartPartitionKey, "srk": vals.StartRowKey, "epk": vals.EndPartitionKey, "erk": vals.EndRowKey,
	} {
		if v != "" {
			qpSb277.WriteString("&" + name + "=" + v)
		}
	}
	qp += qpSb277.String()

	c, err := aztables.NewClientWithNoCredential(srv.URL+"/"+testAccount+"/"+table+"?"+qp, noRetryOptions())
	require.NoError(t, err)

	return c
}

func TestServiceSAS(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()

	tests := []struct {
		policy    *aztables.SignedIdentifier
		vals      aztables.SASSignatureValues
		name      string
		readRange int
		wantRead  bool
		wantAdd   bool
		wantDel   bool
	}{
		{
			name:      "read",
			vals:      aztables.SASSignatureValues{Permissions: "r", ExpiryTime: now.Add(time.Hour)},
			wantRead:  true,
			readRange: 3,
		},
		{
			name:    "add",
			vals:    aztables.SASSignatureValues{Permissions: "a", ExpiryTime: now.Add(time.Hour)},
			wantAdd: true,
		},
		{
			name:    "delete",
			vals:    aztables.SASSignatureValues{Permissions: "d", ExpiryTime: now.Add(time.Hour)},
			wantDel: true,
		},
		{name: "expired", vals: aztables.SASSignatureValues{Permissions: "raud", ExpiryTime: now.Add(-time.Hour)}},
		{name: "pk_range", wantRead: true, readRange: 3, vals: aztables.SASSignatureValues{
			Permissions: "r", ExpiryTime: now.Add(time.Hour), StartPartitionKey: "p1", EndPartitionKey: "p1",
		}},
		{name: "rk_range", wantRead: true, readRange: 2, vals: aztables.SASSignatureValues{
			Permissions: "r", ExpiryTime: now.Add(time.Hour),
			StartPartitionKey: "p1", StartRowKey: "b", EndPartitionKey: "p1", EndRowKey: "c",
		}},
		{
			name: "policy_read", vals: aztables.SASSignatureValues{Identifier: "pol"}, wantRead: true, readRange: 3,
			policy: &aztables.SignedIdentifier{ID: new("pol"), AccessPolicy: &aztables.AccessPolicy{
				Permission: new("r"), Expiry: new(now.Add(time.Hour)),
			}},
		},
		{
			name: "policy_expired", vals: aztables.SASSignatureValues{Identifier: "pol"},
			policy: &aztables.SignedIdentifier{ID: new("pol"), AccessPolicy: &aztables.AccessPolicy{
				Permission: new("raud"), Expiry: new(now.Add(-time.Hour)),
			}},
		},
		{name: "policy_unknown", vals: aztables.SASSignatureValues{Identifier: "ghost"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, _ := newAuthServer(t, true)
			svc := sharedKeyService(t, srv, azureauth.DefaultAccountKey)
			owner := seedTable(t, svc, "sastab")

			if tt.policy != nil {
				_, err := owner.SetAccessPolicy(t.Context(), &aztables.SetAccessPolicyOptions{
					TableACL: []*aztables.SignedIdentifier{tt.policy},
				})
				require.NoError(t, err)
			}

			c := tableSAS(t, srv, "sastab", tt.vals)

			pg, readErr := c.NewListEntitiesPager(nil).NextPage(t.Context())
			assert.Equal(t, tt.wantRead, readErr == nil, "read: %v", readErr)

			if tt.wantRead && readErr == nil {
				assert.Len(t, pg.Entities, tt.readRange)
			}

			body, err := json.Marshal(map[string]any{"PartitionKey": "p9", "RowKey": "z"}, jsonx.V1())
			require.NoError(t, err)

			_, addErr := c.AddEntity(t.Context(), body, nil)
			assert.Equal(t, tt.wantAdd, addErr == nil, "add: %v", addErr)

			_, delErr := c.DeleteEntity(t.Context(), "p1", "a", nil)
			assert.Equal(t, tt.wantDel, delErr == nil, "delete: %v", delErr)
		})
	}
}

func TestServiceSASWrongTable(t *testing.T) {
	t.Parallel()

	srv, _ := newAuthServer(t, true)
	svc := sharedKeyService(t, srv, azureauth.DefaultAccountKey)
	seedTable(t, svc, "tableone")
	seedTable(t, svc, "tabletwo")

	cred, err := aztables.NewSharedKeyCredential(testAccount, azureauth.DefaultAccountKey)
	require.NoError(t, err)

	qp, err := aztables.SASSignatureValues{
		Permissions: "r", ExpiryTime: time.Now().UTC().Add(time.Hour), TableName: "tableone",
		Protocol: aztables.SASProtocolHTTPSandHTTP,
	}.Sign(cred)
	require.NoError(t, err)

	other, err := aztables.NewClientWithNoCredential(srv.URL+"/"+testAccount+"/tabletwo?"+qp, noRetryOptions())
	require.NoError(t, err)

	_, err = other.NewListEntitiesPager(nil).NextPage(t.Context())
	require.Error(t, err)
}

func TestAccountSAS(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		resources aztables.AccountSASResourceTypes
		perms     aztables.AccountSASPermissions
		wantList  bool
		wantRead  bool
	}{
		{
			name: "list_service", resources: aztables.AccountSASResourceTypes{Service: true, Container: true},
			perms: aztables.AccountSASPermissions{List: true, Read: true}, wantList: true,
		},
		{
			name: "read_object", resources: aztables.AccountSASResourceTypes{Object: true},
			perms: aztables.AccountSASPermissions{Read: true}, wantRead: true,
		},
		{
			name:      "wrong_perm",
			resources: aztables.AccountSASResourceTypes{Service: true, Container: true, Object: true},
			perms:     aztables.AccountSASPermissions{Delete: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, _ := newAuthServer(t, true)
			svc := sharedKeyService(t, srv, azureauth.DefaultAccountKey)
			seedTable(t, svc, "accttab")

			cred, err := aztables.NewSharedKeyCredential(testAccount, azureauth.DefaultAccountKey)
			require.NoError(t, err)

			qp, err := aztables.AccountSASSignatureValues{
				Protocol: aztables.SASProtocolHTTPSandHTTP, Services: "t", ResourceTypes: tt.resources.String(),
				Permissions: tt.perms.String(), ExpiryTime: time.Now().UTC().Add(time.Hour),
			}.Sign(cred)
			require.NoError(t, err)

			anon, err := aztables.NewServiceClientWithNoCredential(
				srv.URL+"/"+testAccount+"?"+qp.Encode(),
				noRetryOptions(),
			)
			require.NoError(t, err)

			_, listErr := anon.NewListTablesPager(nil).NextPage(t.Context())
			assert.Equal(t, tt.wantList, listErr == nil, "list: %v", listErr)

			tc, err := aztables.NewClientWithNoCredential(
				srv.URL+"/"+testAccount+"/accttab?"+qp.Encode(),
				noRetryOptions(),
			)
			require.NoError(t, err)

			_, readErr := tc.NewListEntitiesPager(nil).NextPage(t.Context())
			assert.Equal(t, tt.wantRead, readErr == nil, "read: %v", readErr)
		})
	}
}

func TestServiceSASBatch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		perms   string
		action  aztables.TransactionType
		wantErr bool
	}{
		{name: "add_allowed", perms: "a", action: aztables.TransactionTypeAdd},
		{name: "add_denied", perms: "r", action: aztables.TransactionTypeAdd, wantErr: true},
		{name: "upsert_needs_both", perms: "a", action: aztables.TransactionTypeInsertReplace, wantErr: true},
		{name: "upsert_allowed", perms: "au", action: aztables.TransactionTypeInsertReplace},
		{name: "delete_denied", perms: "au", action: aztables.TransactionTypeDelete, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, _ := newAuthServer(t, true)
			svc := sharedKeyService(t, srv, azureauth.DefaultAccountKey)
			seedTable(t, svc, "batchsas")

			c := tableSAS(t, srv, "batchsas", aztables.SASSignatureValues{
				Permissions: tt.perms, ExpiryTime: time.Now().UTC().Add(time.Hour),
			})

			_, err := c.SubmitTransaction(t.Context(), []aztables.TransactionAction{
				{ActionType: tt.action, Entity: sdkEntity(t, "p1", "fresh", map[string]any{"V": "1"})},
			}, nil)
			assert.Equal(t, tt.wantErr, err != nil, "batch: %v", err)
		})
	}
}
