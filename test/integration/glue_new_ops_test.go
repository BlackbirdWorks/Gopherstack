package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	gluesdk "github.com/aws/aws-sdk-go-v2/service/glue"
	gluetypes "github.com/aws/aws-sdk-go-v2/service/glue/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_Glue_EvaluationConfigsLineageSystemTables drives the data quality evaluation
// config, catalog discovery, system table and lineage operations through the real SDK.
func TestIntegration_Glue_EvaluationConfigsLineageSystemTables(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createGlueClient(t)
	name := "integ-dqcfg-" + uuid.NewString()[:8]

	_, err := client.CreateDataQualityEvaluationConfig(ctx, &gluesdk.CreateDataQualityEvaluationConfigInput{
		Name:  aws.String(name),
		Role:  aws.String("GlueIntegRole"),
		Level: gluetypes.DataQualityEvaluationConfigLevelDatabase,
		DataSource: &gluetypes.DataQualityEvaluationConfigDataSource{
			GlueTables: &gluetypes.DataQualityEvaluationConfigGlueTables{
				CatalogId:    aws.String("000000000000"),
				DatabaseName: aws.String("integ_db"),
			},
		},
	})
	require.NoError(t, err)

	got, err := client.GetDataQualityEvaluationConfig(ctx, &gluesdk.GetDataQualityEvaluationConfigInput{
		Name: aws.String(name),
	})
	require.NoError(t, err)
	assert.Equal(t, gluetypes.DataQualityEvaluationConfigManagedRulesetSimple, got.ManagedRulesetName)

	_, err = client.UpdateDataQualityEvaluationConfig(ctx, &gluesdk.UpdateDataQualityEvaluationConfigInput{
		Name: aws.String(name), PauseRuns: aws.Bool(true),
	})
	require.NoError(t, err)

	listed, err := client.ListDataQualityEvaluationConfigs(ctx, &gluesdk.ListDataQualityEvaluationConfigsInput{
		Level: gluetypes.DataQualityEvaluationConfigLevelDatabase,
	})
	require.NoError(t, err)

	paused := false

	for _, c := range listed.DataQualityEvaluationConfigs {
		if aws.ToString(c.Name) == name {
			paused = aws.ToBool(c.PauseRuns)
		}
	}

	assert.True(t, paused, "updated config should be listed as paused")

	_, err = client.DeleteDataQualityEvaluationConfig(ctx, &gluesdk.DeleteDataQualityEvaluationConfigInput{
		Name: aws.String(name),
	})
	require.NoError(t, err)

	_, err = client.PutCatalogDiscovery(ctx, &gluesdk.PutCatalogDiscoveryInput{
		Mode: gluetypes.CatalogDiscoveryModeOptedIn,
	})
	require.NoError(t, err)

	disc, err := client.GetCatalogDiscovery(ctx, &gluesdk.GetCatalogDiscoveryInput{})
	require.NoError(t, err)
	assert.Equal(t, gluetypes.CatalogDiscoveryModeOptedIn, disc.Mode)

	_, err = client.UpdateSystemTable(ctx, &gluesdk.UpdateSystemTableInput{
		SystemTableType: aws.String("GLUE_SESSIONS"), Action: aws.String("ENABLE"),
	})
	require.NoError(t, err)

	st, err := client.GetSystemTable(ctx, &gluesdk.GetSystemTableInput{SystemTableType: aws.String("GLUE_SESSIONS")})
	require.NoError(t, err)
	assert.Equal(t, "ACTIVE", aws.ToString(st.Status))

	runID := "run-" + uuid.NewString()
	event := `{"eventType":"COMPLETE","eventTime":"2026-01-02T03:04:05Z","run":{"runId":"` + runID + `"},` +
		`"job":{"namespace":"ns","name":"integ-etl"},"inputs":[{"namespace":"s3://b","name":"in"}],` +
		`"outputs":[{"namespace":"s3://b","name":"out"}]}`

	_, err = client.PostLineageEvent(ctx, &gluesdk.PostLineageEventInput{Event: aws.String(event)})
	require.NoError(t, err)

	node, err := client.GetLineageNode(ctx, &gluesdk.GetLineageNodeInput{Identifier: aws.String(runID)})
	require.NoError(t, err)
	assert.Len(t, node.UpstreamNodes, 1)
	assert.Len(t, node.DownstreamNodes, 1)
}
