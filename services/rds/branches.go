package rds

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	branchStatusAvailable = "available"

	defaultBranchTTL         = 86400
	minBranchTTL             = 3600
	maxBranchTTL             = 7776000
	maxBranchesPerCluster    = 50
	defaultBranchMaxCapacity = 16.0
	minBranchCapacity        = 1.0
	maxBranchCapacity        = 64.0
	defaultBranchAutoPause   = 300
	minBranchAutoPause       = 300
	maxBranchAutoPause       = 86400
)

var branchNameRegex = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,62}$`)

// Branch is a copy-on-write branch of an Aurora PostgreSQL DB cluster.
type Branch struct {
	CreateTime            time.Time `json:"createTime"`
	ExpiryTime            time.Time `json:"expiryTime"`
	Name                  string    `json:"name"`
	Arn                   string    `json:"arn"`
	ResourceID            string    `json:"resourceId"`
	RootClusterID         string    `json:"rootClusterId"`
	RootArn               string    `json:"rootArn"`
	SourceArn             string    `json:"sourceArn"`
	SourceBranchArn       string    `json:"sourceBranchArn,omitempty"`
	SourceBranchName      string    `json:"sourceBranchName,omitempty"`
	ParameterGroup        string    `json:"parameterGroup,omitempty"`
	SubnetGroup           string    `json:"subnetGroup,omitempty"`
	Endpoint              string    `json:"endpoint"`
	Engine                string    `json:"engine"`
	EngineVersion         string    `json:"engineVersion"`
	Status                string    `json:"status"`
	SecurityGroups        []string  `json:"securityGroups,omitempty"`
	TTLSeconds            int64     `json:"ttlSeconds"`
	MaxCapacity           float64   `json:"maxCapacity"`
	Port                  int       `json:"port"`
	SecondsUntilAutoPause int       `json:"secondsUntilAutoPause"`
	HTTPEndpointEnabled   bool      `json:"httpEndpointEnabled,omitempty"`
	IAMAuthEnabled        bool      `json:"iamAuthEnabled,omitempty"`
}

// CreateBranchInput carries CreateBranch parameters.
type CreateBranchInput struct {
	Name                  string
	SourceCluster         string
	SourceBranch          string
	TTLSeconds            int64
	MaxCapacity           float64
	SecondsUntilAutoPause int
}

func branchKey(v *Branch) string { return v.Arn }

func (b *InMemoryBackend) pruneExpiredBranchesLocked(now time.Time) {
	for _, br := range b.branches.All() {
		if !now.Before(br.ExpiryTime) {
			b.branches.Delete(branchKey(br))
			delete(b.tags, br.Arn)
		}
	}
}

func (b *InMemoryBackend) branchArn(rootID, name string) string {
	return b.rdsARN("branch", normalizeID(rootID)+"/"+normalizeID(name))
}

func (b *InMemoryBackend) branchesOfLocked(rootID string) []*Branch {
	var out []*Branch
	for _, br := range b.branches.All() {
		if idEqual(br.RootClusterID, rootID) {
			out = append(out, br)
		}
	}
	slices.SortFunc(out, func(a, c *Branch) int { return a.CreateTime.Compare(c.CreateTime) })

	return out
}

const capacityStepDivisor = 2

func validateBranchScaling(in *CreateBranchInput) error {
	if in.MaxCapacity == 0 {
		in.MaxCapacity = defaultBranchMaxCapacity
	}
	if in.MaxCapacity < minBranchCapacity || in.MaxCapacity > maxBranchCapacity ||
		math.Mod(in.MaxCapacity*capacityStepDivisor, 1) != 0 {
		return fmt.Errorf("%w: MaxCapacity must be between %.0f and %.0f in steps of 0.5",
			ErrInvalidParameter, minBranchCapacity, maxBranchCapacity)
	}
	if in.SecondsUntilAutoPause == 0 {
		in.SecondsUntilAutoPause = defaultBranchAutoPause
	}
	if in.SecondsUntilAutoPause < minBranchAutoPause || in.SecondsUntilAutoPause > maxBranchAutoPause {
		return fmt.Errorf("%w: SecondsUntilAutoPause must be between %d and %d",
			ErrInvalidParameter, minBranchAutoPause, maxBranchAutoPause)
	}

	return nil
}

func (b *InMemoryBackend) findBranchLocked(ref, clusterRef string) (*Branch, bool) {
	if _, isARN := snapshotRef(ref); isARN {
		for _, br := range b.branches.All() {
			if br.Arn == ref {
				return br, true
			}
		}

		return nil, false
	}
	root := refID(clusterRef)
	for _, br := range b.branches.All() {
		if idEqual(br.Name, ref) && idEqual(br.RootClusterID, root) {
			return br, true
		}
	}

	return nil, false
}

func validateCreateBranch(in *CreateBranchInput) error {
	if !branchNameRegex.MatchString(in.Name) {
		return fmt.Errorf("%w: BranchName %q is invalid", ErrInvalidParameter, in.Name)
	}
	if in.SourceCluster == "" {
		return fmt.Errorf("%w: SourceDBClusterIdentifier is required", ErrInvalidParameter)
	}
	if in.SourceBranch != "" && in.TTLSeconds != 0 {
		return fmt.Errorf("%w: TtlSeconds cannot be combined with SourceBranchName", ErrInvalidParameterCombination)
	}
	if in.TTLSeconds == 0 {
		in.TTLSeconds = defaultBranchTTL
	}
	if in.SourceBranch == "" && (in.TTLSeconds < minBranchTTL || in.TTLSeconds > maxBranchTTL) {
		return fmt.Errorf("%w: TtlSeconds must be between %d and %d", ErrInvalidParameter, minBranchTTL, maxBranchTTL)
	}

	return validateBranchScaling(in)
}

// CreateBranch creates a branch of an Aurora PostgreSQL cluster or of one of its branches.
func (b *InMemoryBackend) CreateBranch(in CreateBranchInput) (*Branch, error) {
	if err := validateCreateBranch(&in); err != nil {
		return nil, err
	}
	now := time.Now().UTC()

	b.mu.Lock("CreateBranch")
	defer b.mu.Unlock()
	b.pruneExpiredBranchesLocked(now)

	c, ok := b.clusters.Get(normalizeID(refID(in.SourceCluster)))
	if !ok {
		return nil, fmt.Errorf("%w: cluster %s not found", ErrClusterNotFound, in.SourceCluster)
	}
	if c.Engine != engineAuroraPostgresql {
		return nil, fmt.Errorf("%w: branches require an Aurora PostgreSQL cluster", ErrInvalidBranchSource)
	}
	if c.Status != instanceStatusAvailable {
		return nil, fmt.Errorf("%w: cluster %s is %s", ErrInvalidDBClusterStateFault, in.SourceCluster, c.Status)
	}
	existing := b.branchesOfLocked(c.DBClusterIdentifier)
	if slices.ContainsFunc(existing, func(br *Branch) bool { return idEqual(br.Name, in.Name) }) {
		return nil, fmt.Errorf("%w: %s", ErrBranchAlreadyExists, in.Name)
	}
	if len(existing) >= maxBranchesPerCluster {
		return nil, fmt.Errorf("%w: cluster %s already has %d branches", ErrBranchQuotaExceeded,
			c.DBClusterIdentifier, maxBranchesPerCluster)
	}
	br := b.newBranchLocked(c, in, now)
	if in.SourceBranch != "" {
		if err := b.inheritSourceBranchLocked(br, c.DBClusterIdentifier, in.SourceBranch, now); err != nil {
			return nil, err
		}
	}
	b.branches.Put(br)
	cp := *br

	return &cp, nil
}

func (b *InMemoryBackend) inheritSourceBranchLocked(br *Branch, rootID, ref string, now time.Time) error {
	src, found := b.findBranchLocked(ref, rootID)
	if !found || !idEqual(src.RootClusterID, rootID) {
		return fmt.Errorf("%w: source branch %s not found", ErrBranchNotFound, ref)
	}
	if err := validateSourceBranch(src, now); err != nil {
		return err
	}
	br.SourceArn, br.SourceBranchArn, br.SourceBranchName, br.ExpiryTime = src.Arn, src.Arn, src.Name, src.ExpiryTime
	br.TTLSeconds = int64(src.ExpiryTime.Sub(now).Seconds())

	return nil
}

func validateSourceBranch(src *Branch, now time.Time) error {
	switch {
	case src.Status != branchStatusAvailable:
		return fmt.Errorf("%w: source branch %s is %s", ErrInvalidBranchState, src.Name, src.Status)
	case src.SourceBranchArn != "":
		return fmt.Errorf("%w: source branch %s was itself created from a branch", ErrInvalidBranchSource, src.Name)
	case src.ExpiryTime.Sub(now) < minBranchTTL*time.Second:
		return fmt.Errorf(
			"%w: source branch %s expires in less than %d seconds",
			ErrInvalidBranchSource,
			src.Name,
			minBranchTTL,
		)
	}

	return nil
}

func (b *InMemoryBackend) newBranchLocked(c *DBCluster, in CreateBranchInput, now time.Time) *Branch {
	rid := awsid.New("branch-")
	sgs := make([]string, 0, len(c.VpcSecurityGroups))
	for _, sg := range c.VpcSecurityGroups {
		sgs = append(sgs, sg.VpcSecurityGroupID)
	}

	return &Branch{
		Name:                  in.Name,
		Arn:                   b.branchArn(c.DBClusterIdentifier, in.Name),
		ResourceID:            rid,
		RootClusterID:         c.DBClusterIdentifier,
		RootArn:               c.DBClusterArn,
		SourceArn:             c.DBClusterArn,
		ParameterGroup:        c.DBClusterParameterGroupName,
		SubnetGroup:           c.DBSubnetGroupName,
		Endpoint:              fmt.Sprintf("%s.%s.%s.rds.amazonaws.com", normalizeID(in.Name), rid, b.region),
		Engine:                c.Engine,
		EngineVersion:         c.EngineVersion,
		Status:                branchStatusAvailable,
		SecurityGroups:        sgs,
		Port:                  c.Port,
		CreateTime:            now,
		ExpiryTime:            now.Add(time.Duration(in.TTLSeconds) * time.Second),
		TTLSeconds:            in.TTLSeconds,
		MaxCapacity:           in.MaxCapacity,
		SecondsUntilAutoPause: in.SecondsUntilAutoPause,
		HTTPEndpointEnabled:   c.HTTPEndpointEnabled,
		IAMAuthEnabled:        c.IAMDatabaseAuthenticationEnabled,
	}
}

// DeleteBranch deletes a branch that has no dependent branches.
func (b *InMemoryBackend) DeleteBranch(ref, clusterID string) (*Branch, error) {
	b.mu.Lock("DeleteBranch")
	defer b.mu.Unlock()
	b.pruneExpiredBranchesLocked(time.Now().UTC())

	br, ok := b.findBranchLocked(ref, clusterID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrBranchNotFound, ref)
	}
	if !idEqual(br.RootClusterID, refID(clusterID)) {
		return nil, fmt.Errorf("%w: %s does not belong to cluster %s", ErrBranchNotFound, ref, clusterID)
	}
	for _, other := range b.branches.All() {
		if other.SourceBranchArn == br.Arn {
			return nil, fmt.Errorf("%w: branch %s has dependent branch %s", ErrInvalidBranchState, br.Name, other.Name)
		}
	}
	cp := *br
	cp.Status = clusterGroupStatusDeleting
	b.branches.Delete(branchKey(br))
	delete(b.tags, br.Arn)

	return &cp, nil
}

func (b *InMemoryBackend) deleteBranchesForClusterLocked(clusterID string) {
	for _, br := range b.branchesOfLocked(clusterID) {
		b.branches.Delete(branchKey(br))
		delete(b.tags, br.Arn)
	}
}

func branchMatches(br *Branch, filters map[string][]string) bool {
	for name, vals := range filters {
		var ok bool
		switch name {
		case "root-db-cluster-identifier":
			ok = slices.ContainsFunc(vals, func(v string) bool { return idEqual(refID(v), br.RootClusterID) })
		case "source-branch":
			ok = br.SourceBranchArn != "" && slices.ContainsFunc(vals, func(v string) bool {
				return v == br.SourceBranchArn || idEqual(v, br.SourceBranchName)
			})
		case "status":
			ok = slices.Contains(vals, br.Status)
		}
		if !ok {
			return false
		}
	}

	return true
}

// DescribeBranches lists branches.
func (b *InMemoryBackend) DescribeBranches(
	ref, clusterID string, filters map[string][]string,
) ([]Branch, error) {
	if err := checkFilterNames(filters, "root-db-cluster-identifier", "source-branch", "status"); err != nil {
		return nil, err
	}
	if _, isARN := snapshotRef(ref); ref != "" && !isARN && clusterID == "" {
		return nil, fmt.Errorf("%w: a branch name requires DBClusterIdentifier", ErrInvalidParameterCombination)
	}

	b.mu.RLock("DescribeBranches")
	defer b.mu.RUnlock()

	now := time.Now().UTC()
	out := make([]Branch, 0)
	for _, br := range b.branches.All() {
		if !now.Before(br.ExpiryTime) || !branchMatches(br, filters) {
			continue
		}
		if clusterID != "" && !idEqual(br.RootClusterID, refID(clusterID)) {
			continue
		}
		if ref != "" && !b.isBranchRef(br, ref, clusterID) {
			continue
		}
		out = append(out, *br)
	}
	if ref != "" && len(out) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrBranchNotFound, ref)
	}

	return out, nil
}

func (b *InMemoryBackend) isBranchRef(br *Branch, ref, clusterID string) bool {
	found, ok := b.findBranchLocked(ref, clusterID)

	return ok && found.Arn == br.Arn
}
