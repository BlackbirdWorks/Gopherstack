package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	securityhubsdk "github.com/aws/aws-sdk-go-v2/service/securityhub"
	securityhubtypes "github.com/aws/aws-sdk-go-v2/service/securityhub/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_SecurityHub_SoftwareInventoryAndFreeTrial drives the software inventory
// and free-trial operations through the real SDK.
func TestIntegration_SecurityHub_SoftwareInventoryAndFreeTrial(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createSecurityHubClient(t)

	_, err := client.EnableSecurityHub(
		ctx,
		&securityhubsdk.EnableSecurityHubInput{EnableDefaultStandards: aws.Bool(false)},
	)
	if err != nil {
		require.Contains(t, err.Error(), "ResourceConflictException")
	}

	_, err = client.EnableSecurityHubV2(ctx, &securityhubsdk.EnableSecurityHubV2Input{})
	if err != nil {
		require.Contains(t, err.Error(), "ResourceConflictException")
	}

	pkgName := "pkg-" + uuid.NewString()[:8]
	resID := "i-" + uuid.NewString()[:8]

	imported, err := client.BatchImportFindings(ctx, &securityhubsdk.BatchImportFindingsInput{
		Findings: []securityhubtypes.AwsSecurityFinding{{
			SchemaVersion: aws.String("2018-10-08"),
			Id:            aws.String("integ-sw-" + uuid.NewString()),
			ProductArn:    aws.String("arn:aws:securityhub:us-east-1:000000000000:product/000000000000/default"),
			GeneratorId:   aws.String("g"),
			AwsAccountId:  aws.String("000000000000"),
			Types:         []string{"Software and Configuration Checks"},
			CreatedAt:     aws.String("2026-01-01T00:00:00.000Z"),
			UpdatedAt:     aws.String("2026-01-01T00:00:00.000Z"),
			Severity:      &securityhubtypes.Severity{Label: securityhubtypes.SeverityLabelHigh},
			Title:         aws.String("t"),
			Description:   aws.String("d"),
			Resources:     []securityhubtypes.Resource{{Type: aws.String("AwsEc2Instance"), Id: aws.String(resID)}},
			Vulnerabilities: []securityhubtypes.Vulnerability{{
				Id: aws.String("CVE-2026-0002"),
				VulnerablePackages: []securityhubtypes.SoftwarePackage{{
					Name: aws.String(pkgName), Version: aws.String("1.0.0"), PackageManager: aws.String("OS"),
				}},
			}},
		}},
	})
	require.NoError(t, err)
	require.Zero(t, aws.ToInt32(imported.FailedCount))

	filter := &securityhubtypes.SoftwareFilters{CompositeFilters: []securityhubtypes.SoftwareCompositeFilter{{
		StringFilters: []securityhubtypes.SoftwareStringFilter{{
			FieldName: securityhubtypes.SoftwareStringFieldPackageName,
			Filter: &securityhubtypes.StringFilter{
				Value: aws.String(pkgName), Comparison: securityhubtypes.StringFilterComparisonEquals,
			},
		}},
	}}}

	software, err := client.GetSoftwareV2(ctx, &securityhubsdk.GetSoftwareV2Input{Filters: filter})
	require.NoError(t, err)
	require.Len(t, software.Software, 1)
	assert.Equal(t, int32(1), aws.ToInt32(software.Software[0].ResourceCount))

	resources, err := client.GetSoftwareResourcesV2(ctx, &securityhubsdk.GetSoftwareResourcesV2Input{
		PackageName: aws.String(pkgName), PackageType: aws.String("OS"),
	})
	require.NoError(t, err)
	require.Len(t, resources.SoftwareResources, 1)
	assert.Equal(t, resID, aws.ToString(resources.SoftwareResources[0].ResourceId))

	stats, err := client.GetSoftwareStatisticsV2(ctx, &securityhubsdk.GetSoftwareStatisticsV2Input{
		GroupByRules: []securityhubtypes.SoftwareGroupByRule{{
			GroupByField: securityhubtypes.SoftwareGroupByFieldPackageName, Filters: filter,
		}},
	})
	require.NoError(t, err)
	require.Len(t, stats.GroupByResults, 1)
	assert.Equal(t, pkgName, aws.ToString(stats.GroupByResults[0].GroupByValues[0].FieldValue))

	trials, err := client.ListFreeTrialStatusesV2(ctx, &securityhubsdk.ListFreeTrialStatusesV2Input{})
	require.NoError(t, err)
	require.Len(t, trials.AccountFreeTrialStatuses, 1)
	require.Len(t, trials.AccountFreeTrialStatuses[0].FreeTrialStatuses, 1)
	assert.Equal(t, securityhubtypes.FreeTrialTypeSecurityHubV2,
		trials.AccountFreeTrialStatuses[0].FreeTrialStatuses[0].FeatureType)
}
