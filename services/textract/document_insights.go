package textract

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	s3URIScheme          = "s3://"
	insightsErrorType    = "OutputWriteFailure"
	insightsModelVersion = "DocumentInsightsModelVersion"
)

func buildInsightsJobARN(region, accountID, id string) string {
	return arn.Build("textract", region, accountID, "insights-job/"+id)
}

func cloneInsightsJob(j *InsightsJob) *InsightsJob {
	cp := *j
	cp.Tags = cloneTags(j.Tags)
	cp.Blueprints = slices.Clone(j.Blueprints)

	return &cp
}

// splitS3URI parses s3://bucket[/key]; key is empty for a bare bucket URI.
func splitS3URI(uri string) (string, string, bool) {
	rest, ok := strings.CutPrefix(uri, s3URIScheme)
	if !ok || rest == "" {
		return "", "", false
	}
	bucket, key, _ := strings.Cut(rest, "/")

	return bucket, key, bucket != ""
}

// StartDocumentInsightsInput carries the StartDocumentInsights request members.
type StartDocumentInsightsInput struct {
	Tags          map[string]string
	Encryption    *EncryptionConfig
	InputS3URI    string
	OutputS3URI   string
	ProjectArn    string
	Blueprints    []BlueprintRef
	EventBridgeOn bool
}

// StartDocumentInsights creates an asynchronous insights job whose result is written to the output S3 location.
func (b *InMemoryBackend) StartDocumentInsights(
	ctx context.Context,
	in StartDocumentInsightsInput,
) (*InsightsJob, error) {
	region := getRegion(ctx, b.region)

	b.mu.Lock("StartDocumentInsights")
	defer b.mu.Unlock()

	if p := in.ProjectArn; p != "" {
		if _, ok := b.projects.Get(p); !ok {
			return nil, fmt.Errorf("%w: project %s not found", ErrResourceNotFound, p)
		}
	}
	if err := b.checkBlueprintRefsLocked(in.Blueprints); err != nil {
		return nil, err
	}

	job := &InsightsJob{
		ARN:           buildInsightsJobARN(region, b.accountID, awsid.NewN("", insightsJobIDLen)),
		Region:        region,
		Status:        jobStatusInProgress,
		InputS3URI:    in.InputS3URI,
		OutputS3URI:   in.OutputS3URI,
		ProjectArn:    in.ProjectArn,
		Blueprints:    slices.Clone(in.Blueprints),
		Tags:          cloneTags(in.Tags),
		EventBridgeOn: in.EventBridgeOn,
		CreationTime:  time.Now().UTC(),
	}
	if in.Encryption != nil {
		enc := *in.Encryption
		enc.KmsEncryptionContext = maps.Clone(in.Encryption.KmsEncryptionContext)
		job.Encryption = &enc
	}
	b.insightsJobs.Put(job)

	if b.asyncJobDelay == 0 {
		b.completeInsightsJobLocked(job)

		return cloneInsightsJob(job), nil
	}

	key := job.ARN
	b.runDelayed(b.asyncJobDelay, func() {
		b.mu.Lock("StartDocumentInsights-complete")
		defer b.mu.Unlock()

		if j, ok := b.insightsJobs.Get(key); ok {
			b.completeInsightsJobLocked(j)
		}
	})

	return cloneInsightsJob(job), nil
}

func (b *InMemoryBackend) completeInsightsJobLocked(j *InsightsJob) {
	j.Status = jobStatusSucceeded

	bucket, prefix, _ := splitS3URI(j.OutputS3URI)
	_, jobID, _ := strings.Cut(j.ARN, "insights-job/")
	page := map[string]any{
		keyDocumentMetadata:  documentMetadata{Pages: 1},
		"Blocks":             syntheticBlocks(j.InputS3URI),
		"ProjectArn":         j.ProjectArn,
		"Blueprints":         j.Blueprints,
		insightsModelVersion: modelVersion10,
	}
	if !b.writeJobOutputLocked(&OutputConfig{S3Bucket: bucket, S3Prefix: prefix}, jobID, page) {
		j.Status = jobStatusFailed
		j.ErrorType = insightsErrorType
		j.ErrorMessage = outputWriteFailure
	}
}

// GetDocumentInsights returns the job's status and output location.
func (b *InMemoryBackend) GetDocumentInsights(_ context.Context, jobARN string) (*InsightsJob, error) {
	b.mu.RLock("GetDocumentInsights")
	defer b.mu.RUnlock()

	j, ok := b.insightsJobs.Get(jobARN)
	if !ok {
		return nil, fmt.Errorf("%w: document insights job %s not found", ErrResourceNotFound, jobARN)
	}

	return cloneInsightsJob(j), nil
}
