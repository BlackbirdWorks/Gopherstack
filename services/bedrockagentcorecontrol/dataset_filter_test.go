package bedrockagentcorecontrol_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagentcorecontrol/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func filterFixture(t *testing.T) (*fixture, *string) {
	t.Helper()

	f := newFixture(t)

	created, err := f.client.CreateDataset(t.Context(), &sdk.CreateDatasetInput{
		DatasetName: aws.String("evals"), SchemaType: types.DatasetSchemaTypeThirdPartyEvaluationV1,
		Source: inlineSource(
			map[string]any{"input": "a"},
			map[string]any{"input": "b", "turns": []any{"t"}},
			map[string]any{"actor_profile": map[string]any{"name": "x"}},
		),
	})
	require.NoError(t, err)

	return f, created.DatasetId
}

func TestExampleCountByField(t *testing.T) {
	t.Parallel()

	f, id := filterFixture(t)

	got, err := f.client.GetDataset(t.Context(), &sdk.GetDatasetInput{DatasetId: id})
	require.NoError(t, err)
	require.NotNil(t, got.ExampleCountByField)
	assert.Equal(t, int64(2), aws.ToInt64(got.ExampleCountByField.Input))
	assert.Equal(t, int64(1), aws.ToInt64(got.ExampleCountByField.Turns))
	assert.Equal(t, int64(1), aws.ToInt64(got.ExampleCountByField.ActorProfile))

	listed, err := f.client.ListDatasets(t.Context(), &sdk.ListDatasetsInput{})
	require.NoError(t, err)
	require.Len(t, listed.Datasets, 1)
	assert.Equal(t, int64(2), aws.ToInt64(listed.Datasets[0].ExampleCountByField.Input))

	_, err = f.client.DeleteDatasetExamples(t.Context(), &sdk.DeleteDatasetExamplesInput{
		DatasetId: id, ExampleIds: exampleIDs(t, f, id)[:1],
	})
	require.NoError(t, err)

	got, err = f.client.GetDataset(t.Context(), &sdk.GetDatasetInput{DatasetId: id})
	require.NoError(t, err)
	assert.Equal(t, int64(2), aws.ToInt64(got.ExampleCount))
}

func exampleIDs(t *testing.T, f *fixture, id *string) []string {
	t.Helper()

	out, err := f.client.ListDatasetExamples(t.Context(), &sdk.ListDatasetExamplesInput{DatasetId: id})
	require.NoError(t, err)

	ids := make([]string, 0, len(out.Examples))

	for _, e := range out.Examples {
		var m map[string]any

		require.NoError(t, e.UnmarshalSmithyDocument(&m))
		id, _ := m["exampleId"].(string)
		ids = append(ids, id)
	}

	return ids
}

func TestListDatasetsFilter(t *testing.T) {
	t.Parallel()

	cond := func(lo, hi *int64, fields ...types.ExampleField) types.ExampleCountByFieldCondition {
		return types.ExampleCountByFieldCondition{AnyOf: fields, Min: lo, Max: hi}
	}

	tests := []struct {
		name     string
		filter   *types.ListDatasetsFilter
		wantCode string
		want     int
	}{
		{name: "no filter", want: 1},
		{
			name: "min met", want: 1,
			filter: &types.ListDatasetsFilter{ExampleCountByField: []types.ExampleCountByFieldCondition{
				cond(aws.Int64(3), nil, types.ExampleFieldInput, types.ExampleFieldActorProfile),
			}},
		},
		{
			name: "min not met", want: 0,
			filter: &types.ListDatasetsFilter{ExampleCountByField: []types.ExampleCountByFieldCondition{
				cond(aws.Int64(2), nil, types.ExampleFieldTurns),
			}},
		},
		{
			name: "max not met", want: 0,
			filter: &types.ListDatasetsFilter{ExampleCountByField: []types.ExampleCountByFieldCondition{
				cond(nil, aws.Int64(1), types.ExampleFieldInput),
			}},
		},
		{
			name: "any condition", want: 1,
			filter: &types.ListDatasetsFilter{ExampleCountByField: []types.ExampleCountByFieldCondition{
				cond(aws.Int64(5), nil, types.ExampleFieldInput),
				cond(aws.Int64(1), aws.Int64(1), types.ExampleFieldTurns),
			}},
		},
		{
			name: "min above max", wantCode: "ValidationException",
			filter: &types.ListDatasetsFilter{ExampleCountByField: []types.ExampleCountByFieldCondition{
				cond(aws.Int64(3), aws.Int64(1), types.ExampleFieldInput),
			}},
		},
		{
			name:     "no fields",
			wantCode: "ValidationException",
			filter: &types.ListDatasetsFilter{
				ExampleCountByField: []types.ExampleCountByFieldCondition{cond(nil, nil)},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f, _ := filterFixture(t)

			out, err := f.client.ListDatasets(t.Context(), &sdk.ListDatasetsInput{Filter: tt.filter})
			if tt.wantCode != "" {
				assert.Equal(t, tt.wantCode, apiCode(err))

				return
			}

			require.NoError(t, err)
			assert.Len(t, out.Datasets, tt.want)
		})
	}
}

func TestListDatasetVersionsFilter(t *testing.T) {
	t.Parallel()

	f, id := filterFixture(t)

	_, err := f.client.CreateDatasetVersion(t.Context(), &sdk.CreateDatasetVersionInput{DatasetId: id})
	require.NoError(t, err)

	tests := []struct {
		name string
		min  int64
		want int
	}{
		{name: "met", min: 2, want: 1},
		{name: "not met", min: 3, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out, lerr := f.client.ListDatasetVersions(t.Context(), &sdk.ListDatasetVersionsInput{
				DatasetId: id,
				Filter: &types.ListDatasetVersionsFilter{ExampleCountByField: []types.ExampleCountByFieldCondition{
					{AnyOf: []types.ExampleField{types.ExampleFieldInput}, Min: aws.Int64(tt.min)},
				}},
			})
			require.NoError(t, lerr)
			assert.Len(t, out.Versions, tt.want)

			for _, v := range out.Versions {
				assert.Equal(t, int64(2), aws.ToInt64(v.ExampleCountByField.Input))
			}
		})
	}
}

func TestListDatasetExamplesFilter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		filter   *types.ListDatasetExamplesFilter
		wantCode string
		want     int
	}{
		{name: "no filter", want: 3},
		{
			name: "turns", want: 1,
			filter: &types.ListDatasetExamplesFilter{
				ExampleFields: []types.ExampleFieldCondition{{AnyOf: []types.ExampleField{types.ExampleFieldTurns}}},
			},
		},
		{
			name: "any of input or actor profile", want: 3,
			filter: &types.ListDatasetExamplesFilter{ExampleFields: []types.ExampleFieldCondition{
				{AnyOf: []types.ExampleField{types.ExampleFieldInput, types.ExampleFieldActorProfile}},
			}},
		},
		{
			name: "either condition", want: 2,
			filter: &types.ListDatasetExamplesFilter{ExampleFields: []types.ExampleFieldCondition{
				{AnyOf: []types.ExampleField{types.ExampleFieldTurns}},
				{AnyOf: []types.ExampleField{types.ExampleFieldActorProfile}},
			}},
		},
		{
			name: "generation without generated examples", want: 0,
			filter: &types.ListDatasetExamplesFilter{GenerationIds: []string{"gen-1"}},
		},
		{
			name: "two generations", wantCode: "ValidationException",
			filter: &types.ListDatasetExamplesFilter{GenerationIds: []string{"a", "b"}},
		},
		{
			name: "no fields", wantCode: "ValidationException",
			filter: &types.ListDatasetExamplesFilter{ExampleFields: []types.ExampleFieldCondition{{}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f, id := filterFixture(t)

			out, err := f.client.ListDatasetExamples(t.Context(), &sdk.ListDatasetExamplesInput{
				DatasetId: id, Filter: tt.filter,
			})
			if tt.wantCode != "" {
				assert.Equal(t, tt.wantCode, apiCode(err))

				return
			}

			require.NoError(t, err)
			assert.Len(t, out.Examples, tt.want)
		})
	}
}
