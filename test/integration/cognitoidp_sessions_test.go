package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cognitoidpsdk "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	cognitotypes "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_CognitoIDP_SessionsAndCIMDPolicies drives session tracking,
// user sessions and CIMD policies through the real SDK.
func TestIntegration_CognitoIDP_SessionsAndCIMDPolicies(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	client := createCognitoIDPClient(t)
	ctx := t.Context()

	accessToken, poolID, username := signedInCognitoUserWithPool(t, client, func(poolID string) {
		_, err := client.SetUserPoolSessionConfiguration(
			t.Context(),
			&cognitoidpsdk.SetUserPoolSessionConfigurationInput{
				UserPoolId:          aws.String(poolID),
				UserSessionTracking: cognitotypes.UserSessionTrackingTypeEnabled,
				TokenSession:        &cognitotypes.UserPoolTokenSessionConfigType{MaxPerUser: aws.Int32(3)},
			},
		)
		require.NoError(t, err, "SetUserPoolSessionConfiguration should succeed")
	})

	cfg, err := client.GetUserPoolSessionConfiguration(ctx, &cognitoidpsdk.GetUserPoolSessionConfigurationInput{
		UserPoolId: aws.String(poolID),
	})
	require.NoError(t, err)
	assert.Equal(t, cognitotypes.UserSessionTrackingTypeEnabled, cfg.UserSessionTracking)
	assert.EqualValues(t, 3, aws.ToInt32(cfg.TokenSession.MaxPerUser))

	mine, err := client.ListUserSessions(
		ctx,
		&cognitoidpsdk.ListUserSessionsInput{AccessToken: aws.String(accessToken)},
	)
	require.NoError(t, err)
	require.Len(t, mine.Sessions, 1)
	assert.True(t, aws.ToBool(mine.Sessions[0].IsCurrentSession))

	admin, err := client.AdminListUserSessions(ctx, &cognitoidpsdk.AdminListUserSessionsInput{
		UserPoolId: aws.String(poolID), Username: aws.String(username),
	})
	require.NoError(t, err)
	require.Len(t, admin.Sessions, 1)

	_, err = client.RevokeUserSession(ctx, &cognitoidpsdk.RevokeUserSessionInput{
		AccessToken: aws.String(accessToken), SessionId: mine.Sessions[0].SessionId,
	})
	require.Error(t, err, "the calling session cannot be revoked")

	apps, err := client.ListUserPoolClients(ctx, &cognitoidpsdk.ListUserPoolClientsInput{
		UserPoolId: aws.String(poolID), MaxResults: aws.Int32(10),
	})
	require.NoError(t, err)
	require.NotEmpty(t, apps.UserPoolClients)

	clientID := apps.UserPoolClients[0].ClientId

	policy, err := client.CreateCIMDPolicy(ctx, &cognitoidpsdk.CreateCIMDPolicyInput{
		UserPoolId: aws.String(poolID), ClientId: clientID, PolicyName: aws.String("integ"),
		URLPatterns: []string{"https://example.com/*"},
	})
	require.NoError(t, err, "CreateCIMDPolicy should succeed")

	policies, err := client.ListCIMDPolicies(ctx, &cognitoidpsdk.ListCIMDPoliciesInput{UserPoolId: aws.String(poolID)})
	require.NoError(t, err)
	assert.Len(t, policies.CIMDPolicies, 1)

	_, err = client.DeleteCIMDPolicy(ctx, &cognitoidpsdk.DeleteCIMDPolicyInput{
		UserPoolId: aws.String(poolID), CIMDPolicyId: policy.CIMDPolicy.CIMDPolicyId,
	})
	require.NoError(t, err)
}
