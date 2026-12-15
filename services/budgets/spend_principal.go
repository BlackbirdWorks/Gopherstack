package budgets

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	maxPrincipalFilterValues = 20
	limitWithin              = "WITHIN_LIMIT"
	limitReached             = "LIMIT_REACHED"
	matchEquals              = "EQUALS"
)

// PrincipalSpend is one principal's spend over a window.
type PrincipalSpend struct {
	LastUsage time.Time
	Type      string
	ID        string
	Amount    float64
}

// PrincipalSpendSource supplies per-principal spend; expr and filters narrow it like SpendSource.
type PrincipalSpendSource interface {
	PrincipalSpend(
		start, end time.Time, principalType string, expr *Expression, filters map[string][]string, metric string,
	) []PrincipalSpend
}

// SpendGroup is one row of DescribeBudgetSpend.
type SpendGroup struct {
	LastUsageTime *Timestamp `json:"LastUsageTime,omitempty"`
	Spend         *Spend     `json:"Spend,omitempty"`
	LimitStatus   string     `json:"LimitStatus,omitempty"`
	Keys          []string   `json:"Keys"`
}

// BudgetSpend is the DescribeBudgetSpend payload.
type BudgetSpend struct {
	BudgetLimit           *Spend
	LastUpdatedTime       *Timestamp
	TimePeriod            *TimePeriod
	NextToken             string
	BudgetLimitDimensions []BudgetLimitDimension
	GroupDefinitions      []GroupDefinition
	SpendByGroup          []SpendGroup
}

// SpendPrincipal identifies a principal.
type SpendPrincipal struct {
	ID   string `json:"Id"`
	Type string `json:"Type"`
}

// PerBudgetSpendItem is a principal's spend in one budget.
type PerBudgetSpendItem struct {
	BudgetLimit           *Spend                 `json:"BudgetLimit,omitempty"`
	LastUpdatedTime       *Timestamp             `json:"LastUpdatedTime,omitempty"`
	LastUsageTime         *Timestamp             `json:"LastUsageTime,omitempty"`
	Spend                 *Spend                 `json:"Spend,omitempty"`
	TimePeriod            *TimePeriod            `json:"TimePeriod,omitempty"`
	BudgetName            string                 `json:"BudgetName"`
	LimitStatus           string                 `json:"LimitStatus,omitempty"`
	BudgetLimitDimensions []BudgetLimitDimension `json:"BudgetLimitDimensions,omitempty"`
	Keys                  []string               `json:"Keys"`
}

func validateSpendAttribution(bg *Budget) error {
	if len(bg.SpendAttributions) > 1 {
		return fail(ErrInvalidParameter, "SpendAttributions accepts at most one value")
	}

	if len(bg.BudgetLimitDimensions) > 1 {
		return fail(ErrInvalidParameter, "BudgetLimitDimensions accepts at most one dimension")
	}

	if len(bg.SpendAttributions) == 0 {
		if len(bg.BudgetLimitDimensions) > 0 {
			return fail(ErrInvalidParameter, "BudgetLimitDimensions needs a matching SpendAttributions value")
		}

		return nil
	}

	attr := bg.SpendAttributions[0]
	if !oneOf(attr, attrIdentityCenterUser, attrIAMPrincipal) {
		return fail(ErrInvalidParameter, "SpendAttributions value %q is not valid", attr)
	}

	if !spendOpsMetric(bg) {
		return fail(ErrInvalidParameter,
			"SpendAttributions needs the %s or %s metric", metricPublicOnDemand, metricEstimatedContracted)
	}

	for _, d := range bg.BudgetLimitDimensions {
		if d.Type != dimensionType || d.Key != attr {
			return fail(
				ErrInvalidParameter,
				"BudgetLimitDimensions key must equal SpendAttributions and type be %s",
				dimensionType,
			)
		}
	}

	return nil
}

func spendOpsMetric(bg *Budget) bool {
	return bg.BudgetType == budgetTypeCost &&
		(slices.Contains(bg.Metrics, metricPublicOnDemand) || slices.Contains(bg.Metrics, metricEstimatedContracted))
}

func attribution(bg *Budget) string {
	if len(bg.SpendAttributions) == 0 {
		return ""
	}

	return bg.SpendAttributions[0]
}

func hasLimitDimension(bg *Budget) bool { return len(bg.BudgetLimitDimensions) > 0 }

// principalSpendLocked returns per-principal spend over [start, end); nil without attribution or a source.
func (b *InMemoryBackend) principalSpendLocked(bg *Budget, start, end time.Time) []PrincipalSpend {
	src, ok := b.spend.(PrincipalSpendSource)
	if !ok || attribution(bg) == "" {
		return nil
	}

	if bg.FilterExpression != nil {
		return src.PrincipalSpend(
			start,
			end,
			attribution(bg),
			bg.FilterExpression,
			spendFilters(bg, false),
			metricFor(bg),
		)
	}

	return src.PrincipalSpend(start, end, attribution(bg), nil, spendFilters(bg, true), metricFor(bg))
}

func sumPrincipals(rows []PrincipalSpend) float64 {
	total := 0.0
	for _, r := range rows {
		total += r.Amount
	}

	return total
}

// spendWindowLocked is the start of the budget's current period and the end of the spend window inside it.
func (b *InMemoryBackend) spendWindowLocked(bg *Budget) (time.Time, time.Time, bool) {
	now := b.now()

	start, end, ok := currentPeriod(bg, now)
	if !ok {
		return time.Time{}, time.Time{}, false
	}

	return start, minTime(end, startOfDay(now).AddDate(0, 0, 1)), true
}

func (b *InMemoryBackend) periodOf(bg *Budget) *TimePeriod {
	if start, end, ok := currentPeriod(bg, b.now()); ok {
		return &TimePeriod{Start: ts(start), End: ts(end)}
	}

	return deepCopy(bg.TimePeriod)
}

func limitStatus(spent float64, limit *Spend) string {
	if limit != nil && spent >= parseAmount(limit.Amount) && parseAmount(limit.Amount) > 0 {
		return limitReached
	}

	return limitWithin
}

func (b *InMemoryBackend) limitOf(bg *Budget) *Spend {
	start, _, ok := currentPeriod(bg, b.now())
	if !ok {
		return bg.BudgetLimit
	}

	return limitForPeriod(bg, start)
}

func usageTime(t time.Time) *Timestamp {
	if t.IsZero() {
		return nil
	}

	return ts(t)
}

func (b *InMemoryBackend) spendSummaryLocked(bg *Budget) *SpendSummary {
	if !spendOpsMetric(bg) {
		return nil
	}

	unit := limitUnit(bg)
	out := &SpendSummary{LastUpdatedTime: ts(b.now()), TotalSpend: &Spend{Amount: "0", Unit: unit}}

	start, until, ok := b.spendWindowLocked(bg)
	if !ok {
		return out
	}

	if attribution(bg) == "" {
		if v, found := b.periodSpendLocked(bg, start, until); found {
			out.TotalSpend.Amount = formatAmount(v)
		}

		return out
	}

	rows := b.principalSpendLocked(bg, start, until)
	out.TotalSpend.Amount = formatAmount(sumPrincipals(rows))

	if hasLimitDimension(bg) {
		limit := b.limitOf(bg)
		reached := int32(0)

		for _, r := range rows {
			if limitStatus(r.Amount, limit) == limitReached {
				reached++
			}
		}

		withSpend := int32(min(len(rows), math.MaxInt32))
		out.LimitsReached, out.PrincipalsWithSpend = &reached, &withSpend
	}

	return out
}

func validateSpendFilter(bg *Budget, f *Expression) ([]string, error) {
	if f == nil {
		return nil, nil
	}

	d := f.Dimensions
	if attribution(bg) == "" || d == nil || d.Key != attribution(bg) || f.Not != nil || len(f.And) > 0 ||
		len(f.Or) > 0 ||
		f.Tags != nil ||
		f.CostCategories != nil ||
		f.ProductAttributes != nil {
		return nil, fail(ErrInvalidParameter,
			"FilterExpression must be one Dimensions clause keyed by the budget's SpendAttributions value")
	}

	if len(d.Values) < 1 || len(d.Values) > maxPrincipalFilterValues {
		return nil, fail(ErrInvalidParameter, "FilterExpression needs 1 to %d principal IDs", maxPrincipalFilterValues)
	}

	for _, m := range d.MatchOptions {
		if m != matchEquals {
			return nil, fail(ErrInvalidParameter, "FilterExpression MatchOptions accepts only %s", matchEquals)
		}
	}

	return d.Values, nil
}

func validateSpendGroupBy(bg *Budget, groupBy []GroupDefinition) (bool, error) {
	if len(groupBy) > 1 {
		return false, fail(ErrInvalidParameter, "GroupBy accepts at most one entry")
	}

	if len(groupBy) == 0 {
		return hasLimitDimension(bg), nil
	}

	g := groupBy[0]
	if g.Type != dimensionType || attribution(bg) == "" || g.Key != attribution(bg) {
		return false, fail(ErrInvalidParameter,
			"GroupBy must be one %s entry keyed by the budget's SpendAttributions value", dimensionType)
	}

	return true, nil
}

// DescribeBudgetSpend returns the current-period spend of a budget, optionally per principal.
func (b *InMemoryBackend) DescribeBudgetSpend(
	account, name string, filter *Expression, groupBy []GroupDefinition, token string, maxResults *int32,
) (*BudgetSpend, error) {
	if err := validateAccount(account); err != nil {
		return nil, err
	}

	b.mu.RLock("DescribeBudgetSpend")
	defer b.mu.RUnlock()

	r, err := b.budgetLocked(account, name)
	if err != nil {
		return nil, err
	}

	bg := &r.Budget
	if !spendOpsMetric(bg) {
		return nil, fail(ErrInvalidParameter, "budget %s does not use the %s or %s metric",
			name, metricPublicOnDemand, metricEstimatedContracted)
	}

	ids, err := validateSpendFilter(bg, filter)
	if err != nil {
		return nil, err
	}

	byPrincipal, err := validateSpendGroupBy(bg, groupBy)
	if err != nil {
		return nil, err
	}

	rows := b.spendRowsLocked(bg, ids, byPrincipal)

	pg, err := paginate(b.now(), rows, token, maxResults, maxBudgetsPageSize)
	if err != nil {
		return nil, err
	}

	out := &BudgetSpend{
		BudgetLimit:           b.limitOf(bg),
		BudgetLimitDimensions: slices.Clone(bg.BudgetLimitDimensions),
		LastUpdatedTime:       ts(b.now()),
		TimePeriod:            b.periodOf(bg),
		SpendByGroup:          pg.Data,
		NextToken:             pg.Next,
	}

	if byPrincipal {
		out.GroupDefinitions = []GroupDefinition{{Key: attribution(bg), Type: dimensionType}}
	}

	return out, nil
}

func (b *InMemoryBackend) spendRowsLocked(bg *Budget, ids []string, byPrincipal bool) []SpendGroup {
	unit := limitUnit(bg)
	limit := b.limitOf(bg)

	start, until, ok := b.spendWindowLocked(bg)
	if !ok {
		if byPrincipal {
			return []SpendGroup{}
		}

		return []SpendGroup{
			{Keys: []string{}, Spend: &Spend{Amount: "0", Unit: unit}, LimitStatus: limitStatus(0, limit)},
		}
	}

	if attribution(bg) == "" {
		total, _ := b.periodSpendLocked(bg, start, until)

		return []SpendGroup{{
			Keys: []string{}, Spend: &Spend{Amount: formatAmount(total), Unit: unit},
			LimitStatus: limitStatus(total, limit),
		}}
	}

	prs := b.principalSpendLocked(bg, start, until)
	if len(ids) > 0 {
		prs = slices.DeleteFunc(prs, func(p PrincipalSpend) bool { return !slices.Contains(ids, p.ID) })
	}

	total := sumPrincipals(prs)

	if !byPrincipal {
		return []SpendGroup{{
			Keys: []string{}, Spend: &Spend{Amount: formatAmount(total), Unit: unit},
			LimitStatus: limitStatus(total, limit),
		}}
	}

	slices.SortFunc(prs, func(x, y PrincipalSpend) int {
		return cmp.Or(cmp.Compare(y.Amount, x.Amount), cmp.Compare(x.ID, y.ID))
	})

	rows := make([]SpendGroup, 0, len(prs))

	for _, p := range prs {
		status := limitStatus(p.Amount, limit)
		if !hasLimitDimension(bg) {
			status = limitStatus(total, limit)
		}

		g := SpendGroup{
			Keys:        []string{p.ID},
			Spend:       &Spend{Amount: formatAmount(p.Amount), Unit: unit},
			LimitStatus: status,
		}
		if hasLimitDimension(bg) {
			g.LastUsageTime = usageTime(p.LastUsage)
		}

		rows = append(rows, g)
	}

	return rows
}

// DescribeBudgetSpendForPrincipal returns one principal's current-period spend in every budget that attributes it.
func (b *InMemoryBackend) DescribeBudgetSpendForPrincipal(
	account string, p SpendPrincipal, token string, maxResults *int32,
) (page.Page[PerBudgetSpendItem], error) {
	if err := validateAccount(account); err != nil {
		return page.Page[PerBudgetSpendItem]{}, err
	}

	if p.ID == "" || !oneOf(p.Type, attrIdentityCenterUser, attrIAMPrincipal) {
		return page.Page[PerBudgetSpendItem]{}, fail(ErrInvalidParameter, "Principal needs an Id and a valid Type")
	}

	b.mu.RLock("DescribeBudgetSpendForPrincipal")
	defer b.mu.RUnlock()

	var items []PerBudgetSpendItem

	for _, r := range b.accountBudgetsLocked(account) {
		bg := &r.Budget
		if attribution(bg) != p.Type || !spendOpsMetric(bg) {
			continue
		}

		items = append(items, b.principalItemLocked(bg, p))
	}

	return paginate(b.now(), items, token, maxResults, maxBudgetsPageSize)
}

func (b *InMemoryBackend) principalItemLocked(bg *Budget, p SpendPrincipal) PerBudgetSpendItem {
	limit := b.limitOf(bg)
	item := PerBudgetSpendItem{
		BudgetName: bg.BudgetName, BudgetLimit: limit, TimePeriod: b.periodOf(bg),
		BudgetLimitDimensions: slices.Clone(bg.BudgetLimitDimensions), LastUpdatedTime: ts(b.now()),
		Keys: []string{}, Spend: &Spend{Amount: "0", Unit: limitUnit(bg)},
	}

	if hasLimitDimension(bg) {
		item.Keys = []string{p.ID}
	}

	var (
		spent, total float64
		last         time.Time
	)

	if start, until, ok := b.spendWindowLocked(bg); ok {
		for _, row := range b.principalSpendLocked(bg, start, until) {
			total += row.Amount

			if row.ID == p.ID {
				spent, last = row.Amount, row.LastUsage
			}
		}
	}

	item.Spend.Amount = formatAmount(spent)
	item.LastUsageTime = usageTime(last)

	if hasLimitDimension(bg) {
		item.LimitStatus = limitStatus(spent, limit)
	} else {
		item.LimitStatus = limitStatus(total, limit)
	}

	return item
}
