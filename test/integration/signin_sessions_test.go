package integration_test

import (
	"context"
	"net/url"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	signinsdk "github.com/aws/aws-sdk-go-v2/service/signin"
	signintypes "github.com/aws/aws-sdk-go-v2/service/signin/types"
	smithyendpoints "github.com/aws/smithy-go/endpoints"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type signinEndpoint struct{}

func (signinEndpoint) ResolveEndpoint(
	_ context.Context, _ signinsdk.EndpointParameters,
) (smithyendpoints.Endpoint, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return smithyendpoints.Endpoint{}, err
	}

	return smithyendpoints.Endpoint{URI: *u}, nil
}

func createSigninClient(t *testing.T) *signinsdk.Client {
	t.Helper()

	cfg, err := config.LoadDefaultConfig(
		t.Context(),
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	return signinsdk.NewFromConfig(cfg, func(o *signinsdk.Options) {
		o.EndpointResolverV2 = signinEndpoint{}
	})
}

// TestIntegration_Signin_BearerTokenSessions drives bearer tokens, token exchange and session management
// through the real SDK.
func TestIntegration_Signin_BearerTokenSessions(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createSigninClient(t)

	bearer, err := client.CreateBearerToken(ctx, &signinsdk.CreateBearerTokenInput{
		GrantType: aws.String("client_credentials"), Resource: aws.String("ecr.amazonaws.com"),
		DurationSeconds: aws.Int32(900),
	})
	require.NoError(t, err)
	assert.Equal(t, "Bearer", aws.ToString(bearer.TokenType))

	exchanged, err := client.CreateOAuth2TokenWithTokenExchange(ctx, &signinsdk.CreateOAuth2TokenWithTokenExchangeInput{
		GrantType:        aws.String("urn:ietf:params:oauth:grant-type:token-exchange"),
		SubjectToken:     bearer.AccessToken,
		SubjectTokenType: aws.String("urn:ietf:params:oauth:token-type:jwt"),
		Resource:         aws.String("glue.amazonaws.com"),
	})
	require.NoError(t, err)
	assert.NotEmpty(t, aws.ToString(exchanged.AccessToken))

	intro, err := client.IntrospectOAuth2TokenWithIAM(ctx, &signinsdk.IntrospectOAuth2TokenWithIAMInput{
		Token: exchanged.AccessToken,
	})
	require.NoError(t, err)
	require.True(t, aws.ToBool(intro.Active))

	sessions, err := client.ListSessions(ctx, &signinsdk.ListSessionsInput{Status: signintypes.SessionStatusActive})
	require.NoError(t, err)

	var found *signintypes.Session

	for _, s := range sessions.Items {
		if aws.ToString(s.SessionArn) == aws.ToString(intro.SigninSession) {
			found = &s

			break
		}
	}

	require.NotNil(t, found)
	assert.Equal(t, "glue.amazonaws.com", aws.ToString(found.Resource))

	got, err := client.GetSession(ctx, &signinsdk.GetSessionInput{SessionArn: found.SessionArn})
	require.NoError(t, err)
	assert.Equal(t, signintypes.SessionStatusActive, got.Status)

	revoked, err := client.BatchRevokeSessions(ctx, &signinsdk.BatchRevokeSessionsInput{
		SessionArns: []string{aws.ToString(found.SessionArn)},
	})
	require.NoError(t, err)
	assert.Len(t, revoked.RevokedSessions, 1)
	assert.Empty(t, revoked.Errors)

	after, err := client.GetSession(ctx, &signinsdk.GetSessionInput{SessionArn: found.SessionArn})
	require.NoError(t, err)
	assert.Equal(t, signintypes.SessionStatusRevoked, after.Status)

	intro, err = client.IntrospectOAuth2TokenWithIAM(ctx, &signinsdk.IntrospectOAuth2TokenWithIAMInput{
		Token: exchanged.AccessToken,
	})
	require.NoError(t, err)
	assert.False(t, aws.ToBool(intro.Active))
}
