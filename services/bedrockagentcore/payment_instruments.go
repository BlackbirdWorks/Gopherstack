package bedrockagentcore

import (
	"cmp"
	"context"
	"crypto/rand"
	"net/http"
	"slices"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/restroute"
)

const (
	instrumentActive      = "ACTIVE"
	instrumentDeleted     = "DELETED"
	instrumentWallet      = "EMBEDDED_CRYPTO_WALLET"
	networkEthereum       = "ETHEREUM"
	networkSolana         = "SOLANA"
	keyInstrumentID       = "paymentInstrumentId"
	keyPaymentConnectorID = "paymentConnectorId"
	keyInstrumentDetails  = "paymentInstrumentDetails"
	keyEmbeddedWallet     = "embeddedCryptoWallet"
	keyPaymentInstrument  = "paymentInstrument"
	keyUserID             = "userId"
	base58Alphabet        = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	solanaAddressLen      = 44
	ethereumAddressLen    = 40
)

// PaymentInstrument is a wallet an agent pays from, owned by a payment manager and connector.
type PaymentInstrument struct {
	Created     time.Time `json:"created"`
	Updated     time.Time `json:"updated"`
	Details     doc       `json:"details"`
	Account     string    `json:"account"`
	Region      string    `json:"region"`
	Manager     string    `json:"manager"`
	ID          string    `json:"id"`
	ConnectorID string    `json:"connectorId"`
	UserID      string    `json:"userId,omitempty"`
	Type        string    `json:"type"`
	Status      string    `json:"status"`
	Token       string    `json:"clientToken,omitempty"`
}

func instrumentKey(account, region, manager, id string) string {
	return account + "|" + region + "|" + manager + "|" + id
}

func (pi *PaymentInstrument) toDoc() doc {
	d := doc{
		keyInstrumentID: pi.ID, keyPaymentManager: pi.Manager, keyPaymentConnectorID: pi.ConnectorID,
		"paymentInstrumentType": pi.Type, keyInstrumentDetails: pi.Details, keyStatus: pi.Status,
		keyCreatedAt: isoTime(pi.Created), keyUpdatedAt: isoTime(pi.Updated),
	}

	if pi.UserID != "" {
		d[keyUserID] = pi.UserID
	}

	return d
}

func (pi *PaymentInstrument) summaryDoc() doc {
	d := pi.toDoc()
	delete(d, keyInstrumentDetails)

	return d
}

func walletAddress(network string) string {
	if network == networkEthereum {
		return "0x" + awsid.NewN("", ethereumAddressLen)
	}

	out := make([]byte, solanaAddressLen)
	_, _ = rand.Read(out)

	for i, v := range out {
		out[i] = base58Alphabet[int(v)%len(base58Alphabet)]
	}

	return string(out)
}

func linkedAccountFields(kind string) ([]string, bool) {
	switch kind {
	case "email":
		return []string{"emailAddress"}, true
	case "sms":
		return []string{"phoneNumber"}, true
	case "developerJwt":
		return []string{"kid", "sub"}, true
	case "oAuth2":
		return nil, true
	}

	return nil, false
}

func oauthProviders() []string { return []string{"google", "apple", "x", "telegram", "github"} }

func validateLinkedAccount(la doc) error {
	if len(la) != 1 {
		return invalid("each linked account must set exactly one of email, sms, developerJwt, oAuth2")
	}

	for kind, body := range la {
		fields, ok := linkedAccountFields(kind)
		inner, isObj := body.(map[string]any)

		if !ok || !isObj {
			return invalid("linked account member %q is not valid", kind)
		}

		if kind == "oAuth2" {
			if len(inner) != 1 ||
				!slices.ContainsFunc(oauthProviders(), func(p string) bool { return inner[p] != nil }) {
				return invalid("oAuth2 linked account must set exactly one of %v", oauthProviders())
			}

			continue
		}

		for _, f := range fields {
			if strOf(inner, f) == "" {
				return invalid("linked account %s.%s is required", kind, f)
			}
		}
	}

	return nil
}

func validateWalletDetails(details doc) (doc, error) {
	w := objOf(details, keyEmbeddedWallet)
	if len(details) != 1 || w == nil {
		return nil, invalid("paymentInstrumentDetails must set embeddedCryptoWallet")
	}

	network := strOf(w, "network")
	if network != networkEthereum && network != networkSolana {
		return nil, invalid("embeddedCryptoWallet.network must be ETHEREUM or SOLANA")
	}

	accounts := listOf(w, "linkedAccounts")
	if len(accounts) == 0 {
		return nil, invalid("embeddedCryptoWallet.linkedAccounts needs at least one account")
	}

	for _, a := range accounts {
		m, _ := a.(map[string]any)
		if err := validateLinkedAccount(m); err != nil {
			return nil, err
		}
	}

	out := doc{"network": network, "linkedAccounts": accounts}
	if addr := strOf(w, "walletAddress"); addr != "" {
		out["walletAddress"] = addr
	} else {
		out["walletAddress"] = walletAddress(network)
	}

	if u := strOf(w, "redirectUrl"); u != "" {
		out["redirectUrl"] = u
	}

	return doc{keyEmbeddedWallet: out}, nil
}

func (b *InMemoryBackend) createPaymentInstrument(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	manager, connector := strOf(in, keyPaymentManager), strOf(in, keyPaymentConnectorID)
	if manager == "" || connector == "" {
		return nil, 0, invalid("paymentManagerArn and paymentConnectorId are required")
	}

	if strOf(in, "paymentInstrumentType") != instrumentWallet {
		return nil, 0, invalid("paymentInstrumentType must be %s", instrumentWallet)
	}

	details, err := validateWalletDetails(objOf(in, keyInstrumentDetails))
	if err != nil {
		return nil, 0, err
	}

	sc := b.scopeOf(ctx)

	info, err := b.connectorOf(sc, manager, connector)
	if err != nil {
		return nil, 0, err
	}

	caller := paymentCallerOf(ctx)

	b.mu.Lock("CreatePaymentInstrument")
	defer b.mu.Unlock()

	if token := strOf(in, keyClientToken); token != "" {
		for _, pi := range b.paymentInstruments.All() {
			if pi.Account == sc.Account && pi.Region == sc.Region && pi.Manager == manager && pi.Token == token {
				return doc{keyPaymentInstrument: pi.toDoc()}, http.StatusCreated, nil
			}
		}
	}

	now := b.nowT()
	pi := &PaymentInstrument{
		Created: now, Updated: now, Details: details, Account: sc.Account, Region: sc.Region, Manager: manager,
		ID: awsid.New("payment-instrument-"), ConnectorID: connector, UserID: caller.UserID,
		Type: instrumentWallet, Status: instrumentActive, Token: strOf(in, keyClientToken),
	}
	b.paymentInstruments.Put(pi)

	logger.Load(ctx).InfoContext(ctx, "bedrockagentcore: would create an embedded wallet with the partner",
		"connectorType", info.Type, "instrument", pi.ID)

	return doc{keyPaymentInstrument: pi.toDoc()}, http.StatusCreated, nil
}

func (b *InMemoryBackend) instrumentOf(ctx context.Context, in doc) (*PaymentInstrument, error) {
	sc, manager, id := b.scopeOf(ctx), strOf(in, keyPaymentManager), strOf(in, keyInstrumentID)
	if manager == "" || id == "" {
		return nil, invalid("paymentManagerArn and paymentInstrumentId are required")
	}

	pi, ok := b.paymentInstruments.Get(instrumentKey(sc.Account, sc.Region, manager, id))
	if !ok || pi.Status == instrumentDeleted ||
		(paymentCallerOf(ctx).UserID != "" && pi.UserID != paymentCallerOf(ctx).UserID) ||
		(strOf(in, keyPaymentConnectorID) != "" && pi.ConnectorID != strOf(in, keyPaymentConnectorID)) {
		return nil, notFound("payment instrument %q not found", id)
	}

	return pi, nil
}

func (b *InMemoryBackend) getPaymentInstrument(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	b.mu.RLock("GetPaymentInstrument")
	defer b.mu.RUnlock()

	pi, err := b.instrumentOf(ctx, in)
	if err != nil {
		return nil, 0, err
	}

	return doc{keyPaymentInstrument: pi.toDoc()}, 0, nil
}

func (b *InMemoryBackend) listPaymentInstruments(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	manager := strOf(in, keyPaymentManager)
	if manager == "" {
		return nil, 0, invalid("paymentManagerArn is required")
	}

	sc, user, connector := b.scopeOf(ctx), paymentCallerOf(ctx).UserID, strOf(in, keyPaymentConnectorID)

	b.mu.RLock("ListPaymentInstruments")
	defer b.mu.RUnlock()

	var all []*PaymentInstrument

	for _, pi := range b.paymentInstruments.All() {
		if pi.Account == sc.Account && pi.Region == sc.Region && pi.Manager == manager &&
			pi.Status != instrumentDeleted && (user == "" || pi.UserID == user) &&
			(connector == "" || pi.ConnectorID == connector) {
			all = append(all, pi)
		}
	}

	slices.SortFunc(all, func(x, y *PaymentInstrument) int {
		return cmp.Or(x.Created.Compare(y.Created), cmp.Compare(x.ID, y.ID))
	})

	pg, err := restroute.Paginate(all, strOf(in, "nextToken"), intOf(in, "maxResults"), defaultPageSize, maxPageSize)
	if err != nil {
		return nil, 0, err
	}

	items := make([]doc, 0, len(pg.Data))
	for _, pi := range pg.Data {
		items = append(items, pi.summaryDoc())
	}

	return pageBody("paymentInstruments", items, pg.Next), 0, nil
}

func (b *InMemoryBackend) deletePaymentInstrument(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	if strOf(in, keyPaymentConnectorID) == "" {
		return nil, 0, invalid("paymentConnectorId is required")
	}

	b.mu.Lock("DeletePaymentInstrument")
	defer b.mu.Unlock()

	pi, err := b.instrumentOf(ctx, in)
	if err != nil {
		return nil, 0, err
	}

	pi.Status = instrumentDeleted
	pi.Updated = b.nowT()

	logger.Load(ctx).InfoContext(ctx, "bedrockagentcore: would release the embedded wallet with the partner",
		"instrument", pi.ID)

	return doc{keyStatus: pi.Status}, 0, nil
}
