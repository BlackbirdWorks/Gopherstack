package ecs

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awserr"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	gatewayMaxNameLen     = 255
	gatewayMaxListNames   = 10
	gatewayDefaultListMax = 100
	gatewayMaxListMax     = 100
	gatewayResourcesMax   = 20
	gatewayResourcesDef   = 10
	gatewayRouteIDLen     = 17
	connectorMaxCount     = 1
	connectorMaxDeregSecs = 3600
)

var (
	// ErrGatewayNotFound is returned when a gateway does not exist.
	ErrGatewayNotFound = awserr.New("GatewayNotFoundException", awserr.ErrNotFound)
	// ErrGatewayRouteNotFound is returned when a gateway route does not exist.
	ErrGatewayRouteNotFound = awserr.New("ResourceNotFoundException", awserr.ErrNotFound)
	// ErrConflict is returned when a resource is in a state that blocks the request.
	ErrConflict = awserr.New("ConflictException", awserr.ErrInvalidParameter)
	// ErrLimitExceeded is returned when a service quota would be exceeded.
	ErrLimitExceeded = awserr.New("LimitExceededException", awserr.ErrInvalidParameter)

	gatewayNameRE = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
)

// CreateGatewayInput holds input for CreateGateway.
type CreateGatewayInput struct {
	DeletionProtection    *bool
	Name                  string
	InfrastructureRoleArn string
	ClientToken           string
	PropagateTags         string
	Configuration         GatewayConfiguration
	Tags                  []Tag
}

// UpdateGatewayInput holds input for UpdateGateway.
type UpdateGatewayInput struct {
	Configuration         *GatewayUpdateConfiguration
	DeletionProtection    *bool
	Gateway               string
	InfrastructureRoleArn string
	PropagateTags         string
}

// GatewayFilter narrows ListGatewayRoutes and ListGatewayClusterAssociations.
type GatewayFilter struct {
	Cluster  string
	Gateway  string
	Service  string
	PortName string
	Status   []string
}

func gatewayKeyFn(v *Gateway) string { return v.Name }

func gatewayAssociationKeyFn(v *GatewayClusterAssociation) string {
	return v.GatewayName + "|" + v.ClusterName
}

func gatewayRouteKeyFn(v *GatewayRoute) string {
	return v.GatewayName + "|" + v.ServiceArn + "|" + v.ServiceContainerPortName
}

func gatewayNameFromRef(ref string) string {
	if !strings.HasPrefix(ref, "arn:") {
		return ref
	}

	_, name, _ := strings.Cut(ref, ":gateway/")

	return name
}

func gatewayAccessType(scheme string) string {
	if scheme == gatewaySchemeInternal {
		return accessTypePrivate
	}

	return accessTypePublic
}

func validateGatewayName(name string) error {
	if name == "" || len(name) > gatewayMaxNameLen || !gatewayNameRE.MatchString(name) {
		return fmt.Errorf("%w: gateway name must be 1-%d letters, digits, hyphens or underscores",
			ErrInvalidParameter, gatewayMaxNameLen)
	}

	return nil
}

func validateGatewayRoleArn(roleArn string) error {
	if !strings.HasPrefix(roleArn, "arn:") || !strings.Contains(roleArn, ":iam::") ||
		!strings.Contains(roleArn, ":role/") {
		return fmt.Errorf("%w: infrastructureRoleArn must be an IAM role ARN", ErrInvalidParameter)
	}

	return nil
}

func validateGatewayEnum(field, value string, allowed ...string) error {
	if value != "" && !slices.Contains(allowed, value) {
		return fmt.Errorf("%w: %s must be one of %s", ErrInvalidParameter, field, strings.Join(allowed, ", "))
	}

	return nil
}

func validateAccessLogs(logs *GatewayAccessLogs) error {
	if logs == nil {
		return nil
	}

	if logs.Destination == nil || logs.Destination.S3 == nil || logs.Destination.S3.Bucket == "" {
		return fmt.Errorf("%w: accessLogs destination requires an s3 bucket", ErrInvalidParameter)
	}

	return nil
}

func validateTestTrafficRules(rules *GatewayTestTrafficRules) error {
	if rules == nil || rules.Header == nil {
		return nil
	}

	if rules.Header.Name == "" || len(rules.Header.Values) == 0 {
		return fmt.Errorf("%w: testTrafficRules header requires a name and values", ErrInvalidParameter)
	}

	return nil
}

func validateMaxAlbCount(n *int) error {
	if n != nil && *n < 1 {
		return fmt.Errorf("%w: maxAlbCount must be at least 1", ErrInvalidParameter)
	}

	return nil
}

func validateAlbConfiguration(c *GatewayAlbConfiguration) error {
	if c.Port != nil && *c.Port != gatewayDefaultPort {
		return fmt.Errorf("%w: the gateway supports only port %d", ErrInvalidParameter, gatewayDefaultPort)
	}

	if c.Protocol != "" && c.Protocol != gatewayDefaultProtocol {
		return fmt.Errorf("%w: the gateway supports only the %s protocol", ErrInvalidParameter, gatewayDefaultProtocol)
	}

	if err := validateGatewayEnum("scheme", c.Scheme, gatewaySchemeInternetFacing, gatewaySchemeInternal); err != nil {
		return err
	}

	if err := validateGatewayEnum("httpDesync", c.HTTPDesync, "monitor", "defensive", "strictest"); err != nil {
		return err
	}

	if c.NetworkConfiguration != nil {
		err := validateGatewayEnum("ipAddressType", c.NetworkConfiguration.IPAddressType,
			"ipv4", "dualstack", "dualstack-without-public-ipv4")
		if err != nil {
			return err
		}
	}

	if err := validateMaxAlbCount(c.MaxAlbCount); err != nil {
		return err
	}

	if err := validateAccessLogs(c.AccessLogs); err != nil {
		return err
	}

	return validateTestTrafficRules(c.TestTrafficRules)
}

func validateCreateGateway(in CreateGatewayInput) error {
	if err := validateGatewayName(in.Name); err != nil {
		return err
	}

	if err := validateGatewayRoleArn(in.InfrastructureRoleArn); err != nil {
		return err
	}

	if in.Configuration.HostSharedAlb == nil {
		return fmt.Errorf("%w: exactly one gateway configuration variant must be set", ErrInvalidParameter)
	}

	if err := validateGatewayEnum("propagateTags", in.PropagateTags,
		gatewayPropagateTagsGateway, gatewayPropagateTagsNone); err != nil {
		return err
	}

	return validateAlbConfiguration(in.Configuration.HostSharedAlb)
}

func gatewayAlbDefaults(c *GatewayAlbConfiguration) *GatewayAlbConfiguration {
	out := *c
	port, maxAlb := gatewayDefaultPort, gatewayDefaultMaxAlbCount

	if out.Port == nil {
		out.Port = &port
	}

	if out.MaxAlbCount == nil {
		out.MaxAlbCount = &maxAlb
	}

	if out.Protocol == "" {
		out.Protocol = gatewayDefaultProtocol
	}

	if out.Scheme == "" {
		out.Scheme = gatewaySchemeInternetFacing
	}

	if out.HTTPDesync == "" {
		out.HTTPDesync = gatewayDefaultDesync
	}

	net := GatewayNetworkConfiguration{}
	if out.NetworkConfiguration != nil {
		net = *out.NetworkConfiguration
	}

	if net.IPAddressType == "" {
		net.IPAddressType = gatewayDefaultIPType
	}

	out.NetworkConfiguration = &net
	out.CurrentAlbCount = nil

	return &out
}

func (b *InMemoryBackend) gatewayArnFor(name string) string {
	return arn.Build("ecs", b.region, b.accountID, "gateway/"+name)
}

func (b *InMemoryBackend) settleGatewaysLocked(now time.Time) {
	for _, g := range b.gateways.All() {
		if g.Status == gatewayStatusUpdateProgress && !now.Before(g.SettleAt) {
			g.Status = gatewayStatusUpdateComplete
			g.SettleAt = time.Time{}
		}
	}

	for _, a := range b.gatewayAssociations.All() {
		if a.Status == gatewayAssocDisassociating && !b.gatewayHasRoutesLocked(a.GatewayName, a.ClusterName) {
			b.gatewayAssociations.Delete(gatewayAssociationKeyFn(a))
		}
	}
}

func (b *InMemoryBackend) gatewayHasRoutesLocked(gatewayName, clusterName string) bool {
	for _, r := range b.gatewayRoutes.All() {
		if r.GatewayName == gatewayName && r.ClusterName == clusterName {
			return true
		}
	}

	return false
}

func (b *InMemoryBackend) getGatewayLocked(ref string) (*Gateway, error) {
	name := gatewayNameFromRef(ref)
	if name == "" {
		return nil, fmt.Errorf("%w: gateway is required", ErrInvalidParameter)
	}

	g, ok := b.gateways.Get(name)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrGatewayNotFound, ref)
	}

	return g, nil
}

func (*InMemoryBackend) cloneGatewayLocked(g *Gateway) Gateway {
	cp := *g
	if cfg := g.Configuration.HostSharedAlb; cfg != nil {
		desc := gatewayAlbDefaults(cfg)
		count := 0
		desc.CurrentAlbCount = &count
		cp.Configuration = GatewayConfiguration{HostSharedAlb: desc}
	}

	return cp
}

// CreateGateway creates a gateway.
func (b *InMemoryBackend) CreateGateway(in CreateGatewayInput) (*Gateway, error) {
	if err := validateCreateGateway(in); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateGateway")
	defer b.mu.Unlock()

	b.settleGatewaysLocked(time.Now())

	if existing, ok := b.gateways.Get(in.Name); ok {
		if in.ClientToken != "" && existing.ClientToken == in.ClientToken {
			cp := b.cloneGatewayLocked(existing)

			return &cp, nil
		}

		return nil, fmt.Errorf("%w: gateway %s already exists", ErrConflict, in.Name)
	}

	cfg := gatewayAlbDefaults(in.Configuration.HostSharedAlb)
	protect := true

	if in.DeletionProtection != nil {
		protect = *in.DeletionProtection
	}

	propagate := in.PropagateTags
	if propagate == "" {
		propagate = gatewayPropagateTagsGateway
	}

	now := time.Now()
	g := &Gateway{
		Name:                  in.Name,
		GatewayArn:            b.gatewayArnFor(in.Name),
		InfrastructureRoleArn: in.InfrastructureRoleArn,
		AccessType:            gatewayAccessType(cfg.Scheme),
		Configuration:         GatewayConfiguration{HostSharedAlb: cfg},
		DeletionProtection:    protect,
		PropagateTags:         propagate,
		Status:                gatewayStatusActive,
		ClientToken:           in.ClientToken,
		CreatedAt:             now,
		UpdatedAt:             now,
	}

	b.gateways.Put(g)

	if len(in.Tags) > 0 {
		b.setResourceTagsLocked(g.GatewayArn, in.Tags)
	}

	cp := *g

	return &cp, nil
}

func applyAlbUpdate(cfg *GatewayAlbConfiguration, upd *GatewayUpdateAlbConfiguration) {
	if upd.AccessLogs != nil {
		cfg.AccessLogs = upd.AccessLogs
	}

	if upd.MaxAlbCount != nil {
		cfg.MaxAlbCount = upd.MaxAlbCount
	}

	if upd.HTTPDesync != "" {
		cfg.HTTPDesync = upd.HTTPDesync
	}

	if upd.WebACLArn != "" {
		cfg.WebACLArn = upd.WebACLArn
	}

	if upd.TestTrafficRules != nil {
		cfg.TestTrafficRules = upd.TestTrafficRules
	}

	if upd.NetworkConfiguration != nil && upd.NetworkConfiguration.InboundSecurityGroup != "" {
		net := GatewayNetworkConfiguration{}
		if cfg.NetworkConfiguration != nil {
			net = *cfg.NetworkConfiguration
		}

		net.InboundSecurityGroup = upd.NetworkConfiguration.InboundSecurityGroup
		cfg.NetworkConfiguration = &net
	}
}

func validateUpdateGateway(in UpdateGatewayInput) error {
	if in.InfrastructureRoleArn != "" {
		if err := validateGatewayRoleArn(in.InfrastructureRoleArn); err != nil {
			return err
		}
	}

	err := validateGatewayEnum("propagateTags", in.PropagateTags, gatewayPropagateTagsGateway, gatewayPropagateTagsNone)
	if err != nil {
		return err
	}

	if in.Configuration == nil {
		return nil
	}

	upd := in.Configuration.HostSharedAlb
	if upd == nil {
		return fmt.Errorf("%w: exactly one gateway configuration variant must be set", ErrInvalidParameter)
	}

	if err = validateGatewayEnum("httpDesync", upd.HTTPDesync, "monitor", "defensive", "strictest"); err != nil {
		return err
	}

	if err = validateMaxAlbCount(upd.MaxAlbCount); err != nil {
		return err
	}

	if err = validateAccessLogs(upd.AccessLogs); err != nil {
		return err
	}

	return validateTestTrafficRules(upd.TestTrafficRules)
}

// UpdateGateway updates the mutable settings of a gateway.
func (b *InMemoryBackend) UpdateGateway(in UpdateGatewayInput) (*Gateway, error) {
	if err := validateUpdateGateway(in); err != nil {
		return nil, err
	}

	b.mu.Lock("UpdateGateway")
	defer b.mu.Unlock()

	now := time.Now()
	b.settleGatewaysLocked(now)

	g, err := b.getGatewayLocked(in.Gateway)
	if err != nil {
		return nil, err
	}

	if g.Status == gatewayStatusUpdateProgress {
		return nil, fmt.Errorf("%w: gateway %s is being updated", ErrConflict, g.Name)
	}

	if in.Configuration != nil {
		cfg := *g.Configuration.HostSharedAlb
		applyAlbUpdate(&cfg, in.Configuration.HostSharedAlb)
		g.Configuration = GatewayConfiguration{HostSharedAlb: &cfg}
	}

	if in.DeletionProtection != nil {
		g.DeletionProtection = *in.DeletionProtection
	}

	if in.InfrastructureRoleArn != "" {
		g.InfrastructureRoleArn = in.InfrastructureRoleArn
	}

	if in.PropagateTags != "" {
		g.PropagateTags = in.PropagateTags
	}

	g.Status = gatewayStatusUpdateProgress
	g.SettleAt = now.Add(gatewayUpdateDelay)
	g.UpdatedAt = now

	cp := *g

	return &cp, nil
}

// DescribeGateway returns a gateway with its tags.
func (b *InMemoryBackend) DescribeGateway(ref string) (*Gateway, []Tag, error) {
	b.mu.Lock("DescribeGateway")
	defer b.mu.Unlock()

	b.settleGatewaysLocked(time.Now())

	g, err := b.getGatewayLocked(ref)
	if err != nil {
		return nil, nil, err
	}

	cp := b.cloneGatewayLocked(g)

	return &cp, copyTags(b.resourceTags[resourceTagKey(g.GatewayArn)]), nil
}

// DeleteGateway removes a gateway that has no cluster associations and no deletion protection.
func (b *InMemoryBackend) DeleteGateway(ref string) (*Gateway, error) {
	b.mu.Lock("DeleteGateway")
	defer b.mu.Unlock()

	b.settleGatewaysLocked(time.Now())

	g, err := b.getGatewayLocked(ref)
	if err != nil {
		return nil, err
	}

	if g.DeletionProtection {
		return nil, fmt.Errorf("%w: deletion protection is enabled for gateway %s", ErrInvalidParameter, g.Name)
	}

	for _, a := range b.gatewayAssociations.All() {
		if a.GatewayName == g.Name {
			return nil, fmt.Errorf("%w: gateway %s still has cluster associations", ErrConflict, g.Name)
		}
	}

	b.gateways.Delete(g.Name)
	b.deleteResourceTagsLocked(g.GatewayArn)

	cp := *g
	cp.Status = gatewayStatusDeleted

	return &cp, nil
}

// ListGateways returns gateways filtered by name and status, ordered by name.
func (b *InMemoryBackend) ListGateways(
	names, statuses []string, maxResults int, nextToken string,
) ([]Gateway, string, error) {
	if len(names) > gatewayMaxListNames {
		return nil, "", fmt.Errorf("%w: at most %d names may be specified", ErrInvalidParameter, gatewayMaxListNames)
	}

	if err := validateListMax(maxResults, gatewayMaxListMax); err != nil {
		return nil, "", err
	}

	b.mu.Lock("ListGateways")
	defer b.mu.Unlock()

	b.settleGatewaysLocked(time.Now())

	all := make([]Gateway, 0, b.gateways.Len())

	for _, g := range b.gateways.All() {
		if len(names) > 0 && !slices.Contains(names, g.Name) {
			continue
		}

		if len(statuses) > 0 && !slices.Contains(statuses, g.Status) {
			continue
		}

		all = append(all, *g)
	}

	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })

	pg := page.New(all, nextToken, maxResults, gatewayDefaultListMax)

	return pg.Data, pg.Next, nil
}

func validateListMax(maxResults, ceiling int) error {
	if maxResults < 0 || maxResults > ceiling {
		return fmt.Errorf("%w: maxResults must be between 1 and %d", ErrInvalidParameter, ceiling)
	}

	return nil
}

// GatewayResourcesPage is the DescribeGatewayResources result.
type GatewayResourcesPage struct {
	GatewayArn string
	NextToken  string
}

// DescribeGatewayResources lists the infrastructure a gateway manages; none is provisioned in the emulator.
func (b *InMemoryBackend) DescribeGatewayResources(
	ref string,
	maxResults int,
	nextToken string,
) (*GatewayResourcesPage, error) {
	if err := validateListMax(maxResults, gatewayResourcesMax); err != nil {
		return nil, err
	}

	b.mu.Lock("DescribeGatewayResources")
	defer b.mu.Unlock()

	b.settleGatewaysLocked(time.Now())

	g, err := b.getGatewayLocked(ref)
	if err != nil {
		return nil, err
	}

	pg := page.New([]struct{}{}, nextToken, maxResults, gatewayResourcesDef)

	return &GatewayResourcesPage{GatewayArn: g.GatewayArn, NextToken: pg.Next}, nil
}

func (b *InMemoryBackend) clusterRefLocked(ref string) (*Cluster, error) {
	c, ok := b.clusters.Get(clusterKey(ref))
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrClusterNotFound, ref)
	}

	return c, nil
}

// AssociateGatewayWithCluster associates a gateway with a cluster.
func (b *InMemoryBackend) AssociateGatewayWithCluster(
	clusterRef, gatewayRef string,
) (*GatewayClusterAssociation, error) {
	b.mu.Lock("AssociateGatewayWithCluster")
	defer b.mu.Unlock()

	b.settleGatewaysLocked(time.Now())
	b.ensureClusterLocked(clusterKey(b.resolveCluster(clusterRef)))

	c, err := b.clusterRefLocked(b.resolveCluster(clusterRef))
	if err != nil {
		return nil, err
	}

	g, err := b.getGatewayLocked(gatewayRef)
	if err != nil {
		return nil, err
	}

	assoc := &GatewayClusterAssociation{
		GatewayName: g.Name, GatewayArn: g.GatewayArn,
		ClusterName: c.ClusterName, ClusterArn: c.ClusterArn, Status: gatewayAssocActive,
	}

	if existing, ok := b.gatewayAssociations.Get(gatewayAssociationKeyFn(assoc)); ok {
		if existing.Status == gatewayAssocDisassociating {
			return nil, fmt.Errorf("%w: gateway %s is being disassociated from cluster %s",
				ErrConflict, g.Name, c.ClusterName)
		}

		cp := *existing

		return &cp, nil
	}

	count := 0

	for _, a := range b.gatewayAssociations.All() {
		if a.ClusterName == c.ClusterName {
			count++
		}
	}

	if count >= gatewayMaxClusterAssociations {
		return nil, fmt.Errorf("%w: a cluster can be associated with at most %d gateways",
			ErrLimitExceeded, gatewayMaxClusterAssociations)
	}

	b.gatewayAssociations.Put(assoc)

	cp := *assoc

	return &cp, nil
}

// DisassociateGatewayFromCluster starts removing a gateway-cluster association.
func (b *InMemoryBackend) DisassociateGatewayFromCluster(
	clusterRef, gatewayRef string,
) (*GatewayClusterAssociation, error) {
	b.mu.Lock("DisassociateGatewayFromCluster")
	defer b.mu.Unlock()

	b.settleGatewaysLocked(time.Now())

	c, err := b.clusterRefLocked(b.resolveCluster(clusterRef))
	if err != nil {
		return nil, err
	}

	g, err := b.getGatewayLocked(gatewayRef)
	if err != nil {
		return nil, err
	}

	assoc, ok := b.gatewayAssociations.Get(g.Name + "|" + c.ClusterName)
	if !ok {
		return nil, fmt.Errorf("%w: gateway %s is not associated with cluster %s",
			ErrResourceNotFound, g.Name, c.ClusterName)
	}

	assoc.Status = gatewayAssocDisassociating
	cp := *assoc

	b.settleGatewaysLocked(time.Now())

	return &cp, nil
}

// ListGatewayClusterAssociations returns associations matching the filter, ordered by gateway then cluster.
func (b *InMemoryBackend) ListGatewayClusterAssociations(
	f GatewayFilter, maxResults int, nextToken string,
) ([]GatewayClusterAssociation, string, error) {
	if err := validateListMax(maxResults, gatewayMaxListMax); err != nil {
		return nil, "", err
	}

	b.mu.Lock("ListGatewayClusterAssociations")
	defer b.mu.Unlock()

	b.settleGatewaysLocked(time.Now())

	clusterName, gatewayName, err := b.resolveListFiltersLocked(f)
	if err != nil {
		return nil, "", err
	}

	var all []GatewayClusterAssociation

	for _, a := range b.gatewayAssociations.All() {
		if (clusterName != "" && a.ClusterName != clusterName) || (gatewayName != "" && a.GatewayName != gatewayName) {
			continue
		}

		if len(f.Status) > 0 && !slices.Contains(f.Status, a.Status) {
			continue
		}

		all = append(all, *a)
	}

	sort.Slice(all, func(i, j int) bool { return gatewayAssociationKeyFn(&all[i]) < gatewayAssociationKeyFn(&all[j]) })

	pg := page.New(all, nextToken, maxResults, gatewayDefaultListMax)

	return pg.Data, pg.Next, nil
}

func (b *InMemoryBackend) resolveListFiltersLocked(f GatewayFilter) (string, string, error) {
	var clusterName, gatewayName string

	if f.Cluster != "" {
		c, err := b.clusterRefLocked(f.Cluster)
		if err != nil {
			return "", "", err
		}

		clusterName = c.ClusterName
	}

	if f.Gateway != "" {
		g, err := b.getGatewayLocked(f.Gateway)
		if err != nil {
			return "", "", err
		}

		gatewayName = g.Name
	}

	return clusterName, gatewayName, nil
}

// ListGatewayRoutes returns routes matching the filter, ordered by ARN.
func (b *InMemoryBackend) ListGatewayRoutes(
	f GatewayFilter, maxResults int, nextToken string,
) ([]GatewayRoute, string, error) {
	if err := validateListMax(maxResults, gatewayMaxListMax); err != nil {
		return nil, "", err
	}

	b.mu.Lock("ListGatewayRoutes")
	defer b.mu.Unlock()

	b.settleGatewaysLocked(time.Now())

	clusterName, gatewayName, err := b.resolveListFiltersLocked(f)
	if err != nil {
		return nil, "", err
	}

	serviceName := serviceKey(f.Service)

	var all []GatewayRoute

	for _, r := range b.gatewayRoutes.All() {
		switch {
		case clusterName != "" && r.ClusterName != clusterName,
			gatewayName != "" && r.GatewayName != gatewayName,
			serviceName != "" && r.ServiceName != serviceName,
			f.PortName != "" && r.ServiceContainerPortName != f.PortName,
			len(f.Status) > 0 && !slices.Contains(f.Status, r.Status):
			continue
		}

		all = append(all, *r)
	}

	sort.Slice(all, func(i, j int) bool { return all[i].GatewayRouteArn < all[j].GatewayRouteArn })

	pg := page.New(all, nextToken, maxResults, gatewayDefaultListMax)

	return pg.Data, pg.Next, nil
}

// DescribeGatewayRoute returns one route by ARN.
func (b *InMemoryBackend) DescribeGatewayRoute(routeArn string) (*GatewayRoute, error) {
	if routeArn == "" {
		return nil, fmt.Errorf("%w: gatewayRouteArn is required", ErrInvalidParameter)
	}

	b.mu.Lock("DescribeGatewayRoute")
	defer b.mu.Unlock()

	b.settleGatewaysLocked(time.Now())

	for _, r := range b.gatewayRoutes.All() {
		if r.GatewayRouteArn == routeArn {
			cp := *r

			return &cp, nil
		}
	}

	return nil, fmt.Errorf("%w: %s", ErrGatewayRouteNotFound, routeArn)
}

func validateGatewayConnectors(connectors []GatewayConnector) error {
	if len(connectors) > connectorMaxCount {
		return fmt.Errorf("%w: at most %d gateway connector may be specified", ErrInvalidParameter, connectorMaxCount)
	}

	for _, c := range connectors {
		if c.PortName == "" {
			return fmt.Errorf("%w: gateway connector portName is required", ErrInvalidParameter)
		}

		if err := validateConnectorSettings(c); err != nil {
			return err
		}
	}

	return nil
}

func validateConnectorSettings(c GatewayConnector) error {
	if c.Filters != nil {
		for _, at := range c.Filters.AccessTypes {
			if at != accessTypePublic && at != accessTypePrivate {
				return fmt.Errorf("%w: gateway connector access type must be PUBLIC or PRIVATE", ErrInvalidParameter)
			}
		}
	}

	if d := c.DeregistrationDelay; d != nil && d.TimeoutSeconds != nil &&
		(*d.TimeoutSeconds < 0 || *d.TimeoutSeconds > connectorMaxDeregSecs) {
		return fmt.Errorf("%w: deregistration delay must be between 0 and %d seconds",
			ErrInvalidParameter, connectorMaxDeregSecs)
	}

	if h := c.HealthCheck; h != nil {
		return validateGatewayEnum("healthCheckProtocol", h.HealthCheckProtocol, "HTTP", "HTTPS")
	}

	return nil
}

func connectorAllowsAccessType(c GatewayConnector, accessType string) bool {
	return c.Filters == nil || len(c.Filters.AccessTypes) == 0 || slices.Contains(c.Filters.AccessTypes, accessType)
}

func (b *InMemoryBackend) reconcileGatewayRoutesLocked(svc *Service) {
	wanted := make(map[string]*GatewayRoute)

	if svc.Status == statusActive {
		b.collectWantedGatewayRoutesLocked(svc, wanted)
	}

	for _, r := range b.gatewayRoutes.All() {
		if r.ServiceArn != svc.ServiceArn {
			continue
		}

		if _, keep := wanted[gatewayRouteKeyFn(r)]; keep {
			delete(wanted, gatewayRouteKeyFn(r))

			continue
		}

		b.gatewayRoutes.Delete(gatewayRouteKeyFn(r))
	}

	for _, r := range wanted {
		b.gatewayRoutes.Put(r)
	}
}

func (b *InMemoryBackend) collectWantedGatewayRoutesLocked(svc *Service, wanted map[string]*GatewayRoute) {
	clusterName := clusterKey(svc.ClusterArn)

	for _, assoc := range b.gatewayAssociations.All() {
		if assoc.ClusterName != clusterName || assoc.Status != gatewayAssocActive {
			continue
		}

		g, ok := b.gateways.Get(assoc.GatewayName)
		if !ok {
			continue
		}

		for _, conn := range svc.GatewayConnectors {
			if !connectorAllowsAccessType(conn, g.AccessType) {
				continue
			}

			route := &GatewayRoute{
				GatewayRouteArn: arn.Build("ecs", b.region, b.accountID,
					"gateway-route/"+g.Name+"/"+awsid.NewN("", gatewayRouteIDLen)),
				GatewayName: g.Name, GatewayArn: g.GatewayArn,
				ClusterName: clusterName, ClusterArn: svc.ClusterArn,
				ServiceName: svc.ServiceName, ServiceArn: svc.ServiceArn,
				ServiceContainerPortName: conn.PortName, Status: gatewayRouteStatusActive,
			}
			wanted[gatewayRouteKeyFn(route)] = route
		}
	}
}

func (b *InMemoryBackend) purgeGatewayStateForClusterLocked(clusterName string) {
	for _, a := range b.gatewayAssociations.All() {
		if a.ClusterName == clusterName {
			b.gatewayAssociations.Delete(gatewayAssociationKeyFn(a))
		}
	}

	for _, r := range b.gatewayRoutes.All() {
		if r.ClusterName == clusterName {
			b.gatewayRoutes.Delete(gatewayRouteKeyFn(r))
		}
	}
}
