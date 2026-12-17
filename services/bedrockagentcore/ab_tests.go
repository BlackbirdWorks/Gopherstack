package bedrockagentcore

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/restroute"
)

const (
	abNotStarted    = "NOT_STARTED"
	abRunning       = "RUNNING"
	abPaused        = "PAUSED"
	abStopped       = "STOPPED"
	abActive        = "ACTIVE"
	abDeleting      = "DELETING"
	variantControl  = "C"
	variantTreat    = "T1"
	totalWeight     = 100
	variantCount    = 2
	keyABTestID     = "abTestId"
	keyABTestARN    = "abTestArn"
	keyExecStatus   = "executionStatus"
	keyEvalConfig   = "evaluationConfig"
	keyGatewayARN   = "gatewayArn"
	keyVariants     = "variants"
	keyGatewayFiler = "gatewayFilter"
	keyRoleARN      = "roleArn"
	keyName         = "name"
	keyDescription  = "description"
	keyUpdatedAt    = "updatedAt"
)

func abTransitions(from string) []string {
	switch from {
	case abNotStarted, abPaused:
		return []string{abRunning, abStopped}
	case abRunning:
		return []string{abPaused, abStopped}
	default:
		return nil
	}
}

// ABTest is a stored A/B test of a control and a treatment variant behind a gateway.
type ABTest struct {
	Updated     time.Time         `json:"updated"`
	Created     time.Time         `json:"created"`
	Tags        map[string]string `json:"tags,omitempty"`
	Started     *time.Time        `json:"started,omitempty"`
	Stopped     *time.Time        `json:"stopped,omitempty"`
	EvalConfig  doc               `json:"evaluationConfig"`
	GatewayFilt doc               `json:"gatewayFilter,omitempty"`
	Description string            `json:"description,omitempty"`
	Account     string            `json:"account"`
	Region      string            `json:"region"`
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	GatewayARN  string            `json:"gatewayArn"`
	RoleARN     string            `json:"roleArn"`
	ExecStatus  string            `json:"executionStatus"`
	RunID       string            `json:"runId,omitempty"`
	Token       string            `json:"clientToken,omitempty"`
	Variants    []any             `json:"variants"`
}

func abTestKey(account, region, id string) string { return account + "|" + region + "|" + id }

func (t *ABTest) arnOf() string {
	return arn.Build(arnService, t.Region, t.Account, "ab-test/"+t.ID)
}

func (t *ABTest) summaryDoc() doc {
	d := doc{
		keyABTestARN: t.arnOf(), keyABTestID: t.ID, keyCreatedAt: awstime.Epoch(t.Created),
		keyExecStatus: t.ExecStatus, keyName: t.Name, keyStatus: abActive, keyUpdatedAt: awstime.Epoch(t.Updated),
		keyGatewayARN: t.GatewayARN,
	}

	if t.Description != "" {
		d[keyDescription] = t.Description
	}

	return d
}

func (t *ABTest) toDoc() doc {
	d := t.summaryDoc()
	d[keyEvalConfig], d[keyVariants], d[keyRoleARN] = t.EvalConfig, t.Variants, t.RoleARN

	if t.GatewayFilt != nil {
		d[keyGatewayFiler] = t.GatewayFilt
	}

	if t.Started != nil {
		d["startedAt"], d["currentRunId"] = awstime.Epoch(*t.Started), t.RunID
	}

	if t.Stopped != nil {
		d["stoppedAt"] = awstime.Epoch(*t.Stopped)
	}

	return d
}

func validateVariantConfig(vc doc) error {
	bundle, target := objOf(vc, "configurationBundle"), objOf(vc, "target")

	switch {
	case len(vc) != 1:
		return invalid("variantConfiguration must set exactly one of configurationBundle, target")
	case bundle != nil && (strOf(bundle, "bundleArn") == "" || strOf(bundle, "bundleVersion") == ""):
		return invalid("configurationBundle needs bundleArn and bundleVersion")
	case target != nil && strOf(target, keyName) == "":
		return invalid("target needs a name")
	case bundle == nil && target == nil:
		return invalid("variantConfiguration must set a configurationBundle or a target")
	}

	return nil
}

func validateVariants(raw []any) error {
	if len(raw) != variantCount {
		return invalid("variants must hold exactly two variants, %s and %s", variantControl, variantTreat)
	}

	seen, sum := map[string]bool{}, 0

	for _, r := range raw {
		v, _ := r.(map[string]any)
		name := strOf(v, keyName)
		w, hasWeight := v["weight"].(float64)

		if (name != variantControl && name != variantTreat) || seen[name] {
			return invalid("variant names must be %s and %s, one each", variantControl, variantTreat)
		}

		if !hasWeight || w < 0 || w > totalWeight || w != float64(int(w)) {
			return invalid("variant weight must be an integer between 0 and %d", totalWeight)
		}

		if err := validateVariantConfig(objOf(v, "variantConfiguration")); err != nil {
			return err
		}

		seen[name], sum = true, sum+int(w)
	}

	if sum != totalWeight {
		return invalid("variant weights must sum to %d", totalWeight)
	}

	return nil
}

func validateEvalConfig(ec doc) error {
	per := listOf(ec, "perVariantOnlineEvaluationConfig")

	switch {
	case len(ec) != 1:
		return invalid("evaluationConfig must set exactly one of onlineEvaluationConfigArn, " +
			"perVariantOnlineEvaluationConfig")
	case strOf(ec, "onlineEvaluationConfigArn") != "":
		return nil
	case len(per) != variantCount:
		return invalid("perVariantOnlineEvaluationConfig needs one entry for %s and one for %s",
			variantControl, variantTreat)
	}

	seen := map[string]bool{}

	for _, p := range per {
		m, _ := p.(map[string]any)
		name := strOf(m, keyName)

		if (name != variantControl && name != variantTreat) || seen[name] ||
			strOf(m, "onlineEvaluationConfigArn") == "" {
			return invalid("each per-variant entry needs a distinct variant name and an onlineEvaluationConfigArn")
		}

		seen[name] = true
	}

	return nil
}

func (b *InMemoryBackend) abTestNameTakenLocked(sc Scope, name, except string) bool {
	return slices.ContainsFunc(b.abTests.All(), func(t *ABTest) bool {
		return t.Account == sc.Account && t.Region == sc.Region && t.Name == name && t.ID != except
	})
}

func (b *InMemoryBackend) gatewayOf(sc Scope, gw string) error {
	c := b.ctl()
	if c == nil {
		return internal("the control plane is not wired")
	}

	if !c.Gateway(sc, gw) {
		return notFound("gateway %q not found", gw)
	}

	return nil
}

func (b *InMemoryBackend) createABTest(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	name, gw, role := strOf(in, keyName), strOf(in, keyGatewayARN), strOf(in, keyRoleARN)
	if name == "" || gw == "" || role == "" {
		return nil, 0, invalid("name, gatewayArn and roleArn are required")
	}

	if err = validateABTestInput(in); err != nil {
		return nil, 0, err
	}

	sc := b.scopeOf(ctx)
	if err = b.gatewayOf(sc, gw); err != nil {
		return nil, 0, err
	}

	b.mu.Lock("CreateABTest")
	defer b.mu.Unlock()

	if token := strOf(in, keyClientToken); token != "" {
		for _, t := range b.abTests.All() {
			if t.Account == sc.Account && t.Region == sc.Region && t.Token == token {
				return createABOutput(t), http.StatusAccepted, nil
			}
		}
	}

	if b.abTestNameTakenLocked(sc, name, "") {
		return nil, 0, restroute.Conflict("an A/B test named %q already exists", name)
	}

	now := b.nowT()
	t := &ABTest{
		Created: now, Updated: now, Variants: listOf(in, keyVariants), EvalConfig: objOf(in, keyEvalConfig),
		GatewayFilt: objOf(in, keyGatewayFiler), Tags: tagsOf(in), Account: sc.Account, Region: sc.Region,
		ID: awsid.NewN("abtest-", abIDHex), Name: name, Description: strOf(in, keyDescription), GatewayARN: gw,
		RoleARN: role, ExecStatus: abNotStarted, Token: strOf(in, keyClientToken),
	}

	if boolOf(in, "enableOnCreate", false) {
		t.start(now)
	}

	b.abTests.Put(t)

	return createABOutput(t), http.StatusAccepted, nil
}

const abIDHex = 10

func validateABTestInput(in doc) error {
	if err := validateVariants(listOf(in, keyVariants)); err != nil {
		return err
	}

	if f := objOf(in, keyGatewayFiler); f != nil {
		for _, p := range listOf(f, "targetPaths") {
			if s, _ := p.(string); s == "" {
				return invalid("gatewayFilter.targetPaths entries must be non-empty strings")
			}
		}
	}

	return validateEvalConfig(objOf(in, keyEvalConfig))
}

func tagsOf(in doc) map[string]string {
	raw := objOf(in, "tags")
	if len(raw) == 0 {
		return nil
	}

	out := make(map[string]string, len(raw))
	for k, v := range raw {
		out[k], _ = v.(string)
	}

	return out
}

func (t *ABTest) start(now time.Time) {
	t.ExecStatus = abRunning

	if t.Started == nil {
		t.Started, t.RunID = &now, awsid.New("run-")
	}
}

func createABOutput(t *ABTest) doc {
	return doc{
		keyABTestARN: t.arnOf(), keyABTestID: t.ID, keyCreatedAt: awstime.Epoch(t.Created),
		keyExecStatus: t.ExecStatus, keyStatus: abActive, keyName: t.Name,
	}
}

func (b *InMemoryBackend) abTestOf(ctx context.Context, id string) (*ABTest, error) {
	sc := b.scopeOf(ctx)

	t, ok := b.abTests.Get(abTestKey(sc.Account, sc.Region, id))
	if !ok {
		return nil, notFound("A/B test %q not found", id)
	}

	return t, nil
}

func (b *InMemoryBackend) getABTest(ctx context.Context, req *restroute.Request) (any, int, error) {
	b.mu.RLock("GetABTest")
	defer b.mu.RUnlock()

	t, err := b.abTestOf(ctx, req.Params[keyABTestID])
	if err != nil {
		return nil, 0, err
	}

	return t.toDoc(), 0, nil
}

func (b *InMemoryBackend) listABTests(ctx context.Context, req *restroute.Request) (any, int, error) {
	maxResults, _ := strconv.Atoi(req.Query.Get("maxResults"))
	sc := b.scopeOf(ctx)

	b.mu.RLock("ListABTests")
	defer b.mu.RUnlock()

	var all []*ABTest

	for _, t := range b.abTests.All() {
		if t.Account == sc.Account && t.Region == sc.Region {
			all = append(all, t)
		}
	}

	slices.SortFunc(all, func(x, y *ABTest) int {
		return cmp.Or(x.Created.Compare(y.Created), cmp.Compare(x.ID, y.ID))
	})

	pg, err := restroute.Paginate(all, req.Query.Get("nextToken"), maxResults, defaultPageSize, maxPageSize)
	if err != nil {
		return nil, 0, err
	}

	items := make([]doc, 0, len(pg.Data))
	for _, t := range pg.Data {
		items = append(items, t.summaryDoc())
	}

	return pageBody("abTests", items, pg.Next), 0, nil
}

func (t *ABTest) transition(to string, now time.Time) error {
	if to == t.ExecStatus {
		return nil
	}

	if !slices.Contains(abTransitions(t.ExecStatus), to) {
		return restroute.Conflict("A/B test is %s and cannot move to %s", t.ExecStatus, to)
	}

	switch to {
	case abRunning:
		t.start(now)
	case abStopped:
		t.ExecStatus, t.Stopped = abStopped, &now
	default:
		t.ExecStatus = to
	}

	return nil
}

func (b *InMemoryBackend) updateABTest(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	if err = validateABPatch(in); err != nil {
		return nil, 0, err
	}

	sc := b.scopeOf(ctx)

	b.mu.Lock("UpdateABTest")
	defer b.mu.Unlock()

	t, err := b.abTestOf(ctx, req.Params[keyABTestID])
	if err != nil {
		return nil, 0, err
	}

	if name := strOf(in, keyName); name != "" && name != t.Name {
		if b.abTestNameTakenLocked(sc, name, t.ID) {
			return nil, 0, restroute.Conflict("an A/B test named %q already exists", name)
		}
	}

	now := b.nowT()
	if to := strOf(in, keyExecStatus); to != "" {
		if err = t.transition(to, now); err != nil {
			return nil, 0, err
		}
	}

	applyABPatch(t, in)
	t.Updated = now

	return doc{
		keyABTestARN: t.arnOf(), keyABTestID: t.ID, keyExecStatus: t.ExecStatus, keyStatus: abActive,
		keyUpdatedAt: awstime.Epoch(now),
	}, http.StatusAccepted, nil
}

func validateABPatch(in doc) error {
	if _, ok := in[keyVariants]; ok {
		if err := validateVariants(listOf(in, keyVariants)); err != nil {
			return err
		}
	}

	if _, ok := in[keyEvalConfig]; ok {
		if err := validateEvalConfig(objOf(in, keyEvalConfig)); err != nil {
			return err
		}
	}

	if to := strOf(in, keyExecStatus); to != "" && !slices.Contains([]string{abRunning, abPaused, abStopped}, to) {
		return invalid("executionStatus must be RUNNING, PAUSED or STOPPED")
	}

	return nil
}

func applyABPatch(t *ABTest, in doc) {
	if v := strOf(in, keyName); v != "" {
		t.Name = v
	}

	if v := strOf(in, keyDescription); v != "" {
		t.Description = v
	}

	if v := strOf(in, keyRoleARN); v != "" {
		t.RoleARN = v
	}

	if _, ok := in[keyVariants]; ok {
		t.Variants = listOf(in, keyVariants)
	}

	if _, ok := in[keyEvalConfig]; ok {
		t.EvalConfig = objOf(in, keyEvalConfig)
	}

	if _, ok := in[keyGatewayFiler]; ok {
		t.GatewayFilt = objOf(in, keyGatewayFiler)
	}
}

func (b *InMemoryBackend) deleteABTest(ctx context.Context, req *restroute.Request) (any, int, error) {
	b.mu.Lock("DeleteABTest")
	defer b.mu.Unlock()

	t, err := b.abTestOf(ctx, req.Params[keyABTestID])
	if err != nil {
		return nil, 0, err
	}

	b.abTests.Delete(abTestKey(t.Account, t.Region, t.ID))

	return doc{keyABTestARN: t.arnOf(), keyABTestID: t.ID, keyStatus: abDeleting}, http.StatusAccepted, nil
}
