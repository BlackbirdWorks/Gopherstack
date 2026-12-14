package glue_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	gluesdk "github.com/aws/aws-sdk-go-v2/service/glue"
	"github.com/aws/aws-sdk-go-v2/service/glue/types"
	smithy "github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/glue"
)

func errCode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError
	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func dqEvalCreateInput(name string) *gluesdk.CreateDataQualityEvaluationConfigInput {
	return &gluesdk.CreateDataQualityEvaluationConfigInput{
		Name:  aws.String(name),
		Role:  aws.String("GlueRole"),
		Level: types.DataQualityEvaluationConfigLevelDatabase,
		DataSource: &types.DataQualityEvaluationConfigDataSource{
			GlueTables: &types.DataQualityEvaluationConfigGlueTables{
				CatalogId:    aws.String("000000000000"),
				DatabaseName: aws.String("db1"),
			},
		},
		Triggers: []types.DataQualityEvaluationConfigTrigger{types.DataQualityEvaluationConfigTriggerOnce},
		Tags:     map[string]string{"k": "v"},
	}
}

func TestDataQualityEvaluationConfigs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		fn   func(t *testing.T, c *gluesdk.Client)
		name string
	}{
		{name: "create_get_defaults", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			out, err := c.CreateDataQualityEvaluationConfig(t.Context(), dqEvalCreateInput("cfg1"))
			require.NoError(t, err)
			assert.Equal(t, types.DataQualityEvaluationRunModeEvaluationConfig, out.EvaluationRunMode)
			assert.Equal(t, "cfg1", aws.ToString(out.Name))

			got, err := c.GetDataQualityEvaluationConfig(t.Context(), &gluesdk.GetDataQualityEvaluationConfigInput{
				Name: aws.String("cfg1"),
			})
			require.NoError(t, err)
			assert.Equal(t, types.DataQualityEvaluationConfigLevelDatabase, got.Level)
			assert.Equal(t, types.DataQualityEvaluationConfigManagedRulesetSimple, got.ManagedRulesetName)
			assert.Equal(t, "db1", aws.ToString(got.DataSource.GlueTables.DatabaseName))
			assert.Equal(t, int32(5), aws.ToInt32(got.NumberOfWorkers))
			assert.Equal(t, int32(2880), aws.ToInt32(got.Timeout))
			assert.Contains(t, aws.ToString(got.Role), "role/GlueRole")
			assert.False(t, aws.ToBool(got.PauseRuns))
			require.NotNil(t, got.CreatedOn)
			assert.WithinDuration(t, time.Now(), *got.CreatedOn, time.Minute)
		}},
		{name: "create_duplicate", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			_, err := c.CreateDataQualityEvaluationConfig(t.Context(), dqEvalCreateInput("dup"))
			require.NoError(t, err)
			_, err = c.CreateDataQualityEvaluationConfig(t.Context(), dqEvalCreateInput("dup"))
			assert.Equal(t, "AlreadyExistsException", errCode(t, err))
		}},
		{name: "create_client_token_idempotent", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			in := dqEvalCreateInput("tok")
			in.ClientToken = aws.String("t1")
			_, err := c.CreateDataQualityEvaluationConfig(t.Context(), in)
			require.NoError(t, err)
			_, err = c.CreateDataQualityEvaluationConfig(t.Context(), in)
			require.NoError(t, err)
		}},
		{name: "create_validation", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			bad := dqEvalCreateInput("bad1")
			bad.Level = types.DataQualityEvaluationConfigLevelTable
			_, err := c.CreateDataQualityEvaluationConfig(t.Context(), bad)
			assert.Equal(t, "InvalidInputException", errCode(t, err))

			both := dqEvalCreateInput("bad2")
			both.RulesetName = aws.String("rs")
			both.ManagedRulesetName = types.DataQualityEvaluationConfigManagedRulesetSimple
			_, err = c.CreateDataQualityEvaluationConfig(t.Context(), both)
			assert.Equal(t, "InvalidInputException", errCode(t, err))

			missing := dqEvalCreateInput("bad3")
			missing.RulesetName = aws.String("nope")
			_, err = c.CreateDataQualityEvaluationConfig(t.Context(), missing)
			assert.Equal(t, "EntityNotFoundException", errCode(t, err))

			sched := dqEvalCreateInput("bad4")
			sched.Triggers = []types.DataQualityEvaluationConfigTrigger{
				types.DataQualityEvaluationConfigTriggerSchedule,
			}
			_, err = c.CreateDataQualityEvaluationConfig(t.Context(), sched)
			assert.Equal(t, "InvalidInputException", errCode(t, err))
		}},
		{name: "update_partial", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			_, err := c.CreateDataQualityEvaluationConfig(t.Context(), dqEvalCreateInput("upd"))
			require.NoError(t, err)

			got, err := c.UpdateDataQualityEvaluationConfig(
				t.Context(),
				&gluesdk.UpdateDataQualityEvaluationConfigInput{
					Name:            aws.String("upd"),
					PauseRuns:       aws.Bool(true),
					NumberOfWorkers: aws.Int32(9),
					Triggers: []types.DataQualityEvaluationConfigTrigger{
						types.DataQualityEvaluationConfigTriggerSchedule,
					},
					ScheduleExpression: aws.String("cron(0 12 * * ? *)"),
				},
			)
			require.NoError(t, err)
			assert.True(t, aws.ToBool(got.PauseRuns))
			assert.Equal(t, int32(9), aws.ToInt32(got.NumberOfWorkers))
			assert.Equal(t, "cron(0 12 * * ? *)", aws.ToString(got.ScheduleExpression))
			assert.Equal(t, "db1", aws.ToString(got.DataSource.GlueTables.DatabaseName))

			_, err = c.UpdateDataQualityEvaluationConfig(t.Context(), &gluesdk.UpdateDataQualityEvaluationConfigInput{
				Name: aws.String("missing"),
			})
			assert.Equal(t, "EntityNotFoundException", errCode(t, err))
		}},
		{name: "delete", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			_, err := c.CreateDataQualityEvaluationConfig(t.Context(), dqEvalCreateInput("del"))
			require.NoError(t, err)
			_, err = c.DeleteDataQualityEvaluationConfig(t.Context(), &gluesdk.DeleteDataQualityEvaluationConfigInput{
				Name: aws.String("del"),
			})
			require.NoError(t, err)
			_, err = c.DeleteDataQualityEvaluationConfig(t.Context(), &gluesdk.DeleteDataQualityEvaluationConfigInput{
				Name: aws.String("del"),
			})
			assert.Equal(t, "EntityNotFoundException", errCode(t, err))
		}},
		{name: "list_filter_paginate", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			for _, n := range []string{"a", "b", "c"} {
				_, err := c.CreateDataQualityEvaluationConfig(t.Context(), dqEvalCreateInput(n))
				require.NoError(t, err)
			}
			cat := dqEvalCreateInput("cat")
			cat.Level = types.DataQualityEvaluationConfigLevelCatalog
			cat.DataSource.GlueTables.DatabaseName = nil
			_, err := c.CreateDataQualityEvaluationConfig(t.Context(), cat)
			require.NoError(t, err)

			p1, err := c.ListDataQualityEvaluationConfigs(t.Context(), &gluesdk.ListDataQualityEvaluationConfigsInput{
				Level: types.DataQualityEvaluationConfigLevelDatabase, MaxResults: aws.Int32(2),
			})
			require.NoError(t, err)
			require.Len(t, p1.DataQualityEvaluationConfigs, 2)
			require.NotNil(t, p1.NextToken)
			assert.Equal(t, "a", aws.ToString(p1.DataQualityEvaluationConfigs[0].Name))

			p2, err := c.ListDataQualityEvaluationConfigs(t.Context(), &gluesdk.ListDataQualityEvaluationConfigsInput{
				Level:      types.DataQualityEvaluationConfigLevelDatabase,
				MaxResults: aws.Int32(2),
				NextToken:  p1.NextToken,
			})
			require.NoError(t, err)
			require.Len(t, p2.DataQualityEvaluationConfigs, 1)
			assert.Nil(t, p2.NextToken)

			all, err := c.ListDataQualityEvaluationConfigs(
				t.Context(),
				&gluesdk.ListDataQualityEvaluationConfigsInput{},
			)
			require.NoError(t, err)
			assert.Len(t, all.DataQualityEvaluationConfigs, 4)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.fn(t, newRealClient(t))
		})
	}
}

func TestCatalogDiscoveryAndSystemTables(t *testing.T) {
	t.Parallel()

	cases := []struct {
		fn   func(t *testing.T, c *gluesdk.Client)
		name string
	}{
		{name: "catalog_discovery", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			got, err := c.GetCatalogDiscovery(t.Context(), &gluesdk.GetCatalogDiscoveryInput{})
			require.NoError(t, err)
			assert.Equal(t, types.CatalogDiscoveryModeOptedOut, got.Mode)

			put, err := c.PutCatalogDiscovery(t.Context(), &gluesdk.PutCatalogDiscoveryInput{
				Mode: types.CatalogDiscoveryModeOptedIn,
			})
			require.NoError(t, err)
			assert.Equal(t, types.CatalogDiscoveryModeOptedIn, put.Mode)
			assert.Empty(t, put.Errors)

			got, err = c.GetCatalogDiscovery(t.Context(), &gluesdk.GetCatalogDiscoveryInput{})
			require.NoError(t, err)
			assert.Equal(t, types.CatalogDiscoveryModeOptedIn, got.Mode)

			_, err = c.PutCatalogDiscovery(t.Context(), &gluesdk.PutCatalogDiscoveryInput{Mode: "BOGUS"})
			assert.Equal(t, "InvalidInputException", errCode(t, err))
		}},
		{name: "system_table_lifecycle", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			got, err := c.GetSystemTable(t.Context(), &gluesdk.GetSystemTableInput{
				SystemTableType: aws.String("GLUE_JOB_RUNS"),
			})
			require.NoError(t, err)
			assert.Equal(t, "INACTIVE", aws.ToString(got.Status))
			assert.Nil(t, got.TableArn)

			_, err = c.UpdateSystemTable(t.Context(), &gluesdk.UpdateSystemTableInput{
				SystemTableType: aws.String("GLUE_JOB_RUNS"),
				Action:          aws.String("ENABLE"),
				EncryptionConfiguration: &types.SystemTableEncryptionConfiguration{
					EncryptionType: aws.String(
						"SSE_KMS",
					),
					KmsKeyArn: aws.String("arn:aws:kms:us-east-1:000000000000:key/k"),
				},
				AdditionalConfiguration: map[string]string{"retention": "30"},
			})
			require.NoError(t, err)

			got, err = c.GetSystemTable(t.Context(), &gluesdk.GetSystemTableInput{
				SystemTableType: aws.String("GLUE_JOB_RUNS"),
			})
			require.NoError(t, err)
			assert.Equal(t, "ACTIVE", aws.ToString(got.Status))
			assert.NotNil(t, got.TableArn)
			assert.Equal(t, "SSE_KMS", aws.ToString(got.EncryptionConfiguration.EncryptionType))
			assert.Equal(t, map[string]string{"retention": "30"}, got.AdditionalConfiguration)

			_, err = c.UpdateSystemTable(t.Context(), &gluesdk.UpdateSystemTableInput{
				SystemTableType: aws.String("GLUE_JOB_RUNS"), Action: aws.String("DISABLE"),
			})
			require.NoError(t, err)
			got, err = c.GetSystemTable(t.Context(), &gluesdk.GetSystemTableInput{
				SystemTableType: aws.String("GLUE_JOB_RUNS"),
			})
			require.NoError(t, err)
			assert.Equal(t, "INACTIVE", aws.ToString(got.Status))
		}},
		{name: "system_table_default_encryption", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			_, err := c.UpdateSystemTable(t.Context(), &gluesdk.UpdateSystemTableInput{
				SystemTableType: aws.String("GLUE_SESSIONS"), Action: aws.String("ENABLE"),
			})
			require.NoError(t, err)
			got, err := c.GetSystemTable(t.Context(), &gluesdk.GetSystemTableInput{
				SystemTableType: aws.String("GLUE_SESSIONS"),
			})
			require.NoError(t, err)
			assert.Equal(t, "SSE_S3", aws.ToString(got.EncryptionConfiguration.EncryptionType))
		}},
		{name: "system_table_errors", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			_, err := c.GetSystemTable(t.Context(), &gluesdk.GetSystemTableInput{SystemTableType: aws.String("NOPE")})
			assert.Equal(t, "InvalidInputException", errCode(t, err))

			_, err = c.UpdateSystemTable(t.Context(), &gluesdk.UpdateSystemTableInput{
				SystemTableType: aws.String("GLUE_SESSIONS"),
				Action:          aws.String("DISABLE"),
				EncryptionConfiguration: &types.SystemTableEncryptionConfiguration{
					EncryptionType: aws.String("SSE_S3"),
				},
			})
			assert.Equal(t, "InvalidInputException", errCode(t, err))

			_, err = c.UpdateSystemTable(t.Context(), &gluesdk.UpdateSystemTableInput{
				SystemTableType: aws.String("GLUE_SESSIONS"),
				Action:          aws.String("ENABLE"),
				EncryptionConfiguration: &types.SystemTableEncryptionConfiguration{
					EncryptionType: aws.String("SSE_KMS"),
				},
			})
			assert.Equal(t, "InvalidInputException", errCode(t, err))
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.fn(t, newRealClient(t))
		})
	}
}

const lineageRunEvent = `{"eventType":"COMPLETE","eventTime":"2026-01-02T03:04:05Z",` +
	`"run":{"runId":"run-1"},"job":{"namespace":"ns","name":"etl"},` +
	`"inputs":[{"namespace":"s3://b","name":"in","facets":{"schema":{"fields":[]}}}],` +
	`"outputs":[{"namespace":"s3://b","name":"out"}]}`

func TestLineage(t *testing.T) {
	t.Parallel()

	cases := []struct {
		fn   func(t *testing.T, c *gluesdk.Client)
		name string
	}{
		{name: "run_event_graph", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			_, err := c.PostLineageEvent(
				t.Context(),
				&gluesdk.PostLineageEventInput{Event: aws.String(lineageRunEvent)},
			)
			require.NoError(t, err)

			run, err := c.GetLineageNode(t.Context(), &gluesdk.GetLineageNodeInput{Identifier: aws.String("run-1")})
			require.NoError(t, err)
			assert.Equal(t, "etl", aws.ToString(run.Name))
			require.Len(t, run.UpstreamNodes, 1)
			require.Len(t, run.DownstreamNodes, 1)
			require.NotNil(t, run.EventTimestamp)
			assert.Equal(t, int64(1767323045), run.EventTimestamp.Unix())

			in, err := c.GetLineageNode(t.Context(), &gluesdk.GetLineageNodeInput{Identifier: run.UpstreamNodes[0].Id})
			require.NoError(t, err)
			assert.Equal(t, "s3://b/in", aws.ToString(in.SourceIdentifier))
			require.Len(t, in.DownstreamNodes, 1)
			assert.Equal(t, aws.ToString(run.Id), aws.ToString(in.DownstreamNodes[0].Id))
			require.Len(t, in.FormsOutput, 1)
			assert.Equal(t, "schema", aws.ToString(in.FormsOutput[0].TypeName))
		}},
		{name: "dataset_event", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			ev := `{"dataset":{"namespace":"ns","name":"ds","facets":{"owner":{"x":1}}}}`
			_, err := c.PostLineageEvent(t.Context(), &gluesdk.PostLineageEventInput{Event: aws.String(ev)})
			require.NoError(t, err)
			n, err := c.GetLineageNode(t.Context(), &gluesdk.GetLineageNodeInput{Identifier: aws.String("ns/ds")})
			require.NoError(t, err)
			assert.Equal(t, "ds", aws.ToString(n.Name))
			assert.Empty(t, n.UpstreamNodes)
		}},
		{name: "invalid_events", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			bad := []string{
				`not json`, `{}`, `{"run":{"runId":""},"job":{"name":"j"}}`,
				`{"eventTime":"x","dataset":{"name":"d"}}`,
			}
			for _, ev := range bad {
				_, err := c.PostLineageEvent(t.Context(), &gluesdk.PostLineageEventInput{Event: aws.String(ev)})
				assert.Equal(t, "InvalidInputException", errCode(t, err), ev)
			}
		}},
		{name: "node_not_found", fn: func(t *testing.T, c *gluesdk.Client) {
			t.Helper()
			_, err := c.GetLineageNode(t.Context(), &gluesdk.GetLineageNodeInput{Identifier: aws.String("zzz")})
			assert.Equal(t, "EntityNotFoundException", errCode(t, err))
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.fn(t, newRealClient(t))
		})
	}
}

func TestGlueNewStatePersistence(t *testing.T) {
	t.Parallel()

	src := glue.NewInMemoryBackend(testAccountID, testRegion)
	_, err := src.CreateDataQualityEvaluationConfig(&glue.DataQualityEvaluationConfig{
		Name: "p", Role: "r", Level: "CATALOG",
		DataSource: &glue.DQEvalConfigDataSource{GlueTables: &glue.DQEvalConfigGlueTables{CatalogID: testAccountID}},
		Tags:       map[string]string{"k": "v"},
	})
	require.NoError(t, err)
	_, err = src.PutCatalogDiscovery("OPTED_IN")
	require.NoError(t, err)
	require.NoError(t, src.UpdateSystemTable("GLUE_SESSIONS", "ENABLE", nil, nil))
	require.NoError(t, src.PostLineageEvent(lineageRunEvent))

	dst := glue.NewInMemoryBackend(testAccountID, testRegion)
	require.NoError(t, dst.Restore(t.Context(), src.Snapshot(t.Context())))

	cfg, err := dst.GetDataQualityEvaluationConfig("p")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"k": "v"}, cfg.Tags)
	assert.Equal(t, "OPTED_IN", dst.GetCatalogDiscovery().Mode)
	st, err := dst.GetSystemTable("GLUE_SESSIONS")
	require.NoError(t, err)
	assert.Equal(t, "ACTIVE", st.Status)
	_, err = dst.GetLineageNode("run-1")
	require.NoError(t, err)
}
