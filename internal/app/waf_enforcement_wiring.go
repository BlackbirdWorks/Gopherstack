package app

import (
	"github.com/blackbirdworks/gopherstack/pkgs/service"
	"github.com/blackbirdworks/gopherstack/pkgs/wafhook"
	apigwbackend "github.com/blackbirdworks/gopherstack/services/apigateway"
	cloudfrontbackend "github.com/blackbirdworks/gopherstack/services/cloudfront"
	elbv2backend "github.com/blackbirdworks/gopherstack/services/elbv2"
	wafv2backend "github.com/blackbirdworks/gopherstack/services/wafv2"
)

// wireWAF connects WAFv2 to AppSync (association lookup) and to the in-process data planes.
func wireWAF(byName map[string]service.Registerable) {
	wireAppSyncWAF(byName)
	wireWAFEnforcement(byName)
}

// wireWAFEnforcement gives the in-process data planes the WAFv2 request evaluator.
func wireWAFEnforcement(byName map[string]service.Registerable) {
	wafH, ok := byName["Wafv2"].(*wafv2backend.Handler)
	if !ok {
		return
	}

	ev, ok := wafH.Backend.(wafhook.Evaluator)
	if !ok {
		return
	}

	if h, hok := byName["APIGateway"].(*apigwbackend.Handler); hok {
		h.SetWAFEvaluator(ev)
	}

	if h, hok := byName["ELBv2"].(*elbv2backend.Handler); hok {
		h.SetWAFEvaluator(ev)
	}

	if h, hok := byName["CloudFront"].(*cloudfrontbackend.Handler); hok {
		h.SetWAFEvaluator(ev)
	}
}
