package sts_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	stssdk "github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/sts"
)

const scopedPolicy = `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"s3:GetObject","Resource":"*"}]}`

func assumeScopedBase(t *testing.T, b *sts.InMemoryBackend) *stssdk.Client {
	t.Helper()

	resp, err := b.AssumeRole(&sts.AssumeRoleInput{
		RoleArn:         "arn:aws:iam::123456789012:role/Scoped",
		RoleSessionName: "base",
		SourceIdentity:  "alice",
		DurationSeconds: 3600,
	})
	require.NoError(t, err)

	c := resp.AssumeRoleResult.Credentials

	return newDeepSTSClient(t, b, c.AccessKeyID, c.SecretAccessKey, c.SessionToken)
}

func scopedAPICode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func TestGetScopedCredentials(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T, c *stssdk.Client)
		name string
	}{
		{name: "policy scoped", run: func(t *testing.T, c *stssdk.Client) {
			t.Helper()

			out, err := c.GetScopedCredentials(t.Context(), &stssdk.GetScopedCredentialsInput{
				Policy: aws.String(scopedPolicy), ScopedSessionDescription: aws.String("why"),
			})
			require.NoError(t, err)
			assert.Equal(t, int32(1), aws.ToInt32(out.ScopedPoliciesCount))
			assert.Equal(t, "alice", aws.ToString(out.SourceIdentity))
			assert.Contains(t, aws.ToString(out.SessionInfo.Arn), "assumed-role/Scoped/base")
			assert.NotEmpty(t, aws.ToString(out.SessionInfo.ScopedSessionId))
			assert.Equal(t, int32(len(aws.ToString(out.Credentials.SessionToken))), aws.ToInt32(out.SessionTokenSize))
			assert.NotNil(t, out.Credentials.Expiration)

			id, err := c.GetCallerIdentity(t.Context(), &stssdk.GetCallerIdentityInput{})
			require.NoError(t, err)
			assert.Contains(t, aws.ToString(id.Arn), "assumed-role/Scoped/base")
		}},
		{name: "new credentials resolve", run: func(t *testing.T, c *stssdk.Client) {
			t.Helper()

			out, err := c.GetScopedCredentials(t.Context(), &stssdk.GetScopedCredentialsInput{
				DurationSeconds: aws.Int32(60),
			})
			require.NoError(t, err)
			assert.Equal(t, int32(0), aws.ToInt32(out.ScopedPoliciesCount))
			assert.NotEmpty(t, aws.ToString(out.Credentials.AccessKeyId))
		}},
		{name: "minimum token size", run: func(t *testing.T, c *stssdk.Client) {
			t.Helper()

			out, err := c.GetScopedCredentials(t.Context(), &stssdk.GetScopedCredentialsInput{
				DurationSeconds: aws.Int32(60), MinimumSessionTokenSize: aws.Int32(1024),
			})
			require.NoError(t, err)
			assert.GreaterOrEqual(t, len(aws.ToString(out.Credentials.SessionToken)), 1024)
			assert.Equal(t, int32(len(aws.ToString(out.Credentials.SessionToken))), aws.ToInt32(out.SessionTokenSize))
			assert.Positive(t, aws.ToInt32(out.SessionTokenUtilization))
		}},
		{name: "needs policy or duration", run: func(t *testing.T, c *stssdk.Client) {
			t.Helper()

			_, err := c.GetScopedCredentials(t.Context(), &stssdk.GetScopedCredentialsInput{})
			require.Error(t, err)
		}},
		{name: "malformed policy", run: func(t *testing.T, c *stssdk.Client) {
			t.Helper()

			_, err := c.GetScopedCredentials(t.Context(), &stssdk.GetScopedCredentialsInput{Policy: aws.String("{")})
			assert.Equal(t, "MalformedPolicyDocument", scopedAPICode(t, err))
		}},
		{name: "invalid ranges", run: func(t *testing.T, c *stssdk.Client) {
			t.Helper()

			for _, in := range []*stssdk.GetScopedCredentialsInput{
				{DurationSeconds: aws.Int32(129601)},
				{DurationSeconds: aws.Int32(60), MinimumSessionTokenSize: aws.Int32(4097)},
				{DurationSeconds: aws.Int32(60), ScopedSessionDescription: aws.String(string(make([]byte, 257)))},
			} {
				_, err := c.GetScopedCredentials(t.Context(), in)
				require.Error(t, err)
			}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.run(t, assumeScopedBase(t, sts.NewInMemoryBackend()))
		})
	}
}

func TestGetScopedCredentialsLayers(t *testing.T) {
	t.Parallel()

	b := sts.NewInMemoryBackend()
	base, err := b.AssumeRole(&sts.AssumeRoleInput{
		RoleArn: "arn:aws:iam::123456789012:role/Scoped", RoleSessionName: "base", DurationSeconds: 3600,
	})
	require.NoError(t, err)

	creds := base.AssumeRoleResult.Credentials

	for layer := int32(1); layer <= 3; layer++ {
		c := newDeepSTSClient(t, b, creds.AccessKeyID, creds.SecretAccessKey, creds.SessionToken)
		out, scopeErr := c.GetScopedCredentials(t.Context(), &stssdk.GetScopedCredentialsInput{
			Policy: aws.String(scopedPolicy),
		})
		require.NoError(t, scopeErr)
		assert.Equal(t, layer, aws.ToInt32(out.ScopedPoliciesCount))

		creds.AccessKeyID = aws.ToString(out.Credentials.AccessKeyId)
		creds.SecretAccessKey = aws.ToString(out.Credentials.SecretAccessKey)
		creds.SessionToken = aws.ToString(out.Credentials.SessionToken)
	}

	c := newDeepSTSClient(t, b, creds.AccessKeyID, creds.SecretAccessKey, creds.SessionToken)

	_, err = c.GetScopedCredentials(t.Context(), &stssdk.GetScopedCredentialsInput{Policy: aws.String(scopedPolicy)})
	assert.Equal(t, "AccessDenied", scopedAPICode(t, err))

	out, err := c.GetScopedCredentials(t.Context(), &stssdk.GetScopedCredentialsInput{DurationSeconds: aws.Int32(60)})
	require.NoError(t, err)
	assert.Equal(t, int32(3), aws.ToInt32(out.ScopedPoliciesCount))
}

func TestGetScopedCredentialsRejectsLongTermCredentials(t *testing.T) {
	t.Parallel()

	c := newDeepSTSClient(t, sts.NewInMemoryBackend(), "AKIAUSERKEY", "secret", "")
	_, err := c.GetScopedCredentials(t.Context(), &stssdk.GetScopedCredentialsInput{DurationSeconds: aws.Int32(60)})
	assert.Equal(t, "AccessDenied", scopedAPICode(t, err))
}

func TestGetScopedCredentialsPersistence(t *testing.T) {
	t.Parallel()

	b := sts.NewInMemoryBackend()
	c := assumeScopedBase(t, b)

	out, err := c.GetScopedCredentials(t.Context(), &stssdk.GetScopedCredentialsInput{Policy: aws.String(scopedPolicy)})
	require.NoError(t, err)

	restored := sts.NewInMemoryBackend()
	require.NoError(t, restored.Restore(t.Context(), b.Snapshot(t.Context())))

	sess := restored.LookupSession(
		aws.ToString(out.Credentials.AccessKeyId),
		aws.ToString(out.Credentials.SessionToken),
	)
	require.NotNil(t, sess)
	assert.Equal(t, 1, sess.ScopedPoliciesCount)
	assert.Equal(t, []string{scopedPolicy}, sess.ScopedPolicies)
}
