package athena

import (
	_ "embed" // opsJSON
	"encoding/json/v2"
	"sort"
	"sync"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/restroute"
)

//go:embed ops.json
var opsJSON []byte

type opSpec struct {
	QueryTy map[string]string `json:"qt"`
	Method  string            `json:"m"`
	Path    string            `json:"p"`
	Query   []string          `json:"q"`
}

type specFile struct {
	Ops map[string]*opSpec `json:"ops"`
}

var specs = sync.OnceValue(func() map[string]*opSpec { //nolint:gochecknoglobals // immutable embedded spec
	var f specFile
	if err := json.Unmarshal(opsJSON, &f, jsonx.V1()); err != nil {
		panic("athena: corrupt ops.json: " + err.Error())
	}

	return f.Ops
})

var restRouter = sync.OnceValue(func() *restroute.Router { //nolint:gochecknoglobals // immutable route table
	all := specs()
	names := make([]string, 0, len(all))

	for n := range all {
		names = append(names, n)
	}

	sort.Strings(names)

	out := make([]restroute.Route, 0, len(names))
	for _, n := range names {
		out = append(out, restroute.Route{Method: all[n].Method, Path: all[n].Path, Op: n})
	}

	return restroute.New(out)
})
