package dynamodb_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/dynamodb"
)

const bulkTable = "BulkTable"

type bulkFixture struct {
	client *sdk.Client
	s3     *mockS3
}

func newBulkFixture(t *testing.T) *bulkFixture {
	t.Helper()

	db := dynamodb.NewInMemoryDB()
	s3 := newMockS3()
	db.SetS3Backend(s3)

	client := newTestDynamoDBClient(t, dynamodb.NewHandler(db))

	_, err := client.CreateTable(t.Context(), &sdk.CreateTableInput{
		TableName: aws.String(bulkTable),
		KeySchema: []types.KeySchemaElement{{AttributeName: aws.String("pk"), KeyType: types.KeyTypeHash}},
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: types.ScalarAttributeTypeS},
		},
		BillingMode: types.BillingModePayPerRequest,
	})
	require.NoError(t, err)

	return &bulkFixture{client: client, s3: s3}
}

func (f *bulkFixture) start(t *testing.T, mut func(*sdk.StartBulkPutItemsInput)) (*sdk.StartBulkPutItemsOutput, error) {
	t.Helper()

	in := &sdk.StartBulkPutItemsInput{
		TableName: aws.String(bulkTable),
		InputS3Configuration: &types.InputS3Configuration{
			S3Bucket:             aws.String("src"),
			S3KeyPrefix:          aws.String("data/"),
			InputFormat:          types.BulkOperationInputFormatDynamodbJson,
			InputCompressionType: types.InputCompressionTypeGzip,
		},
		OutputS3Configuration: &types.OutputS3Configuration{
			S3Bucket: aws.String("out"), OutputType: []types.OutputTypeEnum{types.OutputTypeEnumError},
		},
	}
	if mut != nil {
		mut(in)
	}

	return f.client.StartBulkPutItems(t.Context(), in)
}

func (f *bulkFixture) describe(t *testing.T, arn *string) *types.BulkOperationDescription {
	t.Helper()

	out, err := f.client.DescribeBulkOperation(t.Context(), &sdk.DescribeBulkOperationInput{BulkOperationArn: arn})
	require.NoError(t, err)

	return out.BulkOperationDescription
}

func (f *bulkFixture) count(t *testing.T) int {
	t.Helper()

	out, err := f.client.Scan(t.Context(), &sdk.ScanInput{TableName: aws.String(bulkTable)})
	require.NoError(t, err)

	return int(out.Count)
}

func apiErrCode(err error) string {
	if ae, ok := errors.AsType[smithy.APIError](err); ok {
		return ae.ErrorCode()
	}

	return ""
}

func TestBulkPutItemsCompletes(t *testing.T) {
	t.Parallel()

	f := newBulkFixture(t)
	f.s3.put("src", "data/a.json.gz", gzipBytes(t,
		`{"Item":{"pk":{"S":"a"},"v":{"N":"1"}}}`+"\n"+`{"Item":{"pk":{"S":"b"}}}`+"\n"))
	f.s3.put("src", "data/b.json.gz", gzipBytes(t, `{"Item":{"pk":{"S":"c"}}}`+"\n"))

	started, err := f.start(t, func(in *sdk.StartBulkPutItemsInput) { in.MaxWriteRequestUnits = aws.Int64(2048) })
	require.NoError(t, err)

	d := started.BulkOperationDescription
	assert.Equal(t, types.BulkOperationStatusInProgress, d.BulkOperationStatus)
	assert.Contains(t, aws.ToString(d.BulkOperationArn), ":bulk-operation/")
	assert.Equal(t, types.BulkOperationPerformanceTierStandard, d.PerformanceTier)
	assert.EqualValues(t, 2048, aws.ToInt64(d.MaxWriteRequestUnits))
	assert.NotEmpty(t, aws.ToString(d.ClientToken))
	require.Len(t, d.TableDetails, 1)
	assert.Equal(t, bulkTable, aws.ToString(d.TableDetails[0].TableName))
	assert.NotEmpty(t, aws.ToString(d.TableDetails[0].TableId))

	done := f.describe(t, d.BulkOperationArn)
	assert.Equal(t, types.BulkOperationStatusCompleted, done.BulkOperationStatus)
	assert.EqualValues(t, 3, done.ProcessedItemCount)
	assert.Zero(t, done.FailedItemCount)
	assert.NotNil(t, done.EndTime)
	assert.Equal(t, 3, f.count(t))
	require.Len(t, done.BulkOperationUsage, 1)
	assert.Positive(t, aws.ToInt64(done.BulkOperationUsage[0].Table.BulkPutBytes))
	assert.Equal(t, "data/", aws.ToString(done.InputS3Configuration.S3KeyPrefix))

	waiter := sdk.NewBulkOperationCompletedWaiter(f.client)
	require.NoError(
		t,
		waiter.Wait(t.Context(), &sdk.DescribeBulkOperationInput{BulkOperationArn: d.BulkOperationArn}, 30*time.Second),
	)
}

func TestBulkPutItemsFormats(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		objectName string
		compress   types.InputCompressionType
		format     types.BulkOperationInputFormat
		wantStatus types.BulkOperationStatus
		wantCode   string
		raw        []byte
		wantItems  int
		wantFailed int64
	}{
		{name: "plain", objectName: "x.json", raw: []byte(`{"Item":{"pk":{"S":"a"}}}` + "\n"),
			compress: types.InputCompressionTypeNone, format: types.BulkOperationInputFormatDynamodbJson,
			wantStatus: types.BulkOperationStatusCompleted, wantItems: 1},
		{name: "ion", objectName: "x.ion", raw: []byte("{}"),
			compress: types.InputCompressionTypeNone, format: types.BulkOperationInputFormatIon,
			wantStatus: types.BulkOperationStatusFailed, wantCode: "InputFormatError"},
		{name: "garbage", objectName: "x.json", raw: []byte("not json\n"),
			compress: types.InputCompressionTypeNone, format: types.BulkOperationInputFormatDynamodbJson,
			wantStatus: types.BulkOperationStatusFailed, wantCode: "InputFormatError"},
		{
			name:       "bad item",
			objectName: "x.json",
			raw:        []byte(`{"Item":{"other":{"S":"a"}}}` + "\n" + `{"Item":{"pk":{"S":"ok"}}}` + "\n"),
			compress:   types.InputCompressionTypeNone,
			format:     types.BulkOperationInputFormatDynamodbJson,
			wantStatus: types.BulkOperationStatusCompletedWithErrors,
			wantItems:  1,
			wantFailed: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newBulkFixture(t)
			f.s3.put("src", "data/"+tt.objectName, tt.raw)

			started, err := f.start(t, func(in *sdk.StartBulkPutItemsInput) {
				in.InputS3Configuration.InputCompressionType = tt.compress
				in.InputS3Configuration.InputFormat = tt.format
			})
			require.NoError(t, err)

			d := f.describe(t, started.BulkOperationDescription.BulkOperationArn)
			assert.Equal(t, tt.wantStatus, d.BulkOperationStatus)
			assert.Equal(t, tt.wantCode, aws.ToString(d.FailureCode))
			assert.Equal(t, tt.wantFailed, d.FailedItemCount)
			assert.Equal(t, tt.wantItems, f.count(t))

			if tt.wantFailed > 0 {
				var found bool

				for k, v := range f.s3.objects {
					if strings.HasPrefix(k, "out/AWSDynamoDB/bulk-operation/") &&
						strings.Contains(string(v), "ErrorMessage") {
						found = true
					}
				}

				assert.True(t, found, "error records written to the output bucket")
			}
		})
	}
}

func TestBulkPutItemsValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mut  func(*sdk.StartBulkPutItemsInput)
		code string
	}{
		{
			name: "low write units",
			mut:  func(in *sdk.StartBulkPutItemsInput) { in.MaxWriteRequestUnits = aws.Int64(10) },
			code: "ValidationException",
		},
		{
			name: "bad format",
			mut:  func(in *sdk.StartBulkPutItemsInput) { in.InputS3Configuration.InputFormat = "CSV" },
			code: "ValidationException",
		},
		{
			name: "bad tier",
			mut:  func(in *sdk.StartBulkPutItemsInput) { in.PerformanceTier = "TURBO" },
			code: "ValidationException",
		},
		{name: "kms key without kms", mut: func(in *sdk.StartBulkPutItemsInput) {
			in.OutputS3Configuration.S3SseKmsKeyId = aws.String("k")
		}, code: "ValidationException"},
		{
			name: "missing table",
			mut:  func(in *sdk.StartBulkPutItemsInput) { in.TableName = aws.String("nope") },
			code: "ResourceNotFoundException",
		},
		{name: "table arn", mut: func(in *sdk.StartBulkPutItemsInput) {
			in.TableName = aws.String("arn:aws:dynamodb:us-east-1:000000000000:table/" + bulkTable)
		}},
		{name: "accelerated", mut: func(in *sdk.StartBulkPutItemsInput) {
			in.PerformanceTier = types.BulkOperationPerformanceTierAccelerated
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := newBulkFixture(t).start(t, tt.mut)
			if tt.code == "" {
				require.NoError(t, err)

				return
			}

			require.Error(t, err)
			assert.Equal(t, tt.code, apiErrCode(err))
		})
	}
}

func TestBulkPutItemsIdempotency(t *testing.T) {
	t.Parallel()

	f := newBulkFixture(t)
	f.s3.put("src", "data/a.json.gz", gzipBytes(t, `{"Item":{"pk":{"S":"a"}}}`+"\n"))

	withToken := func(in *sdk.StartBulkPutItemsInput) { in.ClientToken = aws.String("tok-1") }

	first, err := f.start(t, withToken)
	require.NoError(t, err)

	again, err := f.start(t, withToken)
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(first.BulkOperationDescription.BulkOperationArn),
		aws.ToString(again.BulkOperationDescription.BulkOperationArn))

	_, err = f.start(t, func(in *sdk.StartBulkPutItemsInput) {
		in.ClientToken = aws.String("tok-1")
		in.InputS3Configuration.S3KeyPrefix = aws.String("other/")
	})
	require.Error(t, err)
	assert.Equal(t, "IdempotentParameterMismatchException", apiErrCode(err))
}

func TestBulkOperationCancel(t *testing.T) {
	t.Parallel()

	f := newBulkFixture(t)
	f.s3.put("src", "data/a.json.gz", gzipBytes(t, `{"Item":{"pk":{"S":"a"}}}`+"\n"))

	started, err := f.start(t, nil)
	require.NoError(t, err)
	arn := started.BulkOperationDescription.BulkOperationArn

	cancelled, err := f.client.CancelBulkOperation(t.Context(), &sdk.CancelBulkOperationInput{BulkOperationArn: arn})
	require.NoError(t, err)
	assert.Equal(t, types.BulkOperationStatusCancelling, cancelled.BulkOperationStatus)
	assert.Equal(t, aws.ToString(arn), aws.ToString(cancelled.BulkOperationArn))

	d := f.describe(t, arn)
	assert.Equal(t, types.BulkOperationStatusCancelled, d.BulkOperationStatus)
	assert.NotEmpty(t, aws.ToString(d.FailureCode))
	assert.NotNil(t, d.EndTime)
	assert.Zero(t, f.count(t))

	_, err = f.client.CancelBulkOperation(t.Context(), &sdk.CancelBulkOperationInput{BulkOperationArn: arn})
	require.Error(t, err)
	assert.Equal(t, "ValidationException", apiErrCode(err))

	_, err = f.client.CancelBulkOperation(t.Context(), &sdk.CancelBulkOperationInput{
		BulkOperationArn: aws.String("arn:aws:dynamodb:us-east-1:000000000000:bulk-operation/missing"),
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", apiErrCode(err))
}

func TestBulkOperationDescribeMissing(t *testing.T) {
	t.Parallel()

	f := newBulkFixture(t)

	_, err := f.client.DescribeBulkOperation(t.Context(), &sdk.DescribeBulkOperationInput{
		BulkOperationArn: aws.String("arn:aws:dynamodb:us-east-1:000000000000:bulk-operation/missing"),
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", apiErrCode(err))
}

func TestListBulkOperationsPaging(t *testing.T) {
	t.Parallel()

	f := newBulkFixture(t)
	f.s3.put("src", "data/a.json.gz", gzipBytes(t, `{"Item":{"pk":{"S":"a"}}}`+"\n"))

	want := map[string]bool{}

	for i := range 12 {
		out, err := f.start(
			t,
			func(in *sdk.StartBulkPutItemsInput) { in.ClientToken = aws.String("t" + strconv.Itoa(i)) },
		)
		require.NoError(t, err)

		want[aws.ToString(out.BulkOperationDescription.BulkOperationArn)] = true
	}

	first, err := f.client.ListBulkOperations(t.Context(), &sdk.ListBulkOperationsInput{})
	require.NoError(t, err)
	assert.Len(t, first.BulkOperationsSummaryList, 10)
	require.NotNil(t, first.NextToken)

	for _, s := range first.BulkOperationsSummaryList {
		assert.Equal(t, types.BulkOperationStatusCompleted, s.BulkOperationStatus)
		assert.NotNil(t, s.EndTime)
	}

	seen := map[string]bool{}
	p := sdk.NewListBulkOperationsPaginator(f.client, &sdk.ListBulkOperationsInput{MaxResults: aws.Int32(5)})

	for p.HasMorePages() {
		out, pErr := p.NextPage(t.Context())
		require.NoError(t, pErr)

		for _, s := range out.BulkOperationsSummaryList {
			seen[aws.ToString(s.BulkOperationArn)] = true
		}
	}

	assert.Equal(t, want, seen)

	_, err = f.client.ListBulkOperations(t.Context(), &sdk.ListBulkOperationsInput{MaxResults: aws.Int32(0)})
	require.Error(t, err)
}

func TestBulkOperationsSnapshotRoundTrip(t *testing.T) {
	t.Parallel()

	srcDB := dynamodb.NewInMemoryDB()
	srcDB.SetS3Backend(newMockS3())
	client := newTestDynamoDBClient(t, dynamodb.NewHandler(srcDB))

	_, err := client.CreateTable(t.Context(), &sdk.CreateTableInput{
		TableName: aws.String(bulkTable),
		KeySchema: []types.KeySchemaElement{{AttributeName: aws.String("pk"), KeyType: types.KeyTypeHash}},
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: types.ScalarAttributeTypeS},
		},
		BillingMode: types.BillingModePayPerRequest,
	})
	require.NoError(t, err)

	started, err := client.StartBulkPutItems(t.Context(), &sdk.StartBulkPutItemsInput{
		TableName: aws.String(bulkTable),
		InputS3Configuration: &types.InputS3Configuration{
			S3Bucket:    aws.String("src"),
			InputFormat: types.BulkOperationInputFormatDynamodbJson,
		},
		OutputS3Configuration: &types.OutputS3Configuration{
			S3Bucket:   aws.String("out"),
			OutputType: []types.OutputTypeEnum{types.OutputTypeEnumError},
		},
	})
	require.NoError(t, err)

	snap := srcDB.Snapshot(t.Context())
	require.NotEmpty(t, snap)

	dstDB := dynamodb.NewInMemoryDB()
	require.NoError(t, dstDB.Restore(t.Context(), snap))

	got, err := dstDB.DescribeBulkOperation(t.Context(), &sdk.DescribeBulkOperationInput{
		BulkOperationArn: started.BulkOperationDescription.BulkOperationArn,
	})
	require.NoError(t, err)
	assert.Equal(
		t,
		aws.ToString(started.BulkOperationDescription.BulkOperationArn),
		aws.ToString(got.BulkOperationDescription.BulkOperationArn),
	)
}
