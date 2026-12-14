package workspaces_test

import (
	"context"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	wssdk "github.com/aws/aws-sdk-go-v2/service/workspaces"
	"github.com/aws/aws-sdk-go-v2/service/workspaces/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testPolicyBody = `{"Version":"1","Rules":[{"Effect":"Deny","Action":"*"}]}`

type (
	policyCreateFn func(
		ctx context.Context, c *wssdk.Client, name, body, token string, tags []types.Tag,
	) (string, string, error)
	policyListFn func(
		ctx context.Context, c *wssdk.Client, owner types.ResourceOwnerType, limit int32, token *string,
	) ([]string, *string, error)
	policyBatchGetFn func(ctx context.Context, c *wssdk.Client, ids []string) ([]string, []string, []string, error)
)

type policyOps struct {
	create    policyCreateFn
	batchGet  policyBatchGetFn
	list      policyListFn
	del       func(ctx context.Context, c *wssdk.Client, id string) error
	associate func(ctx context.Context, c *wssdk.Client, workspaceID, policyID string) error
	amazonID  string
}

func policyKinds() map[string]policyOps {
	return map[string]policyOps{
		"agent": {
			amazonID: "agentpolicy-amazon-default",
			create: func(
				ctx context.Context, c *wssdk.Client, name, body, token string, tags []types.Tag,
			) (string, string, error) {
				out, err := c.CreateAgentEnforcedPolicy(ctx, &wssdk.CreateAgentEnforcedPolicyInput{
					Name: aws.String(name), PolicyBody: aws.String(body), ClientToken: tokenPtr(token), Tags: tags,
				})
				if err != nil {
					return "", "", err
				}

				return aws.ToString(out.PolicySummary.Id), string(out.PolicySummary.Owner), nil
			},
			batchGet: func(ctx context.Context, c *wssdk.Client, ids []string) ([]string, []string, []string, error) {
				out, err := c.BatchGetAgentEnforcedPolicy(ctx, &wssdk.BatchGetAgentEnforcedPolicyInput{PolicyIds: ids})
				if err != nil {
					return nil, nil, nil, err
				}

				var f, b, m []string
				for _, p := range out.Policies {
					f, b = append(f, aws.ToString(p.Id)), append(b, aws.ToString(p.PolicyBody))
				}

				for _, e := range out.Errors {
					m = append(m, aws.ToString(e.PolicyId))
				}

				return f, b, m, nil
			},
			list: func(
				ctx context.Context, c *wssdk.Client, owner types.ResourceOwnerType, maxResults int32, token *string,
			) ([]string, *string, error) {
				out, err := c.ListAgentEnforcedPolicies(ctx, &wssdk.ListAgentEnforcedPoliciesInput{
					Owner: owner, MaxResults: aws.Int32(maxResults), NextToken: token,
				})
				if err != nil {
					return nil, nil, err
				}

				var ids []string
				for _, p := range out.PolicySummaries {
					ids = append(ids, aws.ToString(p.Id))
				}

				return ids, out.NextToken, nil
			},
			del: func(ctx context.Context, c *wssdk.Client, id string) error {
				_, err := c.DeleteAgentEnforcedPolicy(
					ctx,
					&wssdk.DeleteAgentEnforcedPolicyInput{PolicyId: aws.String(id)},
				)

				return err
			},
			associate: func(ctx context.Context, c *wssdk.Client, ws, id string) error {
				_, err := c.AssociateAgentEnforcedPolicy(ctx, &wssdk.AssociateAgentEnforcedPolicyInput{
					WorkspaceId: aws.String(ws), PolicyId: aws.String(id),
				})

				return err
			},
		},
		"workspace": {
			amazonID: "wspolicy-amazon-default",
			create: func(
				ctx context.Context, c *wssdk.Client, name, body, token string, tags []types.Tag,
			) (string, string, error) {
				out, err := c.CreateWorkspaceEnforcedPolicy(ctx, &wssdk.CreateWorkspaceEnforcedPolicyInput{
					Name: aws.String(name), PolicyBody: aws.String(body), ClientToken: tokenPtr(token), Tags: tags,
				})
				if err != nil {
					return "", "", err
				}

				return aws.ToString(out.PolicySummary.Id), string(out.PolicySummary.Owner), nil
			},
			batchGet: func(ctx context.Context, c *wssdk.Client, ids []string) ([]string, []string, []string, error) {
				out, err := c.BatchGetWorkspaceEnforcedPolicy(
					ctx,
					&wssdk.BatchGetWorkspaceEnforcedPolicyInput{PolicyIds: ids},
				)
				if err != nil {
					return nil, nil, nil, err
				}

				var f, b, m []string
				for _, p := range out.Policies {
					f, b = append(f, aws.ToString(p.Id)), append(b, aws.ToString(p.PolicyBody))
				}

				for _, e := range out.Errors {
					m = append(m, aws.ToString(e.PolicyId))
				}

				return f, b, m, nil
			},
			list: func(
				ctx context.Context, c *wssdk.Client, owner types.ResourceOwnerType, maxResults int32, token *string,
			) ([]string, *string, error) {
				out, err := c.ListWorkspaceEnforcedPolicies(ctx, &wssdk.ListWorkspaceEnforcedPoliciesInput{
					Owner: owner, MaxResults: aws.Int32(maxResults), NextToken: token,
				})
				if err != nil {
					return nil, nil, err
				}

				var ids []string
				for _, p := range out.PolicySummaries {
					ids = append(ids, aws.ToString(p.Id))
				}

				return ids, out.NextToken, nil
			},
			del: func(ctx context.Context, c *wssdk.Client, id string) error {
				_, err := c.DeleteWorkspaceEnforcedPolicy(
					ctx,
					&wssdk.DeleteWorkspaceEnforcedPolicyInput{PolicyId: aws.String(id)},
				)

				return err
			},
			associate: func(ctx context.Context, c *wssdk.Client, ws, id string) error {
				_, err := c.AssociateWorkspaceEnforcedPolicy(ctx, &wssdk.AssociateWorkspaceEnforcedPolicyInput{
					WorkspaceId: aws.String(ws), PolicyId: aws.String(id),
				})

				return err
			},
		},
	}
}

func tokenPtr(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

func TestEnforcedPolicy_Lifecycle(t *testing.T) {
	t.Parallel()

	for name, ops := range policyKinds() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)

			id, owner, err := ops.create(t.Context(), client, "p1", testPolicyBody, "", nil)
			require.NoError(t, err)
			assert.Equal(t, "SELF", owner)

			found, bodies, missing, err := ops.batchGet(t.Context(), client, []string{id, ops.amazonID, "ghost", id})
			require.NoError(t, err)
			assert.Equal(t, []string{id, ops.amazonID}, found)
			assert.JSONEq(t, testPolicyBody, bodies[0])
			assert.Equal(t, []string{"ghost"}, missing)

			ids, _, err := ops.list(t.Context(), client, "", 100, nil)
			require.NoError(t, err)
			assert.ElementsMatch(t, []string{id, ops.amazonID}, ids)

			self, _, err := ops.list(t.Context(), client, types.ResourceOwnerTypeSelf, 100, nil)
			require.NoError(t, err)
			assert.Equal(t, []string{id}, self)

			amazon, _, err := ops.list(t.Context(), client, types.ResourceOwnerTypeAmazon, 100, nil)
			require.NoError(t, err)
			assert.Equal(t, []string{ops.amazonID}, amazon)

			require.NoError(t, ops.del(t.Context(), client, id))

			var nf *types.ResourceNotFoundException
			require.ErrorAs(t, ops.del(t.Context(), client, id), &nf)
		})
	}
}

func TestEnforcedPolicy_Validation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		pol  string
		body string
	}{
		{name: "empty name", pol: "", body: testPolicyBody},
		{name: "empty body", pol: "p", body: ""},
		{name: "not json", pol: "p", body: "not json"},
		{name: "control char", pol: "p", body: "{\"a\":\"\x01\"}"},
		{name: "too long", pol: "p", body: `{"a":"` + strings.Repeat("x", 65536) + `"}`},
	}

	for kind, ops := range policyKinds() {
		for _, tc := range tests {
			t.Run(kind+" "+tc.name, func(t *testing.T) {
				t.Parallel()

				client := newTestHandlerAndClient(t)

				_, _, err := ops.create(t.Context(), client, tc.pol, tc.body, "", nil)

				var ve *types.ValidationException
				require.ErrorAs(t, err, &ve)
			})
		}
	}
}

func TestEnforcedPolicy_DeleteRules(t *testing.T) {
	t.Parallel()

	for name, ops := range policyKinds() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)

			var ve *types.ValidationException
			require.ErrorAs(
				t,
				ops.del(t.Context(), client, ops.amazonID),
				&ve,
				"amazon-owned policies can't be deleted",
			)

			id, _, err := ops.create(t.Context(), client, "used", testPolicyBody, "", nil)
			require.NoError(t, err)

			ws := createSDKWorkspace(t, client)
			require.NoError(t, ops.associate(t.Context(), client, ws, id))

			var conflict *types.ConflictException
			require.ErrorAs(t, ops.del(t.Context(), client, id), &conflict)
			assert.Equal(t, ws, aws.ToString(conflict.ResourceId))

			require.NoError(t, ops.associate(t.Context(), client, ws, ops.amazonID))
			require.NoError(t, ops.del(t.Context(), client, id))
		})
	}
}

func TestEnforcedPolicy_ClientToken(t *testing.T) {
	t.Parallel()

	for name, ops := range policyKinds() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)

			first, _, err := ops.create(t.Context(), client, "p", testPolicyBody, "tok", nil)
			require.NoError(t, err)

			again, _, err := ops.create(t.Context(), client, "p", testPolicyBody, "tok", nil)
			require.NoError(t, err)
			assert.Equal(t, first, again)

			_, _, err = ops.create(t.Context(), client, "p", `{"other":1}`, "tok", nil)

			var ve *types.ValidationException
			require.ErrorAs(t, err, &ve)

			require.NoError(t, ops.del(t.Context(), client, first))

			_, _, err = ops.create(t.Context(), client, "p", testPolicyBody, "tok", nil)

			var conflict *types.ConflictException
			require.ErrorAs(t, err, &conflict, "token whose policy was deleted")
		})
	}
}

func TestEnforcedPolicy_ListPaging(t *testing.T) {
	t.Parallel()

	for name, ops := range policyKinds() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)

			for _, n := range []string{"a", "b", "c"} {
				_, _, err := ops.create(t.Context(), client, n, testPolicyBody, "", nil)
				require.NoError(t, err)
			}

			var (
				all   []string
				token *string
				pages int
			)

			for {
				ids, next, err := ops.list(t.Context(), client, "", 2, token)
				require.NoError(t, err)

				all = append(all, ids...)
				pages++

				if token = next; token == nil {
					break
				}
			}

			assert.Equal(t, 2, pages)
			assert.Len(t, all, 4)
			assert.IsIncreasing(t, all)
		})
	}
}

func TestAssociateEnforcedPolicy_Errors(t *testing.T) {
	t.Parallel()

	for name, ops := range policyKinds() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)
			ws := createSDKWorkspace(t, client)

			var nf *types.ResourceNotFoundException
			require.ErrorAs(t, ops.associate(t.Context(), client, "ws-missing", ops.amazonID), &nf)
			require.ErrorAs(t, ops.associate(t.Context(), client, ws, "ghost"), &nf)

			require.NoError(t, ops.associate(t.Context(), client, ws, ops.amazonID))
		})
	}
}
