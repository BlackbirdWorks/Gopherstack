package s3

import (
	"context"
	"encoding/xml"
	"net/http"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
)

type defaultStorageClassConfiguration struct {
	XMLName             xml.Name `xml:"DefaultStorageClassConfiguration"`
	Xmlns               string   `xml:"xmlns,attr,omitempty"`
	DefaultStorageClass string   `xml:"DefaultStorageClass"`
}

func validDefaultStorageClass(sc string) bool {
	return sc == string(types.BucketDefaultStorageClassStandard) ||
		sc == string(types.BucketDefaultStorageClassIntelligentTiering)
}

// PutBucketDefaultStorageClass sets the storage class used by writes that omit x-amz-storage-class.
func (b *InMemoryBackend) PutBucketDefaultStorageClass(_ context.Context, bucketName, class string) error {
	if !validDefaultStorageClass(class) {
		return ErrInvalidStorageClass
	}

	b.mu.RLock("PutBucketDefaultStorageClass")
	bucket, err := b.getBucket(bucketName)
	b.mu.RUnlock()

	if err != nil {
		return err
	}

	bucket.mu.Lock("PutBucketDefaultStorageClass")
	defer bucket.mu.Unlock()

	bucket.DefaultStorageClass = class

	return nil
}

// GetBucketDefaultStorageClass returns the bucket's default storage class, STANDARD when unset.
func (b *InMemoryBackend) GetBucketDefaultStorageClass(_ context.Context, bucketName string) (string, error) {
	b.mu.RLock("GetBucketDefaultStorageClass")
	bucket, err := b.getBucket(bucketName)
	b.mu.RUnlock()

	if err != nil {
		return "", err
	}

	bucket.mu.RLock("GetBucketDefaultStorageClass")
	defer bucket.mu.RUnlock()

	if bucket.DefaultStorageClass == "" {
		return storageStandard, nil
	}

	return bucket.DefaultStorageClass, nil
}

func (b *StoredBucket) effectiveStorageClass(requested string) string {
	if requested != "" {
		return requested
	}

	b.mu.RLock("effectiveStorageClass")
	defer b.mu.RUnlock()

	return b.defaultStorageClassLocked()
}

func (b *StoredBucket) putInputWithDefaultClass(input *s3.PutObjectInput) *s3.PutObjectInput {
	sc := b.effectiveStorageClass(string(input.StorageClass))
	if sc == string(input.StorageClass) {
		return input
	}

	withClass := *input
	withClass.StorageClass = types.StorageClass(sc)

	return &withClass
}

func (b *StoredBucket) defaultStorageClassLocked() string {
	if b.DefaultStorageClass == storageStandard {
		return ""
	}

	return b.DefaultStorageClass
}

func (h *S3Handler) handlePutBucketDefaultStorageClass(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	bucket string,
) {
	h.setOperation(ctx, "PutBucketDefaultStorageClass")

	var cfg defaultStorageClassConfiguration

	body, _ := httputils.ReadBody(r)
	if err := xml.Unmarshal(body, &cfg); err != nil {
		httputils.WriteS3ErrorResponse(ctx, w, r, ErrorResponse{
			Code:    errMalformedXML,
			Message: errMalformedXMLMsg,
		}, http.StatusBadRequest)

		return
	}

	if err := h.Backend.PutBucketDefaultStorageClass(ctx, bucket, cfg.DefaultStorageClass); err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *S3Handler) handleGetBucketDefaultStorageClass(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	bucket string,
) {
	h.setOperation(ctx, "GetBucketDefaultStorageClass")

	class, err := h.Backend.GetBucketDefaultStorageClass(ctx, bucket)
	if err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	httputils.WriteXML(ctx, w, http.StatusOK,
		defaultStorageClassConfiguration{Xmlns: xmlNamespaceS3, DefaultStorageClass: class})
}
