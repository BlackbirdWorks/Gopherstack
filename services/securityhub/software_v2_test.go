package securityhub_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	securityhubsdk "github.com/aws/aws-sdk-go-v2/service/securityhub"
	types "github.com/aws/aws-sdk-go-v2/service/securityhub/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/securityhub"
)

func softwareFixture(t *testing.T) *securityhubsdk.Client {
	t.Helper()

	backend := securityhub.NewInMemoryBackend("000000000000", "us-east-1")
	client := newTestSecurityHubClient(t, securityhub.NewHandler(backend))

	_, err := client.EnableSecurityHub(t.Context(), &securityhubsdk.EnableSecurityHubInput{
		EnableDefaultStandards: aws.Bool(false),
	})
	require.NoError(t, err)

	pkg := func(name, version string) types.SoftwarePackage {
		return types.SoftwarePackage{
			Name:           aws.String(name),
			Version:        aws.String(version),
			PackageManager: aws.String("OS"),
		}
	}

	for _, f := range []struct {
		id, resource string
		pkgs         []types.SoftwarePackage
	}{
		{"f-1", "i-1", []types.SoftwarePackage{pkg("openssl", "3.0.1"), pkg("zlib", "1.2.13")}},
		{"f-2", "i-2", []types.SoftwarePackage{pkg("openssl", "3.0.1")}},
		{"f-3", "i-3", []types.SoftwarePackage{pkg("openssl", "3.0.2")}},
	} {
		out, importErr := client.BatchImportFindings(t.Context(), &securityhubsdk.BatchImportFindingsInput{
			Findings: []types.AwsSecurityFinding{{
				SchemaVersion: aws.String("2018-10-08"),
				Id:            aws.String(f.id),
				ProductArn:    aws.String("arn:aws:securityhub:us-east-1:000000000000:product/000000000000/default"),
				GeneratorId:   aws.String("g"),
				AwsAccountId:  aws.String("000000000000"),
				Types:         []string{"Software and Configuration Checks"},
				CreatedAt:     aws.String("2026-01-01T00:00:00.000Z"),
				UpdatedAt:     aws.String("2026-01-01T00:00:00.000Z"),
				Severity:      &types.Severity{Label: types.SeverityLabelHigh},
				Title:         aws.String("t"),
				Description:   aws.String("d"),
				Resources:     []types.Resource{{Type: aws.String("AwsEc2Instance"), Id: aws.String(f.resource)}},
				Vulnerabilities: []types.Vulnerability{{
					Id: aws.String("CVE-2026-0001"), VulnerablePackages: f.pkgs,
				}},
			}},
		})
		require.NoError(t, importErr)
		require.Zero(t, aws.ToInt32(out.FailedCount))
	}

	return client
}

func nameFilter(name string) *types.SoftwareFilters {
	return &types.SoftwareFilters{CompositeFilters: []types.SoftwareCompositeFilter{{
		StringFilters: []types.SoftwareStringFilter{{
			FieldName: types.SoftwareStringFieldPackageName,
			Filter:    &types.StringFilter{Value: aws.String(name), Comparison: types.StringFilterComparisonEquals},
		}},
	}}}
}

func TestGetSoftwareV2(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		want   []string
		counts []int32
		input  securityhubsdk.GetSoftwareV2Input
	}{
		{
			name:   "all",
			want:   []string{"openssl/3.0.1", "openssl/3.0.2", "zlib/1.2.13"},
			counts: []int32{2, 1, 1},
		},
		{name: "filter", input: securityhubsdk.GetSoftwareV2Input{Filters: nameFilter("zlib")},
			want: []string{"zlib/1.2.13"}, counts: []int32{1}},
		{
			name: "sort desc",
			input: securityhubsdk.GetSoftwareV2Input{SortCriteria: []types.SortCriterion{{
				Field: aws.String("PackageVersion"), SortOrder: types.SortOrderDescending,
			}}},
			want:   []string{"openssl/3.0.2", "openssl/3.0.1", "zlib/1.2.13"},
			counts: []int32{1, 2, 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := softwareFixture(t)
			out, err := client.GetSoftwareV2(t.Context(), &tt.input)
			require.NoError(t, err)

			got := make([]string, 0, len(out.Software))
			counts := make([]int32, 0, len(out.Software))

			for _, s := range out.Software {
				got = append(got, aws.ToString(s.PackageName)+"/"+aws.ToString(s.PackageVersion))
				counts = append(counts, aws.ToInt32(s.ResourceCount))
				assert.Equal(t, "OS", aws.ToString(s.PackageType))
			}

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.counts, counts)
		})
	}
}

func TestGetSoftwareV2Paging(t *testing.T) {
	t.Parallel()

	client := softwareFixture(t)
	first, err := client.GetSoftwareV2(t.Context(), &securityhubsdk.GetSoftwareV2Input{MaxResults: aws.Int32(2)})
	require.NoError(t, err)
	require.Len(t, first.Software, 2)
	require.NotNil(t, first.NextToken)

	second, err := client.GetSoftwareV2(t.Context(), &securityhubsdk.GetSoftwareV2Input{NextToken: first.NextToken})
	require.NoError(t, err)
	assert.Len(t, second.Software, 1)
	assert.Nil(t, second.NextToken)

	_, err = client.GetSoftwareV2(t.Context(), &securityhubsdk.GetSoftwareV2Input{
		SortCriteria: []types.SortCriterion{{Field: aws.String("PackageName"), SortOrder: "sideways"}},
	})
	require.Error(t, err)
}

func TestGetSoftwareResourcesV2(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		wantIDs []string
		input   securityhubsdk.GetSoftwareResourcesV2Input
	}{
		{
			name: "by name",
			input: securityhubsdk.GetSoftwareResourcesV2Input{
				PackageName: aws.String("openssl"),
				PackageType: aws.String("OS"),
			},
			wantIDs: []string{"i-1", "i-2", "i-3"},
		},
		{
			name: "by name and version",
			input: securityhubsdk.GetSoftwareResourcesV2Input{
				PackageName: aws.String("openssl"), PackageType: aws.String("OS"), PackageVersion: aws.String("3.0.1"),
			},
			wantIDs: []string{"i-1", "i-2"},
		},
		{
			name: "unknown package",
			input: securityhubsdk.GetSoftwareResourcesV2Input{
				PackageName: aws.String("nope"),
				PackageType: aws.String("OS"),
			},
			wantIDs: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := softwareFixture(t)
			out, err := client.GetSoftwareResourcesV2(t.Context(), &tt.input)
			require.NoError(t, err)

			ids := make([]string, 0, len(out.SoftwareResources))
			for _, r := range out.SoftwareResources {
				ids = append(ids, aws.ToString(r.ResourceId))
				assert.Equal(t, "AwsEc2Instance", aws.ToString(r.ResourceType))
				assert.Equal(t, "000000000000", aws.ToString(r.AccountId))
			}

			assert.Equal(t, tt.wantIDs, ids)
		})
	}
}

func TestGetSoftwareResourcesV2Type(t *testing.T) {
	t.Parallel()

	client := softwareFixture(t)
	out, err := client.GetSoftwareResourcesV2(t.Context(), &securityhubsdk.GetSoftwareResourcesV2Input{
		PackageName: aws.String("openssl"), PackageType: aws.String("PIP"),
	})
	require.NoError(t, err)
	assert.Empty(t, out.SoftwareResources)
}

func TestGetSoftwareStatisticsV2(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		wantValue string
		input     securityhubsdk.GetSoftwareStatisticsV2Input
		wantLen   int
		wantCount int32
		wantErr   bool
	}{
		{
			name: "by name",
			input: securityhubsdk.GetSoftwareStatisticsV2Input{GroupByRules: []types.SoftwareGroupByRule{{
				GroupByField: types.SoftwareGroupByFieldPackageName,
			}}},
			wantValue: "openssl", wantCount: 3, wantLen: 2,
		},
		{
			name: "max results",
			input: securityhubsdk.GetSoftwareStatisticsV2Input{
				MaxStatisticResults: aws.Int32(1),
				GroupByRules: []types.SoftwareGroupByRule{{
					GroupByField: types.SoftwareGroupByFieldPackageName,
				}},
			},
			wantValue: "openssl", wantCount: 3, wantLen: 1,
		},
		{
			name: "rule filter",
			input: securityhubsdk.GetSoftwareStatisticsV2Input{GroupByRules: []types.SoftwareGroupByRule{{
				GroupByField: types.SoftwareGroupByFieldResourceId, Filters: nameFilter("zlib"),
			}}},
			wantValue: "i-1", wantCount: 1, wantLen: 1,
		},
		{name: "too many results", input: securityhubsdk.GetSoftwareStatisticsV2Input{
			MaxStatisticResults: aws.Int32(401),
		}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := softwareFixture(t)
			out, err := client.GetSoftwareStatisticsV2(t.Context(), &tt.input)

			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			require.Len(t, out.GroupByResults, 1)

			vals := out.GroupByResults[0].GroupByValues
			require.Len(t, vals, tt.wantLen)
			assert.Equal(t, tt.wantValue, aws.ToString(vals[0].FieldValue))
			assert.Equal(t, tt.wantCount, aws.ToInt32(vals[0].Count))
		})
	}
}
