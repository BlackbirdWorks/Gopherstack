package iam_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	iamsdk "github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/iam"
)

const (
	wiTestAccount = "111122223333"
	wiOtherCA     = "11111111-2222-3333-4444-555555555555"
	wiCA          = "99999999-2222-3333-4444-555555555555"
)

type fakeOrgDirectory struct{ info iam.OrganizationInfo }

func (f fakeOrgDirectory) IAMOrganization() (iam.OrganizationInfo, bool) { return f.info, true }

func requireAPIError(t *testing.T, err error, code string) {
	t.Helper()

	require.Error(t, err)

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae)
	assert.Equal(t, code, ae.ErrorCode())
}

func wiX509(accountID, caID string) *types.WorkloadIdentityOutboundSignerConfigurationMemberX509 {
	return &types.WorkloadIdentityOutboundSignerConfigurationMemberX509{
		Value: types.WorkloadIdentityPrivateCa{
			AccountId:              aws.String(accountID),
			CertificateAuthorityId: aws.String(caID),
		},
	}
}

func newWIClient(t *testing.T) (*iamsdk.Client, *iam.InMemoryBackend) {
	t.Helper()

	be := iam.NewInMemoryBackend()

	return newTestIAMClient(t, iam.NewHandler(be)), be
}

func createWIProvider(t *testing.T, c *iamsdk.Client, name string) *iamsdk.CreateWorkloadIdentityProviderOutput {
	t.Helper()

	out, err := c.CreateWorkloadIdentityProvider(t.Context(), &iamsdk.CreateWorkloadIdentityProviderInput{
		ProviderName: aws.String(name),
		Scheme:       types.WorkloadIdentityProviderSchemeTypeNone,
	})
	require.NoError(t, err)

	return out
}

func TestWorkloadIdentityProvider(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T, c *iamsdk.Client)
		name string
	}{
		{name: "create", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			out, err := c.CreateWorkloadIdentityProvider(t.Context(), &iamsdk.CreateWorkloadIdentityProviderInput{
				ProviderName:           aws.String("spiffe-prov"),
				Scheme:                 types.WorkloadIdentityProviderSchemeTypeSpiffe,
				WorkloadIdentityDomain: aws.String("example.test"),
				Description:            aws.String("d"),
				Tags:                   []types.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
			})
			require.NoError(t, err)
			assert.Contains(t, aws.ToString(out.Arn), ":workload-identity-provider/spiffe-prov")
			assert.NotEmpty(t, aws.ToString(out.ProviderId))
			assert.Equal(t, types.WorkloadIdentityProviderScopeTypeAccount, out.ResourceScope)
			assert.Equal(t, "example.test", aws.ToString(out.WorkloadIdentityDomain))
			assert.Equal(t, "d", aws.ToString(out.Description))
			require.NotNil(t, out.OutboundSigners)
			assert.Len(t, out.OutboundSigners.Jwt, 2)
			assert.NotEmpty(t, aws.ToString(out.OutboundSigners.OidcIssuerUri))
			assert.NotEmpty(t, aws.ToString(out.OutboundSigners.BundleEndpointUrl))
			require.Len(t, out.Tags, 1)
			assert.NotNil(t, out.CreateDate)
		}},
		{name: "none scheme has no bundle", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			out := createWIProvider(t, c, "plain")
			assert.Nil(t, out.OutboundSigners.BundleEndpointUrl)
		}},
		{name: "spiffe needs domain", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			_, err := c.CreateWorkloadIdentityProvider(t.Context(), &iamsdk.CreateWorkloadIdentityProviderInput{
				ProviderName: aws.String("p"),
				Scheme:       types.WorkloadIdentityProviderSchemeTypeSpiffe,
			})
			requireAPIError(t, err, "InvalidInput")
		}},
		{name: "none rejects domain", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			_, err := c.CreateWorkloadIdentityProvider(t.Context(), &iamsdk.CreateWorkloadIdentityProviderInput{
				ProviderName:           aws.String("p"),
				Scheme:                 types.WorkloadIdentityProviderSchemeTypeNone,
				WorkloadIdentityDomain: aws.String("example.test"),
			})
			requireAPIError(t, err, "InvalidInput")
		}},
		{name: "duplicate", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			createWIProvider(t, c, "dup")
			_, err := c.CreateWorkloadIdentityProvider(t.Context(), &iamsdk.CreateWorkloadIdentityProviderInput{
				ProviderName: aws.String("dup"),
				Scheme:       types.WorkloadIdentityProviderSchemeTypeNone,
			})
			requireAPIError(t, err, "EntityAlreadyExists")
		}},
		{name: "get", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			created := createWIProvider(t, c, "getme")
			got, err := c.GetWorkloadIdentityProvider(t.Context(), &iamsdk.GetWorkloadIdentityProviderInput{
				WorkloadIdentityProviderArn: created.Arn,
			})
			require.NoError(t, err)
			assert.Equal(t, aws.ToString(created.ProviderId), aws.ToString(got.ProviderId))
			assert.Len(t, got.OutboundSigners.Jwt, 2)
		}},
		{name: "get missing", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			_, err := c.GetWorkloadIdentityProvider(t.Context(), &iamsdk.GetWorkloadIdentityProviderInput{
				WorkloadIdentityProviderArn: aws.String("arn:aws:iam::000000000000:workload-identity-provider/none"),
			})
			requireAPIError(t, err, "NoSuchEntity")
		}},
		{name: "list pages", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			for _, n := range []string{"a", "b", "c"} {
				createWIProvider(t, c, n)
			}

			first, err := c.ListWorkloadIdentityProviders(t.Context(), &iamsdk.ListWorkloadIdentityProvidersInput{
				MaxItems: aws.Int32(2),
			})
			require.NoError(t, err)
			assert.Len(t, first.WorkloadIdentityProviders, 2)
			assert.True(t, first.IsTruncated)
			require.NotNil(t, first.Marker)

			second, err := c.ListWorkloadIdentityProviders(t.Context(), &iamsdk.ListWorkloadIdentityProvidersInput{
				Marker: first.Marker,
			})
			require.NoError(t, err)
			assert.Len(t, second.WorkloadIdentityProviders, 1)
			assert.False(t, second.IsTruncated)
		}},
		{name: "delete and status", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			created := createWIProvider(t, c, "gone")
			del, err := c.DeleteWorkloadIdentityProvider(t.Context(), &iamsdk.DeleteWorkloadIdentityProviderInput{
				WorkloadIdentityProviderArn: created.Arn,
			})
			require.NoError(t, err)
			require.NotEmpty(t, aws.ToString(del.DeletionTaskId))

			st, err := c.GetWorkloadIdentityProviderDeletionStatus(t.Context(),
				&iamsdk.GetWorkloadIdentityProviderDeletionStatusInput{DeletionTaskId: del.DeletionTaskId})
			require.NoError(t, err)
			assert.Equal(t, types.DeletionTaskStatusTypeSucceeded, st.Status)
			assert.Equal(t, aws.ToString(created.Arn), aws.ToString(st.WorkloadIdentityProviderArn))

			_, err = c.GetWorkloadIdentityProvider(t.Context(), &iamsdk.GetWorkloadIdentityProviderInput{
				WorkloadIdentityProviderArn: created.Arn,
			})
			requireAPIError(t, err, "NoSuchEntity")
		}},
		{name: "delete missing", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			_, err := c.DeleteWorkloadIdentityProvider(t.Context(), &iamsdk.DeleteWorkloadIdentityProviderInput{
				WorkloadIdentityProviderArn: aws.String("arn:aws:iam::000000000000:workload-identity-provider/none"),
			})
			requireAPIError(t, err, "NoSuchEntity")
		}},
		{name: "status unknown task", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			_, err := c.GetWorkloadIdentityProviderDeletionStatus(t.Context(),
				&iamsdk.GetWorkloadIdentityProviderDeletionStatusInput{DeletionTaskId: aws.String("nope")})
			requireAPIError(t, err, "NoSuchEntity")
		}},
		{name: "delete blocked by template", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			p := createWIProvider(t, c, "blocked")
			_, err := c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
				Name:                        aws.String("t"),
				PathPattern:                 aws.String("ns/${sub}"),
				WorkloadIdentityProviderArn: p.Arn,
			})
			require.NoError(t, err)

			_, err = c.DeleteWorkloadIdentityProvider(t.Context(), &iamsdk.DeleteWorkloadIdentityProviderInput{
				WorkloadIdentityProviderArn: p.Arn,
			})
			requireAPIError(t, err, "DeleteConflict")
		}},
		{name: "resource policy", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			p := createWIProvider(t, c, "pol")
			_, err := c.GetWorkloadIdentityProviderResourcePolicy(t.Context(),
				&iamsdk.GetWorkloadIdentityProviderResourcePolicyInput{WorkloadIdentityProviderArn: p.Arn})
			requireAPIError(t, err, "NoSuchEntity")

			doc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":"*","Action":"iam:*","Resource":"*"}]}`
			_, err = c.PutWorkloadIdentityProviderResourcePolicy(t.Context(),
				&iamsdk.PutWorkloadIdentityProviderResourcePolicyInput{
					WorkloadIdentityProviderArn: p.Arn, PolicyDocument: aws.String(doc),
				})
			require.NoError(t, err)

			got, err := c.GetWorkloadIdentityProviderResourcePolicy(t.Context(),
				&iamsdk.GetWorkloadIdentityProviderResourcePolicyInput{WorkloadIdentityProviderArn: p.Arn})
			require.NoError(t, err)
			assert.Equal(t, aws.ToString(p.Arn), aws.ToString(got.Arn))
			assert.Contains(t, aws.ToString(got.PolicyDocument), "Statement")

			_, err = c.DeleteWorkloadIdentityProviderResourcePolicy(t.Context(),
				&iamsdk.DeleteWorkloadIdentityProviderResourcePolicyInput{WorkloadIdentityProviderArn: p.Arn})
			require.NoError(t, err)

			_, err = c.GetWorkloadIdentityProviderResourcePolicy(t.Context(),
				&iamsdk.GetWorkloadIdentityProviderResourcePolicyInput{WorkloadIdentityProviderArn: p.Arn})
			requireAPIError(t, err, "NoSuchEntity")
		}},
		{name: "resource policy malformed", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			p := createWIProvider(t, c, "badpol")
			_, err := c.PutWorkloadIdentityProviderResourcePolicy(t.Context(),
				&iamsdk.PutWorkloadIdentityProviderResourcePolicyInput{
					WorkloadIdentityProviderArn: p.Arn, PolicyDocument: aws.String("not json"),
				})
			requireAPIError(t, err, "MalformedPolicyDocument")
		}},
		{name: "tags", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			p := createWIProvider(t, c, "tagged")
			_, err := c.TagWorkloadIdentityProvider(t.Context(), &iamsdk.TagWorkloadIdentityProviderInput{
				WorkloadIdentityProviderArn: p.Arn,
				Tags: []types.Tag{
					{Key: aws.String("a"), Value: aws.String("1")},
					{Key: aws.String("b"), Value: aws.String("2")},
				},
			})
			require.NoError(t, err)

			_, err = c.TagWorkloadIdentityProvider(t.Context(), &iamsdk.TagWorkloadIdentityProviderInput{
				WorkloadIdentityProviderArn: p.Arn,
				Tags:                        []types.Tag{{Key: aws.String("A"), Value: aws.String("x")}},
			})
			requireAPIError(t, err, "InvalidInput")

			list, err := c.ListWorkloadIdentityProviderTags(t.Context(), &iamsdk.ListWorkloadIdentityProviderTagsInput{
				WorkloadIdentityProviderArn: p.Arn, MaxItems: aws.Int32(1),
			})
			require.NoError(t, err)
			require.Len(t, list.Tags, 1)
			assert.True(t, list.IsTruncated)
			assert.Equal(t, "a", aws.ToString(list.Tags[0].Key))

			_, err = c.UntagWorkloadIdentityProvider(t.Context(), &iamsdk.UntagWorkloadIdentityProviderInput{
				WorkloadIdentityProviderArn: p.Arn, TagKeys: []string{"a", "missing"},
			})
			require.NoError(t, err)

			list, err = c.ListWorkloadIdentityProviderTags(t.Context(), &iamsdk.ListWorkloadIdentityProviderTagsInput{
				WorkloadIdentityProviderArn: p.Arn,
			})
			require.NoError(t, err)
			require.Len(t, list.Tags, 1)
			assert.Equal(t, "b", aws.ToString(list.Tags[0].Key))
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, _ := newWIClient(t)
			tc.run(t, c)
		})
	}
}

func TestWorkloadIdentityOutboundSigners(t *testing.T) {
	t.Parallel()

	cases := []struct {
		run  func(t *testing.T, c *iamsdk.Client, providerArn *string)
		name string
	}{
		{name: "create and list", run: func(t *testing.T, c *iamsdk.Client, p *string) {
			t.Helper()

			_, err := c.CreateWorkloadIdentityProviderOutboundSigner(t.Context(),
				&iamsdk.CreateWorkloadIdentityProviderOutboundSignerInput{
					WorkloadIdentityProviderArn: p, OutboundSigner: wiX509(wiTestAccount, wiCA),
				})
			require.NoError(t, err)

			list, err := c.ListWorkloadIdentityProviderOutboundSigners(t.Context(),
				&iamsdk.ListWorkloadIdentityProviderOutboundSignersInput{WorkloadIdentityProviderArn: p})
			require.NoError(t, err)
			require.Len(t, list.OutboundSigners, 3)
			assert.Equal(t, types.WorkloadIdentityOutboundSignerTypeTypeJwt, list.OutboundSigners[0].SignerType)

			x := list.OutboundSigners[2]
			assert.Equal(t, types.WorkloadIdentityOutboundSignerTypeTypeX509, x.SignerType)
			assert.Equal(t, types.WorkloadIdentityOutboundSignerStatusTypeInTransition, x.Status)

			cfg, ok := x.Configuration.(*types.WorkloadIdentityOutboundSignerDetailConfigurationMemberX509)
			require.True(t, ok)
			assert.Equal(t, wiCA, aws.ToString(cfg.Value.CertificateAuthorityId))
			assert.Equal(t, wiTestAccount, aws.ToString(cfg.Value.AccountId))

			got, err := c.GetWorkloadIdentityProvider(t.Context(),
				&iamsdk.GetWorkloadIdentityProviderInput{WorkloadIdentityProviderArn: p})
			require.NoError(t, err)
			require.Len(t, got.OutboundSigners.X509, 1)
		}},
		{name: "slot taken", run: func(t *testing.T, c *iamsdk.Client, p *string) {
			t.Helper()

			in := &iamsdk.CreateWorkloadIdentityProviderOutboundSignerInput{
				WorkloadIdentityProviderArn: p, OutboundSigner: wiX509(wiTestAccount, wiCA),
			}
			_, err := c.CreateWorkloadIdentityProviderOutboundSigner(t.Context(), in)
			require.NoError(t, err)

			in.OutboundSigner = wiX509(wiTestAccount, wiOtherCA)
			_, err = c.CreateWorkloadIdentityProviderOutboundSigner(t.Context(), in)
			requireAPIError(t, err, "EntityAlreadyExists")
		}},
		{name: "bad account", run: func(t *testing.T, c *iamsdk.Client, p *string) {
			t.Helper()

			_, err := c.CreateWorkloadIdentityProviderOutboundSigner(t.Context(),
				&iamsdk.CreateWorkloadIdentityProviderOutboundSignerInput{
					WorkloadIdentityProviderArn: p, OutboundSigner: wiX509("12", wiCA),
				})
			requireAPIError(t, err, "InvalidInput")
		}},
		{name: "delete needs disable", run: func(t *testing.T, c *iamsdk.Client, p *string) {
			t.Helper()

			_, err := c.CreateWorkloadIdentityProviderOutboundSigner(t.Context(),
				&iamsdk.CreateWorkloadIdentityProviderOutboundSignerInput{
					WorkloadIdentityProviderArn: p, OutboundSigner: wiX509(wiTestAccount, wiCA),
				})
			require.NoError(t, err)

			del := &iamsdk.DeleteWorkloadIdentityProviderOutboundSignerInput{
				WorkloadIdentityProviderArn: p, OutboundSigner: wiX509(wiTestAccount, wiCA),
			}
			_, err = c.DeleteWorkloadIdentityProviderOutboundSigner(t.Context(), del)
			requireAPIError(t, err, "InvalidInput")

			_, err = c.DisableWorkloadIdentityProviderOutboundSigner(t.Context(),
				&iamsdk.DisableWorkloadIdentityProviderOutboundSignerInput{
					WorkloadIdentityProviderArn: p, SignerType: types.WorkloadIdentityOutboundSignerTypeTypeX509,
				})
			require.NoError(t, err)

			out, err := c.DeleteWorkloadIdentityProviderOutboundSigner(t.Context(), del)
			require.NoError(t, err)
			assert.Equal(t, types.WorkloadIdentityOutboundSignerDeletionStatusTypeSucceeded, out.Status)
			assert.Equal(t, aws.ToString(p), aws.ToString(out.WorkloadIdentityProviderArn))
			_, ok := out.OutboundSigner.(*types.WorkloadIdentityOutboundSignerConfigurationMemberX509)
			assert.True(t, ok)

			_, err = c.DeleteWorkloadIdentityProviderOutboundSigner(t.Context(), del)
			requireAPIError(t, err, "NoSuchEntity")
		}},
		{name: "disable then enable", run: func(t *testing.T, c *iamsdk.Client, p *string) {
			t.Helper()

			_, err := c.CreateWorkloadIdentityProviderOutboundSigner(t.Context(),
				&iamsdk.CreateWorkloadIdentityProviderOutboundSignerInput{
					WorkloadIdentityProviderArn: p, OutboundSigner: wiX509(wiTestAccount, wiCA),
				})
			require.NoError(t, err)

			_, err = c.DisableWorkloadIdentityProviderOutboundSigner(t.Context(),
				&iamsdk.DisableWorkloadIdentityProviderOutboundSignerInput{
					WorkloadIdentityProviderArn: p, SignerType: types.WorkloadIdentityOutboundSignerTypeTypeX509,
				})
			require.NoError(t, err)

			list, err := c.ListWorkloadIdentityProviderOutboundSigners(t.Context(),
				&iamsdk.ListWorkloadIdentityProviderOutboundSignersInput{WorkloadIdentityProviderArn: p})
			require.NoError(t, err)
			assert.Equal(t, types.WorkloadIdentityOutboundSignerStatusTypeValidating, list.OutboundSigners[2].Status)
			assert.NotNil(t, list.OutboundSigners[2].EndSigningTime)
			assert.NotNil(t, list.OutboundSigners[2].DiscoveryExpirationTime)

			_, err = c.EnableWorkloadIdentityProviderOutboundSigner(t.Context(),
				&iamsdk.EnableWorkloadIdentityProviderOutboundSignerInput{
					WorkloadIdentityProviderArn: p, SignerType: types.WorkloadIdentityOutboundSignerTypeTypeX509,
				})
			require.NoError(t, err)

			list, err = c.ListWorkloadIdentityProviderOutboundSigners(t.Context(),
				&iamsdk.ListWorkloadIdentityProviderOutboundSignersInput{WorkloadIdentityProviderArn: p})
			require.NoError(t, err)
			assert.Equal(t, types.WorkloadIdentityOutboundSignerStatusTypeInTransition, list.OutboundSigners[2].Status)
			assert.Nil(t, list.OutboundSigners[2].EndSigningTime)
		}},
		{name: "jwt disable rejected", run: func(t *testing.T, c *iamsdk.Client, p *string) {
			t.Helper()

			_, err := c.DisableWorkloadIdentityProviderOutboundSigner(t.Context(),
				&iamsdk.DisableWorkloadIdentityProviderOutboundSignerInput{
					WorkloadIdentityProviderArn: p, SignerType: types.WorkloadIdentityOutboundSignerTypeTypeJwt,
				})
			requireAPIError(t, err, "InvalidInput")
		}},
		{name: "update without signer", run: func(t *testing.T, c *iamsdk.Client, p *string) {
			t.Helper()

			_, err := c.UpdateWorkloadIdentityProviderOutboundSigner(t.Context(),
				&iamsdk.UpdateWorkloadIdentityProviderOutboundSignerInput{
					WorkloadIdentityProviderArn: p, OutboundSigner: wiX509(wiTestAccount, wiCA),
				})
			requireAPIError(t, err, "NoSuchEntity")
		}},
		{name: "update rotates", run: func(t *testing.T, c *iamsdk.Client, p *string) {
			t.Helper()

			_, err := c.CreateWorkloadIdentityProviderOutboundSigner(t.Context(),
				&iamsdk.CreateWorkloadIdentityProviderOutboundSignerInput{
					WorkloadIdentityProviderArn: p, OutboundSigner: wiX509(wiTestAccount, wiCA),
				})
			require.NoError(t, err)

			_, err = c.UpdateWorkloadIdentityProviderOutboundSigner(t.Context(),
				&iamsdk.UpdateWorkloadIdentityProviderOutboundSignerInput{
					WorkloadIdentityProviderArn: p, OutboundSigner: wiX509(wiTestAccount, wiOtherCA),
				})
			require.NoError(t, err)

			list, err := c.ListWorkloadIdentityProviderOutboundSigners(t.Context(),
				&iamsdk.ListWorkloadIdentityProviderOutboundSignersInput{
					WorkloadIdentityProviderArn: p, MaxItems: aws.Int32(2),
				})
			require.NoError(t, err)
			assert.True(t, list.IsTruncated)
			assert.Len(t, list.OutboundSigners, 2)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, _ := newWIClient(t)
			p := createWIProvider(t, c, "signed")
			tc.run(t, c, p.Arn)
		})
	}
}

func TestWorkloadIdentityTemplate(t *testing.T) {
	t.Parallel()

	policy := `{"principals":["eks.amazonaws.com"]}`

	cases := []struct {
		run  func(t *testing.T, c *iamsdk.Client, be *iam.InMemoryBackend, providerArn *string)
		name string
	}{
		{name: "create get delete", run: func(t *testing.T, c *iamsdk.Client, _ *iam.InMemoryBackend, p *string) {
			t.Helper()

			out, err := c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
				Name:                        aws.String("tpl"),
				PathPattern:                 aws.String("ns/${sub}"),
				PathPrefix:                  aws.String("a/b"),
				Description:                 aws.String("d"),
				AttestationPolicy:           aws.String(policy),
				WorkloadIdentityProviderArn: p,
				Tags:                        []types.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
			})
			require.NoError(t, err)
			assert.Contains(t, aws.ToString(out.Arn), ":workload-identity-template/signed/tpl")
			assert.Equal(t, policy, aws.ToString(out.AttestationPolicy))
			assert.NotEmpty(t, aws.ToString(out.TemplateId))

			got, err := c.GetWorkloadIdentityTemplate(t.Context(),
				&iamsdk.GetWorkloadIdentityTemplateInput{WorkloadIdentityTemplateArn: out.Arn})
			require.NoError(t, err)
			assert.Equal(t, "a/b", aws.ToString(got.PathPrefix))
			assert.Equal(t, aws.ToString(p), aws.ToString(got.WorkloadIdentityProviderArn))
			require.Len(t, got.Tags, 1)

			_, err = c.DeleteWorkloadIdentityTemplate(t.Context(),
				&iamsdk.DeleteWorkloadIdentityTemplateInput{WorkloadIdentityTemplateArn: out.Arn})
			require.NoError(t, err)

			_, err = c.GetWorkloadIdentityTemplate(t.Context(),
				&iamsdk.GetWorkloadIdentityTemplateInput{WorkloadIdentityTemplateArn: out.Arn})
			requireAPIError(t, err, "NoSuchEntity")
		}},
		{name: "duplicate", run: func(t *testing.T, c *iamsdk.Client, _ *iam.InMemoryBackend, p *string) {
			t.Helper()

			in := &iamsdk.CreateWorkloadIdentityTemplateInput{
				Name: aws.String("dup"), PathPattern: aws.String("x"), WorkloadIdentityProviderArn: p,
			}
			_, err := c.CreateWorkloadIdentityTemplate(t.Context(), in)
			require.NoError(t, err)

			_, err = c.CreateWorkloadIdentityTemplate(t.Context(), in)
			requireAPIError(t, err, "EntityAlreadyExists")
		}},
		{name: "unknown provider", run: func(t *testing.T, c *iamsdk.Client, _ *iam.InMemoryBackend, _ *string) {
			t.Helper()

			_, err := c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
				Name: aws.String("t"), PathPattern: aws.String("x"),
				WorkloadIdentityProviderArn: aws.String("arn:aws:iam::000000000000:workload-identity-provider/none"),
			})
			requireAPIError(t, err, "NoSuchEntity")
		}},
		{name: "bad prefix", run: func(t *testing.T, c *iamsdk.Client, _ *iam.InMemoryBackend, p *string) {
			t.Helper()

			_, err := c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
				Name: aws.String("t"), PathPattern: aws.String("x"), PathPrefix: aws.String("/lead"),
				WorkloadIdentityProviderArn: p,
			})
			requireAPIError(t, err, "InvalidInput")
		}},
		{
			name: "organization scope disabled",
			run: func(t *testing.T, c *iamsdk.Client, _ *iam.InMemoryBackend, p *string) {
				t.Helper()

				_, err := c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
					Name: aws.String("t"), PathPattern: aws.String("x"), WorkloadIdentityProviderArn: p,
					ResourceScope: types.WorkloadIdentityResourceScopeTypeOrganization,
				})
				requireAPIError(t, err, "InvalidInput")
			},
		},
		{name: "attestation policy", run: func(t *testing.T, c *iamsdk.Client, _ *iam.InMemoryBackend, p *string) {
			t.Helper()

			out, err := c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
				Name: aws.String("t"), PathPattern: aws.String("x"), WorkloadIdentityProviderArn: p,
			})
			require.NoError(t, err)

			_, err = c.GetWorkloadIdentityTemplateAttestationPolicy(t.Context(),
				&iamsdk.GetWorkloadIdentityTemplateAttestationPolicyInput{WorkloadIdentityTemplateArn: out.Arn})
			requireAPIError(t, err, "NoSuchEntity")

			_, err = c.DeleteWorkloadIdentityTemplateAttestationPolicy(t.Context(),
				&iamsdk.DeleteWorkloadIdentityTemplateAttestationPolicyInput{WorkloadIdentityTemplateArn: out.Arn})
			requireAPIError(t, err, "NoSuchEntity")

			_, err = c.PutWorkloadIdentityTemplateAttestationPolicy(t.Context(),
				&iamsdk.PutWorkloadIdentityTemplateAttestationPolicyInput{
					WorkloadIdentityTemplateArn: out.Arn, AttestationPolicy: aws.String(policy),
				})
			require.NoError(t, err)

			got, err := c.GetWorkloadIdentityTemplateAttestationPolicy(t.Context(),
				&iamsdk.GetWorkloadIdentityTemplateAttestationPolicyInput{WorkloadIdentityTemplateArn: out.Arn})
			require.NoError(t, err)
			assert.Equal(t, policy, aws.ToString(got.AttestationPolicy))

			_, err = c.DeleteWorkloadIdentityTemplateAttestationPolicy(t.Context(),
				&iamsdk.DeleteWorkloadIdentityTemplateAttestationPolicyInput{WorkloadIdentityTemplateArn: out.Arn})
			require.NoError(t, err)
		}},
		{name: "list and filter", run: func(t *testing.T, c *iamsdk.Client, _ *iam.InMemoryBackend, p *string) {
			t.Helper()

			for name, pol := range map[string]string{"eks": policy, "other": `{"principals":["ec2.amazonaws.com"]}`} {
				_, err := c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
					Name: aws.String(name), PathPattern: aws.String("x"), WorkloadIdentityProviderArn: p,
					AttestationPolicy: aws.String(pol),
				})
				require.NoError(t, err)
			}

			all, err := c.ListWorkloadIdentityTemplates(t.Context(),
				&iamsdk.ListWorkloadIdentityTemplatesInput{WorkloadIdentityProviderArn: p})
			require.NoError(t, err)
			assert.Len(t, all.WorkloadIdentityTemplates, 2)

			filtered, err := c.ListWorkloadIdentityTemplates(t.Context(), &iamsdk.ListWorkloadIdentityTemplatesInput{
				WorkloadIdentityProviderArn: p, Filter: aws.String(`service_principal = "eks.amazonaws.com"`),
			})
			require.NoError(t, err)
			require.Len(t, filtered.WorkloadIdentityTemplates, 1)
			assert.Equal(t, "eks", aws.ToString(filtered.WorkloadIdentityTemplates[0].Name))

			_, err = c.ListWorkloadIdentityTemplates(t.Context(), &iamsdk.ListWorkloadIdentityTemplatesInput{
				WorkloadIdentityProviderArn: p, Filter: aws.String(`service_principal = "not a principal"`),
			})
			requireAPIError(t, err, "InvalidInput")
		}},
		{name: "tags", run: func(t *testing.T, c *iamsdk.Client, _ *iam.InMemoryBackend, p *string) {
			t.Helper()

			out, err := c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
				Name: aws.String("t"), PathPattern: aws.String("x"), WorkloadIdentityProviderArn: p,
			})
			require.NoError(t, err)

			_, err = c.TagWorkloadIdentityTemplate(t.Context(), &iamsdk.TagWorkloadIdentityTemplateInput{
				WorkloadIdentityTemplateArn: out.Arn,
				Tags:                        []types.Tag{{Key: aws.String("a"), Value: aws.String("1")}},
			})
			require.NoError(t, err)

			list, err := c.ListWorkloadIdentityTemplateTags(t.Context(),
				&iamsdk.ListWorkloadIdentityTemplateTagsInput{WorkloadIdentityTemplateArn: out.Arn})
			require.NoError(t, err)
			require.Len(t, list.Tags, 1)

			_, err = c.UntagWorkloadIdentityTemplate(t.Context(), &iamsdk.UntagWorkloadIdentityTemplateInput{
				WorkloadIdentityTemplateArn: out.Arn, TagKeys: []string{"a"},
			})
			require.NoError(t, err)

			list, err = c.ListWorkloadIdentityTemplateTags(t.Context(),
				&iamsdk.ListWorkloadIdentityTemplateTagsInput{WorkloadIdentityTemplateArn: out.Arn})
			require.NoError(t, err)
			assert.Empty(t, list.Tags)
		}},
		{name: "definition mode", run: func(t *testing.T, c *iamsdk.Client, be *iam.InMemoryBackend, p *string) {
			t.Helper()

			const defArn = "arn:aws:iam::aws:workload-identity-template-definition/eks"

			be.AddWorkloadIdentityTemplateDefinitionInternal(iam.WorkloadIdentityTemplateDefinition{
				Arn: defArn, Name: "eks-@{cluster}", ProviderArn: aws.ToString(p),
				PathPattern: "eks/@{cluster}/${sub}", AttestationPolicy: policy, Parameters: []string{"cluster"},
			})

			out, err := c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
				TemplateDefinition: &types.WorkloadIdentityTemplateDefinitionType{
					TemplateDefinitionArn: aws.String(defArn),
					ReplacementValues: map[string]types.WorkloadIdentityReplacementValueEntry{
						"cluster": {Values: []string{"prod"}},
					},
				},
			})
			require.NoError(t, err)
			assert.Equal(t, "eks-prod", aws.ToString(out.Name))
			assert.Equal(t, "eks/prod/${sub}", aws.ToString(out.PathPattern))

			_, err = c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
				TemplateDefinition: &types.WorkloadIdentityTemplateDefinitionType{
					TemplateDefinitionArn: aws.String(defArn),
				},
			})
			requireAPIError(t, err, "InvalidInput")

			_, err = c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
				TemplateDefinition: &types.WorkloadIdentityTemplateDefinitionType{
					TemplateDefinitionArn: aws.String("arn:aws:iam::aws:workload-identity-template-definition/none"),
				},
			})
			requireAPIError(t, err, "NoSuchEntity")

			_, err = c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
				Name: aws.String("n"),
				TemplateDefinition: &types.WorkloadIdentityTemplateDefinitionType{
					TemplateDefinitionArn: aws.String(defArn),
				},
			})
			requireAPIError(t, err, "InvalidInput")
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, be := newWIClient(t)
			p := createWIProvider(t, c, "signed")
			tc.run(t, c, be, p.Arn)
		})
	}
}

func TestOrganizationLevelResources(t *testing.T) {
	t.Parallel()

	org := func(mut func(*iam.OrganizationInfo)) *iam.OrganizationInfo {
		info := iam.OrganizationInfo{
			ID: "o-abcdefghij", ManagementAccountID: iam.IAMAccountID, FeatureSet: "ALL", IAMTrustedAccess: true,
		}
		if mut != nil {
			mut(&info)
		}

		return &info
	}

	cases := []struct {
		run  func(t *testing.T, c *iamsdk.Client)
		info *iam.OrganizationInfo
		name string
	}{
		{name: "no organization", run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			_, err := c.EnableOrganizationLevelResources(t.Context(), &iamsdk.EnableOrganizationLevelResourcesInput{})
			requireAPIError(t, err, "OrganizationNotFound")
		}},
		{name: "not management", info: org(func(i *iam.OrganizationInfo) { i.ManagementAccountID = wiTestAccount }),
			run: func(t *testing.T, c *iamsdk.Client) {
				t.Helper()

				_, err := c.EnableOrganizationLevelResources(
					t.Context(),
					&iamsdk.EnableOrganizationLevelResourcesInput{},
				)
				requireAPIError(t, err, "CallerIsNotManagementAccount")
			}},
		{
			name: "consolidated billing",
			info: org(func(i *iam.OrganizationInfo) { i.FeatureSet = "CONSOLIDATED_BILLING" }),
			run: func(t *testing.T, c *iamsdk.Client) {
				t.Helper()

				_, err := c.EnableOrganizationLevelResources(
					t.Context(),
					&iamsdk.EnableOrganizationLevelResourcesInput{},
				)
				requireAPIError(t, err, "OrganizationNotInAllFeaturesMode")
			},
		},
		{name: "no trusted access", info: org(func(i *iam.OrganizationInfo) { i.IAMTrustedAccess = false }),
			run: func(t *testing.T, c *iamsdk.Client) {
				t.Helper()

				_, err := c.EnableOrganizationLevelResources(
					t.Context(),
					&iamsdk.EnableOrganizationLevelResourcesInput{},
				)
				requireAPIError(t, err, "ServiceAccessNotEnabled")
			}},
		{name: "enable disable", info: org(nil), run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			_, err := c.DisableOrganizationLevelResources(t.Context(), &iamsdk.DisableOrganizationLevelResourcesInput{})
			requireAPIError(t, err, "FeatureDisabled")

			out, err := c.EnableOrganizationLevelResources(t.Context(), &iamsdk.EnableOrganizationLevelResourcesInput{})
			require.NoError(t, err)
			assert.Equal(t, "o-abcdefghij", aws.ToString(out.OrganizationId))
			assert.Equal(t, []types.FeatureType{types.FeatureTypeOrganizationIamResources}, out.EnabledFeatures)

			_, err = c.EnableOrganizationLevelResources(t.Context(), &iamsdk.EnableOrganizationLevelResourcesInput{})
			requireAPIError(t, err, "FeatureEnabled")

			dis, err := c.DisableOrganizationLevelResources(
				t.Context(),
				&iamsdk.DisableOrganizationLevelResourcesInput{},
			)
			require.NoError(t, err)
			assert.Empty(t, dis.EnabledFeatures)
		}},
		{name: "organization providers", info: org(nil), run: func(t *testing.T, c *iamsdk.Client) {
			t.Helper()

			create := &iamsdk.CreateWorkloadIdentityProviderInput{
				ProviderName:  aws.String("org-prov"),
				Scheme:        types.WorkloadIdentityProviderSchemeTypeNone,
				ResourceScope: types.WorkloadIdentityProviderScopeTypeOrganization,
			}
			_, err := c.CreateWorkloadIdentityProvider(t.Context(), create)
			requireAPIError(t, err, "FeatureDisabled")

			_, err = c.EnableOrganizationLevelResources(t.Context(), &iamsdk.EnableOrganizationLevelResourcesInput{})
			require.NoError(t, err)

			p, err := c.CreateWorkloadIdentityProvider(t.Context(), create)
			require.NoError(t, err)
			assert.Equal(t, types.WorkloadIdentityProviderScopeTypeOrganization, p.ResourceScope)

			_, err = c.CreateWorkloadIdentityProvider(t.Context(), create)
			requireAPIError(t, err, "EntityAlreadyExists")

			acct, err := c.ListWorkloadIdentityProviders(t.Context(), &iamsdk.ListWorkloadIdentityProvidersInput{})
			require.NoError(t, err)
			assert.Empty(t, acct.WorkloadIdentityProviders)

			orgList, err := c.ListWorkloadIdentityProviders(t.Context(), &iamsdk.ListWorkloadIdentityProvidersInput{
				ResourceScope: types.WorkloadIdentityProviderScopeTypeOrganization,
			})
			require.NoError(t, err)
			assert.Len(t, orgList.WorkloadIdentityProviders, 1)

			tpl, err := c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
				Name: aws.String("t"), PathPattern: aws.String("x"), WorkloadIdentityProviderArn: p.Arn,
				ResourceScope: types.WorkloadIdentityResourceScopeTypeOrganization,
			})
			require.NoError(t, err)

			_, err = c.DisableOrganizationLevelResources(t.Context(), &iamsdk.DisableOrganizationLevelResourcesInput{})
			requireAPIError(t, err, "OrganizationLevelResourcesExist")

			_, err = c.DeleteWorkloadIdentityTemplate(t.Context(),
				&iamsdk.DeleteWorkloadIdentityTemplateInput{WorkloadIdentityTemplateArn: tpl.Arn})
			require.NoError(t, err)

			_, err = c.DeleteWorkloadIdentityProvider(t.Context(),
				&iamsdk.DeleteWorkloadIdentityProviderInput{WorkloadIdentityProviderArn: p.Arn})
			require.NoError(t, err)

			_, err = c.DisableOrganizationLevelResources(t.Context(), &iamsdk.DisableOrganizationLevelResourcesInput{})
			require.NoError(t, err)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, be := newWIClient(t)
			if tc.info != nil {
				be.SetOrganizationDirectory(fakeOrgDirectory{info: *tc.info})
			}

			tc.run(t, c)
		})
	}
}

func TestWorkloadIdentityPersistence(t *testing.T) {
	t.Parallel()

	c, be := newWIClient(t)
	be.SetOrganizationDirectory(fakeOrgDirectory{info: iam.OrganizationInfo{
		ID: "o-abcdefghij", ManagementAccountID: iam.IAMAccountID, FeatureSet: "ALL", IAMTrustedAccess: true,
	}})

	_, err := c.EnableOrganizationLevelResources(t.Context(), &iamsdk.EnableOrganizationLevelResourcesInput{})
	require.NoError(t, err)

	p := createWIProvider(t, c, "persisted")
	_, err = c.CreateWorkloadIdentityProviderOutboundSigner(t.Context(),
		&iamsdk.CreateWorkloadIdentityProviderOutboundSignerInput{
			WorkloadIdentityProviderArn: p.Arn, OutboundSigner: wiX509(wiTestAccount, wiCA),
		})
	require.NoError(t, err)

	tpl, err := c.CreateWorkloadIdentityTemplate(t.Context(), &iamsdk.CreateWorkloadIdentityTemplateInput{
		Name: aws.String("t"), PathPattern: aws.String("x"), WorkloadIdentityProviderArn: p.Arn,
		AttestationPolicy: aws.String("policy"),
	})
	require.NoError(t, err)

	snap := be.Snapshot(t.Context())
	require.NotEmpty(t, snap)

	restored := iam.NewInMemoryBackend()
	require.NoError(t, restored.Restore(t.Context(), snap))

	rc := newTestIAMClient(t, iam.NewHandler(restored))

	got, err := rc.GetWorkloadIdentityProvider(t.Context(),
		&iamsdk.GetWorkloadIdentityProviderInput{WorkloadIdentityProviderArn: p.Arn})
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(p.ProviderId), aws.ToString(got.ProviderId))
	assert.Len(t, got.OutboundSigners.X509, 1)

	pol, err := rc.GetWorkloadIdentityTemplateAttestationPolicy(t.Context(),
		&iamsdk.GetWorkloadIdentityTemplateAttestationPolicyInput{WorkloadIdentityTemplateArn: tpl.Arn})
	require.NoError(t, err)
	assert.Equal(t, "policy", aws.ToString(pol.AttestationPolicy))

	restored.SetOrganizationDirectory(fakeOrgDirectory{info: iam.OrganizationInfo{
		ID: "o-abcdefghij", ManagementAccountID: iam.IAMAccountID, FeatureSet: "ALL", IAMTrustedAccess: true,
	}})

	_, err = rc.EnableOrganizationLevelResources(t.Context(), &iamsdk.EnableOrganizationLevelResourcesInput{})
	requireAPIError(t, err, "FeatureEnabled")
}

func TestUpdateOpenIDConnectProvider(t *testing.T) {
	t.Parallel()

	const icArn = "arn:aws:sso:::instance/ssoins-1234567890abcdef"

	ctxProvider := &types.ContextProvider{
		SubjectSourceKey:     aws.String("sub"),
		SubjectTypeSourceKey: aws.String("typ"),
		SubjectTypeValue:     aws.String("user"),
		KeyDefinitionList: []types.ContextProviderKeyDefinition{
			{SourceKey: aws.String("a"), TargetKey: aws.String("b")},
		},
	}

	cases := []struct {
		run  func(t *testing.T, c *iamsdk.Client, providerArn *string)
		name string
	}{
		{name: "set and get", run: func(t *testing.T, c *iamsdk.Client, p *string) {
			t.Helper()

			_, err := c.UpdateOpenIDConnectProvider(t.Context(), &iamsdk.UpdateOpenIDConnectProviderInput{
				OpenIDConnectProviderArn: p, ContextProvider: ctxProvider,
			})
			require.NoError(t, err)

			got, err := c.GetOpenIDConnectProvider(t.Context(),
				&iamsdk.GetOpenIDConnectProviderInput{OpenIDConnectProviderArn: p})
			require.NoError(t, err)
			require.NotNil(t, got.ContextProvider)
			assert.Equal(t, "sub", aws.ToString(got.ContextProvider.SubjectSourceKey))
			assert.Equal(t, "user", aws.ToString(got.ContextProvider.SubjectTypeValue))
			require.Len(t, got.ContextProvider.KeyDefinitionList, 1)
			assert.Equal(t, "b", aws.ToString(got.ContextProvider.KeyDefinitionList[0].TargetKey))
		}},
		{name: "identity center", run: func(t *testing.T, c *iamsdk.Client, p *string) {
			t.Helper()

			_, err := c.UpdateOpenIDConnectProvider(t.Context(), &iamsdk.UpdateOpenIDConnectProviderInput{
				OpenIDConnectProviderArn: p, IdentityCenterInstanceArn: aws.String(icArn),
			})
			requireAPIError(t, err, "InvalidInput")

			_, err = c.UpdateOpenIDConnectProvider(t.Context(), &iamsdk.UpdateOpenIDConnectProviderInput{
				OpenIDConnectProviderArn: p, ContextProvider: ctxProvider,
			})
			require.NoError(t, err)

			_, err = c.UpdateOpenIDConnectProvider(t.Context(), &iamsdk.UpdateOpenIDConnectProviderInput{
				OpenIDConnectProviderArn: p, IdentityCenterInstanceArn: aws.String(icArn),
			})
			require.NoError(t, err)

			got, err := c.GetOpenIDConnectProvider(t.Context(),
				&iamsdk.GetOpenIDConnectProviderInput{OpenIDConnectProviderArn: p})
			require.NoError(t, err)
			assert.Equal(t, icArn, aws.ToString(got.IdentityCenterInstanceArn))

			_, err = c.UpdateOpenIDConnectProvider(t.Context(), &iamsdk.UpdateOpenIDConnectProviderInput{
				OpenIDConnectProviderArn: p, RemoveContextProvider: true,
			})
			requireAPIError(t, err, "InvalidInput")

			_, err = c.UpdateOpenIDConnectProvider(t.Context(), &iamsdk.UpdateOpenIDConnectProviderInput{
				OpenIDConnectProviderArn: p, RemoveIdentityCenterInstance: true,
			})
			require.NoError(t, err)

			_, err = c.UpdateOpenIDConnectProvider(t.Context(), &iamsdk.UpdateOpenIDConnectProviderInput{
				OpenIDConnectProviderArn: p, RemoveContextProvider: true,
			})
			require.NoError(t, err)

			got, err = c.GetOpenIDConnectProvider(t.Context(),
				&iamsdk.GetOpenIDConnectProviderInput{OpenIDConnectProviderArn: p})
			require.NoError(t, err)
			assert.Nil(t, got.ContextProvider)
			assert.Nil(t, got.IdentityCenterInstanceArn)
		}},
		{name: "conflicting flags", run: func(t *testing.T, c *iamsdk.Client, p *string) {
			t.Helper()

			_, err := c.UpdateOpenIDConnectProvider(t.Context(), &iamsdk.UpdateOpenIDConnectProviderInput{
				OpenIDConnectProviderArn: p, ContextProvider: ctxProvider, RemoveContextProvider: true,
			})
			requireAPIError(t, err, "InvalidInput")

			_, err = c.UpdateOpenIDConnectProvider(t.Context(), &iamsdk.UpdateOpenIDConnectProviderInput{
				OpenIDConnectProviderArn: p, ContextProvider: ctxProvider, RemoveIdentityCenterInstance: true,
			})
			requireAPIError(t, err, "InvalidInput")

			_, err = c.UpdateOpenIDConnectProvider(t.Context(), &iamsdk.UpdateOpenIDConnectProviderInput{
				OpenIDConnectProviderArn: p,
			})
			requireAPIError(t, err, "InvalidInput")
		}},
		{name: "not found", run: func(t *testing.T, c *iamsdk.Client, _ *string) {
			t.Helper()

			_, err := c.UpdateOpenIDConnectProvider(t.Context(), &iamsdk.UpdateOpenIDConnectProviderInput{
				OpenIDConnectProviderArn: aws.String("arn:aws:iam::000000000000:oidc-provider/none.example.com"),
				RemoveContextProvider:    true,
			})
			requireAPIError(t, err, "NoSuchEntity")
		}},
		{name: "create with propagation", run: func(t *testing.T, c *iamsdk.Client, _ *string) {
			t.Helper()

			out, err := c.CreateOpenIDConnectProvider(t.Context(), &iamsdk.CreateOpenIDConnectProviderInput{
				Url:                       aws.String("https://prop.example.com"),
				ContextProvider:           ctxProvider,
				IdentityCenterInstanceArn: aws.String(icArn),
			})
			require.NoError(t, err)

			got, err := c.GetOpenIDConnectProvider(t.Context(),
				&iamsdk.GetOpenIDConnectProviderInput{OpenIDConnectProviderArn: out.OpenIDConnectProviderArn})
			require.NoError(t, err)
			assert.Equal(t, icArn, aws.ToString(got.IdentityCenterInstanceArn))
			assert.NotNil(t, got.ContextProvider)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, _ := newWIClient(t)
			p, err := c.CreateOpenIDConnectProvider(t.Context(), &iamsdk.CreateOpenIDConnectProviderInput{
				Url: aws.String("https://oidc.example.com"),
			})
			require.NoError(t, err)

			tc.run(t, c, p.OpenIDConnectProviderArn)
		})
	}
}

func TestWorkloadIdentityErrorsAreTyped(t *testing.T) {
	t.Parallel()

	c, _ := newWIClient(t)
	_, err := c.GetWorkloadIdentityTemplate(t.Context(), &iamsdk.GetWorkloadIdentityTemplateInput{
		WorkloadIdentityTemplateArn: aws.String("arn:aws:iam::000000000000:workload-identity-template/p/n"),
	})

	var nse *types.NoSuchEntityException

	require.ErrorAs(t, err, &nse)
}
