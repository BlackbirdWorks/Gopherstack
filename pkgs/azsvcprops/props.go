// Package azsvcprops models the StorageServiceProperties document that the Azure Queue and Table services
// share: Logging, HourMetrics, MinuteMetrics and Cors.
package azsvcprops

import (
	"encoding/xml"
	"errors"
)

const (
	maxCorsRules     = 5
	maxRetentionDays = 365
	// Version is the analytics Version of the Logging and Metrics elements.
	Version = "1.0"
	// MaxXMLBytes bounds a Set Service Properties body.
	MaxXMLBytes = 64 << 10
	defaultDays = 7
)

// ErrInvalid is returned when a document is not acceptable to Set Service Properties.
var ErrInvalid = errors.New("azsvcprops: invalid service properties")

// Retention is a RetentionPolicy element.
type Retention struct {
	Days    *int `xml:"Days,omitempty" json:"Days,omitempty"`
	Enabled bool `xml:"Enabled"        json:"Enabled"`
}

// Logging is the Logging element.
type Logging struct {
	Retention *Retention `xml:"RetentionPolicy,omitempty" json:"RetentionPolicy,omitempty"`
	Version   string     `xml:"Version"                   json:"Version"`
	Delete    bool       `xml:"Delete"                    json:"Delete"`
	Read      bool       `xml:"Read"                      json:"Read"`
	Write     bool       `xml:"Write"                     json:"Write"`
}

// Metrics is the HourMetrics or MinuteMetrics element.
type Metrics struct {
	IncludeAPIs *bool      `xml:"IncludeAPIs,omitempty"     json:"IncludeAPIs,omitempty"`
	Retention   *Retention `xml:"RetentionPolicy,omitempty" json:"RetentionPolicy,omitempty"`
	Version     string     `xml:"Version"                   json:"Version"`
	Enabled     bool       `xml:"Enabled"                   json:"Enabled"`
}

// CorsRule is one CORS rule.
type CorsRule struct {
	AllowedOrigins  string `xml:"AllowedOrigins"  json:"AllowedOrigins"`
	AllowedMethods  string `xml:"AllowedMethods"  json:"AllowedMethods"`
	ExposedHeaders  string `xml:"ExposedHeaders"  json:"ExposedHeaders"`
	AllowedHeaders  string `xml:"AllowedHeaders"  json:"AllowedHeaders"`
	MaxAgeInSeconds int    `xml:"MaxAgeInSeconds" json:"MaxAgeInSeconds"`
}

// Cors is the Cors element.
type Cors struct {
	Rules []CorsRule `xml:"CorsRule" json:"CorsRule,omitempty"`
}

// Properties is the StorageServiceProperties document.
type Properties struct {
	Logging       *Logging `xml:"Logging,omitempty"        json:"Logging,omitempty"`
	HourMetrics   *Metrics `xml:"HourMetrics,omitempty"    json:"HourMetrics,omitempty"`
	MinuteMetrics *Metrics `xml:"MinuteMetrics,omitempty"  json:"MinuteMetrics,omitempty"`
	Cors          *Cors    `xml:"Cors,omitempty"           json:"Cors,omitempty"`
	XMLName       xml.Name `xml:"StorageServiceProperties" json:"-"`
}

// Default returns the properties of an account that never configured the service.
func Default() Properties {
	t, days := true, defaultDays

	return Properties{
		Logging: &Logging{Version: Version, Retention: &Retention{}},
		HourMetrics: &Metrics{
			Version: Version, Enabled: true, IncludeAPIs: &t, Retention: &Retention{Enabled: true, Days: &days},
		},
		MinuteMetrics: &Metrics{Version: Version, Retention: &Retention{}},
		Cors:          &Cors{},
	}
}

// Clone returns a deep copy.
func (p Properties) Clone() Properties {
	out := p

	if p.Logging != nil {
		l := *p.Logging
		l.Retention = cloneRetention(l.Retention)
		out.Logging = &l
	}

	out.HourMetrics = cloneMetrics(p.HourMetrics)
	out.MinuteMetrics = cloneMetrics(p.MinuteMetrics)

	if p.Cors != nil {
		out.Cors = &Cors{Rules: append([]CorsRule(nil), p.Cors.Rules...)}
	}

	return out
}

func cloneRetention(r *Retention) *Retention {
	if r == nil {
		return nil
	}

	c := *r
	if r.Days != nil {
		d := *r.Days
		c.Days = &d
	}

	return &c
}

func cloneMetrics(m *Metrics) *Metrics {
	if m == nil {
		return nil
	}

	c := *m
	c.Retention = cloneRetention(m.Retention)

	if m.IncludeAPIs != nil {
		v := *m.IncludeAPIs
		c.IncludeAPIs = &v
	}

	return &c
}

func validRetention(r *Retention) bool {
	if r == nil {
		return true
	}

	if !r.Enabled {
		return r.Days == nil
	}

	return r.Days != nil && *r.Days >= 1 && *r.Days <= maxRetentionDays
}

// Validate rejects documents Set Service Properties refuses.
func (p Properties) Validate() error {
	if p.Cors != nil {
		if len(p.Cors.Rules) > maxCorsRules {
			return ErrInvalid
		}

		for _, r := range p.Cors.Rules {
			if r.AllowedOrigins == "" || r.AllowedMethods == "" || r.MaxAgeInSeconds < 0 {
				return ErrInvalid
			}
		}
	}

	if p.Logging != nil && !validRetention(p.Logging.Retention) {
		return ErrInvalid
	}

	for _, m := range []*Metrics{p.HourMetrics, p.MinuteMetrics} {
		if m != nil && !validRetention(m.Retention) {
			return ErrInvalid
		}
	}

	return nil
}

// Merge applies the elements present in in over p; omitted elements stay unchanged.
func (p Properties) Merge(in Properties) Properties {
	out := p.Clone()
	in = in.Clone()

	if in.Logging != nil {
		out.Logging = in.Logging
	}

	if in.HourMetrics != nil {
		out.HourMetrics = in.HourMetrics
	}

	if in.MinuteMetrics != nil {
		out.MinuteMetrics = in.MinuteMetrics
	}

	if in.Cors != nil {
		out.Cors = in.Cors
	}

	return out
}
