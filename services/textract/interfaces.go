package textract

import (
	"context"

	sdk_s3 "github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

// S3Backend is the subset of S3 operations Textract needs to validate that a
// Document/DocumentLocation's S3Object exists, wired via SetS3Backend. When
// unset, S3Object references are stored/echoed but never validated.
type S3Backend interface {
	HeadObject(ctx context.Context, input *sdk_s3.HeadObjectInput) (*sdk_s3.HeadObjectOutput, error)
}

// StorageBackend is the interface for Textract storage operations.
type StorageBackend interface {
	AnalyzeDocument(ctx context.Context, documentURI string) []Block
	AnalyzeExpense(ctx context.Context, documentURI string) []ExpenseDocument
	AnalyzeID(ctx context.Context, documentURIs []string) []IdentityDocument
	CreateAdapter(
		ctx context.Context,
		name, description, autoUpdate string,
		featureTypes []string, tags map[string]string,
	) (*Adapter, error)
	CreateAdapterVersion(ctx context.Context, adapterID string, tags map[string]string) (
		*AdapterVersion, error,
	)
	DeleteAdapter(ctx context.Context, adapterID string) error
	DeleteAdapterVersion(ctx context.Context, adapterID, version string) error
	CreateBlueprint(ctx context.Context, in CreateBlueprintInput) (*Blueprint, error)
	CreateBlueprintVersion(ctx context.Context, blueprintARN, clientToken string) (*Blueprint, *BlueprintVersion, error)
	CreateProject(ctx context.Context, in *Project) (*Project, error)
	DeleteBlueprint(ctx context.Context, blueprintARN, version string) error
	DeleteProject(ctx context.Context, projectARN string) error
	GetBlueprint(ctx context.Context, blueprintARN, version string) (*Blueprint, error)
	GetDocumentInsights(ctx context.Context, jobARN string) (*InsightsJob, error)
	GetProject(ctx context.Context, projectARN string) (*Project, error)
	ListBlueprints(ctx context.Context, in ListBlueprintsInput) (page.Page[Blueprint], error)
	ListProjects(ctx context.Context, in ListProjectsInput) page.Page[Project]
	StartDocumentInsights(ctx context.Context, in StartDocumentInsightsInput) (*InsightsJob, error)
	UpdateBlueprint(ctx context.Context, blueprintARN string, schema *string, enc *EncryptionConfig) (*Blueprint, error)
	UpdateProject(ctx context.Context, projectARN string, in *Project, setDescription bool) (*Project, error)
	DetectDocumentText(ctx context.Context, documentURI string) []Block
	GetAdapter(ctx context.Context, adapterID string) (*Adapter, error)
	GetAdapterVersion(ctx context.Context, adapterID, version string) (*AdapterVersion, error)
	GetDocumentAnalysis(ctx context.Context, jobID string) (*DocumentJob, error)
	GetDocumentTextDetection(ctx context.Context, jobID string) (*DocumentJob, error)
	GetExpenseAnalysis(ctx context.Context, jobID string) (*ExpenseJob, error)
	GetLendingAnalysis(ctx context.Context, jobID string) (*LendingJob, error)
	GetLendingAnalysisSummary(ctx context.Context, jobID string) (*LendingJob, error)
	ListAdapterVersions(ctx context.Context, adapterID string) ([]AdapterVersion, error)
	ListAdapters(ctx context.Context) []Adapter
	ListJobs(ctx context.Context) []DocumentJob
	ListTagsForResource(ctx context.Context, resourceARN string) (map[string]string, error)
	Region() string
	Reset()
	Restore(ctx context.Context, data []byte) error
	Snapshot(ctx context.Context) []byte
	StartDocumentAnalysis(ctx context.Context, documentURI string) (*DocumentJob, error)
	StartDocumentTextDetection(ctx context.Context, documentURI string) (*DocumentJob, error)
	StartExpenseAnalysis(ctx context.Context, documentURI string) (*ExpenseJob, error)
	StartLendingAnalysis(ctx context.Context, documentURI string) (*LendingJob, error)
	TagResource(ctx context.Context, resourceARN string, tags map[string]string) error
	UntagResource(ctx context.Context, resourceARN string, tagKeys []string) error
	UpdateAdapter(ctx context.Context, adapterID string, name, description *string, autoUpdate string) (
		*Adapter, error,
	)
}

var _ StorageBackend = (*InMemoryBackend)(nil)
