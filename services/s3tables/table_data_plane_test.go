package s3tables_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	s3tablessdk "github.com/aws/aws-sdk-go-v2/service/s3tables"
	s3tablestypes "github.com/aws/aws-sdk-go-v2/service/s3tables/types"
	"github.com/iskorotkov/avro/v2/ocf"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
	"github.com/blackbirdworks/gopherstack/services/s3tables"
)

func schemaMeta() s3tablestypes.TableMetadata {
	return &s3tablestypes.TableMetadataMemberIceberg{Value: s3tablestypes.IcebergMetadata{
		Schema: &s3tablestypes.IcebergSchema{Fields: []s3tablestypes.SchemaField{
			{Name: aws.String("id"), Type: aws.String("long"), Required: true},
			{Name: aws.String("name"), Type: aws.String("string")},
			{Name: aws.String("active"), Type: aws.String("boolean")},
		}},
	}}
}

type tableFixture struct {
	client     *s3tablessdk.Client
	handler    *s3tables.Handler
	bucketARN  string
	tableARN   string
	schemaless string
}

func newTableFixture(t *testing.T) *tableFixture {
	t.Helper()

	h := newRealClientHandler()
	client := newTestS3TablesClient(t, h)
	ctx := t.Context()

	b, err := client.CreateTableBucket(ctx, &s3tablessdk.CreateTableBucketInput{Name: aws.String("rows-bucket")})
	require.NoError(t, err)

	_, err = client.CreateNamespace(ctx, &s3tablessdk.CreateNamespaceInput{
		TableBucketARN: b.Arn, Namespace: []string{"ns"},
	})
	require.NoError(t, err)

	tbl, err := client.CreateTable(ctx, &s3tablessdk.CreateTableInput{
		TableBucketARN: b.Arn, Namespace: aws.String("ns"), Name: aws.String("events"),
		Format: s3tablestypes.OpenTableFormatIceberg, Metadata: schemaMeta(),
	})
	require.NoError(t, err)

	bare, err := client.CreateTable(ctx, &s3tablessdk.CreateTableInput{
		TableBucketARN: b.Arn, Namespace: aws.String("ns"), Name: aws.String("bare"),
		Format: s3tablestypes.OpenTableFormatIceberg,
	})
	require.NoError(t, err)

	return &tableFixture{
		client: client, handler: h, bucketARN: aws.ToString(b.Arn),
		tableARN: aws.ToString(tbl.TableARN), schemaless: aws.ToString(bare.TableARN),
	}
}

func avroPayload(t *testing.T, rows []map[string]any) []byte {
	t.Helper()

	schema := `{"type":"record","name":"row","fields":[` +
		`{"name":"id","type":"long"},{"name":"name","type":["null","string"]}]}`

	var buf bytes.Buffer

	enc, err := ocf.NewEncoder(schema, &buf)
	require.NoError(t, err)

	for _, r := range rows {
		require.NoError(t, enc.Encode(r))
	}

	require.NoError(t, enc.Close())

	return buf.Bytes()
}

func TestPutRowsAndGetChannel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		format   s3tablestypes.PayloadFormat
		payload  func(t *testing.T) []byte
		table    func(f *tableFixture) string
		channel  string
		wantErr  string
		wantRows int64
	}{
		{
			name: "json", format: s3tablestypes.PayloadFormatJson, wantRows: 2,
			payload: func(*testing.T) []byte {
				return []byte("{\"id\":1,\"name\":\"a\",\"active\":true}\n{\"id\":2}\n")
			},
		},
		{
			name: "avro", format: s3tablestypes.PayloadFormatAvro, wantRows: 2,
			payload: func(t *testing.T) []byte {
				t.Helper()

				return avroPayload(t, []map[string]any{
					{"id": int64(1), "name": "a"}, {"id": int64(2), "name": nil},
				})
			},
		},
		{
			name: "default_channel", format: s3tablestypes.PayloadFormatJson, wantRows: 1, channel: "default",
			payload: func(*testing.T) []byte { return []byte(`{"id":7}`) },
		},
		{
			name: "other_channel", format: s3tablestypes.PayloadFormatJson, channel: "other",
			wantErr: "BadRequestException", payload: func(*testing.T) []byte { return []byte(`{"id":1}`) },
		},
		{
			name: "unknown_column", format: s3tablestypes.PayloadFormatJson, wantErr: "BadRequestException",
			payload: func(*testing.T) []byte { return []byte(`{"id":1,"nope":2}`) },
		},
		{
			name: "missing_required", format: s3tablestypes.PayloadFormatJson, wantErr: "BadRequestException",
			payload: func(*testing.T) []byte { return []byte(`{"name":"a"}`) },
		},
		{
			name: "type_mismatch", format: s3tablestypes.PayloadFormatJson, wantErr: "BadRequestException",
			payload: func(*testing.T) []byte { return []byte(`{"id":"x"}`) },
		},
		{
			name: "not_json", format: s3tablestypes.PayloadFormatJson, wantErr: "BadRequestException",
			payload: func(*testing.T) []byte { return []byte(`[1,2]`) },
		},
		{
			name: "no_rows", format: s3tablestypes.PayloadFormatJson, wantErr: "BadRequestException",
			payload: func(*testing.T) []byte { return []byte("\n\n") },
		},
		{
			name: "no_schema", format: s3tablestypes.PayloadFormatJson, wantErr: "BadRequestException",
			table:   func(f *tableFixture) string { return f.schemaless },
			payload: func(*testing.T) []byte { return []byte(`{"id":1}`) },
		},
		{
			name:    "missing_table",
			format:  s3tablestypes.PayloadFormatJson,
			wantErr: "NotFoundException",
			table:   func(*tableFixture) string { return "arn:aws:s3tables:us-east-1:123456789012:bucket/x/table/ns/gone" },
			payload: func(*testing.T) []byte { return []byte(`{"id":1}`) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newTableFixture(t)
			ctx := t.Context()
			table := f.tableARN

			if tt.table != nil {
				table = tt.table(f)
			}

			in := &s3tablessdk.PutRowsInput{
				TableARN: aws.String(table), Payload: tt.payload(t), PayloadFormat: tt.format,
				ChecksumAlgorithm: s3tablestypes.ChecksumAlgorithmSha256,
			}
			if tt.channel != "" {
				in.ChannelId = aws.String(tt.channel)
			}

			out, err := f.client.PutRows(ctx, in)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantRows, aws.ToInt64(out.AcceptedRows))

			ch, err := f.client.GetChannel(ctx, &s3tablessdk.GetChannelInput{TableARN: aws.String(table)})
			require.NoError(t, err)
			assert.Equal(t, s3tablestypes.ChannelStateActive, ch.State)
			assert.Equal(t, tt.wantRows, aws.ToInt64(ch.ApproximateNumberOfBufferedRows))
		})
	}
}

func TestPutRowsChecksum(t *testing.T) {
	t.Parallel()

	body := []byte(`{"id":1}` + "\n")

	var sum [4]byte

	binary.BigEndian.PutUint32(sum[:], crc32.ChecksumIEEE(body))
	good := base64.StdEncoding.EncodeToString(sum[:])

	tests := []struct {
		headers    map[string]string
		name       string
		wantStatus int
	}{
		{name: "no_checksum", wantStatus: http.StatusBadRequest},
		{
			name:       "wrong_crc32",
			headers:    map[string]string{"X-Amz-Checksum-Crc32": "AAAAAA=="},
			wantStatus: http.StatusBadRequest,
		},
		{name: "correct_crc32", headers: map[string]string{"X-Amz-Checksum-Crc32": good}, wantStatus: http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newTableFixture(t)

			e := echo.New()
			registry := service.NewRegistry()
			require.NoError(t, registry.Register(f.handler))
			e.Use(service.NewServiceRouter(registry).RouteHandler())

			srv := httptest.NewServer(e)
			t.Cleanup(srv.Close)

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
				srv.URL+"/tables/rows?tableArn="+f.tableARN, bytes.NewReader(body))
			require.NoError(t, err)
			req.Header.Set("X-Amz-Payload-Format", "JSON")

			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}

			resp, err := srv.Client().Do(req)
			require.NoError(t, err)

			defer resp.Body.Close()

			assert.Equal(t, tt.wantStatus, resp.StatusCode)
		})
	}
}

func TestDisassociateTableReplication(t *testing.T) {
	t.Parallel()

	f := newTableFixture(t)
	ctx := t.Context()

	dst, err := f.client.CreateTableBucket(ctx, &s3tablessdk.CreateTableBucketInput{Name: aws.String("replica-bucket")})
	require.NoError(t, err)

	_, err = f.client.PutTableReplication(ctx, &s3tablessdk.PutTableReplicationInput{
		TableArn: aws.String(f.tableARN),
		Configuration: &s3tablestypes.TableReplicationConfiguration{
			Role: aws.String("arn:aws:iam::123456789012:role/repl"),
			Rules: []s3tablestypes.TableReplicationRule{{
				Destinations: []s3tablestypes.ReplicationDestination{{DestinationTableBucketARN: dst.Arn}},
			}},
		},
	})
	require.NoError(t, err)

	replica, err := f.client.GetTable(ctx, &s3tablessdk.GetTableInput{
		TableBucketARN: dst.Arn, Namespace: aws.String("ns"), Name: aws.String("events"),
	})
	require.NoError(t, err)
	require.NotNil(t, replica.ManagedTableInformation)
	assert.Equal(t, f.tableARN, aws.ToString(replica.ManagedTableInformation.ReplicationInformation.SourceTableARN))
	assert.NotEmpty(t, aws.ToString(replica.ManagedByService))

	status, err := f.client.GetTableReplicationStatus(ctx, &s3tablessdk.GetTableReplicationStatusInput{
		TableArn: aws.String(f.tableARN),
	})
	require.NoError(t, err)
	require.Len(t, status.Destinations, 1)
	assert.Equal(t, s3tablestypes.ReplicationStatusCompleted, status.Destinations[0].ReplicationStatus)
	assert.Equal(t, aws.ToString(replica.TableARN), aws.ToString(status.Destinations[0].DestinationTableArn))

	listed, err := f.client.ListTables(ctx, &s3tablessdk.ListTablesInput{TableBucketARN: dst.Arn})
	require.NoError(t, err)
	require.Len(t, listed.Tables, 1)
	assert.NotEmpty(t, aws.ToString(listed.Tables[0].ManagedByService))

	_, err = f.client.DisassociateTableReplication(ctx, &s3tablessdk.DisassociateTableReplicationInput{
		TableArn: replica.TableARN,
	})
	require.NoError(t, err)

	after, err := f.client.GetTable(ctx, &s3tablessdk.GetTableInput{TableArn: replica.TableARN})
	require.NoError(t, err)
	assert.Nil(t, after.ManagedTableInformation)
	assert.Nil(t, after.ManagedByService)

	status, err = f.client.GetTableReplicationStatus(ctx, &s3tablessdk.GetTableReplicationStatusInput{
		TableArn: aws.String(f.tableARN),
	})
	require.NoError(t, err)
	require.Len(t, status.Destinations, 1)
	assert.Equal(t, s3tablestypes.ReplicationStatusFailed, status.Destinations[0].ReplicationStatus)
	assert.NotEmpty(t, aws.ToString(status.Destinations[0].FailureMessage))

	for name, arn := range map[string]*string{
		"already_standalone": replica.TableARN,
		"source_table":       aws.String(f.tableARN),
	} {
		_, err = f.client.DisassociateTableReplication(
			ctx,
			&s3tablessdk.DisassociateTableReplicationInput{TableArn: arn},
		)
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), "ConflictException", name)
	}

	_, err = f.client.DisassociateTableReplication(ctx, &s3tablessdk.DisassociateTableReplicationInput{
		TableArn: aws.String("arn:aws:s3tables:us-east-1:123456789012:bucket/x/table/ns/gone"),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NotFoundException")
}
