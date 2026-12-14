package cognitoidp_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cognitoidpsdk "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sessionTestPassword = "Passw0rd!Long"

func requireCognitoErrorCode(t *testing.T, err error, code string) {
	t.Helper()

	var apiErr smithy.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, code, apiErr.ErrorCode())
}

type sessionEnv struct {
	client   *cognitoidpsdk.Client
	poolID   string
	clientID string
}

func newSessionEnv(t *testing.T, tier types.UserPoolTierType) *sessionEnv {
	t.Helper()

	h := newTestHandler(t)
	client := newTestCognitoIDPClient(t, h)

	pool, err := client.CreateUserPool(t.Context(), &cognitoidpsdk.CreateUserPoolInput{
		PoolName: aws.String("session-pool"), UserPoolTier: tier,
	})
	require.NoError(t, err)

	poolID := aws.ToString(pool.UserPool.Id)

	app, err := client.CreateUserPoolClient(t.Context(), &cognitoidpsdk.CreateUserPoolClientInput{
		UserPoolId: aws.String(poolID), ClientName: aws.String("app"),
		ExplicitAuthFlows: []types.ExplicitAuthFlowsType{
			types.ExplicitAuthFlowsTypeAllowAdminUserPasswordAuth, types.ExplicitAuthFlowsTypeAllowRefreshTokenAuth,
		},
	})
	require.NoError(t, err)

	return &sessionEnv{client: client, poolID: poolID, clientID: aws.ToString(app.UserPoolClient.ClientId)}
}

func (e *sessionEnv) createUser(t *testing.T, name string) {
	t.Helper()

	_, err := e.client.AdminCreateUser(t.Context(), &cognitoidpsdk.AdminCreateUserInput{
		UserPoolId: aws.String(e.poolID), Username: aws.String(name), MessageAction: types.MessageActionTypeSuppress,
	})
	require.NoError(t, err)

	_, err = e.client.AdminSetUserPassword(t.Context(), &cognitoidpsdk.AdminSetUserPasswordInput{
		UserPoolId: aws.String(e.poolID), Username: aws.String(name), Password: aws.String(sessionTestPassword),
		Permanent: true,
	})
	require.NoError(t, err)
}

func (e *sessionEnv) signIn(t *testing.T) *types.AuthenticationResultType {
	t.Helper()

	out, err := e.client.AdminInitiateAuth(t.Context(), &cognitoidpsdk.AdminInitiateAuthInput{
		UserPoolId: aws.String(e.poolID), ClientId: aws.String(e.clientID),
		AuthFlow:       types.AuthFlowTypeAdminUserPasswordAuth,
		AuthParameters: map[string]string{"USERNAME": "alice", "PASSWORD": sessionTestPassword},
	})
	require.NoError(t, err)
	require.NotNil(t, out.AuthenticationResult)

	return out.AuthenticationResult
}

func (e *sessionEnv) enableTracking(t *testing.T, maxPerUser int32) {
	t.Helper()

	_, err := e.client.SetUserPoolSessionConfiguration(t.Context(), &cognitoidpsdk.SetUserPoolSessionConfigurationInput{
		UserPoolId:          aws.String(e.poolID),
		UserSessionTracking: types.UserSessionTrackingTypeEnabled,
		TokenSession:        &types.UserPoolTokenSessionConfigType{MaxPerUser: aws.Int32(maxPerUser)},
	})
	require.NoError(t, err)
}

func TestSessionConfiguration_RealClient(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T)
		name string
	}{
		{
			name: "pool defaults and update",
			run: func(t *testing.T) {
				t.Helper()

				env := newSessionEnv(t, "")

				got, err := env.client.GetUserPoolSessionConfiguration(t.Context(),
					&cognitoidpsdk.GetUserPoolSessionConfigurationInput{UserPoolId: aws.String(env.poolID)})
				require.NoError(t, err)
				assert.Equal(t, types.UserSessionTrackingTypeDisabled, got.UserSessionTracking)
				assert.EqualValues(t, 20, aws.ToInt32(got.TokenSession.MaxPerUser))
				assert.Equal(t, env.poolID, aws.ToString(got.UserPoolId))

				env.enableTracking(t, 5)

				got, err = env.client.GetUserPoolSessionConfiguration(t.Context(),
					&cognitoidpsdk.GetUserPoolSessionConfigurationInput{UserPoolId: aws.String(env.poolID)})
				require.NoError(t, err)
				assert.Equal(t, types.UserSessionTrackingTypeEnabled, got.UserSessionTracking)
				assert.EqualValues(t, 5, aws.ToInt32(got.TokenSession.MaxPerUser))

				_, err = env.client.SetUserPoolSessionConfiguration(
					t.Context(),
					&cognitoidpsdk.SetUserPoolSessionConfigurationInput{
						UserPoolId: aws.String(env.poolID), UserSessionTracking: types.UserSessionTrackingTypeEnabled,
						TokenSession: &types.UserPoolTokenSessionConfigType{MaxPerUser: aws.Int32(101)},
					},
				)
				requireCognitoErrorCode(t, err, "InvalidParameterException")

				_, err = env.client.GetUserPoolSessionConfiguration(t.Context(),
					&cognitoidpsdk.GetUserPoolSessionConfigurationInput{UserPoolId: aws.String("us-east-1_missing")})
				requireCognitoErrorCode(t, err, "ResourceNotFoundException")
			},
		},
		{
			name: "lite tier rejected",
			run: func(t *testing.T) {
				t.Helper()

				env := newSessionEnv(t, types.UserPoolTierTypeLite)

				_, err := env.client.SetUserPoolSessionConfiguration(
					t.Context(),
					&cognitoidpsdk.SetUserPoolSessionConfigurationInput{
						UserPoolId: aws.String(env.poolID), UserSessionTracking: types.UserSessionTrackingTypeEnabled,
						TokenSession: &types.UserPoolTokenSessionConfigType{MaxPerUser: aws.Int32(5)},
					},
				)
				requireCognitoErrorCode(t, err, "FeatureUnavailableInTierException")
			},
		},
		{
			name: "client configuration",
			run: func(t *testing.T) {
				t.Helper()

				env := newSessionEnv(t, "")

				got, err := env.client.GetUserPoolClientSessionConfiguration(t.Context(),
					&cognitoidpsdk.GetUserPoolClientSessionConfigurationInput{
						UserPoolId: aws.String(env.poolID), ClientId: aws.String(env.clientID),
					})
				require.NoError(t, err)
				assert.EqualValues(t, 60, aws.ToInt32(got.SSOSession.MaxValidityMinutes))

				set := &cognitoidpsdk.SetUserPoolClientSessionConfigurationInput{
					UserPoolId: aws.String(env.poolID), ClientId: aws.String(env.clientID),
					SSOSession: &types.ClientSSOSessionConfigType{MaxValidityMinutes: aws.Int32(120)},
				}

				_, err = env.client.SetUserPoolClientSessionConfiguration(t.Context(), set)
				requireCognitoErrorCode(t, err, "InvalidParameterException")

				env.enableTracking(t, 5)

				out, err := env.client.SetUserPoolClientSessionConfiguration(t.Context(), set)
				require.NoError(t, err)
				assert.EqualValues(t, 120, aws.ToInt32(out.SSOSession.MaxValidityMinutes))

				got, err = env.client.GetUserPoolClientSessionConfiguration(t.Context(),
					&cognitoidpsdk.GetUserPoolClientSessionConfigurationInput{
						UserPoolId: aws.String(env.poolID), ClientId: aws.String(env.clientID),
					})
				require.NoError(t, err)
				assert.EqualValues(t, 120, aws.ToInt32(got.SSOSession.MaxValidityMinutes))

				set.SSOSession.MaxValidityMinutes = aws.Int32(129601)
				_, err = env.client.SetUserPoolClientSessionConfiguration(t.Context(), set)
				requireCognitoErrorCode(t, err, "InvalidParameterException")

				_, err = env.client.GetUserPoolClientSessionConfiguration(t.Context(),
					&cognitoidpsdk.GetUserPoolClientSessionConfigurationInput{
						UserPoolId: aws.String(env.poolID), ClientId: aws.String("missing"),
					})
				requireCognitoErrorCode(t, err, "ResourceNotFoundException")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.run(t)
		})
	}
}

func TestUserSessions_RealClient(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T)
		name string
	}{
		{
			name: "tracking disabled records nothing",
			run: func(t *testing.T) {
				t.Helper()

				env := newSessionEnv(t, "")
				env.createUser(t, "alice")
				env.signIn(t)

				out, err := env.client.AdminListUserSessions(t.Context(), &cognitoidpsdk.AdminListUserSessionsInput{
					UserPoolId: aws.String(env.poolID), Username: aws.String("alice"),
				})
				require.NoError(t, err)
				assert.Empty(t, out.Sessions)
			},
		},
		{
			name: "list evict and revoke",
			run: func(t *testing.T) {
				t.Helper()

				env := newSessionEnv(t, "")
				env.createUser(t, "alice")
				env.enableTracking(t, 2)

				first := env.signIn(t)
				second := env.signIn(t)

				listed, err := env.client.AdminListUserSessions(t.Context(), &cognitoidpsdk.AdminListUserSessionsInput{
					UserPoolId: aws.String(env.poolID), Username: aws.String("alice"),
				})
				require.NoError(t, err)
				require.Len(t, listed.Sessions, 2)

				for _, s := range listed.Sessions {
					assert.Equal(t, types.SessionTypeTypeToken, s.SessionType)
					assert.Len(t, aws.ToString(s.SessionId), 28)
					assert.Equal(t, env.clientID, aws.ToString(s.ClientId))
					assert.False(t, aws.ToBool(s.IsCurrentSession))
					assert.NotNil(t, s.CreateDate)
				}

				third := env.signIn(t)

				_, err = env.client.InitiateAuth(t.Context(), &cognitoidpsdk.InitiateAuthInput{
					ClientId: aws.String(env.clientID), AuthFlow: types.AuthFlowTypeRefreshTokenAuth,
					AuthParameters: map[string]string{"REFRESH_TOKEN": aws.ToString(first.RefreshToken)},
				})
				require.Error(t, err, "the least recently used session was evicted with its tokens")

				mine, err := env.client.ListUserSessions(t.Context(), &cognitoidpsdk.ListUserSessionsInput{
					AccessToken: third.AccessToken,
				})
				require.NoError(t, err)
				require.Len(t, mine.Sessions, 2)

				var other, current string

				for _, s := range mine.Sessions {
					if aws.ToBool(s.IsCurrentSession) {
						current = aws.ToString(s.SessionId)
					} else {
						other = aws.ToString(s.SessionId)
					}
				}

				require.NotEmpty(t, current)
				require.NotEmpty(t, other)

				_, err = env.client.RevokeUserSession(t.Context(), &cognitoidpsdk.RevokeUserSessionInput{
					AccessToken: third.AccessToken, SessionId: aws.String(current),
				})
				requireCognitoErrorCode(t, err, "InvalidParameterException")

				_, err = env.client.RevokeUserSession(t.Context(), &cognitoidpsdk.RevokeUserSessionInput{
					AccessToken: third.AccessToken, SessionId: aws.String(other),
					RevokeAssociatedSessions: types.RevokeAssociatedSessionsTypeLinked,
				})
				require.NoError(t, err)

				_, err = env.client.InitiateAuth(t.Context(), &cognitoidpsdk.InitiateAuthInput{
					ClientId: aws.String(env.clientID), AuthFlow: types.AuthFlowTypeRefreshTokenAuth,
					AuthParameters: map[string]string{"REFRESH_TOKEN": aws.ToString(second.RefreshToken)},
				})
				_ = err

				mine, err = env.client.ListUserSessions(t.Context(), &cognitoidpsdk.ListUserSessionsInput{
					AccessToken: third.AccessToken,
				})
				require.NoError(t, err)
				require.Len(t, mine.Sessions, 1)
				assert.True(t, aws.ToBool(mine.Sessions[0].IsCurrentSession))

				_, err = env.client.AdminRevokeUserSession(t.Context(), &cognitoidpsdk.AdminRevokeUserSessionInput{
					UserPoolId: aws.String(env.poolID), Username: aws.String("alice"), SessionId: aws.String(other),
				})
				requireCognitoErrorCode(t, err, "ResourceNotFoundException")

				_, err = env.client.AdminRevokeUserSession(t.Context(), &cognitoidpsdk.AdminRevokeUserSessionInput{
					UserPoolId: aws.String(env.poolID), Username: aws.String("alice"), SessionId: aws.String(current),
				})
				require.NoError(t, err)

				_, err = env.client.ListUserSessions(t.Context(), &cognitoidpsdk.ListUserSessionsInput{
					AccessToken: third.AccessToken,
				})
				requireCognitoErrorCode(t, err, "NotAuthorizedException")

				after, err := env.client.AdminListUserSessions(t.Context(), &cognitoidpsdk.AdminListUserSessionsInput{
					UserPoolId: aws.String(env.poolID), Username: aws.String("alice"),
				})
				require.NoError(t, err)
				assert.Empty(t, after.Sessions)
			},
		},
		{
			name: "validation",
			run: func(t *testing.T) {
				t.Helper()

				env := newSessionEnv(t, "")
				env.createUser(t, "alice")

				_, err := env.client.AdminRevokeUserSession(t.Context(), &cognitoidpsdk.AdminRevokeUserSessionInput{
					UserPoolId: aws.String(env.poolID), Username: aws.String("alice"), SessionId: aws.String("short"),
				})
				requireCognitoErrorCode(t, err, "InvalidParameterException")

				_, err = env.client.AdminRevokeUserSession(t.Context(), &cognitoidpsdk.AdminRevokeUserSessionInput{
					UserPoolId: aws.String(env.poolID), Username: aws.String("nobody"),
					SessionId: aws.String("tkn0000000000000000000000000"),
				})
				requireCognitoErrorCode(t, err, "UserNotFoundException")

				_, err = env.client.AdminRevokeUserSession(t.Context(), &cognitoidpsdk.AdminRevokeUserSessionInput{
					UserPoolId: aws.String(env.poolID), Username: aws.String("alice"),
					SessionId: aws.String("sso0000000000000000000000000"),
				})
				requireCognitoErrorCode(t, err, "ResourceNotFoundException")

				_, err = env.client.ListUserSessions(t.Context(), &cognitoidpsdk.ListUserSessionsInput{
					AccessToken: aws.String("not-a-token"),
				})
				requireCognitoErrorCode(t, err, "NotAuthorizedException")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.run(t)
		})
	}
}

func TestCIMDPolicy_RealClient(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T)
		name string
	}{
		{
			name: "lifecycle",
			run: func(t *testing.T) {
				t.Helper()

				env := newSessionEnv(t, "")
				ctx := t.Context()

				created, err := env.client.CreateCIMDPolicy(ctx, &cognitoidpsdk.CreateCIMDPolicyInput{
					UserPoolId: aws.String(env.poolID), ClientId: aws.String(env.clientID),
					PolicyName: aws.String("mcp"), URLPatterns: []string{"https://example.com/*"},
					CacheDuration: aws.Int32(86400),
				})
				require.NoError(t, err)

				pol := created.CIMDPolicy
				id := pol.CIMDPolicyId
				assert.Equal(t, "mcp", aws.ToString(pol.PolicyName))
				assert.Equal(t, env.clientID, aws.ToString(pol.ClientId))
				assert.Equal(t, []string{"https://example.com/*"}, pol.URLPatterns)
				assert.EqualValues(t, 86400, aws.ToInt32(pol.CacheDuration))
				assert.NotNil(t, pol.CreationDate)
				assert.NotNil(t, pol.LastModifiedDate)

				desc, err := env.client.DescribeCIMDPolicy(ctx, &cognitoidpsdk.DescribeCIMDPolicyInput{
					UserPoolId: aws.String(env.poolID), CIMDPolicyId: id,
				})
				require.NoError(t, err)
				assert.Equal(t, aws.ToString(id), aws.ToString(desc.CIMDPolicy.CIMDPolicyId))

				upd, err := env.client.UpdateCIMDPolicy(ctx, &cognitoidpsdk.UpdateCIMDPolicyInput{
					UserPoolId: aws.String(env.poolID), CIMDPolicyId: id, ClientId: aws.String(env.clientID),
					URLPatterns: []string{"https://a.example.com/*", "https://b.example.com/x"},
					PolicyName:  aws.String("renamed"),
				})
				require.NoError(t, err)
				assert.Equal(t, "renamed", aws.ToString(upd.CIMDPolicy.PolicyName))
				assert.Len(t, upd.CIMDPolicy.URLPatterns, 2)
				assert.EqualValues(t, 86400, aws.ToInt32(upd.CIMDPolicy.CacheDuration))

				listed, err := env.client.ListCIMDPolicies(
					ctx,
					&cognitoidpsdk.ListCIMDPoliciesInput{UserPoolId: aws.String(env.poolID)},
				)
				require.NoError(t, err)
				require.Len(t, listed.CIMDPolicies, 1)
				assert.Equal(t, "renamed", aws.ToString(listed.CIMDPolicies[0].PolicyName))

				_, err = env.client.DeleteUserPoolClient(ctx, &cognitoidpsdk.DeleteUserPoolClientInput{
					UserPoolId: aws.String(env.poolID), ClientId: aws.String(env.clientID),
				})
				require.NoError(t, err)

				desc, err = env.client.DescribeCIMDPolicy(ctx, &cognitoidpsdk.DescribeCIMDPolicyInput{
					UserPoolId: aws.String(env.poolID), CIMDPolicyId: id,
				})
				require.NoError(t, err)
				assert.Nil(t, desc.CIMDPolicy.ClientId, "ClientId is omitted once the app client is gone")

				_, err = env.client.DeleteCIMDPolicy(ctx, &cognitoidpsdk.DeleteCIMDPolicyInput{
					UserPoolId: aws.String(env.poolID), CIMDPolicyId: id,
				})
				require.NoError(t, err)

				_, err = env.client.DescribeCIMDPolicy(ctx, &cognitoidpsdk.DescribeCIMDPolicyInput{
					UserPoolId: aws.String(env.poolID), CIMDPolicyId: id,
				})
				requireCognitoErrorCode(t, err, "ResourceNotFoundException")
			},
		},
		{
			name: "validation",
			run: func(t *testing.T) {
				t.Helper()

				env := newSessionEnv(t, "")
				ctx := t.Context()

				base := cognitoidpsdk.CreateCIMDPolicyInput{
					UserPoolId: aws.String(env.poolID), ClientId: aws.String(env.clientID),
					PolicyName: aws.String("p"), URLPatterns: []string{"https://example.com/*"},
				}

				bad := base
				bad.URLPatterns = []string{"http://example.com/*"}
				_, err := env.client.CreateCIMDPolicy(ctx, &bad)
				requireCognitoErrorCode(t, err, "InvalidParameterException")

				bad = base
				bad.URLPatterns = []string{
					"https://a/*",
					"https://b/*",
					"https://c/*",
					"https://d/*",
					"https://e/*",
					"https://f/*",
				}
				_, err = env.client.CreateCIMDPolicy(ctx, &bad)
				requireCognitoErrorCode(t, err, "InvalidParameterException")

				bad = base
				bad.CacheDuration = aws.Int32(60)
				_, err = env.client.CreateCIMDPolicy(ctx, &bad)
				requireCognitoErrorCode(t, err, "InvalidParameterException")

				bad = base
				bad.ClientId = aws.String("missing")
				_, err = env.client.CreateCIMDPolicy(ctx, &bad)
				requireCognitoErrorCode(t, err, "ResourceNotFoundException")

				_, err = env.client.DeleteCIMDPolicy(ctx, &cognitoidpsdk.DeleteCIMDPolicyInput{
					UserPoolId: aws.String(env.poolID), CIMDPolicyId: aws.String("cimd-missing"),
				})
				requireCognitoErrorCode(t, err, "ResourceNotFoundException")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.run(t)
		})
	}
}
