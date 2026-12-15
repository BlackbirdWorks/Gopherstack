package budgets_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	bsdk "github.com/aws/aws-sdk-go-v2/service/budgets"
	"github.com/aws/aws-sdk-go-v2/service/budgets/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/budgets"
)

type principalSpend struct {
	rows []budgets.PrincipalSpend
}

func (principalSpend) Spend(_, _ time.Time, _ map[string][]string, _ string) (float64, bool) {
	return 0, true
}

func (p principalSpend) PrincipalSpend(
	_, _ time.Time, principalType string, _ *budgets.Expression, _ map[string][]string, _ string,
) []budgets.PrincipalSpend {
	var out []budgets.PrincipalSpend

	for _, r := range p.rows {
		if r.Type == principalType {
			out = append(out, r)
		}
	}

	return out
}

func attributedBudget(name string, perPrincipal bool) *types.Budget {
	const attr = "IAM_PRINCIPAL"

	bg := costBudget(name, "100")
	bg.Metrics = []types.Metric{types.MetricPublicOnDemandCost}
	bg.SpendAttributions = []types.SpendAttribution{types.SpendAttribution(attr)}

	if perPrincipal {
		bg.BudgetLimitDimensions = []types.BudgetLimitDimension{
			{Key: aws.String(attr), Type: types.BudgetLimitDimensionTypeDimension},
		}
	}

	return bg
}

func newPrincipalFixture(t *testing.T) *fixture {
	t.Helper()

	f := newFixture(t)
	used := time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC)
	f.backend.SetSpendSource(principalSpend{rows: []budgets.PrincipalSpend{
		{Type: "IAM_PRINCIPAL", ID: "arn:aws:iam::123456789012:user/alice", Amount: 150, LastUsage: used},
		{Type: "IAM_PRINCIPAL", ID: "arn:aws:iam::123456789012:user/bob", Amount: 20, LastUsage: used.Add(time.Hour)},
		{Type: "IDENTITY_CENTER_USER", ID: "user-1", Amount: 5, LastUsage: used},
	}})

	return f
}

func TestDescribeBudgetSpend(t *testing.T) {
	t.Parallel()

	alice := "arn:aws:iam::123456789012:user/alice"
	bob := "arn:aws:iam::123456789012:user/bob"

	tests := []struct {
		filter    *types.Expression
		name      string
		wantKeys  [][]string
		groupBy   []types.GroupDefinition
		perUser   bool
		wantGroup int
	}{
		{
			name: "per principal by default", perUser: true,
			wantKeys: [][]string{{alice}, {bob}}, wantGroup: 1,
		},
		{
			name: "filter one principal", perUser: true, wantKeys: [][]string{{bob}}, wantGroup: 1,
			filter: &types.Expression{Dimensions: &types.ExpressionDimensionValues{
				Key: types.Dimension("IAM_PRINCIPAL"), Values: []string{bob},
				MatchOptions: []types.MatchOption{types.MatchOptionEquals},
			}},
		},
		{
			name: "total without limit dimensions", perUser: false, wantKeys: [][]string{{}}, wantGroup: 0,
		},
		{
			name: "explicit group by", perUser: false, wantKeys: [][]string{{alice}, {bob}}, wantGroup: 1,
			groupBy: []types.GroupDefinition{
				{Key: aws.String("IAM_PRINCIPAL"), Type: types.BudgetLimitDimensionTypeDimension},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newPrincipalFixture(t)
			_, err := f.client.CreateBudget(t.Context(), &bsdk.CreateBudgetInput{
				AccountId: aws.String(testAccount), Budget: attributedBudget("b", tc.perUser),
			})
			require.NoError(t, err)

			out, err := f.client.DescribeBudgetSpend(t.Context(), &bsdk.DescribeBudgetSpendInput{
				AccountId: aws.String(testAccount), BudgetName: aws.String("b"),
				FilterExpression: tc.filter, GroupBy: tc.groupBy,
			})
			require.NoError(t, err)
			require.Len(t, out.SpendByGroup, len(tc.wantKeys))
			assert.Len(t, out.GroupDefinitions, tc.wantGroup)

			for i, k := range tc.wantKeys {
				assert.Equal(t, k, append([]string{}, out.SpendByGroup[i].Keys...))
			}

			assert.Equal(t, "100", aws.ToString(out.BudgetLimit.Amount))
			require.NotNil(t, out.TimePeriod)
		})
	}
}

func TestDescribeBudgetSpendValues(t *testing.T) {
	t.Parallel()

	f := newPrincipalFixture(t)
	_, err := f.client.CreateBudget(t.Context(), &bsdk.CreateBudgetInput{
		AccountId: aws.String(testAccount), Budget: attributedBudget("b", true),
	})
	require.NoError(t, err)

	out, err := f.client.DescribeBudgetSpend(t.Context(), &bsdk.DescribeBudgetSpendInput{
		AccountId: aws.String(testAccount), BudgetName: aws.String("b"),
	})
	require.NoError(t, err)
	require.Len(t, out.SpendByGroup, 2)
	assert.Equal(t, "150", aws.ToString(out.SpendByGroup[0].Spend.Amount))
	assert.Equal(t, types.LimitStatusLimitReached, out.SpendByGroup[0].LimitStatus)
	assert.Equal(t, types.LimitStatusWithinLimit, out.SpendByGroup[1].LimitStatus)
	require.NotNil(t, out.SpendByGroup[0].LastUsageTime)

	desc, err := f.client.DescribeBudget(t.Context(), &bsdk.DescribeBudgetInput{
		AccountId: aws.String(testAccount), BudgetName: aws.String("b"),
	})
	require.NoError(t, err)
	require.NotNil(t, desc.Budget.SpendSummary)
	assert.Equal(t, "170", aws.ToString(desc.Budget.SpendSummary.TotalSpend.Amount))
	assert.EqualValues(t, 1, aws.ToInt32(desc.Budget.SpendSummary.LimitsReached))
	assert.EqualValues(t, 2, aws.ToInt32(desc.Budget.SpendSummary.PrincipalsWithSpend))
	assert.Equal(t, []types.SpendAttribution{types.SpendAttributionIamPrincipal}, desc.Budget.SpendAttributions)

	page1, err := f.client.DescribeBudgetSpend(t.Context(), &bsdk.DescribeBudgetSpendInput{
		AccountId: aws.String(testAccount), BudgetName: aws.String("b"), MaxResults: aws.Int32(1),
	})
	require.NoError(t, err)
	require.Len(t, page1.SpendByGroup, 1)
	require.NotNil(t, page1.NextToken)
}

func TestDescribeBudgetSpendErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   func() *bsdk.DescribeBudgetSpendInput
		name string
		code string
	}{
		{name: "unknown budget", code: "NotFoundException", in: func() *bsdk.DescribeBudgetSpendInput {
			return &bsdk.DescribeBudgetSpendInput{AccountId: aws.String(testAccount), BudgetName: aws.String("nope")}
		}},
		{name: "plain budget", code: "InvalidParameterException", in: func() *bsdk.DescribeBudgetSpendInput {
			return &bsdk.DescribeBudgetSpendInput{AccountId: aws.String(testAccount), BudgetName: aws.String("plain")}
		}},
		{name: "wrong group key", code: "InvalidParameterException", in: func() *bsdk.DescribeBudgetSpendInput {
			return &bsdk.DescribeBudgetSpendInput{
				AccountId: aws.String(testAccount), BudgetName: aws.String("b"),
				GroupBy: []types.GroupDefinition{
					{Key: aws.String("IDENTITY_CENTER_USER"), Type: types.BudgetLimitDimensionTypeDimension},
				},
			}
		}},
		{name: "too many group by", code: "InvalidParameterException", in: func() *bsdk.DescribeBudgetSpendInput {
			g := types.GroupDefinition{Key: aws.String("IAM_PRINCIPAL"), Type: types.BudgetLimitDimensionTypeDimension}

			return &bsdk.DescribeBudgetSpendInput{
				AccountId: aws.String(testAccount), BudgetName: aws.String("b"), GroupBy: []types.GroupDefinition{g, g},
			}
		}},
		{name: "bad filter", code: "InvalidParameterException", in: func() *bsdk.DescribeBudgetSpendInput {
			return &bsdk.DescribeBudgetSpendInput{
				AccountId: aws.String(testAccount), BudgetName: aws.String("b"),
				FilterExpression: &types.Expression{Dimensions: &types.ExpressionDimensionValues{
					Key: types.Dimension("SERVICE"), Values: []string{"x"},
				}},
			}
		}},
		{name: "bad token", code: "InvalidNextTokenException", in: func() *bsdk.DescribeBudgetSpendInput {
			return &bsdk.DescribeBudgetSpendInput{
				AccountId: aws.String(testAccount), BudgetName: aws.String("b"), NextToken: aws.String("junk"),
			}
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newPrincipalFixture(t)
			createBudget(t, f, "plain", "10")

			_, err := f.client.CreateBudget(t.Context(), &bsdk.CreateBudgetInput{
				AccountId: aws.String(testAccount), Budget: attributedBudget("b", true),
			})
			require.NoError(t, err)

			_, err = f.client.DescribeBudgetSpend(t.Context(), tc.in())
			assert.Equal(t, tc.code, apiCode(err))
		})
	}
}

func TestSpendAttributionValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mutate func(*types.Budget)
		name   string
	}{
		{name: "dimension key mismatch", mutate: func(b *types.Budget) {
			b.BudgetLimitDimensions[0].Key = aws.String("IDENTITY_CENTER_USER")
		}},
		{name: "dimension without attribution", mutate: func(b *types.Budget) { b.SpendAttributions = nil }},
		{name: "attribution without metric", mutate: func(b *types.Budget) { b.Metrics = nil }},
		{name: "two attributions", mutate: func(b *types.Budget) {
			b.SpendAttributions = append(b.SpendAttributions, types.SpendAttributionIdentityCenterUser)
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newPrincipalFixture(t)
			bg := attributedBudget("b", true)
			tc.mutate(bg)

			_, err := f.client.CreateBudget(t.Context(), &bsdk.CreateBudgetInput{
				AccountId: aws.String(testAccount), Budget: bg,
			})
			assert.Equal(t, "InvalidParameterException", apiCode(err))
		})
	}
}

func TestDescribeBudgetSpendForPrincipal(t *testing.T) {
	t.Parallel()

	alice := "arn:aws:iam::123456789012:user/alice"

	tests := []struct {
		principal  *types.SpendPrincipal
		name       string
		code       string
		wantSpend  string
		wantStatus types.LimitStatus
		wantKeys   int
		wantItems  int
	}{
		{
			name:      "per principal budget",
			principal: &types.SpendPrincipal{Id: aws.String(alice), Type: types.SpendPrincipalTypeIamPrincipal},
			wantItems: 2, wantSpend: "150", wantStatus: types.LimitStatusLimitReached, wantKeys: 1,
		},
		{
			name:      "no spend",
			principal: &types.SpendPrincipal{Id: aws.String("nobody"), Type: types.SpendPrincipalTypeIamPrincipal},
			wantItems: 2, wantSpend: "0", wantStatus: types.LimitStatusWithinLimit, wantKeys: 1,
		},
		{
			name: "other type",
			principal: &types.SpendPrincipal{
				Id:   aws.String("user-1"),
				Type: types.SpendPrincipalTypeIdentityCenterUser,
			},
			wantItems: 0,
		},
		{
			name:      "bad type",
			principal: &types.SpendPrincipal{Id: aws.String("x"), Type: types.SpendPrincipalType("BOGUS")},
			code:      "InvalidParameterException",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newPrincipalFixture(t)

			for _, n := range []string{"a-per", "b-shared"} {
				_, err := f.client.CreateBudget(t.Context(), &bsdk.CreateBudgetInput{
					AccountId: aws.String(testAccount), Budget: attributedBudget(n, n == "a-per"),
				})
				require.NoError(t, err)
			}

			out, err := f.client.DescribeBudgetSpendForPrincipal(
				t.Context(),
				&bsdk.DescribeBudgetSpendForPrincipalInput{
					AccountId: aws.String(testAccount), Principal: tc.principal,
				},
			)
			if tc.code != "" {
				assert.Equal(t, tc.code, apiCode(err))

				return
			}

			require.NoError(t, err)
			require.Len(t, out.SpendByBudget, tc.wantItems)

			if tc.wantItems == 0 {
				return
			}

			first := out.SpendByBudget[0]
			assert.Equal(t, "a-per", aws.ToString(first.BudgetName))
			assert.Equal(t, tc.wantSpend, aws.ToString(first.Spend.Amount))
			assert.Len(t, first.Keys, tc.wantKeys)
			assert.Equal(t, tc.wantStatus, first.LimitStatus)
			assert.Empty(t, out.SpendByBudget[1].Keys)
		})
	}
}
