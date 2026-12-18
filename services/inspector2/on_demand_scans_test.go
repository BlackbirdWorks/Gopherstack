package inspector2_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	inspector2sdk "github.com/aws/aws-sdk-go-v2/service/inspector2"
	"github.com/aws/aws-sdk-go-v2/service/inspector2/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/inspector2"
)

const (
	testAMI        = "ami-0123456789abcdef0"
	testWindowsAMI = "ami-0fedcba9876543210"
)

type fakeAMIs struct {
	amis map[string]inspector2.AMIInfo
	mu   sync.Mutex
}

func (f *fakeAMIs) LookupAMI(_, id string) (inspector2.AMIInfo, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	info, ok := f.amis[id]

	return info, ok
}

func (f *fakeAMIs) remove(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.amis, id)
}

type onDemandFixture struct {
	backend *inspector2.InMemoryBackend
	client  *inspector2sdk.Client
	amis    *fakeAMIs
	now     *time.Time
}

func newOnDemandFixture(t *testing.T, delay time.Duration) *onDemandFixture {
	t.Helper()

	backend, client := newRealClient(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	backend.SetClock(func() time.Time { return now })
	backend.SetLifecycleDelay(delay)

	amis := &fakeAMIs{amis: map[string]inspector2.AMIInfo{
		testAMI: {Platform: ""}, testWindowsAMI: {Platform: "windows"},
	}}
	backend.SetAMIResolver(amis)

	return &onDemandFixture{backend: backend, client: client, amis: amis, now: &now}
}

func onDemandErrCode(err error) string {
	if ae, ok := errors.AsType[smithy.APIError](err); ok {
		return ae.ErrorCode()
	}

	return ""
}

func (f *onDemandFixture) status(t *testing.T, id, scanID string) *inspector2sdk.GetOnDemandScanStatusOutput {
	t.Helper()

	out, err := f.client.GetOnDemandScanStatus(t.Context(), &inspector2sdk.GetOnDemandScanStatusInput{
		ResourceId: aws.String(id), ResourceType: types.OnDemandResourceTypeAmi, ScanId: aws.String(scanID),
	})
	require.NoError(t, err)

	return out
}

func (f *onDemandFixture) start(t *testing.T, id string) string {
	t.Helper()

	out, err := f.client.StartOnDemandScan(t.Context(), &inspector2sdk.StartOnDemandScanInput{
		ResourceId: aws.String(id), ResourceType: types.OnDemandResourceTypeAmi,
	})
	require.NoError(t, err)

	return aws.ToString(out.ScanId)
}

func TestOnDemandScanLifecycle(t *testing.T) {
	t.Parallel()

	f := newOnDemandFixture(t, 5*time.Minute)
	scanID := f.start(t, testAMI)

	st := f.status(t, testAMI, scanID)
	assert.Equal(t, types.OnDemandScanStatusInProgress, st.ScanStatus)
	assert.Equal(t, scanID, aws.ToString(st.ScanId))
	assert.Equal(t, testAMI, aws.ToString(st.ResourceId))
	assert.Equal(t, types.OnDemandResourceTypeAmi, st.ResourceType)
	assert.True(t, st.StartedAt.Equal(*f.now))
	assert.Nil(t, st.CompletedAt)

	_, err := f.client.StartOnDemandScan(t.Context(), &inspector2sdk.StartOnDemandScanInput{
		ResourceId: aws.String(testAMI), ResourceType: types.OnDemandResourceTypeAmi,
	})
	require.Error(t, err)
	assert.Equal(t, "ConflictException", onDemandErrCode(err))

	*f.now = f.now.Add(6 * time.Minute)

	done := f.status(t, testAMI, scanID)
	assert.Equal(t, types.OnDemandScanStatusSuccessful, done.ScanStatus)
	require.NotNil(t, done.CompletedAt)
	assert.True(t, done.CompletedAt.Equal(st.StartedAt.Add(5*time.Minute)))
	assert.Empty(t, done.ScanStatusReason)

	second := f.start(t, testAMI)
	assert.NotEqual(t, scanID, second)
}

func TestOnDemandScanFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		ami        string
		wantReason types.OnDemandScanStatusReason
		terminate  bool
	}{
		{name: "windows", ami: testWindowsAMI, wantReason: types.OnDemandScanStatusReasonUnsupportedOs},
		{
			name:       "terminated",
			ami:        testAMI,
			terminate:  true,
			wantReason: types.OnDemandScanStatusReasonResourceTerminated,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newOnDemandFixture(t, time.Minute)
			scanID := f.start(t, tt.ami)

			if tt.terminate {
				f.amis.remove(tt.ami)
			}

			*f.now = f.now.Add(2 * time.Minute)

			st := f.status(t, tt.ami, scanID)
			assert.Equal(t, types.OnDemandScanStatusFailed, st.ScanStatus)
			assert.Equal(t, tt.wantReason, st.ScanStatusReason)
			assert.NotNil(t, st.CompletedAt)
		})
	}
}

func TestOnDemandScanValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		id   string
		code string
	}{
		{name: "bad id", id: "i-123", code: "ValidationException"},
		{name: "unknown ami", id: "ami-00000000000000000", code: "ResourceNotFoundException"},
		{name: "short ami", id: "ami-01234567"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newOnDemandFixture(t, 0)
			f.amis.amis[tt.id] = inspector2.AMIInfo{}
			delete(f.amis.amis, "ami-00000000000000000")

			_, err := f.client.StartOnDemandScan(t.Context(), &inspector2sdk.StartOnDemandScanInput{
				ResourceId: aws.String(tt.id), ResourceType: types.OnDemandResourceTypeAmi,
			})

			if tt.code == "" {
				require.NoError(t, err)

				return
			}

			require.Error(t, err)
			assert.Equal(t, tt.code, onDemandErrCode(err))
		})
	}
}

func TestOnDemandScanStatusNotFound(t *testing.T) {
	t.Parallel()

	f := newOnDemandFixture(t, 0)
	scanID := f.start(t, testAMI)

	tests := []struct {
		name   string
		id     string
		scanID string
	}{
		{name: "unknown scan", id: testAMI, scanID: "nope"},
		{name: "other resource", id: testWindowsAMI, scanID: scanID},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := f.client.GetOnDemandScanStatus(t.Context(), &inspector2sdk.GetOnDemandScanStatusInput{
				ResourceId: aws.String(
					tt.id,
				),
				ResourceType: types.OnDemandResourceTypeAmi,
				ScanId:       aws.String(tt.scanID),
			})
			require.Error(t, err)
			assert.Equal(t, "ResourceNotFoundException", onDemandErrCode(err))
		})
	}
}

func TestListOnDemandScans(t *testing.T) {
	t.Parallel()

	f := newOnDemandFixture(t, 0)

	ids := make([]string, 0, 3)

	for range 3 {
		ids = append(ids, f.start(t, testAMI))
		*f.now = f.now.Add(time.Minute)
	}

	f.start(t, testWindowsAMI)

	first, err := f.client.ListOnDemandScans(t.Context(), &inspector2sdk.ListOnDemandScansInput{
		ResourceId: aws.String(testAMI), ResourceType: types.OnDemandResourceTypeAmi, MaxResults: aws.Int32(2),
	})
	require.NoError(t, err)
	require.Len(t, first.Items, 2)
	require.NotNil(t, first.NextToken)
	assert.Equal(t, ids[2], aws.ToString(first.Items[0].ScanId))
	assert.Equal(t, types.OnDemandScanStatusSuccessful, first.Items[0].ScanStatus)

	p := inspector2sdk.NewListOnDemandScansPaginator(f.client, &inspector2sdk.ListOnDemandScansInput{
		ResourceId: aws.String(testAMI), ResourceType: types.OnDemandResourceTypeAmi, MaxResults: aws.Int32(2),
	})

	var seen []string

	for p.HasMorePages() {
		out, pErr := p.NextPage(t.Context())
		require.NoError(t, pErr)

		for _, it := range out.Items {
			seen = append(seen, aws.ToString(it.ScanId))
		}
	}

	assert.Equal(t, []string{ids[2], ids[1], ids[0]}, seen)
}

func TestOnDemandScanIdempotentToken(t *testing.T) {
	t.Parallel()

	f := newOnDemandFixture(t, 0)
	in := &inspector2sdk.StartOnDemandScanInput{
		ResourceId: aws.String(testAMI), ResourceType: types.OnDemandResourceTypeAmi, ClientToken: aws.String("tok"),
	}

	first, err := f.client.StartOnDemandScan(t.Context(), in)
	require.NoError(t, err)

	again, err := f.client.StartOnDemandScan(t.Context(), in)
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(first.ScanId), aws.ToString(again.ScanId))

	in.ResourceId = aws.String(testWindowsAMI)
	_, err = f.client.StartOnDemandScan(t.Context(), in)
	require.Error(t, err)
}

func TestOnDemandScanSnapshotRoundTrip(t *testing.T) {
	t.Parallel()

	f := newOnDemandFixture(t, 0)
	scanID := f.start(t, testAMI)

	snap := f.backend.Snapshot(t.Context())
	require.NotEmpty(t, snap)

	dst := inspector2.NewInMemoryBackend(rtTestAccountID, rtTestRegion)
	require.NoError(t, dst.Restore(t.Context(), snap))

	got, err := dst.GetOnDemandScanStatus("AMI", testAMI, scanID)
	require.NoError(t, err)
	assert.Equal(t, scanID, got.ScanID)
}
