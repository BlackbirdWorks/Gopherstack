package dynamodb

import (
	"context"
	"encoding/json/v2"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdkDDB "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	opStartBulkPutItems     = "StartBulkPutItems"
	opDescribeBulkOperation = "DescribeBulkOperation"
	opCancelBulkOperation   = "CancelBulkOperation"
	opListBulkOperations    = "ListBulkOperations"
)

type bulkInputS3Wire struct {
	InputFormat          string `json:"InputFormat,omitempty"`
	S3Bucket             string `json:"S3Bucket,omitempty"`
	InputCompressionType string `json:"InputCompressionType,omitempty"`
	S3BucketOwner        string `json:"S3BucketOwner,omitempty"`
	S3KeyPrefix          string `json:"S3KeyPrefix,omitempty"`
}

type bulkOutputS3Wire struct {
	S3Bucket       string   `json:"S3Bucket,omitempty"`
	S3BucketOwner  string   `json:"S3BucketOwner,omitempty"`
	S3KeyPrefix    string   `json:"S3KeyPrefix,omitempty"`
	S3SseAlgorithm string   `json:"S3SseAlgorithm,omitempty"`
	S3SseKmsKeyID  string   `json:"S3SseKmsKeyId,omitempty"`
	OutputType     []string `json:"OutputType,omitempty"`
}

type startBulkPutItemsWire struct {
	InputS3Configuration  *bulkInputS3Wire  `json:"InputS3Configuration"`
	OutputS3Configuration *bulkOutputS3Wire `json:"OutputS3Configuration"`
	MaxWriteRequestUnits  *int64            `json:"MaxWriteRequestUnits"`
	TableName             string            `json:"TableName"`
	ClientToken           string            `json:"ClientToken"`
	PerformanceTier       string            `json:"PerformanceTier"`
}

type bulkBytesWire struct {
	BulkPutBytes int64 `json:"BulkPutBytes"`
}

type bulkUsageWire struct {
	Table     *bulkBytesWire `json:"Table,omitempty"`
	TableName string         `json:"TableName,omitempty"`
}

type bulkTableDetailWire struct {
	TableID   string `json:"TableId,omitempty"`
	TableName string `json:"TableName,omitempty"`
}

type bulkDescriptionWire struct {
	InputS3Configuration  *bulkInputS3Wire      `json:"InputS3Configuration,omitempty"`
	OutputS3Configuration *bulkOutputS3Wire     `json:"OutputS3Configuration,omitempty"`
	MaxWriteRequestUnits  *int64                `json:"MaxWriteRequestUnits,omitempty"`
	ProcessedInputBytes   *int64                `json:"ProcessedInputBytes,omitempty"`
	TotalInputBytes       *int64                `json:"TotalInputBytes,omitempty"`
	StartTime             *float64              `json:"StartTime,omitempty"`
	EndTime               *float64              `json:"EndTime,omitempty"`
	BulkOperationArn      string                `json:"BulkOperationArn"`
	BulkOperationStatus   string                `json:"BulkOperationStatus"`
	ClientToken           string                `json:"ClientToken,omitempty"`
	FailureCode           string                `json:"FailureCode,omitempty"`
	FailureMessage        string                `json:"FailureMessage,omitempty"`
	PerformanceTier       string                `json:"PerformanceTier,omitempty"`
	BulkOperationUsage    []bulkUsageWire       `json:"BulkOperationUsage,omitempty"`
	TableDetails          []bulkTableDetailWire `json:"TableDetails,omitempty"`
	FailedItemCount       int64                 `json:"FailedItemCount"`
	ProcessedItemCount    int64                 `json:"ProcessedItemCount"`
}

type bulkDescriptionOutputWire struct {
	BulkOperationDescription bulkDescriptionWire `json:"BulkOperationDescription"`
}

type bulkARNInputWire struct {
	BulkOperationArn string `json:"BulkOperationArn"`
}

type cancelBulkOutputWire struct {
	BulkOperationArn    string `json:"BulkOperationArn"`
	BulkOperationStatus string `json:"BulkOperationStatus"`
}

type listBulkInputWire struct {
	MaxResults *int32 `json:"MaxResults"`
	NextToken  string `json:"NextToken"`
}

type bulkSummaryWire struct {
	StartTime           *float64 `json:"StartTime,omitempty"`
	EndTime             *float64 `json:"EndTime,omitempty"`
	BulkOperationArn    string   `json:"BulkOperationArn"`
	BulkOperationStatus string   `json:"BulkOperationStatus"`
}

type listBulkOutputWire struct {
	NextToken                 string            `json:"NextToken,omitempty"`
	BulkOperationsSummaryList []bulkSummaryWire `json:"BulkOperationsSummaryList"`
}

func epochPtr(t *time.Time) *float64 {
	if t == nil {
		return nil
	}

	v := float64(t.Unix())

	return &v
}

func bulkDescriptionToWire(d *types.BulkOperationDescription) bulkDescriptionWire {
	w := bulkDescriptionWire{
		BulkOperationArn:     aws.ToString(d.BulkOperationArn),
		BulkOperationStatus:  string(d.BulkOperationStatus),
		ClientToken:          aws.ToString(d.ClientToken),
		FailureCode:          aws.ToString(d.FailureCode),
		FailureMessage:       aws.ToString(d.FailureMessage),
		PerformanceTier:      string(d.PerformanceTier),
		MaxWriteRequestUnits: d.MaxWriteRequestUnits,
		ProcessedInputBytes:  d.ProcessedInputBytes,
		TotalInputBytes:      d.TotalInputBytes,
		FailedItemCount:      d.FailedItemCount,
		ProcessedItemCount:   d.ProcessedItemCount,
		StartTime:            epochPtr(d.StartTime),
		EndTime:              epochPtr(d.EndTime),
	}

	if s := d.InputS3Configuration; s != nil {
		w.InputS3Configuration = &bulkInputS3Wire{
			InputFormat: string(s.InputFormat), S3Bucket: aws.ToString(s.S3Bucket),
			InputCompressionType: string(s.InputCompressionType), S3BucketOwner: aws.ToString(s.S3BucketOwner),
			S3KeyPrefix: aws.ToString(s.S3KeyPrefix),
		}
	}

	if o := d.OutputS3Configuration; o != nil {
		ow := &bulkOutputS3Wire{
			S3Bucket: aws.ToString(o.S3Bucket), S3BucketOwner: aws.ToString(o.S3BucketOwner),
			S3KeyPrefix: aws.ToString(o.S3KeyPrefix), S3SseAlgorithm: string(o.S3SseAlgorithm),
			S3SseKmsKeyID: aws.ToString(o.S3SseKmsKeyId),
		}

		for _, ot := range o.OutputType {
			ow.OutputType = append(ow.OutputType, string(ot))
		}

		w.OutputS3Configuration = ow
	}

	for _, u := range d.BulkOperationUsage {
		uw := bulkUsageWire{TableName: aws.ToString(u.TableName)}
		if u.Table != nil {
			uw.Table = &bulkBytesWire{BulkPutBytes: aws.ToInt64(u.Table.BulkPutBytes)}
		}

		w.BulkOperationUsage = append(w.BulkOperationUsage, uw)
	}

	for _, td := range d.TableDetails {
		w.TableDetails = append(w.TableDetails,
			bulkTableDetailWire{TableID: aws.ToString(td.TableId), TableName: aws.ToString(td.TableName)})
	}

	return w
}

func (h *DynamoDBHandler) handleStartBulkPutItems(ctx context.Context, body []byte) (any, error) {
	var req startBulkPutItemsWire
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, err
	}

	in := &sdkDDB.StartBulkPutItemsInput{
		TableName:            aws.String(req.TableName),
		MaxWriteRequestUnits: req.MaxWriteRequestUnits,
		PerformanceTier:      types.BulkOperationPerformanceTier(req.PerformanceTier),
	}

	if req.ClientToken != "" {
		in.ClientToken = aws.String(req.ClientToken)
	}

	if s := req.InputS3Configuration; s != nil {
		in.InputS3Configuration = &types.InputS3Configuration{
			InputFormat: types.BulkOperationInputFormat(s.InputFormat), S3Bucket: aws.String(s.S3Bucket),
			InputCompressionType: types.InputCompressionType(s.InputCompressionType),
			S3BucketOwner:        optString(s.S3BucketOwner), S3KeyPrefix: optString(s.S3KeyPrefix),
		}
	}

	if o := req.OutputS3Configuration; o != nil {
		out := &types.OutputS3Configuration{
			S3Bucket: aws.String(o.S3Bucket), S3BucketOwner: optString(o.S3BucketOwner),
			S3KeyPrefix: optString(o.S3KeyPrefix), S3SseAlgorithm: types.S3SseAlgorithm(o.S3SseAlgorithm),
			S3SseKmsKeyId: optString(o.S3SseKmsKeyID),
		}

		for _, ot := range o.OutputType {
			out.OutputType = append(out.OutputType, types.OutputTypeEnum(ot))
		}

		in.OutputS3Configuration = out
	}

	out, err := h.Backend.StartBulkPutItems(ctx, in)
	if err != nil {
		return nil, err
	}

	return &bulkDescriptionOutputWire{
		BulkOperationDescription: bulkDescriptionToWire(out.BulkOperationDescription),
	}, nil
}

func optString(s string) *string {
	if s == "" {
		return nil
	}

	return aws.String(s)
}

func (h *DynamoDBHandler) handleDescribeBulkOperation(ctx context.Context, body []byte) (any, error) {
	var req bulkARNInputWire
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, err
	}

	out, err := h.Backend.DescribeBulkOperation(ctx, &sdkDDB.DescribeBulkOperationInput{
		BulkOperationArn: aws.String(req.BulkOperationArn),
	})
	if err != nil {
		return nil, err
	}

	return &bulkDescriptionOutputWire{
		BulkOperationDescription: bulkDescriptionToWire(out.BulkOperationDescription),
	}, nil
}

func (h *DynamoDBHandler) handleCancelBulkOperation(ctx context.Context, body []byte) (any, error) {
	var req bulkARNInputWire
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, err
	}

	out, err := h.Backend.CancelBulkOperation(ctx, &sdkDDB.CancelBulkOperationInput{
		BulkOperationArn: aws.String(req.BulkOperationArn),
	})
	if err != nil {
		return nil, err
	}

	return &cancelBulkOutputWire{
		BulkOperationArn:    aws.ToString(out.BulkOperationArn),
		BulkOperationStatus: string(out.BulkOperationStatus),
	}, nil
}

func (h *DynamoDBHandler) handleListBulkOperations(ctx context.Context, body []byte) (any, error) {
	var req listBulkInputWire
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, err
	}

	in := &sdkDDB.ListBulkOperationsInput{MaxResults: req.MaxResults, NextToken: optString(req.NextToken)}

	out, err := h.Backend.ListBulkOperations(ctx, in)
	if err != nil {
		return nil, err
	}

	w := &listBulkOutputWire{
		NextToken:                 aws.ToString(out.NextToken),
		BulkOperationsSummaryList: make([]bulkSummaryWire, 0, len(out.BulkOperationsSummaryList)),
	}

	for _, s := range out.BulkOperationsSummaryList {
		w.BulkOperationsSummaryList = append(w.BulkOperationsSummaryList, bulkSummaryWire{
			BulkOperationArn:    aws.ToString(s.BulkOperationArn),
			BulkOperationStatus: string(s.BulkOperationStatus),
			StartTime:           epochPtr(s.StartTime),
			EndTime:             epochPtr(s.EndTime),
		})
	}

	return w, nil
}
