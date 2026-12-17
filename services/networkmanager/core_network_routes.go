package networkmanager

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"net/netip"
	"slices"
	"sort"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	routeTypePropagated = "PROPAGATED"
	routeStateBlackhole = "BLACKHOLE"
	destBlackhole       = "blackhole"
	shareModeRoute      = "attachment-route"

	dryRunPending   = "PENDING"
	dryRunAvailable = "AVAILABLE"
	dryRunStale     = "STALE"
	dryRunFailed    = "FAILED"

	changeStateAdded     = "ADDED"
	changeStateRemoved   = "REMOVED"
	changeStateUpdated   = "UPDATED"
	changeStateNoChanges = "NO_CHANGES"
)

// RouteDestination is where a core network route points.
type RouteDestination struct {
	CoreNetworkAttachmentID  string `json:"CoreNetworkAttachmentId,omitempty"`
	EdgeLocation             string `json:"EdgeLocation,omitempty"`
	NetworkFunctionGroupName string `json:"NetworkFunctionGroupName,omitempty"`
	ResourceID               string `json:"ResourceId,omitempty"`
	ResourceType             string `json:"ResourceType,omitempty"`
	SegmentName              string `json:"SegmentName,omitempty"`
}

// CoreRoute is one route of a segment or network function group route table at an edge location.
type CoreRoute struct {
	Table       string             `json:"Table"`
	Edge        string             `json:"Edge"`
	Cidr        string             `json:"Cidr"`
	Type        string             `json:"Type"`
	State       string             `json:"State"`
	ChangeState string             `json:"ChangeState,omitempty"`
	Dests       []RouteDestination `json:"Dests,omitempty"`
	IsNFG       bool               `json:"IsNfg,omitempty"`
	Overlapping bool               `json:"Overlapping,omitempty"`
}

type routeTableKey struct {
	name  string
	isNFG bool
}

type routeActionDoc struct {
	ShareWith       any      `json:"share-with"`
	Action          string   `json:"action"`
	Mode            string   `json:"mode"`
	Segment         string   `json:"segment"`
	ShareWithExcept []string `json:"share-with-except"`
	Cidrs           []string `json:"destination-cidr-blocks"`
	Destinations    []string `json:"destinations"`
	EdgeLocations   []string `json:"edge-locations"`
}

type segmentDoc struct {
	Name          string   `json:"name"`
	EdgeLocations []string `json:"edge-locations"`
}

type coreNetworkDoc struct {
	Config struct {
		EdgeLocations []edgeConfig `json:"edge-locations"`
	} `json:"core-network-configuration"`
	Segments []segmentDoc `json:"segments"`
	NFGs     []struct {
		Name string `json:"name"`
	} `json:"network-function-groups"`
	Actions []routeActionDoc `json:"segment-actions"`
}

func parseCoreNetworkDoc(doc string) coreNetworkDoc {
	var d coreNetworkDoc
	if doc != "" {
		_ = json.Unmarshal([]byte(doc), &d, jsonx.V1())
	}

	return d
}

// routeBuilder accumulates routes by (table, edge, cidr), with STATIC winning over PROPAGATED.
type routeBuilder struct {
	routes map[string]*CoreRoute
}

func (rb *routeBuilder) add(key routeTableKey, edge, cidr, typ, state string, dests []RouteDestination) {
	id := fmt.Sprintf("%s|%t|%s|%s", key.name, key.isNFG, edge, cidr)

	cur, ok := rb.routes[id]
	switch {
	case !ok || (cur.Type == routeTypePropagated && typ == routeTypeStatic):
		rb.routes[id] = &CoreRoute{
			Table: key.name, IsNFG: key.isNFG, Edge: edge, Cidr: cidr, Type: typ, State: state,
			Dests: slices.Clone(dests),
		}
	case cur.Type == typ && cur.State == state:
		for _, d := range dests {
			if !slices.Contains(cur.Dests, d) {
				cur.Dests = append(cur.Dests, d)
			}
		}
	}
}

func segmentEdges(s *segmentDoc, all []string) []string {
	if len(s.EdgeLocations) > 0 {
		return s.EdgeLocations
	}

	return all
}

func shareTargets(a *routeActionDoc, segments []segmentDoc) []string {
	var out []string

	switch w := a.ShareWith.(type) {
	case string:
		if w == "*" {
			for _, s := range segments {
				out = append(out, s.Name)
			}
		}
	case []any:
		for _, v := range w {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
	}

	return slices.DeleteFunc(out, func(s string) bool {
		return s == a.Segment || slices.Contains(a.ShareWithExcept, s)
	})
}

// validateCoreNetworkDoc reports a reason the document cannot produce route tables.
func validateCoreNetworkDoc(d *coreNetworkDoc, rules []attachmentRule) string {
	known := map[string]bool{}
	for _, s := range d.Segments {
		known[s.Name] = true
	}

	for i := range rules {
		if seg := rules[i].Action.Segment; seg != "" && !known[seg] {
			return fmt.Sprintf("attachment policy %d maps to undefined segment %q", rules[i].RuleNumber, seg)
		}
	}

	for i := range d.Actions {
		a := &d.Actions[i]
		if !known[a.Segment] {
			return fmt.Sprintf("segment action %q references undefined segment %q", a.Action, a.Segment)
		}
	}

	if len(d.Config.EdgeLocations) == 0 {
		return "core-network-configuration declares no edge locations"
	}

	return ""
}

// computeCoreRoutes derives the segment and network function group route tables a policy document produces over
// the given attachments. VPC attachments propagate their VPC CIDRs; static and shared routes come from segment-actions.
func computeCoreRoutes(doc string, atts []*Attachment, cidrs func(*Attachment) []string) []CoreRoute {
	d := parseCoreNetworkDoc(doc)

	allEdges := make([]string, 0, len(d.Config.EdgeLocations))
	for _, e := range d.Config.EdgeLocations {
		allEdges = append(allEdges, e.Location)
	}

	rb := &routeBuilder{routes: map[string]*CoreRoute{}}
	byID, propagated := propagatedAttachmentRoutes(parseAttachmentRules(doc), atts, cidrs)

	for i := range d.Segments {
		s := &d.Segments[i]
		for _, e := range segmentEdges(s, allEdges) {
			for _, r := range propagated[s.Name] {
				rb.add(routeTableKey{name: s.Name}, e, r.Cidr, routeTypePropagated, routeStateActive, r.Dests)
			}
		}
	}

	for i := range d.Actions {
		a := &d.Actions[i]
		if a.Action == "share" && (a.Mode == "" || a.Mode == shareModeRoute) {
			addSharedRoutes(rb, &d, a, propagated, allEdges)
		}
	}

	for i := range d.Actions {
		if a := &d.Actions[i]; a.Action == "create-route" {
			addStaticRoutes(rb, &d, a, byID, allEdges)
		}
	}

	return finishRoutes(rb)
}

// propagatedAttachmentRoutes indexes attachments by ID and lists the routes each mapped VPC attachment propagates
// into its segment.
func propagatedAttachmentRoutes(
	rules []attachmentRule, atts []*Attachment, cidrs func(*Attachment) []string,
) (map[string]*Attachment, map[string][]CoreRoute) {
	byID := map[string]*Attachment{}
	propagated := map[string][]CoreRoute{}

	for _, a := range atts {
		byID[a.AttachmentID] = a
		if a.State != attachmentStateAvailable || a.VpcArn == "" {
			continue
		}

		seg, mapped := attachmentSegment(rules, a)
		if !mapped {
			continue
		}

		dest := RouteDestination{
			CoreNetworkAttachmentID: a.AttachmentID, EdgeLocation: a.EdgeLocation, SegmentName: seg,
			ResourceID: resourceIDOf(a.VpcArn), ResourceType: "VPC",
		}

		for _, c := range cidrs(a) {
			propagated[seg] = append(propagated[seg], CoreRoute{Cidr: c, Dests: []RouteDestination{dest}})
		}
	}

	return byID, propagated
}

func addSharedRoutes(
	rb *routeBuilder, d *coreNetworkDoc, a *routeActionDoc, propagated map[string][]CoreRoute, allEdges []string,
) {
	for _, target := range shareTargets(a, d.Segments) {
		idx := slices.IndexFunc(d.Segments, func(s segmentDoc) bool { return s.Name == target })
		if idx < 0 {
			continue
		}

		for _, e := range segmentEdges(&d.Segments[idx], allEdges) {
			for _, r := range propagated[a.Segment] {
				rb.add(routeTableKey{name: target}, e, r.Cidr, routeTypePropagated, routeStateActive, r.Dests)
			}
		}
	}
}

func addStaticRoutes(
	rb *routeBuilder, d *coreNetworkDoc, a *routeActionDoc, byID map[string]*Attachment, allEdges []string,
) {
	idx := slices.IndexFunc(d.Segments, func(s segmentDoc) bool { return s.Name == a.Segment })
	if idx < 0 {
		return
	}

	edges := a.EdgeLocations
	if len(edges) == 0 {
		edges = segmentEdges(&d.Segments[idx], allEdges)
	}

	for _, c := range a.Cidrs {
		for _, dst := range a.Destinations {
			state, dests := routeStateActive, []RouteDestination(nil)

			if dst == destBlackhole {
				state = routeStateBlackhole
			} else if att, ok := byID[dst]; ok && att.State == attachmentStateAvailable {
				dests = []RouteDestination{{
					CoreNetworkAttachmentID: att.AttachmentID, EdgeLocation: att.EdgeLocation,
					SegmentName: a.Segment, ResourceID: resourceIDOf(att.ResourceArn), ResourceType: att.AttachmentType,
				}}
			} else {
				continue
			}

			for _, e := range edges {
				rb.add(routeTableKey{name: a.Segment}, e, c, routeTypeStatic, state, dests)
			}
		}
	}
}

func finishRoutes(rb *routeBuilder) []CoreRoute {
	out := make([]CoreRoute, 0, len(rb.routes))
	for _, r := range rb.routes {
		sort.Slice(r.Dests, func(i, j int) bool {
			return r.Dests[i].CoreNetworkAttachmentID < r.Dests[j].CoreNetworkAttachmentID
		})
		out = append(out, *r)
	}

	slices.SortFunc(out, func(x, y CoreRoute) int {
		return cmp.Or(cmp.Compare(x.Table, y.Table), cmp.Compare(x.Edge, y.Edge), cmp.Compare(x.Cidr, y.Cidr))
	})

	for i := range out {
		p, err := netip.ParsePrefix(out[i].Cidr)
		if err != nil {
			continue
		}

		for j := range out {
			q, qerr := netip.ParsePrefix(out[j].Cidr)
			if i != j && qerr == nil && out[i].Table == out[j].Table && out[i].Edge == out[j].Edge &&
				p != q && p.Overlaps(q) {
				out[i].Overlapping = true

				break
			}
		}
	}

	return out
}

func routeID(r *CoreRoute) string {
	return fmt.Sprintf("%s|%t|%s|%s", r.Table, r.IsNFG, r.Edge, r.Cidr)
}

// diffCoreRoutes labels each route of next with its change relative to current and appends the REMOVED ones.
func diffCoreRoutes(current, next []CoreRoute) []CoreRoute {
	cur := make(map[string]*CoreRoute, len(current))
	for i := range current {
		cur[routeID(&current[i])] = &current[i]
	}

	out := make([]CoreRoute, 0, len(next))

	for _, r := range next {
		c, ok := cur[routeID(&r)]

		switch {
		case !ok:
			r.ChangeState = changeStateAdded
		case c.Type == r.Type && c.State == r.State && slices.Equal(c.Dests, r.Dests):
			r.ChangeState = changeStateNoChanges
		default:
			r.ChangeState = changeStateUpdated
		}

		delete(cur, routeID(&r))
		out = append(out, r)
	}

	for _, c := range current {
		if _, left := cur[routeID(&c)]; left {
			c.ChangeState = changeStateRemoved
			out = append(out, c)
		}
	}

	return out
}
