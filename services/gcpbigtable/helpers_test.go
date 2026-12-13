package gcpbigtable_test

import (
	"context"
	"testing"

	"cloud.google.com/go/bigtable"
	admin "cloud.google.com/go/bigtable/admin/apiv2"
	"cloud.google.com/go/bigtable/admin/apiv2/adminpb"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/blackbirdworks/gopherstack/services/gcpbigtable"
)

const (
	project  = "test-project"
	zone     = "us-central1-b"
	instance = "test-instance"
	cluster  = "test-cluster"
)

type env struct {
	handler *gcpbigtable.Handler
	conn    *grpc.ClientConn
	iac     *instanceAdmin
	ac      *tableAdmin
}

func newEnv(t *testing.T) *env {
	t.Helper()

	return newEnvWithBackend(t, gcpbigtable.NewInMemoryBackend())
}

func newEnvWithBackend(t *testing.T, b *gcpbigtable.InMemoryBackend) *env {
	t.Helper()

	h := gcpbigtable.NewHandler(b)
	h.Port = 0

	require.NoError(t, h.StartWorker(t.Context()))
	t.Cleanup(func() { h.Shutdown(context.Background()) })

	conn, err := grpc.NewClient(h.Addr(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	iamc := newIAMClients(conn)

	iac, err := admin.NewBigtableInstanceAdminClient(t.Context(), option.WithGRPCConn(conn))
	require.NoError(t, err)
	t.Cleanup(func() { _ = iac.Close() })

	ac, err := admin.NewBigtableTableAdminClient(t.Context(), option.WithGRPCConn(conn))
	require.NoError(t, err)
	t.Cleanup(func() { _ = ac.Close() })

	return &env{
		handler: h, conn: conn, iac: &instanceAdmin{c: iac, iamc: iamc}, ac: &tableAdmin{c: ac, iamc: iamc},
	}
}

func (e *env) createInstance(t *testing.T, id string) {
	t.Helper()

	require.NoError(t, e.iac.CreateInstance(t.Context(), &bigtable.InstanceConf{
		InstanceId:   id,
		DisplayName:  id,
		ClusterId:    cluster,
		Zone:         zone,
		NumNodes:     1,
		InstanceType: bigtable.PRODUCTION,
	}))
}

// seeded creates the default instance, a table with the given families and returns a data client for it.
func (e *env) seeded(t *testing.T, table string, families ...string) *bigtable.Table {
	t.Helper()

	e.createInstance(t, instance)
	require.NoError(t, e.ac.CreateTableFromConf(t.Context(), tableConf(table, families...)))

	return e.client(t).Open(table)
}

func (e *env) client(t *testing.T) *bigtable.Client {
	t.Helper()

	cfg := bigtable.ClientConfig{MetricsProvider: bigtable.NoopMetricsProvider{}}
	c, err := bigtable.NewClientWithConfig(t.Context(), project, instance, cfg, option.WithGRPCConn(e.conn))
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	return c
}

func tableConf(table string, families ...string) *tableSpec {
	conf := &tableSpec{id: table, families: map[string]*adminpb.ColumnFamily{}}
	for _, f := range families {
		conf.families[f] = &adminpb.ColumnFamily{}
	}

	return conf
}

func code(err error) codes.Code { return status.Code(err) }
