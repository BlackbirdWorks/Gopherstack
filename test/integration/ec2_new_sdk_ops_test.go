package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	ec2sdk "github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegration_EC2_MetricCategoryAndOrganizations(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createEC2Client(t)

	created, err := client.CreateMetricCategory(ctx, &ec2sdk.CreateMetricCategoryInput{
		Metrics: []string{"CPUUtilization", "NetworkIn"},
		TagSpecifications: []ec2types.TagSpecification{{
			ResourceType: ec2types.ResourceType("metric-category"),
			Tags:         []ec2types.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
		}},
	})
	require.NoError(t, err)

	id := created.MetricCategory.MetricCategoryId

	desc, err := client.DescribeMetricCategories(
		ctx,
		&ec2sdk.DescribeMetricCategoriesInput{MetricCategoryIds: []string{aws.ToString(id)}},
	)
	require.NoError(t, err)
	require.Len(t, desc.MetricCategories, 1)
	assert.ElementsMatch(t, []string{"CPUUtilization", "NetworkIn"}, desc.MetricCategories[0].Metrics)
	assert.Len(t, desc.MetricCategories[0].Tags, 1)

	mod, err := client.ModifyMetricCategory(
		ctx,
		&ec2sdk.ModifyMetricCategoryInput{MetricCategoryId: id, Metrics: []string{"DiskReadOps"}},
	)
	require.NoError(t, err)
	assert.Equal(t, []string{"DiskReadOps"}, mod.MetricCategory.Metrics)

	_, err = client.DeleteMetricCategory(ctx, &ec2sdk.DeleteMetricCategoryInput{MetricCategoryId: id})
	require.NoError(t, err)

	_, err = client.DeleteMetricCategory(ctx, &ec2sdk.DeleteMetricCategoryInput{MetricCategoryId: id})
	require.Error(t, err)

	feature := ec2types.AwsOrganizationsFeatureImageOrganizationPathStamping

	_, err = client.EnableAwsOrganizationsManagement(ctx, &ec2sdk.EnableAwsOrganizationsManagementInput{
		Features: []ec2types.AwsOrganizationsFeature{feature},
	})
	require.NoError(t, err)

	state, err := client.GetAwsOrganizationsFeatureState(
		ctx,
		&ec2sdk.GetAwsOrganizationsFeatureStateInput{Feature: feature},
	)
	require.NoError(t, err)
	assert.Equal(t, ec2types.AwsOrganizationsFeatureStateValueEnabled, state.State)

	_, err = client.DisableAwsOrganizationsFeature(ctx, &ec2sdk.DisableAwsOrganizationsFeatureInput{Feature: feature})
	require.NoError(t, err)
	_, err = client.DisableAwsOrganizationsManagement(ctx, &ec2sdk.DisableAwsOrganizationsManagementInput{})
	require.NoError(t, err)
}

func TestIntegration_EC2_FlexCostAllocationPolicy(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createEC2Client(t)

	created, err := client.CreateNetworkingFlexCostAllocationPolicy(
		ctx,
		&ec2sdk.CreateNetworkingFlexCostAllocationPolicyInput{
			NetworkResourceType: ec2types.FlexCostAllocationNetworkResourceTypeNatgw,
			NatFcaPolicyDocument: &ec2types.NatFlexCostAllocationPolicyDocument{
				Dimensions: []ec2types.FlexCostAllocationCostDimension{"data-transfer"},
				ReportingGranularity: []ec2types.FlexCostAllocationReportingGranularity{
					ec2types.FlexCostAllocationReportingGranularityVpc,
				},
			},
		},
	)
	require.NoError(t, err)

	id := created.FcaPolicyId

	desc, err := client.DescribeNetworkingFlexCostAllocationPolicies(
		ctx,
		&ec2sdk.DescribeNetworkingFlexCostAllocationPoliciesInput{
			FcaPolicyIds: []string{aws.ToString(id)},
		},
	)
	require.NoError(t, err)
	require.Len(t, desc.FlexCostAllocationPolicies, 1)
	assert.NotNil(t, desc.FlexCostAllocationPolicies[0].NatFcaPolicyDocument)

	del, err := client.DeleteNetworkingFlexCostAllocationPolicies(
		ctx,
		&ec2sdk.DeleteNetworkingFlexCostAllocationPoliciesInput{
			FcaPolicyIds: []string{aws.ToString(id)},
		},
	)
	require.NoError(t, err)
	assert.Equal(t, []string{aws.ToString(id)}, del.Successful)
}

func TestIntegration_EC2_VirtualEdgeAndSecondaryAcl(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createEC2Client(t)

	net, err := client.CreateSecondaryNetwork(ctx, &ec2sdk.CreateSecondaryNetworkInput{
		NetworkType:      ec2types.SecondaryNetworkTypeVirtualEdge,
		VlanMode:         ec2types.SecondaryNetworkVlanModeAccess,
		AvailabilityZone: aws.String("us-east-1a"),
	})
	require.NoError(t, err)

	netID := net.SecondaryNetwork.SecondaryNetworkId

	gw, err := client.CreateVirtualEdgeNetworkGateway(
		ctx,
		&ec2sdk.CreateVirtualEdgeNetworkGatewayInput{SecondaryNetworkId: netID},
	)
	require.NoError(t, err)

	gwID := gw.VirtualEdgeNetworkGateway.VirtualEdgeNetworkGatewayId

	_, err = client.DeleteSecondaryNetwork(ctx, &ec2sdk.DeleteSecondaryNetworkInput{SecondaryNetworkId: netID})
	require.Error(t, err, "network with a gateway must not be deletable")

	acl, err := client.CreateSecondaryNetworkAcl(ctx, &ec2sdk.CreateSecondaryNetworkAclInput{
		SecondaryNetworkId: netID,
		AddressType:        ec2types.SecondaryNetworkAclAddressType("ipv4"),
	})
	require.NoError(t, err)

	aclID := acl.SecondaryNetworkAcl.SecondaryNetworkAclId

	descACL, err := client.DescribeSecondaryNetworkAcls(ctx, &ec2sdk.DescribeSecondaryNetworkAclsInput{
		SecondaryNetworkAclIds: []string{aws.ToString(aclID)},
	})
	require.NoError(t, err)
	assert.Len(t, descACL.SecondaryNetworkAcls, 1)

	_, err = client.DeleteSecondaryNetworkAcl(ctx, &ec2sdk.DeleteSecondaryNetworkAclInput{SecondaryNetworkAclId: aclID})
	require.NoError(t, err)

	_, err = client.DeleteVirtualEdgeNetworkGateway(
		ctx,
		&ec2sdk.DeleteVirtualEdgeNetworkGatewayInput{VirtualEdgeNetworkGatewayId: gwID},
	)
	require.NoError(t, err)

	_, err = client.DeleteSecondaryNetwork(ctx, &ec2sdk.DeleteSecondaryNetworkInput{SecondaryNetworkId: netID})
	require.NoError(t, err)
}
