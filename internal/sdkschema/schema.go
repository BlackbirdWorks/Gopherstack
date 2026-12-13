package sdkschema

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

var (
	errBadSchema = errors.New("unexpected schema declaration")
	errNoShape   = errors.New("shape not found")
)

const (
	KindStruct    = "ShapeTypeStructure"
	KindUnion     = "ShapeTypeUnion"
	KindList      = "ShapeTypeList"
	KindEnum      = "ShapeTypeEnum"
	KindTimestamp = "ShapeTypeTimestamp"

	maxDepth = 2

	nilIdent = "nil"
)

// Traits is the subset of the Smithy traits the generators read from a schema trait set.
type Traits struct {
	HTTPMethod, HTTPURI string
	HeaderName          string
	Query, JSONName     string
	TimestampFormat     string
	Label, Header       bool
	HasHTTP             bool
	ResponseCode        bool
}

// Member is one member of a structure, or the single element of a list.
type Member struct {
	Name    string
	Target  string
	Kind    string
	Traits  Traits
	Members []*Member
}

// WireName is the member's JSON name when it has one, else its schema name.
func (m *Member) WireName() string {
	if m.Traits.JSONName != "" {
		return m.Traits.JSONName
	}

	return m.Name
}

// Shape is a top-level schema: an operation, structure, union or service.
type Shape struct {
	Name    string
	Kind    string
	Traits  Traits
	Members []*Member
}

// Model is the declarations of an SDK schemas package, resolved on demand.
type Model struct {
	decls map[string]ast.Expr
	kinds map[string]string
	order []string
}

// Parse reads the source of an SDK schemas package.
func Parse(src string) (*Model, error) {
	fset := token.NewFileSet()

	f, err := parser.ParseFile(fset, "schemas.go", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse schemas.go: %w", err)
	}

	m := &Model{decls: map[string]ast.Expr{}, kinds: map[string]string{}}

	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok {
			continue
		}

		for _, spec := range gd.Specs {
			vs, isVar := spec.(*ast.ValueSpec)
			if !isVar || len(vs.Names) != len(vs.Values) {
				continue
			}

			for i, n := range vs.Names {
				m.decls[n.Name] = vs.Values[i]
				m.order = append(m.order, n.Name)

				if sel, isSel := vs.Values[i].(*ast.SelectorExpr); isSel &&
					strings.HasPrefix(sel.Sel.Name, "ShapeType") {
					m.kinds[n.Name] = sel.Sel.Name
				}
			}
		}
	}

	return m, nil
}

// ref returns the variable a `&name` or `name` argument points at; "" for nil.
func ref(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.UnaryExpr:
		return ref(v.X)
	case *ast.Ident:
		if v.Name == nilIdent {
			return ""
		}

		return v.Name
	}

	return ""
}

func call(e ast.Expr, fn string) (*ast.CallExpr, bool) {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return nil, false
	}

	id, ok := c.Fun.(*ast.Ident)

	return c, ok && id.Name == fn
}

func (m *Model) shapeName(idVar string) (string, error) {
	c, ok := call(m.decls[idVar], "n")
	if !ok {
		c, ok = call(m.decls[idVar], "p")
	}

	if !ok || len(c.Args) != 1 {
		return "", fmt.Errorf("%w: id %s", errBadSchema, idVar)
	}

	return unquote(c.Args[0])
}

func unquote(e ast.Expr) (string, error) {
	lit, ok := e.(*ast.BasicLit)
	if !ok {
		return "", fmt.Errorf("%w: not a literal", errBadSchema)
	}

	return strconv.Unquote(lit.Value)
}

func (m *Model) traitsOf(v string) (Traits, error) {
	var t Traits

	if v == "" {
		return t, nil
	}

	lit, ok := m.decls[v].(*ast.CompositeLit)
	if !ok {
		return t, fmt.Errorf("%w: traits %s", errBadSchema, v)
	}

	for _, el := range lit.Elts {
		kv, isKV := el.(*ast.KeyValueExpr)
		if !isKV || keyName(kv) != "Indexed" {
			continue
		}

		list, isList := kv.Value.(*ast.CompositeLit)
		if !isList {
			continue
		}

		for _, item := range list.Elts {
			if err := t.apply(item); err != nil {
				return t, err
			}
		}
	}

	return t, nil
}

func (t *Traits) apply(item ast.Expr) error {
	if u, ok := item.(*ast.UnaryExpr); ok {
		item = u.X
	}

	cl, ok := item.(*ast.CompositeLit)
	if !ok {
		return nil
	}

	sel, ok := cl.Type.(*ast.SelectorExpr)
	if !ok {
		return nil
	}

	fields, err := stringFields(cl)
	if err != nil {
		return err
	}

	t.set(sel.Sel.Name, fields)

	return nil
}

func stringFields(cl *ast.CompositeLit) (map[string]string, error) {
	fields := map[string]string{}

	for _, el := range cl.Elts {
		kv, isKV := el.(*ast.KeyValueExpr)
		if !isKV {
			continue
		}

		lit, isLit := kv.Value.(*ast.BasicLit)
		if !isLit || lit.Kind != token.STRING {
			continue
		}

		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			return nil, err
		}

		fields[keyName(kv)] = s
	}

	return fields, nil
}

func (t *Traits) set(name string, fields map[string]string) {
	switch name {
	case "HTTP":
		t.HasHTTP, t.HTTPMethod, t.HTTPURI = true, fields["Method"], fields["URI"]
	case "HTTPLabel":
		t.Label = true
	case "HTTPQuery":
		t.Query = fields["Name"]
	case "HTTPHeader":
		t.Header, t.HeaderName = true, fields["Name"]
	case "HTTPResponseCode":
		t.ResponseCode = true
	case "JSONName":
		t.JSONName = fields["Name"]
	case "TimestampFormat":
		t.TimestampFormat = fields["Format"]
	}
}

func (m *Model) kindOf(e ast.Expr) string {
	id, ok := e.(*ast.Ident)
	if !ok {
		return ""
	}

	return m.kinds[id.Name]
}

func (m *Model) membersOf(v string, depth int) ([]*Member, error) {
	if v == "" {
		return nil, nil
	}

	var args []ast.Expr

	switch c, ok := call(m.decls[v], "l"); {
	case ok:
		args = c.Args
	default:
		h, isHashed := call(m.decls[v], "lh")
		if !isHashed || len(h.Args) == 0 {
			return nil, fmt.Errorf("%w: members %s", errBadSchema, v)
		}

		args = h.Args[1:]
	}

	out := make([]*Member, 0, len(args))

	for _, a := range args {
		mem, err := m.member(ref(a), depth)
		if err != nil {
			return nil, err
		}

		out = append(out, mem)
	}

	return out, nil
}

// member resolves a member schema `f(name, &id, &members, &traits, kind, &ext)`.
func (m *Model) member(v string, depth int) (*Member, error) {
	c, ok := call(m.decls[v], "f")
	if !ok || len(c.Args) != 6 {
		return nil, fmt.Errorf("%w: member %s", errBadSchema, v)
	}

	name, err := unquote(c.Args[0])
	if err != nil {
		return nil, err
	}

	target, err := m.shapeName(ref(c.Args[1]))
	if err != nil {
		return nil, err
	}

	tr, err := m.traitsOf(ref(c.Args[3]))
	if err != nil {
		return nil, err
	}

	mem := &Member{Name: name, Target: target, Kind: m.kindOf(c.Args[4]), Traits: tr}

	if depth < maxDepth && (mem.Kind == KindStruct || mem.Kind == KindUnion || mem.Kind == KindList) {
		if mem.Members, err = m.membersOf(ref(c.Args[2]), depth+1); err != nil {
			return nil, err
		}
	}

	return mem, nil
}

// shapeVar resolves a top-level schema `s(&id, &members, &traits, kind, &ext)`.
func (m *Model) shapeVar(v string) (*Shape, error) {
	c, ok := call(m.decls[v], "s")
	if !ok || len(c.Args) != 5 {
		return nil, fmt.Errorf("%w: schema %s", errBadSchema, v)
	}

	name, err := m.shapeName(ref(c.Args[0]))
	if err != nil {
		return nil, err
	}

	tr, err := m.traitsOf(ref(c.Args[2]))
	if err != nil {
		return nil, err
	}

	sh := &Shape{Name: name, Kind: m.kindOf(c.Args[3]), Traits: tr}
	if sh.Members, err = m.membersOf(ref(c.Args[1]), 0); err != nil {
		return nil, err
	}

	return sh, nil
}

// Exported resolves a package-level `var Name = &sXXX` to the schema it points at.
func (m *Model) Exported(name string) (*Shape, error) {
	e, ok := m.decls[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", errNoShape, name)
	}

	return m.shapeVar(ref(e))
}

func keyName(kv *ast.KeyValueExpr) string {
	if id, ok := kv.Key.(*ast.Ident); ok {
		return id.Name
	}

	return ""
}

// Operations lists the exported operation schemas in declaration order.
func (m *Model) Operations() []string {
	var ops []string

	for _, name := range m.order {
		if name == "" || name[0] < 'A' || name[0] > 'Z' {
			continue
		}

		if id := ref(m.decls[name]); id != "" && m.isOperation(id) {
			ops = append(ops, name)
		}
	}

	return ops
}

func (m *Model) isOperation(v string) bool {
	c, ok := call(m.decls[v], "s")

	return ok && len(c.Args) == 5 && m.kindOf(c.Args[3]) == "ShapeTypeOperation"
}

// ServiceName is the Smithy shape name of the service behind an exported service schema variable.
func (m *Model) ServiceName(exported string) (string, error) {
	lit, err := m.serviceLit(exported)
	if err != nil {
		return "", err
	}

	c, ok := call(m.decls[ref(fieldValue(lit, "Schema"))], "s")
	if !ok || len(c.Args) != 5 {
		return "", fmt.Errorf("%w: service schema %s", errBadSchema, exported)
	}

	return m.shapeName(ref(c.Args[0]))
}

// ServiceVersion is the API version of an exported service schema variable ("" when it carries none).
func (m *Model) ServiceVersion(exported string) (string, error) {
	lit, err := m.serviceLit(exported)
	if err != nil {
		return "", err
	}

	v, ok := fieldValue(lit, "Version").(*ast.BasicLit)
	if !ok {
		return "", nil
	}

	return strconv.Unquote(v.Value)
}

func (m *Model) serviceLit(exported string) (*ast.CompositeLit, error) {
	u, ok := m.decls[exported].(*ast.UnaryExpr)
	if !ok {
		return nil, fmt.Errorf("%w: service %s", errNoShape, exported)
	}

	lit, ok := u.X.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("%w: service %s", errBadSchema, exported)
	}

	return lit, nil
}

func fieldValue(lit *ast.CompositeLit, name string) ast.Expr {
	for _, el := range lit.Elts {
		if kv, isKV := el.(*ast.KeyValueExpr); isKV && keyName(kv) == name {
			return kv.Value
		}
	}

	return nil
}
