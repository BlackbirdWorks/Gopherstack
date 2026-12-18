package bedrock

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	taOptInInherit  = "inherit"
	taOptInEnabled  = "enabled"
	taOptInDisabled = "disabled"

	taScopeOrganization   = "organization"
	taScopeAccount        = "account"
	taScopeProject        = "project"
	taScopeProgramDefault = "program_default"

	taStatusRequestable = "requestable"
	taStatusEligible    = "eligible"
	taStatusEnabled     = "enabled"
	taStatusDisabled    = "disabled"
	taStatusRevoked     = "revoked"

	taRankProject = 2

	taProviderName = "Example Provider"

	taApplicationTokenTTL = time.Hour
	taTokenHexLen         = 32
)

// trustedAccessProgramDef is one seeded catalog entry. The seed is an emulator
// choice: AWS programs, approvals and revocations are provider-owned.
type trustedAccessProgramDef struct {
	ID            string
	Name          string
	Description   string
	ProviderName  string
	DetailsURL    string
	EnrollmentURL string
	ApprovedScope string
	RevokedScope  string
}

func trustedAccessCatalog() []trustedAccessProgramDef {
	const base = "https://example.com/trusted-access/"

	return []trustedAccessProgramDef{
		{
			ID: "demo-account-approved", Name: "Demo account-approved program",
			Description:  "Emulator seed: the account is approved and can enroll.",
			ProviderName: taProviderName, DetailsURL: base + "demo-account-approved",
			EnrollmentURL: base + "demo-account-approved/apply", ApprovedScope: taScopeAccount,
		},
		{
			ID: "demo-contact-team", Name: "Demo contact-team program",
			Description:  "Emulator seed: no approval and no self-service application.",
			ProviderName: taProviderName, DetailsURL: base + "demo-contact-team",
		},
		{
			ID: "demo-org-approved", Name: "Demo organization-approved program",
			Description:  "Emulator seed: the organization is approved; accounts and projects inherit it.",
			ProviderName: taProviderName, DetailsURL: base + "demo-org-approved",
			EnrollmentURL: base + "demo-org-approved/apply", ApprovedScope: taScopeOrganization,
		},
		{
			ID: "demo-requestable", Name: "Demo requestable program",
			Description:  "Emulator seed: no approval yet; apply through the enrollment URL.",
			ProviderName: taProviderName, DetailsURL: base + "demo-requestable",
			EnrollmentURL: base + "demo-requestable/apply",
		},
		{
			ID: "demo-revoked", Name: "Demo revoked program",
			Description:  "Emulator seed: the account approval was revoked.",
			ProviderName: taProviderName, DetailsURL: base + "demo-revoked",
			EnrollmentURL: base + "demo-revoked/apply", ApprovedScope: taScopeAccount, RevokedScope: taScopeAccount,
		},
	}
}

// TrustedAccessEnrollment is one stored opt-in preference at a scope.
type TrustedAccessEnrollment struct {
	UpdatedAt time.Time `json:"updatedAt"`
	ProgramID string    `json:"programId"`
	Scope     string    `json:"scope"`
	ProjectID string    `json:"projectId,omitempty"`
	OptIn     string    `json:"optIn"`
}

func trustedAccessEnrollmentKeyFn(v *TrustedAccessEnrollment) string {
	return trustedAccessEnrollmentKey(v.ProgramID, v.Scope, v.ProjectID)
}

func trustedAccessEnrollmentKey(programID, scope, projectID string) string {
	return programID + "|" + scope + "|" + projectID
}

// TrustedAccessProgramView is a program resolved for the account and an optional project.
type TrustedAccessProgramView struct {
	UpdatedAt        *time.Time
	ProgramID        string
	Name             string
	Description      string
	ProviderName     string
	DetailsURL       string
	EnrollmentURL    string
	Status           string
	StatusReason     string
	Source           string
	EligibilityScope string
	OptIn            string
	AccountID        string
	ProjectArn       string
}

// TrustedAccessEnrollmentView is a stored (or implicit inherit) enrollment.
type TrustedAccessEnrollmentView struct {
	UpdatedAt *time.Time
	OptIn     string
}

// TrustedAccessApplicationHandoff is the provider handoff for a started application.
type TrustedAccessApplicationHandoff struct {
	ExpiresAt     time.Time
	EnrollmentURL string
	Token         string
}

func findTrustedAccessProgram(id string) (trustedAccessProgramDef, error) {
	for _, d := range trustedAccessCatalog() {
		if d.ID == id {
			return d, nil
		}
	}

	return trustedAccessProgramDef{}, fmt.Errorf("%w: trusted access program %s not found", ErrNotFound, id)
}

func taScopeRank(scope string) int {
	switch scope {
	case taScopeOrganization:
		return 0
	case taScopeAccount:
		return 1
	default:
		return taRankProject
	}
}

// taApplies reports whether a record at recordScope reaches a request at ctxScope.
func taApplies(recordScope, ctxScope string) bool {
	return recordScope != "" && taScopeRank(recordScope) <= taScopeRank(ctxScope)
}

func validateTrustedAccessOptIn(optIn string) error {
	if !slices.Contains([]string{taOptInInherit, taOptInEnabled, taOptInDisabled}, optIn) {
		return validationErr("optIn must be one of inherit|enabled|disabled")
	}

	return nil
}

// activeNamedProjectLocked resolves a named project that must be active.
func (b *InMemoryBackend) activeNamedProjectLocked(identifier string) (*Project, error) {
	p, err := b.resolveNamedProjectLocked(identifier)
	if err != nil {
		return nil, err
	}

	if p.Status != projectStatusActive {
		return nil, validationErr("project " + p.ID + " is archived")
	}

	return p, nil
}

func (b *InMemoryBackend) enrollmentLocked(programID, scope, projectID string) (*TrustedAccessEnrollment, bool) {
	return b.trustedAccessEnrollments.Get(trustedAccessEnrollmentKey(programID, scope, projectID))
}

func (b *InMemoryBackend) resolveTrustedAccessLocked(
	def trustedAccessProgramDef,
	p *Project,
) *TrustedAccessProgramView {
	ctxScope, projectID := taScopeAccount, ""
	if p != nil {
		ctxScope, projectID = taScopeProject, p.ID
	}

	v := &TrustedAccessProgramView{
		ProgramID: def.ID, Name: def.Name, Description: def.Description, ProviderName: def.ProviderName,
		DetailsURL: def.DetailsURL, EnrollmentURL: def.EnrollmentURL, AccountID: b.accountID,
		OptIn: taOptInInherit, Source: taScopeProgramDefault,
	}
	if p != nil {
		v.ProjectArn = p.Arn
	}

	prefScope := ""

	for _, c := range []struct{ scope, project string }{
		{taScopeProject, projectID}, {taScopeAccount, ""}, {taScopeOrganization, ""},
	} {
		if !taApplies(c.scope, ctxScope) {
			continue
		}

		if e, ok := b.enrollmentLocked(def.ID, c.scope, c.project); ok && e.OptIn != taOptInInherit {
			v.OptIn, prefScope = e.OptIn, c.scope
			t := e.UpdatedAt
			v.UpdatedAt = &t

			break
		}
	}

	switch {
	case taApplies(def.RevokedScope, ctxScope):
		v.Status, v.Source, v.EligibilityScope = taStatusRevoked, def.RevokedScope, def.RevokedScope
		v.StatusReason = "Eligibility for this program was revoked; contact your AWS account team."
	case !taApplies(def.ApprovedScope, ctxScope):
		v.Status = taStatusRequestable
		v.StatusReason = "No approval exists for this program; contact your AWS account team to request access."

		if def.EnrollmentURL != "" {
			v.StatusReason = "No approval exists for this program; apply through the provider enrollment URL."
		}
	default:
		v.EligibilityScope = def.ApprovedScope

		switch v.OptIn {
		case taOptInEnabled:
			v.Status, v.Source = taStatusEnabled, prefScope
		case taOptInDisabled:
			v.Status, v.Source = taStatusDisabled, prefScope
		default:
			v.Status, v.Source = taStatusEligible, def.ApprovedScope
		}
	}

	return v
}

// GetTrustedAccessProgram resolves one program; projectIdentifier is optional.
func (b *InMemoryBackend) GetTrustedAccessProgram(
	programID, projectIdentifier string,
) (*TrustedAccessProgramView, error) {
	def, err := findTrustedAccessProgram(programID)
	if err != nil {
		return nil, err
	}

	b.mu.Lock("GetTrustedAccessProgram")
	defer b.mu.Unlock()

	p, err := b.optionalProjectLocked(projectIdentifier)
	if err != nil {
		return nil, err
	}

	return b.resolveTrustedAccessLocked(def, p), nil
}

func (b *InMemoryBackend) optionalProjectLocked(identifier string) (*Project, error) {
	if identifier == "" {
		return nil, nil //nolint:nilnil // no project context requested
	}

	return b.resolveNamedProjectLocked(identifier)
}

// ListTrustedAccessPrograms resolves every program, ordered by program ID.
func (b *InMemoryBackend) ListTrustedAccessPrograms(projectIdentifier string) ([]*TrustedAccessProgramView, error) {
	b.mu.Lock("ListTrustedAccessPrograms")
	defer b.mu.Unlock()

	p, err := b.optionalProjectLocked(projectIdentifier)
	if err != nil {
		return nil, err
	}

	catalog := trustedAccessCatalog()
	slices.SortFunc(catalog, func(a, c trustedAccessProgramDef) int { return strings.Compare(a.ID, c.ID) })

	out := make([]*TrustedAccessProgramView, 0, len(catalog))
	for _, d := range catalog {
		out = append(out, b.resolveTrustedAccessLocked(d, p))
	}

	return out, nil
}

// GetTrustedAccessEnrollment reads the stored preference at scope; a missing one is inherit.
func (b *InMemoryBackend) GetTrustedAccessEnrollment(
	programID, scope, projectIdentifier string,
) (*TrustedAccessEnrollmentView, error) {
	if _, err := findTrustedAccessProgram(programID); err != nil {
		return nil, err
	}

	b.mu.Lock("GetTrustedAccessEnrollment")
	defer b.mu.Unlock()

	projectID, err := b.enrollmentProjectIDLocked(scope, projectIdentifier, false)
	if err != nil {
		return nil, err
	}

	e, ok := b.enrollmentLocked(programID, scope, projectID)
	if !ok {
		return &TrustedAccessEnrollmentView{OptIn: taOptInInherit}, nil
	}

	t := e.UpdatedAt

	return &TrustedAccessEnrollmentView{OptIn: e.OptIn, UpdatedAt: &t}, nil
}

func (b *InMemoryBackend) enrollmentProjectIDLocked(scope, identifier string, mustBeActive bool) (string, error) {
	if scope != taScopeProject {
		return "", nil
	}

	resolve := b.resolveNamedProjectLocked
	if mustBeActive {
		resolve = b.activeNamedProjectLocked
	}

	p, err := resolve(identifier)
	if err != nil {
		return "", err
	}

	return p.ID, nil
}

// PutTrustedAccessEnrollment stores the preference at scope; enabling needs approval and no revocation.
func (b *InMemoryBackend) PutTrustedAccessEnrollment(
	programID, scope, projectIdentifier, optIn string,
) (*TrustedAccessEnrollmentView, error) {
	if err := validateTrustedAccessOptIn(optIn); err != nil {
		return nil, err
	}

	def, err := findTrustedAccessProgram(programID)
	if err != nil {
		return nil, err
	}

	b.mu.Lock("PutTrustedAccessEnrollment")
	defer b.mu.Unlock()

	projectID, err := b.enrollmentProjectIDLocked(scope, projectIdentifier, true)
	if err != nil {
		return nil, err
	}

	if optIn == taOptInEnabled &&
		(!taApplies(def.ApprovedScope, scope) || taApplies(def.RevokedScope, scope)) {
		return nil, fmt.Errorf("%w: %s scope is not eligible to enable program %s", ErrAlreadyExists, scope, programID)
	}

	e, ok := b.enrollmentLocked(programID, scope, projectID)
	if !ok || e.OptIn != optIn {
		e = &TrustedAccessEnrollment{
			ProgramID: programID, Scope: scope, ProjectID: projectID, OptIn: optIn, UpdatedAt: time.Now().UTC(),
		}
		b.trustedAccessEnrollments.Put(e)
	}

	t := e.UpdatedAt

	return &TrustedAccessEnrollmentView{OptIn: e.OptIn, UpdatedAt: &t}, nil
}

// StartTrustedAccessApplication prepares a provider handoff; it changes no stored state.
func (b *InMemoryBackend) StartTrustedAccessApplication(
	programID, scope, projectIdentifier string,
) (*TrustedAccessApplicationHandoff, error) {
	def, err := findTrustedAccessProgram(programID)
	if err != nil {
		return nil, err
	}

	if scope == taScopeProject {
		b.mu.Lock("StartTrustedAccessApplication")
		_, err = b.activeNamedProjectLocked(projectIdentifier)
		b.mu.Unlock()

		if err != nil {
			return nil, err
		}
	}

	if def.EnrollmentURL == "" {
		return nil, validationErr(
			"program " + programID + " has no self-service application; contact your AWS account team",
		)
	}

	return &TrustedAccessApplicationHandoff{
		EnrollmentURL: def.EnrollmentURL,
		Token:         awsid.NewN("taa-", taTokenHexLen),
		ExpiresAt:     time.Now().UTC().Add(taApplicationTokenTTL),
	}, nil
}
