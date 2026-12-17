package bedrockagentcore

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/restroute"
)

const (
	intentCreated       = "CREATED"
	intentInitiated     = "INITIATED"
	intentAuthorized    = "AUTHORIZED"
	intentPartial       = "PARTIALLY_CAPTURED"
	intentCaptured      = "CAPTURED"
	intentCancelled     = "CANCELLED"
	intentSaved         = "SAVED"
	strategyInstant     = "INSTANT"
	strategyFuture      = "FUTURE"
	strategySetup       = "SETUP"
	approvalRequired    = "BUYER_APPROVAL_REQUIRED"
	approvalProgress    = "BUYER_APPROVAL_IN_PROGRESS"
	captureCaptured     = "CAPTURED"
	approvalURLTTL      = 15 * time.Minute
	moneyDecimals       = 2
	headerPaymentsUser  = "X-Amzn-Bedrock-Agentcore-Payments-User-Id"
	headerPaymentsAgent = "X-Amzn-Bedrock-Agentcore-Payments-Agent-Name"
	keyPaymentManager   = "paymentManagerArn"
	keyIntentID         = "paymentIntentId"
	keyClientToken      = "clientToken"
	keyPaymentIntent    = "paymentIntent"
	keyCapture          = "capture"
	amountModeUpto      = "UPTO"
	keyTotalAmount      = "totalAmount"
	keyCurrency         = "currency"
	keyVersion          = "version"
	keyValue            = "value"
)

var (
	moneyRE  = regexp.MustCompile(`^[0-9]+(\.[0-9]{1,2})?$`)
	originRE = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]+)?$`)
)

type paymentCallerKey struct{}

type paymentCaller struct{ UserID, AgentName string }

// withPaymentCaller records the payments user and agent headers for the operation functions.
func withPaymentCaller(ctx context.Context, userID, agentName string) context.Context {
	return context.WithValue(ctx, paymentCallerKey{}, paymentCaller{UserID: userID, AgentName: agentName})
}

func paymentCallerOf(ctx context.Context) paymentCaller {
	c, _ := ctx.Value(paymentCallerKey{}).(paymentCaller)

	return c
}

// Money is a currency amount; Value is a decimal string.
type Money struct {
	Currency string `json:"currency"`
	Value    string `json:"value"`
}

// PaymentCapture is one capture against an intent.
type PaymentCapture struct {
	Created    time.Time `json:"created"`
	Updated    time.Time `json:"updated"`
	Amount     Money     `json:"amount"`
	ID         string    `json:"id"`
	Status     string    `json:"status"`
	PartnerRef string    `json:"partnerRef"`
	Token      string    `json:"clientToken,omitempty"`
}

// PaymentIntent is a payment an agent creates, authorizes and captures through a payment connector.
type PaymentIntent struct {
	Created       time.Time        `json:"created"`
	Updated       time.Time        `json:"updated"`
	Checkout      doc              `json:"checkout"`
	Authorized    *Money           `json:"authorized,omitempty"`
	Captured      *Money           `json:"captured,omitempty"`
	Account       string           `json:"account"`
	Region        string           `json:"region"`
	Manager       string           `json:"manager"`
	ID            string           `json:"id"`
	ConnectorID   string           `json:"connectorId"`
	ConnectorType string           `json:"connectorType"`
	UserID        string           `json:"userId,omitempty"`
	Strategy      string           `json:"strategy"`
	Status        string           `json:"status"`
	Approval      string           `json:"approval"`
	Token         string           `json:"clientToken,omitempty"`
	IntentRef     string           `json:"intentRef,omitempty"`
	AuthRef       string           `json:"authRef,omitempty"`
	Captures      []PaymentCapture `json:"captures,omitempty"`
	Version       int              `json:"version"`
}

func intentKey(account, region, manager, id string) string {
	return account + "|" + region + "|" + manager + "|" + id
}

func parseMoney(m doc, field string) (*big.Rat, string, error) {
	cur, val := strOf(m, keyCurrency), strOf(m, keyValue)

	if !slices.Contains([]string{"USD", "EUR"}, cur) {
		return nil, "", invalid("%s.currency must be one of USD, EUR", field)
	}

	if !moneyRE.MatchString(val) {
		return nil, "", invalid("%s.value must be a non-negative decimal with at most two fraction digits", field)
	}

	r, _ := new(big.Rat).SetString(val)

	return r, cur, nil
}

func formatMoney(r *big.Rat, cur string) *Money {
	return &Money{Currency: cur, Value: r.FloatString(moneyDecimals)}
}

func (m *Money) rat() *big.Rat {
	r, _ := new(big.Rat).SetString(m.Value)

	return r
}

// validateCheckout checks the amounts and, when line items are present, that they add up to the total.
func validateCheckout(c doc, strategy string) (*big.Rat, error) {
	if objOf(c, "merchant") == nil || strOf(objOf(c, "merchant"), "name") == "" {
		return nil, invalid("checkoutDetails.merchant.name is required")
	}

	total, cur, err := parseMoney(objOf(c, keyTotalAmount), "checkoutDetails.totalAmount")
	if err != nil {
		return nil, err
	}

	mode := strOf(c, "amountMode")
	if mode != "" && mode != "EXACT" && mode != amountModeUpto {
		return nil, invalid("checkoutDetails.amountMode must be EXACT or UPTO")
	}

	if mode == amountModeUpto && strategy != strategySetup {
		return nil, invalid("amountMode UPTO applies to the SETUP capture strategy only")
	}

	items := listOf(c, "lineItems")
	if len(items) == 0 {
		return total, nil
	}

	sum, err := lineItemsTotal(c, items, cur)
	if err != nil {
		return nil, err
	}

	cmp := sum.Cmp(total)
	if (mode == amountModeUpto && cmp > 0) || (mode != amountModeUpto && cmp != 0) {
		return nil, invalid("line items and amountBreakdown must add up to checkoutDetails.totalAmount")
	}

	return total, nil
}

func lineItemsTotal(c doc, items []any, cur string) (*big.Rat, error) {
	sum := new(big.Rat)

	for _, it := range items {
		li, _ := it.(map[string]any)

		amt, c2, err := parseMoney(objOf(li, "amount"), "lineItems.amount")
		if err != nil {
			return nil, err
		}

		qty := intOf(li, "quantity")
		if _, set := li["quantity"]; !set {
			qty = 1
		}

		if c2 != cur || qty < 1 || strOf(li, "sku") == "" {
			return nil, invalid("line items need a sku, a positive quantity and the total's currency")
		}

		sum.Add(sum, new(big.Rat).Mul(amt, big.NewRat(int64(qty), 1)))
	}

	bd := objOf(c, "amountBreakdown")

	for _, part := range []struct {
		key  string
		sign int
	}{{"shipping", 1}, {"tax", 1}, {"discount", -1}} {
		if objOf(bd, part.key) == nil {
			continue
		}

		v, c2, err := parseMoney(objOf(bd, part.key), "amountBreakdown."+part.key)
		if err != nil {
			return nil, err
		}

		if c2 != cur {
			return nil, invalid("amountBreakdown.%s must use the total's currency", part.key)
		}

		if part.sign < 0 {
			v.Neg(v)
		}

		sum.Add(sum, v)
	}

	return sum, nil
}

func (b *InMemoryBackend) connectorOf(sc Scope, manager, connector string) (PaymentConnectorInfo, error) {
	c := b.ctl()
	if c == nil {
		return PaymentConnectorInfo{}, internal("the control plane is not wired")
	}

	info, err := c.PaymentConnector(sc, manager, connector)

	switch {
	case errors.Is(err, ErrNotFound):
		return PaymentConnectorInfo{}, notFound("payment connector %q of %q not found", connector, manager)
	case errors.Is(err, ErrNotReady):
		return PaymentConnectorInfo{}, restroute.Conflict("payment manager or connector is not ready")
	case err != nil:
		return PaymentConnectorInfo{}, internal("payment connector lookup failed")
	}

	return info, nil
}

// intentOf finds an intent; a caller user id that differs from the owner's hides the intent.
func (b *InMemoryBackend) intentOf(ctx context.Context, in doc) (*PaymentIntent, error) {
	sc, manager, id := b.scopeOf(ctx), strOf(in, keyPaymentManager), strOf(in, keyIntentID)
	if manager == "" || id == "" {
		return nil, invalid("paymentManagerArn and paymentIntentId are required")
	}

	pi, ok := b.paymentIntents.Get(intentKey(sc.Account, sc.Region, manager, id))
	if !ok || (paymentCallerOf(ctx).UserID != "" && pi.UserID != paymentCallerOf(ctx).UserID) {
		return nil, notFound("payment intent %q not found", id)
	}

	return pi, nil
}

func (pi *PaymentIntent) touch(now time.Time) {
	pi.Updated = now
	pi.Version++
}

func moneyDoc(m *Money) doc {
	if m == nil {
		return nil
	}

	return doc{keyValue: m.Value, keyCurrency: m.Currency}
}

func (c *PaymentCapture) toDoc() doc {
	return doc{
		"captureId": c.ID, "captureAmount": moneyDoc(&c.Amount), keyStatus: c.Status,
		"partnerCaptureReference": c.PartnerRef, keyCreatedAt: isoTime(c.Created), keyUpdatedAt: isoTime(c.Updated),
	}
}

func (pi *PaymentIntent) toDoc() doc {
	d := doc{
		keyIntentID: pi.ID, keyPaymentManager: pi.Manager, keyVersion: pi.Version,
		"buyerApprovalStatus": pi.Approval, "paymentConnectorId": pi.ConnectorID, "checkoutDetails": pi.Checkout,
		keyStatus: pi.Status, "captureStrategy": pi.Strategy,
		keyCreatedAt: isoTime(pi.Created), keyUpdatedAt: isoTime(pi.Updated),
	}

	if pi.Authorized != nil {
		d["authorizedAmount"] = moneyDoc(pi.Authorized)
	}

	if pi.Captured != nil {
		d["capturedAmount"] = moneyDoc(pi.Captured)
	}

	if pi.IntentRef != "" {
		d["partnerIntentReference"] = pi.IntentRef
	}

	if pi.AuthRef != "" {
		d["partnerAuthorizationReference"] = pi.AuthRef
	}

	caps := make([]any, 0, len(pi.Captures))
	for i := range pi.Captures {
		caps = append(caps, pi.Captures[i].toDoc())
	}

	d["captures"] = caps

	return d
}

func (b *InMemoryBackend) createPaymentIntent(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	strategy, manager, connector := strOf(
		in,
		"captureStrategy",
	), strOf(
		in,
		keyPaymentManager,
	), strOf(
		in,
		"paymentConnectorId",
	)
	if !slices.Contains([]string{strategyInstant, strategyFuture, strategySetup}, strategy) {
		return nil, 0, invalid("captureStrategy must be one of INSTANT, FUTURE, SETUP")
	}

	checkout := objOf(in, "checkoutDetails")
	if manager == "" || connector == "" || checkout == nil {
		return nil, 0, invalid("paymentManagerArn, paymentConnectorId and checkoutDetails are required")
	}

	if _, err = validateCheckout(checkout, strategy); err != nil {
		return nil, 0, err
	}

	sc := b.scopeOf(ctx)

	info, err := b.connectorOf(sc, manager, connector)
	if err != nil {
		return nil, 0, err
	}

	caller := paymentCallerOf(ctx)

	b.mu.Lock("CreatePaymentIntent")
	defer b.mu.Unlock()

	if token := strOf(in, keyClientToken); token != "" {
		for _, pi := range b.paymentIntents.All() {
			if pi.Account == sc.Account && pi.Region == sc.Region && pi.Manager == manager && pi.Token == token {
				return doc{keyPaymentIntent: pi.toDoc()}, http.StatusCreated, nil
			}
		}
	}

	now := b.nowT()
	pi := &PaymentIntent{
		Created: now, Updated: now, Checkout: checkout, Account: sc.Account, Region: sc.Region, Manager: manager,
		ID: awsid.New("pi-"), ConnectorID: connector, ConnectorType: info.Type, UserID: caller.UserID,
		Strategy: strategy, Status: intentCreated, Approval: approvalRequired,
		Token: strOf(in, keyClientToken), Version: 1,
	}
	b.paymentIntents.Put(pi)

	return doc{keyPaymentIntent: pi.toDoc()}, http.StatusCreated, nil
}

func (b *InMemoryBackend) getPaymentIntent(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	b.mu.RLock("GetPaymentIntent")
	defer b.mu.RUnlock()

	pi, err := b.intentOf(ctx, in)
	if err != nil {
		return nil, 0, err
	}

	return doc{keyPaymentIntent: pi.toDoc()}, 0, nil
}

// initiatePaymentIntent moves a CREATED intent to INITIATED. The partner session is not created:
// the would-call is logged and the references are local.
func (b *InMemoryBackend) initiatePaymentIntent(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	b.mu.Lock("InitiatePaymentIntent")
	defer b.mu.Unlock()

	pi, err := b.intentOf(ctx, in)
	if err != nil {
		return nil, 0, err
	}

	if pi.Status == intentInitiated {
		return b.initiateOutput(pi), 0, nil
	}

	if pi.Status != intentCreated {
		return nil, 0, restroute.Conflict("payment intent is %s; only a CREATED intent can be initiated", pi.Status)
	}

	pi.IntentRef = "pi_" + awsid.New("")
	pi.Status = intentInitiated
	pi.touch(b.nowT())

	logger.Load(ctx).InfoContext(ctx, "bedrockagentcore: would create a partner payment session",
		"connectorType", pi.ConnectorType, "intent", pi.ID, "reference", pi.IntentRef)

	return b.initiateOutput(pi), 0, nil
}

func (b *InMemoryBackend) initiateOutput(pi *PaymentIntent) doc {
	return doc{
		keyPaymentManager: pi.Manager, "paymentConnectorId": pi.ConnectorID, keyIntentID: pi.ID,
		"partnerIntentReference": pi.IntentRef,
		"partnerIntentData":      doc{"connectorType": pi.ConnectorType, "reference": pi.IntentRef},
	}
}

// authorizePaymentIntent holds (FUTURE) or captures (INSTANT) the total, or saves the method (SETUP).
func (b *InMemoryBackend) authorizePaymentIntent(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	b.mu.Lock("AuthorizePaymentIntent")
	defer b.mu.Unlock()

	pi, err := b.intentOf(ctx, in)
	if err != nil {
		return nil, 0, err
	}

	if pi.Status != intentInitiated {
		return nil, 0, restroute.Conflict("payment intent is %s; only an INITIATED intent can be authorized", pi.Status)
	}

	now := b.nowT()
	total := parseTotal(pi)
	pi.AuthRef = "auth_" + awsid.New("")
	out := doc{}

	switch pi.Strategy {
	case strategyFuture:
		pi.Authorized = total
		pi.Status = intentAuthorized
	case strategySetup:
		pi.Status = intentSaved
	default:
		c := b.newCapture(*total, "", now)
		pi.Authorized, pi.Captured = total, total
		pi.Captures = append(pi.Captures, c)
		pi.Status = intentCaptured
		out[keyCapture] = c.toDoc()
	}

	pi.touch(now)
	out[keyPaymentIntent] = pi.toDoc()

	logger.Load(ctx).InfoContext(ctx, "bedrockagentcore: would authorize the payment with the partner",
		"connectorType", pi.ConnectorType, "intent", pi.ID, "strategy", pi.Strategy)

	return out, 0, nil
}

func parseTotal(pi *PaymentIntent) *Money {
	t := objOf(pi.Checkout, keyTotalAmount)
	r, cur, _ := parseMoney(t, keyTotalAmount)

	return formatMoney(r, cur)
}

func (b *InMemoryBackend) newCapture(amount Money, token string, now time.Time) PaymentCapture {
	return PaymentCapture{
		Created: now, Updated: now, Amount: amount, ID: awsid.New("cap-"), Status: captureCaptured,
		PartnerRef: "ch_" + awsid.New(""), Token: token,
	}
}

func (b *InMemoryBackend) capturePaymentIntent(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	b.mu.Lock("CapturePaymentIntent")
	defer b.mu.Unlock()

	pi, err := b.intentOf(ctx, in)
	if err != nil {
		return nil, 0, err
	}

	token := strOf(in, keyClientToken)

	if token != "" {
		for _, c := range pi.Captures {
			if c.Token == token {
				return doc{keyCapture: c.toDoc(), keyPaymentIntent: pi.toDoc()}, 0, nil
			}
		}
	}

	if pi.Status != intentAuthorized && pi.Status != intentPartial {
		return nil, 0, restroute.Conflict(
			"payment intent is %s; only an AUTHORIZED or PARTIALLY_CAPTURED intent can be captured",
			pi.Status,
		)
	}

	amount, err := captureAmountOf(pi, objOf(in, "captureAmount"))
	if err != nil {
		return nil, 0, err
	}

	now := b.nowT()
	c := b.newCapture(*amount, token, now)
	pi.Captures = append(pi.Captures, c)

	total := new(big.Rat).Set(amount.rat())
	if pi.Captured != nil {
		total.Add(total, pi.Captured.rat())
	}

	pi.Captured = formatMoney(total, amount.Currency)

	pi.Status = intentPartial
	if total.Cmp(pi.Authorized.rat()) == 0 {
		pi.Status = intentCaptured
	}

	pi.touch(now)

	logger.Load(ctx).InfoContext(ctx, "bedrockagentcore: would capture the payment with the partner",
		"connectorType", pi.ConnectorType, "intent", pi.ID, "amount", amount.Value)

	return doc{keyCapture: c.toDoc(), keyPaymentIntent: pi.toDoc()}, 0, nil
}

func (b *InMemoryBackend) cancelPaymentIntent(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	b.mu.Lock("CancelPaymentIntent")
	defer b.mu.Unlock()

	pi, err := b.intentOf(ctx, in)
	if err != nil {
		return nil, 0, err
	}

	switch pi.Status {
	case intentCancelled:
	case intentCreated, intentInitiated, intentAuthorized, intentSaved:
		pi.Status = intentCancelled
		pi.touch(b.nowT())
	default:
		return nil, 0, restroute.Conflict("payment intent is %s and can no longer be cancelled", pi.Status)
	}

	return doc{keyPaymentIntent: pi.toDoc()}, 0, nil
}

// createBuyerApprovalURL issues a short-lived approval URL for an intent that has not been captured.
// The approval widget is not served, so the URL is local and the buyer cannot confirm through it.
func (b *InMemoryBackend) createBuyerApprovalURL(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	origin := strOf(in, "parentOrigin")
	if !originRE.MatchString(origin) || strings.HasSuffix(origin, "/") {
		return nil, 0, invalid("parentOrigin must be an https origin without a path")
	}

	b.mu.Lock("CreateBuyerApprovalUrl")
	defer b.mu.Unlock()

	pi, err := b.intentOf(ctx, in)
	if err != nil {
		return nil, 0, err
	}

	if pi.Status != intentCreated && pi.Status != intentInitiated {
		return nil, 0, restroute.Conflict(
			"payment intent is %s; buyer approval applies to CREATED and INITIATED intents",
			pi.Status,
		)
	}

	now := b.nowT()
	pi.Approval = approvalProgress
	pi.touch(now)

	return doc{
		"buyerApprovalUrl": "https://bedrock-agentcore." + pi.Region + ".amazonaws.com/payments/buyer-approval/" + awsid.New(
			"ba-",
		),
		"expiresAt":            isoTime(now.Add(approvalURLTTL)),
		keyIntentID:            pi.ID,
		"paymentIntentVersion": pi.Version,
	}, http.StatusCreated, nil
}

// captureAmountOf resolves the requested capture amount; absent means the whole remainder.
func captureAmountOf(pi *PaymentIntent, ca doc) (*Money, error) {
	remaining := pi.Authorized.rat()
	if pi.Captured != nil {
		remaining.Sub(remaining, pi.Captured.rat())
	}

	if ca == nil {
		return formatMoney(remaining, pi.Authorized.Currency), nil
	}

	r, cur, err := parseMoney(ca, "captureAmount")
	if err != nil {
		return nil, err
	}

	if cur != pi.Authorized.Currency || r.Sign() <= 0 || r.Cmp(remaining) > 0 {
		return nil, invalid("captureAmount must be positive, in %s and at most the remaining %s",
			pi.Authorized.Currency, remaining.FloatString(moneyDecimals))
	}

	return formatMoney(r, cur), nil
}
