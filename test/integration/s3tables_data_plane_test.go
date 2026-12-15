package integration_test

import (
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	gluesdk "github.com/aws/aws-sdk-go-v2/service/glue"
	gluetypes "github.com/aws/aws-sdk-go-v2/service/glue/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3tablesclientsdk "github.com/aws/aws-sdk-go-v2/service/s3tables"
	"github.com/aws/aws-sdk-go-v2/service/s3tables/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const integAccountID = "000000000000"

// TestIntegration_S3Tables_PutRowsAndReplicas drives PutRows, GetChannel and
// DisassociateTableReplication through the real SDK.
func TestIntegration_S3Tables_PutRowsAndReplicas(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createS3TablesClient(t)
	suffix := uuid.NewString()[:8]

	src, err := client.CreateTableBucket(ctx, &s3tablesclientsdk.CreateTableBucketInput{
		Name: aws.String("integ-rows-" + suffix),
	})
	require.NoError(t, err)

	dst, err := client.CreateTableBucket(ctx, &s3tablesclientsdk.CreateTableBucketInput{
		Name: aws.String("integ-rep-" + suffix),
	})
	require.NoError(t, err)

	t.Cleanup(func() {
		cleanupCtx, cancel := cleanupContext(t)
		defer cancel()

		for _, b := range []*string{src.Arn, dst.Arn} {
			tables, _ := client.ListTables(cleanupCtx, &s3tablesclientsdk.ListTablesInput{TableBucketARN: b})
			if tables != nil {
				for _, tb := range tables.Tables {
					_, _ = client.DeleteTable(cleanupCtx, &s3tablesclientsdk.DeleteTableInput{
						TableBucketARN: b, Namespace: aws.String("ns"), Name: tb.Name,
					})
				}
			}

			_, _ = client.DeleteNamespace(cleanupCtx, &s3tablesclientsdk.DeleteNamespaceInput{
				TableBucketARN: b, Namespace: aws.String("ns"),
			})
			_, _ = client.DeleteTableBucket(cleanupCtx, &s3tablesclientsdk.DeleteTableBucketInput{TableBucketARN: b})
		}
	})

	_, err = client.CreateNamespace(ctx, &s3tablesclientsdk.CreateNamespaceInput{
		TableBucketARN: src.Arn, Namespace: []string{"ns"},
	})
	require.NoError(t, err)

	table, err := client.CreateTable(ctx, &s3tablesclientsdk.CreateTableInput{
		TableBucketARN: src.Arn, Namespace: aws.String("ns"), Name: aws.String("events"),
		Format: types.OpenTableFormatIceberg,
		Metadata: &types.TableMetadataMemberIceberg{Value: types.IcebergMetadata{
			Schema: &types.IcebergSchema{Fields: []types.SchemaField{
				{Name: aws.String("id"), Type: aws.String("long"), Required: true},
				{Name: aws.String("name"), Type: aws.String("string")},
			}},
		}},
	})
	require.NoError(t, err)

	rows, err := client.PutRows(ctx, &s3tablesclientsdk.PutRowsInput{
		TableARN: table.TableARN, PayloadFormat: types.PayloadFormatJson,
		Payload: []byte("{\"id\":1,\"name\":\"a\"}\n{\"id\":2}\n"),
	})
	require.NoError(t, err)
	assert.EqualValues(t, 2, aws.ToInt64(rows.AcceptedRows))

	_, err = client.PutRows(ctx, &s3tablesclientsdk.PutRowsInput{
		TableARN: table.TableARN, PayloadFormat: types.PayloadFormatJson, Payload: []byte(`{"bogus":1}`),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "BadRequestException")

	ch, err := client.GetChannel(ctx, &s3tablesclientsdk.GetChannelInput{TableARN: table.TableARN})
	require.NoError(t, err)
	assert.Equal(t, types.ChannelStateActive, ch.State)
	assert.EqualValues(t, 2, aws.ToInt64(ch.ApproximateNumberOfBufferedRows))

	_, err = client.PutTableReplication(ctx, &s3tablesclientsdk.PutTableReplicationInput{
		TableArn: table.TableARN,
		Configuration: &types.TableReplicationConfiguration{
			Role: aws.String("arn:aws:iam::" + integAccountID + ":role/repl"),
			Rules: []types.TableReplicationRule{{
				Destinations: []types.ReplicationDestination{{DestinationTableBucketARN: dst.Arn}},
			}},
		},
	})
	require.NoError(t, err)

	replica, err := client.GetTable(ctx, &s3tablesclientsdk.GetTableInput{
		TableBucketARN: dst.Arn, Namespace: aws.String("ns"), Name: aws.String("events"),
	})
	require.NoError(t, err)
	require.NotNil(t, replica.ManagedTableInformation)

	_, err = client.DisassociateTableReplication(ctx, &s3tablesclientsdk.DisassociateTableReplicationInput{
		TableArn: replica.TableARN,
	})
	require.NoError(t, err)

	after, err := client.GetTable(ctx, &s3tablesclientsdk.GetTableInput{TableArn: replica.TableARN})
	require.NoError(t, err)
	assert.Nil(t, after.ManagedTableInformation)

	_, err = client.DisassociateTableReplication(ctx, &s3tablesclientsdk.DisassociateTableReplicationInput{
		TableArn: replica.TableARN,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ConflictException")
}

// TestIntegration_S3Tables_TableMigration migrates a Glue table through the real SDK.
func TestIntegration_S3Tables_TableMigration(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createS3TablesClient(t)
	glueClient := createGlueClient(t)
	s3Client := createS3Client(t)
	suffix := uuid.NewString()[:8]
	dataBucket := "integ-mig-data-" + suffix
	reportBucket := "integ-mig-rep-" + suffix
	db := "integ_mig_" + strings.ReplaceAll(suffix, "-", "_")

	for _, b := range []string{dataBucket, reportBucket} {
		_, err := s3Client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(b)})
		require.NoError(t, err)
	}

	_, err := s3Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(dataBucket), Key: aws.String("orders/part-0.parquet"), Body: strings.NewReader("x"),
	})
	require.NoError(t, err)

	_, err = glueClient.CreateDatabase(ctx, &gluesdk.CreateDatabaseInput{
		DatabaseInput: &gluetypes.DatabaseInput{Name: aws.String(db)},
	})
	require.NoError(t, err)

	_, err = glueClient.CreateTable(ctx, &gluesdk.CreateTableInput{
		DatabaseName: aws.String(db),
		TableInput: &gluetypes.TableInput{
			Name: aws.String("orders"),
			StorageDescriptor: &gluetypes.StorageDescriptor{
				Location:    aws.String("s3://" + dataBucket + "/orders"),
				InputFormat: aws.String("org.apache.hadoop.hive.ql.io.parquet.MapredParquetInputFormat"),
				Columns:     []gluetypes.Column{{Name: aws.String("id"), Type: aws.String("bigint")}},
			},
		},
	})
	require.NoError(t, err)

	tb, err := client.CreateTableBucket(ctx, &s3tablesclientsdk.CreateTableBucketInput{
		Name: aws.String("integ-migb-" + suffix),
	})
	require.NoError(t, err)

	_, err = client.CreateNamespace(ctx, &s3tablesclientsdk.CreateNamespaceInput{
		TableBucketARN: tb.Arn, Namespace: []string{"ns"},
	})
	require.NoError(t, err)

	started, err := client.StartTableMigration(ctx, &s3tablesclientsdk.StartTableMigrationInput{
		DestinationTable: &types.DestinationTable{
			TableBucketARN: tb.Arn, Namespace: aws.String("ns"), Name: aws.String("orders"),
		},
		MigrationOutput: &types.MigrationOutputConfiguration{Bucket: aws.String(reportBucket)},
		RoleARN:         aws.String("arn:aws:iam::" + integAccountID + ":role/migrate"),
		Source: &types.SourceConfigurationMemberGlueTable{Value: types.GlueTableSource{
			CatalogId: aws.String(integAccountID), DatabaseName: aws.String(db), TableName: aws.String("orders"),
		}},
		SourceType: types.MigrationSourceTypeGlueTable,
	})
	require.NoError(t, err)

	id := started.MigrationId

	require.Eventually(t, func() bool {
		got, gErr := client.GetTableMigration(ctx, &s3tablesclientsdk.GetTableMigrationInput{MigrationId: id})

		return gErr == nil && got.State == types.MigrationStateSucceeded
	}, 30*time.Second, 200*time.Millisecond)

	got, err := client.GetTableMigration(ctx, &s3tablesclientsdk.GetTableMigrationInput{MigrationId: id})
	require.NoError(t, err)
	assert.EqualValues(t, 1, aws.ToInt64(got.PlanningStats.ObjectsPlanned))

	reports, err := s3Client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: aws.String(reportBucket)})
	require.NoError(t, err)
	assert.NotEmpty(t, reports.Contents, "migration reports are written to the output bucket")

	list, err := client.ListTableMigrations(ctx, &s3tablesclientsdk.ListTableMigrationsInput{TableBucketARN: tb.Arn})
	require.NoError(t, err)
	require.Len(t, list.Migrations, 1)

	_, err = client.CompleteTableMigration(ctx, &s3tablesclientsdk.CompleteTableMigrationInput{TableARN: got.TableARN})
	require.NoError(t, err)

	_, err = client.UpdateTableMigration(ctx, &s3tablesclientsdk.UpdateTableMigrationInput{
		MigrationId: id, RequestedState: types.MigrationRequestedStateCancelled,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ConflictException")
}
