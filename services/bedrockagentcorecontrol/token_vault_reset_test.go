package bedrockagentcorecontrol_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/cmek"
)

type keyState struct{ err error }

func (k *keyState) CheckKey(context.Context, string) error { return k.err }

func TestResetTokenVaultKeyMaterial(t *testing.T) {
	t.Parallel()

	key := "arn:aws:kms:us-east-1:" + testAccount + ":key/abc"

	tests := []struct {
		keyErr   error
		name     string
		vaultID  string
		wantCode string
		cmk      bool
		unwired  bool
	}{
		{name: "key deleted", vaultID: "default", cmk: true, keyErr: cmek.ErrNotFound},
		{name: "key exists", vaultID: "default", cmk: true, wantCode: "ValidationException"},
		{
			name:     "key disabled",
			vaultID:  "default",
			cmk:      true,
			keyErr:   cmek.ErrDisabled,
			wantCode: "ValidationException",
		},
		{
			name:     "key pending deletion",
			vaultID:  "default",
			cmk:      true,
			keyErr:   cmek.ErrState,
			wantCode: "ValidationException",
		},
		{name: "no key lookup", vaultID: "default", cmk: true, unwired: true, wantCode: "ValidationException"},
		{name: "service managed key", vaultID: "default", wantCode: "ValidationException"},
		{
			name:     "unknown vault",
			vaultID:  "other",
			cmk:      true,
			keyErr:   cmek.ErrNotFound,
			wantCode: "ResourceNotFoundException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			state := &keyState{}
			f.backend.SetKeyChecker(state)

			if tt.cmk {
				_, err := f.client.SetTokenVaultCMK(t.Context(), &sdk.SetTokenVaultCMKInput{
					KmsConfiguration: &types.KmsConfiguration{
						KeyType: types.KeyTypeCustomerManagedKey, KmsKeyArn: aws.String(key),
					},
				})
				require.NoError(t, err)
			}

			state.err = tt.keyErr
			if tt.unwired {
				f.backend.SetKeyChecker(nil)
			}

			out, err := f.client.ResetTokenVaultKeyMaterial(t.Context(), &sdk.ResetTokenVaultKeyMaterialInput{
				TokenVaultId: aws.String(tt.vaultID),
			})
			if tt.wantCode != "" {
				assert.Equal(t, tt.wantCode, apiCode(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, "default", aws.ToString(out.TokenVaultId))
			assert.Equal(t, types.KeyTypeServiceManagedKey, out.KmsConfiguration.KeyType)
			assert.Nil(t, out.KmsConfiguration.KmsKeyArn)
			assert.False(t, out.LastModifiedDate.IsZero())

			got, err := f.client.GetTokenVault(t.Context(), &sdk.GetTokenVaultInput{})
			require.NoError(t, err)
			assert.Equal(t, types.KeyTypeServiceManagedKey, got.KmsConfiguration.KeyType)
		})
	}
}

func TestResetTokenVaultKeyMaterialDropsTokens(t *testing.T) {
	t.Parallel()

	idp := newCodeIDP(t)
	m := newMCPFixture(t)
	providerARN, callback := m.codeProvider(t, idp)
	gid := aws.ToString(createGateway(t, m.client, "Reset-Gw").GatewayId)

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(api.Close)

	created, err := m.client.CreateGatewayTarget(t.Context(), &sdk.CreateGatewayTargetInput{
		GatewayIdentifier: aws.String(gid), Name: aws.String("code"),
		TargetConfiguration:              openAPISpecTarget(api.URL),
		CredentialProviderConfigurations: codeCredential(providerARN),
	})
	require.NoError(t, err)

	pending, err := m.client.GetGatewayTarget(t.Context(), &sdk.GetGatewayTargetInput{
		GatewayIdentifier: aws.String(gid), TargetId: created.TargetId,
	})
	require.NoError(t, err)

	authz, ok := pending.AuthorizationData.(*types.AuthorizationDataMemberOauth2)
	require.True(t, ok)

	authURL, err := url.Parse(aws.ToString(authz.Value.AuthorizationUrl))
	require.NoError(t, err)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		m.url+callbackPath(callback)+"?code=abc&state="+authURL.Query().Get("state"), http.NoBody)
	require.NoError(t, err)

	resp, err := noRedirect(t).Do(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	require.Equal(t, http.StatusFound, resp.StatusCode)
	require.Equal(t, 1, m.backend.AuthSessionCount())

	key := "arn:aws:kms:us-east-1:" + testAccount + ":key/abc"
	m.backend.SetKeyChecker(&keyState{})

	_, err = m.client.SetTokenVaultCMK(t.Context(), &sdk.SetTokenVaultCMKInput{
		KmsConfiguration: &types.KmsConfiguration{KeyType: types.KeyTypeCustomerManagedKey, KmsKeyArn: aws.String(key)},
	})
	require.NoError(t, err)

	m.backend.SetKeyChecker(&keyState{err: cmek.ErrNotFound})

	_, err = m.client.ResetTokenVaultKeyMaterial(t.Context(), &sdk.ResetTokenVaultKeyMaterialInput{
		TokenVaultId: aws.String("default"),
	})
	require.NoError(t, err)
	assert.Zero(t, m.backend.AuthSessionCount())
}
