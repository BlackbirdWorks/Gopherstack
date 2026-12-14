package workspaces

import (
	"encoding/json/jsontext"
	"slices"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

func policyViewOf(p *storedEnforcedPolicy) AgenticPolicyView {
	return AgenticPolicyView{
		ID: p.ID, Name: p.Name, Owner: p.Owner, PolicyBody: p.PolicyBody, CreatedAt: p.CreatedAt,
	}
}

func (b *InMemoryBackend) policyLocked(kind, id string) (*storedEnforcedPolicy, bool) {
	if p, ok := amazonEnforcedPolicy(kind, id); ok {
		return p, true
	}

	if p, ok := b.enforcedPolicies.Get(id); ok && p.Kind == kind {
		return p, true
	}

	return nil, false
}

func validatePolicySpec(spec *AgenticCreateSpec) error {
	if err := validateAgenticName(spec.Name); err != nil {
		return err
	}

	body := spec.PolicyBody
	if body == "" || len([]rune(body)) > maxPolicyBodyChars {
		return validationErr("PolicyBody must be between 1 and %d characters", maxPolicyBodyChars)
	}

	if hasDisallowedControl(body) || !jsontext.Value(body).IsValid() {
		return validationErr("PolicyBody must be a JSON document without control characters")
	}

	return validateAgenticTags(spec.Tags)
}

func policyOp(kind, verb string) string {
	if kind == policyKindAgent {
		return verb + "AgentEnforcedPolicy"
	}

	return verb + "WorkspaceEnforcedPolicy"
}

func policyLabel(kind string) string {
	if kind == policyKindAgent {
		return "agent-enforced policy"
	}

	return "WorkSpace-enforced policy"
}

func policyIDPrefix(kind string) string {
	if kind == policyKindAgent {
		return "agp-"
	}

	return "wsp-"
}

// CreateEnforcedPolicy creates an agent- or WorkSpace-enforced policy of the given kind.
func (b *InMemoryBackend) CreateEnforcedPolicy(kind string, spec *AgenticCreateSpec) (AgenticPolicyView, error) {
	if err := validatePolicySpec(spec); err != nil {
		return AgenticPolicyView{}, err
	}

	op := policyOp(kind, "Create")

	b.mu.Lock(op)
	defer b.mu.Unlock()

	cp := *spec
	cp.ClientToken = ""
	fp := agenticFingerprint(cp)

	prior, replay, err := b.agenticReplay(op, spec.ClientToken, fp)
	if err != nil {
		return AgenticPolicyView{}, err
	}

	if replay {
		p, ok := b.enforcedPolicies.Get(prior)
		if !ok {
			return AgenticPolicyView{}, conflictErr(
				prior,
				"The %s created with this ClientToken was deleted.",
				policyLabel(kind),
			)
		}

		return policyViewOf(p), nil
	}

	owned := 0

	for _, p := range b.enforcedPolicies.All() {
		if p.Kind == kind {
			owned++
		}
	}

	if owned >= maxEnforcedPolicies {
		return AgenticPolicyView{}, quotaErr(
			"an account can have at most %d %ss",
			maxEnforcedPolicies,
			policyLabel(kind),
		)
	}

	p := &storedEnforcedPolicy{
		ID: awsid.New(policyIDPrefix(kind)), Kind: kind, Name: spec.Name, Owner: ownerSelf,
		PolicyBody: spec.PolicyBody, CreatedAt: b.now(),
	}
	b.enforcedPolicies.Put(p)
	b.putTagsLocked(p.ID, spec.Tags)
	b.idemRecord(op, spec.ClientToken, fp, p.ID)

	return policyViewOf(p), nil
}

// BatchGetEnforcedPolicy returns policies of the given kind, reporting unknown identifiers as errors.
func (b *InMemoryBackend) BatchGetEnforcedPolicy(
	kind string, ids []string,
) ([]AgenticPolicyView, []AgenticBatchError, error) {
	ids, err := requireIDs("PolicyIds", ids)
	if err != nil {
		return nil, nil, err
	}

	b.mu.RLock(policyOp(kind, "BatchGet"))
	defer b.mu.RUnlock()

	found := make([]AgenticPolicyView, 0, len(ids))
	missing := []AgenticBatchError{}

	for _, id := range ids {
		if p, ok := b.policyLocked(kind, id); ok {
			found = append(found, policyViewOf(p))
		} else {
			missing = append(missing, AgenticBatchError{ID: id, Message: "Policy " + id + " was not found."})
		}
	}

	return found, missing, nil
}

// ListEnforcedPolicies lists policies of the given kind sorted by ID, optionally filtered by owner.
func (b *InMemoryBackend) ListEnforcedPolicies(
	kind, owner, nextToken string, maxResults *int32,
) ([]AgenticPolicyView, string, error) {
	if owner != "" && owner != ownerSelf && owner != ownerAmazon {
		return nil, "", validationErr("Owner must be SELF or AMAZON")
	}

	b.mu.RLock(policyOp(kind, "List"))
	all := slices.Clone(amazonEnforcedPolicies(kind))

	for _, p := range b.enforcedPolicies.All() {
		if p.Kind == kind {
			all = append(all, p)
		}
	}

	views := make([]AgenticPolicyView, 0, len(all))

	for _, p := range all {
		if owner == "" || p.Owner == owner {
			views = append(views, policyViewOf(p))
		}
	}

	b.mu.RUnlock()

	slices.SortFunc(views, func(a, c AgenticPolicyView) int { return strings.Compare(a.ID, c.ID) })

	pg, err := paginateAgentic(views, nextToken, maxResults, agenticListMaxLimit, agenticListDefaultLimit)
	if err != nil {
		return nil, "", err
	}

	return pg.Data, pg.Next, nil
}

// DeleteEnforcedPolicy deletes a customer-owned policy that nothing references.
func (b *InMemoryBackend) DeleteEnforcedPolicy(kind, id string) error {
	if id == "" {
		return validationErr("PolicyId is required")
	}

	b.mu.Lock(policyOp(kind, "Delete"))
	defer b.mu.Unlock()

	p, ok := b.policyLocked(kind, id)
	if !ok {
		return notFoundErr("Policy %s was not found.", id)
	}

	if p.Owner == ownerAmazon {
		return validationErr("Policy %s is owned by Amazon and can't be deleted.", id)
	}

	if user := b.agenticPolicyUserLocked(kind, id); user != "" {
		return conflictErr(user, "Policy %s is in use by %s.", id, user)
	}

	b.enforcedPolicies.Delete(id)
	delete(b.tags, id)

	return nil
}
