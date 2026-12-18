package wafhook_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/wafhook"
)

type stubEvaluator struct {
	got      *wafhook.Request
	acl      string
	decision wafhook.Decision
}

func (s *stubEvaluator) WebACLFor(context.Context, string) string { return s.acl }

func (s *stubEvaluator) Evaluate(_ context.Context, _ string, r *wafhook.Request) wafhook.Decision {
	s.got = r

	return s.decision
}

func TestEnforce(t *testing.T) {
	t.Parallel()

	cases := []struct {
		ev         *stubEvaluator
		name       string
		wantBody   string
		wantHeader string
		wantStatus int
		wantBlock  bool
	}{
		{name: "no association", ev: &stubEvaluator{}, wantStatus: http.StatusOK},
		{
			name:       "allow",
			ev:         &stubEvaluator{acl: "a", decision: wafhook.Decision{Action: wafhook.ActionAllow}},
			wantStatus: http.StatusOK,
		},
		{
			name: "allow inserts headers",
			ev: &stubEvaluator{acl: "a", decision: wafhook.Decision{
				Action: wafhook.ActionAllow, InsertHeaders: []wafhook.Header{{Name: "x-amzn-waf-k", Value: "v"}},
			}},
			wantStatus: http.StatusOK,
			wantHeader: "v",
		},
		{
			name:       "block default page",
			ev:         &stubEvaluator{acl: "a", decision: wafhook.Decision{Action: wafhook.ActionBlock, Status: 403}},
			wantBlock:  true,
			wantStatus: http.StatusForbidden,
			wantBody:   "default-page",
		},
		{
			name: "block custom response",
			ev: &stubEvaluator{acl: "a", decision: wafhook.Decision{
				Action: wafhook.ActionBlock, Status: 451, CustomResponse: true,
				ContentType: "text/plain", Body: []byte("nope"),
			}},
			wantBlock:  true,
			wantStatus: 451,
			wantBody:   "nope",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/p?q=1", strings.NewReader("payload"))
			w := httptest.NewRecorder()

			blocked := wafhook.Enforce(t.Context(), w, r, tc.ev, wafhook.Target{
				ResourceARN: "arn:x",
				BlockPage: func(w http.ResponseWriter, status int) {
					w.WriteHeader(status)
					_, _ = w.Write([]byte("default-page"))
				},
			})

			assert.Equal(t, tc.wantBlock, blocked)
			assert.Equal(t, tc.wantStatus, w.Code)
			assert.Equal(t, tc.wantBody, w.Body.String())
			assert.Equal(t, tc.wantHeader, r.Header.Get("X-Amzn-Waf-K"))
		})
	}
}

func TestFromHTTPRestoresBody(t *testing.T) {
	t.Parallel()

	big := strings.Repeat("a", wafhook.MaxCapturedBody+10)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/a%2Fb?x=1", strings.NewReader(big))
	r.Header.Set("X-One", "1")

	req := wafhook.FromHTTP(r, wafhook.Target{ResourceType: wafhook.ResourceALB})

	assert.Equal(t, "/a%2Fb", req.Path)
	assert.Equal(t, "x=1", req.RawQuery)
	assert.Equal(t, "192.0.2.1", req.ClientIP.String())
	assert.True(t, req.BodyTruncated)
	assert.Len(t, req.Body, wafhook.MaxCapturedBody)
	assert.Contains(t, req.Headers, wafhook.Header{Name: "X-One", Value: "1"})

	rest, err := io.ReadAll(r.Body)
	require.NoError(t, err)
	assert.Equal(t, big, string(rest), "downstream still reads the full body")
}
