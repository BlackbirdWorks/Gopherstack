package integration_test

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/data/aztables"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

func TestIntegration_AzureTable_SelectIsLiteral(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	svc := createAzureTableServiceClient(t)
	ctx := t.Context()
	name := "sel" + stripDashes(uuid.NewString()[:8])

	_, err := svc.CreateTable(ctx, name, nil)
	require.NoError(t, err)

	c := svc.NewClient(name)
	_, err = c.AddEntity(ctx, []byte(`{"PartitionKey":"p","RowKey":"r","Val":"x"}`), nil)
	require.NoError(t, err)

	pg, err := c.NewListEntitiesPager(&aztables.ListEntitiesOptions{Select: new("Val")}).NextPage(ctx)
	require.NoError(t, err)
	require.Len(t, pg.Entities, 1)

	var got map[string]any
	require.NoError(t, json.Unmarshal(pg.Entities[0], &got, jsonx.V1()))
	assert.Contains(t, got, "Val")
	assert.NotContains(t, got, "PartitionKey")
	assert.NotContains(t, got, "RowKey")
}

func TestIntegration_AzureTable_ListTablesFilter(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	svc := createAzureTableServiceClient(t)
	ctx := t.Context()
	prefix := "flt" + stripDashes(uuid.NewString()[:8])

	for _, suffix := range []string{"a", "b"} {
		_, err := svc.CreateTable(ctx, prefix+suffix, nil)
		require.NoError(t, err)
	}

	pg, err := svc.NewListTablesPager(&aztables.ListTablesOptions{
		Filter: new("TableName eq '" + prefix + "b'"),
	}).NextPage(ctx)
	require.NoError(t, err)
	require.Len(t, pg.Tables, 1)
	assert.Equal(t, prefix+"b", *pg.Tables[0].Name)
}

func TestIntegration_AzureTable_ServicePropertiesAndStats(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	svc := createAzureTableServiceClient(t)
	ctx := t.Context()

	stats, err := svc.GetStatistics(ctx, nil)
	require.NoError(t, err)
	assert.Equal(t, aztables.GeoReplicationStatusLive, *stats.GeoReplication.Status)

	_, err = svc.SetProperties(ctx, aztables.ServiceProperties{
		Cors: []*aztables.CorsRule{{
			AllowedOrigins: new("*"), AllowedMethods: new("GET"), AllowedHeaders: new("*"),
			ExposedHeaders: new("*"), MaxAgeInSeconds: new(int32(10)),
		}},
	}, nil)
	require.NoError(t, err)

	props, err := svc.GetProperties(ctx, nil)
	require.NoError(t, err)
	require.Len(t, props.Cors, 1)
}

func stripDashes(s string) string { return strings.ReplaceAll(s, "-", "") }
