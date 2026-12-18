package elasticache

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	awsarn "github.com/aws/aws-sdk-go-v2/aws/arn"
	"github.com/labstack/echo/v5"
)

const (
	migrationStatusSyncing = "syncing"
	migrationStatusStopped = "stopped"
	tlsModeNone            = "none"
	tlsModeVerifyCA        = "verify-ca"
	maxPort                = 65535
)

// ServerlessMigration is the data migration state of a serverless cache.
type ServerlessMigration struct {
	StartedAt    time.Time `json:"startedAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
	SourceTLS    string    `json:"sourceTls,omitempty"`
	SecretArn    string    `json:"secretArn,omitempty"`
	Status       string    `json:"status"`
	SourceHost   string    `json:"sourceHost"`
	SourcePort   int32     `json:"sourcePort"`
	HasTLSCACert bool      `json:"hasTlsCaCert,omitempty"`
}

// PrepareMigrationInput carries PrepareMigration's parameters.
type PrepareMigrationInput struct {
	SecretArn      string
	SourceTLSMode  string
	SourceTLSCert  string
	SourceEndpoint []CustomerNodeEndpoint
}

func validatePrepareMigration(in *PrepareMigrationInput) error {
	if len(in.SourceEndpoint) != 1 {
		return fmt.Errorf("%w: CustomerNodeEndpointList must contain exactly one endpoint for a serverless cache",
			ErrInvalidMigrationConfig)
	}

	ep := in.SourceEndpoint[0]
	if ep.Address == "" || ep.Port < 1 || ep.Port > maxPort {
		return fmt.Errorf("%w: the source endpoint needs an address and a port between 1 and %d",
			ErrInvalidMigrationConfig, maxPort)
	}

	if in.SecretArn != "" {
		parsed, err := awsarn.Parse(in.SecretArn)
		if err != nil || parsed.Service != "secretsmanager" || !strings.HasPrefix(parsed.Resource, "secret:") {
			return fmt.Errorf("%w: SecretArn must be a Secrets Manager secret ARN", ErrInvalidMigrationConfig)
		}
	}

	switch in.SourceTLSMode {
	case "", tlsModeNone:
		if in.SourceTLSCert != "" {
			return fmt.Errorf(
				"%w: SourceTlsCertificate needs SourceTlsMode %s",
				ErrInvalidMigrationConfig,
				tlsModeVerifyCA,
			)
		}
	case tlsModeVerifyCA:
		if in.SourceTLSCert == "" {
			return fmt.Errorf("%w: SourceTlsCertificate is required for SourceTlsMode %s",
				ErrInvalidMigrationConfig, tlsModeVerifyCA)
		}
	default:
		return fmt.Errorf("%w: SourceTlsMode must be %s or %s", ErrInvalidMigrationConfig, tlsModeNone, tlsModeVerifyCA)
	}

	return nil
}

// PrepareMigration starts the data sync of a serverless cache from an external source.
func (b *InMemoryBackend) PrepareMigration(
	ctx context.Context, name string, in PrepareMigrationInput,
) (*ServerlessCache, error) {
	if err := validatePrepareMigration(&in); err != nil {
		return nil, err
	}

	b.mu.Lock("PrepareMigration")
	defer b.mu.Unlock()

	sc, ok := b.serverlessCachesStore(getRegion(ctx, b.region)).Get(name)
	if !ok {
		return nil, ErrServerlessCacheNotFound
	}

	if err := b.requireAvailableLocked(
		sc.Status, sc.PendingStatus, sc.AvailableAt, ErrServerlessCacheNotAvailable,
	); err != nil {
		return nil, err
	}

	if sc.Migration != nil {
		return nil, fmt.Errorf("%w: a migration is already open on %q", ErrServerlessMigrationState, name)
	}

	now := b.now()
	tlsMode := in.SourceTLSMode
	if tlsMode == "" {
		tlsMode = tlsModeNone
	}

	sc.Migration = &ServerlessMigration{
		Status:       migrationStatusSyncing,
		SourceHost:   in.SourceEndpoint[0].Address,
		SourcePort:   in.SourceEndpoint[0].Port,
		SecretArn:    in.SecretArn,
		SourceTLS:    tlsMode,
		HasTLSCACert: in.SourceTLSCert != "",
		StartedAt:    now,
		UpdatedAt:    now,
	}
	b.appendEventLocked(name, "serverless-cache", "serverless cache migration prepared")

	return b.serverlessCacheView(sc), nil
}

// StopMigration stops the data sync of a serverless cache; the migration stays open.
func (b *InMemoryBackend) StopMigration(ctx context.Context, name string) (*ServerlessCache, error) {
	b.mu.Lock("StopMigration")
	defer b.mu.Unlock()

	sc, ok := b.serverlessCachesStore(getRegion(ctx, b.region)).Get(name)
	if !ok {
		return nil, ErrServerlessCacheNotFound
	}

	if sc.Migration == nil || sc.Migration.Status != migrationStatusSyncing {
		return nil, fmt.Errorf("%w: %q has no migration that is syncing", ErrServerlessMigrationState, name)
	}

	m := *sc.Migration
	m.Status = migrationStatusStopped
	m.UpdatedAt = b.now()
	sc.Migration = &m
	b.appendEventLocked(name, "serverless-cache", "serverless cache migration stopped")

	return b.serverlessCacheView(sc), nil
}

type migrationSummaryXML struct {
	MigrationEndpoint *serverlessCacheEndpointXML `xml:"MigrationEndpoint,omitempty"`
	Status            string                      `xml:"Status"`
}

func migrationSummaryToXML(sc *ServerlessCache) *migrationSummaryXML {
	out := &migrationSummaryXML{Status: sc.Migration.Status}
	if sc.Endpoint != nil {
		out.MigrationEndpoint = &serverlessCacheEndpointXML{Address: sc.Endpoint.Address, Port: sc.Endpoint.Port}
	}

	return out
}

func serverlessMigrationError(c *echo.Context, err error) error {
	switch {
	case errors.Is(err, ErrServerlessCacheNotFound):
		return xmlError(c, http.StatusNotFound, "ServerlessCacheNotFoundFault", "Serverless cache not found")
	case errors.Is(err, ErrServerlessCacheNotAvailable), errors.Is(err, ErrServerlessMigrationState):
		return xmlError(c, http.StatusBadRequest, "InvalidServerlessCacheStateFault", err.Error())
	case errors.Is(err, ErrInvalidMigrationConfig):
		return xmlError(c, http.StatusBadRequest, "InvalidParameterValue", err.Error())
	default:
		return xmlError(c, http.StatusInternalServerError, "InternalFailure", err.Error())
	}
}

func (h *Handler) prepareMigration(ctx context.Context, c *echo.Context, form url.Values) error {
	const authPrefix = "SourceAuthenticationConfiguration.SecretManagerConfig."

	if form.Get("ServerlessCacheName") == "" {
		return xmlError(c, http.StatusBadRequest, "InvalidParameterValue", "ServerlessCacheName is required")
	}

	sc, err := h.Backend.PrepareMigration(ctx, form.Get("ServerlessCacheName"), PrepareMigrationInput{
		SourceEndpoint: parseCustomerNodeEndpoints(form, "CustomerNodeEndpointList"),
		SecretArn:      form.Get(authPrefix + "SecretArn"),
		SourceTLSMode:  form.Get("SourceTlsConfiguration.SourceTlsMode"),
		SourceTLSCert:  form.Get("SourceTlsConfiguration.SourceTlsCertificate"),
	})
	if err != nil {
		return serverlessMigrationError(c, err)
	}

	type result struct {
		XMLName         xml.Name           `xml:"PrepareMigrationResponse"`
		Xmlns           string             `xml:"xmlns,attr"`
		ServerlessCache serverlessCacheXML `xml:"PrepareMigrationResult>ServerlessCache"`
	}

	return xmlResp(c, http.StatusOK, result{Xmlns: elasticacheNS, ServerlessCache: serverlessCacheToXML(sc)})
}

func (h *Handler) stopMigration(ctx context.Context, c *echo.Context, form url.Values) error {
	if form.Get("ServerlessCacheName") == "" {
		return xmlError(c, http.StatusBadRequest, "InvalidParameterValue", "ServerlessCacheName is required")
	}

	sc, err := h.Backend.StopMigration(ctx, form.Get("ServerlessCacheName"))
	if err != nil {
		return serverlessMigrationError(c, err)
	}

	type result struct {
		XMLName         xml.Name           `xml:"StopMigrationResponse"`
		Xmlns           string             `xml:"xmlns,attr"`
		ServerlessCache serverlessCacheXML `xml:"StopMigrationResult>ServerlessCache"`
	}

	return xmlResp(c, http.StatusOK, result{Xmlns: elasticacheNS, ServerlessCache: serverlessCacheToXML(sc)})
}
