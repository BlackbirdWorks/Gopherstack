package quicksight_test

import (
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	quicksightsdk "github.com/aws/aws-sdk-go-v2/service/quicksight"
	"github.com/aws/aws-sdk-go-v2/service/quicksight/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func apiErrorCode(err error) string {
	if ae, ok := errors.AsType[smithy.APIError](err); ok {
		return ae.ErrorCode()
	}

	return ""
}

func TestPolicyAssignments(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T)
		name string
	}{
		{name: "put get delete", run: func(t *testing.T) {
			t.Helper()

			b, c := newAccessLayerBackendClient(t)
			policy := mustCustomPermissions(t, b, "readers")
			alice := accessLayerPrincipal("user", "alice")

			put, err := c.PutPolicyAssignment(t.Context(), &quicksightsdk.PutPolicyAssignmentInput{
				AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(policy), PrincipalArn: alice,
			})
			require.NoError(t, err)
			assert.EqualValues(t, 1, aws.ToInt64(put.Revision))
			assert.Equal(t, policy, aws.ToString(put.PolicyArn))
			assert.Nil(t, put.ReplacedPolicyArn)

			got, err := c.GetPolicyAssignment(t.Context(), &quicksightsdk.GetPolicyAssignmentInput{
				AccountId: aws.String(
					accessLayerAccount,
				),
				PolicyType:   types.PolicyTypeCustomPermissions,
				PrincipalArn: alice,
			})
			require.NoError(t, err)
			assert.Equal(t, policy, aws.ToString(got.PolicyArn))
			assert.Equal(t, "readers", aws.ToString(got.PolicyName))
			assert.NotNil(t, got.UpdatedAt)

			again, err := c.PutPolicyAssignment(t.Context(), &quicksightsdk.PutPolicyAssignmentInput{
				AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(policy), PrincipalArn: alice,
				Revision: aws.Int64(1),
			})
			require.NoError(t, err)
			assert.EqualValues(t, 2, aws.ToInt64(again.Revision))

			_, err = c.DeletePolicyAssignment(t.Context(), &quicksightsdk.DeletePolicyAssignmentInput{
				AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(policy), PrincipalArn: alice,
				Revision: aws.Int64(1),
			})
			assert.Equal(t, "ConflictException", apiErrorCode(err), "stale revision")

			_, err = c.DeletePolicyAssignment(t.Context(), &quicksightsdk.DeletePolicyAssignmentInput{
				AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(policy), PrincipalArn: alice,
			})
			require.NoError(t, err)

			_, err = c.GetPolicyAssignment(t.Context(), &quicksightsdk.GetPolicyAssignmentInput{
				AccountId: aws.String(
					accessLayerAccount,
				),
				PolicyType:   types.PolicyTypeCustomPermissions,
				PrincipalArn: alice,
			})
			assert.Equal(t, "ResourceNotFoundException", apiErrorCode(err))
		}},
		{name: "replace needs existing policy", run: func(t *testing.T) {
			t.Helper()

			b, c := newAccessLayerBackendClient(t)
			first := mustCustomPermissions(t, b, "first")
			second := mustCustomPermissions(t, b, "second")
			grp := accessLayerPrincipal("group", "devs")

			_, err := c.PutPolicyAssignment(t.Context(), &quicksightsdk.PutPolicyAssignmentInput{
				AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(first), PrincipalArn: grp,
			})
			require.NoError(t, err)

			_, err = c.PutPolicyAssignment(t.Context(), &quicksightsdk.PutPolicyAssignmentInput{
				AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(second), PrincipalArn: grp,
			})
			assert.Equal(t, "ConflictException", apiErrorCode(err))

			rep, err := c.PutPolicyAssignment(t.Context(), &quicksightsdk.PutPolicyAssignmentInput{
				AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(second), PrincipalArn: grp,
				ExistingPolicyArn: aws.String(first),
			})
			require.NoError(t, err)
			assert.Equal(t, first, aws.ToString(rep.ReplacedPolicyArn))
			assert.EqualValues(t, 2, aws.ToInt64(rep.Revision))
		}},
		{name: "rejects bad input", run: func(t *testing.T) {
			t.Helper()

			b, c := newAccessLayerBackendClient(t)
			policy := mustCustomPermissions(t, b, "p")

			_, err := c.PutPolicyAssignment(t.Context(), &quicksightsdk.PutPolicyAssignmentInput{
				AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(policy),
				PrincipalArn: aws.String("arn:aws:quicksight:us-east-1:000000000000:dashboard/x"),
			})
			assert.Equal(t, "InvalidParameterValueException", apiErrorCode(err))

			_, err = c.PutPolicyAssignment(t.Context(), &quicksightsdk.PutPolicyAssignmentInput{
				AccountId:    aws.String(accessLayerAccount),
				PolicyArn:    aws.String("arn:aws:quicksight:us-east-1:000000000000:custom-permissions/missing"),
				PrincipalArn: accessLayerPrincipal("user", "bob"),
			})
			assert.Equal(t, "ResourceNotFoundException", apiErrorCode(err))
		}},
		{name: "list principals", run: func(t *testing.T) {
			t.Helper()

			b, c := newAccessLayerBackendClient(t)
			policy := mustCustomPermissions(t, b, "p")

			for _, p := range []*string{
				accessLayerPrincipal("user", "a"), accessLayerPrincipal("user", "b"), accessLayerPrincipal("group", "g"),
			} {
				_, err := c.PutPolicyAssignment(t.Context(), &quicksightsdk.PutPolicyAssignmentInput{
					AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(policy), PrincipalArn: p,
				})
				require.NoError(t, err)
			}

			first, err := c.ListPrincipalsForPolicy(t.Context(), &quicksightsdk.ListPrincipalsForPolicyInput{
				AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(policy), MaxResults: aws.Int32(2),
			})
			require.NoError(t, err)
			require.Len(t, first.Principals, 2)
			require.NotNil(t, first.NextToken)

			rest, err := c.ListPrincipalsForPolicy(t.Context(), &quicksightsdk.ListPrincipalsForPolicyInput{
				AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(policy), NextToken: first.NextToken,
			})
			require.NoError(t, err)
			assert.Len(t, rest.Principals, 1)

			groups, err := c.ListPrincipalsForPolicy(t.Context(), &quicksightsdk.ListPrincipalsForPolicyInput{
				AccountId: aws.String(
					accessLayerAccount,
				),
				PolicyArn:     aws.String(policy),
				PrincipalType: types.PrincipalTypeGroup,
			})
			require.NoError(t, err)
			require.Len(t, groups.Principals, 1)
			assert.Equal(t, types.PrincipalTypeGroup, groups.Principals[0].PrincipalType)
			assert.EqualValues(t, 1, aws.ToInt64(groups.Principals[0].Revision))
		}},
		{name: "batch put and delete", run: func(t *testing.T) {
			t.Helper()

			b, c := newAccessLayerBackendClient(t)
			policy := mustCustomPermissions(t, b, "p")

			put, err := c.BatchPutPolicyAssignmentByPolicy(
				t.Context(),
				&quicksightsdk.BatchPutPolicyAssignmentByPolicyInput{
					AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(policy),
					Assignments: []types.PutAssignmentEntry{
						{PrincipalArn: accessLayerPrincipal("user", "a")},
						{PrincipalArn: aws.String("not-an-arn")},
					},
				},
			)
			require.NoError(t, err)
			require.Len(t, put.Success, 1)
			require.Len(t, put.Errors, 1)
			assert.Equal(t, "not-an-arn", aws.ToString(put.Errors[0].PrincipalArn))
			assert.Equal(t, "InvalidParameterValueException", aws.ToString(put.Errors[0].ErrorCode))

			del, err := c.BatchDeletePolicyAssignmentByPolicy(
				t.Context(),
				&quicksightsdk.BatchDeletePolicyAssignmentByPolicyInput{
					AccountId: aws.String(accessLayerAccount), PolicyArn: aws.String(policy),
					PrincipalArns: []string{*accessLayerPrincipal("user", "a"), *accessLayerPrincipal("user", "zed")},
				},
			)
			require.NoError(t, err)
			require.Len(t, del.Success, 1)
			require.Len(t, del.Errors, 1)
			assert.Equal(t, "ResourceNotFoundException", aws.ToString(del.Errors[0].ErrorCode))
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.run(t)
		})
	}
}
