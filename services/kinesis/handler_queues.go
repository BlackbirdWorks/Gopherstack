package kinesis

import (
	"context"
	"encoding/json/v2"
	"net/http"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

type jsonDeadLetterConfiguration struct {
	MaxReceiveCount *int   `json:"MaxReceiveCount,omitempty"`
	TargetType      string `json:"TargetType"`
}

type jsonQueueAttributes struct {
	DeadLetterConfiguration  *jsonDeadLetterConfiguration `json:"DeadLetterConfiguration,omitempty"`
	VisibilityTimeoutSeconds *int                         `json:"VisibilityTimeoutSeconds,omitempty"`
}

type jsonQueueStartingPosition struct {
	Timestamp *awstime.EpochTime `json:"Timestamp,omitempty"`
	Type      string             `json:"Type"`
}

type jsonQueueStreamConfiguration struct {
	StartingPosition *jsonQueueStartingPosition `json:"StartingPosition,omitempty"`
	StreamARN        string                     `json:"StreamARN"`
}

type jsonQueueDescription struct {
	QueueAttributes         jsonQueueAttributes            `json:"QueueAttributes"`
	QueueARN                string                         `json:"QueueARN"`
	QueueName               string                         `json:"QueueName"`
	QueueStatus             string                         `json:"QueueStatus"`
	StreamConfigurationList []jsonQueueStreamConfiguration `json:"StreamConfigurationList"`
	QueueCreationTimestamp  float64                        `json:"QueueCreationTimestamp"`
}

type jsonQueueDescriptionResp struct {
	QueueDescription jsonQueueDescription `json:"QueueDescription"`
}

func toJSONQueueAttributes(a *jsonQueueAttributes) *QueueAttributesInput {
	if a == nil {
		return nil
	}

	in := &QueueAttributesInput{VisibilityTimeoutSeconds: a.VisibilityTimeoutSeconds}
	if dl := a.DeadLetterConfiguration; dl != nil {
		in.DeadLetter = &QueueDeadLetterInput{TargetType: dl.TargetType, MaxReceiveCount: dl.MaxReceiveCount}
	}

	return in
}

func toJSONQueueDescription(d *QueueDescription) jsonQueueDescriptionResp {
	pos := &jsonQueueStartingPosition{Type: d.StartPosition.Type}
	if d.StartPosition.Timestamp != nil {
		ts := awstime.NewEpochTime(*d.StartPosition.Timestamp)
		pos.Timestamp = &ts
	}

	dl := &jsonDeadLetterConfiguration{TargetType: d.DeadLetterType}
	if d.DeadLetterType == deadLetterBuiltIn {
		mrc := d.MaxReceiveCount
		dl.MaxReceiveCount = &mrc
	}

	vis := d.VisibilityTO

	return jsonQueueDescriptionResp{QueueDescription: jsonQueueDescription{
		QueueARN:               d.ARN,
		QueueName:              d.Name,
		QueueStatus:            d.Status,
		QueueCreationTimestamp: awstime.Epoch(d.CreatedAt),
		QueueAttributes: jsonQueueAttributes{
			DeadLetterConfiguration:  dl,
			VisibilityTimeoutSeconds: &vis,
		},
		StreamConfigurationList: []jsonQueueStreamConfiguration{{StreamARN: d.StreamARN, StartingPosition: pos}},
	}}
}

func (h *Handler) handleCreateQueue(ctx context.Context, _ *http.Request, body []byte) (any, error) {
	var req struct {
		QueueAttributes         *jsonQueueAttributes           `json:"QueueAttributes"`
		Tags                    map[string]string              `json:"Tags"`
		QueueName               string                         `json:"QueueName"`
		StreamConfigurationList []jsonQueueStreamConfiguration `json:"StreamConfigurationList"`
	}
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, ErrInvalidArgument
	}

	in := &CreateQueueInput{
		QueueName:   req.QueueName,
		Attributes:  toJSONQueueAttributes(req.QueueAttributes),
		Tags:        req.Tags,
		StreamCount: len(req.StreamConfigurationList),
	}

	if len(req.StreamConfigurationList) > 0 {
		cfg := req.StreamConfigurationList[0]
		in.StreamARN = cfg.StreamARN

		if cfg.StartingPosition != nil {
			in.StartType = cfg.StartingPosition.Type

			if cfg.StartingPosition.Timestamp != nil {
				ts := cfg.StartingPosition.Timestamp.Time
				in.StartTimestamp = &ts
			}
		}
	}

	d, err := h.Backend.CreateQueue(ctx, in)
	if err != nil {
		return nil, err
	}

	return toJSONQueueDescription(d), nil
}

type jsonQueueARNReq struct {
	QueueARN string `json:"QueueARN"`
}

func (h *Handler) handleDescribeQueue(ctx context.Context, _ *http.Request, body []byte) (any, error) {
	var req jsonQueueARNReq
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, ErrInvalidArgument
	}

	d, err := h.Backend.DescribeQueue(ctx, req.QueueARN)
	if err != nil {
		return nil, err
	}

	return toJSONQueueDescription(d), nil
}

func (h *Handler) handleUpdateQueue(ctx context.Context, _ *http.Request, body []byte) (any, error) {
	var req struct {
		QueueAttributes *jsonQueueAttributes `json:"QueueAttributes"`
		QueueARN        string               `json:"QueueARN"`
	}
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, ErrInvalidArgument
	}

	d, err := h.Backend.UpdateQueue(ctx, req.QueueARN, toJSONQueueAttributes(req.QueueAttributes))
	if err != nil {
		return nil, err
	}

	return toJSONQueueDescription(d), nil
}

func (h *Handler) handleDeleteQueue(ctx context.Context, _ *http.Request, body []byte) (any, error) {
	var req jsonQueueARNReq
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, ErrInvalidArgument
	}

	return struct{}{}, h.Backend.DeleteQueue(ctx, req.QueueARN)
}

type jsonQueueStreamIdentifier struct {
	StreamARN               string  `json:"StreamARN"`
	StreamCreationTimestamp float64 `json:"StreamCreationTimestamp"`
}

type jsonQueueSummary struct {
	QueueARN               string                      `json:"QueueARN"`
	QueueName              string                      `json:"QueueName"`
	QueueStatus            string                      `json:"QueueStatus"`
	Streams                []jsonQueueStreamIdentifier `json:"Streams"`
	QueueCreationTimestamp float64                     `json:"QueueCreationTimestamp"`
}

func (h *Handler) handleListQueues(ctx context.Context, _ *http.Request, body []byte) (any, error) {
	var req struct {
		NextToken    string `json:"NextToken"`
		StreamFilter []struct {
			StreamCreationTimestamp *awstime.EpochTime `json:"StreamCreationTimestamp"`
			StreamARN               string             `json:"StreamARN"`
		} `json:"StreamFilter"`
		MaxResults int `json:"MaxResults"`
	}
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, ErrInvalidArgument
	}

	in := &ListQueuesInput{MaxResults: req.MaxResults, NextToken: req.NextToken}

	for _, f := range req.StreamFilter {
		fi := QueueStreamFilterInput{StreamARN: f.StreamARN}
		if f.StreamCreationTimestamp != nil {
			ts := f.StreamCreationTimestamp.Time
			fi.CreatedAt = &ts
		}

		in.StreamFilter = append(in.StreamFilter, fi)
	}

	summaries, next, err := h.Backend.ListQueues(ctx, in)
	if err != nil {
		return nil, err
	}

	out := make([]jsonQueueSummary, 0, len(summaries))
	for _, s := range summaries {
		out = append(out, jsonQueueSummary{
			QueueARN:               s.ARN,
			QueueName:              s.Name,
			QueueStatus:            s.Status,
			QueueCreationTimestamp: awstime.Epoch(s.CreatedAt),
			Streams: []jsonQueueStreamIdentifier{{
				StreamARN:               s.StreamARN,
				StreamCreationTimestamp: awstime.Epoch(s.StreamCreatedAt),
			}},
		})
	}

	resp := struct {
		NextToken      string             `json:"NextToken,omitempty"`
		QueueSummaries []jsonQueueSummary `json:"QueueSummaries"`
	}{NextToken: next, QueueSummaries: out}

	return resp, nil
}

type jsonQueueRecord struct {
	PartitionKey                string  `json:"PartitionKey,omitempty"`
	ReceiptHandle               string  `json:"ReceiptHandle"`
	RecordID                    string  `json:"RecordId"`
	Data                        []byte  `json:"Data"`
	ApproximateArrivalTimestamp float64 `json:"ApproximateArrivalTimestamp"`
	FirstReceiveTimestamp       float64 `json:"FirstReceiveTimestamp"`
	ReceiveCount                int     `json:"ReceiveCount"`
}

func (h *Handler) receiveQueueRecords(ctx context.Context, body []byte, dead bool) (any, error) {
	var req struct {
		Limit                    *int   `json:"Limit"`
		VisibilityTimeoutSeconds *int   `json:"VisibilityTimeoutSeconds"`
		WaitTimeSeconds          *int   `json:"WaitTimeSeconds"`
		QueueARN                 string `json:"QueueARN"`
	}
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, ErrInvalidArgument
	}

	in := &ReceiveQueueRecordsInput{
		QueueARN: req.QueueARN, Limit: req.Limit,
		VisibilityTimeoutSeconds: req.VisibilityTimeoutSeconds, WaitTimeSeconds: req.WaitTimeSeconds,
	}

	var (
		records []QueueRecord
		err     error
	)

	if dead {
		records, err = h.Backend.ReceiveDeadLetterQueueRecords(ctx, in)
	} else {
		records, err = h.Backend.ReceiveQueueRecords(ctx, in)
	}

	if err != nil {
		return nil, err
	}

	out := make([]jsonQueueRecord, 0, len(records))
	for _, r := range records {
		out = append(out, jsonQueueRecord{
			ApproximateArrivalTimestamp: awstime.Epoch(r.ApproximateArrivalTimestamp),
			Data:                        r.Data,
			FirstReceiveTimestamp:       awstime.Epoch(r.FirstReceiveTimestamp),
			PartitionKey:                r.PartitionKey,
			ReceiptHandle:               r.ReceiptHandle,
			ReceiveCount:                r.ReceiveCount,
			RecordID:                    r.RecordID,
		})
	}

	return struct {
		QueueRecords []jsonQueueRecord `json:"QueueRecords"`
	}{QueueRecords: out}, nil
}

func (h *Handler) handleReceiveQueueRecords(ctx context.Context, _ *http.Request, body []byte) (any, error) {
	return h.receiveQueueRecords(ctx, body, false)
}

func (h *Handler) handleReceiveDeadLetterQueueRecords(ctx context.Context, _ *http.Request, body []byte) (any, error) {
	return h.receiveQueueRecords(ctx, body, true)
}

type jsonEntryResult struct {
	ReceiptHandle string `json:"ReceiptHandle"`
}

type jsonEntryFailure struct {
	ErrorCode     string `json:"ErrorCode"`
	ErrorMessage  string `json:"ErrorMessage,omitempty"`
	ReceiptHandle string `json:"ReceiptHandle"`
}

type jsonBatchResp struct {
	Failed     []jsonEntryFailure `json:"Failed"`
	Successful []jsonEntryResult  `json:"Successful"`
}

func toJSONBatchResp(r *QueueBatchResult) jsonBatchResp {
	resp := jsonBatchResp{
		Failed:     make([]jsonEntryFailure, 0, len(r.Failed)),
		Successful: make([]jsonEntryResult, 0, len(r.Successful)),
	}

	for _, f := range r.Failed {
		resp.Failed = append(resp.Failed, jsonEntryFailure(f))
	}

	for _, s := range r.Successful {
		resp.Successful = append(resp.Successful, jsonEntryResult{ReceiptHandle: s})
	}

	return resp
}

type jsonHandleEntriesReq struct {
	QueueARN string `json:"QueueARN"`
	Entries  []struct {
		VisibilityTimeoutSeconds *int   `json:"VisibilityTimeoutSeconds"`
		ReceiptHandle            string `json:"ReceiptHandle"`
	} `json:"Entries"`
}

func (r *jsonHandleEntriesReq) handles() []string {
	out := make([]string, len(r.Entries))
	for i, e := range r.Entries {
		out[i] = e.ReceiptHandle
	}

	return out
}

func (h *Handler) acknowledgeQueueRecords(ctx context.Context, body []byte, dead bool) (any, error) {
	var req jsonHandleEntriesReq
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, ErrInvalidArgument
	}

	res, err := h.Backend.AcknowledgeQueueRecords(ctx, req.QueueARN, req.handles(), dead)
	if err != nil {
		return nil, err
	}

	return toJSONBatchResp(res), nil
}

func (h *Handler) handleAcknowledgeQueueRecords(ctx context.Context, _ *http.Request, body []byte) (any, error) {
	return h.acknowledgeQueueRecords(ctx, body, false)
}

func (h *Handler) handleAcknowledgeDeadLetterQueueRecords(
	ctx context.Context, _ *http.Request, body []byte,
) (any, error) {
	return h.acknowledgeQueueRecords(ctx, body, true)
}

func (h *Handler) handleRestoreDeadLetterQueueRecords(ctx context.Context, _ *http.Request, body []byte) (any, error) {
	var req jsonHandleEntriesReq
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, ErrInvalidArgument
	}

	res, err := h.Backend.RestoreDeadLetterQueueRecords(ctx, req.QueueARN, req.handles())
	if err != nil {
		return nil, err
	}

	return toJSONBatchResp(res), nil
}

func (h *Handler) updateQueueRecordsVisibility(ctx context.Context, body []byte, dead bool) (any, error) {
	var req jsonHandleEntriesReq
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, ErrInvalidArgument
	}

	entries := make([]QueueVisibilityEntry, len(req.Entries))
	for i, e := range req.Entries {
		entries[i] = QueueVisibilityEntry{ReceiptHandle: e.ReceiptHandle, TimeoutSeconds: e.VisibilityTimeoutSeconds}
	}

	res, err := h.Backend.UpdateQueueRecordsVisibility(ctx, req.QueueARN, entries, dead)
	if err != nil {
		return nil, err
	}

	return toJSONBatchResp(res), nil
}

func (h *Handler) handleUpdateQueueRecordsVisibility(ctx context.Context, _ *http.Request, body []byte) (any, error) {
	return h.updateQueueRecordsVisibility(ctx, body, false)
}

func (h *Handler) handleUpdateDeadLetterQueueRecordsVisibility(
	ctx context.Context, _ *http.Request, body []byte,
) (any, error) {
	return h.updateQueueRecordsVisibility(ctx, body, true)
}
