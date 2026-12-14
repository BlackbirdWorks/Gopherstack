package workspaces

import (
	"regexp"
	"slices"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

var targetFileRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func validContextType(t string) bool {
	return t == contextTypeSteering || t == contextTypeSkill || t == contextTypeWorkflow
}

func validateContextSpec(spec *AgenticCreateSpec) error {
	if err := validateAgenticName(spec.Name); err != nil {
		return err
	}

	if !validContextType(spec.ContextType) {
		return validationErr("ContextType must be one of STEERING, SKILL or WORKFLOW")
	}

	f := spec.TargetFile
	if f == "" || len(f) > maxTargetFileNameLen || f == "." || f == ".." || !targetFileRe.MatchString(f) {
		return validationErr(
			"TargetFilePath must be a file name of 1-%d letters, digits, periods, underscores or hyphens",
			maxTargetFileNameLen)
	}

	if spec.ContextBody == nil {
		return validationErr("ContextBody is required")
	}

	if !validTextBody(*spec.ContextBody, maxContextBodyBytes) {
		return validationErr("ContextBody must be valid UTF-8 of at most %d bytes", maxContextBodyBytes)
	}

	return validateAgenticTags(spec.Tags)
}

func contextFingerprint(spec *AgenticCreateSpec) string {
	cp := *spec
	cp.ClientToken = ""

	return agenticFingerprint(cp)
}

func contextViewOf(c *storedAgenticContext, withBody bool) AgenticContextView {
	v := AgenticContextView{
		ID: c.ID, Name: c.Name, ContextType: c.ContextType, TargetFilePath: c.TargetFilePath,
		Description: c.Description, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
		BodySize: int32(len(c.ContextBody)), //nolint:gosec // bounded by maxContextBodyBytes
	}
	if withBody {
		v.Body = c.ContextBody
	}

	return v
}

// CreateAgenticContext creates an agentic context and returns its identifier.
func (b *InMemoryBackend) CreateAgenticContext(spec *AgenticCreateSpec) (string, error) {
	if err := validateContextSpec(spec); err != nil {
		return "", err
	}

	b.mu.Lock("CreateAgenticContext")
	defer b.mu.Unlock()

	fp := contextFingerprint(spec)

	prior, replay, err := b.agenticReplay("CreateAgenticContext", spec.ClientToken, fp)
	if err != nil {
		return "", err
	}

	if replay {
		if _, ok := b.agenticContexts.Get(prior); !ok {
			return "", notFoundErr("The context created with this ClientToken was deleted.")
		}

		return prior, nil
	}

	for _, c := range b.agenticContexts.All() {
		if c.Name == spec.Name {
			return "", conflictErr(c.ID, "A context named %q already exists.", spec.Name)
		}
	}

	if b.agenticContexts.Len() >= maxAgenticContexts {
		return "", quotaErr("an account can have at most %d contexts", maxAgenticContexts)
	}

	now := b.now()
	id := awsid.New("ctx-")
	b.agenticContexts.Put(&storedAgenticContext{
		ID: id, Name: spec.Name, ContextType: spec.ContextType, TargetFilePath: spec.TargetFile,
		ContextBody: *spec.ContextBody, Description: spec.Description, CreatedAt: now, UpdatedAt: now,
	})
	b.putTagsLocked(id, spec.Tags)
	b.idemRecord("CreateAgenticContext", spec.ClientToken, fp, id)

	return id, nil
}

// GetAgenticContext returns one context including its body.
func (b *InMemoryBackend) GetAgenticContext(id string) (AgenticContextView, error) {
	if id == "" {
		return AgenticContextView{}, validationErr("AgenticContextId is required")
	}

	b.mu.RLock("GetAgenticContext")
	defer b.mu.RUnlock()

	c, ok := b.agenticContexts.Get(id)
	if !ok {
		return AgenticContextView{}, notFoundErr("Context %s was not found.", id)
	}

	return contextViewOf(c, true), nil
}

// BatchGetAgenticContextMetadata returns context metadata, reporting unknown identifiers as errors.
func (b *InMemoryBackend) BatchGetAgenticContextMetadata(
	ids []string,
) ([]AgenticContextView, []AgenticBatchError, error) {
	ids, err := requireIDs("AgenticContextIds", ids)
	if err != nil {
		return nil, nil, err
	}

	b.mu.RLock("BatchGetAgenticContextMetadata")
	defer b.mu.RUnlock()

	found := make([]AgenticContextView, 0, len(ids))
	missing := []AgenticBatchError{}

	for _, id := range ids {
		if c, ok := b.agenticContexts.Get(id); ok {
			found = append(found, contextViewOf(c, false))
		} else {
			missing = append(missing, AgenticBatchError{ID: id, Message: "Context " + id + " was not found."})
		}
	}

	return found, missing, nil
}

// ListAgenticContexts lists contexts sorted by ID, optionally filtered by type.
func (b *InMemoryBackend) ListAgenticContexts(
	contextType, nextToken string, maxResults *int32,
) ([]AgenticContextView, string, error) {
	if contextType != "" && !validContextType(contextType) {
		return nil, "", validationErr("ContextType must be one of STEERING, SKILL or WORKFLOW")
	}

	b.mu.RLock("ListAgenticContexts")
	all := b.agenticContexts.All()
	views := make([]AgenticContextView, 0, len(all))

	for _, c := range all {
		if contextType == "" || c.ContextType == contextType {
			views = append(views, contextViewOf(c, false))
		}
	}

	b.mu.RUnlock()

	slices.SortFunc(views, func(a, c AgenticContextView) int { return strings.Compare(a.ID, c.ID) })

	pg, err := paginateAgentic(views, nextToken, maxResults, agenticListMaxLimit, agenticListDefaultLimit)
	if err != nil {
		return nil, "", err
	}

	return pg.Data, pg.Next, nil
}

// DeleteAgenticContext deletes a context that no persona configuration or WorkSpace uses.
func (b *InMemoryBackend) DeleteAgenticContext(id string) error {
	if id == "" {
		return validationErr("AgenticContextId is required")
	}

	b.mu.Lock("DeleteAgenticContext")
	defer b.mu.Unlock()

	if !b.agenticContexts.Has(id) {
		return notFoundErr("Context %s was not found.", id)
	}

	if user := b.agenticUserLocked(func(ids agenticRefs) []string { return ids.contexts }, id); user != "" {
		return conflictErr(user, "Context %s is in use by %s.", id, user)
	}

	b.agenticContexts.Delete(id)
	delete(b.tags, id)

	return nil
}
