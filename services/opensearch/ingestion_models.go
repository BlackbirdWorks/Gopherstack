package opensearch

import "time"

const (
	opCreateIngestionJob    = "CreateIngestionJob"
	opGetIngestionJob       = "GetIngestionJob"
	opListIngestionJobs     = "ListIngestionJobs"
	opCancelIngestionJob    = "CancelIngestionJob"
	opCreateIngestionStream = "CreateIngestionStream"
	opGetIngestionStream    = "GetIngestionStream"
	opListIngestionStreams  = "ListIngestionStreams"
	opDeleteIngestionStream = "DeleteIngestionStream"

	kindIngestionJob    = "ingestionJob"
	kindIngestionStream = "ingestionStream"

	wireDomainName = insightEntityTypeDomainName
	wireDomainArn  = "DomainArn"
	wireDiverged   = "Diverged"
	wireSourceOnly = "SourceOnly"
	wireTargetOnly = "TargetOnly"

	maxRoutePartsWithAction = 4
	maxResultsClamp         = 1000
	s3ScanBufferBytes       = 64 * 1024

	ingestScopeDomain     = "domain"
	ingestScopeCollection = "collection"

	ingestJobCreating     = "CREATING"
	ingestJobCompleted    = "COMPLETED"
	ingestJobCancelling   = "CANCELLING"
	ingestJobCancelled    = "CANCELLED"
	ingestJobFailed       = "FAILED"
	ingestStreamCreating  = "CREATING"
	ingestStreamActive    = "ACTIVE"
	ingestStreamDeleting  = "DELETING"
	ingestStreamDeleted   = "DELETED"
	ingestStateStarting   = "STARTING"
	ingestStateComplete   = "INGESTION_COMPLETE"
	ingestStateStopped    = "STOPPED"
	ingestStateFailed     = "FAILED"
	ingestIssueSrcMissing = "SOURCE_RESOURCE_NOT_FOUND"
	ingestIssueDstMissing = "DESTINATION_RESOURCE_NOT_FOUND"
	ingestScanEnabled     = "ENABLED"
	ingestScanDisabled    = "DISABLED"

	maxIngestionTags    = 50
	maxStreamBuckets    = 5
	ingestionPageLimit  = 100
	ingestionFailureKey = "key"
)

// IngestionIssue is an alert or failure reason attached to a job or stream.
type IngestionIssue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// IngestionStats counts the S3 objects a job or stream processed.
type IngestionStats struct {
	Discovered int64 `json:"discovered"`
	Ingested   int64 `json:"ingested"`
	Failed     int64 `json:"failed"`
}

// IngestionJob is a one-shot S3 ingestion into a domain index or collection index.
type IngestionJob struct {
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
	SettleAt       time.Time         `json:"settleAt"`
	Tags           map[string]string `json:"tags,omitempty"`
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Scope          string            `json:"scope"`
	ScopeID        string            `json:"scopeId"`
	ARN            string            `json:"arn"`
	ScopeARN       string            `json:"scopeArn,omitempty"`
	ClientToken    string            `json:"clientToken,omitempty"`
	IndexName      string            `json:"indexName"`
	FailureIndex   string            `json:"failureIndex,omitempty"`
	Bucket         string            `json:"bucket"`
	BucketOwner    string            `json:"bucketOwner,omitempty"`
	KeyPrefix      string            `json:"keyPrefix,omitempty"`
	FinalStatus    string            `json:"finalStatus"`
	FinalState     string            `json:"finalState"`
	FailureReasons []IngestionIssue  `json:"failureReasons,omitempty"`
	Stats          IngestionStats    `json:"stats"`
	Revision       int64             `json:"revision"`
}

// StreamBucket is one bucket an ingestion stream reads from.
type StreamBucket struct {
	Bucket      string `json:"bucket"`
	Owner       string `json:"owner,omitempty"`
	InitialScan string `json:"initialScan,omitempty"`
}

// IngestionStream is a continuous S3 ingestion configuration.
type IngestionStream struct {
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
	SettleAt     time.Time         `json:"settleAt"`
	Tags         map[string]string `json:"tags,omitempty"`
	ClientToken  string            `json:"clientToken,omitempty"`
	IndexName    string            `json:"indexName"`
	Scope        string            `json:"scope"`
	ScopeID      string            `json:"scopeId"`
	ARN          string            `json:"arn"`
	ScopeARN     string            `json:"scopeArn,omitempty"`
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	FailureIndex string            `json:"failureIndex,omitempty"`
	RoleARN      string            `json:"roleArn"`
	SqsARN       string            `json:"sqsArn"`
	Buckets      []StreamBucket    `json:"buckets"`
	Alerts       []IngestionIssue  `json:"alerts,omitempty"`
	Stats        IngestionStats    `json:"stats"`
	Revision     int64             `json:"revision"`
	Deleting     bool              `json:"deleting,omitempty"`
}

// IngestionJobView is the observable form of a job at one instant.
type IngestionJobView struct {
	Status string
	State  string
	IngestionJob
}

// IngestionStreamView is the observable form of a stream at one instant.
type IngestionStreamView struct {
	Status string
	State  string
	IngestionStream
}

// IngestionSpec carries the create-time fields shared by jobs and streams.
type IngestionSpec struct {
	ClientToken  string
	Tags         map[string]string
	ScopeID      string
	Name         string
	IndexName    string
	FailureIndex string
	Bucket       string
	BucketOwner  string
	KeyPrefix    string
	RoleARN      string
	SqsARN       string
	Buckets      []StreamBucket
}

func ingestionJobKeyFn(v *IngestionJob) string { return v.ID }

func ingestionStreamKeyFn(v *IngestionStream) string { return v.ID }
