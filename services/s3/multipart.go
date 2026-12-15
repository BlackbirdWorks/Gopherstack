package s3

import (
	"bytes"
	"context"
	"crypto/md5"  //nolint:gosec // MD5 required for S3 ETag compatibility
	"crypto/sha1" //nolint:gosec // SHA1 required for S3 checksum compatibility
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// multipartMinPartSize is the AWS minimum non-last part size for multipart uploads.
const multipartMinPartSize = 5 * 1024 * 1024

// getUpload returns the multipart upload for uploadID, but only if it belongs
// to bucketName — mirroring the old b.uploads[bucketName][uploadID] nested-map
// lookup, which returned nil both when the uploadID was absent and when it
// existed but under a different bucket. The caller must hold at least
// b.mu.RLock.
func (b *InMemoryBackend) getUpload(bucketName, uploadID string) *StoredMultipartUpload {
	upload, ok := b.uploads.Get(uploadID)
	if !ok || upload.Bucket != bucketName {
		return nil
	}

	return upload
}

func (b *InMemoryBackend) CreateMultipartUpload(
	ctx context.Context,
	input *s3.CreateMultipartUploadInput,
) (*s3.CreateMultipartUploadOutput, error) {
	bucketName := *input.Bucket
	key := *input.Key

	var bucket *StoredBucket
	var err error
	func() {
		b.mu.RLock("CreateMultipartUpload")
		defer b.mu.RUnlock()

		bucket, err = b.getBucket(bucketName)
	}()

	if err != nil {
		return nil, err
	}

	uploadID := newObjectVersionID()
	tagging := aws.ToString(input.Tagging)

	// Capture SSE config so envelope encryption can be applied to the
	// assembled body at Complete time. Prefer the ctx-supplied sseInfo
	// (set by the handler) because it carries the SSE-C raw key bytes that
	// the SDK input struct doesn't expose.
	sse, _ := ctx.Value(sseKey).(sseInfo)

	// Apply default bucket encryption if no SSE is specified in the request
	if sse.Algorithm == "" && sse.SSECAlgorithm == "" && bucket.EncryptionConfig != "" {
		var config ServerSideEncryptionConfiguration
		if xmlErr := xml.Unmarshal([]byte(bucket.EncryptionConfig), &config); xmlErr == nil && len(config.Rules) > 0 {
			def := config.Rules[0].ApplyServerSideEncryptionByDefault
			if def.SSEAlgorithm != "" {
				sse.Algorithm = def.SSEAlgorithm
				sse.KMSKeyID = def.KMSMasterKeyID
			}
		}
	}

	bucket.mu.RLock("CreateMultipartUpload")
	lockMode, lockUntil, lockHold, lockErr := objectLockRetention(
		bucket, input.ObjectLockMode, input.ObjectLockRetainUntilDate, input.ObjectLockLegalHoldStatus, time.Now(),
	)
	bucket.mu.RUnlock()

	if lockErr != nil {
		return nil, lockErr
	}

	if input.ObjectLockMode == "" {
		lockMode, lockUntil = "", time.Time{}
	}

	mpuAlgo := types.ChecksumAlgorithm(strings.ToUpper(string(input.ChecksumAlgorithm)))
	mpuType := resolveChecksumType(mpuAlgo, input.ChecksumType)

	initiated := time.Now().UTC()
	abortDate, abortRuleID, hasAbortRule := abortIncompleteInfoForUpload(bucket, key, initiated)

	b.mu.Lock("CreateMultipartUpload")
	defer b.mu.Unlock()

	b.uploads.Put(&StoredMultipartUpload{
		UploadID:          uploadID,
		Bucket:            bucketName,
		Key:               key,
		Parts:             make(map[int32]*StoredPart),
		Initiated:         initiated,
		Tagging:           tagging,
		SSE:               sse,
		StorageClass:      bucket.effectiveStorageClass(string(input.StorageClass)),
		ACL:               string(input.ACL),
		Expires:           aws.ToTime(input.Expires),
		mu:                lockmetrics.New("s3.upload"),
		ChecksumAlgorithm: mpuAlgo,
		ChecksumType:      mpuType,
		Headers: multipartObjectHeaders{
			Metadata:                maps.Clone(input.Metadata),
			ContentType:             aws.ToString(input.ContentType),
			ContentEncoding:         aws.ToString(input.ContentEncoding),
			ContentDisposition:      aws.ToString(input.ContentDisposition),
			CacheControl:            aws.ToString(input.CacheControl),
			ContentLanguage:         aws.ToString(input.ContentLanguage),
			WebsiteRedirectLocation: aws.ToString(input.WebsiteRedirectLocation),
			ObjectLockMode:          lockMode,
			RetainUntil:             lockUntil,
			LegalHold:               lockHold,
		},
	})

	out := &s3.CreateMultipartUploadOutput{
		Bucket:   input.Bucket,
		Key:      input.Key,
		UploadId: aws.String(uploadID),

		ChecksumAlgorithm: mpuAlgo,
		ChecksumType:      mpuType,
	}
	if hasAbortRule {
		out.AbortDate = aws.Time(abortDate)
		out.AbortRuleId = aws.String(abortRuleID)
	}

	return out, nil
}

func (b *InMemoryBackend) UploadPart(
	ctx context.Context,
	input *s3.UploadPartInput,
) (*s3.UploadPartOutput, error) {
	uploadID := *input.UploadId
	partNumber := *input.PartNumber
	bucketName := aws.ToString(input.Bucket)

	// 1. Snapshot the body while computing MD5 etag and S3 checksums.
	md5Hasher := httputils.GetMD5()
	defer httputils.PutMD5(md5Hasher)

	buf := httputils.GetBuffer()
	defer httputils.PutBuffer(buf)
	if n := bufferGrowHint(input.ContentLength); n > 0 {
		buf.Grow(n)
	}

	writers := []io.Writer{md5Hasher, buf}

	algo := inferChecksumAlgo(input)
	s3Hasher := newS3Hasher(algo)
	if s3Hasher != nil {
		writers = append(writers, s3Hasher)
	}

	tr := io.TeeReader(input.Body, io.MultiWriter(writers...))
	originalSize, err := copyPooled(io.Discard, tr)
	if err != nil {
		return nil, err
	}

	// Clone only if PutBuffer will recycle buf; parts are typically well above
	// the pool's 64KiB cap and get discarded, so the clone is usually skipped
	// (mirrors computeObjectHashes in objects.go).
	storedData := buf.Bytes()
	if httputils.WillPool(buf) {
		storedData = bytes.Clone(storedData)
	}
	etag := hex.EncodeToString(md5Hasher.Sum(nil))

	// 2. Validate Content-MD5 from context if present.
	decoded, dErr := contentMD5FromContext(ctx)
	if dErr != nil {
		return nil, dErr
	}

	if decoded != nil && !bytes.Equal(md5Hasher.Sum(nil), decoded) {
		return nil, ErrBadChecksum
	}

	if vErr := b.verifyChecksum(input, s3Hasher, algo); vErr != nil {
		return nil, vErr
	}

	quotedETag := "\"" + etag + "\""

	// 3. Store the part, including the checksum values just verified above --
	// ListParts (real Part.ChecksumCRC32/-CRC32C/-SHA1/-SHA256, api_op_ListParts.go)
	// otherwise has no way to report them, since they exist only on this
	// call's request/response and were never persisted onto the part before.
	if sErr := b.storePart(bucketName, uploadID, partNumber, &StoredPart{
		PartNumber:        partNumber,
		Data:              storedData,
		ETag:              quotedETag,
		Size:              originalSize,
		ChecksumCRC32:     input.ChecksumCRC32,
		ChecksumCRC32C:    input.ChecksumCRC32C,
		ChecksumCRC64NVME: input.ChecksumCRC64NVME,
		ChecksumMD5:       input.ChecksumMD5,
		ChecksumSHA512:    input.ChecksumSHA512,
		ChecksumSHA1:      input.ChecksumSHA1,
		ChecksumSHA256:    input.ChecksumSHA256,
	}); sErr != nil {
		return nil, sErr
	}

	return &s3.UploadPartOutput{
		ETag:              aws.String(quotedETag),
		ChecksumCRC32:     input.ChecksumCRC32,
		ChecksumCRC32C:    input.ChecksumCRC32C,
		ChecksumCRC64NVME: input.ChecksumCRC64NVME,
		ChecksumMD5:       input.ChecksumMD5,
		ChecksumSHA512:    input.ChecksumSHA512,
		ChecksumSHA1:      input.ChecksumSHA1,
		ChecksumSHA256:    input.ChecksumSHA256,
	}, nil
}

func (b *InMemoryBackend) CompleteMultipartUpload(
	ctx context.Context,
	input *s3.CompleteMultipartUploadInput,
) (*s3.CompleteMultipartUploadOutput, error) {
	uploadID := *input.UploadId
	bucketName := *input.Bucket
	key := *input.Key

	// 1. Read the upload pointer — we need it for assembly but don't consume
	// the upload yet, since assembly may fail (e.g. ErrInvalidPart) and the
	// caller should still be able to retry or abort.
	var upload *StoredMultipartUpload
	func() {
		b.mu.RLock(opCompleteMultipartUpload)
		defer b.mu.RUnlock()

		upload = b.getUpload(bucketName, uploadID)
	}()

	if upload == nil {
		return nil, ErrNoSuchUpload
	}

	// Snapshot the upload's tagging + SSE + storage class before claiming (the
	// upload is removed from the index during claim, so we must capture them
	// first).
	var tagging string
	var sse sseInfo
	var storageClass string
	var acl string
	var expires time.Time
	var headers multipartObjectHeaders
	func() {
		upload.mu.RLock("CompleteMultipartUpload.tagging")
		defer upload.mu.RUnlock()

		tagging = upload.Tagging
		sse = upload.SSE
		storageClass = upload.StorageClass
		acl = upload.ACL
		expires = upload.Expires
		headers = upload.Headers
		headers.Metadata = maps.Clone(upload.Headers.Metadata)
	}()

	// 2. Assemble and compress data. If this fails, the upload is untouched and
	// can be retried or aborted by the caller.
	assembled, err := b.assembleMultipartData(upload, input)
	if err != nil {
		logInvalidPart(ctx, upload, err)

		return nil, err
	}

	if input.MpuObjectSize != nil && *input.MpuObjectSize != assembled.size {
		return nil, ErrMpuObjectSizeMismatch
	}

	// 3. Claim the upload and commit the object in one critical section so a
	// failed If-Match/If-None-Match leaves the upload intact (412, retryable).
	versionID, err := b.commitMultipartObject(
		bucketName, uploadID, key, assembled, tagging, sse, storageClass, acl, expires, headers,
		input.IfMatch, input.IfNoneMatch,
	)
	if err != nil {
		return nil, err
	}

	out := &s3.CompleteMultipartUploadOutput{
		Bucket:    input.Bucket,
		Key:       input.Key,
		ETag:      aws.String(assembled.etag),
		VersionId: aws.String(versionID),
	}
	if assembled.checksum != "" {
		out.ChecksumType = assembled.checksumType
		setCompleteOutputChecksum(out, string(assembled.checksumAlgo), assembled.checksum)
	}

	return out, nil
}

// claimUploadLocked marks the upload closed (blocking UploadPart calls that
// already hold its pointer) and removes it from the index. Caller holds b.mu.
func (b *InMemoryBackend) claimUploadLocked(upload *StoredMultipartUpload) {
	func() {
		upload.mu.Lock("CompleteMultipartUpload.claim")
		defer upload.mu.Unlock()

		upload.closed = true
	}()

	b.deleteUploadLocked(upload.UploadID)
}

// multipartAssemblyResult holds the results of assembleMultipartData.
type multipartAssemblyResult struct {
	checksumAlgo   types.ChecksumAlgorithm
	checksumType   types.ChecksumType
	checksum       string
	etag           string
	compressedData []byte
	parts          []StoredObjectPart
	size           int64
	isCompressed   bool
}

// partsCompressor compresses a part sequence without concatenating it first.
type partsCompressor interface {
	CompressParts(parts [][]byte) ([]byte, error)
}

// collectPartsData gathers part data slices and part MD5 bytes under upload.mu.RLock.
// Part data is immutable once stored, so the returned slices stay valid after unlock.
func (b *InMemoryBackend) collectPartsData(
	upload *StoredMultipartUpload,
	parts []types.CompletedPart,
) ([][]byte, []byte, []StoredObjectPart, error) {
	upload.mu.RLock(opCompleteMultipartUpload)
	defer upload.mu.RUnlock()

	return b.collectPartsDataLocked(upload, parts)
}

func (b *InMemoryBackend) collectPartsDataLocked(
	upload *StoredMultipartUpload,
	parts []types.CompletedPart,
) ([][]byte, []byte, []StoredObjectPart, error) {
	for i := 1; i < len(parts); i++ {
		if *parts[i].PartNumber <= *parts[i-1].PartNumber {
			return nil, nil, nil, ErrInvalidPartOrder
		}
	}

	chunks := make([][]byte, 0, len(parts))
	md5s := make([]byte, 0, len(parts)*md5.Size)
	partsMeta := make([]StoredObjectPart, 0, len(parts))

	for i, part := range parts {
		rawBytes, spMeta, partBytes, err := b.validateAndExtractPart(upload, part, i == len(parts)-1)
		if err != nil {
			return nil, nil, nil, err
		}

		chunks = append(chunks, partBytes)
		md5s = append(md5s, rawBytes...)
		partsMeta = append(partsMeta, spMeta)
	}

	return chunks, md5s, partsMeta, nil
}

// validateAndExtractPart validates a single completed part against its stored
// counterpart, and returns the raw MD5 bytes decoded from its ETag, metadata, and raw data bytes.
func (b *InMemoryBackend) validateAndExtractPart(
	upload *StoredMultipartUpload,
	part types.CompletedPart,
	isLastPart bool,
) ([]byte, StoredObjectPart, []byte, error) {
	pNum := *part.PartNumber
	sent := aws.ToString(part.ETag)

	storedPart, ok := upload.Parts[pNum]
	if !ok {
		return nil, StoredObjectPart{}, nil, newInvalidPart(upload, invalidPartMissing, pNum, sent, "")
	}

	if strings.Trim(sent, `"`) != strings.Trim(storedPart.ETag, `"`) {
		return nil, StoredObjectPart{}, nil, newInvalidPart(
			upload,
			invalidPartETagMismatch,
			pNum,
			sent,
			storedPart.ETag,
		)
	}

	if !isLastPart && storedPart.Size < multipartMinPartSize && !b.skipMultipartSizeCheck {
		return nil, StoredObjectPart{}, nil, ErrEntityTooSmall
	}

	rawETag := strings.Trim(storedPart.ETag, "\"")

	rawBytes, err := hex.DecodeString(rawETag)
	if err != nil {
		return nil, StoredObjectPart{}, nil, newInvalidPart(
			upload,
			invalidPartBadStoredETag,
			pNum,
			sent,
			storedPart.ETag,
		)
	}

	meta := StoredObjectPart{
		PartNumber:        pNum,
		Size:              storedPart.Size,
		ChecksumCRC32:     storedPart.ChecksumCRC32,
		ChecksumCRC32C:    storedPart.ChecksumCRC32C,
		ChecksumCRC64NVME: storedPart.ChecksumCRC64NVME,
		ChecksumMD5:       storedPart.ChecksumMD5,
		ChecksumSHA512:    storedPart.ChecksumSHA512,
		ChecksumSHA1:      storedPart.ChecksumSHA1,
		ChecksumSHA256:    storedPart.ChecksumSHA256,
	}

	return rawBytes, meta, storedPart.Data, nil
}

// assembleMultipartData reads all parts under the per-upload read lock, assembles
// the combined payload, compresses it, and returns the assembled result.
//
// The ETag follows the AWS multipart format: MD5 of the concatenated raw MD5
// bytes of each part, formatted as "<hex>-<partCount>".
func (b *InMemoryBackend) assembleMultipartData(
	upload *StoredMultipartUpload,
	input *s3.CompleteMultipartUploadInput,
) (multipartAssemblyResult, error) {
	// AWS rejects CompleteMultipartUpload with an empty (or absent) parts list:
	// the request must enumerate at least one previously-uploaded part.
	if input.MultipartUpload == nil || len(input.MultipartUpload.Parts) == 0 {
		return multipartAssemblyResult{}, ErrEmptyParts
	}

	parts := input.MultipartUpload.Parts

	chunks, partMD5s, partsMeta, err := b.collectPartsData(upload, parts)
	if err != nil {
		return multipartAssemblyResult{}, err
	}

	total := 0
	for _, c := range chunks {
		total += len(c)
	}

	storedData, isCompressed, err := b.encodeMultipartBody(chunks, total)
	if err != nil {
		return multipartAssemblyResult{}, err
	}

	// Compute the AWS multipart ETag: MD5 of the concatenated raw part MD5 bytes,
	// followed by "-N" where N is the part count.
	combinedHash := md5.Sum(partMD5s) //nolint:gosec // MD5 required for S3 ETag
	etag := fmt.Sprintf("\"%s-%d\"", hex.EncodeToString(combinedHash[:]), len(parts))

	var objectChecksum string
	if upload.ChecksumAlgorithm != "" {
		objectChecksum = multipartObjectChecksum(upload.ChecksumAlgorithm, upload.ChecksumType, chunks, partsMeta)
		vErr := verifyCompleteChecksum(input, upload.ChecksumAlgorithm, upload.ChecksumType, objectChecksum)
		if vErr != nil {
			return multipartAssemblyResult{}, vErr
		}
	}

	return multipartAssemblyResult{
		checksumAlgo:   upload.ChecksumAlgorithm,
		checksumType:   upload.ChecksumType,
		checksum:       objectChecksum,
		compressedData: storedData,
		size:           int64(total),
		etag:           etag,
		parts:          partsMeta,
		isCompressed:   isCompressed,
	}, nil
}

// encodeMultipartBody returns the stored body for the part chunks, compressed
// when the compressor applies and the data compresses.
func (b *InMemoryBackend) encodeMultipartBody(chunks [][]byte, total int) ([]byte, bool, error) {
	if b.compressor != nil && (b.compressionMinBytes == 0 || total >= b.compressionMinBytes) {
		return b.compressBody(chunks)
	}

	return slices.Concat(chunks...), false, nil
}

// compressBody compresses the concatenation of parts, returning whether the
// result is compressed. Callers must have checked b.compressor != nil.
func (b *InMemoryBackend) compressBody(parts [][]byte) ([]byte, bool, error) {
	switch c := b.compressor.(type) {
	case storeCompressor:
		return c.CompressForStore(parts)
	case partsCompressor:
		out, err := c.CompressParts(parts)

		return out, err == nil, err
	default:
		out, err := b.compressor.Compress(slices.Concat(parts...))

		return out, err == nil, err
	}
}

// getOrCreateObjectChecked requires the bucket write lock.
func getOrCreateObjectChecked(bucket *StoredBucket, key string, ifMatch, ifNoneMatch *string) (*StoredObject, error) {
	obj, exists := bucket.Objects[key]
	if err := checkWritePreconditions(obj, ifMatch, ifNoneMatch); err != nil {
		return nil, err
	}

	if !exists {
		obj = &StoredObject{
			Key:      key,
			Versions: make(map[string]*StoredObjectVersion),
			mu:       lockmetrics.New("s3.object"),
		}
		bucket.Objects[key] = obj
		bucket.indexInsert(key)
	}

	return obj, nil
}

// sealMultipartBody encrypts the assembled body under SSE when the upload asked
// for it. Runs before any lock so a failure cannot consume the upload.
func sealMultipartBody(assembled multipartAssemblyResult, sse sseInfo) ([]byte, []byte, []byte, error) {
	if sse.Algorithm == "" && sse.SSECAlgorithm == "" {
		return assembled.compressedData, nil, nil, nil
	}

	body, dek, nonce, err := encryptWithSSE(assembled.compressedData, sse, sse.SSECKeyB64)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("commitMultipartObject: SSE encryption failed: %w", err)
	}

	return body, dek, nonce, nil
}

// claimUploadAndLockBucket checks the write preconditions and only then claims
// the upload, so a 412 leaves it intact. Lock order is b.mu then bucket.mu (as
// in DeleteBucket). On success it returns with bucket.mu held and b.mu released.
func (b *InMemoryBackend) claimUploadAndLockBucket(
	bucketName, uploadID, key string,
	ifMatch, ifNoneMatch *string,
) (*StoredBucket, *StoredObject, error) {
	b.mu.Lock(opCompleteMultipartUpload)
	defer b.mu.Unlock()

	bucket, err := b.getBucket(bucketName)
	if err != nil {
		return nil, nil, err
	}

	upload := b.getUpload(bucketName, uploadID)
	if upload == nil {
		return nil, nil, ErrNoSuchUpload
	}

	bucket.mu.Lock(opCompleteMultipartUpload)

	obj, err := getOrCreateObjectChecked(bucket, key, ifMatch, ifNoneMatch)
	if err != nil {
		bucket.mu.Unlock()

		return nil, nil, err
	}

	b.claimUploadLocked(upload)

	return bucket, obj, nil
}

// commitMultipartObject stores the assembled multipart data as an object version,
// returning the new versionID. Acquires and releases bucket.mu internally.
// tagging is an optional URL-encoded tag string to associate with the new version.
// sse, when non-zero, drives envelope encryption of the assembled body so the
// completed object is sealed under the same algorithm/key the caller chose at
// CreateMultipartUpload time.
func (b *InMemoryBackend) commitMultipartObject(
	bucketName, uploadID, key string,
	assembled multipartAssemblyResult,
	tagging string,
	sse sseInfo,
	storageClass string,
	acl string,
	expires time.Time,
	headers multipartObjectHeaders,
	ifMatch, ifNoneMatch *string,
) (string, error) {
	storedBody, dek, nonce, err := sealMultipartBody(assembled, sse)
	if err != nil {
		return "", err
	}

	var obj *StoredObject
	var newVersion *StoredObjectVersion
	var versionID string

	func() {
		var bucket *StoredBucket

		bucket, obj, err = b.claimUploadAndLockBucket(bucketName, uploadID, key, ifMatch, ifNoneMatch)
		if err != nil {
			return
		}
		defer bucket.mu.Unlock()

		versionID = NullVersion
		if bucket.Versioning == types.BucketVersioningStatusEnabled {
			versionID = newObjectVersionID()
		}

		newVersion = &StoredObjectVersion{
			VersionID:       versionID,
			Key:             key,
			Data:            storedBody,
			IsCompressed:    assembled.isCompressed,
			Size:            assembled.size,
			ETag:            assembled.etag,
			Parts:           assembled.parts,
			LastModified:    time.Now(),
			IsLatest:        true,
			SSEAlgorithm:    sse.Algorithm,
			SSEKMSKeyID:     sse.KMSKeyID,
			SSECAlgorithm:   sse.SSECAlgorithm,
			SSECKeyMD5:      sse.SSECKeyMD5,
			EncryptionDEK:   dek,
			EncryptionNonce: nonce,
			StorageClass:    storageClass,
			UploadID:        uploadID,
			ACL:             acl,
			Expires:         expires,
		}
		headers.applyTo(newVersion)
		if headers.ObjectLockMode == "" {
			newVersion.RetentionMode, newVersion.RetainUntil = bucketDefaultRetention(bucket, time.Now())
		}
		assembled.applyChecksumTo(newVersion)

		// Acquire obj.mu while bucket.mu is still held (the defer above releases
		// bucket.mu as soon as this closure returns, i.e. right after obj.mu is
		// acquired) to prevent TOCTOU and to serialize version-map mutations
		// with concurrent readers (obj.mu.RLock). obj.mu itself is released by
		// the follow-up closure below once the version-map mutation is done.
		obj.mu.Lock(opCompleteMultipartUpload)
	}()

	if err != nil {
		return "", err
	}

	func() {
		defer obj.mu.Unlock()

		for _, v := range obj.Versions {
			v.IsLatest = false
		}
		obj.Versions[versionID] = newVersion
		obj.LatestVersionID = versionID
	}()

	// Store tags outside bucket.mu to respect lock ordering.
	if tagging != "" {
		b.storeObjectTags(&tagging, bucketName, key, versionID)
	}

	return versionID, nil
}

func (b *InMemoryBackend) AbortMultipartUpload(
	_ context.Context,
	input *s3.AbortMultipartUploadInput,
) (*s3.AbortMultipartUploadOutput, error) {
	uploadID := *input.UploadId
	bucketName := aws.ToString(input.Bucket)

	var err error
	func() {
		b.mu.Lock("AbortMultipartUpload")
		defer b.mu.Unlock()

		upload := b.getUpload(bucketName, uploadID)
		if upload == nil {
			err = ErrNoSuchUpload

			return
		}

		// Mark closed while holding b.mu so concurrent UploadPart calls that already
		// hold a pointer to this upload will observe the invalidation flag.
		func() {
			upload.mu.Lock("AbortMultipartUpload")
			defer upload.mu.Unlock()

			upload.closed = true
		}()

		b.deleteUploadLocked(uploadID)
	}()

	if err != nil {
		return nil, err
	}

	return &s3.AbortMultipartUploadOutput{}, nil
}

// ListMultipartUploads returns in-progress multipart uploads for a bucket.
func (b *InMemoryBackend) ListMultipartUploads(
	_ context.Context,
	input *s3.ListMultipartUploadsInput,
) (*s3.ListMultipartUploadsOutput, error) {
	bucketName := aws.ToString(input.Bucket)

	b.mu.RLock("ListMultipartUploads")
	defer b.mu.RUnlock()

	if _, err := b.getBucket(bucketName); err != nil {
		return nil, err
	}

	const defaultMaxUploads = int32(1000)
	maxUploads := defaultMaxUploads
	if input.MaxUploads != nil && *input.MaxUploads > 0 && *input.MaxUploads < defaultMaxUploads {
		maxUploads = *input.MaxUploads
	}

	prefix := aws.ToString(input.Prefix)
	delimiter := aws.ToString(input.Delimiter)

	uploads := b.collectAndSortUploads(bucketName, prefix)
	uploads = seekMultipartMarker(
		uploads,
		aws.ToString(input.KeyMarker),
		aws.ToString(input.UploadIdMarker),
		delimiter,
	)

	entries := groupUploadsByDelimiter(uploads, prefix, delimiter)

	uploads, commonPrefixes, isTruncated, nextKeyMarker, nextUploadIDMarker := truncateUploads(entries, maxUploads)

	return &s3.ListMultipartUploadsOutput{
		Bucket:             aws.String(bucketName),
		Uploads:            uploads,
		CommonPrefixes:     commonPrefixes,
		MaxUploads:         aws.Int32(maxUploads),
		IsTruncated:        aws.Bool(isTruncated),
		NextKeyMarker:      aws.String(nextKeyMarker),
		NextUploadIdMarker: aws.String(nextUploadIDMarker),
	}, nil
}

// collectAndSortUploads snapshots and sorts the in-progress uploads for a bucket.
func (b *InMemoryBackend) collectAndSortUploads(bucketName, prefix string) []types.MultipartUpload {
	var uploads []types.MultipartUpload

	for _, u := range b.uploadsByBucket.Get(bucketName) {
		if prefix != "" && !strings.HasPrefix(u.Key, prefix) {
			continue
		}

		sc := u.StorageClass
		if sc == "" {
			sc = storageStandard
		}

		uploads = append(uploads, types.MultipartUpload{
			Key:          aws.String(u.Key),
			UploadId:     aws.String(u.UploadID),
			Initiated:    aws.Time(u.Initiated),
			StorageClass: types.StorageClass(sc),
			Owner: &types.Owner{
				ID:          aws.String(gopherstackName),
				DisplayName: aws.String(gopherstackName),
			},
			Initiator: &types.Initiator{
				ID:          aws.String(gopherstackName),
				DisplayName: aws.String(gopherstackName),
			},
		})
	}

	sort.Slice(uploads, func(i, j int) bool {
		ki, kj := aws.ToString(uploads[i].Key), aws.ToString(uploads[j].Key)
		if ki != kj {
			return ki < kj
		}

		return aws.ToString(uploads[i].UploadId) < aws.ToString(uploads[j].UploadId)
	})

	return uploads
}

// seekMultipartMarker skips all upload entries that come at or before the
// (keyMarker, uploadIDMarker) pagination cursor. When keyMarker is itself a
// CommonPrefix boundary (ends with delimiter -- every CommonPrefix
// groupUploadsByDelimiter emits does, by construction), every upload whose
// key falls under that prefix must also be skipped: it was already
// summarized and returned as that one CommonPrefix entry. A plain
// `k > keyMarker` alone would resume inside that same prefix's key range
// and re-emit the CommonPrefix on the next page.
func seekMultipartMarker(
	uploads []types.MultipartUpload,
	keyMarker, uploadIDMarker, delimiter string,
) []types.MultipartUpload {
	if keyMarker == "" {
		return uploads
	}

	skipWholePrefix := delimiter != "" && strings.HasSuffix(keyMarker, delimiter)

	for i, u := range uploads {
		k := aws.ToString(u.Key)

		if skipWholePrefix {
			if k > keyMarker && !strings.HasPrefix(k, keyMarker) {
				return uploads[i:]
			}

			continue
		}

		if k > keyMarker {
			return uploads[i:]
		}

		if k == keyMarker && uploadIDMarker != "" && aws.ToString(u.UploadId) == uploadIDMarker {
			return uploads[i+1:]
		}
	}

	return nil
}

// uploadListEntry is one lexicographically-ordered slot in a delimited
// ListMultipartUploads listing: either one upload or one common-prefix
// group, never both. A single ordered sequence (rather than two
// separately-truncated lists) is what lets truncateUploads cut the page and
// compute the next-page markers in true key order -- see listObjectEntry
// (services/s3/listing.go) for the general shape of the bug this avoids.
type uploadListEntry struct {
	upload *types.MultipartUpload
	prefix string
}

// groupUploadsByDelimiter groups uploads that share a common prefix (when
// delimiter is set) into ordered uploadListEntry values, preserving the
// input's sorted order.
func groupUploadsByDelimiter(uploads []types.MultipartUpload, prefix, delimiter string) []uploadListEntry {
	entries := make([]uploadListEntry, 0, len(uploads))

	if delimiter == "" {
		for i := range uploads {
			entries = append(entries, uploadListEntry{upload: &uploads[i]})
		}

		return entries
	}

	var lastCP string
	haveCP := false

	for i := range uploads {
		u := &uploads[i]
		key := aws.ToString(u.Key)
		keyAfterPrefix := strings.TrimPrefix(key, prefix)

		if idx := strings.Index(keyAfterPrefix, delimiter); idx >= 0 {
			cp := prefix + keyAfterPrefix[:idx+len(delimiter)]
			if !haveCP || cp != lastCP {
				lastCP = cp
				haveCP = true
				entries = append(entries, uploadListEntry{prefix: cp})
			}

			continue
		}

		entries = append(entries, uploadListEntry{upload: u})
	}

	return entries
}

// truncateUploads cuts entries (already in true lexicographic key order) at
// maxUploads, splitting the retained prefix back into the Uploads/
// CommonPrefixes wire lists and deriving NextKeyMarker/NextUploadIdMarker
// from the last entry actually included, whichever kind it is.
//
// The predecessor of this function truncated only the flat-upload list and
// derived NextKeyMarker/NextUploadIdMarker from `uploads[maxUploads]` -- the
// first upload NOT returned, i.e. a token naming the first item of the next
// page -- while seekMultipartMarker's decoder resumes after the item that
// matches the marker. Naming the next page's first item and then skipping
// past whatever matches it drops that exact upload on every truncation
// boundary (Class D) -- no delimiter, deletion, or tampering needed, a
// plain walk over more uploads than one page holds triggers it every time.
// It also never truncated or counted CommonPrefixes toward maxUploads,
// which is the delimiter-listing sibling of the same "cut two lists
// independently" bug fixed in services/s3/listing.go.
func truncateUploads(entries []uploadListEntry, maxUploads int32) (
	[]types.MultipartUpload, []types.CommonPrefix, bool, string, string,
) {
	isTruncated := int64(len(entries)) > int64(maxUploads)
	page := entries

	var nextKeyMarker, nextUploadIDMarker string

	if isTruncated {
		page = entries[:maxUploads]

		last := page[len(page)-1]
		if last.upload != nil {
			nextKeyMarker = aws.ToString(last.upload.Key)
			nextUploadIDMarker = aws.ToString(last.upload.UploadId)
		} else {
			nextKeyMarker = last.prefix
		}
	}

	uploads := make([]types.MultipartUpload, 0, len(page))
	var commonPrefixes []types.CommonPrefix

	for _, e := range page {
		if e.upload != nil {
			uploads = append(uploads, *e.upload)
		} else {
			commonPrefixes = append(commonPrefixes, types.CommonPrefix{Prefix: aws.String(e.prefix)})
		}
	}

	return uploads, commonPrefixes, isTruncated, nextKeyMarker, nextUploadIDMarker
}

// abortIncompleteInfoForUpload reads bucket's lifecycle config and computes
// the AbortIncompleteMultipartUpload date/rule for key + initiated, if any
// enabled rule's prefix applies. bucket may be nil (bucket deleted concurrently
// with an in-flight upload lookup), in which case no rule applies.
func abortIncompleteInfoForUpload(
	bucket *StoredBucket, key string, initiated time.Time,
) (time.Time, string, bool) {
	if bucket == nil {
		return time.Time{}, "", false
	}

	var lcXML string
	func() {
		bucket.mu.RLock("abortIncompleteInfoForUpload")
		defer bucket.mu.RUnlock()

		lcXML = bucket.LifecycleConfig
	}()

	return computeAbortIncompleteMultipartUpload(lcXML, key, initiated)
}

// ListParts returns the parts that have been uploaded for a specific multipart upload.
const listPartsDefaultMax = int32(1000)

func (b *InMemoryBackend) ListParts(
	_ context.Context,
	input *s3.ListPartsInput,
) (*s3.ListPartsOutput, error) {
	uploadID := aws.ToString(input.UploadId)
	bucketName := aws.ToString(input.Bucket)

	var upload *StoredMultipartUpload
	var bucket *StoredBucket
	func() {
		b.mu.RLock("ListParts")
		defer b.mu.RUnlock()

		upload = b.getUpload(bucketName, uploadID)
		bucket, _ = b.getBucket(bucketName)
	}()

	if upload == nil {
		return nil, ErrNoSuchUpload
	}

	abortDate, abortRuleID, hasAbortRule := abortIncompleteInfoForUpload(
		bucket, aws.ToString(input.Key), upload.Initiated,
	)

	maxParts := listPartsDefaultMax
	if input.MaxParts != nil && *input.MaxParts > 0 && *input.MaxParts < listPartsDefaultMax {
		maxParts = *input.MaxParts
	}

	partNumberMarker := int32(0)
	if input.PartNumberMarker != nil && *input.PartNumberMarker != "" {
		if n, parseErr := strconv.ParseInt(*input.PartNumberMarker, 10, 32); parseErr == nil {
			partNumberMarker = int32(n)
		}
	}

	var parts []types.Part
	var totalPartNumbers int
	func() {
		upload.mu.RLock("ListParts")
		defer upload.mu.RUnlock()

		partNumbers := make([]int32, 0, len(upload.Parts))
		for pn := range upload.Parts {
			partNumbers = append(partNumbers, pn)
		}

		slices.Sort(partNumbers)

		// Apply part-number-marker: skip parts whose number is <= marker.
		startIdx := sort.Search(len(partNumbers), func(i int) bool {
			return partNumbers[i] > partNumberMarker
		})
		partNumbers = partNumbers[startIdx:]
		totalPartNumbers = len(partNumbers)

		for _, pn := range partNumbers {
			if int32(len(parts)) >= maxParts { //nolint:gosec // safe: len bounded by slice
				break
			}
			p := upload.Parts[pn]
			parts = append(parts, types.Part{
				PartNumber:        aws.Int32(pn),
				ETag:              aws.String(p.ETag),
				Size:              aws.Int64(p.Size),
				ChecksumCRC32:     p.ChecksumCRC32,
				ChecksumCRC32C:    p.ChecksumCRC32C,
				ChecksumCRC64NVME: p.ChecksumCRC64NVME,
				ChecksumMD5:       p.ChecksumMD5,
				ChecksumSHA512:    p.ChecksumSHA512,
				ChecksumSHA1:      p.ChecksumSHA1,
				ChecksumSHA256:    p.ChecksumSHA256,
			})
		}
	}()

	partsCount := int32(len(parts)) //nolint:gosec // G115: bounded by maxParts
	isTruncated := partsCount == maxParts && int(partsCount) < totalPartNumbers
	var nextPartNumberMarker *string
	if isTruncated && len(parts) > 0 {
		last := parts[len(parts)-1]
		nextPartNumberMarker = aws.String(strconv.Itoa(int(aws.ToInt32(last.PartNumber))))
	}

	out := &s3.ListPartsOutput{
		Bucket:               input.Bucket,
		Key:                  input.Key,
		UploadId:             input.UploadId,
		Parts:                parts,
		IsTruncated:          aws.Bool(isTruncated),
		MaxParts:             aws.Int32(maxParts),
		PartNumberMarker:     input.PartNumberMarker,
		NextPartNumberMarker: nextPartNumberMarker,
	}
	if hasAbortRule {
		out.AbortDate = aws.Time(abortDate)
		out.AbortRuleId = aws.String(abortRuleID)
	}

	return out, nil
}

// storePart saves a multipart upload part under the per-upload lock.
func (b *InMemoryBackend) storePart(
	bucketName, uploadID string,
	partNumber int32,
	part *StoredPart,
) error {
	b.mu.RLock("storePart")
	upload := b.getUpload(bucketName, uploadID)
	b.mu.RUnlock()

	if upload == nil {
		return ErrNoSuchUpload
	}

	upload.mu.Lock("storePart")
	defer upload.mu.Unlock()

	if upload.closed {
		return ErrNoSuchUpload
	}

	upload.Parts[partNumber] = part

	return nil
}

func inferChecksumAlgo(input *s3.UploadPartInput) string {
	algo := string(input.ChecksumAlgorithm)
	if algo != "" {
		return algo
	}

	switch {
	case input.ChecksumCRC32 != nil:
		return ChecksumCRC32
	case input.ChecksumCRC32C != nil:
		return ChecksumCRC32C
	case input.ChecksumCRC64NVME != nil:
		return ChecksumCRC64NVME
	case input.ChecksumMD5 != nil:
		return ChecksumMD5
	case input.ChecksumSHA512 != nil:
		return ChecksumSHA512
	case input.ChecksumSHA1 != nil:
		return ChecksumSHA1
	case input.ChecksumSHA256 != nil:
		return ChecksumSHA256
	default:
		return ""
	}
}

func newS3Hasher(algo string) hash.Hash {
	switch strings.ToUpper(algo) {
	case ChecksumCRC32:
		return crc32.NewIEEE()
	case ChecksumCRC32C:
		return NewCRC32C()
	case ChecksumCRC64NVME:
		return NewCRC64NVME()
	case ChecksumMD5:
		return md5.New() //nolint:gosec // S3 checksum algorithm, not a security use of MD5
	case ChecksumSHA512:
		return sha512.New()
	case ChecksumSHA1:
		//nolint:gosec // SHA1 supported
		return sha1.New()
	case ChecksumSHA256:
		return sha256.New()
	default:
		return nil
	}
}

const (
	invalidPartMissing       = "missing"
	invalidPartETagMismatch  = "etag_mismatch"
	invalidPartBadStoredETag = "undecodable_stored_etag"
	invalidPartOutOfRange    = "out_of_range"
)

// invalidPartError is an ErrInvalidPart that records why, for diagnostics only.
type invalidPartError struct {
	reason     string
	sentETag   string
	storedETag string
	present    []int32
	partNumber int
}

func (e *invalidPartError) Error() string { return ErrInvalidPart.Error() + ": " + e.reason }

func (e *invalidPartError) Unwrap() error { return ErrInvalidPart }

// newInvalidPart captures the stored part numbers; the caller holds upload.mu.
func newInvalidPart(upload *StoredMultipartUpload, reason string, partNumber int32, sent, stored string) error {
	present := slices.Sorted(maps.Keys(upload.Parts))

	return &invalidPartError{
		reason: reason, partNumber: int(partNumber), sentETag: sent, storedETag: stored, present: present,
	}
}

func logInvalidPart(ctx context.Context, upload *StoredMultipartUpload, err error) {
	var d *invalidPartError
	if !errors.As(err, &d) {
		return
	}

	logInvalidPartFields(ctx, upload.Bucket, upload.Key, upload.UploadID, d)
}

func logInvalidPartFields(ctx context.Context, bucket, key, uploadID string, d *invalidPartError) {
	logger.Load(ctx).WarnContext(ctx, "S3 CompleteMultipartUpload: InvalidPart",
		"bucket", bucket, "key", key, "upload_id", uploadID,
		"part_number", d.partNumber, "reason", d.reason,
		"sent_etag", d.sentETag, "stored_etag", d.storedETag, "stored_parts", d.present)
}
