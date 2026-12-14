package iam

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

// WorkloadIdentityBackend is the workload identity and organization-level resource surface of the IAM store.
type WorkloadIdentityBackend interface {
	CreateWorkloadIdentityProvider(in CreateWorkloadIdentityProviderInput) (*WorkloadIdentityProviderDetail, error)
	GetWorkloadIdentityProvider(providerArn string) (*WorkloadIdentityProviderDetail, error)
	ListWorkloadIdentityProviders(scope, marker string, maxItems int) (page.Page[WorkloadIdentityProvider], error)
	DeleteWorkloadIdentityProvider(providerArn string) (string, error)
	GetWorkloadIdentityProviderDeletionStatus(taskID string) (providerArn, status string, err error)
	PutWorkloadIdentityProviderResourcePolicy(providerArn, doc string) error
	GetWorkloadIdentityProviderResourcePolicy(providerArn string) (string, error)
	DeleteWorkloadIdentityProviderResourcePolicy(providerArn string) error
	TagWorkloadIdentityProvider(providerArn string, tags map[string]string) error
	UntagWorkloadIdentityProvider(providerArn string, keys []string) error
	ListWorkloadIdentityProviderTags(providerArn string) (map[string]string, error)

	CreateWorkloadIdentityProviderOutboundSigner(
		ctx context.Context, providerArn string, k WorkloadIdentitySignerKey, delayHours *int32) error
	UpdateWorkloadIdentityProviderOutboundSigner(
		providerArn string, k WorkloadIdentitySignerKey, delayHours *int32) error
	DeleteWorkloadIdentityProviderOutboundSigner(providerArn string, k WorkloadIdentitySignerKey) error
	DisableWorkloadIdentityProviderOutboundSigner(providerArn, signerType string) error
	EnableWorkloadIdentityProviderOutboundSigner(providerArn, signerType string, delayHours *int32) error
	ListWorkloadIdentityProviderOutboundSigners(
		providerArn, marker string, maxItems int) (page.Page[WorkloadIdentitySignerView], error)

	CreateWorkloadIdentityTemplate(in CreateWorkloadIdentityTemplateInput) (*WorkloadIdentityTemplate, error)
	GetWorkloadIdentityTemplate(tplArn string) (*WorkloadIdentityTemplate, error)
	ListWorkloadIdentityTemplates(
		providerArn, filter, scope, marker string, maxItems int) (page.Page[WorkloadIdentityTemplate], error)
	DeleteWorkloadIdentityTemplate(tplArn string) error
	PutWorkloadIdentityTemplateAttestationPolicy(tplArn, policy string) error
	GetWorkloadIdentityTemplateAttestationPolicy(tplArn string) (string, error)
	DeleteWorkloadIdentityTemplateAttestationPolicy(tplArn string) error
	TagWorkloadIdentityTemplate(tplArn string, tags map[string]string) error
	UntagWorkloadIdentityTemplate(tplArn string, keys []string) error
	ListWorkloadIdentityTemplateTags(tplArn string) (map[string]string, error)

	EnableOrganizationLevelResources() (OrganizationFeatures, error)
	DisableOrganizationLevelResources() (OrganizationFeatures, error)
}
