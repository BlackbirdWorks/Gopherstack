package rds_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	rdssdk "github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/config"
	"github.com/blackbirdworks/gopherstack/services/rds"
)

func TestNewResourcesPersistAcrossRestore(t *testing.T) {
	t.Parallel()

	tests := []struct {
		seed  func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client)
		check func(t *testing.T, c *rdssdk.Client)
		name  string
	}{
		{
			name: "cluster group with member and backups",
			seed: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
				t.Helper()

				seedGroupCluster(t, backend, "c1")
				createGroup(t, c)
				_, err := c.AddDBClusterToDBClusterGroup(t.Context(), &rdssdk.AddDBClusterToDBClusterGroupInput{
					DBClusterGroupIdentifier: aws.String("grp-a"), DBClusterIdentifier: aws.String("c1"),
					DBClusterGroupUpgradeWave: aws.Int32(4),
				})
				require.NoError(t, err)
				_, err = c.CreateDBClusterGroupSnapshot(t.Context(), &rdssdk.CreateDBClusterGroupSnapshotInput{
					DBClusterGroupIdentifier: aws.String(
						"grp-a",
					),
					DBClusterGroupSnapshotIdentifier: aws.String("snap-1"),
				})
				require.NoError(t, err)
			},
			check: func(t *testing.T, c *rdssdk.Client) {
				t.Helper()

				g, err := c.DescribeDBClusterGroups(t.Context(), &rdssdk.DescribeDBClusterGroupsInput{})
				require.NoError(t, err)
				require.Len(t, g.DBClusterGroups, 1)
				assert.Len(t, g.DBClusterGroups[0].DBClusterGroupMembers, 1)

				s, err := c.DescribeDBClusterGroupSnapshots(t.Context(), &rdssdk.DescribeDBClusterGroupSnapshotsInput{})
				require.NoError(t, err)
				assert.Len(t, s.DBClusterGroupSnapshots, 1)

				m, err := c.DescribeDBClusterGroupAutomatedBackupMembers(t.Context(),
					&rdssdk.DescribeDBClusterGroupAutomatedBackupMembersInput{
						DBClusterGroupIdentifier: aws.String("grp-a"), RestoreToTime: aws.Time(time.Now()),
					})
				require.NoError(t, err)
				assert.Len(t, m.DBClusterGroupAutomatedBackupMembers, 1)

				cl, err := c.DescribeDBClusters(t.Context(), &rdssdk.DescribeDBClustersInput{
					DBClusterIdentifier: aws.String("c1"),
				})
				require.NoError(t, err)
				assert.EqualValues(t, 4, aws.ToInt32(cl.DBClusters[0].DBClusterGroupUpgradeWave))
			},
		},
		{
			name: "capacity reservation branch and data group",
			seed: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
				t.Helper()

				createReservation(t, c)
				seedPGCluster(t, backend, "pg1")
				_, err := c.CreateBranch(t.Context(), &rdssdk.CreateBranchInput{
					BranchName: aws.String("b1"), SourceDBClusterIdentifier: aws.String("pg1"),
				})
				require.NoError(t, err)
				_, err = c.CreateDataGroup(t.Context(), &rdssdk.CreateDataGroupInput{
					DBClusterIdentifier: aws.String("pg1"), DataGroupName: aws.String("sales"),
				})
				require.NoError(t, err)
			},
			check: func(t *testing.T, c *rdssdk.Client) {
				t.Helper()

				r, err := c.DescribeDBCapacityReservations(t.Context(), &rdssdk.DescribeDBCapacityReservationsInput{})
				require.NoError(t, err)
				require.Len(t, r.DBCapacityReservations, 1)
				assert.Equal(t, "res-a", aws.ToString(r.DBCapacityReservations[0].DBCapacityReservationName))

				b, err := c.DescribeBranches(t.Context(), &rdssdk.DescribeBranchesInput{})
				require.NoError(t, err)
				assert.Len(t, b.Branches, 1)

				d, err := c.DescribeDataGroups(t.Context(), &rdssdk.DescribeDataGroupsInput{
					Filters: []types.Filter{{Name: aws.String("datagroup-name"), Values: []string{"sales"}}},
				})
				require.NoError(t, err)
				assert.Len(t, d.DataGroups, 1)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			src, srcClient := newRealClientBackendAndClient(t)
			tt.seed(t, src, srcClient)
			data := src.Snapshot(t.Context())
			require.NotEmpty(t, data)

			dst := rds.NewInMemoryBackend("123456789012", config.DefaultRegion)
			t.Cleanup(dst.Close)
			require.NoError(t, dst.Restore(t.Context(), data))
			tt.check(t, newTestRDSClient(t, rds.NewHandler(dst)))
		})
	}
}
