package dax_test

import (
	"context"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	v2dynamodb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	v2types "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ddb "github.com/blackbirdworks/gopherstack/services/dynamodb"
)

const sharedTable = "dax-shared"

func createSharedTable(t *testing.T, db *ddb.InMemoryDB, region string) {
	t.Helper()

	_, err := db.CreateTable(ddb.WithRegion(context.Background(), region), &v2dynamodb.CreateTableInput{
		TableName: aws.String(sharedTable),
		KeySchema: []v2types.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: v2types.KeyTypeHash},
		},
		AttributeDefinitions: []v2types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: v2types.ScalarAttributeTypeS},
		},
		BillingMode: v2types.BillingModePayPerRequest,
	})
	require.NoError(t, err)
}

func sharedGet(
	t *testing.T, db *ddb.InMemoryDB, region, pk string,
) map[string]v2types.AttributeValue {
	t.Helper()

	out, err := db.GetItem(ddb.WithRegion(context.Background(), region), &v2dynamodb.GetItemInput{
		TableName: aws.String(sharedTable),
		Key:       map[string]v2types.AttributeValue{"pk": &v2types.AttributeValueMemberS{Value: pk}},
	})
	require.NoError(t, err)

	return out.Item
}

func TestDataPlaneSharedBackend(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		region string
	}{
		{name: "default region", region: "us-east-1"},
		{name: "other region", region: "eu-west-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			endpoint, db := newSharedFixture(t, tt.region)
			createSharedTable(t, db, tt.region)
			client := newDaxV2Client(t, endpoint)

			_, err := db.PutItem(ddb.WithRegion(context.Background(), tt.region), &v2dynamodb.PutItemInput{
				TableName: aws.String(sharedTable),
				Item: map[string]v2types.AttributeValue{
					"pk":   &v2types.AttributeValueMemberS{Value: "ddb"},
					"from": &v2types.AttributeValueMemberS{Value: "dynamodb"},
				},
			})
			require.NoError(t, err)

			got, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
				TableName: aws.String(sharedTable),
				Key:       map[string]v2types.AttributeValue{"pk": v2Str("ddb")},
			})
			require.NoError(t, err)
			require.Contains(t, got.Item, "from")
			assert.Equal(t, "dynamodb", got.Item["from"].(*v2types.AttributeValueMemberS).Value)

			_, err = client.PutItem(t.Context(), &v2dynamodb.PutItemInput{
				TableName: aws.String(sharedTable),
				Item:      map[string]v2types.AttributeValue{"pk": v2Str("dax"), "from": v2Str("dax")},
			})
			require.NoError(t, err)

			item := sharedGet(t, db, tt.region, "dax")
			require.Contains(t, item, "from")
			assert.Equal(t, "dax", item["from"].(*v2types.AttributeValueMemberS).Value)
		})
	}
}

func TestDataPlaneSharedBackendRegionScope(t *testing.T) {
	t.Parallel()

	endpoint, db := newSharedFixture(t, "eu-west-1")
	createSharedTable(t, db, "us-east-1")
	client := newDaxV2Client(t, endpoint)

	_, err := client.GetItem(t.Context(), &v2dynamodb.GetItemInput{
		TableName: aws.String(sharedTable),
		Key:       map[string]v2types.AttributeValue{"pk": v2Str("x")},
	})
	var nf *v2types.ResourceNotFoundException
	require.ErrorAs(t, err, &nf)
}
