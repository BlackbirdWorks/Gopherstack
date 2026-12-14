package opensearch_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	opensearchsdk "github.com/aws/aws-sdk-go-v2/service/opensearch"
	"github.com/aws/aws-sdk-go-v2/service/opensearch/types"
	"github.com/aws/aws-sdk-go-v2/service/opensearchserverless"
	slTypes "github.com/aws/aws-sdk-go-v2/service/opensearchserverless/types"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
	"github.com/blackbirdworks/gopherstack/services/opensearch"
	s3backend "github.com/blackbirdworks/gopherstack/services/s3"
)

type ingestSiblings struct{ s3 service.Registerable }

func (s ingestSiblings) GetS3Handler() service.Registerable { return s.s3 }

type ingestFixture struct {
	backend *opensearch.InMemoryBackend
	handler *opensearch.Handler
	s3      *s3backend.S3Handler
	client  *opensearchsdk.Client
	now     time.Time
}

func newIngestFixture(t *testing.T, delay time.Duration) *ingestFixture {
	t.Helper()

	f := &ingestFixture{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	f.backend = opensearch.NewInMemoryBackend("123456789012", "us-east-1")
	f.backend.SetClock(func() time.Time { return f.now })
	f.backend.SetProcessingDelay(delay)
	f.s3 = s3backend.NewHandler(s3backend.NewInMemoryBackend(nil))
	f.backend.SetAppConfig(ingestSiblings{s3: f.s3})
	f.handler = opensearch.NewHandler(f.backend)
	f.client = newTestOpenSearchClient(t, f.handler)

	_, err := f.backend.CreateDomain(opensearch.CreateDomainInput{Name: "dom"})
	require.NoError(t, err)

	return f
}

func (f *ingestFixture) put(t *testing.T, bucket, key, body string) {
	t.Helper()

	_, err := f.s3.Backend.CreateBucket(t.Context(), &awss3.CreateBucketInput{Bucket: aws.String(bucket)})
	_ = err
	_, err = f.s3.Backend.PutObject(t.Context(), &awss3.PutObjectInput{
		Bucket: aws.String(bucket), Key: aws.String(key), Body: bytes.NewReader([]byte(body)),
	})
	require.NoError(t, err)
}

func (f *ingestFixture) docCount(t *testing.T, index string) int {
	t.Helper()

	idx, err := f.backend.GetIndex("dom", index)
	require.NoError(t, err)

	return idx.DocumentCount
}

func TestIngestionJob_Lifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		objects    map[string]string
		wantStatus types.IngestionJobStatus
		wantOK     int64
		wantFailed int64
		wantDocs   int
	}{
		{
			name:       "ndjson and array",
			objects:    map[string]string{"in/a.json": "{\"a\":1}\n{\"a\":2}\n", "in/b.json": `[{"b":1}]`},
			wantStatus: types.IngestionJobStatusCompleted, wantOK: 2, wantDocs: 3,
		},
		{
			name:       "bad object counts failed",
			objects:    map[string]string{"in/a.json": "{\"a\":1}", "in/bad.json": "not json"},
			wantStatus: types.IngestionJobStatusCompleted, wantOK: 1, wantFailed: 1, wantDocs: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newIngestFixture(t, 0)
			for k, v := range tt.objects {
				f.put(t, "bkt", k, v)
			}

			out, err := f.client.CreateIngestionJob(t.Context(), &opensearchsdk.CreateIngestionJobInput{
				DomainName: aws.String("dom"), IngestionJobName: aws.String("job"), IndexName: aws.String("idx"),
				Source: &types.IngestionJobSource{S3: &types.IngestionJobS3Source{
					Bucket: aws.String("bkt"), KeyPrefix: aws.String("in/"),
				}},
			})
			require.NoError(t, err)

			d := out.IngestionJobDetail
			assert.Equal(t, tt.wantStatus, d.Status)
			assert.Equal(t, types.IngestionStateIngestionComplete, d.State)
			assert.Equal(t, tt.wantOK, aws.ToInt64(d.Statistics.S3.ObjectsIngested))
			assert.Equal(t, tt.wantFailed, aws.ToInt64(d.Statistics.S3.ObjectsFailed))
			assert.Equal(t, tt.wantDocs, f.docCount(t, "idx"))

			got, err := f.client.GetIngestionJob(t.Context(), &opensearchsdk.GetIngestionJobInput{
				DomainName: aws.String("dom"), IngestionJobId: d.IngestionJobId,
			})
			require.NoError(t, err)
			assert.Equal(t, d.Arn, got.IngestionJobDetail.Arn)

			list, err := f.client.ListIngestionJobs(t.Context(), &opensearchsdk.ListIngestionJobsInput{
				DomainName: aws.String("dom"),
			})
			require.NoError(t, err)
			require.Len(t, list.IngestionJobSummaries, 1)
		})
	}
}

func TestIngestionJob_MissingBucketFails(t *testing.T) {
	t.Parallel()

	f := newIngestFixture(t, 0)
	f.put(t, "other", "k", "{}")

	out, err := f.client.CreateIngestionJob(t.Context(), &opensearchsdk.CreateIngestionJobInput{
		DomainName: aws.String("dom"), IngestionJobName: aws.String("job"), IndexName: aws.String("idx"),
		Source: &types.IngestionJobSource{S3: &types.IngestionJobS3Source{Bucket: aws.String("nope")}},
	})
	require.NoError(t, err)
	assert.Equal(t, types.IngestionJobStatusFailed, out.IngestionJobDetail.Status)
	require.NotEmpty(t, out.IngestionJobDetail.FailureReasons)
	assert.Equal(t, types.IngestionIssueCodeSourceResourceNotFound, out.IngestionJobDetail.FailureReasons[0].Code)
}

func TestIngestionJob_CancelAndErrors(t *testing.T) {
	t.Parallel()

	f := newIngestFixture(t, time.Minute)
	f.put(t, "bkt", "a.json", `{"a":1}`)

	create := func(name string) (*opensearchsdk.CreateIngestionJobOutput, error) {
		return f.client.CreateIngestionJob(t.Context(), &opensearchsdk.CreateIngestionJobInput{
			DomainName: aws.String("dom"), IngestionJobName: aws.String(name), IndexName: aws.String("idx"),
			Source: &types.IngestionJobSource{S3: &types.IngestionJobS3Source{Bucket: aws.String("bkt")}},
		})
	}

	out, err := create("job")
	require.NoError(t, err)
	assert.Equal(t, types.IngestionJobStatusCreating, out.IngestionJobDetail.Status)

	_, err = create("job")
	require.ErrorAs(t, err, new(*types.ResourceAlreadyExistsException))

	cancel, err := f.client.CancelIngestionJob(t.Context(), &opensearchsdk.CancelIngestionJobInput{
		DomainName: aws.String("dom"), IngestionJobId: out.IngestionJobDetail.IngestionJobId,
	})
	require.NoError(t, err)
	assert.Equal(t, types.IngestionJobStatusCancelling, cancel.Status)

	f.now = f.now.Add(2 * time.Minute)

	got, err := f.client.GetIngestionJob(t.Context(), &opensearchsdk.GetIngestionJobInput{
		DomainName: aws.String("dom"), IngestionJobId: out.IngestionJobDetail.IngestionJobId,
	})
	require.NoError(t, err)
	assert.Equal(t, types.IngestionJobStatusCancelled, got.IngestionJobDetail.Status)

	_, err = f.client.CancelIngestionJob(t.Context(), &opensearchsdk.CancelIngestionJobInput{
		DomainName: aws.String("dom"), IngestionJobId: out.IngestionJobDetail.IngestionJobId,
	})
	require.ErrorAs(t, err, new(*types.ConflictException))

	_, err = f.client.GetIngestionJob(t.Context(), &opensearchsdk.GetIngestionJobInput{
		DomainName: aws.String("dom"), IngestionJobId: aws.String("missing"),
	})
	require.ErrorAs(t, err, new(*types.ResourceNotFoundException))

	_, err = f.client.ListIngestionJobs(t.Context(), &opensearchsdk.ListIngestionJobsInput{
		DomainName: aws.String("ghost"),
	})
	require.ErrorAs(t, err, new(*types.ResourceNotFoundException))

	_, err = f.client.ListIngestionJobs(t.Context(), &opensearchsdk.ListIngestionJobsInput{
		DomainName: aws.String("dom"), MaxResults: aws.Int32(500),
	})
	require.ErrorAs(t, err, new(*types.ValidationException))
}

func TestIngestionStream_Lifecycle(t *testing.T) {
	t.Parallel()

	f := newIngestFixture(t, time.Minute)
	f.put(t, "bkt", "a.json", `{"a":1}`)

	in := &opensearchsdk.CreateIngestionStreamInput{
		DomainName: aws.String("dom"), IngestionStreamName: aws.String("stream"), IndexName: aws.String("idx"),
		RoleArn: aws.String("arn:aws:iam::123456789012:role/r"),
		Source: &types.IngestionStreamSource{S3: &types.IngestionStreamS3Source{
			SqsArn: aws.String("arn:aws:sqs:us-east-1:123456789012:q"),
			Buckets: []types.IngestionStreamBucketConfig{{
				Bucket: aws.String("bkt"), InitialScan: types.IngestionInitialScanEnabled,
			}},
		}},
	}

	out, err := f.client.CreateIngestionStream(t.Context(), in)
	require.NoError(t, err)

	d := out.IngestionStreamDetail
	assert.Equal(t, types.IngestionStreamStatusCreating, d.Status)
	assert.EqualValues(t, 1, aws.ToInt64(d.Statistics.S3.ObjectsIngested))

	f.now = f.now.Add(2 * time.Minute)

	got, err := f.client.GetIngestionStream(t.Context(), &opensearchsdk.GetIngestionStreamInput{
		DomainName: aws.String("dom"), IngestionStreamId: d.IngestionStreamId,
	})
	require.NoError(t, err)
	assert.Equal(t, types.IngestionStreamStatusActive, got.IngestionStreamDetail.Status)

	_, err = f.client.CreateIngestionStream(t.Context(), in)
	require.ErrorAs(t, err, new(*types.ResourceAlreadyExistsException))

	bad := *in
	bad.IngestionStreamName = aws.String("other")
	bad.RoleArn = aws.String("arn:aws:iam::999999999999:role/r")
	_, err = f.client.CreateIngestionStream(t.Context(), &bad)
	require.ErrorAs(t, err, new(*types.ValidationException))

	list, err := f.client.ListIngestionStreams(t.Context(), &opensearchsdk.ListIngestionStreamsInput{
		DomainName: aws.String("dom"),
	})
	require.NoError(t, err)
	require.Len(t, list.IngestionStreamSummaries, 1)

	del, err := f.client.DeleteIngestionStream(t.Context(), &opensearchsdk.DeleteIngestionStreamInput{
		DomainName: aws.String("dom"), IngestionStreamId: d.IngestionStreamId,
	})
	require.NoError(t, err)
	assert.Equal(t, types.IngestionStreamStatusDeleting, del.Status)

	f.now = f.now.Add(2 * time.Minute)

	_, err = f.client.GetIngestionStream(t.Context(), &opensearchsdk.GetIngestionStreamInput{
		DomainName: aws.String("dom"), IngestionStreamId: d.IngestionStreamId,
	})
	require.ErrorAs(t, err, new(*types.ResourceNotFoundException))
}

func TestServerlessIngestion_Lifecycle(t *testing.T) {
	t.Parallel()

	f := newIngestFixture(t, 0)
	f.put(t, "bkt", "a.json", "{\"a\":1}\n{\"a\":2}")

	sl := newTestServerlessClient(t, f.handler)

	coll, err := sl.CreateCollection(t.Context(), &opensearchserverless.CreateCollectionInput{
		Name: aws.String("coll"), Type: slTypes.CollectionTypeSearch,
	})
	require.NoError(t, err)

	id := coll.CreateCollectionDetail.Id

	job, err := sl.CreateIngestionJob(t.Context(), &opensearchserverless.CreateIngestionJobInput{
		CollectionId: id, IngestionJobName: aws.String("job"), IndexName: aws.String("idx"),
		Source: &slTypes.IngestionJobSource{S3: &slTypes.IngestionJobS3Source{Bucket: aws.String("bkt")}},
	})
	require.NoError(t, err)
	assert.Equal(t, slTypes.IngestionJobStatusCompleted, job.IngestionJobDetail.Status)
	assert.EqualValues(t, 1, aws.ToInt64(job.IngestionJobDetail.Statistics.S3.ObjectsDiscovered))

	list, err := sl.ListIngestionJobs(t.Context(), &opensearchserverless.ListIngestionJobsInput{CollectionId: id})
	require.NoError(t, err)
	require.Len(t, list.IngestionJobSummaries, 1)

	_, err = sl.CancelIngestionJob(t.Context(), &opensearchserverless.CancelIngestionJobInput{
		CollectionId: id, IngestionJobId: job.IngestionJobDetail.IngestionJobId,
	})
	require.ErrorAs(t, err, new(*slTypes.ConflictException))

	st, err := sl.CreateIngestionStream(t.Context(), &opensearchserverless.CreateIngestionStreamInput{
		CollectionId: id, IngestionStreamName: aws.String("s"), IndexName: aws.String("idx"),
		RoleArn: aws.String("arn:aws:iam::123456789012:role/r"),
		Source: &slTypes.IngestionStreamSource{S3: &slTypes.IngestionStreamS3Source{
			SqsArn:  aws.String("arn:aws:sqs:us-east-1:123456789012:q"),
			Buckets: []slTypes.StreamBucketConfig{{Bucket: aws.String("bkt")}},
		}},
	})
	require.NoError(t, err)
	assert.Equal(t, slTypes.IngestionStreamStatusActive, st.IngestionStreamDetail.Status)

	del, err := sl.DeleteIngestionStream(t.Context(), &opensearchserverless.DeleteIngestionStreamInput{
		CollectionId: id, IngestionStreamId: st.IngestionStreamDetail.IngestionStreamId,
	})
	require.NoError(t, err)
	assert.Equal(t, slTypes.IngestionStreamStatusDeleted, del.Status)

	_, err = sl.GetIngestionJob(t.Context(), &opensearchserverless.GetIngestionJobInput{
		CollectionId: aws.String("nope"), IngestionJobId: aws.String("x"),
	})
	require.ErrorAs(t, err, new(*slTypes.ResourceNotFoundException))
}
