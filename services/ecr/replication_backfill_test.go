package ecr_test

import (
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	ecrsdk "github.com/aws/aws-sdk-go-v2/service/ecr"
	ecrtypes "github.com/aws/aws-sdk-go-v2/service/ecr/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/ecr"
)

const backfillAccount = "123456789012"

type backfillFixture struct {
	backend *ecr.InMemoryBackend
	client  *ecrsdk.Client
}

func newBackfillFixture(t *testing.T, regions ...string) *backfillFixture {
	t.Helper()

	b := newBackend(t)
	makeRepo(t, b, "app")
	makeRepo(t, b, "other")
	seedImage(b, "app", "sha256:a", "v1", time.Now().Add(-time.Hour))
	seedImage(b, "app", "sha256:b", "", time.Now().Add(-time.Hour))
	seedImage(b, "other", "sha256:c", "latest", time.Now().Add(-time.Hour))

	dests := make([]ecr.ReplicationDestination, 0, len(regions))
	for _, r := range regions {
		dests = append(dests, ecr.ReplicationDestination{Region: r, RegistryID: backfillAccount})
	}

	putReplication(t, b, []ecr.ReplicationRule{{
		Destinations:      dests,
		RepositoryFilters: []ecr.RepositoryFilter{{Filter: "app", FilterType: "PREFIX_MATCH"}},
	}})

	return &backfillFixture{backend: b, client: newTestECRClient(t, ecr.NewHandler(b, nil))}
}

func (f *backfillFixture) start(t *testing.T, region string) *ecrsdk.StartReplicationBackfillOutput {
	t.Helper()

	out, err := f.client.StartReplicationBackfill(t.Context(), &ecrsdk.StartReplicationBackfillInput{
		Destination: &ecrtypes.ReplicationDestination{
			Region:     aws.String(region),
			RegistryId: aws.String(backfillAccount),
		},
	})
	require.NoError(t, err)

	return out
}

func (f *backfillFixture) describe(
	t *testing.T,
	id *string,
	mut func(*ecrsdk.DescribeReplicationBackfillResultsInput),
) *ecrsdk.DescribeReplicationBackfillResultsOutput {
	t.Helper()

	in := &ecrsdk.DescribeReplicationBackfillResultsInput{ReplicationBackfillId: id}
	if mut != nil {
		mut(in)
	}

	out, err := f.client.DescribeReplicationBackfillResults(t.Context(), in)
	require.NoError(t, err)

	return out
}

func backfillErrCode(err error) string {
	if ae, ok := errors.AsType[smithy.APIError](err); ok {
		return ae.ErrorCode()
	}

	return ""
}

func TestReplicationBackfillLifecycle(t *testing.T) {
	t.Parallel()

	f := newBackfillFixture(t, "us-west-2")
	started := f.start(t, "us-west-2")

	assert.Equal(t, ecrtypes.ReplicationBackfillStatusPreparing, started.Status)
	assert.Equal(t, backfillAccount, aws.ToString(started.RegistryId))
	assert.NotEmpty(t, aws.ToString(started.ReplicationBackfillId))
	assert.NotNil(t, started.StartedAt)

	prep := f.describe(t, started.ReplicationBackfillId, nil)
	assert.Equal(t, ecrtypes.ReplicationBackfillStatusInProgress, prep.Status)
	require.NotNil(t, prep.Progress)
	assert.EqualValues(t, 2, aws.ToInt32(prep.Progress.TotalReplicationCount))
	assert.Zero(t, aws.ToInt32(prep.Progress.CompletedReplicationCount))
	assert.Empty(t, prep.Results)
	assert.Nil(t, prep.EndedAt)

	done := f.describe(t, started.ReplicationBackfillId, nil)
	assert.Equal(t, ecrtypes.ReplicationBackfillStatusComplete, done.Status)
	assert.EqualValues(t, 2, aws.ToInt32(done.Progress.CompletedReplicationCount))
	assert.NotNil(t, done.EndedAt)
	require.Len(t, done.Results, 2)

	for _, r := range done.Results {
		assert.Equal(t, "app", aws.ToString(r.RepositoryName))
		assert.Equal(t, ecrtypes.ReplicationBackfillResultStatusComplete, r.Status)
	}

	failedOnly := f.describe(
		t,
		started.ReplicationBackfillId,
		func(in *ecrsdk.DescribeReplicationBackfillResultsInput) {
			in.ResultStatusFilter = ecrtypes.ReplicationBackfillResultStatusFailed
		},
	)
	assert.Empty(t, failedOnly.Results)

	again := f.start(t, "us-west-2")
	assert.NotEqual(t, aws.ToString(started.ReplicationBackfillId), aws.ToString(again.ReplicationBackfillId))
}

func TestReplicationBackfillStartErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		region   string
		registry string
		code     string
	}{
		{name: "unconfigured region", region: "eu-west-1", registry: backfillAccount, code: "ValidationException"},
		{name: "unconfigured registry", region: "us-west-2", registry: "999999999999", code: "ValidationException"},
		{name: "valid", region: "us-west-2", registry: backfillAccount},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newBackfillFixture(t, "us-west-2")
			_, err := f.client.StartReplicationBackfill(t.Context(), &ecrsdk.StartReplicationBackfillInput{
				Destination: &ecrtypes.ReplicationDestination{
					Region:     aws.String(tt.region),
					RegistryId: aws.String(tt.registry),
				},
			})

			if tt.code == "" {
				require.NoError(t, err)

				return
			}

			require.Error(t, err)
			assert.Equal(t, tt.code, backfillErrCode(err))
		})
	}
}

func TestReplicationBackfillConflictAndLimit(t *testing.T) {
	t.Parallel()

	regions := []string{"us-west-1", "us-west-2", "eu-west-1", "eu-west-2", "eu-west-3", "eu-north-1",
		"ap-south-1", "ap-southeast-1", "ap-southeast-2", "ap-northeast-1", "ap-northeast-2"}
	f := newBackfillFixture(t, regions...)

	f.start(t, regions[0])

	_, err := f.client.StartReplicationBackfill(t.Context(), &ecrsdk.StartReplicationBackfillInput{
		Destination: &ecrtypes.ReplicationDestination{
			Region:     aws.String(regions[0]),
			RegistryId: aws.String(backfillAccount),
		},
	})
	require.Error(t, err)
	assert.Equal(t, "ReplicationBackfillInProgressException", backfillErrCode(err))

	for _, r := range regions[1:10] {
		f.start(t, r)
	}

	_, err = f.client.StartReplicationBackfill(t.Context(), &ecrsdk.StartReplicationBackfillInput{
		Destination: &ecrtypes.ReplicationDestination{
			Region:     aws.String(regions[10]),
			RegistryId: aws.String(backfillAccount),
		},
	})
	require.Error(t, err)
	assert.Equal(t, "LimitExceededException", backfillErrCode(err))
}

func TestReplicationBackfillStop(t *testing.T) {
	t.Parallel()

	t.Run("preparing", func(t *testing.T) {
		t.Parallel()

		f := newBackfillFixture(t, "us-west-2")
		started := f.start(t, "us-west-2")

		stopped, err := f.client.StopReplicationBackfill(t.Context(), &ecrsdk.StopReplicationBackfillInput{
			ReplicationBackfillId: started.ReplicationBackfillId,
		})
		require.NoError(t, err)
		assert.Equal(t, ecrtypes.ReplicationBackfillStatusStopped, stopped.Status)

		d := f.describe(t, started.ReplicationBackfillId, nil)
		assert.Equal(t, ecrtypes.ReplicationBackfillStatusStopped, d.Status)
		assert.Nil(t, d.Progress)
		assert.Empty(t, d.Results)

		_, err = f.client.StopReplicationBackfill(t.Context(), &ecrsdk.StopReplicationBackfillInput{
			ReplicationBackfillId: started.ReplicationBackfillId,
		})
		require.Error(t, err)
		assert.Equal(t, "ReplicationBackfillInvalidStatusException", backfillErrCode(err))
	})

	t.Run("in progress quiescent", func(t *testing.T) {
		t.Parallel()

		f := newBackfillFixture(t, "us-west-2")
		started := f.start(t, "us-west-2")
		f.describe(t, started.ReplicationBackfillId, nil)

		stopped, err := f.client.StopReplicationBackfill(t.Context(), &ecrsdk.StopReplicationBackfillInput{
			ReplicationBackfillId: started.ReplicationBackfillId,
		})
		require.NoError(t, err)
		assert.Equal(t, ecrtypes.ReplicationBackfillStatusStopped, stopped.Status)
	})

	t.Run("in flight replications", func(t *testing.T) {
		t.Parallel()

		f := newBackfillFixture(t, "us-west-2")
		f.backend.SetReplicationSettleDelayForTest(24 * time.Hour)
		started := f.start(t, "us-west-2")
		f.describe(t, started.ReplicationBackfillId, nil)

		stopped, err := f.client.StopReplicationBackfill(t.Context(), &ecrsdk.StopReplicationBackfillInput{
			ReplicationBackfillId: started.ReplicationBackfillId,
		})
		require.NoError(t, err)
		assert.Equal(t, ecrtypes.ReplicationBackfillStatusStopping, stopped.Status)

		d := f.describe(t, started.ReplicationBackfillId, nil)
		assert.Equal(t, ecrtypes.ReplicationBackfillStatusStopped, d.Status)
		assert.EqualValues(t, 2, aws.ToInt32(d.Progress.CompletedReplicationCount))
		assert.Len(t, d.Results, 2)
	})

	t.Run("unknown", func(t *testing.T) {
		t.Parallel()

		f := newBackfillFixture(t, "us-west-2")
		_, err := f.client.StopReplicationBackfill(t.Context(), &ecrsdk.StopReplicationBackfillInput{
			ReplicationBackfillId: aws.String("nope"),
		})
		require.Error(t, err)
		assert.Equal(t, "ReplicationBackfillNotFoundException", backfillErrCode(err))
	})
}

func TestReplicationBackfillFailsWhenDestinationRemoved(t *testing.T) {
	t.Parallel()

	f := newBackfillFixture(t, "us-west-2")
	started := f.start(t, "us-west-2")

	putReplication(t, f.backend, nil)

	d := f.describe(t, started.ReplicationBackfillId, nil)
	assert.Equal(t, ecrtypes.ReplicationBackfillStatusFailed, d.Status)
	assert.NotEmpty(t, aws.ToString(d.FailureCode))
	assert.Nil(t, d.Progress)
}

func TestListReplicationBackfills(t *testing.T) {
	t.Parallel()

	f := newBackfillFixture(t, "us-west-1", "us-west-2", "eu-west-1")

	want := map[string]bool{}

	for _, r := range []string{"us-west-1", "us-west-2", "eu-west-1"} {
		want[aws.ToString(f.start(t, r).ReplicationBackfillId)] = true
	}

	first, err := f.client.ListReplicationBackfills(
		t.Context(),
		&ecrsdk.ListReplicationBackfillsInput{MaxResults: aws.Int32(2)},
	)
	require.NoError(t, err)
	assert.Len(t, first.Backfills, 2)
	require.NotNil(t, first.NextToken)
	assert.Equal(t, backfillAccount, aws.ToString(first.RegistryId))

	seen := map[string]bool{}
	p := ecrsdk.NewListReplicationBackfillsPaginator(
		f.client,
		&ecrsdk.ListReplicationBackfillsInput{MaxResults: aws.Int32(2)},
	)

	for p.HasMorePages() {
		out, pErr := p.NextPage(t.Context())
		require.NoError(t, pErr)

		for _, b := range out.Backfills {
			seen[aws.ToString(b.ReplicationBackfillId)] = true
		}
	}

	assert.Equal(t, want, seen)

	_, err = f.client.ListReplicationBackfills(
		t.Context(),
		&ecrsdk.ListReplicationBackfillsInput{MaxResults: aws.Int32(51)},
	)
	require.Error(t, err)
	assert.Equal(t, "ValidationException", backfillErrCode(err))

	other, err := f.client.ListReplicationBackfills(
		t.Context(),
		&ecrsdk.ListReplicationBackfillsInput{RegistryId: aws.String("999999999999")},
	)
	require.NoError(t, err)
	assert.Empty(t, other.Backfills)
}

func TestReplicationBackfillSnapshotRoundTrip(t *testing.T) {
	t.Parallel()

	f := newBackfillFixture(t, "us-west-2")
	started := f.start(t, "us-west-2")

	snap := f.backend.Snapshot(t.Context())
	require.NotEmpty(t, snap)

	dst := newBackend(t)
	require.NoError(t, dst.Restore(t.Context(), snap))

	client := newTestECRClient(t, ecr.NewHandler(dst, nil))
	got, err := client.DescribeReplicationBackfillResults(t.Context(), &ecrsdk.DescribeReplicationBackfillResultsInput{
		ReplicationBackfillId: started.ReplicationBackfillId,
	})
	require.NoError(t, err)
	assert.Equal(t, ecrtypes.ReplicationBackfillStatusInProgress, got.Status)
}
