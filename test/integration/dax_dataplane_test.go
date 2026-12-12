package integration_test

// aws-dax-go is built on aws-sdk-go v1, so its v1 imports below are deliberate;
// aws-dax-go-v2 is driven alongside it.

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	daxv2 "github.com/aws/aws-dax-go-v2/dax"
	daxgo "github.com/aws/aws-dax-go/dax"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	daxsdk "github.com/aws/aws-sdk-go-v2/service/dax"
	daxtypes "github.com/aws/aws-sdk-go-v2/service/dax/types"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	v1creds "github.com/aws/aws-sdk-go/aws/credentials"     //nolint:staticcheck // SA1019: aws-dax-go is v1-only.
	v1dynamodb "github.com/aws/aws-sdk-go/service/dynamodb" //nolint:staticcheck // SA1019: aws-dax-go is v1-only.
	"github.com/aws/smithy-go"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newIntegDaxDataClient(t *testing.T) *daxgo.Dax {
	t.Helper()

	addr := daxDataPlaneAddr

	cfg := daxgo.DefaultConfig()
	cfg.HostPorts = []string{addr}
	cfg.Region = "us-east-1"
	cfg.Credentials = v1creds.NewStaticCredentials("test", "test", "")
	cfg.RequestTimeout = 10 * time.Second
	cfg.WriteRetries = 0
	// Endpoint discovery advertises the container-internal 127.0.0.1:8111,
	// unreachable under a random host-port mapping, so route every dial to the mapped address.
	cfg.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer

		return d.DialContext(ctx, network, strings.TrimPrefix(addr, "dax://"))
	}
	cfg.ReadRetries = 0

	client, err := daxgo.New(cfg)
	require.NoError(t, err, "daxgo.New")
	t.Cleanup(func() { _ = client.Close() })

	return client
}

func daxStr(v string) *v1dynamodb.AttributeValue { return &v1dynamodb.AttributeValue{S: aws.String(v)} }

func daxKey(sk string) map[string]*v1dynamodb.AttributeValue {
	return map[string]*v1dynamodb.AttributeValue{"pk": daxStr("p"), "sk": daxStr(sk)}
}

// TestIntegration_DAX_DataPlane drives DynamoDB through the real aws-dax-go
// client against the container's data-plane listener. It is not parallel:
// aws-dax-go's expression parser cache is not goroutine-safe.
func TestIntegration_DAX_DataPlane(t *testing.T) {
	dumpContainerLogsOnFailure(t)

	if daxDataPlaneAddr == "" {
		t.Skip("DAX data-plane port not mapped")
	}

	ctx := t.Context()
	suffix := uuid.NewString()
	table := "dax-dp-" + suffix
	clusterName := "dax-dp-" + suffix[:8]
	ddbClient := createDynamoDBClient(t)
	ctrl := createDAXClient(t)

	_, err := ddbClient.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName: aws.String(table),
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: types.KeyTypeHash},
			{AttributeName: aws.String("sk"), KeyType: types.KeyTypeRange},
		},
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: aws.String("sk"), AttributeType: types.ScalarAttributeTypeS},
		},
		BillingMode: types.BillingModePayPerRequest,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		cctx, cancel := cleanupContext(t)
		defer cancel()

		_, _ = ddbClient.DeleteTable(cctx, &dynamodb.DeleteTableInput{TableName: aws.String(table)})
	})
	waitForDDBTableActive(t, ddbClient, table)

	_, err = ddbClient.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(table),
		Item: map[string]types.AttributeValue{
			"pk":      &types.AttributeValueMemberS{Value: "p"},
			"sk":      &types.AttributeValueMemberS{Value: "ddb"},
			"version": &types.AttributeValueMemberS{Value: "9007199254740993"},
			"ids":     &types.AttributeValueMemberSS{Value: []string{"a", "b"}},
		},
	})
	require.NoError(t, err)

	_, err = ctrl.CreateCluster(ctx, &daxsdk.CreateClusterInput{
		ClusterName:       aws.String(clusterName),
		NodeType:          aws.String("dax.t3.small"),
		ReplicationFactor: 1,
		IamRoleArn:        aws.String("arn:aws:iam::000000000000:role/dax-role"),
	})
	require.NoError(t, err, "CreateCluster")
	t.Cleanup(func() {
		cctx, cancel := cleanupContext(t)
		defer cancel()

		_, _ = ctrl.DeleteCluster(cctx, &daxsdk.DeleteClusterInput{ClusterName: aws.String(clusterName)})
	})

	var discovery string

	require.Eventually(t, func() bool {
		out, descErr := ctrl.DescribeClusters(ctx, &daxsdk.DescribeClustersInput{
			ClusterNames: []string{clusterName},
		})
		if descErr != nil || len(out.Clusters) != 1 {
			return false
		}

		c := out.Clusters[0]
		if aws.ToString(c.Status) != "available" || c.ClusterDiscoveryEndpoint == nil {
			return false
		}

		discovery = aws.ToString(c.ClusterDiscoveryEndpoint.Address)

		return true
	}, 30*time.Second, 100*time.Millisecond, "cluster should become available")
	require.NotEmpty(t, discovery)

	// The advertised discovery endpoint is a synthetic hostname, not dialable from the host.
	dax := newIntegDaxDataClient(t)
	getDDB := func(sk string) map[string]types.AttributeValue {
		out, getErr := ddbClient.GetItem(ctx, &dynamodb.GetItemInput{
			TableName: aws.String(table),
			Key: map[string]types.AttributeValue{
				"pk": &types.AttributeValueMemberS{Value: "p"},
				"sk": &types.AttributeValueMemberS{Value: sk},
			},
			ConsistentRead: aws.Bool(true),
		})
		require.NoError(t, getErr)

		return out.Item
	}

	t.Run("get_item_written_via_dynamodb", func(t *testing.T) {
		out, getErr := dax.GetItem(&v1dynamodb.GetItemInput{TableName: aws.String(table), Key: daxKey("ddb")})
		require.NoError(t, getErr)
		require.NotNil(t, out.Item["version"])
		assert.Equal(t, "9007199254740993", aws.ToString(out.Item["version"].S))
	})

	t.Run("put_item_via_dax_visible_in_dynamodb", func(t *testing.T) {
		item := daxKey("dax")
		item["from"] = daxStr("dax")
		_, putErr := dax.PutItem(&v1dynamodb.PutItemInput{TableName: aws.String(table), Item: item})
		require.NoError(t, putErr)

		got := getDDB("dax")
		require.Contains(t, got, "from")
		assert.Equal(t, "dax", got["from"].(*types.AttributeValueMemberS).Value)
	})

	t.Run("query_and_scan", func(t *testing.T) {
		q, qErr := dax.Query(&v1dynamodb.QueryInput{
			TableName:                 aws.String(table),
			KeyConditionExpression:    aws.String("pk = :p"),
			ExpressionAttributeValues: map[string]*v1dynamodb.AttributeValue{":p": daxStr("p")},
		})
		require.NoError(t, qErr)
		assert.Len(t, q.Items, 2)

		s, sErr := dax.Scan(&v1dynamodb.ScanInput{TableName: aws.String(table)})
		require.NoError(t, sErr)
		assert.Len(t, s.Items, 2)
	})

	t.Run("update_add_on_string_attribute_fails", func(t *testing.T) {
		_, upErr := dax.UpdateItem(&v1dynamodb.UpdateItemInput{
			TableName:                aws.String(table),
			Key:                      daxKey("ddb"),
			UpdateExpression:         aws.String("ADD #v :one"),
			ExpressionAttributeNames: map[string]*string{"#v": aws.String("version")},
			ExpressionAttributeValues: map[string]*v1dynamodb.AttributeValue{
				":one": {N: aws.String("1")},
			},
		})
		require.Error(t, upErr)
		assert.Contains(t, upErr.Error(), "ValidationException")
		assert.Contains(t, upErr.Error(), "An operand in the update expression has an incorrect data type")

		got := getDDB("ddb")
		assert.Equal(t, "9007199254740993", got["version"].(*types.AttributeValueMemberS).Value)
	})

	t.Run("transact_write_cancellation_reasons", func(t *testing.T) {
		var tce *v1dynamodb.TransactionCanceledException

		_, txErr := dax.TransactWriteItems(&v1dynamodb.TransactWriteItemsInput{
			TransactItems: []*v1dynamodb.TransactWriteItem{
				{ConditionCheck: &v1dynamodb.ConditionCheck{
					TableName:           aws.String(table),
					Key:                 daxKey("ddb"),
					ConditionExpression: aws.String("attribute_not_exists(pk)"),
				}},
				{Put: &v1dynamodb.Put{TableName: aws.String(table), Item: daxKey("txn-new")}},
			},
		})
		require.ErrorAs(t, txErr, &tce)
		require.Len(t, tce.CancellationReasons, 2)
		assert.Equal(t, "ConditionalCheckFailed", aws.ToString(tce.CancellationReasons[0].Code))
		assert.Equal(t, "None", aws.ToString(tce.CancellationReasons[1].Code))
		assert.Empty(t, getDDB("txn-new"))

		_, txErr = dax.TransactWriteItems(&v1dynamodb.TransactWriteItemsInput{
			TransactItems: []*v1dynamodb.TransactWriteItem{{Update: &v1dynamodb.Update{
				TableName:                aws.String(table),
				Key:                      daxKey("ddb"),
				UpdateExpression:         aws.String("ADD #v :one"),
				ExpressionAttributeNames: map[string]*string{"#v": aws.String("version")},
				ExpressionAttributeValues: map[string]*v1dynamodb.AttributeValue{
					":one": {N: aws.String("1")},
				},
			}}},
		})
		require.ErrorAs(t, txErr, &tce)
		require.Len(t, tce.CancellationReasons, 1)
		assert.Equal(t, "ValidationError", aws.ToString(tce.CancellationReasons[0].Code))
		assert.Equal(t, "An operand in the update expression has an incorrect data type",
			aws.ToString(tce.CancellationReasons[0].Message))
		assert.Equal(t, "9007199254740993", getDDB("ddb")["version"].(*types.AttributeValueMemberS).Value)
	})

	t.Run("update_delete_all_set_members", func(t *testing.T) {
		_, upErr := dax.UpdateItem(&v1dynamodb.UpdateItemInput{
			TableName:        aws.String(table),
			Key:              daxKey("ddb"),
			UpdateExpression: aws.String("DELETE ids :ids"),
			ExpressionAttributeValues: map[string]*v1dynamodb.AttributeValue{
				":ids": {SS: []*string{aws.String("a"), aws.String("b")}},
			},
		})
		require.NoError(t, upErr)

		got := getDDB("ddb")
		assert.NotContains(t, got, "ids")
		assert.Contains(t, got, "version")
	})

	t.Run("delete_item_via_dax", func(t *testing.T) {
		_, delErr := dax.DeleteItem(&v1dynamodb.DeleteItemInput{TableName: aws.String(table), Key: daxKey("dax")})
		require.NoError(t, delErr)
		assert.Empty(t, getDDB("dax"))
	})
}

// newIntegDaxV2Client builds an aws-dax-go-v2 client the way a user would: seeded with the mapped host:port.
// Discovery advertises the container-internal address, so every dial is routed to the mapped one.
func newIntegDaxV2Client(t *testing.T) *daxv2.Dax {
	t.Helper()

	addr := strings.TrimPrefix(daxDataPlaneAddr, "dax://")

	cfg := daxv2.NewConfig(aws.Config{
		Region:      "us-east-1",
		Credentials: credentials.NewStaticCredentialsProvider("test", "test", ""),
	}, daxDataPlaneAddr)
	cfg.RequestTimeout = 10 * time.Second
	cfg.WriteRetries = 0
	cfg.ReadRetries = 0
	cfg.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer

		return d.DialContext(ctx, network, addr)
	}

	client, err := daxv2.New(cfg)
	require.NoError(t, err, "daxv2.New")
	t.Cleanup(func() { _ = client.Close() })

	return client
}

func v2DaxKey(sk string) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{
		"pk": &types.AttributeValueMemberS{Value: "p"},
		"sk": &types.AttributeValueMemberS{Value: sk},
	}
}

func v2DaxItem(sk, v string) map[string]types.AttributeValue {
	item := v2DaxKey(sk)
	item["v"] = &types.AttributeValueMemberS{Value: v}

	return item
}

func createDaxTestTable(t *testing.T, ddbClient *dynamodb.Client, table string) {
	t.Helper()

	_, err := ddbClient.CreateTable(t.Context(), &dynamodb.CreateTableInput{
		TableName: aws.String(table),
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: types.KeyTypeHash},
			{AttributeName: aws.String("sk"), KeyType: types.KeyTypeRange},
		},
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: aws.String("sk"), AttributeType: types.ScalarAttributeTypeS},
		},
		BillingMode: types.BillingModePayPerRequest,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		cctx, cancel := cleanupContext(t)
		defer cancel()

		_, _ = ddbClient.DeleteTable(cctx, &dynamodb.DeleteTableInput{TableName: aws.String(table)})
	})
	waitForDDBTableActive(t, ddbClient, table)
}

// TestIntegration_DAX_DataPlaneV2 drives the data plane with aws-dax-go-v2 against tables created through
// the DynamoDB endpoint. It is not parallel: it shares the container's single DAX listener.
func TestIntegration_DAX_DataPlaneV2(t *testing.T) {
	dumpContainerLogsOnFailure(t)

	if daxDataPlaneAddr == "" {
		t.Skip("DAX data-plane port not mapped")
	}

	ctx := t.Context()
	table := "dax-v2-" + uuid.NewString()
	ddbClient := createDynamoDBClient(t)

	createDaxTestTable(t, ddbClient, table)

	_, err := ddbClient.PutItem(ctx, &dynamodb.PutItemInput{TableName: aws.String(table), Item: v2DaxItem("m", "ddb")})
	require.NoError(t, err)

	dax := newIntegDaxV2Client(t)

	t.Run("batch get item", func(t *testing.T) {
		for _, consistent := range []bool{false, true} {
			out, bErr := dax.BatchGetItem(ctx, &dynamodb.BatchGetItemInput{
				RequestItems: map[string]types.KeysAndAttributes{
					table: {
						Keys:           []map[string]types.AttributeValue{v2DaxKey("m")},
						ConsistentRead: aws.Bool(consistent),
					},
				},
			})
			require.NoError(t, bErr, "consistent=%v", consistent)
			require.Len(t, out.Responses[table], 1)
			assert.Equal(t, "ddb", out.Responses[table][0]["v"].(*types.AttributeValueMemberS).Value)
		}
	})

	t.Run("batch get item projection", func(t *testing.T) {
		for _, consistent := range []bool{false, true} {
			out, bErr := dax.BatchGetItem(ctx, &dynamodb.BatchGetItemInput{
				RequestItems: map[string]types.KeysAndAttributes{
					table: {
						Keys:                     []map[string]types.AttributeValue{v2DaxKey("m")},
						ConsistentRead:           aws.Bool(consistent),
						ProjectionExpression:     aws.String("#a, #v"),
						ExpressionAttributeNames: map[string]string{"#a": "pk", "#v": "v"},
					},
				},
			})
			require.NoError(t, bErr, "consistent=%v", consistent)
			require.Len(t, out.Responses[table], 1)
			assert.Equal(t, map[string]types.AttributeValue{
				"pk": &types.AttributeValueMemberS{Value: "p"},
				"v":  &types.AttributeValueMemberS{Value: "ddb"},
			}, out.Responses[table][0])
		}
	})

	t.Run("get put update delete", func(t *testing.T) {
		got, gErr := dax.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(table), Key: v2DaxKey("m")})
		require.NoError(t, gErr)
		assert.Equal(t, "ddb", got.Item["v"].(*types.AttributeValueMemberS).Value)

		_, err = dax.PutItem(ctx, &dynamodb.PutItemInput{TableName: aws.String(table), Item: v2DaxItem("w", "1")})
		require.NoError(t, err)

		_, err = dax.UpdateItem(ctx, &dynamodb.UpdateItemInput{
			TableName: aws.String(table), Key: v2DaxKey("w"),
			UpdateExpression:          aws.String("SET v = :v"),
			ExpressionAttributeValues: map[string]types.AttributeValue{":v": &types.AttributeValueMemberS{Value: "2"}},
		})
		require.NoError(t, err)

		direct, dErr := ddbClient.GetItem(ctx, &dynamodb.GetItemInput{
			TableName: aws.String(table), Key: v2DaxKey("w"), ConsistentRead: aws.Bool(true),
		})
		require.NoError(t, dErr)
		assert.Equal(t, "2", direct.Item["v"].(*types.AttributeValueMemberS).Value)

		_, err = dax.DeleteItem(ctx, &dynamodb.DeleteItemInput{TableName: aws.String(table), Key: v2DaxKey("w")})
		require.NoError(t, err)
	})

	t.Run("query scan batch write transact", func(t *testing.T) {
		_, err = dax.BatchWriteItem(ctx, &dynamodb.BatchWriteItemInput{
			RequestItems: map[string][]types.WriteRequest{table: {
				{PutRequest: &types.PutRequest{Item: v2DaxItem("b1", "x")}},
				{PutRequest: &types.PutRequest{Item: v2DaxItem("b2", "x")}},
			}},
		})
		require.NoError(t, err)

		_, err = dax.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
			TransactItems: []types.TransactWriteItem{
				{Put: &types.Put{TableName: aws.String(table), Item: v2DaxItem("t1", "x")}},
				{Delete: &types.Delete{TableName: aws.String(table), Key: v2DaxKey("b2")}},
			},
		})
		require.NoError(t, err)

		tg, tErr := dax.TransactGetItems(ctx, &dynamodb.TransactGetItemsInput{
			TransactItems: []types.TransactGetItem{
				{Get: &types.Get{TableName: aws.String(table), Key: v2DaxKey("t1")}},
				{Get: &types.Get{TableName: aws.String(table), Key: v2DaxKey("b2")}},
			},
		})
		require.NoError(t, tErr)
		require.Len(t, tg.Responses, 2)
		assert.NotEmpty(t, tg.Responses[0].Item)
		assert.Empty(t, tg.Responses[1].Item)

		q, qErr := dax.Query(ctx, &dynamodb.QueryInput{
			TableName:                 aws.String(table),
			KeyConditionExpression:    aws.String("pk = :p"),
			ExpressionAttributeValues: map[string]types.AttributeValue{":p": &types.AttributeValueMemberS{Value: "p"}},
		})
		require.NoError(t, qErr)
		assert.Len(t, q.Items, 3)

		s, sErr := dax.Scan(ctx, &dynamodb.ScanInput{TableName: aws.String(table)})
		require.NoError(t, sErr)
		assert.Len(t, s.Items, 3)
	})

	t.Run("typed errors", func(t *testing.T) {
		_, nfErr := dax.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(table + "-nope"), Key: v2DaxKey("m")})

		var nf *types.ResourceNotFoundException
		require.ErrorAs(t, nfErr, &nf)

		_, ccErr := dax.PutItem(ctx, &dynamodb.PutItemInput{
			TableName: aws.String(table), Item: v2DaxItem("m", "again"),
			ConditionExpression: aws.String("attribute_not_exists(pk)"),
		})

		var cc *types.ConditionalCheckFailedException
		require.ErrorAs(t, ccErr, &cc)

		_, txErr := dax.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
			TransactItems: []types.TransactWriteItem{
				{ConditionCheck: &types.ConditionCheck{
					TableName: aws.String(table), Key: v2DaxKey("m"),
					ConditionExpression: aws.String("attribute_not_exists(pk)"),
				}},
				{Put: &types.Put{TableName: aws.String(table), Item: v2DaxItem("never", "x")}},
			},
		})

		var tc *types.TransactionCanceledException
		require.ErrorAs(t, txErr, &tc)
		require.Len(t, tc.CancellationReasons, 2)
		assert.Equal(t, "ConditionalCheckFailed", aws.ToString(tc.CancellationReasons[0].Code))

		_, vErr := dax.UpdateItem(ctx, &dynamodb.UpdateItemInput{
			TableName:        aws.String(table),
			Key:              v2DaxKey("m"),
			UpdateExpression: aws.String("ADD v :one"),
			ExpressionAttributeValues: map[string]types.AttributeValue{
				":one": &types.AttributeValueMemberN{Value: "1"},
			},
		})

		var api smithy.APIError
		require.ErrorAs(t, vErr, &api)
		assert.Equal(t, "ValidationException", api.ErrorCode())
	})
}

// TestIntegration_DAX_ItemCache enables the item cache through a custom parameter group and shows that a
// write straight to DynamoDB stays invisible through DAX until the TTL passes, with both client libraries.
func TestIntegration_DAX_ItemCache(t *testing.T) {
	dumpContainerLogsOnFailure(t)

	if daxDataPlaneAddr == "" {
		t.Skip("DAX data-plane port not mapped")
	}

	ctx := t.Context()
	suffix := uuid.NewString()
	table := "dax-cache-" + suffix
	ddbClient := createDynamoDBClient(t)
	ctrl := createDAXClient(t)
	group := "cache-" + suffix[:8]
	clusterName := "cache-" + suffix[:8]

	createDaxTestTable(t, ddbClient, table)

	_, err := ctrl.CreateParameterGroup(ctx, &daxsdk.CreateParameterGroupInput{ParameterGroupName: aws.String(group)})
	require.NoError(t, err)
	t.Cleanup(func() {
		cctx, cancel := cleanupContext(t)
		defer cancel()

		_, _ = ctrl.DeleteParameterGroup(cctx, &daxsdk.DeleteParameterGroupInput{ParameterGroupName: aws.String(group)})
	})

	_, err = ctrl.UpdateParameterGroup(ctx, &daxsdk.UpdateParameterGroupInput{
		ParameterGroupName: aws.String(group),
		ParameterNameValues: []daxtypes.ParameterNameValue{
			{ParameterName: aws.String("record-ttl-millis"), ParameterValue: aws.String("5000")},
		},
	})
	require.NoError(t, err)

	_, err = ctrl.CreateCluster(ctx, &daxsdk.CreateClusterInput{
		ClusterName: aws.String(clusterName), NodeType: aws.String("dax.t3.small"), ReplicationFactor: 1,
		IamRoleArn:         aws.String("arn:aws:iam::000000000000:role/dax-role"),
		ParameterGroupName: aws.String(group),
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		cctx, cancel := cleanupContext(t)
		defer cancel()

		_, _ = ctrl.DeleteCluster(cctx, &daxsdk.DeleteClusterInput{ClusterName: aws.String(clusterName)})
	})

	direct := func(sk, v string) {
		_, putErr := ddbClient.PutItem(
			ctx,
			&dynamodb.PutItemInput{TableName: aws.String(table), Item: v2DaxItem(sk, v)},
		)
		require.NoError(t, putErr)
	}

	v2c := newIntegDaxV2Client(t)
	v1c := newIntegDaxDataClient(t)

	readers := map[string]func(sk string) string{
		"v2 get": func(sk string) string {
			out, gErr := v2c.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(table), Key: v2DaxKey(sk)})
			require.NoError(t, gErr)

			if len(out.Item) == 0 {
				return ""
			}

			return out.Item["v"].(*types.AttributeValueMemberS).Value
		},
		"v2 batch get": func(sk string) string {
			out, gErr := v2c.BatchGetItem(
				ctx,
				&dynamodb.BatchGetItemInput{RequestItems: map[string]types.KeysAndAttributes{
					table: {Keys: []map[string]types.AttributeValue{v2DaxKey(sk)}},
				}},
			)
			require.NoError(t, gErr)

			if len(out.Responses[table]) == 0 {
				return ""
			}

			return out.Responses[table][0]["v"].(*types.AttributeValueMemberS).Value
		},
		"v1 get": func(sk string) string {
			out, gErr := v1c.GetItem(&v1dynamodb.GetItemInput{TableName: aws.String(table), Key: daxKey(sk)})
			require.NoError(t, gErr)

			if len(out.Item) == 0 {
				return ""
			}

			return aws.ToString(out.Item["v"].S)
		},
	}

	for name, read := range readers {
		sk := strings.ReplaceAll(name, " ", "-")

		direct(sk, "old")
		assert.Equal(t, "old", read(sk), name)

		direct(sk, "new")
		assert.Equal(t, "old", read(sk), "%s: a direct write is not visible through the cache", name)

		require.Eventually(t, func() bool { return read(sk) == "new" },
			30*time.Second, 100*time.Millisecond, "%s: the entry expires after record-ttl-millis", name)
	}
}
