package sagemaker

import (
	"context"
	"math"
	"regexp"
	"slices"
	"sort"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

const (
	gatewayStatusCreating = "CREATING"
	gatewayStatusActive   = "ACTIVE"
	gatewayStatusUpdating = "UPDATING"
	gatewayStatusDeleting = "DELETING"

	gatewayMemberAdding   = "ADDING"
	gatewayMemberActive   = "ACTIVE"
	gatewayMemberRemoving = "REMOVING"

	gatewayIDLen         = 12
	gatewayMaxMembers    = 10
	gatewayMaxNameLen    = 63
	gatewayWeightSlack   = 0.001
	gatewayDefaultWeight = float32(0.25)

	previewTransitionDelay = 300 * time.Millisecond
)

var gatewayIDPattern = regexp.MustCompile(`^[a-z0-9]{12}$`)

// GlobalInferenceGatewayMember identifies an in-cluster inference gateway.
type GlobalInferenceGatewayMember struct {
	ClusterArn string `json:"ClusterArn"`
	Name       string `json:"Name"`
	Namespace  string `json:"Namespace"`
}

// GlobalInferenceGatewayMemberState is a member with its lifecycle status.
type GlobalInferenceGatewayMemberState struct {
	GlobalInferenceGatewayMember
	Status        string `json:"Status"`
	FailureReason string `json:"FailureReason,omitempty"`
}

// GlobalInferenceGatewayRoutingWeights are the four routing signal weights.
type GlobalInferenceGatewayRoutingWeights struct {
	ErrorRate       *float32 `json:"ErrorRate,omitempty"`
	KVHeadroom      *float32 `json:"KVHeadroom,omitempty"`
	QueueDepth      *float32 `json:"QueueDepth,omitempty"`
	RegionProximity *float32 `json:"RegionProximity,omitempty"`
}

// GlobalInferenceGatewayRouting is the routing configuration of a global gateway.
type GlobalInferenceGatewayRouting struct {
	Weights *GlobalInferenceGatewayRoutingWeights `json:"Weights"`
}

// GlobalInferenceGateway fronts in-cluster inference gateways across HyperPod clusters.
type GlobalInferenceGateway struct {
	CreationTime awstime.EpochTime              `json:"CreationTime"`
	Routing      *GlobalInferenceGatewayRouting `json:"Routing"`
	Tags         map[string]string              `json:"Tags,omitempty"`
	idemKey
	Arn              string                              `json:"Arn"`
	ID               string                              `json:"Id"`
	Name             string                              `json:"Name"`
	ExecutionRoleArn string                              `json:"ExecutionRoleArn"`
	Status           string                              `json:"Status"`
	FailureReason    string                              `json:"FailureReason,omitempty"`
	Members          []GlobalInferenceGatewayMemberState `json:"Members"`
}

func globalGatewayKey(v *GlobalInferenceGateway) string { return v.ID }

func cloneGlobalGateway(g *GlobalInferenceGateway) *GlobalInferenceGateway {
	cp := *g
	cp.Members = slices.Clone(g.Members)

	if g.Routing != nil && g.Routing.Weights != nil {
		w := *g.Routing.Weights
		cp.Routing = &GlobalInferenceGatewayRouting{Weights: &w}
	}

	return &cp
}

func (b *InMemoryBackend) globalGatewaysStore(r string) *store.Table[GlobalInferenceGateway] {
	return regionTable(b.registry, b.globalGateways, "globalInferenceGateways", r, globalGatewayKey)
}

func (b *InMemoryBackend) globalGatewaysStoreRO(r string) *store.Table[GlobalInferenceGateway] {
	return regionTableRO(b.globalGateways, r, globalGatewayKey)
}

// advanceLocked runs fn under the write lock after the preview transition delay.
// Call with b.mu held.
func (b *InMemoryBackend) advanceLocked(op string, fn func()) {
	b.runDelayed(b.lifecycleCtx, previewTransitionDelay, func() {
		b.mu.Lock(op)
		defer b.mu.Unlock()

		fn()
	})
}

func validateRoutingWeights(r *GlobalInferenceGatewayRouting) (*GlobalInferenceGatewayRouting, error) {
	if r == nil || r.Weights == nil {
		return nil, validationErr("Routing.Weights is required")
	}

	w := r.Weights
	vals := []*float32{w.ErrorRate, w.KVHeadroom, w.QueueDepth, w.RegionProximity}
	set := 0

	var sum float64

	for _, v := range vals {
		if v == nil {
			continue
		}

		set++

		if *v < 0 || *v > 1 {
			return nil, validationErr("routing weights must be between 0 and 1")
		}

		sum += float64(*v)
	}

	if set != len(vals) {
		return nil, validationErr("specify all four routing weights or none")
	}

	if math.Abs(sum-1) > gatewayWeightSlack {
		return nil, validationErr("routing weights must sum to 1.0")
	}

	cp := *w

	return &GlobalInferenceGatewayRouting{Weights: &cp}, nil
}

func defaultGatewayRouting() *GlobalInferenceGatewayRouting {
	e, k, q, p := gatewayDefaultWeight, gatewayDefaultWeight, gatewayDefaultWeight, gatewayDefaultWeight

	return &GlobalInferenceGatewayRouting{Weights: &GlobalInferenceGatewayRoutingWeights{
		ErrorRate: &e, KVHeadroom: &k, QueueDepth: &q, RegionProximity: &p,
	}}
}

// validateGatewayMemberLocked checks the member's cluster ARN and that the cluster exists.
func (b *InMemoryBackend) validateGatewayMemberLocked(m GlobalInferenceGatewayMember) error {
	if m.ClusterArn == "" || m.Name == "" || m.Namespace == "" {
		return validationErr("gateway members require ClusterArn, Name and Namespace")
	}

	region, account, ok := arnRegionAccount(m.ClusterArn)
	if !ok || account != b.accountID {
		return validationErr("ClusterArn %q must be a SageMaker cluster in this account", m.ClusterArn)
	}

	if _, found := b.clusterARNIndexStoreRO(region)[m.ClusterArn]; !found {
		return resourceNotFound("cluster", m.ClusterArn)
	}

	return nil
}

// gatewayMemberOwnerLocked returns the global gateway that already holds member m.
func (b *InMemoryBackend) gatewayMemberOwnerLocked(
	region string,
	m GlobalInferenceGatewayMember,
) *GlobalInferenceGateway {
	for _, g := range b.globalGatewaysStoreRO(region).All() {
		for _, have := range g.Members {
			if have.GlobalInferenceGatewayMember == m {
				return g
			}
		}
	}

	return nil
}

// resolveGlobalGatewayLocked finds a gateway by name, ARN or ID.
func (b *InMemoryBackend) resolveGlobalGatewayLocked(region, identifier string) (*GlobalInferenceGateway, bool) {
	tbl := b.globalGatewaysStoreRO(region)

	if id, ok := arnResource(identifier, "global-inference-gateway"); ok {
		identifier = id
	}

	if g, ok := tbl.Get(identifier); ok {
		return g, true
	}

	for _, g := range tbl.All() {
		if g.Name == identifier {
			return g, true
		}
	}

	return nil, false
}

// CreateGlobalInferenceGatewayOptions holds CreateGlobalInferenceGateway input.
type CreateGlobalInferenceGatewayOptions struct {
	Routing          *GlobalInferenceGatewayRouting
	Tags             map[string]string
	Idem             idemKey
	Name             string
	ExecutionRoleArn string
	Gateways         []GlobalInferenceGatewayMember
}

// CreateGlobalInferenceGateway creates a global inference gateway in CREATING status.
func (b *InMemoryBackend) CreateGlobalInferenceGateway(
	ctx context.Context, opts CreateGlobalInferenceGatewayOptions,
) (*GlobalInferenceGateway, error) {
	routing := defaultGatewayRouting()

	if opts.Routing != nil {
		var err error
		if routing, err = validateRoutingWeights(opts.Routing); err != nil {
			return nil, err
		}
	}

	if len(opts.Name) > gatewayMaxNameLen || gatewayIDPattern.MatchString(opts.Name) {
		return nil, validationErr(
			"Name must be at most %d characters and can't be 12 lowercase letters or digits",
			gatewayMaxNameLen,
		)
	}

	if !roleArnPattern.MatchString(opts.ExecutionRoleArn) {
		return nil, validationErr("ExecutionRoleArn must be an IAM role ARN")
	}

	if n := len(opts.Gateways); n < 1 || n > gatewayMaxMembers {
		return nil, validationErr("Gateways must contain 1 to %d entries", gatewayMaxMembers)
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("CreateGlobalInferenceGateway")
	defer b.mu.Unlock()

	if cur, ok := b.findGatewayByNameLocked(region, opts.Name); ok {
		same, err := opts.Idem.matches(cur.idemKey)
		if err != nil {
			return nil, err
		}

		if same {
			return cloneGlobalGateway(cur), nil
		}

		return nil, resourceInUse("global inference gateway %q already exists", opts.Name)
	}

	members, err := b.newGatewayMembersLocked(region, opts.Gateways)
	if err != nil {
		return nil, err
	}

	id := awsid.NewN("", gatewayIDLen)
	g := &GlobalInferenceGateway{
		Arn:              arn.Build(sagemakerService, region, b.accountID, "global-inference-gateway/"+id),
		ID:               id,
		Name:             opts.Name,
		ExecutionRoleArn: opts.ExecutionRoleArn,
		Status:           gatewayStatusCreating,
		Routing:          routing,
		Members:          members,
		Tags:             mergeTags(nil, opts.Tags),
		CreationTime:     awstime.NewEpochTime(time.Now()),
		idemKey:          opts.Idem,
	}
	b.globalGatewaysStore(region).Put(g)
	b.advanceLocked("CreateGlobalInferenceGateway.transition", func() {
		cur, ok := b.globalGatewaysStore(region).Get(id)
		if !ok || cur.Status != gatewayStatusCreating {
			return
		}

		cur.Status = gatewayStatusActive
		for i := range cur.Members {
			cur.Members[i].Status = gatewayMemberActive
		}
	})

	return cloneGlobalGateway(g), nil
}

func (b *InMemoryBackend) findGatewayByNameLocked(region, name string) (*GlobalInferenceGateway, bool) {
	for _, g := range b.globalGatewaysStoreRO(region).All() {
		if g.Name == name {
			return g, true
		}
	}

	return nil, false
}

func (b *InMemoryBackend) newGatewayMembersLocked(
	region string, members []GlobalInferenceGatewayMember,
) ([]GlobalInferenceGatewayMemberState, error) {
	out := make([]GlobalInferenceGatewayMemberState, 0, len(members))

	for _, m := range members {
		if err := b.validateGatewayMemberLocked(m); err != nil {
			return nil, err
		}

		if slices.ContainsFunc(
			out,
			func(s GlobalInferenceGatewayMemberState) bool { return s.GlobalInferenceGatewayMember == m },
		) {
			return nil, validationErr("duplicate in-cluster inference gateway %q", m.Name)
		}

		if owner := b.gatewayMemberOwnerLocked(region, m); owner != nil {
			return nil, resourceInUse(
				"in-cluster inference gateway %q already belongs to global inference gateway %q",
				m.Name,
				owner.Name,
			)
		}

		out = append(
			out,
			GlobalInferenceGatewayMemberState{GlobalInferenceGatewayMember: m, Status: gatewayMemberAdding},
		)
	}

	return out, nil
}

// DescribeGlobalInferenceGateway returns a gateway by name, ARN or ID.
func (b *InMemoryBackend) DescribeGlobalInferenceGateway(
	ctx context.Context,
	identifier string,
) (*GlobalInferenceGateway, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("DescribeGlobalInferenceGateway")
	defer b.mu.RUnlock()

	g, ok := b.resolveGlobalGatewayLocked(region, identifier)
	if !ok {
		return nil, resourceNotFound("global inference gateway", identifier)
	}

	return cloneGlobalGateway(g), nil
}

// ListGlobalInferenceGateways lists gateways, optionally filtered by status.
func (b *InMemoryBackend) ListGlobalInferenceGateways(
	ctx context.Context, status, nextToken string, maxResults int32,
) ([]*GlobalInferenceGateway, string) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("ListGlobalInferenceGateways")
	defer b.mu.RUnlock()

	var list []*GlobalInferenceGateway

	for _, g := range b.globalGatewaysStoreRO(region).All() {
		if status == "" || g.Status == status {
			list = append(list, cloneGlobalGateway(g))
		}
	}

	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreationTime.Equal(list[j].CreationTime.Time) {
			return list[i].CreationTime.Before(list[j].CreationTime.Time)
		}

		return list[i].Name < list[j].Name
	})

	return paginateSlice(list, nextToken, maxResults)
}

// UpdateGlobalInferenceGateway replaces the routing weights; the gateway is UPDATING meanwhile.
func (b *InMemoryBackend) UpdateGlobalInferenceGateway(
	ctx context.Context, identifier string, routing *GlobalInferenceGatewayRouting,
) (*GlobalInferenceGateway, error) {
	validated, err := validateRoutingWeights(routing)
	if err != nil {
		return nil, err
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("UpdateGlobalInferenceGateway")
	defer b.mu.Unlock()

	g, ok := b.resolveGlobalGatewayLocked(region, identifier)
	if !ok {
		return nil, resourceNotFound("global inference gateway", identifier)
	}

	if g.Status != gatewayStatusActive {
		return nil, conflictErr("global inference gateway %q is %s", g.Name, g.Status)
	}

	g.Routing = validated
	g.Status = gatewayStatusUpdating
	b.settleGatewayLocked(region, g.ID)

	return cloneGlobalGateway(g), nil
}

// settleGatewayLocked returns the gateway to ACTIVE after the transition delay.
func (b *InMemoryBackend) settleGatewayLocked(region, id string) {
	b.advanceLocked("GlobalInferenceGateway.settle", func() {
		cur, ok := b.globalGatewaysStore(region).Get(id)
		if !ok || cur.Status != gatewayStatusUpdating {
			return
		}

		kept := cur.Members[:0]

		for _, m := range cur.Members {
			switch m.Status {
			case gatewayMemberRemoving:
				continue
			case gatewayMemberAdding:
				m.Status = gatewayMemberActive
			}

			kept = append(kept, m)
		}

		cur.Members = kept
		cur.Status = gatewayStatusActive
	})
}

// GatewayIdentity names a gateway by ARN, ID or name.
type GatewayIdentity struct {
	ARN  string
	ID   string
	Name string
}

// DeleteGlobalInferenceGateway deletes a gateway; it succeeds if none matches. It returns what the identifier names.
func (b *InMemoryBackend) DeleteGlobalInferenceGateway(
	ctx context.Context, identifier string,
) (GatewayIdentity, error) {
	region := getRegion(ctx, b.region)

	b.mu.Lock("DeleteGlobalInferenceGateway")
	defer b.mu.Unlock()

	g, ok := b.resolveGlobalGatewayLocked(region, identifier)
	if !ok {
		return b.echoGatewayIdentifier(region, identifier), nil
	}

	if g.Status != gatewayStatusDeleting {
		g.Status = gatewayStatusDeleting
		gid := g.ID
		b.advanceLocked("DeleteGlobalInferenceGateway.transition", func() {
			if cur, found := b.globalGatewaysStore(region).Get(gid); found && cur.Status == gatewayStatusDeleting {
				b.globalGatewaysStore(region).Delete(gid)
			}
		})
	}

	return GatewayIdentity{ARN: g.Arn, ID: g.ID, Name: g.Name}, nil
}

// echoGatewayIdentifier derives the response for a delete that matched nothing.
func (b *InMemoryBackend) echoGatewayIdentifier(region, identifier string) GatewayIdentity {
	if rid, ok := arnResource(identifier, "global-inference-gateway"); ok {
		return GatewayIdentity{ARN: identifier, ID: rid}
	}

	if gatewayIDPattern.MatchString(identifier) {
		return GatewayIdentity{
			ARN: arn.Build(
				sagemakerService,
				region,
				b.accountID,
				"global-inference-gateway/"+identifier,
			),
			ID: identifier,
		}
	}

	return GatewayIdentity{Name: identifier}
}

// GatewayMemberResult is the outcome of AddInferenceGateway/RemoveInferenceGateway.
type GatewayMemberResult struct {
	Gateway *GlobalInferenceGateway
	Member  GlobalInferenceGatewayMember
	Status  string
}

// AddInferenceGateway adds a member in ADDING status; adding an existing member returns its status.
func (b *InMemoryBackend) AddInferenceGateway(
	ctx context.Context, identifier string, m GlobalInferenceGatewayMember,
) (*GatewayMemberResult, error) {
	region := getRegion(ctx, b.region)

	b.mu.Lock("AddInferenceGateway")
	defer b.mu.Unlock()

	g, ok := b.resolveGlobalGatewayLocked(region, identifier)
	if !ok {
		return nil, resourceNotFound("global inference gateway", identifier)
	}

	if err := b.validateGatewayMemberLocked(m); err != nil {
		return nil, err
	}

	if i := slices.IndexFunc(g.Members, func(s GlobalInferenceGatewayMemberState) bool {
		return s.GlobalInferenceGatewayMember == m
	}); i >= 0 {
		return &GatewayMemberResult{Gateway: cloneGlobalGateway(g), Member: m, Status: g.Members[i].Status}, nil
	}

	if owner := b.gatewayMemberOwnerLocked(region, m); owner != nil {
		return nil, resourceInUse(
			"in-cluster inference gateway %q already belongs to global inference gateway %q",
			m.Name,
			owner.Name,
		)
	}

	if g.Status != gatewayStatusActive {
		return nil, conflictErr("global inference gateway %q is %s", g.Name, g.Status)
	}

	if len(g.Members) >= gatewayMaxMembers {
		return nil, validationErr(
			"a global inference gateway holds at most %d in-cluster inference gateways",
			gatewayMaxMembers,
		)
	}

	g.Members = append(
		g.Members,
		GlobalInferenceGatewayMemberState{GlobalInferenceGatewayMember: m, Status: gatewayMemberAdding},
	)
	g.Status = gatewayStatusUpdating
	b.settleGatewayLocked(region, g.ID)

	return &GatewayMemberResult{Gateway: cloneGlobalGateway(g), Member: m, Status: gatewayMemberAdding}, nil
}

// RemoveInferenceGateway marks a member REMOVING; removing an absent member succeeds with no status.
func (b *InMemoryBackend) RemoveInferenceGateway(
	ctx context.Context, identifier string, m GlobalInferenceGatewayMember,
) (*GatewayMemberResult, error) {
	region := getRegion(ctx, b.region)

	b.mu.Lock("RemoveInferenceGateway")
	defer b.mu.Unlock()

	g, ok := b.resolveGlobalGatewayLocked(region, identifier)
	if !ok {
		return nil, resourceNotFound("global inference gateway", identifier)
	}

	i := slices.IndexFunc(g.Members, func(s GlobalInferenceGatewayMemberState) bool {
		return s.GlobalInferenceGatewayMember == m
	})
	if i < 0 {
		return &GatewayMemberResult{Gateway: cloneGlobalGateway(g), Member: m}, nil
	}

	if g.Status != gatewayStatusActive {
		return nil, conflictErr("global inference gateway %q is %s", g.Name, g.Status)
	}

	remaining := 0

	for _, s := range g.Members {
		if s.Status != gatewayMemberRemoving {
			remaining++
		}
	}

	if remaining <= 1 {
		return nil, validationErr("a global inference gateway must keep at least one in-cluster inference gateway")
	}

	g.Members[i].Status = gatewayMemberRemoving
	g.Status = gatewayStatusUpdating
	b.settleGatewayLocked(region, g.ID)

	return &GatewayMemberResult{Gateway: cloneGlobalGateway(g), Member: m, Status: gatewayMemberRemoving}, nil
}

// ListInferenceGateways lists a gateway's members in the order added.
func (b *InMemoryBackend) ListInferenceGateways(
	ctx context.Context, identifier, status, clusterARN, nextToken string, maxResults int32,
) ([]GlobalInferenceGatewayMemberState, string, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("ListInferenceGateways")
	defer b.mu.RUnlock()

	g, ok := b.resolveGlobalGatewayLocked(region, identifier)
	if !ok {
		return nil, "", resourceNotFound("global inference gateway", identifier)
	}

	var list []GlobalInferenceGatewayMemberState

	for _, m := range g.Members {
		if (status == "" || m.Status == status) && (clusterARN == "" || m.ClusterArn == clusterARN) {
			list = append(list, m)
		}
	}

	page, next := paginateSlice(list, nextToken, maxResults)

	return page, next, nil
}
