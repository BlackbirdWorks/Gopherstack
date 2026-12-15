package cloudwatch_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cwsdk "github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	cwtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func putDef(
	t *testing.T, c *cwsdk.Client, path string,
) *cwsdk.PutMetricDataQueryDefinitionOutput {
	t.Helper()

	out, err := c.PutMetricDataQueryDefinition(t.Context(), &cwsdk.PutMetricDataQueryDefinitionInput{
		Path: aws.String(path), Expression: aws.String("up"), Type: cwtypes.QueryTypePromql,
	})
	require.NoError(t, err)

	return out
}

func errCode(err error) string {
	if ae, ok := errors.AsType[smithy.APIError](err); ok {
		return ae.ErrorCode()
	}

	return ""
}

func TestMetricDataQueryDefinitionPutValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		path     string
		expr     string
		typ      cwtypes.QueryType
		wantCode string
	}{
		{name: "valid", path: "team/web/latency", expr: "up", typ: cwtypes.QueryTypeSql},
		{
			name:     "leading slash",
			path:     "/a",
			expr:     "up",
			typ:      cwtypes.QueryTypeSql,
			wantCode: "InvalidParameterValueException",
		},
		{
			name:     "trailing slash",
			path:     "a/",
			expr:     "up",
			typ:      cwtypes.QueryTypeSql,
			wantCode: "InvalidParameterValueException",
		},
		{
			name:     "empty folder",
			path:     "a//b",
			expr:     "up",
			typ:      cwtypes.QueryTypeSql,
			wantCode: "InvalidParameterValueException",
		},
		{name: "too long", path: strings.Repeat("a", 1016), expr: "up", typ: cwtypes.QueryTypeSql,
			wantCode: "InvalidParameterValueException"},
		{
			name:     "bad type",
			path:     "a",
			expr:     "up",
			typ:      cwtypes.QueryType("GRAPHQL"),
			wantCode: "InvalidParameterValueException",
		},
		{
			name:     "blank expression",
			path:     "a",
			expr:     " ",
			typ:      cwtypes.QueryTypeSql,
			wantCode: "InvalidParameterValueException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestHandlerAndClient(t)
			_, err := c.PutMetricDataQueryDefinition(t.Context(), &cwsdk.PutMetricDataQueryDefinitionInput{
				Path: aws.String(tt.path), Expression: aws.String(tt.expr), Type: tt.typ,
			})

			if tt.wantCode == "" {
				require.NoError(t, err)

				return
			}

			require.Error(t, err)
			assert.Equal(t, tt.wantCode, errCode(err))
		})
	}
}

func TestMetricDataQueryDefinitionLifecycle(t *testing.T) {
	t.Parallel()

	c := newTestHandlerAndClient(t)

	created := putDef(t, c, "team/web/latency")
	assert.Regexp(
		t,
		`^arn:aws:cloudwatch:us-east-1:\d{12}:metric-query-definition/mqd-[0-9a-f]{17}$`,
		aws.ToString(created.Arn),
	)
	assert.Equal(t, cwtypes.QueryTypePromql, created.Type)
	assert.Equal(t, created.CreatedAt.Unix(), created.UpdatedAt.Unix())

	got, err := c.GetMetricDataQueryDefinition(t.Context(), &cwsdk.GetMetricDataQueryDefinitionInput{Id: created.Id})
	require.NoError(t, err)
	assert.Equal(t, "up", aws.ToString(got.Expression))
	assert.Equal(t, "team/web/latency", aws.ToString(got.Path))

	updated, err := c.PutMetricDataQueryDefinition(t.Context(), &cwsdk.PutMetricDataQueryDefinitionInput{
		Id:         created.Id,
		Path:       aws.String("team/web/p99"),
		Expression: aws.String("SELECT 1"),
		Type:       cwtypes.QueryTypeSql,
	})
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(created.Id), aws.ToString(updated.Id))
	assert.Equal(t, aws.ToString(created.Arn), aws.ToString(updated.Arn))
	assert.Equal(t, created.CreatedAt.Unix(), updated.CreatedAt.Unix())
	assert.Equal(t, "team/web/p99", aws.ToString(updated.Path))

	renamed := putDef(t, c, "team/web/latency")
	assert.NotEqual(t, aws.ToString(created.Id), aws.ToString(renamed.Id))

	_, err = c.PutMetricDataQueryDefinition(t.Context(), &cwsdk.PutMetricDataQueryDefinitionInput{
		Id:         renamed.Id,
		Path:       aws.String("team/web/p99"),
		Expression: aws.String("x"),
		Type:       cwtypes.QueryTypeMetricMath,
	})
	require.Error(t, err)
	assert.Equal(t, "ConflictException", errCode(err))

	_, err = c.PutMetricDataQueryDefinition(t.Context(), &cwsdk.PutMetricDataQueryDefinitionInput{
		Id:         updated.Id,
		Path:       aws.String("team/web/p99"),
		Expression: aws.String("same path ok"),
		Type:       cwtypes.QueryTypeMetricMath,
	})
	require.NoError(t, err)

	_, err = c.PutMetricDataQueryDefinition(t.Context(), &cwsdk.PutMetricDataQueryDefinitionInput{
		Id: aws.String("mqd-missing"), Path: aws.String("zzz"), Expression: aws.String("x"), Type: cwtypes.QueryTypeSql,
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", errCode(err))

	list, err := c.ListMetricDataQueryDefinitions(t.Context(), &cwsdk.ListMetricDataQueryDefinitionsInput{})
	require.NoError(t, err)
	require.Len(t, list.Items, 2)
	assert.Equal(t, "team/web/latency", aws.ToString(list.Items[0].Path))
	assert.Equal(t, "team/web/p99", aws.ToString(list.Items[1].Path))

	_, err = c.DeleteMetricDataQueryDefinition(t.Context(), &cwsdk.DeleteMetricDataQueryDefinitionInput{Id: created.Id})
	require.NoError(t, err)

	_, err = c.DeleteMetricDataQueryDefinition(t.Context(), &cwsdk.DeleteMetricDataQueryDefinitionInput{Id: created.Id})
	require.NoError(t, err)

	_, err = c.GetMetricDataQueryDefinition(t.Context(), &cwsdk.GetMetricDataQueryDefinitionInput{Id: created.Id})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", errCode(err))
}

func TestMetricDataQueryDefinitionTags(t *testing.T) {
	t.Parallel()

	c := newTestHandlerAndClient(t)

	created, err := c.PutMetricDataQueryDefinition(t.Context(), &cwsdk.PutMetricDataQueryDefinitionInput{
		Path: aws.String("tagged"), Expression: aws.String("up"), Type: cwtypes.QueryTypePromql,
		Tags: []cwtypes.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
	})
	require.NoError(t, err)

	tags, err := c.ListTagsForResource(t.Context(), &cwsdk.ListTagsForResourceInput{ResourceARN: created.Arn})
	require.NoError(t, err)
	require.Len(t, tags.Tags, 1)

	_, err = c.PutMetricDataQueryDefinition(t.Context(), &cwsdk.PutMetricDataQueryDefinitionInput{
		Id: created.Id, Path: aws.String("tagged"), Expression: aws.String("up"), Type: cwtypes.QueryTypePromql,
		Tags: []cwtypes.Tag{{Key: aws.String("ignored"), Value: aws.String("x")}},
	})
	require.NoError(t, err)

	tags, err = c.ListTagsForResource(t.Context(), &cwsdk.ListTagsForResourceInput{ResourceARN: created.Arn})
	require.NoError(t, err)
	assert.Len(t, tags.Tags, 1)

	_, err = c.DeleteMetricDataQueryDefinition(t.Context(), &cwsdk.DeleteMetricDataQueryDefinitionInput{Id: created.Id})
	require.NoError(t, err)

	tags, err = c.ListTagsForResource(t.Context(), &cwsdk.ListTagsForResourceInput{ResourceARN: created.Arn})
	require.NoError(t, err)
	assert.Empty(t, tags.Tags)
}

func TestMetricDataQueryDefinitionPagingAndLimit(t *testing.T) {
	t.Parallel()

	c := newTestHandlerAndClient(t)

	for i := range 1000 {
		putDef(t, c, "p/"+strconv.Itoa(1000+i))
	}

	_, err := c.PutMetricDataQueryDefinition(t.Context(), &cwsdk.PutMetricDataQueryDefinitionInput{
		Path: aws.String("one-too-many"), Expression: aws.String("up"), Type: cwtypes.QueryTypePromql,
	})
	require.Error(t, err)
	assert.Equal(t, "LimitExceededException", errCode(err))

	seen, pages := 0, 0
	p := cwsdk.NewListMetricDataQueryDefinitionsPaginator(c, &cwsdk.ListMetricDataQueryDefinitionsInput{
		MaxResults: aws.Int32(400),
	})

	for p.HasMorePages() {
		out, pErr := p.NextPage(t.Context())
		require.NoError(t, pErr)

		seen += len(out.Items)
		pages++
	}

	assert.Equal(t, 1000, seen)
	assert.Equal(t, 3, pages)
}

func TestMetricDataQueryDefinitionSnapshotRoundTrip(t *testing.T) {
	t.Parallel()

	c, src := newTestHandlerAndClientWithBackend(t)
	created := putDef(t, c, "persisted")

	snap := src.Snapshot(t.Context())
	require.NotEmpty(t, snap)

	dstClient, dst := newTestHandlerAndClientWithBackend(t)
	require.NoError(t, dst.Restore(t.Context(), snap))

	got, err := dstClient.GetMetricDataQueryDefinition(
		t.Context(),
		&cwsdk.GetMetricDataQueryDefinitionInput{Id: created.Id},
	)
	require.NoError(t, err)
	assert.Equal(t, "persisted", aws.ToString(got.Path))
}
