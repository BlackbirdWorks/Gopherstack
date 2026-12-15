package integration_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	ddbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_DynamoDB_BulkPutItems loads items from S3 through the bulk operation API.
func TestIntegration_DynamoDB_BulkPutItems(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	ddb := createDynamoDBClient(t)
	s3c := createS3Client(t)

	suffix := uuid.NewString()[:8]
	table, srcBucket, outBucket := "bulk-"+suffix, "bulk-src-"+suffix, "bulk-out-"+suffix

	for _, b := range []string{srcBucket, outBucket} {
		_, err := s3c.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(b)})
		require.NoError(t, err)
	}

	_, err := s3c.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(srcBucket), Key: aws.String("in/part-0.json"),
		Body: bytes.NewReader([]byte(`{"Item":{"pk":{"S":"a"}}}` + "\n" + `{"Item":{"pk":{"S":"b"}}}` + "\n")),
	})
	require.NoError(t, err)

	_, err = ddb.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName: aws.String(table),
		KeySchema: []ddbtypes.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: ddbtypes.KeyTypeHash},
		},
		AttributeDefinitions: []ddbtypes.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: ddbtypes.ScalarAttributeTypeS},
		},
		BillingMode: ddbtypes.BillingModePayPerRequest,
	})
	require.NoError(t, err)

	started, err := ddb.StartBulkPutItems(ctx, &dynamodb.StartBulkPutItemsInput{
		TableName: aws.String(table),
		InputS3Configuration: &ddbtypes.InputS3Configuration{
			S3Bucket:             aws.String(srcBucket),
			S3KeyPrefix:          aws.String("in/"),
			InputFormat:          ddbtypes.BulkOperationInputFormatDynamodbJson,
			InputCompressionType: ddbtypes.InputCompressionTypeNone,
		},
		OutputS3Configuration: &ddbtypes.OutputS3Configuration{
			S3Bucket: aws.String(outBucket), OutputType: []ddbtypes.OutputTypeEnum{ddbtypes.OutputTypeEnumError},
		},
	})
	require.NoError(t, err)

	arn := started.BulkOperationDescription.BulkOperationArn
	assert.Equal(t, ddbtypes.BulkOperationStatusInProgress, started.BulkOperationDescription.BulkOperationStatus)

	done, err := dynamodb.NewBulkOperationCompletedWaiter(ddb).WaitForOutput(
		ctx, &dynamodb.DescribeBulkOperationInput{BulkOperationArn: arn}, time.Minute)
	require.NoError(t, err)
	assert.EqualValues(t, 2, done.BulkOperationDescription.ProcessedItemCount)

	scan, err := ddb.Scan(ctx, &dynamodb.ScanInput{TableName: aws.String(table)})
	require.NoError(t, err)
	assert.EqualValues(t, 2, scan.Count)

	list, err := ddb.ListBulkOperations(ctx, &dynamodb.ListBulkOperationsInput{})
	require.NoError(t, err)

	var listed bool

	for _, s := range list.BulkOperationsSummaryList {
		listed = listed || aws.ToString(s.BulkOperationArn) == aws.ToString(arn)
	}

	assert.True(t, listed)

	_, err = ddb.CancelBulkOperation(ctx, &dynamodb.CancelBulkOperationInput{BulkOperationArn: arn})
	require.Error(t, err)
}
