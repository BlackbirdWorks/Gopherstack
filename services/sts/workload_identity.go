package sts

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

const (
	attestationMaxLen       = 2048
	attestationKeyMaxLen    = 128
	contextDefaultSeconds   = 60
	contextMinSeconds       = 60
	contextMaxSeconds       = 300
	ctxSessionMinSeconds    = 900
	ctxSessionMaxSeconds    = 43200
	workloadIdentifierMax   = 256
	assertionRandomBytes    = 24
	assertionPrefix         = "wic1."
	workloadSchemeSPIFFE    = "SPIFFE"
	workloadScopeOrg        = "ORGANIZATION"
	signerStatusActive      = "ACTIVE"
	attestationConditionKey = "aws:workloadattestation/aws/"
	actionIssueWorkloadCtx  = "sts:IssueWorkloadIdentityContext"
	workloadProviderMarker  = ":workload-identity-provider/"
	serviceDomainSuffix     = ".amazonaws.com"
	condKeySourceAccount    = "aws:sourceaccount"
	condKeySourceArn        = "aws:sourcearn"
)

var (
	attestationKeyRE = regexp.MustCompile(`^[A-Za-z0-9_.:-]+$`)
	patternVarRE     = regexp.MustCompile(`\$\{([^{}]*)\}`)
)

// WorkloadIdentity is the identity a role session carries when it was assumed with a workload identity context.
type WorkloadIdentity struct {
	Subject     string `json:"subject"`
	ProviderArn string `json:"provider_arn"`
	TemplateArn string `json:"template_arn"`
}

// WorkloadContext is an issued, not yet expired workload identity context.
type WorkloadContext struct {
	Expiration        time.Time `json:"expiration"`
	SessionExpiration time.Time `json:"session_expiration,omitzero"`
	Assertion         string    `json:"assertion"`
	Subject           string    `json:"subject"`
	ProviderArn       string    `json:"provider_arn"`
	TemplateArn       string    `json:"template_arn"`
	Audience          string    `json:"audience"`
	SourceAccount     string    `json:"source_account"`
	SourceArn         string    `json:"source_arn"`
	TargetRoleArn     string    `json:"target_role_arn"`
}

// WorkloadSigner is an X.509 signer of a workload identity provider.
type WorkloadSigner struct {
	AccountID              string
	CertificateAuthorityID string
	Status                 string
}

// WorkloadJWTKey is the public key of a JWT signer of a workload identity provider.
type WorkloadJWTKey struct {
	SigningAlgorithm string
	KeyAlgorithm     string
	PublicKeyDER     []byte
}

// WorkloadProvider is the part of an IAM workload identity provider that STS needs.
type WorkloadProvider struct {
	Arn            string
	OwnerAccountID string
	Scheme         string
	Domain         string
	ResourceScope  string
	X509Signers    []WorkloadSigner
}

// WorkloadTemplate is the part of an IAM workload identity template that STS needs.
type WorkloadTemplate struct {
	Arn               string
	OwnerAccountID    string
	ProviderArn       string
	PathPattern       string
	PathPrefix        string
	AttestationPolicy string
	ResourceScope     string
}

// WorkloadIdentityLookup resolves workload identity providers and templates; a missing one yields ErrWorkloadNotFound.
type WorkloadIdentityLookup interface {
	WorkloadProvider(arn string) (*WorkloadProvider, error)
	WorkloadTemplate(arn string) (*WorkloadTemplate, error)
	WorkloadJWTKeys(providerArn string) ([]WorkloadJWTKey, error)
}

// CertificateIssuer issues X.509-SVIDs from the Private CA of a provider signer.
type CertificateIssuer interface {
	// IssueWorkloadCertificate signs csrPEM with the CA in region; ErrWorkloadCANotFound when none exists there.
	IssueWorkloadCertificate(
		ctx context.Context, region string, signer WorkloadSigner, csrPEM, spiffeID string,
		notBefore, notAfter time.Time,
	) (certPEM, chainPEM string, err error)
	// WorkloadCAChain returns the PEM chain of the signer's CA, leaf first.
	WorkloadCAChain(ctx context.Context, region string, signer WorkloadSigner) (string, error)
}

// SetWorkloadIdentityLookup wires the source of workload identity providers and templates.
func (b *InMemoryBackend) SetWorkloadIdentityLookup(l WorkloadIdentityLookup) {
	b.mu.Lock("SetWorkloadIdentityLookup")
	defer b.mu.Unlock()

	b.workloadLookup = l
}

// SetCertificateIssuer wires the Private CA that signs X.509-SVIDs.
func (b *InMemoryBackend) SetCertificateIssuer(c CertificateIssuer) {
	b.mu.Lock("SetCertificateIssuer")
	defer b.mu.Unlock()

	b.certIssuer = c
}

func workloadContextKey(c *WorkloadContext) string { return c.Assertion }

// IssueWorkloadIdentityContextInput carries the request and the calling service's identity.
type IssueWorkloadIdentityContextInput struct {
	DurationSeconds             *int32
	SessionDurationSeconds      *int32
	AttestationDocument         string
	TargetRoleArn               string
	WorkloadIdentityTemplateArn string
	SourceAccount               string
	SourceArn                   string
}

// servicePrincipalOf maps the service in an ARN to its service principal.
func servicePrincipalOf(arnStr string) string {
	parts := strings.SplitN(arnStr, ":", arnComponentCount)
	if len(parts) < arnComponentCount || parts[0] != arnPrefix || parts[2] == "" {
		return ""
	}

	return parts[2] + serviceDomainSuffix
}

func attestationError(reason, format string, args ...any) error {
	return fmt.Errorf("%w: %s: %s", ErrInvalidAttestationDocument, reason, fmt.Sprintf(format, args...))
}

// parseAttestation decodes the attestation document into its string members, in document order.
func parseAttestation(doc string) ([]string, map[string]string, error) {
	if len(doc) > attestationMaxLen {
		return nil, nil, attestationError("tooLarge", "document exceeds %d characters", attestationMaxLen)
	}

	dec := jsontext.NewDecoder(bytes.NewReader([]byte(doc)))

	if tok, tokErr := dec.ReadToken(); tokErr != nil || tok.Kind() != '{' {
		return nil, nil, attestationError("cannotParse", "document must be one JSON object")
	}

	var keys []string

	values := map[string]string{}

	for dec.PeekKind() != '}' {
		nameTok, nameErr := dec.ReadToken()
		if nameErr != nil {
			return nil, nil, attestationError("cannotParse", "document must be one JSON object")
		}

		key := nameTok.String()
		if len(key) > attestationKeyMaxLen || !attestationKeyRE.MatchString(key) {
			return nil, nil, attestationError("invalidKey", "key %q is not valid", key)
		}

		if _, dup := values[key]; dup {
			return nil, nil, attestationError("duplicateKey", "key %q appears twice", key)
		}

		valTok, valErr := dec.ReadToken()
		if valErr != nil {
			return nil, nil, attestationError("cannotParse", "document must be one JSON object")
		}

		if valTok.Kind() != '"' || !printableNonEmpty(valTok.String()) {
			return nil, nil, attestationError("invalidValue", "value of %q must be a non-empty printable string", key)
		}

		values[key] = valTok.String()
		keys = append(keys, key)
	}

	_, _ = dec.ReadToken()

	if _, tailErr := dec.ReadToken(); tailErr != io.EOF {
		return nil, nil, attestationError("cannotParse", "document must be one JSON object")
	}

	if len(keys) == 0 {
		return nil, nil, attestationError("cannotParse", "document needs at least one key")
	}

	return keys, values, nil
}

func printableNonEmpty(s string) bool {
	if s == "" {
		return false
	}

	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
	}

	return true
}

// renderWorkloadSubject renders the workload identifier of a template from the attested values.
func renderWorkloadSubject(
	p *WorkloadProvider,
	t *WorkloadTemplate,
	keys []string,
	values map[string]string,
) (string, error) {
	used := map[string]bool{}
	bad := false

	rendered := patternVarRE.ReplaceAllStringFunc(t.PathPattern, func(m string) string {
		name := m[2 : len(m)-1]
		v, ok := values[name]

		if !ok {
			bad = true

			return m
		}

		used[name] = true

		return v
	})

	if bad {
		return "", attestationError(
			"unresolvedTemplateVariable",
			"the template names an attestation key the document lacks",
		)
	}

	for _, k := range keys {
		if !used[k] {
			return "", attestationError("unexpectedAttestation", "key %q is not used by the template", k)
		}
	}

	if strings.Contains(rendered, "${") || strings.Contains(rendered, "//") {
		return "", fmt.Errorf(
			"%w: unrenderableTemplate: %q does not render",
			ErrInvalidWorkloadIdentityConfiguration,
			t.PathPattern,
		)
	}

	path := strings.Trim(strings.Trim(t.PathPrefix, "/")+"/"+strings.Trim(rendered, "/"), "/")
	subject := path

	if p.Scheme == workloadSchemeSPIFFE {
		subject = "spiffe://" + p.Domain + "/" + path
	}

	if len(subject) > workloadIdentifierMax {
		return "", fmt.Errorf("%w: identifierTooLarge: the identifier exceeds %d characters",
			ErrInvalidWorkloadIdentityConfiguration, workloadIdentifierMax)
	}

	return subject, nil
}

func ctxDuration(v *int32, def, lo, hi int32, name string) (int32, error) {
	if v == nil {
		return def, nil
	}

	if *v < lo || *v > hi {
		return 0, fmt.Errorf("%w: %s must be between %d and %d", ErrInvalidDuration, name, lo, hi)
	}

	return *v, nil
}

func (b *InMemoryBackend) lookups() (WorkloadIdentityLookup, RoleLookup) {
	b.mu.RLock("lookups")
	defer b.mu.RUnlock()

	return b.workloadLookup, b.roleLookup
}

func checkContextCaller(in *IssueWorkloadIdentityContextInput) (string, error) {
	if in.WorkloadIdentityTemplateArn == "" {
		return "", fmt.Errorf("%w: WorkloadIdentityTemplateArn is required", ErrValidation)
	}

	if in.TargetRoleArn != "" {
		if err := validateRoleArn(in.TargetRoleArn); err != nil {
			return "", err
		}
	}

	servicePrincipal := servicePrincipalOf(in.SourceArn)
	if servicePrincipal == "" || !accountIDRe.MatchString(in.SourceAccount) {
		return "", fmt.Errorf("%w: the calling service must name its source account and source ARN", ErrAccessDenied)
	}

	return servicePrincipal, nil
}

func contextDurations(in *IssueWorkloadIdentityContextInput) (int32, int32, error) {
	duration, err := ctxDuration(
		in.DurationSeconds, contextDefaultSeconds, contextMinSeconds, contextMaxSeconds, "DurationSeconds")
	if err != nil {
		return 0, 0, err
	}

	if in.SessionDurationSeconds == nil {
		return duration, 0, nil
	}

	sessionSeconds, err := ctxDuration(
		in.SessionDurationSeconds, 0, ctxSessionMinSeconds, ctxSessionMaxSeconds, "SessionDurationSeconds")

	return duration, sessionSeconds, err
}

// IssueWorkloadIdentityContext issues a context the calling service redeems through AssumeRole.
func (b *InMemoryBackend) IssueWorkloadIdentityContext(
	in *IssueWorkloadIdentityContextInput,
) (*IssueWorkloadIdentityContextResponse, error) {
	duration, sessionSeconds, err := contextDurations(in)
	if err != nil {
		return nil, err
	}

	servicePrincipal, err := checkContextCaller(in)
	if err != nil {
		return nil, err
	}

	keys, values, err := parseAttestation(in.AttestationDocument)
	if err != nil {
		return nil, err
	}

	wl, roles := b.lookups()
	if wl == nil {
		return nil, fmt.Errorf("%w: workload identity is not available", ErrAccessDenied)
	}

	tpl, err := wl.WorkloadTemplate(in.WorkloadIdentityTemplateArn)
	if err != nil {
		return nil, fmt.Errorf("%w: the workload identity template does not exist", ErrAccessDenied)
	}

	if tpl.ResourceScope != workloadScopeOrg && tpl.OwnerAccountID != in.SourceAccount {
		return nil, fmt.Errorf("%w: the source account does not own the template", ErrAccessDenied)
	}

	if err = b.checkAttestationPolicy(tpl, servicePrincipal, in, values); err != nil {
		return nil, err
	}

	prov, err := wl.WorkloadProvider(tpl.ProviderArn)
	if err != nil {
		return nil, attestationError("providerNotFound", "provider %s does not exist", tpl.ProviderArn)
	}

	subject, err := renderWorkloadSubject(prov, tpl, keys, values)
	if err != nil {
		return nil, err
	}

	rec, err := b.buildWorkloadContext(in, tpl, subject, servicePrincipal, roles, duration, sessionSeconds)
	if err != nil {
		return nil, err
	}

	return workloadContextResponse(rec, prov.Arn), nil
}

func (b *InMemoryBackend) checkAttestationPolicy(
	tpl *WorkloadTemplate, servicePrincipal string, in *IssueWorkloadIdentityContextInput, values map[string]string,
) error {
	if tpl.AttestationPolicy == "" {
		return fmt.Errorf("%w: the template has no attestation policy", ErrAccessDenied)
	}

	cond := map[string]string{
		condKeySourceAccount: in.SourceAccount,
		condKeySourceArn:     in.SourceArn,
	}
	for k, v := range values {
		cond[attestationConditionKey+strings.ToLower(k)] = v
	}

	if err := evaluateAssumeRoleTrust(tpl.AttestationPolicy, trustEval{
		action:           actionIssueWorkloadCtx,
		servicePrincipal: servicePrincipal,
		strictConditions: true,
		conditionCtx:     cond,
	}); err != nil {
		return fmt.Errorf("%w: the attestation policy does not allow the request", ErrAccessDenied)
	}

	return nil
}

func (b *InMemoryBackend) buildWorkloadContext(
	in *IssueWorkloadIdentityContextInput, tpl *WorkloadTemplate, subject, servicePrincipal string,
	roles RoleLookup, duration, sessionSeconds int32,
) (*WorkloadContext, error) {
	now := time.Now().UTC()
	rec := &WorkloadContext{
		Subject: subject, ProviderArn: tpl.ProviderArn, TemplateArn: tpl.Arn,
		Audience: servicePrincipal, SourceAccount: in.SourceAccount, SourceArn: in.SourceArn,
	}

	if in.TargetRoleArn == "" {
		return rec, nil
	}

	owner := tpl.OwnerAccountID
	if tpl.ResourceScope == workloadScopeOrg {
		owner = in.SourceAccount
	}

	parts := strings.SplitN(in.TargetRoleArn, ":", arnComponentCount)
	if parts[4] != owner {
		return nil, fmt.Errorf("%w: the role is not in the account that owns the template", ErrAccessDenied)
	}

	if roles != nil {
		if meta, _ := roles.GetRoleByArn(in.TargetRoleArn); meta == nil {
			return nil, fmt.Errorf("%w: role %s does not exist", ErrAccessDenied, in.TargetRoleArn)
		}
	}

	raw := make([]byte, assertionRandomBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, fmt.Errorf("generate context assertion: %w", err)
	}

	rec.Assertion = assertionPrefix + base64.RawURLEncoding.EncodeToString(raw)
	rec.TargetRoleArn = in.TargetRoleArn
	rec.Expiration = now.Add(time.Duration(duration) * time.Second)

	if sessionSeconds > 0 {
		rec.SessionExpiration = now.Add(time.Duration(sessionSeconds) * time.Second)
	}

	b.mu.Lock("IssueWorkloadIdentityContext")
	defer b.mu.Unlock()

	b.pruneWorkloadContextsLocked(now)
	b.workloadContexts.Put(rec)

	return rec, nil
}

func (b *InMemoryBackend) pruneWorkloadContextsLocked(now time.Time) {
	var expired []string

	b.workloadContexts.Range(func(c *WorkloadContext) bool {
		if !now.Before(c.Expiration) {
			expired = append(expired, c.Assertion)
		}

		return true
	})

	for _, k := range expired {
		b.workloadContexts.Delete(k)
	}
}

func workloadContextResponse(rec *WorkloadContext, providerArn string) *IssueWorkloadIdentityContextResponse {
	res := IssueWorkloadIdentityContextResult{
		ProvidedContext: WorkloadProvidedContext{ProviderArn: providerArn, ContextAssertion: rec.Assertion},
		Subject:         rec.Subject,
	}

	if rec.Assertion != "" {
		res.Audience = rec.Audience
		res.Expiration = rec.Expiration.Format(time.RFC3339)
	}

	if !rec.SessionExpiration.IsZero() {
		res.SessionExpiration = rec.SessionExpiration.Format(time.RFC3339)
	}

	return &IssueWorkloadIdentityContextResponse{
		Xmlns: STSNamespace, Result: res, ResponseMetadata: ResponseMetadata{RequestID: uuid.NewString()},
	}
}

// workloadRedemption is the outcome of redeeming a workload identity context.
type workloadRedemption struct {
	identity   *WorkloadIdentity
	sessionEnd time.Time
}

// redeemWorkloadContext validates the workload identity context in input, if it carries one.
func (b *InMemoryBackend) redeemWorkloadContext(input *AssumeRoleInput) (*workloadRedemption, bool, error) {
	var pc *ProvidedContext

	for i := range input.ProvidedContexts {
		if strings.Contains(input.ProvidedContexts[i].ProviderArn, workloadProviderMarker) {
			pc = &input.ProvidedContexts[i]

			break
		}
	}

	if pc == nil {
		return nil, false, nil
	}

	if len(input.ProvidedContexts) != 1 {
		return nil, false, fmt.Errorf(
			"%w: a workload identity context must be the only provided context",
			ErrInvalidContextAssertion,
		)
	}

	b.mu.RLock("redeemWorkloadContext")
	rec, ok := b.workloadContexts.Get(pc.ContextAssertion)

	var c WorkloadContext
	if ok {
		c = *rec
	}

	b.mu.RUnlock()

	servicePrincipal := redeemingService(input)

	switch {
	case !ok, !time.Now().Before(c.Expiration), c.ProviderArn != pc.ProviderArn:
		return nil, false, fmt.Errorf("%w: the context assertion is unknown or expired", ErrInvalidContextAssertion)
	case c.Audience != servicePrincipal, c.SourceAccount != input.SourceAccount, c.SourceArn != input.SourceArn:
		return nil, false, fmt.Errorf(
			"%w: the context assertion was issued to another service or source",
			ErrInvalidContextAssertion,
		)
	case c.TargetRoleArn != input.RoleArn:
		return nil, false, fmt.Errorf("%w: the context assertion is for another role", ErrInvalidContextAssertion)
	}

	return &workloadRedemption{
		identity:   &WorkloadIdentity{Subject: c.Subject, ProviderArn: c.ProviderArn, TemplateArn: c.TemplateArn},
		sessionEnd: c.SessionExpiration,
	}, true, nil
}

// prepareWorkloadRedemption redeems a workload identity context in input and applies it to the assume-role request.
func (b *InMemoryBackend) prepareWorkloadRedemption(input *AssumeRoleInput) error {
	red, found, err := b.redeemWorkloadContext(input)
	if err != nil || !found {
		return err
	}

	if meta := b.lookupRoleMeta(input.RoleArn); meta != nil && meta.TrustPolicy != "" {
		b.mu.RLock("prepareWorkloadRedemption")
		strict := b.strictConditions
		b.mu.RUnlock()

		if err = evaluateAssumeRoleTrust(meta.TrustPolicy, trustEval{
			action: actionAssumeRole, servicePrincipal: redeemingService(input), strictConditions: strict,
			conditionCtx: map[string]string{
				condKeySourceAccount: input.SourceAccount, condKeySourceArn: input.SourceArn,
			},
		}); err != nil {
			return err
		}
	}

	input.redeemed = red

	return nil
}

// capSessionDuration shortens duration so the session ends no later than the redeemed context allows.
func capSessionDuration(input *AssumeRoleInput, duration int32) int32 {
	if input.redeemed == nil || input.redeemed.sessionEnd.IsZero() {
		return duration
	}

	remaining := int32(time.Until(input.redeemed.sessionEnd).Seconds())

	return max(min(duration, remaining), 1)
}

func redeemingService(input *AssumeRoleInput) string {
	if input.ServicePrincipal != "" {
		return input.ServicePrincipal
	}

	return servicePrincipalOf(input.SourceArn)
}
