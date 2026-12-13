package dax_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	daxv2 "github.com/aws/aws-dax-go-v2/dax"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	v2dynamodb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	v2types "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/dax"
	"github.com/blackbirdworks/gopherstack/services/dax/dataplane"
)

func TestDataPlaneTransactionCanceledReasons(t *testing.T) {
	t.Parallel()

	bigVersion := "9007199254740993"

	tests := []struct {
		name        string
		wantMessage string
		items       []v2types.TransactWriteItem
		wantCodes   []string
	}{
		{
			name: "condition check fails",
			items: []v2types.TransactWriteItem{
				{ConditionCheck: &v2types.ConditionCheck{
					TableName:                 aws.String(integrationTable),
					Key:                       pkKey("tc#guard"),
					ConditionExpression:       aws.String("#s = :open"),
					ExpressionAttributeNames:  map[string]string{"#s": "state"},
					ExpressionAttributeValues: map[string]v2types.AttributeValue{":open": v2Str("open")},
				}},
				{Put: &v2types.Put{TableName: aws.String(integrationTable), Item: pkKey("tc#new")}},
			},
			wantCodes: []string{"ConditionalCheckFailed", "None"},
		},
		{
			name: "update add on string operand",
			items: []v2types.TransactWriteItem{
				{Update: &v2types.Update{
					TableName:                 aws.String(integrationTable),
					Key:                       pkKey("tc#item"),
					UpdateExpression:          aws.String("ADD #v :one"),
					ExpressionAttributeNames:  map[string]string{"#v": "version"},
					ExpressionAttributeValues: map[string]v2types.AttributeValue{":one": v2Num("1")},
				}},
			},
			wantCodes:   []string{"ValidationError"},
			wantMessage: "An operand in the update expression has an incorrect data type",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newDaxV2Client(t, newDataPlaneFixture(t))
			putItem(t, client, integrationTable, map[string]v2types.AttributeValue{
				"pk": v2Str("tc#item"), "version": v2Str(bigVersion),
			})
			putItem(t, client, integrationTable, map[string]v2types.AttributeValue{
				"pk": v2Str("tc#guard"), "state": v2Str("locked"),
			})

			_, werr := client.TransactWriteItems(
				t.Context(),
				&v2dynamodb.TransactWriteItemsInput{TransactItems: tt.items},
			)

			var tce *v2types.TransactionCanceledException
			require.ErrorAs(t, werr, &tce)
			require.Len(t, tce.CancellationReasons, len(tt.wantCodes))

			for i, want := range tt.wantCodes {
				assert.Equal(t, want, aws.ToString(tce.CancellationReasons[i].Code))
			}

			if tt.wantMessage != "" {
				assert.Equal(t, tt.wantMessage, aws.ToString(tce.CancellationReasons[0].Message))
			}

			got, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
				TableName: aws.String(integrationTable), Key: pkKey("tc#item"),
			})
			require.NoError(t, err)
			assert.Equal(t, bigVersion, attrString(t, got.Item, "version"))

			got, err = client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
				TableName: aws.String(integrationTable), Key: pkKey("tc#new"),
			})
			require.NoError(t, err)
			assert.Empty(t, got.Item)
		})
	}
}

func TestDataPlaneTypedBackendErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, c *daxv2.Dax) error
		want func(t *testing.T, err error)
		name string
	}{
		{
			name: "put condition failed",
			run: func(t *testing.T, c *daxv2.Dax) error {
				t.Helper()

				_, err := c.PutItem(t.Context(), &v2dynamodb.PutItemInput{
					TableName: aws.String(integrationTable), Item: pkKey("typed"),
					ConditionExpression: aws.String("attribute_not_exists(pk)"),
				})

				return err
			},
			want: func(t *testing.T, err error) {
				t.Helper()

				var ccf *v2types.ConditionalCheckFailedException
				require.ErrorAs(t, err, &ccf)
			},
		},
		{
			name: "delete condition failed",
			run: func(t *testing.T, c *daxv2.Dax) error {
				t.Helper()

				_, err := c.DeleteItem(t.Context(), &v2dynamodb.DeleteItemInput{
					TableName: aws.String(integrationTable), Key: pkKey("typed"),
					ConditionExpression: aws.String("attribute_not_exists(pk)"),
				})

				return err
			},
			want: func(t *testing.T, err error) {
				t.Helper()

				var ccf *v2types.ConditionalCheckFailedException
				require.ErrorAs(t, err, &ccf)
			},
		},
		{
			name: "resource not found",
			run: func(t *testing.T, c *daxv2.Dax) error {
				t.Helper()

				_, err := c.GetItem(t.Context(), &v2dynamodb.GetItemInput{
					TableName: aws.String("no-such-table"), Key: pkKey("x"),
				})

				return err
			},
			want: func(t *testing.T, err error) {
				t.Helper()

				var rnf *v2types.ResourceNotFoundException
				require.ErrorAs(t, err, &rnf)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newDaxV2Client(t, newDataPlaneFixture(t))
			putItem(t, client, integrationTable, pkKey("typed"))
			tt.want(t, tt.run(t, client))
		})
	}
}

// fakeAuthorizer grants each access key a fixed set of dax actions ("dax:*" grants all).
type fakeAuthorizer struct {
	grants map[string][]string
	asked  []string
	mu     sync.Mutex
}

func (f *fakeAuthorizer) Allows(_ context.Context, c dataplane.Credentials, action, resource string) bool {
	f.mu.Lock()
	f.asked = append(f.asked, resource)
	f.mu.Unlock()

	return slices.Contains(f.grants[c.AccessKeyID], action) || slices.Contains(f.grants[c.AccessKeyID], "dax:*")
}

func newDaxClientWithKey(t *testing.T, endpoint, accessKey string) *daxv2.Dax {
	t.Helper()

	cfg := daxv2.NewConfig(aws.Config{
		Region:      "us-east-1",
		Credentials: credentials.NewStaticCredentialsProvider(accessKey, "SECRET", ""),
	}, endpoint)
	cfg.RequestTimeout = 5 * time.Second
	cfg.WriteRetries = 0
	cfg.ReadRetries = 0

	client, err := daxv2.New(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	return client
}

func newAuthzFixture(t *testing.T, withCluster bool, authz dax.ResourceAuthorizer) (*dax.Handler, string) {
	t.Helper()

	backend := dax.NewInMemoryBackend("000000000000", "us-east-1")
	handler := dax.NewHandler(backend)
	dp := handler.EnableDataPlane(context.TODO(), "127.0.0.1:0")
	require.NoError(t, handler.StartWorker(context.Background()))
	t.Cleanup(func() { handler.Shutdown(context.Background()) })
	createIntegrationTable(t, handler.DataPlaneBackend())

	if withCluster {
		_, err := backend.CreateCluster(dax.CreateClusterInput{
			ClusterName: "authz", NodeType: "dax.r5.large", ReplicationFactor: 1,
			IamRoleArn: "arn:aws:iam::000000000000:role/DAXRole",
		})
		require.NoError(t, err)
	}

	if authz != nil {
		handler.SetAuthorizer(authz)
	}

	return handler, "dax://" + dp.Addr().String()
}

func TestDataPlaneAuthorization(t *testing.T) {
	t.Parallel()

	grants := map[string][]string{
		"READER": {"dax:GetItem"},
		"ADMIN":  {"dax:*"},
		"NOBODY": {},
	}

	tests := []struct {
		name      string
		key       string
		noCluster bool
		noAuthz   bool
		wantGet   bool
		wantPut   bool
	}{
		{name: "unknown key denied", key: "STRANGER"},
		{name: "no dax permissions denied", key: "NOBODY"},
		{name: "get only allows get and denies put", key: "READER", wantGet: true},
		{name: "allow all", key: "ADMIN", wantGet: true, wantPut: true},
		{name: "no cluster denies even admin", key: "ADMIN", noCluster: true},
		{name: "enforcement off ignores credentials", key: "STRANGER", noAuthz: true, wantGet: true, wantPut: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &fakeAuthorizer{grants: grants}

			var authz dax.ResourceAuthorizer = fake
			if tt.noAuthz {
				authz = nil
			}

			_, endpoint := newAuthzFixture(t, !tt.noCluster, authz)
			client := newDaxClientWithKey(t, endpoint, tt.key)

			put := func() error {
				_, err := client.PutItem(t.Context(), &v2dynamodb.PutItemInput{
					TableName: aws.String(integrationTable), Item: pkKey("authz"),
				})

				return err
			}
			get := func() error {
				_, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
					TableName: aws.String(integrationTable), Key: pkKey("authz"),
				})

				return err
			}

			for range 2 {
				assertAccess(t, get(), tt.wantGet, "get")
				assertAccess(t, put(), tt.wantPut, "put")
			}

			if !tt.noAuthz && !tt.noCluster {
				fake.mu.Lock()
				defer fake.mu.Unlock()

				assert.Contains(t, fake.asked, "arn:aws:dax:us-east-1:000000000000:cache/authz")
			}
		})
	}
}

func assertAccess(t *testing.T, err error, want bool, op string) {
	t.Helper()

	if want {
		require.NoError(t, err, op)

		return
	}

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae, op)
	assert.Contains(t, ae.ErrorMessage()+ae.ErrorCode(), "AccessDeniedException", op)
}

func TestDataPlaneTableDroppedUnderClient(t *testing.T) {
	t.Parallel()

	key := pkKey("k")
	tbl := aws.String(integrationTable)

	tests := []struct {
		call func(t *testing.T, c *daxv2.Dax) error
		name string
	}{
		{name: "get", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.GetItem(t.Context(), &v2dynamodb.GetItemInput{TableName: tbl, Key: key})

			return e
		}},
		{name: "put", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.PutItem(t.Context(), &v2dynamodb.PutItemInput{TableName: tbl, Item: key})

			return e
		}},
		{name: "delete", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.DeleteItem(t.Context(), &v2dynamodb.DeleteItemInput{TableName: tbl, Key: key})

			return e
		}},
		{name: "query", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.Query(t.Context(), &v2dynamodb.QueryInput{
				TableName:                 tbl,
				KeyConditionExpression:    aws.String("pk = :p"),
				ExpressionAttributeValues: map[string]v2types.AttributeValue{":p": v2Str("k")},
			})

			return e
		}},
		{name: "scan", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.Scan(t.Context(), &v2dynamodb.ScanInput{TableName: tbl})

			return e
		}},
		{name: "update", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.UpdateItem(t.Context(), &v2dynamodb.UpdateItemInput{
				TableName:                 tbl,
				Key:                       key,
				UpdateExpression:          aws.String("SET a = :v"),
				ExpressionAttributeValues: map[string]v2types.AttributeValue{":v": v2Str("x")},
			})

			return e
		}},
		{name: "batch get", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.BatchGetItem(t.Context(), &v2dynamodb.BatchGetItemInput{
				RequestItems: map[string]v2types.KeysAndAttributes{
					integrationTable: {Keys: []map[string]v2types.AttributeValue{key}},
				},
			})

			return e
		}},
		{name: "batch write", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.BatchWriteItem(t.Context(), &v2dynamodb.BatchWriteItemInput{
				RequestItems: map[string][]v2types.WriteRequest{
					integrationTable: {{PutRequest: &v2types.PutRequest{Item: key}}},
				},
			})

			return e
		}},
		{name: "transact write", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.TransactWriteItems(t.Context(), &v2dynamodb.TransactWriteItemsInput{
				TransactItems: []v2types.TransactWriteItem{{Put: &v2types.Put{TableName: tbl, Item: key}}},
			})

			return e
		}},
		{name: "transact get", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.TransactGetItems(t.Context(), &v2dynamodb.TransactGetItemsInput{
				TransactItems: []v2types.TransactGetItem{{Get: &v2types.Get{TableName: tbl, Key: key}}},
			})

			return e
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handler, endpoint := newAuthzFixture(t, false, nil)
			client := newDaxV2Client(t, endpoint)
			db := handler.DataPlaneBackend()

			const other = "dax-other"

			_, err := db.CreateTable(context.Background(), &v2dynamodb.CreateTableInput{
				TableName: aws.String(other),
				KeySchema: []v2types.KeySchemaElement{
					{AttributeName: aws.String("pk"), KeyType: v2types.KeyTypeHash},
				},
				AttributeDefinitions: []v2types.AttributeDefinition{
					{AttributeName: aws.String("pk"), AttributeType: v2types.ScalarAttributeTypeS},
				},
				BillingMode: v2types.BillingModePayPerRequest,
			})
			require.NoError(t, err)

			putItem(t, client, integrationTable, key)

			_, err = client.GetItem(t.Context(), &v2dynamodb.GetItemInput{TableName: tbl, Key: key})
			require.NoError(t, err)

			_, err = db.DeleteTable(
				context.Background(), &v2dynamodb.DeleteTableInput{TableName: aws.String(integrationTable)},
			)
			require.NoError(t, err)

			var rnf *v2types.ResourceNotFoundException
			require.ErrorAs(t, tt.call(t, client), &rnf)

			putItem(t, client, other, pkKey("alive"))

			got, gerr := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
				TableName: aws.String(other), Key: pkKey("alive"),
			})
			require.NoError(t, gerr)
			assert.Equal(t, "alive", attrString(t, got.Item, "pk"))
		})
	}
}

func enableItemCache(t *testing.T, h *dax.Handler) {
	t.Helper()

	b, ok := h.Backend.(*dax.InMemoryBackend)
	require.True(t, ok)

	_, err := b.CreateParameterGroup("item-cache", "")
	require.NoError(t, err)
	_, err = b.UpdateParameterGroup(dax.UpdateParameterGroupInput{
		ParameterGroupName:  "item-cache",
		ParameterNameValues: []dax.ParameterNameValue{{ParameterName: "record-ttl-millis", ParameterValue: "3600000"}},
	})
	require.NoError(t, err)
	_, err = b.CreateCluster(dax.CreateClusterInput{
		ClusterName: "item-cache", NodeType: "dax.r5.large", ReplicationFactor: 1,
		IamRoleArn: "arn:aws:iam::000000000000:role/DAXRole", ParameterGroupName: "item-cache",
	})
	require.NoError(t, err)
}

func TestDataPlaneCacheDroppedWithRecreatedTable(t *testing.T) {
	t.Parallel()

	handler, endpoint := newAuthzFixture(t, false, nil)
	enableItemCache(t, handler)
	client := newDaxV2Client(t, endpoint)
	db := handler.DataPlaneBackend()
	key := pkKey("stale")

	putItem(t, client, integrationTable, key)

	got, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{TableName: aws.String(integrationTable), Key: key})
	require.NoError(t, err)
	require.NotEmpty(t, got.Item)

	_, err = db.DeleteTable(context.Background(), &v2dynamodb.DeleteTableInput{TableName: aws.String(integrationTable)})
	require.NoError(t, err)
	createIntegrationTable(t, db)

	got, err = client.GetItem(t.Context(), &v2dynamodb.GetItemInput{TableName: aws.String(integrationTable), Key: key})
	require.NoError(t, err)
	assert.Empty(t, got.Item)
}

func TestDataPlaneCacheKeysDoNotCollide(t *testing.T) {
	t.Parallel()

	handler, endpoint := newAuthzFixture(t, false, nil)
	client := newDaxV2Client(t, endpoint)

	_, err := handler.DataPlaneBackend().CreateTable(context.Background(), &v2dynamodb.CreateTableInput{
		TableName: aws.String("collide"),
		KeySchema: []v2types.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: v2types.KeyTypeHash},
			{AttributeName: aws.String("sk"), KeyType: v2types.KeyTypeRange},
		},
		AttributeDefinitions: []v2types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: v2types.ScalarAttributeTypeS},
			{AttributeName: aws.String("sk"), AttributeType: v2types.ScalarAttributeTypeS},
		},
		BillingMode: v2types.BillingModePayPerRequest,
	})
	require.NoError(t, err)

	keys := map[string]map[string]v2types.AttributeValue{
		"A": {"pk": v2Str("a"), "sk": v2Str("x|sk=y")},
		"B": {"pk": v2Str("a|sk=x"), "sk": v2Str("y")},
	}

	for who, key := range keys {
		item := map[string]v2types.AttributeValue{"who": v2Str(who)}
		maps.Copy(item, key)
		putItem(t, client, "collide", item)
	}

	for range 2 {
		for who, key := range keys {
			got, gerr := client.GetItem(
				t.Context(),
				&v2dynamodb.GetItemInput{TableName: aws.String("collide"), Key: key},
			)
			require.NoError(t, gerr)
			require.NotEmpty(t, got.Item)
			assert.Equal(t, who, attrString(t, got.Item, "who"))
		}
	}
}

func TestDataPlaneAuthorizationPerOperation(t *testing.T) {
	t.Parallel()

	const (
		reader  = "grant:read"
		other   = "grant:other"
		itemKey = "perop"
	)

	key := pkKey(itemKey)
	tbl := aws.String(integrationTable)

	ops := []struct {
		call   func(t *testing.T, c *daxv2.Dax) error
		name   string
		action string
	}{
		{name: "query", action: "dax:Query", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.Query(t.Context(), &v2dynamodb.QueryInput{
				TableName: tbl, KeyConditionExpression: aws.String("pk = :p"),
				ExpressionAttributeValues: map[string]v2types.AttributeValue{":p": v2Str(itemKey)},
			})

			return e
		}},
		{name: "scan", action: "dax:Scan", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.Scan(t.Context(), &v2dynamodb.ScanInput{TableName: tbl})

			return e
		}},
		{name: "update", action: "dax:UpdateItem", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.UpdateItem(t.Context(), &v2dynamodb.UpdateItemInput{
				TableName: tbl, Key: key, UpdateExpression: aws.String("SET v = :v"),
				ExpressionAttributeValues: map[string]v2types.AttributeValue{":v": v2Str("1")},
			})

			return e
		}},
		{name: "delete", action: "dax:DeleteItem", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.DeleteItem(t.Context(), &v2dynamodb.DeleteItemInput{TableName: tbl, Key: pkKey("victim")})

			return e
		}},
		{name: "batch get", action: "dax:BatchGetItem", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.BatchGetItem(t.Context(), &v2dynamodb.BatchGetItemInput{
				RequestItems: map[string]v2types.KeysAndAttributes{
					integrationTable: {Keys: []map[string]v2types.AttributeValue{key}},
				},
			})

			return e
		}},
		{name: "batch write", action: "dax:BatchWriteItem", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.BatchWriteItem(t.Context(), &v2dynamodb.BatchWriteItemInput{
				RequestItems: map[string][]v2types.WriteRequest{
					integrationTable: {{PutRequest: &v2types.PutRequest{Item: key}}},
				},
			})

			return e
		}},
		{name: "transact get", action: "dax:GetItem", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.TransactGetItems(t.Context(), &v2dynamodb.TransactGetItemsInput{
				TransactItems: []v2types.TransactGetItem{{Get: &v2types.Get{TableName: tbl, Key: key}}},
			})

			return e
		}},
		{name: "transact write", action: "dax:PutItem", call: func(t *testing.T, c *daxv2.Dax) error {
			t.Helper()

			_, e := c.TransactWriteItems(t.Context(), &v2dynamodb.TransactWriteItemsInput{
				TransactItems: []v2types.TransactWriteItem{{Put: &v2types.Put{TableName: tbl, Item: key}}},
			})

			return e
		}},
	}

	for _, tt := range ops {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			grants := map[string][]string{reader: {tt.action}, other: {"dax:ConditionCheckItem"}}
			_, endpoint := newAuthzFixture(t, true, &fakeAuthorizer{grants: grants})

			assertAccess(t, tt.call(t, newDaxClientWithKey(t, endpoint, other)), false, tt.name+" denied")
			assertAccess(t, tt.call(t, newDaxClientWithKey(t, endpoint, reader)), true, tt.name+" allowed")
		})
	}
}

func TestDataPlaneTransactWriteDeniedPerItem(t *testing.T) {
	t.Parallel()

	grants := map[string][]string{"PUTTER": {"dax:PutItem"}}
	handler, endpoint := newAuthzFixture(t, true, &fakeAuthorizer{grants: grants})
	client := newDaxClientWithKey(t, endpoint, "PUTTER")

	_, err := client.TransactWriteItems(t.Context(), &v2dynamodb.TransactWriteItemsInput{
		TransactItems: []v2types.TransactWriteItem{
			{Put: &v2types.Put{TableName: aws.String(integrationTable), Item: pkKey("txn-put")}},
			{Delete: &v2types.Delete{TableName: aws.String(integrationTable), Key: pkKey("txn-del")}},
		},
	})
	assertAccess(t, err, false, "transact write")

	got, gerr := handler.DataPlaneBackend().GetItem(context.Background(), &v2dynamodb.GetItemInput{
		TableName: aws.String(integrationTable),
		Key:       map[string]v2types.AttributeValue{"pk": &v2types.AttributeValueMemberS{Value: "txn-put"}},
	})
	require.NoError(t, gerr)
	assert.Empty(t, got.Item)
}

func TestDataPlaneCacheHitStillAuthorized(t *testing.T) {
	t.Parallel()

	grants := map[string][]string{"ADMIN": {"dax:*"}, "WRITER": {"dax:PutItem"}}
	handler, endpoint := newAuthzFixture(t, true, &fakeAuthorizer{grants: grants})
	enableItemCache(t, handler)
	admin := newDaxClientWithKey(t, endpoint, "ADMIN")
	writer := newDaxClientWithKey(t, endpoint, "WRITER")
	tbl := aws.String(integrationTable)

	putItem(t, admin, integrationTable, pkKey("cached"))

	for range 2 {
		got, gerr := admin.GetItem(t.Context(), &v2dynamodb.GetItemInput{TableName: tbl, Key: pkKey("cached")})
		require.NoError(t, gerr)
		require.NotEmpty(t, got.Item)
	}

	_, err := writer.GetItem(t.Context(), &v2dynamodb.GetItemInput{TableName: tbl, Key: pkKey("cached")})
	assertAccess(t, err, false, "cached get by principal without dax:GetItem")

	for range 2 {
		got, gerr := admin.GetItem(t.Context(), &v2dynamodb.GetItemInput{TableName: tbl, Key: pkKey("absent")})
		require.NoError(t, gerr)
		require.Empty(t, got.Item)
	}

	_, err = writer.GetItem(t.Context(), &v2dynamodb.GetItemInput{TableName: tbl, Key: pkKey("absent")})
	assertAccess(t, err, false, "negative cache hit by principal without dax:GetItem")
}

func TestDataPlaneAdmitProbeDenied(t *testing.T) {
	t.Parallel()

	grants := map[string][]string{"NOBODY": {}}
	_, endpoint := newAuthzFixture(t, true, &fakeAuthorizer{grants: grants})
	client := newDaxClientWithKey(t, endpoint, "NOBODY")

	_, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
		TableName: aws.String("no-such-table"), Key: pkKey("x"),
	})
	assertAccess(t, err, false, "probe of a nonexistent table")
}

// credsAuthorizer records the identities it is asked about and answers with allow.
type credsAuthorizer struct {
	seen  []dataplane.Credentials
	mu    sync.Mutex
	allow bool
}

func (c *credsAuthorizer) Allows(_ context.Context, cr dataplane.Credentials, _, _ string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.seen = append(c.seen, cr)

	return c.allow
}

func TestDataPlaneConnectionWithoutAuthorizeConnection(t *testing.T) {
	t.Parallel()

	const (
		methodDefineKeySchema = -742646399
		methodGetItem         = 263244906
	)

	tests := []struct {
		name   string
		method int
		allow  bool
	}{
		{name: "define key schema allowed", method: methodDefineKeySchema, allow: true},
		{name: "define key schema denied", method: methodDefineKeySchema},
		{name: "get item denied", method: methodGetItem},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			authz := &credsAuthorizer{allow: tt.allow}
			_, endpoint := newAuthzFixture(t, true, authz)

			addr := strings.TrimPrefix(endpoint, "dax://")
			conn, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", addr)
			require.NoError(t, err)
			t.Cleanup(func() { _ = conn.Close() })
			require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

			table := []byte(integrationTable)
			frame := make([]byte, 0, 64)
			frame = append(frame, 0x67)
			frame = append(frame, "J7yne5G"...)
			frame = append(frame, 0x00, 0x67)
			frame = append(frame, "session"...)
			frame = append(frame, 0xa0, 0x00, 0x01)
			frame = append(frame, cborInt32(tt.method)...)
			frame = append(frame, byte(0x40|len(table)))
			frame = append(frame, table...)

			_, err = conn.Write(frame)
			require.NoError(t, err)

			first := make([]byte, 1)
			_, err = io.ReadFull(conn, first)
			require.NoError(t, err)

			if tt.allow {
				assert.Equal(t, byte(0x80), first[0], "success response")
			} else {
				assert.NotEqual(t, byte(0x80), first[0], "error response")
			}

			authz.mu.Lock()
			defer authz.mu.Unlock()

			require.NotEmpty(t, authz.seen)

			for _, c := range authz.seen {
				assert.Empty(t, c.AccessKeyID)
				assert.Equal(t, "127.0.0.1", c.SourceIP)
			}
		})
	}
}

func cborInt32(v int) []byte {
	out := make([]byte, 5)

	if v >= 0 {
		out[0] = 0x1a
		binary.BigEndian.PutUint32(out[1:], uint32(v))
	} else {
		out[0] = 0x3a
		binary.BigEndian.PutUint32(out[1:], uint32(-1-v))
	}

	return out
}

func batchGetFrame(tables ...[]byte) []byte {
	const methodBatchGetItem = -697851100

	frame := []byte{0xa0 + byte(len(tables))}
	for _, tbl := range tables {
		frame = append(frame, tbl...)
	}

	frame = append(frame, 0xa0)

	return append(append([]byte{0x01}, cborInt32(methodBatchGetItem)...), frame...)
}

func batchGetTable(projection []byte) []byte {
	out := append([]byte{0x6f}, integrationTable...)
	out = append(out, 0x83, 0xf4)

	if projection == nil {
		out = append(out, 0xf6)
	} else {
		out = append(out, 0x40|byte(len(projection)))
		out = append(out, projection...)
	}

	return append(out, 0x81, 0x41, 'a')
}

func rawDaxExchange(t *testing.T, endpoint string, requests ...[]byte) []byte {
	t.Helper()

	conn, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", strings.TrimPrefix(endpoint, "dax://"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	frame := append([]byte{0x67}, "J7yne5G"...)
	frame = append(frame, 0x00, 0x67)
	frame = append(frame, "session"...)
	frame = append(frame, 0xa0, 0x00)

	for _, req := range requests {
		frame = append(frame, req...)
	}

	_, err = conn.Write(frame)
	require.NoError(t, err)
	require.NoError(t, conn.(*net.TCPConn).CloseWrite())

	got, err := io.ReadAll(conn)
	require.NoError(t, err)

	return got
}

func TestDataPlaneBatchGetBadProjectionKeepsFraming(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		tables [][]byte
	}{
		{name: "single table", tables: [][]byte{batchGetTable([]byte{0x80})}},
		{name: "bad table first", tables: [][]byte{batchGetTable([]byte{0x80}), batchGetTable(nil)}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, endpoint := newAuthzFixture(t, true, nil)

			valid := batchGetFrame(batchGetTable(nil))
			want := rawDaxExchange(t, endpoint, valid)
			require.Equal(t, byte(0x80), want[0])

			got := rawDaxExchange(t, endpoint, batchGetFrame(tt.tables...), valid)

			assert.Contains(t, string(got), "malformed encoded expression")
			assert.True(t, bytes.HasSuffix(got, want), "second request on the same connection must succeed")
		})
	}
}
