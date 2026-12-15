package dynamodb

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	s3sdk "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/klauspost/compress/zstd"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	errCodeInputFormat       = "InputFormatError"
	minBulkWriteRequestUnits = 1024
	bulkTokenWindow          = 8 * time.Hour
	bulkListWindow           = 90 * 24 * time.Hour
	defaultBulkListLimit     = 10
	bulkCancelCheckEvery     = 100
	maxBulkOperationsKept    = 5_000
	bulkFailureCancelled     = "BulkOperationCancelled"
)

type storedBulkOperation struct {
	CreatedAt          time.Time
	StartTime          time.Time
	EndTime            time.Time
	Arn                string
	Status             string
	ClientToken        string
	Fingerprint        string
	TableName          string
	TableID            string
	InputBucket        string
	InputPrefix        string
	InputOwner         string
	InputFormat        string
	InputCompression   string
	OutputBucket       string
	OutputPrefix       string
	OutputOwner        string
	OutputSseAlgorithm string
	OutputSseKmsKeyID  string
	PerformanceTier    string
	FailureCode        string
	FailureMessage     string
	OutputTypes        []string
	MaxWriteRequestUS  int64
	ProcessedItems     int64
	FailedItems        int64
	ProcessedBytes     int64
	TableBytes         int64
	Claimed            bool
}

func bulkOperationKeyFn(o *storedBulkOperation) string { return o.Arn }

func bulkOperationTerminal(status string) bool {
	switch types.BulkOperationStatus(status) {
	case types.BulkOperationStatusCompleted, types.BulkOperationStatusCompletedWithErrors,
		types.BulkOperationStatusCancelled, types.BulkOperationStatusFailed:
		return true
	case types.BulkOperationStatusInProgress, types.BulkOperationStatusCancelling:
		return false
	}

	return false
}

func validateBulkPutInput(in *dynamodb.StartBulkPutItemsInput) error {
	if aws.ToString(in.TableName) == "" {
		return NewValidationException("TableName is required")
	}

	if err := validateBulkInputConfig(in.InputS3Configuration); err != nil {
		return err
	}

	if err := validateBulkOutputConfig(in.OutputS3Configuration); err != nil {
		return err
	}

	if in.MaxWriteRequestUnits != nil && *in.MaxWriteRequestUnits < minBulkWriteRequestUnits {
		return NewValidationException("MaxWriteRequestUnits must be at least " + strconv.Itoa(minBulkWriteRequestUnits))
	}

	if in.PerformanceTier != "" && !slices.Contains(in.PerformanceTier.Values(), in.PerformanceTier) {
		return NewValidationException("PerformanceTier must be STANDARD or ACCELERATED")
	}

	return nil
}

func validateBulkInputConfig(src *types.InputS3Configuration) error {
	if src == nil || aws.ToString(src.S3Bucket) == "" {
		return NewValidationException("InputS3Configuration.S3Bucket is required")
	}

	if !slices.Contains(types.BulkOperationInputFormat("").Values(), src.InputFormat) {
		return NewValidationException("InputS3Configuration.InputFormat must be one of DYNAMODB_JSON, ION")
	}

	if src.InputCompressionType != "" && !slices.Contains(src.InputCompressionType.Values(), src.InputCompressionType) {
		return NewValidationException("InputS3Configuration.InputCompressionType must be one of GZIP, ZSTD, NONE")
	}

	return nil
}

func validateBulkOutputConfig(dst *types.OutputS3Configuration) error {
	if dst == nil || aws.ToString(dst.S3Bucket) == "" {
		return NewValidationException("OutputS3Configuration.S3Bucket is required")
	}

	if len(dst.OutputType) == 0 {
		return NewValidationException("OutputS3Configuration.OutputType is required")
	}

	for _, ot := range dst.OutputType {
		if !slices.Contains(ot.Values(), ot) {
			return NewValidationException("OutputS3Configuration.OutputType must be ERROR or CONDITION_CHECK_FAILURE")
		}
	}

	if dst.S3SseAlgorithm != "" && !slices.Contains(dst.S3SseAlgorithm.Values(), dst.S3SseAlgorithm) {
		return NewValidationException("OutputS3Configuration.S3SseAlgorithm must be AES256 or KMS")
	}

	if aws.ToString(dst.S3SseKmsKeyId) != "" && dst.S3SseAlgorithm != types.S3SseAlgorithmKms {
		return NewValidationException("OutputS3Configuration.S3SseKmsKeyId requires S3SseAlgorithm KMS")
	}

	return nil
}

func bulkFingerprint(rec *storedBulkOperation) string {
	return strings.Join([]string{
		rec.TableName,
		rec.InputBucket,
		rec.InputPrefix,
		rec.InputOwner,
		rec.InputFormat,
		rec.InputCompression,
		rec.OutputBucket,
		rec.OutputPrefix,
		rec.OutputOwner,
		strings.Join(rec.OutputTypes, ","),
		rec.OutputSseAlgorithm,
		rec.OutputSseKmsKeyID,
		rec.PerformanceTier,
		strconv.FormatInt(rec.MaxWriteRequestUS, 10),
	}, "\x1f")
}

func newStoredBulkOperation(in *dynamodb.StartBulkPutItemsInput) storedBulkOperation {
	src, dst := in.InputS3Configuration, in.OutputS3Configuration

	rec := storedBulkOperation{
		TableName:          aws.ToString(in.TableName),
		ClientToken:        aws.ToString(in.ClientToken),
		InputBucket:        aws.ToString(src.S3Bucket),
		InputPrefix:        aws.ToString(src.S3KeyPrefix),
		InputOwner:         aws.ToString(src.S3BucketOwner),
		InputFormat:        string(src.InputFormat),
		InputCompression:   string(src.InputCompressionType),
		OutputBucket:       aws.ToString(dst.S3Bucket),
		OutputPrefix:       aws.ToString(dst.S3KeyPrefix),
		OutputOwner:        aws.ToString(dst.S3BucketOwner),
		OutputSseAlgorithm: string(dst.S3SseAlgorithm),
		OutputSseKmsKeyID:  aws.ToString(dst.S3SseKmsKeyId),
		PerformanceTier:    string(types.BulkOperationPerformanceTierStandard),
		MaxWriteRequestUS:  aws.ToInt64(in.MaxWriteRequestUnits),
	}

	if in.PerformanceTier != "" {
		rec.PerformanceTier = string(in.PerformanceTier)
	}

	if rec.InputCompression == "" {
		rec.InputCompression = string(types.InputCompressionTypeNone)
	}

	for _, ot := range dst.OutputType {
		rec.OutputTypes = append(rec.OutputTypes, string(ot))
	}

	rec.Fingerprint = bulkFingerprint(&rec)

	return rec
}

// StartBulkPutItems records an IN_PROGRESS bulk operation; the S3 read and the writes happen when
// the operation is next observed (Describe/List) or cancelled, so the lifecycle is deterministic.
func (db *InMemoryDB) StartBulkPutItems(
	ctx context.Context,
	in *dynamodb.StartBulkPutItemsInput,
) (*dynamodb.StartBulkPutItemsOutput, error) {
	if err := validateBulkPutInput(in); err != nil {
		return nil, err
	}

	tableName := tableNameFromARN(aws.ToString(in.TableName))

	table, err := db.getTable(ctx, tableName)
	if err != nil {
		return nil, err
	}

	rec := newStoredBulkOperation(in)
	rec.TableName = tableName
	rec.Fingerprint = bulkFingerprint(&rec)
	rec.TableID = table.TableID

	region := getRegionFromContext(ctx, db)
	now := time.Now()

	db.mu.Lock("StartBulkPutItems")
	defer db.mu.Unlock()

	if rec.ClientToken != "" {
		for _, prev := range db.bulkOperations.All() {
			if prev.ClientToken != rec.ClientToken || db.regionFromARN(prev.Arn) != region ||
				now.Sub(prev.CreatedAt) > bulkTokenWindow {
				continue
			}

			if prev.Fingerprint != rec.Fingerprint {
				return nil, NewIdempotentParameterMismatchException(
					"ClientToken was already used with different parameters")
			}

			return &dynamodb.StartBulkPutItemsOutput{BulkOperationDescription: bulkDescription(prev)}, nil
		}
	}

	rec.Arn = arn.Build("dynamodb", region, accountFromContext(ctx, db), "bulk-operation/"+uuid.NewString())
	rec.Status = string(types.BulkOperationStatusInProgress)
	rec.StartTime, rec.CreatedAt = now, now

	db.bulkOperations.Put(&rec)
	evictOldestFromTable(db.bulkOperations, maxBulkOperationsKept, bulkOperationKeyFn,
		func(v *storedBulkOperation) time.Time { return v.CreatedAt })

	return &dynamodb.StartBulkPutItemsOutput{BulkOperationDescription: bulkDescription(&rec)}, nil
}

func bulkDescription(rec *storedBulkOperation) *types.BulkOperationDescription {
	d := &types.BulkOperationDescription{
		BulkOperationArn:    aws.String(rec.Arn),
		BulkOperationStatus: types.BulkOperationStatus(rec.Status),
		ClientToken:         aws.String(rec.ClientToken),
		FailedItemCount:     rec.FailedItems,
		ProcessedItemCount:  rec.ProcessedItems,
		PerformanceTier:     types.BulkOperationPerformanceTier(rec.PerformanceTier),
		StartTime:           aws.Time(rec.StartTime),
		ProcessedInputBytes: aws.Int64(rec.ProcessedBytes),
		TotalInputBytes:     aws.Int64(rec.ProcessedBytes),
		InputS3Configuration: &types.InputS3Configuration{
			S3Bucket:             aws.String(rec.InputBucket),
			InputFormat:          types.BulkOperationInputFormat(rec.InputFormat),
			InputCompressionType: types.InputCompressionType(rec.InputCompression),
		},
		OutputS3Configuration: &types.OutputS3Configuration{
			S3Bucket:       aws.String(rec.OutputBucket),
			S3SseAlgorithm: types.S3SseAlgorithm(rec.OutputSseAlgorithm),
		},
		TableDetails: []types.BulkOperationTableDetail{
			{TableName: aws.String(rec.TableName), TableId: aws.String(rec.TableID)},
		},
	}

	setIfNotEmpty(&d.InputS3Configuration.S3KeyPrefix, rec.InputPrefix)
	setIfNotEmpty(&d.InputS3Configuration.S3BucketOwner, rec.InputOwner)
	setIfNotEmpty(&d.OutputS3Configuration.S3KeyPrefix, rec.OutputPrefix)
	setIfNotEmpty(&d.OutputS3Configuration.S3BucketOwner, rec.OutputOwner)
	setIfNotEmpty(&d.OutputS3Configuration.S3SseKmsKeyId, rec.OutputSseKmsKeyID)
	setIfNotEmpty(&d.FailureCode, rec.FailureCode)
	setIfNotEmpty(&d.FailureMessage, rec.FailureMessage)

	for _, ot := range rec.OutputTypes {
		d.OutputS3Configuration.OutputType = append(d.OutputS3Configuration.OutputType, types.OutputTypeEnum(ot))
	}

	if rec.MaxWriteRequestUS > 0 {
		d.MaxWriteRequestUnits = aws.Int64(rec.MaxWriteRequestUS)
	}

	if !rec.EndTime.IsZero() {
		d.EndTime = aws.Time(rec.EndTime)
	}

	if rec.TableBytes > 0 {
		d.BulkOperationUsage = []types.BulkOperationUsage{{
			TableName: aws.String(rec.TableName),
			Table:     &types.BulkOperationBytes{BulkPutBytes: aws.Int64(rec.TableBytes)},
		}}
	}

	return d
}

func setIfNotEmpty(dst **string, v string) {
	if v != "" {
		*dst = aws.String(v)
	}
}

func (db *InMemoryDB) lookupBulkOperation(ctx context.Context, bulkARN string) (*storedBulkOperation, error) {
	if bulkARN == "" {
		return nil, NewValidationException("BulkOperationArn is required")
	}

	db.mu.RLock("lookupBulkOperation")
	defer db.mu.RUnlock()

	rec, ok := db.bulkOperations.Get(bulkARN)
	if !ok || db.regionFromARN(bulkARN) != getRegionFromContext(ctx, db) {
		return nil, NewResourceNotFoundException("Bulk operation not found: " + bulkARN)
	}

	cp := *rec

	return &cp, nil
}

// DescribeBulkOperation returns the operation, applying any pending work first.
func (db *InMemoryDB) DescribeBulkOperation(
	ctx context.Context,
	in *dynamodb.DescribeBulkOperationInput,
) (*dynamodb.DescribeBulkOperationOutput, error) {
	if _, err := db.lookupBulkOperation(ctx, aws.ToString(in.BulkOperationArn)); err != nil {
		return nil, err
	}

	db.advanceBulkOperation(ctx, aws.ToString(in.BulkOperationArn))

	rec, err := db.lookupBulkOperation(ctx, aws.ToString(in.BulkOperationArn))
	if err != nil {
		return nil, err
	}

	return &dynamodb.DescribeBulkOperationOutput{BulkOperationDescription: bulkDescription(rec)}, nil
}

// CancelBulkOperation moves an in-flight operation to CANCELLING; it settles on CANCELLED at the
// next observation. Items already written stay.
func (db *InMemoryDB) CancelBulkOperation(
	ctx context.Context,
	in *dynamodb.CancelBulkOperationInput,
) (*dynamodb.CancelBulkOperationOutput, error) {
	bulkARN := aws.ToString(in.BulkOperationArn)
	if _, err := db.lookupBulkOperation(ctx, bulkARN); err != nil {
		return nil, err
	}

	db.mu.Lock("CancelBulkOperation")
	defer db.mu.Unlock()

	rec, ok := db.bulkOperations.Get(bulkARN)
	if !ok {
		return nil, NewResourceNotFoundException("Bulk operation not found: " + bulkARN)
	}

	if bulkOperationTerminal(rec.Status) {
		return nil, NewValidationException("Bulk operation is already " + rec.Status)
	}

	rec.Status = string(types.BulkOperationStatusCancelling)

	return &dynamodb.CancelBulkOperationOutput{
		BulkOperationArn:    aws.String(bulkARN),
		BulkOperationStatus: types.BulkOperationStatusCancelling,
	}, nil
}

// ListBulkOperations lists operations from the past 90 days, newest first.
func (db *InMemoryDB) ListBulkOperations(
	ctx context.Context,
	in *dynamodb.ListBulkOperationsInput,
) (*dynamodb.ListBulkOperationsOutput, error) {
	limit := 0

	if in.MaxResults != nil {
		if *in.MaxResults < 1 {
			return nil, NewValidationException("MaxResults must be at least 1")
		}

		limit = int(*in.MaxResults)
	}

	region := getRegionFromContext(ctx, db)
	cutoff := time.Now().Add(-bulkListWindow)

	all, pending := db.collectBulkOperations(region, cutoff)
	if len(pending) > 0 {
		for _, a := range pending {
			db.advanceBulkOperation(ctx, a)
		}

		all, _ = db.collectBulkOperations(region, cutoff)
	}

	slices.SortFunc(all, func(a, b storedBulkOperation) int {
		if c := b.StartTime.Compare(a.StartTime); c != 0 {
			return c
		}

		return strings.Compare(a.Arn, b.Arn)
	})

	pg := page.New(all, aws.ToString(in.NextToken), limit, defaultBulkListLimit)
	out := &dynamodb.ListBulkOperationsOutput{
		BulkOperationsSummaryList: make([]types.BulkOperationSummary, 0, len(pg.Data)),
	}

	for i := range pg.Data {
		out.BulkOperationsSummaryList = append(out.BulkOperationsSummaryList, bulkSummary(&pg.Data[i]))
	}

	if pg.Next != "" {
		out.NextToken = aws.String(pg.Next)
	}

	return out, nil
}

func (db *InMemoryDB) collectBulkOperations(region string, cutoff time.Time) ([]storedBulkOperation, []string) {
	db.mu.RLock("ListBulkOperations")
	defer db.mu.RUnlock()

	var pending []string

	all := make([]storedBulkOperation, 0, db.bulkOperations.Len())

	for _, rec := range db.bulkOperations.All() {
		if db.regionFromARN(rec.Arn) != region || rec.StartTime.Before(cutoff) {
			continue
		}

		if !bulkOperationTerminal(rec.Status) {
			pending = append(pending, rec.Arn)
		}

		all = append(all, *rec)
	}

	return all, pending
}

func bulkSummary(rec *storedBulkOperation) types.BulkOperationSummary {
	s := types.BulkOperationSummary{
		BulkOperationArn:    aws.String(rec.Arn),
		BulkOperationStatus: types.BulkOperationStatus(rec.Status),
		StartTime:           aws.Time(rec.StartTime),
	}

	if !rec.EndTime.IsZero() {
		s.EndTime = aws.Time(rec.EndTime)
	}

	return s
}

// advanceBulkOperation runs an unclaimed IN_PROGRESS operation, or settles a cancelled one.
func (db *InMemoryDB) advanceBulkOperation(ctx context.Context, bulkARN string) {
	db.mu.Lock("advanceBulkOperation")

	rec, ok := db.bulkOperations.Get(bulkARN)
	if !ok || rec.Claimed || bulkOperationTerminal(rec.Status) {
		db.mu.Unlock()

		return
	}

	rec.Claimed = true

	if rec.Status == string(types.BulkOperationStatusCancelling) {
		db.finishBulkLocked(rec, types.BulkOperationStatusCancelled, bulkFailureCancelled,
			"The bulk operation was cancelled before it wrote any items.")
		db.mu.Unlock()

		return
	}

	snapshot := *rec
	db.mu.Unlock()

	res := db.runBulkPut(context.WithoutCancel(ctx), &snapshot, bulkARN)

	db.mu.Lock("advanceBulkOperation")
	defer db.mu.Unlock()

	rec, ok = db.bulkOperations.Get(bulkARN)
	if !ok {
		return
	}

	rec.ProcessedItems, rec.FailedItems, rec.ProcessedBytes, rec.TableBytes =
		res.processed, res.failed, res.bytes, res.tableBytes

	switch {
	case rec.Status == string(types.BulkOperationStatusCancelling):
		db.finishBulkLocked(rec, types.BulkOperationStatusCancelled, bulkFailureCancelled,
			"The bulk operation was cancelled; items already written were kept.")
	case res.failCode != "":
		db.finishBulkLocked(rec, types.BulkOperationStatusFailed, res.failCode, res.failMessage)
	case res.failed > 0:
		db.finishBulkLocked(rec, types.BulkOperationStatusCompletedWithErrors, "", "")
	default:
		db.finishBulkLocked(rec, types.BulkOperationStatusCompleted, "", "")
	}
}

func (db *InMemoryDB) finishBulkLocked(
	rec *storedBulkOperation, status types.BulkOperationStatus, code, message string,
) {
	rec.Status = string(status)
	rec.FailureCode, rec.FailureMessage = code, message
	rec.EndTime = time.Now()
}

type bulkRunResult struct {
	failCode    string
	failMessage string
	processed   int64
	failed      int64
	bytes       int64
	tableBytes  int64
}

type bulkItemFailure struct {
	Item         map[string]any `json:"Item"`
	ErrorMessage string         `json:"ErrorMessage"`
}

func (db *InMemoryDB) bulkCancelled(bulkARN string) bool {
	db.mu.RLock("bulkCancelled")
	defer db.mu.RUnlock()

	rec, ok := db.bulkOperations.Get(bulkARN)

	return ok && rec.Status == string(types.BulkOperationStatusCancelling)
}

func (db *InMemoryDB) runBulkPut(ctx context.Context, rec *storedBulkOperation, bulkARN string) bulkRunResult {
	var res bulkRunResult

	s3 := db.s3Backend()
	if s3 == nil {
		res.failCode, res.failMessage = "S3Unavailable", "no S3 backend is available to read the input objects"

		return res
	}

	if rec.InputFormat != string(types.BulkOperationInputFormatDynamodbJson) {
		res.failCode, res.failMessage = errCodeInputFormat, "unsupported input format: "+rec.InputFormat

		return res
	}

	keys, err := listSourceKeys(ctx, s3, rec.InputBucket, rec.InputPrefix)
	if err != nil {
		res.failCode, res.failMessage = "InputS3Error", err.Error()

		return res
	}

	var failures []bulkItemFailure

	for _, key := range keys {
		if db.bulkCancelled(bulkARN) {
			break
		}

		keyFailures, ok := db.bulkPutObject(ctx, s3, rec, bulkARN, key, &res)
		failures = append(failures, keyFailures...)

		if !ok {
			break
		}
	}

	if res.failCode == "" && len(failures) > 0 && slices.Contains(rec.OutputTypes, string(types.OutputTypeEnumError)) {
		if wErr := writeBulkErrors(ctx, s3, rec, bulkARN, failures); wErr != nil {
			res.failCode, res.failMessage = "OutputS3Error", wErr.Error()
		}
	}

	return res
}

// bulkPutObject writes one source object's items; false means the run must stop on an input error.
func (db *InMemoryDB) bulkPutObject(
	ctx context.Context, s3 S3Accessor, rec *storedBulkOperation, bulkARN, key string, res *bulkRunResult,
) ([]bulkItemFailure, bool) {
	data, err := readBulkSourceObject(ctx, s3, rec.InputBucket, key, types.InputCompressionType(rec.InputCompression))
	if err != nil {
		res.failCode, res.failMessage = "InputS3Error", err.Error()

		return nil, false
	}

	items, err := parseImportItems(data, types.InputFormatDynamodbJson, nil)
	if err != nil {
		res.failCode, res.failMessage = errCodeInputFormat, err.Error()

		return nil, false
	}

	res.bytes += int64(len(data))

	var failures []bulkItemFailure

	for i, item := range items {
		if i%bulkCancelCheckEvery == 0 && db.bulkCancelled(bulkARN) {
			break
		}

		res.processed++

		if putErr := db.putImportedItem(ctx, rec.TableName, item); putErr != nil {
			res.failed++
			failures = append(failures, bulkItemFailure{Item: item, ErrorMessage: putErr.Error()})

			continue
		}

		if raw, mErr := json.Marshal(item, jsonx.V1()); mErr == nil {
			res.tableBytes += int64(len(raw))
		}
	}

	return failures, true
}

func readBulkSourceObject(
	ctx context.Context, s3 S3Accessor, bucket, key string, compression types.InputCompressionType,
) ([]byte, error) {
	if compression != types.InputCompressionTypeZstd {
		return readSourceObject(ctx, s3, bucket, key, compression)
	}

	raw, err := readSourceObject(ctx, s3, bucket, key, types.InputCompressionTypeNone)
	if err != nil {
		return nil, err
	}

	dec, err := zstd.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("zstd import source object %q: %w", key, err)
	}
	defer dec.Close()

	out, err := io.ReadAll(io.LimitReader(dec, maxImportObjectBytes))
	if err != nil {
		return nil, fmt.Errorf("zstd import source object %q: %w", key, err)
	}

	return out, nil
}

func writeBulkErrors(
	ctx context.Context, s3 S3Accessor, rec *storedBulkOperation, bulkARN string, failures []bulkItemFailure,
) error {
	var buf bytes.Buffer

	for _, f := range failures {
		line, err := json.Marshal(f, jsonx.V1())
		if err != nil {
			return fmt.Errorf("encode failed item: %w", err)
		}

		buf.Write(line)
		buf.WriteByte('\n')
	}

	prefix := strings.TrimSuffix(rec.OutputPrefix, "/")
	if prefix != "" {
		prefix += "/"
	}

	key := prefix + "AWSDynamoDB/bulk-operation/" + bulkARN[strings.LastIndex(bulkARN, "/")+1:] + "/errors.json"

	_, err := s3.PutObject(ctx, &s3sdk.PutObjectInput{
		Bucket: aws.String(rec.OutputBucket), Key: aws.String(key), Body: bytes.NewReader(buf.Bytes()),
	})
	if err != nil {
		return fmt.Errorf("write bulk operation errors: %w", err)
	}

	return nil
}
