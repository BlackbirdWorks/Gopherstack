package s3

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
)

const maxPartNumber = 10000

// GetPart returns one part of an in-progress or completed multipart upload.
func (b *InMemoryBackend) GetPart(ctx context.Context, input *s3.GetPartInput) (*s3.GetPartOutput, error) {
	bucketName, key := aws.ToString(input.Bucket), aws.ToString(input.Key)
	uploadID, partNumber := aws.ToString(input.UploadId), aws.ToInt32(input.PartNumber)

	if partNumber < 1 || partNumber > maxPartNumber {
		return nil, ErrInvalidArgument
	}

	b.mu.RLock("GetPart")
	bucket, err := b.getBucket(bucketName)
	upload := b.getUpload(bucketName, uploadID)
	b.mu.RUnlock()

	if err != nil {
		return nil, err
	}

	if upload != nil && upload.Key == key {
		return inProgressPart(upload, partNumber)
	}

	ver := completedUploadVersion(bucket, key, uploadID)
	if ver == nil {
		return nil, ErrNoSuchUpload
	}

	return b.completedPart(ctx, bucketName, key, ver, partNumber)
}

func inProgressPart(upload *StoredMultipartUpload, partNumber int32) (*s3.GetPartOutput, error) {
	upload.mu.RLock("GetPart")
	defer upload.mu.RUnlock()

	part, ok := upload.Parts[partNumber]
	if !ok {
		return nil, ErrInvalidPart
	}

	sc := upload.StorageClass
	if sc == "" {
		sc = storageStandard
	}

	return &s3.GetPartOutput{
		Body:                  io.NopCloser(bytes.NewReader(bytes.Clone(part.Data))),
		ContentLength:         aws.Int64(int64(len(part.Data))),
		ETag:                  aws.String(part.ETag),
		MultipartUploadStatus: types.MultipartUploadStatusInProgress,
		StorageClass:          types.StorageClass(sc),
		ServerSideEncryption:  types.ServerSideEncryption(upload.SSE.Algorithm),
		SSEKMSKeyId:           ptrIfSet(upload.SSE.KMSKeyID),
		ChecksumCRC32:         part.ChecksumCRC32,
		ChecksumCRC32C:        part.ChecksumCRC32C,
		ChecksumCRC64NVME:     part.ChecksumCRC64NVME,
		ChecksumMD5:           part.ChecksumMD5,
		ChecksumSHA1:          part.ChecksumSHA1,
		ChecksumSHA256:        part.ChecksumSHA256,
		ChecksumSHA512:        part.ChecksumSHA512,
	}, nil
}

func ptrIfSet(s string) *string {
	if s == "" {
		return nil
	}

	return aws.String(s)
}

func completedUploadVersion(bucket *StoredBucket, key, uploadID string) *StoredObjectVersion {
	bucket.mu.RLock("GetPart.completed")
	obj, ok := bucket.Objects[key]
	bucket.mu.RUnlock()

	if !ok {
		return nil
	}

	obj.mu.RLock("GetPart.completed")
	defer obj.mu.RUnlock()

	for _, v := range obj.Versions {
		if v.UploadID == uploadID && !v.Deleted {
			snap := *v

			return &snap
		}
	}

	return nil
}

func (b *InMemoryBackend) completedPart(
	ctx context.Context,
	bucketName, key string,
	ver *StoredObjectVersion,
	partNumber int32,
) (*s3.GetPartOutput, error) {
	var offset int64

	var part *StoredObjectPart

	for i := range ver.Parts {
		if ver.Parts[i].PartNumber == partNumber {
			part = &ver.Parts[i]

			break
		}

		offset += ver.Parts[i].Size
	}

	if part == nil {
		return nil, ErrInvalidPart
	}

	obj, err := b.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucketName), Key: aws.String(key), VersionId: aws.String(ver.VersionID),
	})
	if err != nil {
		return nil, err
	}

	whole, err := io.ReadAll(obj.Body)
	_ = obj.Body.Close()

	if err != nil {
		return nil, err
	}

	if offset+part.Size > int64(len(whole)) {
		return nil, ErrInvalidPart
	}

	data := whole[offset : offset+part.Size]
	sc := ver.StorageClass
	if sc == "" {
		sc = storageStandard
	}

	out := &s3.GetPartOutput{
		Body:                  io.NopCloser(bytes.NewReader(data)),
		ContentLength:         aws.Int64(part.Size),
		ETag:                  aws.String(`"` + md5Hex(data) + `"`),
		MultipartUploadStatus: types.MultipartUploadStatusCompleted,
		StorageClass:          types.StorageClass(sc),
		ServerSideEncryption:  types.ServerSideEncryption(ver.SSEAlgorithm),
		SSEKMSKeyId:           ptrIfSet(ver.SSEKMSKeyID),
		ChecksumCRC32:         part.ChecksumCRC32,
		ChecksumCRC32C:        part.ChecksumCRC32C,
		ChecksumCRC64NVME:     part.ChecksumCRC64NVME,
		ChecksumMD5:           part.ChecksumMD5,
		ChecksumSHA1:          part.ChecksumSHA1,
		ChecksumSHA256:        part.ChecksumSHA256,
		ChecksumSHA512:        part.ChecksumSHA512,
	}

	if ver.VersionID != NullVersion {
		out.VersionId = aws.String(ver.VersionID)
	}

	return out, nil
}

func (h *S3Handler) getPart(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	bucket, key string,
) {
	h.setOperation(ctx, "GetPart")

	partNumber, err := strconv.ParseInt(httputils.RawQueryGet(r.URL.RawQuery, "partNumber"), 10, 32)
	if err != nil {
		WriteError(ctx, w, r, ErrInvalidArgument)

		return
	}

	out, err := h.Backend.GetPart(ctx, &s3.GetPartInput{
		Bucket:     aws.String(bucket),
		Key:        aws.String(key),
		UploadId:   aws.String(httputils.RawQueryGet(r.URL.RawQuery, "uploadId")),
		PartNumber: aws.Int32(int32(partNumber)), // #nosec G115 -- ParseInt bitSize 32
	})
	if err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	data, err := io.ReadAll(out.Body)
	_ = out.Body.Close()

	if err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	h.setCommonHeaders(w, objectCommonDetails{
		ETag: out.ETag, ContentLength: aws.Int64(int64(len(data))), VersionID: out.VersionId,
		StorageClass: string(out.StorageClass), ChecksumCRC32: out.ChecksumCRC32, ChecksumCRC32C: out.ChecksumCRC32C,
		ChecksumCRC64NVME: out.ChecksumCRC64NVME, ChecksumMD5: out.ChecksumMD5, ChecksumSHA1: out.ChecksumSHA1,
		ChecksumSHA256: out.ChecksumSHA256, ChecksumSHA512: out.ChecksumSHA512,
	})
	setSSEHeaders(
		w,
		objectCommonDetails{SSEAlgorithm: string(out.ServerSideEncryption), SSEKMSKeyID: aws.ToString(out.SSEKMSKeyId)},
	)
	w.Header().Set("X-Amz-Multipart-Upload-Status", string(out.MultipartUploadStatus))

	if rng := r.Header.Get("Range"); rng != "" && h.serveRange(ctx, w, r, data, rng) {
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data) // #nosec G705
}
