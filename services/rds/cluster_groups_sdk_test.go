package rds_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	rdssdk "github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/rds"
)

func seedGroupCluster(t *testing.T, backend *rds.InMemoryBackend, id string) {
	t.Helper()

	_, err := backend.CreateDBCluster(id, "aurora-mysql", "admin", "appdb", "", 3306, nil,
		rds.DBClusterOptions{EngineVersion: "8.0.mysql_aurora.3.04.0", BackupRetentionPeriod: 7})
	require.NoError(t, err)
	waitForClusterAvailable(t, backend, id)
}

func createGroup(t *testing.T, client *rdssdk.Client) *types.DBClusterGroup {
	t.Helper()

	out, err := client.CreateDBClusterGroup(t.Context(), &rdssdk.CreateDBClusterGroupInput{
		DBClusterGroupIdentifier: aws.String("grp-a"),
		Engine:                   aws.String("aurora-mysql"),
	})
	require.NoError(t, err)

	return out.DBClusterGroup
}

func TestDBClusterGroupLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, backend *rds.InMemoryBackend, client *rdssdk.Client)
		name string
	}{
		{name: "create and describe", run: func(t *testing.T, _ *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			out, err := c.CreateDBClusterGroup(t.Context(), &rdssdk.CreateDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"),
				Engine:                   aws.String("aurora-mysql"),
				BackupRetentionPeriod:    aws.Int32(5),
				CopyTagsToSnapshot:       aws.Bool(true),
				Tags:                     []types.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
			})
			require.NoError(t, err)
			g := out.DBClusterGroup
			assert.Equal(t, "available", string(g.Status))
			assert.EqualValues(t, 5, aws.ToInt32(g.BackupRetentionPeriod))
			assert.True(t, aws.ToBool(g.CopyTagsToSnapshot))
			assert.Contains(t, aws.ToString(g.DBClusterGroupArn), ":cluster-group:grp-a")
			assert.NotEmpty(t, aws.ToString(g.DBClusterGroupResourceId))
			assert.NotEmpty(t, aws.ToString(g.PreferredBackupWindow))
			assert.NotEmpty(t, aws.ToString(g.PreferredMaintenanceWindow))
			require.Len(t, g.TagList, 1)

			desc, err := c.DescribeDBClusterGroups(t.Context(), &rdssdk.DescribeDBClusterGroupsInput{})
			require.NoError(t, err)
			require.Len(t, desc.DBClusterGroups, 1)
			assert.Equal(t, "grp-a", aws.ToString(desc.DBClusterGroups[0].DBClusterGroupIdentifier))
		}},
		{name: "duplicate identifier", run: func(t *testing.T, _ *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			createGroup(t, c)
			_, err := c.CreateDBClusterGroup(t.Context(), &rdssdk.CreateDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("GRP-A"), Engine: aws.String("aurora-mysql"),
			})
			assert.Equal(t, "DBClusterGroupAlreadyExists", apiErrCode(t, err))
		}},
		{name: "unsupported engine", run: func(t *testing.T, _ *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			_, err := c.CreateDBClusterGroup(t.Context(), &rdssdk.CreateDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"), Engine: aws.String("mysql"),
			})
			assert.Equal(t, "InvalidParameterValue", apiErrCode(t, err))
		}},
		{name: "overlapping windows", run: func(t *testing.T, _ *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			_, err := c.CreateDBClusterGroup(t.Context(), &rdssdk.CreateDBClusterGroupInput{
				DBClusterGroupIdentifier:   aws.String("grp-a"),
				Engine:                     aws.String("aurora-mysql"),
				PreferredBackupWindow:      aws.String("05:00-06:00"),
				PreferredMaintenanceWindow: aws.String("mon:05:30-mon:06:30"),
			})
			assert.Equal(t, "InvalidParameterValue", apiErrCode(t, err))
		}},
		{
			name: "routing needs subnets and credentials",
			run: func(t *testing.T, _ *rds.InMemoryBackend, c *rdssdk.Client) {
				t.Helper()

				_, err := c.CreateDBClusterGroup(t.Context(), &rdssdk.CreateDBClusterGroupInput{
					DBClusterGroupIdentifier: aws.String("grp-a"),
					Engine:                   aws.String("aurora-mysql"),
					EnableRouting:            aws.Bool(true),
				})
				assert.Equal(t, "InvalidParameterCombination", apiErrCode(t, err))

				out, err := c.CreateDBClusterGroup(t.Context(), &rdssdk.CreateDBClusterGroupInput{
					DBClusterGroupIdentifier: aws.String("grp-b"),
					Engine:                   aws.String("aurora-mysql"),
					EnableRouting:            aws.Bool(true),
					AdminUsername:            aws.String("admin"),
					AdminUserPassword:        aws.String("password123"),
					RoutingEndpointConfiguration: &types.RoutingEndpointConfiguration{
						NetworkType:  types.EndpointNetworkType("IPV4"),
						VpcSubnetIds: []string{"subnet-1", "subnet-2"},
						Parameters:   map[string]string{"k": "v"},
					},
				})
				require.NoError(t, err)
				info := out.DBClusterGroup.RoutingEndpointConfigurationInfo
				require.NotNil(t, info)
				assert.True(t, aws.ToBool(out.DBClusterGroup.RoutingEnabled))
				assert.Equal(t, []string{"subnet-1", "subnet-2"}, info.VpcSubnetIds)
				assert.Equal(t, "v", info.Parameters["k"])
				assert.EqualValues(t, 3306, aws.ToInt32(info.Port))
			},
		},
		{name: "describe missing", run: func(t *testing.T, _ *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			_, err := c.DescribeDBClusterGroups(t.Context(), &rdssdk.DescribeDBClusterGroupsInput{
				DBClusterGroupIdentifier: aws.String("nope"),
			})
			assert.Equal(t, "DBClusterGroupNotFound", apiErrCode(t, err))
		}},
		{name: "modify and delete", run: func(t *testing.T, _ *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			createGroup(t, c)
			mod, err := c.ModifyDBClusterGroup(t.Context(), &rdssdk.ModifyDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"),
				BackupRetentionPeriod:    aws.Int32(10),
				DeletionProtection:       aws.Bool(true),
				EngineVersion:            aws.String("8.0.mysql_aurora.3.05.0"),
			})
			require.NoError(t, err)
			assert.EqualValues(t, 10, aws.ToInt32(mod.DBClusterGroup.BackupRetentionPeriod))
			require.NotNil(t, mod.DBClusterGroup.PendingModifiedValues)
			assert.Equal(
				t,
				"8.0.mysql_aurora.3.05.0",
				aws.ToString(mod.DBClusterGroup.PendingModifiedValues.EngineVersion),
			)

			_, err = c.DeleteDBClusterGroup(t.Context(), &rdssdk.DeleteDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"),
			})
			assert.Equal(t, "InvalidParameterCombination", apiErrCode(t, err))

			_, err = c.ModifyDBClusterGroup(t.Context(), &rdssdk.ModifyDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"), DeletionProtection: aws.Bool(false),
			})
			require.NoError(t, err)
			del, err := c.DeleteDBClusterGroup(t.Context(), &rdssdk.DeleteDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"),
			})
			require.NoError(t, err)
			assert.Equal(t, "deleting", string(del.DBClusterGroup.Status))

			_, err = c.DescribeDBClusterGroups(t.Context(), &rdssdk.DescribeDBClusterGroupsInput{
				DBClusterGroupIdentifier: aws.String("grp-a"),
			})
			assert.Equal(t, "DBClusterGroupNotFound", apiErrCode(t, err))
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend, client := newRealClientBackendAndClient(t)
			tt.run(t, backend, client)
		})
	}
}

func TestDBClusterGroupMembership(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, backend *rds.InMemoryBackend, client *rdssdk.Client)
		name string
	}{
		{name: "add and remove member", run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			seedGroupCluster(t, backend, "c1")
			createGroup(t, c)
			_, err := c.AddDBClusterToDBClusterGroup(t.Context(), &rdssdk.AddDBClusterToDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"), DBClusterIdentifier: aws.String("c1"),
				DBClusterGroupUpgradeWave: aws.Int32(3),
			})
			require.NoError(t, err)

			cl, err := c.DescribeDBClusters(t.Context(), &rdssdk.DescribeDBClustersInput{
				DBClusterIdentifier: aws.String("c1"),
			})
			require.NoError(t, err)
			assert.Equal(t, "grp-a", aws.ToString(cl.DBClusters[0].DBClusterGroupIdentifier))
			assert.EqualValues(t, 3, aws.ToInt32(cl.DBClusters[0].DBClusterGroupUpgradeWave))

			d, err := c.DescribeDBClusterGroups(t.Context(), &rdssdk.DescribeDBClusterGroupsInput{})
			require.NoError(t, err)
			require.Len(t, d.DBClusterGroups[0].DBClusterGroupMembers, 1)
			assert.NotEmpty(t, aws.ToString(d.DBClusterGroups[0].MinEngineVersion))

			_, err = c.DeleteDBClusterGroup(t.Context(), &rdssdk.DeleteDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"),
			})
			assert.Equal(t, "InvalidDBClusterGroupState", apiErrCode(t, err))

			_, err = c.RemoveDBClusterFromDBClusterGroup(t.Context(), &rdssdk.RemoveDBClusterFromDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"), DBClusterIdentifier: aws.String("c1"),
			})
			require.NoError(t, err)
			_, err = c.RemoveDBClusterFromDBClusterGroup(t.Context(), &rdssdk.RemoveDBClusterFromDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"), DBClusterIdentifier: aws.String("c1"),
			})
			assert.Equal(t, "InvalidDBClusterStateFault", apiErrCode(t, err))
		}},
		{name: "add rejects bad input", run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			seedGroupCluster(t, backend, "c1")
			createGroup(t, c)
			tests := []struct {
				in   *rdssdk.AddDBClusterToDBClusterGroupInput
				want string
			}{
				{&rdssdk.AddDBClusterToDBClusterGroupInput{
					DBClusterGroupIdentifier: aws.String("nope"), DBClusterIdentifier: aws.String("c1"),
				}, "DBClusterGroupNotFound"},
				{&rdssdk.AddDBClusterToDBClusterGroupInput{
					DBClusterGroupIdentifier: aws.String("grp-a"), DBClusterIdentifier: aws.String("nope"),
				}, "DBClusterNotFoundFault"},
				{&rdssdk.AddDBClusterToDBClusterGroupInput{
					DBClusterGroupIdentifier: aws.String("grp-a"), DBClusterIdentifier: aws.String("c1"),
					DBClusterGroupUpgradeWave: aws.Int32(11),
				}, "InvalidParameterValue"},
			}
			for _, tc := range tests {
				_, err := c.AddDBClusterToDBClusterGroup(t.Context(), tc.in)
				assert.Equal(t, tc.want, apiErrCode(t, err))
			}
		}},
		{name: "modify cluster wave", run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			seedGroupCluster(t, backend, "c1")
			_, err := c.ModifyDBCluster(t.Context(), &rdssdk.ModifyDBClusterInput{
				DBClusterIdentifier: aws.String("c1"), DBClusterGroupUpgradeWave: aws.Int32(2),
			})
			assert.Equal(t, "InvalidDBClusterStateFault", apiErrCode(t, err))

			createGroup(t, c)
			_, err = c.AddDBClusterToDBClusterGroup(t.Context(), &rdssdk.AddDBClusterToDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"), DBClusterIdentifier: aws.String("c1"),
			})
			require.NoError(t, err)
			out, err := c.ModifyDBCluster(t.Context(), &rdssdk.ModifyDBClusterInput{
				DBClusterIdentifier: aws.String("c1"), DBClusterGroupUpgradeWave: aws.Int32(2),
			})
			require.NoError(t, err)
			assert.EqualValues(t, 2, aws.ToInt32(out.DBCluster.DBClusterGroupUpgradeWave))
		}},
		{
			name: "retention cannot exceed members",
			run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
				t.Helper()

				seedGroupCluster(t, backend, "c1")
				createGroup(t, c)
				_, err := c.AddDBClusterToDBClusterGroup(t.Context(), &rdssdk.AddDBClusterToDBClusterGroupInput{
					DBClusterGroupIdentifier: aws.String("grp-a"), DBClusterIdentifier: aws.String("c1"),
				})
				require.NoError(t, err)
				_, err = c.ModifyDBClusterGroup(t.Context(), &rdssdk.ModifyDBClusterGroupInput{
					DBClusterGroupIdentifier: aws.String("grp-a"), BackupRetentionPeriod: aws.Int32(30),
				})
				assert.Equal(t, "InvalidParameterCombination", apiErrCode(t, err))
			},
		},
		{
			name: "deleting member cluster leaves group",
			run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
				t.Helper()

				seedGroupCluster(t, backend, "c1")
				createGroup(t, c)
				_, err := c.AddDBClusterToDBClusterGroup(t.Context(), &rdssdk.AddDBClusterToDBClusterGroupInput{
					DBClusterGroupIdentifier: aws.String("grp-a"), DBClusterIdentifier: aws.String("c1"),
				})
				require.NoError(t, err)
				_, err = c.DeleteDBCluster(t.Context(), &rdssdk.DeleteDBClusterInput{
					DBClusterIdentifier: aws.String("c1"), SkipFinalSnapshot: aws.Bool(true),
				})
				require.NoError(t, err)
				d, err := c.DescribeDBClusterGroups(t.Context(), &rdssdk.DescribeDBClusterGroupsInput{})
				require.NoError(t, err)
				assert.Empty(t, d.DBClusterGroups[0].DBClusterGroupMembers)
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

func TestDBClusterGroupSnapshotsAndBackups(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, backend *rds.InMemoryBackend, client *rdssdk.Client)
		name string
	}{
		{name: "snapshot lifecycle", run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			seedGroupCluster(t, backend, "c1")
			createGroup(t, c)
			_, err := c.AddDBClusterToDBClusterGroup(t.Context(), &rdssdk.AddDBClusterToDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"), DBClusterIdentifier: aws.String("c1"),
			})
			require.NoError(t, err)

			out, err := c.CreateDBClusterGroupSnapshot(t.Context(), &rdssdk.CreateDBClusterGroupSnapshotInput{
				DBClusterGroupIdentifier:         aws.String("grp-a"),
				DBClusterGroupSnapshotIdentifier: aws.String("snap-1"),
				Tags:                             []types.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
			})
			require.NoError(t, err)
			s := out.DBClusterGroupSnapshot
			assert.Equal(t, "manual", string(s.SnapshotType))
			assert.Equal(t, "available", string(s.Status))
			require.Len(t, s.DBClusterGroupMemberSnapshots, 1)
			assert.Equal(t, "c1", aws.ToString(s.DBClusterGroupMemberSnapshots[0].DBClusterIdentifier))
			require.Len(t, s.TagList, 1)

			_, err = c.CreateDBClusterGroupSnapshot(t.Context(), &rdssdk.CreateDBClusterGroupSnapshotInput{
				DBClusterGroupIdentifier:         aws.String("grp-a"),
				DBClusterGroupSnapshotIdentifier: aws.String("snap-1"),
			})
			assert.Equal(t, "DBClusterGroupSnapshotAlreadyExists", apiErrCode(t, err))

			d, err := c.DescribeDBClusterGroupSnapshots(t.Context(), &rdssdk.DescribeDBClusterGroupSnapshotsInput{
				DBClusterGroupIdentifier: aws.String("grp-a"), SnapshotType: types.DBClusterGroupSnapshotType("manual"),
			})
			require.NoError(t, err)
			require.Len(t, d.DBClusterGroupSnapshots, 1)

			_, err = c.DescribeDBClusterGroupSnapshots(t.Context(), &rdssdk.DescribeDBClusterGroupSnapshotsInput{
				SnapshotType: types.DBClusterGroupSnapshotType("bogus"),
			})
			assert.Equal(t, "InvalidParameterValue", apiErrCode(t, err))

			del, err := c.DeleteDBClusterGroupSnapshot(t.Context(), &rdssdk.DeleteDBClusterGroupSnapshotInput{
				DBClusterGroupSnapshotIdentifier: aws.String("snap-1"),
			})
			require.NoError(t, err)
			assert.Equal(t, "deleting", string(del.DBClusterGroupSnapshot.Status))
			_, err = c.DeleteDBClusterGroupSnapshot(t.Context(), &rdssdk.DeleteDBClusterGroupSnapshotInput{
				DBClusterGroupSnapshotIdentifier: aws.String("snap-1"),
			})
			assert.Equal(t, "DBClusterGroupSnapshotNotFound", apiErrCode(t, err))

			snaps, err := c.DescribeDBClusterSnapshots(t.Context(), &rdssdk.DescribeDBClusterSnapshotsInput{})
			require.NoError(t, err)
			assert.Empty(t, snaps.DBClusterSnapshots)
		}},
		{name: "restore from snapshot", run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			seedGroupCluster(t, backend, "c1")
			g := createGroup(t, c)
			_, err := c.AddDBClusterToDBClusterGroup(t.Context(), &rdssdk.AddDBClusterToDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"), DBClusterIdentifier: aws.String("c1"),
			})
			require.NoError(t, err)
			_, err = c.CreateDBClusterGroupSnapshot(t.Context(), &rdssdk.CreateDBClusterGroupSnapshotInput{
				DBClusterGroupIdentifier:         aws.String("grp-a"),
				DBClusterGroupSnapshotIdentifier: aws.String("snap-1"),
			})
			require.NoError(t, err)
			require.NotEmpty(t, aws.ToString(g.DBClusterGroupResourceId))

			out, err := c.RestoreDBClusterGroupFromSnapshot(t.Context(), &rdssdk.RestoreDBClusterGroupFromSnapshotInput{
				DBClusterGroupIdentifier:         aws.String("grp-restored"),
				DBClusterGroupSnapshotIdentifier: aws.String("snap-1"),
				DeletionProtection:               aws.Bool(false),
				MemberClusterProvisioningConfiguration: &types.MemberClusterProvisioningConfiguration{
					DeletionProtection: aws.Bool(true),
				},
			})
			require.NoError(t, err)
			require.Len(t, out.DBClusterGroup.DBClusterGroupMembers, 1)
			assert.Equal(t, "available", string(out.DBClusterGroup.Status))

			cl, err := c.DescribeDBClusters(t.Context(), &rdssdk.DescribeDBClustersInput{})
			require.NoError(t, err)
			restored := 0
			for _, cluster := range cl.DBClusters {
				if aws.ToString(cluster.DBClusterGroupIdentifier) == "grp-restored" {
					restored++
					assert.True(t, aws.ToBool(cluster.DeletionProtection))
					assert.Contains(t, aws.ToString(cluster.DBClusterIdentifier), "c1-")
				}
			}
			assert.Equal(t, 1, restored)

			_, err = c.RestoreDBClusterGroupFromSnapshot(t.Context(), &rdssdk.RestoreDBClusterGroupFromSnapshotInput{
				DBClusterGroupIdentifier:         aws.String("grp-restored"),
				DBClusterGroupSnapshotIdentifier: aws.String("snap-1"),
			})
			assert.Equal(t, "DBClusterGroupAlreadyExists", apiErrCode(t, err))
			_, err = c.RestoreDBClusterGroupFromSnapshot(t.Context(), &rdssdk.RestoreDBClusterGroupFromSnapshotInput{
				DBClusterGroupIdentifier:         aws.String("grp-other"),
				DBClusterGroupSnapshotIdentifier: aws.String("missing"),
			})
			assert.Equal(t, "DBClusterGroupSnapshotNotFound", apiErrCode(t, err))
		}},
		{
			name: "point in time restore and backups",
			run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
				t.Helper()

				seedGroupCluster(t, backend, "c1")
				g := createGroup(t, c)
				rid := aws.ToString(g.DBClusterGroupResourceId)
				_, err := c.AddDBClusterToDBClusterGroup(t.Context(), &rdssdk.AddDBClusterToDBClusterGroupInput{
					DBClusterGroupIdentifier: aws.String("grp-a"), DBClusterIdentifier: aws.String("c1"),
				})
				require.NoError(t, err)

				bk, err := c.DescribeDBClusterGroupAutomatedBackups(t.Context(),
					&rdssdk.DescribeDBClusterGroupAutomatedBackupsInput{DBClusterGroupIdentifier: aws.String("grp-a")})
				require.NoError(t, err)
				require.Len(t, bk.DBClusterGroupAutomatedBackups, 1)
				assert.Equal(t, "active", string(bk.DBClusterGroupAutomatedBackups[0].Status))
				require.NotNil(t, bk.DBClusterGroupAutomatedBackups[0].RestoreWindow)

				mem, err := c.DescribeDBClusterGroupAutomatedBackupMembers(t.Context(),
					&rdssdk.DescribeDBClusterGroupAutomatedBackupMembersInput{
						DBClusterGroupIdentifier: aws.String("grp-a"), RestoreToTime: aws.Time(time.Now()),
					})
				require.NoError(t, err)
				require.Len(t, mem.DBClusterGroupAutomatedBackupMembers, 1)
				assert.Equal(t, "c1", aws.ToString(mem.DBClusterGroupAutomatedBackupMembers[0].DBClusterIdentifier))

				_, err = c.DescribeDBClusterGroupAutomatedBackupMembers(
					t.Context(),
					&rdssdk.DescribeDBClusterGroupAutomatedBackupMembersInput{
						DBClusterGroupIdentifier: aws.String("grp-a"),
					},
				)
				require.Error(t, err)

				_, err = c.RestoreDBClusterGroupToPointInTime(
					t.Context(),
					&rdssdk.RestoreDBClusterGroupToPointInTimeInput{
						DBClusterGroupIdentifier:       aws.String("grp-pitr"),
						SourceDBClusterGroupIdentifier: aws.String("grp-a"),
					},
				)
				assert.Equal(t, "InvalidParameterCombination", apiErrCode(t, err))

				out, err := c.RestoreDBClusterGroupToPointInTime(
					t.Context(),
					&rdssdk.RestoreDBClusterGroupToPointInTimeInput{
						DBClusterGroupIdentifier:       aws.String("grp-pitr"),
						SourceDBClusterGroupIdentifier: aws.String("grp-a"),
						UseLatestRestorableTime:        aws.Bool(true),
					},
				)
				require.NoError(t, err)
				require.Len(t, out.DBClusterGroup.DBClusterGroupMembers, 1)

				_, err = c.DeleteDBClusterGroupAutomatedBackup(
					t.Context(),
					&rdssdk.DeleteDBClusterGroupAutomatedBackupInput{
						DBClusterGroupResourceId: aws.String(rid),
					},
				)
				assert.Equal(t, "InvalidDBClusterGroupAutomatedBackupState", apiErrCode(t, err))
			},
		},
		{name: "retained backups after delete", run: func(t *testing.T, _ *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			g := createGroup(t, c)
			rid := aws.ToString(g.DBClusterGroupResourceId)
			_, err := c.DeleteDBClusterGroup(t.Context(), &rdssdk.DeleteDBClusterGroupInput{
				DBClusterGroupIdentifier: aws.String("grp-a"), DeleteAutomatedBackups: aws.Bool(false),
			})
			require.NoError(t, err)

			bk, err := c.DescribeDBClusterGroupAutomatedBackups(t.Context(),
				&rdssdk.DescribeDBClusterGroupAutomatedBackupsInput{DBClusterGroupResourceId: aws.String(rid)})
			require.NoError(t, err)
			require.Len(t, bk.DBClusterGroupAutomatedBackups, 1)
			assert.Equal(t, "retained", string(bk.DBClusterGroupAutomatedBackups[0].Status))

			del, err := c.DeleteDBClusterGroupAutomatedBackup(
				t.Context(),
				&rdssdk.DeleteDBClusterGroupAutomatedBackupInput{
					DBClusterGroupResourceId: aws.String(rid),
				},
			)
			require.NoError(t, err)
			assert.Equal(t, "deleting", string(del.DBClusterGroupAutomatedBackup.Status))
			_, err = c.DescribeDBClusterGroupAutomatedBackups(t.Context(),
				&rdssdk.DescribeDBClusterGroupAutomatedBackupsInput{DBClusterGroupResourceId: aws.String(rid)})
			assert.Equal(t, "DBClusterGroupAutomatedBackupNotFound", apiErrCode(t, err))
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend, client := newRealClientBackendAndClient(t)
			tt.run(t, backend, client)
		})
	}
}
