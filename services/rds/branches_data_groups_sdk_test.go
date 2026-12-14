package rds_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	rdssdk "github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/rds"
)

func seedPGCluster(t *testing.T, backend *rds.InMemoryBackend, id string) {
	t.Helper()

	_, err := backend.CreateDBCluster(id, "aurora-postgresql", "admin", "appdb", "", 5432, nil,
		rds.DBClusterOptions{EngineVersion: "15.4", BackupRetentionPeriod: 7})
	require.NoError(t, err)
	waitForClusterAvailable(t, backend, id)
}

func TestBranches(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, backend *rds.InMemoryBackend, client *rdssdk.Client)
		name string
	}{
		{name: "create describe delete", run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			seedPGCluster(t, backend, "pg1")
			out, err := c.CreateBranch(t.Context(), &rdssdk.CreateBranchInput{
				BranchName: aws.String("feature"), SourceDBClusterIdentifier: aws.String("pg1"),
				TtlSeconds: aws.Int64(7200),
				ScalingConfiguration: &types.BranchScalingConfiguration{
					MaxCapacity: aws.Float64(8), SecondsUntilAutoPause: aws.Int32(600),
				},
				Tags: []types.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
			})
			require.NoError(t, err)
			br := out.Branch
			assert.Equal(t, "available", string(br.Status))
			assert.EqualValues(t, 7200, aws.ToInt64(br.TtlSeconds))
			assert.InDelta(t, 8.0, aws.ToFloat64(br.ScalingConfiguration.MaxCapacity), 0.001)
			assert.Contains(t, aws.ToString(br.RootArn), "cluster:pg1")
			assert.Equal(t, aws.ToString(br.RootArn), aws.ToString(br.SourceArn))
			require.Len(t, br.TagList, 1)

			_, err = c.CreateBranch(t.Context(), &rdssdk.CreateBranchInput{
				BranchName: aws.String("FEATURE"), SourceDBClusterIdentifier: aws.String("pg1"),
			})
			assert.Equal(t, "BranchAlreadyExists", apiErrCode(t, err))

			child, err := c.CreateBranch(t.Context(), &rdssdk.CreateBranchInput{
				BranchName: aws.String("child"), SourceDBClusterIdentifier: aws.String("pg1"),
				SourceBranchName: aws.String("feature"),
			})
			require.NoError(t, err)
			assert.Equal(t, aws.ToString(br.BranchArn), aws.ToString(child.Branch.SourceArn))

			_, err = c.CreateBranch(t.Context(), &rdssdk.CreateBranchInput{
				BranchName: aws.String("grandchild"), SourceDBClusterIdentifier: aws.String("pg1"),
				SourceBranchName: aws.String("child"),
			})
			assert.Equal(t, "InvalidBranchSource", apiErrCode(t, err))

			d, err := c.DescribeBranches(t.Context(), &rdssdk.DescribeBranchesInput{
				Filters: []types.Filter{{Name: aws.String("source-branch"), Values: []string{"feature"}}},
			})
			require.NoError(t, err)
			require.Len(t, d.Branches, 1)
			assert.Equal(t, "child", aws.ToString(d.Branches[0].BranchName))

			_, err = c.DeleteBranch(t.Context(), &rdssdk.DeleteBranchInput{
				BranchName: aws.String("feature"), DBClusterIdentifier: aws.String("pg1"),
			})
			assert.Equal(t, "InvalidBranchState", apiErrCode(t, err))

			for _, name := range []string{"child", "feature"} {
				del, delErr := c.DeleteBranch(t.Context(), &rdssdk.DeleteBranchInput{
					BranchName: aws.String(name), DBClusterIdentifier: aws.String("pg1"),
				})
				require.NoError(t, delErr)
				assert.Equal(t, "deleting", string(del.Branch.Status))
			}
			_, err = c.DescribeBranches(t.Context(), &rdssdk.DescribeBranchesInput{
				BranchName: aws.String("feature"), DBClusterIdentifier: aws.String("pg1"),
			})
			assert.Equal(t, "BranchNotFound", apiErrCode(t, err))
		}},
		{name: "validation", run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			seedPGCluster(t, backend, "pg1")
			seedGroupCluster(t, backend, "my1")
			tests := []struct {
				in   *rdssdk.CreateBranchInput
				want string
			}{
				{
					&rdssdk.CreateBranchInput{
						BranchName:                aws.String("1bad"),
						SourceDBClusterIdentifier: aws.String("pg1"),
					},
					"InvalidParameterValue",
				},
				{
					&rdssdk.CreateBranchInput{
						BranchName:                aws.String("b"),
						SourceDBClusterIdentifier: aws.String("nope"),
					},
					"DBClusterNotFoundFault",
				},
				{
					&rdssdk.CreateBranchInput{
						BranchName:                aws.String("b"),
						SourceDBClusterIdentifier: aws.String("my1"),
					},
					"InvalidBranchSource",
				},
				{
					&rdssdk.CreateBranchInput{
						BranchName:                aws.String("b"),
						SourceDBClusterIdentifier: aws.String("pg1"),
						TtlSeconds:                aws.Int64(10),
					},
					"InvalidParameterValue",
				},
				{
					&rdssdk.CreateBranchInput{
						BranchName:                aws.String("b"),
						SourceDBClusterIdentifier: aws.String("pg1"),
						SourceBranchName:          aws.String("x"),
						TtlSeconds:                aws.Int64(7200),
					},
					"InvalidParameterCombination",
				},
				{
					&rdssdk.CreateBranchInput{
						BranchName:                aws.String("b"),
						SourceDBClusterIdentifier: aws.String("pg1"),
						SourceBranchName:          aws.String("x"),
					},
					"BranchNotFound",
				},
			}
			for _, tc := range tests {
				_, err := c.CreateBranch(t.Context(), tc.in)
				assert.Equal(t, tc.want, apiErrCode(t, err))
			}
		}},
		{
			name: "cluster delete removes branches",
			run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
				t.Helper()

				seedPGCluster(t, backend, "pg1")
				_, err := c.CreateBranch(t.Context(), &rdssdk.CreateBranchInput{
					BranchName: aws.String("b"), SourceDBClusterIdentifier: aws.String("pg1"),
				})
				require.NoError(t, err)
				_, err = c.DeleteDBCluster(t.Context(), &rdssdk.DeleteDBClusterInput{
					DBClusterIdentifier: aws.String("pg1"), SkipFinalSnapshot: aws.Bool(true),
				})
				require.NoError(t, err)
				d, err := c.DescribeBranches(t.Context(), &rdssdk.DescribeBranchesInput{})
				require.NoError(t, err)
				assert.Empty(t, d.Branches)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend, client := newRealClientBackendAndClient(t)
			tt.run(t, backend, client)
		})
	}
}

func TestDataGroups(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, backend *rds.InMemoryBackend, client *rdssdk.Client)
		name string
	}{
		{
			name: "create describe modify delete",
			run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
				t.Helper()

				seedPGCluster(t, backend, "pg1")
				out, err := c.CreateDataGroup(t.Context(), &rdssdk.CreateDataGroupInput{
					DBClusterIdentifier: aws.String("pg1"), DataGroupName: aws.String("Sales"),
					EnableEndpoint: aws.Bool(true), DataGroupEndpointName: aws.String("sales-ep"),
					Tags: []types.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
				})
				require.NoError(t, err)
				dg := out.DataGroup
				assert.Equal(t, "sales", aws.ToString(dg.DataGroupName))
				assert.Equal(t, "active", string(dg.Status))
				assert.NotEmpty(t, aws.ToString(dg.Endpoint))
				assert.NotEmpty(t, aws.ToString(dg.ReaderEndpoint))
				require.Len(t, dg.TagList, 1)
				id := aws.ToString(dg.DataGroupIdentifier)

				_, err = c.CreateDataGroup(t.Context(), &rdssdk.CreateDataGroupInput{
					DBClusterIdentifier: aws.String("pg1"), DataGroupName: aws.String("SALES"),
				})
				assert.Equal(t, "DataGroupNameInUseFault", apiErrCode(t, err))
				_, err = c.CreateDataGroup(t.Context(), &rdssdk.CreateDataGroupInput{
					DBClusterIdentifier: aws.String("pg1"), DataGroupName: aws.String("other"),
					EnableEndpoint: aws.Bool(true),
				})
				assert.Equal(t, "DataGroupEndpointNameRequiredFault", apiErrCode(t, err))
				_, err = c.CreateDataGroup(t.Context(), &rdssdk.CreateDataGroupInput{
					DBClusterIdentifier: aws.String("pg1"), DataGroupName: aws.String("other"),
					EnableEndpoint: aws.Bool(true), DataGroupEndpointName: aws.String("sales-ep"),
				})
				assert.Equal(t, "DataGroupEndpointAlreadyExistsFault", apiErrCode(t, err))

				mod, err := c.ModifyDataGroup(t.Context(), &rdssdk.ModifyDataGroupInput{
					DataGroupIdentifier: aws.String(id), EnableEndpoint: aws.Bool(false),
				})
				require.NoError(t, err)
				assert.Empty(t, aws.ToString(mod.DataGroup.Endpoint))

				d, err := c.DescribeDataGroups(t.Context(), &rdssdk.DescribeDataGroupsInput{
					Filters: []types.Filter{{Name: aws.String("datagroup-name"), Values: []string{"sales"}}},
				})
				require.NoError(t, err)
				require.Len(t, d.DataGroups, 1)
				_, err = c.DescribeDataGroups(t.Context(), &rdssdk.DescribeDataGroupsInput{
					Filters: []types.Filter{{Name: aws.String("bogus"), Values: []string{"x"}}},
				})
				assert.Equal(t, "InvalidParameterValue", apiErrCode(t, err))

				del, err := c.DeleteDataGroup(
					t.Context(),
					&rdssdk.DeleteDataGroupInput{DataGroupIdentifier: aws.String(id)},
				)
				require.NoError(t, err)
				assert.Equal(t, "deleting", string(del.DataGroup.Status))
				_, err = c.DeleteDataGroup(
					t.Context(),
					&rdssdk.DeleteDataGroupInput{DataGroupIdentifier: aws.String(id)},
				)
				assert.Equal(t, "DataGroupNotFoundFault", apiErrCode(t, err))
			},
		},
		{name: "move between clusters", run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			seedPGCluster(t, backend, "pg1")
			seedPGCluster(t, backend, "pg2")
			out, err := c.CreateDataGroup(t.Context(), &rdssdk.CreateDataGroupInput{
				DBClusterIdentifier: aws.String("pg1"), DataGroupName: aws.String("sales"),
			})
			require.NoError(t, err)
			id := out.DataGroup.DataGroupIdentifier

			_, err = c.MoveDataGroup(t.Context(), &rdssdk.MoveDataGroupInput{
				DataGroupIdentifier: id, MoveOperation: types.MoveDataGroupOperation("execute-move"),
				TargetDBClusterIdentifier: aws.String("pg2"),
			})
			assert.Equal(t, "InvalidDataGroupStateFault", apiErrCode(t, err))

			prep, err := c.MoveDataGroup(t.Context(), &rdssdk.MoveDataGroupInput{
				DataGroupIdentifier: id, MoveOperation: types.MoveDataGroupOperation("prepare-move"),
				TargetDBClusterIdentifier: aws.String("pg2"),
			})
			require.NoError(t, err)
			assert.Equal(t, "ready-to-move", string(prep.DataGroup.Status))
			assert.Equal(t, "pg2", aws.ToString(prep.DataGroup.TargetDBClusterIdentifier))

			can, err := c.MoveDataGroup(t.Context(), &rdssdk.MoveDataGroupInput{
				DataGroupIdentifier: id, MoveOperation: types.MoveDataGroupOperation("cancel-move"),
			})
			require.NoError(t, err)
			assert.Equal(t, "active", string(can.DataGroup.Status))
			assert.Empty(t, aws.ToString(can.DataGroup.TargetDBClusterIdentifier))

			for _, op := range []string{"prepare-move", "execute-move"} {
				_, err = c.MoveDataGroup(t.Context(), &rdssdk.MoveDataGroupInput{
					DataGroupIdentifier: id, MoveOperation: types.MoveDataGroupOperation(op),
					TargetDBClusterIdentifier: aws.String("pg2"),
				})
				require.NoError(t, err)
			}
			d, err := c.DescribeDataGroups(
				t.Context(),
				&rdssdk.DescribeDataGroupsInput{DBClusterIdentifier: aws.String("pg2")},
			)
			require.NoError(t, err)
			require.Len(t, d.DataGroups, 1)
			assert.Equal(t, "active", string(d.DataGroups[0].Status))
		}},
		{
			name: "restore windows and snapshot data groups",
			run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
				t.Helper()

				seedPGCluster(t, backend, "pg1")
				out, err := c.CreateDataGroup(t.Context(), &rdssdk.CreateDataGroupInput{
					DBClusterIdentifier: aws.String("pg1"), DataGroupName: aws.String("sales"),
				})
				require.NoError(t, err)
				id := out.DataGroup.DataGroupIdentifier

				w, err := c.DescribeDataGroupRestoreWindows(t.Context(), &rdssdk.DescribeDataGroupRestoreWindowsInput{
					DataGroupIdentifier: id,
				})
				require.NoError(t, err)
				require.Len(t, w.DataGroupRestoreWindows, 1)
				require.NotNil(t, w.DataGroupRestoreWindows[0].RestoreWindow)
				arn := aws.ToString(w.DataGroupRestoreWindows[0].DBClusterAutomatedBackupsArn)

				_, err = c.DescribeDataGroupRestoreWindows(t.Context(), &rdssdk.DescribeDataGroupRestoreWindowsInput{
					DBClusterAutomatedBackupsArn: aws.String(arn),
				})
				assert.Equal(t, "InvalidParameterCombination", apiErrCode(t, err))

				_, err = c.CreateDBClusterSnapshot(t.Context(), &rdssdk.CreateDBClusterSnapshotInput{
					DBClusterIdentifier: aws.String("pg1"), DBClusterSnapshotIdentifier: aws.String("s1"),
				})
				require.NoError(t, err)
				sd, err := c.DescribeDBClusterSnapshotDataGroups(
					t.Context(),
					&rdssdk.DescribeDBClusterSnapshotDataGroupsInput{
						DBClusterSnapshotIdentifier: aws.String("s1"),
					},
				)
				require.NoError(t, err)
				require.Len(t, sd.DBClusterSnapshotDataGroups, 1)
				assert.Equal(t, "sales", aws.ToString(sd.DBClusterSnapshotDataGroups[0].DataGroupName))

				_, err = c.DescribeDBClusterSnapshotDataGroups(
					t.Context(),
					&rdssdk.DescribeDBClusterSnapshotDataGroupsInput{
						DBClusterSnapshotIdentifier: aws.String("nope"),
					},
				)
				assert.Equal(t, "DBClusterSnapshotNotFoundFault", apiErrCode(t, err))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend, client := newRealClientBackendAndClient(t)
			tt.run(t, backend, client)
		})
	}
}

func TestResyncIntegration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in      *rdssdk.ResyncIntegrationInput
		name    string
		wantErr string
	}{
		{name: "full resync", in: &rdssdk.ResyncIntegrationInput{
			IntegrationIdentifier: aws.String("zero-etl"), FullResync: aws.Bool(true),
		}},
		{name: "table resync", in: &rdssdk.ResyncIntegrationInput{
			IntegrationIdentifier: aws.String("zero-etl"), Tables: []string{"db.public.orders", "db.*.*"},
		}},
		{name: "both specified", in: &rdssdk.ResyncIntegrationInput{
			IntegrationIdentifier: aws.String("zero-etl"), FullResync: aws.Bool(true), Tables: []string{"a.b.c"},
		}, wantErr: "InvalidParameterCombination"},
		{name: "neither specified", in: &rdssdk.ResyncIntegrationInput{
			IntegrationIdentifier: aws.String("zero-etl"),
		}, wantErr: "InvalidParameterCombination"},
		{name: "bad table", in: &rdssdk.ResyncIntegrationInput{
			IntegrationIdentifier: aws.String("zero-etl"), Tables: []string{"orders"},
		}, wantErr: "InvalidParameterValue"},
		{name: "missing integration", in: &rdssdk.ResyncIntegrationInput{
			IntegrationIdentifier: aws.String("nope"), FullResync: aws.Bool(true),
		}, wantErr: "IntegrationNotFoundFault"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, client := newRealClientBackendAndClient(t)
			_, err := client.CreateIntegration(t.Context(), &rdssdk.CreateIntegrationInput{
				IntegrationName: aws.String("zero-etl"),
				SourceArn:       aws.String("arn:aws:rds:us-east-1:123456789012:cluster:src"),
				TargetArn:       aws.String("arn:aws:redshift-serverless:us-east-1:123456789012:namespace/ns"),
				Tags:            []types.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
			})
			require.NoError(t, err)

			out, err := client.ResyncIntegration(t.Context(), tt.in)
			if tt.wantErr != "" {
				assert.Equal(t, tt.wantErr, apiErrCode(t, err))

				return
			}
			require.NoError(t, err)
			assert.Equal(t, "zero-etl", aws.ToString(out.IntegrationName))
			assert.Equal(t, "active", aws.ToString((*string)(&out.Status)))
			assert.Len(t, out.Tags, 1)
		})
	}
}
