package s3

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"hash"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/ptrconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// ErrRestoreDaysNegative is returned when RestoreObject is called with a
// negative Days value.
var ErrRestoreDaysNegative = errors.New("restore Days must be non-negative")

// ErrRenameTargetSameAsSource is returned when RenameObject is called with a
// target key equal to (or empty relative to) the source key.
var ErrRenameTargetSameAsSource = errors.New("target key must differ from source")

// newStoredObject creates a new StoredObject with its mu initialized.
func newStoredObject(key string) *StoredObject {
	return &StoredObject{
		Key:      key,
		Versions: make(map[string]*StoredObjectVersion),
		mu:       lockmetrics.New("s3.object"),
	}
}

// ObjectAttributes is the projection of object metadata returned by GetObjectAttributes.
type ObjectAttributes struct {
	LastModified time.Time
	Checksum     map[string]string
	Parts        *ObjectPartsAttributes
	ETag         string
	StorageClass string
	ObjectSize   int64
}

// defaultMaxPartsCount is the default MaxParts ceiling returned in GetObjectAttributes.
const defaultMaxPartsCount = 1000

// ObjectPartsAttributes contains multipart upload parts breakdown for GetObjectAttributes.
type ObjectPartsAttributes struct {
	Parts                []StoredObjectPart
	TotalPartsCount      int32
	PartNumberMarker     int32
	NextPartNumberMarker int32
	MaxParts             int32
	IsTruncated          bool
}

func extractObjectChecksums(ver *StoredObjectVersion) map[string]string {
	c := make(map[string]string)
	if ver.ChecksumSHA1 != nil {
		c["ChecksumSHA1"] = *ver.ChecksumSHA1
	}
	if ver.ChecksumSHA256 != nil {
		c["ChecksumSHA256"] = *ver.ChecksumSHA256
	}
	if ver.ChecksumCRC32 != nil {
		c["ChecksumCRC32"] = *ver.ChecksumCRC32
	}
	if ver.ChecksumCRC32C != nil {
		c["ChecksumCRC32C"] = *ver.ChecksumCRC32C
	}
	if ver.ChecksumCRC64NVME != nil {
		c["ChecksumCRC64NVME"] = *ver.ChecksumCRC64NVME
	}
	if ver.ChecksumMD5 != nil {
		c["ChecksumMD5"] = *ver.ChecksumMD5
	}
	if ver.ChecksumSHA512 != nil {
		c["ChecksumSHA512"] = *ver.ChecksumSHA512
	}
	if ver.ChecksumType != "" && len(c) > 0 {
		c["ChecksumType"] = string(ver.ChecksumType)
	}

	return c
}

func buildObjectPartsAttributes(
	parts []StoredObjectPart,
	maxParts, partNumberMarker int32,
) *ObjectPartsAttributes {
	if len(parts) == 0 {
		return nil
	}
	if maxParts <= 0 {
		maxParts = defaultMaxPartsCount
	}

	var filtered []StoredObjectPart
	for _, p := range parts {
		if p.PartNumber > partNumberMarker {
			filtered = append(filtered, p)
		}
	}

	totalParts := int32(len(parts)) // #nosec G115
	isTruncated := false
	var nextMarker int32
	if int32(len(filtered)) > maxParts { // #nosec G115
		isTruncated = true
		filtered = filtered[:maxParts]
		if len(filtered) > 0 {
			nextMarker = filtered[len(filtered)-1].PartNumber
		}
	}

	return &ObjectPartsAttributes{
		Parts:                filtered,
		TotalPartsCount:      totalParts,
		PartNumberMarker:     partNumberMarker,
		NextPartNumberMarker: nextMarker,
		MaxParts:             maxParts,
		IsTruncated:          isTruncated,
	}
}

// GetObjectAttributes returns selected attributes for the latest version of an object.
// versionID may be empty to select the latest version.
func (b *InMemoryBackend) GetObjectAttributes(
	_ context.Context,
	bucketName, key, versionID string,
	maxParts, partNumberMarker int32,
) (*ObjectAttributes, error) {
	b.mu.RLock("GetObjectAttributes")
	bucket, err := b.getBucket(bucketName)
	b.mu.RUnlock()

	if err != nil {
		return nil, err
	}

	bucket.mu.RLock("GetObjectAttributes")
	obj, exists := bucket.Objects[key]
	bucket.mu.RUnlock()

	if !exists {
		return nil, ErrNoSuchKey
	}

	obj.mu.RLock("GetObjectAttributes")
	defer obj.mu.RUnlock()

	vid := versionID
	if vid == "" {
		vid = obj.LatestVersionID
	}

	ver, ok := obj.Versions[vid]
	if !ok && versionID != "" {
		return nil, versionMissError(key, versionID)
	}

	if !ok || ver.Deleted {
		return nil, ErrNoSuchKey
	}

	return &ObjectAttributes{
		ETag:         ver.ETag,
		ObjectSize:   ver.Size,
		StorageClass: ver.StorageClass,
		LastModified: ver.LastModified,
		Checksum:     extractObjectChecksums(ver),
		Parts:        buildObjectPartsAttributes(ver.Parts, maxParts, partNumberMarker),
	}, nil
}

// RestoreObject marks the latest object version as restored for the given duration.
// AWS returns 202 Accepted and asynchronously restores; we mark the restore as
// completed immediately and set an expiry, since this is an in-memory mock.
func (b *InMemoryBackend) RestoreObject(_ context.Context, bucketName, key string, days int) error {
	if days < 0 {
		return ErrRestoreDaysNegative
	}
	if days == 0 {
		days = 1
	}

	b.mu.RLock("RestoreObject")
	bucket, err := b.getBucket(bucketName)
	b.mu.RUnlock()

	if err != nil {
		return err
	}

	bucket.mu.RLock("RestoreObject")
	obj, ok := bucket.Objects[key]
	bucket.mu.RUnlock()

	if !ok {
		return ErrNoSuchKey
	}

	obj.mu.Lock("RestoreObject")
	defer obj.mu.Unlock()

	ver, ok := obj.Versions[obj.LatestVersionID]
	if !ok || ver.Deleted {
		return ErrNoSuchKey
	}

	ver.OngoingRestore = false
	ver.RestoreExpiry = time.Now().Add(time.Duration(days) * 24 * time.Hour)

	return nil
}

// UpdateObjectEncryption updates the SSE algorithm (and optional KMS key id)
// of the latest version of the named object.
func (b *InMemoryBackend) UpdateObjectEncryption(
	_ context.Context,
	bucketName, key, algorithm, kmsKeyID string,
) error {
	b.mu.RLock("UpdateObjectEncryption")
	bucket, err := b.getBucket(bucketName)
	b.mu.RUnlock()

	if err != nil {
		return err
	}

	bucket.mu.RLock("UpdateObjectEncryption")
	obj, ok := bucket.Objects[key]
	bucket.mu.RUnlock()

	if !ok {
		return ErrNoSuchKey
	}

	obj.mu.Lock("UpdateObjectEncryption")
	defer obj.mu.Unlock()

	ver, ok := obj.Versions[obj.LatestVersionID]
	if !ok || ver.Deleted {
		return ErrNoSuchKey
	}

	ver.SSEAlgorithm = algorithm
	ver.SSEKMSKeyID = kmsKeyID

	return nil
}

// RenameObject performs an atomic copy+delete of the source key into a new key.
// The target key is taken from `targetKey` (relative to the same bucket).
func (b *InMemoryBackend) RenameObject(
	_ context.Context,
	bucketName, sourceKey, targetKey string,
) error {
	if targetKey == "" || targetKey == sourceKey {
		return ErrRenameTargetSameAsSource
	}
	if rest, ok := strings.CutPrefix(targetKey, "/"); ok {
		targetKey = rest
	}

	b.mu.RLock("RenameObject")
	bucket, err := b.getBucket(bucketName)
	b.mu.RUnlock()

	if err != nil {
		return err
	}

	bucket.mu.Lock("RenameObject")
	defer bucket.mu.Unlock()

	srcObj, ok := bucket.Objects[sourceKey]
	if !ok {
		return ErrNoSuchKey
	}

	srcObj.mu.Lock("RenameObject")
	defer srcObj.mu.Unlock()

	srcVer, ok := srcObj.Versions[srcObj.LatestVersionID]
	if !ok || srcVer.Deleted {
		return ErrNoSuchKey
	}

	// Clone the latest version under the new key.
	newVersion := *srcVer
	newVersion.Key = targetKey
	newVersion.IsLatest = true

	dstObj := newStoredObject(targetKey)
	dstObj.LatestVersionID = newVersion.VersionID
	dstObj.Versions[newVersion.VersionID] = &newVersion
	if existing, exists := bucket.Objects[targetKey]; exists {
		// If a destination object already exists, replace its latest version.
		// existing is a different *StoredObject than srcObj (targetKey !=
		// sourceKey, checked above), so it needs its own lock: a concurrent
		// GetObject/HeadObject on targetKey only takes bucket.mu briefly to
		// fetch the obj pointer, then reads existing.Versions/LatestVersionID
		// under existing.mu.RLock alone -- writing those fields here without
		// existing.mu.Lock() raced with that read (confirmed with -race: a
		// concurrent GetObject on the rename target hit an unsynchronized
		// map write in mapassign_faststr from this line).
		existing.mu.Lock("RenameObject.existing")
		existing.LatestVersionID = newVersion.VersionID
		existing.Versions[newVersion.VersionID] = &newVersion
		existing.mu.Unlock()
	} else {
		bucket.Objects[targetKey] = dstObj
		bucket.indexInsert(targetKey)
	}

	delete(bucket.Objects, sourceKey)
	bucket.indexRemove(sourceKey)

	return nil
}

func (b *InMemoryBackend) PutObject(
	ctx context.Context,
	input *s3.PutObjectInput,
) (*s3.PutObjectOutput, error) {
	bucketName := *input.Bucket
	key := *input.Key

	bucket, err := b.checkPutObjectAuthAndLock(bucketName, key)
	if err != nil {
		return nil, err
	}

	bucket.mu.RLock("PutObject")
	lockMode, lockUntil, lockHold, lockErr := objectLockRetention(
		bucket, input.ObjectLockMode, input.ObjectLockRetainUntilDate, input.ObjectLockLegalHoldStatus, time.Now(),
	)
	bucket.mu.RUnlock()

	input = bucket.putInputWithDefaultClass(input)

	if lockErr != nil {
		return nil, lockErr
	}

	// 2. Prepare data and metadata outside the lock.
	originalSize, storedData, isCompressed, etag, computedChecksumB64, err := b.prepareObjectData(
		ctx,
		input,
	)
	if err != nil {
		return nil, err
	}

	checksums := objectChecksums{
		crc32:     input.ChecksumCRC32,
		crc32c:    input.ChecksumCRC32C,
		sha1:      input.ChecksumSHA1,
		sha256:    input.ChecksumSHA256,
		crc64nvme: input.ChecksumCRC64NVME,
		md5:       input.ChecksumMD5,
		sha512:    input.ChecksumSHA512,
	}

	// When the client specifies a checksum algorithm but omits the checksum value
	// (requesting server-side computation), populate the computed value.
	checksums.populateComputed(
		computedChecksumB64,
		strings.ToUpper(string(input.ChecksumAlgorithm)),
	)

	// Extract SSE info from context (set by putObject handler) and apply default bucket encryption.
	sseFromCtx, _ := ctx.Value(sseKey).(sseInfo)
	sseFromCtx = resolveBucketSSE(bucket, sseFromCtx)

	// Real envelope encryption: when SSE is configured, encrypt the stored
	// (post-compression) bytes with AES-256-GCM and stash the DEK + nonce on
	// the version so GET can decrypt. ETag stays as MD5(plaintext) so
	// existing checksum-based tests + SDK clients keep matching.
	encryptedData, dek, nonce, encErr := encryptWithSSE(
		storedData,
		sseFromCtx,
		sseFromCtx.SSECKeyB64,
	)
	if encErr != nil {
		return nil, encErr
	}

	finalQuotedETag := "\"" + etag + "\""
	newVersion := buildStoredObjectVersion(key, finalQuotedETag, encryptedData, isCompressed,
		originalSize, input, checksums, sseFromCtx, dek, nonce)

	newVersion.RetentionMode, newVersion.RetainUntil, newVersion.LegalHold = lockMode, lockUntil, lockHold

	newVersionID, saveErr := b.saveObjectVersion(bucket, key, newVersion, input.IfMatch, input.IfNoneMatch)
	if saveErr != nil {
		return nil, saveErr
	}

	b.evictStaleNullTags(bucketName, key, newVersionID, input.Tagging)
	b.storeObjectTags(input.Tagging, bucketName, key, newVersionID)

	if logger.Enabled(ctx, slog.LevelDebug) {
		logger.Load(ctx).DebugContext(ctx, "S3 Backend PutObject",
			"bucket", bucketName, "key", key,
			"contentType", aws.ToString(input.ContentType),
			"versionId", newVersionID)
	}

	// Async replication to configured destination buckets, parented to the
	// service context (cancellable on shutdown) rather than the request context.
	if bucket.ReplicationConfig != "" {
		repCtx := b.replicationContext(ctx)
		b.replicationWg.Go(func() {
			b.triggerReplication(repCtx, bucketName, key, finalQuotedETag)
		})
	}

	return &s3.PutObjectOutput{
		ETag:              aws.String(finalQuotedETag),
		VersionId:         aws.String(newVersionID),
		Size:              aws.Int64(originalSize),
		ChecksumCRC32:     checksums.crc32,
		ChecksumCRC32C:    checksums.crc32c,
		ChecksumSHA1:      checksums.sha1,
		ChecksumSHA256:    checksums.sha256,
		ChecksumCRC64NVME: checksums.crc64nvme,
		ChecksumMD5:       checksums.md5,
		ChecksumSHA512:    checksums.sha512,
		ChecksumType:      newVersion.ChecksumType,
	}, nil
}

func buildStoredObjectVersion(
	key, etag string,
	data []byte,
	isCompressed bool,
	size int64,
	input *s3.PutObjectInput,
	checksums objectChecksums,
	sse sseInfo,
	dek, nonce []byte,
) *StoredObjectVersion {
	sc := string(input.StorageClass)
	if sc == "" {
		sc = storageStandard
	}

	ver := &StoredObjectVersion{
		VersionID:               NullVersion,
		Key:                     key,
		Data:                    data,
		IsCompressed:            isCompressed,
		Size:                    size,
		ETag:                    etag,
		LastModified:            time.Now().UTC(),
		ContentType:             aws.ToString(input.ContentType),
		ContentEncoding:         aws.ToString(input.ContentEncoding),
		ContentDisposition:      aws.ToString(input.ContentDisposition),
		CacheControl:            aws.ToString(input.CacheControl),
		ContentLanguage:         aws.ToString(input.ContentLanguage),
		WebsiteRedirectLocation: aws.ToString(input.WebsiteRedirectLocation),
		Expires:                 aws.ToTime(input.Expires),
		StorageClass:            sc,
		Metadata:                maps.Clone(input.Metadata),
		ChecksumCRC32:           checksums.crc32,
		ChecksumCRC32C:          checksums.crc32c,
		ChecksumSHA1:            checksums.sha1,
		ChecksumSHA256:          checksums.sha256,
		ChecksumCRC64NVME:       checksums.crc64nvme,
		ChecksumMD5:             checksums.md5,
		ChecksumSHA512:          checksums.sha512,
		ChecksumAlgorithm:       input.ChecksumAlgorithm,
		SSEAlgorithm:            sse.Algorithm,
		SSEKMSKeyID:             sse.KMSKeyID,
		SSECAlgorithm:           sse.SSECAlgorithm,
		SSECKeyMD5:              sse.SSECKeyMD5,
		EncryptionDEK:           dek,
		EncryptionNonce:         nonce,
		IsLatest:                true,
		ACL:                     string(input.ACL),
	}
	if checksums.any() {
		ver.ChecksumType = types.ChecksumTypeFullObject
	}

	return ver
}

func (b *InMemoryBackend) prepareObjectData(
	ctx context.Context,
	input *s3.PutObjectInput,
) (int64, []byte, bool, string, string, error) {
	n, data, etag, s3Hasher, err := b.computeObjectHashes(ctx, input.Body, input.ChecksumAlgorithm, input.ContentLength)
	if err != nil {
		return 0, nil, false, "", "", err
	}

	if logger.Enabled(ctx, slog.LevelDebug) {
		logger.Load(ctx).DebugContext(ctx, "prepareObjectData trace",
			"n", n, "dataLen", len(data), "etag", etag)
	}

	// 2. Validate Content-MD5 from context if present.
	if vErr := b.validateContentMD5(ctx, data, etag); vErr != nil {
		return 0, nil, false, "", "", vErr
	}

	// 3. Validate S3 checksum if provided; compute it if the algorithm is set.
	computedChecksumB64, fErr := b.finalizeChecksum(s3Hasher, input)
	if fErr != nil {
		return 0, nil, false, "", "", fErr
	}

	// 4. Decide whether to compress based on size.
	if b.compressor != nil && (b.compressionMinBytes == 0 || n >= int64(b.compressionMinBytes)) {
		cData, compressed, cErr := b.compressBody([][]byte{data})
		if cErr != nil {
			return 0, nil, false, "", "", cErr
		}

		return n, cData, compressed, etag, computedChecksumB64, nil
	}

	return n, data, false, etag, computedChecksumB64, nil
}

func (b *InMemoryBackend) finalizeChecksum(
	s3Hasher hash.Hash,
	input *s3.PutObjectInput,
) (string, error) {
	if s3Hasher == nil {
		return "", nil
	}

	computedChecksumB64 := checksumBytesToB64(s3Hasher)
	algo := strings.ToUpper(string(input.ChecksumAlgorithm))

	var supplied *string

	switch algo {
	case ChecksumCRC32:
		supplied = input.ChecksumCRC32
	case ChecksumCRC32C:
		supplied = input.ChecksumCRC32C
	case ChecksumSHA1:
		supplied = input.ChecksumSHA1
	case ChecksumSHA256:
		supplied = input.ChecksumSHA256
	case ChecksumCRC64NVME:
		supplied = input.ChecksumCRC64NVME
	case ChecksumMD5:
		supplied = input.ChecksumMD5
	case ChecksumSHA512:
		supplied = input.ChecksumSHA512
	}

	if supplied != nil && *supplied != "" && computedChecksumB64 != *supplied {
		return "", ErrBadChecksum
	}

	return computedChecksumB64, nil
}

func (b *InMemoryBackend) storeObjectTags(tagging *string, bucket, key, versionID string) {
	if tagging == nil {
		return
	}

	pTags, pErr := url.ParseQuery(*tagging)
	if pErr != nil {
		return
	}

	var tagList []types.Tag
	for k, v := range pTags {
		tagList = append(tagList, types.Tag{
			Key:   aws.String(k),
			Value: aws.String(v[0]),
		})
	}

	if len(tagList) == 0 {
		return
	}

	b.mu.Lock("PutObject.tags")
	defer b.mu.Unlock()

	if b.tags == nil {
		b.tags = make(map[string][]types.Tag)
	}

	tagKey := bucket + "/" + key + "/" + versionID
	b.tags[tagKey] = tagList
}

func (b *InMemoryBackend) GetObject(
	ctx context.Context,
	input *s3.GetObjectInput,
) (*s3.GetObjectOutput, error) {
	bucketName := *input.Bucket
	key := *input.Key
	versionID := input.VersionId

	b.mu.RLock("GetObject")
	bucket, err := b.getBucket(bucketName)
	b.mu.RUnlock()

	if err != nil {
		return nil, err
	}

	bucket.mu.RLock("GetObject")
	obj, exists := bucket.Objects[key]
	if !exists {
		bucket.mu.RUnlock()

		return nil, ErrNoSuchKey
	}
	bucket.mu.RUnlock()

	// Use per-object lock for version operations instead of holding bucket lock
	var (
		verSnap          StoredObjectVersion
		dataToDecompress []byte
		isCompressed     bool
		size             int64
		metadata         map[string]string
		versionIDStr     string
	)

	func() {
		obj.mu.RLock("GetObject")
		defer obj.mu.RUnlock()

		var liveVer *StoredObjectVersion

		liveVer, err = resolveObjectVersion(obj, versionID)
		if err != nil {
			return
		}

		// The lifecycle janitor's applyStorageClassTransitions mutates
		// StorageClass on this same *StoredObjectVersion under obj.mu.Lock,
		// so the caller below -- reading past this closure's RUnlock -- must
		// work from an independent snapshot, not the live pointer (see
		// TestGetObject_RacesWithStorageClassTransition).
		verSnap = *liveVer

		dataToDecompress = liveVer.Data
		isCompressed = liveVer.IsCompressed
		size = liveVer.Size
		metadata = maps.Clone(liveVer.Metadata)
		versionIDStr = liveVer.VersionID
	}()

	if err != nil {
		return nil, err
	}

	decrypted, skipDecompress, decErr := decryptVersionForGet(ctx, &verSnap, dataToDecompress)
	if decErr != nil {
		return nil, decErr
	}

	if skipDecompress {
		out := buildGetObjectOutput(decrypted, size, &verSnap, metadata, versionIDStr)
		out.TagCount = b.objectTagCount(bucketName, key, versionIDStr)

		return out, nil
	}
	dataToDecompress = decrypted

	data, window, err := b.decompressObjectRange(ctx, dataToDecompress, isCompressed, size)
	if err != nil {
		return nil, err
	}

	out := buildGetObjectOutput(data, size, &verSnap, metadata, versionIDStr)
	if mb, ok := out.Body.(*memBody); ok {
		mb.rng = window
	}

	out.TagCount = b.objectTagCount(bucketName, key, versionIDStr)

	return out, nil
}

// objectTagCount returns the tag count for x-amz-tagging-count, or nil when
// the object has no tags (real S3 omits the header rather than sending "0" --
// confirmed via GetObjectOutput.TagCount's "if any" doc, aws-sdk-go-v2
// s3@v1.106.5 api_op_GetObject.go:685).
func (b *InMemoryBackend) objectTagCount(bucket, key, versionID string) *int32 {
	b.mu.RLock("objectTagCount")
	defer b.mu.RUnlock()

	var buf [128]byte

	n := len(b.tags[string(appendTagKey(buf[:0], bucket, key, versionID))])
	if n == 0 {
		return nil
	}

	return aws.Int32(int32(n)) //nolint:gosec // G115: n is bounded by S3's 10-tag-per-object limit
}

// resolveObjectVersion selects the requested (or latest) live version of an
// object, translating delete markers and missing versions into the proper
// S3 errors. The caller must hold obj's read lock.
func resolveObjectVersion(
	obj *StoredObject,
	versionID *string,
) (*StoredObjectVersion, error) {
	var ver *StoredObjectVersion
	if versionID != nil && *versionID != "" {
		v, ok := obj.Versions[*versionID]
		if !ok {
			return nil, versionMissError(obj.Key, *versionID)
		}
		ver = v
	} else {
		ver = findLatestVersion(obj.Versions)
	}

	if ver == nil {
		return nil, ErrNoSuchKey
	}

	if ver.Deleted {
		// GET of a delete marker: AWS returns 405 for a versioned request (with
		// x-amz-delete-marker + Allow: DELETE) and 404 for the latest version
		// (with x-amz-delete-marker). The handler sets the headers.
		if versionID != nil && *versionID != "" {
			return nil, ErrDeleteMarker
		}

		return nil, ErrLatestDeleteMarker
	}

	return ver, nil
}

// decryptVersionForGet reverses SSE envelope encryption for a GET. It returns
// the (possibly decrypted) data and a skipDecompress flag indicating the blob
// must be returned as-is (SSE-C version with no key supplied — the handler will
// reject the request before the body is read).
func decryptVersionForGet(
	ctx context.Context,
	ver *StoredObjectVersion,
	data []byte,
) ([]byte, bool, error) {
	sseAlg := ver.SSEAlgorithm
	sseCAlg := ver.SSECAlgorithm
	if sseAlg == "" && sseCAlg == "" {
		return data, false, nil
	}

	// For SSE-C the customer must re-supply the key on GET via the request —
	// read it from context (set by getObject handler) before decrypting. If no
	// key is supplied for an SSE-C version, skip decrypt and let the handler's
	// validateSSECOnRead surface the proper 400 ErrSSECRequired.
	sseFromCtx, _ := ctx.Value(sseKey).(sseInfo)
	if sseCAlg != "" && sseFromCtx.SSECKeyB64 == "" {
		return data, true, nil
	}

	decrypted, decErr := decryptWithSSE(
		data,
		sseAlg,
		sseCAlg,
		ver.EncryptionDEK,
		ver.EncryptionNonce,
		sseFromCtx.SSECKeyB64,
	)
	if decErr != nil {
		return nil, false, decErr
	}

	return decrypted, false, nil
}

// decompressObjectData decompresses storedData when isCompressed is true.
func (b *InMemoryBackend) decompressObjectData(
	storedData []byte,
	isCompressed bool,
) ([]byte, error) {
	if !isCompressed {
		return storedData, nil
	}

	if b.compressor == nil {
		return nil, ErrNoCompressor
	}

	data, err := b.compressor.Decompress(storedData)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// bodyRange marks a memBody holding only decoded bytes [start,end] of an
// object of total bytes.
type bodyRange struct {
	start, end, total int64
}

// withRangeHint asks GetObject to decode only the given Range header window.
func withRangeHint(ctx context.Context, rangeHeader string) context.Context {
	return context.WithValue(ctx, rngKey, rangeHeader)
}

// rangeDecompressor decodes a byte window of a stored blob without decoding the rest.
type rangeDecompressor interface {
	DecompressRange(data []byte, size, start, end int64) ([]byte, bool, error)
}

// decompressObjectRange decompresses storedData, decoding only the window the
// context's range hint names when the blob is indexed.
func (b *InMemoryBackend) decompressObjectRange(
	ctx context.Context,
	storedData []byte,
	isCompressed bool,
	size int64,
) ([]byte, *bodyRange, error) {
	if out, win, err := b.decodeHintedWindow(ctx, storedData, isCompressed, size); win != nil || err != nil {
		return out, win, err
	}

	data, err := b.decompressObjectData(storedData, isCompressed)

	return data, nil, err
}

// decodeHintedWindow returns a nil window when no usable hint or index exists.
func (b *InMemoryBackend) decodeHintedWindow(
	ctx context.Context,
	storedData []byte,
	isCompressed bool,
	size int64,
) ([]byte, *bodyRange, error) {
	hint, _ := ctx.Value(rngKey).(string)
	rd, ok := b.compressor.(rangeDecompressor)

	if hint == "" || !isCompressed || !ok {
		return nil, nil, nil
	}

	start, end, res := parseRange(hint, size)
	if res != rangeOK {
		return nil, nil, nil
	}

	out, indexed, err := rd.DecompressRange(storedData, size, start, end)
	if err != nil || !indexed {
		return nil, nil, err
	}

	return out, &bodyRange{start: start, end: end, total: size}, nil
}

// memBody is an in-memory object body that exposes its backing slice so
// ranged reads can slice it instead of copying through io.ReadAll.
type memBody struct {
	*bytes.Reader
	rng  *bodyRange
	data []byte
}

func (*memBody) Close() error { return nil }

// buildGetObjectOutput assembles a GetObjectOutput from decompressed data and version fields.
func buildGetObjectOutput(
	data []byte,
	size int64,
	ver *StoredObjectVersion,
	metadata map[string]string,
	versionIDStr string,
) *s3.GetObjectOutput {
	sc := ver.StorageClass
	if sc == "" {
		sc = storageStandard
	}

	return &s3.GetObjectOutput{
		Body:                      &memBody{Reader: bytes.NewReader(data), data: data},
		ContentLength:             aws.Int64(size),
		ContentType:               aws.String(ver.ContentType),
		ContentEncoding:           ptrconv.NilIfEmpty(ver.ContentEncoding),
		ContentDisposition:        ptrconv.NilIfEmpty(ver.ContentDisposition),
		CacheControl:              ptrconv.NilIfEmpty(ver.CacheControl),
		ContentLanguage:           ptrconv.NilIfEmpty(ver.ContentLanguage),
		WebsiteRedirectLocation:   ptrconv.NilIfEmpty(ver.WebsiteRedirectLocation),
		ETag:                      aws.String(ver.ETag),
		LastModified:              aws.Time(ver.LastModified),
		Metadata:                  metadata,
		VersionId:                 aws.String(versionIDStr),
		StorageClass:              types.StorageClass(sc),
		ChecksumCRC32:             ver.ChecksumCRC32,
		ChecksumCRC32C:            ver.ChecksumCRC32C,
		ChecksumSHA1:              ver.ChecksumSHA1,
		ChecksumSHA256:            ver.ChecksumSHA256,
		ChecksumCRC64NVME:         ver.ChecksumCRC64NVME,
		ChecksumMD5:               ver.ChecksumMD5,
		ChecksumSHA512:            ver.ChecksumSHA512,
		ChecksumType:              ver.ChecksumType,
		ServerSideEncryption:      types.ServerSideEncryption(ver.SSEAlgorithm),
		SSEKMSKeyId:               ptrconv.NilIfEmpty(ver.SSEKMSKeyID),
		SSECustomerAlgorithm:      ptrconv.NilIfEmpty(ver.SSECAlgorithm),
		SSECustomerKeyMD5:         ptrconv.NilIfEmpty(ver.SSECKeyMD5),
		ExpiresString:             expiresStringPtr(ver.Expires),
		ObjectLockMode:            types.ObjectLockMode(ver.RetentionMode),
		ObjectLockLegalHoldStatus: legalHoldStatus(ver.LegalHold),
		ObjectLockRetainUntilDate: retainUntilPtr(ver),
		Restore:                   restoreHeaderValue(ver),
	}
}

// expiresStringPtr formats a stored Expires as an HTTP-date string, or nil for
// a zero value (never set) -- matching real S3's omission of the Expires
// header on objects that were never given one. GetObjectOutput/
// HeadObjectOutput.Expires (*time.Time) is deprecated in favor of
// ExpiresString ("handled inconsistently across AWS SDKs" -- s3@v1.111.0
// api_op_GetObject.go:570-576), so this backend only ever populates the
// string field on those two response structs.
func expiresStringPtr(t time.Time) *string {
	if t.IsZero() {
		return nil
	}

	return aws.String(t.Format(http.TimeFormat))
}

// legalHoldStatus reports the object-lock legal-hold status.
// ObjectLockLegalHoldStatusOff is deliberately not returned for an object with
// no legal hold ever applied -- this backend's LegalHold bool cannot
// distinguish "explicitly turned off" from "never configured", so (matching
// real S3's own behaviour of omitting the header when the bucket has no
// object lock configuration at all) the header is only emitted when a hold is
// actually in force. See PARITY.md.
func legalHoldStatus(held bool) types.ObjectLockLegalHoldStatus {
	if held {
		return types.ObjectLockLegalHoldStatusOn
	}

	return ""
}

// retainUntilPtr returns the version's object-lock retain-until date, or nil
// when no retention is configured (RetentionMode is the authoritative "is
// retention set" signal; RetainUntil alone can be a stale zero value).
func retainUntilPtr(ver *StoredObjectVersion) *time.Time {
	if ver.RetentionMode == "" || ver.RetainUntil.IsZero() {
		return nil
	}

	return aws.Time(ver.RetainUntil)
}

// restoreHeaderValue formats the x-amz-restore header (s3@v1.111.0
// deserializers.go:7015-7018 for GetObject, :8978-8981 for HeadObject: a
// plain, unstructured string header, not a typed field) from a restored
// version's stored state. RestoreObject never leaves OngoingRestore true in
// this backend's synchronous-completion model, so only the completed form
// is ever emitted; nil (no header at all) means RestoreObject was never
// called for this version, matching real S3's omission of the header for
// objects that were never restored.
func restoreHeaderValue(ver *StoredObjectVersion) *string {
	if ver.RestoreExpiry.IsZero() {
		return nil
	}

	return aws.String(`ongoing-request="false", expiry-date="` +
		ver.RestoreExpiry.UTC().Format(http.TimeFormat) + `"`)
}

func (b *InMemoryBackend) HeadObject(
	ctx context.Context,
	input *s3.HeadObjectInput,
) (*s3.HeadObjectOutput, error) {
	bucketName := *input.Bucket
	key := *input.Key
	versionID := input.VersionId

	b.mu.RLock("HeadObject")
	bucket, err := b.getBucket(bucketName)
	b.mu.RUnlock()

	if err != nil {
		return nil, err
	}

	bucket.mu.RLock("HeadObject")
	obj, exists := bucket.Objects[key]
	bucket.mu.RUnlock()

	if !exists {
		return nil, ErrNoSuchKey
	}

	var (
		verSnap *StoredObjectVersion
		headErr error
	)

	func() {
		obj.mu.RLock("HeadObject")
		defer obj.mu.RUnlock()

		var liveVer *StoredObjectVersion

		if versionID != nil && *versionID != "" {
			// Use provided version ID
			v, ok := obj.Versions[*versionID]
			if !ok {
				headErr = versionMissError(key, *versionID)

				return
			}
			liveVer = v
		} else if latestID := obj.LatestVersionID; latestID != "" {
			// Use cached latest version ID to avoid scanning all versions
			liveVer = obj.Versions[latestID]
		} else {
			// Fallback: scan for latest (shouldn't happen in normal operation)
			liveVer = findLatestVersion(obj.Versions)
		}

		// The lifecycle janitor's applyStorageClassTransitions mutates
		// StorageClass on this same *StoredObjectVersion under obj.mu.Lock,
		// so the reads below -- past this closure's RUnlock -- must work
		// from an independent snapshot, not the live pointer (same class as
		// TestGetObject_RacesWithStorageClassTransition).
		if liveVer != nil {
			snap := *liveVer
			verSnap = &snap
		}
	}()

	if headErr != nil {
		return nil, headErr
	}

	ver := verSnap
	if ver == nil {
		return nil, ErrNoSuchKey
	}

	// If a specific version was requested and it's a delete marker, return 405 (MethodNotAllowed).
	if versionID != nil && *versionID != "" && ver.Deleted {
		return nil, ErrDeleteMarker
	}

	// If no version specified and latest is a delete marker, return 404 with the
	// x-amz-delete-marker header (set by the handler).
	if ver.Deleted {
		return nil, ErrLatestDeleteMarker
	}

	if logger.Enabled(ctx, slog.LevelDebug) {
		logger.Load(ctx).DebugContext(ctx, "S3 Backend HeadObject",
			"bucket", bucketName, "key", key,
			"versionId", aws.ToString(versionID),
			"foundContentType", ver.ContentType)
	}

	return b.buildHeadObjectOutput(bucketName, key, ver), nil
}

// buildHeadObjectOutput assembles a HeadObjectOutput from a version snapshot,
// mirroring buildGetObjectOutput's role for GetObject.
func (b *InMemoryBackend) buildHeadObjectOutput(bucketName, key string, ver *StoredObjectVersion) *s3.HeadObjectOutput {
	sc := ver.StorageClass
	if sc == "" {
		sc = storageStandard
	}

	return &s3.HeadObjectOutput{
		ContentLength:             aws.Int64(ver.Size),
		ContentType:               aws.String(ver.ContentType),
		ContentEncoding:           ptrconv.NilIfEmpty(ver.ContentEncoding),
		ContentDisposition:        ptrconv.NilIfEmpty(ver.ContentDisposition),
		CacheControl:              ptrconv.NilIfEmpty(ver.CacheControl),
		ContentLanguage:           ptrconv.NilIfEmpty(ver.ContentLanguage),
		WebsiteRedirectLocation:   ptrconv.NilIfEmpty(ver.WebsiteRedirectLocation),
		ETag:                      aws.String(ver.ETag),
		LastModified:              aws.Time(ver.LastModified),
		Metadata:                  maps.Clone(ver.Metadata),
		VersionId:                 aws.String(ver.VersionID),
		ChecksumCRC32:             ver.ChecksumCRC32,
		ChecksumCRC32C:            ver.ChecksumCRC32C,
		ChecksumSHA1:              ver.ChecksumSHA1,
		ChecksumSHA256:            ver.ChecksumSHA256,
		ChecksumCRC64NVME:         ver.ChecksumCRC64NVME,
		ChecksumMD5:               ver.ChecksumMD5,
		ChecksumSHA512:            ver.ChecksumSHA512,
		ChecksumType:              ver.ChecksumType,
		StorageClass:              types.StorageClass(sc),
		ServerSideEncryption:      types.ServerSideEncryption(ver.SSEAlgorithm),
		SSEKMSKeyId:               ptrconv.NilIfEmpty(ver.SSEKMSKeyID),
		SSECustomerAlgorithm:      ptrconv.NilIfEmpty(ver.SSECAlgorithm),
		SSECustomerKeyMD5:         ptrconv.NilIfEmpty(ver.SSECKeyMD5),
		TagCount:                  b.objectTagCount(bucketName, key, ver.VersionID),
		ExpiresString:             expiresStringPtr(ver.Expires),
		ObjectLockMode:            types.ObjectLockMode(ver.RetentionMode),
		ObjectLockLegalHoldStatus: legalHoldStatus(ver.LegalHold),
		ObjectLockRetainUntilDate: retainUntilPtr(ver),
		Restore:                   restoreHeaderValue(ver),
	}
}

// verifyChecksum validates the S3 checksum if a hasher is provided.
func (b *InMemoryBackend) verifyChecksum(
	input *s3.UploadPartInput,
	s3Hasher hash.Hash,
	algo string,
) error {
	if s3Hasher == nil {
		return nil
	}

	computedSum := s3Hasher.Sum(nil)
	if h32, ok := s3Hasher.(hash.Hash32); ok {
		const checksumSize = 4
		tmp := make([]byte, checksumSize)
		binary.BigEndian.PutUint32(tmp, h32.Sum32())
		computedSum = tmp
	}

	computedChecksumB64 := base64.StdEncoding.EncodeToString(computedSum)
	supplied := suppliedPartChecksum(input, algo)

	if supplied != nil && *supplied != "" {
		if computedChecksumB64 != *supplied {
			return ErrBadChecksum
		}

		return nil
	}

	setPartChecksum(input, algo, computedChecksumB64)

	return nil
}

func suppliedPartChecksum(input *s3.UploadPartInput, algo string) *string {
	switch strings.ToUpper(algo) {
	case ChecksumCRC32:
		return input.ChecksumCRC32
	case ChecksumCRC32C:
		return input.ChecksumCRC32C
	case ChecksumCRC64NVME:
		return input.ChecksumCRC64NVME
	case ChecksumMD5:
		return input.ChecksumMD5
	case ChecksumSHA512:
		return input.ChecksumSHA512
	case ChecksumSHA1:
		return input.ChecksumSHA1
	case ChecksumSHA256:
		return input.ChecksumSHA256
	default:
		return nil
	}
}

func setPartChecksum(input *s3.UploadPartInput, algo, checksum string) {
	cs := aws.String(checksum)
	switch strings.ToUpper(algo) {
	case ChecksumCRC32:
		input.ChecksumCRC32 = cs
	case ChecksumCRC32C:
		input.ChecksumCRC32C = cs
	case ChecksumCRC64NVME:
		input.ChecksumCRC64NVME = cs
	case ChecksumMD5:
		input.ChecksumMD5 = cs
	case ChecksumSHA512:
		input.ChecksumSHA512 = cs
	case ChecksumSHA1:
		input.ChecksumSHA1 = cs
	case ChecksumSHA256:
		input.ChecksumSHA256 = cs
	}
}

// checkPutObjectAuthAndLock performs initial checks for bucket existence and object lock.
func (b *InMemoryBackend) checkPutObjectAuthAndLock(bucketName, key string) (*StoredBucket, error) {
	var bucket *StoredBucket
	var err error
	func() {
		b.mu.RLock("PutObjectCheck")
		defer b.mu.RUnlock()

		bucket, err = b.getBucket(bucketName)
	}()
	if err != nil {
		return nil, err
	}

	bucket.mu.RLock("PutObjectCheck")
	defer bucket.mu.RUnlock()

	isVersioningEnabled := bucket.Versioning == types.BucketVersioningStatusEnabled
	if !isVersioningEnabled {
		if obj, ok := bucket.Objects[key]; ok {
			err = checkObjectLockForOverwrite(obj)
			if err != nil {
				return nil, err
			}
		}
	}

	return bucket, nil
}

// saveObjectVersion saves an object version under the bucket lock.
func (b *InMemoryBackend) saveObjectVersion(
	bucket *StoredBucket,
	key string,
	ver *StoredObjectVersion,
	ifMatch, ifNoneMatch *string,
) (string, error) {
	bucket.mu.Lock("saveObjectVersion")
	defer bucket.mu.Unlock()

	if err := checkWritePreconditions(bucket.Objects[key], ifMatch, ifNoneMatch); err != nil {
		return "", err
	}

	// Handle versioning
	if ver.VersionID == NullVersion && bucket.Versioning == types.BucketVersioningStatusEnabled {
		ver.VersionID = newObjectVersionID()
	}

	obj, ok := bucket.Objects[key]
	if !ok {
		obj = &StoredObject{
			Key:      key,
			Versions: make(map[string]*StoredObjectVersion),
			mu:       lockmetrics.New("s3.object"),
		}
		bucket.Objects[key] = obj
		bucket.indexInsert(key)
	}

	// Capture obj.mu while bucket lock is held
	obj.mu.Lock("saveObjectVersionObj")
	defer obj.mu.Unlock()

	for _, v := range obj.Versions {
		v.IsLatest = false
	}

	obj.Versions[ver.VersionID] = ver
	obj.LatestVersionID = ver.VersionID

	return ver.VersionID, nil
}

// checkWritePreconditions evaluates If-Match / If-None-Match against the live
// latest version; callers hold the bucket write lock so check and write are atomic.
func checkWritePreconditions(obj *StoredObject, ifMatch, ifNoneMatch *string) error {
	match := strings.Trim(aws.ToString(ifMatch), `"`)
	noneMatch := strings.Trim(aws.ToString(ifNoneMatch), `"`)
	if match == "" && noneMatch == "" {
		return nil
	}

	var current *StoredObjectVersion
	if obj != nil {
		obj.mu.RLock("checkWritePreconditions")
		current = obj.Versions[obj.LatestVersionID]
		obj.mu.RUnlock()
	}

	exists := current != nil && !current.Deleted
	etag := ""
	if exists {
		etag = strings.Trim(current.ETag, `"`)
	}

	return evaluatePutPreconditions(match, noneMatch, etag, exists)
}

// computeObjectHashes snapshots the body while computing MD5 and S3 checksums.
// contentLength, when known, pre-sizes the snapshot buffer (see bufferGrowHint)
// to avoid repeated doubling reallocation on bodies above the pool's 64KiB
// retention cap.
func (b *InMemoryBackend) computeObjectHashes(
	_ context.Context,
	body io.Reader,
	algorithm types.ChecksumAlgorithm,
	contentLength *int64,
) (int64, []byte, string, hash.Hash, error) {
	md5Hasher := httputils.GetMD5()
	defer httputils.PutMD5(md5Hasher)

	buf := httputils.GetBuffer()
	defer httputils.PutBuffer(buf)
	if n := bufferGrowHint(contentLength); n > 0 {
		buf.Grow(n)
	}

	writers := []io.Writer{md5Hasher, buf}

	var s3Hasher hash.Hash
	if algo := string(algorithm); algo != "" {
		s3Hasher = newS3Hasher(algo)
		if s3Hasher != nil {
			writers = append(writers, s3Hasher)
		}
	}

	n, err := copyPooled(io.MultiWriter(writers...), body)
	if err != nil {
		return 0, nil, "", nil, err
	}

	// Clone only if PutBuffer will recycle buf; oversized buffers are dropped.
	data := buf.Bytes()
	if httputils.WillPool(buf) {
		data = bytes.Clone(data)
	}

	return n, data, hex.EncodeToString(md5Hasher.Sum(nil)), s3Hasher, nil
}

// validateContentMD5 validates the Content-MD5 header from context against the computed etag.
func (b *InMemoryBackend) validateContentMD5(ctx context.Context, _ []byte, etag string) error {
	decoded, dErr := contentMD5FromContext(ctx)
	if dErr != nil {
		return dErr
	}

	if decoded != nil && hex.EncodeToString(decoded) != etag {
		return ErrBadChecksum
	}

	return nil
}

func resolveBucketSSE(bucket *StoredBucket, sseFromCtx sseInfo) sseInfo {
	if sseFromCtx.Algorithm == "" && sseFromCtx.SSECAlgorithm == "" && bucket.EncryptionConfig != "" {
		var config ServerSideEncryptionConfiguration
		//nolint:gosec // XML encryption config is internally stored
		decoder := xml.NewDecoder(strings.NewReader(bucket.EncryptionConfig))
		if xmlErr := decoder.Decode(&config); xmlErr == nil && len(config.Rules) > 0 {
			def := config.Rules[0].ApplyServerSideEncryptionByDefault
			if def.SSEAlgorithm != "" {
				sseFromCtx.Algorithm = def.SSEAlgorithm
				sseFromCtx.KMSKeyID = def.KMSMasterKeyID
			}
		}
	}

	return sseFromCtx
}

func (b *InMemoryBackend) evictStaleNullTags(bucketName, key, newVersionID string, tagging *string) {
	if newVersionID != NullVersion || tagging != nil {
		return
	}

	b.mu.RLock("PutObject.checkTags")
	hasTags := len(b.tags) > 0
	b.mu.RUnlock()

	if hasTags {
		b.mu.Lock("PutObject.evictTags")
		if b.tags != nil {
			delete(b.tags, tagMapKey(bucketName, key, NullVersion))
		}
		b.mu.Unlock()
	}
}

func appendTagKey(dst []byte, bucket, key, versionID string) []byte {
	dst = append(dst, bucket...)
	dst = append(dst, '/')
	dst = append(dst, key...)
	dst = append(dst, '/')

	return append(dst, versionID...)
}

func tagMapKey(bucket, key, versionID string) string {
	return bucket + "/" + key + "/" + versionID
}
