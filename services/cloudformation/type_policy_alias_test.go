package cloudformation_test

import (
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cfnsdk "github.com/aws/aws-sdk-go-v2/service/cloudformation"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/services/cloudformation"
)

func apiCode(err error) string {
	if ae, ok := errors.AsType[smithy.APIError](err); ok {
		return ae.ErrorCode()
	}

	return ""
}

func registerPrivateType(t *testing.T, client *cfnsdk.Client) string {
	t.Helper()

	const name = "MyOrg::Storage::Bucket"

	_, err := client.RegisterType(t.Context(), &cfnsdk.RegisterTypeInput{
		TypeName:             aws.String(name),
		Type:                 types.RegistryTypeResource,
		SchemaHandlerPackage: aws.String("s3://bucket/pkg.zip"),
	})
	require.NoError(t, err)

	out, err := client.DescribeType(t.Context(), &cfnsdk.DescribeTypeInput{
		Type: types.RegistryTypeResource, TypeName: aws.String(name),
	})
	require.NoError(t, err)

	return aws.ToString(out.Arn)
}

func policyDoc(t *testing.T, mutate func(st map[string]any), arn string) string {
	t.Helper()

	st := map[string]any{
		"Effect":    "Allow",
		"Action":    "cloudformation:DescribeType",
		"Resource":  arn,
		"Principal": map[string]any{"AWS": []string{"111122223333"}},
	}
	if mutate != nil {
		mutate(st)
	}

	buf, err := json.Marshal(map[string]any{"Version": "2012-10-17", "Statement": []any{st}}, jsonx.V1())
	require.NoError(t, err)

	return string(buf)
}

func TestTypePolicy(t *testing.T) {
	t.Parallel()

	orgCond := map[string]any{"StringEquals": map[string]any{"aws:PrincipalOrgID": "o-abc1234567"}}

	tests := []struct {
		name     string
		mutate   func(st map[string]any)
		doc      func(arn string) string
		wantCode string
	}{
		{name: "account principal"},
		{
			name: "star with org condition",
			mutate: func(st map[string]any) {
				st["Principal"] = "*"
				st["Condition"] = orgCond
			},
		},
		{
			name:     "star without condition",
			mutate:   func(st map[string]any) { st["Principal"] = "*" },
			wantCode: "ValidationError",
		},
		{
			name:     "wrong action",
			mutate:   func(st map[string]any) { st["Action"] = "cloudformation:*" },
			wantCode: "ValidationError",
		},
		{name: "bad effect", mutate: func(st map[string]any) { st["Effect"] = "Maybe" }, wantCode: "ValidationError"},
		{
			name:     "versioned arn",
			mutate:   func(st map[string]any) { st["Resource"] = st["Resource"].(string) + "/00000001" },
			wantCode: "ValidationError",
		},
		{name: "not action", mutate: func(st map[string]any) { st["NotAction"] = "x" }, wantCode: "ValidationError"},
		{name: "bad sid", mutate: func(st map[string]any) { st["Sid"] = "not ok!" }, wantCode: "ValidationError"},
		{
			name:     "bad principal",
			mutate:   func(st map[string]any) { st["Principal"] = map[string]any{"AWS": []string{"abc"}} },
			wantCode: "ValidationError",
		},
		{name: "not json", doc: func(string) string { return "{" }, wantCode: "ValidationError"},
		{name: "too long", doc: func(string) string { return strings.Repeat("x", 8193) }, wantCode: "ValidationError"},
		{
			name:     "bad version",
			doc:      func(string) string { return `{"Version":"2008-10-17","Statement":[]}` },
			wantCode: "ValidationError",
		},
		{name: "no statements", doc: func(string) string { return `{"Version":"2012-10-17","Statement":[]}` },
			wantCode: "ValidationError"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)
			arn := registerPrivateType(t, client)

			doc := policyDoc(t, tt.mutate, arn)
			if tt.doc != nil {
				doc = tt.doc(arn)
			}

			_, err := client.PutTypePolicy(t.Context(), &cfnsdk.PutTypePolicyInput{
				Type: types.RegistryTypeResource, TypeName: aws.String("MyOrg::Storage::Bucket"),
				PolicyDocument: aws.String(doc),
			})

			if tt.wantCode != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantCode, apiCode(err))

				return
			}

			require.NoError(t, err)

			got, err := client.GetTypePolicy(t.Context(), &cfnsdk.GetTypePolicyInput{
				Type: types.RegistryTypeResource, TypeName: aws.String("MyOrg::Storage::Bucket"),
			})
			require.NoError(t, err)
			assert.JSONEq(t, doc, aws.ToString(got.PolicyDocument))
			assert.NotEmpty(t, aws.ToString(got.OwnerAccountId))
			require.NotNil(t, got.UpdatedAt)
		})
	}
}

func TestTypePolicyLifecycle(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)
	arn := registerPrivateType(t, client)
	in := func() (types.RegistryType, *string) {
		return types.RegistryTypeResource, aws.String("MyOrg::Storage::Bucket")
	}

	kind, name := in()
	_, err := client.GetTypePolicy(t.Context(), &cfnsdk.GetTypePolicyInput{Type: kind, TypeName: name})
	require.Error(t, err)
	assert.Equal(t, "TypePolicyNotFoundException", apiCode(err))

	_, err = client.PutTypePolicy(t.Context(), &cfnsdk.PutTypePolicyInput{
		Type: kind, TypeName: name, PolicyDocument: aws.String(policyDoc(t, nil, arn)),
	})
	require.NoError(t, err)

	second := policyDoc(t, func(st map[string]any) { st["Effect"] = "Deny" }, arn)
	_, err = client.PutTypePolicy(t.Context(), &cfnsdk.PutTypePolicyInput{
		Type: kind, TypeName: name, PolicyDocument: aws.String(second),
	})
	require.NoError(t, err)

	got, err := client.GetTypePolicy(t.Context(), &cfnsdk.GetTypePolicyInput{Type: kind, TypeName: name})
	require.NoError(t, err)
	assert.JSONEq(t, second, aws.ToString(got.PolicyDocument))

	_, err = client.DeleteTypePolicy(t.Context(), &cfnsdk.DeleteTypePolicyInput{Type: kind, TypeName: name})
	require.NoError(t, err)

	_, err = client.DeleteTypePolicy(t.Context(), &cfnsdk.DeleteTypePolicyInput{Type: kind, TypeName: name})
	require.NoError(t, err)

	_, err = client.GetTypePolicy(t.Context(), &cfnsdk.GetTypePolicyInput{Type: kind, TypeName: name})
	assert.Equal(t, "TypePolicyNotFoundException", apiCode(err))
}

func TestTypePolicyTargets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		kind     types.RegistryType
		typeName string
		wantCode string
	}{
		{
			name:     "unknown type",
			kind:     types.RegistryTypeResource,
			typeName: "MyOrg::No::Such",
			wantCode: "TypeNotFoundException",
		},
		{
			name:     "module",
			kind:     types.RegistryTypeModule,
			typeName: "MyOrg::Storage::Bucket",
			wantCode: "ValidationError",
		},
		{
			name:     "activated",
			kind:     types.RegistryTypeResource,
			typeName: "Third::Party::Thing",
			wantCode: "ValidationError",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)
			registerPrivateType(t, client)
			_, err := client.ActivateType(t.Context(), &cfnsdk.ActivateTypeInput{
				TypeName: aws.String("Third::Party::Thing"),
			})
			require.NoError(t, err)

			_, err = client.GetTypePolicy(t.Context(), &cfnsdk.GetTypePolicyInput{
				Type: tt.kind, TypeName: aws.String(tt.typeName),
			})
			require.Error(t, err)
			assert.Equal(t, tt.wantCode, apiCode(err))
		})
	}
}

func TestTypePolicyPersists(t *testing.T) {
	t.Parallel()

	backend, client := newTestHandlerAndClientWithBackend(t)
	arn := registerPrivateType(t, client)
	doc := policyDoc(t, nil, arn)

	_, err := client.PutTypePolicy(t.Context(), &cfnsdk.PutTypePolicyInput{
		Type: types.RegistryTypeResource, TypeName: aws.String("MyOrg::Storage::Bucket"),
		PolicyDocument: aws.String(doc),
	})
	require.NoError(t, err)

	restored := cloudformation.NewInMemoryBackend()
	require.NoError(t, restored.Restore(t.Context(), backend.Snapshot(t.Context())))

	got, owner, err := restored.GetTypePolicy("RESOURCE", "MyOrg::Storage::Bucket")
	require.NoError(t, err)
	assert.JSONEq(t, doc, got.PolicyDocument)
	assert.NotEmpty(t, owner)
}

const aliasTemplate = `{"Resources":{"H":{"Type":"AWS::CloudFormation::WaitConditionHandle"}}}`

func createAliasStack(t *testing.T, client *cfnsdk.Client, name string) {
	t.Helper()

	_, err := client.CreateStack(t.Context(), &cfnsdk.CreateStackInput{
		StackName: aws.String(name), TemplateBody: aws.String(aliasTemplate),
	})
	require.NoError(t, err)
}

func TestStackAlias(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		alias    string
		stack    string
		setup    func(t *testing.T, client *cfnsdk.Client)
		wantCode string
	}{
		{name: "valid", alias: "renamed-stack", stack: "alias-one"},
		{name: "by stack id", alias: "by-id", stack: "alias-one"},
		{name: "leading digit", alias: "1bad", stack: "alias-one", wantCode: "ValidationError"},
		{name: "underscore", alias: "bad_name", stack: "alias-one", wantCode: "ValidationError"},
		{name: "too long", alias: "a" + strings.Repeat("b", 128), stack: "alias-one", wantCode: "ValidationError"},
		{name: "missing stack", alias: "orphan", stack: "no-such-stack", wantCode: "ValidationError"},
		{name: "stack name clash", alias: "alias-two", stack: "alias-one", wantCode: "AlreadyExistsException"},
		{
			name: "alias clash", alias: "taken", stack: "alias-two", wantCode: "AlreadyExistsException",
			setup: func(t *testing.T, client *cfnsdk.Client) {
				t.Helper()

				_, err := client.SetAlias(t.Context(), &cfnsdk.SetAliasInput{
					AliasName: aws.String("taken"), StackName: aws.String("alias-one"),
				})
				require.NoError(t, err)
			},
		},
		{
			name: "second alias", alias: "second", stack: "alias-one", wantCode: "ValidationError",
			setup: func(t *testing.T, client *cfnsdk.Client) {
				t.Helper()

				_, err := client.SetAlias(t.Context(), &cfnsdk.SetAliasInput{
					AliasName: aws.String("first"), StackName: aws.String("alias-one"),
				})
				require.NoError(t, err)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)
			createAliasStack(t, client, "alias-one")
			createAliasStack(t, client, "alias-two")

			if tt.setup != nil {
				tt.setup(t, client)
			}

			stack := tt.stack
			if tt.name == "by stack id" {
				out, err := client.DescribeStacks(
					t.Context(),
					&cfnsdk.DescribeStacksInput{StackName: aws.String(stack)},
				)
				require.NoError(t, err)

				stack = aws.ToString(out.Stacks[0].StackId)
			}

			_, err := client.SetAlias(t.Context(), &cfnsdk.SetAliasInput{
				AliasName: aws.String(tt.alias), StackName: aws.String(stack),
			})

			if tt.wantCode != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantCode, apiCode(err))

				return
			}

			require.NoError(t, err)

			byAlias, err := client.DescribeStacks(
				t.Context(),
				&cfnsdk.DescribeStacksInput{StackName: aws.String(tt.alias)},
			)
			require.NoError(t, err)
			require.Len(t, byAlias.Stacks, 1)
			assert.Equal(t, "alias-one", aws.ToString(byAlias.Stacks[0].StackName))

			res, err := client.DescribeStackResources(t.Context(), &cfnsdk.DescribeStackResourcesInput{
				StackName: aws.String(tt.alias),
			})
			require.NoError(t, err)
			assert.Len(t, res.StackResources, 1)
		})
	}
}

func TestStackAliasRemoveAndReuse(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)
	createAliasStack(t, client, "alias-one")

	_, err := client.RemoveAlias(t.Context(), &cfnsdk.RemoveAliasInput{AliasName: aws.String("nick")})
	require.Error(t, err)
	assert.Equal(t, "ValidationError", apiCode(err))

	_, err = client.SetAlias(t.Context(), &cfnsdk.SetAliasInput{
		AliasName: aws.String("nick"), StackName: aws.String("alias-one"),
	})
	require.NoError(t, err)

	_, err = client.CreateStack(t.Context(), &cfnsdk.CreateStackInput{
		StackName: aws.String("nick"), TemplateBody: aws.String(aliasTemplate),
	})
	require.Error(t, err)
	assert.Equal(t, "AlreadyExistsException", apiCode(err))

	_, err = client.RemoveAlias(t.Context(), &cfnsdk.RemoveAliasInput{AliasName: aws.String("nick")})
	require.NoError(t, err)

	_, err = client.DescribeStacks(t.Context(), &cfnsdk.DescribeStacksInput{StackName: aws.String("nick")})
	require.Error(t, err)

	_, err = client.SetAlias(t.Context(), &cfnsdk.SetAliasInput{
		AliasName: aws.String("other"), StackName: aws.String("alias-one"),
	})
	require.NoError(t, err)

	_, err = client.DeleteStack(t.Context(), &cfnsdk.DeleteStackInput{StackName: aws.String("other")})
	require.NoError(t, err)
}

func TestStackAliasPersists(t *testing.T) {
	t.Parallel()

	backend, client := newTestHandlerAndClientWithBackend(t)
	createAliasStack(t, client, "alias-one")

	_, err := client.SetAlias(t.Context(), &cfnsdk.SetAliasInput{
		AliasName: aws.String("nick"), StackName: aws.String("alias-one"),
	})
	require.NoError(t, err)

	restored := cloudformation.NewInMemoryBackend()
	require.NoError(t, restored.Restore(t.Context(), backend.Snapshot(t.Context())))
	require.Error(t, restored.SetAlias("nick", "alias-one"))
	require.NoError(t, restored.RemoveAlias("nick"))
}
