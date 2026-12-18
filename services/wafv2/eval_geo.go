package wafv2

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync/atomic"
)

var errGeoMapping = errors.New("wafv2: geo mapping must be cidr=CC")

type geoRange struct {
	country string
	prefix  netip.Prefix
}

// geoTable maps client IPs to ISO 3166-1 alpha-2 country codes from operator-supplied
// CIDR ranges. It is empty by default, so no request has a known country.
type geoTable struct {
	ranges atomic.Pointer[[]geoRange]
}

func (g *geoTable) lookup(a netip.Addr) string {
	rs := g.ranges.Load()
	if rs == nil || !a.IsValid() {
		return ""
	}

	a, best, cc := a.Unmap(), -1, ""

	for _, r := range *rs {
		if r.prefix.Contains(a) && r.prefix.Bits() > best {
			best, cc = r.prefix.Bits(), r.country
		}
	}

	return cc
}

// SetGeoCIDRs replaces the CIDR-to-country mapping used by GeoMatchStatement and request samples.
func (b *InMemoryBackend) SetGeoCIDRs(cidrToCountry map[string]string) error {
	rs := make([]geoRange, 0, len(cidrToCountry))

	for cidr, cc := range cidrToCountry {
		p, err := netip.ParsePrefix(cidr)
		if err != nil {
			return fmt.Errorf("wafv2: geo CIDR %q: %w", cidr, err)
		}

		rs = append(rs, geoRange{prefix: p.Masked(), country: strings.ToUpper(strings.TrimSpace(cc))})
	}

	b.eng.geo.ranges.Store(&rs)

	return nil
}

// ParseGeoCIDRs parses "cidr=CC,cidr=CC" into the mapping accepted by SetGeoCIDRs.
func ParseGeoCIDRs(spec string) (map[string]string, error) {
	out := map[string]string{}

	for part := range strings.SplitSeq(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		cidr, cc, ok := strings.Cut(part, "=")
		if !ok || strings.TrimSpace(cc) == "" {
			return nil, fmt.Errorf("%w: %q", errGeoMapping, part)
		}

		out[strings.TrimSpace(cidr)] = strings.TrimSpace(cc)
	}

	return out, nil
}
