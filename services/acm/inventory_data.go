package acm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	rankCritical      = 5
	rankHigh          = 4
	rankMedium        = 3
	rankLow           = 2
	rankInformational = 1
	bitsP256          = 256
	bitsP384          = 384
	bitsP521          = 521
	bitsRSA1024       = 1024
	bitsRSA2048       = 2048
	bitsRSA3072       = 3072
	bitsRSA4096       = 4096
	relatedWithCA     = 2

	findingExpiringSoon      = "EXPIRING_SOON"
	findingRenewalOverdue    = "ACM_RENEWAL_OVERDUE"
	findingNoValid           = "NO_VALID_CERTIFICATE"
	findingNoUsage           = "NO_USAGE_EVIDENCE"
	findingExpiredInUse      = "EXPIRED_CERTIFICATE_IN_USE"
	healthHealthy            = "HEALTHY"
	healthNotApplicable      = "NOT_APPLICABLE"
	relatedACMCertificate    = "ACM_CERTIFICATE"
	relatedPCAAuthority      = "PCA_CERTIFICATE_AUTHORITY"
	issuanceAmazon           = "AMAZON_ISSUED"
	issuancePrivateCA        = "PRIVATE_CA_ISSUED"
	issuanceImported         = "IMPORTED"
	inventoryExpiryHorizon   = 45
	inventoryDefaultPageSize = 25
	inventoryMaxPageSize     = 100
	maxRankedGroups          = 100
	hoursPerDay              = 24
	expiringHighDays         = 7
	expiringMediumDays       = 30
)

type inventoryFindingRecord struct {
	EvaluatedAt time.Time `json:"evaluatedAt"`
	ID          string    `json:"id"`
	Severity    string    `json:"severity"`
}

func inventoryFindingKeyFn(v *inventoryFindingRecord) string { return v.ID }

// InvFinding is one open finding on an inventory certificate.
type InvFinding struct {
	EvaluatedAt time.Time
	ID          string
	CertARN     string
	Account     string
	Region      string
	Rule        string
	Severity    string
	Reason      string
	Actual      string
	Expected    string
	Remediation string
}

// InvCertView is an inventory certificate with its computed health.
type InvCertView struct {
	Account      string
	Region       string
	Highest      string
	Findings     []InvFinding
	Cert         Certificate
	RelatedCount int
}

// InvRelated is a resource an inventory certificate maps to.
type InvRelated struct {
	UpdatedAt   time.Time
	Cert        *Certificate
	CA          *CAInfo
	ARN         string
	Type        string
	Association string
	Issuance    string
}

// InvUsage is a place a certificate was observed in use.
type InvUsage struct {
	ObservedAt time.Time
	CertARN    string
	TargetARN  string
	Account    string
	Region     string
}

func severityRank(s string) int {
	switch s {
	case sevCritical:
		return rankCritical
	case sevHigh:
		return rankHigh
	case sevMedium:
		return rankMedium
	case sevLow:
		return rankLow
	case sevInformational:
		return rankInformational
	default:
		return 0
	}
}

func certIssuance(c *Certificate) string {
	switch c.Type {
	case certTypeImported:
		return issuanceImported
	case certTypePrivate:
		return issuancePrivateCA
	default:
		return issuanceAmazon
	}
}

func certInventoryType(c *Certificate) string {
	switch c.Type {
	case certTypeImported:
		return "IMPORTED"
	case certTypePrivate:
		return "PRIVATE_TLS"
	default:
		return "PUBLIC_TLS"
	}
}

// InventoryKeyAlgorithm maps an ACM key algorithm to the inventory enum.
func InventoryKeyAlgorithm(a string) string {
	switch a {
	case keyAlgorithmRSA1024,
		keyAlgorithmRSA2048,
		keyAlgorithmRSA3072,
		keyAlgorithmRSA4096,
		keyAlgorithmEC,
		keyAlgorithmECSecp384r1,
		keyAlgorithmECSecp521r1:
		return a
	default:
		return "OTHER"
	}
}

// InventoryKeySize returns the key size in bits, or 0 when unknown.
func InventoryKeySize(a string) int32 {
	switch a {
	case keyAlgorithmEC:
		return bitsP256
	case keyAlgorithmECSecp384r1:
		return bitsP384
	case keyAlgorithmECSecp521r1:
		return bitsP521
	case keyAlgorithmRSA1024:
		return bitsRSA1024
	case keyAlgorithmRSA2048:
		return bitsRSA2048
	case keyAlgorithmRSA3072:
		return bitsRSA3072
	case keyAlgorithmRSA4096:
		return bitsRSA4096
	default:
		return 0
	}
}

func inScope(cfg *InventoryConfig, info OrgInfo, account, region string) bool {
	acct, ok := info.Accounts[account]
	if !ok || !acct.Active {
		return false
	}

	listed := slices.Contains(cfg.AccountScope.AccountIDs, account)
	for _, anc := range acct.Ancestors {
		if slices.Contains(cfg.AccountScope.OUIDs, anc) {
			listed = true
		}
	}

	switch cfg.AccountScope.Mode {
	case scopeInclude:
		if !listed {
			return false
		}
	case scopeExclude:
		if listed {
			return false
		}
	}

	regionListed := slices.Contains(cfg.RegionalScope.Regions, region)

	switch cfg.RegionalScope.Mode {
	case scopeInclude:
		return regionListed
	case scopeExclude:
		return !regionListed
	}

	return true
}

func findingID(certARN, rule string) string {
	sum := sha256.Sum256([]byte(certARN + "|" + rule))

	return hex.EncodeToString(sum[:16])
}

func daysUntil(t, now time.Time) int {
	return int(t.Sub(now).Hours() / hoursPerDay)
}

type findingDraft struct {
	rule, severity, reason, actual, expected, remediation string
}

func draftFindings(c *Certificate, now time.Time) []findingDraft {
	expired := c.Status == statusExpired || (!c.NotAfter.IsZero() && now.After(c.NotAfter))
	days := daysUntil(c.NotAfter, now)
	notAfter := c.NotAfter.UTC().Format(time.RFC3339)

	var out []findingDraft

	for _, d := range []*findingDraft{
		expiredInUseFinding(c, expired, notAfter),
		noValidFinding(c, expired),
		expiringFinding(c, expired, days, notAfter),
		renewalOverdueFinding(c, expired, days),
		noUsageFinding(c, expired),
	} {
		if d != nil {
			out = append(out, *d)
		}
	}

	return out
}

func expiredInUseFinding(c *Certificate, expired bool, notAfter string) *findingDraft {
	if !expired || len(c.InUseBy) == 0 {
		return nil
	}

	return &findingDraft{
		rule: findingExpiredInUse, severity: sevCritical, actual: "NotAfter " + notAfter,
		expected:    "A certificate that has not expired",
		remediation: "Replace the certificate on the resources that use it.",
	}
}

func noValidFinding(c *Certificate, expired bool) *findingDraft {
	bad := slices.Contains([]string{statusExpired, statusRevoked, statusFailed, statusValidationTimedOut}, c.Status)
	if !bad && (!expired || c.Status != statusIssued) {
		return nil
	}

	return &findingDraft{
		rule: findingNoValid, severity: sevHigh, actual: "Status " + c.Status,
		expected:    "A certificate in status ISSUED that has not expired",
		remediation: "Request or import a new certificate.",
	}
}

func renewalOverdueFinding(c *Certificate, expired bool, days int) *findingDraft {
	if c.Type != issuanceAmazon || c.Status != statusIssued || expired || days > inventoryExpiryHorizon ||
		(c.RenewalSummary != nil && c.RenewalSummary.RenewalStatus == "SUCCESS") {
		return nil
	}

	return &findingDraft{
		rule:        findingRenewalOverdue,
		severity:    sevHigh,
		actual:      fmt.Sprintf("%d days left without a completed renewal", days),
		expected:    "ACM renews the certificate before it is within 45 days of expiry",
		remediation: "Complete domain validation for the pending renewal, or renew the certificate.",
	}
}

func noUsageFinding(c *Certificate, expired bool) *findingDraft {
	if len(c.InUseBy) > 0 || c.Status == statusPendingValidation {
		return nil
	}

	d := &findingDraft{
		rule: findingNoUsage, severity: sevInformational, reason: "NOT_IN_USE",
		actual: "No resource uses the certificate", expected: "The certificate is attached to a resource",
		remediation: "Attach the certificate to a resource, or delete it.",
	}

	if expired {
		d.severity, d.reason = sevLow, "EXPIRED_NOT_IN_USE"
	}

	return d
}

func expiringFinding(c *Certificate, expired bool, days int, notAfter string) *findingDraft {
	if c.Status != statusIssued || expired || days > inventoryExpiryHorizon {
		return nil
	}

	severity := sevLow

	switch {
	case days <= expiringHighDays:
		severity = sevHigh
	case days <= expiringMediumDays:
		severity = sevMedium
	}

	return &findingDraft{
		rule: findingExpiringSoon, severity: severity, actual: fmt.Sprintf("%d days left, NotAfter %s", days, notAfter),
		expected:    fmt.Sprintf("More than %d days before expiry", inventoryExpiryHorizon),
		remediation: "Renew or reimport the certificate before it expires.",
	}
}

// evaluateFindingsLocked computes the open findings of one certificate and records when each opened or changed.
func (b *InMemoryBackend) evaluateFindingsLocked(c *Certificate, now time.Time) ([]InvFinding, string) {
	if c.Status == statusPendingValidation {
		return nil, healthNotApplicable
	}

	account, region := arnAccount(c.ARN), arnRegion(c.ARN)
	drafts := draftFindings(c, now)
	out := make([]InvFinding, 0, len(drafts))
	highest := healthHealthy

	for _, d := range drafts {
		id := findingID(c.ARN, d.rule)

		rec, ok := b.inventoryFindings.Get(id)
		if !ok {
			rec = &inventoryFindingRecord{ID: id, Severity: d.severity, EvaluatedAt: now.Truncate(time.Second)}
			b.inventoryFindings.Put(rec)
		} else if rec.Severity != d.severity {
			rec.Severity, rec.EvaluatedAt = d.severity, now.Truncate(time.Second)
		}

		out = append(out, InvFinding{
			ID:          id,
			CertARN:     c.ARN,
			Account:     account,
			Region:      region,
			Rule:        d.rule,
			Severity:    d.severity,
			Reason:      d.reason,
			Actual:      d.actual,
			Expected:    d.expected,
			Remediation: d.remediation,
			EvaluatedAt: rec.EvaluatedAt,
		})

		if severityRank(d.severity) > severityRank(highest) {
			highest = d.severity
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if ri, rj := severityRank(out[i].Severity), severityRank(out[j].Severity); ri != rj {
			return ri > rj
		}

		if out[i].Rule != out[j].Rule {
			return out[i].Rule < out[j].Rule
		}

		return out[i].ID < out[j].ID
	})

	return out, highest
}

func relatedCount(c *Certificate) int {
	if c.CertificateAuthorityArn != "" {
		return relatedWithCA
	}

	return 1
}

func (b *InMemoryBackend) viewLocked(c *Certificate, now time.Time) *InvCertView {
	findings, highest := b.evaluateFindingsLocked(c, now)

	return &InvCertView{
		Cert: copyCert(c), Account: arnAccount(c.ARN), Region: arnRegion(c.ARN),
		Findings: findings, Highest: highest, RelatedCount: relatedCount(c),
	}
}

// collectInventoryLocked evaluates every in-scope certificate and drops findings that no longer fire.
func (b *InMemoryBackend) collectInventoryLocked(cfg *InventoryConfig, info OrgInfo, now time.Time) []*InvCertView {
	var views []*InvCertView

	live := make(map[string]struct{})

	for _, c := range b.certs.All() {
		if !inScope(cfg, info, arnAccount(c.ARN), arnRegion(c.ARN)) {
			continue
		}

		v := b.viewLocked(c, now)
		views = append(views, v)

		for i := range v.Findings {
			live[v.Findings[i].ID] = struct{}{}
		}
	}

	for _, rec := range b.inventoryFindings.All() {
		if _, ok := live[rec.ID]; !ok {
			b.inventoryFindings.Delete(rec.ID)
		}
	}

	return views
}

func (b *InMemoryBackend) inventoryCertLocked(
	cfg *InventoryConfig, info OrgInfo, id string, now time.Time,
) (*Certificate, *InvCertView, error) {
	c, ok := b.certs.Get(regionKey(arnRegion(id), id))
	if !ok || !inScope(cfg, info, arnAccount(id), arnRegion(id)) {
		return nil, nil, fmt.Errorf("%w: The inventory has no certificate with the identifier", ErrCertNotFound)
	}

	return c, b.viewLocked(c, now), nil
}

// ---- filter DSL ----

// InvFilter is a node of the SearchInventory filter statement.
type InvFilter struct {
	Pred     *InvPredicate
	Kind     string
	Children []InvFilter
}

// InvPredicate is one typed SearchInventory predicate.
type InvPredicate struct {
	After  *time.Time
	Before *time.Time
	Kind   string
	Value  string
	Match  string
}

const (
	filterMaxDepth      = 3
	filterMaxPredicates = 20
	filterMaxList       = 15
	maxIssuerWords      = 64
	minContainsLen      = 3
	maxDomainValueLen   = 253
)

func predicateEnum(kind string) []string {
	switch kind {
	case "HighestFindingSeverity":
		return []string{
			sevCritical,
			sevHigh,
			sevMedium,
			sevLow,
			sevInformational,
			healthHealthy,
			healthNotApplicable,
			"NOT_EVALUATED",
		}
	case "IssuanceType":
		return []string{issuanceAmazon, issuancePrivateCA, issuanceImported, "EXTERNAL", "PRIVATE_CA_DIRECT"}
	case "KeyAlgorithm":
		return []string{
			keyAlgorithmRSA1024,
			keyAlgorithmRSA2048,
			keyAlgorithmRSA3072,
			keyAlgorithmRSA4096,
			keyAlgorithmEC,
			keyAlgorithmECSecp384r1,
			keyAlgorithmECSecp521r1,
			"ED25519",
			"ED448",
			"OTHER",
		}
	case "MaterialType":
		return []string{materialX509}
	case "RelatedResourceType":
		return []string{relatedACMCertificate, "PCA_CERTIFICATE", relatedPCAAuthority}
	case "UsageStatus":
		return []string{usageInUse, "NOT_IN_USE"}
	default:
		return nil
	}
}

func validateInvPredicate(p *InvPredicate) error {
	if allowed := predicateEnum(p.Kind); allowed != nil && !slices.Contains(allowed, p.Value) {
		return validationErr("%s value %q is not valid", p.Kind, p.Value)
	}

	switch p.Kind {
	case predDomain:
		return validateDomainPredicate(p)
	case predAcmCertificateArn, predPcaAuthorityArn:
		return validateArnPredicate(p)
	case predNotAfter:
		return validateTimeRangePredicate(p)
	case "IssuerWords":
		if n := len(issuerWords(p.Value)); n == 0 || n > maxIssuerWords {
			return validationErr("IssuerWords must hold between 1 and %d words", maxIssuerWords)
		}
	case "AccountId", "Identifier", "Issuer", "PcaCertificateArn", "Region", "SignatureAlgorithm":
		if strings.TrimSpace(p.Value) == "" {
			return validationErr("%s must not be empty", p.Kind)
		}
	}

	return nil
}

func validateArnPredicate(p *InvPredicate) error {
	allowed := []string{"CURRENT", matchAny}
	if p.Kind == predPcaAuthorityArn {
		allowed = []string{"ISSUED_BY", "CA_CERTIFICATE"}
	}

	if !slices.Contains(allowed, p.Match) || p.Value == "" {
		return validationErr("%s needs Match one of %v and a Value", p.Kind, allowed)
	}

	return nil
}

func validateTimeRangePredicate(p *InvPredicate) error {
	if p.After == nil && p.Before == nil {
		return validationErr("NotAfter needs After or Before")
	}

	if p.After != nil && p.Before != nil && !p.Before.After(*p.After) {
		return validationErr("NotAfter Before must be later than After")
	}

	return nil
}

func validateDomainPredicate(p *InvPredicate) error {
	if !slices.Contains([]string{"EQUALS", "IN_DOMAIN", matchContains}, p.Match) {
		return validationErr("Domain Match %q is not valid", p.Match)
	}

	if p.Value == "" || len(p.Value) > maxDomainValueLen {
		return validationErr("Domain Value must be 1 to %d characters", maxDomainValueLen)
	}

	if p.Match == matchContains {
		v := strings.TrimPrefix(p.Value, "*")
		if len(v) < minContainsLen {
			return validationErr("Domain Value for CONTAINS must be 3 to %d characters", maxDomainValueLen)
		}

		for _, r := range v {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '.' {
				return validationErr("Domain Value for CONTAINS may hold only letters, digits, hyphens, and dots")
			}
		}
	}

	return nil
}

func validateInvFilter(f *InvFilter, depth int, predicates *int) error {
	if depth > filterMaxDepth {
		return validationErr("Filter nests more than %d levels", filterMaxDepth)
	}

	switch f.Kind {
	case filterKindPred:
		*predicates++
		if *predicates > filterMaxPredicates {
			return validationErr("Filter holds more than %d predicates", filterMaxPredicates)
		}

		return validateInvPredicate(f.Pred)
	case filterKindNot:
		return validateInvFilter(&f.Children[0], depth+1, predicates)
	}

	if len(f.Children) < 1 || len(f.Children) > filterMaxList {
		return validationErr("An And or Or list holds 1 to %d statements", filterMaxList)
	}

	for i := range f.Children {
		if err := validateInvFilter(&f.Children[i], depth+1, predicates); err != nil {
			return err
		}
	}

	return nil
}

func issuerWords(s string) []string {
	var words []string

	var cur []rune

	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}

	for _, r := range s {
		switch {
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			flush()

			words = append(words, string(r))
		case unicode.IsLetter(r) || unicode.IsDigit(r) || ((r == '.' || r == ':' || r == '\'') && len(cur) > 0):
			cur = append(cur, r)
		default:
			flush()
		}
	}

	flush()

	return words
}

func (f *InvFilter) match(v *InvCertView) bool {
	switch f.Kind {
	case filterKindPred:
		return f.Pred.match(v)
	case filterKindNot:
		return !f.Children[0].match(v)
	case "and":
		return !slices.ContainsFunc(f.Children, func(c InvFilter) bool { return !c.match(v) })
	default:
		return slices.ContainsFunc(f.Children, func(c InvFilter) bool { return c.match(v) })
	}
}

func (p *InvPredicate) match(v *InvCertView) bool {
	c := &v.Cert

	switch p.Kind {
	case "AccountId":
		return p.Value == v.Account || arnAccount(c.CertificateAuthorityArn) == p.Value
	case "Region":
		return p.Value == v.Region ||
			(c.CertificateAuthorityArn != "" && arnRegion(c.CertificateAuthorityArn) == p.Value)
	case predAcmCertificateArn, "Identifier":
		return c.ARN == p.Value
	case predDomain:
		return matchDomain(c, p)
	case "HighestFindingSeverity":
		return v.Highest == p.Value
	case predNotAfter:
		return (p.After == nil || !c.NotAfter.Before(*p.After)) && (p.Before == nil || c.NotAfter.Before(*p.Before))
	default:
		return p.matchCert(c)
	}
}

func (p *InvPredicate) matchCert(c *Certificate) bool {
	switch p.Kind {
	case "IssuanceType":
		return certIssuance(c) == p.Value
	case "Issuer":
		return c.Issuer == p.Value
	case "IssuerWords":
		have := issuerWords(c.Issuer)

		return !slices.ContainsFunc(issuerWords(p.Value), func(w string) bool { return !slices.Contains(have, w) })
	case "KeyAlgorithm":
		return InventoryKeyAlgorithm(c.KeyAlgorithm) == p.Value
	case "MaterialType":
		return p.Value == materialX509
	case predPcaAuthorityArn:
		return p.Match == "ISSUED_BY" && c.CertificateAuthorityArn == p.Value
	case "RelatedResourceType":
		return p.Value == relatedACMCertificate || (p.Value == relatedPCAAuthority && c.CertificateAuthorityArn != "")
	case "SignatureAlgorithm":
		return c.SignatureAlgorithm != "" && strings.EqualFold(strings.TrimSpace(p.Value), c.SignatureAlgorithm)
	case "UsageStatus":
		return (len(c.InUseBy) > 0) == (p.Value == usageInUse)
	default:
		return false
	}
}

func matchDomain(c *Certificate, p *InvPredicate) bool {
	want := strings.ToLower(p.Value)
	names := append([]string{c.DomainName}, c.SubjectAlternativeNames...)

	for _, n := range names {
		n = strings.ToLower(n)

		switch p.Match {
		case "EQUALS":
			if n == want {
				return true
			}
		case "IN_DOMAIN":
			if n == want || strings.HasSuffix(n, "."+strings.TrimPrefix(want, "*.")) {
				return true
			}
		default:
			if strings.Contains(n, strings.TrimPrefix(want, "*")) {
				return true
			}
		}
	}

	return false
}

// SearchInventoryParams is the SearchInventory input.
type SearchInventoryParams struct {
	Filter     *InvFilter
	Binding    string
	NextToken  string
	SortBy     string
	SortOrder  string
	MaxResults int
}

func validateInventoryPaging(token, binding string, maxResults int) error {
	if maxResults != 0 && (maxResults < 1 || maxResults > inventoryMaxPageSize) {
		return validationErr("MaxResults must be between 1 and %d", inventoryMaxPageSize)
	}

	if token != "" && page.DecodeHMACToken(token, binding) == 0 {
		return validationErr("NextToken is not valid for this request")
	}

	return nil
}

func sortViews(views []*InvCertView, by string, descending bool) {
	key := func(v *InvCertView) (int64, string) {
		switch by {
		case sortNotBefore:
			return v.Cert.NotBefore.Unix(), ""
		case "USAGE_COUNT":
			return int64(len(v.Cert.InUseBy)), ""
		case "SUBJECT":
			return 0, v.Cert.Subject
		case aggHighestSeverity:
			return int64(severityRank(v.Highest)), ""
		default:
			return v.Cert.NotAfter.Unix(), ""
		}
	}

	sort.SliceStable(views, func(i, j int) bool {
		ni, si := key(views[i])
		nj, sj := key(views[j])

		switch {
		case ni != nj:
			return (ni < nj) != descending
		case si != sj:
			return (si < sj) != descending
		default:
			return views[i].Cert.ARN < views[j].Cert.ARN
		}
	})
}

// SearchInventory returns one page of inventory certificates and the total match count.
func (b *InMemoryBackend) SearchInventory(
	ctx context.Context,
	p SearchInventoryParams,
) (page.Page[*InvCertView], int, error) {
	caller, err := b.authorizeOrgCaller(ctx)
	if err != nil {
		return page.Page[*InvCertView]{}, 0, err
	}

	if p.SortBy != "" &&
		!slices.Contains([]string{"NOT_AFTER", sortNotBefore, "USAGE_COUNT", "SUBJECT", aggHighestSeverity}, p.SortBy) {
		return page.Page[*InvCertView]{}, 0, validationErr("SortBy %q is not valid", p.SortBy)
	}

	if p.SortOrder != "" && p.SortOrder != orderAscending && p.SortOrder != "DESCENDING" {
		return page.Page[*InvCertView]{}, 0, validationErr("SortOrder %q is not valid", p.SortOrder)
	}

	if err = validateInventoryPaging(p.NextToken, p.Binding, p.MaxResults); err != nil {
		return page.Page[*InvCertView]{}, 0, err
	}

	if p.Filter != nil {
		n := 0
		if err = validateInvFilter(p.Filter, 1, &n); err != nil {
			return page.Page[*InvCertView]{}, 0, err
		}
	}

	b.mu.Lock("SearchInventory")
	defer b.mu.Unlock()

	cfg, err := b.requireConfigLocked(caller)
	if err != nil {
		return page.Page[*InvCertView]{}, 0, err
	}

	var matched []*InvCertView

	for _, v := range b.collectInventoryLocked(cfg, caller.info, time.Now().UTC()) {
		if p.Filter == nil || p.Filter.match(v) {
			matched = append(matched, v)
		}
	}

	sortViews(matched, p.SortBy, p.SortOrder != orderAscending)

	return page.NewHMAC(matched, p.NextToken, p.Binding, p.MaxResults, inventoryDefaultPageSize), len(matched), nil
}

// ListInventoryFindings returns one page of a certificate's open findings.
func (b *InMemoryBackend) ListInventoryFindings(
	ctx context.Context, certID, severity, token string, maxResults int,
) (page.Page[InvFinding], int, string, error) {
	caller, err := b.authorizeOrgCaller(ctx)
	if err != nil {
		return page.Page[InvFinding]{}, 0, "", err
	}

	binding := "findings|" + certID + "|" + severity

	if severity != "" && severityRank(severity) == 0 {
		return page.Page[InvFinding]{}, 0, "", validationErr("Severity %q is not valid", severity)
	}

	if err = validateInventoryPaging(token, binding, maxResults); err != nil {
		return page.Page[InvFinding]{}, 0, "", err
	}

	b.mu.Lock("ListInventoryFindings")
	defer b.mu.Unlock()

	cfg, err := b.requireConfigLocked(caller)
	if err != nil {
		return page.Page[InvFinding]{}, 0, "", err
	}

	_, v, err := b.inventoryCertLocked(cfg, caller.info, certID, time.Now().UTC())
	if err != nil {
		return page.Page[InvFinding]{}, 0, "", err
	}

	var items []InvFinding

	for i := range v.Findings {
		if severity == "" || v.Findings[i].Severity == severity {
			items = append(items, v.Findings[i])
		}
	}

	return page.NewHMAC(items, token, binding, maxResults, inventoryDefaultPageSize), len(items), v.Highest, nil
}

// ListInventoryRelatedResources returns one page of the resources a certificate maps to.
func (b *InMemoryBackend) ListInventoryRelatedResources(
	ctx context.Context, certID, token string, maxResults int,
) (page.Page[InvRelated], int, error) {
	caller, err := b.authorizeOrgCaller(ctx)
	if err != nil {
		return page.Page[InvRelated]{}, 0, err
	}

	binding := "related|" + certID

	if err = validateInventoryPaging(token, binding, maxResults); err != nil {
		return page.Page[InvRelated]{}, 0, err
	}

	_, admin := b.orgState()
	now := time.Now().UTC()

	b.mu.Lock("ListInventoryRelatedResources")

	cfg, err := b.requireConfigLocked(caller)
	if err != nil {
		b.mu.Unlock()

		return page.Page[InvRelated]{}, 0, err
	}

	c, _, err := b.inventoryCertLocked(cfg, caller.info, certID, now)
	if err != nil {
		b.mu.Unlock()

		return page.Page[InvRelated]{}, 0, err
	}

	cp := copyCert(c)
	b.mu.Unlock()

	items := []InvRelated{{
		ARN: cp.ARN, Type: relatedACMCertificate, Association: "CURRENT", Issuance: certIssuance(&cp),
		Cert: &cp, UpdatedAt: now,
	}}

	if cp.CertificateAuthorityArn != "" {
		rel := InvRelated{ARN: cp.CertificateAuthorityArn, Type: relatedPCAAuthority}

		if admin != nil {
			rctx := WithRegion(ctx, arnRegion(cp.CertificateAuthorityArn))
			if info, derr := admin.DescribeCertificateAuthority(rctx, cp.CertificateAuthorityArn); derr == nil {
				rel.CA, rel.UpdatedAt = &info, now
			}
		}

		items = append(items, rel)
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ARN < items[j].ARN })

	return page.NewHMAC(items, token, binding, maxResults, inventoryDefaultPageSize), len(items), nil
}

// ListInventoryUsages returns one page of the places a certificate was observed in use.
func (b *InMemoryBackend) ListInventoryUsages(
	ctx context.Context, certID, token string, maxResults int,
) (page.Page[InvUsage], int, error) {
	caller, err := b.authorizeOrgCaller(ctx)
	if err != nil {
		return page.Page[InvUsage]{}, 0, err
	}

	binding := "usages|" + certID

	if err = validateInventoryPaging(token, binding, maxResults); err != nil {
		return page.Page[InvUsage]{}, 0, err
	}

	b.mu.Lock("ListInventoryUsages")
	defer b.mu.Unlock()

	cfg, err := b.requireConfigLocked(caller)
	if err != nil {
		return page.Page[InvUsage]{}, 0, err
	}

	c, _, err := b.inventoryCertLocked(cfg, caller.info, certID, time.Now().UTC())
	if err != nil {
		return page.Page[InvUsage]{}, 0, err
	}

	items := make([]InvUsage, 0, len(c.InUseBy))

	for _, target := range c.InUseBy {
		observed, ok := c.UsageObservedAt[target]
		if !ok {
			observed = c.CreatedAt
		}

		items = append(items, InvUsage{
			CertARN:    c.ARN,
			TargetARN:  target,
			Account:    arnAccount(target),
			Region:     arnRegion(target),
			ObservedAt: observed,
		})
	}

	sort.Slice(items, func(i, j int) bool { return items[i].TargetARN < items[j].TargetARN })

	return page.NewHMAC(items, token, binding, maxResults, inventoryDefaultPageSize), len(items), nil
}
