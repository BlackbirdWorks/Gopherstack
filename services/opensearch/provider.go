package opensearch

import (
	"errors"

	"github.com/blackbirdworks/gopherstack/pkgs/endpointstrategy"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

// ErrNilAppContext is returned by Init when a nil AppContext is passed.
var ErrNilAppContext = errors.New("nil AppContext passed to OpenSearch Provider.Init")

// EngineConfig is the interface for accessing the OpenSearch engine mode configuration.
type EngineConfig interface {
	GetOpenSearchEngine() string
}

// Engine mode constants.
const (
	EngineStub   = "stub"
	EngineDocker = "docker"
)

// Provider implements service.Provider for the OpenSearch service.
type Provider struct{}

// Name returns the service provider name.
func (p *Provider) Name() string { return "OpenSearch" }

// Init initializes the OpenSearch service backend and handler.
//
//nolint:ireturn,nolintlint // architecturally required to return interface
func (p *Provider) Init(ctx *service.AppContext) (service.Registerable, error) {
	if ctx == nil {
		return nil, ErrNilAppContext
	}

	accountID, region := service.AccountRegionOrDefault(ctx)
	engineMode := EngineStub

	if ec, ok := ctx.Config.(EngineConfig); ok {
		if mode := ec.GetOpenSearchEngine(); mode != "" {
			engineMode = mode
		}
	}

	// docker mode is reserved for future use; for now both modes use the in-memory backend.
	_ = engineMode

	strategies := endpointstrategy.From(ctx.Config)
	if err := strategies.Validate(); err != nil {
		return nil, err
	}

	backend := NewInMemoryBackend(accountID, region)
	backend.SetEndpointStrategy(strategies)
	backend.SetAppConfig(ctx.Config)
	handler := NewHandler(backend)
	handler.AccountID = accountID
	handler.endpointStrategy = strategies.OpenSearch

	custom, _ := strategies.CustomBackendURL()
	handler.setCustomBackend(custom)
	handler.Region = region
	handler.EnableRegions()

	return handler, nil
}
