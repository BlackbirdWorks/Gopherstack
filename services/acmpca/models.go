package acmpca

import (
	"crypto/ecdsa"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

// regionContextKey is the context key under which the per-request AWS region is stored.
type regionContextKey struct{}

const (
	caStatusCreating           = "CREATING"
	caStatusActive             = "ACTIVE"
	caStatusDisabled           = "DISABLED"
	caStatusDeleted            = "DELETED"
	caStatusExpired            = "EXPIRED"
	caStatusPendingCertificate = "PENDING_CERTIFICATE"
	caTypePRoot                = "ROOT"
	caTypeSubordinate          = "SUBORDINATE"
	defaultMaxItems            = 100
	certStatusActive           = "ACTIVE"
	certStatusRevoked          = "REVOKED"
	defaultKeyAlgorithm        = "EC_prime256v1"
	defaultSignAlgorithm       = "SHA256WITHECDSA"
	caResourceIDPrefix         = "certificate-authority/"
	certResourceIDPrefix       = "certificate/"
	reportResourcePrefix       = "audit-report/"
	auditReportStatus          = "SUCCESS"
	auditReportStatusCreating  = "CREATING"
	auditReportFormatCSV       = "CSV"
	auditReportFormatJSON      = "JSON"
	actionGetCertificate       = "GetCertificate"
	actionIssueCertificate     = "IssueCertificate"
	actionListPermissions      = "ListPermissions"
	// acmServicePrincipal is the only valid CreatePermission Principal per
	// aws-sdk-go-v2's CreatePermissionInput.Principal doc comment.
	acmServicePrincipal          = "acm.amazonaws.com"
	permanentDeletionMinDays     = int32(7)
	permanentDeletionMaxDays     = int32(30)
	defaultPermanentDeletionDays = int32(30)

	// serialBitLen is the number of bits for a random serial number.
	serialBitLen = 128
)

const (
	revocationReasonUnspecified   = "UNSPECIFIED"
	revocationReasonKeyCompromise = "KEY_COMPROMISE"
	revocationReasonCACompromise  = "CERTIFICATE_AUTHORITY_COMPROMISE"
	revocationReasonAffiliation   = "AFFILIATION_CHANGED"
	revocationReasonSuperseded    = "SUPERSEDED"
	revocationReasonCessation     = "CESSATION_OF_OPERATION"
	revocationReasonPrivWithdrawn = "PRIVILEGE_WITHDRAWN"
	revocationReasonAACompromise  = "A_A_COMPROMISE"
)

// KeyStorageSecurityStandard values, mirroring types.KeyStorageSecurityStandard.
const (
	keyStorageStandardFips2 = "FIPS_140_2_LEVEL_2_OR_HIGHER"
	keyStorageStandardFips3 = "FIPS_140_2_LEVEL_3_OR_HIGHER"
	keyStorageStandardCCPC1 = "CCPC_LEVEL_1_OR_HIGHER"
)

// CertificateAuthorityUsageMode values, mirroring types.CertificateAuthorityUsageMode.
const (
	usageModeGeneralPurpose        = "GENERAL_PURPOSE"
	usageModeShortLivedCertificate = "SHORT_LIVED_CERTIFICATE"
	usageModeServiceAffiliated     = "SERVICE_AFFILIATED"
	// shortLivedCertMaxValidityDays is the real API's documented validity cap
	// for certificates issued by a SHORT_LIVED_CERTIFICATE-usage-mode CA.
	shortLivedCertMaxValidityDays = 7
)

// CrlType values, mirroring types.CrlType.
const (
	crlTypeComplete    = "COMPLETE"
	crlTypePartitioned = "PARTITIONED"
)

// crlExpirationMinDays/crlExpirationMaxDays are CrlConfiguration.ExpirationInDays's
// documented Valid Range (API_CrlConfiguration.html: "Minimum value of 1.
// Maximum value of 5000.").
const (
	crlExpirationMinDays = 1
	crlExpirationMaxDays = 5000
)

// S3ObjectACL values, mirroring types.S3ObjectAcl.
const (
	s3ObjectACLPublicRead  = "PUBLIC_READ"
	s3ObjectACLBucketOwner = "BUCKET_OWNER_FULL_CONTROL"
)

// ResourceOwner values, mirroring types.ResourceOwner.
const (
	resourceOwnerSelf          = "SELF"
	resourceOwnerOtherAccounts = "OTHER_ACCOUNTS"
)

// CertificateAuthoritySubject holds the subject fields for a Certificate Authority.
type CertificateAuthoritySubject struct {
	CommonName                 string                          `json:"CommonName,omitempty"`
	Country                    string                          `json:"Country,omitempty"`
	Organization               string                          `json:"Organization,omitempty"`
	OrganizationalUnit         string                          `json:"OrganizationalUnit,omitempty"`
	State                      string                          `json:"State,omitempty"`
	Locality                   string                          `json:"Locality,omitempty"`
	SerialNumber               string                          `json:"SerialNumber,omitempty"`
	DistinguishedNameQualifier string                          `json:"DistinguishedNameQualifier,omitempty"`
	GenerationQualifier        string                          `json:"GenerationQualifier,omitempty"`
	GivenName                  string                          `json:"GivenName,omitempty"`
	Initials                   string                          `json:"Initials,omitempty"`
	Pseudonym                  string                          `json:"Pseudonym,omitempty"`
	Surname                    string                          `json:"Surname,omitempty"`
	Title                      string                          `json:"Title,omitempty"`
	CustomAttributes           []APIPassthroughCustomAttribute `json:"CustomAttributes,omitempty"`
}

// CertificateAuthorityConfiguration holds the configuration for a Certificate Authority.
type CertificateAuthorityConfiguration struct {
	CsrExtensions    *CsrExtensions              `json:"CsrExtensions,omitempty"`
	KeyAlgorithm     string                      `json:"KeyAlgorithm"`
	SigningAlgorithm string                      `json:"SigningAlgorithm"`
	Subject          CertificateAuthoritySubject `json:"Subject"`
}

// CsrExtensions mirrors aws-sdk-go-v2 types.CsrExtensions.
type CsrExtensions struct {
	KeyUsage                 *APIPassthroughKeyUsage `json:"KeyUsage,omitempty"`
	SubjectInformationAccess []AccessDescription     `json:"SubjectInformationAccess,omitempty"`
}

// AccessDescription mirrors aws-sdk-go-v2 types.AccessDescription; exactly one
// of AccessMethodType and CustomObjectIdentifier is set.
type AccessDescription struct {
	AccessMethodType       string            `json:"AccessMethodType,omitempty"`
	CustomObjectIdentifier string            `json:"CustomObjectIdentifier,omitempty"`
	AccessLocation         APIPassthroughSAN `json:"AccessLocation"`
}

// CrlConfiguration mirrors aws-sdk-go-v2 types.CrlConfiguration: certificate
// revocation list settings for a CA. CrlDistributionPointExtensionConfiguration
// is flattened into OmitExtension (its only field).
type CrlConfiguration struct {
	CustomCname      string `json:"customCname,omitempty"`
	CustomPath       string `json:"customPath,omitempty"`
	S3BucketName     string `json:"s3BucketName,omitempty"`
	S3ObjectACL      string `json:"s3ObjectAcl,omitempty"`
	CrlType          string `json:"crlType,omitempty"`
	ExpirationInDays int32  `json:"expirationInDays,omitempty"`
	Enabled          bool   `json:"enabled"`
	OmitExtension    bool   `json:"omitExtension,omitempty"`
}

// OcspConfiguration mirrors aws-sdk-go-v2 types.OcspConfiguration: Online
// Certificate Status Protocol settings for a CA.
type OcspConfiguration struct {
	OcspCustomCname string `json:"ocspCustomCname,omitempty"`
	Enabled         bool   `json:"enabled"`
}

// RevocationConfiguration mirrors aws-sdk-go-v2 types.RevocationConfiguration:
// the combined CRL/OCSP configuration reported by DescribeCertificateAuthority
// and accepted by CreateCertificateAuthority/UpdateCertificateAuthority.
type RevocationConfiguration struct {
	CrlConfiguration  *CrlConfiguration  `json:"crlConfiguration,omitempty"`
	OcspConfiguration *OcspConfiguration `json:"ocspConfiguration,omitempty"`
}

// APIPassthroughSubject overrides the CSR-derived certificate subject with
// explicit X.500 attributes, mirroring every field of aws-sdk-go-v2
// types.ASN1Subject. The exotic RDN types (DistinguishedNameQualifier,
// GenerationQualifier, GivenName, Initials, Pseudonym, Surname, Title,
// CustomAttributes) are carried through pkix.Name.ExtraNames -- see
// apiPassthroughSubjectToPKIX in crypto.go -- using the RFC 5280 Appendix
// A.1 / RFC 4519 OIDs (pseudonym 2.5.4.65, generationQualifier 2.5.4.44,
// dnQualifier 2.5.4.46, title 2.5.4.12, initials 2.5.4.43, givenName
// 2.5.4.42, surname 2.5.4.4).
type APIPassthroughSubject struct {
	CommonName                 string
	Country                    string
	Organization               string
	OrganizationalUnit         string
	State                      string
	Locality                   string
	SerialNumber               string
	DistinguishedNameQualifier string
	GenerationQualifier        string
	GivenName                  string
	Initials                   string
	Pseudonym                  string
	Surname                    string
	Title                      string
	CustomAttributes           []APIPassthroughCustomAttribute
}

// APIPassthroughCustomAttribute mirrors aws-sdk-go-v2 types.CustomAttribute:
// an arbitrary X.500 relative distinguished name identified by OID.
type APIPassthroughCustomAttribute struct {
	ObjectIdentifier string
	Value            string
}

// APIPassthroughKeyUsage mirrors aws-sdk-go-v2 types.KeyUsage.
type APIPassthroughKeyUsage struct {
	DigitalSignature bool
	NonRepudiation   bool
	KeyEncipherment  bool
	DataEncipherment bool
	KeyAgreement     bool
	KeyCertSign      bool
	CRLSign          bool
	EncipherOnly     bool
	DecipherOnly     bool
}

// APIPassthroughExtendedKeyUsage mirrors aws-sdk-go-v2 types.ExtendedKeyUsage:
// exactly one of Type (a standard ExtendedKeyUsageType) or ObjectIdentifier
// (a custom OID) is set.
type APIPassthroughExtendedKeyUsage struct {
	Type             string
	ObjectIdentifier string
}

// APIPassthroughSAN mirrors aws-sdk-go-v2 types.GeneralName: exactly one
// field is set per RFC 5280's GeneralName CHOICE (enforced by
// decodeGeneralName in handler_certificates.go, which also enforces the
// SDK's documented "Providing more than one option results in an
// InvalidArgsException" rule). DnsName/IpAddress/Rfc822Name/
// UniformResourceIdentifier map directly to x509.Certificate's standard SAN
// fields when no exotic variant is present in the same request; OtherName,
// DirectoryName, EdiPartyName, and RegisteredId require a hand-built
// subjectAltName extension -- see applySubjectAlternativeNames in crypto.go.
type APIPassthroughSAN struct {
	OtherName                 *APIPassthroughOtherName
	DirectoryName             *APIPassthroughSubject
	EdiPartyName              *APIPassthroughEdiPartyName
	DNSName                   string
	IPAddress                 string
	EmailAddress              string
	UniformResourceIdentifier string
	RegisteredID              string
}

// APIPassthroughOtherName mirrors aws-sdk-go-v2 types.OtherName: an
// arbitrary-OID GeneralName variant (OtherName ::= SEQUENCE { type-id OBJECT
// IDENTIFIER, value [0] EXPLICIT ANY DEFINED BY type-id }, RFC 5280 §4.2.1.6).
// Neither the SDK doc comment nor RFC 5280 fixes an ASN.1 type for the
// type-id-defined value; gopherstack encodes it as a UTF8String -- a design
// choice, not a verified SDK/RFC fact.
type APIPassthroughOtherName struct {
	TypeID string
	Value  string
}

// APIPassthroughEdiPartyName mirrors aws-sdk-go-v2 types.EdiPartyName
// (EDIPartyName ::= SEQUENCE { nameAssigner [0] DirectoryString OPTIONAL,
// partyName [1] DirectoryString }, RFC 5280 §4.2.1.6). Both fields are
// EXPLICITly tagged: DirectoryString is itself a CHOICE, and X.680 forbids
// IMPLICIT tagging of a CHOICE type even under this module's default
// IMPLICIT tagging environment.
type APIPassthroughEdiPartyName struct {
	PartyName    string
	NameAssigner string
}

// APIPassthroughCustomExtension mirrors aws-sdk-go-v2 types.CustomExtension: an
// arbitrary X.509 extension identified by OID, carrying an already-DER-encoded
// value the caller supplies verbatim (base64 on the wire).
type APIPassthroughCustomExtension struct {
	ObjectIdentifier string
	ValueBase64      string
	Critical         bool
}

// APIPassthroughExtensions mirrors aws-sdk-go-v2 types.Extensions.
type APIPassthroughExtensions struct {
	KeyUsage                *APIPassthroughKeyUsage
	CertificatePolicies     []APIPassthroughPolicyInformation
	ExtendedKeyUsage        []APIPassthroughExtendedKeyUsage
	SubjectAlternativeNames []APIPassthroughSAN
	CustomExtensions        []APIPassthroughCustomExtension
}

// APIPassthroughPolicyInformation mirrors aws-sdk-go-v2 types.PolicyInformation:
// the X.509 certificatePolicies extension (RFC 5280 §4.2.1.4, OID 2.5.29.32).
type APIPassthroughPolicyInformation struct {
	CertPolicyID string
	Qualifiers   []APIPassthroughPolicyQualifier
}

// APIPassthroughPolicyQualifier mirrors aws-sdk-go-v2 types.Qualifier. Amazon
// Web Services Private CA supports only the certification practice statement
// (CPS) qualifier -- types.PolicyQualifierId's only enum value is "CPS"
// (verified via acmpca/types/enums.go).
type APIPassthroughPolicyQualifier struct {
	CPSURI string
}

// APIPassthrough mirrors aws-sdk-go-v2 types.APIPassthrough: the subject and
// X.509 extension overrides IssueCertificate applies when the request's
// TemplateArn selects an APIPassthrough/APICSRPassthrough template variant
// (see decodeAPIPassthrough in handler_certificates.go for that gating).
type APIPassthrough struct {
	Subject    *APIPassthroughSubject
	Extensions *APIPassthroughExtensions
}

// idempotencyRecord is a cached (resourceARN, expiry) pair for a single
// idempotency token, scoped by region+operation+token (see idempotencyCacheKey).
// Real AWS recognizes repeated CreateCertificateAuthority/IssueCertificate calls
// bearing the same IdempotencyToken within a 5-minute window as one logical
// request and returns the original resource's ARN instead of creating a
// duplicate.
type idempotencyRecord struct {
	expiresAt   time.Time
	resourceARN string
}

// CertificateAuthority represents an ACM PCA Certificate Authority.
type CertificateAuthority struct {
	CreatedAt time.Time `json:"createdAt"`
	NotBefore time.Time `json:"notBefore"`
	NotAfter  time.Time `json:"notAfter"`
	// RestorableUntil is the end of the restoration window while the CA is
	// DELETED (see DeleteCertificateAuthority); zero once the CA is not DELETED.
	RestorableUntil time.Time `json:"restorableUntil"`
	// LastStateChangeAt is updated on every operation that changes Status or
	// the CA's certificate material (Create, Import, self-sign-activate,
	// Update, Delete, Restore), mirroring types.CertificateAuthority's
	// LastStateChangeAt field.
	LastStateChangeAt time.Time `json:"lastStateChangeAt"`
	privKey           *ecdsa.PrivateKey
	// RevocationConfiguration holds the CRL/OCSP settings accepted by
	// CreateCertificateAuthority/UpdateCertificateAuthority; nil means "not
	// configured" (DescribeCertificateAuthority omits the field entirely, as
	// the real SDK does for a nil *types.RevocationConfiguration).
	RevocationConfiguration *RevocationConfiguration `json:"revocationConfiguration,omitempty"`
	ARN                     string                   `json:"arn"`
	OwnerAccount            string                   `json:"ownerAccount"`
	Type                    string                   `json:"type"`
	Status                  string                   `json:"status"`
	// KeyStorageSecurityStandard mirrors types.KeyStorageSecurityStandard;
	// defaults to FIPS_140_2_LEVEL_3_OR_HIGHER, matching the real API's default.
	KeyStorageSecurityStandard string `json:"keyStorageSecurityStandard,omitempty"`
	// UsageMode mirrors types.CertificateAuthorityUsageMode; defaults to
	// GENERAL_PURPOSE. When SHORT_LIVED_CERTIFICATE, IssueCertificate enforces
	// the real API's 7-day validity cap for certificates issued by this CA.
	UsageMode string `json:"usageMode,omitempty"`
	// ServiceAffiliationCode is the affiliated AWS service of a SERVICE_AFFILIATED CA.
	ServiceAffiliationCode string `json:"serviceAffiliationCode,omitempty"`
	// MultiRegionType is PRIMARY once a CA has replicas and REPLICA on a replica.
	MultiRegionType string `json:"multiRegionType,omitempty"`
	// PrimaryARN is the primary CA's ARN, set on replicas only.
	PrimaryARN       string `json:"primaryArn,omitempty"`
	Serial           string `json:"serial,omitempty"`
	CertificateBody  string `json:"certificateBody,omitempty"`
	CertificateChain string `json:"certificateChain,omitempty"`
	CSR              string `json:"csr,omitempty"`
	// region is the store.Table composite-key qualifier (see regionKey); it is
	// unexported so it is never marshaled by a plain json.Marshal(CertificateAuthority)
	// and is instead carried through persistence via caDTO (see persistence.go).
	region                            string
	CertificateAuthorityConfiguration CertificateAuthorityConfiguration `json:"certificateAuthorityConfiguration"`
}

// IssuedCertificate represents a certificate issued by an ACM PCA Certificate Authority.
type IssuedCertificate struct {
	IssuedAt         time.Time  `json:"issuedAt"`
	NotBefore        time.Time  `json:"notBefore"`
	NotAfter         time.Time  `json:"notAfter"`
	RevokedAt        *time.Time `json:"revokedAt,omitempty"`
	ARN              string     `json:"arn"`
	CAARN            string     `json:"caArn"`
	Status           string     `json:"status"`
	Serial           string     `json:"serial"`
	CertBody         string     `json:"certBody"`
	RevocationReason string     `json:"revocationReason,omitempty"`
	// region is the store.Table composite-key qualifier (see regionKey); carried
	// through persistence via regionalDTO (see persistence.go).
	region string
}

// Permission represents an ACM PCA permission granted on a certificate authority.
type Permission struct {
	CreatedAt               time.Time `json:"createdAt"`
	CertificateAuthorityArn string    `json:"certificateAuthorityArn"`
	Policy                  string    `json:"policy,omitempty"`
	Principal               string    `json:"principal"`
	SourceAccount           string    `json:"sourceAccount,omitempty"`
	// region is the store.Table composite-key qualifier (see regionKey); carried
	// through persistence via regionalDTO (see persistence.go).
	region  string
	Actions []string `json:"actions"`
}

// AuditReport represents an ACM PCA audit report generated for a certificate authority.
type AuditReport struct {
	CreatedAt               time.Time `json:"createdAt"`
	AuditReportID           string    `json:"auditReportId"`
	CertificateAuthorityArn string    `json:"certificateAuthorityArn"`
	S3BucketName            string    `json:"s3BucketName"`
	S3Key                   string    `json:"s3Key"`
	Status                  string    `json:"status"`
	// region is the store.Table composite-key qualifier (see regionKey); carried
	// through persistence via regionalDTO (see persistence.go).
	region string
}

// InMemoryBackend is the in-memory store for ACM PCA resources.
//
// The CA/certificate/permission/audit-report collections below were
// previously nested by region (outer key = region, e.g.
// map[string]map[string]*CertificateAuthority) so that same-ARN-shaped
// resources in different regions were fully isolated. Phase 3.3 of the
// datalayer refactor replaces each of those with a flat *store.Table, keyed
// by the composite "region|id" string (see regionKey), with a companion
// *store.Index grouping certs/permissions by (region, CA ARN) for the
// CA-scoped list operations -- the same region-qualified-table pattern
// services/emr/services/neptune/services/mwaa use. certsByCASerial (a
// derived, rebuilt-on-Restore lookup of bare strings with no identity of
// their own) and policies (a bare string value with no identity struct) are
// deliberately NOT converted to store.Table: store.Table requires a *V value
// with its own identity, which neither has; they remain plain region-nested
// maps.
type InMemoryBackend struct {
	cas             *store.Table[CertificateAuthority]
	casByRegion     *store.Index[CertificateAuthority]
	certs           *store.Table[IssuedCertificate]
	certsByCA       *store.Index[IssuedCertificate]
	certsByCASerial map[string]map[string]string // region → caARN+"#"+serial → certARN
	permissions     *store.Table[Permission]
	permissionsByCA *store.Index[Permission]
	auditReports    *store.Table[AuditReport]
	associations    *store.Table[CAAssociation]
	policies        map[string]map[string]string
	// idempotency caches CreateCertificateAuthority/IssueCertificate
	// IdempotencyToken -> resourceARN for a 5-minute window (see
	// idempotencyRecord). Deliberately NOT persisted through Snapshot/Restore:
	// it is a short-lived request-dedup cache, not durable resource state, and
	// a restored backend starting with an empty cache is indistinguishable
	// from one where every outstanding token has already expired.
	idempotency map[string]idempotencyRecord
	registry    *store.Registry
	mu          *lockmetrics.RWMutex
	accountID   string
	region      string
	// auditReportDelay keeps new audit reports in CREATING for this long.
	auditReportDelay time.Duration
}
