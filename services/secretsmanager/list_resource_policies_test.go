package secretsmanager_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	secretsmanagersdk "github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/secretsmanager"
)

const listPoliciesDoc = `{"Version":"2012-10-17","Statement":[{"Effect":"Allow",` +
	`"Principal":{"AWS":"arn:aws:iam::123456789012:root"},"Action":"secretsmanager:GetSecretValue","Resource":"*"}]}`

func TestListResourcePolicies(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T, c *secretsmanagersdk.Client)
		name string
	}{
		{name: "no policy", run: func(t *testing.T, c *secretsmanagersdk.Client) {
			t.Helper()

			out, err := c.ListResourcePolicies(t.Context(), &secretsmanagersdk.ListResourcePoliciesInput{
				SecretId: aws.String("s"),
			})
			require.NoError(t, err)
			assert.Empty(t, out.ResourcePolicies)
			assert.Nil(t, out.NextToken)
		}},
		{name: "default policy", run: func(t *testing.T, c *secretsmanagersdk.Client) {
			t.Helper()

			_, err := c.PutResourcePolicy(t.Context(), &secretsmanagersdk.PutResourcePolicyInput{
				SecretId: aws.String("s"), ResourcePolicy: aws.String(listPoliciesDoc),
			})
			require.NoError(t, err)

			out, err := c.ListResourcePolicies(t.Context(), &secretsmanagersdk.ListResourcePoliciesInput{
				SecretId: aws.String("s"), MaxResults: aws.Int32(1),
			})
			require.NoError(t, err)
			require.Len(t, out.ResourcePolicies, 1)
			assert.Equal(t, "default", aws.ToString(out.ResourcePolicies[0].PolicyName))
			assert.Nil(t, out.NextToken)

			_, err = c.DeleteResourcePolicy(t.Context(), &secretsmanagersdk.DeleteResourcePolicyInput{
				SecretId: aws.String("s"),
			})
			require.NoError(t, err)

			out, err = c.ListResourcePolicies(t.Context(), &secretsmanagersdk.ListResourcePoliciesInput{
				SecretId: aws.String("s"),
			})
			require.NoError(t, err)
			assert.Empty(t, out.ResourcePolicies)
		}},
		{name: "missing secret", run: func(t *testing.T, c *secretsmanagersdk.Client) {
			t.Helper()

			_, err := c.ListResourcePolicies(t.Context(), &secretsmanagersdk.ListResourcePoliciesInput{
				SecretId: aws.String("nope"),
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "ResourceNotFoundException")
		}},
		{name: "invalid max results", run: func(t *testing.T, c *secretsmanagersdk.Client) {
			t.Helper()

			_, err := c.ListResourcePolicies(t.Context(), &secretsmanagersdk.ListResourcePoliciesInput{
				SecretId: aws.String("s"), MaxResults: aws.Int32(101),
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "InvalidParameterException")
		}},
		{name: "invalid token", run: func(t *testing.T, c *secretsmanagersdk.Client) {
			t.Helper()

			_, err := c.ListResourcePolicies(t.Context(), &secretsmanagersdk.ListResourcePoliciesInput{
				SecretId: aws.String("s"), NextToken: aws.String("!!"),
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "InvalidNextTokenException")
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			backend := secretsmanager.NewInMemoryBackend()
			t.Cleanup(backend.StopRotationScheduler)
			c := newTestSecretsManagerClient(t, secretsmanager.NewHandler(backend))

			_, err := c.CreateSecret(t.Context(), &secretsmanagersdk.CreateSecretInput{
				Name: aws.String("s"), SecretString: aws.String("v"),
			})
			require.NoError(t, err)

			tc.run(t, c)
		})
	}
}

func TestListResourcePoliciesPersistence(t *testing.T) {
	t.Parallel()

	backend := secretsmanager.NewInMemoryBackend()
	t.Cleanup(backend.StopRotationScheduler)
	c := newTestSecretsManagerClient(t, secretsmanager.NewHandler(backend))

	_, err := c.CreateSecret(t.Context(), &secretsmanagersdk.CreateSecretInput{
		Name: aws.String("s"), SecretString: aws.String("v"),
	})
	require.NoError(t, err)

	_, err = c.PutResourcePolicy(t.Context(), &secretsmanagersdk.PutResourcePolicyInput{
		SecretId: aws.String("s"), ResourcePolicy: aws.String(listPoliciesDoc),
	})
	require.NoError(t, err)

	restored := secretsmanager.NewInMemoryBackend()
	t.Cleanup(restored.StopRotationScheduler)
	require.NoError(t, restored.Restore(t.Context(), backend.Snapshot(t.Context())))

	rc := newTestSecretsManagerClient(t, secretsmanager.NewHandler(restored))
	out, err := rc.ListResourcePolicies(t.Context(), &secretsmanagersdk.ListResourcePoliciesInput{
		SecretId: aws.String("s"),
	})
	require.NoError(t, err)
	require.Len(t, out.ResourcePolicies, 1)
}
