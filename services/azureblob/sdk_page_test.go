package azureblob_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/appendblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/bloberror"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/pageblob"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSDK_PageBlob_SequenceNumber(t *testing.T) {
	t.Parallel()

	maxAction, update, inc := pageblob.SequenceNumberActionTypeMax, pageblob.SequenceNumberActionTypeUpdate,
		pageblob.SequenceNumberActionTypeIncrement

	tests := []struct {
		action  *pageblob.SequenceNumberActionType
		value   *int64
		name    string
		wantErr bloberror.Code
		want    int64
	}{
		{name: "update", action: &update, value: new(int64(7)), want: 7},
		{name: "max_raises", action: &maxAction, value: new(int64(9)), want: 9},
		{name: "max_keeps", action: &maxAction, value: new(int64(1)), want: 3},
		{name: "increment", action: &inc, want: 4},
		{name: "update_without_value", action: &update, wantErr: bloberror.MissingRequiredHeader},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			env := newSDKEnv(t)
			pb := env.cc.NewPageBlobClient("seq.vhd")

			_, err := pb.Create(ctx, 1024, &pageblob.CreateOptions{SequenceNumber: new(int64(3))})
			require.NoError(t, err)

			resp, err := pb.UpdateSequenceNumber(ctx, &pageblob.UpdateSequenceNumberOptions{
				ActionType: tt.action, SequenceNumber: tt.value,
			})
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.True(t, bloberror.HasCode(err, tt.wantErr), "got %v", err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, *resp.BlobSequenceNumber)

			props, err := pb.GetProperties(ctx, nil)
			require.NoError(t, err)
			assert.Equal(t, tt.want, *props.BlobSequenceNumber)
		})
	}
}

func TestSDK_PageBlob_SequenceConditions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		cond    pageblob.SequenceNumberAccessConditions
		name    string
		wantErr bool
	}{
		{
			name: "le_ok",
			cond: pageblob.SequenceNumberAccessConditions{IfSequenceNumberLessThanOrEqualTo: new(int64(5))},
		},
		{
			name: "le_fail", wantErr: true,
			cond: pageblob.SequenceNumberAccessConditions{IfSequenceNumberLessThanOrEqualTo: new(int64(4))},
		},
		{name: "lt_ok", cond: pageblob.SequenceNumberAccessConditions{IfSequenceNumberLessThan: new(int64(6))}},
		{
			name: "lt_fail", wantErr: true,
			cond: pageblob.SequenceNumberAccessConditions{IfSequenceNumberLessThan: new(int64(5))},
		},
		{name: "eq_ok", cond: pageblob.SequenceNumberAccessConditions{IfSequenceNumberEqualTo: new(int64(5))}},
		{
			name: "eq_fail", wantErr: true,
			cond: pageblob.SequenceNumberAccessConditions{IfSequenceNumberEqualTo: new(int64(6))},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			env := newSDKEnv(t)
			pb := env.cc.NewPageBlobClient("cond.vhd")

			_, err := pb.Create(ctx, 1024, &pageblob.CreateOptions{SequenceNumber: new(int64(5))})
			require.NoError(t, err)

			_, err = pb.UploadPages(ctx, body(string(bytes.Repeat([]byte{'x'}, 512))), blob.HTTPRange{Count: 512},
				&pageblob.UploadPagesOptions{SequenceNumberAccessConditions: &tt.cond})
			if tt.wantErr {
				requireStorageErr(t, err, bloberror.SequenceNumberConditionNotMet, http.StatusPreconditionFailed)

				_, err = pb.ClearPages(ctx, blob.HTTPRange{Count: 512},
					&pageblob.ClearPagesOptions{SequenceNumberAccessConditions: &tt.cond})
				requireStorageErr(t, err, bloberror.SequenceNumberConditionNotMet, http.StatusPreconditionFailed)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestSDK_PageBlob_RangesDiff(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	env := newSDKEnv(t)
	pb := env.cc.NewPageBlobClient("diff.vhd")

	_, err := pb.Create(ctx, 4096, nil)
	require.NoError(t, err)

	page := func(b byte) string { return string(bytes.Repeat([]byte{b}, 512)) }

	for i, b := range []byte{'a', 'b', 'c'} {
		_, err = pb.UploadPages(ctx, body(page(b)), blob.HTTPRange{Offset: int64(i) * 512, Count: 512}, nil)
		require.NoError(t, err)
	}

	snap1, err := pb.CreateSnapshot(ctx, nil)
	require.NoError(t, err)

	_, err = pb.UploadPages(ctx, body(page('z')), blob.HTTPRange{Offset: 512, Count: 512}, nil)
	require.NoError(t, err)

	_, err = pb.ClearPages(ctx, blob.HTTPRange{Offset: 1024, Count: 512}, nil)
	require.NoError(t, err)

	_, err = pb.UploadPages(ctx, body(page('n')), blob.HTTPRange{Offset: 2048, Count: 512}, nil)
	require.NoError(t, err)

	pg, err := pb.NewGetPageRangesDiffPager(&pageblob.GetPageRangesDiffOptions{PrevSnapshot: snap1.Snapshot}).
		NextPage(ctx)
	require.NoError(t, err)

	changed := make([][2]int64, 0, len(pg.PageList.PageRange))
	cleared := make([][2]int64, 0, len(pg.PageList.ClearRange))
	for _, r := range pg.PageList.PageRange {
		changed = append(changed, [2]int64{*r.Start, *r.End})
	}

	for _, r := range pg.PageList.ClearRange {
		cleared = append(cleared, [2]int64{*r.Start, *r.End})
	}

	assert.Equal(t, [][2]int64{{512, 1023}, {2048, 2559}}, changed)
	assert.Equal(t, [][2]int64{{1024, 1535}}, cleared)

	_, err = pb.NewGetPageRangesDiffPager(&pageblob.GetPageRangesDiffOptions{
		PrevSnapshot: new("2000-01-01T00:00:00.0000000Z"),
	}).NextPage(ctx)
	requireStorageErr(t, err, "PreviousSnapshotNotFound", http.StatusConflict)

	snap2, err := pb.CreateSnapshot(ctx, nil)
	require.NoError(t, err)

	_, err = pb.NewGetPageRangesDiffPager(&pageblob.GetPageRangesDiffOptions{
		PrevSnapshot: snap2.Snapshot, Snapshot: snap1.Snapshot,
	}).NextPage(ctx)
	requireStorageErr(t, err, "PreviousSnapshotCannotBeNewer", http.StatusBadRequest)
}

func TestSDK_PageBlob_UploadPagesFromURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		count     int64
		srcOffset int64
		wantErr   bool
		external  bool
	}{
		{name: "local_source", count: 512},
		{name: "local_range", count: 512, srcOffset: 512},
		{name: "external_source", count: 512, external: true},
		{name: "unaligned_count", count: 100, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			env := newSDKEnv(t)
			content := append(bytes.Repeat([]byte{'p'}, 512), bytes.Repeat([]byte{'q'}, 512)...)

			src := env.cc.NewBlockBlobClient("src.bin")
			_, err := src.UploadBuffer(ctx, content, nil)
			require.NoError(t, err)

			srcURL := src.URL()

			if tt.external {
				ext := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					_, _ = w.Write(content)
				}))
				t.Cleanup(ext.Close)

				srcURL = ext.URL + "/otheracct/c/b"
			}

			pb := env.cc.NewPageBlobClient("dst.vhd")
			_, err = pb.Create(ctx, 2048, nil)
			require.NoError(t, err)

			_, err = pb.UploadPagesFromURL(ctx, srcURL, tt.srcOffset, 512, tt.count, nil)
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)

			dl, err := pb.DownloadStream(
				ctx,
				&blob.DownloadStreamOptions{Range: blob.HTTPRange{Offset: 512, Count: 512}},
			)
			require.NoError(t, err)

			got, err := io.ReadAll(dl.Body)
			require.NoError(t, err)
			assert.Equal(t, content[tt.srcOffset:tt.srcOffset+512], got)
		})
	}
}

func TestSDK_AppendBlob_AppendBlockFromURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		external bool
	}{
		{name: "local_source"},
		{name: "external_source", external: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			env := newSDKEnv(t)

			src := env.cc.NewBlockBlobClient("src.bin")
			_, err := src.UploadBuffer(ctx, []byte("from-source"), nil)
			require.NoError(t, err)

			srcURL := src.URL()

			if tt.external {
				ext := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					_, _ = w.Write([]byte("from-source"))
				}))
				t.Cleanup(ext.Close)

				srcURL = ext.URL + "/otheracct/c/b"
			}

			ab := env.cc.NewAppendBlobClient("log.txt")
			_, err = ab.Create(ctx, nil)
			require.NoError(t, err)

			_, err = ab.AppendBlock(ctx, body("head;"), nil)
			require.NoError(t, err)

			resp, err := ab.AppendBlockFromURL(ctx, srcURL, &appendblob.AppendBlockFromURLOptions{})
			require.NoError(t, err)
			assert.Equal(t, "5", *resp.BlobAppendOffset)

			dl, err := ab.DownloadStream(ctx, nil)
			require.NoError(t, err)

			got, err := io.ReadAll(dl.Body)
			require.NoError(t, err)
			assert.Equal(t, "head;from-source", string(got))
		})
	}
}
