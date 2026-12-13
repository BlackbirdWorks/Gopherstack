package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fixtureSchemas = `package schemas

const (
	kO = smithy.ShapeTypeOperation
	kT = smithy.ShapeTypeStructure
	kL = smithy.ShapeTypeList
	ks = smithy.ShapeTypeString
	ke = smithy.ShapeTypeEnum
	kt = smithy.ShapeTypeTimestamp
	ki = smithy.ShapeTypeInteger
)

var iList = n("ListWidgets")
var iListReq = n("ListWidgetsRequest")
var iListRes = n("ListWidgetsResponse")
var iWidget = n("Widget")
var iStr = p("String")
var iInt = p("Integer")
var iColor = n("Color")
var iTime = p("Timestamp")
var iWidgets = n("Widgets")

var tList = smithy.TraitSet{Indexed: []smithy.Trait{nil,
	&smithytraits.HTTP{Method: "POST", URI: "/widgets/{parent}/list", Code: 200}}}
var tLabel = smithy.TraitSet{Indexed: []smithy.Trait{nil, nil, &smithytraits.HTTPLabel{}}}
var tQuery = smithy.TraitSet{Indexed: []smithy.Trait{nil, nil, nil, nil, &smithytraits.HTTPQuery{Name: "max-results"}}}
var tLimit = smithy.TraitSet{Indexed: []smithy.Trait{nil, nil, nil, nil, &smithytraits.HTTPQuery{Name: "limit"}}}
var tJSON = smithy.TraitSet{Indexed: []smithy.Trait{&smithytraits.JSONName{Name: "renamed"}}}
var tDate = smithy.TraitSet{Indexed: []smithy.Trait{nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	&smithytraits.TimestampFormat{Format: "date-time"}}}

var sList = s(&iList, nil, &tList, kO, &eList)
var mListReq = l(&sParent, &sMax, &sLimit, &sColor, &sRenamed)
var sListReq = s(&iListReq, &mListReq, nil, kT, &eListReq)
var sParent = f("parent", &iStr, nil, &tLabel, ks, &eParent)
var sMax = f("maxResults", &iStr, nil, &tQuery, ks, &eMax)
var sLimit = f("limit", &iInt, nil, &tLimit, ki, &eLimit)
var sColor = f("color", &iColor, nil, nil, ke, &eColor)
var sRenamed = f("original", &iStr, nil, &tJSON, ks, &eRenamed)
var mListRes = l(&sWidgets, &sUpdated)
var sListRes = s(&iListRes, &mListRes, nil, kT, &eListRes)
var sWidgets = f("widgets", &iWidgets, &mWidgets, nil, kL, &eWidgets)
var mWidgets = l(&sWidgetElem)
var sWidgetElem = f("member", &iWidget, &mWidget, nil, kT, &eElem)
var mWidget = l(&sName, &sCreated)
var sName = f("name", &iStr, nil, nil, ks, &eName)
var sCreated = f("createdAt", &iTime, nil, &tDate, kt, &eCreated)
var sUpdated = f("updatedAt", &iTime, nil, nil, kt, &eUpdated)

var ListWidgets = &sList
var ListWidgetsRequest = &sListReq
var ListWidgetsResponse = &sListRes
`

func writeFixture(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

	for name, body := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	}

	return dir
}

func TestGenerate(t *testing.T) {
	t.Parallel()

	dir := writeFixture(t, map[string]string{
		"schemas/schemas.go": fixtureSchemas,
		"api_op_ListWidgets.go": "var _ = smithy.NewOperationSchema(schemas.ListWidgets, schemas.ListWidgetsRequest, " +
			"schemas.ListWidgetsResponse)\n",
		"validators.go": "func validateOpListWidgetsInput(v *ListWidgetsInput) error {\n" +
			"\tif v.Parent == nil {\n\t\tinvalidParams.Add(smithy.NewErrParamRequired(\"Parent\"))\n\t}\n" +
			"\tif v.Original == nil {\n\t\tinvalidParams.Add(smithy.NewErrParamRequired(\"Original\"))\n\t}\n}\n",
		"types/enums.go": "func (Color) Values() []Color {\n\treturn []Color{\n\t\t\"RED\",\n\t\t\"BLUE\",\n\t}\n}\n",
	})

	got, err := generate(dir)
	require.NoError(t, err)

	want := `{"ops":{"ListWidgets":{"en":{"color":["RED","BLUE"]},"b":["color","renamed"],"m":"POST",` +
		`"o":[{"k":"updatedAt"},{"e":["createdAt","name"],"k":"widgets","l":true,"t":{"createdAt":"datetime"}}],` +
		`"ot":{"updatedAt":"epoch"},"p":"/widgets/{parent}/list","q":["limit","max-results"],` +
		`"qt":{"limit":"int"},"r":["parent","renamed"]}}}`

	assert.JSONEq(t, want, string(got))
}

func TestGenerateMissingOperation(t *testing.T) {
	t.Parallel()

	dir := writeFixture(t, map[string]string{
		"schemas/schemas.go":    "package schemas\n",
		"api_op_ListWidgets.go": "package x\n",
		"validators.go":         "",
		"types/enums.go":        "",
	})

	_, err := generate(dir)
	require.ErrorIs(t, err, errNoOp)
}
