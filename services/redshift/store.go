package redshift

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
	"github.com/blackbirdworks/gopherstack/pkgs/tags"
)

// clusterIDRegex matches valid Redshift ClusterIdentifier values:
// begins with a letter, only lowercase letters/digits/hyphens, 1-63 chars.
var clusterIDRegex = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// Named status constants for cluster and resource states.
const (
	clusterStatusAvailable       = "available"
	partnerStatusActive          = "Active"
	dataShareStatusAuthorized    = "AUTHORIZED"
	dataShareStatusActive        = "ACTIVE"
	endpointAuthStatusAuthorized = "Authorized"
	ingressStatusAuthorized      = "authorized"
	resizeStatusCancelled        = "CANCELLED"
	resizeStatusSucceeded        = "SUCCEEDED"
	clusterTypeMultiNode         = "multi-node"
	clusterTypeSingleNode        = "single-node"
	defaultNodeType              = "dc2.large"
	defaultDBName                = "dev"
	defaultMasterUsername        = "admin"
	defaultPort                  = 5439
	qev2IdcOnboardStatusComplete = "COMPLETED"

	// defaultAutomatedSnapshotRetentionPeriod/defaultManualSnapshotRetentionPeriod
	// match CreateClusterInput's documented defaults (redshift@v1.65.4
	// api_op_CreateCluster.go: "Default: 1" / ManualSnapshotRetentionPeriod's
	// "-1" meaning retained indefinitely).
	defaultAutomatedSnapshotRetentionPeriod = 1
	defaultManualSnapshotRetentionPeriod    = -1
	minAutomatedSnapshotRetentionPeriod     = 0
	maxAutomatedSnapshotRetentionPeriod     = 35
	indefiniteManualSnapshotRetentionPeriod = -1
	minManualSnapshotRetentionPeriod        = 1
	maxManualSnapshotRetentionPeriod        = 3653
)

// InMemoryBackend is the in-memory store for Redshift clusters.
type InMemoryBackend struct {
	dnsRegistrar   DNSRegistrar
	slClock        func() time.Time
	engine         *dbEngine
	registry       *store.Registry
	customDomains  *store.Table[CustomDomainAssociation]
	events         *store.Table[Event]
	partners       *store.Table[Partner]
	dataShares     *store.Table[DataShare]
	securityGroups *store.Table[ClusterSecurityGroup]
	snapshots      *store.Table[Snapshot]
	endpointAuths  *store.Table[EndpointAuthorization]
	// activeResizes is intentionally NOT a store.Table: ResizeProgress carries
	// no ClusterIdentifier field of its own, so its key (clusterID) is not a
	// pure function of the value -- see store_setup.go.
	activeResizes   map[string]*ResizeProgress
	parameterGroups *store.Table[ClusterParameterGroup]
	subnetGroups    *store.Table[ClusterSubnetGroup]
	// loggingStatuses is intentionally NOT a store.Table; see activeResizes above.
	loggingStatuses    map[string]*LoggingStatus
	eventSubscriptions *store.Table[EventSubscription]
	clusters           *store.Table[Cluster]
	snapshotCopyGrants *store.Table[SnapshotCopyGrant]
	snapshotSchedules  *store.Table[SnapshotSchedule]
	usageLimits        *store.Table[UsageLimit]
	authProfiles       *store.Table[AuthenticationProfile]
	resourcePolicies   *store.Table[ResourcePolicy]
	tableRestores      *store.Table[TableRestoreStatus]
	// snapshotCopyConfigs is intentionally NOT a store.Table; see activeResizes above.
	snapshotCopyConfigs    map[string]*SnapshotCopyConfig
	hsmClientCerts         *store.Table[HsmClientCertificate]
	hsmConfigs             *store.Table[HsmConfiguration]
	reservedNodes          *store.Table[ReservedNode]
	scheduledActions       *store.Table[ScheduledAction]
	slScheduledActions     *store.Table[ServerlessScheduledAction]
	integrations           *store.Table[Integration]
	idcApplications        *store.Table[IdcApplication]
	qev2IdcApplications    *store.Table[Qev2IdcApplication]
	accountAttributes      *store.Table[AccountAttributes]
	slExpressConfig        *store.Table[ExpressConfig]
	slRoleAssociations     *store.Table[RoleAssociation]
	slNamespaces           *store.Table[Namespace]
	slWorkgroups           *store.Table[Workgroup]
	slSnapshots            *store.Table[ServerlessSnapshot]
	slUsageLimits          *store.Table[ServerlessUsageLimit]
	slResourceTags         *store.Table[slResourceTagSet]
	slCustomDomains        *store.Table[ServerlessCustomDomainAssociation]
	slResourcePolicies     *store.Table[ServerlessResourcePolicy]
	slSnapshotCopyConfig   *store.Table[ServerlessSnapshotCopyConfiguration]
	slRecoveryPoints       *store.Table[RecoveryPoint]
	slTableRestoreStatuses *store.Table[ServerlessTableRestoreStatus]
	slEndpointAccesses     *store.Table[ServerlessEndpointAccess]
	slLakehouseConfig      *store.Table[ServerlessLakehouseConfig]
	slReservations         *store.Table[Reservation]
	endpointAccesses       *store.Table[EndpointAccess]
	namespaceRegistrations *store.Table[NamespaceRegistration]
	clusterLakehouseConfig *store.Table[ClusterLakehouseConfig]
	// clusterTransitions holds in-flight lifecycle state, intentionally never
	// persisted (see Restore) and keyed externally by cluster ID.
	clusterTransitions map[string]*clusterTransition
	// tableRestoreReadyAt holds the pending IN_PROGRESS -> SUCCEEDED deadline
	// for a classic (non-Serverless) table restore, keyed by
	// TableRestoreRequestID; intentionally never persisted, same rationale as
	// clusterTransitions.
	tableRestoreReadyAt     map[string]time.Time
	slPending               map[string]*slTransition
	slNsPasswords           map[string]string
	mu                      *lockmetrics.RWMutex
	reconcileStop           chan struct{}
	region                  string
	accountID               string
	slNamespaceIdx          sortedStringIndex
	slWorkgroupIdx          sortedStringIndex
	slSnapshotIdx           sortedStringIndex
	slUsageLimitIdx         sortedStringIndex
	slScheduledActionIdx    sortedStringIndex
	slCustomDomainIdx       sortedStringIndex
	slSnapshotCopyConfigIdx sortedStringIndex
	slRecoveryPointIdx      sortedStringIndex
	slTableRestoreStatusIdx sortedStringIndex
	slEndpointAccessIdx     sortedStringIndex
	slReservationIdx        sortedStringIndex
	reconcileWG             sync.WaitGroup
	clusterActivationDelay  time.Duration
	slLifecycleDelay        time.Duration
	reconcileInterval       time.Duration
	reconcileMu             sync.Mutex
	reconcileOn             bool
	closed                  bool
}

// NewInMemoryBackend creates a new InMemoryBackend.
func NewInMemoryBackend(accountID, region string) *InMemoryBackend {
	b := &InMemoryBackend{
		activeResizes:       make(map[string]*ResizeProgress),
		loggingStatuses:     make(map[string]*LoggingStatus),
		snapshotCopyConfigs: make(map[string]*SnapshotCopyConfig),
		clusterTransitions:  make(map[string]*clusterTransition),
		tableRestoreReadyAt: make(map[string]time.Time),
		slPending:           make(map[string]*slTransition),
		accountID:           accountID,
		region:              region,
		mu:                  lockmetrics.New("redshift"),
		registry:            store.NewRegistry(),
	}

	registerAllTables(b)

	return b
}

// Reset clears all backend state while preserving configuration.
func (b *InMemoryBackend) Reset() {
	b.mu.Lock("Reset")
	defer b.mu.Unlock()

	for _, c := range b.clusters.All() {
		c.Tags.Close()
	}

	b.dropAllUnitsLocked()
	b.registry.ResetAll()
	b.activeResizes = make(map[string]*ResizeProgress)
	b.loggingStatuses = make(map[string]*LoggingStatus)
	b.snapshotCopyConfigs = make(map[string]*SnapshotCopyConfig)
	b.clusterTransitions = make(map[string]*clusterTransition)
	b.tableRestoreReadyAt = make(map[string]time.Time)
	b.slPending = make(map[string]*slTransition)
	b.slNsPasswords = nil
	b.resetServerlessIndexes()
}

// Region returns the AWS region this backend is configured for.
func (b *InMemoryBackend) Region() string { return b.region }

// AccountID returns the AWS account ID this backend is configured for.
func (b *InMemoryBackend) AccountID() string { return b.accountID }

// SetDNSRegistrar wires a DNS server so Redshift cluster hostnames are auto-registered.
func (b *InMemoryBackend) SetDNSRegistrar(dns DNSRegistrar) {
	b.mu.Lock("SetDNSRegistrar")
	defer b.mu.Unlock()
	b.dnsRegistrar = dns
}

// SetClusterActivationDelay sets how long a new cluster stays "creating"; zero (default) is instant.
func (b *InMemoryBackend) SetClusterActivationDelay(d time.Duration) {
	b.mu.Lock("SetClusterActivationDelay")
	defer b.mu.Unlock()
	b.clusterActivationDelay = d
}

// cloneCluster returns a deep copy of a Cluster, excluding the live Tags pointer.
// The caller receives a value copy with a nil Tags field; use Tags.Clone() to get tag data.
func cloneCluster(c *Cluster) Cluster {
	cp := *c
	// Tags is a live pointer; callers that need tag data must call c.Tags.Clone() separately.
	// Setting to nil prevents callers from accidentally mutating the backend via the copy.
	cp.Tags = nil

	return cp
}

// validateClusterAssociationsLocked checks that every referenced cluster
// security group and the cluster parameter group (if any) already exist.
// Caller must hold b.mu. Extracted from CreateCluster to keep its cyclop
// score down.
func (b *InMemoryBackend) validateClusterAssociationsLocked(
	clusterSecurityGroups []string,
	clusterParameterGroupName string,
) error {
	for _, sgName := range clusterSecurityGroups {
		if _, exists := b.securityGroups.Get(sgName); !exists {
			return fmt.Errorf("%w: security group %s not found", ErrSecurityGroupNotFound, sgName)
		}
	}

	if clusterParameterGroupName != "" {
		if _, exists := b.parameterGroups.Get(clusterParameterGroupName); !exists {
			return fmt.Errorf("%w: parameter group %s not found", ErrParameterGroupNotFound, clusterParameterGroupName)
		}
	}

	return nil
}

// CreateClusterOptions groups CreateCluster's optional fields not already
// covered by its required positional arguments (real CreateClusterInput,
// redshift@v1.65.4 api_op_CreateCluster.go, has ~40 fields; this backend
// models the documented-default subset gopherstack-xhu2t scoped in).
//
// AllowVersionUpgrade and ExtraComputeForAutomaticOptimization are tri-state
// pointers because their zero value ("not specified") must be distinguished
// from an explicit "false" -- both default true/false respectively per their
// own docs, matching ModifyClusterOptions' existing Encrypted/
// EnhancedVpcRouting/PubliclyAccessible convention.
type CreateClusterOptions struct {
	AllowVersionUpgrade                  *bool
	AutomatedSnapshotRetentionPeriod     *int
	ManualSnapshotRetentionPeriod        *int
	Settings                             ClusterSettings
	DefaultIamRoleArn                    string
	ClusterSubnetGroupName               string
	AvailabilityZone                     string
	ClusterType                          string
	MasterUserPassword                   string
	VpcSecurityGroupIDs                  []string
	Port                                 int
	NumberOfNodes                        int
	ExtraComputeForAutomaticOptimization bool
}

// validateClusterID checks ClusterIdentifier against the real API's format
// rules (must start with a letter, contain only lowercase letters/digits/
// hyphens, not end with a hyphen, not contain consecutive hyphens).
func validateClusterID(id string) error {
	if id == "" {
		return fmt.Errorf("%w: ClusterIdentifier is required", ErrInvalidParameter)
	}

	if !clusterIDRegex.MatchString(id) || strings.HasSuffix(id, "-") || strings.Contains(id, "--") {
		return fmt.Errorf(
			"%w: ClusterIdentifier %q is invalid (must start with a letter, "+
				"contain only lowercase letters/digits/hyphens, not end with a hyphen, "+
				"not contain consecutive hyphens, max 63 chars)",
			ErrInvalidParameter, id,
		)
	}

	return nil
}

// resolveClusterRetentionPeriods validates and resolves CreateCluster's
// snapshot-retention options, defaulting any left unset.
func resolveClusterRetentionPeriods(opts CreateClusterOptions) (int, int, error) {
	automated := defaultAutomatedSnapshotRetentionPeriod
	if opts.AutomatedSnapshotRetentionPeriod != nil {
		automated = *opts.AutomatedSnapshotRetentionPeriod
		if automated < minAutomatedSnapshotRetentionPeriod || automated > maxAutomatedSnapshotRetentionPeriod {
			return 0, 0, fmt.Errorf(
				"%w: AutomatedSnapshotRetentionPeriod must be between %d and %d",
				ErrInvalidParameter, minAutomatedSnapshotRetentionPeriod, maxAutomatedSnapshotRetentionPeriod,
			)
		}
	}

	manual := defaultManualSnapshotRetentionPeriod
	if opts.ManualSnapshotRetentionPeriod != nil {
		manual = *opts.ManualSnapshotRetentionPeriod
		if manual != indefiniteManualSnapshotRetentionPeriod &&
			(manual < minManualSnapshotRetentionPeriod || manual > maxManualSnapshotRetentionPeriod) {
			return 0, 0, fmt.Errorf(
				"%w: ManualSnapshotRetentionPeriod must be -1 or between %d and %d",
				ErrInvalidParameter, minManualSnapshotRetentionPeriod, maxManualSnapshotRetentionPeriod,
			)
		}
	}

	return automated, manual, nil
}

// resolveClusterCreateDefaults fills in CreateCluster's defaulted fields.
func resolveClusterCreateDefaults(nodeType, dbName, masterUser string, port int) (string, string, string, int) {
	if nodeType == "" {
		nodeType = defaultNodeType
	}
	if dbName == "" {
		dbName = defaultDBName
	}
	if masterUser == "" {
		masterUser = defaultMasterUsername
	}
	if port == 0 {
		port = defaultPort
	}

	return nodeType, dbName, masterUser, port
}

// CreateCluster creates a new Redshift cluster. clusterSecurityGroups and
// clusterParameterGroupName associate the cluster with existing
// ClusterSecurityGroup/ClusterParameterGroup resources (real
// CreateClusterInput.ClusterSecurityGroups/ClusterParameterGroupName); a
// group or parameter group that does not already exist is rejected, matching
// CreateCluster's declared ClusterSecurityGroupNotFound/
// ClusterParameterGroupNotFound errors.
func (b *InMemoryBackend) CreateCluster(
	id, nodeType, dbName, masterUser string,
	clusterSecurityGroups []string,
	clusterParameterGroupName string,
	opts CreateClusterOptions,
) (*Cluster, error) {
	if err := validateClusterID(id); err != nil {
		return nil, err
	}

	automatedRetention, manualRetention, err := resolveClusterRetentionPeriods(opts)
	if err != nil {
		return nil, err
	}

	allowVersionUpgrade := true
	if opts.AllowVersionUpgrade != nil {
		allowVersionUpgrade = *opts.AllowVersionUpgrade
	}

	b.mu.Lock("CreateCluster")
	defer b.mu.Unlock()

	if _, exists := b.clusters.Get(id); exists {
		return nil, fmt.Errorf("%w: cluster %s already exists", ErrClusterAlreadyExists, id)
	}

	if err = b.validateClusterAssociationsLocked(clusterSecurityGroups, clusterParameterGroupName); err != nil {
		return nil, err
	}

	nodeType, dbName, masterUser, port := resolveClusterCreateDefaults(nodeType, dbName, masterUser, opts.Port)

	if err = validateNodeType(nodeType); err != nil {
		return nil, err
	}

	clusterType, numberOfNodes, err := resolveClusterTopology(opts.ClusterType, opts.NumberOfNodes)
	if err != nil {
		return nil, err
	}

	endpoint := fmt.Sprintf("%s.%s.%s.redshift.amazonaws.com", id, b.accountID, b.region)

	initialStatus := clusterStatusAvailable
	if b.clusterActivationDelay > 0 || b.engine != nil {
		initialStatus = clusterStatusCreating
	}

	cluster := &Cluster{
		ClusterIdentifier:                    id,
		NodeType:                             nodeType,
		ClusterType:                          clusterType,
		Endpoint:                             endpoint,
		Status:                               initialStatus,
		DBName:                               dbName,
		MasterUsername:                       masterUser,
		Port:                                 port,
		NumberOfNodes:                        numberOfNodes,
		Tags:                                 tags.New("redshift.cluster." + id + ".tags"),
		ClusterSecurityGroups:                clusterSecurityGroups,
		ClusterParameterGroupName:            clusterParameterGroupName,
		VpcSecurityGroupIDs:                  opts.VpcSecurityGroupIDs,
		AvailabilityZone:                     opts.AvailabilityZone,
		ClusterSubnetGroupName:               opts.ClusterSubnetGroupName,
		DefaultIamRoleArn:                    opts.DefaultIamRoleArn,
		AllowVersionUpgrade:                  allowVersionUpgrade,
		AutomatedSnapshotRetentionPeriod:     automatedRetention,
		ManualSnapshotRetentionPeriod:        manualRetention,
		ExtraComputeForAutomaticOptimization: opts.ExtraComputeForAutomaticOptimization,
	}

	if err = b.applyClusterSettingsLocked(cluster, opts.Settings); err != nil {
		return nil, err
	}

	b.clusters.Put(cluster)

	// Schedule the creating→available transition instead of spawning an
	// unmanaged per-cluster goroutine. The managed reconciler (or a lazy read)
	// advances it, so cluster deletion and Reset cancel it deterministically.
	if b.clusterActivationDelay > 0 && b.engine == nil {
		b.scheduleClusterTransitionLocked(id, &clusterTransition{
			effectiveAt: time.Now().Add(b.clusterActivationDelay),
			status:      clusterStatusAvailable,
		})
	}

	if b.dnsRegistrar != nil {
		b.dnsRegistrar.Register(endpoint)
	}

	b.provisionClusterLocked(cluster, opts.MasterUserPassword)

	cp := cloneCluster(cluster)

	return &cp, nil
}

// DeleteCluster removes the cluster with the given identifier.
func (b *InMemoryBackend) DeleteCluster(id string) (*Cluster, error) {
	b.advanceClusterStates(time.Now())

	b.mu.Lock("DeleteCluster")
	defer b.mu.Unlock()

	cluster, exists := b.clusters.Get(id)
	if !exists {
		return nil, fmt.Errorf("%w: cluster %s not found", ErrClusterNotFound, id)
	}

	if cluster.Status == clusterStatusDeleting {
		return nil, fmt.Errorf("%w: cluster %s is already being deleted", ErrClusterInvalidState, id)
	}

	b.dropUnitLocked(id)

	// When an activation delay is configured, model AWS's asynchronous deletion:
	// the cluster enters "deleting" and is removed by the reconciler once the
	// delay elapses. This supersedes any pending creating→available transition.
	if b.clusterActivationDelay > 0 {
		cluster.Status = clusterStatusDeleting
		cp := cloneCluster(cluster)
		b.scheduleClusterTransitionLocked(id, &clusterTransition{
			effectiveAt: time.Now().Add(b.clusterActivationDelay),
			remove:      true,
		})

		return &cp, nil
	}

	cp := cloneCluster(cluster)
	cp.Status = clusterStatusDeleting
	delete(b.clusterTransitions, id)
	delete(b.loggingStatuses, id)
	cluster.Tags.Close()
	b.clusters.Delete(id)

	if b.dnsRegistrar != nil {
		b.dnsRegistrar.Deregister(cp.Endpoint)
	}

	return &cp, nil
}

// DescribeClusters returns clusters. If id is non-empty, returns only that cluster.
// When marker and maxRecords are used, returns a page of results sorted by ClusterIdentifier.
// tagKeys/tagValues are applied to the full set before pagination, matching
// real AWS's "any tag whose key is in tagKeys OR whose value is in
// tagValues" semantics (DescribeClustersInput doc, redshift@v1.65.4
// api_op_DescribeClusters.go) — filtering the already-paginated page would
// both short a matching page and let a tag-filtered client outrun matches
// sitting past the cursor.
func (b *InMemoryBackend) DescribeClusters(
	id, marker string, maxRecords int, tagKeys, tagValues []string,
) ([]Cluster, string, error) {
	// Advance any due lifecycle transitions before reading so SDK waiters that
	// poll DescribeClusters always observe the current state, even when the
	// background reconciler is not running.
	b.advanceClusterStates(time.Now())

	b.mu.RLock("DescribeClusters")
	defer b.mu.RUnlock()

	if id != "" {
		c, exists := b.clusters.Get(id)
		if !exists {
			return nil, "", fmt.Errorf("%w: cluster %s not found", ErrClusterNotFound, id)
		}

		return []Cluster{cloneCluster(c)}, "", nil
	}

	// Snapshot returns every cluster ordered by key (ClusterIdentifier)
	// ascending, matching the previous sort.Strings(ids) behaviour.
	sorted := b.clusters.Snapshot()

	if len(tagKeys) > 0 || len(tagValues) > 0 {
		filtered := make([]*Cluster, 0, len(sorted))

		for _, c := range sorted {
			if clusterMatchesTagKeysOrValues(c.Tags, tagKeys, tagValues) {
				filtered = append(filtered, c)
			}
		}

		sorted = filtered
	}

	// Advance past the marker (exclusive — marker is the last ID on the previous page).
	if marker != "" {
		cut := 0
		for cut < len(sorted) && sorted[cut].ClusterIdentifier <= marker {
			cut++
		}

		sorted = sorted[cut:]
	}

	nextMarker := ""
	if maxRecords > 0 && len(sorted) > maxRecords {
		sorted = sorted[:maxRecords]
		nextMarker = sorted[len(sorted)-1].ClusterIdentifier
	}

	clusters := make([]Cluster, 0, len(sorted))
	for _, c := range sorted {
		clusters = append(clusters, cloneCluster(c))
	}

	return clusters, nextMarker, nil
}

// clusterMatchesTagKeysOrValues reports whether t has any tag whose key is
// in tagKeys or whose value is in tagValues. An empty t or nil t never
// matches a non-empty filter.
func clusterMatchesTagKeysOrValues(t *tags.Tags, tagKeys, tagValues []string) bool {
	if t == nil {
		return false
	}

	matched := false
	t.Range(func(k, v string) bool {
		if slices.Contains(tagKeys, k) || slices.Contains(tagValues, v) {
			matched = true

			return false
		}

		return true
	})

	return matched
}
