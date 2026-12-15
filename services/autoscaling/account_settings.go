package autoscaling

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

const (
	accountSettingEnabled     = "enabled"
	accountSettingDisabled    = "disabled"
	accountSettingEnforceNone = "none"
	maxAccountSettingNameLen  = 255
	defaultAccountSettingsMax = 50
	maxAccountSettingsMax     = 100
)

// AccountSetting is an Auto Scaling account setting.
type AccountSetting struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func accountSettingKeyFn(v *AccountSetting) string { return v.Name }

// PutAccountSetting stores the value of an account setting.
func (b *InMemoryBackend) PutAccountSetting(name, value string) error {
	if name == "" || len(name) > maxAccountSettingNameLen || strings.TrimSpace(name) != name {
		return fmt.Errorf("%w: Name must be 1 to %d characters without surrounding whitespace",
			ErrInvalidParameter, maxAccountSettingNameLen)
	}

	if value != accountSettingEnabled && value != accountSettingDisabled {
		return fmt.Errorf("%w: Value must be %q or %q", ErrInvalidParameter,
			accountSettingEnabled, accountSettingDisabled)
	}

	b.mu.Lock("PutAccountSetting")
	defer b.mu.Unlock()

	b.accountSettings.Put(&AccountSetting{Name: name, Value: value})

	return nil
}

// DescribeAccountSettings lists the stored account settings, optionally one by name.
func (b *InMemoryBackend) DescribeAccountSettings(name string) []AccountSetting {
	b.mu.RLock("DescribeAccountSettings")
	defer b.mu.RUnlock()

	all := b.accountSettings.All()
	out := make([]AccountSetting, 0, len(all))

	for _, s := range all {
		if name == "" || s.Name == name {
			out = append(out, *s)
		}
	}

	slices.SortFunc(out, func(a, c AccountSetting) int { return strings.Compare(a.Name, c.Name) })

	return out
}

func (h *Handler) handlePutAccountSetting(vals url.Values) (any, error) {
	if err := h.Backend.PutAccountSetting(vals.Get("Name"), vals.Get("Value")); err != nil {
		return nil, err
	}

	return &putAccountSettingResponse{
		Xmlns:            autoscalingXMLNS,
		ResponseMetadata: xmlResponseMetadata{RequestID: "autoscaling-put-account-setting"},
	}, nil
}

func (h *Handler) handleDescribeAccountSettings(vals url.Values) (any, error) {
	settings := h.Backend.DescribeAccountSettings(vals.Get("Name"))

	maxRecords := defaultAccountSettingsMax
	if v := vals.Get("MaxRecords"); v != "" {
		if n, err := parseIntVal(v); err == nil && n > 0 {
			maxRecords = min(int(n), maxAccountSettingsMax)
		}
	}

	p, err := newPage(vals, settings, maxRecords, defaultAccountSettingsMax)
	if err != nil {
		return nil, err
	}

	members := make([]xmlAccountSetting, 0, len(p.Data))
	for _, s := range p.Data {
		members = append(members, xmlAccountSetting{
			Name: s.Name, Value: s.Value, EnforcementType: accountSettingEnforceNone,
		})
	}

	return &describeAccountSettingsResponse{
		Xmlns: autoscalingXMLNS,
		Result: describeAccountSettingsResult{
			NextToken: p.Next,
			Settings:  xmlAccountSettingList{Members: members},
		},
		ResponseMetadata: xmlResponseMetadata{RequestID: "autoscaling-describe-account-settings"},
	}, nil
}

type xmlAccountSetting struct {
	Name            string `xml:"Name"`
	Value           string `xml:"Value"`
	EnforcementType string `xml:"EnforcementType"`
}

type xmlAccountSettingList struct {
	Members []xmlAccountSetting `xml:"member"`
}

type describeAccountSettingsResult struct {
	NextToken string                `xml:"NextToken,omitempty"`
	Settings  xmlAccountSettingList `xml:"Settings"`
}

type describeAccountSettingsResponse struct {
	XMLName          xml.Name                      `xml:"DescribeAccountSettingsResponse"`
	Xmlns            string                        `xml:"xmlns,attr"`
	ResponseMetadata xmlResponseMetadata           `xml:"ResponseMetadata"`
	Result           describeAccountSettingsResult `xml:"DescribeAccountSettingsResult"`
}

type putAccountSettingResponse struct {
	XMLName          xml.Name            `xml:"PutAccountSettingResponse"`
	Xmlns            string              `xml:"xmlns,attr"`
	Result           emptyResultXML      `xml:"PutAccountSettingResult"`
	ResponseMetadata xmlResponseMetadata `xml:"ResponseMetadata"`
}
