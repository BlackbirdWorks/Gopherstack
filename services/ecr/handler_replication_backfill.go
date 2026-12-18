package ecr

import (
	"context"
)

type backfillDestinationWire struct {
	Region     string `json:"region"`
	RegistryID string `json:"registryId"`
}

type backfillProgressWire struct {
	FailureCodes              []string `json:"failureCodes"`
	TotalReplicationCount     int32    `json:"totalReplicationCount"`
	CompletedReplicationCount int32    `json:"completedReplicationCount"`
	FailedReplicationCount    int32    `json:"failedReplicationCount"`
}

type startReplicationBackfillInput struct {
	Destination *backfillDestinationWire `json:"destination"`
	RegistryID  string                   `json:"registryId,omitempty"`
}

type stopReplicationBackfillInput struct {
	ReplicationBackfillID string `json:"replicationBackfillId"`
	RegistryID            string `json:"registryId,omitempty"`
}

type backfillStateOutput struct {
	Destination           backfillDestinationWire `json:"destination"`
	RegistryID            string                  `json:"registryId"`
	ReplicationBackfillID string                  `json:"replicationBackfillId"`
	Status                string                  `json:"status"`
	StartedAt             float64                 `json:"startedAt"`
}

type backfillSummaryWire struct {
	Destination           backfillDestinationWire `json:"destination"`
	Progress              *backfillProgressWire   `json:"progress,omitempty"`
	ReplicationBackfillID string                  `json:"replicationBackfillId"`
	Status                string                  `json:"status"`
	FailureCode           string                  `json:"failureCode,omitempty"`
	StartedAt             float64                 `json:"startedAt"`
	EndedAt               float64                 `json:"endedAt,omitempty"`
}

type listReplicationBackfillsInput struct {
	MaxResults *int32 `json:"maxResults,omitempty"`
	NextToken  string `json:"nextToken,omitempty"`
	RegistryID string `json:"registryId,omitempty"`
}

type listReplicationBackfillsOutput struct {
	RegistryID string                `json:"registryId"`
	NextToken  string                `json:"nextToken,omitempty"`
	Backfills  []backfillSummaryWire `json:"backfills"`
}

type describeReplicationBackfillResultsInput struct {
	MaxResults            *int32 `json:"maxResults,omitempty"`
	ReplicationBackfillID string `json:"replicationBackfillId"`
	NextToken             string `json:"nextToken,omitempty"`
	RegistryID            string `json:"registryId,omitempty"`
	ResultStatusFilter    string `json:"resultStatusFilter,omitempty"`
}

type backfillResultWire struct {
	ImageID        ImageIdentifier `json:"imageId"`
	RepositoryName string          `json:"repositoryName"`
	Status         string          `json:"status"`
	FailureCode    string          `json:"failureCode,omitempty"`
}

type describeReplicationBackfillResultsOutput struct {
	RegistryID string               `json:"registryId"`
	NextToken  string               `json:"nextToken,omitempty"`
	Results    []backfillResultWire `json:"results"`
	backfillSummaryWire
}

func (r *ReplicationBackfill) destination() backfillDestinationWire {
	return backfillDestinationWire{Region: r.DestRegion, RegistryID: r.DestRegistryID}
}

func (r *ReplicationBackfill) summary() backfillSummaryWire {
	s := backfillSummaryWire{
		Destination: r.destination(), ReplicationBackfillID: r.ID, Status: r.Status, FailureCode: r.FailureCode,
		StartedAt: epochOrZero(r.StartedAt), EndedAt: epochOrZero(r.EndedAt),
	}

	if r.ProgressVisible {
		codes := r.FailureCodes
		if codes == nil {
			codes = []string{}
		}

		s.Progress = &backfillProgressWire{
			TotalReplicationCount: r.TotalCount, CompletedReplicationCount: r.CompletedCount,
			FailedReplicationCount: r.FailedCount, FailureCodes: codes,
		}
	}

	return s
}

func (r *ReplicationBackfill) state() *backfillStateOutput {
	return &backfillStateOutput{
		Destination: r.destination(), RegistryID: r.RegistryID, ReplicationBackfillID: r.ID,
		Status: r.Status, StartedAt: epochOrZero(r.StartedAt),
	}
}

func (h *Handler) handleStartReplicationBackfill(
	ctx context.Context, in *startReplicationBackfillInput,
) (*backfillStateOutput, error) {
	var dest backfillDestinationWire
	if in.Destination != nil {
		dest = *in.Destination
	}

	rec, err := h.Backend.StartReplicationBackfill(ctx, in.RegistryID, dest.Region, dest.RegistryID)
	if err != nil {
		return nil, err
	}

	return rec.state(), nil
}

func (h *Handler) handleStopReplicationBackfill(
	ctx context.Context, in *stopReplicationBackfillInput,
) (*backfillStateOutput, error) {
	rec, err := h.Backend.StopReplicationBackfill(ctx, in.RegistryID, in.ReplicationBackfillID)
	if err != nil {
		return nil, err
	}

	return rec.state(), nil
}

func (h *Handler) handleListReplicationBackfills(
	ctx context.Context, in *listReplicationBackfillsInput,
) (*listReplicationBackfillsOutput, error) {
	var maxResults int
	if in.MaxResults != nil {
		maxResults = int(*in.MaxResults)
		if maxResults < 1 {
			return nil, ErrBackfillValidation
		}
	}

	p, err := h.Backend.ListReplicationBackfills(ctx, in.RegistryID, in.NextToken, maxResults)
	if err != nil {
		return nil, err
	}

	out := &listReplicationBackfillsOutput{
		RegistryID: h.Backend.AccountID(), NextToken: p.Next, Backfills: make([]backfillSummaryWire, 0, len(p.Data)),
	}
	for i := range p.Data {
		out.Backfills = append(out.Backfills, p.Data[i].summary())
	}

	return out, nil
}

func (h *Handler) handleDescribeReplicationBackfillResults(
	ctx context.Context, in *describeReplicationBackfillResultsInput,
) (*describeReplicationBackfillResultsOutput, error) {
	var maxResults int
	if in.MaxResults != nil {
		maxResults = int(*in.MaxResults)
		if maxResults < 1 {
			return nil, ErrBackfillValidation
		}
	}

	rec, p, err := h.Backend.DescribeReplicationBackfillResults(
		ctx, in.RegistryID, in.ReplicationBackfillID, in.ResultStatusFilter, in.NextToken, maxResults)
	if err != nil {
		return nil, err
	}

	out := &describeReplicationBackfillResultsOutput{
		backfillSummaryWire: rec.summary(), RegistryID: rec.RegistryID, NextToken: p.Next,
		Results: make([]backfillResultWire, 0, len(p.Data)),
	}

	for _, r := range p.Data {
		out.Results = append(out.Results, backfillResultWire{
			ImageID:        ImageIdentifier{ImageDigest: r.ImageDigest, ImageTag: r.ImageTag},
			RepositoryName: r.RepositoryName, Status: r.Status, FailureCode: r.FailureCode,
		})
	}

	return out, nil
}
