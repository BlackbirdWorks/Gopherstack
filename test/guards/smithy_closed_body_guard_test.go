package guards_test

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/url"
	"os"
	"sync"
	"testing"

	smithyhttp "github.com/aws/smithy-go/transport/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/mod/modfile"
)

const smithyModule = "github.com/aws/smithy-go"

func TestSmithyClosedBodyWriteTo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body []byte
	}{
		{name: "payload", body: []byte("payload")},
		{name: "large", body: bytes.Repeat([]byte("x"), 1<<16)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req, ok := smithyhttp.NewStackRequest().(*smithyhttp.Request)
			require.True(t, ok)

			req, err := req.SetStream(bytes.NewReader(tt.body))
			require.NoError(t, err)

			body := req.Build(context.Background()).Body
			_, err = io.Copy(io.Discard, body)
			require.NoError(t, err)
			require.NoError(t, body.Close())

			_, err = io.Copy(io.Discard, body)
			require.NoError(t, err, "closed smithy body WriteTo must not return io.EOF (aws/smithy-go#719)")
		})
	}
}

func TestSmithyReplaceOrFixedUpstream(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("go.mod")
	require.NoError(t, err)

	mf, err := modfile.Parse("go.mod", raw, nil)
	require.NoError(t, err)

	for _, r := range mf.Replace {
		if r.Old.Path == smithyModule {
			assert.NotEqual(t, smithyModule, r.New.Path)

			return
		}
	}

	t.Run("upstream", TestSmithyClosedBodyWriteTo)
}

// parkingConn blocks net/http's write goroutine after the last request-body byte
// reaches the socket, until park is closed (technique from aws/smithy-go#728).
type parkingConn struct {
	net.Conn

	park    <-chan struct{}
	onClose func()
	sent    []byte
	bodyLen int
	parked  bool
}

func (c *parkingConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.sent = append(c.sent, p[:n]...)

	if !c.parked {
		if i := bytes.Index(c.sent, []byte("\r\n\r\n")); i >= 0 && len(c.sent)-(i+4) >= c.bodyLen {
			c.parked = true
			<-c.park
		}
	}

	return n, err
}

func (c *parkingConn) Close() error {
	c.onClose()

	return c.Conn.Close()
}

func TestSmithyCloseBodyBeforeTransportFinishesWrite(t *testing.T) {
	t.Parallel()

	reqBody := bytes.Repeat([]byte("a"), 1024)
	respBody := bytes.Repeat([]byte("b"), 64*1024)

	respGate := make(chan struct{})
	sendResp := sync.OnceFunc(func() { close(respGate) })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-respGate
		_, _ = w.Write(respBody)
	}))
	defer server.Close()
	defer sendResp()

	writerGate := make(chan struct{})
	unpark := sync.OnceFunc(func() { close(writerGate) })
	defer unpark()

	connClosed := make(chan struct{})
	closeSignal := sync.OnceFunc(func() { close(connClosed) })

	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}

			return &parkingConn{Conn: conn, bodyLen: len(reqBody), park: writerGate, onClose: closeSignal}, nil
		},
	}
	defer transport.CloseIdleConnections()

	wrote := make(chan error, 1)
	ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{
		WroteRequest: func(info httptrace.WroteRequestInfo) { wrote <- info.Err },
	})

	req, ok := smithyhttp.NewStackRequest().(*smithyhttp.Request)
	require.True(t, ok)

	req.Method = http.MethodPost
	req.URL, _ = url.Parse(server.URL)

	req, err := req.SetStream(bytes.NewReader(reqBody))
	require.NoError(t, err)

	out, _, err := smithyhttp.NewClientHandlerWithOptions(&http.Client{Transport: transport}).Handle(ctx, req)
	require.NoError(t, err)

	resp, ok := out.(*smithyhttp.Response)
	require.True(t, ok)

	defer resp.Body.Close()

	unpark()

	if werr := <-wrote; werr != nil {
		<-connClosed
		require.NoError(t, werr, "request write failed after smithy closed the body")
	}

	sendResp()

	got, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Len(t, got, len(respBody))
}
