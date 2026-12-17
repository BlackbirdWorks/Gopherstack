package bedrockagentcore_test

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	sdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcore"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/awsmeta"
	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/services/bedrockagentcore"
)

const (
	testAccount  = awsmeta.DefaultAccount
	testRegion   = "us-east-1"
	testMemory   = "mem-abc"
	testRuntime  = "agent_rt-0123456789"
	testWorkld   = "wl"
	testRegistry = "reg123456789"
)

type fakeClock struct{ ns atomic.Int64 }

func newClock(t time.Time) *fakeClock {
	c := &fakeClock{}
	c.ns.Store(t.UnixNano())

	return c
}

func (c *fakeClock) now() time.Time { return time.Unix(0, c.ns.Load()).UTC() }

func (c *fakeClock) advance(d time.Duration) { c.ns.Add(int64(d)) }

type fakeControl struct {
	outbound   bedrockagentcore.HTTPDoer
	runtimes   map[string]bedrockagentcore.RuntimeInfo
	memories   map[string]bedrockagentcore.MemoryInfo
	tools      map[string]bool
	workloads  map[string]bool
	providers  map[string]bedrockagentcore.ProviderInfo
	secrets    map[string]string
	connectors map[string]string
	gateways   map[string]bool
	records    []bedrockagentcore.RegistryRecordInfo
}

func (f fakeControl) Runtime(_ bedrockagentcore.Scope, ref, qualifier string) (bedrockagentcore.RuntimeInfo, error) {
	r, ok := f.runtimes[ref+"|"+qualifier]
	if !ok {
		return r, bedrockagentcore.ErrNotFound
	}

	return r, nil
}

func (f fakeControl) PaymentConnector(
	_ bedrockagentcore.Scope, manager, connector string,
) (bedrockagentcore.PaymentConnectorInfo, error) {
	t, ok := f.connectors[manager+"|"+connector]
	if !ok {
		return bedrockagentcore.PaymentConnectorInfo{}, bedrockagentcore.ErrNotFound
	}

	return bedrockagentcore.PaymentConnectorInfo{Type: t}, nil
}

func (f fakeControl) PaymentManager(_ bedrockagentcore.Scope, manager string) error {
	for k := range f.connectors {
		if strings.HasPrefix(k, manager+"|") {
			return nil
		}
	}

	return bedrockagentcore.ErrNotFound
}

func (f fakeControl) RegistryRecords(
	_ bedrockagentcore.Scope, registry string,
) ([]bedrockagentcore.RegistryRecordInfo, error) {
	if registry != testRegistry &&
		registry != "arn:aws:bedrock-agentcore:us-east-1:000000000000:registry/"+testRegistry {
		return nil, bedrockagentcore.ErrNotFound
	}

	return f.records, nil
}

func (f fakeControl) Gateway(_ bedrockagentcore.Scope, arn string) bool { return f.gateways[arn] }

func (f fakeControl) Memory(_ bedrockagentcore.Scope, id string) (bedrockagentcore.MemoryInfo, bool) {
	m, ok := f.memories[id]

	return m, ok
}

func (f fakeControl) Tool(_ bedrockagentcore.Scope, kind bedrockagentcore.ToolKind, id string) (
	bedrockagentcore.ToolInfo, bool,
) {
	return bedrockagentcore.ToolInfo{ID: id, Mode: "PUBLIC"}, f.tools[string(kind)+"|"+id]
}

func (f fakeControl) WorkloadIdentity(_ bedrockagentcore.Scope, name string) bool {
	return f.workloads[name]
}

func (f fakeControl) Provider(_ bedrockagentcore.Scope, kind bedrockagentcore.ProviderKind, name string) (
	bedrockagentcore.ProviderInfo, bool,
) {
	p, ok := f.providers[string(kind)+"|"+name]

	return p, ok
}

func (f fakeControl) SecretValue(arn, _ string) (string, bool) {
	v, ok := f.secrets[arn]

	return v, ok
}

func defaultControl() fakeControl {
	return fakeControl{
		runtimes: map[string]bedrockagentcore.RuntimeInfo{},
		memories: map[string]bedrockagentcore.MemoryInfo{
			testMemory: {
				ID: testMemory, ExpiryDays: 30,
				Strategies: []bedrockagentcore.StrategyInfo{{ID: "strat-1", Name: "facts", Type: "SEMANTIC"}},
			},
		},
		tools: map[string]bool{
			"codeInterpreter|aws.codeinterpreter.v1": true, "browser|aws.browser.v1": true,
		},
		workloads: map[string]bool{testWorkld: true},
		providers: map[string]bedrockagentcore.ProviderInfo{},
		secrets:   map[string]string{},
	}
}

type fixture struct {
	backend *bedrockagentcore.InMemoryBackend
	clock   *fakeClock
	client  *sdk.Client
	url     string
}

func newFixture(t *testing.T, ctl fakeControl) *fixture {
	t.Helper()

	b := bedrockagentcore.NewInMemoryBackend(testAccount, testRegion)
	clock := newClock(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	b.SetClock(clock.now)
	b.SetControl(ctl)
	t.Cleanup(b.Close)

	f := &fixture{backend: b, clock: clock, url: sdktest.Serve(t, bedrockagentcore.NewHandler(b))}
	f.client = f.newClient(t)

	return f
}

func (f *fixture) newClient(t *testing.T) *sdk.Client {
	t.Helper()

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion(testRegion),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	require.NoError(t, err)

	return sdk.NewFromConfig(cfg, func(o *sdk.Options) {
		o.BaseEndpoint = aws.String(f.url)
		o.Retryer = aws.NopRetryer{}
		o.HTTPClient = sdktest.PlainBodyHTTPClient()
	})
}

func apiCode(err error) string {
	if ae, ok := errors.AsType[smithy.APIError](err); ok {
		return ae.ErrorCode()
	}

	return ""
}

var errBadSignature = errors.New("signature is invalid")

func (f fakeControl) VerifyUserJWT(_ context.Context, token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[2] != "sig" {
		return "", errBadSignature
	}

	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", errBadSignature
	}

	_, after, _ := strings.Cut(string(raw), `"sub":"`)
	sub, _, _ := strings.Cut(after, `"`)

	return sub, nil
}

func (f fakeControl) FederatedToken(
	_ context.Context, _ bedrockagentcore.Scope, req bedrockagentcore.FederationRequest,
) (bedrockagentcore.FederationResult, error) {
	switch req.SessionURI {
	case "":
		return bedrockagentcore.FederationResult{
			AuthorizationURL: "https://idp.example.com/authorize?state=s1&u=" + req.UserID,
			SessionURI:       "sess-1", InProgress: true,
		}, nil
	case "done":
		return bedrockagentcore.FederationResult{AccessToken: "user-token"}, nil
	case "failed":
		return bedrockagentcore.FederationResult{SessionURI: "failed", Failed: true}, nil
	default:
		return bedrockagentcore.FederationResult{}, bedrockagentcore.ErrNotFound
	}
}

func (f fakeControl) CompleteFederation(
	_ context.Context, _ bedrockagentcore.Scope, sessionURI string, _ bedrockagentcore.UserIdentifier,
) error {
	if sessionURI == "missing" {
		return bedrockagentcore.ErrNotFound
	}

	return nil
}

func (f fakeControl) VerifyWorkloadJWT(
	ctx context.Context, _ bedrockagentcore.Scope, _, token string,
) (string, error) {
	return f.VerifyUserJWT(ctx, token)
}

func (f fakeControl) OutboundHTTP() bedrockagentcore.HTTPDoer { return f.outbound }
