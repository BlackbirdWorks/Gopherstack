package integration_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	opensearchsdk "github.com/aws/aws-sdk-go-v2/service/opensearch"
	ostypes "github.com/aws/aws-sdk-go-v2/service/opensearch/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createOpenSearchRegionClient(t *testing.T, region string) *opensearchsdk.Client {
	t.Helper()

	cfg, err := config.LoadDefaultConfig(
		t.Context(),
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err, "unable to load SDK config")

	return opensearchsdk.NewFromConfig(cfg, func(o *opensearchsdk.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	})
}

// TestIntegration_OpenSearch_IngestionJob ingests S3 objects into a domain index and cancels settled work.
func TestIntegration_OpenSearch_IngestionJob(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createOpenSearchRegionClient(t, "us-east-1")
	s3c := createS3Client(t)
	suffix := uuid.NewString()[:8]
	domain, bucket := "integ-ing-"+suffix, "integ-ing-"+suffix

	dom, err := client.CreateDomain(ctx, &opensearchsdk.CreateDomainInput{DomainName: aws.String(domain)})
	require.NoError(t, err)

	account := strings.Split(aws.ToString(dom.DomainStatus.ARN), ":")[4]

	_, err = s3c.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(bucket)})
	require.NoError(t, err)

	_, err = s3c.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(
			bucket,
		), Key: aws.String("in/a.json"), Body: bytes.NewReader([]byte("{\"a\":1}\n{\"a\":2}\n")),
	})
	require.NoError(t, err)

	job, err := client.CreateIngestionJob(ctx, &opensearchsdk.CreateIngestionJobInput{
		DomainName: aws.String(domain), IngestionJobName: aws.String("job"), IndexName: aws.String("idx"),
		Source: &ostypes.IngestionJobSource{S3: &ostypes.IngestionJobS3Source{
			Bucket: aws.String(bucket), KeyPrefix: aws.String("in/"),
		}},
	})
	require.NoError(t, err)
	assert.EqualValues(t, 1, aws.ToInt64(job.IngestionJobDetail.Statistics.S3.ObjectsDiscovered))

	list, err := client.ListIngestionJobs(ctx, &opensearchsdk.ListIngestionJobsInput{DomainName: aws.String(domain)})
	require.NoError(t, err)
	require.Len(t, list.IngestionJobSummaries, 1)

	stream, err := client.CreateIngestionStream(ctx, &opensearchsdk.CreateIngestionStreamInput{
		DomainName: aws.String(domain), IngestionStreamName: aws.String("stream"), IndexName: aws.String("idx"),
		RoleArn: aws.String("arn:aws:iam::" + account + ":role/integ"),
		Source: &ostypes.IngestionStreamSource{S3: &ostypes.IngestionStreamS3Source{
			SqsArn:  aws.String("arn:aws:sqs:us-east-1:" + account + ":integ"),
			Buckets: []ostypes.IngestionStreamBucketConfig{{Bucket: aws.String(bucket)}},
		}},
	})
	require.NoError(t, err)

	_, err = client.DeleteIngestionStream(ctx, &opensearchsdk.DeleteIngestionStreamInput{
		DomainName: aws.String(domain), IngestionStreamId: stream.IngestionStreamDetail.IngestionStreamId,
	})
	require.NoError(t, err)
}

// TestIntegration_OpenSearch_ReplicationAndCompare pairs domains across regions and compares them.
func TestIntegration_OpenSearch_ReplicationAndCompare(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	east := createOpenSearchRegionClient(t, "us-east-1")
	west := createOpenSearchRegionClient(t, "us-west-2")
	suffix := uuid.NewString()[:8]

	e, err := east.CreateDomain(ctx, &opensearchsdk.CreateDomainInput{DomainName: aws.String("integ-e-" + suffix)})
	require.NoError(t, err)

	w, err := west.CreateDomain(ctx, &opensearchsdk.CreateDomainInput{DomainName: aws.String("integ-w-" + suffix)})
	require.NoError(t, err)

	eARN, wARN := aws.ToString(e.DomainStatus.ARN), aws.ToString(w.DomainStatus.ARN)

	_, err = east.AddReplicationPeer(ctx, &opensearchsdk.AddReplicationPeerInput{
		DomainName: e.DomainStatus.DomainName, PeerDomainArn: aws.String(wARN),
	})
	require.NoError(t, err)

	desc, err := east.DescribeDomainReplication(ctx, &opensearchsdk.DescribeDomainReplicationInput{
		DomainName: e.DomainStatus.DomainName,
	})
	require.NoError(t, err)
	assert.Equal(t, ostypes.ReplicationRolePrimary, desc.Role)
	require.Len(t, desc.Peers, 1)

	_, err = west.SwitchoverReplication(ctx, &opensearchsdk.SwitchoverReplicationInput{
		DomainName: w.DomainStatus.DomainName, PeerDomainArn: aws.String(eARN),
	})
	require.NoError(t, err)

	cmp, err := east.CompareDomainConfiguration(ctx, &opensearchsdk.CompareDomainConfigurationInput{
		SourceDomainArn: aws.String(eARN), TargetDomainArn: aws.String(wARN), Categories: []string{"aliases"},
	})
	require.NoError(t, err)
	assert.Equal(t, ostypes.DiffStatusCompared, cmp.Categories["aliases"].Status)

	_, err = east.RemoveReplicationPeer(ctx, &opensearchsdk.RemoveReplicationPeerInput{
		DomainName: e.DomainStatus.DomainName, PeerDomainArn: aws.String(wARN),
	})
	require.NoError(t, err)
}
