package textract_test

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	textractsdk "github.com/aws/aws-sdk-go-v2/service/textract"
	"github.com/aws/aws-sdk-go-v2/service/textract/types"
	smithy "github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/textract"
)

const bpSchema = `{"class":"invoice","properties":{"total":{"type":"number"}}}`

func smithyCode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError
	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func validExtraction() *types.ExtractionConfiguration {
	return &types.ExtractionConfiguration{
		BoundingBox: &types.BoundingBoxConfiguration{State: types.StateEnabled},
		Granularity: &types.ExtractionGranularity{Types: []types.ExtractionGranularityType{
			types.ExtractionGranularityTypeDocument, types.ExtractionGranularityTypePage,
		}},
		OutputFormat: &types.OutputFormat{
			AdditionalFileFormat: &types.OutputAdditionalFileFormat{State: types.StateDisabled},
			TextFormat: &types.OutputTextFormat{Types: []types.OutputTextFormatType{
				types.OutputTextFormatTypeMarkdown, types.OutputTextFormatTypeCsv,
			}},
		},
	}
}

func createBlueprint(t *testing.T, c *textractsdk.Client, name string) string {
	t.Helper()

	out, err := c.CreateBlueprint(t.Context(), &textractsdk.CreateBlueprintInput{
		BlueprintName: aws.String(name), Schema: aws.String(bpSchema),
		Tags: map[string]string{"team": "ap"},
	})
	require.NoError(t, err)

	return aws.ToString(out.BlueprintArn)
}

func TestBlueprints(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, c *textractsdk.Client)
		name string
	}{
		{name: "lifecycle", run: func(t *testing.T, c *textractsdk.Client) {
			t.Helper()

			bpARN := createBlueprint(t, c, "invoice")
			assert.Contains(t, bpARN, ":blueprint/")

			got, err := c.GetBlueprint(t.Context(), &textractsdk.GetBlueprintInput{BlueprintArn: aws.String(bpARN)})
			require.NoError(t, err)
			assert.Equal(t, "invoice", aws.ToString(got.BlueprintName))
			assert.JSONEq(t, bpSchema, aws.ToString(got.Schema))
			assert.Nil(t, got.BlueprintVersion)
			assert.False(t, got.CreationTime.IsZero())

			v1, err := c.CreateBlueprintVersion(t.Context(), &textractsdk.CreateBlueprintVersionInput{
				BlueprintArn: aws.String(bpARN),
			})
			require.NoError(t, err)
			assert.Equal(t, "1", aws.ToString(v1.BlueprintVersion))

			upd := `{"class":"invoice","properties":{}}`
			_, err = c.UpdateBlueprint(t.Context(), &textractsdk.UpdateBlueprintInput{
				BlueprintArn: aws.String(bpARN), Schema: aws.String(upd),
				EncryptionConfiguration: &types.EncryptionConfiguration{
					KmsKeyId: aws.String("alias/ap"), KmsEncryptionContext: map[string]string{"k": "v"},
				},
			})
			require.NoError(t, err)

			v2, err := c.CreateBlueprintVersion(t.Context(), &textractsdk.CreateBlueprintVersionInput{
				BlueprintArn: aws.String(bpARN),
			})
			require.NoError(t, err)
			assert.Equal(t, "2", aws.ToString(v2.BlueprintVersion))

			old, err := c.GetBlueprint(t.Context(), &textractsdk.GetBlueprintInput{
				BlueprintArn: aws.String(bpARN), BlueprintVersion: aws.String("1"),
			})
			require.NoError(t, err)
			assert.JSONEq(t, bpSchema, aws.ToString(old.Schema))
			assert.Equal(t, "1", aws.ToString(old.BlueprintVersion))

			cur, err := c.GetBlueprint(t.Context(), &textractsdk.GetBlueprintInput{BlueprintArn: aws.String(bpARN)})
			require.NoError(t, err)
			assert.JSONEq(t, upd, aws.ToString(cur.Schema))
			assert.Equal(t, "alias/ap", aws.ToString(cur.KmsKeyId))
			assert.Equal(t, map[string]string{"k": "v"}, cur.KmsEncryptionContext)

			list, err := c.ListBlueprints(t.Context(), &textractsdk.ListBlueprintsInput{})
			require.NoError(t, err)
			require.Len(t, list.Blueprints, 1)
			assert.Equal(t, "2", aws.ToString(list.Blueprints[0].BlueprintVersion))
			assert.Equal(t, types.ResourceOwnerAccount, list.Blueprints[0].ResourceOwner)

			_, err = c.DeleteBlueprint(t.Context(), &textractsdk.DeleteBlueprintInput{
				BlueprintArn: aws.String(bpARN), BlueprintVersion: aws.String("1"),
			})
			require.NoError(t, err)
			_, err = c.GetBlueprint(t.Context(), &textractsdk.GetBlueprintInput{
				BlueprintArn: aws.String(bpARN), BlueprintVersion: aws.String("1"),
			})
			assert.Equal(t, "ResourceNotFoundException", smithyCode(t, err))

			_, err = c.DeleteBlueprint(t.Context(), &textractsdk.DeleteBlueprintInput{BlueprintArn: aws.String(bpARN)})
			require.NoError(t, err)
			_, err = c.GetBlueprint(t.Context(), &textractsdk.GetBlueprintInput{BlueprintArn: aws.String(bpARN)})
			assert.Equal(t, "ResourceNotFoundException", smithyCode(t, err))
		}},
		{name: "duplicate name", run: func(t *testing.T, c *textractsdk.Client) {
			t.Helper()

			createBlueprint(t, c, "dup")
			_, err := c.CreateBlueprint(t.Context(), &textractsdk.CreateBlueprintInput{
				BlueprintName: aws.String("dup"), Schema: aws.String(bpSchema),
			})
			assert.Equal(t, "ConflictException", smithyCode(t, err))
		}},
		{name: "invalid schema", run: func(t *testing.T, c *textractsdk.Client) {
			t.Helper()

			_, err := c.CreateBlueprint(t.Context(), &textractsdk.CreateBlueprintInput{
				BlueprintName: aws.String("bad"), Schema: aws.String("not json"),
			})
			assert.Equal(t, "ValidationException", smithyCode(t, err))
		}},
		{name: "client token replay", run: func(t *testing.T, c *textractsdk.Client) {
			t.Helper()

			in := &textractsdk.CreateBlueprintInput{
				BlueprintName: aws.String("tok"), Schema: aws.String(bpSchema), ClientRequestToken: aws.String("t1"),
			}
			a, err := c.CreateBlueprint(t.Context(), in)
			require.NoError(t, err)
			b, err := c.CreateBlueprint(t.Context(), in)
			require.NoError(t, err)
			assert.Equal(t, aws.ToString(a.BlueprintArn), aws.ToString(b.BlueprintArn))

			in.BlueprintName = aws.String("other")
			_, err = c.CreateBlueprint(t.Context(), in)
			assert.Equal(t, "IdempotentParameterMismatchException", smithyCode(t, err))

			v1, err := c.CreateBlueprintVersion(t.Context(), &textractsdk.CreateBlueprintVersionInput{
				BlueprintArn: a.BlueprintArn, ClientRequestToken: aws.String("v"),
			})
			require.NoError(t, err)
			v2, err := c.CreateBlueprintVersion(t.Context(), &textractsdk.CreateBlueprintVersionInput{
				BlueprintArn: a.BlueprintArn, ClientRequestToken: aws.String("v"),
			})
			require.NoError(t, err)
			assert.Equal(t, aws.ToString(v1.BlueprintVersion), aws.ToString(v2.BlueprintVersion))
		}},
		{name: "not found", run: func(t *testing.T, c *textractsdk.Client) {
			t.Helper()

			missing := aws.String("arn:aws:textract:us-east-1:123456789012:blueprint/nope")
			_, err := c.GetBlueprint(t.Context(), &textractsdk.GetBlueprintInput{BlueprintArn: missing})
			assert.Equal(t, "ResourceNotFoundException", smithyCode(t, err))
			_, err = c.UpdateBlueprint(t.Context(), &textractsdk.UpdateBlueprintInput{BlueprintArn: missing})
			assert.Equal(t, "ResourceNotFoundException", smithyCode(t, err))
			_, err = c.CreateBlueprintVersion(
				t.Context(),
				&textractsdk.CreateBlueprintVersionInput{BlueprintArn: missing},
			)
			assert.Equal(t, "ResourceNotFoundException", smithyCode(t, err))
			_, err = c.DeleteBlueprint(t.Context(), &textractsdk.DeleteBlueprintInput{BlueprintArn: missing})
			assert.Equal(t, "ResourceNotFoundException", smithyCode(t, err))
		}},
		{name: "list paging and owner", run: func(t *testing.T, c *textractsdk.Client) {
			t.Helper()

			for _, n := range []string{"a", "b", "c"} {
				createBlueprint(t, c, n)
			}
			p1, err := c.ListBlueprints(t.Context(), &textractsdk.ListBlueprintsInput{MaxResults: aws.Int32(2)})
			require.NoError(t, err)
			require.Len(t, p1.Blueprints, 2)
			require.NotNil(t, p1.NextToken)
			p2, err := c.ListBlueprints(t.Context(), &textractsdk.ListBlueprintsInput{
				MaxResults: aws.Int32(2), NextToken: p1.NextToken,
			})
			require.NoError(t, err)
			require.Len(t, p2.Blueprints, 1)
			assert.Equal(t, "c", aws.ToString(p2.Blueprints[0].BlueprintName))

			svc, err := c.ListBlueprints(t.Context(), &textractsdk.ListBlueprintsInput{
				ResourceOwner: types.ResourceOwnerService,
			})
			require.NoError(t, err)
			assert.Empty(t, svc.Blueprints)
		}},
		{name: "tags", run: func(t *testing.T, c *textractsdk.Client) {
			t.Helper()

			bpARN := createBlueprint(t, c, "tagged")
			_, err := c.TagResource(t.Context(), &textractsdk.TagResourceInput{
				ResourceARN: aws.String(bpARN), Tags: map[string]string{"env": "dev"},
			})
			require.NoError(t, err)
			_, err = c.UntagResource(t.Context(), &textractsdk.UntagResourceInput{
				ResourceARN: aws.String(bpARN), TagKeys: []string{"team"},
			})
			require.NoError(t, err)
			out, err := c.ListTagsForResource(t.Context(), &textractsdk.ListTagsForResourceInput{
				ResourceARN: aws.String(bpARN),
			})
			require.NoError(t, err)
			assert.Equal(t, map[string]string{"env": "dev"}, out.Tags)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.run(t, newCBORHarness(t).client)
		})
	}
}

func TestProjects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, c *textractsdk.Client)
		name string
	}{
		{name: "lifecycle", run: func(t *testing.T, c *textractsdk.Client) {
			t.Helper()

			bpARN := createBlueprint(t, c, "invoice")
			v, err := c.CreateBlueprintVersion(
				t.Context(),
				&textractsdk.CreateBlueprintVersionInput{BlueprintArn: aws.String(bpARN)},
			)
			require.NoError(t, err)

			created, err := c.CreateProject(t.Context(), &textractsdk.CreateProjectInput{
				ProjectName:             aws.String("ap"),
				ProjectDescription:      aws.String("accounts payable"),
				ExtractionConfiguration: validExtraction(),
				CustomConfiguration: &types.CustomConfiguration{Blueprints: []types.BlueprintItem{
					{BlueprintArn: aws.String(bpARN), BlueprintVersion: v.BlueprintVersion},
				}},
				SplitterConfiguration: &types.SplitterConfiguration{State: types.StateEnabled},
				SensitiveDataConfiguration: &types.SensitiveDataConfiguration{
					DetectionMode: types.SensitiveDataDetectionModeDetectionAndRedaction,
					PiiEntitiesConfiguration: &types.PIIEntitiesConfiguration{
						PiiEntityTypes:    []types.PIIEntityType{types.PIIEntityTypeEmail},
						RedactionMaskMode: types.PIIRedactionMaskModeEntityType,
					},
				},
				Tags: map[string]string{"team": "ap"},
			})
			require.NoError(t, err)
			assert.Equal(t, types.ProjectStatusCompleted, created.Status)
			projARN := created.ProjectArn

			got, err := c.GetProject(t.Context(), &textractsdk.GetProjectInput{ProjectArn: projARN})
			require.NoError(t, err)
			assert.Equal(t, "ap", aws.ToString(got.ProjectName))
			assert.Equal(t, "accounts payable", aws.ToString(got.ProjectDescription))
			require.NotNil(t, got.CustomConfiguration)
			require.Len(t, got.CustomConfiguration.Blueprints, 1)
			assert.Equal(t, "1", aws.ToString(got.CustomConfiguration.Blueprints[0].BlueprintVersion))
			assert.Equal(t, types.StateEnabled, got.SplitterConfiguration.State)
			assert.Equal(t, types.PIIRedactionMaskModeEntityType,
				got.SensitiveDataConfiguration.PiiEntitiesConfiguration.RedactionMaskMode)
			assert.Nil(t, got.GenerativeConfiguration)
			assert.Nil(t, got.EncryptionConfiguration)

			_, err = c.DeleteBlueprint(t.Context(), &textractsdk.DeleteBlueprintInput{BlueprintArn: aws.String(bpARN)})
			assert.Equal(t, "ConflictException", smithyCode(t, err))

			lp, err := c.ListProjects(t.Context(), &textractsdk.ListProjectsInput{
				BlueprintFilter: &types.BlueprintFilter{BlueprintArn: aws.String(bpARN)},
			})
			require.NoError(t, err)
			require.Len(t, lp.Projects, 1)
			lb, err := c.ListBlueprints(t.Context(), &textractsdk.ListBlueprintsInput{
				ProjectFilter: &types.ProjectFilter{ProjectArn: projARN},
			})
			require.NoError(t, err)
			require.Len(t, lb.Blueprints, 1)

			upd, err := c.UpdateProject(t.Context(), &textractsdk.UpdateProjectInput{
				ProjectArn:          projARN,
				ProjectDescription:  aws.String(""),
				CustomConfiguration: &types.CustomConfiguration{Blueprints: []types.BlueprintItem{}},
				GenerativeConfiguration: &types.GenerativeConfiguration{
					Summarization: &types.SummarizationConfiguration{State: types.StateEnabled},
				},
			})
			require.NoError(t, err)
			assert.Equal(t, types.ProjectStatusCompleted, upd.Status)

			got, err = c.GetProject(t.Context(), &textractsdk.GetProjectInput{ProjectArn: projARN})
			require.NoError(t, err)
			assert.Nil(t, got.ProjectDescription)
			assert.Empty(t, got.CustomConfiguration.Blueprints)
			assert.Equal(t, types.StateEnabled, got.GenerativeConfiguration.Summarization.State)
			assert.Equal(t, types.StateEnabled, got.SplitterConfiguration.State)

			lp, err = c.ListProjects(t.Context(), &textractsdk.ListProjectsInput{
				BlueprintFilter: &types.BlueprintFilter{BlueprintArn: aws.String(bpARN)},
			})
			require.NoError(t, err)
			assert.Empty(t, lp.Projects)

			_, err = c.DeleteBlueprint(t.Context(), &textractsdk.DeleteBlueprintInput{BlueprintArn: aws.String(bpARN)})
			require.NoError(t, err)
			_, err = c.DeleteProject(t.Context(), &textractsdk.DeleteProjectInput{ProjectArn: projARN})
			require.NoError(t, err)
			_, err = c.GetProject(t.Context(), &textractsdk.GetProjectInput{ProjectArn: projARN})
			assert.Equal(t, "ResourceNotFoundException", smithyCode(t, err))
		}},
		{name: "validation", run: func(t *testing.T, c *textractsdk.Client) {
			t.Helper()

			csvOnly := validExtraction()
			csvOnly.OutputFormat.TextFormat.Types = []types.OutputTextFormatType{types.OutputTextFormatTypeCsv}
			dupGran := validExtraction()
			dupGran.Granularity.Types = []types.ExtractionGranularityType{
				types.ExtractionGranularityTypeLine, types.ExtractionGranularityTypeLine,
			}
			for name, ext := range map[string]*types.ExtractionConfiguration{"csv only": csvOnly, "dup granularity": dupGran} {
				_, err := c.CreateProject(t.Context(), &textractsdk.CreateProjectInput{
					ProjectName: aws.String(name), ExtractionConfiguration: ext,
				})
				assert.Equal(t, "ValidationException", smithyCode(t, err), name)
			}

			_, err := c.CreateProject(t.Context(), &textractsdk.CreateProjectInput{
				ProjectName: aws.String("fb"), ExtractionConfiguration: validExtraction(),
				CustomConfiguration: &types.CustomConfiguration{
					Blueprints:         []types.BlueprintItem{},
					FallbackBlueprints: []types.BlueprintItem{{BlueprintArn: aws.String("x")}},
				},
			})
			assert.Equal(t, "ValidationException", smithyCode(t, err))

			_, err = c.CreateProject(t.Context(), &textractsdk.CreateProjectInput{
				ProjectName: aws.String("missing-bp"), ExtractionConfiguration: validExtraction(),
				CustomConfiguration: &types.CustomConfiguration{Blueprints: []types.BlueprintItem{
					{BlueprintArn: aws.String("arn:aws:textract:us-east-1:123456789012:blueprint/nope")},
				}},
			})
			assert.Equal(t, "ResourceNotFoundException", smithyCode(t, err))
		}},
		{name: "duplicate and token", run: func(t *testing.T, c *textractsdk.Client) {
			t.Helper()

			in := &textractsdk.CreateProjectInput{
				ProjectName: aws.String(
					"p",
				),
				ExtractionConfiguration: validExtraction(),
				ClientRequestToken:      aws.String("t"),
			}
			a, err := c.CreateProject(t.Context(), in)
			require.NoError(t, err)
			b, err := c.CreateProject(t.Context(), in)
			require.NoError(t, err)
			assert.Equal(t, aws.ToString(a.ProjectArn), aws.ToString(b.ProjectArn))

			in.ClientRequestToken = nil
			_, err = c.CreateProject(t.Context(), in)
			assert.Equal(t, "ConflictException", smithyCode(t, err))

			in.ClientRequestToken = aws.String("t")
			in.ProjectName = aws.String("q")
			_, err = c.CreateProject(t.Context(), in)
			assert.Equal(t, "IdempotentParameterMismatchException", smithyCode(t, err))
		}},
		{name: "not found", run: func(t *testing.T, c *textractsdk.Client) {
			t.Helper()

			missing := aws.String("arn:aws:textract:us-east-1:123456789012:project/nope")
			_, err := c.GetProject(t.Context(), &textractsdk.GetProjectInput{ProjectArn: missing})
			assert.Equal(t, "ResourceNotFoundException", smithyCode(t, err))
			_, err = c.UpdateProject(t.Context(), &textractsdk.UpdateProjectInput{ProjectArn: missing})
			assert.Equal(t, "ResourceNotFoundException", smithyCode(t, err))
			_, err = c.DeleteProject(t.Context(), &textractsdk.DeleteProjectInput{ProjectArn: missing})
			assert.Equal(t, "ResourceNotFoundException", smithyCode(t, err))
			_, err = c.ListBlueprints(t.Context(), &textractsdk.ListBlueprintsInput{
				ProjectFilter: &types.ProjectFilter{ProjectArn: missing},
			})
			assert.Equal(t, "ResourceNotFoundException", smithyCode(t, err))
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.run(t, newCBORHarness(t).client)
		})
	}
}

var errDenied = errors.New("denied")

type failingWriter struct{}

func (failingWriter) PutObject(context.Context, string, string, []byte) error {
	return errDenied
}

type recordingWriter struct{ keys chan string }

func (w recordingWriter) PutObject(_ context.Context, bucket, key string, _ []byte) error {
	w.keys <- bucket + "/" + key

	return nil
}

func TestDocumentInsights(t *testing.T) {
	t.Parallel()

	tests := []struct {
		writer     textract.S3Writer
		name       string
		wantStatus types.JobStatus
		wantErr    string
	}{
		{
			name:       "succeeds and writes output",
			writer:     recordingWriter{keys: make(chan string, 4)},
			wantStatus: types.JobStatusSucceeded,
		},
		{
			name:       "output write failure",
			writer:     failingWriter{},
			wantStatus: types.JobStatusFailed,
			wantErr:    "OutputWriteFailure",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := textract.NewInMemoryBackendSync("123456789012", "us-east-1")
			backend.SetS3Writer(tt.writer)
			c := newClientForBackend(t, backend)

			start, err := c.StartDocumentInsights(t.Context(), &textractsdk.StartDocumentInsightsInput{
				InputConfiguration:  &types.InputConfiguration{S3Uri: aws.String("s3://in/doc.pdf")},
				OutputConfiguration: &types.OutputConfiguration{S3Uri: aws.String("s3://out/results")},
				Tags:                map[string]string{"k": "v"},
			})
			require.NoError(t, err)
			assert.Contains(t, aws.ToString(start.JobArn), ":insights-job/")

			got, err := c.GetDocumentInsights(t.Context(), &textractsdk.GetDocumentInsightsInput{JobArn: start.JobArn})
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, got.Status)
			assert.Equal(t, tt.wantErr, aws.ToString(got.ErrorType))
			assert.Equal(t, "s3://out/results", aws.ToString(got.OutputConfiguration.S3Uri))

			if rw, ok := tt.writer.(recordingWriter); ok {
				assert.Contains(t, <-rw.keys, "out/results/")
			}

			tags, err := c.ListTagsForResource(
				t.Context(),
				&textractsdk.ListTagsForResourceInput{ResourceARN: start.JobArn},
			)
			require.NoError(t, err)
			assert.Equal(t, map[string]string{"k": "v"}, tags.Tags)
		})
	}
}

func TestDocumentInsights_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		call func(c *textractsdk.Client) error
		name string
		want string
	}{
		{name: "unknown job", want: "ResourceNotFoundException", call: func(c *textractsdk.Client) error {
			_, err := c.GetDocumentInsights(context.Background(), &textractsdk.GetDocumentInsightsInput{
				JobArn: aws.String("arn:aws:textract:us-east-1:123456789012:insights-job/nope"),
			})

			return err
		}},
		{name: "unknown project", want: "ResourceNotFoundException", call: func(c *textractsdk.Client) error {
			_, err := c.StartDocumentInsights(context.Background(), &textractsdk.StartDocumentInsightsInput{
				InputConfiguration:  &types.InputConfiguration{S3Uri: aws.String("s3://in/doc.pdf")},
				OutputConfiguration: &types.OutputConfiguration{S3Uri: aws.String("s3://out")},
				ProjectArn:          aws.String("arn:aws:textract:us-east-1:123456789012:project/nope"),
			})

			return err
		}},
		{name: "bad input uri", want: "ValidationException", call: func(c *textractsdk.Client) error {
			_, err := c.StartDocumentInsights(context.Background(), &textractsdk.StartDocumentInsightsInput{
				InputConfiguration:  &types.InputConfiguration{S3Uri: aws.String("https://x/y")},
				OutputConfiguration: &types.OutputConfiguration{S3Uri: aws.String("s3://out")},
			})

			return err
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.call(newCBORHarness(t).client)
			require.Error(t, err)
			assert.Equal(t, tt.want, smithyCode(t, err))
		})
	}
}

func TestBlueprintsProjectsPersistence(t *testing.T) {
	t.Parallel()

	src := textract.NewInMemoryBackendSync("123456789012", "us-east-1")
	c := newClientForBackend(t, src)
	bpARN := createBlueprint(t, c, "invoice")
	_, err := c.CreateBlueprintVersion(
		t.Context(),
		&textractsdk.CreateBlueprintVersionInput{BlueprintArn: aws.String(bpARN)},
	)
	require.NoError(t, err)
	proj, err := c.CreateProject(t.Context(), &textractsdk.CreateProjectInput{
		ProjectName: aws.String("ap"), ExtractionConfiguration: validExtraction(),
	})
	require.NoError(t, err)
	job, err := c.StartDocumentInsights(t.Context(), &textractsdk.StartDocumentInsightsInput{
		InputConfiguration:  &types.InputConfiguration{S3Uri: aws.String("s3://in/doc.pdf")},
		OutputConfiguration: &types.OutputConfiguration{S3Uri: aws.String("s3://out")},
	})
	require.NoError(t, err)

	dst := textract.NewInMemoryBackendSync("123456789012", "us-east-1")
	require.NoError(t, dst.Restore(t.Context(), src.Snapshot(t.Context())))
	c2 := newClientForBackend(t, dst)

	got, err := c2.GetBlueprint(t.Context(), &textractsdk.GetBlueprintInput{
		BlueprintArn: aws.String(bpARN), BlueprintVersion: aws.String("1"),
	})
	require.NoError(t, err)
	assert.Equal(t, "invoice", aws.ToString(got.BlueprintName))
	_, err = c2.GetProject(t.Context(), &textractsdk.GetProjectInput{ProjectArn: proj.ProjectArn})
	require.NoError(t, err)
	status, err := c2.GetDocumentInsights(t.Context(), &textractsdk.GetDocumentInsightsInput{JobArn: job.JobArn})
	require.NoError(t, err)
	assert.Equal(t, types.JobStatusSucceeded, status.Status)

	next, err := c2.CreateBlueprintVersion(
		t.Context(),
		&textractsdk.CreateBlueprintVersionInput{BlueprintArn: aws.String(bpARN)},
	)
	require.NoError(t, err)
	assert.Equal(t, "2", aws.ToString(next.BlueprintVersion))
}
