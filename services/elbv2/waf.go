package elbv2

import (
	"context"
	"net/http"
	"net/url"

	"github.com/blackbirdworks/gopherstack/pkgs/wafhook"
)

// SetWAFEvaluator wires the WAFv2 request evaluator consulted for load balancers with an associated web ACL.
func (h *Handler) SetWAFEvaluator(ev wafhook.Evaluator) { h.dp.waf.Store(&ev) }

// enforceWAF evaluates the load balancer's web ACL and reports true when it answered the request.
func (h *Handler) enforceWAF(ctx context.Context, w http.ResponseWriter, req *dpRequest) bool {
	p := h.dp.waf.Load()
	if p == nil {
		return false
	}

	ev := *p

	aclARN := ev.WebACLFor(ctx, req.lb.LoadBalancerArn)
	if aclARN == "" {
		return false
	}

	wr := req.r.Clone(ctx)
	wr.URL = &url.URL{Path: req.path, RawPath: req.rawPath, RawQuery: req.r.URL.RawQuery}
	wr.Body = req.r.Body

	blocked := wafhook.Enforce(ctx, w, wr, ev, wafhook.Target{
		WebACLARN:    aclARN,
		ResourceType: wafhook.ResourceALB,
		ClientIP:     req.client,
		BlockPage:    func(w http.ResponseWriter, status int) { writeDPError(w, status, "403 Forbidden") },
	})

	req.r.Body, req.r.Header = wr.Body, wr.Header

	return blocked
}
