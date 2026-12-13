// Command rpcv2cborgen writes services/<svc>/rpcv2cbor_schemas.go, the table
// mapping each operation of an RPCv2-CBOR bridged service to the output schema
// in its aws-sdk-go-v2 module, at the version go.mod pins.
//
// Usage:
//
//	go run ./cmd/rpcv2cborgen [-service name]...
//
// With no -service it regenerates every service in the table below.
package main

import (
	"bytes"
	"context"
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

	"encoding/json/jsontext"
	"encoding/json/v2"
)

const (
	sdkPrefix = "github.com/aws/aws-sdk-go-v2/service/"
	fileMode  = 0o600
	outName   = "rpcv2cbor_schemas.go"
)

var (
	errNoSchema   = errors.New("SDK schemas package lacks operation")
	errUnknownSvc = errors.New("unknown service")
	errNoModule   = errors.New("SDK module not in the build list")
)

func specs() []spec {
	return []spec{
		{name: "acmpca", serviceName: "ACMPrivateCA"},
		{name: "cloudhsmv2", serviceName: "BaldrApiService"},
		{name: "codebuild", serviceName: "CodeBuild_20161006"},
		{name: "codeconnections", serviceName: "CodeConnections_20231201"},
		{name: "codedeploy", serviceName: "CodeDeploy_20141006"},
		{name: "codepipeline", serviceName: "CodePipeline_20150709"},
		{name: "comprehend", serviceName: "Comprehend_20171127"},
		{name: "datasync", serviceName: "FmrsService"},
		{name: "directconnect", serviceName: "OvertureService"},
		{name: "directoryservice", serviceName: "DirectoryService_20150416"},
		{name: "memorydb", serviceName: "AmazonMemoryDB"},
		{name: "networkfirewall", serviceName: "NetworkFirewall_20201112"},
		{name: "resourcegroupstaggingapi", serviceName: "ResourceGroupsTaggingAPI_20170126"},
		{name: "servicecatalog", serviceName: "AWS242ServiceCatalogService"},
		{name: "servicediscovery", serviceName: "Route53AutoNaming_v20170314"},
		{name: "shield", serviceName: "AWSShield_20160616"},
		{name: "textract", serviceName: "Textract"},
		{name: "transcribe", serviceName: "Transcribe"},
		{name: "translate", serviceName: "AWSShineFrontendService_20170701"},
		{name: "workspaces", serviceName: "WorkspacesService"},
	}
}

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
	selected, err := selectSpecs(only)
	if err != nil {
		return err
	}

	dirs, err := moduleDirs()
	if err != nil {
		return err
	}

	for _, s := range selected {
		module := sdkPrefix + s.name

		dir, ok := dirs[module]
		if !ok {
			return fmt.Errorf("%w: %s", errNoModule, module)
		}

		src, rerr := render(s, module, dir, chunkSize)
		if rerr != nil {
			return fmt.Errorf("%s: %w", s.name, rerr)
		}

		if werr := os.WriteFile(filepath.Join("services", s.name, outName), src, fileMode); werr != nil {
			return werr
		}
	}

	return nil
}

func selectSpecs(only []string) ([]spec, error) {
	all := specs()
	if len(only) == 0 {
		return all, nil
	}

	out := make([]spec, 0, len(only))

	for _, name := range only {
		i := slices.IndexFunc(all, func(s spec) bool { return s.name == name })
		if i < 0 {
			return nil, fmt.Errorf("%w: %q", errUnknownSvc, name)
		}

		out = append(out, all[i])
	}

	return out, nil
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
