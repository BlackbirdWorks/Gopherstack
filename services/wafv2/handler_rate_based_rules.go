package wafv2

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

// getRateBasedStatementManagedKeysRequest is the request body for GetRateBasedStatementManagedKeys.
type getRateBasedStatementManagedKeysRequest struct {
	Scope             string `json:"Scope"`
	WebACLName        string `json:"WebACLName"`
	WebACLId          string `json:"WebACLId"`
	RuleGroupRuleName string `json:"RuleGroupRuleName"`
	RuleName          string `json:"RuleName"`
}

// handleGetRateBasedStatementManagedKeys returns the IPs currently rate limited by a rate-based rule.
func (h *Handler) handleGetRateBasedStatementManagedKeys(ctx context.Context, body []byte) ([]byte, error) {
	var req getRateBasedStatementManagedKeysRequest
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidRequest, err)
	}

	if req.Scope == "" {
		return nil, fmt.Errorf("%w: Scope is required", errInvalidRequest)
	}

	if req.WebACLName == "" {
		return nil, fmt.Errorf("%w: WebACLName is required", errInvalidRequest)
	}

	if req.WebACLId == "" {
		return nil, fmt.Errorf("%w: WebACLId is required", errInvalidRequest)
	}

	if req.RuleName == "" {
		return nil, fmt.Errorf("%w: RuleName is required", errInvalidRequest)
	}

	acl, err := h.Backend.GetWebACL(ctx, req.WebACLId)
	if err != nil {
		return nil, err
	}

	v4, v6 := h.Backend.RateBasedManagedKeys(ctx, acl.ARN, req.RuleName, req.RuleGroupRuleName)

	return json.Marshal(map[string]any{
		"ManagedKeysIPV4": map[string]any{keyIPAddressVersion: "IPV4", keyAddresses: nonNilStrings(v4)},
		"ManagedKeysIPV6": map[string]any{keyIPAddressVersion: "IPV6", keyAddresses: nonNilStrings(v6)},
	}, jsonx.V1())
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}

	return in
}

// getSampledRequestsRequest is the request body for GetSampledRequests.
type getSampledRequestsRequest struct {
	TimeWindow     map[string]any `json:"TimeWindow"`
	WebACLArn      string         `json:"WebAclArn"`
	RuleMetricName string         `json:"RuleMetricName"`
	Scope          string         `json:"Scope"`
	MaxItems       int64          `json:"MaxItems"`
}

// handleGetSampledRequests returns requests recorded by web ACL evaluation for the rule metric name.
func (h *Handler) handleGetSampledRequests(ctx context.Context, body []byte) ([]byte, error) {
	var req getSampledRequestsRequest
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidRequest, err)
	}

	if req.Scope == "" {
		return nil, fmt.Errorf("%w: Scope is required", errInvalidRequest)
	}

	if req.WebACLArn == "" {
		return nil, fmt.Errorf("%w: WebAclArn is required", errInvalidRequest)
	}

	if req.RuleMetricName == "" {
		return nil, fmt.Errorf("%w: RuleMetricName is required", errInvalidRequest)
	}

	if req.MaxItems < 1 || req.MaxItems > maxSampledRequestsItems {
		return nil, fmt.Errorf("%w: MaxItems must be between 1 and %d", errInvalidRequest, maxSampledRequestsItems)
	}

	if req.TimeWindow == nil {
		return nil, fmt.Errorf("%w: TimeWindow is required", errInvalidRequest)
	}

	arnParts := strings.Split(req.WebACLArn, "/")

	acl, err := h.Backend.GetWebACL(ctx, arnParts[len(arnParts)-1])
	if err != nil {
		return nil, err
	}

	start, okStart := toInt64(req.TimeWindow["StartTime"])
	end, okEnd := toInt64(req.TimeWindow["EndTime"])

	if !okStart || !okEnd || end <= start {
		return nil, fmt.Errorf("%w: TimeWindow requires StartTime before EndTime", errInvalidRequest)
	}

	samples, population := h.Backend.SampledRequests(
		ctx, acl.ARN, req.RuleMetricName, time.Unix(start, 0), time.Unix(end, 0), int(req.MaxItems))

	return json.Marshal(map[string]any{
		"SampledRequests": sampledRequestsWire(samples, population),
		"PopulationSize":  population,
		"TimeWindow":      req.TimeWindow,
	}, jsonx.V1())
}

func sampledRequestsWire(samples []SampledRequest, population int64) []map[string]any {
	weight := int64(1)
	if n := int64(len(samples)); n > 0 && population > n {
		weight = (population + n - 1) / n
	}

	out := make([]map[string]any, 0, len(samples))

	for i := range samples {
		out = append(out, sampledRequestWire(&samples[i], weight))
	}

	return out
}

func sampledRequestWire(sr *SampledRequest, weight int64) map[string]any {
	req := map[string]any{
		"ClientIP": sr.ClientIP, "Method": sr.Method, "URI": sr.URI,
		"Headers": headersWire(sr.Headers),
	}

	if sr.Country != "" {
		req["Country"] = sr.Country
	}

	if sr.HTTPVersion != "" {
		req["HTTPVersion"] = sr.HTTPVersion
	}

	m := map[string]any{
		"Request": req, "Weight": weight, "Action": sr.Action,
		keyTimestamp: awstime.Epoch(time.Unix(sr.Time, 0)),
	}

	if sr.RuleInGroup != "" {
		m["RuleNameWithinRuleGroup"] = sr.RuleInGroup
	}

	if sr.Overridden != "" {
		m["OverriddenAction"] = sr.Overridden
	}

	if len(sr.Inserted) > 0 {
		m["RequestHeadersInserted"] = headersWire(sr.Inserted)
	}

	if sr.ResponseCode != 0 {
		m["ResponseCodeSent"] = sr.ResponseCode
	}

	if len(sr.Labels) > 0 {
		labels := make([]map[string]any, 0, len(sr.Labels))
		for _, l := range sr.Labels {
			labels = append(labels, map[string]any{keyName: l})
		}

		m["Labels"] = labels
	}

	return m
}

func headersWire(hs []SampleHeader) []map[string]any {
	out := make([]map[string]any, 0, len(hs))
	for _, h := range hs {
		out = append(out, map[string]any{keyName: h.Name, "Value": h.Value})
	}

	return out
}

// getTopPathStatisticsByTrafficRequest is the request body for
// GetTopPathStatisticsByTraffic. Verified against
// awsAwsjson11_serializeOpDocumentGetTopPathStatisticsByTrafficInput
// (wafv2@v1.77.3 serializers.go:7682): the real request identifies the web
// ACL by WebAclArn, not WebACLName/WebACLId -- those two keys don't exist on
// this op's wire shape at all.
type getTopPathStatisticsByTrafficRequest struct {
	TimeWindow                    map[string]any `json:"TimeWindow"`
	Scope                         string         `json:"Scope"`
	WebACLArn                     string         `json:"WebAclArn"`
	URIPathPrefix                 string         `json:"UriPathPrefix"`
	BotCategory                   string         `json:"BotCategory"`
	BotName                       string         `json:"BotName"`
	BotOrganization               string         `json:"BotOrganization"`
	NextMarker                    string         `json:"NextMarker"`
	Limit                         int32          `json:"Limit"`
	NumberOfTopTrafficBotsPerPath int32          `json:"NumberOfTopTrafficBotsPerPath"`
}

// handleGetTopPathStatisticsByTraffic returns top-path traffic statistics.
// This backend has no per-request path/bot traffic model to aggregate (no
// GetSampledRequests-style log to derive real PathStatistics from either),
// so it returns the real required PathStatistics/TotalRequestCount keys with
// an honest empty/zero result once the referenced WebACL is confirmed to
// exist, matching GetSampledRequests' established void-result pattern for
// this same structural gap.
func (h *Handler) handleGetTopPathStatisticsByTraffic(ctx context.Context, body []byte) ([]byte, error) {
	var req getTopPathStatisticsByTrafficRequest
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidRequest, err)
	}

	if req.Scope == "" {
		return nil, fmt.Errorf("%w: Scope is required", errInvalidRequest)
	}

	if req.WebACLArn == "" {
		return nil, fmt.Errorf("%w: WebAclArn is required", errInvalidRequest)
	}

	if req.TimeWindow == nil {
		return nil, fmt.Errorf("%w: TimeWindow is required", errInvalidRequest)
	}

	if req.Limit < 1 || req.Limit > maxTopPathStatisticsLimit {
		return nil, fmt.Errorf("%w: Limit must be between 1 and %d", errInvalidRequest, maxTopPathStatisticsLimit)
	}

	if req.NumberOfTopTrafficBotsPerPath < 1 || req.NumberOfTopTrafficBotsPerPath > maxTopTrafficBotsPerPath {
		return nil, fmt.Errorf(
			"%w: NumberOfTopTrafficBotsPerPath must be between 1 and %d",
			errInvalidRequest, maxTopTrafficBotsPerPath,
		)
	}

	// Extract WebACL ID from the ARN (last path segment).
	arnParts := strings.Split(req.WebACLArn, "/")
	webACLID := arnParts[len(arnParts)-1]

	if _, err := h.Backend.GetWebACL(ctx, webACLID); err != nil {
		return nil, err
	}

	return json.Marshal(map[string]any{
		"PathStatistics":    []any{},
		"TotalRequestCount": int64(0),
	}, jsonx.V1())
}

// rateBasedRuleDispatchOps returns the rate-based-rule and traffic-monitoring operation
// dispatch entries. Each entry is a bound method value --
// handleGetRateBasedStatementManagedKeys et al. already match the dispatchFn signature,
// so no wrapper closure is needed.
func (h *Handler) rateBasedRuleDispatchOps() map[string]dispatchFn {
	return map[string]dispatchFn{
		"GetRateBasedStatementManagedKeys": h.handleGetRateBasedStatementManagedKeys,
		"GetSampledRequests":               h.handleGetSampledRequests,
		"GetTopPathStatisticsByTraffic":    h.handleGetTopPathStatisticsByTraffic,
	}
}
