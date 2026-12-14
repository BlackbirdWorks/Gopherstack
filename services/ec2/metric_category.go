package ec2

import (
	"errors"
	"fmt"
	"slices"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

// ErrMetricCategoryNotFound is returned when a metric category does not exist.
var ErrMetricCategoryNotFound = errors.New("InvalidMetricCategoryId.NotFound")

// MetricCategory is a named set of additional detailed-monitoring metrics.
type MetricCategory struct {
	ID          string   `json:"id,omitempty"`
	ClientToken string   `json:"clientToken,omitempty"`
	Metrics     []string `json:"metrics,omitempty"`
}

func validateMetricNames(metrics []string) error {
	if len(metrics) == 0 {
		return fmt.Errorf("%w: Metric is required", ErrMissingParameter)
	}

	if slices.Contains(metrics, "") {
		return fmt.Errorf("%w: a metric name cannot be empty", ErrInvalidParameter)
	}

	return nil
}

func cloneMetricCategory(c *MetricCategory) MetricCategory {
	cp := *c
	cp.Metrics = slices.Clone(c.Metrics)

	return cp
}

// CreateMetricCategory creates a metric category.
func (b *InMemoryBackend) CreateMetricCategory(
	metrics []string, clientToken string, tags map[string]string,
) (*MetricCategory, error) {
	if err := validateMetricNames(metrics); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateMetricCategory")
	defer b.mu.Unlock()

	if clientToken != "" {
		for _, c := range b.metricCategories.All() {
			if c.ClientToken == clientToken {
				cp := cloneMetricCategory(c)

				return &cp, nil
			}
		}
	}

	c := &MetricCategory{ID: awsid.New("metcat-"), ClientToken: clientToken, Metrics: slices.Clone(metrics)}
	b.metricCategories.Put(c)
	b.setTagsLocked(c.ID, tags)

	cp := cloneMetricCategory(c)

	return &cp, nil
}

// ModifyMetricCategory replaces the metrics of a category with a different set.
func (b *InMemoryBackend) ModifyMetricCategory(id string, metrics []string) (*MetricCategory, error) {
	if err := requireParam("MetricCategoryId", id); err != nil {
		return nil, err
	}

	if err := validateMetricNames(metrics); err != nil {
		return nil, err
	}

	b.mu.Lock("ModifyMetricCategory")
	defer b.mu.Unlock()

	c, ok := b.metricCategories.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrMetricCategoryNotFound, id)
	}

	if sameStringSet(c.Metrics, metrics) {
		return nil, fmt.Errorf("%w: the metrics must differ from the current set", ErrInvalidParameter)
	}

	c.Metrics = slices.Clone(metrics)
	cp := cloneMetricCategory(c)

	return &cp, nil
}

func sameStringSet(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)

	return slices.Equal(slices.Compact(x), slices.Compact(y))
}

// DeleteMetricCategory deletes a metric category.
func (b *InMemoryBackend) DeleteMetricCategory(id string) error {
	if err := requireParam("MetricCategoryId", id); err != nil {
		return err
	}

	b.mu.Lock("DeleteMetricCategory")
	defer b.mu.Unlock()

	if !b.metricCategories.Has(id) {
		return fmt.Errorf("%w: %s", ErrMetricCategoryNotFound, id)
	}

	b.metricCategories.Delete(id)
	delete(b.tags, id)

	return nil
}

// DescribeMetricCategories returns the named metric categories, or all of them.
func (b *InMemoryBackend) DescribeMetricCategories(ids []string) ([]MetricCategory, error) {
	b.mu.RLock("DescribeMetricCategories")
	defer b.mu.RUnlock()

	rows, err := listByIDs(b.metricCategories, ids, ErrMetricCategoryNotFound)
	if err != nil {
		return nil, err
	}

	for i := range rows {
		rows[i] = cloneMetricCategory(&rows[i])
	}

	return rows, nil
}
