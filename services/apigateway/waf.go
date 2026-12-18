package apigateway

import (
	"net/http"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsmeta"
	"github.com/blackbirdworks/gopherstack/pkgs/wafhook"
)

const defaultWAFRegion = "us-east-1"

// SetWAFEvaluator wires the WAFv2 request evaluator consulted for stages with an associated web ACL.
func (h *Handler) SetWAFEvaluator(ev wafhook.Evaluator) {
	h.waf = ev

	for _, p := range h.peers.All() {
		p.waf = ev
	}
}

func (h *Handler) stageARN(r *http.Request, apiID, stage string) string {
	region := awsmeta.Region(r.Context())
	if region == "" {
		region = h.region
	}

	if region == "" {
		if ib, ok := h.Backend.(*InMemoryBackend); ok && ib.region != "" {
			region = ib.region
		} else {
			region = defaultWAFRegion
		}
	}

	return arn.Build("apigateway", region, "", "/restapis/"+apiID+"/stages/"+stage)
}

// enforceWAF evaluates the stage's web ACL and reports true when it answered the request.
func (h *Handler) enforceWAF(w http.ResponseWriter, r *http.Request, apiID, stage string) bool {
	if h.waf == nil {
		return false
	}

	aclARN := h.waf.WebACLFor(r.Context(), h.stageARN(r, apiID, stage))
	if aclARN == "" {
		return false
	}

	wr := r.Clone(r.Context())
	wr.URL.Path = "/" + strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/"+stage), "/")
	wr.Body = r.Body

	blocked := wafhook.Enforce(r.Context(), w, wr, h.waf, wafhook.Target{
		WebACLARN:    aclARN,
		ResourceType: wafhook.ResourceAPIGateway,
		BlockPage:    writeWAFForbidden,
	})

	r.Body, r.Header = wr.Body, wr.Header

	return blocked
}

func writeWAFForbidden(w http.ResponseWriter, status int) {
	w.Header().Set(headerContentType, "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"message":"Forbidden"}`))
}
