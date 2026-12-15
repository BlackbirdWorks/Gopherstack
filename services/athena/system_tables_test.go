package athena_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	athenasdk "github.com/aws/aws-sdk-go-v2/service/athena"
	athenatypes "github.com/aws/aws-sdk-go-v2/service/athena/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testKMSKey = "arn:aws:kms:us-east-1:000000000000:key/1234abcd-12ab-34cd-56ef-1234567890ab"

func athenaErrCode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func TestSystemTableConfiguration(t *testing.T) {
	t.Parallel()

	client := newRealClient(t)
	ctx := t.Context()

	_, err := client.GetSystemTableConfiguration(ctx, &athenasdk.GetSystemTableConfigurationInput{
		TableName: athenatypes.SystemTableNameAll,
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", athenaErrCode(t, err))

	statuses, err := client.ListSystemTableStatuses(ctx, &athenasdk.ListSystemTableStatusesInput{})
	require.NoError(t, err)
	require.Len(t, statuses.Items, 1)
	assert.Equal(t, athenatypes.SystemTableTypeQueryExecutions, statuses.Items[0].TableName)
	assert.False(t, aws.ToBool(statuses.Items[0].Enabled))

	created, err := client.CreateSystemTableConfiguration(ctx, &athenasdk.CreateSystemTableConfigurationInput{
		TableName:          athenatypes.SystemTableNameAll,
		ClientRequestToken: aws.String("tok"),
		Tags:               []athenatypes.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
	})
	require.NoError(t, err)
	assert.Equal(t, athenatypes.SystemTableNameAll, created.TableName)
	assert.NotNil(t, created.CreatedAt)
	assert.Nil(t, created.KmsKeyArn)

	replayed, err := client.CreateSystemTableConfiguration(ctx, &athenasdk.CreateSystemTableConfigurationInput{
		TableName:          athenatypes.SystemTableNameAll,
		ClientRequestToken: aws.String("tok"),
		Tags:               []athenatypes.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
	})
	require.NoError(t, err)
	assert.True(t, created.CreatedAt.Equal(*replayed.CreatedAt))

	_, err = client.CreateSystemTableConfiguration(ctx, &athenasdk.CreateSystemTableConfigurationInput{
		TableName: athenatypes.SystemTableNameAll,
	})
	require.Error(t, err)
	assert.Equal(t, "InvalidRequestException", athenaErrCode(t, err))

	updated, err := client.UpdateSystemTableConfiguration(ctx, &athenasdk.UpdateSystemTableConfigurationInput{
		TableName: athenatypes.SystemTableNameAll, KmsKeyArn: aws.String(testKMSKey),
	})
	require.NoError(t, err)
	assert.Equal(t, testKMSKey, aws.ToString(updated.KmsKeyArn))

	kept, err := client.UpdateSystemTableConfiguration(ctx, &athenasdk.UpdateSystemTableConfigurationInput{
		TableName: athenatypes.SystemTableNameAll,
	})
	require.NoError(t, err)
	assert.Equal(t, testKMSKey, aws.ToString(kept.KmsKeyArn))

	got, err := client.GetSystemTableConfiguration(ctx, &athenasdk.GetSystemTableConfigurationInput{
		TableName: athenatypes.SystemTableNameAll,
	})
	require.NoError(t, err)
	assert.Equal(t, testKMSKey, aws.ToString(got.KmsKeyArn))

	statuses, err = client.ListSystemTableStatuses(ctx, &athenasdk.ListSystemTableStatusesInput{})
	require.NoError(t, err)
	assert.True(t, aws.ToBool(statuses.Items[0].Enabled))

	for range 2 {
		_, err = client.DeleteSystemTableConfiguration(ctx, &athenasdk.DeleteSystemTableConfigurationInput{
			TableName: athenatypes.SystemTableNameAll,
		})
		require.NoError(t, err)
	}

	_, err = client.UpdateSystemTableConfiguration(ctx, &athenasdk.UpdateSystemTableConfigurationInput{
		TableName: athenatypes.SystemTableNameAll,
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", athenaErrCode(t, err))
}

func TestSystemTableConfigurationValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   *athenasdk.CreateSystemTableConfigurationInput
		name string
	}{
		{name: "bad table name", in: &athenasdk.CreateSystemTableConfigurationInput{TableName: "OTHER"}},
		{name: "bad key arn", in: &athenasdk.CreateSystemTableConfigurationInput{
			TableName: athenatypes.SystemTableNameAll, KmsKeyArn: aws.String("nope"),
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := newRealClient(t).CreateSystemTableConfiguration(t.Context(), tt.in)
			require.Error(t, err)
			assert.Equal(t, "InvalidRequestException", athenaErrCode(t, err))
		})
	}
}

func TestSystemTableConfigurationTags(t *testing.T) {
	t.Parallel()

	client := newRealClient(t)
	ctx := t.Context()

	_, err := client.CreateSystemTableConfiguration(ctx, &athenasdk.CreateSystemTableConfigurationInput{
		TableName: athenatypes.SystemTableNameAll,
		Tags:      []athenatypes.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
	})
	require.NoError(t, err)

	tags, err := client.ListTagsForResource(ctx, &athenasdk.ListTagsForResourceInput{
		ResourceARN: aws.String("arn:aws:athena:" + realClientAthenaRegion + ":" + realClientAthenaAccountID +
			":system-table-configuration/ALL"),
	})
	require.NoError(t, err)
	require.Len(t, tags.Tags, 1)
	assert.Equal(t, "env", aws.ToString(tags.Tags[0].Key))
}
