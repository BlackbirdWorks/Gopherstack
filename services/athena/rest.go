package athena

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/restroute"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

const (
	signingName = "athena"
	uaMarker    = "api/athena"
	targetStart = "AmazonAthena"

	queryList  = "list"
	queryInt   = "int"
	queryFloat = "float"
	queryBool  = "bool"
)

func hasAthenaTarget(r *http.Request) bool {
	return strings.HasPrefix(r.Header.Get("X-Amz-Target"), targetStart)
}

// isRESTCall reports whether r is a restJson1 call: a known route signed for athena or sent by its SDK.
func isRESTCall(r *http.Request) bool {
	if !restRouter().Handles(restroute.EscapedPath(r)) {
		return false
	}

	return httputils.ExtractServiceFromRequest(r) == signingName || service.MatchesUserAgentMarker(r.Header, uaMarker)
}

func restOperation(r *http.Request) (string, map[string]string) {
	return restRouter().Match(r.Method, restroute.EscapedPath(r))
}

func (h *Handler) serveREST(c *echo.Context) error {
	r := c.Request()
	ctx := r.Context()

	op, labels := restOperation(r)

	body, err := httputils.ReadBody(r)
	if err != nil {
		return restroute.WriteError(c, http.StatusInternalServerError, errTypeInternalServer,
			"internal server error", nil)
	}

	if op == "GetQueryResultStream" {
		return h.serveResultStream(c, labels)
	}

	input, err := restInput(specs()[op], labels, r, body)
	if err != nil {
		return h.writeRESTError(ctx, c, op, err)
	}

	resp, err := h.doDispatch(ctx, op, input)
	if err != nil {
		return h.writeRESTError(ctx, c, op, err)
	}

	return c.JSONBlob(http.StatusOK, resp)
}

// restInput folds the body, path labels and query members into the operation's JSON input.
func restInput(sp *opSpec, labels map[string]string, r *http.Request, body []byte) ([]byte, error) {
	in := map[string]any{}

	if len(body) > 0 {
		if err := json.Unmarshal(body, &in, jsonx.V1(), jsonx.UseNumber()); err != nil {
			return nil, fmt.Errorf("%w: request body is not valid JSON", ErrValidation)
		}
	}

	for k, v := range labels {
		in[k] = v
	}

	query := r.URL.Query()

	for _, name := range sp.Query {
		vals, ok := query[name]
		if !ok || len(vals) == 0 {
			continue
		}

		v, err := queryValue(sp.QueryTy[name], name, vals)
		if err != nil {
			return nil, err
		}

		in[name] = v
	}

	return json.Marshal(in, jsonx.V1())
}

func queryValue(ty, name string, vals []string) (any, error) {
	switch ty {
	case queryList:
		return vals, nil
	case queryInt:
		n, err := strconv.ParseInt(vals[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: %s must be an integer", ErrValidation, name)
		}

		return n, nil
	case queryFloat:
		f, err := strconv.ParseFloat(vals[0], 64)
		if err != nil {
			return nil, fmt.Errorf("%w: %s must be a number", ErrValidation, name)
		}

		return f, nil
	case queryBool:
		b, err := strconv.ParseBool(vals[0])
		if err != nil {
			return nil, fmt.Errorf("%w: %s must be a boolean", ErrValidation, name)
		}

		return b, nil
	}

	return vals[0], nil
}

func (h *Handler) writeRESTError(ctx context.Context, c *echo.Context, action string, err error) error {
	status, code := classifyError(err)

	log := logger.Load(ctx)
	if status == http.StatusInternalServerError {
		log.ErrorContext(ctx, "Athena internal error", "error", err, "action", action)
	} else {
		log.WarnContext(ctx, "Athena request error", "error", err, "action", action)
	}

	return restroute.WriteError(c, status, code, stripExceptionPrefix(err.Error()), nil)
}

func restResource(r *http.Request) string {
	_, labels := restOperation(r)

	first := ""

	for k := range labels {
		if first == "" || k < first {
			first = k
		}
	}

	return labels[first]
}
