// Package servicecatalog emulates AWS Service Catalog.
package servicecatalog

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/awserr"
	"github.com/blackbirdworks/gopherstack/pkgs/awsmeta"
	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

const targetPrefix = "AWS242ServiceCatalogService."

// Handler serves the Service Catalog awsjson1.1 API.
type Handler struct {
	Backend       *InMemoryBackend
	ops           map[string]opFunc
	DefaultRegion string
}

type opFunc func(ctx context.Context, body []byte) (any, error)

// op adapts a typed backend method to an opFunc: decode the JSON body, call, return the response.
func op[I, O any](fn func(context.Context, *I) (*O, error)) opFunc {
	return func(ctx context.Context, body []byte) (any, error) {
		var in I

		if len(body) > 0 {
			if err := json.Unmarshal(body, &in, jsonx.V1()); err != nil {
				return nil, invalid("malformed request body: %v", err)
			}
		}

		return fn(ctx, &in)
	}
}

// NewHandler wraps a backend.
func NewHandler(backend *InMemoryBackend) *Handler {
	h := &Handler{Backend: backend, DefaultRegion: backend.Region()}
	h.ops = h.operations()

	return h
}

func (h *Handler) requestContext(r *http.Request) context.Context {
	ctx := r.Context()
	if _, ok := awsmeta.Key.Get(ctx); ok {
		return ctx
	}

	return awsmeta.Set(ctx, awsmeta.FromRequest(r, h.DefaultRegion))
}

// Reset clears all state.
func (h *Handler) Reset() { h.Backend.Reset() }

// Name returns the service name.
func (h *Handler) Name() string { return "ServiceCatalog" }

// GetSupportedOperations lists every routed operation.
func (h *Handler) GetSupportedOperations() []string {
	ops := make([]string, 0, len(h.ops))
	for name := range h.ops {
		ops = append(ops, name)
	}

	slices.Sort(ops)

	return ops
}

// ChaosServiceName returns the lowercase service name for fault rules.
func (h *Handler) ChaosServiceName() string { return serviceName }

// ChaosOperations lists the fault-injectable operations.
func (h *Handler) ChaosOperations() []string { return h.GetSupportedOperations() }

// ChaosRegions lists the regions this handler serves.
func (h *Handler) ChaosRegions() []string { return []string{h.DefaultRegion} }

// RouteMatcher matches the AWS242ServiceCatalogService X-Amz-Target prefix.
func (h *Handler) RouteMatcher() service.Matcher {
	return func(c *echo.Context) bool {
		if cborRoute().Matches(c.Request()) {
			return true
		}

		return strings.HasPrefix(c.Request().Header.Get("X-Amz-Target"), targetPrefix)
	}
}

// MatchPriority returns the routing priority.
func (h *Handler) MatchPriority() int { return service.PriorityHeaderExact }

// ExtractOperation returns the operation name from X-Amz-Target.
func (h *Handler) ExtractOperation(c *echo.Context) string {
	if r := c.Request(); cborRoute().Matches(r) {
		return cborRoute().Operation(r)
	}

	return strings.TrimPrefix(c.Request().Header.Get("X-Amz-Target"), targetPrefix)
}

// ExtractResource returns the operation name; the API has no single resource key.
func (h *Handler) ExtractResource(c *echo.Context) string { return h.ExtractOperation(c) }

// Handler returns the echo handler.
func (h *Handler) Handler() echo.HandlerFunc {
	return newCBORBridge().Wrap(func(c *echo.Context) error {
		ctx := h.requestContext(c.Request())

		body, err := httputils.ReadBody(c.Request())
		if err != nil {
			logger.Load(ctx).ErrorContext(ctx, "servicecatalog: read body failed", "error", err)

			return h.writeError(c, invalid("could not read the request body"))
		}

		name := h.ExtractOperation(c)

		fn, ok := h.ops[name]
		if !ok {
			return h.writeError(c, fmt.Errorf("%w: %s", errUnknownOperation, name))
		}

		out, err := fn(ctx, body)
		if err != nil {
			return h.writeError(c, err)
		}

		c.Response().Header().Set("Content-Type", "application/x-amz-json-1.1")

		return c.JSON(http.StatusOK, out)
	})
}

func (h *Handler) writeError(c *echo.Context, err error) error {
	apiError := awserr.Classify(err, errorTable(), apiErr("InternalFailure", http.StatusInternalServerError))
	if apiError.HTTPStatus == http.StatusInternalServerError {
		logger.Load(c.Request().Context()).ErrorContext(c.Request().Context(),
			"servicecatalog: internal error", "error", err)
	}

	return awserr.Write(c, awserr.ProtocolJSON11, apiError)
}

func (h *Handler) operations() map[string]opFunc {
	b := h.Backend
	m := map[string]opFunc{}

	registerPortfolioOps(m, b)
	registerShareOps(m, b)
	registerProductOps(m, b)
	registerArtifactOps(m, b)
	registerConstraintOps(m, b)
	registerTagOptionOps(m, b)
	registerServiceActionOps(m, b)
	registerProvisioningOps(m, b)
	registerPlanOps(m, b)

	return m
}
