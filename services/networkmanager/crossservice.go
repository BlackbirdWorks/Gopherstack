package networkmanager

import awsarn "github.com/aws/aws-sdk-go-v2/aws/arn"

// edgeLocationFromArn extracts the region segment from an ARN
// (arn:partition:service:region:account:resource) for use as an
// Attachment/Peering's EdgeLocation -- the real API derives EdgeLocation
// from the region of the underlying referenced resource (VPC, VPN
// connection, transit gateway) rather than accepting it as a caller
// parameter (confirmed: none of CreateVpcAttachmentInput/
// CreateSiteToSiteVpnAttachmentInput/CreateTransitGatewayPeeringInput has
// an EdgeLocation member). Returns "" for an unparseable ARN.
func edgeLocationFromArn(arnStr string) string {
	parsed, err := awsarn.Parse(arnStr)
	if err != nil {
		return ""
	}

	return parsed.Region
}

// EC2Resolver lets this backend validate ARNs that reference EC2 resources
// (VPC/Subnet/CustomerGateway/TransitGateway/VpnConnection/
// TransitGatewayConnectPeer/TransitGatewayRouteTable) against the real
// services/ec2 backend, mirroring services/directconnect's
// EC2GatewayResolver (services/directconnect/store.go). Wired in by
// cli.go's wireNetworkManagerEC2. A nil resolver (the default) accepts
// every EC2 ARN unvalidated -- e.g. isolated unit tests with no EC2 backend
// wired, matching this package's prior documented scope decision.
type EC2Resolver interface {
	ResolveVpc(vpcArn string) bool
	ResolveSubnet(subnetArn string) bool
	ResolveCustomerGateway(customerGatewayArn string) bool
	ResolveTransitGateway(transitGatewayArn string) bool
	ResolveVpnConnection(vpnConnectionArn string) bool
	ResolveTransitGatewayConnectPeer(transitGatewayConnectPeerArn string) bool
	ResolveTransitGatewayRouteTable(transitGatewayRouteTableArn string) bool

	// TransitGatewayRouteTableForAttachment resolves a real EC2
	// TransitGatewayAttachmentArn to the TransitGatewayRouteTable ID
	// associated with it, for StartRouteAnalysis's real route-table walk
	// (routeanalysis.go). ok is false when the attachment does not exist,
	// is not available, or has no associated route table.
	TransitGatewayRouteTableForAttachment(transitGatewayAttachmentArn string) (routeTableID string, ok bool)
	// TransitGatewayRoutes returns every route in the named TGW route
	// table, for the same real walk.
	TransitGatewayRoutes(routeTableID string) []EC2TransitGatewayRoute

	// CustomerGatewayArnsForTransitGateway returns the ARNs of every EC2
	// CustomerGateway whose VpnConnection.TransitGatewayID names
	// transitGatewayArn, for DeregisterTransitGateway's real cascade
	// (AssociateCustomerGateway's doc: "To list customer gateways that
	// are connected to a transit gateway, use the DescribeVpnConnections
	// EC2 API and filter by transit-gateway-id").
	CustomerGatewayArnsForTransitGateway(transitGatewayArn string) []string
}

// EC2PeeringResolver is an optional EC2Resolver capability that lets route analysis cross TGW peerings.
type EC2PeeringResolver interface {
	// TransitGatewayPeerAttachment maps a route's attachment ID to the ARN of the attachment on the
	// far side of the peering, seen from fromAttachmentArn; ok is false when it is not a peering.
	TransitGatewayPeerAttachment(attachmentID, fromAttachmentArn string) (peerAttachmentArn string, ok bool)
}

// EC2ContextEntry is one EC2 resource behind a transit gateway, as seen by a context store.
type EC2ContextEntry struct {
	ContextType      string
	PublicID         string
	Region           string
	AvailabilityZone string
	AttachmentType   string
	SegmentType      string
}

// EC2ContextResolver is an optional EC2Resolver capability listing the attachments, subnets and security groups
// behind a transit gateway.
type EC2ContextResolver interface {
	TransitGatewayContexts(transitGatewayArn string) []EC2ContextEntry
}

// EC2VpcCidrResolver is an optional EC2Resolver capability returning a VPC's CIDR blocks.
type EC2VpcCidrResolver interface {
	VpcCidrBlocks(vpcArn string) []string
}

// EC2TransitGatewayRoute is the subset of services/ec2's
// TransitGatewayRoute this package's route-analysis walk needs, decoupled
// from ec2's own type so this package does not import services/ec2
// directly -- cli.go's adapter bridges the two, matching
// services/directconnect's EC2GatewayResolver pattern.
type EC2TransitGatewayRoute struct {
	DestinationCIDRBlock string
	State                string
	AttachmentID         string
}

// DirectConnectResolver lets this backend validate DirectConnectGatewayArn
// against the real services/directconnect backend. Wired in by cli.go's
// wireNetworkManagerDirectConnect. A nil resolver (the default) accepts
// every DirectConnectGatewayArn unvalidated.
type DirectConnectResolver interface {
	ResolveDirectConnectGateway(directConnectGatewayArn string) bool
}
