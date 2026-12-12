package dax_test

import (
	"context"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	v2dynamodb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	v2types "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	v1dynamodb "github.com/aws/aws-sdk-go/service/dynamodb" //nolint:staticcheck // SA1019: aws-dax-go is v1-only.
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ddb "github.com/blackbirdworks/gopherstack/services/dynamodb"
)

const v2Table2 = "tbl2"

func createV2Table2(t *testing.T, db *ddb.InMemoryDB) {
	t.Helper()

	_, err := db.CreateTable(ddb.WithRegion(context.Background(), "us-east-1"), &v2dynamodb.CreateTableInput{
		TableName: aws.String(v2Table2),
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
}

func projectionSeedItem() map[string]v2types.AttributeValue {
	item := v2Key("a", "m")
	item["v"] = v2Str("x")
	item["other"] = v2Str("y")
	item["nested"] = &v2types.AttributeValueMemberM{Value: map[string]v2types.AttributeValue{
		"inner": v2Str("i"), "skip": v2Str("z"),
	}}

	return item
}

func TestDataPlaneV2BatchGetProjection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		names      map[string]string
		want       map[string]v2types.AttributeValue
		name       string
		projection string
		keys       []map[string]v2types.AttributeValue
	}{
		{
			name:       "key names via placeholders",
			projection: "#a, #b",
			names:      map[string]string{"#a": "pk", "#b": "sk"},
			keys:       []map[string]v2types.AttributeValue{v2Key("a", "m")},
			want:       v2Key("a", "m"),
		},
		{
			name:       "non key attribute",
			projection: "v",
			keys:       []map[string]v2types.AttributeValue{v2Key("a", "m")},
			want:       map[string]v2types.AttributeValue{"v": v2Str("x")},
		},
		{
			name:       "nested path",
			projection: "nested.inner",
			keys:       []map[string]v2types.AttributeValue{v2Key("a", "m")},
			want: map[string]v2types.AttributeValue{
				"nested": &v2types.AttributeValueMemberM{Value: map[string]v2types.AttributeValue{"inner": v2Str("i")}},
			},
		},
		{
			name:       "absent attribute omitted",
			projection: "v, nope",
			keys:       []map[string]v2types.AttributeValue{v2Key("a", "m")},
			want:       map[string]v2types.AttributeValue{"v": v2Str("x")},
		},
		{
			name:       "missing key in batch",
			projection: "v",
			keys:       []map[string]v2types.AttributeValue{v2Key("a", "nope"), v2Key("a", "m")},
			want:       map[string]v2types.AttributeValue{"v": v2Str("x")},
		},
	}

	for _, tt := range tests {
		for _, consistent := range []bool{false, true} {
			t.Run(tt.name+map[bool]string{false: " eventual", true: " consistent"}[consistent], func(t *testing.T) {
				t.Parallel()

				client, db := newV2Fixture(t)
				v2DirectPut(t, db, projectionSeedItem())

				out, err := client.BatchGetItem(t.Context(), &v2dynamodb.BatchGetItemInput{
					RequestItems: map[string]v2types.KeysAndAttributes{
						v2Table: {
							Keys:                     tt.keys,
							ConsistentRead:           aws.Bool(consistent),
							ProjectionExpression:     aws.String(tt.projection),
							ExpressionAttributeNames: tt.names,
						},
					},
				})
				require.NoError(t, err)
				require.Len(t, out.Responses[v2Table], 1)
				assert.Equal(t, tt.want, out.Responses[v2Table][0])
			})
		}
	}
}

func TestDataPlaneV2BatchGetProjectionMultiTable(t *testing.T) {
	t.Parallel()

	client, db := newV2Fixture(t)
	createV2Table2(t, db)
	v2DirectPut(t, db, projectionSeedItem())

	_, err := db.PutItem(ddb.WithRegion(context.Background(), "us-east-1"), &v2dynamodb.PutItemInput{
		TableName: aws.String(v2Table2), Item: projectionSeedItem(),
	})
	require.NoError(t, err)

	out, err := client.BatchGetItem(t.Context(), &v2dynamodb.BatchGetItemInput{
		RequestItems: map[string]v2types.KeysAndAttributes{
			v2Table: {
				Keys:                 []map[string]v2types.AttributeValue{v2Key("a", "m")},
				ProjectionExpression: aws.String("v"),
			},
			v2Table2: {Keys: []map[string]v2types.AttributeValue{v2Key("a", "m")}},
		},
	})
	require.NoError(t, err)
	require.Len(t, out.Responses[v2Table], 1)
	require.Len(t, out.Responses[v2Table2], 1)
	assert.Equal(t, map[string]v2types.AttributeValue{"v": v2Str("x")}, out.Responses[v2Table][0])
	assert.Equal(t, projectionSeedItem(), out.Responses[v2Table2][0])
}

func TestDataPlaneV1BatchGetProjection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		names      map[string]*string
		name       string
		projection string
		wantKeys   []string
	}{
		{name: "key names via placeholders", projection: "#a, #b", names: map[string]*string{
			"#a": aws.String("pk"), "#b": aws.String("sk"),
		}, wantKeys: []string{"pk", "sk"}},
		{name: "non key attribute", projection: "v", wantKeys: []string{"v"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			endpoint, db := newSharedFixture(t, "us-east-1")
			createV2Table(t, db)
			v2DirectPut(t, db, projectionSeedItem())

			out, err := newDaxClient(t, endpoint).BatchGetItem(&v1dynamodb.BatchGetItemInput{
				RequestItems: map[string]*v1dynamodb.KeysAndAttributes{
					v2Table: {
						Keys: []map[string]*v1dynamodb.AttributeValue{
							{"pk": {S: aws.String("a")}, "sk": {S: aws.String("m")}},
						},
						ProjectionExpression:     aws.String(tt.projection),
						ExpressionAttributeNames: tt.names,
					},
				},
			})
			require.NoError(t, err)
			require.Len(t, out.Responses[v2Table], 1)

			got := make([]string, 0, len(out.Responses[v2Table][0]))
			for k := range out.Responses[v2Table][0] {
				got = append(got, k)
			}

			assert.ElementsMatch(t, tt.wantKeys, got)
		})
	}
}
