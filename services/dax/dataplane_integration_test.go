package dax_test

import (
	"context"
	"testing"

	daxv2 "github.com/aws/aws-dax-go-v2/dax"
	"github.com/aws/aws-sdk-go-v2/aws"
	v2dynamodb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	v2types "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/dax"
	ddb "github.com/blackbirdworks/gopherstack/services/dynamodb"
)

const integrationTable = "dax-integration"

// newDataPlaneFixture starts a DAX data-plane listener on an ephemeral port with
// a single table created in its backing DynamoDB store. It returns the bound
// "dax://host:port" endpoint.
func newDataPlaneFixture(t *testing.T) string {
	t.Helper()

	handler := dax.NewHandler(dax.NewInMemoryBackend("000000000000", "us-east-1"))
	dp := handler.EnableDataPlane(context.TODO(), "127.0.0.1:0")

	if err := handler.StartWorker(context.Background()); err != nil {
		t.Fatalf("start data plane: %v", err)
	}

	t.Cleanup(func() { handler.Shutdown(context.Background()) })

	createIntegrationTable(t, handler.DataPlaneBackend())

	addr := dp.Addr()
	if addr == nil {
		t.Fatal("data plane has no bound address")
	}

	return "dax://" + addr.String()
}

func createIntegrationTable(t *testing.T, backend interface {
	CreateTable(context.Context, *v2dynamodb.CreateTableInput) (*v2dynamodb.CreateTableOutput, error)
},
) {
	t.Helper()

	_, err := backend.CreateTable(context.Background(), &v2dynamodb.CreateTableInput{
		TableName: aws.String(integrationTable),
		KeySchema: []v2types.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: v2types.KeyTypeHash},
		},
		AttributeDefinitions: []v2types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: v2types.ScalarAttributeTypeS},
		},
		BillingMode: v2types.BillingModePayPerRequest,
	})
	if err != nil {
		t.Fatalf("create table: %v", err)
	}
}

const rangeTable = "dax-integration-range"

// newRangeFixture starts a listener whose backing store has both the hash-only
// integration table and a hash+numeric-range table, exercising the lexdecimal
// range-key codec end to end.
func newRangeFixture(t *testing.T) string {
	t.Helper()

	handler := dax.NewHandler(dax.NewInMemoryBackend("000000000000", "us-east-1"))
	dp := handler.EnableDataPlane(context.TODO(), "127.0.0.1:0")

	if err := handler.StartWorker(context.Background()); err != nil {
		t.Fatalf("start data plane: %v", err)
	}

	t.Cleanup(func() { handler.Shutdown(context.Background()) })

	createIntegrationTable(t, handler.DataPlaneBackend())
	createRangeTable(t, handler.DataPlaneBackend())

	addr := dp.Addr()
	if addr == nil {
		t.Fatal("data plane has no bound address")
	}

	return "dax://" + addr.String()
}

func createRangeTable(t *testing.T, backend interface {
	CreateTable(context.Context, *v2dynamodb.CreateTableInput) (*v2dynamodb.CreateTableOutput, error)
},
) {
	t.Helper()

	_, err := backend.CreateTable(context.Background(), &v2dynamodb.CreateTableInput{
		TableName: aws.String(rangeTable),
		KeySchema: []v2types.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: v2types.KeyTypeHash},
			{AttributeName: aws.String("sk"), KeyType: v2types.KeyTypeRange},
		},
		AttributeDefinitions: []v2types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: v2types.ScalarAttributeTypeS},
			{AttributeName: aws.String("sk"), AttributeType: v2types.ScalarAttributeTypeN},
		},
		BillingMode: v2types.BillingModePayPerRequest,
	})
	if err != nil {
		t.Fatalf("create range table: %v", err)
	}
}

func v2Num(n string) v2types.AttributeValue { return &v2types.AttributeValueMemberN{Value: n} }

func pkKey(pk string) map[string]v2types.AttributeValue {
	return map[string]v2types.AttributeValue{"pk": v2Str(pk)}
}

func putItem(t *testing.T, c *daxv2.Dax, table string, item map[string]v2types.AttributeValue) {
	t.Helper()

	_, err := c.PutItem(t.Context(), &v2dynamodb.PutItemInput{TableName: aws.String(table), Item: item})
	require.NoError(t, err)
}

func attrString(t *testing.T, item map[string]v2types.AttributeValue, key string) string {
	t.Helper()

	av, ok := item[key].(*v2types.AttributeValueMemberS)
	require.Truef(t, ok, "attribute %q missing or not a string: %#v", key, item[key])

	return av.Value
}

func attrNumber(t *testing.T, item map[string]v2types.AttributeValue, key string) string {
	t.Helper()

	av, ok := item[key].(*v2types.AttributeValueMemberN)
	require.Truef(t, ok, "attribute %q missing or not a number: %#v", key, item[key])

	return av.Value
}

func seedRangeItems(t *testing.T, client *daxv2.Dax) {
	t.Helper()

	for _, row := range []struct{ sk, label string }{{"10", "drop"}, {"20", "drop"}, {"30", "keep"}} {
		putItem(t, client, rangeTable, map[string]v2types.AttributeValue{
			"pk": v2Str("g1"), "sk": v2Num(row.sk), "label": v2Str(row.label),
		})
	}
}

func TestDataPlaneItemRoundTrip(t *testing.T) {
	t.Parallel()

	t.Run("put get all types", func(t *testing.T) {
		t.Parallel()

		client := newDaxV2Client(t, newDataPlaneFixture(t))
		putItem(t, client, integrationTable, map[string]v2types.AttributeValue{
			"pk":    v2Str("user#1"),
			"name":  v2Str("Ada"),
			"score": v2Num("42"),
			"admin": &v2types.AttributeValueMemberBOOL{Value: true},
		})

		out, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
			TableName: aws.String(integrationTable), Key: pkKey("user#1"),
		})
		require.NoError(t, err)
		assert.Equal(t, "user#1", attrString(t, out.Item, "pk"))
		assert.Equal(t, "Ada", attrString(t, out.Item, "name"))
		assert.Equal(t, "42", attrNumber(t, out.Item, "score"))
		assert.Equal(t, &v2types.AttributeValueMemberBOOL{Value: true}, out.Item["admin"])
	})

	t.Run("missing item", func(t *testing.T) {
		t.Parallel()

		client := newDaxV2Client(t, newDataPlaneFixture(t))

		out, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
			TableName: aws.String(integrationTable), Key: pkKey("missing"),
		})
		require.NoError(t, err)
		assert.Empty(t, out.Item)
	})

	t.Run("delete", func(t *testing.T) {
		t.Parallel()

		client := newDaxV2Client(t, newDataPlaneFixture(t))
		putItem(t, client, integrationTable, pkKey("doomed"))

		_, err := client.DeleteItem(t.Context(), &v2dynamodb.DeleteItemInput{
			TableName: aws.String(integrationTable), Key: pkKey("doomed"),
		})
		require.NoError(t, err)

		out, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
			TableName: aws.String(integrationTable), Key: pkKey("doomed"),
		})
		require.NoError(t, err)
		assert.Empty(t, out.Item)
	})

	t.Run("numeric range key", func(t *testing.T) {
		t.Parallel()

		client := newDaxV2Client(t, newRangeFixture(t))

		for _, sk := range []string{"-12.5", "0", "42", "1000000"} {
			putItem(t, client, rangeTable, map[string]v2types.AttributeValue{
				"pk": v2Str("rt"), "sk": v2Num(sk), "note": v2Str("v" + sk),
			})

			out, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
				TableName: aws.String(rangeTable),
				Key:       map[string]v2types.AttributeValue{"pk": v2Str("rt"), "sk": v2Num(sk)},
			})
			require.NoError(t, err)
			assert.Equal(t, sk, attrNumber(t, out.Item, "sk"))
			assert.Equal(t, "v"+sk, attrString(t, out.Item, "note"))
		}
	})
}

func TestDataPlaneUpdateItem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		wantAttrs map[string]string
		name      string
		rv        v2types.ReturnValue
		seed      string
		setTo     string
	}{
		{name: "no return values", seed: "1", setTo: "99"},
		{
			name:      "all new",
			rv:        v2types.ReturnValueAllNew,
			seed:      "5",
			setTo:     "7",
			wantAttrs: map[string]string{"count": "7"},
		},
		{
			name:      "updated new",
			rv:        v2types.ReturnValueUpdatedNew,
			seed:      "1",
			setTo:     "2",
			wantAttrs: map[string]string{"count": "2"},
		},
		{
			name:      "updated old",
			rv:        v2types.ReturnValueUpdatedOld,
			seed:      "1",
			setTo:     "2",
			wantAttrs: map[string]string{"count": "1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newDaxV2Client(t, newDataPlaneFixture(t))
			putItem(t, client, integrationTable, map[string]v2types.AttributeValue{
				"pk": v2Str("user#u"), "count": v2Num(tt.seed),
			})

			out, err := client.UpdateItem(t.Context(), &v2dynamodb.UpdateItemInput{
				TableName:                aws.String(integrationTable),
				Key:                      pkKey("user#u"),
				UpdateExpression:         aws.String("SET #c = :c, nickname = :n"),
				ExpressionAttributeNames: map[string]string{"#c": "count"},
				ExpressionAttributeValues: map[string]v2types.AttributeValue{
					":c": v2Num(tt.setTo), ":n": v2Str("ace"),
				},
				ReturnValues: tt.rv,
			})
			require.NoError(t, err)

			if tt.rv == v2types.ReturnValueAllNew {
				assert.Equal(t, tt.setTo, attrNumber(t, out.Attributes, "count"))
			}

			if tt.rv == v2types.ReturnValueUpdatedNew || tt.rv == v2types.ReturnValueUpdatedOld {
				assert.Equal(t, tt.wantAttrs["count"], attrNumber(t, out.Attributes, "count"))
				assert.NotContains(t, out.Attributes, "pk", "UPDATED_* must not echo the key")
			}

			got, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
				TableName: aws.String(integrationTable), Key: pkKey("user#u"),
			})
			require.NoError(t, err)
			assert.Equal(t, tt.setTo, attrNumber(t, got.Item, "count"))
			assert.Equal(t, "ace", attrString(t, got.Item, "nickname"))
		})
	}
}

func TestDataPlaneQueryAndScan(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run   func(t *testing.T, c *daxv2.Dax) []map[string]v2types.AttributeValue
		check func(t *testing.T, items []map[string]v2types.AttributeValue)
		name  string
	}{
		{
			name: "query projection",
			run: func(t *testing.T, c *daxv2.Dax,
			) []map[string]v2types.AttributeValue {
				t.Helper()

				out, err := c.Query(t.Context(), &v2dynamodb.QueryInput{
					TableName:                 aws.String(rangeTable),
					KeyConditionExpression:    aws.String("pk = :p"),
					ProjectionExpression:      aws.String("sk, label"),
					ExpressionAttributeValues: map[string]v2types.AttributeValue{":p": v2Str("g1")},
				})
				require.NoError(t, err)

				return out.Items
			},
			check: func(t *testing.T, items []map[string]v2types.AttributeValue) {
				t.Helper()

				require.Len(t, items, 3)

				for _, item := range items {
					assert.Contains(t, item, "sk")
					assert.Contains(t, item, "label")
					assert.NotContains(t, item, "pk")
				}
			},
		},
		{
			name: "scan projection with name placeholder",
			run: func(t *testing.T, c *daxv2.Dax,
			) []map[string]v2types.AttributeValue {
				t.Helper()

				out, err := c.Scan(t.Context(), &v2dynamodb.ScanInput{
					TableName:                aws.String(rangeTable),
					ProjectionExpression:     aws.String("#l"),
					ExpressionAttributeNames: map[string]string{"#l": "label"},
				})
				require.NoError(t, err)

				return out.Items
			},
			check: func(t *testing.T, items []map[string]v2types.AttributeValue) {
				t.Helper()

				require.Len(t, items, 3)

				for _, item := range items {
					require.Len(t, item, 1)
					assert.Contains(t, item, "label")
				}
			},
		},
		{
			name: "query numeric range condition",
			run: func(t *testing.T, c *daxv2.Dax,
			) []map[string]v2types.AttributeValue {
				t.Helper()

				out, err := c.Query(t.Context(), &v2dynamodb.QueryInput{
					TableName:              aws.String(rangeTable),
					KeyConditionExpression: aws.String("pk = :p AND sk > :s"),
					ExpressionAttributeValues: map[string]v2types.AttributeValue{
						":p": v2Str("g1"), ":s": v2Num("10"),
					},
				})
				require.NoError(t, err)

				return out.Items
			},
			check: func(t *testing.T, items []map[string]v2types.AttributeValue) {
				t.Helper()

				require.Len(t, items, 2)
				assert.Equal(t, "20", attrNumber(t, items[0], "sk"))
				assert.Equal(t, "30", attrNumber(t, items[1], "sk"))
			},
		},
		{
			name: "query filter",
			run: func(t *testing.T, c *daxv2.Dax,
			) []map[string]v2types.AttributeValue {
				t.Helper()

				out, err := c.Query(t.Context(), &v2dynamodb.QueryInput{
					TableName:              aws.String(rangeTable),
					KeyConditionExpression: aws.String("pk = :p"),
					FilterExpression:       aws.String("label = :l"),
					ExpressionAttributeValues: map[string]v2types.AttributeValue{
						":p": v2Str("g1"), ":l": v2Str("keep"),
					},
				})
				require.NoError(t, err)

				return out.Items
			},
			check: func(t *testing.T, items []map[string]v2types.AttributeValue) {
				t.Helper()

				require.Len(t, items, 1)
				assert.Equal(t, "30", attrNumber(t, items[0], "sk"))
			},
		},
		{
			name: "scan filter",
			run: func(t *testing.T, c *daxv2.Dax,
			) []map[string]v2types.AttributeValue {
				t.Helper()

				out, err := c.Scan(t.Context(), &v2dynamodb.ScanInput{
					TableName:                 aws.String(rangeTable),
					FilterExpression:          aws.String("sk >= :min"),
					ExpressionAttributeValues: map[string]v2types.AttributeValue{":min": v2Num("20")},
				})
				require.NoError(t, err)

				return out.Items
			},
			check: func(t *testing.T, items []map[string]v2types.AttributeValue) {
				t.Helper()

				assert.Len(t, items, 2)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newDaxV2Client(t, newRangeFixture(t))
			seedRangeItems(t, client)
			tt.check(t, tt.run(t, client))
		})
	}
}

func TestDataPlaneTransact(t *testing.T) {
	t.Parallel()

	t.Run("write put and update then get", func(t *testing.T) {
		t.Parallel()

		client := newDaxV2Client(t, newDataPlaneFixture(t))
		putItem(
			t,
			client,
			integrationTable,
			map[string]v2types.AttributeValue{"pk": v2Str("tx#b"), "count": v2Num("1")},
		)

		_, err := client.TransactWriteItems(t.Context(), &v2dynamodb.TransactWriteItemsInput{
			TransactItems: []v2types.TransactWriteItem{
				{Put: &v2types.Put{
					TableName: aws.String(integrationTable),
					Item:      map[string]v2types.AttributeValue{"pk": v2Str("tx#a"), "name": v2Str("alpha")},
				}},
				{Update: &v2types.Update{
					TableName:                 aws.String(integrationTable),
					Key:                       pkKey("tx#b"),
					UpdateExpression:          aws.String("SET #c = :c"),
					ExpressionAttributeNames:  map[string]string{"#c": "count"},
					ExpressionAttributeValues: map[string]v2types.AttributeValue{":c": v2Num("9")},
				}},
			},
		})
		require.NoError(t, err)

		out, err := client.TransactGetItems(t.Context(), &v2dynamodb.TransactGetItemsInput{
			TransactItems: []v2types.TransactGetItem{
				{Get: &v2types.Get{TableName: aws.String(integrationTable), Key: pkKey("tx#a")}},
				{Get: &v2types.Get{TableName: aws.String(integrationTable), Key: pkKey("tx#b")}},
			},
		})
		require.NoError(t, err)
		require.Len(t, out.Responses, 2)
		assert.Equal(t, "tx#a", attrString(t, out.Responses[0].Item, "pk"))
		assert.Equal(t, "alpha", attrString(t, out.Responses[0].Item, "name"))
		assert.Equal(t, "9", attrNumber(t, out.Responses[1].Item, "count"))
	})

	t.Run("get projection", func(t *testing.T) {
		t.Parallel()

		client := newDaxV2Client(t, newDataPlaneFixture(t))
		putItem(t, client, integrationTable, map[string]v2types.AttributeValue{
			"pk": v2Str("txp#1"), "name": v2Str("zed"), "score": v2Num("3"),
		})

		out, err := client.TransactGetItems(t.Context(), &v2dynamodb.TransactGetItemsInput{
			TransactItems: []v2types.TransactGetItem{{Get: &v2types.Get{
				TableName:                aws.String(integrationTable),
				Key:                      pkKey("txp#1"),
				ProjectionExpression:     aws.String("#n"),
				ExpressionAttributeNames: map[string]string{"#n": "name"},
			}}},
		})
		require.NoError(t, err)
		require.Len(t, out.Responses, 1)
		assert.Equal(t, map[string]v2types.AttributeValue{"name": v2Str("zed")}, out.Responses[0].Item)
	})

	t.Run("condition check fails and rolls back", func(t *testing.T) {
		t.Parallel()

		client := newDaxV2Client(t, newDataPlaneFixture(t))
		putItem(t, client, integrationTable, map[string]v2types.AttributeValue{
			"pk": v2Str("txc#guard"), "state": v2Str("locked"),
		})

		_, err := client.TransactWriteItems(t.Context(), &v2dynamodb.TransactWriteItemsInput{
			TransactItems: []v2types.TransactWriteItem{
				{ConditionCheck: &v2types.ConditionCheck{
					TableName:                 aws.String(integrationTable),
					Key:                       pkKey("txc#guard"),
					ConditionExpression:       aws.String("#s = :open"),
					ExpressionAttributeNames:  map[string]string{"#s": "state"},
					ExpressionAttributeValues: map[string]v2types.AttributeValue{":open": v2Str("open")},
				}},
				{Put: &v2types.Put{TableName: aws.String(integrationTable), Item: pkKey("txc#new")}},
			},
		})

		var tc *v2types.TransactionCanceledException
		require.ErrorAs(t, err, &tc)

		got, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
			TableName: aws.String(integrationTable), Key: pkKey("txc#new"),
		})
		require.NoError(t, err)
		assert.Empty(t, got.Item)
	})
}

func TestDataPlaneProjectionExpression(t *testing.T) {
	t.Parallel()

	client := newDaxV2Client(t, newDataPlaneFixture(t))
	putItem(t, client, integrationTable, map[string]v2types.AttributeValue{
		"pk": v2Str("proj#1"), "name": v2Str("Ada"), "age": v2Num("25"), "hidden": v2Str("secret"),
	})

	out, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
		TableName:                aws.String(integrationTable),
		Key:                      pkKey("proj#1"),
		ProjectionExpression:     aws.String("#n, age"),
		ExpressionAttributeNames: map[string]string{"#n": "name"},
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]v2types.AttributeValue{"name": v2Str("Ada"), "age": v2Num("25")}, out.Item)
}

func TestDataPlaneSharedBackendUpdateSemantics(t *testing.T) {
	t.Parallel()

	tests := []struct {
		item       map[string]v2types.AttributeValue
		values     map[string]v2types.AttributeValue
		names      map[string]string
		name       string
		expr       string
		errMsg     string
		wantAbsent string
		wantKept   string
	}{
		{
			name:     "add on string operand",
			item:     map[string]v2types.AttributeValue{"pk": v2Str("u"), "version": v2Str("9007199254740993")},
			expr:     "ADD #v :one",
			names:    map[string]string{"#v": "version"},
			values:   map[string]v2types.AttributeValue{":one": v2Num("1")},
			errMsg:   "An operand in the update expression has an incorrect data type",
			wantKept: "version",
		},
		{
			name: "delete last set member",
			item: map[string]v2types.AttributeValue{
				"pk": v2Str("u"), "ids": &v2types.AttributeValueMemberSS{Value: []string{"a"}},
			},
			expr: "DELETE ids :ids",
			values: map[string]v2types.AttributeValue{
				":ids": &v2types.AttributeValueMemberSS{Value: []string{"a"}},
			},
			wantAbsent: "ids",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			endpoint, db := newSharedFixture(t, "us-east-1")
			createSharedTable(t, db, "us-east-1")
			client := newDaxV2Client(t, endpoint)
			putItem(t, client, sharedTable, tt.item)

			_, err := client.UpdateItem(t.Context(), &v2dynamodb.UpdateItemInput{
				TableName:                 aws.String(sharedTable),
				Key:                       pkKey("u"),
				UpdateExpression:          &tt.expr,
				ExpressionAttributeNames:  tt.names,
				ExpressionAttributeValues: tt.values,
			})

			if tt.errMsg != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "ValidationException")
				assert.Contains(t, err.Error(), tt.errMsg)
			} else {
				require.NoError(t, err)
			}

			item := sharedGet(t, db, "us-east-1", "u")
			require.Contains(t, item, "pk")

			if tt.wantAbsent != "" {
				assert.NotContains(t, item, tt.wantAbsent)
			}

			if tt.wantKept != "" {
				assert.Contains(t, item, tt.wantKept)
			}
		})
	}
}

func newSharedFixture(t *testing.T, region string) (string, *ddb.InMemoryDB) {
	t.Helper()

	handler := dax.NewHandler(dax.NewInMemoryBackend("000000000000", region))
	dp := handler.EnableDataPlane(context.Background(), "127.0.0.1:0")
	db := ddb.NewInMemoryDB()
	handler.SetDynamoDBBackend(db)

	require.NoError(t, handler.StartWorker(context.Background()))
	t.Cleanup(func() { handler.Shutdown(context.Background()) })

	return "dax://" + dp.Addr().String(), db
}
