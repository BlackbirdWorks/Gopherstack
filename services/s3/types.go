package s3

import (
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
	"github.com/blackbirdworks/gopherstack/pkgs/tags"

	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// NullVersion is the version ID used when versioning is not enabled.
const NullVersion = "null"

// StoredBucket represents an S3 bucket in memory.
//
// Buckets are keyed by Name (globally unique -- CreateBucket enforces this across
// all regions, mirroring real S3's global bucket-namespace). Region never changes
// after creation (S3 has no "move bucket to another region" operation).
type StoredBucket struct {
	CreationDate time.Time                `json:"creationDate"`
	Objects      map[string]*StoredObject `json:"objects,omitempty"`
	mu           *lockmetrics.RWMutex
	// keyIndex is Objects' keys in sorted (UTF-8 binary) order, kept in sync on
	// every insert/delete under mu so ListObjects/ListObjectsV2/
	// ListObjectVersions can binary-search to a prefix/marker start point
	// instead of scanning every key. Derived, never persisted -- see
	// rebuildKeyIndex.
	keyIndex                       keyIndex
	Region                         string                          `json:"region,omitempty"`
	WebsiteConfig                  string                          `json:"websiteConfig,omitempty"`
	PublicAccessBlockConfig        string                          `json:"publicAccessBlockConfig,omitempty"`
	LifecycleConfig                string                          `json:"lifecycleConfig,omitempty"`
	TransitionDefaultMinObjectSize string                          `json:"transitionDefaultMinObjectSize,omitempty"`
	NotificationConfig             string                          `json:"notificationConfig,omitempty"`
	ObjectLockConfig               string                          `json:"objectLockConfig,omitempty"`
	Policy                         string                          `json:"policy,omitempty"`
	EncryptionConfig               string                          `json:"encryptionConfig,omitempty"`
	CORSConfig                     string                          `json:"corsConfig,omitempty"`
	OwnershipControlsConfig        string                          `json:"ownershipControlsConfig,omitempty"`
	LoggingConfig                  string                          `json:"loggingConfig,omitempty"`
	ReplicationConfig              string                          `json:"replicationConfig,omitempty"`
	ObjectLambdaConfig             string                          `json:"objectLambdaConfig,omitempty"`
	ObjectLambdaAccessPoints       []StoredObjectLambdaAccessPoint `json:"objectLambdaAccessPoints,omitempty"`
	AnalyticsConfigs               map[string]string               `json:"analyticsConfigs,omitempty"`
	IntelligentTieringConfigs      map[string]string               `json:"intelligentTieringConfigs,omitempty"`
	InventoryConfigs               map[string]string               `json:"inventoryConfigs,omitempty"`
	MetadataConfig                 string                          `json:"metadataConfig,omitempty"`
	MetadataTableConfig            string                          `json:"metadataTableConfig,omitempty"`
	AbacConfig                     string                          `json:"abacConfig,omitempty"`
	MetadataInventoryTableConfig   string                          `json:"metadataInventoryTableConfig,omitempty"`
	MetadataJournalTableConfig     string                          `json:"metadataJournalTableConfig,omitempty"`
	MetadataAnnotationTableConfig  string                          `json:"metadataAnnotationTableConfig,omitempty"`
	MetricsConfigs                 map[string]string               `json:"metricsConfigs,omitempty"`
	Versioning                     types.BucketVersioningStatus    `json:"versioning,omitempty"`
	// MFADelete is stored as a plain string, not a typed SDK enum, because the
	// real request and response shapes use two DIFFERENT Go types for the same
	// concept (VersioningConfiguration.MFADelete is types.MFADelete;
	// GetBucketVersioningOutput.MFADelete is types.MFADeleteStatus,
	// s3@v1.106.5 api_op_GetBucketVersioning.go/types/enums.go) -- both hold
	// the same "Enabled"/"Disabled" strings on the wire.
	MFADelete           string `json:"mfaDelete,omitempty"`
	Name                string `json:"name"`
	ACL                 string `json:"acl,omitempty"`
	AccelerateStatus    string `json:"accelerateStatus,omitempty"`
	DefaultStorageClass string `json:"defaultStorageClass,omitempty"`
	RequestPaymentPayer string `json:"requestPaymentPayer,omitempty"`
	// OwnerAccountID is the account that called CreateBucket (awsmeta.Account
	// at creation time). Requester-Pays enforcement exempts this account from
	// the x-amz-request-payer header requirement (services/s3/requester_pays.go).
	OwnerAccountID    string      `json:"ownerAccountID,omitempty"`
	Tags              []types.Tag `json:"tags,omitempty"`
	DeletePending     bool        `json:"deletePending,omitempty"`
	IsDirectoryBucket bool        `json:"isDirectoryBucket,omitempty"`
	// ObjectLockEnabled records whether CreateBucket was called with
	// x-amz-bucket-object-lock-enabled: true. Real S3 requires this at bucket
	// creation before PutObjectLockConfiguration will accept a configuration
	// (gopherstack-pzth) -- it cannot be turned on for an existing bucket.
	ObjectLockEnabled bool `json:"objectLockEnabled,omitempty"`
}

// StoredObject represents an S3 object with its version history.
type StoredObject struct {
	Versions        map[string]*StoredObjectVersion `json:"versions,omitempty"`
	mu              *lockmetrics.RWMutex
	Key             string `json:"key"`
	LatestVersionID string `json:"latestVersionID"`
}

// StoredObjectVersion represents a specific version of an S3 object.
type StoredObjectVersion struct {
	RetainUntil   time.Time `json:"retainUntil"`
	RestoreExpiry time.Time `json:"restoreExpiry,omitzero"`
	LastModified  time.Time `json:"lastModified"`
	// Expires is the object's Expires header (PutObject/CopyObject/
	// CreateMultipartUpload, s3@v1.111.0 serializers.go:461,1032,8598), sent as
	// HTTP-date and echoed verbatim by GetObject/HeadObject
	// (deserializers.go:6936,8899). Zero means unset (header omitted).
	Expires                 time.Time                    `json:"expires,omitzero"`
	ChecksumSHA1            *string                      `json:"checksumSHA1,omitempty"`
	Metadata                map[string]string            `json:"metadata,omitempty"`
	Annotations             map[string]*StoredAnnotation `json:"annotations,omitempty"`
	ChecksumCRC64NVME       *string                      `json:"checksumCRC64NVME,omitempty"`
	ChecksumMD5             *string                      `json:"checksumMD5,omitempty"`
	ChecksumSHA512          *string                      `json:"checksumSHA512,omitempty"`
	ChecksumCRC32C          *string                      `json:"checksumCRC32C,omitempty"`
	ChecksumCRC32           *string                      `json:"checksumCRC32,omitempty"`
	ChecksumSHA256          *string                      `json:"checksumSHA256,omitempty"`
	SSEAlgorithm            string                       `json:"sseAlgorithm,omitempty"`
	VersionID               string                       `json:"versionID"`
	ChecksumAlgorithm       types.ChecksumAlgorithm      `json:"checksumAlgorithm,omitempty"`
	ChecksumType            types.ChecksumType           `json:"checksumType,omitempty"`
	SSECKeyMD5              string                       `json:"sseCKeyMD5,omitempty"`
	SSECAlgorithm           string                       `json:"sseCAlgorithm,omitempty"`
	Key                     string                       `json:"key"`
	ETag                    string                       `json:"etag"`
	ContentType             string                       `json:"contentType"`
	ContentEncoding         string                       `json:"contentEncoding,omitempty"`
	ContentDisposition      string                       `json:"contentDisposition,omitempty"`
	CacheControl            string                       `json:"cacheControl,omitempty"`
	ContentLanguage         string                       `json:"contentLanguage,omitempty"`
	WebsiteRedirectLocation string                       `json:"websiteRedirectLocation,omitempty"`
	RetentionMode           string                       `json:"retentionMode,omitempty"`
	StorageClass            string                       `json:"storageClass,omitempty"`
	UploadID                string                       `json:"uploadID,omitempty"`
	ACL                     string                       `json:"acl,omitempty"`
	SSEKMSKeyID             string                       `json:"sseKMSKeyID,omitempty"`
	Parts                   []StoredObjectPart           `json:"parts,omitempty"`
	EncryptionNonce         []byte                       `json:"encryptionNonce,omitempty"`
	Data                    []byte                       `json:"data,omitempty"`
	StorageClassTransitions []StorageClassTransition     `json:"storageClassTransitions,omitempty"`
	EncryptionDEK           []byte                       `json:"encryptionDEK,omitempty"`
	Size                    int64                        `json:"size"`
	IsCompressed            bool                         `json:"isCompressed,omitempty"`
	IsLatest                bool                         `json:"isLatest"`
	Deleted                 bool                         `json:"deleted,omitempty"`
	LegalHold               bool                         `json:"legalHold,omitempty"`
	OngoingRestore          bool                         `json:"ongoingRestore,omitempty"`
}

// StoredObjectPart represents metadata for an individual completed multipart upload part.
type StoredObjectPart struct {
	ChecksumCRC32     *string `json:"checksumCRC32,omitempty"`
	ChecksumCRC32C    *string `json:"checksumCRC32C,omitempty"`
	ChecksumCRC64NVME *string `json:"checksumCRC64NVME,omitempty"`
	ChecksumMD5       *string `json:"checksumMD5,omitempty"`
	ChecksumSHA512    *string `json:"checksumSHA512,omitempty"`
	ChecksumSHA1      *string `json:"checksumSHA1,omitempty"`
	ChecksumSHA256    *string `json:"checksumSHA256,omitempty"`
	PartNumber        int32   `json:"partNumber"`
	Size              int64   `json:"size"`
}

// StoredAnnotation represents a single named annotation attached to an
// object version (PutObjectAnnotation / GetObjectAnnotation / ListObjectAnnotations).
type StoredAnnotation struct {
	LastModified      time.Time               `json:"lastModified"`
	Name              string                  `json:"name"`
	ETag              string                  `json:"etag"`
	ChecksumAlgorithm types.ChecksumAlgorithm `json:"checksumAlgorithm,omitempty"`
	ChecksumCRC32     *string                 `json:"checksumCRC32,omitempty"`
	ChecksumCRC32C    *string                 `json:"checksumCRC32C,omitempty"`
	ChecksumSHA1      *string                 `json:"checksumSHA1,omitempty"`
	ChecksumSHA256    *string                 `json:"checksumSHA256,omitempty"`
	ChecksumCRC64NVME *string                 `json:"checksumCRC64NVME,omitempty"`
	ChecksumMD5       *string                 `json:"checksumMD5,omitempty"`
	ChecksumSHA512    *string                 `json:"checksumSHA512,omitempty"`
	Payload           []byte                  `json:"payload"`
}

// StorageClassTransition records a single storage class change applied by a lifecycle rule.
type StorageClassTransition struct {
	TransitionedAt time.Time `json:"transitionedAt"`
	FromClass      string    `json:"fromClass"`
	ToClass        string    `json:"toClass"`
	RuleID         string    `json:"ruleID,omitempty"`
}

// StoredMultipartUpload represents an ongoing multipart upload session.
type StoredMultipartUpload struct {
	Initiated         time.Time               `json:"initiated"`
	Expires           time.Time               `json:"expires,omitzero"`
	Parts             map[int32]*StoredPart   `json:"parts,omitempty"`
	mu                *lockmetrics.RWMutex    `json:"-"`
	SSE               sseInfo                 `json:"sse"`
	UploadID          string                  `json:"uploadID"`
	ChecksumAlgorithm types.ChecksumAlgorithm `json:"checksumAlgorithm,omitempty"`
	ChecksumType      types.ChecksumType      `json:"checksumType,omitempty"`
	Bucket            string                  `json:"bucket"`
	Key               string                  `json:"key"`
	Tagging           string                  `json:"tagging,omitempty"`
	StorageClass      string                  `json:"storageClass,omitempty"`
	ACL               string                  `json:"acl,omitempty"`
	Headers           multipartObjectHeaders  `json:"headers,omitzero"`
	closed            bool                    `json:"-"`
}

// multipartObjectHeaders are the content headers and user metadata a multipart upload applies to its object.
type multipartObjectHeaders struct {
	Metadata                map[string]string `json:"metadata,omitempty"`
	RetainUntil             time.Time         `json:"retainUntil,omitzero"`
	ObjectLockMode          string            `json:"objectLockMode,omitempty"`
	ContentType             string            `json:"contentType,omitempty"`
	ContentEncoding         string            `json:"contentEncoding,omitempty"`
	ContentDisposition      string            `json:"contentDisposition,omitempty"`
	CacheControl            string            `json:"cacheControl,omitempty"`
	ContentLanguage         string            `json:"contentLanguage,omitempty"`
	WebsiteRedirectLocation string            `json:"websiteRedirectLocation,omitempty"`
	LegalHold               bool              `json:"legalHold,omitempty"`
}

func (h multipartObjectHeaders) applyTo(v *StoredObjectVersion) {
	v.RetentionMode = h.ObjectLockMode
	v.RetainUntil = h.RetainUntil
	v.LegalHold = h.LegalHold
	v.Metadata = h.Metadata
	v.ContentType = h.ContentType
	v.ContentEncoding = h.ContentEncoding
	v.ContentDisposition = h.ContentDisposition
	v.CacheControl = h.CacheControl
	v.ContentLanguage = h.ContentLanguage
	v.WebsiteRedirectLocation = h.WebsiteRedirectLocation
}

// StoredObjectLambdaAccessPoint is an Object Lambda access point whose supporting
// bucket is the StoredBucket holding it; requests addressed to its alias or
// "<name>-<account>" host label invoke LambdaARN instead of reading the bucket.
type StoredObjectLambdaAccessPoint struct {
	Name                     string   `json:"name"`
	AccountID                string   `json:"accountID"`
	Alias                    string   `json:"alias,omitempty"`
	LambdaARN                string   `json:"lambdaARN"`
	Payload                  string   `json:"payload,omitempty"`
	SupportingAccessPointARN string   `json:"supportingAccessPointARN,omitempty"`
	Actions                  []string `json:"actions,omitempty"`
	AllowedFeatures          []string `json:"allowedFeatures,omitempty"`
}

// StoredPart represents a single part of a multipart upload.
type StoredPart struct {
	ETag              string  `json:"etag"`
	ChecksumCRC32     *string `json:"checksumCRC32,omitempty"`
	ChecksumCRC32C    *string `json:"checksumCRC32C,omitempty"`
	ChecksumCRC64NVME *string `json:"checksumCRC64NVME,omitempty"`
	ChecksumMD5       *string `json:"checksumMD5,omitempty"`
	ChecksumSHA512    *string `json:"checksumSHA512,omitempty"`
	ChecksumSHA1      *string `json:"checksumSHA1,omitempty"`
	ChecksumSHA256    *string `json:"checksumSHA256,omitempty"`
	Data              []byte  `json:"data,omitempty"`
	PartNumber        int32   `json:"partNumber"`
	Size              int64   `json:"size"`
}

// ObjectMetadata holds internal metadata for storage operations.
// (Keeping this compatibility type if needed, though mostly replaced by SDK types usage).
type ObjectMetadata struct {
	Tags              *tags.Tags
	UserMetadata      map[string]string
	ContentType       string
	ChecksumAlgorithm string
	ChecksumValue     string
}
