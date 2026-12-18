package s3

import (
	"context"
	"errors"
	"net/http"

	"github.com/blackbirdworks/gopherstack/pkgs/awserr"
	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
)

var (
	ErrBucketAlreadyExists     = awserr.New("BucketAlreadyExists", awserr.ErrAlreadyExists)
	ErrBucketAlreadyOwnedByYou = awserr.New("BucketAlreadyOwnedByYou", awserr.ErrAlreadyExists)
	ErrNoSuchBucket            = awserr.New("NoSuchBucket", awserr.ErrNotFound)
	ErrTooManyBuckets          = awserr.New("TooManyBuckets", awserr.ErrInvalidParameter)
	ErrNoSuchKey               = awserr.New("NoSuchKey", awserr.ErrNotFound)
	ErrNoSuchVersion           = awserr.New("NoSuchVersion", awserr.ErrNotFound)
	ErrInvalidVersionID        = awserr.New(errInvalidArgument, awserr.ErrInvalidParameter)
	ErrInvalidBucketName       = errors.New("InvalidBucketName")
	ErrBucketNotEmpty          = errors.New(
		"BucketNotEmpty: The bucket you tried to delete is not empty",
	)
	ErrPermanentRedirect = errors.New("PermanentRedirect")
	// ErrPreconditionFailed is returned when an If-Match / If-None-Match
	// condition on a write op (PutObject / DeleteObject) fails.
	ErrPreconditionFailed       = errors.New("PreconditionFailed")
	ErrNotImplemented           = errors.New("NotImplemented")
	ErrMethodNotAllowed         = errors.New("MethodNotAllowed")
	ErrInvalidArgument          = errors.New(errInvalidArgument)
	ErrInvalidContinuationToken = errors.New("InvalidContinuationToken")
	ErrInvalidMaxKeys           = errors.New("InvalidMaxKeys")
	ErrMetadataTooLarge         = errors.New("MetadataTooLarge")
	ErrInvalidWriteOffset       = errors.New("InvalidWriteOffset")
	ErrNoSuchUpload             = awserr.New("NoSuchUpload", awserr.ErrNotFound)
	ErrInvalidPart              = errors.New("InvalidPart")
	ErrInvalidStorageClass      = errors.New("InvalidStorageClass")
	ErrInvalidPartOrder         = errors.New("InvalidPartOrder")
	ErrEmptyParts               = errors.New("InvalidRequest")
	// ErrMpuObjectSizeMismatch is the 400 InvalidRequest documented for x-amz-mp-object-size.
	ErrMpuObjectSizeMismatch = errors.New("InvalidRequest")
	ErrNoCompressor          = errors.New("data is compressed but no compressor available")
	ErrNoBucketPolicy        = errors.New("NoSuchBucketPolicy")
	ErrNoCORSConfig          = errors.New("NoSuchCORSConfiguration")
	ErrNoLifecycleConfig     = errors.New("NoSuchLifecycleConfiguration")
	ErrNoObjectLockConfig    = errors.New("ObjectLockConfigurationNotFoundError")
	// ErrObjectLockNotEnabled is InvalidBucketState: PutObjectLockConfiguration
	// on a bucket not created with x-amz-bucket-object-lock-enabled: true.
	ErrObjectLockNotEnabled = errors.New("InvalidBucketState")
	// ErrObjectLockHeadersIncomplete is returned when lock mode and retain-until date are not sent together.
	ErrObjectLockHeadersIncomplete = errors.New("ObjectLockHeadersIncomplete")
	// ErrRetainUntilNotFuture is returned when the retain-until date is not in the future.
	ErrRetainUntilNotFuture = errors.New("RetainUntilNotFuture")
	// ErrUnknownLockMode is returned when the lock mode is neither GOVERNANCE nor COMPLIANCE.
	ErrUnknownLockMode = errors.New("UnknownLockMode")
	// ErrBucketMissingObjectLock is returned for object lock headers sent to a bucket without object lock.
	ErrBucketMissingObjectLock = errors.New("BucketMissingObjectLock")
	// ErrObjectLockVersioningLocked is InvalidBucketState: versioning can't be suspended on an Object Lock bucket.
	ErrObjectLockVersioningLocked = errors.New("InvalidBucketStateVersioningLocked")
	ErrNoWebsiteConfig            = errors.New("NoSuchWebsiteConfiguration")
	ErrNoEncryptionConfig         = errors.New("ServerSideEncryptionConfigurationNotFoundError")
	ErrObjectLocked               = errors.New(errAccessDenied)
	ErrInvalidObjectState         = errors.New("InvalidObjectState")
	// ErrRetentionPeriodShortened is returned by PutObjectRetention when the
	// proposed retain-until date is earlier than the object's current one and
	// the change isn't an authorized GOVERNANCE bypass. Real S3 never allows
	// this for COMPLIANCE mode, for any principal.
	ErrRetentionPeriodShortened = errors.New("RetentionPeriodShortened")
	// ErrRetentionModeDowngrade is returned by PutObjectRetention when a
	// COMPLIANCE-mode object's retention mode is changed to anything else.
	// Real S3 never allows this, with or without a bypass header.
	ErrRetentionModeDowngrade     = errors.New("RetentionModeDowngrade")
	ErrNoSuchObjectLockConfig     = awserr.New("NoSuchObjectLockConfiguration", awserr.ErrNotFound)
	ErrNoPublicAccessBlock        = errors.New("NoSuchPublicAccessBlockConfiguration")
	ErrNoOwnershipControls        = errors.New("OwnershipControlsNotFoundError")
	ErrNoReplicationConfig        = errors.New("ReplicationConfigurationNotFoundError")
	ErrNoAnalyticsConfig          = errors.New(errNoSuchConfig)
	ErrNoInventoryConfig          = errors.New(errNoSuchConfig)
	ErrNoMetricsConfig            = errors.New(errNoSuchConfig)
	ErrNoIntelligentTieringConfig = errors.New(errNoSuchConfig)
	ErrNoMetadataConfig           = errors.New(errNoSuchConfig)
	ErrNoMetadataTableConfig      = errors.New(errNoSuchConfig)
	ErrNoSuchTagSet               = errors.New("NoSuchTagSet")
	ErrBadChecksum                = errors.New("BadDigest")
	ErrInvalidDigest              = errors.New("InvalidDigest")
	ErrDeleteMarker               = errors.New("DeleteMarker")
	ErrLatestDeleteMarker         = errors.New("LatestDeleteMarker")
	ErrTooManyTags                = errors.New("BadRequest")
	ErrInvalidTag                 = errors.New("InvalidTag")
	ErrCopySelfNoChange           = errors.New("CopySelfNoChange")
	ErrEntityTooSmall             = errors.New("EntityTooSmall")
	ErrAccessDenied               = errors.New(errAccessDenied)
	ErrKeyTooLongError            = errors.New("KeyTooLongError")
	ErrSSECRequired               = errors.New("InvalidRequest")
	// ErrMalformedXML is returned when an XML request body cannot be decoded.
	// The error table maps it to HTTP 400 with code "MalformedXML".
	ErrMalformedXML = errors.New(errMalformedXML)
	// ErrMalformedPolicy is returned when a PutBucketPolicy body is not valid
	// JSON. The error table maps it to HTTP 400 with code "MalformedPolicy",
	// matching real S3.
	ErrMalformedPolicy = errors.New("MalformedPolicy")
	// ErrListObjectsNotSupportedForDirectoryBucket is returned by ListObjects
	// (V1) on a directory bucket: real S3 documents it as "not supported for
	// directory buckets" (s3@v1.111.0 api_op_ListObjects.go:13) -- callers
	// must use ListObjectsV2 instead.
	ErrListObjectsNotSupportedForDirectoryBucket = errors.New(
		"ListObjects is not supported for directory buckets")
	// ErrDirectoryBucketDelimiter is returned by ListObjectsV2 on a directory
	// bucket when Delimiter is set to anything other than "/".
	ErrDirectoryBucketDelimiter = errors.New("directory buckets only support delimiter \"/\"")

	// ErrAnnotationLimitExceeded and the Object Annotations errors below it
	// carry codes verified against s3@v1.106.5 deserializers.go's per-op error
	// switches: PutObjectAnnotation declares AnnotationLimitExceeded,
	// AnnotationNameTooLong, InvalidAnnotationName, InvalidRequest, NoSuchBucket,
	// NoSuchKey, UnsupportedMediaType; GetObjectAnnotation declares NoSuchAnnotation,
	// NoSuchBucket, NoSuchKey; ListObjectAnnotations declares InvalidPrefix,
	// NoSuchBucket, NoSuchKey. DeleteObjectAnnotation's switch declares only
	// NoSuchBucket/NoSuchKey -- deliberately no ErrNoSuchAnnotation there, see
	// DeleteObjectAnnotation in annotations.go.
	ErrAnnotationLimitExceeded        = errors.New("AnnotationLimitExceeded")
	ErrAnnotationNameTooLong          = errors.New("AnnotationNameTooLong")
	ErrInvalidAnnotationName          = errors.New("InvalidAnnotationName")
	ErrNoSuchAnnotation               = awserr.New("NoSuchAnnotation", awserr.ErrNotFound)
	ErrAnnotationUnsupportedMediaType = errors.New("UnsupportedMediaType")
	ErrInvalidAnnotationPrefix        = errors.New("InvalidPrefix")
	// ErrAnnotationSSECNotSupported reuses the "InvalidRequest" code (declared
	// on PutObjectAnnotation's switch) for the documented restriction "Objects
	// encrypted with SSE-C cannot have annotations" (s3@v1.106.5
	// api_op_PutObjectAnnotation.go doc comment).
	ErrAnnotationSSECNotSupported = errors.New("InvalidRequest")
)

type s3ErrorInfo struct {
	code    string
	message string
	status  int
}

type s3ErrorEntry struct {
	err  error
	info s3ErrorInfo
}

// errorTable returns the mapping of typed Go errors to S3 error codes and HTTP statuses.
func errorTable() []s3ErrorEntry {
	table := append(coreErrorTable(), configErrorTable()...)

	table = append(table, objectLockWriteErrorTable()...)

	return append(table, annotationErrorTable()...)
}

// objectLockWriteErrorTable maps the Object Lock write-path errors.
func objectLockWriteErrorTable() []s3ErrorEntry {
	return []s3ErrorEntry{
		{ErrInvalidStorageClass, s3ErrorInfo{
			"InvalidStorageClass",
			"The storage class you specified is not valid",
			http.StatusBadRequest,
		}},
		{ErrObjectLockVersioningLocked, s3ErrorInfo{
			"InvalidBucketState",
			"An Object Lock configuration is present on this bucket, so the versioning state cannot be changed.",
			http.StatusConflict,
		}},
		{ErrObjectLockHeadersIncomplete, s3ErrorInfo{
			errInvalidArgument,
			"x-amz-object-lock-retain-until-date and x-amz-object-lock-mode must both be supplied",
			http.StatusBadRequest,
		}},
		{ErrRetainUntilNotFuture, s3ErrorInfo{
			errInvalidArgument, "The retain until date must be in the future!", http.StatusBadRequest,
		}},
		{ErrUnknownLockMode, s3ErrorInfo{
			errInvalidArgument, "Unknown wormMode directive.", http.StatusBadRequest,
		}},
		{ErrBucketMissingObjectLock, s3ErrorInfo{
			errInvalidRequest, "Bucket is missing Object Lock Configuration", http.StatusBadRequest,
		}},
	}
}

// annotationErrorTable maps the Object Annotations family's typed errors to
// their S3 error codes and HTTP statuses.
func annotationErrorTable() []s3ErrorEntry {
	return []s3ErrorEntry{
		{ErrAnnotationLimitExceeded, s3ErrorInfo{
			"AnnotationLimitExceeded",
			"The request would exceed the maximum number of annotations allowed per object.",
			http.StatusBadRequest,
		}},
		{ErrAnnotationNameTooLong, s3ErrorInfo{
			"AnnotationNameTooLong",
			"The annotation name exceeds 512 bytes.",
			http.StatusBadRequest,
		}},
		{ErrInvalidAnnotationName, s3ErrorInfo{
			"InvalidAnnotationName",
			"The annotation name you provided is invalid.",
			http.StatusBadRequest,
		}},
		{ErrNoSuchAnnotation, s3ErrorInfo{
			"NoSuchAnnotation",
			"The specified annotation does not exist on this object.",
			http.StatusNotFound,
		}},
		{ErrAnnotationUnsupportedMediaType, s3ErrorInfo{
			"UnsupportedMediaType",
			"The annotation payload is not valid UTF-8 encoded text.",
			http.StatusUnsupportedMediaType,
		}},
		{ErrInvalidAnnotationPrefix, s3ErrorInfo{
			"InvalidPrefix",
			"The annotation prefix you provided is invalid.",
			http.StatusBadRequest,
		}},
		{ErrAnnotationSSECNotSupported, s3ErrorInfo{
			errInvalidRequest,
			"Objects encrypted with SSE-C cannot have annotations.",
			http.StatusBadRequest,
		}},
	}
}

func coreErrorTable() []s3ErrorEntry {
	return append(coreErrorTableBucket(), coreErrorTableObject()...)
}

func coreErrorTableBucket() []s3ErrorEntry {
	return []s3ErrorEntry{
		{
			ErrNoSuchBucket,
			s3ErrorInfo{
				"NoSuchBucket",
				"The specified bucket does not exist.",
				http.StatusNotFound,
			},
		},
		{
			ErrNoSuchKey,
			s3ErrorInfo{errNoSuchKey, "The specified key does not exist.", http.StatusNotFound},
		},
		{ErrNoSuchVersion, s3ErrorInfo{
			"NoSuchVersion", "The specified version does not exist.", http.StatusNotFound,
		}},
		{ErrInvalidVersionID, s3ErrorInfo{
			errInvalidArgument, "Invalid version id specified", http.StatusBadRequest,
		}},
		{ErrBucketAlreadyOwnedByYou, s3ErrorInfo{
			"BucketAlreadyOwnedByYou",
			"Your previous request to create the named bucket succeeded and you already own it.",
			http.StatusConflict,
		}},
		{ErrTooManyBuckets, s3ErrorInfo{
			"TooManyBuckets",
			"You have attempted to create more buckets than allowed.",
			http.StatusBadRequest,
		}},
		{ErrBucketAlreadyExists, s3ErrorInfo{
			"BucketAlreadyExists",
			"The requested bucket name is not available.",
			http.StatusConflict,
		}},
		{ErrInvalidBucketName, s3ErrorInfo{
			"InvalidBucketName",
			"The specified bucket is not valid.",
			http.StatusBadRequest,
		}},
		{ErrBucketNotEmpty, s3ErrorInfo{
			"BucketNotEmpty",
			"The bucket you tried to delete is not empty.",
			http.StatusConflict,
		}},
		{ErrNoSuchUpload, s3ErrorInfo{
			"NoSuchUpload",
			"The specified multipart upload does not exist.",
			http.StatusNotFound,
		}},
		{ErrInvalidPart, s3ErrorInfo{
			"InvalidPart",
			"One or more of the specified parts could not be found.",
			http.StatusBadRequest,
		}},
		{ErrInvalidPartOrder, s3ErrorInfo{
			"InvalidPartOrder",
			"The list of parts was not in ascending order. Parts must be ordered by part number.",
			http.StatusBadRequest,
		}},
		{ErrEmptyParts, s3ErrorInfo{
			errInvalidRequest,
			"You must specify at least one part",
			http.StatusBadRequest,
		}},
		{ErrMpuObjectSizeMismatch, s3ErrorInfo{
			errInvalidRequest,
			"The provided x-amz-mp-object-size does not match the size of the assembled object.",
			http.StatusBadRequest,
		}},
		{ErrMalformedXML, s3ErrorInfo{errMalformedXML, errMalformedXMLMsg, http.StatusBadRequest}},
		{
			ErrInvalidContinuationToken,
			s3ErrorInfo{errInvalidArgument, "The continuation token provided is incorrect", http.StatusBadRequest},
		},
		{
			ErrInvalidMaxKeys,
			s3ErrorInfo{
				errInvalidArgument,
				"Argument maxKeys must be an integer between 0 and 2147483647",
				http.StatusBadRequest,
			},
		},
		{
			ErrMetadataTooLarge,
			s3ErrorInfo{
				"MetadataTooLarge",
				"Your metadata headers exceed the maximum allowed metadata size.",
				http.StatusBadRequest,
			},
		},
		{
			ErrInvalidArgument,
			s3ErrorInfo{errInvalidArgument, "Invalid Argument.", http.StatusBadRequest},
		},
		{ErrInvalidWriteOffset, s3ErrorInfo{
			"InvalidWriteOffset",
			"The write offset value that you specified does not match the current object size.",
			http.StatusBadRequest,
		}},
	}
}

func coreErrorTableObject() []s3ErrorEntry {
	return []s3ErrorEntry{
		{ErrMethodNotAllowed, s3ErrorInfo{
			"MethodNotAllowed",
			"The specified method is not allowed against this resource.",
			http.StatusMethodNotAllowed,
		}},
		{ErrNotImplemented, s3ErrorInfo{
			"NotImplemented",
			"A header you provided implies functionality that is not implemented.",
			http.StatusNotImplemented,
		}},
		{ErrListObjectsNotSupportedForDirectoryBucket, s3ErrorInfo{
			"NotImplemented",
			"This operation is not supported for directory buckets. Use ListObjectsV2 instead.",
			http.StatusNotImplemented,
		}},
		{ErrDirectoryBucketDelimiter, s3ErrorInfo{
			errInvalidArgument,
			"Delimiter must be \"/\" for directory buckets.",
			http.StatusBadRequest,
		}},
		{ErrObjectLocked, s3ErrorInfo{errAccessDenied, "Access Denied", http.StatusForbidden}},
		{ErrInvalidObjectState, s3ErrorInfo{
			"InvalidObjectState",
			"The operation is not valid for the object's storage class or lock state.",
			http.StatusConflict,
		}},
		{ErrRetentionPeriodShortened, s3ErrorInfo{
			errAccessDenied,
			"proposed retain-until date shortens an existing retention period" +
				" and governance bypass check failed",
			http.StatusForbidden,
		}},
		{ErrRetentionModeDowngrade, s3ErrorInfo{
			errAccessDenied,
			"The retention mode may not be changed once an object is locked in COMPLIANCE mode.",
			http.StatusForbidden,
		}},
		{ErrBadChecksum, s3ErrorInfo{
			"BadDigest",
			"The Content-MD5 or checksum you specified did not match what we received.",
			http.StatusBadRequest,
		}},
		{ErrDeleteMarker, s3ErrorInfo{
			"MethodNotAllowed",
			"The specified method is not allowed against this resource.",
			http.StatusMethodNotAllowed,
		}},
		{ErrLatestDeleteMarker, s3ErrorInfo{
			errNoSuchKey,
			"The specified key does not exist.",
			http.StatusNotFound,
		}},
		{ErrTooManyTags, s3ErrorInfo{
			"BadRequest",
			"Object tags cannot be greater than 10",
			http.StatusBadRequest,
		}},
		{ErrInvalidTag, s3ErrorInfo{
			"InvalidTag",
			"The TagKey or TagValue you have provided is invalid or too long.",
			http.StatusBadRequest,
		}},
		{ErrCopySelfNoChange, s3ErrorInfo{
			errInvalidRequest,
			"This copy request is illegal because it is trying to copy an object to " +
				"itself without changing the object's metadata, storage class, website " +
				"redirect location or encryption attributes.",
			http.StatusBadRequest,
		}},
		{ErrEntityTooSmall, s3ErrorInfo{
			"EntityTooSmall",
			"Your proposed upload is smaller than the minimum allowed size.",
			http.StatusBadRequest,
		}},
		{ErrAccessDenied, s3ErrorInfo{
			errAccessDenied,
			"Access Denied",
			http.StatusForbidden,
		}},
		{ErrPreconditionFailed, s3ErrorInfo{
			"PreconditionFailed",
			"At least one of the pre-conditions you specified did not hold.",
			http.StatusPreconditionFailed,
		}},
		{ErrKeyTooLongError, s3ErrorInfo{
			"KeyTooLongError",
			"Your key is too long.",
			http.StatusBadRequest,
		}},
		{ErrSSECRequired, s3ErrorInfo{
			errInvalidRequest,
			"The object was stored using a form of Server Side Encryption. " +
				"The correct parameters must be provided to retrieve the object.",
			http.StatusBadRequest,
		}},
	}
}

func configErrorTable() []s3ErrorEntry {
	return []s3ErrorEntry{
		{ErrInvalidDigest, s3ErrorInfo{
			"InvalidDigest",
			"The Content-MD5 you specified was invalid.",
			http.StatusBadRequest,
		}},
		{ErrNoBucketPolicy, s3ErrorInfo{
			"NoSuchBucketPolicy",
			"The bucket policy does not exist",
			http.StatusNotFound,
		}},
		{ErrMalformedPolicy, s3ErrorInfo{
			errMalformedPolicy,
			"Policy has invalid resource",
			http.StatusBadRequest,
		}},
		{ErrNoCORSConfig, s3ErrorInfo{
			"NoSuchCORSConfiguration",
			"The CORS configuration does not exist",
			http.StatusNotFound,
		}},
		{ErrNoLifecycleConfig, s3ErrorInfo{
			"NoSuchLifecycleConfiguration",
			"The lifecycle configuration does not exist",
			http.StatusNotFound,
		}},
		{ErrNoObjectLockConfig, s3ErrorInfo{
			"ObjectLockConfigurationNotFoundError",
			"Object Lock configuration does not exist for this bucket",
			http.StatusNotFound,
		}},
		{ErrObjectLockNotEnabled, s3ErrorInfo{
			"InvalidBucketState",
			"The request is not valid with the current state of the bucket.",
			http.StatusConflict,
		}},
		{ErrNoWebsiteConfig, s3ErrorInfo{
			"NoSuchWebsiteConfiguration",
			"The specified bucket does not have a website configuration",
			http.StatusNotFound,
		}},
		{ErrNoEncryptionConfig, s3ErrorInfo{
			"ServerSideEncryptionConfigurationNotFoundError",
			"The server side encryption configuration was not found",
			http.StatusNotFound,
		}},
		{ErrNoPublicAccessBlock, s3ErrorInfo{
			"NoSuchPublicAccessBlockConfiguration",
			"The public access block configuration was not found",
			http.StatusNotFound,
		}},
		{ErrNoOwnershipControls, s3ErrorInfo{
			"OwnershipControlsNotFoundError",
			"The bucket ownership controls were not found",
			http.StatusNotFound,
		}},
		{ErrNoReplicationConfig, s3ErrorInfo{
			"ReplicationConfigurationNotFoundError",
			"The replication configuration was not found",
			http.StatusNotFound,
		}},
		{ErrNoAnalyticsConfig, s3ErrorInfo{
			errNoSuchConfig,
			"The analytics configuration does not exist",
			http.StatusNotFound,
		}},
		{ErrNoInventoryConfig, s3ErrorInfo{
			errNoSuchConfig,
			"The inventory configuration does not exist",
			http.StatusNotFound,
		}},
		{ErrNoMetricsConfig, s3ErrorInfo{
			errNoSuchConfig,
			"The metrics configuration does not exist",
			http.StatusNotFound,
		}},
		{ErrNoIntelligentTieringConfig, s3ErrorInfo{
			errNoSuchConfig,
			"The intelligent-tiering configuration does not exist",
			http.StatusNotFound,
		}},
		{ErrNoMetadataConfig, s3ErrorInfo{
			errNoSuchConfig,
			"The metadata configuration does not exist",
			http.StatusNotFound,
		}},
		{ErrNoMetadataTableConfig, s3ErrorInfo{
			errNoSuchConfig,
			"The metadata table configuration does not exist",
			http.StatusNotFound,
		}},
		{ErrNoSuchTagSet, s3ErrorInfo{
			"NoSuchTagSet",
			"The TagSet does not exist",
			http.StatusNotFound,
		}},
	}
}

// WriteError translates a typed Go error to an S3 ErrorResponse XML payload.
func WriteError(ctx context.Context, w http.ResponseWriter, r *http.Request, err error) {
	for _, e := range errorTable() {
		if errors.Is(err, e.err) {
			resp := ErrorResponse{Code: e.info.code, Message: e.info.message}
			applyVersionDetail(&resp, err)
			httputils.WriteS3ErrorResponse(ctx, w, r, resp, e.info.status)

			return
		}
	}

	httputils.WriteS3ErrorResponse(ctx, w, r, ErrorResponse{
		Code:    errCodeInternalError,
		Message: "We encountered an internal error. Please try again.",
	}, http.StatusInternalServerError)
}
