package marketplacemetering_test

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/marketplacemetering"
	"github.com/aws/aws-sdk-go-v2/service/marketplacemetering/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/httpclient"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	mm "github.com/blackbirdworks/gopherstack/services/marketplacemetering"
)

func decAlloc(q string, team string) types.UsageAllocation {
	return types.UsageAllocation{
		AllocatedUsageQuantityAsDecimal: aws.String(q),
		Tags:                            []types.Tag{{Key: aws.String("team"), Value: aws.String(team)}},
	}
}

func TestMeterUsageDecimalQuantity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		quantity *string
		name     string
		wantCode string
		allocs   []types.UsageAllocation
	}{
		{name: "fraction", quantity: aws.String("17.42")},
		{name: "zero", quantity: aws.String("0")},
		{name: "padded", quantity: aws.String("007.500")},
		{name: "negative", quantity: aws.String("-1.5"), wantCode: "ValidationException"},
		{name: "exponent", quantity: aws.String("1e3"), wantCode: "ValidationException"},
		{name: "not a number", quantity: aws.String("abc"), wantCode: "ValidationException"},
		{name: "empty", quantity: aws.String(""), wantCode: "ValidationException"},
		{
			name: "allocations add up", quantity: aws.String("1.5"),
			allocs: []types.UsageAllocation{decAlloc("0.25", "a"), decAlloc("1.25", "b")},
		},
		{
			name: "allocations do not add up", quantity: aws.String("1.5"),
			allocs:   []types.UsageAllocation{decAlloc("0.25", "a"), decAlloc("1.0", "b")},
			wantCode: "InvalidUsageAllocationsException",
		},
		{
			name: "allocation of the wrong kind", quantity: aws.String("2"),
			allocs: []types.UsageAllocation{{
				AllocatedUsageQuantity: aws.Int32(2),
				Tags:                   []types.Tag{{Key: aws.String("team"), Value: aws.String("a")}},
			}},
			wantCode: "InvalidUsageAllocationsException",
		},
		{
			name: "allocation without amount", quantity: aws.String("2"),
			allocs:   []types.UsageAllocation{{}},
			wantCode: "InvalidUsageAllocationsException",
		},
		{
			name: "allocation with both amounts", quantity: aws.String("2"),
			allocs: []types.UsageAllocation{{
				AllocatedUsageQuantity: aws.Int32(2), AllocatedUsageQuantityAsDecimal: aws.String("2"),
			}},
			wantCode: "InvalidUsageAllocationsException",
		},
		{
			name: "malformed allocation", quantity: aws.String("2"),
			allocs:   []types.UsageAllocation{{AllocatedUsageQuantityAsDecimal: aws.String("two")}},
			wantCode: "ValidationException",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)

			_, err := f.client.MeterUsage(t.Context(), &sdk.MeterUsageInput{
				ProductCode:            aws.String(testProduct),
				UsageDimension:         aws.String("Hosts"),
				Timestamp:              aws.Time(f.now()),
				UsageQuantityAsDecimal: tc.quantity,
				UsageAllocations:       tc.allocs,
			})
			if tc.wantCode != "" {
				assert.Equal(t, tc.wantCode, apiCode(err))
				assert.Empty(t, f.backend.UsageRecords(testProduct))

				return
			}

			require.NoError(t, err)
			require.Len(t, f.backend.UsageRecords(testProduct), 1)
		})
	}
}

func TestMeterUsageDecimalComparesByValue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		first    string
		second   string
		wantCode string
	}{
		{name: "trailing zeros", first: "17", second: "17.00"},
		{name: "fraction zeros", first: "17.50", second: "17.5"},
		{name: "different value", first: "17.5", second: "17.6", wantCode: "DuplicateRequestException"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			call := func(q string) (*sdk.MeterUsageOutput, error) {
				return f.client.MeterUsage(t.Context(), &sdk.MeterUsageInput{
					ProductCode: aws.String(testProduct), UsageDimension: aws.String("Hosts"),
					Timestamp: aws.Time(f.now()), UsageQuantityAsDecimal: aws.String(q),
				})
			}

			first, err := call(tc.first)
			require.NoError(t, err)

			second, err := call(tc.second)
			if tc.wantCode != "" {
				assert.Equal(t, tc.wantCode, apiCode(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, aws.ToString(first.MeteringRecordId), aws.ToString(second.MeteringRecordId))
		})
	}
}

func TestDeprecatedQuantityStillAccepted(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		op         string
		body       string
		wantStored string
		wantStatus int
	}{
		{
			name:       "meter usage whole number",
			op:         "MeterUsage",
			wantStatus: http.StatusOK,
			wantStored: "3",
			body: `{"ProductCode":"` + testProduct + `","UsageDimension":"Hosts",` +
				`"Timestamp":1772625600,"UsageQuantity":3}`,
		},
		{
			name: "meter usage whole allocations", op: "MeterUsage", wantStatus: http.StatusOK, wantStored: "3",
			body: `{"ProductCode":"` + testProduct + `","UsageDimension":"Hosts","Timestamp":1772625600,` +
				`"UsageQuantity":3,"UsageAllocations":[{"AllocatedUsageQuantity":1,"Tags":[{"Key":"a","Value":"b"}]},` +
				`{"AllocatedUsageQuantity":2,"Tags":[{"Key":"a","Value":"c"}]}]}`,
		},
		{
			name: "meter usage both kinds", op: "MeterUsage", wantStatus: http.StatusBadRequest,
			body: `{"ProductCode":"` + testProduct + `","UsageDimension":"Hosts","Timestamp":1772625600,` +
				`"UsageQuantity":3,"UsageQuantityAsDecimal":"3"}`,
		},
		{
			name: "meter usage decimal with whole allocations", op: "MeterUsage", wantStatus: http.StatusBadRequest,
			body: `{"ProductCode":"` + testProduct + `","UsageDimension":"Hosts","Timestamp":1772625600,` +
				`"UsageQuantityAsDecimal":"1","UsageAllocations":[{"AllocatedUsageQuantity":1}]}`,
		},
		{
			name: "batch whole number", op: "BatchMeterUsage", wantStatus: http.StatusOK, wantStored: "2",
			body: `{"ProductCode":"` + testProduct + `","UsageRecords":[{"Dimension":"Hosts","Timestamp":1772625600,` +
				`"CustomerAWSAccountId":"000000000000","Quantity":2}]}`,
		},
		{
			name: "batch both kinds fails the request", op: "BatchMeterUsage", wantStatus: http.StatusBadRequest,
			body: `{"ProductCode":"` + testProduct + `","UsageRecords":[` +
				`{"Dimension":"Hosts","Timestamp":1772625600,"CustomerAWSAccountId":"000000000000","Quantity":2},` +
				`{"Dimension":"Hosts","Timestamp":1772625601,"CustomerAWSAccountId":"000000000000",` +
				`"Quantity":2,"QuantityAsDecimal":"2"}]}`,
		},
		{
			name: "batch decimal", op: "BatchMeterUsage", wantStatus: http.StatusOK, wantStored: "2.5",
			body: `{"ProductCode":"` + testProduct + `","UsageRecords":[{"Dimension":"Hosts","Timestamp":1772625600,` +
				`"CustomerAWSAccountId":"000000000000","QuantityAsDecimal":"2.50"}]}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, f.url+"/",
				bytes.NewReader([]byte(tc.body)))
			require.NoError(t, err)

			req.Header.Set("X-Amz-Target", "AWSMPMeteringService."+tc.op)
			req.Header.Set("Content-Type", "application/x-amz-json-1.1")

			resp, err := httpclient.New(10 * time.Second).Do(req)
			require.NoError(t, err)

			defer resp.Body.Close()

			require.Equal(t, tc.wantStatus, resp.StatusCode)

			got := f.backend.UsageRecords(testProduct)
			if tc.wantStored == "" {
				assert.Empty(t, got)

				return
			}

			require.NotEmpty(t, got)
			assert.Equal(t, tc.wantStored, got[0].Quantity.String())
		})
	}
}

func TestStoredUsageQuantityJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "number from an older snapshot", in: `{"quantity":5}`, want: "5"},
		{name: "string", in: `{"quantity":"17.420"}`, want: "17.42"},
		{name: "missing", in: `{}`, want: "0"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var u mm.StoredUsage

			require.NoError(t, json.Unmarshal([]byte(tc.in), &u, jsonx.V1()))
			assert.Equal(t, tc.want, u.Quantity.String())

			out, err := json.Marshal(u, jsonx.V1())
			require.NoError(t, err)
			assert.Contains(t, string(out), `"quantity":"`+tc.want+`"`)
		})
	}
}
