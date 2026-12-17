package wafv2

import (
	"errors"
	"os"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

// EnvGeoCIDRs holds "cidr=CC,cidr=CC" ranges for GeoMatchStatement; unset means no country is known.
const EnvGeoCIDRs = "WAFV2_GEO_CIDRS"

// ErrNilAppContext is returned when the AppContext passed to Init is nil.
var ErrNilAppContext = errors.New("wafv2: nil AppContext")

// Provider implements service.Provider for AWS WAFv2.
type Provider struct{}

// Name returns the provider name.
func (p *Provider) Name() string { return "Wafv2" }

// Init initializes the WAFv2 service backend and handler.
//
//nolint:ireturn,nolintlint // architecturally required to return interface
func (p *Provider) Init(ctx *service.AppContext) (service.Registerable, error) {
	if ctx == nil {
		return nil, ErrNilAppContext
	}

	accountID, region := service.AccountRegionOrDefault(ctx)

	backend := NewInMemoryBackend(accountID, region)

	if spec := os.Getenv(EnvGeoCIDRs); spec != "" {
		m, err := ParseGeoCIDRs(spec)
		if err != nil {
			return nil, err
		}

		if err = backend.SetGeoCIDRs(m); err != nil {
			return nil, err
		}
	}

	handler := NewHandler(backend)

	return handler, nil
}
