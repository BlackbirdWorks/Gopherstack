package iam

import "time"

// Workload identity enum values (iam@v1.71.0 types/enums.go).
const (
	wiSchemeNone         = "NONE"
	wiSchemeSpiffe       = "SPIFFE"
	wiScopeAccount       = "ACCOUNT"
	wiScopeOrganization  = "ORGANIZATION"
	wiSignerTypeX509     = "X509"
	wiSignerTypeJWT      = "JWT"
	wiStatusInTransition = "IN_TRANSITION"
	wiStatusActive       = "ACTIVE"
	wiStatusValidating   = "VALIDATING"
	wiStatusInactive     = "INACTIVE"
	wiStatusSucceeded    = "SUCCEEDED"

	stoppedByDisable = "disabled"
	stoppedByCancel  = "cancelled"
	stoppedByRotate  = "rotated"
)

// WorkloadIdentitySigner is one outbound signer entry of a workload identity provider.
type WorkloadIdentitySigner struct {
	StartSigningTime        time.Time  `json:"startSigningTime"`
	EndSigningTime          *time.Time `json:"endSigningTime,omitempty"`
	DiscoveryExpirationTime *time.Time `json:"discoveryExpirationTime,omitempty"`
	AccountID               string     `json:"accountId,omitempty"`
	CertificateAuthorityID  string     `json:"certificateAuthorityId,omitempty"`
	SigningAlgorithm        string     `json:"signingAlgorithm,omitempty"`
	KeyAlgorithm            string     `json:"keyAlgorithm,omitempty"`
	StoppedBy               string     `json:"stoppedBy,omitempty"`
	PrivateKeyPKCS8         []byte     `json:"privateKeyPkcs8,omitempty"`
	PublicKeyDER            []byte     `json:"publicKeyDer,omitempty"`
}

// WorkloadIdentityProvider is an IAM workload identity provider.
type WorkloadIdentityProvider struct {
	CreateDate             time.Time                `json:"createDate"`
	Tags                   map[string]string        `json:"tags,omitempty"`
	Arn                    string                   `json:"arn"`
	ProviderID             string                   `json:"providerId"`
	ProviderName           string                   `json:"providerName"`
	Scheme                 string                   `json:"scheme"`
	ResourceScope          string                   `json:"resourceScope"`
	Description            string                   `json:"description,omitempty"`
	WorkloadIdentityDomain string                   `json:"workloadIdentityDomain,omitempty"`
	ResourcePolicy         string                   `json:"resourcePolicy,omitempty"`
	JWTSigners             []WorkloadIdentitySigner `json:"jwtSigners,omitempty"`
	X509Signers            []WorkloadIdentitySigner `json:"x509Signers,omitempty"`
}

// WorkloadIdentityTemplate is an IAM workload identity template.
type WorkloadIdentityTemplate struct {
	CreateDate           time.Time         `json:"createDate"`
	Tags                 map[string]string `json:"tags,omitempty"`
	Arn                  string            `json:"arn"`
	TemplateID           string            `json:"templateId"`
	Name                 string            `json:"name"`
	PathPattern          string            `json:"pathPattern"`
	PathPrefix           string            `json:"pathPrefix,omitempty"`
	ResourceScope        string            `json:"resourceScope"`
	ProviderArn          string            `json:"providerArn"`
	Description          string            `json:"description,omitempty"`
	AttestationPolicy    string            `json:"attestationPolicy,omitempty"`
	TemplateDefinitionID string            `json:"templateDefinitionArn,omitempty"`
}

// WorkloadIdentityDeletion records a provider deletion so its status can be read for 24 hours.
type WorkloadIdentityDeletion struct {
	CreatedAt   time.Time `json:"createdAt"`
	TaskID      string    `json:"taskId"`
	ProviderArn string    `json:"providerArn"`
}

// WorkloadIdentityTemplateDefinition is a service-owned template definition that
// CreateWorkloadIdentityTemplate renders in template definition mode.
type WorkloadIdentityTemplateDefinition struct {
	Arn               string   `json:"arn"`
	Name              string   `json:"name"`
	ProviderArn       string   `json:"providerArn"`
	PathPattern       string   `json:"pathPattern"`
	PathPrefix        string   `json:"pathPrefix,omitempty"`
	Description       string   `json:"description,omitempty"`
	AttestationPolicy string   `json:"attestationPolicy,omitempty"`
	ResourceScope     string   `json:"resourceScope,omitempty"`
	Parameters        []string `json:"parameters,omitempty"`
}

// WorkloadIdentitySignerView is a signer with its status computed from its times.
type WorkloadIdentitySignerView struct {
	SignerType string
	Status     string
	WorkloadIdentitySigner
}

// WorkloadIdentityProviderDetail is a provider with its non-retired X.509 signers' computed status.
type WorkloadIdentityProviderDetail struct {
	WorkloadIdentityProvider
	ActiveX509 []WorkloadIdentitySignerView
}

// CreateWorkloadIdentityProviderInput carries CreateWorkloadIdentityProvider's parameters.
type CreateWorkloadIdentityProviderInput struct {
	Tags                   map[string]string
	ProviderName           string
	Scheme                 string
	Description            string
	ResourceScope          string
	WorkloadIdentityDomain string
}

// CreateWorkloadIdentityTemplateInput carries CreateWorkloadIdentityTemplate's parameters.
type CreateWorkloadIdentityTemplateInput struct {
	Tags                 map[string]string
	ReplacementValues    map[string][]string
	Name                 string
	PathPattern          string
	PathPrefix           string
	ResourceScope        string
	ProviderArn          string
	Description          string
	AttestationPolicy    string
	TemplateDefinitionID string
}

// OrganizationInfo describes the organization an account belongs to.
type OrganizationInfo struct {
	ID                       string
	ManagementAccountID      string
	FeatureSet               string
	DelegatedAdminAccountIDs []string
	IAMTrustedAccess         bool
}

// OrganizationDirectory resolves the organization IAM operates under.
type OrganizationDirectory interface {
	IAMOrganization() (OrganizationInfo, bool)
}
