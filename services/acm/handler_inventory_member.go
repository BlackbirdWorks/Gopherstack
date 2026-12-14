package acm

import "context"

type memberCertInput struct {
	CertificateArn string `json:"CertificateArn"`
}

type memberCAInput struct {
	CertificateAuthorityArn string `json:"CertificateAuthorityArn"`
}

type emptyOutput struct{}

func decodeMemberCert(body []byte) (string, error) {
	var in memberCertInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return "", err
	}

	if in.CertificateArn == "" {
		return "", validationErr("CertificateArn is required")
	}

	return in.CertificateArn, nil
}

func decodeMemberCA(body []byte) (string, error) {
	var in memberCAInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return "", err
	}

	if in.CertificateAuthorityArn == "" {
		return "", validationErr("CertificateAuthorityArn is required")
	}

	return in.CertificateAuthorityArn, nil
}

func (h *Handler) jsonDeleteMemberCertificate(ctx context.Context, body []byte) (any, error) {
	arn, err := decodeMemberCert(body)
	if err != nil {
		return nil, err
	}

	if err = h.Backend.DeleteMemberCertificate(ctx, arn); err != nil {
		return nil, err
	}

	return &emptyOutput{}, nil
}

func (h *Handler) jsonRenewMemberCertificate(ctx context.Context, body []byte) (any, error) {
	arn, err := decodeMemberCert(body)
	if err != nil {
		return nil, err
	}

	if err = h.Backend.RenewMemberCertificate(ctx, arn); err != nil {
		return nil, err
	}

	return &emptyOutput{}, nil
}

type revokeMemberCertificateInput struct {
	CertificateArn   string `json:"CertificateArn"`
	RevocationReason string `json:"RevocationReason"`
}

type revokeMemberCertificateOutput struct {
	CertificateArn *string `json:"CertificateArn,omitempty"`
}

func (h *Handler) jsonRevokeMemberCertificate(ctx context.Context, body []byte) (any, error) {
	var in revokeMemberCertificateInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return nil, err
	}

	if in.CertificateArn == "" || in.RevocationReason == "" {
		return nil, validationErr("CertificateArn and RevocationReason are required")
	}

	arn, err := h.Backend.RevokeMemberCertificate(ctx, in.CertificateArn, in.RevocationReason)
	if err != nil {
		return nil, err
	}

	return &revokeMemberCertificateOutput{CertificateArn: &arn}, nil
}

type updateMemberCertificateOptionsInput struct {
	Options *struct {
		Export           string `json:"Export"`
		ValidationMethod string `json:"ValidationMethod"`
	} `json:"Options"`
	CertificateArn string `json:"CertificateArn"`
}

func (h *Handler) jsonUpdateMemberCertificateOptions(ctx context.Context, body []byte) (any, error) {
	var in updateMemberCertificateOptionsInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return nil, err
	}

	if in.CertificateArn == "" || in.Options == nil {
		return nil, validationErr("CertificateArn and Options are required")
	}

	if err := h.Backend.UpdateMemberCertificateOptions(
		ctx,
		in.CertificateArn,
		in.Options.Export,
		in.Options.ValidationMethod,
	); err != nil {
		return nil, err
	}

	return &emptyOutput{}, nil
}

type deleteMemberCAInput struct {
	PermanentDeletionTimeInDays *int32 `json:"PermanentDeletionTimeInDays"`
	CertificateAuthorityArn     string `json:"CertificateAuthorityArn"`
}

func (h *Handler) jsonDeleteMemberCertificateAuthority(ctx context.Context, body []byte) (any, error) {
	var in deleteMemberCAInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return nil, err
	}

	if in.CertificateAuthorityArn == "" {
		return nil, validationErr("CertificateAuthorityArn is required")
	}

	var days int32

	if in.PermanentDeletionTimeInDays != nil {
		days = *in.PermanentDeletionTimeInDays
		if days < 7 || days > 30 {
			return nil, validationErr("PermanentDeletionTimeInDays must be between 7 and 30")
		}
	}

	if err := h.Backend.DeleteMemberCertificateAuthority(ctx, in.CertificateAuthorityArn, days); err != nil {
		return nil, err
	}

	return &emptyOutput{}, nil
}

func (h *Handler) jsonRestoreMemberCertificateAuthority(ctx context.Context, body []byte) (any, error) {
	arn, err := decodeMemberCA(body)
	if err != nil {
		return nil, err
	}

	if err = h.Backend.RestoreMemberCertificateAuthority(ctx, arn); err != nil {
		return nil, err
	}

	return &emptyOutput{}, nil
}

type crlDistributionPointWire struct {
	OmitExtension *bool `json:"OmitExtension"`
}

type crlConfigWire struct {
	Enabled          *bool                     `json:"Enabled"`
	ExpirationInDays *int32                    `json:"ExpirationInDays"`
	CrlDistribution  *crlDistributionPointWire `json:"CrlDistributionPointExtensionConfiguration"`
	CrlType          string                    `json:"CrlType"`
	CustomCname      string                    `json:"CustomCname"`
	CustomPath       string                    `json:"CustomPath"`
	S3ObjectACL      string                    `json:"S3ObjectAcl"`
}

type ocspConfigWire struct {
	Enabled         *bool  `json:"Enabled"`
	OcspCustomCname string `json:"OcspCustomCname"`
}

type revocationConfigWire struct {
	CrlConfiguration  *crlConfigWire  `json:"CrlConfiguration"`
	OcspConfiguration *ocspConfigWire `json:"OcspConfiguration"`
}

type updateMemberCAInput struct {
	RevocationConfiguration *revocationConfigWire `json:"RevocationConfiguration"`
	CertificateAuthorityArn string                `json:"CertificateAuthorityArn"`
	Status                  string                `json:"Status"`
}

func (r *revocationConfigWire) toRevocation() *CARevocation {
	if r == nil {
		return nil
	}

	out := &CARevocation{}

	if c := r.CrlConfiguration; c != nil {
		out.CrlEnabled, out.CrlCustomCname, out.CrlCustomPath = c.Enabled, c.CustomCname, c.CustomPath
		out.CrlType, out.CrlS3ObjectACL = c.CrlType, c.S3ObjectACL

		if c.ExpirationInDays != nil {
			out.CrlExpiryDays = *c.ExpirationInDays
		}

		if c.CrlDistribution != nil && c.CrlDistribution.OmitExtension != nil {
			out.CrlOmitExtension = *c.CrlDistribution.OmitExtension
		}
	}

	if o := r.OcspConfiguration; o != nil {
		out.OcspEnabled, out.OcspCustomCname = o.Enabled, o.OcspCustomCname
	}

	return out
}

func (h *Handler) jsonUpdateMemberCertificateAuthority(ctx context.Context, body []byte) (any, error) {
	var in updateMemberCAInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return nil, err
	}

	if in.CertificateAuthorityArn == "" {
		return nil, validationErr("CertificateAuthorityArn is required")
	}

	if err := h.Backend.UpdateMemberCertificateAuthority(
		ctx, in.CertificateAuthorityArn, in.Status, in.RevocationConfiguration.toRevocation(),
	); err != nil {
		return nil, err
	}

	return &emptyOutput{}, nil
}

type revokeMemberIssuedInput struct {
	CertificateAuthorityArn string `json:"CertificateAuthorityArn"`
	CertificateSerial       string `json:"CertificateSerial"`
	RevocationReason        string `json:"RevocationReason"`
}

func (h *Handler) jsonRevokeMemberIssuedCertificate(ctx context.Context, body []byte) (any, error) {
	var in revokeMemberIssuedInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return nil, err
	}

	if in.CertificateAuthorityArn == "" || in.CertificateSerial == "" || in.RevocationReason == "" {
		return nil, validationErr("CertificateAuthorityArn, CertificateSerial and RevocationReason are required")
	}

	if err := h.Backend.RevokeMemberIssuedCertificate(
		ctx,
		in.CertificateAuthorityArn,
		in.CertificateSerial,
		in.RevocationReason,
	); err != nil {
		return nil, err
	}

	return &emptyOutput{}, nil
}
