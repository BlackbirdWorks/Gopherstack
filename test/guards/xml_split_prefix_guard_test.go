package guards_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// xmlDecodeOnly lists struct types that are only unmarshaled, where Go merges
// repeated parent elements.
func xmlDecodeOnly() map[string]string {
	return map[string]string{
		"services/codebuild/report_formats.go:nunitSuite": "parses uploaded NUnit reports, never marshaled",
	}
}

// splitXMLPrefixes reports struct types whose `xml:"A>b"` fields share a parent
// A without being adjacent: encoding/xml then emits A twice, and schema-driven
// SDK deserializers keep only the last element.
func splitXMLPrefixes(t *testing.T, root string) []string {
	t.Helper()

	var offenders []string

	fset := token.NewFileSet()

	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !isGuardedSource(path) {
			return err
		}

		file, perr := parser.ParseFile(fset, path, nil, 0)
		require.NoError(t, perr, path)

		slashed := filepath.ToSlash(path)

		ast.Inspect(file, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}

			st, isStruct := spec.Type.(*ast.StructType)
			if !isStruct {
				return true
			}

			if prefix := firstSplitPrefix(st); prefix != "" {
				if _, skip := xmlDecodeOnly()[slashed+":"+spec.Name.Name]; !skip {
					offenders = append(offenders, slashed+":"+spec.Name.Name+" splits "+prefix)
				}
			}

			return true
		})

		return nil
	})
	require.NoError(t, walkErr)

	sort.Strings(offenders)

	return offenders
}

func firstSplitPrefix(st *ast.StructType) string {
	seen := map[string]bool{}
	last := ""

	for _, field := range st.Fields.List {
		prefix := xmlParent(field)
		if prefix != "" && prefix != last && seen[prefix] {
			return prefix
		}

		if prefix != "" {
			seen[prefix] = true
		}

		last = prefix
	}

	return ""
}

func xmlParent(field *ast.Field) string {
	if field.Tag == nil {
		return ""
	}

	name, _, _ := strings.Cut(reflect.StructTag(strings.Trim(field.Tag.Value, "`")).Get("xml"), ",")

	parent, _, found := strings.CutLast(name, ">")
	if !found {
		return ""
	}

	return parent
}

// TestXMLParentPathsAreAdjacent fails when a service response struct spreads
// the fields of one XML parent path across the struct, so the wire carries two
// copies of that element.
func TestXMLParentPathsAreAdjacent(t *testing.T) {
	t.Parallel()

	offenders := make([]string, 0, 1)

	for _, dir := range []string{"services", "internal"} {
		offenders = append(offenders, splitXMLPrefixes(t, dir)...)
	}

	require.Empty(t, offenders, "xml fields sharing a parent path must be adjacent, or nested in a struct")
}

// TestXMLSplitPrefixGuardDetectsSplit is the positive control.
func TestXMLSplitPrefixGuardDetectsSplit(t *testing.T) {
	t.Parallel()

	got := splitXMLPrefixes(t, "test/guards/testdata/xml_split_prefix")
	require.Len(t, got, 1)
	require.Contains(t, got[0], "instance splits Endpoint")
}
