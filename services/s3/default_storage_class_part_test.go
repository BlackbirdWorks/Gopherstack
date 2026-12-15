package s3_test

import (
	"io"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk_s3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBucketDefaultStorageClass(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		class      types.BucketDefaultStorageClass
		reqClass   types.StorageClass
		wantStored types.StorageClass
		wantErr    bool
	}{
		{name: "standard", class: types.BucketDefaultStorageClassStandard, wantStored: types.StorageClassStandard},
		{
			name:       "tiering",
			class:      types.BucketDefaultStorageClassIntelligentTiering,
			wantStored: types.StorageClassIntelligentTiering,
		},
		{
			name: "request wins", class: types.BucketDefaultStorageClassIntelligentTiering,
			reqClass: types.StorageClassStandardIa, wantStored: types.StorageClassStandardIa,
		},
		{name: "invalid", class: "GLACIER", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newRealS3ClientTest(t)
			ctx := t.Context()
			bucket := "dsc-" + strings.ReplaceAll(tt.name, " ", "-")

			_, err := client.CreateBucket(ctx, &sdk_s3.CreateBucketInput{Bucket: aws.String(bucket)})
			require.NoError(t, err)

			before, err := client.GetBucketDefaultStorageClass(
				ctx,
				&sdk_s3.GetBucketDefaultStorageClassInput{Bucket: aws.String(bucket)},
			)
			require.NoError(t, err)
			assert.Equal(
				t,
				types.BucketDefaultStorageClassStandard,
				before.DefaultStorageClassConfiguration.DefaultStorageClass,
			)

			_, err = client.PutBucketDefaultStorageClass(ctx, &sdk_s3.PutBucketDefaultStorageClassInput{
				Bucket: aws.String(bucket),
				DefaultStorageClassConfiguration: &types.DefaultStorageClassConfiguration{
					DefaultStorageClass: tt.class,
				},
			})
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)

			got, err := client.GetBucketDefaultStorageClass(
				ctx,
				&sdk_s3.GetBucketDefaultStorageClassInput{Bucket: aws.String(bucket)},
			)
			require.NoError(t, err)
			assert.Equal(t, tt.class, got.DefaultStorageClassConfiguration.DefaultStorageClass)

			_, err = client.PutObject(ctx, &sdk_s3.PutObjectInput{
				Bucket: aws.String(
					bucket,
				),
				Key:          aws.String("k"),
				Body:         strings.NewReader("x"),
				StorageClass: tt.reqClass,
			})
			require.NoError(t, err)

			head, err := client.HeadObject(
				ctx,
				&sdk_s3.HeadObjectInput{Bucket: aws.String(bucket), Key: aws.String("k")},
			)
			require.NoError(t, err)

			want := tt.wantStored
			if want == types.StorageClassStandard {
				want = ""
			}

			assert.Equal(t, want, head.StorageClass)
		})
	}
}

func TestBucketDefaultStorageClassMultipart(t *testing.T) {
	t.Parallel()

	client := newRealS3ClientTest(t)
	ctx := t.Context()

	_, err := client.CreateBucket(ctx, &sdk_s3.CreateBucketInput{Bucket: aws.String("dsc-mpu")})
	require.NoError(t, err)

	_, err = client.PutBucketDefaultStorageClass(ctx, &sdk_s3.PutBucketDefaultStorageClassInput{
		Bucket: aws.String("dsc-mpu"),
		DefaultStorageClassConfiguration: &types.DefaultStorageClassConfiguration{
			DefaultStorageClass: types.BucketDefaultStorageClassIntelligentTiering,
		},
	})
	require.NoError(t, err)

	mpu, err := client.CreateMultipartUpload(
		ctx,
		&sdk_s3.CreateMultipartUploadInput{Bucket: aws.String("dsc-mpu"), Key: aws.String("big")},
	)
	require.NoError(t, err)

	up, err := client.UploadPart(ctx, &sdk_s3.UploadPartInput{
		Bucket: aws.String("dsc-mpu"), Key: aws.String("big"), UploadId: mpu.UploadId,
		PartNumber: aws.Int32(1), Body: strings.NewReader("part"),
	})
	require.NoError(t, err)

	_, err = client.CompleteMultipartUpload(ctx, &sdk_s3.CompleteMultipartUploadInput{
		Bucket:   aws.String("dsc-mpu"),
		Key:      aws.String("big"),
		UploadId: mpu.UploadId,
		MultipartUpload: &types.CompletedMultipartUpload{
			Parts: []types.CompletedPart{{ETag: up.ETag, PartNumber: aws.Int32(1)}},
		},
	})
	require.NoError(t, err)

	head, err := client.HeadObject(ctx, &sdk_s3.HeadObjectInput{Bucket: aws.String("dsc-mpu"), Key: aws.String("big")})
	require.NoError(t, err)
	assert.Equal(t, types.StorageClassIntelligentTiering, head.StorageClass)
}

func TestDefaultStorageClassMissingBucket(t *testing.T) {
	t.Parallel()

	client := newRealS3ClientTest(t)

	_, err := client.GetBucketDefaultStorageClass(
		t.Context(),
		&sdk_s3.GetBucketDefaultStorageClassInput{Bucket: aws.String("nope-bucket")},
	)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NoSuchBucket")
}

func TestGetPart(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		rangeHdr  string
		want      string
		wantErr   string
		wantState types.MultipartUploadStatus
		partNum   int32
		complete  bool
	}{
		{name: "in progress", partNum: 2, want: "second-part", wantState: types.MultipartUploadStatusInProgress},
		{name: "completed", complete: true, partNum: 1, want: "first", wantState: types.MultipartUploadStatusCompleted},
		{
			name:      "completed part 2",
			complete:  true,
			partNum:   2,
			want:      "second-part",
			wantState: types.MultipartUploadStatusCompleted,
		},
		{
			name:      "range",
			partNum:   2,
			rangeHdr:  "bytes=0-5",
			want:      "second",
			wantState: types.MultipartUploadStatusInProgress,
		},
		{name: "missing part", partNum: 5, wantErr: "InvalidPart"},
		{name: "part zero", partNum: 0, wantErr: "InvalidArgument"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newRealS3ClientTest(t)
			ctx := t.Context()
			bucket := "getpart-" + strings.ReplaceAll(tt.name, " ", "-")

			_, err := client.CreateBucket(ctx, &sdk_s3.CreateBucketInput{Bucket: aws.String(bucket)})
			require.NoError(t, err)

			mpu, err := client.CreateMultipartUpload(
				ctx,
				&sdk_s3.CreateMultipartUploadInput{Bucket: aws.String(bucket), Key: aws.String("obj")},
			)
			require.NoError(t, err)

			parts := make([]types.CompletedPart, 0, 2)

			for n, body := range []string{"first", "second-part"} {
				up, upErr := client.UploadPart(ctx, &sdk_s3.UploadPartInput{
					Bucket: aws.String(bucket), Key: aws.String("obj"), UploadId: mpu.UploadId,
					PartNumber: aws.Int32(int32(n + 1)), Body: strings.NewReader(body),
				})
				require.NoError(t, upErr)

				parts = append(parts, types.CompletedPart{ETag: up.ETag, PartNumber: aws.Int32(int32(n + 1))})
			}

			if tt.complete {
				_, err = client.CompleteMultipartUpload(ctx, &sdk_s3.CompleteMultipartUploadInput{
					Bucket: aws.String(bucket), Key: aws.String("obj"), UploadId: mpu.UploadId,
					MultipartUpload: &types.CompletedMultipartUpload{Parts: parts},
				})
				require.NoError(t, err)
			}

			in := &sdk_s3.GetPartInput{
				Bucket: aws.String(
					bucket,
				),
				Key:        aws.String("obj"),
				UploadId:   mpu.UploadId,
				PartNumber: aws.Int32(tt.partNum),
			}
			if tt.rangeHdr != "" {
				in.Range = aws.String(tt.rangeHdr)
			}

			out, err := client.GetPart(ctx, in)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)

				return
			}

			require.NoError(t, err)

			body, err := io.ReadAll(out.Body)
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(body))
			assert.Equal(t, tt.wantState, out.MultipartUploadStatus)
			assert.NotEmpty(t, aws.ToString(out.ETag))

			if tt.rangeHdr != "" {
				assert.NotEmpty(t, aws.ToString(out.ContentRange))
			}
		})
	}
}

func TestGetPartUnknownUpload(t *testing.T) {
	t.Parallel()

	client := newRealS3ClientTest(t)
	ctx := t.Context()

	_, err := client.CreateBucket(ctx, &sdk_s3.CreateBucketInput{Bucket: aws.String("getpart-unknown")})
	require.NoError(t, err)

	_, err = client.GetPart(ctx, &sdk_s3.GetPartInput{
		Bucket: aws.String(
			"getpart-unknown",
		),
		Key:        aws.String("k"),
		UploadId:   aws.String("nope"),
		PartNumber: aws.Int32(1),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NoSuchUpload")
}
