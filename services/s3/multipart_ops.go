package s3

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/ptrconv"
)

func (h *S3Handler) createMultipartUpload(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	bucketName, key string,
) {
	h.setOperation(ctx, "CreateMultipartUpload")

	tagging := r.Header.Get("X-Amz-Tagging")
	if err := validateTaggingHeader(tagging); err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	if err := validateUserMetadataSize(r.Header); err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	// Capture SSE config at session-init time and pin it on the upload via
	// ctx. CompleteMultipartUpload reads it back to apply envelope encryption
	// to the assembled body — same flow real S3 uses (SSE chosen on Create,
	// applied on Complete, parts not individually encrypted).
	sse, sseErr := extractSSEInfo(r)
	if sseErr != nil {
		WriteError(ctx, w, r, sseErr)

		return
	}
	if !h.checkSSEKMSKey(ctx, w, r, sse) {
		return
	}

	ctx = context.WithValue(ctx, sseKey, sse)

	// x-amz-grant-* headers (s3@v1.111.0 serializers.go:1037-1053:
	// GrantFullControl/GrantRead/GrantReadACP/GrantWriteACP -- no GrantWrite,
	// unlike PutBucketAcl/PutObjectAcl) synthesize the ACL applied to the
	// completed object, same as a canned x-amz-acl header would; stored via
	// the same "ACL is a raw canned-name-or-XML string" convention
	// putObjectACL/commitMultipartObject already use.
	acl := types.ObjectCannedACL(r.Header.Get("X-Amz-Acl"))
	if acl == "" {
		if grantXML := aclXMLFromGrantHeaders(r.Header, objectACLOwnerID, gopherstackName, false); grantXML != "" {
			acl = types.ObjectCannedACL(grantXML)
		}
	}

	out, err := h.Backend.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket:                  aws.String(bucketName),
		Key:                     aws.String(key),
		Tagging:                 aws.String(tagging),
		Expires:                 parseExpiresHeader(r),
		Metadata:                parseUserMetadata(r.Header),
		ContentType:             ptrconv.NilIfEmpty(r.Header.Get("Content-Type")),
		ContentEncoding:         ptrconv.NilIfEmpty(r.Header.Get("Content-Encoding")),
		ContentDisposition:      ptrconv.NilIfEmpty(r.Header.Get("Content-Disposition")),
		CacheControl:            ptrconv.NilIfEmpty(r.Header.Get("Cache-Control")),
		ContentLanguage:         ptrconv.NilIfEmpty(r.Header.Get("Content-Language")),
		WebsiteRedirectLocation: ptrconv.NilIfEmpty(r.Header.Get("X-Amz-Website-Redirect-Location")),
		StorageClass:            types.StorageClass(r.Header.Get("X-Amz-Storage-Class")),
		ChecksumAlgorithm:       types.ChecksumAlgorithm(r.Header.Get("X-Amz-Checksum-Algorithm")),
		ChecksumType:            types.ChecksumType(r.Header.Get("X-Amz-Checksum-Type")),
		ACL:                     acl,
		ServerSideEncryption:    types.ServerSideEncryption(sse.Algorithm),
		SSEKMSKeyId:             ptrconv.NilIfEmpty(sse.KMSKeyID),
		SSEKMSEncryptionContext: ptrconv.NilIfEmpty(sse.EncryptionContext),
		SSECustomerAlgorithm:    ptrconv.NilIfEmpty(sse.SSECAlgorithm),
		SSECustomerKeyMD5:       ptrconv.NilIfEmpty(sse.SSECKeyMD5),
		SSECustomerKey:          ptrconv.NilIfEmpty(sse.SSECKeyB64),

		ObjectLockMode:            types.ObjectLockMode(r.Header.Get("X-Amz-Object-Lock-Mode")),
		ObjectLockRetainUntilDate: parseRetainUntilHeader(r),
		ObjectLockLegalHoldStatus: types.ObjectLockLegalHoldStatus(r.Header.Get("X-Amz-Object-Lock-Legal-Hold")),
	})
	if err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	setAbortIncompleteHeaders(w, out.AbortDate, out.AbortRuleId)
	setSSEResponseHeaders(w, sse)
	if out.ChecksumAlgorithm != "" {
		w.Header().Set("X-Amz-Checksum-Algorithm", string(out.ChecksumAlgorithm))
		w.Header().Set("X-Amz-Checksum-Type", string(out.ChecksumType))
	}

	resp := InitiateMultipartUploadResult{
		Bucket:   bucketName,
		Key:      key,
		UploadID: *out.UploadId,
	}

	httputils.WriteXML(ctx, w, http.StatusOK, resp)
}

// setAbortIncompleteHeaders writes x-amz-abort-date/x-amz-abort-rule-id when
// abortDate is non-nil, matching real S3's CreateMultipartUpload/ListParts
// behaviour of omitting both headers entirely when no
// AbortIncompleteMultipartUpload lifecycle rule applies to the key.
func setAbortIncompleteHeaders(w http.ResponseWriter, abortDate *time.Time, abortRuleID *string) {
	if abortDate == nil {
		return
	}

	w.Header().Set("X-Amz-Abort-Date", abortDate.UTC().Format(http.TimeFormat))
	if abortRuleID != nil {
		w.Header().Set("X-Amz-Abort-Rule-Id", *abortRuleID)
	}
}

func (h *S3Handler) uploadPart(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	bucketName, key string,
) {
	uploadID := httputils.RawQueryGet(r.URL.RawQuery, "uploadId")
	partNumberStr := httputils.RawQueryGet(r.URL.RawQuery, "partNumber")
	partNumber, err := strconv.Atoi(partNumberStr)
	if err != nil || partNumber < 1 || partNumber > 10000 {
		WriteError(ctx, w, r, ErrInvalidArgument)

		return
	}

	if r.Header.Get("X-Amz-Copy-Source") != "" {
		h.uploadPartCopy(ctx, w, r, bucketName, key, uploadID, partNumber)

		return
	}

	h.setOperation(ctx, "UploadPart")

	// Strip aws-chunked / STREAMING-* framing so part content and ETag match
	// the real bytes, not the chunk-signature envelope.
	chunked := isAWSChunkedRequest(r)
	r = maybeDecodeChunkedBody(r)

	ctx, md5Err := withContentMD5(ctx, r)
	if md5Err != nil {
		WriteError(ctx, w, r, md5Err)

		return
	}

	algo, crc32p, crc32cp, sha1p, sha256p := extractAlgoAndChecksums(r)
	extra := extractExtraChecksums(r)
	algo = extra.algoOrInferred(algo)

	out, err := h.Backend.UploadPart(ctx, &s3.UploadPartInput{
		Bucket:            aws.String(bucketName),
		Key:               aws.String(key),
		UploadId:          aws.String(uploadID),
		PartNumber:        aws.Int32(int32(partNumber)), // #nosec G109 G115
		Body:              r.Body,
		ContentLength:     contentLengthPtr(r),
		ChecksumAlgorithm: types.ChecksumAlgorithm(algo),
		ChecksumCRC32:     crc32p,
		ChecksumCRC32C:    crc32cp,
		ChecksumCRC64NVME: extra.crc64nvme,
		ChecksumMD5:       extra.md5,
		ChecksumSHA512:    extra.sha512,
		ChecksumSHA1:      sha1p,
		ChecksumSHA256:    sha256p,
	})
	if errors.Is(err, ErrNoSuchBucket) || errors.Is(err, ErrNoSuchKey) ||
		errors.Is(err, ErrNoSuchUpload) {
		WriteError(ctx, w, r, err)

		return
	}

	if err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	logger.Load(ctx).DebugContext(ctx, "S3 UploadPart stored",
		"bucket", bucketName, "key", key, "upload_id", uploadID, "part_number", partNumber,
		"size", r.ContentLength, "etag", *out.ETag, "aws_chunked", chunked,
		"checksum_algorithm", algo, "trailer", r.Header.Get("X-Amz-Trailer"))

	w.Header().Set("ETag", *out.ETag)
	h.setChecksumHeaders(w, objectCommonDetails{
		ChecksumCRC32:     out.ChecksumCRC32,
		ChecksumCRC32C:    out.ChecksumCRC32C,
		ChecksumCRC64NVME: out.ChecksumCRC64NVME,
		ChecksumMD5:       out.ChecksumMD5,
		ChecksumSHA512:    out.ChecksumSHA512,
		ChecksumSHA1:      out.ChecksumSHA1,
		ChecksumSHA256:    out.ChecksumSHA256,
	})
	w.WriteHeader(http.StatusOK)
}

func (h *S3Handler) uploadPartCopy(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	bucketName, key, uploadID string,
	partNumber int,
) {
	h.setOperation(ctx, "UploadPartCopy")

	srcCtx := ctx
	if rng := r.Header.Get("X-Amz-Copy-Source-Range"); rng != "" {
		srcCtx = withRangeHint(ctx, rng)
	}

	srcVer, err := h.copySourceData(srcCtx, r)
	if err != nil {
		WriteError(ctx, w, r, err)

		return
	}
	defer srcVer.Body.Close()

	var body io.Reader = srcVer.Body
	if mb, ok := srcVer.Body.(*memBody); ok && mb.rng != nil {
		body = bytes.NewReader(mb.data)
	} else if srcRange := r.Header.Get("X-Amz-Copy-Source-Range"); srcRange != "" {
		data, readErr := io.ReadAll(srcVer.Body)
		if readErr != nil {
			WriteError(ctx, w, r, readErr)

			return
		}

		start, end, result := parseRange(srcRange, int64(len(data)))
		if result != rangeOK {
			WriteError(ctx, w, r, ErrInvalidArgument)

			return
		}

		body = bytes.NewReader(data[start : end+1])
	}

	out, err := h.Backend.UploadPart(ctx, &s3.UploadPartInput{
		Bucket:     aws.String(bucketName),
		Key:        aws.String(key),
		UploadId:   aws.String(uploadID),
		PartNumber: aws.Int32(int32(partNumber)), // #nosec G115
		Body:       body,
	})
	if err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	resp := UploadPartCopyResult{
		LastModified: time.Now().UTC().Format(time.RFC3339),
		ETag:         aws.ToString(out.ETag),
	}

	httputils.WriteXML(ctx, w, http.StatusOK, resp)
}

func (h *S3Handler) completeMultipartUpload(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	bucketName, key string,
) {
	h.setOperation(ctx, opCompleteMultipartUpload)
	uploadID := httputils.RawQueryGet(r.URL.RawQuery, "uploadId")

	var partsReq CompleteMultipartUpload
	if err := xml.NewDecoder(r.Body).Decode(&partsReq); err != nil {
		WriteError(ctx, w, r, ErrInvalidArgument)

		return
	}

	if err := h.enforcePutObjectPreconditions(ctx, r, bucketName, key); err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	var sdkParts []types.CompletedPart
	for _, p := range partsReq.Parts {
		if p.PartNumber < 1 || p.PartNumber > 10000 {
			logInvalidPartFields(ctx, bucketName, key, uploadID, &invalidPartError{
				reason: invalidPartOutOfRange, partNumber: int32(p.PartNumber), sentETag: p.ETag, // #nosec G115
			})
			WriteError(ctx, w, r, ErrInvalidPart)

			return
		}
		sdkParts = append(sdkParts, types.CompletedPart{
			ETag:       aws.String(p.ETag),
			PartNumber: aws.Int32(int32(p.PartNumber)), // #nosec G115
		})
	}

	out, err := h.Backend.CompleteMultipartUpload(
		ctx, buildCompleteMultipartInput(r, bucketName, key, uploadID, sdkParts),
	)
	if err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	resp := CompleteMultipartUploadResult{
		Location: "/" + bucketName + "/" + key,
		Bucket:   bucketName,
		Key:      key,
		ETag:     *out.ETag,

		ChecksumCRC32:     aws.ToString(out.ChecksumCRC32),
		ChecksumCRC32C:    aws.ToString(out.ChecksumCRC32C),
		ChecksumCRC64NVME: aws.ToString(out.ChecksumCRC64NVME),
		ChecksumSHA1:      aws.ToString(out.ChecksumSHA1),
		ChecksumSHA256:    aws.ToString(out.ChecksumSHA256),
		ChecksumMD5:       aws.ToString(out.ChecksumMD5),
		ChecksumSHA512:    aws.ToString(out.ChecksumSHA512),
		ChecksumType:      string(out.ChecksumType),
	}

	// Dispatch S3 notification if configured.
	if h.notifier != nil {
		if notifXML, ncErr := h.Backend.GetBucketNotificationConfiguration(
			ctx,
			bucketName,
		); ncErr == nil && notifXML != "" {
			etag := aws.ToString(out.ETag)
			var size int64
			if headOut, headErr := h.Backend.HeadObject(ctx, &s3.HeadObjectInput{
				Bucket: aws.String(bucketName),
				Key:    aws.String(key),
			}); headErr == nil {
				size = aws.ToInt64(headOut.ContentLength)
			}
			go h.notifier.DispatchObjectCompleted(
				h.notificationLinkedContext(ctx),
				bucketName,
				key,
				etag,
				size,
				notifXML,
			)
		}
	}

	httputils.WriteXML(ctx, w, http.StatusOK, resp)
}

func (h *S3Handler) abortMultipartUpload(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	bucketName, key string,
) {
	h.setOperation(ctx, "AbortMultipartUpload")

	uploadID := httputils.RawQueryGet(r.URL.RawQuery, "uploadId")

	if _, err := h.Backend.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket:   aws.String(bucketName),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
	}); errors.Is(err, ErrNoSuchUpload) {
		WriteError(ctx, w, r, err)

		return
	} else if err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *S3Handler) listMultipartUploads(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	bucketName string,
) {
	h.setOperation(ctx, "ListMultipartUploads")

	q := r.URL.Query()

	var maxUploads *int32
	if mu := q.Get("max-uploads"); mu != "" {
		if n, err := strconv.ParseInt(mu, 10, 32); err == nil && n > 0 && n <= math.MaxInt32 {
			v := int32(n)
			maxUploads = &v
		}
	}

	out, err := h.Backend.ListMultipartUploads(ctx, &s3.ListMultipartUploadsInput{
		Bucket:         aws.String(bucketName),
		Prefix:         aws.String(q.Get("prefix")),
		Delimiter:      aws.String(q.Get("delimiter")),
		KeyMarker:      aws.String(q.Get("key-marker")),
		UploadIdMarker: aws.String(q.Get("upload-id-marker")),
		MaxUploads:     maxUploads,
	})
	if err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	encodingType := q.Get("encoding-type")
	result := ListMultipartUploadsResult{
		Xmlns:              xmlNamespaceS3,
		Bucket:             bucketName,
		Prefix:             encodeListKey(encodingType, q.Get("prefix")),
		Delimiter:          encodeListKey(encodingType, q.Get("delimiter")),
		KeyMarker:          encodeListKey(encodingType, q.Get("key-marker")),
		UploadIDMarker:     q.Get("upload-id-marker"),
		MaxUploads:         int(aws.ToInt32(out.MaxUploads)),
		IsTruncated:        aws.ToBool(out.IsTruncated),
		NextKeyMarker:      encodeListKey(encodingType, aws.ToString(out.NextKeyMarker)),
		NextUploadIDMarker: aws.ToString(out.NextUploadIdMarker),
		EncodingType:       encodingType,
	}

	for _, u := range out.Uploads {
		mu := MultipartUpload{
			Key:          encodeListKey(encodingType, aws.ToString(u.Key)),
			UploadID:     aws.ToString(u.UploadId),
			Initiated:    aws.ToTime(u.Initiated),
			StorageClass: string(u.StorageClass),
		}
		if u.Owner != nil {
			mu.Owner = &Owner{ID: aws.ToString(u.Owner.ID), DisplayName: aws.ToString(u.Owner.DisplayName)}
		}
		if u.Initiator != nil {
			mu.Initiator = &Owner{ID: aws.ToString(u.Initiator.ID), DisplayName: aws.ToString(u.Initiator.DisplayName)}
		}
		result.Uploads = append(result.Uploads, mu)
	}

	for _, cp := range out.CommonPrefixes {
		result.CommonPrefixes = append(result.CommonPrefixes, CommonPrefixXML{
			Prefix: encodeListKey(encodingType, aws.ToString(cp.Prefix)),
		})
	}

	httputils.WriteXML(ctx, w, http.StatusOK, result)
}

const (
	defaultMaxParts = 1000
	maxPartsLimit   = 1000
)

func (h *S3Handler) listParts(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	bucketName, key string,
) {
	h.setOperation(ctx, "ListParts")
	q := r.URL.Query()
	uploadID := q.Get("uploadId")

	maxParts := int32(defaultMaxParts)
	if mp := q.Get("max-parts"); mp != "" {
		n, err := strconv.ParseInt(mp, 10, 32)
		if err != nil || n < 1 || n > maxPartsLimit {
			WriteError(ctx, w, r, ErrInvalidArgument)

			return
		}
		maxParts = int32(n)
	}

	partNumberMarkerStr := q.Get("part-number-marker")
	partNumberMarker := int32(0)
	if partNumberMarkerStr != "" {
		if n, err := strconv.Atoi(partNumberMarkerStr); err == nil && n >= 0 && n <= math.MaxInt32 {
			partNumberMarker = int32(n) //nolint:gosec // validated within int32 range
		}
	}

	out, err := h.Backend.ListParts(ctx, &s3.ListPartsInput{
		Bucket:           aws.String(bucketName),
		Key:              aws.String(key),
		UploadId:         aws.String(uploadID),
		MaxParts:         aws.Int32(maxParts),
		PartNumberMarker: aws.String(partNumberMarkerStr),
	})
	if errors.Is(err, ErrNoSuchUpload) {
		WriteError(ctx, w, r, err)

		return
	}

	if err != nil {
		WriteError(ctx, w, r, err)

		return
	}

	setAbortIncompleteHeaders(w, out.AbortDate, out.AbortRuleId)

	result := ListPartsResult{
		Xmlns:            xmlNamespaceS3,
		Bucket:           bucketName,
		Key:              key,
		UploadID:         uploadID,
		MaxParts:         int(maxParts),
		PartNumberMarker: int(partNumberMarker),
		IsTruncated:      aws.ToBool(out.IsTruncated),
	}

	if out.NextPartNumberMarker != nil && *out.NextPartNumberMarker != "" {
		result.NextPartNumberMarker = *out.NextPartNumberMarker
	}

	for _, p := range out.Parts {
		result.Parts = append(result.Parts, PartXML{
			PartNumber:        int(aws.ToInt32(p.PartNumber)),
			ETag:              aws.ToString(p.ETag),
			Size:              aws.ToInt64(p.Size),
			ChecksumCRC32:     aws.ToString(p.ChecksumCRC32),
			ChecksumCRC32C:    aws.ToString(p.ChecksumCRC32C),
			ChecksumCRC64NVME: aws.ToString(p.ChecksumCRC64NVME),
			ChecksumMD5:       aws.ToString(p.ChecksumMD5),
			ChecksumSHA512:    aws.ToString(p.ChecksumSHA512),
			ChecksumSHA1:      aws.ToString(p.ChecksumSHA1),
			ChecksumSHA256:    aws.ToString(p.ChecksumSHA256),
		})
	}

	httputils.WriteXML(ctx, w, http.StatusOK, result)
}

// parseMpuObjectSize reads x-amz-mp-object-size; an unparsable value is treated as absent.
func parseMpuObjectSize(r *http.Request) *int64 {
	n, err := strconv.ParseInt(r.Header.Get("X-Amz-Mp-Object-Size"), 10, 64)
	if err != nil {
		return nil
	}

	return &n
}

func buildCompleteMultipartInput(
	r *http.Request, bucketName, key, uploadID string, parts []types.CompletedPart,
) *s3.CompleteMultipartUploadInput {
	return &s3.CompleteMultipartUploadInput{
		Bucket:          aws.String(bucketName),
		Key:             aws.String(key),
		UploadId:        aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{Parts: parts},
		MpuObjectSize:   parseMpuObjectSize(r),
		IfMatch:         ptrconv.NilIfEmpty(r.Header.Get("If-Match")),
		IfNoneMatch:     ptrconv.NilIfEmpty(r.Header.Get("If-None-Match")),
		ChecksumType:    types.ChecksumType(r.Header.Get("X-Amz-Checksum-Type")),
		ChecksumCRC32:   ptrconv.NilIfEmpty(r.Header.Get("X-Amz-Checksum-Crc32")),
		ChecksumCRC32C:  ptrconv.NilIfEmpty(r.Header.Get("X-Amz-Checksum-Crc32c")),
		ChecksumSHA1:    ptrconv.NilIfEmpty(r.Header.Get("X-Amz-Checksum-Sha1")),
		ChecksumSHA256:  ptrconv.NilIfEmpty(r.Header.Get("X-Amz-Checksum-Sha256")),

		ChecksumCRC64NVME: extractCRC64NVMEChecksum(r),
		ChecksumMD5:       extractMD5Checksum(r),
		ChecksumSHA512:    extractSHA512Checksum(r),
	}
}
