package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/blackbirdworks/gopherstack/internal/sdkschema"
)

const (
	timeEpoch    = "epoch"
	timeDateTime = "datetime"
	nilIdent     = "nil"
)

var (
	reOpSchema = regexp.MustCompile(
		`smithy\.NewOperationSchema\(schemas\.(\w+), (schemas\.\w+|nil), (schemas\.\w+|nil)\)`,
	)
	reOpFile    = regexp.MustCompile(`^api_op_(\w+)\.go$`)
	reValidator = regexp.MustCompile(`(?s)func validateOp(\w+)Input\(.*?\n}\n`)
	reRequired  = regexp.MustCompile(`smithy\.NewErrParamRequired\("(\w+)"\)`)
	reEnum      = regexp.MustCompile(`(?s)func \((\w+)\) Values\(\) \[\]\w+ \{\s*return \[\]\w+\{(.*?)\}`)
	reQuoted    = regexp.MustCompile(`"([^"]*)"`)
)

type outField struct {
	Times map[string]string `json:"t,omitempty"`
	Key   string            `json:"k"`
	Elem  []string          `json:"e,omitempty"`
	List  bool              `json:"l,omitempty"`
}

type opSpec struct {
	Enums    map[string][]string `json:"en,omitempty"`
	Body     []string            `json:"b,omitempty"`
	Method   string              `json:"m"`
	Out      []outField          `json:"o,omitempty"`
	OutTimes map[string]string   `json:"ot,omitempty"`
	Path     string              `json:"p"`
	Query    []string            `json:"q,omitempty"`
	QueryTy  map[string]string   `json:"qt,omitempty"`
	Required []string            `json:"r,omitempty"`
}

type opRef struct {
	name, input, output string
}

func scanOps(sdkDir string) ([]opRef, error) {
	files, err := filepath.Glob(filepath.Join(sdkDir, "api_op_*.go"))
	if err != nil {
		return nil, err
	}

	var ops []opRef

	for _, f := range files {
		match := reOpFile.FindStringSubmatch(filepath.Base(f))
		if match == nil {
			continue
		}

		src, rerr := os.ReadFile(f)
		if rerr != nil {
			return nil, rerr
		}

		m := reOpSchema.FindStringSubmatch(string(src))
		if m == nil || m[1] != match[1] {
			return nil, fmt.Errorf("%w: %s", errNoOp, match[1])
		}

		ops = append(ops, opRef{
			name:   m[1],
			input:  strings.TrimPrefix(m[2], "schemas."),
			output: strings.TrimPrefix(m[3], "schemas."),
		})
	}

	slices.SortFunc(ops, func(a, b opRef) int { return strings.Compare(a.name, b.name) })

	return ops, nil
}

type builder struct {
	model    *sdkschema.Model
	required map[string][]string
	enums    map[string][]string
}

func newBuilder(sdkDir string, m *sdkschema.Model) (*builder, error) {
	validators, err := os.ReadFile(filepath.Join(sdkDir, "validators.go"))
	if err != nil {
		return nil, err
	}

	enums, err := os.ReadFile(filepath.Join(sdkDir, "types", "enums.go"))
	if err != nil {
		return nil, err
	}

	b := &builder{model: m, required: map[string][]string{}, enums: map[string][]string{}}

	for _, v := range reValidator.FindAllStringSubmatch(string(validators), -1) {
		for _, r := range reRequired.FindAllStringSubmatch(v[0], -1) {
			b.required[v[1]] = append(b.required[v[1]], r[1])
		}
	}

	for _, e := range reEnum.FindAllStringSubmatch(string(enums), -1) {
		for _, q := range reQuoted.FindAllStringSubmatch(e[2], -1) {
			b.enums[e[1]] = append(b.enums[e[1]], q[1])
		}
	}

	return b, nil
}

func (b *builder) build(op opRef) (*opSpec, error) {
	sh, err := b.model.Exported(op.name)
	if err != nil {
		return nil, err
	}

	spec := &opSpec{Method: sh.Traits.HTTPMethod, Path: sh.Traits.HTTPURI}

	if op.input != nilIdent {
		in, ierr := b.model.Exported(op.input)
		if ierr != nil {
			return nil, ierr
		}

		b.bindInput(spec, op.name, in)
	}

	if op.output != nilIdent {
		out, oerr := b.model.Exported(op.output)
		if oerr != nil {
			return nil, oerr
		}

		bindOutput(spec, out)
	}

	return spec, nil
}

func (b *builder) bindInput(spec *opSpec, op string, in *sdkschema.Shape) {
	for _, m := range in.Members {
		switch {
		case m.Traits.Label, m.Traits.Header:
		case m.Traits.Query != "":
			spec.bindQuery(m)
		default:
			spec.Body = append(spec.Body, m.WireName())
		}

		if m.Kind == sdkschema.KindEnum && !m.Traits.Label && !m.Traits.Header {
			if spec.Enums == nil {
				spec.Enums = map[string][]string{}
			}

			spec.Enums[m.WireName()] = b.enums[m.Target]
		}
	}

	slices.Sort(spec.Query)
	slices.Sort(spec.Body)

	for _, goName := range b.required[op] {
		for _, m := range in.Members {
			if strings.EqualFold(m.Name, goName) {
				spec.Required = append(spec.Required, m.WireName())
			}
		}
	}
}

func (s *opSpec) bindQuery(m *sdkschema.Member) {
	s.Query = append(s.Query, m.Traits.Query)

	ty := queryType(m.Kind)
	if ty == "" {
		return
	}

	if s.QueryTy == nil {
		s.QueryTy = map[string]string{}
	}

	s.QueryTy[m.Traits.Query] = ty
}

// queryType names the JSON type a query-string member decodes to; "" is a plain string.
func queryType(kind string) string {
	switch kind {
	case "ShapeTypeInteger", "ShapeTypeLong", "ShapeTypeShort", "ShapeTypeByte":
		return "int"
	case "ShapeTypeFloat", "ShapeTypeDouble":
		return "float"
	case "ShapeTypeBoolean":
		return "bool"
	case sdkschema.KindList:
		return "list"
	}

	return ""
}

func timeFormat(t sdkschema.Traits) string {
	if t.TimestampFormat == "date-time" {
		return timeDateTime
	}

	return timeEpoch
}

func memberNames(ms []*sdkschema.Member) []string {
	names := make([]string, 0, len(ms))
	for _, m := range ms {
		names = append(names, m.WireName())
	}

	slices.Sort(names)

	return names
}

func elementTimes(ms []*sdkschema.Member) map[string]string {
	var out map[string]string

	for _, m := range ms {
		if m.Kind != sdkschema.KindTimestamp {
			continue
		}

		if out == nil {
			out = map[string]string{}
		}

		out[m.WireName()] = timeFormat(m.Traits)
	}

	return out
}

func bindOutput(spec *opSpec, out *sdkschema.Shape) {
	for _, m := range out.Members {
		if m.Traits.Header || m.Traits.ResponseCode {
			continue
		}

		f := outField{Key: m.WireName()}

		switch m.Kind {
		case sdkschema.KindTimestamp:
			if spec.OutTimes == nil {
				spec.OutTimes = map[string]string{}
			}

			spec.OutTimes[f.Key] = timeFormat(m.Traits)
		case sdkschema.KindStruct, sdkschema.KindUnion:
			f.Elem, f.Times = memberNames(m.Members), elementTimes(m.Members)
		case sdkschema.KindList:
			if len(m.Members) == 1 &&
				(m.Members[0].Kind == sdkschema.KindStruct || m.Members[0].Kind == sdkschema.KindUnion) {
				f.List = true
				f.Elem, f.Times = memberNames(m.Members[0].Members), elementTimes(m.Members[0].Members)
			}
		}

		spec.Out = append(spec.Out, f)
	}

	slices.SortFunc(spec.Out, func(a, b outField) int { return strings.Compare(a.Key, b.Key) })
}
