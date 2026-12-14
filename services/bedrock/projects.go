package bedrock

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	defaultProjectID    = "default"
	projectIDPrefix     = "proj_"
	projectStatusActive = "active"
	projectStatusArch   = "archived"
	projectArnResource  = "project/"
)

func validProjectRetentionModes() []string {
	return []string{"default", "none", "aws_review", "provider_data_share", "inherit"}
}

// Project is a named workload boundary (CreateProject and friends).
type Project struct {
	CreatedAt         time.Time  `json:"createdAt"`
	ArchivedAt        *time.Time `json:"archivedAt,omitempty"`
	ID                string     `json:"id"`
	Arn               string     `json:"arn"`
	Name              string     `json:"name"`
	Status            string     `json:"status"`
	DataRetentionMode string     `json:"dataRetentionMode"`
	Tags              []Tag      `json:"tags,omitempty"`
}

func projectsKeyFn(v *Project) string { return v.ID }

func copyProject(p *Project) *Project {
	cp := *p
	cp.Tags = copyTags(p.Tags)

	if p.ArchivedAt != nil {
		t := *p.ArchivedAt
		cp.ArchivedAt = &t
	}

	return &cp
}

func validateProjectRetentionMode(mode string) error {
	if !slices.Contains(validProjectRetentionModes(), mode) {
		return fmt.Errorf("%w: dataRetention.mode must be one of %s",
			ErrValidation, strings.Join(validProjectRetentionModes(), "|"))
	}

	return nil
}

func (b *InMemoryBackend) projectARN(id string) string {
	return arn.Build("bedrock", b.region, b.accountID, projectArnResource+id)
}

// ensureDefaultProjectLocked seeds the account's default project when absent.
func (b *InMemoryBackend) ensureDefaultProjectLocked() {
	if _, ok := b.projects.Get(defaultProjectID); ok {
		return
	}

	b.projects.Put(&Project{
		ID:                defaultProjectID,
		Arn:               b.projectARN(defaultProjectID),
		Name:              defaultProjectID,
		Status:            projectStatusActive,
		DataRetentionMode: dataRetentionModeInherit,
		CreatedAt:         time.Now().UTC(),
	})
}

// resolveProjectLocked finds a project by id or ARN; an ARN from another
// account, region or partition is a ValidationException.
func (b *InMemoryBackend) resolveProjectLocked(identifier string) (*Project, error) {
	if identifier == "" {
		return nil, fmt.Errorf("%w: projectIdentifier is required", ErrValidation)
	}

	id := identifier

	if strings.HasPrefix(identifier, "arn:") {
		prefix := b.projectARN("")
		if !strings.HasPrefix(identifier, prefix) {
			return nil, fmt.Errorf("%w: project ARN %q is not in this account and Region", ErrValidation, identifier)
		}

		id = strings.TrimPrefix(identifier, prefix)
	}

	b.ensureDefaultProjectLocked()

	p, ok := b.projects.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: project %s not found", ErrNotFound, identifier)
	}

	return p, nil
}

// resolveNamedProjectLocked is resolveProjectLocked for operations that reject the default project.
func (b *InMemoryBackend) resolveNamedProjectLocked(identifier string) (*Project, error) {
	p, err := b.resolveProjectLocked(identifier)
	if err != nil {
		return nil, err
	}

	if p.ID == defaultProjectID {
		return nil, fmt.Errorf("%w: the default project is not supported by this operation", ErrValidation)
	}

	return p, nil
}

func projectMutable(p *Project) error {
	if p.Status == projectStatusArch {
		return fmt.Errorf("%w: project %s is archived", ErrAlreadyExists, p.ID)
	}

	return nil
}

// CreateProject creates a named project; an empty mode defaults to inherit.
func (b *InMemoryBackend) CreateProject(name, mode string, tags []Tag) (*Project, error) {
	if name == "" {
		return nil, fmt.Errorf("%w: name is required", ErrValidation)
	}

	if mode == "" {
		mode = dataRetentionModeInherit
	}

	if err := validateProjectRetentionMode(mode); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateProject")
	defer b.mu.Unlock()

	id := awsid.New(projectIDPrefix)
	p := &Project{
		ID:                id,
		Arn:               b.projectARN(id),
		Name:              name,
		Status:            projectStatusActive,
		DataRetentionMode: mode,
		CreatedAt:         time.Now().UTC(),
		Tags:              copyTags(tags),
	}
	b.projects.Put(p)

	return copyProject(p), nil
}

// GetProject returns a project by id or ARN.
func (b *InMemoryBackend) GetProject(identifier string) (*Project, error) {
	b.mu.Lock("GetProject")
	defer b.mu.Unlock()

	p, err := b.resolveProjectLocked(identifier)
	if err != nil {
		return nil, err
	}

	return copyProject(p), nil
}

// ListProjects returns projects oldest first, optionally filtered by status.
func (b *InMemoryBackend) ListProjects(
	statusFilter string,
	maxResults int,
	nextToken string,
) ([]*Project, string, error) {
	if statusFilter != "" && statusFilter != projectStatusActive && statusFilter != projectStatusArch {
		return nil, "", fmt.Errorf("%w: statusFilter must be active or archived", ErrValidation)
	}

	b.mu.Lock("ListProjects")
	defer b.mu.Unlock()

	b.ensureDefaultProjectLocked()

	list := make([]*Project, 0, b.projects.Len())

	for _, p := range b.projects.All() {
		if statusFilter == "" || p.Status == statusFilter {
			list = append(list, copyProject(p))
		}
	}

	slices.SortFunc(list, func(x, y *Project) int {
		if c := x.CreatedAt.Compare(y.CreatedAt); c != 0 {
			return c
		}

		return strings.Compare(x.ID, y.ID)
	})

	page, token := paginate(list, maxResults, nextToken)

	return page, token, nil
}

// UpdateProject renames a project and/or changes its data retention mode; nil members are left unchanged.
func (b *InMemoryBackend) UpdateProject(identifier string, name, mode *string) (*Project, error) {
	if name != nil && *name == "" {
		return nil, fmt.Errorf("%w: name must not be empty", ErrValidation)
	}

	if mode != nil {
		if err := validateProjectRetentionMode(*mode); err != nil {
			return nil, err
		}
	}

	b.mu.Lock("UpdateProject")
	defer b.mu.Unlock()

	p, err := b.resolveProjectLocked(identifier)
	if err != nil {
		return nil, err
	}

	if err = projectMutable(p); err != nil {
		return nil, err
	}

	if name != nil {
		p.Name = *name
	}

	if mode != nil {
		p.DataRetentionMode = *mode
	}

	return copyProject(p), nil
}

// ArchiveProject archives a named project; archiving an archived project returns it unchanged.
func (b *InMemoryBackend) ArchiveProject(identifier string) (*Project, error) {
	b.mu.Lock("ArchiveProject")
	defer b.mu.Unlock()

	p, err := b.resolveNamedProjectLocked(identifier)
	if err != nil {
		return nil, err
	}

	if p.Status != projectStatusArch {
		now := time.Now().UTC()
		p.Status = projectStatusArch
		p.ArchivedAt = &now
	}

	return copyProject(p), nil
}
