package app

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/chaos"
	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

func newWiredSDKConfig(t *testing.T, cli CLI) aws.Config {
	t.Helper()

	e, _ := newWiredEcho(t, cli)
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)

	return loadWiredSDKConfig(t, awscfg.WithBaseEndpoint(srv.URL))
}

// newWiredInMemorySDKConfig is newWiredSDKConfig without a socket, so it is
// usable inside a testing/synctest bubble. Each prepare hook sees the
// initialized services before the first request.
func newWiredInMemorySDKConfig(t *testing.T, cli CLI, prepare ...func([]service.Registerable)) aws.Config {
	t.Helper()

	e, services := newWiredEcho(t, cli)
	for _, p := range prepare {
		p(services)
	}

	return loadWiredSDKConfig(
		t,
		awscfg.WithBaseEndpoint(sdktest.InMemoryEndpoint),
		awscfg.WithHTTPClient(sdktest.HandlerClient(e)),
	)
}

func loadWiredSDKConfig(t *testing.T, opts ...func(*awscfg.LoadOptions) error) aws.Config {
	t.Helper()

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		append([]func(*awscfg.LoadOptions) error{
			awscfg.WithRegion("us-east-1"),
			awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
		}, opts...)...,
	)
	require.NoError(t, err)

	return cfg
}

func newWiredEcho(t *testing.T, cli CLI) (*echo.Echo, []service.Registerable) {
	t.Helper()

	log := buildLogger("")
	cli.AccountID, cli.Region = "000000000000", "us-east-1"
	cli.portAlloc = setupPortAllocatorWithReservations(t.Context(), log, cli)
	cli.faultStore = chaos.NewFaultStore()

	services, err := initializeServicesT(t, &service.AppContext{
		Logger: log, Config: &cli, JanitorCtx: t.Context(), PortAlloc: cli.portAlloc,
	})
	require.NoError(t, err)

	e := buildEchoServer(t.Context(), log, nil, services, cli)
	require.NoError(t, setupChaosAndRegistry(e, log, &cli, services))

	return e, services
}

// initializeServicesT is initializeServices plus a cleanup that stops every
// backend's background workers once the test ends.
func initializeServicesT(tb testing.TB, appCtx *service.AppContext) ([]service.Registerable, error) {
	tb.Helper()

	services, err := initializeServices(appCtx)
	if err != nil {
		return nil, err
	}

	tb.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		shutdownServices(ctx, services)
	})

	return services, nil
}
