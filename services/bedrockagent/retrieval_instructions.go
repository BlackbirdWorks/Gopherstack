package bedrockagent

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
)

const (
	retrievalStatusActive   = "ACTIVE"
	retrievalStatusInactive = "INACTIVE"

	retrievalCreating         = "CREATING"
	retrievalUpdating         = "UPDATING"
	retrievalCreateSuccessful = "CREATE_SUCCESSFUL"
	retrievalCreateFailed     = "CREATE_FAILED"
	retrievalUpdateSuccessful = "UPDATE_SUCCESSFUL"
	retrievalUpdateFailed     = "UPDATE_FAILED"

	retrievalMaxFieldLen     = 2000
	retrievalMaxAggregateLen = 6000
)

// RetrievalInstructionContent is the four-field instruction body.
type RetrievalInstructionContent struct {
	AnswerFormat      string `json:"answerFormat,omitempty"`
	AnswerPolicy      string `json:"answerPolicy,omitempty"`
	Persona           string `json:"persona,omitempty"`
	RetrievalGuidance string `json:"retrievalGuidance,omitempty"`
}

// RetrievalInstructionFailureReason explains a rejected create or update review.
type RetrievalInstructionFailureReason struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	FieldName string `json:"fieldName,omitempty"`
}

// RetrievalInstruction is a stored retrieval instruction (the DRAFT resource).
type RetrievalInstruction struct {
	CreatedAt      time.Time                           `json:"createdAt"`
	UpdatedAt      time.Time                           `json:"updatedAt"`
	ReviewAt       time.Time                           `json:"reviewAt"`
	Served         *RetrievalInstructionContent        `json:"served,omitempty"`
	Candidate      *RetrievalInstructionContent        `json:"candidate,omitempty"`
	Name           string                              `json:"name"`
	ID             string                              `json:"id"`
	ARN            string                              `json:"arn"`
	Description    string                              `json:"description,omitempty"`
	CandidateDesc  string                              `json:"candidateDescription,omitempty"`
	KMSKeyARN      string                              `json:"customerEncryptionKeyArn,omitempty"`
	Status         string                              `json:"status"`
	LastTransition string                              `json:"lastTransitionStatus"`
	ClientToken    string                              `json:"clientToken,omitempty"`
	Reasons        []RetrievalInstructionFailureReason `json:"reasons,omitempty"`
	NextVersion    int                                 `json:"nextVersion"`
}

// RetrievalInstructionVersion is an immutable numbered snapshot.
type RetrievalInstructionVersion struct {
	CreatedAt     time.Time                   `json:"createdAt"`
	Content       RetrievalInstructionContent `json:"content"`
	Key           string                      `json:"key"`
	InstructionID string                      `json:"instructionId"`
	Version       string                      `json:"version"`
	Description   string                      `json:"description,omitempty"`
	ClientToken   string                      `json:"clientToken,omitempty"`
}

// RetrievalInstructionView is the read shape of Get for DRAFT or a numbered version.
type RetrievalInstructionView struct {
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Instruction    *RetrievalInstructionContent
	ID             string
	ARN            string
	Name           string
	Description    string
	KMSKeyARN      string
	Status         string
	LastTransition string
	Version        string
	LatestVersion  string
	Reasons        []RetrievalInstructionFailureReason
}

func retrievalInstructionKeyFn(r *RetrievalInstruction) string    { return r.ID }
func retrievalVersionKeyFn(v *RetrievalInstructionVersion) string { return v.Key }
func retrievalVersionByInstructionKeyFn(v *RetrievalInstructionVersion) string {
	return v.InstructionID
}

func retrievalVersionKey(id string, n int) string { return id + "/" + strconv.Itoa(n) }

func (b *InMemoryBackend) buildRetrievalInstructionARN(region, id string) string {
	return arn.Build(bedrockAgentService, region, b.accountID, "retrieval-instruction/"+id)
}

func (c *RetrievalInstructionContent) fields() [][2]string {
	return [][2]string{
		{"ANSWER_FORMAT", c.AnswerFormat}, {"ANSWER_POLICY", c.AnswerPolicy},
		{"PERSONA", c.Persona}, {"RETRIEVAL_GUIDANCE", c.RetrievalGuidance},
	}
}

func validateRetrievalContent(c *RetrievalInstructionContent) error {
	if c == nil {
		return fmt.Errorf("%w: instruction is required", ErrValidation)
	}

	for _, f := range c.fields() {
		if f[1] != "" {
			return nil
		}
	}

	return fmt.Errorf("%w: instruction needs at least one field", ErrValidation)
}

// reviewRetrievalContent is the content review: per-field and aggregate size limits and blank-content checks.
func reviewRetrievalContent(c *RetrievalInstructionContent) []RetrievalInstructionFailureReason {
	var reasons []RetrievalInstructionFailureReason

	total := 0

	for _, f := range c.fields() {
		total += len(f[1])

		switch {
		case f[1] != "" && strings.TrimSpace(f[1]) == "":
			reasons = append(reasons, RetrievalInstructionFailureReason{
				Code: "CONTENT_REJECTED", Message: "field contains only whitespace", FieldName: f[0],
			})
		case len(f[1]) > retrievalMaxFieldLen:
			reasons = append(reasons, RetrievalInstructionFailureReason{
				Code:      "CLIENT_ERROR",
				Message:   fmt.Sprintf("field exceeds %d characters", retrievalMaxFieldLen),
				FieldName: f[0],
			})
		}
	}

	if len(reasons) == 0 && total > retrievalMaxAggregateLen {
		reasons = append(reasons, RetrievalInstructionFailureReason{
			Code:    "CLIENT_ERROR",
			Message: fmt.Sprintf("instruction exceeds %d characters in total", retrievalMaxAggregateLen),
		})
	}

	return reasons
}

func cloneRetrievalContent(c *RetrievalInstructionContent) *RetrievalInstructionContent {
	if c == nil {
		return nil
	}

	cp := *c

	return &cp
}

func cloneRetrievalInstruction(r *RetrievalInstruction) *RetrievalInstruction {
	cp := *r
	cp.Served = cloneRetrievalContent(r.Served)
	cp.Candidate = cloneRetrievalContent(r.Candidate)
	cp.Reasons = slices.Clone(r.Reasons)

	return &cp
}

// settledRetrieval returns r with its review outcome applied once the review deadline has passed.
func (b *InMemoryBackend) settledRetrieval(r *RetrievalInstruction) *RetrievalInstruction {
	cp := cloneRetrievalInstruction(r)

	if cp.LastTransition != retrievalCreating && cp.LastTransition != retrievalUpdating {
		return cp
	}

	if time.Duration(b.lifecycleDelay.Load()) > 0 && time.Now().Before(r.ReviewAt) {
		return cp
	}

	creating := cp.LastTransition == retrievalCreating
	cp.Reasons = reviewRetrievalContent(cp.Candidate)
	cp.UpdatedAt = r.ReviewAt

	switch {
	case len(cp.Reasons) > 0 && creating:
		cp.LastTransition = retrievalCreateFailed
	case len(cp.Reasons) > 0:
		cp.LastTransition = retrievalUpdateFailed
	default:
		cp.Served, cp.Description = cp.Candidate, cp.CandidateDesc
		cp.Status = retrievalStatusActive

		cp.LastTransition = retrievalUpdateSuccessful
		if creating {
			cp.LastTransition = retrievalCreateSuccessful
		}
	}

	cp.Candidate, cp.CandidateDesc = nil, ""

	return cp
}

func (b *InMemoryBackend) retrievalLocked(id string) (*RetrievalInstruction, error) {
	r, ok := b.retrievalInstructions.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: retrieval instruction %q not found", ErrNotFound, id)
	}

	*r = *b.settledRetrieval(r)

	return r, nil
}

func (b *InMemoryBackend) retrievalBusy(r *RetrievalInstruction) bool {
	return r.LastTransition == retrievalCreating || r.LastTransition == retrievalUpdating
}

// RetrievalInstructionConfig holds create fields.
type RetrievalInstructionConfig struct {
	Instruction *RetrievalInstructionContent
	Tags        map[string]string
	Name        string
	Description string
	ClientToken string
	KMSKeyARN   string
}

// CreateRetrievalInstruction stores a retrieval instruction pending content review.
func (b *InMemoryBackend) CreateRetrievalInstruction(
	ctx context.Context, cfg RetrievalInstructionConfig,
) (*RetrievalInstruction, error) {
	if cfg.Name == "" {
		return nil, fmt.Errorf("%w: name is required", ErrValidation)
	}

	if err := validateRetrievalContent(cfg.Instruction); err != nil {
		return nil, err
	}

	region := ctxRegion(ctx, b.defaultRegion)

	b.mu.Lock("CreateRetrievalInstruction")
	defer b.mu.Unlock()

	if prior := findByClientToken(b.retrievalInstructions, cfg.ClientToken,
		func(r *RetrievalInstruction) string { return r.ClientToken }, func(*RetrievalInstruction) bool { return true },
	); prior != nil {
		return cloneRetrievalInstruction(prior), nil
	}

	for _, r := range b.retrievalInstructions.All() {
		if r.Name == cfg.Name {
			return nil, fmt.Errorf("%w: retrieval instruction %q already exists", ErrAlreadyExists, cfg.Name)
		}
	}

	id := b.nextID("retrievalInstruction", &b.retrievalInstructionCounter)
	now := time.Now().UTC()
	r := &RetrievalInstruction{
		ID:             id,
		ARN:            b.buildRetrievalInstructionARN(region, id),
		Name:           cfg.Name,
		Status:         retrievalStatusInactive,
		LastTransition: retrievalCreating,
		Candidate:      cloneRetrievalContent(cfg.Instruction),
		CandidateDesc:  cfg.Description,
		KMSKeyARN:      cfg.KMSKeyARN,
		ClientToken:    cfg.ClientToken,
		CreatedAt:      now,
		UpdatedAt:      now,
		ReviewAt:       now.Add(time.Duration(b.lifecycleDelay.Load())),
	}

	b.retrievalInstructions.Put(r)
	b.tags[r.ARN] = maps.Clone(cfg.Tags)

	return cloneRetrievalInstruction(r), nil
}

// UpdateRetrievalInstruction replaces the content of an instruction, pending review.
func (b *InMemoryBackend) UpdateRetrievalInstruction(
	_ context.Context, id string, instruction *RetrievalInstructionContent, description string,
) (*RetrievalInstruction, error) {
	if err := validateRetrievalContent(instruction); err != nil {
		return nil, err
	}

	b.mu.Lock("UpdateRetrievalInstruction")
	defer b.mu.Unlock()

	r, err := b.retrievalLocked(id)
	if err != nil {
		return nil, err
	}

	if b.retrievalBusy(r) {
		return nil, fmt.Errorf("%w: retrieval instruction %q is %s", ErrResourceInUse, id, r.LastTransition)
	}

	now := time.Now().UTC()
	r.Candidate = cloneRetrievalContent(instruction)
	r.CandidateDesc = description
	r.LastTransition = retrievalUpdating
	r.Reasons = nil
	r.UpdatedAt = now
	r.ReviewAt = now.Add(time.Duration(b.lifecycleDelay.Load()))

	return cloneRetrievalInstruction(r), nil
}

// GetRetrievalInstruction returns the DRAFT instruction or a numbered version.
func (b *InMemoryBackend) GetRetrievalInstruction(
	_ context.Context, id, version string,
) (*RetrievalInstructionView, error) {
	b.mu.RLock("GetRetrievalInstruction")
	defer b.mu.RUnlock()

	raw, ok := b.retrievalInstructions.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: retrieval instruction %q not found", ErrNotFound, id)
	}

	r := b.settledRetrieval(raw)

	if version != "" && version != defaultAgentVersion {
		n, err := strconv.Atoi(version)
		if err != nil || n < 1 {
			return nil, fmt.Errorf(
				"%w: retrievalInstructionVersion %q is not DRAFT or a version number",
				ErrValidation,
				version,
			)
		}

		v, found := b.retrievalInstructionVersions.Get(retrievalVersionKey(id, n))
		if !found {
			return nil, fmt.Errorf("%w: version %q of retrieval instruction %q not found", ErrNotFound, version, id)
		}

		content := v.Content

		return &RetrievalInstructionView{
			ID: id, ARN: r.ARN, Name: r.Name, Description: v.Description, KMSKeyARN: r.KMSKeyARN,
			Status: retrievalStatusActive, LastTransition: retrievalCreateSuccessful, Version: version,
			CreatedAt: v.CreatedAt, UpdatedAt: v.CreatedAt, Instruction: &content,
		}, nil
	}

	view := &RetrievalInstructionView{
		ID: id, ARN: r.ARN, Name: r.Name, Description: r.Description, KMSKeyARN: r.KMSKeyARN,
		Status: r.Status, LastTransition: r.LastTransition, Version: defaultAgentVersion,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Instruction: r.Served,
	}

	if r.LastTransition == retrievalCreateFailed || r.LastTransition == retrievalUpdateFailed {
		view.Reasons = r.Reasons
	}

	if versions := b.retrievalInstructionVersionsByInstruction.Get(id); len(versions) > 0 {
		latest := 0

		for _, v := range versions {
			n, _ := strconv.Atoi(v.Version)
			latest = max(latest, n)
		}

		view.LatestVersion = strconv.Itoa(latest)
	}

	return view, nil
}

// DeleteRetrievalInstruction deletes the instruction, or one version of it.
func (b *InMemoryBackend) DeleteRetrievalInstruction(
	_ context.Context, id, version string,
) (string, string, error) {
	b.mu.Lock("DeleteRetrievalInstruction")
	defer b.mu.Unlock()

	r, err := b.retrievalLocked(id)
	if err != nil {
		return "", "", err
	}

	if version != "" && version != defaultAgentVersion {
		n, convErr := strconv.Atoi(version)
		if convErr != nil || n < 1 {
			return "", "", fmt.Errorf(
				"%w: retrievalInstructionVersion %q is not DRAFT or a version number",
				ErrValidation,
				version,
			)
		}

		key := retrievalVersionKey(id, n)
		if !b.retrievalInstructionVersions.Has(key) {
			return "", "", fmt.Errorf("%w: version %q of retrieval instruction %q not found", ErrNotFound, version, id)
		}

		b.retrievalInstructionVersions.Delete(key)

		return r.ARN, version, nil
	}

	if version == defaultAgentVersion {
		return "", "", fmt.Errorf("%w: DRAFT cannot be deleted on its own", ErrValidation)
	}

	if b.retrievalBusy(r) {
		return "", "", fmt.Errorf("%w: retrieval instruction %q is %s", ErrResourceInUse, id, r.LastTransition)
	}

	if len(b.retrievalInstructionVersionsByInstruction.Get(id)) > 0 {
		return "", "", fmt.Errorf("%w: retrieval instruction %q still has versions", ErrResourceInUse, id)
	}

	b.retrievalInstructions.Delete(id)
	delete(b.tags, r.ARN)

	return r.ARN, "", nil
}

// RetrievalInstructionSummary is a ListRetrievalInstructions item.
type RetrievalInstructionSummary struct {
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
	ID             string    `json:"retrievalInstructionId"`
	ARN            string    `json:"retrievalInstructionArn"`
	Name           string    `json:"name"`
	Status         string    `json:"status"`
	LastTransition string    `json:"lastTransitionStatus"`
	Description    string    `json:"description,omitempty"`
}

// ListRetrievalInstructions lists instructions, optionally by status.
func (b *InMemoryBackend) ListRetrievalInstructions(
	_ context.Context, status string, maxResults int, nextToken string,
) ([]*RetrievalInstructionSummary, string, error) {
	if err := validateEnum("status", status, []string{retrievalStatusActive, retrievalStatusInactive}); err != nil {
		return nil, "", err
	}

	b.mu.RLock("ListRetrievalInstructions")
	defer b.mu.RUnlock()

	var ids []string

	settled := map[string]*RetrievalInstruction{}

	for _, raw := range b.retrievalInstructions.All() {
		r := b.settledRetrieval(raw)
		if status == "" || r.Status == status {
			settled[r.ID] = r
			ids = append(ids, r.ID)
		}
	}

	slices.Sort(ids)

	ids, outToken := paginate(ids, nextToken, maxResults)
	out := make([]*RetrievalInstructionSummary, 0, len(ids))

	for _, id := range ids {
		r := settled[id]
		out = append(out, &RetrievalInstructionSummary{
			ID: r.ID, ARN: r.ARN, Name: r.Name, Status: r.Status, LastTransition: r.LastTransition,
			Description: r.Description, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		})
	}

	return out, outToken, nil
}

// CreateRetrievalInstructionVersion snapshots the reviewed content as the next version number.
func (b *InMemoryBackend) CreateRetrievalInstructionVersion(
	_ context.Context, id string, cfg VersionConfig,
) (*RetrievalInstructionVersion, string, error) {
	b.mu.Lock("CreateRetrievalInstructionVersion")
	defer b.mu.Unlock()

	r, err := b.retrievalLocked(id)
	if err != nil {
		return nil, "", err
	}

	if prior := findByClientToken(b.retrievalInstructionVersions, cfg.ClientToken,
		func(v *RetrievalInstructionVersion) string { return v.ClientToken },
		func(v *RetrievalInstructionVersion) bool { return v.InstructionID == id },
	); prior != nil {
		return prior, r.ARN, nil
	}

	if r.Served == nil {
		return nil, "", fmt.Errorf("%w: retrieval instruction %q has no reviewed content yet", ErrResourceInUse, id)
	}

	r.NextVersion++

	v := &RetrievalInstructionVersion{
		Key:           retrievalVersionKey(id, r.NextVersion),
		InstructionID: id,
		Version:       strconv.Itoa(r.NextVersion),
		Description:   cfg.Description,
		ClientToken:   cfg.ClientToken,
		Content:       *r.Served,
		CreatedAt:     time.Now().UTC(),
	}
	b.retrievalInstructionVersions.Put(v)

	return v, r.ARN, nil
}

// ListRetrievalInstructionVersions lists an instruction's versions in numeric order.
func (b *InMemoryBackend) ListRetrievalInstructionVersions(
	_ context.Context, id string, maxResults int, nextToken string,
) ([]*RetrievalInstructionVersion, string, error) {
	b.mu.RLock("ListRetrievalInstructionVersions")
	defer b.mu.RUnlock()

	if !b.retrievalInstructions.Has(id) {
		return nil, "", fmt.Errorf("%w: retrieval instruction %q not found", ErrNotFound, id)
	}

	versions := slices.Clone(b.retrievalInstructionVersionsByInstruction.Get(id))
	slices.SortFunc(versions, func(x, y *RetrievalInstructionVersion) int {
		a, _ := strconv.Atoi(x.Version)
		c, _ := strconv.Atoi(y.Version)

		return a - c
	})

	byVersion := make(map[string]*RetrievalInstructionVersion, len(versions))
	ids := make([]string, len(versions))

	for i, v := range versions {
		byVersion[v.Version] = v
		ids[i] = v.Version
	}

	ids, outToken := paginate(ids, nextToken, maxResults)
	out := make([]*RetrievalInstructionVersion, len(ids))

	for i, vid := range ids {
		out[i] = byVersion[vid]
	}

	return out, outToken, nil
}
