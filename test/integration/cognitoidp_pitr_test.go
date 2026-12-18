package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	cognitoidpsdk "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	cognitotypes "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_CognitoIDP_PointInTimeRecovery drives the recovery operations through the real SDK. A pool created
// seconds ago has no history 15 minutes old, so the time-travel paths are covered by the SDK-driven unit tests that
// control the backend clock; this proves the five operations and their errors on the wire.
func TestIntegration_CognitoIDP_PointInTimeRecovery(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	client := createCognitoIDPClient(t)
	ctx := t.Context()

	created, err := client.CreateUserPool(ctx, &cognitoidpsdk.CreateUserPoolInput{
		PoolName: aws.String("pitr-integ"), UserPoolTier: cognitotypes.UserPoolTierTypeEssentials,
	})
	require.NoError(t, err)

	poolID := created.UserPool.Id
	missing := aws.String("us-east-1_doesnotexist")

	tests := []struct {
		name string
		call func() error
		code string
	}{
		{"initiate too recent", func() error {
			_, callErr := client.InitiatePointInTimeRecovery(ctx, &cognitoidpsdk.InitiatePointInTimeRecoveryInput{
				UserPoolId: poolID, RestoreTimestamp: aws.Time(time.Now().Add(-time.Minute)),
			})

			return callErr
		}, "InvalidParameterException"},
		{"initiate before the pool existed", func() error {
			_, callErr := client.InitiatePointInTimeRecovery(ctx, &cognitoidpsdk.InitiatePointInTimeRecoveryInput{
				UserPoolId: poolID, RestoreTimestamp: aws.Time(time.Now().Add(-time.Hour)),
			})

			return callErr
		}, "InvalidParameterException"},
		{"initiate unknown pool", func() error {
			_, callErr := client.InitiatePointInTimeRecovery(ctx, &cognitoidpsdk.InitiatePointInTimeRecoveryInput{
				UserPoolId: missing, RestoreTimestamp: aws.Time(time.Now().Add(-time.Hour)),
			})

			return callErr
		}, "ResourceNotFoundException"},
		{"describe unknown recovery", func() error {
			_, callErr := client.DescribePointInTimeRecovery(ctx, &cognitoidpsdk.DescribePointInTimeRecoveryInput{
				UserPoolId: poolID, RestoreId: aws.String("missing"),
			})

			return callErr
		}, "ResourceNotFoundException"},
		{"start unknown recovery", func() error {
			_, callErr := client.StartPointInTimeRecovery(ctx, &cognitoidpsdk.StartPointInTimeRecoveryInput{
				UserPoolId: poolID, RestoreId: aws.String("missing"),
			})

			return callErr
		}, "ResourceNotFoundException"},
		{"cancel unknown recovery", func() error {
			_, callErr := client.CancelPointInTimeRecovery(ctx, &cognitoidpsdk.CancelPointInTimeRecoveryInput{
				UserPoolId: poolID, RestoreId: aws.String("missing"),
			})

			return callErr
		}, "ResourceNotFoundException"},
		{"list unknown pool", func() error {
			_, callErr := client.ListPointInTimeRecoveries(
				ctx,
				&cognitoidpsdk.ListPointInTimeRecoveriesInput{UserPoolId: missing},
			)

			return callErr
		}, "ResourceNotFoundException"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			callErr := tc.call()
			require.Error(t, callErr)
			assert.Equal(t, tc.code, awsErrorCode(callErr))
		})
	}

	listed, err := client.ListPointInTimeRecoveries(
		ctx,
		&cognitoidpsdk.ListPointInTimeRecoveriesInput{UserPoolId: poolID},
	)
	require.NoError(t, err)
	assert.Empty(t, listed.Restorations)
	assert.Nil(t, listed.NextToken)
}
