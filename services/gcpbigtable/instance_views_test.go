package gcpbigtable_test

import (
	"testing"

	"cloud.google.com/go/bigtable/admin/apiv2/adminpb"
	btpb "cloud.google.com/go/bigtable/apiv2/bigtablepb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
)

func logicalView(query string, protected bool) *adminpb.LogicalView {
	return &adminpb.LogicalView{Query: query, DeletionProtection: protected}
}

func materializedView(query string, protected bool) *adminpb.MaterializedView {
	return &adminpb.MaterializedView{Query: query, DeletionProtection: protected}
}

func TestLogicalViewLifecycle(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	e.createInstance(t, instance)
	ctx := t.Context()

	require.NoError(t, e.iac.CreateLogicalView(ctx, instance, "lv", logicalView("SELECT _key FROM t", true)))

	got, err := e.iac.LogicalViewInfo(ctx, instance, "lv")
	require.NoError(t, err)
	assert.Equal(t, "SELECT _key FROM t", got.GetQuery())
	assert.True(t, got.GetDeletionProtection())

	list, err := e.iac.LogicalViews(ctx, instance)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "lv", lastSegment(list[0].GetName()))

	assert.Equal(
		t,
		codes.AlreadyExists,
		code(e.iac.CreateLogicalView(ctx, instance, "lv", logicalView("SELECT 1", false))),
	)
	assert.Equal(t, codes.FailedPrecondition, code(e.iac.DeleteLogicalView(ctx, instance, "lv")))

	require.NoError(t, e.iac.UpdateLogicalView(ctx, instance, "lv",
		logicalView("SELECT _key, cf FROM t", false), "query", "deletion_protection"))

	got, err = e.iac.LogicalViewInfo(ctx, instance, "lv")
	require.NoError(t, err)
	assert.Equal(t, "SELECT _key, cf FROM t", got.GetQuery())
	assert.False(t, got.GetDeletionProtection())

	require.NoError(t, e.iac.DeleteLogicalView(ctx, instance, "lv"))

	_, err = e.iac.LogicalViewInfo(ctx, instance, "lv")
	assert.Equal(t, codes.NotFound, code(err))
}

func TestMaterializedViewLifecycle(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	e.createInstance(t, instance)
	ctx := t.Context()

	require.NoError(t, e.iac.CreateMaterializedView(ctx, instance, "mv",
		materializedView("SELECT _key, COUNT(*) FROM t GROUP BY _key", true)))

	got, err := e.iac.MaterializedViewInfo(ctx, instance, "mv")
	require.NoError(t, err)
	assert.True(t, got.GetDeletionProtection())

	list, err := e.iac.MaterializedViews(ctx, instance)
	require.NoError(t, err)
	assert.Len(t, list, 1)

	assert.Equal(t, codes.FailedPrecondition, code(e.iac.DeleteMaterializedView(ctx, instance, "mv")))

	require.NoError(
		t,
		e.iac.UpdateMaterializedView(ctx, instance, "mv", materializedView("", false), "deletion_protection"),
	)

	got, err = e.iac.MaterializedViewInfo(ctx, instance, "mv")
	require.NoError(t, err)
	assert.False(t, got.GetDeletionProtection())
	assert.Equal(t, "SELECT _key, COUNT(*) FROM t GROUP BY _key", got.GetQuery(), "the query is immutable")

	require.NoError(t, e.iac.DeleteMaterializedView(ctx, instance, "mv"))
}

func TestInstanceViewErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(e *env) error
		name string
		want codes.Code
	}{
		{name: "logical empty query", want: codes.InvalidArgument, run: func(e *env) error {
			return e.iac.CreateLogicalView(t.Context(), instance, "lv", logicalView("", false))
		}},
		{name: "logical bad id", want: codes.InvalidArgument, run: func(e *env) error {
			return e.iac.CreateLogicalView(t.Context(), instance, "-x", logicalView("q", false))
		}},
		{name: "materialized empty query", want: codes.InvalidArgument, run: func(e *env) error {
			return e.iac.CreateMaterializedView(t.Context(), instance, "mv", materializedView("", false))
		}},
		{name: "materialized missing", want: codes.NotFound, run: func(e *env) error {
			_, err := e.iac.MaterializedViewInfo(t.Context(), instance, "none")

			return err
		}},
		{name: "logical missing instance", want: codes.NotFound, run: func(e *env) error {
			_, err := e.iac.LogicalViewInfo(t.Context(), "ghost", "lv")

			return err
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := newEnv(t)
			e.createInstance(t, instance)
			assert.Equal(t, tt.want, code(tt.run(e)))
		})
	}
}

func TestInstanceViewsPersistence(t *testing.T) {
	t.Parallel()

	src := newEnv(t)
	src.createInstance(t, instance)
	require.NoError(t, src.iac.CreateLogicalView(t.Context(), instance, "lv", logicalView("SELECT 1", true)))
	require.NoError(t, src.iac.CreateMaterializedView(t.Context(), instance, "mv", materializedView("SELECT 2", false)))

	dst := newEnv(t)
	require.NoError(t, dst.handler.Backend.Restore(t.Context(), src.handler.Backend.Snapshot(t.Context())))

	lv, err := dst.iac.LogicalViewInfo(t.Context(), instance, "lv")
	require.NoError(t, err)
	assert.True(t, lv.GetDeletionProtection())

	mv, err := dst.iac.MaterializedViewInfo(t.Context(), instance, "mv")
	require.NoError(t, err)
	assert.Equal(t, "SELECT 2", mv.GetQuery())
}

func TestMaterializedViewReadsAreUnimplemented(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	dc := btpb.NewBigtableClient(e.conn)
	mv := "projects/" + project + "/instances/" + instance + "/materializedViews/mv"

	tests := []struct {
		run  func() error
		name string
	}{
		{name: "read rows", run: func() error {
			s, err := dc.ReadRows(t.Context(), &btpb.ReadRowsRequest{MaterializedViewName: mv})
			require.NoError(t, err)

			_, err = s.Recv()

			return err
		}},
		{name: "sample row keys", run: func() error {
			s, err := dc.SampleRowKeys(t.Context(), &btpb.SampleRowKeysRequest{MaterializedViewName: mv})
			require.NoError(t, err)

			_, err = s.Recv()

			return err
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, codes.Unimplemented, code(tt.run()))
		})
	}
}
