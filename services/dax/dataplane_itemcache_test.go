package dax_test

import (
	"context"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	daxv2 "github.com/aws/aws-dax-go-v2/dax"
	"github.com/aws/aws-sdk-go-v2/aws"
	v2dynamodb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	v2types "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/dax"
	ddb "github.com/blackbirdworks/gopherstack/services/dynamodb"
)

const cacheTTL = 200 * time.Millisecond

type testClock struct{ ns atomic.Int64 }

func newTestClock() *testClock {
	c := &testClock{}
	c.ns.Store(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano())

	return c
}

func (c *testClock) Now() time.Time { return time.Unix(0, c.ns.Load()).UTC() }

func (c *testClock) Advance(d time.Duration) { c.ns.Add(int64(d)) }

// cacheFixture is a data plane over a shared DynamoDB store with a fake item-cache clock.
type cacheFixture struct {
	handler  *dax.Handler
	backend  *dax.InMemoryBackend
	db       *ddb.InMemoryDB
	clock    *testClock
	endpoint string
}

func newCacheFixture(t *testing.T) *cacheFixture {
	t.Helper()

	backend := dax.NewInMemoryBackend("000000000000", "us-east-1")
	handler := dax.NewHandler(backend)
	dp := handler.EnableDataPlane(context.Background(), "127.0.0.1:0")
	db := ddb.NewInMemoryDB()
	handler.SetDynamoDBBackend(db)

	clk := newTestClock()
	dax.SetDataPlaneClockForTest(dp, clk.Now)

	require.NoError(t, handler.StartWorker(context.Background()))
	t.Cleanup(func() { handler.Shutdown(context.Background()) })

	createV2Table(t, db)

	return &cacheFixture{
		handler: handler, backend: backend, db: db, clock: clk, endpoint: "dax://" + dp.Addr().String(),
	}
}

// enable puts a cluster on a custom parameter group whose record-ttl-millis is explicitly set.
func (f *cacheFixture) enable(t *testing.T, ttl time.Duration) {
	t.Helper()

	_, err := f.backend.CreateParameterGroup("cached", "cache on")
	require.NoError(t, err)
	_, err = f.backend.CreateCluster(dax.CreateClusterInput{
		ClusterName: "c1", NodeType: "dax.r5.large", ReplicationFactor: 1,
		IamRoleArn: "arn:aws:iam::000000000000:role/DAXRole", ParameterGroupName: "cached",
	})
	require.NoError(t, err)
	f.setTTL(t, ttl)
}

func (f *cacheFixture) setTTL(t *testing.T, ttl time.Duration) {
	t.Helper()

	_, err := f.backend.UpdateParameterGroup(dax.UpdateParameterGroupInput{
		ParameterGroupName: "cached",
		ParameterNameValues: []dax.ParameterNameValue{
			{ParameterName: "record-ttl-millis", ParameterValue: strconv.FormatInt(ttl.Milliseconds(), 10)},
		},
	})
	require.NoError(t, err)
}

func (f *cacheFixture) direct(t *testing.T, pk, v string) {
	t.Helper()

	item := v2Key(pk, "s")
	item["v"] = v2Str(v)
	v2DirectPut(t, f.db, item)
}

// cacheClient is the DAX client surface the cache scenarios drive, over either client library.
type cacheClient interface {
	get(t *testing.T, pk string, consistent bool) (string, bool)
	batchGet(t *testing.T, pk string, consistent bool) (string, bool)
	put(t *testing.T, pk, v string)
	del(t *testing.T, pk string)
	batchPut(t *testing.T, pk, v string)
	batchDel(t *testing.T, pk string)
	transactPut(t *testing.T, pk, v string)
	transactDel(t *testing.T, pk string)
}

type v2CacheClient struct{ c *daxv2.Dax }

func (c v2CacheClient) val(item map[string]v2types.AttributeValue) (string, bool) {
	if len(item) == 0 {
		return "", false
	}

	return item["v"].(*v2types.AttributeValueMemberS).Value, true
}

func (c v2CacheClient) get(t *testing.T, pk string, consistent bool) (string, bool) {
	t.Helper()

	out, err := c.c.GetItem(t.Context(), &v2dynamodb.GetItemInput{
		TableName: aws.String(v2Table), Key: v2Key(pk, "s"), ConsistentRead: aws.Bool(consistent),
	})
	require.NoError(t, err)

	return c.val(out.Item)
}

func (c v2CacheClient) batchGet(t *testing.T, pk string, consistent bool) (string, bool) {
	t.Helper()

	out, err := c.c.BatchGetItem(t.Context(), &v2dynamodb.BatchGetItemInput{
		RequestItems: map[string]v2types.KeysAndAttributes{
			v2Table: {Keys: []map[string]v2types.AttributeValue{v2Key(pk, "s")}, ConsistentRead: aws.Bool(consistent)},
		},
	})
	require.NoError(t, err)

	items := out.Responses[v2Table]
	if len(items) == 0 {
		return "", false
	}

	require.Len(t, items, 1)

	return c.val(items[0])
}

func (c v2CacheClient) put(t *testing.T, pk, v string) {
	t.Helper()

	item := v2Key(pk, "s")
	item["v"] = v2Str(v)
	_, err := c.c.PutItem(t.Context(), &v2dynamodb.PutItemInput{TableName: aws.String(v2Table), Item: item})
	require.NoError(t, err)
}

func (c v2CacheClient) update(t *testing.T, pk, v string) {
	t.Helper()

	_, err := c.c.UpdateItem(t.Context(), &v2dynamodb.UpdateItemInput{
		TableName: aws.String(v2Table), Key: v2Key(pk, "s"),
		UpdateExpression:          aws.String("SET v = :v"),
		ExpressionAttributeValues: map[string]v2types.AttributeValue{":v": v2Str(v)},
	})
	require.NoError(t, err)
}

func (c v2CacheClient) transactUpdate(t *testing.T, pk, v string) {
	t.Helper()

	_, err := c.c.TransactWriteItems(t.Context(), &v2dynamodb.TransactWriteItemsInput{
		TransactItems: []v2types.TransactWriteItem{{Update: &v2types.Update{
			TableName: aws.String(v2Table), Key: v2Key(pk, "s"),
			UpdateExpression:          aws.String("SET v = :v"),
			ExpressionAttributeValues: map[string]v2types.AttributeValue{":v": v2Str(v)},
		}}},
	})
	require.NoError(t, err)
}

func (c v2CacheClient) del(t *testing.T, pk string) {
	t.Helper()

	_, err := c.c.DeleteItem(
		t.Context(),
		&v2dynamodb.DeleteItemInput{TableName: aws.String(v2Table), Key: v2Key(pk, "s")},
	)
	require.NoError(t, err)
}

func (c v2CacheClient) batchPut(t *testing.T, pk, v string) {
	t.Helper()

	item := v2Key(pk, "s")
	item["v"] = v2Str(v)
	_, err := c.c.BatchWriteItem(t.Context(), &v2dynamodb.BatchWriteItemInput{
		RequestItems: map[string][]v2types.WriteRequest{v2Table: {{PutRequest: &v2types.PutRequest{Item: item}}}},
	})
	require.NoError(t, err)
}

func (c v2CacheClient) batchDel(t *testing.T, pk string) {
	t.Helper()

	_, err := c.c.BatchWriteItem(t.Context(), &v2dynamodb.BatchWriteItemInput{
		RequestItems: map[string][]v2types.WriteRequest{
			v2Table: {{DeleteRequest: &v2types.DeleteRequest{Key: v2Key(pk, "s")}}},
		},
	})
	require.NoError(t, err)
}

func (c v2CacheClient) transactPut(t *testing.T, pk, v string) {
	t.Helper()

	item := v2Key(pk, "s")
	item["v"] = v2Str(v)
	_, err := c.c.TransactWriteItems(t.Context(), &v2dynamodb.TransactWriteItemsInput{
		TransactItems: []v2types.TransactWriteItem{{Put: &v2types.Put{TableName: aws.String(v2Table), Item: item}}},
	})
	require.NoError(t, err)
}

func (c v2CacheClient) transactDel(t *testing.T, pk string) {
	t.Helper()

	_, err := c.c.TransactWriteItems(t.Context(), &v2dynamodb.TransactWriteItemsInput{
		TransactItems: []v2types.TransactWriteItem{
			{Delete: &v2types.Delete{TableName: aws.String(v2Table), Key: v2Key(pk, "s")}},
		},
	})
	require.NoError(t, err)
}

// withCacheClient runs fn on a fresh fixture with a DAX client.
func withCacheClient(t *testing.T, fn func(t *testing.T, f *cacheFixture, c cacheClient)) {
	t.Helper()

	f := newCacheFixture(t)
	fn(t, f, v2CacheClient{newDaxV2Client(t, f.endpoint)})
}

func readers(c cacheClient) map[string]func(t *testing.T, pk string, consistent bool) (string, bool) {
	return map[string]func(t *testing.T, pk string, consistent bool) (string, bool){
		"get": c.get, "batchget": c.batchGet,
	}
}

func TestItemCacheServesStaleUntilTTL(t *testing.T) {
	t.Parallel()

	for _, op := range []string{"get", "batchget"} {
		t.Run(op, func(t *testing.T) {
			t.Parallel()

			withCacheClient(t, func(t *testing.T, f *cacheFixture, c cacheClient) {
				t.Helper()

				read := readers(c)[op]

				f.enable(t, cacheTTL)
				f.direct(t, "k", "old")

				v, ok := read(t, "k", false)
				require.True(t, ok)
				assert.Equal(t, "old", v)

				f.direct(t, "k", "new")
				v, _ = read(t, "k", false)
				assert.Equal(t, "old", v, "direct write leaves the cache stale")

				f.clock.Advance(cacheTTL - time.Millisecond)
				v, _ = read(t, "k", false)
				assert.Equal(t, "old", v, "still within the TTL")

				f.clock.Advance(time.Millisecond)
				v, _ = read(t, "k", false)
				assert.Equal(t, "new", v, "expired entry reads through")
			})
		})
	}
}

func TestItemCacheNegativeEntry(t *testing.T) {
	t.Parallel()

	for _, op := range []string{"get", "batchget"} {
		t.Run(op, func(t *testing.T) {
			t.Parallel()

			withCacheClient(t, func(t *testing.T, f *cacheFixture, c cacheClient) {
				t.Helper()

				read := readers(c)[op]

				f.enable(t, cacheTTL)

				_, ok := read(t, "k", false)
				require.False(t, ok)

				f.direct(t, "k", "late")
				_, ok = read(t, "k", false)
				assert.False(t, ok, "a missing item is cached too")

				f.clock.Advance(cacheTTL)
				v, ok := read(t, "k", false)
				require.True(t, ok)
				assert.Equal(t, "late", v)
			})
		})
	}
}

func TestItemCacheConsistentReadBypass(t *testing.T) {
	t.Parallel()

	for _, op := range []string{"get", "batchget"} {
		t.Run(op, func(t *testing.T) {
			t.Parallel()

			withCacheClient(t, func(t *testing.T, f *cacheFixture, c cacheClient) {
				t.Helper()

				read := readers(c)[op]

				f.enable(t, cacheTTL)
				f.direct(t, "k", "a")

				v, _ := read(t, "k", true)
				assert.Equal(t, "a", v)

				f.direct(t, "k", "b")
				v, _ = read(t, "k", false)
				assert.Equal(t, "b", v, "a consistent read must not fill the cache")

				f.direct(t, "k", "c")
				v, _ = read(t, "k", true)
				assert.Equal(t, "c", v, "a consistent read bypasses a cached entry")

				v, _ = read(t, "k", false)
				assert.Equal(t, "b", v, "and does not refresh it")
			})
		})
	}
}

func TestItemCacheWriteThrough(t *testing.T) {
	t.Parallel()

	tests := []struct {
		write func(t *testing.T, c cacheClient)
		name  string
		want  string
		found bool
	}{
		{name: "put", write: func(t *testing.T, c cacheClient) {
			t.Helper()
			c.put(t, "k", "w")
		}, want: "w", found: true},
		{name: "delete", write: func(t *testing.T, c cacheClient) {
			t.Helper()
			c.del(t, "k")
		}},
		{
			name: "batch put",
			write: func(t *testing.T, c cacheClient) {
				t.Helper()
				c.batchPut(t, "k", "w")
			},
			want:  "w",
			found: true,
		},
		{name: "batch delete", write: func(t *testing.T, c cacheClient) {
			t.Helper()
			c.batchDel(t, "k")
		}},
		{
			name: "transact put",
			write: func(t *testing.T, c cacheClient) {
				t.Helper()
				c.transactPut(t, "k", "w")
			},
			want:  "w",
			found: true,
		},
		{name: "transact delete", write: func(t *testing.T, c cacheClient) {
			t.Helper()
			c.transactDel(t, "k")
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			withCacheClient(t, func(t *testing.T, f *cacheFixture, c cacheClient) {
				t.Helper()

				f.enable(t, cacheTTL)
				f.direct(t, "k", "old")

				_, _ = c.get(t, "k", false)

				tt.write(t, c)
				f.direct(t, "k", "sneaky")

				v, ok := c.get(t, "k", false)
				assert.Equal(t, tt.found, ok)
				assert.Equal(t, tt.want, v, "the DAX write replaced the cached entry; the direct write did not")
			})
		})
	}
}

func TestItemCacheWriteThroughUpdates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		write func(t *testing.T, c v2CacheClient)
		name  string
	}{
		{name: "update", write: func(t *testing.T, c v2CacheClient) {
			t.Helper()
			c.update(t, "k", "w")
		}},
		{name: "transact update", write: func(t *testing.T, c v2CacheClient) {
			t.Helper()
			c.transactUpdate(t, "k", "w")
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newCacheFixture(t)
			c := v2CacheClient{newDaxV2Client(t, f.endpoint)}

			f.enable(t, cacheTTL)
			f.direct(t, "k", "old")
			_, _ = c.get(t, "k", false)

			tt.write(t, c)
			f.direct(t, "k", "sneaky")

			v, ok := c.get(t, "k", false)
			require.True(t, ok)
			assert.Equal(t, "w", v)
		})
	}
}

func TestItemCachePassThroughByDefault(t *testing.T) {
	t.Parallel()

	tests := []struct {
		setup func(t *testing.T, f *cacheFixture)
		name  string
	}{
		{name: "no cluster", setup: func(*testing.T, *cacheFixture) {}},
		{name: "default group", setup: func(t *testing.T, f *cacheFixture) {
			t.Helper()

			_, err := f.backend.CreateCluster(dax.CreateClusterInput{
				ClusterName: "c1", NodeType: "dax.r5.large", ReplicationFactor: 1,
				IamRoleArn: "arn:aws:iam::000000000000:role/DAXRole",
			})
			require.NoError(t, err)
		}},
		{name: "custom group without explicit ttl", setup: func(t *testing.T, f *cacheFixture) {
			t.Helper()

			_, err := f.backend.CreateParameterGroup("cached", "")
			require.NoError(t, err)
			_, err = f.backend.CreateCluster(dax.CreateClusterInput{
				ClusterName: "c1", NodeType: "dax.r5.large", ReplicationFactor: 1,
				IamRoleArn: "arn:aws:iam::000000000000:role/DAXRole", ParameterGroupName: "cached",
			})
			require.NoError(t, err)
		}},
		{name: "explicit zero", setup: func(t *testing.T, f *cacheFixture) {
			t.Helper()
			f.enable(t, 0)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			withCacheClient(t, func(t *testing.T, f *cacheFixture, c cacheClient) {
				t.Helper()

				tt.setup(t, f)
				f.direct(t, "k", "old")

				v, _ := c.get(t, "k", false)
				assert.Equal(t, "old", v)

				f.direct(t, "k", "new")
				v, _ = c.get(t, "k", false)
				assert.Equal(t, "new", v)

				v, _ = c.batchGet(t, "k", false)
				assert.Equal(t, "new", v)
			})
		})
	}
}

func TestItemCacheParameterUpdateTakesEffect(t *testing.T) {
	t.Parallel()

	withCacheClient(t, func(t *testing.T, f *cacheFixture, c cacheClient) {
		t.Helper()

		f.enable(t, time.Hour)
		f.direct(t, "k", "a")
		_, _ = c.get(t, "k", false)

		f.direct(t, "k", "b")
		v, _ := c.get(t, "k", false)
		assert.Equal(t, "a", v)

		f.setTTL(t, time.Millisecond)
		f.clock.Advance(time.Millisecond)
		v, _ = c.get(t, "k", false)
		assert.Equal(t, "b", v, "a shorter TTL expires existing entries")

		f.setTTL(t, 0)
		f.direct(t, "k", "c")
		v, _ = c.get(t, "k", false)
		assert.Equal(t, "c", v, "zero turns the cache off")

		f.setTTL(t, time.Hour)
		f.direct(t, "k", "d")
		v, _ = c.get(t, "k", false)
		assert.Equal(t, "d", v, "re-enabling starts empty")
	})
}

func TestItemCacheTableRecreated(t *testing.T) {
	t.Parallel()

	withCacheClient(t, func(t *testing.T, f *cacheFixture, c cacheClient) {
		t.Helper()

		f.enable(t, time.Hour)
		f.direct(t, "k", "old")
		_, _ = c.get(t, "k", false)
		_, ok := c.get(t, "missing", false)
		require.False(t, ok)

		_, err := f.db.DeleteTable(ddb.WithRegion(context.Background(), "us-east-1"),
			&v2dynamodb.DeleteTableInput{TableName: aws.String(v2Table)})
		require.NoError(t, err)
		createV2Table(t, f.db)
		f.direct(t, "missing", "now")

		_, ok = c.get(t, "k", false)
		assert.False(t, ok, "entries of the dropped table are gone")

		v, ok := c.get(t, "missing", false)
		require.True(t, ok, "a negative entry must not mask the recreated table")
		assert.Equal(t, "now", v)
	})
}

func TestItemCacheTTLRule(t *testing.T) {
	t.Parallel()

	newBackend := func(t *testing.T) *dax.InMemoryBackend {
		t.Helper()

		return dax.NewInMemoryBackend("000000000000", "us-east-1")
	}
	cluster := func(t *testing.T, b *dax.InMemoryBackend, name, group string, ms string) {
		t.Helper()

		if group != "" {
			_, err := b.CreateParameterGroup(group, "")
			require.NoError(t, err)

			if ms != "" {
				_, err = b.UpdateParameterGroup(dax.UpdateParameterGroupInput{
					ParameterGroupName: group,
					ParameterNameValues: []dax.ParameterNameValue{
						{ParameterName: "record-ttl-millis", ParameterValue: ms},
					},
				})
				require.NoError(t, err)
			}
		}

		_, err := b.CreateCluster(dax.CreateClusterInput{
			ClusterName: name, NodeType: "dax.r5.large", ReplicationFactor: 1,
			IamRoleArn: "arn:aws:iam::000000000000:role/DAXRole", ParameterGroupName: group,
		})
		require.NoError(t, err)
	}

	tests := []struct {
		setup func(t *testing.T, b *dax.InMemoryBackend)
		name  string
		want  time.Duration
	}{
		{name: "empty", setup: func(*testing.T, *dax.InMemoryBackend) {}},
		{name: "default group", setup: func(t *testing.T, b *dax.InMemoryBackend) {
			t.Helper()
			cluster(t, b, "a", "", "")
		}},
		{name: "one explicit", want: 50 * time.Millisecond, setup: func(t *testing.T, b *dax.InMemoryBackend) {
			t.Helper()

			cluster(t, b, "a", "g1", "50")
		}},
		{name: "smallest wins", want: 50 * time.Millisecond, setup: func(t *testing.T, b *dax.InMemoryBackend) {
			t.Helper()

			cluster(t, b, "a", "g1", "300000")
			cluster(t, b, "b", "g2", "50")
			cluster(t, b, "c", "g3", "")
			cluster(t, b, "d", "", "")
		}},
		{name: "reset clears", setup: func(t *testing.T, b *dax.InMemoryBackend) {
			t.Helper()

			cluster(t, b, "a", "g1", "50")
			_, err := b.ResetParameterGroup("g1", nil)
			require.NoError(t, err)
		}},
		{name: "deleted cluster", setup: func(t *testing.T, b *dax.InMemoryBackend) {
			t.Helper()

			cluster(t, b, "a", "g1", "50")
			_, err := b.DeleteCluster("a")
			require.NoError(t, err)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBackend(t)
			tt.setup(t, b)
			assert.Equal(t, tt.want, b.ItemCacheTTL())
		})
	}
}
