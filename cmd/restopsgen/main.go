// Command restopsgen writes services/<svc>/ops.json, the route and member table of a REST-JSON service, from the
// schema layout of its pinned aws-sdk-go-v2 module (schemas/schemas.go, validators.go, types/enums.go).
//
// Usage:
//
//	go run ./cmd/restopsgen [-service name]...
//
// With no -service it regenerates every service in the table below.
package main

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/blackbirdworks/gopherstack/internal/sdkschema"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	sdkPrefix = "github.com/aws/aws-sdk-go-v2/service/"
	fileMode  = 0o600
	outName   = "ops.json"
)

var (
	errUnknownSvc = errors.New("unknown service")
	errNoModule   = errors.New("SDK module not in the build list")
	errNoOp       = errors.New("operation schema not found")
)

func services() []string { return []string{"athena", "bedrockagentcorecontrol"} }

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }

func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)

	return nil
}

func main() {
	var only multiFlag

	flag.Var(&only, "service", "service to regenerate (repeatable); default all")
	flag.Parse()

	if err := run(only); err != nil {
		log.Fatal(err)
	}
}

func run(only []string) error {
	selected := services()

	if len(only) > 0 {
		for _, name := range only {
			if !slices.Contains(selected, name) {
				return fmt.Errorf("%w: %q", errUnknownSvc, name)
			}
		}

		selected = only
	}

	dirs, err := moduleDirs()
	if err != nil {
		return err
	}

	for _, name := range selected {
		module := sdkPrefix + name

		dir, ok := dirs[module]
		if !ok {
			return fmt.Errorf("%w: %s", errNoModule, module)
		}

		out, gerr := generate(dir)
		if gerr != nil {
			return fmt.Errorf("%s: %w", name, gerr)
		}

		if werr := os.WriteFile(filepath.Join("services", name, outName), out, fileMode); werr != nil {
			return werr
		}
	}

	return nil
}

func moduleDirs() (map[string]string, error) {
	raw, err := exec.CommandContext(context.Background(), "go", "list", "-m", "-json", "all").Output()
	if err != nil {
		return nil, fmt.Errorf("go list -m: %w", err)
	}

	dec := jsontext.NewDecoder(bytes.NewReader(raw))
	dirs := map[string]string{}

	for {
		var m struct {
			Path string
			Dir  string
		}

		uerr := json.UnmarshalDecode(dec, &m)
		if errors.Is(uerr, io.EOF) {
			return dirs, nil
		}

		if uerr != nil {
			return nil, fmt.Errorf("decode go list output: %w", uerr)
		}

		dirs[m.Path] = m.Dir
	}
}

type file struct {
	Ops map[string]*opSpec `json:"ops"`
}

func generate(sdkDir string) ([]byte, error) {
	src, err := os.ReadFile(filepath.Join(sdkDir, "schemas", "schemas.go"))
	if err != nil {
		return nil, err
	}

	m, err := sdkschema.Parse(string(src))
	if err != nil {
		return nil, err
	}

	b, err := newBuilder(sdkDir, m)
	if err != nil {
		return nil, err
	}

	ops, err := scanOps(sdkDir)
	if err != nil {
		return nil, err
	}

	out := file{Ops: make(map[string]*opSpec, len(ops))}

	for _, op := range ops {
		spec, berr := b.build(op)
		if berr != nil {
			return nil, fmt.Errorf("%s: %w", op.name, berr)
		}

		out.Ops[op.name] = spec
	}

	return json.Marshal(out, jsonx.V1(), json.Deterministic(true))
}
