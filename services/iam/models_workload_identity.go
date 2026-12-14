package iam

import (
	"encoding/xml"

	svcTags "github.com/blackbirdworks/gopherstack/pkgs/tags"
)

// wiEnvelope is the awsQuery response envelope: <ActionResponse><ActionResult/><ResponseMetadata/></ActionResponse>.
// Result is omitted for operations whose output has no members.
type wiEnvelope struct {
	XMLName          xml.Name
	Result           any              `xml:",omitempty"`
	Xmlns            string           `xml:"xmlns,attr"`
	ResponseMetadata ResponseMetadata `xml:"ResponseMetadata"`
}

func newWIEnvelope(action, reqID string, result any) *wiEnvelope {
	return &wiEnvelope{
		XMLName:          xml.Name{Local: action + "Response"},
		Xmlns:            iamXMLNS,
		Result:           result,
		ResponseMetadata: ResponseMetadata{RequestID: reqID},
	}
}

// wiEmptyResult is the empty result element the SDK requires for outputs that
// are modelled but carry no members.
type wiEmptyResult struct{ XMLName xml.Name }

type wiJWTConfigXML struct {
	KeyAlgorithm string `xml:"KeyAlgorithm"`
}

type wiPrivateCAXML struct {
	AccountID              string `xml:"AccountId"`
	CertificateAuthorityID string `xml:"CertificateAuthorityId"`
}

type wiJWTSignerXML struct {
	Configuration    wiJWTConfigXML `xml:"Configuration"`
	SigningAlgorithm string         `xml:"SigningAlgorithm"`
	StartSigningTime string         `xml:"StartSigningTime"`
}

type wiX509SignerXML struct {
	Configuration           wiPrivateCAXML `xml:"Configuration"`
	DiscoveryExpirationTime string         `xml:"DiscoveryExpirationTime,omitempty"`
	EndSigningTime          string         `xml:"EndSigningTime,omitempty"`
	StartSigningTime        string         `xml:"StartSigningTime"`
	Status                  string         `xml:"Status"`
}

type wiOutboundSignersXML struct {
	BundleEndpointURL string            `xml:"BundleEndpointUrl,omitempty"`
	OidcIssuerURI     string            `xml:"OidcIssuerUri,omitempty"`
	Jwt               []wiJWTSignerXML  `xml:"Jwt>member"`
	X509              []wiX509SignerXML `xml:"X509>member"`
}

type wiProviderResult struct {
	OutboundSigners        *wiOutboundSignersXML `xml:"OutboundSigners"`
	XMLName                xml.Name
	Arn                    string       `xml:"Arn"`
	CreateDate             string       `xml:"CreateDate"`
	ProviderID             string       `xml:"ProviderId"`
	ProviderName           string       `xml:"ProviderName"`
	ResourceScope          string       `xml:"ResourceScope"`
	Scheme                 string       `xml:"Scheme"`
	Description            string       `xml:"Description,omitempty"`
	WorkloadIdentityDomain string       `xml:"WorkloadIdentityDomain,omitempty"`
	Tags                   []svcTags.KV `xml:"Tags>member,omitempty"`
}

type wiProviderEntryXML struct {
	Arn                    string `xml:"Arn"`
	CreateDate             string `xml:"CreateDate"`
	ProviderID             string `xml:"ProviderId"`
	ProviderName           string `xml:"ProviderName"`
	ResourceScope          string `xml:"ResourceScope"`
	Scheme                 string `xml:"Scheme"`
	Description            string `xml:"Description,omitempty"`
	WorkloadIdentityDomain string `xml:"WorkloadIdentityDomain,omitempty"`
}

type wiProviderListResult struct {
	XMLName     xml.Name
	Marker      string               `xml:"Marker,omitempty"`
	Providers   []wiProviderEntryXML `xml:"WorkloadIdentityProviders>member"`
	IsTruncated bool                 `xml:"IsTruncated"`
}

type wiDeleteProviderResult struct {
	XMLName        xml.Name
	DeletionTaskID string `xml:"DeletionTaskId"`
}

type wiDeletionStatusResult struct {
	XMLName     xml.Name
	Status      string `xml:"Status"`
	ProviderArn string `xml:"WorkloadIdentityProviderArn"`
}

type wiSignerUnionXML struct {
	X509 *wiPrivateCAXML `xml:"X509,omitempty"`
	Jwt  *wiJWTConfigXML `xml:"Jwt,omitempty"`
}

type wiSignerSummaryXML struct {
	SignerType              string           `xml:"SignerType"`
	StartSigningTime        string           `xml:"StartSigningTime"`
	Configuration           wiSignerUnionXML `xml:"Configuration"`
	DiscoveryExpirationTime string           `xml:"DiscoveryExpirationTime,omitempty"`
	EndSigningTime          string           `xml:"EndSigningTime,omitempty"`
	SigningAlgorithm        string           `xml:"SigningAlgorithm,omitempty"`
	Status                  string           `xml:"Status,omitempty"`
}

type wiSignerListResult struct {
	XMLName     xml.Name
	Marker      string               `xml:"Marker,omitempty"`
	Signers     []wiSignerSummaryXML `xml:"OutboundSigners>member"`
	IsTruncated bool                 `xml:"IsTruncated"`
}

type wiDeleteSignerResult struct {
	XMLName        xml.Name
	OutboundSigner wiSignerUnionXML `xml:"OutboundSigner"`
	Status         string           `xml:"Status"`
	ProviderArn    string           `xml:"WorkloadIdentityProviderArn"`
}

type wiPolicyResult struct {
	XMLName        xml.Name
	Arn            string `xml:"Arn"`
	PolicyDocument string `xml:"PolicyDocument"`
}

type wiTemplateResult struct {
	XMLName           xml.Name
	Arn               string       `xml:"Arn"`
	CreateDate        string       `xml:"CreateDate"`
	Name              string       `xml:"Name"`
	PathPattern       string       `xml:"PathPattern"`
	ResourceScope     string       `xml:"ResourceScope"`
	TemplateID        string       `xml:"TemplateId"`
	ProviderArn       string       `xml:"WorkloadIdentityProviderArn"`
	AttestationPolicy string       `xml:"AttestationPolicy,omitempty"`
	Description       string       `xml:"Description,omitempty"`
	PathPrefix        string       `xml:"PathPrefix,omitempty"`
	Tags              []svcTags.KV `xml:"Tags>member,omitempty"`
}

type wiTemplateEntryXML struct {
	Arn           string `xml:"Arn"`
	CreateDate    string `xml:"CreateDate"`
	Name          string `xml:"Name"`
	PathPattern   string `xml:"PathPattern"`
	ResourceScope string `xml:"ResourceScope"`
	ProviderArn   string `xml:"WorkloadIdentityProviderArn"`
	Description   string `xml:"Description,omitempty"`
	PathPrefix    string `xml:"PathPrefix,omitempty"`
}

type wiTemplateListResult struct {
	XMLName     xml.Name
	Marker      string               `xml:"Marker,omitempty"`
	Templates   []wiTemplateEntryXML `xml:"WorkloadIdentityTemplates>member"`
	IsTruncated bool                 `xml:"IsTruncated"`
}

type wiDeleteTemplateResult struct {
	XMLName     xml.Name
	Status      string `xml:"Status"`
	TemplateArn string `xml:"WorkloadIdentityTemplateArn"`
}

type wiAttestationResult struct {
	XMLName           xml.Name
	AttestationPolicy string `xml:"AttestationPolicy"`
	TemplateArn       string `xml:"WorkloadIdentityTemplateArn"`
}

type wiOrgFeaturesResult struct {
	XMLName         xml.Name
	OrganizationID  string   `xml:"OrganizationId,omitempty"`
	EnabledFeatures []string `xml:"EnabledFeatures>member"`
}
