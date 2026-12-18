package wafv2

import (
	"maps"
	"math"
	"sync/atomic"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/cwmetric"
	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
	"github.com/blackbirdworks/gopherstack/pkgs/wafhook"
)

const (
	sampleRetention      = 3 * time.Hour
	maxSamplesPerBucket  = 200
	maxSampleBuckets     = 2048
	maxSampleHeaders     = 50
	maxSampleHeaderValue = 512
	wafNamespace         = "AWS/WAFV2"
	secondsPerBin        = 60
	dimRule              = "Rule"
)

type SampleHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type SampledRequest struct {
	ClientIP     string         `json:"clientIp"`
	Country      string         `json:"country,omitempty"`
	URI          string         `json:"uri"`
	Method       string         `json:"method"`
	HTTPVersion  string         `json:"httpVersion,omitempty"`
	Action       string         `json:"action"`
	RuleInGroup  string         `json:"ruleInGroup,omitempty"`
	Overridden   string         `json:"overriddenAction,omitempty"`
	Headers      []SampleHeader `json:"headers,omitempty"`
	Inserted     []SampleHeader `json:"inserted,omitempty"`
	Labels       []string       `json:"labels,omitempty"`
	Time         int64          `json:"time"`
	ResponseCode int32          `json:"responseCode,omitempty"`
}

type sampleBucket struct {
	Bins    map[int64]int64  `json:"bins"`
	Samples []SampledRequest `json:"samples"`
	Last    int64            `json:"last"`
}

// trafficStore keeps bounded, time-limited request samples per web ACL and rule metric name.
type trafficStore struct {
	mu      *lockmetrics.RWMutex
	buckets map[string]*sampleBucket
}

func newTrafficStore() *trafficStore {
	return &trafficStore{mu: lockmetrics.New("wafv2-traffic"), buckets: map[string]*sampleBucket{}}
}

func (t *trafficStore) reset() {
	t.mu.Lock("reset")
	defer t.mu.Unlock()

	t.buckets = map[string]*sampleBucket{}
}

func bucketKey(aclARN, metric string) string { return aclARN + "|" + metric }

func (t *trafficStore) add(aclARN, metric string, sample SampledRequest, now time.Time) {
	t.mu.Lock("add")
	defer t.mu.Unlock()

	key := bucketKey(aclARN, metric)

	bk := t.buckets[key]
	if bk == nil {
		if len(t.buckets) >= maxSampleBuckets {
			t.evictOldest()
		}

		bk = &sampleBucket{Bins: map[int64]int64{}}
		t.buckets[key] = bk
	}

	bk.Last = now.Unix()
	cutoff := now.Add(-sampleRetention).Unix()

	bk.Bins[sample.Time/secondsPerBin]++

	for m := range bk.Bins {
		if m*secondsPerBin < cutoff {
			delete(bk.Bins, m)
		}
	}

	bk.Samples = append(bk.Samples, sample)

	drop := 0
	for drop < len(bk.Samples)-1 && (bk.Samples[drop].Time < cutoff || len(bk.Samples)-drop > maxSamplesPerBucket) {
		drop++
	}

	bk.Samples = bk.Samples[drop:]
}

func (t *trafficStore) evictOldest() {
	oldestKey, oldest := "", int64(math.MaxInt64)

	for k, b := range t.buckets {
		if b.Last < oldest {
			oldestKey, oldest = k, b.Last
		}
	}

	delete(t.buckets, oldestKey)
}

// query returns up to max samples in [from,to], newest first, and the population count in that window.
func (t *trafficStore) query(aclARN, metric string, from, to time.Time, limit int) ([]SampledRequest, int64) {
	t.mu.RLock("query")
	defer t.mu.RUnlock()

	bk := t.buckets[bucketKey(aclARN, metric)]
	if bk == nil {
		return nil, 0
	}

	var pop int64

	for m, c := range bk.Bins {
		start := m * secondsPerBin
		if start+secondsPerBin-1 >= from.Unix() && start <= to.Unix() {
			pop += c
		}
	}

	var out []SampledRequest

	for i := len(bk.Samples) - 1; i >= 0 && len(out) < limit; i-- {
		if s := bk.Samples[i]; s.Time >= from.Unix() && s.Time <= to.Unix() {
			out = append(out, s)
		}
	}

	return out, pop
}

func (t *trafficStore) snapshot() map[string]*sampleBucket {
	t.mu.RLock("snapshot")
	defer t.mu.RUnlock()

	if len(t.buckets) == 0 {
		return nil
	}

	out := make(map[string]*sampleBucket, len(t.buckets))
	for k, b := range t.buckets {
		cp := &sampleBucket{Last: b.Last, Samples: append([]SampledRequest(nil), b.Samples...), Bins: map[int64]int64{}}
		maps.Copy(cp.Bins, b.Bins)

		out[k] = cp
	}

	return out
}

func (t *trafficStore) restore(in map[string]*sampleBucket) {
	t.mu.Lock("restore")
	defer t.mu.Unlock()

	t.buckets = map[string]*sampleBucket{}

	for k, b := range in {
		if b != nil && len(t.buckets) < maxSampleBuckets {
			if b.Bins == nil {
				b.Bins = map[int64]int64{}
			}

			t.buckets[k] = b
		}
	}
}

type metricSink struct {
	p atomic.Pointer[cwmetric.Emitter]
}

// SetMetricEmitter publishes AWS/WAFV2 request metrics through e.
func (b *InMemoryBackend) SetMetricEmitter(e cwmetric.Emitter) { b.eng.metrics.p.Store(&e) }

func (m *metricSink) emitter() cwmetric.Emitter {
	if p := m.p.Load(); p != nil {
		return *p
	}

	return nil
}

func sampleHeaders(hs []wafhook.Header, limit int) []SampleHeader {
	out := make([]SampleHeader, 0, min(len(hs), limit))

	for _, h := range hs {
		if len(out) >= limit {
			break
		}

		v := h.Value
		if len(v) > maxSampleHeaderValue {
			v = v[:maxSampleHeaderValue]
		}

		out = append(out, SampleHeader{Name: h.Name, Value: v})
	}

	return out
}

func metricNameFor(action string) string {
	switch wafhook.Action(action) {
	case wafhook.ActionAllow:
		return "AllowedRequests"
	case wafhook.ActionBlock:
		return "BlockedRequests"
	case wafhook.ActionCaptcha:
		return "CaptchaRequests"
	case wafhook.ActionChallenge:
		return "ChallengeRequests"
	}

	return "CountedRequests"
}

// record stores samples for the evaluated request and publishes its metrics.
func (e *engine) record(b *InMemoryBackend, s *evalState, d wafhook.Decision) {
	var anySampled bool

	for i := range s.events {
		if s.events[i].sampled {
			anySampled = true

			break
		}
	}

	if anySampled {
		base := s.baseSample()

		for i := range s.events {
			if ev := &s.events[i]; ev.sampled {
				e.traffic.add(s.acl.arn, ev.metric, ev.toSample(base), s.now)
			}
		}
	}

	if em := e.metrics.emitter(); em != nil {
		e.emit(em, b, s, d)
	}
}

func (s *evalState) baseSample() SampledRequest {
	smp := SampledRequest{
		Method: s.req.Method, URI: s.req.Path, HTTPVersion: s.req.Proto,
		Headers: sampleHeaders(s.req.Headers, maxSampleHeaders), Time: s.now.Unix(),
	}

	if s.req.ClientIP.IsValid() {
		smp.ClientIP = s.req.ClientIP.String()
		smp.Country = s.eng.geo.lookup(s.req.ClientIP)
	}

	return smp
}

func (ev *ruleEvent) toSample(base SampledRequest) SampledRequest {
	base.Action, base.RuleInGroup, base.Overridden = ev.action, ev.inner, ev.overridden
	base.Labels = ev.labels
	base.Inserted = sampleHeaders(ev.inserted, len(ev.inserted))
	base.ResponseCode = ev.respCode

	if ev.action == countAction {
		base.ResponseCode = 0
	}

	return base
}

func (e *engine) emit(em cwmetric.Emitter, b *InMemoryBackend, s *evalState, d wafhook.Decision) {
	region, dimRegion := b.region, b.region
	if s.acl.scopeKind == ScopeCloudFront {
		dimRegion = "Global"
	}

	dims := func(extra ...cwmetric.Dimension) []cwmetric.Dimension {
		out := []cwmetric.Dimension{{Name: "WebACL", Value: s.acl.name}}
		out = append(out, extra...)

		return append(out, cwmetric.Dimension{Name: "Region", Value: dimRegion})
	}

	send := func(name string, ds []cwmetric.Dimension) {
		_ = em.EmitMetric(cwmetric.Point{
			Region: region, Namespace: wafNamespace, Name: name, Unit: "Count", Dimensions: ds, Value: 1,
		})
	}

	if s.acl.cwMetrics {
		send(metricNameFor(string(d.Action)), dims(cwmetric.Dimension{Name: dimRule, Value: "ALL"}))
	}

	for i := range s.events {
		ev := &s.events[i]
		if !ev.cw {
			continue
		}

		if ev.inner != "" {
			send(metricNameFor(ev.action), dims(
				cwmetric.Dimension{Name: "RuleGroup", Value: ev.metric},
				cwmetric.Dimension{Name: dimRule, Value: ev.innerMet}))

			continue
		}

		send(metricNameFor(ev.action), dims(cwmetric.Dimension{Name: dimRule, Value: ev.metric}))
	}

	if s.acl.cwMetrics && countedAny(s.events) {
		send("CountedRequests", dims(cwmetric.Dimension{Name: dimRule, Value: "ALL"}))
	}
}

func countedAny(evs []ruleEvent) bool {
	for i := range evs {
		if evs[i].action == countAction {
			return true
		}
	}

	return false
}
