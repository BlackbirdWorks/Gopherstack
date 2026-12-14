package textract

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	projectIDLen      = 12
	listProjectsLimit = 1000
	insightsJobIDLen  = 17
)

func buildProjectARN(region, accountID, id string) string {
	return arn.Build("textract", region, accountID, "project/"+id)
}

func cloneProject(p *Project) *Project {
	cp := *p
	cp.Tags = cloneTags(p.Tags)
	if p.Encryption != nil {
		enc := *p.Encryption
		enc.KmsEncryptionContext = maps.Clone(p.Encryption.KmsEncryptionContext)
		cp.Encryption = &enc
	}

	return &cp
}

func validState(s string) bool { return s == stateEnabled || s == stateDisabled }

func validateStates(states map[string]*StateConfig) error {
	for name, st := range states {
		if st != nil && !validState(st.State) {
			return fmt.Errorf("%w: %s.State must be ENABLED or DISABLED", errInvalidRequest, name)
		}
	}

	return nil
}

func validateUniqueMembers(name string, vals, allowed []string) error {
	seen := make(map[string]bool, len(vals))
	for _, v := range vals {
		if !slices.Contains(allowed, v) {
			return fmt.Errorf("%w: %s contains invalid value %q", errInvalidRequest, name, v)
		}
		if seen[v] {
			return fmt.Errorf("%w: %s contains duplicate value %q", errInvalidRequest, name, v)
		}
		seen[v] = true
	}

	return nil
}

func validateExtraction(c *ExtractionConfig) error {
	if c.BoundingBox == nil || c.Granularity == nil || c.OutputFormat == nil ||
		c.OutputFormat.AdditionalFileFormat == nil || c.OutputFormat.TextFormat == nil {
		return fmt.Errorf("%w: ExtractionConfiguration is missing required members", errInvalidRequest)
	}
	err := validateStates(map[string]*StateConfig{
		"BoundingBox":          c.BoundingBox,
		"AdditionalFileFormat": c.OutputFormat.AdditionalFileFormat,
	})
	if err != nil {
		return err
	}
	if err = validateUniqueMembers("Granularity.Types", c.Granularity.Types,
		[]string{"DOCUMENT", "PAGE", "ELEMENT", "WORD", blockTypeLine}); err != nil {
		return err
	}
	tf := c.OutputFormat.TextFormat.Types
	if err = validateUniqueMembers(
		"TextFormat.Types",
		tf,
		[]string{"PLAIN_TEXT", "MARKDOWN", "HTML", outputFormatCSV},
	); err != nil {
		return err
	}
	if len(tf) == 1 && tf[0] == outputFormatCSV {
		return fmt.Errorf("%w: TextFormat.Types can't be only CSV", errInvalidRequest)
	}

	return nil
}

func validateSensitiveData(c *SensitiveDataConfig) error {
	if !slices.Contains([]string{"DETECTION", "DETECTION_AND_REDACTION", detectionDisabled}, c.DetectionMode) {
		return fmt.Errorf("%w: invalid DetectionMode %q", errInvalidRequest, c.DetectionMode)
	}
	pii := c.PiiEntitiesConfiguration
	if pii == nil {
		return nil
	}
	if pii.RedactionMaskMode != "PII" && pii.RedactionMaskMode != "ENTITY_TYPE" {
		return fmt.Errorf("%w: invalid RedactionMaskMode %q", errInvalidRequest, pii.RedactionMaskMode)
	}
	seen := make(map[string]bool, len(pii.PiiEntityTypes))
	for _, t := range pii.PiiEntityTypes {
		if t == "" || seen[t] {
			return fmt.Errorf("%w: PiiEntityTypes must be unique and non-empty", errInvalidRequest)
		}
		seen[t] = true
	}

	return nil
}

func validateProjectConfigs(p *Project) error {
	if p.Extraction != nil {
		if err := validateExtraction(p.Extraction); err != nil {
			return err
		}
	}
	if p.Custom != nil && len(p.Custom.FallbackBlueprints) > 0 && len(p.Custom.Blueprints) == 0 {
		return fmt.Errorf("%w: FallbackBlueprints requires at least one blueprint in Blueprints", errInvalidRequest)
	}
	if p.Generative != nil {
		if err := validateStates(map[string]*StateConfig{
			"FigureCaption": p.Generative.FigureCaption, "Summarization": p.Generative.Summarization,
		}); err != nil {
			return err
		}
	}
	if p.SensitiveData != nil {
		if err := validateSensitiveData(p.SensitiveData); err != nil {
			return err
		}
	}
	if p.Splitter != nil && !validState(p.Splitter.State) {
		return fmt.Errorf("%w: SplitterConfiguration.State must be ENABLED or DISABLED", errInvalidRequest)
	}

	return nil
}

func (b *InMemoryBackend) checkBlueprintRefsLocked(refs []BlueprintRef) error {
	for _, r := range refs {
		bp, ok := b.blueprints.Get(r.BlueprintArn)
		if !ok {
			return fmt.Errorf("%w: blueprint %s not found", ErrResourceNotFound, r.BlueprintArn)
		}
		if r.BlueprintVersion != "" &&
			!slices.ContainsFunc(
				bp.Versions,
				func(v BlueprintVersion) bool { return v.Version == r.BlueprintVersion },
			) {
			return fmt.Errorf(
				"%w: blueprint %s has no version %s",
				ErrResourceNotFound,
				r.BlueprintArn,
				r.BlueprintVersion,
			)
		}
	}

	return nil
}

func (b *InMemoryBackend) checkProjectBlueprintsLocked(c *CustomConfig) error {
	if c == nil {
		return nil
	}

	return b.checkBlueprintRefsLocked(slices.Concat(c.Blueprints, c.FallbackBlueprints))
}

// CreateProject stores a new project, replaying an identical request that reuses a ClientRequestToken.
func (b *InMemoryBackend) CreateProject(ctx context.Context, in *Project) (*Project, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, fmt.Errorf("%w: ProjectName is required", errInvalidRequest)
	}
	if in.Extraction == nil {
		return nil, fmt.Errorf("%w: ExtractionConfiguration is required", errInvalidRequest)
	}
	if err := validateProjectConfigs(in); err != nil {
		return nil, err
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("CreateProject")
	defer b.mu.Unlock()

	for _, p := range b.projects.All() {
		if p.Region != region {
			continue
		}
		if in.ClientRequestToken != "" && p.ClientRequestToken == in.ClientRequestToken {
			if p.Name != in.Name {
				return nil, fmt.Errorf(
					"%w: ClientRequestToken was used with a different request",
					ErrIdempotentMismatch,
				)
			}

			return cloneProject(p), nil
		}
		if p.Name == in.Name {
			return nil, fmt.Errorf("%w: project %q already exists", ErrConflict, in.Name)
		}
	}
	if err := b.checkProjectBlueprintsLocked(in.Custom); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	p := cloneProject(in)
	p.ARN = buildProjectARN(region, b.accountID, awsid.NewN("", projectIDLen))
	p.Region = region
	p.Status = projectStatusDone
	p.CreationTime = now
	p.LastModifiedTime = now
	b.projects.Put(p)

	return cloneProject(p), nil
}

// GetProject returns the project.
func (b *InMemoryBackend) GetProject(_ context.Context, projectARN string) (*Project, error) {
	b.mu.RLock("GetProject")
	defer b.mu.RUnlock()

	p, ok := b.projects.Get(projectARN)
	if !ok {
		return nil, fmt.Errorf("%w: project %s not found", ErrResourceNotFound, projectARN)
	}

	return cloneProject(p), nil
}

// UpdateProject replaces each configuration the request supplies and leaves the rest untouched.
func (b *InMemoryBackend) UpdateProject(
	_ context.Context,
	projectARN string,
	in *Project,
	setDescription bool,
) (*Project, error) {
	if err := validateProjectConfigs(in); err != nil {
		return nil, err
	}

	b.mu.Lock("UpdateProject")
	defer b.mu.Unlock()

	p, ok := b.projects.Get(projectARN)
	if !ok {
		return nil, fmt.Errorf("%w: project %s not found", ErrResourceNotFound, projectARN)
	}
	if err := b.checkProjectBlueprintsLocked(in.Custom); err != nil {
		return nil, err
	}

	if in.Extraction != nil {
		p.Extraction = in.Extraction
	}
	if in.Custom != nil {
		p.Custom = in.Custom
	}
	if in.Generative != nil {
		p.Generative = in.Generative
	}
	if in.SensitiveData != nil {
		p.SensitiveData = in.SensitiveData
	}
	if in.Splitter != nil {
		p.Splitter = in.Splitter
	}
	if in.Encryption != nil {
		ctxMap := p.Encryption
		p.Encryption = in.Encryption
		if in.Encryption.KmsEncryptionContext == nil && ctxMap != nil {
			p.Encryption.KmsEncryptionContext = ctxMap.KmsEncryptionContext
		}
	}
	if setDescription {
		p.Description = in.Description
	}
	p.Status = projectStatusDone
	p.LastModifiedTime = time.Now().UTC()

	return cloneProject(p), nil
}

// DeleteProject removes the project.
func (b *InMemoryBackend) DeleteProject(_ context.Context, projectARN string) error {
	b.mu.Lock("DeleteProject")
	defer b.mu.Unlock()

	if !b.projects.Delete(projectARN) {
		return fmt.Errorf("%w: project %s not found", ErrResourceNotFound, projectARN)
	}

	return nil
}

// ListProjectsInput carries the ListProjects filter and paging.
type ListProjectsInput struct {
	BlueprintArn     string
	BlueprintVersion string
	NextToken        string
	MaxResults       int
}

// ListProjects lists the region's projects by name.
func (b *InMemoryBackend) ListProjects(ctx context.Context, in ListProjectsInput) page.Page[Project] {
	region := getRegion(ctx, b.region)

	b.mu.RLock("ListProjects")
	defer b.mu.RUnlock()

	all := make([]Project, 0, b.projects.Len())
	for _, p := range b.projects.All() {
		if p.Region != region {
			continue
		}
		if in.BlueprintArn != "" && !projectUsesBlueprint(p, in.BlueprintArn, in.BlueprintVersion) {
			continue
		}
		all = append(all, *cloneProject(p))
	}
	slices.SortFunc(all, func(a, c Project) int { return strings.Compare(a.Name, c.Name) })

	return page.New(all, in.NextToken, in.MaxResults, listProjectsLimit)
}

func projectUsesBlueprint(p *Project, blueprintARN, version string) bool {
	if p.Custom == nil {
		return false
	}

	return slices.ContainsFunc(
		slices.Concat(p.Custom.Blueprints, p.Custom.FallbackBlueprints),
		func(r BlueprintRef) bool {
			return r.BlueprintArn == blueprintARN && (version == "" || r.BlueprintVersion == version)
		},
	)
}
