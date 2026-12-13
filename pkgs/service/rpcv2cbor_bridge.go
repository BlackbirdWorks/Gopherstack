package service

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/encoding/cbor"
	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	rpcv2PathPrefix  = "/service/"
	rpcv2PathInfix   = "/operation/"
	rpcv2ContentType = "application/cbor"
	jsonContentType  = "application/x-amz-json-1.0"
	rpcv2ServedKey   = "rpcv2cbor.served"
)

// RPCv2CBORBridge serves a JSON-target service's operations to SDK clients
// that speak Smithy RPCv2 CBOR (POST /service/<Name>/operation/<Op>), by
// translating each request into its X-Amz-Target JSON form and re-encoding
// the JSON response as CBOR.
type RPCv2CBORBridge struct {
	// Outputs returns each operation's SDK output schema, which types the
	// response (timestamps, blobs, integers vs floats). A bridge without it
	// only routes; serving a response fails.
	Outputs func() map[string]*smithy.Schema
	// Name is the Smithy service shape name, e.g. "CodeConnections_20231201".
	Name string
}

// Matches reports whether r is an RPCv2 CBOR call to this service.
func (b RPCv2CBORBridge) Matches(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}

	rest, ok := strings.CutPrefix(r.URL.Path, rpcv2PathPrefix)
	if !ok {
		return false
	}

	rest, ok = strings.CutPrefix(rest, b.Name)
	if !ok {
		return false
	}

	return strings.HasPrefix(rest, rpcv2PathInfix)
}

// Operation returns the operation name of a request for which Matches is true.
func (b RPCv2CBORBridge) Operation(r *http.Request) string {
	_, op, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, rpcv2PathPrefix+b.Name), rpcv2PathInfix)

	return op
}

// Wrap returns a handler that serves RPCv2 CBOR requests through next, the
// service's X-Amz-Target JSON handler, and passes every other request on.
func (b RPCv2CBORBridge) Wrap(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if !b.Matches(c.Request()) || c.Get(rpcv2ServedKey) != nil {
			return next(c)
		}

		c.Set(rpcv2ServedKey, true)

		return b.serve(c, next)
	}
}

func (b RPCv2CBORBridge) serve(c *echo.Context, next echo.HandlerFunc) error {
	req := c.Request()
	op := b.Operation(req)

	raw, readErr := httputils.ReadBody(req)

	var jsonBody []byte

	if readErr == nil {
		var convErr error

		if jsonBody, convErr = rpcv2CBORToJSON(raw); convErr != nil {
			return WriteRPCv2CBORError(c, http.StatusBadRequest, "SerializationException", convErr.Error())
		}
	}

	req.Header.Set("X-Amz-Target", b.Name+"."+op)
	req.Header.Set("Content-Type", jsonContentType)

	if readErr == nil {
		req.Header.Del("Content-Length")
		req.Body = io.NopCloser(bytes.NewReader(jsonBody))
		req.ContentLength = int64(len(jsonBody))
	}

	orig := c.Response()
	buf := &bufferedResponse{header: http.Header{}}
	c.SetResponse(buf)

	nextErr := next(c)

	c.SetResponse(orig)

	if nextErr != nil {
		return nextErr
	}

	return b.writeBuffered(c, buf, op)
}

func (b RPCv2CBORBridge) writeBuffered(c *echo.Context, buf *bufferedResponse, op string) error {
	status := buf.status
	if status == 0 {
		status = http.StatusOK
	}

	body, err := b.encodeResponse(buf, status, op)
	if err != nil {
		return WriteRPCv2CBORError(c, http.StatusInternalServerError, "InternalFailure", err.Error())
	}

	h := c.Response().Header()
	h.Set("Content-Type", rpcv2ContentType)
	h.Set("Smithy-Protocol", "rpc-v2-cbor")

	if et := buf.header.Get("X-Amzn-Errortype"); et != "" {
		h.Set("X-Amzn-Errortype", et)
	}

	c.Response().WriteHeader(status)
	_, err = c.Response().Write(body)

	return err
}

func (b RPCv2CBORBridge) encodeResponse(buf *bufferedResponse, status int, op string) ([]byte, error) {
	body := buf.body.Bytes()
	if len(bytes.TrimSpace(body)) == 0 {
		return cbor.Encode(cbor.Map{}), nil
	}

	dec := jsontext.NewDecoder(bytes.NewReader(body))

	var v any
	if err := json.UnmarshalDecode(dec, &v, jsonx.V1(), jsonx.UseNumber()); err != nil {
		return nil, err
	}

	if status >= http.StatusMultipleChoices {
		return cbor.Encode(errorToCBOR(v, buf.header.Get("X-Amzn-Errortype"))), nil
	}

	if b.Outputs == nil {
		return nil, fmt.Errorf("%w: %q", errNoOutputSchema, op)
	}

	schema, ok := b.Outputs()[op]
	if !ok {
		return nil, fmt.Errorf("%w: %q", errNoOutputSchema, op)
	}

	if schema == nil {
		return cbor.Encode(cbor.Map{}), nil
	}

	out, err := schemaToCBOR(v, schema, op)
	if err != nil {
		return nil, err
	}

	return cbor.Encode(out), nil
}

func errorToCBOR(v any, header string) cbor.Value {
	m, ok := v.(map[string]any)
	if !ok {
		return anyToUntypedCBOR(v)
	}

	if _, has := m["__type"]; !has && header != "" {
		m["__type"] = header
	}

	msg, upper := m["Message"]
	lowerMsg, lower := m["message"]

	switch {
	case upper && !lower:
		m["message"] = msg
	case lower && !upper:
		m["Message"] = lowerMsg
	}

	return anyToUntypedCBOR(m)
}

func rpcv2CBORToJSON(body []byte) ([]byte, error) {
	if len(body) == 0 {
		return []byte("{}"), nil
	}

	return CBORToJSON(body)
}

type bufferedResponse struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (b *bufferedResponse) Header() http.Header { return b.header }

func (b *bufferedResponse) Write(p []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}

	return b.body.Write(p)
}

func (b *bufferedResponse) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}
