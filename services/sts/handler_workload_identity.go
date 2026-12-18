package sts

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/blackbirdworks/gopherstack/pkgs/awsmeta"
)

const (
	headerSourceAccount = "X-Amz-Source-Account"
	headerSourceArn     = "X-Amz-Source-Arn"
)

// parseOptionalInt32 sets *dst to the parsed form value and leaves it nil when the parameter is absent.
func parseOptionalInt32(r *http.Request, name string, dst **int32) error {
	raw := r.FormValue(name)
	if raw == "" {
		return nil
	}

	v, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return fmt.Errorf("%w: %s must be an integer", ErrInvalidDuration, name)
	}

	n := int32(v)
	*dst = &n

	return nil
}

func (h *Handler) dispatchWorkloadAction(ctx context.Context, action string, r *http.Request) (any, error) {
	switch action {
	case opGetCertificate:
		return h.dispatchGetCertificate(ctx, r)
	case opGetTrustBundles:
		return h.Backend.GetTrustBundles(ctx, r.FormValue("ProviderArn"), callerAccount(ctx), requestRegion(ctx))
	default:
		return h.dispatchIssueWorkloadIdentityContext(r)
	}
}

func requestRegion(ctx context.Context) string {
	if region := awsmeta.Region(ctx); region != "" {
		return region
	}

	return defaultSTSRegion
}

func callerAccount(ctx context.Context) string {
	if account, ok := awsmeta.CallerAccount(ctx); ok {
		return account
	}

	return awsmeta.Account(ctx)
}

func (h *Handler) dispatchGetCertificate(ctx context.Context, r *http.Request) (*GetCertificateResponse, error) {
	var maxDuration *int32
	if err := parseOptionalInt32(r, "MaxDurationSeconds", &maxDuration); err != nil {
		return nil, err
	}

	input := &GetCertificateInput{
		CSR: r.FormValue("CertificateSigningRequest"), MaxDurationSeconds: maxDuration, Region: requestRegion(ctx),
	}

	if key := extractAccessKeyFromAuth(r); key != "" {
		input.CallerSession = h.Backend.LookupSession(key, r.Header.Get("X-Amz-Security-Token"))
	}

	return h.Backend.GetCertificate(ctx, input)
}

func (h *Handler) dispatchIssueWorkloadIdentityContext(r *http.Request) (*IssueWorkloadIdentityContextResponse, error) {
	var duration, sessionDuration *int32

	if err := parseOptionalInt32(r, "DurationSeconds", &duration); err != nil {
		return nil, err
	}

	if err := parseOptionalInt32(r, "SessionDurationSeconds", &sessionDuration); err != nil {
		return nil, err
	}

	return h.Backend.IssueWorkloadIdentityContext(&IssueWorkloadIdentityContextInput{
		AttestationDocument:         r.FormValue("AttestationDocument"),
		DurationSeconds:             duration,
		SessionDurationSeconds:      sessionDuration,
		TargetRoleArn:               r.FormValue("TargetRoleArn"),
		WorkloadIdentityTemplateArn: r.FormValue("WorkloadIdentityTemplateArn"),
		SourceAccount:               r.Header.Get(headerSourceAccount),
		SourceArn:                   r.Header.Get(headerSourceArn),
	})
}
