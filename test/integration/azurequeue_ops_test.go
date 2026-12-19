package integration_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azqueue"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegration_AzureQueue_ListPrefixAndPaging(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	svc := createAzureQueueClient(t)
	ctx := t.Context()
	prefix := "pg" + uuid.NewString()[:8]

	for i := range 3 {
		_, err := svc.CreateQueue(ctx, fmt.Sprintf("%s-%d", prefix, i), nil)
		require.NoError(t, err)
	}

	pager := svc.NewListQueuesPager(&azqueue.ListQueuesOptions{Prefix: new(prefix), MaxResults: new(int32(2))})

	var sizes []int

	for pager.More() {
		pg, err := pager.NextPage(ctx)
		require.NoError(t, err)

		sizes = append(sizes, len(pg.Queues))
	}

	assert.Equal(t, []int{2, 1}, sizes)
}

func TestIntegration_AzureQueue_AccessPolicyRoundTrip(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	svc := createAzureQueueClient(t)
	ctx := t.Context()
	name := "acl-" + uuid.NewString()[:8]

	_, err := svc.CreateQueue(ctx, name, nil)
	require.NoError(t, err)

	q := svc.NewQueueClient(name)
	expiry := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)

	_, err = q.SetAccessPolicy(ctx, &azqueue.SetAccessPolicyOptions{QueueACL: []*azqueue.SignedIdentifier{{
		ID:           new("reader"),
		AccessPolicy: &azqueue.AccessPolicy{Expiry: &expiry, Permission: new("rp")},
	}}})
	require.NoError(t, err)

	got, err := q.GetAccessPolicy(ctx, nil)
	require.NoError(t, err)
	require.Len(t, got.SignedIdentifiers, 1)
	assert.Equal(t, "reader", *got.SignedIdentifiers[0].ID)
	assert.Equal(t, "rp", *got.SignedIdentifiers[0].AccessPolicy.Permission)
}

func TestIntegration_AzureQueue_ServicePropertiesAndStats(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	svc := createAzureQueueClient(t)
	ctx := t.Context()

	stats, err := svc.GetStatistics(ctx, nil)
	require.NoError(t, err)
	assert.Equal(t, azqueue.GeoReplicationStatusLive, *stats.GeoReplication.Status)

	_, err = svc.SetProperties(ctx, &azqueue.SetPropertiesOptions{
		CORS: []*azqueue.CORSRule{{
			AllowedOrigins: new("https://example.test"), AllowedMethods: new("GET"),
			AllowedHeaders: new("*"), ExposedHeaders: new("*"), MaxAgeInSeconds: new(int32(60)),
		}},
	})
	require.NoError(t, err)

	props, err := svc.GetServiceProperties(ctx, nil)
	require.NoError(t, err)
	require.Len(t, props.CORS, 1)
	assert.Equal(t, "https://example.test", *props.CORS[0].AllowedOrigins)
}

func TestIntegration_AzureQueue_MessageNeverExpires(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	svc := createAzureQueueClient(t)
	ctx := t.Context()
	name := "ttl-" + uuid.NewString()[:8]

	_, err := svc.CreateQueue(ctx, name, nil)
	require.NoError(t, err)

	q := svc.NewQueueClient(name)

	_, err = q.EnqueueMessage(ctx, "forever", &azqueue.EnqueueMessageOptions{TimeToLive: new(int32(-1))})
	require.NoError(t, err)

	peek, err := q.PeekMessage(ctx, nil)
	require.NoError(t, err)
	require.Len(t, peek.Messages, 1)
	assert.GreaterOrEqual(t, peek.Messages[0].ExpirationTime.Year(), 9999)
}
