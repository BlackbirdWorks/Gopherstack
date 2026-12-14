package bedrockagentcore

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/awsmeta"
	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/restroute"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

const (
	uaMarker      = "api/bedrockagentcore#"
	matchPriority = 88
	reapInterval  = 30 * time.Second
)

// opProtectedResource serves the RFC 9728 document; it is not an SDK operation, so it is not listed as supported.
const opProtectedResource = "GetRuntimeProtectedResourceMetadata"

type rawFunc func(c *echo.Context, params map[string]string) error

// Handler serves the AgentCore data-plane REST API.
type Handler struct {
	Backend       *InMemoryBackend
	server        *restroute.Server
	raw           map[string]rawFunc
	DefaultRegion string
}

// NewHandler wraps a backend.
func NewHandler(backend *InMemoryBackend) *Handler {
	h := &Handler{Backend: backend, DefaultRegion: backend.region}
	h.server = &restroute.Server{Router: restroute.New(routes()), Ops: backend.ops(), Context: h.requestContext}
	h.raw = map[string]rawFunc{
		"InvokeAgentRuntime":        backend.invokeAgentRuntime,
		"GetAgentCard":              backend.getAgentCard,
		"StopRuntimeSession":        backend.stopRuntimeSession,
		"InvokeAgentRuntimeCommand": backend.invokeAgentRuntimeCommand,
		"InvokeCodeInterpreter":     backend.invokeCodeInterpreter,
	}

	return h
}

func (h *Handler) requestContext(r *http.Request) context.Context {
	ctx := r.Context()
	ctx = withPaymentCaller(ctx, r.Header.Get(headerPaymentsUser), r.Header.Get(headerPaymentsAgent))

	if _, ok := awsmeta.Key.Get(ctx); ok {
		return ctx
	}

	return awsmeta.Set(ctx, awsmeta.FromRequest(r, h.DefaultRegion))
}

// Name returns the service name.
func (h *Handler) Name() string { return "BedrockAgentCore" }

// Reset clears all state.
func (h *Handler) Reset() { h.Backend.Reset() }

// Shutdown stops every container the service started.
func (h *Handler) Shutdown(_ context.Context) { h.Backend.Close() }

// GetSupportedOperations lists every implemented operation.
func (h *Handler) GetSupportedOperations() []string {
	ops := make([]string, 0, len(h.server.Ops)+len(h.raw))
	for op := range h.server.Ops {
		ops = append(ops, op)
	}

	for op := range h.raw {
		ops = append(ops, op)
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

// RouteMatcher matches by SigV4 signing name (or the data-plane SDK user agent) plus a known path shape;
// the unsigned protected-resource metadata fetch matches by path alone.
func (h *Handler) RouteMatcher() service.Matcher {
	return func(c *echo.Context) bool {
		r := c.Request()
		if !h.server.Router.Handles(restroute.EscapedPath(r)) {
			return false
		}

		if op, _ := h.server.Operation(r); op == opProtectedResource {
			return true
		}

		return httputils.ExtractServiceFromRequest(r) == signingName ||
			service.MatchesUserAgentMarker(r.Header, uaMarker)
	}
}

// MatchPriority returns the routing priority.
func (h *Handler) MatchPriority() int { return matchPriority }

// ExtractOperation returns the operation name.
func (h *Handler) ExtractOperation(c *echo.Context) string {
	op, _ := h.server.Operation(c.Request())
	if op == "" {
		return "Unknown"
	}

	return op
}

// ExtractResource returns the memory, runtime or tool the request addresses.
func (h *Handler) ExtractResource(c *echo.Context) string {
	_, params := h.server.Operation(c.Request())

	for _, k := range []string{"agentRuntimeArn", "memoryId", "codeInterpreterIdentifier", "browserIdentifier"} {
		if v := params[k]; v != "" {
			return v
		}
	}

	return ""
}

// Handler returns the echo handler.
func (h *Handler) Handler() echo.HandlerFunc {
	rest := h.server.Handler()

	return func(c *echo.Context) error {
		op, params := h.server.Operation(c.Request())
		if op == opProtectedResource {
			return h.Backend.getRuntimeProtectedResource(c, params)
		}

		if fn, ok := h.raw[op]; ok {
			c.SetRequest(c.Request().WithContext(h.requestContext(c.Request())))

			return fn(c, params)
		}

		return rest(c)
	}
}

// StartWorker reaps idle runtime sessions and expired tool sessions.
func (h *Handler) StartWorker(ctx context.Context) error {
	go func() {
		t := time.NewTicker(reapInterval)
		defer t.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				h.Backend.ReapIdle()
			}
		}
	}()

	return nil
}
