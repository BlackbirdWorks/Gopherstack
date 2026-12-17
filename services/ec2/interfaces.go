package ec2

import "time"

// Backend defines the interface for EC2 backend operations.
// InMemoryBackend implements this interface; alternative providers (e.g. a
// real-AWS pass-through or a test double) can do so too, making the Handler
// backend-agnostic.
type Backend interface {
	// ---- instances ----

	// RunInstances creates one or more EC2 instance stubs.
	RunInstances(imageID, instanceType, subnetID string, count int) ([]*Instance, error)
	// RunInstancesWithID is RunInstances with an optional pinned instance ID (count must be 1).
	RunInstancesWithID(pinnedID, imageID, instanceType, subnetID string, count int) ([]*Instance, error)

	// SetInstanceAttribute persists a modifiable attribute on an instance.
	// Attribute names match EC2 ModifyInstanceAttribute keys (e.g. "userData", "instanceType").
	// Returns ErrInvalidInstanceState if the instance must be stopped for the given attribute.
	SetInstanceAttribute(instanceID, attribute, value string) error
	SetInstanceSecurityGroups(instanceID string, groupIDs []string) error

	// SetInstanceLaunchConfig sets the key pair name and security groups on an instance.
	SetInstanceLaunchConfig(instanceID, keyName string, securityGroups []string) error

	// PrimaryNetworkInterfaceSourceDestCheck returns the sourceDestCheck flag
	// of instanceID's primary network interface (defaults to true, matching
	// AWS's default for VPC instances).
	PrimaryNetworkInterfaceSourceDestCheck(instanceID string) bool
	// PrimaryNetworkInterfaceSourceDestChecks is the batched form for DescribeInstances.
	PrimaryNetworkInterfaceSourceDestChecks(instanceIDs []string) map[string]bool

	// DescribeInstances returns instances, optionally filtered by IDs or state name.
	DescribeInstances(ids []string, state string) []*Instance

	// TerminateInstances transitions instances to shutting-down / terminated.
	// Returns previous and current state for each instance.
	TerminateInstances(ids []string) ([]*InstanceStateChange, error)

	// StartInstances transitions stopped instances to pending / running.
	// Returns ErrInvalidInstanceState if an instance is not stopped.
	StartInstances(ids []string) ([]*InstanceStateChange, error)

	// StopInstances transitions running instances to stopping / stopped.
	// Returns ErrInvalidInstanceState if an instance is not running.
	StopInstances(ids []string) ([]*InstanceStateChange, error)
	// StopInstancesWithOptions is StopInstances with the Hibernate flag.
	StopInstancesWithOptions(ids []string, hibernate bool) ([]*InstanceStateChange, error)
	// SetInstancesHibernation records HibernationOptions.Configured at launch.
	SetInstancesHibernation(ids []string, configured bool) error
	// ModifyInstanceBlockDeviceMappings applies ModifyInstanceAttribute BlockDeviceMappings.
	ModifyInstanceBlockDeviceMappings(instanceID string, updates []BlockDeviceUpdate) error
	// InstanceBlockDevices returns volume attachments per instance ID.
	InstanceBlockDevices(instanceIDs []string) map[string][]VolumeAttachment

	// RebootInstances keeps instances running (mock no-op transition).
	RebootInstances(ids []string) error

	// DescribeInstanceStatus returns per-instance status entries.
	DescribeInstanceStatus(ids []string) []*Instance

	// ---- images ----

	// DescribeImages returns the built-in stub AMI catalogue.
	DescribeImages() []AMIStub

	// CreateImage creates an AMI from an instance.
	CreateImage(instanceID, name, description string) (*AMIStub, error)
	// CreateImageWithLocation adds the SnapshotLocation request field.
	CreateImageWithLocation(instanceID, name, description, snapshotLocation string) (*AMIStub, error)

	// DescribeImageUsageReports returns the usage reports created via
	// CreateImageUsageReport.
	DescribeImageUsageReports() []*UsageReport

	// ---- regions / AZs ----

	// DescribeRegions returns the list of supported AWS region names.
	DescribeRegions() []string

	// DescribeAvailabilityZones returns AZ names for the given region.
	DescribeAvailabilityZones(region string) []string

	// ---- security groups ----

	// DescribeSecurityGroups returns security groups, optionally filtered by IDs.
	DescribeSecurityGroups(ids []string) []*SecurityGroup

	// CreateSecurityGroup creates a security group and returns it.
	CreateSecurityGroup(name, description, vpcID string) (*SecurityGroup, error)
	// CreateSecurityGroupWithID is CreateSecurityGroup with an optional pinned group ID.
	CreateSecurityGroupWithID(pinnedID, name, description, vpcID string) (*SecurityGroup, error)

	// DeleteSecurityGroup removes a security group by ID.
	DeleteSecurityGroup(id string) error

	// ValidateSecurityGroupQuotasForInterface checks whether the given security groups can be
	// associated with a single network interface without exceeding per-interface quotas.
	ValidateSecurityGroupQuotasForInterface(groupIDs []string) error

	// AuthorizeSecurityGroupIngress appends ingress rules to a security group.
	AuthorizeSecurityGroupIngress(groupID string, rules []SecurityGroupRule) error

	// AuthorizeSecurityGroupEgress appends egress rules to a security group.
	AuthorizeSecurityGroupEgress(groupID string, rules []SecurityGroupRule) error

	// RevokeSecurityGroupIngress removes matching ingress rules from a security group,
	// returning the details of the rules actually revoked and the subset of the
	// requested rules that matched nothing.
	RevokeSecurityGroupIngress(
		groupID string,
		rules []SecurityGroupRule,
	) (revoked []*SecurityGroupRuleDetail, unknown []SecurityGroupRule, err error)

	// RevokeSecurityGroupEgress removes matching egress rules from a security
	// group, returning the details of the rules actually revoked. Unlike
	// RevokeSecurityGroupIngress, an unmatched rule fails the whole call
	// rather than being reported back as unknown.
	RevokeSecurityGroupEgress(
		groupID string,
		rules []SecurityGroupRule,
	) (revoked []*SecurityGroupRuleDetail, err error)

	// ---- VPCs ----

	// DescribeVpcs returns VPCs, optionally filtered by IDs.
	DescribeVpcs(ids []string) []*VPC

	// CreateVpc creates a new VPC with the given CIDR block.
	CreateVpc(cidr, tenancy string) (*VPC, error)
	// CreateVpcWithID is CreateVpc with an optional pinned VPC ID.
	CreateVpcWithID(pinnedID, cidr, tenancy string) (*VPC, error)
	VpcTenancy(vpcID string) string

	// DeleteVpc removes a VPC by ID.
	DeleteVpc(id string) error

	// ---- subnets ----

	// DescribeSubnets returns subnets, optionally filtered by IDs.
	DescribeSubnets(ids []string) []*Subnet

	// CreateSubnet creates a new subnet in the given VPC.
	CreateSubnet(vpcID, cidr, az string) (*Subnet, error)

	// CreateSubnetWithOutpost is CreateSubnet plus an optional OutpostArn,
	// cross-validated against the real Outposts backend when wired.
	CreateSubnetWithOutpost(vpcID, cidr, az, outpostArn string) (*Subnet, error)

	// CreateSubnetWithOptions creates a subnet from the full CreateSubnet request.
	CreateSubnetWithOptions(p CreateSubnetParams) (*Subnet, error)

	// SubnetIpv6Associations returns the IPv6 CIDR associations of a subnet.
	SubnetIpv6Associations(subnetID string) []*SubnetCIDRAssociation

	// ModifySubnetAttributes applies one ModifySubnetAttribute request.
	ModifySubnetAttributes(subnetID string, u SubnetAttributeUpdate) error

	// DeleteSubnet removes a subnet by ID.
	DeleteSubnet(id string) error

	// ---- key pairs ----

	// CreateKeyPair generates an RSA key pair and stores it.
	CreateKeyPair(name string, tags map[string]string) (*KeyPair, error)

	// CreateKeyPairWithType generates a key pair of keyType (rsa or ed25519) and stores it.
	CreateKeyPairWithType(name, keyType string, tags map[string]string) (*KeyPair, error)
	// CreateKeyPairWithFormat is CreateKeyPairWithType plus KeyFormat (pem or ppk).
	CreateKeyPairWithFormat(name, keyType, keyFormat string, tags map[string]string) (*KeyPair, error)

	// ImportKeyPair stores a pre-existing key pair by name without key material.
	ImportKeyPair(name, publicKeyMaterial string, tags map[string]string) (*KeyPair, error)

	// DescribeKeyPairs returns key pairs, optionally filtered by names.
	DescribeKeyPairs(names []string) []*KeyPair

	// DeleteKeyPair removes a key pair by name.
	DeleteKeyPair(name string) error

	// ---- EBS volumes ----

	// CreateVolume creates a new EBS volume, optionally restored from an
	// existing EBS snapshot (snapshotID may be empty).
	CreateVolume(az, volType string, size int, snapshotID string, volumeInitializationRate ...int32) (*Volume, error)

	// SetVolumeEncryption marks a volume as encrypted and optionally sets its KMS key ID.
	SetVolumeEncryption(volumeID string, encrypted bool, kmsKeyID string) error

	// SetVolumePerformance sets the IOPS and throughput (MB/s) on a volume.
	SetVolumePerformance(volumeID string, iops, throughput int) error
	// ResolveMultiAZStandby validates a Multi-AZ volume configuration and returns the standby zone.
	ResolveMultiAZStandby(activeAZ, cfgType, zone, zoneID string) (string, error)
	// SetVolumeMultiAZStandby makes a volume Multi-AZ with the given standby zone.
	SetVolumeMultiAZStandby(volumeID, standbyAZ string) error
	// FailoverVolumes swaps the active and standby zones of Multi-AZ volumes.
	FailoverVolumes(volumeID, instanceID, sourceActiveAZ, sourceActiveAZID string) ([]VolumeFailover, error)

	// DescribeVolumes returns volumes, optionally filtered by IDs.
	DescribeVolumes(ids []string) []*Volume

	// DeleteVolume removes a volume by ID.
	DeleteVolume(id string) error

	// AttachVolume attaches a volume to an instance.
	AttachVolume(volumeID, instanceID, device string, ebsCardIndex ...int32) (*VolumeAttachment, error)

	// DetachVolume detaches a volume; force flag is accepted but ignored in mock.
	DetachVolume(volumeID string, force bool) (*VolumeAttachment, error)

	// ---- elastic IPs ----

	// AllocateAddress allocates a new Elastic IP address.
	AllocateAddress() (*Address, error)

	// AssociateAddress associates an allocation with an instance; returns association ID.
	AssociateAddress(allocationID, instanceID string) (string, error)

	// DisassociateAddress removes an address association.
	DisassociateAddress(associationID string) error

	// ReleaseAddress releases an allocated Elastic IP.
	ReleaseAddress(allocationID string) error

	// DescribeAddresses returns Elastic IP allocations, optionally filtered by IDs.
	DescribeAddresses(allocationIDs []string) []*Address

	// ---- internet gateways ----

	// CreateInternetGateway creates a new internet gateway.
	CreateInternetGateway() (*InternetGateway, error)

	// DeleteInternetGateway removes an internet gateway.
	DeleteInternetGateway(id string) error

	// DescribeInternetGateways returns internet gateways, optionally filtered by IDs.
	DescribeInternetGateways(ids []string) ([]*InternetGateway, error)

	// AttachInternetGateway attaches an internet gateway to a VPC.
	AttachInternetGateway(igwID, vpcID string) error

	// DetachInternetGateway detaches an internet gateway from a VPC.
	DetachInternetGateway(igwID, vpcID string) error

	// ---- route tables ----

	// CreateRouteTable creates a new route table in the given VPC.
	CreateRouteTable(vpcID string) (*RouteTable, error)

	// DeleteRouteTable removes a route table.
	DeleteRouteTable(id string) error

	// DescribeRouteTables returns route tables, optionally filtered by IDs.
	DescribeRouteTables(ids []string) ([]*RouteTable, error)

	// CreateRoute adds a route to a route table.
	CreateRoute(rtID, destCIDR, gatewayID, natGatewayID string) error

	// DeleteRoute removes a route from a route table by destination CIDR.
	DeleteRoute(rtID, destCIDR string) error

	// CreateRouteSpec, DeleteRouteSpec and ReplaceRouteSpec take the full destination/target set.
	CreateRouteSpec(rtID string, spec RouteSpec) error
	DeleteRouteSpec(rtID string, spec RouteSpec) error
	ReplaceRouteSpec(rtID string, spec RouteSpec) error

	// AssociateRouteTable associates a route table with a subnet; returns association ID.
	AssociateRouteTable(rtID, subnetID string) (string, error)

	// DisassociateRouteTable removes a subnet association from a route table.
	DisassociateRouteTable(assocID string) error

	// ---- NAT gateways ----

	// CreateNatGateway creates a NAT gateway in the given subnet.
	CreateNatGateway(subnetID, allocationID string, tags map[string]string) (*NatGateway, error)
	AttachLaunchVolumes(instanceID string, specs []LaunchVolumeSpec, volumeTags map[string]string) error
	CreatePrivateNatGateway(subnetID string, tags map[string]string) (*NatGateway, error)

	// DeleteNatGateway removes a NAT gateway.
	DeleteNatGateway(id string) error

	// DescribeNatGateways returns NAT gateways, optionally filtered by IDs.
	DescribeNatGateways(ids []string) []*NatGateway

	// ---- EBS snapshots ----

	// CreateSnapshot creates an EBS snapshot from a volume.
	CreateSnapshot(volumeID, description string) (*Snapshot, error)

	// DescribeSnapshots returns snapshots, optionally filtered by IDs.
	DescribeSnapshots(ids []string) ([]*Snapshot, error)

	// DeleteSnapshot removes a snapshot.
	DeleteSnapshot(id string) error

	// ---- AMI lifecycle ----

	// CopyImage copies an AMI to produce a new one.
	CopyImage(sourceImageID, name, description string) (*AMIStub, error)
	// ResolveSSMImageAlias resolves a resolve:ssm: image reference via SSM.
	ResolveSSMImageAlias(ref string) (string, error)
	// CopyImageEncrypted is CopyImage with the Encrypted/KmsKeyId snapshot options.
	CopyImageEncrypted(sourceImageID, name, description string, encrypted bool, kmsKeyID string) (*AMIStub, error)

	// DeregisterImage removes an AMI from the store.
	DeregisterImage(imageID string) error
	// DeregisterImageDeleteSnapshots deregisters and optionally deletes the backing snapshots.
	DeregisterImageDeleteSnapshots(imageID string, deleteSnapshots bool) ([]SnapshotDeleteResult, error)

	// ---- VPC / Subnet attributes ----

	// ModifyVpcAttribute enables or disables a VPC DNS attribute.
	ModifyVpcAttribute(vpcID, attribute string, value bool) error

	// ModifySubnetAttribute enables or disables an attribute on a subnet.
	ModifySubnetAttribute(subnetID, attribute string, value bool) error

	// ---- Network ACL CRUD ----

	// DescribeNetworkAcls returns default (auto-generated) network ACLs, optionally filtered by VPC IDs.
	DescribeNetworkAcls(vpcIDs []string) []*NetworkACL

	// DescribeNetworkAclsFiltered returns both default and stored network ACLs, with optional VPC-ID filter.
	DescribeNetworkAclsFiltered(vpcIDs []string) []*NetworkACL

	// CreateNetworkACL creates a new non-default network ACL in a VPC.
	CreateNetworkACL(vpcID string) (*StoredNetworkACL, error)

	// DeleteNetworkACL removes a non-default network ACL.
	DeleteNetworkACL(id string) error

	// CreateNetworkACLEntry adds a rule to an existing network ACL.
	CreateNetworkACLEntry(
		aclID string, ruleNumber int, protocol, action, cidr string,
		egress bool, fromPort, toPort int,
	) error

	// DeleteNetworkACLEntry removes a rule from a network ACL.
	DeleteNetworkACLEntry(aclID string, ruleNumber int, egress bool) error

	// DescribeStoredNetworkAcls returns explicitly created network ACLs.
	DescribeStoredNetworkAcls(ids []string) []*StoredNetworkACL

	// ---- Security group rules ----

	// DescribeSecurityGroupRules returns all rules for a security group.
	DescribeSecurityGroupRules(groupID string) ([]*SecurityGroupRuleDetail, error)
	DescribeSecurityGroupRulesByIDs(ruleIDs []string) ([]*SecurityGroupRuleDetail, error)

	// ModifySecurityGroupRules replaces all rules in the specified direction.
	ModifySecurityGroupRules(groupID string, updates []SecurityGroupRuleUpdate) error

	// ---- Launch template lifecycle ----

	// DeleteLaunchTemplate removes a launch template by ID and returns the
	// deleted template.
	DeleteLaunchTemplate(id string) (*LaunchTemplate, error)

	// DescribeLaunchTemplateVersions returns versions of a launch template.
	DescribeLaunchTemplateVersions(id string) ([]*LaunchTemplate, error)

	// ---- VPC endpoint lifecycle ----

	// DeleteVpcEndpoints deletes one or more VPC endpoints, returning unsuccessful IDs.
	DeleteVpcEndpoints(ids []string) ([]string, error)

	// ---- VPC endpoints ----

	// CreateVpcEndpoint creates a VPC endpoint.
	CreateVpcEndpoint(
		vpcID, serviceName, endpointType string,
		subnetIDs []string,
	) (*VpcEndpoint, error)

	// CreateVpcEndpointWithRouteTableIDs creates a VPC endpoint with subnet and route table associations.
	CreateVpcEndpointWithRouteTableIDs(
		vpcID, serviceName, endpointType string,
		subnetIDs, routeTableIDs []string,
		opts ...VpcEndpointCreateOptions,
	) (*VpcEndpoint, error)

	// DescribeVpcEndpoints returns VPC endpoints, optionally filtered by IDs.
	DescribeVpcEndpoints(ids []string) []*VpcEndpoint

	// VpcEndpointsByServiceNetworkArn lists ServiceNetwork endpoints bound to a service network ARN.
	VpcEndpointsByServiceNetworkArn(serviceNetworkArn string) []*VpcEndpoint

	// VpcEndpointsByResourceConfigurationArn lists Resource endpoints bound to a resource configuration ARN.
	VpcEndpointsByResourceConfigurationArn(resourceConfigurationArn string) []*VpcEndpoint

	// ---- launch templates ----

	// CreateLaunchTemplate creates a launch template.
	CreateLaunchTemplate(name, imageID, instanceType string, tags map[string]string) (*LaunchTemplate, error)

	// DescribeLaunchTemplates returns launch templates, optionally filtered by names.
	DescribeLaunchTemplates(names []string) []*LaunchTemplate

	// ---- network interfaces ----

	// DescribeNetworkInterfaces returns ENIs, optionally filtered by IDs.
	DescribeNetworkInterfaces(ids []string) []*NetworkInterface

	// CreateNetworkInterface creates a new ENI in the given subnet.
	CreateNetworkInterface(subnetID, description string, interfaceType ...string) (*NetworkInterface, error)
	CreateNetworkInterfaceWithOptions(subnetID string, opts NetworkInterfaceOptions) (*NetworkInterface, error)

	// DeleteNetworkInterface removes a network interface by ID.
	DeleteNetworkInterface(id string) error

	// AttachNetworkInterface attaches an ENI to an instance; returns the attachment ID.
	AttachNetworkInterface(eniID, instanceID string, deviceIndex int) (string, error)

	// DetachNetworkInterface detaches a network interface by attachment ID.
	DetachNetworkInterface(attachmentID string, force bool) error

	// AssignPrivateIPAddresses adds secondary private IPs to an ENI, returning
	// the IPs actually assigned. If ips is non-empty those addresses are
	// assigned; otherwise count new IPs are allocated.
	AssignPrivateIPAddresses(eniID string, count int, ips []string) ([]string, error)

	// UnassignPrivateIPAddresses removes secondary private IPs from an ENI.
	UnassignPrivateIPAddresses(eniID string, ips []string) error

	// ModifyNetworkInterfaceAttribute updates a single attribute of an ENI.
	ModifyNetworkInterfaceAttribute(eniID, attr, value string) error

	// SetNetworkInterfaceDeleteOnTermination updates the DeleteOnTermination
	// flag for the attachment identified by attachmentID.
	SetNetworkInterfaceDeleteOnTermination(attachmentID string, del bool) error
	SetNetworkInterfaceSecurityGroups(eniID string, groupIDs []string) error

	// ---- spot instances ----

	// RequestSpotInstances creates InstanceCount spot instance requests (mock:
	// immediately fulfilled), defaulting to 1 when omitted.
	RequestSpotInstances(
		imageID, instanceType, subnetID, spotPrice string,
		tags map[string]string,
		opts ...RequestSpotInstancesOptions,
	) ([]*SpotInstanceRequest, error)

	// DescribeSpotInstanceRequests returns spot requests, optionally filtered by IDs.
	DescribeSpotInstanceRequests(ids []string) []*SpotInstanceRequest

	// CancelSpotInstanceRequests cancels the given spot requests.
	CancelSpotInstanceRequests(ids []string) error

	// ---- placement groups ----

	// CreatePlacementGroup creates a new placement group.
	CreatePlacementGroup(name, strategy string, tags map[string]string) (*PlacementGroup, error)

	// DescribePlacementGroups returns placement groups, optionally filtered by names.
	DescribePlacementGroups(names []string) []*PlacementGroup

	// DeletePlacementGroup removes a placement group by name.
	DeletePlacementGroup(name string) error

	// ---- tags ----

	// CreateTags adds or updates tags on one or more resources.
	CreateTags(resourceIDs []string, tags map[string]string) error

	// DeleteTags removes the specified tag keys from one or more resources.
	DeleteTags(resourceIDs []string, keys []string) error

	// DescribeTags returns tag entries, optionally filtered by resource IDs.
	DescribeTags(resourceIDs []string) []TagEntry

	// TagsForResource returns a copy of all tags currently set on a single
	// resource. Returns an empty (non-nil) map when nothing is tagged.
	TagsForResource(resourceID string) map[string]string

	// TagsForResources returns a copy of the tags for each of resourceIDs
	// under a single lock. Resources with no tags are omitted; a missing key
	// means "no tags" (reading a nil map is safe).
	TagsForResources(resourceIDs []string) map[string]map[string]string

	// ---- accept / advertise / allocate operations ----

	// AcceptAddressTransfer accepts a pending Elastic IP address transfer.
	AcceptAddressTransfer(address string) (*AddressTransfer, error)

	// AcceptCapacityReservationBillingOwnership accepts billing ownership of a capacity reservation.
	AcceptCapacityReservationBillingOwnership(
		capacityReservationID string,
	) (*CapacityReservation, error)

	// AcceptReservedInstancesExchangeQuote accepts a reserved instances exchange quote.
	AcceptReservedInstancesExchangeQuote(
		reservedInstanceIDs []string,
	) (*ReservedInstancesExchange, error)

	// AcceptTransitGatewayMulticastDomainAssociations accepts multicast domain subnet associations.
	AcceptTransitGatewayMulticastDomainAssociations(
		transitGatewayMulticastDomainID, transitGatewayAttachmentID string,
		subnetIDs []string,
	) ([]*TransitGatewayMulticastDomainAssociation, error)

	// AcceptTransitGatewayPeeringAttachment accepts a transit gateway peering attachment.
	AcceptTransitGatewayPeeringAttachment(
		transitGatewayAttachmentID string,
	) (*TransitGatewayPeeringAttachment, error)

	// AcceptTransitGatewayVpcAttachment accepts a transit gateway VPC attachment.
	AcceptTransitGatewayVpcAttachment(
		transitGatewayAttachmentID string,
	) (*TransitGatewayVpcAttachment, error)

	// AcceptVpcEndpointConnections accepts VPC endpoint connections to a service.
	AcceptVpcEndpointConnections(
		serviceID string,
		vpcEndpointIDs []string,
	) ([]*VpcEndpointConnection, error)

	// AcceptVpcPeeringConnection accepts a VPC peering connection.
	AcceptVpcPeeringConnection(vpcPeeringConnectionID string) (*VpcPeeringConnection, error)

	// AdvertiseByoipCidr marks a BYOIP CIDR range as advertised.
	AdvertiseByoipCidr(cidr string) (*ByoipCidr, error)

	// AllocateHosts allocates one or more Dedicated Hosts.
	AllocateHosts(
		availabilityZone, instanceType string, hostCount int, autoPlacement, hostRecovery string,
	) ([]*Host, error)

	// ---- describe operations for new resource types ----

	// DescribeCapacityReservations returns capacity reservations, optionally filtered by IDs.
	DescribeCapacityReservations(ids []string) []*CapacityReservation

	// DescribeByoipCidrs returns BYOIP CIDRs, optionally filtered by state.
	DescribeByoipCidrs(state string) []*ByoipCidr

	// DescribeHosts returns dedicated hosts, optionally filtered by IDs.
	DescribeHosts(ids []string) []*Host

	// DescribeVpcPeeringConnections returns VPC peering connections, optionally filtered by IDs.
	DescribeVpcPeeringConnections(ids []string) []*VpcPeeringConnection

	// CreateVpcPeeringConnection creates a new pending VPC peering connection.
	CreateVpcPeeringConnection(
		requesterVPCID, accepterVPCID, peerOwnerID, peerRegion string,
	) (*VpcPeeringConnection, error)

	// DeleteVpcPeeringConnection removes a VPC peering connection.
	DeleteVpcPeeringConnection(id string) error

	// ---- NACL: replace/reassociate ----

	// ReplaceNetworkACLEntry replaces a NACL rule by (ruleNumber, egress).
	ReplaceNetworkACLEntry(
		aclID string, ruleNumber int, protocol, action, cidr string,
		egress bool, fromPort, toPort int,
	) error

	// ReplaceNetworkACLAssociation moves a subnet to a different NACL.
	ReplaceNetworkACLAssociation(aclID, subnetID string) (string, error)

	// ---- VPC endpoint services ----

	// DescribeVpcEndpointServices returns available AWS endpoint service names.
	DescribeVpcEndpointServices() []string

	// ---- Instance type offerings ----

	// DescribeInstanceTypeOfferings returns available instance type / AZ pairs.
	DescribeInstanceTypeOfferings() []InstanceTypeOffering

	// ---- Transit gateways ----

	// DescribeTransitGateways returns transit gateways, optionally filtered by IDs.
	DescribeTransitGateways(ids []string) []*TransitGateway

	// CreateTransitGateway creates a new transit gateway.
	CreateTransitGateway(p CreateTransitGatewayParams) (*TransitGateway, error)

	// DeleteTransitGateway removes a transit gateway by ID, returning a copy
	// of the deleted gateway (State transitioned to "deleting").
	DeleteTransitGateway(id string) (*TransitGateway, error)

	// CreateTransitGatewayVpcAttachment creates a TGW VPC attachment.
	CreateTransitGatewayVpcAttachment(
		tgwID, vpcID string,
		subnetIDs []string,
		tags map[string]string,
	) (*TransitGatewayVpcAttachment, error)

	// DescribeTransitGatewayVpcAttachments returns TGW VPC attachments, optionally filtered by IDs.
	DescribeTransitGatewayVpcAttachments(ids []string) []*TransitGatewayVpcAttachment

	// DeleteTransitGatewayVpcAttachment removes a TGW VPC attachment by ID.
	DeleteTransitGatewayVpcAttachment(id string) error

	// ---- Flow Logs ----

	// CreateFlowLogs creates flow log records for the given resources.
	CreateFlowLogs(
		resourceIDs []string,
		trafficType, logDestinationType, logDestination, logFormat string,
		maxAggregationInterval int32,
		tags map[string]string,
	) ([]*FlowLog, error)

	// DescribeFlowLogs returns flow logs, optionally filtered by IDs.
	DescribeFlowLogs(ids []string) []*FlowLog

	// DeleteFlowLogs removes flow logs by ID.
	DeleteFlowLogs(ids []string) error

	// ---- DHCP Options ----

	// CreateDhcpOptions creates a new DHCP options set with optional tags.
	CreateDhcpOptions(configs []DhcpConfiguration, tags map[string]string) (*DhcpOptions, error)

	// DescribeDhcpOptions returns DHCP option sets, optionally filtered by IDs.
	DescribeDhcpOptions(ids []string) ([]*DhcpOptions, error)

	// AssociateDhcpOptions associates a DHCP options set with a VPC.
	AssociateDhcpOptions(dhcpOptionsID, vpcID string) error

	// DeleteDhcpOptions removes a DHCP options set by ID.
	DeleteDhcpOptions(id string) error

	// ---- Launch Template extras ----

	// ModifyLaunchTemplate updates the default version of a launch template.
	ModifyLaunchTemplate(id string, defaultVersion int64) (*LaunchTemplate, error)

	// CreateLaunchTemplateVersion adds a new version to a launch template.
	CreateLaunchTemplateVersion(id, imageID, instanceType, sourceVersion string) (*LaunchTemplateVersion, error)

	// DeleteLaunchTemplateVersions removes specific versions from a launch template.
	DeleteLaunchTemplateVersions(id string, versions []int64) ([]int64, error)

	ResolveLaunchTemplateData(idOrName, version string) (map[string]string, error)
	LaunchTemplateVersions(idOrName string) (*LaunchTemplate, []LaunchTemplateVersion, error)
	AllLaunchTemplateVersions() []LaunchTemplateVersion
	CreateLaunchTemplateWithData(name, description string, data, tags map[string]string) (*LaunchTemplate, error)
	CreateLaunchTemplateVersionWithData(
		idOrName, sourceVersion, description string, data map[string]string,
	) (*LaunchTemplateVersion, error)
	DeleteLaunchTemplateVersionsDetailed(idOrName string, versions []int64) (*LaunchTemplate, []int64, []int64, error)
	ModifyLaunchTemplateByRef(idOrName string, defaultVersion int64) (*LaunchTemplate, error)

	// GetLaunchTemplateData returns synthesized launch template data from an instance.
	GetLaunchTemplateData(instanceID string) (*LaunchTemplate, error)

	// ---- Egress-only Internet Gateway ----

	// CreateEgressOnlyInternetGateway creates a new egress-only internet gateway.
	CreateEgressOnlyInternetGateway(vpcID string) (*EgressOnlyInternetGateway, error)

	// DescribeEgressOnlyInternetGateways returns egress-only internet gateways, optionally filtered by IDs.
	DescribeEgressOnlyInternetGateways(ids []string) []*EgressOnlyInternetGateway

	// DeleteEgressOnlyInternetGateway removes an egress-only internet gateway.
	DeleteEgressOnlyInternetGateway(id string) error

	// ---- IAM Instance Profile Associations ----

	// AssociateIamInstanceProfile associates an IAM instance profile with an instance.
	AssociateIamInstanceProfile(
		instanceID, profileARN string,
	) (*IamInstanceProfileAssociation, error)

	// DisassociateIamInstanceProfile removes an IAM instance profile association.
	DisassociateIamInstanceProfile(associationID string) (*IamInstanceProfileAssociation, error)

	// DescribeIamInstanceProfileAssociations returns IAM instance profile associations.
	DescribeIamInstanceProfileAssociations(
		associationIDs []string,
		instanceID string,
	) []*IamInstanceProfileAssociation

	// ReplaceIamInstanceProfileAssociation replaces the IAM instance profile on an existing association.
	ReplaceIamInstanceProfileAssociation(
		associationID, profileARN string,
	) (*IamInstanceProfileAssociation, error)

	// ---- Route Table extras ----

	// ReplaceRouteTableAssociation replaces an existing route table association with a new route table.
	ReplaceRouteTableAssociation(associationID, newRouteTableID string) (string, error)

	// ---- VPC CIDR ----

	// AssociateVpcCidrBlock associates a secondary CIDR block with a VPC.
	AssociateVpcCidrBlock(vpcID, cidrBlock string) (*VpcCidrBlockAssociation, error)

	// SecondaryCidrBlockAssociationsForVPC returns vpcID's secondary CIDR
	// block associations (not including the primary CIDR block).
	SecondaryCidrBlockAssociationsForVPC(vpcID string) []*VpcCidrBlockAssociation

	// AssociateVpcIpv6CidrBlock associates an IPv6 CIDR block with a VPC.
	AssociateVpcIpv6CidrBlock(
		vpcID, ipv6Pool, ipv6CidrBlock, networkBorderGroup string,
	) (*VpcIpv6CidrBlockAssociation, error)

	// DisassociateVpcIpv6CidrBlock removes an IPv6 CIDR block association from a VPC.
	DisassociateVpcIpv6CidrBlock(associationID string) (vpcID string, assoc *VpcIpv6CidrBlockAssociation, err error)

	// SecondaryIpv6CidrBlockAssociationsForVPC returns vpcID's IPv6 CIDR block associations.
	SecondaryIpv6CidrBlockAssociationsForVPC(vpcID string) []*VpcIpv6CidrBlockAssociation

	// ---- Transit Gateway Route Tables ----

	// CreateTransitGatewayRouteTable creates a new TGW route table.
	CreateTransitGatewayRouteTable(tgwID string, tags map[string]string) (*TransitGatewayRouteTable, error)

	// DescribeTransitGatewayRouteTables returns TGW route tables, optionally filtered by IDs.
	DescribeTransitGatewayRouteTables(ids []string) []*TransitGatewayRouteTable

	// DeleteTransitGatewayRouteTable removes a TGW route table.
	DeleteTransitGatewayRouteTable(id string) error

	// ---- Transit Gateway Routes ----

	// CreateTransitGatewayRoute adds a static route to a TGW route table.
	// blackhole=true creates a blackhole route (attachmentID is ignored).
	CreateTransitGatewayRoute(
		routeTableID, destinationCIDR, attachmentID string,
		blackhole bool,
	) (*TransitGatewayRoute, error)

	// DeleteTransitGatewayRoute removes a static route from a TGW route table.
	DeleteTransitGatewayRoute(routeTableID, destinationCIDR string) error

	// ReplaceTransitGatewayRoute replaces an existing route in a TGW route
	// table (blackhole=true replaces it with a blackhole route).
	ReplaceTransitGatewayRoute(
		routeTableID, destinationCIDR, attachmentID string,
		blackhole bool,
	) (*TransitGatewayRoute, error)

	// ---- Transit Gateway Route Table Associations ----

	// AssociateTransitGatewayRouteTable associates a TGW attachment with a route table.
	AssociateTransitGatewayRouteTable(
		routeTableID, attachmentID string,
	) (*TransitGatewayRouteTableAssociation, error)

	// DisassociateTransitGatewayRouteTable removes an association between a TGW attachment and route table.
	DisassociateTransitGatewayRouteTable(routeTableID, attachmentID string) error

	// GetTransitGatewayRouteTableAssociations returns the attachment associations for a TGW route table.
	GetTransitGatewayRouteTableAssociations(
		routeTableID string,
	) ([]*TransitGatewayRouteTableAssociation, error)

	// GetTransitGatewayRouteTablePropagations returns the propagations for a TGW route table.
	GetTransitGatewayRouteTablePropagations(
		routeTableID string,
	) ([]*TransitGatewayRouteTablePropagation, error)

	// GetTransitGatewayAttachmentPropagations returns the route tables an attachment propagates into.
	GetTransitGatewayAttachmentPropagations(
		attachmentID string,
	) ([]*TransitGatewayAttachmentPropagation, error)

	// SearchTransitGatewayRoutes returns the routes in a TGW route table matching the given filters.
	SearchTransitGatewayRoutes(
		routeTableID string,
		filters map[string][]string,
	) ([]*TransitGatewayRoute, error)

	// ExportTransitGatewayRoutes exports the routes in a TGW route table to S3, returning the S3 URL.
	ExportTransitGatewayRoutes(routeTableID, s3Bucket string) (string, error)

	// ModifyTransitGatewayVpcAttachment adds and/or removes subnets from a TGW VPC attachment.
	ModifyTransitGatewayVpcAttachment(
		attachmentID string,
		addSubnetIDs, removeSubnetIDs []string,
	) (*TransitGatewayVpcAttachment, error)

	// RejectTransitGatewayVpcAttachment rejects a pending TGW VPC attachment.
	RejectTransitGatewayVpcAttachment(attachmentID string) (*TransitGatewayVpcAttachment, error)

	// RejectTransitGatewayPeeringAttachment rejects a pending TGW peering attachment.
	RejectTransitGatewayPeeringAttachment(
		attachmentID string,
	) (*TransitGatewayPeeringAttachment, error)

	// RejectTransitGatewayMulticastDomainAssociations rejects a request to associate
	// subnets with a transit gateway multicast domain.
	RejectTransitGatewayMulticastDomainAssociations(
		domainID, attachmentID string,
		subnetIDs []string,
	) ([]*TransitGatewayMulticastDomainAssociation, error)

	// ModifyTransitGatewayMeteringPolicy adds and/or removes middlebox attachment IDs
	// from a TGW metering policy.
	ModifyTransitGatewayMeteringPolicy(
		policyID string,
		addAttachmentIDs, removeAttachmentIDs []string,
	) (*TransitGatewayMeteringPolicy, error)

	// GetTransitGatewayMeteringPolicyEntries returns the entries for a TGW metering policy.
	GetTransitGatewayMeteringPolicyEntries(
		policyID string,
	) ([]*TransitGatewayMeteringPolicyEntry, error)

	// ---- Transit Gateway Policy Tables ----

	// CreateTransitGatewayPolicyTable creates a new policy table on a transit gateway.
	CreateTransitGatewayPolicyTable(tgwID string, tags map[string]string) (*TransitGatewayPolicyTable, error)

	// DescribeTransitGatewayPolicyTables returns policy tables, optionally filtered by ID.
	DescribeTransitGatewayPolicyTables(ids []string) []*TransitGatewayPolicyTable

	// DeleteTransitGatewayPolicyTable removes a policy table.
	DeleteTransitGatewayPolicyTable(id string) error

	// AssociateTransitGatewayPolicyTable associates a TGW attachment with a policy table.
	AssociateTransitGatewayPolicyTable(
		policyTableID, attachmentID string,
	) (*TransitGatewayPolicyTableAssociation, error)

	// DisassociateTransitGatewayPolicyTable removes an association between a TGW
	// attachment and a policy table.
	DisassociateTransitGatewayPolicyTable(
		policyTableID, attachmentID string,
	) (*TransitGatewayPolicyTableAssociation, error)

	// GetTransitGatewayPolicyTableAssociations returns the attachment associations for a policy table.
	GetTransitGatewayPolicyTableAssociations(
		policyTableID string,
	) []*TransitGatewayPolicyTableAssociation

	// GetTransitGatewayPolicyTableEntries returns the entries created against a
	// policy table via CreateTransitGatewayPolicyTableEntry.
	GetTransitGatewayPolicyTableEntries(policyTableID string) ([]*TransitGatewayPolicyTableEntry, error)

	// CreateTransitGatewayPolicyTableEntry adds a traffic-matching rule to a
	// policy table.
	CreateTransitGatewayPolicyTableEntry(
		policyTableID string,
		entry *TransitGatewayPolicyTableEntry,
	) (*TransitGatewayPolicyTableEntry, error)

	// ModifyTransitGatewayPolicyTableEntry updates the target route table
	// and/or matching rule of an existing policy table entry.
	ModifyTransitGatewayPolicyTableEntry(
		policyTableID string,
		ruleNumber int,
		updates *TransitGatewayPolicyTableEntry,
	) (*TransitGatewayPolicyTableEntry, error)

	// DeleteTransitGatewayPolicyTableEntry removes a single rule from a policy table.
	DeleteTransitGatewayPolicyTableEntry(
		policyTableID string,
		ruleNumber int,
	) (*TransitGatewayPolicyTableEntry, error)

	// ---- Transit Gateway Route Table Announcements ----

	// CreateTransitGatewayRouteTableAnnouncement announces a TGW route table across a
	// peering attachment.
	CreateTransitGatewayRouteTableAnnouncement(
		routeTableID, peeringAttachmentID string,
	) (*TransitGatewayRouteTableAnnouncement, error)

	// DescribeTransitGatewayRouteTableAnnouncements returns route table announcements,
	// optionally filtered by ID.
	DescribeTransitGatewayRouteTableAnnouncements(ids []string) []*TransitGatewayRouteTableAnnouncement

	// DeleteTransitGatewayRouteTableAnnouncement removes a route table announcement.
	DeleteTransitGatewayRouteTableAnnouncement(id string) error

	// ---- Transit Gateway Multicast Domains ----

	// CreateTransitGatewayMulticastDomain creates a new multicast domain on a transit gateway.
	CreateTransitGatewayMulticastDomain(
		tgwID, autoAcceptSharedAssociations, igmpv2Support, staticSourcesSupport string,
		tags map[string]string,
	) (*TransitGatewayMulticastDomain, error)

	// DescribeTransitGatewayMulticastDomains returns multicast domains, optionally filtered by ID.
	DescribeTransitGatewayMulticastDomains(ids []string) []*TransitGatewayMulticastDomain

	// DeleteTransitGatewayMulticastDomain removes a multicast domain.
	DeleteTransitGatewayMulticastDomain(id string) error

	// AssociateTransitGatewayMulticastDomain associates subnets with a multicast domain.
	AssociateTransitGatewayMulticastDomain(
		domainID, attachmentID string,
		subnetIDs []string,
	) ([]*TransitGatewayMulticastDomainAssociation, error)

	// DisassociateTransitGatewayMulticastDomain removes subnet associations from a multicast domain.
	DisassociateTransitGatewayMulticastDomain(
		domainID, attachmentID string,
		subnetIDs []string,
	) ([]*TransitGatewayMulticastDomainAssociation, error)

	// GetTransitGatewayMulticastDomainAssociations returns the subnet associations for a multicast domain.
	GetTransitGatewayMulticastDomainAssociations(
		domainID string,
	) []*TransitGatewayMulticastDomainAssociation

	// RegisterTransitGatewayMulticastGroupMembers registers network interfaces as multicast group members.
	RegisterTransitGatewayMulticastGroupMembers(
		domainID, groupIP string,
		eniIDs []string,
	) (*TransitGatewayMulticastGroupMembership, error)

	// DeregisterTransitGatewayMulticastGroupMembers removes network interfaces as multicast group members.
	DeregisterTransitGatewayMulticastGroupMembers(
		domainID, groupIP string,
		eniIDs []string,
	) (*TransitGatewayMulticastGroupMembership, error)

	// RegisterTransitGatewayMulticastGroupSources registers network interfaces as multicast group sources.
	RegisterTransitGatewayMulticastGroupSources(
		domainID, groupIP string,
		eniIDs []string,
	) (*TransitGatewayMulticastGroupMembership, error)

	// DeregisterTransitGatewayMulticastGroupSources removes network interfaces as multicast group sources.
	DeregisterTransitGatewayMulticastGroupSources(
		domainID, groupIP string,
		eniIDs []string,
	) (*TransitGatewayMulticastGroupMembership, error)

	// SearchTransitGatewayMulticastGroups returns the multicast group entries for a domain.
	SearchTransitGatewayMulticastGroups(domainID string) []*TransitGatewayMulticastGroupEntry

	// ---- Transit Gateway Metering Policies ----

	// CreateTransitGatewayMeteringPolicy creates a new metering policy on a transit gateway.
	CreateTransitGatewayMeteringPolicy(
		tgwID string,
		middleboxAttachmentIDs []string,
		tags map[string]string,
	) (*TransitGatewayMeteringPolicy, error)

	// DescribeTransitGatewayMeteringPolicies returns metering policies, optionally filtered by ID.
	DescribeTransitGatewayMeteringPolicies(ids []string) []*TransitGatewayMeteringPolicy

	// DeleteTransitGatewayMeteringPolicy removes a metering policy.
	DeleteTransitGatewayMeteringPolicy(id string) error

	// CreateTransitGatewayMeteringPolicyEntry adds a rule to a metering policy.
	CreateTransitGatewayMeteringPolicyEntry(
		policyID string,
		entry *TransitGatewayMeteringPolicyEntry,
	) (*TransitGatewayMeteringPolicyEntry, error)

	// DeleteTransitGatewayMeteringPolicyEntry removes a rule from a metering policy.
	DeleteTransitGatewayMeteringPolicyEntry(
		policyID string,
		ruleNumber int,
	) (*TransitGatewayMeteringPolicyEntry, error)

	// ---- VPN Gateways ----

	// CreateVpnGateway creates a new virtual private gateway.
	CreateVpnGateway(gatewayType string, amazonSideAsn int64) (*VpnGateway, error)

	// DescribeVpnGateways returns virtual private gateways, optionally filtered by IDs.
	DescribeVpnGateways(ids []string) []*VpnGateway

	// DeleteVpnGateway removes a VPN gateway.
	DeleteVpnGateway(id string) error

	// AttachVpnGateway attaches a VPN gateway to a VPC.
	AttachVpnGateway(vgwID, vpcID string) error

	// DetachVpnGateway detaches a VPN gateway from a VPC.
	DetachVpnGateway(vgwID, vpcID string) error

	// ---- Customer Gateways ----

	// CreateCustomerGateway creates a new customer gateway.
	CreateCustomerGateway(gatewayType, ipAddress, bgpAsn string) (*CustomerGateway, error)

	// DescribeCustomerGateways returns customer gateways, optionally filtered by IDs.
	DescribeCustomerGateways(ids []string) ([]*CustomerGateway, error)

	// DeleteCustomerGateway removes a customer gateway.
	DeleteCustomerGateway(id string) error

	// ---- VPN Connections ----

	// CreateVpnConnection creates a VPN connection terminating on a VPN
	// gateway or a transit gateway (transitGatewayID is variadic).
	CreateVpnConnection(
		connType, customerGatewayID, vpnGatewayID string, transitGatewayID ...string,
	) (*VpnConnection, error)

	// DescribeVpnConnections returns VPN connections, optionally filtered by IDs.
	DescribeVpnConnections(ids []string) []*VpnConnection

	// DeleteVpnConnection removes a VPN connection.
	DeleteVpnConnection(id string) error

	// GetVpnConnectionRoutes returns the static routes registered against a VPN connection.
	GetVpnConnectionRoutes(vpnConnectionID string) []*VpnConnectionRoute

	// ModifyVpnConnectionOptions updates the negotiated local/remote IPv4/IPv6 CIDRs,
	// tunnel bandwidth, and the static-routes-only flag of a VPN connection.
	ModifyVpnConnectionOptions(
		vpnConnectionID, localIPv4CIDR, remoteIPv4CIDR string, staticRoutesOnly *bool,
		extra ...VpnConnectionExtraOptions,
	) (*VpnConnection, error)

	// SetVpnConnectionStaticRoutesOnly sets the StaticRoutesOnly flag captured
	// at CreateVpnConnection time.
	SetVpnConnectionStaticRoutesOnly(vpnConnectionID string, staticRoutesOnly bool)

	// ModifyVpnTunnelOptions updates the configuration of a single tunnel of a VPN connection.
	ModifyVpnTunnelOptions(
		vpnConnectionID, outsideIPAddress string, opts VpnTunnelOptionsModify,
	) (*VpnConnection, error)

	// ModifyVpnTunnelCertificate provisions a certificate-based authentication certificate for
	// a single tunnel of a VPN connection.
	ModifyVpnTunnelCertificate(vpnConnectionID, outsideIPAddress string) (*VpnConnection, error)

	// GetVpnConnectionDeviceTypes returns the static catalog of supported customer gateway
	// device types.
	GetVpnConnectionDeviceTypes() []VpnConnectionDeviceType

	// GetVpnConnectionDeviceSampleConfiguration generates a sample vendor configuration for a
	// VPN connection's tunnels.
	GetVpnConnectionDeviceSampleConfiguration(vpnConnectionID, deviceTypeID, ikeVersion string) (string, error)

	// GetVpnTunnelReplacementStatus reports pending AWS-initiated tunnel endpoint maintenance
	// for a single tunnel of a VPN connection.
	GetVpnTunnelReplacementStatus(vpnConnectionID, outsideIPAddress string) (*VpnTunnelReplacementStatus, error)

	// ---- VPC Peering extras ----

	// RejectVpcPeeringConnection rejects a pending VPC peering connection.
	RejectVpcPeeringConnection(id string) error

	// ---- VPC Endpoint Service Configurations ----

	// CreateVpcEndpointServiceConfiguration creates a new endpoint service config.
	CreateVpcEndpointServiceConfiguration(
		acceptanceRequired bool,
		nlbARNs []string,
	) (*VpcEndpointServiceConfig, error)

	// DescribeVpcEndpointServiceConfigurations returns endpoint service configs, optionally filtered by IDs.
	DescribeVpcEndpointServiceConfigurations(ids []string) []*VpcEndpointServiceConfig

	// DeleteVpcEndpointServiceConfigurations removes endpoint service configs by IDs.
	DeleteVpcEndpointServiceConfigurations(ids []string) error

	// ModifyVpcEndpointServiceConfiguration updates acceptance required for a service config.
	ModifyVpcEndpointServiceConfiguration(id string, acceptanceRequired bool) error

	// ---- IPAM ----

	// CreateIpam creates a new IPAM instance, along with its default scopes and resource discovery.
	CreateIpam(opts ...IpamOptions) (*Ipam, error)

	// DescribeIpams returns IPAM instances, optionally filtered by IDs.
	DescribeIpams(ids []string) []*Ipam

	// ModifyIpam updates an IPAM's description, operating regions, or tier.
	ModifyIpam(id string, opts IpamOptions) (*Ipam, error)

	// DeleteIpam removes an IPAM instance.
	DeleteIpam(id string, cascade ...bool) error

	// CreateIpamScope creates an additional (non-default) private IPAM scope.
	CreateIpamScope(ipamID, description string) (*IpamScope, error)

	// DescribeIpamScopes returns IPAM scopes, optionally filtered by IDs.
	DescribeIpamScopes(ids []string) []*IpamScope

	// ModifyIpamScope updates an IPAM scope's description.
	ModifyIpamScope(id, description string) (*IpamScope, error)

	// DeleteIpamScope removes a non-default IPAM scope.
	DeleteIpamScope(id string) error

	// CreateIpamPool creates a new IPAM pool.
	CreateIpamPool(ipamID, addressFamily, locale, cidr string, opts ...IpamPoolOptions) (*IpamPool, error)

	// DescribeIpamPools returns IPAM pools, optionally filtered by IDs.
	DescribeIpamPools(ids []string) []*IpamPool

	// ModifyIpamPool updates mutable attributes of an IPAM pool.
	ModifyIpamPool(id string, opts IpamPoolOptions) (*IpamPool, error)

	// DeleteIpamPool removes an IPAM pool.
	DeleteIpamPool(id string) error

	// ProvisionIpamPoolCidr adds a CIDR range to an IPAM pool's provisioned space.
	ProvisionIpamPoolCidr(poolID, cidr string) (*IpamPoolCidr, error)

	// DeprovisionIpamPoolCidr removes a provisioned CIDR range from an IPAM pool.
	DeprovisionIpamPoolCidr(poolID, cidr string) (*IpamPoolCidr, error)

	// GetIpamPoolCidrs returns the CIDR ranges provisioned to an IPAM pool.
	GetIpamPoolCidrs(poolID string) []*IpamPoolCidr

	// AllocateIpamPoolCidr allocates a CIDR from an IPAM pool.
	AllocateIpamPoolCidr(
		poolID, cidr string, netmaskLength int, opts ...IpamAllocationOptions,
	) (*IpamPoolAllocation, error)

	// GetIpamPoolAllocations returns allocations for an IPAM pool, optionally filtered to one ID.
	GetIpamPoolAllocations(poolID, allocationID string) ([]*IpamPoolAllocation, error)

	// DescribeIpamPoolAllocations returns IPAM pool allocations across all
	// pools, optionally filtered to the given allocation IDs.
	DescribeIpamPoolAllocations(allocationIDs []string) []*IpamPoolAllocation

	// ModifyIpamPoolAllocation updates the description of an IPAM pool allocation.
	ModifyIpamPoolAllocation(allocationID, description string) (*IpamPoolAllocation, error)

	// ReleaseIpamPoolAllocation releases an IPAM pool allocation.
	ReleaseIpamPoolAllocation(poolID, allocationID string) error

	// DescribeIpamResourceDiscoveries returns IPAM resource discoveries, optionally filtered by IDs.
	DescribeIpamResourceDiscoveries(ids []string) []*IpamResourceDiscovery

	// DescribeIpamResourceDiscoveryAssociations returns IPAM resource discovery associations.
	DescribeIpamResourceDiscoveryAssociations(ids []string) []*IpamResourceDiscoveryAssociation

	// CreateIpamResourceDiscovery creates a standalone (non-default) IPAM resource discovery.
	CreateIpamResourceDiscovery(description string, operatingRegions []string) (*IpamResourceDiscovery, error)

	// DeleteIpamResourceDiscovery removes a non-default IPAM resource discovery.
	DeleteIpamResourceDiscovery(id string) (*IpamResourceDiscovery, error)

	// AssociateIpamResourceDiscovery associates a resource discovery with an IPAM.
	AssociateIpamResourceDiscovery(ipamID, discoveryID string) (*IpamResourceDiscoveryAssociation, error)

	// DisassociateIpamResourceDiscovery removes a resource discovery association from an IPAM.
	DisassociateIpamResourceDiscovery(assocID string) (*IpamResourceDiscoveryAssociation, error)

	// ModifyIpamResourceDiscovery updates a resource discovery's description/operating regions.
	ModifyIpamResourceDiscovery(
		id, description string, addOperatingRegions, removeOperatingRegions []string,
	) (*IpamResourceDiscovery, error)

	// GetIpamResourceCidrs returns resource CIDRs monitored by IPAM in a given scope.
	GetIpamResourceCidrs(scopeID, poolID, resourceID, resourceOwner, resourceType string) ([]*IpamResourceCidr, error)

	// ModifyIpamResourceCidr moves/updates a monitored resource CIDR.
	ModifyIpamResourceCidr(
		currentScopeID, resourceCidr, resourceID, resourceRegion string, monitored bool, destScopeID string,
	) (*IpamResourceCidr, error)

	// ProvisionIpamByoasn provisions a public ASN for use with an IPAM's BYOIP CIDRs.
	ProvisionIpamByoasn(ipamID, asn string) (*IpamByoasn, error)

	// DeprovisionIpamByoasn releases a previously-provisioned BYOASN.
	DeprovisionIpamByoasn(ipamID, asn string) (*IpamByoasn, error)

	// DescribeIpamByoasn returns all provisioned BYOASNs.
	DescribeIpamByoasn() []*IpamByoasn

	// AssociateIpamByoasn associates a provisioned BYOASN with a BYOIP CIDR.
	AssociateIpamByoasn(asn, cidr string) (*IpamAsnAssociation, error)

	// DisassociateIpamByoasn removes the association between a BYOASN and a BYOIP CIDR.
	DisassociateIpamByoasn(asn, cidr string) (*IpamAsnAssociation, error)

	// CreateIpamExternalResourceVerificationToken creates an external resource verification token.
	CreateIpamExternalResourceVerificationToken(ipamID string) (*IpamExternalResourceVerificationToken, error)

	// DeleteIpamExternalResourceVerificationToken removes a verification token.
	DeleteIpamExternalResourceVerificationToken(id string) (*IpamExternalResourceVerificationToken, error)

	// DescribeIpamExternalResourceVerificationTokens returns verification tokens.
	DescribeIpamExternalResourceVerificationTokens(ids []string) []*IpamExternalResourceVerificationToken

	// CreateIpamPrefixListResolver creates a new IPAM prefix list resolver.
	CreateIpamPrefixListResolver(
		ipamID, addressFamily, description string, rules []IpamPrefixListResolverRule,
	) (*IpamPrefixListResolver, error)

	// DeleteIpamPrefixListResolver removes a prefix list resolver.
	DeleteIpamPrefixListResolver(id string) (*IpamPrefixListResolver, error)

	// DescribeIpamPrefixListResolvers returns prefix list resolvers.
	DescribeIpamPrefixListResolvers(ids []string) []*IpamPrefixListResolver

	// ModifyIpamPrefixListResolver updates a resolver's description and/or rules.
	ModifyIpamPrefixListResolver(
		id, description string, rules []IpamPrefixListResolverRule, rulesProvided bool,
	) (*IpamPrefixListResolver, error)

	// GetIpamPrefixListResolverRules returns a resolver's current CIDR selection rules.
	GetIpamPrefixListResolverRules(resolverID string) ([]IpamPrefixListResolverRule, error)

	// GetIpamPrefixListResolverVersions returns a resolver's recorded version numbers.
	GetIpamPrefixListResolverVersions(resolverID string) ([]int64, error)

	// GetIpamPrefixListResolverVersionEntries returns the CIDR entries of a resolver version.
	GetIpamPrefixListResolverVersionEntries(resolverID string, version int64) ([]string, error)

	// CreateIpamPrefixListResolverTarget associates a managed prefix list with a resolver.
	CreateIpamPrefixListResolverTarget(
		resolverID, prefixListID, prefixListRegion string, trackLatestVersion bool, desiredVersion *int64,
	) (*IpamPrefixListResolverTarget, error)

	// DeleteIpamPrefixListResolverTarget removes a resolver target.
	DeleteIpamPrefixListResolverTarget(id string) (*IpamPrefixListResolverTarget, error)

	// DescribeIpamPrefixListResolverTargets returns resolver targets.
	DescribeIpamPrefixListResolverTargets(resolverID string, ids []string) []*IpamPrefixListResolverTarget

	// ModifyIpamPrefixListResolverTarget updates a target's desired version/tracking flag.
	ModifyIpamPrefixListResolverTarget(
		id string, desiredVersion *int64, trackLatestVersion *bool,
	) (*IpamPrefixListResolverTarget, error)

	// CreateIpamPolicy creates a new IPAM policy under the given IPAM.
	CreateIpamPolicy(ipamID string) (*IpamPolicy, error)

	// DeleteIpamPolicy removes an IPAM policy.
	DeleteIpamPolicy(id string) (*IpamPolicy, error)

	// DescribeIpamPolicies returns IPAM policies, optionally filtered by IDs.
	DescribeIpamPolicies(ids []string) []*IpamPolicy

	// EnableIpamPolicy enables an IPAM policy for the current account or an Organizations target.
	EnableIpamPolicy(id, orgTargetID string) error

	// DisableIpamPolicy disables an IPAM policy for the current account or an Organizations target.
	DisableIpamPolicy(id, orgTargetID string) error

	// GetEnabledIpamPolicy returns the IPAM policy enabled for the current account, if any.
	GetEnabledIpamPolicy() (policyID string, enabled bool, managedBy string)

	// GetIpamPolicyOrganizationTargets returns the Organizations targets an IPAM policy is
	// enabled for.
	GetIpamPolicyOrganizationTargets(id string) ([]string, error)

	// GetIpamPolicyAllocationRules returns an IPAM policy's allocation rule documents.
	GetIpamPolicyAllocationRules(id, locale, resourceType string) ([]*IpamPolicyDocument, error)

	// ModifyIpamPolicyAllocationRules replaces an IPAM policy's allocation rules for a
	// (locale, resourceType) pair.
	ModifyIpamPolicyAllocationRules(
		id, locale, resourceType string, rules []IpamPolicyAllocationRule,
	) (*IpamPolicyDocument, error)

	// EnableIpamOrganizationAdminAccount enables an Organizations member account as the IPAM
	// delegated administrator account.
	EnableIpamOrganizationAdminAccount(accountID string) error

	// DisableIpamOrganizationAdminAccount disables the IPAM Organizations delegated
	// administrator account.
	DisableIpamOrganizationAdminAccount(accountID string) error

	// MoveByoipCidrToIpam associates an existing BYOIP CIDR with an IPAM pool.
	MoveByoipCidrToIpam(cidr, poolID, poolOwner string) (*ByoipCidr, error)

	// ---- IPAM internet registry / routing policy ----

	// CreateIpamInternetRegistryAssociation creates an association between an IPAM and an RIR.
	CreateIpamInternetRegistryAssociation(
		ipamID, organizationHandle, rir, description string,
	) (*IpamInternetRegistryAssociation, error)

	// DescribeIpamInternetRegistryAssociations returns internet registry associations,
	// optionally filtered by ID and/or generic filters.
	DescribeIpamInternetRegistryAssociations(
		ids []string, filters map[string][]string,
	) []*IpamInternetRegistryAssociation

	// EnableIpamInternetRegistryAssociation completes BPKI setup for a pending association.
	EnableIpamInternetRegistryAssociation(
		id, childHandle, parentBpkiTa, parentHandle, rpkiVersion, serviceURI string,
	) (*IpamInternetRegistryAssociation, error)

	// DeleteIpamInternetRegistryAssociation removes an internet registry association.
	DeleteIpamInternetRegistryAssociation(id string) (*IpamInternetRegistryAssociation, error)

	// GetIpamInternetRegistryAssociationAsns returns ASNs registered via an association.
	GetIpamInternetRegistryAssociationAsns(id string) ([]*IpamInternetRegistryAssociationAsn, error)

	// GetIpamInternetRegistryAssociationCidrs returns CIDRs registered via an association.
	GetIpamInternetRegistryAssociationCidrs(id string) ([]*IpamInternetRegistryAssociationCidr, error)

	// CreateIpamRoutingPolicyRegistration creates a routing policy registration (ROA) for a CIDR.
	CreateIpamRoutingPolicyRegistration(
		assocID, cidr string, asns []string, description string, maxLength int32, permitMoreSpecific, force bool,
	) (*IpamRoutingPolicyRegistrationDelta, error)

	// ModifyIpamRoutingPolicyRegistration updates an existing routing policy registration.
	ModifyIpamRoutingPolicyRegistration(
		assocID, cidr string, asns []string, description string, maxLength int32, permitMoreSpecific, force bool,
	) (*IpamRoutingPolicyRegistrationDelta, error)

	// DeleteIpamRoutingPolicyRegistration removes a routing policy registration.
	DeleteIpamRoutingPolicyRegistration(assocID, cidr string, force bool) (*IpamRoutingPolicyRegistrationDelta, error)

	// BatchModifyIpamRoutingPolicyRegistrations applies a batch of routing policy registration
	// changes described by deltaJSON.
	BatchModifyIpamRoutingPolicyRegistrations(
		assocID, deltaJSON string, force bool,
	) (*IpamRoutingPolicyRegistrationDelta, error)

	// GetIpamRoutingPolicyRegistrations returns routing policy registrations for an
	// association, optionally filtered to a single CIDR.
	GetIpamRoutingPolicyRegistrations(assocID, cidr string) ([]*IpamRoutingPolicyRegistration, error)

	// GetIpamRoutingPolicyRegistrationDeltas returns the change history for an association.
	GetIpamRoutingPolicyRegistrationDeltas(
		assocID, deltaID, chronologicalOrder string, startTime, endTime *time.Time,
	) ([]*IpamRoutingPolicyRegistrationDelta, error)

	// GetIpamRouteOriginAuthorizations returns the ROAs currently published for an association.
	GetIpamRouteOriginAuthorizations(assocID, cidr string) ([]*IpamRouteOriginAuthorization, error)

	// GetIpamDiscoveredRoutes validates the resource discovery ID; this backend does not model
	// BGP route discovery, so the caller always gets an empty (correctly-shaped) result.
	GetIpamDiscoveredRoutes(resourceDiscoveryID string) error

	// GetIpamRouteProtectionFindings validates the IPAM ID; this backend does not model RPKI
	// route validation, so the caller always gets an empty (correctly-shaped) result.
	GetIpamRouteProtectionFindings(ipamID string) error

	// ---- spot fleet ----

	// RequestSpotFleet creates a new Spot Fleet request and fulfills it.
	RequestSpotFleet(config SpotFleetRequestConfig) (*SpotFleetRequest, error)

	// DescribeSpotFleetRequests returns spot fleet requests, optionally filtered by IDs.
	DescribeSpotFleetRequests(fleetIDs []string) ([]*SpotFleetRequest, error)

	// CancelSpotFleetRequests cancels spot fleet requests.
	CancelSpotFleetRequests(
		fleetIDs []string,
		terminateInstances bool,
	) ([]SpotFleetCancelResult, error)

	// ModifySpotFleetRequest updates the target capacity of a spot fleet request.
	ModifySpotFleetRequest(
		fleetID string,
		targetCapacity int,
		excessTermination string,
	) (*SpotFleetRequest, error)

	// DescribeSpotFleetInstances returns the instances in a spot fleet.
	DescribeSpotFleetInstances(fleetID string) ([]SpotFleetInstance, error)

	// DescribeSpotFleetRequestHistory returns history records for a spot fleet.
	DescribeSpotFleetRequestHistory(
		fleetID string,
		startTime time.Time,
	) ([]SpotFleetHistoryRecord, error)

	// ---- reset ----

	// Reset clears all resource state, returning the backend to its initial state.
	Reset()

	// ---- batch1: EBS volume lifecycle ----

	ModifyVolume(volumeID, volumeType string, size, iops int, throughput ...int) (*VolumeModification, error)
	DescribeVolumeStatus(ids []string) []VolumeStatusItem
	DescribeVolumesModifications(ids []string) []*VolumeModification
	CopySnapshot(sourceSnapshotID, description string, encryptOverride bool, kmsKeyID string) (*Snapshot, error)
	CreateSnapshots(
		instanceID string, excludeBootVolume bool, excludeDataVolumeIDs []string, description string,
	) ([]*Snapshot, error)
	// CreateSnapshotsAt is CreateSnapshots plus the Location request field.
	CreateSnapshotsAt(
		instanceID string, excludeBootVolume bool, excludeDataVolumeIDs []string, description, location string,
	) ([]*Snapshot, error)
	// CreateSnapshotAt is CreateSnapshot plus the Location request field.
	CreateSnapshotAt(volumeID, description, location string) (*Snapshot, error)

	// ---- batch1: snapshot block public access ----

	GetSnapshotBlockPublicAccessState() string
	EnableSnapshotBlockPublicAccess(state string) error
	DisableSnapshotBlockPublicAccess()
	DescribeSnapshotTierStatus(ids []string) []SnapshotTierItem
	ModifySnapshotTier(snapshotID, storageTier string) error
	ResetSnapshotAttribute(snapshotID string) error

	// ModifySnapshotCreateVolumePermission applies CreateVolumePermission.Add/Remove account
	// IDs and the "all" (public) group to a snapshot.
	ModifySnapshotCreateVolumePermission(
		snapshotID string, addAccountIDs []string, addPublic bool, removeAccountIDs []string, removePublic bool,
	) error
	// GetSnapshotCreateVolumePermission returns the account IDs a snapshot is shared with and
	// whether it is public.
	GetSnapshotCreateVolumePermission(snapshotID string) (accountIDs []string, public bool)

	// ---- batch1: VPC/Subnet/SG ----

	CreateDefaultVpc() (*VPC, error)
	CreateDefaultSubnet(az string) (*Subnet, error)
	// CreateDefaultSubnetWithOptions adds the Ipv6Native flag.
	CreateDefaultSubnetWithOptions(az string, ipv6Native bool) (*Subnet, error)
	AssociateSubnetCidrBlock(subnetID, ipv6CIDRBlock string) (*SubnetCIDRAssociation, error)
	// SubnetHasIPv6Block reports whether subnetID has an associated IPv6 CIDR block.
	SubnetHasIPv6Block(subnetID string) bool
	DisassociateSubnetCidrBlock(associationID string) (string, error)
	AssociateSecurityGroupVpc(sgID, vpcID string) (*SGVpcAssociationState, error)
	DisassociateSecurityGroupVpc(sgID, vpcID string) error
	DescribeSecurityGroupReferences(sgIDs []string) []SGReference
	DescribeStaleSecurityGroups(vpcID string) []StaleSGItem
	DescribeSecurityGroupVpcAssociations(sgIDs []string) []SGVpcAssocItem
	ModifyVpcTenancy(vpcID, tenancy string) error
	ModifyVpcPeeringConnectionOptions(peeringID string, isAccepter bool, opts PeeringConnectionOptions) error
	GetVpcPeeringConnectionOptions(peeringID string) *PeeringConnectionOptionsBoth

	// ---- batch1: EIP attributes ----

	DescribeAddressesAttribute(allocationIDs []string) []AddressAttribute
	ModifyAddressAttribute(allocationID, domainName string) error
	ResetAddressAttribute(allocationID string) (*Address, error)

	// ---- batch1: instance ----

	GetConsoleOutput(instanceID string) (string, time.Time, error)
	ModifyInstanceMetadataOptions(
		instanceID, httpTokens, httpEndpoint, instanceMetadataTags string,
		hopLimit int,
	) (*IMDSOptions, error)
	ApplyLaunchMetadataOptions(instanceIDs []string, in MetadataOptionsInput) error
	GetInstanceMetadataDefaults() *InstanceMetadataDefaults
	ModifyInstanceMetadataDefaults(
		httpTokens, httpEndpoint, instanceMetadataTags string,
		hopLimit int,
	) error
	DescribeInstanceCreditSpecifications(ids []string) []InstanceCreditSpec
	ModifyInstanceCreditSpecification(specs []InstanceCreditSpec) (successful, unsuccessful []InstanceCreditSpec)
	DescribeInstanceTopology(ids []string) []InstanceTopologyItem
	MonitorInstances(instanceIDs []string) ([]MonitoringState, error)
	UnmonitorInstances(instanceIDs []string) ([]MonitoringState, error)

	// ---- batch1: network interface ----

	DescribeNetworkInterfaceAttribute(niID, attribute string) (*NIAttributeResult, error)
	ResetNetworkInterfaceAttribute(niID string) error
	DescribeNetworkInterfacePermissions(niIDs []string) []*NetworkInterfacePermission
	CreateNetworkInterfacePermission(
		niID, awsAccountID, awsService, permission string,
	) (*NetworkInterfacePermission, error)
	DeleteNetworkInterfacePermission(permissionID string) error
	AssignIpv6Addresses(niID string, count int) ([]string, error)
	UnassignIpv6Addresses(niID string, addresses []string) error

	// ---- batch1: account/misc ----

	DescribeAccountAttributes(names []string) []AccountAttribute
	DescribePrefixLists(ids []string) []PrefixList
	DescribeIDFormat(resources []string) []IDFormatItem
	ModifyIDFormat(resource string, useLongIDs bool) error
	DescribeIdentityIDFormat(_ string, resources []string) []IDFormatItem
	ModifyIdentityIDFormat(_ string, resource string, useLongIDs bool) error
	DescribeAggregateIDFormat() []IDFormatItem
	DescribePrincipalIDFormat(resources []string) []IDFormatItem
	DescribeInstanceEventNotificationAttributes() *InstanceEventNotificationAttributes
	DeregisterInstanceEventNotificationAttributes()

	// ---- batch2 ----

	CreateVpcEndpointConnectionNotification(
		serviceID, endpointID, notifARN string,
		events []string,
	) (*VpcEndpointConnectionNotification, error)
	DescribeVpcEndpointConnectionNotifications(ids []string) []*VpcEndpointConnectionNotification
	DeleteVpcEndpointConnectionNotifications(ids []string) error
	ModifyVpcEndpointConnectionNotification(
		id, notifARN string,
		events []string,
	) (*VpcEndpointConnectionNotification, error)
	DescribeVpcEndpointConnections(serviceIDs []string) []*VpcEndpointConnection
	DescribeVpcEndpointAssociations(endpointIDs []string) []*VpcEndpoint
	ModifyVpcEndpointServicePayerResponsibility(serviceID, payerResponsibility string) error
	DescribeVpcEndpointServicePermissions(serviceID string) []string
	ModifyVpcEndpointServicePermissions(serviceID string, add, remove []string) ([]string, error)
	ModifyVpcEndpoint(endpointID string, addSubnetIDs, removeSubnetIDs []string, opts ModifyVpcEndpointOptions) error

	// ModifyVpcEndpointPayerResponsibility sets who is billed for a VPC
	// endpoint's usage within the given charge scope.
	ModifyVpcEndpointPayerResponsibility(
		endpointID, payerResponsibilityType, scope string,
	) ([]PayerResponsibilityEntry, error)

	EnableEbsEncryptionByDefault()
	DisableEbsEncryptionByDefault()
	GetEbsEncryptionByDefault() bool
	GetEbsDefaultKmsKeyID() string
	ModifyEbsDefaultKmsKeyID(kmsKeyID string) error
	EnableVolumeIO(volumeID string) error
	LockSnapshot(snapshotID, lockMode string, durationDays int) (*SnapshotLock, error)
	UnlockSnapshot(snapshotID string) error
	DescribeLockedSnapshots(ids []string) []*SnapshotLock
	CopyVolumes(sourceVolumeID string, size int, volumeType string, iops, throughput int) (*Volume, error)
	DisassociateVpcCidrBlock(associationID string) (vpcID string, assoc *VpcCidrBlockAssociation, err error)
	DisassociateNatGatewayAddress(natGatewayID string, associationIDs []string) (*NatGateway, error)
	// DisassociateNatGatewayAddressDrain adds MaxDrainDurationSeconds.
	DisassociateNatGatewayAddressDrain(
		natGatewayID string,
		associationIDs []string,
		maxDrainSeconds int,
	) (*NatGateway, error)
	AssociateNatGatewayAddress(natGatewayID string, allocationIDs []string) (*NatGateway, error)
	// AssociateNatGatewayAddressInZone adds the AvailabilityZone regional gateways need.
	AssociateNatGatewayAddressInZone(natGatewayID, azName, azID string, allocationIDs []string) (*NatGateway, error)
	// CreateRegionalNatGateway creates a regional (multi-AZ) public NAT gateway.
	CreateRegionalNatGateway(vpcID string, zones []NatGatewayZoneRequest, tags map[string]string) (*NatGateway, error)
	AssignPrivateNatGatewayAddress(natGatewayID string, count int, ips []string) (*NatGateway, error)
	DisableImage(imageID string) error
	EnableImage(imageID string) error
	EnableImageBlockPublicAccess(state string) error
	DisableImageBlockPublicAccess()
	GetImageBlockPublicAccessState() string
	EnableImageDeprecation(imageID, deprecateAt string) error
	DisableImageDeprecation(imageID string) error
	ImageDeprecation() map[string]string
	EnableImageDeregistrationProtection(imageID string) error
	DisableImageDeregistrationProtection(imageID string) error
	ModifyImageAttribute(imageID, attribute, value string) error
	GetImageAttribute(imageID, attribute string) string

	// ModifyImageLaunchPermission applies LaunchPermission.Add/Remove account IDs and the
	// "all" (public) group to an AMI.
	ModifyImageLaunchPermission(
		imageID string, addAccountIDs []string, addPublic bool, removeAccountIDs []string, removePublic bool,
	) error
	// GetImageLaunchPermission returns the account IDs an AMI is shared with and whether
	// it is public.
	GetImageLaunchPermission(imageID string) (accountIDs []string, public bool)
	ResetImageAttribute(imageID, attribute string) error
	DescribeInstanceImageMetadata(instanceIDs []string) []InstanceImageMetadataItem
	EnableSerialConsoleAccess()
	DisableSerialConsoleAccess()
	GetSerialConsoleAccessStatus() bool
	EnableVgwRoutePropagation(routeTableID, gatewayID string) error
	DisableVgwRoutePropagation(routeTableID, gatewayID string) error
	// GetPropagatingVgws returns the VGW IDs propagating routes into routeTableID.
	GetPropagatingVgws(routeTableID string) []string
	GetDefaultCreditSpecification() string
	ModifyDefaultCreditSpecification(cpuCredits string) error
	CreateReplaceRootVolumeTask(instanceID, snapshotID string) (*ReplaceRootVolumeTask, error)
	DescribeReplaceRootVolumeTasks(ids []string) []*ReplaceRootVolumeTask
	EnableAddressTransfer(allocationID, transferAccountID string) (*AddressTransfer, error)
	DisableAddressTransfer(allocationID string) (*AddressTransfer, error)
	DescribeAddressTransfers(allocationIDs []string) []*AddressTransfer
	CreateSubnetCidrReservation(
		subnetID, cidr, reservationType, description string,
	) (*SubnetCIDRReservation, error)
	DeleteSubnetCidrReservation(reservationID string) (*SubnetCIDRReservation, error)

	// ---- batch3 ----

	CreateCapacityReservation(
		instanceType, availabilityZone, instanceMatchCriteria, tenancy string,
		instanceCount int,
		tags map[string]string,
	) (*CapacityReservation, error)
	CancelCapacityReservation(reservationID string) error
	ModifyCapacityReservation(reservationID string, instanceCount int) error
	GetGroupsForCapacityReservation(reservationID string) ([]string, error)
	CreateInstanceConnectEndpoint(
		subnetID string,
		securityGroupIDs []string,
		preserveClientIP bool,
		ipAddressType ...string,
	) (*InstanceConnectEndpoint, error)
	DeleteInstanceConnectEndpoint(id string) (*InstanceConnectEndpoint, error)
	DescribeInstanceConnectEndpoints(ids []string) []*InstanceConnectEndpoint
	ModifyInstanceConnectEndpoint(
		id string, preserveClientIP bool, extra ...InstanceConnectEndpointModifyOptions,
	) error
	CreateInstanceEventWindow(name, cronExpression string) (*InstanceEventWindow, error)
	DeleteInstanceEventWindow(id string) error
	DescribeInstanceEventWindows(ids []string) []*InstanceEventWindow
	ModifyInstanceEventWindow(id, name, cronExpression string) (*InstanceEventWindow, error)
	CreateSpotDatafeedSubscription(bucket, prefix string) (*SpotDatafeed, error)
	DeleteSpotDatafeedSubscription()
	DescribeSpotDatafeedSubscription() *SpotDatafeed
	RegisterImage(name, description, architecture string) (*AMIStub, error)
	SetImageMetadata(imageID, imdsSupport, virtualizationType string)

	// SetImageRootDeviceName applies RegisterImage's RootDeviceName to an existing image.
	SetImageRootDeviceName(imageID, rootDeviceName string)

	// SetImageBlockDeviceMappings applies RegisterImage's BlockDeviceMapping.N.* entries.
	SetImageBlockDeviceMappings(imageID string, mappings []ImageBlockDeviceMapping)

	// SetImageEnhancedNetworking applies RegisterImage's EnaSupport/SriovNetSupport.
	SetImageEnhancedNetworking(imageID string, enaSupportSet, enaSupport bool, sriovNetSupport string)
	ImportImage(description, architecture, platform string, encrypted bool, kmsKeyID string) (*ImageImportTask, error)
	DescribeImportImageTasks(taskIDs []string) []*ImageImportTask
	ExportImage(imageID, description, diskImageFormat, s3Bucket, s3Prefix, roleName string) (*ExportImageTaskRec, error)
	DescribeExportImageTasks(ids []string) []*ExportImageTaskRec
	ListImagesInRecycleBin(imageIDs []string) []*RecycleBinImage
	RestoreImageFromRecycleBin(imageID string) error
	ListSnapshotsInRecycleBin(snapshotIDs []string) []*Snapshot
	RestoreSnapshotFromRecycleBin(snapshotID string) error
	RestoreSnapshotTier(snapshotID string) error
	ImportSnapshot(description string, encrypted bool, kmsKeyID string) (*SnapshotImportTask, error)
	DescribeImportSnapshotTasks(taskIDs []string) []*SnapshotImportTask
	EnableFastLaunch(imageID string, cfg FastLaunchConfig) error
	DisableFastLaunch(imageID string) (*FastLaunchImageItem, error)
	DescribeFastLaunchImages(imageIDs []string) []FastLaunchImageItem
	EnableFastSnapshotRestores(snapshotIDs, availabilityZones []string) error
	DisableFastSnapshotRestores(snapshotIDs, availabilityZones []string) error
	DescribeFastSnapshotRestores() []FastSnapshotRestoreItem
	GetPasswordData(instanceID string) (string, time.Time, error)
	GetConsoleScreenshot(instanceID string) (string, error)
	GetInstanceTypesFromInstanceRequirements(q *instanceRequirementsQuery) []string
	GetSubnetCidrReservations(subnetID string) ([]*SubnetCIDRReservation, error)
	GetSecurityGroupsForVpc(vpcID string) ([]SecurityGroupForVpcItem, error)
	ReplaceRoute(rtID, destCIDR, gatewayID, natGatewayID string, localTarget ...bool) error
	RegisterInstanceEventNotificationAttributes(includeAllTags bool)
	ResetEbsDefaultKmsKeyID()
	UpdateSecurityGroupRuleDescriptionsIngress(groupID string, rules []SecurityGroupRule) error
	UpdateSecurityGroupRuleDescriptionsEgress(groupID string, rules []SecurityGroupRule) error
	ListVolumesInRecycleBin(volumeIDs []string) []*RecycleBinVolume
	RestoreVolumeFromRecycleBin(volumeID string) error
	RestoreAddressToClassic(publicIP string) error
	ReportInstanceStatus(instanceIDs, reasonCodes []string, status, description string) error
	ModifyVpnConnection(vpnConnectionID, vpnGatewayID string, transitGatewayID ...string) error
	CreateVpnConnectionRoute(vpnConnectionID, destinationCIDR string) (*VpnConnectionRoute, error)
	DeleteVpnConnectionRoute(vpnConnectionID, destinationCIDR string) error
	ModifyTransitGateway(
		tgwID, description, associationDefaultRouteTableID, propagationDefaultRouteTableID string,
	) (*TransitGateway, error)

	// ---- batch4: ManagedPrefixList ----
	CreateManagedPrefixList(
		name, addressFamily string, maxEntries int, entries []PrefixListEntry,
	) (*ManagedPrefixList, error)
	DeleteManagedPrefixList(id string) (*ManagedPrefixList, error)
	DescribeManagedPrefixLists(ids []string) []*ManagedPrefixList
	GetManagedPrefixListEntries(id string) ([]PrefixListEntry, error)
	// GetManagedPrefixListEntriesAt returns a retained version's entries (0 = current).
	GetManagedPrefixListEntriesAt(id string, targetVersion int64) ([]PrefixListEntry, error)
	ModifyManagedPrefixList(id string, addEntries, removeEntries []PrefixListEntry) (*ManagedPrefixList, error)
	RestoreManagedPrefixListVersion(id string, version int64) (*ManagedPrefixList, error)

	// ---- batch4: ClientVpnEndpoint ----
	CreateClientVpnEndpoint(clientCidrBlock, description string, dnsServers []string) (*ClientVpnEndpoint, error)
	CreateClientVpnEndpointWithOptions(
		clientCidrBlock, description string,
		dnsServers []string,
		opts ClientVpnEndpointOptions,
	) (*ClientVpnEndpoint, error)
	DeleteClientVpnEndpoint(id string) error
	DescribeClientVpnEndpoints(ids []string) []*ClientVpnEndpoint
	AssociateClientVpnTargetNetwork(endpointID, subnetID string) (string, error)
	DisassociateClientVpnTargetNetwork(endpointID, assocID string) error
	DescribeClientVpnTargetNetworks(endpointID string) ([]*ClientVpnTargetNetwork, error)
	CreateClientVpnRoute(endpointID, destinationCidr, targetSubnet, description string) error
	DeleteClientVpnRoute(endpointID, destinationCidr, targetSubnet string) error
	DescribeClientVpnRoutes(endpointID string) ([]ClientVpnRoute, error)
	AuthorizeClientVpnIngress(endpointID, cidr, description string) error
	RevokeClientVpnIngress(endpointID, cidr string) error
	GetClientVpnEndpointAuthorizationPolicy(endpointID string) (*ClientVpnAuthPolicy, error)
	ModifyClientVpnEndpointAuthorizationPolicy(
		endpointID string, description, policyDocument, shadowMode *string,
	) (created bool, err error)
	DeleteClientVpnEndpointAuthorizationPolicy(endpointID string) error
	DescribeClientVpnAuthorizationRules(endpointID string) ([]ClientVpnAuthRule, error)
	ModifyClientVpnEndpoint(endpointID, description string, dnsServers []string) error
	ModifyClientVpnEndpointWithOptions(
		endpointID, description string,
		dnsServers []string,
		opts ClientVpnEndpointOptions,
	) error
	ApplySecurityGroupsToClientVpnTargetNetwork(endpointID string, sgIDs []string) error
	DescribeClientVpnConnections(endpointID string) ([]string, error)
	TerminateClientVpnConnections(endpointID string) error
	ExportClientVpnClientConfiguration(endpointID string) (string, error)
	ExportClientVpnClientCertificateRevocationList(endpointID string) (string, error)
	ImportClientVpnClientCertificateRevocationList(endpointID, crl string) error

	// ---- parity-4: Transit Gateway Client VPN Attachments ----

	// AcceptTransitGatewayClientVpnAttachment accepts a pending Transit
	// Gateway Client VPN attachment.
	AcceptTransitGatewayClientVpnAttachment(
		attachmentID string,
	) (*TransitGatewayClientVpnAttachment, error)

	// RejectTransitGatewayClientVpnAttachment rejects a pending Transit
	// Gateway Client VPN attachment.
	RejectTransitGatewayClientVpnAttachment(
		attachmentID string,
	) (*TransitGatewayClientVpnAttachment, error)

	// DeleteTransitGatewayClientVpnAttachment removes a Transit Gateway
	// Client VPN attachment.
	DeleteTransitGatewayClientVpnAttachment(
		attachmentID string,
	) (*TransitGatewayClientVpnAttachment, error)

	// ---- batch4: TGW Peering ----
	CreateTransitGatewayPeeringAttachment(
		transitGatewayID, peerTransitGatewayID, peerAccountID, peerRegion string,
	) (*TransitGatewayPeeringAttachment, error)
	DeleteTransitGatewayPeeringAttachment(id string) (*TransitGatewayPeeringAttachment, error)
	DescribeTransitGatewayPeeringAttachments(ids []string) []*TransitGatewayPeeringAttachment

	// ---- batch4: TGW Connect ----
	CreateTransitGatewayConnect(transportAttachmentID, transitGatewayID string) (*TransitGatewayConnect, error)
	DeleteTransitGatewayConnect(id string) (*TransitGatewayConnect, error)
	DescribeTransitGatewayConnects(ids []string) []*TransitGatewayConnect
	CreateTransitGatewayConnectPeer(
		connectAttachmentID, peerAddress, transitGatewayAddress string,
		insideCidrBlocks []string,
		bgpAsn int64,
	) (*TransitGatewayConnectPeer, error)
	DeleteTransitGatewayConnectPeer(id string) (*TransitGatewayConnectPeer, error)
	DescribeTransitGatewayConnectPeers(ids []string) []*TransitGatewayConnectPeer

	// ---- batch4: TGW PrefixListRef ----
	CreateTransitGatewayPrefixListReference(
		routeTableID, prefixListID, attachmentID string,
		blackhole bool,
	) (*TransitGatewayPrefixListReference, error)
	DeleteTransitGatewayPrefixListReference(
		routeTableID, prefixListID string,
	) (*TransitGatewayPrefixListReference, error)
	GetTransitGatewayPrefixListReferences(routeTableID string) ([]*TransitGatewayPrefixListReference, error)
	ModifyTransitGatewayPrefixListReference(
		routeTableID, prefixListID, attachmentID string,
		blackhole bool,
	) (*TransitGatewayPrefixListReference, error)

	// ---- batch4: VerifiedAccess ----
	CreateVerifiedAccessEndpoint(groupID, endpointType, description string) (*VerifiedAccessEndpoint, error)
	DeleteVerifiedAccessEndpoint(id string) (*VerifiedAccessEndpoint, error)
	DescribeVerifiedAccessEndpoints(ids []string) []*VerifiedAccessEndpoint
	ModifyVerifiedAccessEndpoint(id, description string) (*VerifiedAccessEndpoint, error)
	CreateVerifiedAccessGroup(instanceID, description string) (*VerifiedAccessGroup, error)
	DeleteVerifiedAccessGroup(id string) (*VerifiedAccessGroup, error)
	DescribeVerifiedAccessGroups(ids []string) []*VerifiedAccessGroup
	CreateVerifiedAccessInstance(description string) (*VerifiedAccessInstance, error)
	DeleteVerifiedAccessInstance(id string) (*VerifiedAccessInstance, error)
	DescribeVerifiedAccessInstances(ids []string) []*VerifiedAccessInstance
	CreateVerifiedAccessTrustProvider(
		trustProviderType, description, policyReferenceName string,
	) (*VerifiedAccessTrustProvider, error)
	DeleteVerifiedAccessTrustProvider(id string) (*VerifiedAccessTrustProvider, error)
	DescribeVerifiedAccessTrustProviders(ids []string) []*VerifiedAccessTrustProvider
	AttachVerifiedAccessTrustProvider(instanceID, trustProviderID string) error
	DetachVerifiedAccessTrustProvider(instanceID, trustProviderID string) error
	GetVerifiedAccessEndpointPolicy(id string) (*VerifiedAccessPolicy, error)
	ModifyVerifiedAccessEndpointPolicy(
		id string,
		policyEnabled bool,
		policyDocument string,
	) (*VerifiedAccessPolicy, error)
	GetVerifiedAccessGroupPolicy(id string) (*VerifiedAccessPolicy, error)
	ModifyVerifiedAccessGroupPolicy(id string, policyEnabled bool, policyDocument string) (*VerifiedAccessPolicy, error)
	DescribeVerifiedAccessInstanceLoggingConfigurations(ids []string) []*VerifiedAccessInstanceLoggingConfig
	ModifyVerifiedAccessInstanceLoggingConfiguration(
		instanceID string,
		accessLogs VerifiedAccessLogOptions,
	) (*VerifiedAccessInstanceLoggingConfig, error)
	GetVerifiedAccessEndpointTargets(id string) ([]*VerifiedAccessEndpointTarget, error)
	ExportVerifiedAccessInstanceClientConfiguration(
		instanceID string,
	) (*VerifiedAccessInstanceClientConfiguration, error)

	// ---- FPGA image (AFI) ----
	CreateFpgaImage(name, description string) (*FpgaImage, error)
	CopyFpgaImage(sourceFpgaImageID, sourceRegion, name, description string) (*FpgaImage, error)
	DeleteFpgaImage(id string) error
	DescribeFpgaImages(ids []string) []*FpgaImage
	DescribeFpgaImageAttribute(id, attribute string) (*FpgaImageAttribute, error)
	ModifyFpgaImageAttribute(id string, mod FpgaImageAttributeModification) (*FpgaImage, error)
	ResetFpgaImageAttribute(id, attribute string) error

	// ---- batch5: TrafficMirror ----
	CreateTrafficMirrorFilter(description string, tags map[string]string) (*TrafficMirrorFilter, error)
	DeleteTrafficMirrorFilter(id string) error
	DescribeTrafficMirrorFilters(ids []string) []*TrafficMirrorFilter
	ModifyTrafficMirrorFilterNetworkServices(id string, add, remove []string) (*TrafficMirrorFilter, error)
	CreateTrafficMirrorFilterRule(
		filterID, direction, action, srcCIDR, dstCIDR, description string,
		ruleNumber, protocol int,
		tags map[string]string,
		ports ...TrafficMirrorPortRangePair,
	) (*TrafficMirrorFilterRule, error)
	DeleteTrafficMirrorFilterRule(id string) error
	DescribeTrafficMirrorFilterRules(filterID string) ([]*TrafficMirrorFilterRule, error)
	ModifyTrafficMirrorFilterRule(
		id, action, description string, removeFields ...string,
	) (*TrafficMirrorFilterRule, error)
	CreateTrafficMirrorSession(
		networkInterfaceID, targetID, filterID, description string,
		sessionNumber int,
		tags map[string]string,
		packetLength ...int,
	) (*TrafficMirrorSession, error)
	DeleteTrafficMirrorSession(id string) error
	DescribeTrafficMirrorSessions(ids []string) []*TrafficMirrorSession
	ModifyTrafficMirrorSession(
		id, targetID, filterID, description string, removeFields ...string,
	) (*TrafficMirrorSession, error)
	CreateTrafficMirrorTarget(
		networkInterfaceID, networkLoadBalancerArn, description string,
		tags map[string]string,
		gatewayLoadBalancerEndpointID ...string,
	) (*TrafficMirrorTarget, error)
	DeleteTrafficMirrorTarget(id string) error
	DescribeTrafficMirrorTargets(ids []string) []*TrafficMirrorTarget

	// ---- batch5: EC2 Fleet ----
	CreateFleet(input FleetCreateInput) (*Fleet, []CreateFleetInstanceResult, error)
	DeleteFleets(ids []string, terminateInstances bool) []FleetDeletionResult
	DescribeFleets(ids []string) []*Fleet
	ModifyFleet(id string, totalTargetCapacity int, excessPolicy string) error
	DescribeFleetInstances(fleetID string, filters map[string][]string) ([]ActiveFleetInstance, error)
	DescribeFleetHistory(fleetID string, startTime time.Time, eventType string) ([]FleetHistoryRecord, error)

	// ---- batch5: NetworkInsights ----
	CreateNetworkInsightsPath(
		sourceID, destinationID, protocol string,
		destinationPort int,
	) (*NetworkInsightsPath, error)
	DeleteNetworkInsightsPath(id string) error
	DescribeNetworkInsightsPaths(ids []string) []*NetworkInsightsPath
	StartNetworkInsightsAnalysis(pathID string) (*NetworkInsightsAnalysis, error)
	DeleteNetworkInsightsAnalysis(id string) error
	DescribeNetworkInsightsAnalyses(ids []string, pathID string) []*NetworkInsightsAnalysis
	CreateNetworkInsightsAccessScope() (*NetworkInsightsAccessScope, error)
	DeleteNetworkInsightsAccessScope(id string) error
	DescribeNetworkInsightsAccessScopes(ids []string) []*NetworkInsightsAccessScope
	StartNetworkInsightsAccessScopeAnalysis(scopeID string) (*NetworkInsightsAccessScopeAnalysis, error)
	DeleteNetworkInsightsAccessScopeAnalysis(id string) error
	DescribeNetworkInsightsAccessScopeAnalyses(ids []string, scopeID string) []*NetworkInsightsAccessScopeAnalysis

	// ---- batch5: BYOIP ----
	ProvisionByoipCidr(cidr, description string, publiclyAdvertisable *bool) (*ByoipCidr, error)
	DeprovisionByoipCidr(cidr string) (*ByoipCidr, error)
	WithdrawByoipCidr(cidr string) (*ByoipCidr, error)

	// ---- batch5: CarrierGateway ----
	CreateCarrierGateway(vpcID string) (*CarrierGateway, error)
	DeleteCarrierGateway(id string) (*CarrierGateway, error)
	DescribeCarrierGateways(ids []string) []*CarrierGateway

	// ---- batch5: ReservedInstances ----
	DescribeReservedInstances(ids []string) []*ReservedInstance
	DescribeReservedInstancesOfferings(params DescribeReservedInstancesOfferingsParams) []*ReservedInstancesOffering
	PurchaseReservedInstancesOffering(offeringID string, instanceCount int) (*ReservedInstance, error)
	CreateReservedInstancesListing(
		reservedInstancesID string, instanceCount int, schedules []PriceScheduleEntry,
	) (*ReservedInstancesListing, error)
	CancelReservedInstancesListing(id string) (*ReservedInstancesListing, error)
	DescribeReservedInstancesListings(ids []string) []*ReservedInstancesListing
	DescribeReservedInstancesModifications(ids []string) []*ReservedInstancesModification
	ModifyReservedInstances(
		reservedInstancesIDs []string,
		targets []ReservedInstancesConfigurationTarget,
		clientToken string,
	) (*ReservedInstancesModification, error)
	DeleteQueuedReservedInstances(ids []string) []QueuedPurchaseDeletionResult
	GetReservedInstancesExchangeQuote(
		reservedInstanceIDs []string, targets []TargetConfigurationRequest,
	) (*ReservedInstancesExchangeQuote, error)

	// ---- Route Server ----
	CreateRouteServer(
		amazonSideAsn int64,
		persistRoutesState string,
		persistRoutesDuration int64,
		snsNotificationsEnabled bool,
	) (*RouteServer, error)
	DescribeRouteServers(ids []string) []*RouteServer
	DeleteRouteServer(id string) (*RouteServer, error)
	ModifyRouteServer(
		id string,
		persistRoutesState string,
		persistRoutesDuration int64,
		snsNotificationsEnabled bool,
	) (*RouteServer, error)
	CreateRouteServerEndpoint(routeServerID, subnetID string) (*RouteServerEndpoint, error)
	DescribeRouteServerEndpoints(ids []string) []*RouteServerEndpoint
	DeleteRouteServerEndpoint(id string) (*RouteServerEndpoint, error)
	CreateRouteServerPeer(
		endpointID, peerAddress string,
		bgpPeerAsn int64,
		livenessDetection string,
	) (*RouteServerPeer, error)
	DescribeRouteServerPeers(ids []string) []*RouteServerPeer
	DeleteRouteServerPeer(id string) (*RouteServerPeer, error)
	AssociateRouteServer(routeServerID, vpcID string) (*RouteServerAssociation, error)
	DisassociateRouteServer(routeServerID, vpcID string) (*RouteServerAssociation, error)
	GetRouteServerAssociations(routeServerID string) []*RouteServerAssociation
	EnableRouteServerPropagation(routeServerID, routeTableID string) (*RouteServerPropagation, error)
	DisableRouteServerPropagation(routeServerID, routeTableID string) (*RouteServerPropagation, error)
	GetRouteServerPropagations(routeServerID string) []*RouteServerPropagation
	GetRouteServerRoutingDatabase(routeServerID string) ([]*RouteServerRoute, error)

	// ---- Local Gateways ----
	// Local gateways, virtual interfaces, and virtual interface groups are
	// Outpost-provisioned and have no Create API; the Seed* methods populate
	// them so Describe calls return realistic data.

	SeedLocalGateway(lg LocalGateway) (*LocalGateway, error)
	SeedLocalGatewayVirtualInterface(
		vif LocalGatewayVirtualInterface,
	) (*LocalGatewayVirtualInterface, error)
	SeedLocalGatewayVirtualInterfaceGroup(
		group LocalGatewayVirtualInterfaceGroup,
	) (*LocalGatewayVirtualInterfaceGroup, error)
	DescribeLocalGateways(ids []string) []*LocalGateway
	DescribeLocalGatewayVirtualInterfaces(ids []string) []*LocalGatewayVirtualInterface
	DescribeLocalGatewayVirtualInterfaceGroups(ids []string) []*LocalGatewayVirtualInterfaceGroup

	// ---- Local Gateway Route Tables ----

	CreateLocalGatewayRouteTable(localGatewayID, mode string) (*LocalGatewayRouteTable, error)
	DescribeLocalGatewayRouteTables(ids []string) []*LocalGatewayRouteTable
	DeleteLocalGatewayRouteTable(id string) error

	// ---- Local Gateway Routes ----

	CreateLocalGatewayRoute(
		routeTableID, destinationCIDR, destinationPrefixListID, vifGroupID, eniID string,
	) (*LocalGatewayRoute, error)
	DeleteLocalGatewayRoute(
		routeTableID, destinationCIDR, destinationPrefixListID string,
	) (*LocalGatewayRoute, error)
	ModifyLocalGatewayRoute(
		routeTableID, destinationCIDR, destinationPrefixListID, vifGroupID, eniID string,
	) (*LocalGatewayRoute, error)
	SearchLocalGatewayRoutes(routeTableID string, states []string) ([]*LocalGatewayRoute, error)

	// ---- Local Gateway Route Table VPC Associations ----

	CreateLocalGatewayRouteTableVpcAssociation(
		routeTableID, vpcID string,
	) (*LocalGatewayRouteTableVpcAssociation, error)
	DeleteLocalGatewayRouteTableVpcAssociation(id string) (*LocalGatewayRouteTableVpcAssociation, error)
	DescribeLocalGatewayRouteTableVpcAssociations(ids []string) []*LocalGatewayRouteTableVpcAssociation

	// ---- Local Gateway Route Table Virtual Interface Group Associations ----

	CreateLocalGatewayRouteTableVirtualInterfaceGroupAssociation(
		routeTableID, vifGroupID string,
	) (*LocalGatewayRouteTableVirtualInterfaceGroupAssociation, error)
	DeleteLocalGatewayRouteTableVirtualInterfaceGroupAssociation(
		id string,
	) (*LocalGatewayRouteTableVirtualInterfaceGroupAssociation, error)
	DescribeLocalGatewayRouteTableVirtualInterfaceGroupAssociations(
		ids []string,
	) []*LocalGatewayRouteTableVirtualInterfaceGroupAssociation

	// ---- VPC ClassicLink ----

	AttachClassicLinkVpc(instanceID, vpcID string, groups []string) error
	DetachClassicLinkVpc(instanceID, vpcID string) error
	DescribeClassicLinkInstances(instanceIDs []string) []*ClassicLinkInstance
	EnableVpcClassicLink(vpcID string) error
	DisableVpcClassicLink(vpcID string) error
	DescribeVpcClassicLink(vpcIDs []string) ([]*VPC, error)
	EnableVpcClassicLinkDNSSupport(vpcID string) error
	DisableVpcClassicLinkDNSSupport(vpcID string) error
	DescribeVpcClassicLinkDNSSupport(vpcIDs []string) ([]*VPC, error)

	// ---- VPC Block Public Access ----

	DescribeVpcBlockPublicAccessOptions() *VpcBlockPublicAccessOptions
	ModifyVpcBlockPublicAccessOptions(blockMode string) (*VpcBlockPublicAccessOptions, error)
	CreateVpcBlockPublicAccessExclusion(
		vpcID, subnetID, mode string,
		tags map[string]string,
	) (*VpcBlockPublicAccessExclusion, error)
	ModifyVpcBlockPublicAccessExclusion(exclusionID, mode string) (*VpcBlockPublicAccessExclusion, error)
	DeleteVpcBlockPublicAccessExclusion(exclusionID string) (*VpcBlockPublicAccessExclusion, error)
	DescribeVpcBlockPublicAccessExclusions(ids []string) []*VpcBlockPublicAccessExclusion

	// ---- VPC Endpoint Service Configuration extras ----

	StartVpcEndpointServicePrivateDNSVerification(serviceID string) error

	// ---- Capacity Reservation Fleet / Capacity Block / Capacity Manager ----

	CreateCapacityReservationFleet(
		specs []CapacityReservationFleetInstanceSpec,
		totalTargetCapacity int32,
		allocationStrategy, instanceMatchCriteria, tenancy string,
		endDate *time.Time,
		tags map[string]string,
	) (*CapacityReservationFleet, error)
	DescribeCapacityReservationFleets(ids []string, filters map[string][]string) []*CapacityReservationFleet
	ModifyCapacityReservationFleet(
		fleetID string,
		totalTargetCapacity *int32,
		endDate *time.Time,
		removeEndDate bool,
	) error
	CancelCapacityReservationFleets(
		fleetIDs []string,
	) ([]CapacityReservationFleetCancellation, []FailedCapacityReservationFleetCancellation)

	DescribeCapacityBlockOfferings(
		instanceType string,
		durationHours, instanceCount int32,
	) ([]*CapacityBlockOffering, error)
	PurchaseCapacityBlock(
		offeringID, instancePlatform string,
		tags map[string]string,
	) (*CapacityBlock, *CapacityReservation, error)
	DescribeCapacityBlockExtensionOfferings(
		reservationID string,
		durationHours int32,
	) ([]*CapacityBlockExtensionOffering, error)
	PurchaseCapacityBlockExtension(extensionOfferingID, reservationID string) (*CapacityBlockExtension, error)
	DescribeCapacityBlocks(ids []string, filters map[string][]string) []*CapacityBlock
	DescribeCapacityBlockStatus(ids []string, filters map[string][]string) []*CapacityBlockStatus
	DescribeCapacityBlockExtensionHistory(
		reservationIDs []string,
		filters map[string][]string,
	) []*CapacityBlockExtension

	CreateCapacityReservationBySplitting(
		sourceID string,
		instanceCount int,
		tags map[string]string,
	) (*CapacityReservation, *CapacityReservation, error)
	MoveCapacityReservationInstances(
		sourceID, destinationID string,
		instanceCount int,
	) (*CapacityReservation, *CapacityReservation, error)

	AssociateCapacityReservationBillingOwner(reservationID, billingOwnerID string) error
	DisassociateCapacityReservationBillingOwner(reservationID, billingOwnerID string) error
	RejectCapacityReservationBillingOwnership(reservationID string) error
	DescribeCapacityReservationBillingRequests(
		ids []string,
		filters map[string][]string,
	) []*CapacityReservationBillingRequest

	// CreateCapacityReservationCancellationQuote generates a cancellation
	// quote for the given Capacity Reservation.
	CreateCapacityReservationCancellationQuote(
		capacityReservationID string,
		tags map[string]string,
	) (*CapacityReservationCancellationQuote, error)

	// DescribeCapacityReservationCancellationQuotes returns cancellation
	// quotes, optionally filtered by ID.
	DescribeCapacityReservationCancellationQuotes(ids []string) []*CapacityReservationCancellationQuote

	CreateFutureDatedCapacityReservation(
		spec *FutureDatedCapacityReservationSpec,
		tags map[string]string,
	) (*CapacityReservation, error)
	CancelCapacityReservationWithQuote(reservationID, quoteID, applyCharges string) error
	ApplyCapacityReservationModification(
		reservationID string,
		params *ModifyCapacityReservationParams,
	) (*CapacityReservationAdjustment, error)
	CreateCapacityReservationDateChangeQuote(
		reservationID string,
		newStartDate time.Time,
		tags map[string]string,
	) (*CapacityReservationModificationQuote, error)
	DescribeCapacityReservationDateChangeQuotes(ids []string) []*CapacityReservationModificationQuote

	EnableCapacityManager(organizationsAccess bool) (string, bool)
	DisableCapacityManager() (string, bool)
	UpdateCapacityManagerOrganizationsAccess(organizationsAccess bool) (string, bool)
	GetCapacityManagerAttributes() *CapacityManagerAttributes
	GetCapacityManagerMetricData() []MetricDataResult
	GetCapacityManagerMetricDimensions() []CapacityManagerDimension
	CreateCapacityManagerDataExport(
		outputFormat, s3BucketName, s3BucketPrefix, schedule string,
		tags map[string]string,
	) (*CapacityManagerDataExport, error)
	DescribeCapacityManagerDataExports(ids []string) []*CapacityManagerDataExport
	DeleteCapacityManagerDataExport(id string) (string, error)

	// GetCapacityManagerMonitoredTagKeys returns the tag keys currently
	// monitored by Capacity Manager.
	GetCapacityManagerMonitoredTagKeys() []*CapacityManagerMonitoredTagKey

	// UpdateCapacityManagerMonitoredTagKeys activates and/or deactivates tag
	// keys monitored by Capacity Manager, returning every tag key touched by
	// the request.
	UpdateCapacityManagerMonitoredTagKeys(
		activateTagKeys, deactivateTagKeys []string,
	) ([]*CapacityManagerMonitoredTagKey, error)

	// ---- Scheduled Instances ----

	DescribeScheduledInstanceAvailability(
		filters map[string][]string,
		minSlotDurationHours, maxSlotDurationHours int32,
		earliestTime, latestTime time.Time,
	) ([]ScheduledInstanceAvailability, error)
	PurchaseScheduledInstances(requests []ScheduledInstancePurchaseRequest) ([]*ScheduledInstance, error)
	DescribeScheduledInstances(ids []string) []*ScheduledInstance
	RunScheduledInstances(scheduledInstanceID, imageID, keyName string, instanceCount int32) ([]string, error)

	// ---- COIP pools ----

	CreateCoipPool(localGatewayRouteTableID string, tags map[string]string) (*CoipPool, error)
	DeleteCoipPool(poolID string) (*CoipPool, error)
	DescribeCoipPools(ids []string) []*CoipPool
	CreateCoipCidr(poolID, cidr string) (*CoipCidr, error)
	DeleteCoipCidr(poolID, cidr string) (*CoipCidr, error)
	GetCoipPoolUsage(poolID string) (*CoipPool, error)

	// ---- Public IPv4 / IPv6 pools ----

	CreatePublicIpv4Pool(networkBorderGroup string, tags map[string]string) *Ipv4Pool
	DeletePublicIpv4Pool(poolID string) error
	DescribePublicIpv4Pools(ids []string) []*Ipv4Pool
	ProvisionPublicIpv4PoolCidr(poolID string, netmaskLength int32) (*Ipv4PoolRange, error)
	DeprovisionPublicIpv4PoolCidr(poolID, cidr string) error
	DescribeIpv6Pools(ids []string) []*Ipv6Pool
	GetAssociatedIpv6PoolCidrs(poolID string) ([]Ipv6CidrAssociation, error)

	// ---- Allowed Images Settings ----

	EnableAllowedImagesSettings(state string) (string, error)
	DisableAllowedImagesSettings() string
	GetAllowedImagesSettings() *AllowedImagesSettings
	ReplaceImageCriteriaInAllowedImagesSettings(criteria []ImageCriterion) error
	// EvaluateAllowedImages returns the Allowed AMIs state and per-image verdicts.
	EvaluateAllowedImages(imageIDs []string) (string, map[string]bool)
	// ImageWatermarksFor returns the watermarks attached to an AMI.
	ImageWatermarksFor(imageID string) []ImageWatermarkRecord

	// ---- Store / Restore Image Tasks ----

	CreateStoreImageTask(imageID, bucket string) (*StoreImageTask, error)
	DescribeStoreImageTasks(imageIDs []string) []*StoreImageTask
	CreateRestoreImageTask(bucket, objectKey, name string) (*AMIStub, error)

	// ---- Image Usage Reports ----

	CreateImageUsageReport(imageID string, resourceTypes, accountIDs []string) (*UsageReport, error)
	DeleteImageUsageReport(reportID string) error
	DescribeImageUsageReportEntries(reportIDs, imageIDs []string) []*UsageReportEntry

	// ---- Product codes ----

	ConfirmProductInstance(instanceID, productCode string) (bool, error)

	// ---- Image Watermarks ----

	// AttachImageWatermark attaches a named watermark to an AMI, returning the
	// generated accountId:watermarkName WatermarkKey.
	AttachImageWatermark(imageID, watermarkName string) (string, error)

	// DetachImageWatermark removes a previously attached watermark from an
	// AMI by its accountId:watermarkName WatermarkKey.
	DetachImageWatermark(imageID, watermarkKey string) error

	// ---- Bundle tasks ----

	BundleInstance(instanceID, s3Bucket, s3Prefix string) (*BundleTask, error)
	CancelBundleTask(bundleID string) (*BundleTask, error)
	DescribeBundleTasks(ids []string) []*BundleTask

	// ---- Conversion tasks (ImportInstance / ImportVolume) ----

	ImportInstance(
		description, platform, availabilityZone, diskFormat string, diskBytes, volumeSize int64,
	) (*ConversionTask, error)
	ImportVolume(description, availabilityZone, diskFormat string, diskBytes, volumeSize int64) (*ConversionTask, error)
	DescribeConversionTasks(ids []string) []*ConversionTask
	CancelConversionTask(conversionTaskID string) (*ConversionTask, error)

	// ---- Instance export tasks ----

	CreateInstanceExportTask(
		instanceID, description, targetEnvironment, diskImageFormat, containerFormat, s3Bucket, s3Prefix string,
	) (*ExportTask, error)
	CancelExportTask(exportTaskID string) error
	DescribeExportTasks(ids []string) []*ExportTask

	// ---- CancelImportTask (ImportImage / ImportSnapshot) ----

	CancelImportTask(importTaskID string) (previousState, newState string, err error)

	// ---- Trunk Interface associations ----

	AssociateTrunkInterface(
		branchInterfaceID, trunkInterfaceID string, vlanID, greKey int32, tags map[string]string,
	) (*TrunkInterfaceAssociation, error)
	DisassociateTrunkInterface(associationID string) error
	DescribeTrunkInterfaceAssociations(ids []string) []*TrunkInterfaceAssociation

	// ---- Enclave Certificate IAM Role associations ----

	AssociateEnclaveCertificateIamRole(certificateArn, roleArn string) (*EnclaveCertIamRoleAssociation, error)
	DisassociateEnclaveCertificateIamRole(certificateArn, roleArn string) error
	GetAssociatedEnclaveCertificateIamRoles(certificateArn string) ([]*EnclaveCertIamRoleAssociation, error)

	// ---- Mac Hosts / Mac modification tasks ----

	DescribeMacHosts(ids []string) []*MacHost
	CreateMacSystemIntegrityProtectionModificationTask(
		instanceID, status string, config *MacSIPConfig, tags map[string]string,
	) (*MacModificationTask, error)
	// CreateMacSIPModificationTaskWithCredentials adds the validated MacCredentials.
	CreateMacSIPModificationTaskWithCredentials(
		instanceID, status, macCredentials string, config *MacSIPConfig, tags map[string]string,
	) (*MacModificationTask, error)
	CreateDelegateMacVolumeOwnershipTask(
		instanceID, macCredentials string, tags map[string]string,
	) (*MacModificationTask, error)
	DescribeMacModificationTasks(ids []string) []*MacModificationTask

	// ---- Secondary Networks / Secondary Subnets / Secondary Interfaces ----

	// New SDK ops (secondary ACLs, virtual edge, flex cost allocation, metric categories, organizations, TGW, KMS).
	CreateSecondaryNetworkACL(
		networkID, addressType, clientToken string, tags map[string]string,
	) (*SecondaryNetworkACL, error)
	DeleteSecondaryNetworkACL(id string) (*SecondaryNetworkACL, error)
	DescribeSecondaryNetworkACLs(ids []string) ([]SecondaryNetworkACL, error)
	CreateSecondaryNetworkACLAssociation(
		aclID, subnetID, clientToken string, tags map[string]string,
	) (*SecondaryNetworkACLAssociation, error)
	DeleteSecondaryNetworkACLAssociation(id string) (*SecondaryNetworkACLAssociation, error)
	DescribeSecondaryNetworkACLAssociations(
		ids []string,
	) ([]SecondaryNetworkACLAssociation, error)
	CreateSecondaryNetworkACLEntries(
		aclID string, specs []SecondaryNetworkACLEntrySpec,
	) ([]SecondaryNetworkACLEntry, error)
	DeleteSecondaryNetworkACLEntries(
		aclID string, keys []SecondaryNetworkACLEntryKey,
	) ([]SecondaryNetworkACLEntry, error)
	DescribeSecondaryNetworkACLEntries() []SecondaryNetworkACLEntry
	CreateVirtualEdgeNetworkGateway(
		networkID, clientToken string, tags map[string]string,
	) (*VirtualEdgeNetworkGateway, error)
	DeleteVirtualEdgeNetworkGateway(id string) (*VirtualEdgeNetworkGateway, error)
	DescribeVirtualEdgeNetworkGateways(ids []string) ([]VirtualEdgeNetworkGateway, error)
	CreateVirtualEdgeNetworkGatewayAllowedAdvertisement(
		spec VirtualEdgeAllowedAdvertisementSpec,
	) (*VirtualEdgeAllowedAdvertisement, error)
	DeleteVirtualEdgeNetworkGatewayAllowedAdvertisement(
		gatewayID, ipv4, ipv6 string,
	) (*VirtualEdgeAllowedAdvertisement, error)
	DescribeVirtualEdgeNetworkGatewayAllowedAdvertisements() []VirtualEdgeAllowedAdvertisement
	CreateVirtualEdgeNetworkGatewayRouteTable(
		gatewayID, addressType, clientToken string, tags map[string]string,
	) (*VirtualEdgeRouteTable, error)
	DeleteVirtualEdgeNetworkGatewayRouteTable(id string) (*VirtualEdgeRouteTable, error)
	DescribeVirtualEdgeNetworkGatewayRouteTables(ids []string) ([]VirtualEdgeRouteTable, error)
	CreateVirtualEdgeNetworkGatewayRouteTableAssociation(
		spec VirtualEdgeAssociationSpec,
	) (*VirtualEdgeRouteTableAssociation, error)
	DeleteVirtualEdgeNetworkGatewayRouteTableAssociation(
		id string,
	) (*VirtualEdgeRouteTableAssociation, error)
	DescribeVirtualEdgeNetworkGatewayRouteTableAssociations(
		ids []string,
	) ([]VirtualEdgeRouteTableAssociation, error)
	CreateVirtualEdgeNetworkGatewayRoutes(
		tableID string, specs []VirtualEdgeRouteSpec,
	) ([]VirtualEdgeRoute, error)
	DeleteVirtualEdgeNetworkGatewayRoutes(
		tableID string, ipv4, ipv6 []string,
	) ([]VirtualEdgeRoute, error)
	DescribeVirtualEdgeNetworkGatewayRoutes() []VirtualEdgeRoute
	DescribeVirtualEdgeNetworkGatewayRouteTableRib(
		tableID string,
	) ([]VirtualEdgeRouteEntry, error)
	DescribeVirtualEdgeNetworkGatewayRouteTableFib(
		tableID string,
	) ([]VirtualEdgeRoute, error)
	CreateVirtualEdgeNetworkRouteServerPeer(
		spec VirtualEdgeRouteServerPeerSpec,
	) (*VirtualEdgeRouteServerPeer, error)
	DeleteVirtualEdgeNetworkRouteServerPeer(id string) (*VirtualEdgeRouteServerPeer, error)
	DescribeVirtualEdgeNetworkRouteServerPeers(
		ids []string,
	) ([]VirtualEdgeRouteServerPeer, error)
	CreateNetworkingFlexCostAllocationPolicy(spec FcaPolicySpec) (*FcaPolicy, error)
	ModifyNetworkingFlexCostAllocationPolicy(id string, spec FcaPolicySpec) (*FcaPolicy, error)
	DescribeNetworkingFlexCostAllocationPolicies(ids []string) ([]FcaPolicy, error)
	GetNetworkingFlexCostAllocationPolicyVersions(
		id string, include []int32,
	) ([]FcaPolicyVersion, error)
	DeleteNetworkingFlexCostAllocationPolicies(
		ids []string,
	) (FcaBatchResult, error)
	AssociateNetworkingFlexCostAllocationPolicy(
		spec FcaAssociateSpec,
	) (FcaBatchResult, error)
	DisassociateNetworkingFlexCostAllocationPolicy(
		ids []string,
	) (FcaBatchResult, error)
	DescribeNetworkingFlexCostAllocationPolicyAssociations(
		ids []string,
	) ([]FcaAssociation, error)
	CreateMetricCategory(
		metrics []string, clientToken string, tags map[string]string,
	) (*MetricCategory, error)
	ModifyMetricCategory(id string, metrics []string) (*MetricCategory, error)
	DeleteMetricCategory(id string) error
	DescribeMetricCategories(ids []string) ([]MetricCategory, error)
	EnableAwsOrganizationsManagement(features []string) error
	DisableAwsOrganizationsManagement() error
	EnableAwsOrganizationsFeature(feature string) error
	DisableAwsOrganizationsFeature(feature string) error
	GetAwsOrganizationsFeatureState(feature string) (string, error)
	GetTransitGatewayAttachmentNatConfiguration(
		attachmentID string,
	) (*TransitGatewayNatConfiguration, error)
	ModifyTransitGatewayAttachmentNatConfiguration(
		attachmentID string, u TransitGatewayNatConfigurationUpdate,
	) (*TransitGatewayNatConfiguration, error)
	ModifyTransitGatewayPeeringAttachment(
		id string, u TransitGatewayPeeringMultipathUpdate,
	) (*TransitGatewayPeeringAttachment, error)
	AssociateKmsKeyID(snapshotID, kmsKeyID string) error
	DisassociateKmsKeyID(snapshotID, kmsKeyID string) error
	CreateTransitGatewayNetworkFunctionAttachment(
		serviceName, transitGatewayID string, zoneNames, zoneIDs []string, tags map[string]string,
	) (*TransitGatewayNetworkFunctionAttachment, error)
	ModifyTransitGatewayNetworkFunctionAttachment(
		id string, addNames, addIDs, removeNames, removeIDs []string,
	) (*TransitGatewayNetworkFunctionAttachment, error)
	DeleteTransitGatewayNetworkFunctionAttachment(
		id string,
	) (*TransitGatewayNetworkFunctionAttachment, error)
	DescribeTransitGatewayNetworkFunctionAttachments(
		ids []string,
	) ([]TransitGatewayNetworkFunctionAttachment, error)
	CreateSecondaryNetworkFromSpec(spec SecondaryNetworkSpec) (*SecondaryNetwork, error)
	CreateSecondarySubnetFromSpec(spec SecondarySubnetSpec) (*SecondarySubnet, error)
	CreateSecondaryNetwork(ipv4CidrBlock, networkType string, tags map[string]string) (*SecondaryNetwork, error)
	DeleteSecondaryNetwork(id string) (*SecondaryNetwork, error)
	DescribeSecondaryNetworks(ids []string) []*SecondaryNetwork
	CreateSecondarySubnet(
		ipv4CidrBlock, secondaryNetworkID, availabilityZone, availabilityZoneID string, tags map[string]string,
	) (*SecondarySubnet, error)
	DeleteSecondarySubnet(id string) (*SecondarySubnet, error)
	DescribeSecondarySubnets(ids []string) []*SecondarySubnet
	SeedSecondaryInterface(si SecondaryInterface) (*SecondaryInterface, error)
	DescribeSecondaryInterfaces(ids []string) []*SecondaryInterface
	SeedServiceLinkVirtualInterface(vif ServiceLinkVirtualInterface) (*ServiceLinkVirtualInterface, error)
	DescribeServiceLinkVirtualInterfaces(ids []string) []*ServiceLinkVirtualInterface
	SeedOutpostLag(lag OutpostLag) (*OutpostLag, error)
	DescribeOutpostLags(ids []string) []*OutpostLag

	// ---- Instance-attribute misc cluster ----

	// SetCapacityReservationInstancePlatform applies CreateCapacityReservation's InstancePlatform.
	SetCapacityReservationInstancePlatform(reservationID, platform string)
	// SetFlowLogDeliverLogsPermissionArn applies CreateFlowLogs' DeliverLogsPermissionArn.
	SetFlowLogDeliverLogsPermissionArn(flowLogID, arn string)
	// SetTransitGatewayVpcAttachmentOptions applies explicit Options overrides on top of
	// CreateTransitGatewayVpcAttachment's defaults.
	SetTransitGatewayVpcAttachmentOptions(
		attachmentID, applianceModeSupport, dnsSupport, ipv6Support, sgReferencingSupport string,
	)
	ModifyAvailabilityZoneGroup(groupName, optInStatus string) (bool, error)
	// GetAvailabilityZoneGroups returns every zone group modified so far, keyed by name,
	// with its current opt-in status.
	GetAvailabilityZoneGroups() map[string]string
	ModifyHosts(
		hostIDs []string, autoPlacement, hostMaintenance, hostRecovery, instanceFamily, instanceType string,
	) ([]string, []HostModifyFailure, error)
	ModifyInstanceCapacityReservationAttributes(
		instanceID, preference, targetID, targetArn string,
	) (*Instance, error)
	ModifyInstanceCPUOptions(
		instanceID string, coreCount, threadsPerCore *int32, nestedVirtualization string,
	) (*Instance, error)
	ModifyInstanceEventStartTime(
		instanceID, instanceEventID string, notBefore time.Time,
	) (*InstanceStatusEventRec, error)
	ModifyInstanceMaintenanceOptions(instanceID, autoRecovery, rebootMigration string) (*Instance, error)
	ModifyInstanceNetworkPerformanceOptions(instanceID, bandwidthWeighting string) (*Instance, error)
	ModifyInstancePlacement(in ModifyInstancePlacementInput) (bool, error)
	ModifyPrivateDNSNameOptions(
		instanceID, hostnameType string, enableARecord, enableAAAARecord *bool,
	) (bool, error)
	ModifyPublicIPDNSNameOptions(networkInterfaceID, hostnameType string) (bool, error)
	AssociateInstanceEventWindow(windowID string, instanceIDs, dedicatedHostIDs []string) (*InstanceEventWindow, error)
	DisassociateInstanceEventWindow(
		windowID string, instanceIDs, dedicatedHostIDs []string,
	) (*InstanceEventWindow, error)
	GetInstanceTpmEkPub(instanceID, keyFormat, keyType string) (string, error)
	GetInstanceUefiData(instanceID string) (string, error)

	// ---- SQL Server High Availability standby detection ----

	EnableInstanceSQLHaStandbyDetections(
		instanceIDs []string, sqlServerCredentials string,
	) ([]*RegisteredSQLHaInstance, error)
	DisableInstanceSQLHaStandbyDetections(instanceIDs []string) ([]*RegisteredSQLHaInstance, error)
	DescribeInstanceSQLHaStates(ids []string) []*RegisteredSQLHaInstance
	DescribeInstanceSQLHaHistoryStates(ids []string, startTime, endTime time.Time) []*RegisteredSQLHaInstance

	// ---- VPC Encryption Control ----

	CreateVpcEncryptionControl(vpcID string, tags map[string]string) (*VpcEncryptionControl, error)
	DeleteVpcEncryptionControl(id string) (*VpcEncryptionControl, error)
	DescribeVpcEncryptionControls(ids, vpcIDs []string) []*VpcEncryptionControl
	ModifyVpcEncryptionControl(
		id, mode string, exclusions VpcEncryptionControlExclusionModify,
	) (*VpcEncryptionControl, error)
	GetVpcResourcesBlockingEncryptionEnforcement(vpcID string) ([]*VpcEncryptionNonCompliantResource, error)

	// DescribeAccountVpcEncryptionControl returns the account-level VPC
	// Encryption Control configuration singleton.
	DescribeAccountVpcEncryptionControl() *AccountVpcEncryptionControl

	// ModifyAccountVpcEncryptionControl updates the account-level VPC
	// Encryption Control mode and/or per-traffic-type exclusions.
	ModifyAccountVpcEncryptionControl(
		mode string, exclusions VpcEncryptionControlExclusionModify,
	) (*AccountVpcEncryptionControl, error)

	// ---- VPN Concentrator + tunnel extras ----

	CreateVpnConcentrator(vpnType, transitGatewayID string, tags map[string]string) (*VpnConcentrator, error)
	DeleteVpnConcentrator(id string) (*VpnConcentrator, error)
	DescribeVpnConcentrators(ids []string) []*VpnConcentrator
	GetActiveVpnTunnelStatus(vpnConnectionID, outsideIPAddress string) (*ActiveVpnTunnelStatus, error)
	ReplaceVpnTunnel(vpnConnectionID, outsideIPAddress string) (bool, error)

	// ---- Host Reservations ----

	DescribeHostReservationOfferings(offeringID string, minDuration, maxDuration int32) []HostOffering
	GetHostReservationPurchasePreview(
		hostIDs []string, offeringID string,
	) (*HostReservationPurchasePreview, error)
	PurchaseHostReservation(
		hostIDs []string, offeringID string, tags map[string]string,
	) (*HostReservationPurchasePreview, error)
	DescribeHostReservations(ids []string) []*HostReservation
	ReleaseHosts(hostIDs []string) (successful []string, unsuccessful []HostReleaseResult)

	// ---- Declarative Policies ----

	StartDeclarativePoliciesReport(
		s3Bucket, targetID, s3Prefix string, tags map[string]string,
	) (*DeclarativePoliciesReport, error)
	CancelDeclarativePoliciesReport(reportID string) (bool, error)
	DescribeDeclarativePoliciesReports(ids []string) []*DeclarativePoliciesReport
	GetDeclarativePoliciesReportSummary(reportID string) (*DeclarativePoliciesReportSummary, error)

	// ---- AWS Network Performance ----

	EnableAwsNetworkPerformanceMetricSubscription(source, destination, metric, statistic string) (bool, error)
	DisableAwsNetworkPerformanceMetricSubscription(source, destination, metric, statistic string) (bool, error)
	DescribeAwsNetworkPerformanceMetricSubscriptions() []*NetworkPerformanceSubscription
	GetAwsNetworkPerformanceData(
		queries []NetworkPerformanceDataQuery, startTime, endTime time.Time,
	) ([]*NetworkPerformanceDataResponse, error)

	// ---- Local Gateway Virtual Interfaces / Virtual Interface Groups (Create/Delete API) ----

	CreateLocalGatewayVirtualInterface(
		p LocalGatewayVirtualInterfaceParams,
	) (*LocalGatewayVirtualInterface, error)
	DeleteLocalGatewayVirtualInterface(id string) (*LocalGatewayVirtualInterface, error)
	CreateLocalGatewayVirtualInterfaceGroup(
		localGatewayID string, localBgpAsn int32, localBgpAsnExtended int64, tags map[string]string,
	) (*LocalGatewayVirtualInterfaceGroup, error)
	DeleteLocalGatewayVirtualInterfaceGroup(id string) (*LocalGatewayVirtualInterfaceGroup, error)

	// ---- Final EC2 parity sweep (gopherstack-5o9) ----

	ModifyVerifiedAccessGroup(id, instanceID, description string) (*VerifiedAccessGroup, error)
	ModifyVerifiedAccessInstance(id, description string) (*VerifiedAccessInstance, error)
	ModifyVerifiedAccessTrustProvider(id, description string) (*VerifiedAccessTrustProvider, error)

	EnableTransitGatewayRouteTablePropagation(
		routeTableID, attachmentID string,
	) (*TransitGatewayRouteTablePropagation, error)
	DisableTransitGatewayRouteTablePropagation(
		routeTableID, attachmentID string,
	) (*TransitGatewayRouteTablePropagation, error)
	DescribeTransitGatewayAttachments(ids []string) []*TransitGatewayAttachmentSummary

	CreateInterruptibleCapacityReservationAllocation(
		sourceCapacityReservationID, zeroSizePreference string, instanceCount int32, tags map[string]string,
	) (*InterruptibleCapacityReservationAllocation, error)
	UpdateInterruptibleCapacityReservationAllocation(
		sourceCapacityReservationID, zeroSizePreference string, targetInstanceCount int32,
	) (*InterruptibleCapacityReservationAllocation, error)
	GetCapacityReservationUsage(id string) (*CapacityReservationUsage, error)
	DescribeCapacityReservationTopology(ids []string) []*CapacityReservationTopologyEntry

	DescribeMovingAddresses(publicIPs []string) []*MovingAddressStatus
	MoveAddressToVpc(publicIP string) (*Address, error)
	RejectVpcEndpointConnections(serviceID string, vpcEndpointIDs []string) ([]string, error)
	UnassignPrivateNatGatewayAddress(natGatewayID string, privateIPs []string) (*NatGateway, error)
	// UnassignPrivateNatGatewayAddressDrain adds MaxDrainDurationSeconds.
	UnassignPrivateNatGatewayAddressDrain(
		natGatewayID string,
		privateIPs []string,
		maxDrainSeconds int,
	) (*NatGateway, error)

	CancelImageLaunchPermission(imageID string) error
	DescribeImageReferences(imageIDs []string) []*ImageReferenceEntry
	GetImageAncestry(imageID string) ([]*ImageAncestryEntry, error)
	ReplaceImageInstanceTypeSpecification(imageID string, supported, unsupported []string) error
	GetImageInstanceTypeSpecification(imageID string) *InstanceTypeSpecification
	GetFlowLogsIntegrationTemplate(
		flowLogID, s3DestinationArn, athenaResultS3DestinationArn, partitionLoadFrequency string,
	) (string, error)

	GetSpotPlacementScores(
		instanceTypes, regionNames []string, singleAZ bool,
	) ([]*SpotPlacementScoreEntry, error)
	SendDiagnosticInterrupt(instanceID string) error
	EnableReachabilityAnalyzerOrganizationSharing() bool
	DescribeElasticGpus(ids []string) []*ElasticGpuStub

	// ---- parity-4: Managed Resource Visibility ----

	// GetManagedResourceVisibility returns the account's current default
	// visibility setting for AWS-managed resources.
	GetManagedResourceVisibility() string

	// ModifyManagedResourceVisibility updates the account's default
	// visibility setting for AWS-managed resources.
	ModifyManagedResourceVisibility(defaultVisibility string) (string, error)

	// CreateApplicationStatusCheck creates a new application status check.
	CreateApplicationStatusCheck(p ApplicationStatusCheckParams) (*ApplicationStatusCheck, error)

	// ModifyApplicationStatusCheck updates an existing application status check.
	ModifyApplicationStatusCheck(id string, p ApplicationStatusCheckParams) (*ApplicationStatusCheck, error)

	// DescribeApplicationStatusChecks returns application status checks.
	DescribeApplicationStatusChecks(
		ids []string,
		filters map[string][]string,
		includeAll bool,
	) []*ApplicationStatusCheck

	// DeleteApplicationStatusCheck marks a check deleted and cascades to its associations.
	DeleteApplicationStatusCheck(id string) (*ApplicationStatusCheck, error)

	// AssociateApplicationStatusCheck associates a check with instances or tags.
	AssociateApplicationStatusCheck(
		checkID string,
		instanceIDs []string,
		tagAssociations []CustomTagKeyValue,
	) (successful, unsuccessful []ApplicationStatusAssociationResult, err error)

	// DisassociateApplicationStatusCheck removes an association.
	DisassociateApplicationStatusCheck(
		checkID string,
		instanceIDs []string,
		tagAssociations []CustomTagKeyValue,
	) (successful, unsuccessful []ApplicationStatusAssociationResult, err error)

	// DescribeApplicationStatusCheckAssociations returns associations for the given checks.
	DescribeApplicationStatusCheckAssociations(
		checkIDs []string,
		filters map[string][]string,
	) []*ApplicationStatusCheckAssociation

	// EnableApplicationStatusCheckSuppression suppresses status checks for instances.
	EnableApplicationStatusCheckSuppression(
		instanceIDs []string,
		durationSeconds int,
	) (successful []*ApplicationStatusSuppression, unsuccessful []ApplicationStatusSuppressionFailure)

	// DisableApplicationStatusCheckSuppression resumes status checks for instances.
	DisableApplicationStatusCheckSuppression(
		instanceIDs []string,
	) (successful []*ApplicationStatusSuppression, unsuccessful []ApplicationStatusSuppressionFailure)

	// DescribeApplicationStatus returns the aggregated, instance-level
	// application status for the given (or all) instances.
	DescribeApplicationStatus(
		instanceIDs []string,
		filters map[string][]string,
	) []*InstanceApplicationStatus
}
