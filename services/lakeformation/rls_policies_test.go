package lakeformation_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	lakeformationsdk "github.com/aws/aws-sdk-go-v2/service/lakeformation"
	"github.com/aws/aws-sdk-go-v2/service/lakeformation/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/lakeformation"
)

func rlsTable(db, name string) *types.Resource {
	return &types.Resource{Table: &types.TableResource{DatabaseName: aws.String(db), Name: aws.String(name)}}
}

func rlsPrincipal(id string) *types.DataLakePrincipal {
	return &types.DataLakePrincipal{DataLakePrincipalIdentifier: aws.String(id)}
}

func createRLS(t *testing.T, client *lakeformationsdk.Client, name string) {
	t.Helper()

	_, err := client.CreateRLSPolicy(t.Context(), &lakeformationsdk.CreateRLSPolicyInput{
		Name:              aws.String(name),
		FilterExpression:  aws.String("region = 'eu'"),
		AttachmentColumns: []types.Column{{Name: aws.String("region"), Type: aws.String("string")}},
	})
	require.NoError(t, err)
}

func TestRLSPolicy_Lifecycle(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)
	createRLS(t, client, "eu-only")

	got, err := client.GetRLSPolicy(t.Context(), &lakeformationsdk.GetRLSPolicyInput{Name: aws.String("eu-only")})
	require.NoError(t, err)
	assert.Equal(t, "eu-only", aws.ToString(got.RLSPolicy.Name))
	assert.Equal(t, "region = 'eu'", aws.ToString(got.RLSPolicy.FilterExpression))
	assert.Equal(t, types.RLSPolicyStatusValid, got.RLSPolicy.Status)
	assert.NotEmpty(t, aws.ToString(got.RLSPolicy.CatalogId))
	require.Len(t, got.RLSPolicy.AttachmentColumns, 1)
	assert.Equal(t, "region", aws.ToString(got.RLSPolicy.AttachmentColumns[0].Name))

	_, err = client.UpdateRLSPolicy(t.Context(), &lakeformationsdk.UpdateRLSPolicyInput{
		Name: aws.String("eu-only"), FilterExpression: aws.String("region = 'us'"),
	})
	require.NoError(t, err)

	got, err = client.GetRLSPolicy(t.Context(), &lakeformationsdk.GetRLSPolicyInput{Name: aws.String("eu-only")})
	require.NoError(t, err)
	assert.Equal(t, "region = 'us'", aws.ToString(got.RLSPolicy.FilterExpression))

	_, err = client.DeleteRLSPolicy(t.Context(), &lakeformationsdk.DeleteRLSPolicyInput{Name: aws.String("eu-only")})
	require.NoError(t, err)

	_, err = client.GetRLSPolicy(t.Context(), &lakeformationsdk.GetRLSPolicyInput{Name: aws.String("eu-only")})
	var nf *types.EntityNotFoundException
	require.ErrorAs(t, err, &nf)
}

func TestRLSPolicy_Errors(t *testing.T) {
	t.Parallel()

	cols := []types.Column{{Name: aws.String("c")}}

	tests := []struct {
		call func(t *testing.T, c *lakeformationsdk.Client) error
		want any
		name string
	}{
		{
			name: "duplicate create",
			call: func(t *testing.T, c *lakeformationsdk.Client) error {
				t.Helper()
				createRLS(t, c, "dup")
				_, err := c.CreateRLSPolicy(t.Context(), &lakeformationsdk.CreateRLSPolicyInput{
					Name: aws.String("dup"), FilterExpression: aws.String("x"), AttachmentColumns: cols,
				})

				return err
			},
			want: new(*types.AlreadyExistsException),
		},
		{
			name: "empty filter",
			call: func(t *testing.T, c *lakeformationsdk.Client) error {
				t.Helper()
				_, err := c.CreateRLSPolicy(t.Context(), &lakeformationsdk.CreateRLSPolicyInput{
					Name: aws.String("p"), FilterExpression: aws.String(" "), AttachmentColumns: cols,
				})

				return err
			},
			want: new(*types.InvalidInputException),
		},
		{
			name: "no columns",
			call: func(t *testing.T, c *lakeformationsdk.Client) error {
				t.Helper()
				_, err := c.CreateRLSPolicy(t.Context(), &lakeformationsdk.CreateRLSPolicyInput{
					Name: aws.String("p"), FilterExpression: aws.String("x"), AttachmentColumns: []types.Column{},
				})

				return err
			},
			want: new(*types.InvalidInputException),
		},
		{
			name: "update missing",
			call: func(t *testing.T, c *lakeformationsdk.Client) error {
				t.Helper()
				_, err := c.UpdateRLSPolicy(t.Context(), &lakeformationsdk.UpdateRLSPolicyInput{
					Name: aws.String("nope"), FilterExpression: aws.String("x"),
				})

				return err
			},
			want: new(*types.EntityNotFoundException),
		},
		{
			name: "delete missing",
			call: func(t *testing.T, c *lakeformationsdk.Client) error {
				t.Helper()
				_, err := c.DeleteRLSPolicy(
					t.Context(),
					&lakeformationsdk.DeleteRLSPolicyInput{Name: aws.String("nope")},
				)

				return err
			},
			want: new(*types.EntityNotFoundException),
		},
		{
			name: "attach missing policy",
			call: func(t *testing.T, c *lakeformationsdk.Client) error {
				t.Helper()
				_, err := c.AttachRLSPolicy(t.Context(), &lakeformationsdk.AttachRLSPolicyInput{
					Name: aws.String("nope"), Resource: rlsTable("d", "t"), Principal: rlsPrincipal("p"),
				})

				return err
			},
			want: new(*types.EntityNotFoundException),
		},
		{
			name: "attach database resource",
			call: func(t *testing.T, c *lakeformationsdk.Client) error {
				t.Helper()
				createRLS(t, c, "p")
				_, err := c.AttachRLSPolicy(t.Context(), &lakeformationsdk.AttachRLSPolicyInput{
					Name:      aws.String("p"),
					Resource:  &types.Resource{Database: &types.DatabaseResource{Name: aws.String("d")}},
					Principal: rlsPrincipal("p"),
				})

				return err
			},
			want: new(*types.InvalidInputException),
		},
		{
			name: "attach without principal or default",
			call: func(t *testing.T, c *lakeformationsdk.Client) error {
				t.Helper()
				createRLS(t, c, "p")
				_, err := c.AttachRLSPolicy(t.Context(), &lakeformationsdk.AttachRLSPolicyInput{
					Name: aws.String("p"), Resource: rlsTable("d", "t"),
				})

				return err
			},
			want: new(*types.InvalidInputException),
		},
		{
			name: "attach twice",
			call: func(t *testing.T, c *lakeformationsdk.Client) error {
				t.Helper()
				createRLS(t, c, "p")
				in := &lakeformationsdk.AttachRLSPolicyInput{
					Name: aws.String("p"), Resource: rlsTable("d", "t"), Principal: rlsPrincipal("u"),
				}
				_, err := c.AttachRLSPolicy(t.Context(), in)
				require.NoError(t, err)
				_, err = c.AttachRLSPolicy(t.Context(), in)

				return err
			},
			want: new(*types.AlreadyExistsException),
		},
		{
			name: "detach unattached",
			call: func(t *testing.T, c *lakeformationsdk.Client) error {
				t.Helper()
				createRLS(t, c, "p")
				_, err := c.DetachRLSPolicy(t.Context(), &lakeformationsdk.DetachRLSPolicyInput{
					Name: aws.String("p"), Resource: rlsTable("d", "t"), Principal: rlsPrincipal("u"),
				})

				return err
			},
			want: new(*types.EntityNotFoundException),
		},
		{
			name: "bad max results",
			call: func(t *testing.T, c *lakeformationsdk.Client) error {
				t.Helper()
				_, err := c.ListRLSPolicies(
					t.Context(),
					&lakeformationsdk.ListRLSPoliciesInput{MaxResults: aws.Int32(0)},
				)

				return err
			},
			want: new(*types.InvalidInputException),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tc.call(t, newTestHandlerAndClient(t))
			require.Error(t, err)

			switch want := tc.want.(type) {
			case **types.AlreadyExistsException:
				require.ErrorAs(t, err, want)
			case **types.InvalidInputException:
				require.ErrorAs(t, err, want)
			case **types.EntityNotFoundException:
				require.ErrorAs(t, err, want)
			}
		})
	}
}

func TestRLSPolicy_ListPagination(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)
	for _, n := range []string{"b", "a", "c"} {
		createRLS(t, client, n)
	}

	first, err := client.ListRLSPolicies(t.Context(), &lakeformationsdk.ListRLSPoliciesInput{MaxResults: aws.Int32(2)})
	require.NoError(t, err)
	require.Len(t, first.RLSPolicies, 2)
	require.NotNil(t, first.NextToken)
	assert.Equal(t, "a", aws.ToString(first.RLSPolicies[0].Name))

	second, err := client.ListRLSPolicies(t.Context(), &lakeformationsdk.ListRLSPoliciesInput{
		MaxResults: aws.Int32(2), NextToken: first.NextToken,
	})
	require.NoError(t, err)
	require.Len(t, second.RLSPolicies, 1)
	assert.Equal(t, "c", aws.ToString(second.RLSPolicies[0].Name))
	assert.Nil(t, second.NextToken)
}

func seedRLSAttachments(t *testing.T) *lakeformationsdk.Client {
	t.Helper()

	client := newTestHandlerAndClient(t)
	createRLS(t, client, "p1")
	createRLS(t, client, "p2")

	attach := func(name string, principal *types.DataLakePrincipal, setDefault bool) {
		_, err := client.AttachRLSPolicy(t.Context(), &lakeformationsdk.AttachRLSPolicyInput{
			Name: aws.String(name), Resource: rlsTable("d", "t"), Principal: principal,
			SetDefault: aws.Bool(setDefault), Condition: &types.Condition{Expression: aws.String("true")},
		})
		require.NoError(t, err)
	}

	attach("p1", rlsPrincipal("alice"), false)
	attach("p1", nil, true)
	attach("p2", nil, true)

	return client
}

func TestRLSPolicy_AttachmentFilters(t *testing.T) {
	t.Parallel()

	client := seedRLSAttachments(t)

	tests := []struct {
		in   *lakeformationsdk.ListRLSPolicyAttachmentsInput
		name string
		want int
	}{
		{name: "all", in: &lakeformationsdk.ListRLSPolicyAttachmentsInput{}, want: 3},
		{name: "by policy", in: &lakeformationsdk.ListRLSPolicyAttachmentsInput{PolicyName: aws.String("p1")}, want: 2},
		{
			name: "by principal",
			in:   &lakeformationsdk.ListRLSPolicyAttachmentsInput{Principal: rlsPrincipal("alice")},
			want: 1,
		},
		{
			name: "by resource",
			in:   &lakeformationsdk.ListRLSPolicyAttachmentsInput{Resource: rlsTable("d", "t")},
			want: 3,
		},
		{
			name: "other resource",
			in:   &lakeformationsdk.ListRLSPolicyAttachmentsInput{Resource: rlsTable("d", "other")},
			want: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, err := client.ListRLSPolicyAttachments(t.Context(), tc.in)
			require.NoError(t, err)
			assert.Len(t, out.RLSPolicyAttachments, tc.want)
		})
	}
}

func TestRLSPolicy_AttachmentDetach(t *testing.T) {
	t.Parallel()

	client := seedRLSAttachments(t)

	all, err := client.ListRLSPolicyAttachments(t.Context(), &lakeformationsdk.ListRLSPolicyAttachmentsInput{})
	require.NoError(t, err)

	defaults := 0

	for _, a := range all.RLSPolicyAttachments {
		if aws.ToBool(a.DefaultRLSPolicy) {
			defaults++
		}
	}

	assert.Equal(t, 1, defaults)

	_, err = client.DetachRLSPolicy(t.Context(), &lakeformationsdk.DetachRLSPolicyInput{
		Name: aws.String("p1"), Resource: rlsTable("d", "t"), Principal: rlsPrincipal("alice"),
	})
	require.NoError(t, err)

	_, err = client.DeleteRLSPolicy(t.Context(), &lakeformationsdk.DeleteRLSPolicyInput{Name: aws.String("p2")})
	require.NoError(t, err)

	rest, err := client.ListRLSPolicyAttachments(t.Context(), &lakeformationsdk.ListRLSPolicyAttachmentsInput{})
	require.NoError(t, err)
	require.Len(t, rest.RLSPolicyAttachments, 1)
	assert.Equal(t, "p1", aws.ToString(rest.RLSPolicyAttachments[0].PolicyName))
}

func TestAnalyzeAccess(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)
	ctx := t.Context()
	alice := rlsPrincipal("arn:aws:iam::123456789012:user/alice")
	bob := rlsPrincipal("arn:aws:iam::123456789012:user/bob")
	table := rlsTable("sales", "orders")

	_, err := client.GrantPermissions(ctx, &lakeformationsdk.GrantPermissionsInput{
		Principal: alice, Resource: table, Permissions: []types.Permission{types.PermissionSelect},
	})
	require.NoError(t, err)

	createRLS(t, client, "eu-only")
	_, err = client.AttachRLSPolicy(ctx, &lakeformationsdk.AttachRLSPolicyInput{
		Name: aws.String("eu-only"), Resource: table, Principal: alice,
	})
	require.NoError(t, err)

	got, err := client.AnalyzeAccess(ctx, &lakeformationsdk.AnalyzeAccessInput{Principal: alice, Resource: table})
	require.NoError(t, err)
	d := got.AccessDecision
	assert.Equal(t, []types.Permission{types.PermissionSelect}, d.AuthorizedActions)
	require.Len(t, d.ContributingGrants, 1)
	assert.Equal(t, "Explicitly Granted", aws.ToString(d.ContributingGrants[0].IssuingSource))
	require.Len(t, d.ContributingRLSPolicies, 1)
	assert.Equal(t, "eu-only", aws.ToString(d.ContributingRLSPolicies[0].PolicyName))
	assert.Equal(t, "Explicitly Attached", aws.ToString(d.ContributingRLSPolicies[0].IssuingSource))
	require.NotNil(t, d.SelectActionDetails)
	require.NotNil(t, d.SelectActionDetails.RowFilter)
	assert.Equal(t, "region = 'eu'", aws.ToString(d.SelectActionDetails.RowFilter.FilterExpression))

	none, err := client.AnalyzeAccess(ctx, &lakeformationsdk.AnalyzeAccessInput{Principal: bob, Resource: table})
	require.NoError(t, err)
	assert.Empty(t, none.AccessDecision.AuthorizedActions)
	assert.Empty(t, none.AccessDecision.ContributingGrants)
	assert.Nil(t, none.AccessDecision.SelectActionDetails)
}

func TestAnalyzeAccess_ColumnsAndAdmin(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)
	ctx := t.Context()
	carol := rlsPrincipal("arn:aws:iam::123456789012:user/carol")
	admin := rlsPrincipal("arn:aws:iam::123456789012:user/admin")

	_, err := client.GrantPermissions(ctx, &lakeformationsdk.GrantPermissionsInput{
		Principal: carol,
		Resource: &types.Resource{TableWithColumns: &types.TableWithColumnsResource{
			DatabaseName: aws.String("sales"), Name: aws.String("orders"), ColumnNames: []string{"id", "total"},
		}},
		Permissions: []types.Permission{types.PermissionSelect},
	})
	require.NoError(t, err)

	_, err = client.PutDataLakeSettings(ctx, &lakeformationsdk.PutDataLakeSettingsInput{
		DataLakeSettings: &types.DataLakeSettings{DataLakeAdmins: []types.DataLakePrincipal{*admin}},
	})
	require.NoError(t, err)

	request := &types.Resource{TableWithColumns: &types.TableWithColumnsResource{
		DatabaseName: aws.String("sales"), Name: aws.String("orders"), ColumnNames: []string{"id", "secret"},
	}}

	got, err := client.AnalyzeAccess(ctx, &lakeformationsdk.AnalyzeAccessInput{Principal: carol, Resource: request})
	require.NoError(t, err)
	require.NotNil(t, got.AccessDecision.SelectActionDetails)
	assert.Equal(t, []string{"id"}, got.AccessDecision.SelectActionDetails.AuthorizedColumns)

	adm, err := client.AnalyzeAccess(ctx, &lakeformationsdk.AnalyzeAccessInput{Principal: admin, Resource: request})
	require.NoError(t, err)
	assert.Equal(t, []types.Permission{types.PermissionAll}, adm.AccessDecision.AuthorizedActions)
	assert.Equal(t, "Data Lake Administrator", aws.ToString(adm.AccessDecision.ContributingGrants[0].IssuingSource))
	assert.Equal(t, []string{"id", "secret"}, adm.AccessDecision.SelectActionDetails.AuthorizedColumns)
}

func TestAnalyzeAccess_Validation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   *lakeformationsdk.AnalyzeAccessInput
		name string
	}{
		{
			name: "two groups",
			in: &lakeformationsdk.AnalyzeAccessInput{
				Principal: rlsPrincipal("p"), Resource: rlsTable("d", "t"), Groups: []string{"a", "b"},
			},
		},
		{
			name: "bad provider",
			in: &lakeformationsdk.AnalyzeAccessInput{
				Principal: rlsPrincipal("p"), Resource: rlsTable("d", "t"),
				ContextAttributes: []types.ContextAttribute{{ProviderType: "BOGUS"}},
			},
		},
		{name: "empty principal", in: &lakeformationsdk.AnalyzeAccessInput{
			Principal: rlsPrincipal(""), Resource: rlsTable("d", "t"),
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := newTestHandlerAndClient(t).AnalyzeAccess(t.Context(), tc.in)

			var ie *types.InvalidInputException
			require.ErrorAs(t, err, &ie)
		})
	}
}

func TestGlueFunctionCredentials(t *testing.T) {
	t.Parallel()

	const arn = "arn:aws:glue:us-east-1:123456789012:userDefinedFunction/db/fn"

	tests := []struct {
		call    func(c *lakeformationsdk.Client) error
		name    string
		wantErr bool
	}{
		{
			name: "credentials",
			call: func(c *lakeformationsdk.Client) error {
				out, err := c.GetTemporaryGlueFunctionCredentials(t.Context(),
					&lakeformationsdk.GetTemporaryGlueFunctionCredentialsInput{UserDefinedFunctionArn: aws.String(arn)})
				if err == nil {
					require.NotEmpty(t, aws.ToString(out.AccessKeyId))
					require.NotNil(t, out.Expiration)
				}

				return err
			},
		},
		{
			name: "session",
			call: func(c *lakeformationsdk.Client) error {
				out, err := c.GetGlueFunctionSessionContext(
					t.Context(),
					&lakeformationsdk.GetGlueFunctionSessionContextInput{
						UserDefinedFunctionArns: []string{arn}, DurationSeconds: aws.Int32(600),
					},
				)
				if err == nil {
					require.NotEmpty(t, aws.ToString(out.SessionContextId))
					require.NotNil(t, out.Expiration)
				}

				return err
			},
		},
		{
			name: "bad arn",
			call: func(c *lakeformationsdk.Client) error {
				_, err := c.GetTemporaryGlueFunctionCredentials(
					t.Context(),
					&lakeformationsdk.GetTemporaryGlueFunctionCredentialsInput{
						UserDefinedFunctionArn: aws.String("nope"),
					},
				)

				return err
			},
			wantErr: true,
		},
		{
			name: "session bad duration",
			call: func(c *lakeformationsdk.Client) error {
				_, err := c.GetGlueFunctionSessionContext(
					t.Context(),
					&lakeformationsdk.GetGlueFunctionSessionContextInput{
						UserDefinedFunctionArns: []string{arn}, DurationSeconds: aws.Int32(0),
					},
				)

				return err
			},
			wantErr: true,
		},
		{
			name: "session no arns",
			call: func(c *lakeformationsdk.Client) error {
				_, err := c.GetGlueFunctionSessionContext(
					t.Context(),
					&lakeformationsdk.GetGlueFunctionSessionContextInput{
						UserDefinedFunctionArns: []string{},
					},
				)

				return err
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tc.call(newTestHandlerAndClient(t))
			if !tc.wantErr {
				require.NoError(t, err)

				return
			}

			var ie *types.InvalidInputException
			require.ErrorAs(t, err, &ie)
		})
	}
}

func TestRLSPolicy_PersistenceRoundTrip(t *testing.T) {
	t.Parallel()

	src := lakeformation.NewInMemoryBackend()
	ctx := t.Context()

	require.NoError(t, src.CreateRLSPolicy(ctx, "p", "a = 1", []lakeformation.RLSColumn{{Name: "a"}}))
	require.NoError(t, src.AttachRLSPolicy(ctx, "p",
		&lakeformation.Resource{Table: &lakeformation.TableResource{DatabaseName: "d", Name: "t"}},
		&lakeformation.DataLakePrincipal{DataLakePrincipalIdentifier: "u"}, nil, false))

	sess, err := src.GetGlueFunctionSessionContext(
		[]string{"arn:aws:glue:us-east-1:123456789012:userDefinedFunction/db/fn"}, nil)
	require.NoError(t, err)

	snap, err := src.Snapshot()
	require.NoError(t, err)

	dst := lakeformation.NewInMemoryBackend()
	require.NoError(t, dst.Restore(ctx, snap))

	pol, err := dst.GetRLSPolicy("p")
	require.NoError(t, err)
	assert.Equal(t, "a = 1", pol.FilterExpression)

	atts, _ := dst.ListRLSPolicyAttachments("", nil, nil, 0, "")
	require.Len(t, atts, 1)
	assert.Equal(t, "u", atts[0].Principal.DataLakePrincipalIdentifier)

	again, err := dst.Snapshot()
	require.NoError(t, err)
	assert.Contains(t, string(again), sess.ID)
}
