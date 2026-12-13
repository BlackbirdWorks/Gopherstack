package timestreaminfluxdb_test

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/timestreaminfluxdb"
	"github.com/aws/aws-sdk-go-v2/service/timestreaminfluxdb/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/httpclient"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/services/timestreaminfluxdb"
)

func group(count int32, itype types.DbInstanceType, modes ...types.InstanceMode) types.NodeGroup {
	return types.NodeGroup{Count: aws.Int32(count), InstanceType: itype, InstanceModes: modes}
}

func topology(groups ...types.NodeGroup) types.DeploymentConfiguration {
	return &types.DeploymentConfigurationMemberInfluxDBv3Enterprise{
		Value: types.InfluxDBv3EnterpriseDeploymentConfiguration{NodeGroups: groups},
	}
}

func enterpriseInput(d types.DeploymentConfiguration) *sdk.CreateDbClusterInput {
	in := clusterInput("lakehouse")
	in.DbInstanceType = ""
	in.DeploymentConfiguration = d

	return in
}

func nodeGroupsOf(t *testing.T, d types.DeploymentConfiguration) []types.NodeGroup {
	t.Helper()

	m, ok := d.(*types.DeploymentConfigurationMemberInfluxDBv3Enterprise)
	require.True(t, ok, "deploymentConfiguration is %T", d)

	return m.Value.NodeGroups
}

func rawCall(t *testing.T, f *fixture, op, body string) (int, map[string]any) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, f.url+"/", bytes.NewReader([]byte(body)))
	require.NoError(t, err)

	req.Header.Set("X-Amz-Target", "AmazonTimestreamInfluxDB."+op)
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")

	resp, err := httpclient.New(10 * time.Second).Do(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	var got map[string]any

	require.NoError(t, json.UnmarshalRead(resp.Body, &got, jsonx.V1()))

	return resp.StatusCode, got
}

func TestEnterpriseDeploymentConfiguration(t *testing.T) {
	t.Parallel()

	med, large := types.DbInstanceTypeDbInfluxMedium, types.DbInstanceTypeDbInfluxLarge
	ing, qry, cmp := types.InstanceModeIngest, types.InstanceModeQuery, types.InstanceModeCompact
	proc := types.InstanceModeProcess

	tests := []struct {
		deploy   types.DeploymentConfiguration
		name     string
		wantCode string
		nodes    int
	}{
		{
			name: "mixed groups", nodes: 6,
			deploy: topology(group(2, med, ing), group(3, large, qry, proc), group(1, large, cmp)),
		},
		{name: "minimal", nodes: 2, deploy: topology(group(1, med, ing), group(1, med, cmp))},
		{name: "combined modes", nodes: 1, deploy: topology(group(1, med, ing, qry, cmp, proc))},
		{
			name: "no compact node", wantCode: "ValidationException",
			deploy: topology(group(1, med, ing), group(1, med, qry)),
		},
		{
			name: "two compact nodes", wantCode: "ValidationException",
			deploy: topology(group(1, med, ing), group(2, med, cmp)),
		},
		{name: "no ingest node", wantCode: "ValidationException", deploy: topology(group(1, med, cmp))},
		{
			name: "five ingest nodes", wantCode: "ValidationException",
			deploy: topology(group(5, med, ing), group(1, med, cmp)),
		},
		{
			name: "fifteen query nodes", wantCode: "ValidationException",
			deploy: topology(group(1, med, ing), group(1, med, cmp), group(13, med, qry), group(2, med, qry)),
		},
		{name: "zero count", wantCode: "ValidationException", deploy: topology(group(0, med, ing), group(1, med, cmp))},
		{
			name: "count above thirteen", wantCode: "ValidationException",
			deploy: topology(group(14, med, qry), group(1, med, ing, cmp)),
		},
		{
			name: "duplicate modes", wantCode: "ValidationException",
			deploy: topology(group(1, med, ing, ing, cmp)),
		},
		{
			name: "replica mode", wantCode: "ValidationException",
			deploy: topology(group(1, med, types.InstanceModeReplica, ing, cmp)),
		},
		{
			name: "unknown instance type", wantCode: "ValidationException",
			deploy: topology(group(1, "db.influx.tiny", ing, cmp)),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)

			out, err := f.client.CreateDbCluster(t.Context(), enterpriseInput(tc.deploy))
			if tc.wantCode != "" {
				assert.Equal(t, tc.wantCode, apiCode(err))

				return
			}

			require.NoError(t, err)
			f.settle()

			c, err := f.client.GetDbCluster(t.Context(), &sdk.GetDbClusterInput{DbClusterId: out.DbClusterId})
			require.NoError(t, err)
			assert.Equal(t, types.EngineTypeInfluxdbV3Enterprise, c.EngineType)
			assert.Equal(t, types.ClusterStatusAvailable, c.Status)
			assert.Equal(t, int32(8181), aws.ToInt32(c.Port))
			assert.Equal(t, nodeGroupsOf(t, tc.deploy), nodeGroupsOf(t, c.DeploymentConfiguration))

			members, err := f.client.ListDbInstancesForCluster(
				t.Context(), &sdk.ListDbInstancesForClusterInput{DbClusterId: out.DbClusterId},
			)
			require.NoError(t, err)
			assert.Len(t, members.Items, tc.nodes)

			_, raw := rawCall(t, f, "GetDbCluster", `{"dbClusterId":"`+aws.ToString(out.DbClusterId)+`"}`)
			assert.NotContains(t, raw, "clusterConfiguration")
			assert.Contains(t, raw, "deploymentConfiguration")
		})
	}
}

func TestEnterpriseNodesCarryTheirGroup(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	med, large := types.DbInstanceTypeDbInfluxMedium, types.DbInstanceTypeDbInfluxLarge

	out, err := f.client.CreateDbCluster(t.Context(), enterpriseInput(topology(
		group(1, med, types.InstanceModeIngest),
		group(1, large, types.InstanceModeQuery, types.InstanceModeCompact),
	)))
	require.NoError(t, err)
	f.settle()

	members, err := f.client.ListDbInstancesForCluster(
		t.Context(), &sdk.ListDbInstancesForClusterInput{DbClusterId: out.DbClusterId},
	)
	require.NoError(t, err)
	require.Len(t, members.Items, 2)

	assert.Equal(t, med, members.Items[0].DbInstanceType)
	assert.Equal(t, []types.InstanceMode{types.InstanceModeIngest}, members.Items[0].InstanceModes)
	assert.Equal(t, large, members.Items[1].DbInstanceType)
	assert.Equal(
		t,
		[]types.InstanceMode{types.InstanceModeQuery, types.InstanceModeCompact},
		members.Items[1].InstanceModes,
	)
}

func TestEnterpriseDeploymentUpdate(t *testing.T) {
	t.Parallel()

	med, large := types.DbInstanceTypeDbInfluxMedium, types.DbInstanceTypeDbInfluxLarge
	ing, qry, cmp := types.InstanceModeIngest, types.InstanceModeQuery, types.InstanceModeCompact
	start := topology(group(1, med, ing), group(1, med, cmp))

	tests := []struct {
		update   *sdk.UpdateDbClusterInput
		name     string
		wantCode string
		nodes    int
	}{
		{
			name: "scale out",
			update: &sdk.UpdateDbClusterInput{DeploymentConfiguration: topology(
				group(2, large, ing), group(3, large, qry), group(1, med, cmp),
			)},
			nodes: 6,
		},
		{
			name:   "scale in",
			update: &sdk.UpdateDbClusterInput{DeploymentConfiguration: topology(group(1, med, ing, cmp))},
			nodes:  1,
		},
		{
			name: "invalid topology", wantCode: "ValidationException",
			update: &sdk.UpdateDbClusterInput{DeploymentConfiguration: topology(group(1, med, ing))},
		},
		{
			name: "both type and topology", wantCode: "ValidationException",
			update: &sdk.UpdateDbClusterInput{
				DbInstanceType: large, DeploymentConfiguration: topology(group(1, med, ing, cmp)),
			},
		},
		{name: "instance type only", update: &sdk.UpdateDbClusterInput{DbInstanceType: large}, nodes: 2},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)

			out, err := f.client.CreateDbCluster(t.Context(), enterpriseInput(start))
			require.NoError(t, err)
			f.settle()

			tc.update.DbClusterId = out.DbClusterId

			res, err := f.client.UpdateDbCluster(t.Context(), tc.update)
			if tc.wantCode != "" {
				assert.Equal(t, tc.wantCode, apiCode(err))

				return
			}

			require.NoError(t, err)
			assert.NotEqual(t, types.ClusterStatusAvailable, res.DbClusterStatus)
			f.settle()

			c, err := f.client.GetDbCluster(t.Context(), &sdk.GetDbClusterInput{DbClusterId: out.DbClusterId})
			require.NoError(t, err)
			assert.Equal(t, types.ClusterStatusAvailable, c.Status)

			total := int32(0)
			for _, g := range nodeGroupsOf(t, c.DeploymentConfiguration) {
				total += aws.ToInt32(g.Count)

				if tc.update.DbInstanceType != "" {
					assert.Equal(t, tc.update.DbInstanceType, g.InstanceType)
				}
			}

			assert.Equal(t, int32(tc.nodes), total)

			members, err := f.client.ListDbInstancesForCluster(
				t.Context(), &sdk.ListDbInstancesForClusterInput{DbClusterId: out.DbClusterId},
			)
			require.NoError(t, err)
			assert.Len(t, members.Items, tc.nodes)
		})
	}
}

func TestDeploymentUpdateNeedsEnterpriseCluster(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	id := f.cluster(t, "legacy")

	_, err := f.client.UpdateDbCluster(t.Context(), &sdk.UpdateDbClusterInput{
		DbClusterId: aws.String(id),
		DeploymentConfiguration: topology(
			group(1, types.DbInstanceTypeDbInfluxMedium, types.InstanceModeIngest, types.InstanceModeCompact),
		),
	})
	assert.Equal(t, "ValidationException", apiCode(err))
}

func TestEnterpriseBackupAndRestore(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	want := topology(
		group(2, types.DbInstanceTypeDbInfluxMedium, types.InstanceModeIngest),
		group(1, types.DbInstanceTypeDbInfluxLarge, types.InstanceModeQuery, types.InstanceModeCompact),
	)

	out, err := f.client.CreateDbCluster(t.Context(), enterpriseInput(want))
	require.NoError(t, err)
	f.settle()

	bk, err := f.client.CreateDbBackup(
		t.Context(), &sdk.CreateDbBackupInput{DbResourceId: out.DbClusterId, Name: aws.String("lake-snap")},
	)
	require.NoError(t, err)
	assert.Equal(t, nodeGroupsOf(t, want), nodeGroupsOf(t, bk.DeploymentConfiguration))
	f.settle()

	got, err := f.client.GetDbBackup(t.Context(), &sdk.GetDbBackupInput{Identifier: bk.Id})
	require.NoError(t, err)
	assert.Equal(t, nodeGroupsOf(t, want), nodeGroupsOf(t, got.DeploymentConfiguration))

	res, err := f.client.RestoreFromDbBackup(
		t.Context(), &sdk.RestoreFromDbBackupInput{DbBackupId: bk.Id, Name: aws.String("lake-copy")},
	)
	require.NoError(t, err)
	f.settle()

	c, err := f.client.GetDbCluster(t.Context(), &sdk.GetDbClusterInput{DbClusterId: res.RestoredDbResourceId})
	require.NoError(t, err)
	assert.Equal(t, types.EngineTypeInfluxdbV3Enterprise, c.EngineType)
	assert.Equal(t, nodeGroupsOf(t, want), nodeGroupsOf(t, c.DeploymentConfiguration))

	members, err := f.client.ListDbInstancesForCluster(
		t.Context(), &sdk.ListDbInstancesForClusterInput{DbClusterId: res.RestoredDbResourceId},
	)
	require.NoError(t, err)
	assert.Len(t, members.Items, 3)
}

func TestEnterpriseSnapshotRoundTrip(t *testing.T) {
	t.Parallel()

	src := newFixture(t)
	want := topology(
		group(1, types.DbInstanceTypeDbInfluxMedium, types.InstanceModeIngest),
		group(1, types.DbInstanceTypeDbInfluxMedium, types.InstanceModeCompact),
	)

	out, err := src.client.CreateDbCluster(t.Context(), enterpriseInput(want))
	require.NoError(t, err)
	src.settle()

	data := src.backend.Snapshot(t.Context())
	require.NotEmpty(t, data)

	dst := newFixtureFromBackend(
		t, timestreaminfluxdb.NewInMemoryBackend(testAccount, "us-east-1"), &fakeClock{t: src.clock.now()},
	)
	t.Cleanup(dst.backend.Close)
	require.NoError(t, dst.backend.Restore(t.Context(), data))

	c, err := dst.client.GetDbCluster(t.Context(), &sdk.GetDbClusterInput{DbClusterId: out.DbClusterId})
	require.NoError(t, err)
	assert.Equal(t, nodeGroupsOf(t, want), nodeGroupsOf(t, c.DeploymentConfiguration))
}

func TestDeprecatedClusterConfigurationStillReturned(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	id := f.cluster(t, "legacy")

	_, cluster := rawCall(t, f, "GetDbCluster", `{"dbClusterId":"`+id+`"}`)
	assert.Equal(t, map[string]any{
		"dedicatedCompactor": false, "ingestQueryInstances": float64(1), "queryOnlyInstances": float64(2),
	}, cluster["clusterConfiguration"])
	assert.NotContains(t, cluster, "deploymentConfiguration")

	_, backup := rawCall(t, f, "CreateDbBackup", `{"dbResourceId":"`+id+`","name":"legacy-snap"}`)
	assert.Contains(t, backup, "clusterConfiguration")
	assert.NotContains(t, backup, "deploymentConfiguration")
}

func TestDeploymentUnionMustHoldOneKnownMember(t *testing.T) {
	t.Parallel()

	const base = `"password":"Passw0rdPassw0rd","vpcSubnetIds":["subnet-aaa111"],"vpcSecurityGroupIds":["sg-bbb222"],`

	member := `"InfluxDBv3Enterprise":{"nodeGroups":[{"count":1,"instanceType":"db.influx.medium",` +
		`"instanceModes":["INGEST","COMPACT"]}]}`

	tests := []struct {
		name       string
		union      string
		wantStatus int
	}{
		{name: "one member", union: `{` + member + `}`, wantStatus: http.StatusOK},
		{name: "empty union", union: `{}`, wantStatus: http.StatusBadRequest},
		{name: "unknown member", union: `{"InfluxDBv9":{}}`, wantStatus: http.StatusBadRequest},
		{name: "two members", union: `{` + member + `,"Other":{}}`, wantStatus: http.StatusBadRequest},
		{
			name:       "empty groups",
			union:      `{"InfluxDBv3Enterprise":{"nodeGroups":[]}}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "no modes",
			union:      `{"InfluxDBv3Enterprise":{"nodeGroups":[{"count":1,"instanceType":"db.influx.medium"}]}}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "missing count",
			union: `{"InfluxDBv3Enterprise":{"nodeGroups":[` +
				`{"instanceType":"db.influx.medium","instanceModes":["INGEST"]}]}}`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)

			status, _ := rawCall(t, f, "CreateDbCluster",
				`{"name":"raw-cluster",`+base+`"deploymentConfiguration":`+tc.union+`}`)
			assert.Equal(t, tc.wantStatus, status)
		})
	}
}
