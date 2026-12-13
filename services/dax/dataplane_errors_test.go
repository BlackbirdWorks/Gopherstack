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

	daxgo "github.com/aws/aws-dax-go/dax"
	"github.com/aws/aws-sdk-go-v2/aws"
	v2dynamodb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	v2types "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go/aws/awserr"                  //nolint:staticcheck // SA1019: aws-dax-go is v1-only.
	v1creds "github.com/aws/aws-sdk-go/aws/credentials"     //nolint:staticcheck // SA1019: aws-dax-go is v1-only.
	v1dynamodb "github.com/aws/aws-sdk-go/service/dynamodb" //nolint:staticcheck // SA1019: aws-dax-go is v1-only.
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/dax"
	"github.com/blackbirdworks/gopherstack/services/dax/dataplane"
)

// The tests below drive TransactWriteItems with expressions, so they must not
// run in parallel (aws-dax-go's ANTLR caches are not goroutine-safe).

func TestDataPlaneTransactionCanceledReasons(t *testing.T) {
	endpoint := newDataPlaneFixture(t)
	client := newDaxClient(t, endpoint)

	bigVersion := "9007199254740993"

	_, err := client.PutItem(&v1dynamodb.PutItemInput{
		TableName: new(integrationTable),
		Item: map[string]*v1dynamodb.AttributeValue{
			"pk":      {S: new("tc#item")},
			"version": {S: &bigVersion},
		},
	})
	require.NoError(t, err)

	_, err = client.PutItem(&v1dynamodb.PutItemInput{
		TableName: new(integrationTable),
		Item: map[string]*v1dynamodb.AttributeValue{
			"pk": {S: new("tc#guard")}, "state": {S: new("locked")},
		},
	})
	require.NoError(t, err)

	tests := []struct {
		name        string
		wantMessage string
		items       []*v1dynamodb.TransactWriteItem
		wantCodes   []string
	}{
		{
			name: "condition check fails",
			items: []*v1dynamodb.TransactWriteItem{
				{ConditionCheck: &v1dynamodb.ConditionCheck{
					TableName:                 new(integrationTable),
					Key:                       map[string]*v1dynamodb.AttributeValue{"pk": {S: new("tc#guard")}},
					ConditionExpression:       new("#s = :open"),
					ExpressionAttributeNames:  map[string]*string{"#s": new("state")},
					ExpressionAttributeValues: map[string]*v1dynamodb.AttributeValue{":open": {S: new("open")}},
				}},
				{Put: &v1dynamodb.Put{
					TableName: new(integrationTable),
					Item:      map[string]*v1dynamodb.AttributeValue{"pk": {S: new("tc#new")}},
				}},
			},
			wantCodes: []string{"ConditionalCheckFailed", "None"},
		},
		{
			name: "update add on string operand",
			items: []*v1dynamodb.TransactWriteItem{
				{Update: &v1dynamodb.Update{
					TableName:                 new(integrationTable),
					Key:                       map[string]*v1dynamodb.AttributeValue{"pk": {S: new("tc#item")}},
					UpdateExpression:          new("ADD #v :one"),
					ExpressionAttributeNames:  map[string]*string{"#v": new("version")},
					ExpressionAttributeValues: map[string]*v1dynamodb.AttributeValue{":one": {N: new("1")}},
				}},
			},
			wantCodes:   []string{"ValidationError"},
			wantMessage: "An operand in the update expression has an incorrect data type",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, werr := client.TransactWriteItems(&v1dynamodb.TransactWriteItemsInput{TransactItems: tt.items})

			var tce *v1dynamodb.TransactionCanceledException
			require.ErrorAs(t, werr, &tce)
			require.Len(t, tce.CancellationReasons, len(tt.wantCodes))

			for i, want := range tt.wantCodes {
				assert.Equal(t, want, *tce.CancellationReasons[i].Code)
			}

			if tt.wantMessage != "" {
				require.NotNil(t, tce.CancellationReasons[0].Message)
				assert.Equal(t, tt.wantMessage, *tce.CancellationReasons[0].Message)
			}
		})
	}

	got, err := client.GetItem(&v1dynamodb.GetItemInput{
		TableName: new(integrationTable),
		Key:       map[string]*v1dynamodb.AttributeValue{"pk": {S: new("tc#item")}},
	})
	require.NoError(t, err)
	assert.Equal(t, bigVersion, *got.Item["version"].S)

	got, err = client.GetItem(&v1dynamodb.GetItemInput{
		TableName: new(integrationTable),
		Key:       map[string]*v1dynamodb.AttributeValue{"pk": {S: new("tc#new")}},
	})
	require.NoError(t, err)
	assert.Empty(t, got.Item)
}

func TestDataPlaneTypedBackendErrors(t *testing.T) {
	endpoint := newDataPlaneFixture(t)
	client := newDaxClient(t, endpoint)

	_, err := client.PutItem(&v1dynamodb.PutItemInput{
		TableName: new(integrationTable),
		Item:      map[string]*v1dynamodb.AttributeValue{"pk": {S: new("typed")}},
	})
	require.NoError(t, err)

	t.Run("conditional check failed", func(t *testing.T) {
		_, perr := client.PutItem(&v1dynamodb.PutItemInput{
			TableName:           new(integrationTable),
			Item:                map[string]*v1dynamodb.AttributeValue{"pk": {S: new("typed")}},
			ConditionExpression: new("attribute_not_exists(pk)"),
		})

		var ccf *v1dynamodb.ConditionalCheckFailedException
		assert.ErrorAs(t, perr, &ccf)
	})

	t.Run("delete conditional check failed", func(t *testing.T) {
		_, derr := client.DeleteItem(&v1dynamodb.DeleteItemInput{
			TableName:           new(integrationTable),
			Key:                 map[string]*v1dynamodb.AttributeValue{"pk": {S: new("typed")}},
			ConditionExpression: new("attribute_not_exists(pk)"),
		})

		var ccf *v1dynamodb.ConditionalCheckFailedException
		assert.ErrorAs(t, derr, &ccf)
	})

	t.Run("resource not found", func(t *testing.T) {
		_, gerr := client.GetItem(&v1dynamodb.GetItemInput{
			TableName: new("no-such-table"),
			Key:       map[string]*v1dynamodb.AttributeValue{"pk": {S: new("x")}},
		})

		var rnf *v1dynamodb.ResourceNotFoundException
		assert.ErrorAs(t, gerr, &rnf)
	})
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

func newDaxClientWithKey(t *testing.T, endpoint, accessKey string) *daxgo.Dax {
	t.Helper()

	cfg := daxgo.DefaultConfig()
	cfg.HostPorts = []string{endpoint}
	cfg.Region = "us-east-1"
	cfg.Credentials = v1creds.NewStaticCredentials(accessKey, "SECRET", "")
	cfg.RequestTimeout = 5 * time.Second
	cfg.WriteRetries = 0
	cfg.ReadRetries = 0

	client, err := daxgo.New(cfg)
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
			fake := &fakeAuthorizer{grants: grants}

			var authz dax.ResourceAuthorizer = fake
			if tt.noAuthz {
				authz = nil
			}

			_, endpoint := newAuthzFixture(t, !tt.noCluster, authz)
			client := newDaxClientWithKey(t, endpoint, tt.key)

			put := func() error {
				_, err := client.PutItem(&v1dynamodb.PutItemInput{
					TableName: new(integrationTable),
					Item:      map[string]*v1dynamodb.AttributeValue{"pk": {S: new("authz")}},
				})

				return err
			}
			get := func() error {
				_, err := client.GetItem(&v1dynamodb.GetItemInput{
					TableName: new(integrationTable),
					Key:       map[string]*v1dynamodb.AttributeValue{"pk": {S: new("authz")}},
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

	var ae awserr.Error

	require.ErrorAs(t, err, &ae, op)
	assert.Contains(t, ae.Message(), "AccessDeniedException", op)
}

func TestDataPlaneTableDroppedUnderClient(t *testing.T) {
	handler, endpoint := newAuthzFixture(t, false, nil)
	client := newDaxClient(t, endpoint)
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

	key := map[string]*v1dynamodb.AttributeValue{"pk": {S: new("k")}}
	_, err = client.PutItem(&v1dynamodb.PutItemInput{TableName: new(integrationTable), Item: key})
	require.NoError(t, err)

	_, err = client.GetItem(&v1dynamodb.GetItemInput{TableName: new(integrationTable), Key: key})
	require.NoError(t, err)

	_, err = db.DeleteTable(context.Background(), &v2dynamodb.DeleteTableInput{TableName: aws.String(integrationTable)})
	require.NoError(t, err)

	tests := []struct {
		call func() error
		name string
	}{
		{name: "get", call: func() error {
			_, e := client.GetItem(&v1dynamodb.GetItemInput{TableName: new(integrationTable), Key: key})

			return e
		}},
		{name: "put", call: func() error {
			_, e := client.PutItem(&v1dynamodb.PutItemInput{TableName: new(integrationTable), Item: key})

			return e
		}},
		{name: "delete", call: func() error {
			_, e := client.DeleteItem(&v1dynamodb.DeleteItemInput{TableName: new(integrationTable), Key: key})

			return e
		}},
		{name: "query", call: func() error {
			_, e := client.Query(&v1dynamodb.QueryInput{
				TableName:                 new(integrationTable),
				KeyConditionExpression:    new("pk = :p"),
				ExpressionAttributeValues: map[string]*v1dynamodb.AttributeValue{":p": {S: new("k")}},
			})

			return e
		}},
		{name: "scan", call: func() error {
			_, e := client.Scan(&v1dynamodb.ScanInput{TableName: new(integrationTable)})

			return e
		}},
		{name: "update", call: func() error {
			_, e := client.UpdateItem(&v1dynamodb.UpdateItemInput{
				TableName:                 new(integrationTable),
				Key:                       key,
				UpdateExpression:          new("SET a = :v"),
				ExpressionAttributeValues: map[string]*v1dynamodb.AttributeValue{":v": {S: new("x")}},
			})

			return e
		}},
		{name: "batch get", call: func() error {
			_, e := client.BatchGetItem(&v1dynamodb.BatchGetItemInput{
				RequestItems: map[string]*v1dynamodb.KeysAndAttributes{
					integrationTable: {Keys: []map[string]*v1dynamodb.AttributeValue{key}},
				},
			})

			return e
		}},
		{name: "batch write", call: func() error {
			_, e := client.BatchWriteItem(&v1dynamodb.BatchWriteItemInput{
				RequestItems: map[string][]*v1dynamodb.WriteRequest{
					integrationTable: {{PutRequest: &v1dynamodb.PutRequest{Item: key}}},
				},
			})

			return e
		}},
		{name: "transact write", call: func() error {
			_, e := client.TransactWriteItems(&v1dynamodb.TransactWriteItemsInput{
				TransactItems: []*v1dynamodb.TransactWriteItem{
					{Put: &v1dynamodb.Put{TableName: new(integrationTable), Item: key}},
				},
			})

			return e
		}},
		{name: "transact get", call: func() error {
			_, e := client.TransactGetItems(&v1dynamodb.TransactGetItemsInput{
				TransactItems: []*v1dynamodb.TransactGetItem{
					{Get: &v1dynamodb.Get{TableName: new(integrationTable), Key: key}},
				},
			})

			return e
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var rnf *v1dynamodb.ResourceNotFoundException
			require.ErrorAs(t, tt.call(), &rnf)

			otherKey := map[string]*v1dynamodb.AttributeValue{"pk": {S: new("alive")}}
			_, perr := client.PutItem(&v1dynamodb.PutItemInput{TableName: new(other), Item: otherKey})
			require.NoError(t, perr)

			got, gerr := client.GetItem(&v1dynamodb.GetItemInput{TableName: new(other), Key: otherKey})
			require.NoError(t, gerr)
			assert.Equal(t, "alive", *got.Item["pk"].S)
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
	handler, endpoint := newAuthzFixture(t, false, nil)
	enableItemCache(t, handler)
	client := newDaxClient(t, endpoint)
	db := handler.DataPlaneBackend()
	key := map[string]*v1dynamodb.AttributeValue{"pk": {S: new("stale")}}

	_, err := client.PutItem(&v1dynamodb.PutItemInput{TableName: new(integrationTable), Item: key})
	require.NoError(t, err)

	got, err := client.GetItem(&v1dynamodb.GetItemInput{TableName: new(integrationTable), Key: key})
	require.NoError(t, err)
	require.NotEmpty(t, got.Item)

	_, err = db.DeleteTable(context.Background(), &v2dynamodb.DeleteTableInput{TableName: aws.String(integrationTable)})
	require.NoError(t, err)
	createIntegrationTable(t, db)

	got, err = client.GetItem(&v1dynamodb.GetItemInput{TableName: new(integrationTable), Key: key})
	require.NoError(t, err)
	assert.Empty(t, got.Item)
}

func TestDataPlaneCacheKeysDoNotCollide(t *testing.T) {
	handler, endpoint := newAuthzFixture(t, false, nil)
	client := newDaxClient(t, endpoint)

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

	keyA := map[string]*v1dynamodb.AttributeValue{"pk": {S: new("a")}, "sk": {S: new("x|sk=y")}}
	keyB := map[string]*v1dynamodb.AttributeValue{"pk": {S: new("a|sk=x")}, "sk": {S: new("y")}}

	for who, key := range map[string]map[string]*v1dynamodb.AttributeValue{"A": keyA, "B": keyB} {
		item := map[string]*v1dynamodb.AttributeValue{"who": {S: new(who)}}
		maps.Copy(item, key)

		_, err = client.PutItem(&v1dynamodb.PutItemInput{TableName: new("collide"), Item: item})
		require.NoError(t, err)
	}

	for range 2 {
		for who, key := range map[string]map[string]*v1dynamodb.AttributeValue{"A": keyA, "B": keyB} {
			got, gerr := client.GetItem(&v1dynamodb.GetItemInput{TableName: new("collide"), Key: key})
			require.NoError(t, gerr)
			require.NotEmpty(t, got.Item)
			assert.Equal(t, who, *got.Item["who"].S)
		}
	}
}

func TestDataPlaneAuthorizationPerOperation(t *testing.T) {
	const (
		reader  = "grant:read"
		other   = "grant:other"
		itemKey = "perop"
	)

	key := map[string]*v1dynamodb.AttributeValue{"pk": {S: new(itemKey)}}
	tbl := new(integrationTable)

	type op struct {
		call   func(c *daxgo.Dax) error
		name   string
		action string
	}

	ops := []op{
		{name: "query", action: "dax:Query", call: func(c *daxgo.Dax) error {
			_, e := c.Query(&v1dynamodb.QueryInput{
				TableName: tbl, KeyConditionExpression: new("pk = :p"),
				ExpressionAttributeValues: map[string]*v1dynamodb.AttributeValue{":p": {S: new(itemKey)}},
			})

			return e
		}},
		{name: "scan", action: "dax:Scan", call: func(c *daxgo.Dax) error {
			_, e := c.Scan(&v1dynamodb.ScanInput{TableName: tbl})

			return e
		}},
		{name: "update", action: "dax:UpdateItem", call: func(c *daxgo.Dax) error {
			_, e := c.UpdateItem(&v1dynamodb.UpdateItemInput{
				TableName: tbl, Key: key, UpdateExpression: new("SET v = :v"),
				ExpressionAttributeValues: map[string]*v1dynamodb.AttributeValue{":v": {S: new("1")}},
			})

			return e
		}},
		{name: "delete", action: "dax:DeleteItem", call: func(c *daxgo.Dax) error {
			_, e := c.DeleteItem(&v1dynamodb.DeleteItemInput{TableName: tbl, Key: map[string]*v1dynamodb.AttributeValue{
				"pk": {S: new("victim")},
			}})

			return e
		}},
		{name: "batch get", action: "dax:BatchGetItem", call: func(c *daxgo.Dax) error {
			_, e := c.BatchGetItem(&v1dynamodb.BatchGetItemInput{RequestItems: map[string]*v1dynamodb.KeysAndAttributes{
				integrationTable: {Keys: []map[string]*v1dynamodb.AttributeValue{key}},
			}})

			return e
		}},
		{name: "batch write", action: "dax:BatchWriteItem", call: func(c *daxgo.Dax) error {
			_, e := c.BatchWriteItem(&v1dynamodb.BatchWriteItemInput{
				RequestItems: map[string][]*v1dynamodb.WriteRequest{
					integrationTable: {{PutRequest: &v1dynamodb.PutRequest{Item: key}}},
				},
			})

			return e
		}},
		{name: "transact get", action: "dax:GetItem", call: func(c *daxgo.Dax) error {
			_, e := c.TransactGetItems(&v1dynamodb.TransactGetItemsInput{TransactItems: []*v1dynamodb.TransactGetItem{
				{Get: &v1dynamodb.Get{TableName: tbl, Key: key}},
			}})

			return e
		}},
		{name: "transact write", action: "dax:PutItem", call: func(c *daxgo.Dax) error {
			_, e := c.TransactWriteItems(&v1dynamodb.TransactWriteItemsInput{
				TransactItems: []*v1dynamodb.TransactWriteItem{{Put: &v1dynamodb.Put{TableName: tbl, Item: key}}},
			})

			return e
		}},
	}

	for _, tt := range ops {
		t.Run(tt.name, func(t *testing.T) {
			grants := map[string][]string{reader: {tt.action}, other: {"dax:ConditionCheckItem"}}
			_, endpoint := newAuthzFixture(t, true, &fakeAuthorizer{grants: grants})

			assertAccess(t, tt.call(newDaxClientWithKey(t, endpoint, other)), false, tt.name+" denied")
			assertAccess(t, tt.call(newDaxClientWithKey(t, endpoint, reader)), true, tt.name+" allowed")
		})
	}
}

func TestDataPlaneTransactWriteDeniedPerItem(t *testing.T) {
	grants := map[string][]string{"PUTTER": {"dax:PutItem"}}
	handler, endpoint := newAuthzFixture(t, true, &fakeAuthorizer{grants: grants})
	client := newDaxClientWithKey(t, endpoint, "PUTTER")

	_, err := client.TransactWriteItems(&v1dynamodb.TransactWriteItemsInput{
		TransactItems: []*v1dynamodb.TransactWriteItem{
			{Put: &v1dynamodb.Put{
				TableName: new(integrationTable),
				Item:      map[string]*v1dynamodb.AttributeValue{"pk": {S: new("txn-put")}},
			}},
			{Delete: &v1dynamodb.Delete{
				TableName: new(integrationTable),
				Key:       map[string]*v1dynamodb.AttributeValue{"pk": {S: new("txn-del")}},
			}},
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
	grants := map[string][]string{"ADMIN": {"dax:*"}, "WRITER": {"dax:PutItem"}}
	handler, endpoint := newAuthzFixture(t, true, &fakeAuthorizer{grants: grants})
	enableItemCache(t, handler)
	admin := newDaxClientWithKey(t, endpoint, "ADMIN")
	writer := newDaxClientWithKey(t, endpoint, "WRITER")
	key := map[string]*v1dynamodb.AttributeValue{"pk": {S: new("cached")}}

	_, err := admin.PutItem(&v1dynamodb.PutItemInput{TableName: new(integrationTable), Item: key})
	require.NoError(t, err)

	for range 2 {
		got, gerr := admin.GetItem(&v1dynamodb.GetItemInput{TableName: new(integrationTable), Key: key})
		require.NoError(t, gerr)
		require.NotEmpty(t, got.Item)
	}

	_, err = writer.GetItem(&v1dynamodb.GetItemInput{TableName: new(integrationTable), Key: key})
	assertAccess(t, err, false, "cached get by principal without dax:GetItem")

	missing := map[string]*v1dynamodb.AttributeValue{"pk": {S: new("absent")}}

	for range 2 {
		got, gerr := admin.GetItem(&v1dynamodb.GetItemInput{TableName: new(integrationTable), Key: missing})
		require.NoError(t, gerr)
		require.Empty(t, got.Item)
	}

	_, err = writer.GetItem(&v1dynamodb.GetItemInput{TableName: new(integrationTable), Key: missing})
	assertAccess(t, err, false, "negative cache hit by principal without dax:GetItem")
}

func TestDataPlaneAdmitProbeDenied(t *testing.T) {
	grants := map[string][]string{"NOBODY": {}}
	_, endpoint := newAuthzFixture(t, true, &fakeAuthorizer{grants: grants})
	client := newDaxClientWithKey(t, endpoint, "NOBODY")

	_, err := client.GetItem(&v1dynamodb.GetItemInput{
		TableName: new("no-such-table"),
		Key:       map[string]*v1dynamodb.AttributeValue{"pk": {S: new("x")}},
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
