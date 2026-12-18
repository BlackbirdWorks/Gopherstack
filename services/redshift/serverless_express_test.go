package redshift_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	redshiftserverlesssdk "github.com/aws/aws-sdk-go-v2/service/redshiftserverless"
	"github.com/aws/aws-sdk-go-v2/service/redshiftserverless/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/redshift"
)

const (
	expressTarget = "arn:aws:redshift-serverless:" + rtTestRegion + ":000000000000:workgroup/express/express-default"
	expressRole   = "arn:aws:iam::000000000000:role/analyst"
)

func newExpressClient(t *testing.T) *redshiftserverlesssdk.Client {
	t.Helper()

	return newTestServerlessClient(
		t,
		redshift.NewServerlessHandler(redshift.NewInMemoryBackend("000000000000", rtTestRegion)),
	)
}

func expressParams(t *testing.T, c *types.ExpressConfiguration) map[string]string {
	t.Helper()

	out := map[string]string{}
	for _, p := range c.ConfigParameters {
		out[aws.ToString(p.ParameterKey)] = aws.ToString(p.ParameterValue)
	}

	return out
}

func smithyCode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func TestExpressConfigurationGetAndUpdate(t *testing.T) {
	t.Parallel()

	client := newExpressClient(t)
	ctx := t.Context()

	got, err := client.GetExpressConfiguration(ctx, &redshiftserverlesssdk.GetExpressConfigurationInput{})
	require.NoError(t, err)

	cfg := got.ExpressConfiguration
	assert.Equal(t, "express-default", aws.ToString(cfg.WorkgroupName))
	assert.Equal(t, expressTarget, aws.ToString(cfg.WorkgroupArn))
	assert.Equal(t, "dev", aws.ToString(cfg.DbName))
	assert.EqualValues(t, 5439, aws.ToInt32(cfg.Endpoint.Port))
	assert.Equal(
		t,
		"express-default.express."+rtTestRegion+".redshift-serverless.amazonaws.com",
		aws.ToString(cfg.Endpoint.Address),
	)
	assert.Nil(t, cfg.MaxCapacity)
	assert.Equal(t, "14400", expressParams(t, cfg)["max_query_execution_time"])

	upd, err := client.UpdateExpressConfiguration(ctx, &redshiftserverlesssdk.UpdateExpressConfigurationInput{
		ConfigParameters: []types.ConfigParameter{
			{ParameterKey: aws.String("query_group"), ParameterValue: aws.String("etl")},
			{ParameterKey: aws.String("max_scan_row_count"), ParameterValue: aws.String("5000")},
		},
	})
	require.NoError(t, err)

	params := expressParams(t, upd.ExpressConfiguration)
	assert.Equal(t, "etl", params["query_group"])
	assert.Equal(t, "5000", params["max_scan_row_count"])
	assert.Equal(t, "ISO, MDY", params["datestyle"])

	upd, err = client.UpdateExpressConfiguration(ctx, &redshiftserverlesssdk.UpdateExpressConfigurationInput{
		ConfigParameters: []types.ConfigParameter{
			{ParameterKey: aws.String("max_scan_row_count"), ParameterValue: aws.String("-1")},
			{ParameterKey: aws.String("max_query_execution_time"), ParameterValue: aws.String("-1")},
		},
	})
	require.NoError(t, err)

	params = expressParams(t, upd.ExpressConfiguration)
	assert.NotContains(t, params, "max_scan_row_count")
	assert.NotContains(t, params, "max_query_execution_time")
	assert.Equal(t, "etl", params["query_group"])

	upd, err = client.UpdateExpressConfiguration(
		ctx,
		&redshiftserverlesssdk.UpdateExpressConfigurationInput{MaxCapacity: aws.Int32(128)},
	)
	require.NoError(t, err)
	assert.EqualValues(t, 128, aws.ToInt32(upd.ExpressConfiguration.MaxCapacity))

	upd, err = client.UpdateExpressConfiguration(
		ctx,
		&redshiftserverlesssdk.UpdateExpressConfigurationInput{MaxCapacity: aws.Int32(-1)},
	)
	require.NoError(t, err)
	assert.Nil(t, upd.ExpressConfiguration.MaxCapacity)
}

func TestExpressConfigurationLogging(t *testing.T) {
	t.Parallel()

	client := newExpressClient(t)
	ctx := t.Context()

	cw, err := client.UpdateExpressConfiguration(ctx, &redshiftserverlesssdk.UpdateExpressConfigurationInput{
		LoggingConfiguration: &types.LoggingConfiguration{
			LogDestinationType: types.LogDestinationTypeCloudwatch,
			LogExports:         []types.LogExport{types.LogExportUserLog},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, []types.LogExport{types.LogExportUserLog}, cw.ExpressConfiguration.LoggingConfiguration.LogExports)
	assert.Nil(t, cw.ExpressConfiguration.LoggingConfiguration.S3TablePublishStatus)

	enable, err := client.UpdateExpressConfiguration(ctx, &redshiftserverlesssdk.UpdateExpressConfigurationInput{
		LoggingConfiguration: &types.LoggingConfiguration{
			LogDestinationType: types.LogDestinationTypeS3table,
			S3TableNames:       []string{"sys_query_history", "sys_connection_log"},
		},
	})
	require.NoError(t, err)

	status := enable.ExpressConfiguration.LoggingConfiguration.S3TablePublishStatus
	require.NotNil(t, status)
	assert.Equal(t, []string{"sys_connection_log", "sys_query_history"}, status.S3Tables)
	assert.Equal(t, types.ExpressS3TableGranularityWorkgroup, status.S3TableGranularity)
	assert.False(t, aws.ToBool(status.EnabledAll))

	disable, err := client.UpdateExpressConfiguration(ctx, &redshiftserverlesssdk.UpdateExpressConfigurationInput{
		LoggingConfiguration: &types.LoggingConfiguration{
			LogDestinationType: types.LogDestinationTypeS3table,
			S3TableAction:      types.S3TableActionDisable,
			S3TableNames:       []string{"sys_query_history"},
		},
	})
	require.NoError(t, err)
	assert.Equal(
		t,
		[]string{"sys_connection_log"},
		disable.ExpressConfiguration.LoggingConfiguration.S3TablePublishStatus.S3Tables,
	)

	all, err := client.UpdateExpressConfiguration(ctx, &redshiftserverlesssdk.UpdateExpressConfigurationInput{
		LoggingConfiguration: &types.LoggingConfiguration{LogDestinationType: types.LogDestinationTypeS3table},
	})
	require.NoError(t, err)
	assert.True(t, aws.ToBool(all.ExpressConfiguration.LoggingConfiguration.S3TablePublishStatus.EnabledAll))
}

func TestExpressConfigurationUpdateErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   *redshiftserverlesssdk.UpdateExpressConfigurationInput
		name string
	}{
		{name: "nothing", in: &redshiftserverlesssdk.UpdateExpressConfigurationInput{}},
		{name: "two fields", in: &redshiftserverlesssdk.UpdateExpressConfigurationInput{
			MaxCapacity: aws.Int32(64),
			ConfigParameters: []types.ConfigParameter{
				{ParameterKey: aws.String("query_group"), ParameterValue: aws.String("x")},
			},
		}},
		{name: "capacity step", in: &redshiftserverlesssdk.UpdateExpressConfigurationInput{MaxCapacity: aws.Int32(70)}},
		{name: "capacity low", in: &redshiftserverlesssdk.UpdateExpressConfigurationInput{MaxCapacity: aws.Int32(8)}},
		{name: "unsupported param", in: &redshiftserverlesssdk.UpdateExpressConfigurationInput{
			ConfigParameters: []types.ConfigParameter{
				{ParameterKey: aws.String("require_ssl"), ParameterValue: aws.String("true")},
			},
		}},
		{name: "rule range", in: &redshiftserverlesssdk.UpdateExpressConfigurationInput{
			ConfigParameters: []types.ConfigParameter{
				{ParameterKey: aws.String("max_io_skew"), ParameterValue: aws.String("100")},
			},
		}},
		{name: "bad bool", in: &redshiftserverlesssdk.UpdateExpressConfigurationInput{
			ConfigParameters: []types.ConfigParameter{
				{ParameterKey: aws.String("use_fips_ssl"), ParameterValue: aws.String("maybe")},
			},
		}},
		{name: "cloudwatch needs exports", in: &redshiftserverlesssdk.UpdateExpressConfigurationInput{
			LoggingConfiguration: &types.LoggingConfiguration{LogDestinationType: types.LogDestinationTypeCloudwatch},
		}},
		{name: "s3table with exports", in: &redshiftserverlesssdk.UpdateExpressConfigurationInput{
			LoggingConfiguration: &types.LoggingConfiguration{
				LogDestinationType: types.LogDestinationTypeS3table,
				LogExports:         []types.LogExport{types.LogExportUserLog},
			},
		}},
		{name: "bad table name", in: &redshiftserverlesssdk.UpdateExpressConfigurationInput{
			LoggingConfiguration: &types.LoggingConfiguration{
				LogDestinationType: types.LogDestinationTypeS3table, S3TableNames: []string{"orders"},
			},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := newExpressClient(t).UpdateExpressConfiguration(t.Context(), tt.in)
			require.Error(t, err)
			assert.Equal(t, "ValidationException", smithyCode(t, err))
		})
	}
}

func iamPrincipal(arn string) types.PrincipalInput {
	return &types.PrincipalInputMemberIam{Value: types.IamPrincipalInput{Arn: aws.String(arn)}}
}

func principalOut(t *testing.T, p types.PrincipalOutput) (string, string) {
	t.Helper()

	iam, ok := p.(*types.PrincipalOutputMemberIam)
	require.True(t, ok)

	return aws.ToString(iam.Value.Arn), aws.ToString(iam.Value.ResolvedUniqueId)
}

func TestRoleAssociationLifecycle(t *testing.T) {
	t.Parallel()

	client := newExpressClient(t)
	ctx := t.Context()

	created, err := client.CreateRoleAssociation(ctx, &redshiftserverlesssdk.CreateRoleAssociationInput{
		Principal: iamPrincipal(expressRole), RoleType: aws.String("sys:monitor"), TargetArn: aws.String(expressTarget),
	})
	require.NoError(t, err)

	arn, id := principalOut(t, created.Principal)
	assert.Equal(t, expressRole, arn)
	assert.True(t, len(id) > 4 && id[:4] == "AROA")

	again, err := client.CreateRoleAssociation(ctx, &redshiftserverlesssdk.CreateRoleAssociationInput{
		Principal: iamPrincipal(expressRole), RoleType: aws.String("sys:monitor"), TargetArn: aws.String(expressTarget),
	})
	require.NoError(t, err)

	_, id2 := principalOut(t, again.Principal)
	assert.Equal(t, id, id2)

	_, err = client.CreateRoleAssociation(ctx, &redshiftserverlesssdk.CreateRoleAssociationInput{
		Principal: iamPrincipal(
			"arn:aws:iam::000000000000:user/bob",
		),
		RoleType:  aws.String("sys:dba"),
		TargetArn: aws.String(expressTarget),
	})
	require.NoError(t, err)

	all, err := client.ListRoleAssociations(
		ctx,
		&redshiftserverlesssdk.ListRoleAssociationsInput{TargetArn: aws.String(expressTarget)},
	)
	require.NoError(t, err)
	require.Len(t, all.RoleAssociations, 2)
	assert.Equal(t, "sys:dba", aws.ToString(all.RoleAssociations[0].RoleType))
	assert.Equal(t, expressTarget, aws.ToString(all.TargetArn))

	one, err := client.ListRoleAssociations(ctx, &redshiftserverlesssdk.ListRoleAssociationsInput{
		TargetArn: aws.String(expressTarget), RoleType: aws.String("sys:monitor"),
	})
	require.NoError(t, err)
	require.Len(t, one.RoleAssociations, 1)
	require.Len(t, one.RoleAssociations[0].Principals, 1)

	deleted, err := client.DeleteRoleAssociation(ctx, &redshiftserverlesssdk.DeleteRoleAssociationInput{
		Principal: iamPrincipal(expressRole), RoleType: aws.String("sys:monitor"), TargetArn: aws.String(expressTarget),
	})
	require.NoError(t, err)

	_, delID := principalOut(t, deleted.Principal)
	assert.Equal(t, id, delID)

	deleted, err = client.DeleteRoleAssociation(ctx, &redshiftserverlesssdk.DeleteRoleAssociationInput{
		Principal: iamPrincipal(expressRole), RoleType: aws.String("sys:monitor"), TargetArn: aws.String(expressTarget),
	})
	require.NoError(t, err)

	_, delID = principalOut(t, deleted.Principal)
	assert.Empty(t, delID)

	empty, err := client.ListRoleAssociations(ctx, &redshiftserverlesssdk.ListRoleAssociationsInput{
		TargetArn: aws.String(expressTarget), RoleType: aws.String("sys:monitor"),
	})
	require.NoError(t, err)
	assert.Empty(t, empty.RoleAssociations)
}

func TestRoleAssociationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		principal string
		roleType  string
		target    string
		code      string
	}{
		{"bad role type", expressRole, "sys:nope", expressTarget, "ValidationException"},
		{
			"bad target",
			expressRole,
			"sys:dba",
			"arn:aws:redshift-serverless:" + rtTestRegion + ":000000000000:workgroup/other",
			"ValidationException",
		},
		{"other account", "arn:aws:iam::111111111111:role/x", "sys:dba", expressTarget, "ValidationException"},
		{"not iam", "arn:aws:s3:::bucket", "sys:dba", expressTarget, "ValidationException"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := newExpressClient(
				t,
			).CreateRoleAssociation(t.Context(), &redshiftserverlesssdk.CreateRoleAssociationInput{
				Principal: iamPrincipal(
					tt.principal,
				),
				RoleType:  aws.String(tt.roleType),
				TargetArn: aws.String(tt.target),
			})
			require.Error(t, err)
			assert.Equal(t, tt.code, smithyCode(t, err))
		})
	}

	t.Run("quota", func(t *testing.T) {
		t.Parallel()

		client := newExpressClient(t)

		for i := range 10 {
			_, err := client.CreateRoleAssociation(t.Context(), &redshiftserverlesssdk.CreateRoleAssociationInput{
				Principal: iamPrincipal("arn:aws:iam::000000000000:role/r" + string(rune('a'+i))),
				RoleType:  aws.String("sys:dba"), TargetArn: aws.String(expressTarget),
			})
			require.NoError(t, err)
		}

		_, err := client.CreateRoleAssociation(t.Context(), &redshiftserverlesssdk.CreateRoleAssociationInput{
			Principal: iamPrincipal(expressRole), RoleType: aws.String("sys:dba"), TargetArn: aws.String(expressTarget),
		})
		require.Error(t, err)
		assert.Equal(t, "ServiceQuotaExceededException", smithyCode(t, err))
	})
}

func TestExpressStatePersists(t *testing.T) {
	t.Parallel()

	backend := redshift.NewInMemoryBackend("000000000000", rtTestRegion)
	client := newTestServerlessClient(t, redshift.NewServerlessHandler(backend))

	_, err := client.UpdateExpressConfiguration(
		t.Context(),
		&redshiftserverlesssdk.UpdateExpressConfigurationInput{MaxCapacity: aws.Int32(256)},
	)
	require.NoError(t, err)

	_, err = client.CreateRoleAssociation(t.Context(), &redshiftserverlesssdk.CreateRoleAssociationInput{
		Principal: iamPrincipal(
			expressRole,
		),
		RoleType:  aws.String("sys:operator"),
		TargetArn: aws.String(expressTarget),
	})
	require.NoError(t, err)

	data := backend.Snapshot(t.Context())

	restored := redshift.NewInMemoryBackend("000000000000", rtTestRegion)
	require.NoError(t, restored.Restore(t.Context(), data))

	rc := newTestServerlessClient(t, redshift.NewServerlessHandler(restored))

	got, err := rc.GetExpressConfiguration(t.Context(), &redshiftserverlesssdk.GetExpressConfigurationInput{})
	require.NoError(t, err)
	assert.EqualValues(t, 256, aws.ToInt32(got.ExpressConfiguration.MaxCapacity))

	list, err := rc.ListRoleAssociations(
		t.Context(),
		&redshiftserverlesssdk.ListRoleAssociationsInput{TargetArn: aws.String(expressTarget)},
	)
	require.NoError(t, err)
	assert.Len(t, list.RoleAssociations, 1)
}
