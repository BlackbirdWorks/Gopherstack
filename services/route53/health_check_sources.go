package route53

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
	svcTags "github.com/blackbirdworks/gopherstack/pkgs/tags"
)

const (
	sourceStatusCreatePending   = "CREATE_PENDING"
	sourceStatusCreateCompleted = "CREATE_COMPLETED"
	sourceStatusDeletePending   = "DELETE_PENDING"

	// healthCheckSourceSettleDelay is how long a source stays in its *_PENDING status.
	healthCheckSourceSettleDelay = 2 * time.Second

	endpointTypePrivate = "PRIVATE"
	endpointTypePublic  = "PUBLIC"

	tagResourceTypeHealthCheckSource = "healthchecksource"
	healthCheckSourceListDefaultMax  = 100
)

// SubnetConfiguration is one subnet (and its security groups) of a health check source.
type SubnetConfiguration struct {
	AvailabilityZoneID  string   `json:"availabilityZoneId,omitempty"`
	SubnetID            string   `json:"subnetId"`
	SecurityGroupIDList []string `json:"securityGroupIdList,omitempty"`
}

// HealthCheckSourceConfig is the VPC placement of a health check source.
type HealthCheckSourceConfig struct {
	VpcID                   string                `json:"vpcId"`
	SubnetConfigurationList []SubnetConfiguration `json:"subnetConfigurationList"`
}

// HealthCheckSource is where private endpoint health check requests originate.
type HealthCheckSource struct {
	CreatedAt       time.Time               `json:"createdAt"`
	DeletedAt       *time.Time              `json:"deletedAt,omitempty"`
	ID              string                  `json:"id"`
	CallerReference string                  `json:"callerReference"`
	Config          HealthCheckSourceConfig `json:"config"`
}

func healthCheckSourceKeyFn(v *HealthCheckSource) string { return v.ID }

// Status derives the lifecycle status from the clock; a source never fails in the emulator.
func (s *HealthCheckSource) Status(now time.Time) string {
	if s.DeletedAt != nil {
		return sourceStatusDeletePending
	}

	if now.Sub(s.CreatedAt) < healthCheckSourceSettleDelay {
		return sourceStatusCreatePending
	}

	return sourceStatusCreateCompleted
}

func (s *HealthCheckSource) gone(now time.Time) bool {
	return s.DeletedAt != nil && now.Sub(*s.DeletedAt) >= healthCheckSourceSettleDelay
}

func cloneSourceConfig(c HealthCheckSourceConfig) HealthCheckSourceConfig {
	out := HealthCheckSourceConfig{VpcID: c.VpcID}
	for _, sn := range c.SubnetConfigurationList {
		sn.SecurityGroupIDList = slices.Clone(sn.SecurityGroupIDList)
		out.SubnetConfigurationList = append(out.SubnetConfigurationList, sn)
	}

	return out
}

func validateSourceConfig(c HealthCheckSourceConfig) error {
	if strings.TrimSpace(c.VpcID) == "" {
		return fmt.Errorf("%w: HealthCheckSourceConfig.VpcId is required", ErrInvalidInput)
	}

	if len(c.SubnetConfigurationList) == 0 {
		return fmt.Errorf("%w: HealthCheckSourceConfig.SubnetConfigurationList must contain at least one subnet",
			ErrInvalidInput)
	}

	for _, sn := range c.SubnetConfigurationList {
		if strings.TrimSpace(sn.SubnetID) == "" || len(sn.SecurityGroupIDList) == 0 {
			return fmt.Errorf("%w: every subnet needs a SubnetId and at least one security group", ErrInvalidInput)
		}
	}

	return nil
}

// liveSourceLocked returns a source that has not finished deleting. Callers must hold b.mu.
func (b *InMemoryBackend) liveSourceLocked(id string, now time.Time) (*HealthCheckSource, error) {
	src, ok := b.healthCheckSources.Get(id)
	if !ok || src.gone(now) {
		return nil, fmt.Errorf("%w: health check source %s not found", ErrHealthCheckSourceNotFound, id)
	}

	return src, nil
}

func (b *InMemoryBackend) purgeGoneSourcesLocked(now time.Time) {
	for _, src := range b.healthCheckSources.All() {
		if src.gone(now) {
			b.healthCheckSources.Delete(src.ID)
			delete(b.tags, src.ID)
		}
	}
}

// HealthCheckSourceView is a source with its derived status.
type HealthCheckSourceView struct {
	Status string
	HealthCheckSource
}

func viewSource(s *HealthCheckSource, now time.Time) HealthCheckSourceView {
	cp := *s
	cp.Config = cloneSourceConfig(s.Config)

	return HealthCheckSourceView{HealthCheckSource: cp, Status: s.Status(now)}
}

// CreateHealthCheckSource creates a source, or returns the existing one for a repeated CallerReference.
func (b *InMemoryBackend) CreateHealthCheckSource(
	callerRef string,
	cfg HealthCheckSourceConfig,
	tags map[string]string,
) (HealthCheckSourceView, error) {
	if callerRef == "" {
		return HealthCheckSourceView{}, fmt.Errorf("%w: CallerReference is required", ErrInvalidInput)
	}

	if err := validateSourceConfig(cfg); err != nil {
		return HealthCheckSourceView{}, err
	}

	b.mu.Lock("CreateHealthCheckSource")
	defer b.mu.Unlock()

	now := time.Now()
	b.purgeGoneSourcesLocked(now)

	for _, existing := range b.healthCheckSources.All() {
		if existing.CallerReference != callerRef {
			continue
		}

		if reflect.DeepEqual(existing.Config, cfg) {
			return viewSource(existing, now), nil
		}

		return HealthCheckSourceView{}, fmt.Errorf(
			"%w: a health check source already exists for CallerReference %s with different settings",
			ErrHealthCheckSourceAlreadyExists, callerRef)
	}

	src := &HealthCheckSource{
		ID:              awsid.New("hcs-"),
		CallerReference: callerRef,
		Config:          cloneSourceConfig(cfg),
		CreatedAt:       now,
	}
	b.healthCheckSources.Put(src)

	if len(tags) > 0 {
		b.tags[src.ID] = svcTags.New("route53." + src.ID + ".tags")
		b.tags[src.ID].Merge(maps.Clone(tags))
	}

	return viewSource(src, now), nil
}

// GetHealthCheckSource returns a source that has not finished deleting.
func (b *InMemoryBackend) GetHealthCheckSource(id string) (HealthCheckSourceView, error) {
	b.mu.RLock("GetHealthCheckSource")
	defer b.mu.RUnlock()

	now := time.Now()

	src, err := b.liveSourceLocked(id, now)
	if err != nil {
		return HealthCheckSourceView{}, err
	}

	return viewSource(src, now), nil
}

// ListHealthCheckSources pages the sources that have not finished deleting, ordered by ID.
func (b *InMemoryBackend) ListHealthCheckSources(
	nextToken string,
	maxResults int,
) (page.Page[HealthCheckSourceView], error) {
	if err := page.ValidateToken(nextToken); err != nil {
		return page.Page[HealthCheckSourceView]{}, fmt.Errorf("%w: NextToken is not valid", ErrInvalidPaginationToken)
	}

	b.mu.RLock("ListHealthCheckSources")
	defer b.mu.RUnlock()

	now := time.Now()
	all := make([]HealthCheckSourceView, 0, b.healthCheckSources.Len())

	for _, src := range b.healthCheckSources.All() {
		if !src.gone(now) {
			all = append(all, viewSource(src, now))
		}
	}

	slices.SortFunc(all, func(a, c HealthCheckSourceView) int { return strings.Compare(a.ID, c.ID) })

	return page.New(all, nextToken, maxResults, healthCheckSourceListDefaultMax), nil
}

// DeleteHealthCheckSource starts deleting a source that no health check references.
func (b *InMemoryBackend) DeleteHealthCheckSource(id string) (HealthCheckSourceView, error) {
	b.mu.Lock("DeleteHealthCheckSource")
	defer b.mu.Unlock()

	now := time.Now()
	b.purgeGoneSourcesLocked(now)

	src, err := b.liveSourceLocked(id, now)
	if err != nil {
		return HealthCheckSourceView{}, err
	}

	if src.DeletedAt != nil {
		return viewSource(src, now), nil
	}

	if src.Status(now) == sourceStatusCreatePending {
		return HealthCheckSourceView{}, fmt.Errorf(
			"%w: health check source %s is still being created", ErrInvalidInput, id)
	}

	for _, hc := range b.healthChecks.All() {
		if hc.Config.HealthCheckSourceID == id {
			return HealthCheckSourceView{}, fmt.Errorf(
				"%w: health check source %s is used by health check %s", ErrInvalidInput, id, hc.ID)
		}
	}

	src.DeletedAt = &now

	return viewSource(src, now), nil
}

// ListHealthChecksBySource pages the health checks that use a source, ordered by ID.
func (b *InMemoryBackend) ListHealthChecksBySource(
	sourceID, marker string,
	maxItems int,
) (page.Page[HealthCheck], error) {
	b.mu.RLock("ListHealthChecksBySource")
	defer b.mu.RUnlock()

	if _, err := b.liveSourceLocked(sourceID, time.Now()); err != nil {
		return page.Page[HealthCheck]{}, err
	}

	var all []HealthCheck

	for _, hc := range b.healthChecks.All() {
		if hc.Config.HealthCheckSourceID == sourceID {
			all = append(all, *hc)
		}
	}

	slices.SortFunc(all, func(a, c HealthCheck) int { return strings.Compare(a.ID, c.ID) })

	return page.New(all, marker, maxItems, route53DefaultMaxItems), nil
}

// validateEndpointLocked checks a health check config's private-endpoint settings. Callers must hold b.mu.
func (b *InMemoryBackend) validateEndpointLocked(cfg HealthCheckConfig) error {
	switch cfg.EndpointType {
	case "", endpointTypePublic, endpointTypePrivate:
	default:
		return fmt.Errorf("%w: EndpointType must be PUBLIC or PRIVATE", ErrInvalidInput)
	}

	if cfg.EndpointType != endpointTypePrivate {
		if cfg.HealthCheckSourceID != "" {
			return fmt.Errorf("%w: HealthCheckSourceId applies only to PRIVATE health checks", ErrInvalidInput)
		}

		return nil
	}

	if cfg.HealthCheckSourceID == "" {
		return fmt.Errorf("%w: HealthCheckSourceId is required when EndpointType is PRIVATE", ErrInvalidInput)
	}

	now := time.Now()

	src, err := b.liveSourceLocked(cfg.HealthCheckSourceID, now)
	if err != nil {
		return err
	}

	if src.Status(now) != sourceStatusCreateCompleted {
		return fmt.Errorf("%w: health check source %s is not CREATE_COMPLETED", ErrInvalidInput, src.ID)
	}

	return nil
}
