---
service: networkfirewall
sdk_module: aws-sdk-go-v2/service/networkfirewall@v1.83.0
last_audit_commit: 8e8351102
last_audit_date: 2026-10-17
overall: B            # B: 65 of 72 SDK ops implemented and verified through the real client; no packets flow, so flow/analysis results are empty, and transit gateway lookups and prefix-list CIDR counts go through EC2 when wired.
ops:
  CreateFirewall: {wire: ok, errors: ok, state: ok, persist: ok, note: "VPC and transit gateway firewalls; PROVISIONING for the transition window then READY/IN_SYNC; one subnet per zone; subnets, VPC and transit gateway checked against EC2 when wired. VpcEndpoint and NatGatewayCreateMappings (proxy mode) are rejected with InvalidRequestException, see items_still_open"}
  DescribeFirewall: {wire: ok, errors: ok, state: ok, persist: ok, note: "returns Firewall, FirewallStatus (SyncStates keyed by zone, Config keyed by policy and rule group ARNs; CapacityUsageSummary.CIDRs counts the entries of the managed prefix lists referenced by the policy's stateful rule groups, UtilizedCIDRCount summed over distinct ReferenceArn keys, AvailableCIDRCount = 1,000,000 minus that, the per-firewall limit of rule-groups-ip-set-references; the IPSetReferences key being the reference ARN is unverified) and UpdateToken"}
  DescribeFirewallMetadata: {wire: ok, errors: ok, state: ok, persist: ok, note: "SupportedAvailabilityZones and TransitGatewayAttachmentId are transit-gateway-only; see items_still_open"}
  ListContextStores: {wire: ok, errors: ok, state: ok, persist: ok, note: "reads Network Manager in-process: the context stores associated with the transit gateway of every firewall whose attachment is READY (ContextStoreResolver, wired in internal/app/subnet_wiring.go); empty when no resolver is wired"}
  ListResourcesInContextStore: {wire: ok, errors: ok, state: ok, persist: ok, note: "the store entries (VPC ResourceId, Subnet with AvailabilityZone, SecurityGroup SegmentId, TGW attachment Attachment) filtered by Region and ResourceType; a store not reachable through an attached firewall is ResourceNotFoundException"}
  ListFirewalls: {wire: ok, errors: ok, state: ok, persist: ok, note: "VpcIds filter; opaque NextToken via pkgs/page"}
  DeleteFirewall: {wire: ok, errors: ok, state: ok, persist: ok, note: "DeleteProtection returns InvalidOperationException; otherwise DELETING until the window passes, then removed"}
  UpdateFirewallDescription: {wire: ok, errors: ok, state: ok, persist: ok, note: "UpdateToken optional; stale token is InvalidTokenException; token rotates on every change"}
  UpdateFirewallDeleteProtection: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateSubnetChangeProtection: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateFirewallPolicyChangeProtection: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateFirewallEncryptionConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "KMS key is not validated against the kms service"}
  AssociateFirewallPolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "blocked by FirewallPolicyChangeProtection; policy must exist; sync goes PENDING then IN_SYNC"}
  AssociateSubnets: {wire: ok, errors: ok, state: ok, persist: ok, note: "blocked by SubnetChangeProtection; duplicate subnet or zone is InvalidRequestException; firewall returns to PROVISIONING"}
  DisassociateSubnets: {wire: ok, errors: ok, state: ok, persist: ok, note: "blocked by SubnetChangeProtection; last subnet cannot be removed"}
  CreateFirewallPolicyV2: {wire: ok, errors: ok, state: ok, persist: ok, note: "Next Generation policy; see the FirewallPolicyV2 section."}
  DescribeFirewallPolicyV2: {wire: ok, errors: ok, state: ok, persist: ok, note: "Next Generation policy; see the FirewallPolicyV2 section."}
  ListFirewallPoliciesV2: {wire: ok, errors: ok, state: ok, persist: ok, note: "Next Generation policy; see the FirewallPolicyV2 section."}
  UpdateFirewallPolicyV2: {wire: ok, errors: ok, state: ok, persist: ok, note: "Next Generation policy; see the FirewallPolicyV2 section."}
  DeleteFirewallPolicyV2: {wire: ok, errors: ok, state: ok, persist: ok, note: "Next Generation policy; see the FirewallPolicyV2 section."}
  CreateFirewallPolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "stateless/stateful references must exist and match type; DryRun validates only; consumed capacity sums referenced group capacities"}
  DescribeFirewallPolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  ListFirewallPolicies: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateFirewallPolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "UpdateToken required; DryRun supported"}
  DeleteFirewallPolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "InvalidOperationException while any firewall uses it; also drops its resource policy"}
  CreateRuleGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "STATELESS/STATEFUL; Rules string or RuleGroup; capacity 1-30000; consumed capacity counts rules, domain targets and stateless rules (1 each)"}
  DescribeRuleGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "ARN, or Name+Type; AnalyzeRuleGroup accepted, no AnalysisResults produced"}
  DescribeRuleGroupMetadata: {wire: ok, errors: ok, state: ok, persist: ok, note: "ListingName, ProductId and VendorName are managed-group fields and never set"}
  ListRuleGroups: {wire: ok, errors: ok, state: ok, persist: ok, note: "Type filter; Scope MANAGED and ManagedType return nothing because no managed groups exist"}
  UpdateRuleGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "UpdateToken required; capacity fixed at creation; DryRun supported"}
  DeleteRuleGroup: {wire: ok, errors: ok, state: ok, persist: ok, note: "InvalidOperationException while any policy references it"}
  CreateTLSInspectionConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "certificates are echoed from the request, not validated against ACM"}
  DescribeTLSInspectionConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTLSInspectionConfigurations: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateTLSInspectionConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "UpdateToken required"}
  DeleteTLSInspectionConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "InvalidOperationException while a policy references it"}
  DescribeLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateLoggingConfiguration: {wire: ok, errors: ok, state: ok, persist: ok, note: "destination keys validated per type; more than one destination change per call is InvalidRequestException"}
  PutResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok, note: "policy and rule group ARNs only; document must be JSON with a Statement"}
  DescribeResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteResourcePolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok, note: "firewalls, policies, rule groups and TLS configurations; 50-tag limit"}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: ok}
  ListProxies: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateProxySettings: {wire: ok, errors: ok, state: ok, persist: ok, note: "stored on the firewall; CreateFirewall accepts ProxySettings"}
  CreateVpcEndpointAssociation: {wire: ok, errors: ok, state: ok, persist: ok, note: "zone and VPC checked against EC2 when wired; no EC2 endpoint is created"}
  DescribeVpcEndpointAssociation: {wire: ok, errors: ok, state: ok, persist: ok}
  ListVpcEndpointAssociations: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteVpcEndpointAssociation: {wire: ok, errors: ok, state: ok, persist: ok, note: "associations are dropped with their firewall"}
  AssociateAvailabilityZones: {wire: ok, errors: ok, state: ok, persist: ok, note: "transit gateway firewalls only"}
  DisassociateAvailabilityZones: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateAvailabilityZoneChangeProtection: {wire: ok, errors: ok, state: ok, persist: ok}
  AcceptNetworkFirewallTransitGatewayAttachment: {wire: ok, errors: ok, state: ok, persist: ok, note: "only PENDING_ACCEPTANCE; see items_still_open for when that arises"}
  RejectNetworkFirewallTransitGatewayAttachment: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteNetworkFirewallTransitGatewayAttachment: {wire: ok, errors: ok, state: ok, persist: ok}
  StartFlowCapture: {wire: ok, errors: ok, state: ok, persist: ok, note: "target must be a firewall zone, endpoint or association"}
  StartFlowFlush: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeFlowOperation: {wire: ok, errors: ok, state: ok, persist: ok}
  ListFlowOperations: {wire: ok, errors: ok, state: ok, persist: ok}
  ListFlowOperationResults: {wire: ok, errors: ok, state: ok, persist: ok, note: "always zero flows: no traffic crosses the emulator"}
  StartAnalysisReport: {wire: ok, errors: ok, state: ok, persist: ok, note: "analysis type must be enabled on the firewall"}
  ListAnalysisReports: {wire: ok, errors: ok, state: ok, persist: ok}
  GetAnalysisReportResults: {wire: ok, errors: ok, state: ok, persist: ok, note: "always zero rows: no traffic"}
  UpdateFirewallAnalysisSettings: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeRuleGroupSummary: {wire: ok, errors: ok, state: ok, persist: ok, note: "STATEFUL only; Suricata options parsed from RulesString and StatefulRules; no SummaryConfiguration selects no fields"}
  CreateContainerAssociation: {wire: ok, errors: ok, state: ok, persist: ok}
  DescribeContainerAssociation: {wire: ok, errors: ok, state: ok, persist: ok, note: "ResolvedCidrCount counts RUNNING ECS task addresses; EKS pods are not emulated"}
  UpdateContainerAssociation: {wire: ok, errors: ok, state: ok, persist: ok}
  DeleteContainerAssociation: {wire: ok, errors: ok, state: ok, persist: ok}
  ListContainerAssociations: {wire: ok, errors: ok, state: ok, persist: ok}
families:
  Firewall: {status: ok, note: "Create/Describe/List/Delete plus every update op verified through the real aws-sdk-go-v2 client (awsjson1.0, NetworkFirewall_20201112 target). Lifecycle is lazy deadlines evaluated on read (PROVISIONING to READY, DELETING to gone); the window is 500ms by default, set with --lifecycle-networkfirewall (NETWORKFIREWALL_LIFECYCLE_DELAY) or --lifecycle-delay; it also times proxies, VPC endpoint associations, flow operations, analysis reports, container associations and transit gateway attachments."}
  FirewallPolicy: {status: ok, note: "Capacity and association counts are computed from live rule group and firewall state."}
  RuleGroup: {status: ok, note: "Suricata rule text is not parsed; capacity is the line count."}
  TLSInspectionConfiguration: {status: ok, note: "Stored and referenced by policies; no certificate handling."}
  Logging: {status: ok, note: "One destination change per call, as AWS enforces; no delivery to S3/CloudWatch/Firehose."}
  ResourcePolicy: {status: ok, note: "Stored per policy or rule group ARN; not evaluated for cross-account sharing."}
  Tags: {status: ok, note: "Shared by all four taggable resource kinds."}
gaps: []
items_still_open:
  - "service/networkfirewall@v1.83.0 removed the Egress Proxy API (CreateProxy, UpdateProxy, DeleteProxy configuration/rule-group/rule operations), NoSourcePreservation and NatGatewayMappings; all are removed from the emulator and snapshots holding that state still load. DescribeProxy and DeleteProxy remain in the SDK but no SDK operation creates a proxy resource (CreateProxy and every proxy configuration or rule operation are gone from v1.83.0), so there is no resource to describe, detach or delete and any response would be fabricated."
  - "Proxy mode firewalls (CreateFirewall VpcEndpoint with NatGatewayCreateMappings, TransparentFilteringNatScope, Firewall.NatGatewayCreateMappings, SyncState.NatGatewayAttachments) need Network Firewall to create NAT gateways in EC2 with several Elastic IPs and private addresses, which the EC2 backend does not model; CreateFirewall rejects them."
  - "CreateFirewall IgwFirewallConfiguration is not modelled."
structural_gaps:
  - "Transit gateways shared from another account cannot exist: EC2 is single-account, so PENDING_ACCEPTANCE is reachable only when a TransitGatewayResolver reports a foreign owner (unit-tested with a fake resolver)."
  - "Rule evaluation: no packets flow, so stateless/stateful rules, TLS inspection and logging never act on traffic."
  - "AnalysisResults on DescribeRuleGroup need a rule-analysis engine; none exists."
  - "Managed rule groups (AWS_MANAGED_*, partner) have no catalog to list."
deferred: []
leaks: {status: clean, note: "leak_main_test.go runs goleak; transitions are lazy deadlines evaluated on read, no goroutines or timers."}
---

## Notes

Protocol is awsjson1.0 (X-Amz-Target) and Smithy RPCv2 CBOR (the default of networkfirewall@v1.83.0, served through the shared bridge, `rpcv2cbor_schemas.go`) with PascalCase members and epoch-seconds timestamps; error bodies carry both `message` and `Message`. Firewalls are regional; other regions are served by lazily built sibling backends (pkgs/regionpeers) and ride in the snapshot's `regions` key. Rule groups are unique per (type, name): a STATEFUL and a STATELESS group may share a name. Update tokens rotate on every change; firewall updates treat an omitted token as unconditional, policy, rule group and TLS updates require it.

## Emulator choices where the vendor is silent

- Firewall, VPC endpoint association and proxy endpoint IDs are generated; the Network Firewall developer guide (firewall-high-level-steps) does not say these endpoints are customer-visible EC2 VPC endpoints, so none is created in EC2 (bd: gopherstack-cefu7.79)
- CapacityUsageSummary and ResolvedCidrCount: prefix lists count their entries, resource groups the distinct private and public addresses of their EC2 instances and network interfaces, ECS container associations the RUNNING awsvpc task addresses of each monitored cluster (attribute filters match container instance attributes). EKS container associations count 0: the EKS emulator has no pods. Address lists have no operation in the pinned SDK, so no reference can resolve to one (rule-groups-ip-set-references, container-associations).

## Next Generation policies (FirewallPolicyV2)

CreateFirewallPolicyV2, DescribeFirewallPolicyV2, ListFirewallPoliciesV2, UpdateFirewallPolicyV2 and DeleteFirewallPolicyV2 share the firewall-policy ARN namespace with V1 policies (the SDK documents no separate ARN kind), so a name is unique across both generations and CreateFirewall/AssociateFirewallPolicy accept either; V1 describe/list/update/delete do not see V2 policies. Validated: enum members (FirewallDefaultAction, PolicyMode, StreamExceptionPolicy, resolved-IP action and expiry policy), exactly one of ResourceArn/InlineRuleGroup per entry, unique firewall-section priorities, referenced rule groups and TLS inspection configuration exist. Capacity is the sum of referenced rule-group capacity per section. `Errors` reports ROUTE53_RESOLVED_IP_VALIDATION_MISSING when a referenced or inline rule group uses `aws_route_53_resolved_domain` and the policy has no Route53ResolvedIPValidation; DNS_FIREWALL_RULE_GROUP_UNAVAILABLE is never reported because the Route 53 Resolver DNS Firewall group ID is not resolved. Inline rule groups are stored and echoed verbatim. ConsumedIpsDomainCapacity is not reported. DescribeFirewallPolicyV2 returns the stored body for either RuleOutputFormat.
