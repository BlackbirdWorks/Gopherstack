package service

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/encoding/cbor"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

var (
	errNoOutputSchema = errors.New("no output schema for operation")
	errSchemaMismatch = errors.New("value does not match schema")
	errBadInteger     = errors.New("invalid integer")
)

const nanosPerSecond = 1e9

// OperationSchemas indexes (operation, output) schema pairs by operation name;
// a nil output marks an operation whose response carries no members.
func OperationSchemas(pairs ...[2]*smithy.Schema) map[string]*smithy.Schema {
	out := make(map[string]*smithy.Schema, len(pairs))
	for _, p := range pairs {
		out[p[0].ID().Name] = p[1]
	}

	return out
}

func anyToUntypedCBOR(v any) cbor.Value {
	switch t := v.(type) {
	case map[string]any:
		out := make(cbor.Map, len(t))
		for k, e := range t {
			out[k] = anyToUntypedCBOR(e)
		}

		return out
	case []any:
		out := make(cbor.List, len(t))
		for i, e := range t {
			out[i] = anyToUntypedCBOR(e)
		}

		return out
	case string:
		return cbor.String(t)
	case bool:
		return cbor.Bool(t)
	case jsonx.Number:
		return jsonNumberToCBOR(t)
	default:
		return &cbor.Nil{}
	}
}

func jsonNumberToCBOR(n jsonx.Number) cbor.Value {
	if v, ok := integerLiteralToCBOR(n); ok {
		return v
	}

	f, _ := n.Float64()

	return cbor.Float64(f)
}

// schemaToCBOR encodes a decoded JSON value as CBOR typed by the Smithy
// schema s, so timestamps become tag 1, blobs byte strings and integers vs
// floats follow the model. A value that contradicts the schema is an error
// rather than a silent mis-encoding.
func schemaToCBOR(v any, s *smithy.Schema, path string) (cbor.Value, error) {
	if v == nil {
		return &cbor.Nil{}, nil
	}

	switch s.Type() {
	case smithy.ShapeTypeStructure, smithy.ShapeTypeUnion:
		return structToCBOR(v, s, path)
	case smithy.ShapeTypeList, smithy.ShapeTypeSet:
		return listToCBOR(v, s, path)
	case smithy.ShapeTypeMap:
		return mapToCBOR(v, s, path)
	case smithy.ShapeTypeTimestamp:
		return timestampToCBOR(v, path)
	case smithy.ShapeTypeBlob:
		return blobToCBOR(v, path)
	case smithy.ShapeTypeByte, smithy.ShapeTypeShort, smithy.ShapeTypeInteger,
		smithy.ShapeTypeLong, smithy.ShapeTypeIntEnum:
		return integerToCBOR(v, path)
	case smithy.ShapeTypeFloat, smithy.ShapeTypeDouble:
		return floatToCBOR(v, path)
	case smithy.ShapeTypeBoolean:
		return typedScalar[bool](v, path, "boolean", func(b bool) cbor.Value { return cbor.Bool(b) })
	case smithy.ShapeTypeString, smithy.ShapeTypeEnum:
		return typedScalar[string](v, path, "string", func(str string) cbor.Value { return cbor.String(str) })
	default:
		return anyToUntypedCBOR(v), nil
	}
}

func typedScalar[T any](v any, path, want string, enc func(T) cbor.Value) (cbor.Value, error) {
	t, ok := v.(T)
	if !ok {
		return nil, schemaMismatch(path, want, v)
	}

	return enc(t), nil
}

func schemaMismatch(path, want string, v any) error {
	return fmt.Errorf("%w: %s: want %s, got %T", errSchemaMismatch, path, want, v)
}

func structToCBOR(v any, s *smithy.Schema, path string) (cbor.Value, error) {
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, schemaMismatch(path, "object", v)
	}

	out := make(cbor.Map, len(obj))

	for k, e := range obj {
		if e == nil {
			continue
		}

		member := s.Member(k)
		if member == nil {
			out[k] = anyToUntypedCBOR(e)

			continue
		}

		enc, err := schemaToCBOR(e, member, path+"."+k)
		if err != nil {
			return nil, err
		}

		out[k] = enc
	}

	return out, nil
}

func listToCBOR(v any, s *smithy.Schema, path string) (cbor.Value, error) {
	items, ok := v.([]any)
	if !ok {
		return nil, schemaMismatch(path, "array", v)
	}

	member := s.ListMember()
	out := make(cbor.List, len(items))

	for i, e := range items {
		enc, err := schemaToCBOR(e, member, path+"["+strconv.Itoa(i)+"]")
		if err != nil {
			return nil, err
		}

		out[i] = enc
	}

	return out, nil
}

func mapToCBOR(v any, s *smithy.Schema, path string) (cbor.Value, error) {
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, schemaMismatch(path, "object", v)
	}

	value := s.MapValue()
	out := make(cbor.Map, len(obj))

	for k, e := range obj {
		enc, err := schemaToCBOR(e, value, path+"."+k)
		if err != nil {
			return nil, err
		}

		out[k] = enc
	}

	return out, nil
}

// timestampToCBOR emits tag 1 (epoch seconds), the only timestamp form the
// SDK's CBOR deserializer accepts (internal/cbor/shape_deserializer.go ReadTime).
func timestampToCBOR(v any, path string) (cbor.Value, error) {
	switch t := v.(type) {
	case jsonx.Number:
		f, err := t.Float64()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}

		return epochTag(f), nil
	case string:
		parsed, err := time.Parse(time.RFC3339Nano, t)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}

		return epochTag(float64(parsed.UnixNano()) / nanosPerSecond), nil
	default:
		return nil, schemaMismatch(path, "timestamp", v)
	}
}

func epochTag(secs float64) cbor.Value {
	if secs == math.Trunc(secs) && secs >= 0 && secs < 1<<53 {
		return &cbor.Tag{ID: 1, Value: cbor.Uint(uint64(secs))}
	}

	return &cbor.Tag{ID: 1, Value: cbor.Float64(secs)}
}

func blobToCBOR(v any, path string) (cbor.Value, error) {
	str, ok := v.(string)
	if !ok {
		return nil, schemaMismatch(path, "base64 string", v)
	}

	raw, err := base64.StdEncoding.DecodeString(str)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return cbor.Slice(raw), nil
}

func integerToCBOR(v any, path string) (cbor.Value, error) {
	n, ok := v.(jsonx.Number)
	if !ok {
		return nil, schemaMismatch(path, "integer", v)
	}

	if lit, found := integerLiteralToCBOR(n); found {
		return lit, nil
	}

	if !strings.ContainsAny(string(n), ".eE") {
		return nil, fmt.Errorf("%w: %s: %s out of range", errBadInteger, path, n)
	}

	f, err := n.Float64()
	if err != nil || f != math.Trunc(f) || math.Abs(f) >= 1<<63 {
		return nil, fmt.Errorf("%w: %s: %s is not an integer", errBadInteger, path, n)
	}

	if f >= 0 {
		return cbor.Uint(uint64(f)), nil
	}

	return cbor.NegInt(uint64(-f)), nil
}

func floatToCBOR(v any, path string) (cbor.Value, error) {
	n, ok := v.(jsonx.Number)
	if !ok {
		return nil, schemaMismatch(path, "number", v)
	}

	f, err := n.Float64()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return cbor.Float64(f), nil
}

// integerLiteralToCBOR encodes a plain decimal integer literal as CBOR major
// type 0 or 1.
func integerLiteralToCBOR(n jsonx.Number) (cbor.Value, bool) {
	lit := string(n)
	if strings.ContainsAny(lit, ".eE") {
		return nil, false
	}

	if mag, found := strings.CutPrefix(lit, "-"); found {
		u, err := strconv.ParseUint(mag, 10, 64)
		if err != nil {
			return nil, false
		}

		return cbor.NegInt(u), true
	}

	u, err := strconv.ParseUint(lit, 10, 64)
	if err != nil {
		return nil, false
	}

	return cbor.Uint(u), true
}
