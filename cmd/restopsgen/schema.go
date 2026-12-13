package main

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
	kindStruct    = "ShapeTypeStructure"
	kindUnion     = "ShapeTypeUnion"
	kindList      = "ShapeTypeList"
	kindEnum      = "ShapeTypeEnum"
	kindTimestamp = "ShapeTypeTimestamp"

	maxDepth = 2

	nilIdent = "nil"
)

// traits is the subset of the Smithy traits this tool reads from a schema trait set.
type traits struct {
	httpMethod, httpURI string
	query, jsonName     string
	timestampFormat     string
	label, header       bool
	hasHTTP             bool
	responseCode        bool
}

// member is one member of a structure, or the single element of a list.
type member struct {
	name    string
	target  string
	kind    string
	traits  traits
	members []*member
}

func (m *member) wireName() string {
	if m.traits.jsonName != "" {
		return m.traits.jsonName
	}

	return m.name
}

// shape is a top-level schema: an operation, structure or union.
type shape struct {
	name    string
	kind    string
	traits  traits
	members []*member
}

// model is the declarations of an SDK schemas package, resolved on demand.
type model struct {
	decls map[string]ast.Expr
	kinds map[string]string
}

func parseModel(src string) (*model, error) {
	fset := token.NewFileSet()

	f, err := parser.ParseFile(fset, "schemas.go", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse schemas.go: %w", err)
	}

	m := &model{decls: map[string]ast.Expr{}, kinds: map[string]string{}}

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

func (m *model) shapeName(idVar string) (string, error) {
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

func (m *model) traitsOf(v string) (traits, error) {
	var t traits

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

func (t *traits) apply(item ast.Expr) error {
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

func (t *traits) set(name string, fields map[string]string) {
	switch name {
	case "HTTP":
		t.hasHTTP, t.httpMethod, t.httpURI = true, fields["Method"], fields["URI"]
	case "HTTPLabel":
		t.label = true
	case "HTTPQuery":
		t.query = fields["Name"]
	case "HTTPHeader":
		t.header = true
	case "HTTPResponseCode":
		t.responseCode = true
	case "JSONName":
		t.jsonName = fields["Name"]
	case "TimestampFormat":
		t.timestampFormat = fields["Format"]
	}
}

func (m *model) kindOf(e ast.Expr) string {
	id, ok := e.(*ast.Ident)
	if !ok {
		return ""
	}

	return m.kinds[id.Name]
}

func (m *model) membersOf(v string, depth int) ([]*member, error) {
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

	out := make([]*member, 0, len(args))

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
func (m *model) member(v string, depth int) (*member, error) {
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

	mem := &member{name: name, target: target, kind: m.kindOf(c.Args[4]), traits: tr}

	if depth < maxDepth && (mem.kind == kindStruct || mem.kind == kindUnion || mem.kind == kindList) {
		if mem.members, err = m.membersOf(ref(c.Args[2]), depth+1); err != nil {
			return nil, err
		}
	}

	return mem, nil
}

// shapeVar resolves a top-level schema `s(&id, &members, &traits, kind, &ext)`.
func (m *model) shapeVar(v string) (*shape, error) {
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

	sh := &shape{name: name, kind: m.kindOf(c.Args[3]), traits: tr}
	if sh.members, err = m.membersOf(ref(c.Args[1]), 0); err != nil {
		return nil, err
	}

	return sh, nil
}

// exported resolves a package-level `var Name = &sXXX` to the schema it points at.
func (m *model) exported(name string) (*shape, error) {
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
