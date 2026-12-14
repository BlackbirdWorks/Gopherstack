package rds_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	rdssdk "github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDescribeDBClusterGroup_Filters(t *testing.T) {
	t.Parallel()

	_, client := newRealClientBackendAndClient(t)
	for _, g := range []struct{ id, engine string }{
		{"grp-a", "aurora-mysql"}, {"grp-b", "aurora-postgresql"},
	} {
		_, err := client.CreateDBClusterGroup(t.Context(), &rdssdk.CreateDBClusterGroupInput{
			DBClusterGroupIdentifier: aws.String(g.id), Engine: aws.String(g.engine),
		})
		require.NoError(t, err)
		_, err = client.CreateDBClusterGroupSnapshot(t.Context(), &rdssdk.CreateDBClusterGroupSnapshotInput{
			DBClusterGroupIdentifier:         aws.String(g.id),
			DBClusterGroupSnapshotIdentifier: aws.String("snap-" + g.id),
		})
		require.NoError(t, err)
	}

	f := func(name string, vals ...string) []types.Filter {
		return []types.Filter{{Name: aws.String(name), Values: vals}}
	}

	tests := []struct {
		name    string
		op      string
		filters []types.Filter
		wantErr string
		want    []string
	}{
		{name: "groups by id", op: "groups", filters: f("db-cluster-group-id", "GRP-A"), want: []string{"grp-a"}},
		{name: "groups by engine", op: "groups", filters: f("engine", "aurora-postgresql"), want: []string{"grp-b"}},
		{
			name: "groups or values", op: "groups", filters: f("db-cluster-group-id", "grp-a", "grp-b"),
			want: []string{"grp-a", "grp-b"},
		},
		{name: "groups and filters", op: "groups", filters: append(f("engine", "aurora-mysql"),
			f("db-cluster-group-id", "grp-b")...)},
		{name: "groups no match", op: "groups", filters: f("status", "creating")},
		{name: "groups unknown name", op: "groups", filters: f("bogus", "x"), wantErr: "InvalidParameterValue"},
		{
			name: "snapshots by group", op: "snapshots", filters: f("db-cluster-group-id", "grp-b"),
			want: []string{"snap-grp-b"},
		},
		{
			name: "snapshots by id", op: "snapshots", filters: f("db-cluster-group-snapshot-id", "snap-grp-a"),
			want: []string{"snap-grp-a"},
		},
		{
			name: "snapshots by type", op: "snapshots", filters: f("snapshot-type", "manual"),
			want: []string{"snap-grp-a", "snap-grp-b"},
		},
		{name: "snapshots unknown name", op: "snapshots", filters: f("bogus", "x"), wantErr: "InvalidParameterValue"},
		{
			name: "backups by group", op: "backups", filters: f("db-cluster-group-id", "grp-a"),
			want: []string{"grp-a"},
		},
		{
			name: "backups by engine", op: "backups", filters: f("engine", "aurora-postgresql"),
			want: []string{"grp-b"},
		},
		{name: "backups unknown name", op: "backups", filters: f("bogus", "x"), wantErr: "InvalidParameterValue"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				got []string
				err error
			)
			switch tt.op {
			case "groups":
				var out *rdssdk.DescribeDBClusterGroupsOutput
				out, err = client.DescribeDBClusterGroups(t.Context(),
					&rdssdk.DescribeDBClusterGroupsInput{Filters: tt.filters})
				if err == nil {
					for _, g := range out.DBClusterGroups {
						got = append(got, aws.ToString(g.DBClusterGroupIdentifier))
					}
				}
			case "snapshots":
				var out *rdssdk.DescribeDBClusterGroupSnapshotsOutput
				out, err = client.DescribeDBClusterGroupSnapshots(t.Context(),
					&rdssdk.DescribeDBClusterGroupSnapshotsInput{Filters: tt.filters})
				if err == nil {
					for _, s := range out.DBClusterGroupSnapshots {
						got = append(got, aws.ToString(s.DBClusterGroupSnapshotIdentifier))
					}
				}
			default:
				var out *rdssdk.DescribeDBClusterGroupAutomatedBackupsOutput
				out, err = client.DescribeDBClusterGroupAutomatedBackups(t.Context(),
					&rdssdk.DescribeDBClusterGroupAutomatedBackupsInput{Filters: tt.filters})
				if err == nil {
					for _, b := range out.DBClusterGroupAutomatedBackups {
						got = append(got, aws.ToString(b.DBClusterGroupIdentifier))
					}
				}
			}

			if tt.wantErr != "" {
				assert.Equal(t, tt.wantErr, apiErrCode(t, err))

				return
			}
			require.NoError(t, err)
			assert.ElementsMatch(t, tt.want, got)
		})
	}
}
