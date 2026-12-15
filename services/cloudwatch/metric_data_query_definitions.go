package cloudwatch

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/aws/smithy-go/encoding/cbor"
	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	maxMetricDataQueryDefinitions     = 1000
	maxQueryDefinitionPathBytes       = 1015
	defaultListQueryDefinitionsLimit  = 100
	errCodeLimitExceededException     = "LimitExceededException"
	metricDataQueryDefinitionIDPrefix = "mqd-"
)

var (
	ErrMetricDataQueryDefinitionNotFound = errors.New(errResourceNotFoundException)
	ErrMetricDataQueryDefinitionConflict = errors.New(errCodeConflict)
	ErrMetricDataQueryDefinitionLimit    = errors.New(errCodeLimitExceededException)
)

const keyUpdatedAt = "UpdatedAt"

func queryTypes() []string { return []string{"PROMQL", "SQL", "METRIC_MATH"} }

// MetricDataQueryDefinition is a saved metric query; the expression is stored, never evaluated.
type MetricDataQueryDefinition struct {
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	ID         string    `json:"id"`
	Path       string    `json:"path"`
	Expression string    `json:"expression"`
	Type       string    `json:"type"`
}

func (b *InMemoryBackend) metricDataQueryDefinitionArn(id string) string {
	return arn.Build("cloudwatch", b.region, b.accountID, "metric-query-definition/"+id)
}

func validateQueryDefinitionPath(path string) error {
	switch {
	case path == "":
		return fmt.Errorf("%w: Path is required", ErrValidation)
	case len(path) > maxQueryDefinitionPathBytes:
		return fmt.Errorf("%w: Path must be at most %d bytes", ErrValidation, maxQueryDefinitionPathBytes)
	case strings.HasPrefix(path, "/") || strings.HasSuffix(path, "/"):
		return fmt.Errorf("%w: Path cannot start or end with a slash", ErrValidation)
	case strings.Contains(path, "//"):
		return fmt.Errorf("%w: Path cannot contain an empty folder name", ErrValidation)
	}

	return nil
}

// PutMetricDataQueryDefinition creates a definition (empty id) or replaces path, expression and
// type of an existing one, returning the stored copy and its ARN.
func (b *InMemoryBackend) PutMetricDataQueryDefinition(
	id, path, expression, queryType string,
) (MetricDataQueryDefinition, string, error) {
	if err := validateQueryDefinitionPath(path); err != nil {
		return MetricDataQueryDefinition{}, "", err
	}

	if strings.TrimSpace(expression) == "" {
		return MetricDataQueryDefinition{}, "", fmt.Errorf("%w: Expression is required", ErrValidation)
	}

	if !slices.Contains(queryTypes(), queryType) {
		return MetricDataQueryDefinition{}, "", fmt.Errorf("%w: Type must be one of %v", ErrValidation, queryTypes())
	}

	b.mu.Lock("PutMetricDataQueryDefinition")
	defer b.mu.Unlock()

	for _, d := range b.metricDataQueryDefs.All() {
		if d.Path == path && d.ID != id {
			return MetricDataQueryDefinition{}, "", fmt.Errorf(
				"%w: path %q is already used by another definition", ErrMetricDataQueryDefinitionConflict, path)
		}
	}

	now := time.Now().UTC()

	var def MetricDataQueryDefinition

	if id == "" {
		if b.metricDataQueryDefs.Len() >= maxMetricDataQueryDefinitions {
			return MetricDataQueryDefinition{}, "", fmt.Errorf(
				"%w: at most %d metric data query definitions per Region",
				ErrMetricDataQueryDefinitionLimit, maxMetricDataQueryDefinitions)
		}

		def = MetricDataQueryDefinition{ID: awsid.New(metricDataQueryDefinitionIDPrefix), CreatedAt: now}
	} else {
		cur, ok := b.metricDataQueryDefs.Get(id)
		if !ok {
			return MetricDataQueryDefinition{}, "", fmt.Errorf(
				"%w: metric data query definition %q not found", ErrMetricDataQueryDefinitionNotFound, id)
		}

		def = *cur
	}

	def.Path, def.Expression, def.Type, def.UpdatedAt = path, expression, queryType, now
	b.metricDataQueryDefs.Put(&def)

	return def, b.metricDataQueryDefinitionArn(def.ID), nil
}

// GetMetricDataQueryDefinition returns a definition and its ARN.
func (b *InMemoryBackend) GetMetricDataQueryDefinition(id string) (MetricDataQueryDefinition, string, error) {
	b.mu.RLock("GetMetricDataQueryDefinition")
	defer b.mu.RUnlock()

	def, ok := b.metricDataQueryDefs.Get(id)
	if !ok {
		return MetricDataQueryDefinition{}, "", fmt.Errorf(
			"%w: metric data query definition %q not found", ErrMetricDataQueryDefinitionNotFound, id)
	}

	return *def, b.metricDataQueryDefinitionArn(id), nil
}

// DeleteMetricDataQueryDefinition removes a definition; it reports the ARN of what was removed, "" if absent.
func (b *InMemoryBackend) DeleteMetricDataQueryDefinition(id string) string {
	b.mu.Lock("DeleteMetricDataQueryDefinition")
	defer b.mu.Unlock()

	if _, ok := b.metricDataQueryDefs.Get(id); !ok {
		return ""
	}

	b.metricDataQueryDefs.Delete(id)

	return b.metricDataQueryDefinitionArn(id)
}

// ListMetricDataQueryDefinitions pages definitions ordered by path.
func (b *InMemoryBackend) ListMetricDataQueryDefinitions(
	nextToken string, maxResults int,
) page.Page[MetricDataQueryDefinition] {
	b.mu.RLock("ListMetricDataQueryDefinitions")
	defer b.mu.RUnlock()

	all := make([]MetricDataQueryDefinition, 0, b.metricDataQueryDefs.Len())
	for _, d := range b.metricDataQueryDefs.All() {
		all = append(all, *d)
	}

	slices.SortFunc(all, func(a, c MetricDataQueryDefinition) int { return strings.Compare(a.Path, c.Path) })

	return page.New(all, nextToken, maxResults, defaultListQueryDefinitionsLimit)
}

func classifyQueryDefinitionError(err error) (errClass, bool) {
	switch {
	case errors.Is(err, ErrMetricDataQueryDefinitionNotFound):
		return errClass{query: errResourceNotFoundException, cbor: errResourceNotFoundException,
			status: http.StatusNotFound}, true
	case errors.Is(err, ErrMetricDataQueryDefinitionConflict):
		return errClass{query: errCodeConflict, cbor: errCodeConflict, status: http.StatusConflict}, true
	case errors.Is(err, ErrMetricDataQueryDefinitionLimit):
		return badRequest(errCodeLimitExceededException, errCodeLimitExceededException), true
	}

	return errClass{}, false
}

func definitionCBOR(d MetricDataQueryDefinition, defArn string) cbor.Map {
	return cbor.Map{
		keyArn:       cbor.String(defArn),
		"CreatedAt":  cborFromTime(d.CreatedAt),
		"Expression": cbor.String(d.Expression),
		"Id":         cbor.String(d.ID),
		"Path":       cbor.String(d.Path),
		"Type":       cbor.String(d.Type),
		keyUpdatedAt: cborFromTime(d.UpdatedAt),
	}
}

func (h *Handler) cborPutMetricDataQueryDefinition(input cbor.Map, c *echo.Context) error {
	id := cborStr(input, "Id")

	def, defArn, err := h.Backend.PutMetricDataQueryDefinition(
		id, cborStr(input, "Path"), cborStr(input, "Expression"), cborStr(input, "Type"))
	if err != nil {
		return h.cborBackendError(c, err)
	}

	if id == "" {
		h.applyCreationTags(input, defArn)
	}

	return writeCBOR(c, definitionCBOR(def, defArn))
}

func (h *Handler) cborGetMetricDataQueryDefinition(input cbor.Map, c *echo.Context) error {
	def, defArn, err := h.Backend.GetMetricDataQueryDefinition(cborStr(input, "Id"))
	if err != nil {
		return h.cborBackendError(c, err)
	}

	return writeCBOR(c, definitionCBOR(def, defArn))
}

func (h *Handler) cborDeleteMetricDataQueryDefinition(input cbor.Map, c *echo.Context) error {
	if defArn := h.Backend.DeleteMetricDataQueryDefinition(cborStr(input, "Id")); defArn != "" {
		h.deleteResourceTags(defArn)
	}

	return writeCBOR(c, cbor.Map{})
}

func (h *Handler) cborListMetricDataQueryDefinitions(input cbor.Map, c *echo.Context) error {
	p := h.Backend.ListMetricDataQueryDefinitions(cborStr(input, "NextToken"), int(cborInt32(input, "MaxResults")))
	items := make(cbor.List, 0, len(p.Data))

	for _, d := range p.Data {
		items = append(items, cbor.Map{
			"Id": cbor.String(d.ID), "Path": cbor.String(d.Path), "Type": cbor.String(d.Type),
			keyUpdatedAt: cborFromTime(d.UpdatedAt),
		})
	}

	out := cbor.Map{"Items": items}
	if p.Next != "" {
		out["NextToken"] = cbor.String(p.Next)
	}

	return writeCBOR(c, out)
}
