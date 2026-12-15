package cognitoidp_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cognitoidpsdk "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func unverifiedClaims(t *testing.T, token string) jwt.MapClaims {
	t.Helper()

	claims := jwt.MapClaims{}
	_, _, err := jwt.NewParser().ParseUnverified(token, claims)
	require.NoError(t, err)

	return claims
}

func TestGetDerivedToken(t *testing.T) {
	t.Parallel()

	tests := []struct {
		check   func(t *testing.T, out *cognitoidpsdk.GetDerivedTokenOutput, tokens *types.AuthenticationResultType)
		mutate  func(in *cognitoidpsdk.GetDerivedTokenInput, tokens *types.AuthenticationResultType)
		name    string
		wantErr string
	}{
		{
			name:   "access_to_access",
			mutate: func(*cognitoidpsdk.GetDerivedTokenInput, *types.AuthenticationResultType) {},
			check: func(t *testing.T, out *cognitoidpsdk.GetDerivedTokenOutput, _ *types.AuthenticationResultType) {
				t.Helper()
				assert.Equal(t, types.IssuedTokenTypeIdentifierTypeAccessToken, out.IssuedTokenType)
				assert.Equal(t, types.OAuthTokenTypeTypeBearer, out.TokenType)
				assert.Equal(t, []string{"aws.cognito.signin.user.admin"}, out.Scopes)
				assert.Positive(t, out.ExpiresIn)
				claims := unverifiedClaims(t, aws.ToString(out.IssuedToken))
				assert.Equal(t, "access", claims["token_use"])
				assert.Nil(t, claims["act"])
			},
		},
		{
			name: "id_to_id",
			mutate: func(in *cognitoidpsdk.GetDerivedTokenInput, tk *types.AuthenticationResultType) {
				in.SubjectToken = tk.IdToken
				in.SubjectTokenType = types.TokenTypeIdentifierTypeIdToken
				in.RequestedTokenType = types.IssuedTokenTypeIdentifierTypeIdToken
			},
			check: func(t *testing.T, out *cognitoidpsdk.GetDerivedTokenOutput, _ *types.AuthenticationResultType) {
				t.Helper()
				assert.Equal(t, types.IssuedTokenTypeIdentifierTypeIdToken, out.IssuedTokenType)
				assert.Equal(t, "id", unverifiedClaims(t, aws.ToString(out.IssuedToken))["token_use"])
			},
		},
		{
			name: "actor_and_audiences",
			mutate: func(in *cognitoidpsdk.GetDerivedTokenInput, tk *types.AuthenticationResultType) {
				in.ActorToken = tk.AccessToken
				in.ActorTokenType = types.TokenTypeIdentifierTypeAccessToken
				in.Audiences = []string{"orders-service"}
			},
			check: func(t *testing.T, out *cognitoidpsdk.GetDerivedTokenOutput, _ *types.AuthenticationResultType) {
				t.Helper()
				claims := unverifiedClaims(t, aws.ToString(out.IssuedToken))
				act, ok := claims["act"].(map[string]any)
				require.True(t, ok)
				assert.NotEmpty(t, act["sub"])
				assert.Equal(t, []any{"orders-service"}, claims["aud"])
			},
		},
		{
			name: "scopes_not_held_are_dropped",
			mutate: func(in *cognitoidpsdk.GetDerivedTokenInput, _ *types.AuthenticationResultType) {
				in.Scopes = []string{"res/read"}
			},
			check: func(t *testing.T, out *cognitoidpsdk.GetDerivedTokenOutput, _ *types.AuthenticationResultType) {
				t.Helper()
				assert.Empty(t, out.Scopes)
			},
		},
		{
			name: "audiences_and_resources", wantErr: "InvalidParameterException",
			mutate: func(in *cognitoidpsdk.GetDerivedTokenInput, _ *types.AuthenticationResultType) {
				in.Audiences = []string{"a"}
				in.Resources = []string{"b"}
			},
		},
		{
			name: "unknown_resource", wantErr: "ResourceNotFoundException",
			mutate: func(in *cognitoidpsdk.GetDerivedTokenInput, _ *types.AuthenticationResultType) {
				in.Resources = []string{"nope"}
			},
		},
		{
			name: "saml_subject", wantErr: "InvalidParameterException",
			mutate: func(in *cognitoidpsdk.GetDerivedTokenInput, _ *types.AuthenticationResultType) {
				in.SubjectTokenType = types.TokenTypeIdentifierTypeSaml2
			},
		},
		{
			name: "wrong_token_kind", wantErr: "NotAuthorizedException",
			mutate: func(in *cognitoidpsdk.GetDerivedTokenInput, tk *types.AuthenticationResultType) {
				in.SubjectToken = tk.IdToken
			},
		},
		{
			name: "garbage_subject", wantErr: "NotAuthorizedException",
			mutate: func(in *cognitoidpsdk.GetDerivedTokenInput, _ *types.AuthenticationResultType) {
				in.SubjectToken = aws.String("not.a.jwt")
			},
		},
		{
			name: "unknown_client", wantErr: "ResourceNotFoundException",
			mutate: func(in *cognitoidpsdk.GetDerivedTokenInput, _ *types.AuthenticationResultType) {
				in.ClientId = aws.String("nope")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			env := newSessionEnv(t, types.UserPoolTierTypeEssentials)
			env.createUser(t, "alice")
			tokens := env.signIn(t)

			in := &cognitoidpsdk.GetDerivedTokenInput{
				ClientId: aws.String(env.clientID), SubjectToken: tokens.AccessToken,
				SubjectTokenType: types.TokenTypeIdentifierTypeAccessToken,
			}
			tt.mutate(in, tokens)

			out, err := env.client.GetDerivedToken(t.Context(), in)
			if tt.wantErr != "" {
				require.Error(t, err)
				requireCognitoErrorCode(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			tt.check(t, out, tokens)
		})
	}
}

func TestGetDerivedTokenRevoked(t *testing.T) {
	t.Parallel()

	env := newSessionEnv(t, types.UserPoolTierTypeEssentials)
	env.createUser(t, "alice")
	env.createUser(t, "bob")
	tokens := env.signIn(t)

	_, err := env.client.GlobalSignOut(t.Context(), &cognitoidpsdk.GlobalSignOutInput{AccessToken: tokens.AccessToken})
	require.NoError(t, err)

	_, err = env.client.GetDerivedToken(t.Context(), &cognitoidpsdk.GetDerivedTokenInput{
		ClientId: aws.String(env.clientID), SubjectToken: tokens.AccessToken,
		SubjectTokenType: types.TokenTypeIdentifierTypeAccessToken,
	})
	require.Error(t, err)
	requireCognitoErrorCode(t, err, "NotAuthorizedException")
}

var errFetchDown = errors.New("connection refused")

func TestClientMetadataURLCache(t *testing.T) {
	t.Parallel()

	docFor := func(u string) []byte { return []byte(`{"client_id":"` + u + `","redirect_uris":["https://app/cb"]}`) }

	tests := []struct {
		run  func(t *testing.T, env *sessionEnv, policyID string, fetches *atomic.Int32)
		name string
	}{
		{name: "refresh_lists_and_invalidates", run: testCIMDRefreshInvalidate},
		{name: "validation", run: testCIMDValidation},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler(t)

			var fetches atomic.Int32

			h.Backend.SetCIMDFetcher(func(_ context.Context, u string) ([]byte, error) {
				fetches.Add(1)

				switch {
				case strings.Contains(u, "down"):
					return nil, errFetchDown
				case strings.Contains(u, "mismatch"):
					return docFor("https://other.example/x"), nil
				case strings.Contains(u, "notjson"):
					return []byte("<html>"), nil
				}

				return docFor(u), nil
			})

			client := newTestCognitoIDPClient(t, h)
			ctx := t.Context()

			pool, err := client.CreateUserPool(ctx, &cognitoidpsdk.CreateUserPoolInput{
				PoolName: aws.String("p"), UserPoolTier: types.UserPoolTierTypeEssentials,
			})
			require.NoError(t, err)

			app, err := client.CreateUserPoolClient(ctx, &cognitoidpsdk.CreateUserPoolClientInput{
				UserPoolId: pool.UserPool.Id, ClientName: aws.String("app"),
			})
			require.NoError(t, err)

			pol, err := client.CreateCIMDPolicy(ctx, &cognitoidpsdk.CreateCIMDPolicyInput{
				UserPoolId: pool.UserPool.Id, ClientId: app.UserPoolClient.ClientId, PolicyName: aws.String("pol"),
				URLPatterns: []string{"https://clients.example/*"}, CacheDuration: aws.Int32(86400),
			})
			require.NoError(t, err)

			env := &sessionEnv{client: client, poolID: aws.ToString(pool.UserPool.Id)}
			tt.run(t, env, aws.ToString(pol.CIMDPolicy.CIMDPolicyId), &fetches)
		})
	}
}

func testCIMDRefreshInvalidate(t *testing.T, env *sessionEnv, policyID string, fetches *atomic.Int32) {
	t.Helper()

	ctx := t.Context()
	urls := []string{"https://clients.example/b.json", "https://clients.example/a.json"}

	for _, u := range urls {
		_, err := env.client.UpdateClientMetadataURLState(ctx, &cognitoidpsdk.UpdateClientMetadataURLStateInput{
			UserPoolId: aws.String(env.poolID), CIMDPolicyId: aws.String(policyID), URL: aws.String(u),
			Action: types.CIMDCacheActionTypeRefresh,
		})
		require.NoError(t, err)
	}

	assert.EqualValues(t, 2, fetches.Load())

	listed, err := env.client.ListClientMetadataURLs(ctx, &cognitoidpsdk.ListClientMetadataURLsInput{
		UserPoolId: aws.String(env.poolID), CIMDPolicyId: aws.String(policyID), MaxResults: aws.Int32(1),
	})
	require.NoError(t, err)
	require.Len(t, listed.ClientMetadataURLs, 1)
	assert.Equal(t, urls[1], aws.ToString(listed.ClientMetadataURLs[0].URL))
	assert.True(t, listed.ClientMetadataURLs[0].ExpirationDate.After(*listed.ClientMetadataURLs[0].CachedDate))
	require.NotNil(t, listed.NextToken)

	rest, err := env.client.ListClientMetadataURLs(ctx, &cognitoidpsdk.ListClientMetadataURLsInput{
		UserPoolId: aws.String(env.poolID), CIMDPolicyId: aws.String(policyID), NextToken: listed.NextToken,
	})
	require.NoError(t, err)
	require.Len(t, rest.ClientMetadataURLs, 1)

	_, err = env.client.UpdateClientMetadataURLState(ctx, &cognitoidpsdk.UpdateClientMetadataURLStateInput{
		UserPoolId: aws.String(env.poolID), CIMDPolicyId: aws.String(policyID), URL: aws.String(urls[0]),
		Action: types.CIMDCacheActionTypeInvalidate,
	})
	require.NoError(t, err)

	after, err := env.client.ListClientMetadataURLs(ctx, &cognitoidpsdk.ListClientMetadataURLsInput{
		UserPoolId: aws.String(env.poolID), CIMDPolicyId: aws.String(policyID),
	})
	require.NoError(t, err)
	require.Len(t, after.ClientMetadataURLs, 1)

	_, err = env.client.UpdateClientMetadataURLState(ctx, &cognitoidpsdk.UpdateClientMetadataURLStateInput{
		UserPoolId: aws.String(env.poolID), CIMDPolicyId: aws.String(policyID), URL: aws.String(urls[0]),
		Action: types.CIMDCacheActionTypeInvalidate,
	})
	require.Error(t, err)
	requireCognitoErrorCode(t, err, "ResourceNotFoundException")
}

func testCIMDValidation(t *testing.T, env *sessionEnv, policyID string, _ *atomic.Int32) {
	t.Helper()

	ctx := t.Context()

	tests := []struct {
		name   string
		url    string
		policy string
		code   string
	}{
		{"outside_pattern", "https://evil.example/a.json", policyID, "InvalidParameterException"},
		{"not_https", "http://clients.example/a.json", policyID, "InvalidParameterException"},
		{"fetch_fails", "https://clients.example/down.json", policyID, "InvalidParameterException"},
		{"client_id_wrong", "https://clients.example/mismatch.json", policyID, "InvalidParameterException"},
		{"not_json", "https://clients.example/notjson.json", policyID, "InvalidParameterException"},
		{"unknown_policy", "https://clients.example/a.json", "nope", "ResourceNotFoundException"},
	}

	for _, tt := range tests {
		_, err := env.client.UpdateClientMetadataURLState(ctx, &cognitoidpsdk.UpdateClientMetadataURLStateInput{
			UserPoolId: aws.String(env.poolID), CIMDPolicyId: aws.String(tt.policy), URL: aws.String(tt.url),
			Action: types.CIMDCacheActionTypeRefresh,
		})
		require.Error(t, err, tt.name)
		requireCognitoErrorCode(t, err, tt.code)
	}

	_, err := env.client.ListClientMetadataURLs(ctx, &cognitoidpsdk.ListClientMetadataURLsInput{
		UserPoolId: aws.String(env.poolID), CIMDPolicyId: aws.String("nope"),
	})
	require.Error(t, err)
	requireCognitoErrorCode(t, err, "ResourceNotFoundException")
}
