package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	timeEpoch    = "epoch"
	timeDateTime = "datetime"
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
	model    *model
	required map[string][]string
	enums    map[string][]string
}

func newBuilder(sdkDir string, m *model) (*builder, error) {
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
	sh, err := b.model.exported(op.name)
	if err != nil {
		return nil, err
	}

	spec := &opSpec{Method: sh.traits.httpMethod, Path: sh.traits.httpURI}

	if op.input != nilIdent {
		in, ierr := b.model.exported(op.input)
		if ierr != nil {
			return nil, ierr
		}

		b.bindInput(spec, op.name, in)
	}

	if op.output != nilIdent {
		out, oerr := b.model.exported(op.output)
		if oerr != nil {
			return nil, oerr
		}

		bindOutput(spec, out)
	}

	return spec, nil
}

func (b *builder) bindInput(spec *opSpec, op string, in *shape) {
	for _, m := range in.members {
		switch {
		case m.traits.label, m.traits.header:
		case m.traits.query != "":
			spec.bindQuery(m)
		default:
			spec.Body = append(spec.Body, m.wireName())
		}

		if m.kind == kindEnum && !m.traits.label && !m.traits.header {
			if spec.Enums == nil {
				spec.Enums = map[string][]string{}
			}

			spec.Enums[m.wireName()] = b.enums[m.target]
		}
	}

	slices.Sort(spec.Query)
	slices.Sort(spec.Body)

	for _, goName := range b.required[op] {
		for _, m := range in.members {
			if strings.EqualFold(m.name, goName) {
				spec.Required = append(spec.Required, m.wireName())
			}
		}
	}
}

func (s *opSpec) bindQuery(m *member) {
	s.Query = append(s.Query, m.traits.query)

	ty := queryType(m.kind)
	if ty == "" {
		return
	}

	if s.QueryTy == nil {
		s.QueryTy = map[string]string{}
	}

	s.QueryTy[m.traits.query] = ty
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
	case kindList:
		return "list"
	}

	return ""
}

func timeFormat(t traits) string {
	if t.timestampFormat == "date-time" {
		return timeDateTime
	}

	return timeEpoch
}

func memberNames(ms []*member) []string {
	names := make([]string, 0, len(ms))
	for _, m := range ms {
		names = append(names, m.wireName())
	}

	slices.Sort(names)

	return names
}

func elementTimes(ms []*member) map[string]string {
	var out map[string]string

	for _, m := range ms {
		if m.kind != kindTimestamp {
			continue
		}

		if out == nil {
			out = map[string]string{}
		}

		out[m.wireName()] = timeFormat(m.traits)
	}

	return out
}

func bindOutput(spec *opSpec, out *shape) {
	for _, m := range out.members {
		if m.traits.header || m.traits.responseCode {
			continue
		}

		f := outField{Key: m.wireName()}

		switch m.kind {
		case kindTimestamp:
			if spec.OutTimes == nil {
				spec.OutTimes = map[string]string{}
			}

			spec.OutTimes[f.Key] = timeFormat(m.traits)
		case kindStruct, kindUnion:
			f.Elem, f.Times = memberNames(m.members), elementTimes(m.members)
		case kindList:
			if len(m.members) == 1 && (m.members[0].kind == kindStruct || m.members[0].kind == kindUnion) {
				f.List = true
				f.Elem, f.Times = memberNames(m.members[0].members), elementTimes(m.members[0].members)
			}
		}

		spec.Out = append(spec.Out, f)
	}

	slices.SortFunc(spec.Out, func(a, b outField) int { return strings.Compare(a.Key, b.Key) })
}
