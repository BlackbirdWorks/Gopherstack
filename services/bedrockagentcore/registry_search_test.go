package bedrockagentcore_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcore"
	"github.com/aws/aws-sdk-go-v2/service/bedrockagentcore/document"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/bedrockagentcore"
)

func registryFixture(t *testing.T) *fixture {
	t.Helper()

	rec := func(id, name, desc, typ string) bedrockagentcore.RegistryRecordInfo {
		return bedrockagentcore.RegistryRecordInfo{Summary: map[string]any{
			"recordId": id, "name": name, "description": desc, "descriptorType": typ, "status": "APPROVED",
			"version": "1.0", "registryArn": "arn:r", "recordArn": "arn:rec/" + id,
			"createdAt": "2026-01-02T03:04:05Z", "updatedAt": "2026-01-02T03:04:05Z",
		}}
	}

	ctl := defaultControl()
	ctl.records = []bedrockagentcore.RegistryRecordInfo{
		rec("r1", "weather", "forecast tool for weather and rain", "MCP"),
		rec("r2", "orders", "order lookup", "A2A"),
		rec("r3", "rainfall", "rain gauge weather data", "CUSTOM"),
	}

	return newFixture(t, ctl)
}

func TestSearchRegistryRecords(t *testing.T) {
	t.Parallel()

	tests := []struct {
		filter document.Interface
		name   string
		query  string
		want   []string
	}{
		{name: "ranked", query: "weather rain", want: []string{"r1", "r3"}},
		{name: "no overlap", query: "zzz", want: nil},
		{
			name: "eq filter", query: "weather",
			filter: document.NewLazyDocument(map[string]any{"descriptorType": map[string]any{"$eq": "CUSTOM"}}),
			want:   []string{"r3"},
		},
		{
			name: "or filter", query: "weather order",
			filter: document.NewLazyDocument(map[string]any{"$or": []any{
				map[string]any{"name": map[string]any{"$eq": "orders"}},
				map[string]any{"name": map[string]any{"$in": []any{"weather"}}},
			}}),
			want: []string{"r1", "r2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := registryFixture(t)

			out, err := f.client.SearchRegistryRecords(t.Context(), &sdk.SearchRegistryRecordsInput{
				RegistryIds: []string{testRegistry}, SearchQuery: aws.String(tt.query), Filters: tt.filter,
			})
			require.NoError(t, err)

			var got []string
			for _, r := range out.RegistryRecords {
				got = append(got, aws.ToString(r.RecordId))
			}

			assert.ElementsMatch(t, tt.want, got)
		})
	}
}

func TestSearchRegistryRecordsErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   *sdk.SearchRegistryRecordsInput
		name string
		code string
	}{
		{name: "unknown registry", code: "ResourceNotFoundException", in: &sdk.SearchRegistryRecordsInput{
			RegistryIds: []string{"ghost"}, SearchQuery: aws.String("x"),
		}},
		{name: "two registries", code: "ValidationException", in: &sdk.SearchRegistryRecordsInput{
			RegistryIds: []string{testRegistry, "b"}, SearchQuery: aws.String("x"),
		}},
		{name: "bad field", code: "ValidationException", in: &sdk.SearchRegistryRecordsInput{
			RegistryIds: []string{testRegistry}, SearchQuery: aws.String("x"),
			Filters: document.NewLazyDocument(map[string]any{"status": map[string]any{"$eq": "X"}}),
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := registryFixture(t).client.SearchRegistryRecords(t.Context(), tt.in)
			assert.Equal(t, tt.code, apiCode(err))
		})
	}
}
