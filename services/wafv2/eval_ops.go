package wafv2

import (
	"context"
	"time"
)

// SampledRequests returns recorded request samples (newest first, at most limit) for a web ACL
// rule metric name within [from, to], with the number of requests the window covers.
func (b *InMemoryBackend) SampledRequests(
	_ context.Context, webACLARN, metricName string, from, to time.Time, limit int,
) ([]SampledRequest, int64) {
	return b.eng.traffic.query(webACLARN, metricName, from, to, limit)
}

// RateBasedManagedKeys returns the IPv4 and IPv6 host CIDRs currently over the named rate-based
// rule's limit. Only IP and forwarded-IP aggregation produces managed keys.
func (b *InMemoryBackend) RateBasedManagedKeys(
	_ context.Context, webACLARN, ruleName, groupRuleName string,
) ([]string, []string) {
	path := ruleName
	if groupRuleName != "" {
		path += "/" + groupRuleName
	}

	keys, ipKeyed := b.eng.rate.limitedKeys(webACLARN+"|"+path, b.eng.now())
	if !ipKeyed {
		return nil, nil
	}

	return rateLimitedCIDRs(keys)
}
