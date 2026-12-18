package cloudfront

import (
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/blackbirdworks/gopherstack/pkgs/wafhook"
)

type wafSlot struct {
	p atomic.Pointer[wafhook.Evaluator]
}

// SetWAFEvaluator wires the WAFv2 request evaluator consulted for distributions with a web ACL.
func (h *Handler) SetWAFEvaluator(ev wafhook.Evaluator) { h.dp.waf.p.Store(&ev) }

// webACLARN returns the WAFv2 web ACL ARN of d: its config's WebACLId, else the AssociateDistributionWebACL value.
func (h *Handler) webACLARN(d *Distribution, cfg *dpDistConfig) string {
	for _, id := range []string{strings.TrimSpace(cfg.WebACLID), h.Backend.DistributionWebACLID(d.ID)} {
		if strings.HasPrefix(id, "arn:") {
			return id
		}
	}

	return ""
}

// enforceWAF evaluates the distribution's web ACL and reports true when it answered the viewer request.
func (h *Handler) enforceWAF(w http.ResponseWriter, v *viewerReq, d *Distribution, cfg *dpDistConfig) bool {
	p := h.dp.waf.p.Load()
	if p == nil {
		return false
	}

	aclARN := h.webACLARN(d, cfg)
	if aclARN == "" {
		return false
	}

	r := v.r.Clone(v.r.Context())
	r.URL.Path, r.URL.RawPath = v.path, v.rawPath
	r.Body = v.r.Body

	blocked := wafhook.Enforce(r.Context(), w, r, *p, wafhook.Target{
		WebACLARN:    aclARN,
		ResourceType: wafhook.ResourceCloudFront,
		BlockPage: func(w http.ResponseWriter, status int) {
			writeEdgeError(w, v, status, "Request blocked.")
		},
	})

	v.r.Body, v.r.Header = r.Body, r.Header

	return blocked
}
