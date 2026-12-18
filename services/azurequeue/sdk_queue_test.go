package azurequeue_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azqueue"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azqueue/sas"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/azureauth"
	"github.com/blackbirdworks/gopherstack/services/azurequeue"
)

const sdkQueueBase = "/" + testAccount

func newSDKServer(t *testing.T, mutate func(*azurequeue.Handler)) (*httptest.Server, *azurequeue.Handler) {
	t.Helper()

	h := azurequeue.NewHandler(azurequeue.NewInMemoryBackend())
	if mutate != nil {
		mutate(h)
	}

	e := echo.New()
	e.Any("/*", h.Handler())

	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)

	return srv, h
}

func sdkServiceClient(t *testing.T, srv *httptest.Server, key string) *azqueue.ServiceClient {
	t.Helper()

	cred, err := azqueue.NewSharedKeyCredential(testAccount, key)
	require.NoError(t, err)

	c, err := azqueue.NewServiceClientWithSharedKeyCredential(srv.URL+sdkQueueBase, cred, nil)
	require.NoError(t, err)

	return c
}

func TestSDKListQueuesPaging(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		prefix     string
		wantPages  [][]string
		maxResults int32
	}{
		{name: "prefix_pages", prefix: "alpha", maxResults: 2, wantPages: [][]string{{"alpha1", "alpha2"}, {"alpha3"}}},
		{name: "single_page", prefix: "beta", maxResults: 5, wantPages: [][]string{{"beta1"}}},
		{name: "all_one_page", maxResults: 10, wantPages: [][]string{{"alpha1", "alpha2", "alpha3", "beta1"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, _ := newSDKServer(t, nil)
			svc := sdkServiceClient(t, srv, azureauth.DefaultAccountKey)

			for _, n := range []string{"alpha1", "alpha2", "alpha3", "beta1"} {
				_, err := svc.CreateQueue(t.Context(), n, nil)
				require.NoError(t, err)
			}

			pager := svc.NewListQueuesPager(&azqueue.ListQueuesOptions{
				Prefix: new(tt.prefix), MaxResults: new(tt.maxResults),
			})

			var got [][]string

			for pager.More() {
				pg, err := pager.NextPage(t.Context())
				require.NoError(t, err)

				var names []string
				for _, q := range pg.Queues {
					names = append(names, *q.Name)
				}

				got = append(got, names)
			}

			assert.Equal(t, tt.wantPages, got)
		})
	}
}

func TestSDKListQueuesInvalidMaxResults(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		path string
	}{
		{name: "zero", path: "?comp=list&maxresults=0"},
		{name: "too_large", path: "?comp=list&maxresults=5001"},
		{name: "not_a_number", path: "?comp=list&maxresults=x"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := doRequest(t, newTestHandler(t), http.MethodGet, sdkQueueBase+tt.path, nil)
			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.Equal(t, "OutOfRangeQueryParameterValue", rec.Header().Get("X-Ms-Error-Code"))
		})
	}
}

func TestSDKQueueAccessPolicy(t *testing.T) {
	t.Parallel()

	start := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	expiry := start.Add(time.Hour)

	tests := []struct {
		name    string
		ids     []*azqueue.SignedIdentifier
		wantErr bool
	}{
		{name: "one_policy", ids: []*azqueue.SignedIdentifier{{
			ID: new("p1"),
			AccessPolicy: &azqueue.AccessPolicy{
				Start: &start, Expiry: &expiry, Permission: new("raup"),
			},
		}}},
		{name: "empty_clears", ids: nil},
		{name: "too_many", wantErr: true, ids: []*azqueue.SignedIdentifier{
			{ID: new("a")}, {ID: new("b")}, {ID: new("c")}, {ID: new("d")}, {ID: new("e")}, {ID: new("f")},
		}},
		{name: "bad_permission", wantErr: true, ids: []*azqueue.SignedIdentifier{{
			ID: new("p"), AccessPolicy: &azqueue.AccessPolicy{Permission: new("z")},
		}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, _ := newSDKServer(t, nil)
			svc := sdkServiceClient(t, srv, azureauth.DefaultAccountKey)
			_, err := svc.CreateQueue(t.Context(), "acl", nil)
			require.NoError(t, err)

			q := svc.NewQueueClient("acl")

			_, err = q.SetAccessPolicy(t.Context(), &azqueue.SetAccessPolicyOptions{QueueACL: tt.ids})
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)

			got, err := q.GetAccessPolicy(t.Context(), nil)
			require.NoError(t, err)
			require.Len(t, got.SignedIdentifiers, len(tt.ids))

			for i, want := range tt.ids {
				assert.Equal(t, *want.ID, *got.SignedIdentifiers[i].ID)
				assert.Equal(t, *want.AccessPolicy.Permission, *got.SignedIdentifiers[i].AccessPolicy.Permission)
				assert.True(t, want.AccessPolicy.Expiry.Equal(*got.SignedIdentifiers[i].AccessPolicy.Expiry))
			}
		})
	}
}

func TestSDKQueueAccessPolicyMissingQueue(t *testing.T) {
	t.Parallel()

	srv, _ := newSDKServer(t, nil)
	q := sdkServiceClient(t, srv, azureauth.DefaultAccountKey).NewQueueClient("nope")

	_, err := q.GetAccessPolicy(t.Context(), nil)
	require.Error(t, err)

	_, err = q.SetAccessPolicy(t.Context(), nil)
	require.Error(t, err)
}

func TestSDKServiceProperties(t *testing.T) {
	t.Parallel()

	srv, h := newSDKServer(t, nil)
	svc := sdkServiceClient(t, srv, azureauth.DefaultAccountKey)

	before, err := svc.GetServiceProperties(t.Context(), nil)
	require.NoError(t, err)
	require.NotNil(t, before.HourMetrics)
	assert.True(t, *before.HourMetrics.Enabled)
	assert.Empty(t, before.CORS)

	_, err = svc.SetProperties(t.Context(), &azqueue.SetPropertiesOptions{
		Logging: &azqueue.Logging{
			Version: new("1.0"), Read: new(true), Write: new(true), Delete: new(false),
			RetentionPolicy: &azqueue.RetentionPolicy{Enabled: new(true), Days: new(int32(3))},
		},
		CORS: []*azqueue.CORSRule{{
			AllowedOrigins: new("https://example.com"), AllowedMethods: new("GET,PUT"),
			AllowedHeaders: new("x-ms-*"), ExposedHeaders: new("x-ms-meta-*"), MaxAgeInSeconds: new(int32(60)),
		}},
	})
	require.NoError(t, err)

	after, err := svc.GetServiceProperties(t.Context(), nil)
	require.NoError(t, err)
	assert.True(t, *after.Logging.Read)
	assert.Equal(t, int32(3), *after.Logging.RetentionPolicy.Days)
	require.Len(t, after.CORS, 1)
	assert.Equal(t, "GET,PUT", *after.CORS[0].AllowedMethods)
	assert.True(t, *after.HourMetrics.Enabled, "unspecified elements keep their value")

	snap := h.Snapshot(context.Background())
	restored := azurequeue.NewHandler(azurequeue.NewInMemoryBackend())
	require.NoError(t, restored.Restore(context.Background(), snap))
	assert.Len(t, restored.Backend.GetServiceProperties().Cors.Rules, 1)
}

func TestSDKServicePropertiesRejectsInvalid(t *testing.T) {
	t.Parallel()

	srv, _ := newSDKServer(t, nil)
	svc := sdkServiceClient(t, srv, azureauth.DefaultAccountKey)

	rules := make([]*azqueue.CORSRule, 6)
	for i := range rules {
		rules[i] = &azqueue.CORSRule{
			AllowedOrigins: new("*"), AllowedMethods: new("GET"),
			AllowedHeaders: new("*"), ExposedHeaders: new("*"), MaxAgeInSeconds: new(int32(1)),
		}
	}

	_, err := svc.SetProperties(t.Context(), &azqueue.SetPropertiesOptions{CORS: rules})
	require.Error(t, err)
}

func TestSDKServiceStats(t *testing.T) {
	t.Parallel()

	srv, _ := newSDKServer(t, nil)
	svc := sdkServiceClient(t, srv, azureauth.DefaultAccountKey)

	stats, err := svc.GetStatistics(t.Context(), nil)
	require.NoError(t, err)
	require.NotNil(t, stats.GeoReplication)
	assert.Equal(t, azqueue.GeoReplicationStatusLive, *stats.GeoReplication.Status)
	assert.WithinDuration(t, time.Now(), *stats.GeoReplication.LastSyncTime, time.Minute)
}

func TestPutMessageNeverExpires(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		ttl        string
		advance    time.Duration
		wantVisble bool
	}{
		{name: "never_expires", ttl: "-1", advance: 250 * 365 * 24 * time.Hour, wantVisble: true},
		{name: "finite_expires", ttl: "60", advance: 2 * time.Minute, wantVisble: false},
		{name: "finite_alive", ttl: "60", advance: 30 * time.Second, wantVisble: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := azurequeue.NewInMemoryBackend()
			now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			azurequeue.SetNowFunc(backend, func() time.Time { return now })

			h := azurequeue.NewHandler(backend)
			createQueue(t, h, "ttlq")

			body := []byte("<QueueMessage><MessageText>x</MessageText></QueueMessage>")
			rec := doRequest(t, h, http.MethodPost, sdkQueueBase+"/ttlq/messages?messagettl="+tt.ttl, body)
			require.Equal(t, http.StatusCreated, rec.Code)

			if tt.ttl == "-1" {
				assert.Contains(t, rec.Body.String(), "Fri, 31 Dec 9999 23:59:59 GMT")
			}

			now = now.Add(tt.advance)
			azurequeue.SweepExpired(backend, now)

			rec = doRequest(t, h, http.MethodGet, sdkQueueBase+"/ttlq/messages?peekonly=true", nil)
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, tt.wantVisble, strings.Contains(rec.Body.String(), "<MessageText>x</MessageText>"))
		})
	}
}

func TestAuthEnforcement(t *testing.T) {
	t.Parallel()

	srv, h := newSDKServer(t, func(h *azurequeue.Handler) { h.VerifySignatures = true })
	good := sdkServiceClient(t, srv, azureauth.DefaultAccountKey)

	_, err := good.CreateQueue(t.Context(), "authq", nil)
	require.NoError(t, err)

	wrongKey := base64.StdEncoding.EncodeToString(make([]byte, 64))
	_, err = sdkServiceClient(t, srv, wrongKey).CreateQueue(t.Context(), "authq2", nil)
	require.Error(t, err)

	rec := doRequest(t, h, http.MethodGet, sdkQueueBase+"?comp=list", nil)
	assert.Equal(t, http.StatusForbidden, rec.Code, "anonymous request refused")

	_, err = good.NewQueueClient("authq").EnqueueMessage(t.Context(), "hello", nil)
	require.NoError(t, err)
}

func queueSAS(t *testing.T, srv *httptest.Server, queue string, vals sas.QueueSignatureValues) *azqueue.QueueClient {
	t.Helper()

	cred, err := azqueue.NewSharedKeyCredential(testAccount, azureauth.DefaultAccountKey)
	require.NoError(t, err)

	vals.QueueName = queue
	vals.Protocol = sas.ProtocolHTTPSandHTTP

	qp, err := vals.SignWithSharedKey(cred)
	require.NoError(t, err)

	c, err := azqueue.NewQueueClientWithNoCredential(srv.URL+sdkQueueBase+"/"+queue+"?"+qp.Encode(), nil)
	require.NoError(t, err)

	return c
}

func TestServiceSAS(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()

	tests := []struct {
		policy     *azqueue.SignedIdentifier
		vals       sas.QueueSignatureValues
		name       string
		wantPeek   bool
		wantEnq    bool
		wantDQ     bool
		otherQueue bool
	}{
		{
			name:     "read_only",
			vals:     sas.QueueSignatureValues{Permissions: "r", ExpiryTime: now.Add(time.Hour)},
			wantPeek: true,
		},
		{
			name:    "add_only",
			vals:    sas.QueueSignatureValues{Permissions: "a", ExpiryTime: now.Add(time.Hour)},
			wantEnq: true,
		},
		{
			name:   "process_only",
			vals:   sas.QueueSignatureValues{Permissions: "p", ExpiryTime: now.Add(time.Hour)},
			wantDQ: true,
		},
		{name: "expired", vals: sas.QueueSignatureValues{Permissions: "raup", ExpiryTime: now.Add(-time.Hour)}},
		{name: "not_yet_valid", vals: sas.QueueSignatureValues{
			Permissions: "raup", StartTime: now.Add(time.Hour), ExpiryTime: now.Add(2 * time.Hour),
		}},
		{
			name: "policy_read", vals: sas.QueueSignatureValues{Identifier: "pol"}, wantPeek: true,
			policy: &azqueue.SignedIdentifier{ID: new("pol"), AccessPolicy: &azqueue.AccessPolicy{
				Permission: new("r"), Expiry: new(now.Add(time.Hour)),
			}},
		},
		{
			name: "policy_expired", vals: sas.QueueSignatureValues{Identifier: "pol"},
			policy: &azqueue.SignedIdentifier{ID: new("pol"), AccessPolicy: &azqueue.AccessPolicy{
				Permission: new("raup"), Expiry: new(now.Add(-time.Hour)),
			}},
		},
		{name: "policy_unknown", vals: sas.QueueSignatureValues{Identifier: "ghost"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, _ := newSDKServer(t, func(h *azurequeue.Handler) { h.VerifySignatures = true })
			svc := sdkServiceClient(t, srv, azureauth.DefaultAccountKey)
			_, err := svc.CreateQueue(t.Context(), "sasq", nil)
			require.NoError(t, err)

			_, err = svc.NewQueueClient("sasq").EnqueueMessage(t.Context(), "seed", nil)
			require.NoError(t, err)

			if tt.policy != nil {
				_, err = svc.NewQueueClient("sasq").SetAccessPolicy(t.Context(),
					&azqueue.SetAccessPolicyOptions{QueueACL: []*azqueue.SignedIdentifier{tt.policy}})
				require.NoError(t, err)
			}

			q := queueSAS(t, srv, "sasq", tt.vals)

			_, peekErr := q.PeekMessages(t.Context(), nil)
			assert.Equal(t, tt.wantPeek, peekErr == nil, "peek: %v", peekErr)

			_, enqErr := q.EnqueueMessage(t.Context(), "more", nil)
			assert.Equal(t, tt.wantEnq, enqErr == nil, "enqueue: %v", enqErr)

			_, dqErr := q.DequeueMessages(t.Context(), nil)
			assert.Equal(t, tt.wantDQ, dqErr == nil, "dequeue: %v", dqErr)
		})
	}
}

func TestServiceSASOtherQueueRejected(t *testing.T) {
	t.Parallel()

	srv, _ := newSDKServer(t, func(h *azurequeue.Handler) { h.VerifySignatures = true })
	svc := sdkServiceClient(t, srv, azureauth.DefaultAccountKey)

	for _, n := range []string{"qone", "qtwo"} {
		_, err := svc.CreateQueue(t.Context(), n, nil)
		require.NoError(t, err)
	}

	cred, err := azqueue.NewSharedKeyCredential(testAccount, azureauth.DefaultAccountKey)
	require.NoError(t, err)

	qp, err := sas.QueueSignatureValues{
		Permissions: "r",
		ExpiryTime:  time.Now().UTC().Add(time.Hour),
		QueueName:   "qone",
		Protocol:    sas.ProtocolHTTPSandHTTP,
	}.SignWithSharedKey(cred)
	require.NoError(t, err)

	other, err := azqueue.NewQueueClientWithNoCredential(srv.URL+sdkQueueBase+"/qtwo?"+qp.Encode(), nil)
	require.NoError(t, err)

	_, err = other.PeekMessages(t.Context(), nil)
	require.Error(t, err)
}

func TestAccountSAS(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		resources sas.AccountResourceTypes
		perms     sas.AccountPermissions
		wantList  bool
		wantEnq   bool
	}{
		{
			name: "service_list", resources: sas.AccountResourceTypes{Service: true},
			perms: sas.AccountPermissions{List: true}, wantList: true,
		},
		{
			name: "object_add", resources: sas.AccountResourceTypes{Object: true, Container: true},
			perms: sas.AccountPermissions{Add: true}, wantEnq: true,
		},
		{
			name: "wrong_perm", resources: sas.AccountResourceTypes{Service: true, Container: true, Object: true},
			perms: sas.AccountPermissions{Delete: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, _ := newSDKServer(t, func(h *azurequeue.Handler) { h.VerifySignatures = true })
			svc := sdkServiceClient(t, srv, azureauth.DefaultAccountKey)
			_, err := svc.CreateQueue(t.Context(), "acct", nil)
			require.NoError(t, err)

			cred, err := azqueue.NewSharedKeyCredential(testAccount, azureauth.DefaultAccountKey)
			require.NoError(t, err)

			qp, err := sas.AccountSignatureValues{
				Protocol: sas.ProtocolHTTPSandHTTP, ResourceTypes: tt.resources.String(),
				Permissions: tt.perms.String(), ExpiryTime: time.Now().UTC().Add(time.Hour),
			}.SignWithSharedKey(cred)
			require.NoError(t, err)

			anon, err := azqueue.NewServiceClientWithNoCredential(srv.URL+sdkQueueBase+"?"+qp.Encode(), nil)
			require.NoError(t, err)

			pager := anon.NewListQueuesPager(nil)
			_, listErr := pager.NextPage(t.Context())
			assert.Equal(t, tt.wantList, listErr == nil, "list: %v", listErr)

			qc, err := azqueue.NewQueueClientWithNoCredential(srv.URL+sdkQueueBase+"/acct?"+qp.Encode(), nil)
			require.NoError(t, err)

			_, enqErr := qc.EnqueueMessage(t.Context(), "m", nil)
			assert.Equal(t, tt.wantEnq, enqErr == nil, "enqueue: %v", enqErr)
		})
	}
}

func TestQueueACLAndNeverExpirePersist(t *testing.T) {
	t.Parallel()

	backend := azurequeue.NewInMemoryBackend()
	h := azurequeue.NewHandler(backend)
	createQueue(t, h, "persist")

	require.NoError(t, backend.SetQueueACL("persist", []azurequeue.SignedIdentifier{
		{ID: "p1", AccessPolicy: azurequeue.AccessPolicy{Permission: "r", Expiry: "2030-01-01T00:00:00Z"}},
	}))

	_, err := backend.PutMessage("persist", "keep", 0, azurequeue.NeverExpireTTL)
	require.NoError(t, err)

	restored := azurequeue.NewInMemoryBackend()
	require.NoError(t, restored.Restore(t.Context(), backend.Snapshot(t.Context())))

	ids, err := restored.GetQueueACL("persist")
	require.NoError(t, err)
	require.Len(t, ids, 1)
	assert.Equal(t, "r", ids[0].AccessPolicy.Permission)

	msgs, err := restored.PeekMessages("persist", 1)
	require.NoError(t, err)
	require.Len(t, msgs, 1)
	assert.Equal(t, 9999, msgs[0].ExpirationTime.Year())
}
