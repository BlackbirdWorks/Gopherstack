package gcpbigtable_test

import (
	"testing"

	"cloud.google.com/go/bigtable/admin/apiv2/adminpb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func descriptorSet(t *testing.T, fields ...*descriptorpb.FieldDescriptorProto) []byte {
	t.Helper()

	raw, err := proto.Marshal(&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{{
		Name: new("a.proto"), Package: new("p"), Syntax: new("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: new("M"), Field: fields}},
	}}})
	require.NoError(t, err)

	return raw
}

func field(name string, num int32, typ descriptorpb.FieldDescriptorProto_Type) *descriptorpb.FieldDescriptorProto {
	return &descriptorpb.FieldDescriptorProto{
		Name: new(name), Number: new(num), Type: typ.Enum(),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), JsonName: new(name),
	}
}

func bundle(raw []byte, etag string) *adminpb.SchemaBundle {
	return &adminpb.SchemaBundle{
		Etag: etag,
		Type: &adminpb.SchemaBundle_ProtoSchema{ProtoSchema: &adminpb.ProtoSchema{ProtoDescriptors: raw}},
	}
}

func TestSchemaBundleLifecycle(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	_ = e.seeded(t, "t", "cf")
	ctx := t.Context()

	v1 := descriptorSet(t, field("x", 1, descriptorpb.FieldDescriptorProto_TYPE_INT32))
	v2 := descriptorSet(t,
		field("x", 1, descriptorpb.FieldDescriptorProto_TYPE_INT32),
		field("y", 2, descriptorpb.FieldDescriptorProto_TYPE_STRING))
	broken := descriptorSet(t, field("x", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING))

	require.NoError(t, e.ac.CreateSchemaBundle(ctx, "t", "sb", bundle(v1, "")))

	info, err := e.ac.GetSchemaBundle(ctx, "t", "sb")
	require.NoError(t, err)
	assert.Equal(t, v1, info.GetProtoSchema().GetProtoDescriptors())
	assert.NotEmpty(t, info.GetEtag())

	names, err := e.ac.SchemaBundles(ctx, "t")
	require.NoError(t, err)
	assert.Equal(t, []string{"sb"}, names)

	tests := []struct {
		name   string
		etag   string
		raw    []byte
		want   codes.Code
		ignore bool
	}{
		{name: "stale etag", want: codes.Aborted, etag: "stale", raw: v2},
		{name: "incompatible", want: codes.FailedPrecondition, raw: broken},
		{name: "incompatible ignored", want: codes.OK, raw: broken, ignore: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			env := newEnv(t)
			_ = env.seeded(t, "t", "cf")
			require.NoError(t, env.ac.CreateSchemaBundle(t.Context(), "t", "sb", bundle(v1, "")))
			assert.Equal(
				t,
				tt.want,
				code(
					env.ac.UpdateSchemaBundle(
						t.Context(),
						"t",
						"sb",
						bundle(tt.raw, tt.etag),
						tt.ignore,
						"proto_schema",
					),
				),
			)
		})
	}

	require.NoError(t, e.ac.UpdateSchemaBundle(ctx, "t", "sb", bundle(v2, info.GetEtag()), false, "proto_schema"))

	updated, err := e.ac.GetSchemaBundle(ctx, "t", "sb")
	require.NoError(t, err)
	assert.Equal(t, v2, updated.GetProtoSchema().GetProtoDescriptors())
	assert.NotEqual(t, info.GetEtag(), updated.GetEtag())

	require.NoError(t, e.ac.DeleteSchemaBundle(ctx, "t", "sb"))

	_, err = e.ac.GetSchemaBundle(ctx, "t", "sb")
	assert.Equal(t, codes.NotFound, code(err))
}

func TestSchemaBundleCreateErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  []byte
		want codes.Code
	}{
		{name: "garbage", raw: []byte("not a descriptor set"), want: codes.InvalidArgument},
		{name: "empty set", raw: []byte{0x10, 0x01}, want: codes.InvalidArgument},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := newEnv(t)
			_ = e.seeded(t, "t", "cf")
			err := e.ac.CreateSchemaBundle(t.Context(), "t", "sb", bundle(tt.raw, ""))
			assert.Equal(t, tt.want, code(err))
		})
	}
}

func TestSchemaBundlePersistence(t *testing.T) {
	t.Parallel()

	src := newEnv(t)
	_ = src.seeded(t, "t", "cf")
	raw := descriptorSet(t, field("x", 1, descriptorpb.FieldDescriptorProto_TYPE_INT32))
	require.NoError(t, src.ac.CreateSchemaBundle(t.Context(), "t", "sb", bundle(raw, "")))

	dst := newEnv(t)
	require.NoError(t, dst.handler.Backend.Restore(t.Context(), src.handler.Backend.Snapshot(t.Context())))

	info, err := dst.ac.GetSchemaBundle(t.Context(), "t", "sb")
	require.NoError(t, err)
	assert.Equal(t, raw, info.GetProtoSchema().GetProtoDescriptors())
}
