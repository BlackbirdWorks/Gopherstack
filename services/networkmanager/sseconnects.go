package networkmanager

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	awsarn "github.com/aws/aws-sdk-go-v2/aws/arn"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
	"github.com/blackbirdworks/gopherstack/pkgs/tags"
)

const (
	sseStateCreating  = "CREATING"
	sseStateAvailable = "AVAILABLE"
	sseStateUpdating  = "UPDATING"
	sseStateFailed    = "FAILED"
	sseStateDeleting  = "DELETING"

	sseLinkNotLinked   = "NOT_LINKED"
	sseHealthHealthy   = "HEALTHY"
	sseHealthUnhealthy = "UNHEALTHY"
	sseLicenseByol     = "BRING_YOUR_OWN_LICENSE"
	sseLicenseMarket   = "AWS_MARKETPLACE"
	sseAttachmentType  = "SSE_CONNECT"
	sseRouteSourceSSE  = "SSE"
	sseRouteSourceNet  = "ATTACHED_NETWORK"
	sseRouteTypeDef    = "DEFAULT"
	minSseRegions      = 2
	resourceSseConnect = "SSE_CONNECT"
	resourceSseTgwAtt  = "SSE_CONNECT_TRANSIT_GATEWAY_ATTACHMENT"
	resourceTypeSse    = "sse-connect"
	resourceTypeSseTgw = "sse-connect-tgw-attachment"

	filterSseTgwAttachment  = "sse-connect-transit-gateway-attachment-id"
	filterSseCoreAttachment = "sse-connect-core-network-attachment-id"
	filterSseRegion         = "sse-region"
	filterSseVendor         = "sse-vendor"
	filterSseRouteType      = "sse-route-type"
)

var regionNameRe = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]+$`)

func sseRegionCatalog() []string {
	return []string{
		"af-south-1", "ap-east-1", "ap-northeast-1", "ap-northeast-2", "ap-northeast-3", "ap-south-1",
		"ap-south-2", "ap-southeast-1", "ap-southeast-2", "ap-southeast-3", "ap-southeast-4",
		"ap-southeast-5", "ap-southeast-7", "ca-central-1", "ca-west-1", "eu-central-1", "eu-central-2",
		"eu-north-1", "eu-south-1", "eu-south-2", "eu-west-1", "eu-west-2", "eu-west-3", "il-central-1",
		"me-central-1", "me-south-1", "mx-central-1", "sa-east-1", "us-east-1", "us-east-2", "us-west-1",
		"us-west-2",
	}
}

// SseConnect is a Security Service Edge connect.
type SseConnect struct {
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Tags              *tags.Tags
	SseConnectID      string
	SseConnectArn     string
	SseVendor         string
	Description       string
	State             string
	PartnerLinkStatus string
	LicenseModel      string
	SseRegions        []string
	AttachmentRegions []string `json:"-"`
}

func (s *SseConnect) clone() *SseConnect {
	if s == nil {
		return nil
	}

	cp := *s
	cp.SseRegions = append([]string(nil), s.SseRegions...)
	cp.AttachmentRegions = append([]string(nil), s.AttachmentRegions...)

	return &cp
}

// SseConnectTransitGatewayAttachment attaches an SSE connect to a transit gateway.
type SseConnectTransitGatewayAttachment struct {
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Tags              *tags.Tags
	AttachmentID      string
	AttachmentArn     string
	SseConnectID      string
	TransitGatewayArn string
	OwnerAccountID    string
	State             string
}

func (a *SseConnectTransitGatewayAttachment) clone() *SseConnectTransitGatewayAttachment {
	if a == nil {
		return nil
	}

	cp := *a

	return &cp
}

// SseRoute is one route of an SSE connect.
type SseRoute struct {
	DestinationCidr string
	Source          string
	Destinations    []SseRouteDestination
}

// SseRouteDestination is one destination of an SSE route.
type SseRouteDestination struct {
	CoreAttachmentID string
	TgwAttachmentID  string
	SseRegion        string
	SseVendor        string
	SseRouteType     string
}

func (b *InMemoryBackend) sseConnectARN(id string) string {
	return arn.BuildGlobal("networkmanager", b.region, b.accountID, "sse-connect/"+id)
}

func (b *InMemoryBackend) sseTgwAttachmentARN(id string) string {
	return arn.BuildGlobal("networkmanager", b.region, b.accountID, "sse-connect-tgw-attachment/"+id)
}

func validateSseRegions(regions []string) error {
	if len(regions) < minSseRegions {
		return validationError(fmt.Sprintf("SseRegions must contain at least %d Regions", minSseRegions))
	}

	catalog := sseRegionCatalog()
	seen := make(map[string]bool, len(regions))

	for _, r := range regions {
		if seen[r] {
			return validationError("SseRegions contains a duplicate Region: " + r)
		}

		seen[r] = true

		if !slices.Contains(catalog, r) {
			return validationError("The SSE provider isn't available in Region " + r)
		}
	}

	return nil
}

// sseViewLocked returns a copy of c with AttachmentRegions derived from its attachments.
func (b *InMemoryBackend) sseViewLocked(c *SseConnect) *SseConnect {
	v := c.clone()
	set := map[string]bool{}

	for _, t := range b.sseTgwAttachments.Snapshot() {
		if t.SseConnectID == c.SseConnectID && t.State != sseStateDeleting {
			if r := edgeLocationFromArn(t.TransitGatewayArn); r != "" {
				set[r] = true
			}
		}
	}

	if b.sseCoreAttachmentLocked(c.SseConnectArn) != nil {
		for _, r := range c.SseRegions {
			set[r] = true
		}
	}

	v.AttachmentRegions = v.AttachmentRegions[:0]
	for r := range set {
		v.AttachmentRegions = append(v.AttachmentRegions, r)
	}

	sort.Strings(v.AttachmentRegions)

	return v
}

func (b *InMemoryBackend) sseCoreAttachmentsLocked(sseArn string) []*Attachment {
	var out []*Attachment

	for _, a := range b.attachments.Snapshot() {
		if a.SseConnectArn == sseArn && a.State != attachmentStateDeleting {
			out = append(out, a)
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].AttachmentID < out[j].AttachmentID })

	return out
}

func (b *InMemoryBackend) sseCoreAttachmentLocked(sseArn string) *Attachment {
	if all := b.sseCoreAttachmentsLocked(sseArn); len(all) > 0 {
		return all[0]
	}

	return nil
}

// CreateSseConnect creates an SSE connect.
func (b *InMemoryBackend) CreateSseConnect(
	vendor, description, licenseModel string, regions []string, dryRun bool, tagMap map[string]string,
) (*SseConnect, error) {
	if strings.TrimSpace(vendor) == "" {
		return nil, validationError("SseVendor is required")
	}

	if licenseModel == "" {
		licenseModel = sseLicenseByol
	}

	if licenseModel != sseLicenseByol && licenseModel != sseLicenseMarket {
		return nil, validationError("SseLicenseModel must be BRING_YOUR_OWN_LICENSE or AWS_MARKETPLACE")
	}

	if err := validateSseRegions(regions); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateSseConnect")
	defer b.mu.Unlock()

	for _, c := range b.sseConnects.Snapshot() {
		if c.SseVendor == vendor && c.State != sseStateDeleting {
			return nil, conflictError(resourceSseConnect, c.SseConnectID,
				"an SSE connect for SSE provider "+vendor+" already exists")
		}
	}

	if dryRun {
		return nil, dryRunError()
	}

	id := awsid.New("sse-connect-")
	now := nowUTC()
	c := &SseConnect{
		SseConnectID:      id,
		SseConnectArn:     b.sseConnectARN(id),
		SseVendor:         vendor,
		Description:       description,
		State:             sseStateCreating,
		PartnerLinkStatus: sseLinkNotLinked,
		LicenseModel:      licenseModel,
		SseRegions:        slices.Clone(regions),
		CreatedAt:         now,
		UpdatedAt:         now,
		Tags:              tags.FromMap("networkmanager.sseconnect."+id+".tags", tagMap),
	}
	b.sseConnects.Put(c)

	scheduleAdvance(b, "SseConnectAvailable", b.sseConnects, id,
		func(v *SseConnect) *string { return &v.State }, sseStateCreating, sseStateAvailable)

	return b.sseViewLocked(c), nil
}

// GetSseConnect returns one SSE connect.
func (b *InMemoryBackend) GetSseConnect(id string) (*SseConnect, error) {
	b.mu.RLock("GetSseConnect")
	defer b.mu.RUnlock()

	c, ok := b.sseConnects.Get(id)
	if !ok {
		return nil, notFoundError(resourceSseConnect, id)
	}

	return b.sseViewLocked(c), nil
}

// ListSseConnects lists SSE connects.
func (b *InMemoryBackend) ListSseConnects(token string, limit int) page.Page[*SseConnect] {
	b.mu.RLock("ListSseConnects")
	defer b.mu.RUnlock()

	all := b.sseConnects.Snapshot()
	sort.Slice(all, func(i, j int) bool { return all[i].SseConnectID < all[j].SseConnectID })

	views := make([]*SseConnect, len(all))
	for i, c := range all {
		views[i] = b.sseViewLocked(c)
	}

	return page.New(views, token, limit, defaultPageLimit)
}

// UpdateSseConnect updates the description or the Regions of an SSE connect.
func (b *InMemoryBackend) UpdateSseConnect(
	id string, description *string, regions []string, dryRun bool,
) (*SseConnect, error) {
	if description == nil && regions == nil {
		return nil, validationError("Specify at least one of Description or SseRegions")
	}

	if regions != nil {
		if err := validateSseRegions(regions); err != nil {
			return nil, err
		}
	}

	b.mu.Lock("UpdateSseConnect")
	defer b.mu.Unlock()

	c, ok := b.sseConnects.Get(id)
	if !ok {
		return nil, notFoundError(resourceSseConnect, id)
	}

	if c.State != sseStateAvailable {
		return nil, conflictError(resourceSseConnect, id, "SSE connect must be AVAILABLE (state="+c.State+")")
	}

	if regions != nil && b.sseCoreAttachmentLocked(c.SseConnectArn) != nil {
		for _, r := range c.SseRegions {
			if !slices.Contains(regions, r) {
				return nil, conflictError(resourceSseConnect, id,
					"Region "+r+" has a core network attachment; update the core network attachment first")
			}
		}
	}

	if dryRun {
		return nil, dryRunError()
	}

	if description != nil {
		c.Description = *description
	}

	if regions != nil {
		c.SseRegions = slices.Clone(regions)
	}

	c.State = sseStateUpdating
	c.UpdatedAt = nowUTC()

	scheduleAdvance(b, "SseConnectUpdated", b.sseConnects, id,
		func(v *SseConnect) *string { return &v.State }, sseStateUpdating, sseStateAvailable)

	return b.sseViewLocked(c), nil
}

// DeleteSseConnect deletes an SSE connect that has no attachments.
func (b *InMemoryBackend) DeleteSseConnect(id string, dryRun bool) (*SseConnect, error) {
	b.mu.Lock("DeleteSseConnect")
	defer b.mu.Unlock()

	c, ok := b.sseConnects.Get(id)
	if !ok {
		return nil, notFoundError(resourceSseConnect, id)
	}

	if c.State == sseStateDeleting {
		return b.sseViewLocked(c), nil
	}

	if c.State != sseStateAvailable && c.State != sseStateFailed {
		return nil, conflictError(resourceSseConnect, id, "SSE connect must be AVAILABLE (state="+c.State+")")
	}

	if b.sseCoreAttachmentLocked(c.SseConnectArn) != nil {
		return nil, conflictError(
			resourceSseConnect,
			id,
			"delete the core network attachments of the SSE connect first",
		)
	}

	for _, t := range b.sseTgwAttachments.Snapshot() {
		if t.SseConnectID == id && t.State != sseStateDeleting {
			return nil, conflictError(resourceSseConnect, id,
				"delete the transit gateway attachments of the SSE connect first")
		}
	}

	if dryRun {
		return nil, dryRunError()
	}

	c.State = sseStateDeleting
	c.UpdatedAt = nowUTC()
	scheduleRemoval(b, "SseConnectDeleted", b.sseConnects, id)

	return b.sseViewLocked(c), nil
}

// ListSSERegions lists the Regions where an SSE provider is available.
func (b *InMemoryBackend) ListSSERegions(vendor, token string, limit int) (page.Page[string], error) {
	if strings.TrimSpace(vendor) == "" {
		return page.Page[string]{}, validationError("SseVendor is required")
	}

	return page.New(sseRegionCatalog(), token, limit, defaultPageLimit), nil
}

// CreateSseConnectAttachment attaches an SSE connect to a core network.
func (b *InMemoryBackend) CreateSseConnectAttachment(
	coreNetworkID, sseConnectArn string, tagMap map[string]string,
) (*Attachment, error) {
	b.mu.Lock("CreateSseConnectAttachment")
	defer b.mu.Unlock()

	if !b.coreNetworkExists(coreNetworkID) {
		return nil, notFoundError(resourceCoreNetwork, coreNetworkID)
	}

	c := b.sseConnectByArnLocked(sseConnectArn)
	if c == nil {
		return nil, notFoundError(resourceSseConnect, sseConnectArn)
	}

	if c.State != sseStateAvailable {
		return nil, conflictError(
			resourceSseConnect,
			c.SseConnectID,
			"SSE connect must be AVAILABLE (state="+c.State+")",
		)
	}

	for _, a := range b.sseCoreAttachmentsLocked(sseConnectArn) {
		if a.CoreNetworkID == coreNetworkID {
			return nil, conflictError(resourceAttachment, a.AttachmentID,
				"the core network already has an attachment to this SSE connect")
		}
	}

	a := b.newAttachmentLocked(coreNetworkID, sseAttachmentType, "", sseConnectArn, nil, tagMap)
	a.SseConnectArn = sseConnectArn
	a.ResourceArn = sseConnectArn
	a.State = attachmentStateCreating

	scheduleAdvance(b, "SseConnectAttachmentAvailable", b.attachments, a.AttachmentID,
		func(v *Attachment) *string { return &v.State }, attachmentStateCreating, attachmentStateAvailable)

	return a.clone(), nil
}

func (b *InMemoryBackend) sseConnectByArnLocked(sseArn string) *SseConnect {
	for _, c := range b.sseConnects.Snapshot() {
		if c.SseConnectArn == sseArn {
			return c
		}
	}

	return nil
}

// GetSseConnectAttachment returns one SSE connect core network attachment.
func (b *InMemoryBackend) GetSseConnectAttachment(id string) (*Attachment, error) {
	b.mu.RLock("GetSseConnectAttachment")
	defer b.mu.RUnlock()

	a, ok := b.attachments.Get(id)
	if !ok || a.AttachmentType != sseAttachmentType {
		return nil, notFoundError(resourceAttachment, id)
	}

	return a.clone(), nil
}

// CreateSseConnectTransitGatewayAttachment attaches an SSE connect to a transit gateway.
func (b *InMemoryBackend) CreateSseConnectTransitGatewayAttachment(
	sseConnectID, transitGatewayArn string, dryRun bool, tagMap map[string]string,
) (*SseConnectTransitGatewayAttachment, error) {
	parsed, err := awsarn.Parse(transitGatewayArn)
	if err != nil {
		return nil, validationError("TransitGatewayArn is not a valid ARN")
	}

	b.mu.Lock("CreateSseConnectTransitGatewayAttachment")
	defer b.mu.Unlock()

	c, ok := b.sseConnects.Get(sseConnectID)
	if !ok {
		return nil, notFoundError(resourceSseConnect, sseConnectID)
	}

	if c.State != sseStateAvailable {
		return nil, conflictError(resourceSseConnect, sseConnectID,
			"SSE connect must be AVAILABLE (state="+c.State+")")
	}

	if b.ec2Resolver != nil && !b.ec2Resolver.ResolveTransitGateway(transitGatewayArn) {
		return nil, notFoundError(resourceEC2TransitGateway, transitGatewayArn)
	}

	if dryRun {
		return nil, dryRunError()
	}

	id := awsid.New("sse-connect-tgw-attachment-")
	now := nowUTC()
	a := &SseConnectTransitGatewayAttachment{
		AttachmentID:      id,
		AttachmentArn:     b.sseTgwAttachmentARN(id),
		SseConnectID:      sseConnectID,
		TransitGatewayArn: transitGatewayArn,
		OwnerAccountID:    b.accountID,
		State:             sseStateCreating,
		CreatedAt:         now,
		UpdatedAt:         now,
		Tags:              tags.FromMap("networkmanager.ssetgwattachment."+id+".tags", tagMap),
	}

	if parsed.AccountID != "" && parsed.AccountID != b.accountID {
		a.State = attachmentStatePendingAttachmentAcceptance
	}

	b.sseTgwAttachments.Put(a)

	if a.State == sseStateCreating {
		scheduleAdvance(b, "SseTgwAttachmentAvailable", b.sseTgwAttachments, id,
			func(v *SseConnectTransitGatewayAttachment) *string { return &v.State },
			sseStateCreating, sseStateAvailable)
	}

	return a.clone(), nil
}

// GetSseConnectTransitGatewayAttachment returns one SSE connect transit gateway attachment.
func (b *InMemoryBackend) GetSseConnectTransitGatewayAttachment(
	id string,
) (*SseConnectTransitGatewayAttachment, error) {
	b.mu.RLock("GetSseConnectTransitGatewayAttachment")
	defer b.mu.RUnlock()

	a, ok := b.sseTgwAttachments.Get(id)
	if !ok {
		return nil, notFoundError(resourceSseTgwAtt, id)
	}

	return a.clone(), nil
}

// ListSseConnectTransitGatewayAttachments lists SSE connect transit gateway attachments.
func (b *InMemoryBackend) ListSseConnectTransitGatewayAttachments(
	sseConnectID, token string, limit int,
) page.Page[*SseConnectTransitGatewayAttachment] {
	b.mu.RLock("ListSseConnectTransitGatewayAttachments")
	defer b.mu.RUnlock()

	all := filterOptional(b.sseTgwAttachments.Snapshot(), sseConnectID,
		func(a *SseConnectTransitGatewayAttachment) string { return a.SseConnectID })

	return sortAndPage(all, func(a *SseConnectTransitGatewayAttachment) string { return a.AttachmentID },
		(*SseConnectTransitGatewayAttachment).clone, token, limit)
}

// DeleteSseConnectTransitGatewayAttachment deletes an SSE connect transit gateway attachment.
func (b *InMemoryBackend) DeleteSseConnectTransitGatewayAttachment(
	id string, dryRun bool,
) (*SseConnectTransitGatewayAttachment, error) {
	b.mu.Lock("DeleteSseConnectTransitGatewayAttachment")
	defer b.mu.Unlock()

	a, ok := b.sseTgwAttachments.Get(id)
	if !ok {
		return nil, notFoundError(resourceSseTgwAtt, id)
	}

	if a.State == sseStateDeleting {
		return a.clone(), nil
	}

	if dryRun {
		return nil, dryRunError()
	}

	a.State = sseStateDeleting
	a.UpdatedAt = nowUTC()
	scheduleRemoval(b, "SseTgwAttachmentDeleted", b.sseTgwAttachments, id)

	return a.clone(), nil
}

func validateSseRouteFilters(f map[string][]string) error {
	for k := range f {
		switch k {
		case filterSseTgwAttachment, filterSseCoreAttachment, filterSseRegion, filterSseVendor, filterSseRouteType:
		default:
			return validationError("unsupported destination filter " + k)
		}
	}

	return nil
}

func (d SseRouteDestination) matches(key string, vals []string) bool {
	switch key {
	case filterSseTgwAttachment:
		return d.TgwAttachmentID != "" && slices.Contains(vals, d.TgwAttachmentID)
	case filterSseCoreAttachment:
		return d.CoreAttachmentID != "" && slices.Contains(vals, d.CoreAttachmentID)
	case filterSseRegion:
		return d.SseRegion != "" && slices.Contains(vals, d.SseRegion)
	case filterSseVendor:
		return d.SseVendor != "" && slices.Contains(vals, d.SseVendor)
	case filterSseRouteType:
		return d.SseRouteType != "" && slices.Contains(vals, d.SseRouteType)
	}

	return false
}

func (r SseRoute) matches(filters map[string][]string, exact []string) bool {
	if len(exact) > 0 && !slices.Contains(exact, r.DestinationCidr) {
		return false
	}

	for key, vals := range filters {
		found := false

		for _, d := range r.Destinations {
			if d.matches(key, vals) {
				found = true

				break
			}
		}

		if !found {
			return false
		}
	}

	return true
}

// GetSseConnectRoutes returns the routes of an SSE connect in one Region.
func (b *InMemoryBackend) GetSseConnectRoutes(
	id, region string, filters map[string][]string, exact []string, token string, limit int,
) (page.Page[SseRoute], error) {
	if err := validateSseRouteFilters(filters); err != nil {
		return page.Page[SseRoute]{}, err
	}

	b.mu.RLock("GetSseConnectRoutes")
	defer b.mu.RUnlock()

	c, ok := b.sseConnects.Get(id)
	if !ok {
		return page.Page[SseRoute]{}, notFoundError(resourceSseConnect, id)
	}

	view := b.sseViewLocked(c)
	if !slices.Contains(view.SseRegions, region) && !slices.Contains(view.AttachmentRegions, region) {
		return page.Page[SseRoute]{}, validationError(
			"RegionName must be a Region of the SSE connect or a Region where it has an attachment")
	}

	routes := b.sseRoutesLocked(c, region)
	routes = slices.DeleteFunc(routes, func(r SseRoute) bool { return !r.matches(filters, exact) })

	return page.New(routes, token, limit, defaultPageLimit), nil
}

func (b *InMemoryBackend) sseRoutesLocked(c *SseConnect, region string) []SseRoute {
	cidrs := []string{"0.0.0.0/0", "::/0"}

	var routes []SseRoute

	if slices.Contains(c.SseRegions, region) {
		for _, cidr := range cidrs {
			routes = append(routes, SseRoute{
				DestinationCidr: cidr,
				Source:          sseRouteSourceNet,
				Destinations: []SseRouteDestination{
					{SseRegion: region, SseVendor: c.SseVendor, SseRouteType: sseRouteTypeDef},
				},
			})
		}
	}

	var dests []SseRouteDestination

	for _, t := range b.sseTgwAttachments.Snapshot() {
		if t.SseConnectID == c.SseConnectID && t.State != sseStateDeleting &&
			edgeLocationFromArn(t.TransitGatewayArn) == region {
			dests = append(dests, SseRouteDestination{TgwAttachmentID: t.AttachmentID})
		}
	}

	if slices.Contains(c.SseRegions, region) {
		for _, a := range b.sseCoreAttachmentsLocked(c.SseConnectArn) {
			dests = append(dests, SseRouteDestination{CoreAttachmentID: a.AttachmentID})
		}
	}

	if len(dests) > 0 {
		sort.Slice(dests, func(i, j int) bool {
			return dests[i].TgwAttachmentID+dests[i].CoreAttachmentID < dests[j].TgwAttachmentID+dests[j].CoreAttachmentID
		})

		for _, cidr := range cidrs {
			routes = append(routes, SseRoute{DestinationCidr: cidr, Source: sseRouteSourceSSE, Destinations: dests})
		}
	}

	return routes
}
