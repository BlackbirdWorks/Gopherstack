package ec2_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type opStep struct {
	params  map[string]string
	capture map[string]string
	action  string
	want    []string
	notWant []string
	wantErr bool
}

func runOpSteps(t *testing.T, steps []opStep) {
	t.Helper()

	h := newTestHandler()
	vars := map[string]string{}

	for i, st := range steps {
		vals := url.Values{"Action": {st.action}}

		for k, v := range st.params {
			for name, val := range vars {
				v = strings.ReplaceAll(v, "{"+name+"}", val)
			}

			vals.Set(k, v)
		}

		out, err := dispatchHandler(h, vals)
		if st.wantErr {
			require.Error(t, err, "step %d %s", i, st.action)

			continue
		}

		require.NoError(t, err, "step %d %s", i, st.action)

		for _, w := range st.want {
			for name, val := range vars {
				w = strings.ReplaceAll(w, "{"+name+"}", val)
			}

			assert.Contains(t, out, w, "step %d %s", i, st.action)
		}

		for _, w := range st.notWant {
			assert.NotContains(t, out, w, "step %d %s", i, st.action)
		}

		for name, tag := range st.capture {
			vars[name] = accuracyExtractXMLValue(out, tag)
			require.NotEmpty(t, vars[name], "step %d %s capture %s", i, st.action, tag)
		}
	}
}

func TestMetricCategoryAndOrganizations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		steps []opStep
	}{
		{"metric lifecycle", []opStep{
			{action: "CreateMetricCategory", params: map[string]string{
				"Metric.1": "CPUUtilization", "Metric.2": "NetworkIn",
				"TagSpecification.1.ResourceType": "metric-category", "TagSpecification.1.Tag.1.Key": "k",
				"TagSpecification.1.Tag.1.Value": "v",
			}, capture: map[string]string{"id": "metricCategoryId"},
				want: []string{"<metricSet><item>CPUUtilization</item>", "<key>k</key>"}},
			{
				action: "DescribeMetricCategories",
				params: map[string]string{"MetricCategoryId.1": "{id}"},
				want:   []string{"{id}", "NetworkIn"},
			},
			{action: "DescribeMetricCategories", params: map[string]string{
				"Filter.1.Name": "metric-name", "Filter.1.Value.1": "NetworkIn",
			}, want: []string{"{id}"}},
			{action: "DescribeMetricCategories", params: map[string]string{
				"Filter.1.Name": "metric-name", "Filter.1.Value.1": "Nope",
			}, notWant: []string{"{id}"}},
			{
				action: "ModifyMetricCategory",
				params: map[string]string{
					"MetricCategoryId": "{id}",
					"Metric.1":         "CPUUtilization",
					"Metric.2":         "NetworkIn",
				},
				wantErr: true,
			},
			{
				action:  "ModifyMetricCategory",
				params:  map[string]string{"MetricCategoryId": "{id}", "Metric.1": "DiskReadOps"},
				want:    []string{"DiskReadOps"},
				notWant: []string{"NetworkIn"},
			},
			{
				action: "DeleteMetricCategory",
				params: map[string]string{"MetricCategoryId": "{id}"},
				want:   []string{"{id}"},
			},
			{action: "DeleteMetricCategory", params: map[string]string{"MetricCategoryId": "{id}"}, wantErr: true},
			{action: "CreateMetricCategory", wantErr: true},
		}},
		{"organizations", []opStep{
			{
				action: "GetAwsOrganizationsFeatureState",
				params: map[string]string{"Feature": "image-organization-path-stamping"},
				want:   []string{"<state>disabled</state>"},
			},
			{
				action:  "EnableAwsOrganizationsFeature",
				params:  map[string]string{"Feature": "image-organization-path-stamping"},
				wantErr: true,
			},
			{
				action: "EnableAwsOrganizationsManagement",
				params: map[string]string{"Feature.1": "image-organization-path-stamping"},
				want:   []string{"<return>true</return>"},
			},
			{
				action: "GetAwsOrganizationsFeatureState",
				params: map[string]string{"Feature": "image-organization-path-stamping"},
				want:   []string{"<state>enabled</state>"},
			},
			{action: "DisableAwsOrganizationsManagement", wantErr: true},
			{
				action: "DisableAwsOrganizationsFeature",
				params: map[string]string{"Feature": "image-organization-path-stamping"},
				want:   []string{"<return>true</return>"},
			},
			{action: "DisableAwsOrganizationsManagement", want: []string{"<return>true</return>"}},
			{action: "GetAwsOrganizationsFeatureState", params: map[string]string{"Feature": "bogus"}, wantErr: true},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runOpSteps(t, tt.steps)
		})
	}
}

func TestFlexCostAllocationPolicies(t *testing.T) {
	t.Parallel()

	doc := map[string]string{
		"NetworkResourceType":                         "natgw",
		"NatFcaPolicyDocument.Dimensions.1":           "data-transfer",
		"NatFcaPolicyDocument.ReportingGranularity.1": "vpc",
	}

	tests := []struct {
		name  string
		steps []opStep
	}{
		{"lifecycle", []opStep{
			{
				action:  "CreateNetworkingFlexCostAllocationPolicy",
				params:  doc,
				capture: map[string]string{"id": "fcaPolicyId"},
				want:    []string{"fcaPolicyArn"},
			},
			{
				action: "DescribeNetworkingFlexCostAllocationPolicies",
				params: map[string]string{"FcaPolicyIds.1": "{id}"},
				want:   []string{"{id}", "natFcaPolicyDocument", "<showBackEnabled>true</showBackEnabled>"},
			},
			{
				action: "ModifyNetworkingFlexCostAllocationPolicy",
				params: map[string]string{"FcaPolicyId": "{id}", "ShowBackEnabled": "false"},
				want:   []string{"<version>2</version>"},
			},
			{
				action: "ModifyNetworkingFlexCostAllocationPolicy",
				params: map[string]string{"FcaPolicyId": "{id}", "Description": "d"},
				want:   []string{"<version>2</version>"},
			},
			{
				action: "GetNetworkingFlexCostAllocationPolicyVersions",
				params: map[string]string{"FcaPolicyId": "{id}"},
				want:   []string{"<version>1</version>", "<version>2</version>"},
			},
			{
				action: "DeleteNetworkingFlexCostAllocationPolicies",
				params: map[string]string{"FcaPolicyIds.1": "{id}"},
				want:   []string{"<item>{id}</item>"},
			},
			{
				action: "DeleteNetworkingFlexCostAllocationPolicies",
				params: map[string]string{"FcaPolicyIds.1": "{id}"},
				want:   []string{"ResourceNotFound"},
			},
		}},
		{"invalid documents", []opStep{
			{action: "CreateNetworkingFlexCostAllocationPolicy", params: map[string]string{
				"NetworkResourceType": "natgw", "NatFcaPolicyDocument.Dimensions.1": "data-transfer",
				"NatFcaPolicyDocument.ReportingGranularity.1": "cidr",
			}, wantErr: true},
			{action: "CreateNetworkingFlexCostAllocationPolicy", params: map[string]string{
				"NetworkResourceType": "ec2", "InstanceFcaPolicyDocument.Dimensions.1": "data-processing",
				"InstanceFcaPolicyDocument.ReportingGranularity.1": "vpc",
			}, wantErr: true},
			{
				action:  "CreateNetworkingFlexCostAllocationPolicy",
				params:  map[string]string{"NetworkResourceType": "natgw"},
				wantErr: true,
			},
		}},
		{"associations", []opStep{
			{
				action:  "CreateNetworkingFlexCostAllocationPolicy",
				params:  doc,
				capture: map[string]string{"id": "fcaPolicyId"},
			},
			{
				action:  "CreateVpc",
				params:  map[string]string{"CidrBlock": "10.0.0.0/16"},
				capture: map[string]string{"vpc": "vpcId"},
			},
			{action: "AssociateNetworkingFlexCostAllocationPolicy", params: map[string]string{
				"FcaPolicyId":                        "{id}",
				"NetworkResourceScope.ResourceType":  "vpc",
				"NetworkResourceScope.ResourceIds.1": "{vpc}",
			}, capture: map[string]string{"assoc": "fcaPolicyAssociationId"}},
			{action: "AssociateNetworkingFlexCostAllocationPolicy", params: map[string]string{
				"FcaPolicyId":                        "{id}",
				"NetworkResourceScope.ResourceType":  "vpc",
				"NetworkResourceScope.ResourceIds.1": "{vpc}",
			}, want: []string{"ResourceAlreadyAssociated"}},
			{
				action: "DescribeNetworkingFlexCostAllocationPolicyAssociations",
				params: map[string]string{"FcaPolicyAssociationIds.1": "{assoc}"},
				want:   []string{"{vpc}"},
			},
			{action: "DescribeNetworkingFlexCostAllocationPolicyAssociations", params: map[string]string{
				"Filters.1.Name": "resource-id", "Filters.1.Values.1": "vpc-none",
			}, notWant: []string{"{assoc}"}},
			{
				action: "DeleteNetworkingFlexCostAllocationPolicies",
				params: map[string]string{"FcaPolicyIds.1": "{id}"},
				want:   []string{"InvalidResourceState"},
			},
			{
				action: "DisassociateNetworkingFlexCostAllocationPolicy",
				params: map[string]string{"FcaPolicyAssociationIds.1": "{assoc}"},
				want:   []string{"{assoc}"},
			},
			{
				action: "DeleteNetworkingFlexCostAllocationPolicies",
				params: map[string]string{"FcaPolicyIds.1": "{id}"},
				want:   []string{"<successful><item>{id}</item>"},
			},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runOpSteps(t, tt.steps)
		})
	}
}

func TestSecondaryACLAndVirtualEdge(t *testing.T) {
	t.Parallel()

	net := opStep{action: "CreateSecondaryNetwork", params: map[string]string{
		"NetworkType": "virtual-edge", "VlanMode": "access", "AvailabilityZone": "us-east-1a",
	}, capture: map[string]string{"net": "secondaryNetworkId"}}

	tests := []struct {
		name  string
		steps []opStep
	}{
		{"acl lifecycle", []opStep{
			net,
			{
				action: "CreateSecondarySubnet",
				params: map[string]string{
					"SecondaryNetworkId": "{net}",
					"Ipv6CidrBlock":      "2001:db8::/64",
					"AvailabilityZone":   "us-east-1a",
				},
				capture: map[string]string{"sub": "secondarySubnetId"},
			},
			{
				action:  "CreateSecondaryNetworkAcl",
				params:  map[string]string{"SecondaryNetworkId": "{net}", "AddressType": "ipv6"},
				capture: map[string]string{"acl": "secondaryNetworkAclId"},
			},
			{action: "CreateSecondaryNetworkAclEntries", params: map[string]string{
				"SecondaryNetworkAclId": "{acl}", "Entry.1.Action": "allow", "Entry.1.Direction": "ingress",
				"Entry.1.Ipv6CidrBlock": "2001:db8::/32", "Entry.1.Protocol": "-1", "Entry.1.RuleNumber": "100",
			}},
			{action: "CreateSecondaryNetworkAclEntries", params: map[string]string{
				"SecondaryNetworkAclId": "{acl}", "Entry.1.Action": "allow", "Entry.1.Direction": "ingress",
				"Entry.1.Ipv6CidrBlock": "2001:db8::/32", "Entry.1.Protocol": "-1", "Entry.1.RuleNumber": "100",
			}, wantErr: true},
			{
				action: "DescribeSecondaryNetworkAclEntries",
				params: map[string]string{"SecondaryNetworkAclId.1": "{acl}"},
				want:   []string{"2001:db8::/32"},
			},
			{
				action:  "CreateSecondaryNetworkAclAssociation",
				params:  map[string]string{"SecondaryNetworkAclId": "{acl}", "SecondarySubnetId": "{sub}"},
				capture: map[string]string{"assoc": "secondaryNetworkAclAssociationId"},
			},
			{
				action:  "DeleteSecondaryNetworkAcl",
				params:  map[string]string{"SecondaryNetworkAclId": "{acl}"},
				wantErr: true,
			},
			{action: "DeleteSecondarySubnet", params: map[string]string{"SecondarySubnetId": "{sub}"}, wantErr: true},
			{
				action: "DescribeSecondaryNetworkAclAssociations",
				params: map[string]string{"SecondaryNetworkAclAssociationId.1": "{assoc}"},
				want:   []string{"{sub}"},
			},
			{
				action: "DeleteSecondaryNetworkAclAssociation",
				params: map[string]string{"SecondaryNetworkAclAssociationId": "{assoc}"},
			},
			{action: "DeleteSecondaryNetworkAclEntries", params: map[string]string{
				"SecondaryNetworkAclId": "{acl}", "Entry.1.Direction": "ingress", "Entry.1.RuleNumber": "100",
			}},
			{action: "DeleteSecondaryNetworkAcl", params: map[string]string{"SecondaryNetworkAclId": "{acl}"}},
			{
				action:  "DescribeSecondaryNetworkAcls",
				params:  map[string]string{"SecondaryNetworkAclId.1": "{acl}"},
				wantErr: true,
			},
		}},
		{"routes associations and peers", []opStep{
			net,
			{
				action: "CreateSecondarySubnet",
				params: map[string]string{
					"SecondaryNetworkId": "{net}",
					"Ipv6CidrBlock":      "2001:db8::/64",
					"AvailabilityZone":   "us-east-1a",
				},
				capture: map[string]string{"sub": "secondarySubnetId"},
			},
			{
				action:  "CreateVirtualEdgeNetworkGateway",
				params:  map[string]string{"SecondaryNetworkId": "{net}"},
				capture: map[string]string{"gw": "virtualEdgeNetworkGatewayId"},
			},
			{
				action:  "CreateVirtualEdgeNetworkGatewayRouteTable",
				params:  map[string]string{"VirtualEdgeNetworkGatewayId": "{gw}", "AddressType": "ipv6"},
				capture: map[string]string{"rt": "virtualEdgeNetworkGatewayRouteTableId"},
			},
			{action: "CreateVirtualEdgeNetworkGatewayRoutes", params: map[string]string{
				"VirtualEdgeNetworkGatewayRouteTableId": "{rt}",
				"Route.1.Ipv6DestinationCidrBlock":      "2001:db8:1::/48",
				"Route.1.TargetType":                    "blackhole",
			}, want: []string{"2001:db8:1::/48"}},
			{action: "CreateVirtualEdgeNetworkGatewayRoutes", params: map[string]string{
				"VirtualEdgeNetworkGatewayRouteTableId": "{rt}",
				"Route.1.Ipv6DestinationCidrBlock":      "2001:db8:1::/48",
				"Route.1.TargetType":                    "blackhole",
			}, wantErr: true},
			{
				action: "DescribeVirtualEdgeNetworkGatewayRoutes",
				params: map[string]string{"VirtualEdgeNetworkGatewayRouteTableId": "{rt}"},
				want:   []string{"2001:db8:1::/48"},
			},
			{action: "CreateVirtualEdgeNetworkGatewayRouteTableAssociation", params: map[string]string{
				"VirtualEdgeNetworkGatewayRouteTableId": "{rt}", "SecondarySubnetId": "{sub}",
			}, capture: map[string]string{"assoc": "virtualEdgeNetworkGatewayRouteTableAssociationId"}},
			{
				action:  "DeleteVirtualEdgeNetworkGatewayRouteTable",
				params:  map[string]string{"VirtualEdgeNetworkGatewayRouteTableId": "{rt}"},
				wantErr: true,
			},
			{action: "DescribeVirtualEdgeNetworkGatewayRouteTableAssociations", params: map[string]string{
				"VirtualEdgeNetworkGatewayRouteTableAssociationId.1": "{assoc}",
			}, want: []string{"{assoc}"}},
			{
				action: "DescribeVirtualEdgeNetworkGatewayRouteTableRib",
				params: map[string]string{"VirtualEdgeNetworkGatewayRouteTableId": "{rt}"},
			},
			{
				action: "DescribeVirtualEdgeNetworkGatewayRouteTableFib",
				params: map[string]string{"VirtualEdgeNetworkGatewayRouteTableId": "{rt}"},
			},
			{action: "DeleteVirtualEdgeNetworkGatewayRoutes", params: map[string]string{
				"VirtualEdgeNetworkGatewayRouteTableId": "{rt}", "Ipv6DestinationCidrBlock.1": "2001:db8:1::/48",
			}},
			{
				action: "DeleteVirtualEdgeNetworkGatewayRouteTableAssociation",
				params: map[string]string{"VirtualEdgeNetworkGatewayRouteTableAssociationId": "{assoc}"},
			},
			{
				action: "DeleteVirtualEdgeNetworkGatewayRouteTable",
				params: map[string]string{"VirtualEdgeNetworkGatewayRouteTableId": "{rt}"},
			},
		}},
		{"gateway and route tables", []opStep{
			net,
			{
				action:  "CreateVirtualEdgeNetworkGateway",
				params:  map[string]string{"SecondaryNetworkId": "{net}"},
				capture: map[string]string{"gw": "virtualEdgeNetworkGatewayId"},
			},
			{action: "DeleteSecondaryNetwork", params: map[string]string{"SecondaryNetworkId": "{net}"}, wantErr: true},
			{
				action: "DescribeVirtualEdgeNetworkGateways",
				params: map[string]string{"VirtualEdgeNetworkGatewayId.1": "{gw}"},
				want:   []string{"{gw}"},
			},
			{
				action:  "CreateVirtualEdgeNetworkGatewayRouteTable",
				params:  map[string]string{"VirtualEdgeNetworkGatewayId": "{gw}"},
				capture: map[string]string{"rt": "virtualEdgeNetworkGatewayRouteTableId"},
			},
			{
				action: "DescribeVirtualEdgeNetworkGatewayRouteTables",
				params: map[string]string{"VirtualEdgeNetworkGatewayRouteTableId.1": "{rt}"},
				want:   []string{"{rt}"},
			},
			{
				action: "DeleteVirtualEdgeNetworkGatewayRouteTable",
				params: map[string]string{"VirtualEdgeNetworkGatewayRouteTableId": "{rt}"},
			},
			{
				action: "DeleteVirtualEdgeNetworkGateway",
				params: map[string]string{"VirtualEdgeNetworkGatewayId": "{gw}"},
			},
			{
				action:  "DescribeVirtualEdgeNetworkGateways",
				params:  map[string]string{"VirtualEdgeNetworkGatewayId.1": "{gw}"},
				wantErr: true,
			},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runOpSteps(t, tt.steps)
		})
	}
}

func TestTransitGatewayExtrasAndKms(t *testing.T) {
	t.Parallel()

	tgw := opStep{action: "CreateTransitGateway", capture: map[string]string{"tgw": "transitGatewayId"}}

	tests := []struct {
		name  string
		steps []opStep
	}{
		{"nat configuration", []opStep{
			tgw,
			{
				action:  "CreateVpc",
				params:  map[string]string{"CidrBlock": "10.0.0.0/16"},
				capture: map[string]string{"vpc": "vpcId"},
			},
			{
				action:  "CreateSubnet",
				params:  map[string]string{"VpcId": "{vpc}", "CidrBlock": "10.0.1.0/24"},
				capture: map[string]string{"sub": "subnetId"},
			},
			{
				action:  "CreateTransitGatewayVpcAttachment",
				params:  map[string]string{"TransitGatewayId": "{tgw}", "VpcId": "{vpc}", "SubnetIds.1": "{sub}"},
				capture: map[string]string{"att": "transitGatewayAttachmentId"},
			},
			{
				action: "GetTransitGatewayAttachmentNatConfiguration",
				params: map[string]string{"TransitGatewayAttachmentId": "{att}"},
				want:   []string{"<natGatewaySupport>disabled</natGatewaySupport>"},
			},
			{
				action:  "ModifyTransitGatewayAttachmentNatConfiguration",
				params:  map[string]string{"TransitGatewayAttachmentId": "{att}", "NatGatewaySupport": "enable"},
				wantErr: true,
			},
			{action: "ModifyTransitGatewayAttachmentNatConfiguration", params: map[string]string{
				"TransitGatewayAttachmentId": "{att}", "NatGatewaySupport": "enable",
				"NatGatewayRule.1.MatchSourceCidr": "192.0.2.0/24",
				"NatGatewayRule.1.NatCidr":         "10.9.0.0/24",
				"NatGatewayRule.1.RuleNumber":      "1",
			}, want: []string{"<natGatewaySupport>enabled</natGatewaySupport>", "<state>activated</state>", "10.9.0.0/24"}},
			{action: "ModifyTransitGatewayAttachmentNatConfiguration", params: map[string]string{
				"TransitGatewayAttachmentId": "{att}", "ResetNatGatewayRules": "true",
				"NatGatewayRule.1.MatchSourceCidr": "192.0.2.0/24",
				"NatGatewayRule.1.NatCidr":         "10.9.0.0/24",
				"NatGatewayRule.1.RuleNumber":      "1",
			}, wantErr: true},
			{
				action:  "GetTransitGatewayAttachmentNatConfiguration",
				params:  map[string]string{"TransitGatewayAttachmentId": "tgw-attach-nope"},
				wantErr: true,
			},
		}},
		{"kms", []opStep{
			{
				action:  "CreateVolume",
				params:  map[string]string{"AvailabilityZone": "us-east-1a", "Size": "1", "Encrypted": "true"},
				capture: map[string]string{"vol": "volumeId"},
			},
			{
				action:  "CreateSnapshot",
				params:  map[string]string{"VolumeId": "{vol}"},
				capture: map[string]string{"snap": "snapshotId"},
			},
			{
				action: "AssociateKmsKeyId",
				params: map[string]string{"SnapshotId": "{snap}", "KmsKeyId": "key-extra"},
				want:   []string{"<return>true</return>"},
			},
			{
				action: "DescribeSnapshots",
				params: map[string]string{"SnapshotId.1": "{snap}"},
				want:   []string{"<kmsKeyId>key-extra</kmsKeyId>"},
			},
			{
				action: "DisassociateKmsKeyId",
				params: map[string]string{"SnapshotId": "{snap}", "KmsKeyId": "key-extra"},
				want:   []string{"<return>true</return>"},
			},
			{
				action:  "DisassociateKmsKeyId",
				params:  map[string]string{"SnapshotId": "{snap}", "KmsKeyId": "key-extra"},
				wantErr: true,
			},
			{
				action:  "AssociateKmsKeyId",
				params:  map[string]string{"SnapshotId": "snap-none", "KmsKeyId": "k"},
				wantErr: true,
			},
		}},
		{"network function validation", []opStep{
			tgw,
			{
				action: "CreateTransitGatewayNetworkFunctionAttachment",
				params: map[string]string{
					"ServiceName":        "com.example.none",
					"TransitGatewayId":   "{tgw}",
					"AvailabilityZone.1": "us-east-1a",
				},
				wantErr: true,
			},
			{
				action:  "DescribeTransitGatewayNetworkFunctionAttachments",
				params:  map[string]string{"TransitGatewayAttachmentIds.1": "tgw-attach-none"},
				wantErr: true,
			},
			{
				action:  "DeleteTransitGatewayNetworkFunctionAttachment",
				params:  map[string]string{"TransitGatewayAttachmentId": "tgw-attach-none"},
				wantErr: true,
			},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runOpSteps(t, tt.steps)
		})
	}
}
