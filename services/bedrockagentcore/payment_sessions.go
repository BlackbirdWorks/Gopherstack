package bedrockagentcore

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/restroute"
)

const (
	sessionActive     = "ACTIVE"
	sessionDeleted    = "DELETED"
	minSessionMinutes = 15
	maxSessionMinutes = 480
	keySessionIDField = "paymentSessionId"
	keyPaymentSession = "paymentSession"
	keyMaxSpend       = "maxSpendAmount"
)

// PaymentSession bounds how much an agent may spend for a stretch of time.
type PaymentSession struct {
	Created   time.Time `json:"created"`
	Updated   time.Time `json:"updated"`
	Limits    *Money    `json:"limits,omitempty"`
	Available *Money    `json:"available,omitempty"`
	Account   string    `json:"account"`
	Region    string    `json:"region"`
	Manager   string    `json:"manager"`
	ID        string    `json:"id"`
	UserID    string    `json:"userId,omitempty"`
	Token     string    `json:"clientToken,omitempty"`
	Status    string    `json:"status"`
	Minutes   int       `json:"minutes"`
}

func paymentSessionKey(account, region, manager, id string) string {
	return account + "|" + region + "|" + manager + "|" + id
}

func (s *PaymentSession) expired(now time.Time) bool {
	return !now.Before(s.Created.Add(time.Duration(s.Minutes) * time.Minute))
}

func (s *PaymentSession) summaryDoc() doc {
	d := doc{
		keySessionIDField: s.ID, keyPaymentManager: s.Manager, "expiryTimeInMinutes": s.Minutes,
		keyCreatedAt: isoTime(s.Created), keyUpdatedAt: isoTime(s.Updated),
	}

	if s.UserID != "" {
		d[keyUserID] = s.UserID
	}

	return d
}

func (s *PaymentSession) toDoc() doc {
	d := s.summaryDoc()

	if s.Limits != nil {
		d["limits"] = doc{keyMaxSpend: doc{keyValue: s.Limits.Value, keyCurrency: s.Limits.Currency}}
		d["availableLimits"] = doc{
			"availableSpendAmount": doc{keyValue: s.Available.Value, keyCurrency: s.Available.Currency},
			keyUpdatedAt:           isoTime(s.Updated),
		}
	}

	return d
}

func sessionLimitOf(in doc) (Money, bool, error) {
	limits := objOf(in, "limits")
	if limits == nil {
		return Money{}, false, nil
	}

	amt := objOf(limits, keyMaxSpend)
	if amt == nil {
		return Money{}, false, invalid("limits.maxSpendAmount is required when limits is set")
	}

	r, cur, err := parseMoney(amt, "limits.maxSpendAmount")
	if err != nil {
		return Money{}, false, err
	}

	if cur != "USD" {
		return Money{}, false, invalid("limits.maxSpendAmount.currency must be USD")
	}

	return *formatMoney(r, cur), true, nil
}

func (b *InMemoryBackend) managerOf(sc Scope, manager string) error {
	c := b.ctl()
	if c == nil {
		return internal("the control plane is not wired")
	}

	switch err := c.PaymentManager(sc, manager); {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return notFound("payment manager %q not found", manager)
	case errors.Is(err, ErrNotReady):
		return restroute.Conflict("payment manager is not ready")
	default:
		return internal("payment manager lookup failed")
	}
}

func (b *InMemoryBackend) createPaymentSession(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	manager, minutes := strOf(in, keyPaymentManager), intOf(in, "expiryTimeInMinutes")
	if manager == "" {
		return nil, 0, invalid("paymentManagerArn is required")
	}

	if minutes < minSessionMinutes || minutes > maxSessionMinutes {
		return nil, 0, invalid("expiryTimeInMinutes must be between %d and %d", minSessionMinutes, maxSessionMinutes)
	}

	limit, hasLimit, err := sessionLimitOf(in)
	if err != nil {
		return nil, 0, err
	}

	sc := b.scopeOf(ctx)
	if err = b.managerOf(sc, manager); err != nil {
		return nil, 0, err
	}

	b.mu.Lock("CreatePaymentSession")
	defer b.mu.Unlock()

	now := b.nowT()

	if token := strOf(in, keyClientToken); token != "" {
		for _, s := range b.paymentSessions.All() {
			if s.Account == sc.Account && s.Region == sc.Region && s.Manager == manager && s.Token == token {
				return doc{keyPaymentSession: s.toDoc()}, http.StatusCreated, nil
			}
		}
	}

	s := &PaymentSession{
		Created: now, Updated: now, Account: sc.Account, Region: sc.Region, Manager: manager,
		ID: awsid.New("payment-session-"), UserID: paymentCallerOf(ctx).UserID, Token: strOf(in, keyClientToken),
		Status: sessionActive, Minutes: minutes,
	}
	if hasLimit {
		capped, avail := limit, limit
		s.Limits, s.Available = &capped, &avail
	}

	b.paymentSessions.Put(s)

	return doc{keyPaymentSession: s.toDoc()}, http.StatusCreated, nil
}

func (b *InMemoryBackend) sessionOf(ctx context.Context, in doc) (*PaymentSession, error) {
	sc, manager, id := b.scopeOf(ctx), strOf(in, keyPaymentManager), strOf(in, keySessionIDField)
	if manager == "" || id == "" {
		return nil, invalid("paymentManagerArn and paymentSessionId are required")
	}

	s, ok := b.paymentSessions.Get(paymentSessionKey(sc.Account, sc.Region, manager, id))
	if !ok || s.Status == sessionDeleted || s.expired(b.nowT()) ||
		(paymentCallerOf(ctx).UserID != "" && s.UserID != paymentCallerOf(ctx).UserID) {
		return nil, notFound("payment session %q not found", id)
	}

	return s, nil
}

func (b *InMemoryBackend) getPaymentSession(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	b.mu.RLock("GetPaymentSession")
	defer b.mu.RUnlock()

	s, err := b.sessionOf(ctx, in)
	if err != nil {
		return nil, 0, err
	}

	return doc{keyPaymentSession: s.toDoc()}, 0, nil
}

func (b *InMemoryBackend) listPaymentSessions(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	manager := strOf(in, keyPaymentManager)
	if manager == "" {
		return nil, 0, invalid("paymentManagerArn is required")
	}

	sc, user, now := b.scopeOf(ctx), paymentCallerOf(ctx).UserID, b.nowT()

	b.mu.RLock("ListPaymentSessions")
	defer b.mu.RUnlock()

	var all []*PaymentSession

	for _, s := range b.paymentSessions.All() {
		if s.Account == sc.Account && s.Region == sc.Region && s.Manager == manager &&
			s.Status != sessionDeleted && !s.expired(now) && (user == "" || s.UserID == user) {
			all = append(all, s)
		}
	}

	slices.SortFunc(all, func(x, y *PaymentSession) int {
		return cmp.Or(x.Created.Compare(y.Created), cmp.Compare(x.ID, y.ID))
	})

	pg, err := restroute.Paginate(all, strOf(in, "nextToken"), intOf(in, "maxResults"), defaultPageSize, maxPageSize)
	if err != nil {
		return nil, 0, err
	}

	items := make([]doc, 0, len(pg.Data))
	for _, s := range pg.Data {
		items = append(items, s.summaryDoc())
	}

	return pageBody("paymentSessions", items, pg.Next), 0, nil
}

func (b *InMemoryBackend) deletePaymentSession(ctx context.Context, req *restroute.Request) (any, int, error) {
	in, err := decodeDoc(req)
	if err != nil {
		return nil, 0, err
	}

	b.mu.Lock("DeletePaymentSession")
	defer b.mu.Unlock()

	s, err := b.sessionOf(ctx, in)
	if err != nil {
		return nil, 0, err
	}

	s.Status = sessionDeleted
	s.Updated = b.nowT()

	return doc{keyStatus: s.Status}, 0, nil
}
