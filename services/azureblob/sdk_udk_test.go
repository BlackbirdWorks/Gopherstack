package azureblob_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/bloberror"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/sas"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/service"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/azureblob"
)

type staticToken struct{ validTo time.Time }

func (s staticToken) GetToken(context.Context, policy.TokenRequestOptions) (azcore.AccessToken, error) {
	return azcore.AccessToken{Token: "header.e30.sig", ExpiresOn: s.validTo}, nil
}

func newUDKService(t *testing.T, env *verifyEnv) *service.Client {
	t.Helper()

	svc, err := service.NewClient(env.url+"/", staticToken{validTo: time.Now().Add(time.Hour)},
		&service.ClientOptions{InsecureAllowCredentialWithHTTP: true})
	require.NoError(t, err)

	return svc
}

func serveBlob(t *testing.T, h *azureblob.Handler) *verifyEnv {
	t.Helper()

	e := echo.New()
	e.Any("/*", h.Handler())

	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)

	return &verifyEnv{url: srv.URL + "/" + testAccount}
}

func TestVerify_UserDelegationSAS(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()

	tests := []struct {
		expiry   time.Time
		name     string
		blob     string
		wantCode bloberror.Code
		perms    sas.BlobPermissions
		tamper   bool
		status   int
	}{
		{name: "read ok", perms: sas.BlobPermissions{Read: true}, expiry: now.Add(time.Hour), blob: "b"},
		{
			name: "expired", perms: sas.BlobPermissions{Read: true}, expiry: now.Add(-time.Minute), blob: "b",
			wantCode: bloberror.AuthenticationFailed, status: http.StatusForbidden,
		},
		{
			name: "other blob", perms: sas.BlobPermissions{Read: true}, expiry: now.Add(time.Hour), blob: "other",
			wantCode: bloberror.AuthenticationFailed, status: http.StatusForbidden,
		},
		{
			name: "tampered", perms: sas.BlobPermissions{Read: true}, expiry: now.Add(time.Hour), blob: "b",
			tamper: true, wantCode: bloberror.AuthenticationFailed, status: http.StatusForbidden,
		},
		{
			name: "wrong permission", perms: sas.BlobPermissions{Write: true}, expiry: now.Add(time.Hour), blob: "b",
			wantCode: bloberror.AuthorizationPermissionMismatch, status: http.StatusForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			env := newVerifyEnv(t)
			ctx := t.Context()

			cc, err := azblob.NewClientWithSharedKeyCredential(env.url+"/", env.cred, nil)
			require.NoError(t, err)

			_, err = cc.CreateContainer(ctx, "c1", nil)
			require.NoError(t, err)

			_, err = cc.UploadBuffer(ctx, "c1", "b", []byte("payload"), nil)
			require.NoError(t, err)

			start := now.Add(-time.Minute)
			cred, err := newUDKService(t, env).GetUserDelegationCredential(ctx,
				service.KeyInfo{
					Start:  new(start.Format(sas.TimeFormat)),
					Expiry: new(now.Add(time.Hour).Format(sas.TimeFormat)),
				}, nil)
			require.NoError(t, err)

			qp, err := sas.BlobSignatureValues{
				Protocol: sas.ProtocolHTTPSandHTTP, StartTime: start, ExpiryTime: tt.expiry,
				Permissions: tt.perms.String(), ContainerName: "c1", BlobName: "b",
			}.SignWithUserDelegation(cred)
			require.NoError(t, err)

			enc := qp.Encode()
			if tt.tamper {
				enc += "&rscd=evil"
			}

			bc, err := blob.NewClientWithNoCredential(env.url+"/c1/"+tt.blob+"?"+enc, nil)
			require.NoError(t, err)

			dl, err := bc.DownloadStream(ctx, nil)
			if tt.wantCode != "" {
				requireStorageErr(t, err, tt.wantCode, tt.status)

				return
			}

			require.NoError(t, err)
			assert.NotNil(t, dl.Body)
			_ = dl.Body.Close()
		})
	}
}

func TestVerify_UserDelegationKeyRequest(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()

	tests := []struct {
		start  time.Time
		expiry time.Time
		name   string
		status int
		anon   bool
	}{
		{name: "ok", start: now, expiry: now.Add(time.Hour)},
		{name: "expiry_before_start", start: now, expiry: now.Add(-time.Hour), status: http.StatusBadRequest},
		{name: "too_far", start: now, expiry: now.Add(30 * 24 * time.Hour), status: http.StatusBadRequest},
		{name: "shared_key_refused", start: now, expiry: now.Add(time.Hour), anon: true, status: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			env := newVerifyEnv(t)

			svc := newUDKService(t, env)
			if tt.anon {
				var err error

				svc, err = service.NewClientWithSharedKeyCredential(env.url+"/", env.cred, nil)
				require.NoError(t, err)
			}

			_, err := svc.GetUserDelegationCredential(t.Context(), service.KeyInfo{
				Start: new(tt.start.Format(sas.TimeFormat)), Expiry: new(tt.expiry.Format(sas.TimeFormat)),
			}, nil)
			if tt.status != 0 {
				requireStatus(t, err, tt.status)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestVerify_BearerValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		validate func(string) (string, string, error)
		name     string
		wantErr  bool
	}{
		{name: "accepted", validate: func(string) (string, string, error) { return "oid", "tid", nil }},
		{
			name:     "rejected",
			validate: func(string) (string, string, error) { return "", "", http.ErrNoCookie },
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := azureblob.NewHandler(azureblob.NewInMemoryBackend())
			h.VerifySignatures = true
			h.ValidateToken = tt.validate

			env := serveBlob(t, h)
			_, err := newUDKService(t, env).GetProperties(t.Context(), nil)

			if tt.wantErr {
				requireStatus(t, err, http.StatusForbidden)

				return
			}

			require.NoError(t, err)
		})
	}
}
