package signin

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	maxRevokeSessions    = 5
	sessionStatusActive  = "ACTIVE"
	sessionStatusRevoked = "REVOKED"
	clientTypeCLI        = "CLI"
	clientTypeMCP        = "MCP"
	defaultSessionList   = 50
	maxSessionList       = 100
	errCodeNotFound      = "RESOURCE_NOT_FOUND"
)

var iamPrincipalPattern = regexp.MustCompile(`^arn:aws[a-z-]*:iam::(\d{12}):(user|role|root|\*)(/.+)?$`)

// SessionView is a sign-in session as GetSession and ListSessions report it.
type SessionView struct {
	ClientType       string
	PrincipalArn     string
	SessionArn       string
	ClientID         string
	IssuedInRegion   string
	OriginSessionArn string
	Resource         string
	Role             string
	Status           string
	UserAgent        string
	IssuedAt         int64
	LastUsedAt       int64
	ExpiresAt        int64
}

// SessionFilter narrows ListSessions; filters combine with AND.
type SessionFilter struct {
	IssuedAfter  *int64
	IssuedBefore *int64
	ClientID     string
	Status       string
	PrincipalArn string
}

// RevokeFailure is one session BatchRevokeSessions could not revoke.
type RevokeFailure struct {
	SessionArn string
	Code       string
	Message    string
}

func sessionArnOf(s *Session) string {
	return arn.Build("signin", s.Region, s.Account, "session/"+s.SessionID)
}

func roleOf(principal string) string {
	switch {
	case strings.Contains(principal, ":role/"):
		return principal
	case strings.Contains(principal, ":assumed-role/"):
		parts := strings.SplitN(principal, ":assumed-role/", 2) //nolint:mnd // arn prefix and role/session
		name, _, _ := strings.Cut(parts[1], "/")

		return strings.Replace(parts[0], ":sts:", ":iam:", 1) + ":role/" + name
	}

	return ""
}

func clientTypeOf(clientID string) string {
	if strings.Contains(strings.ToLower(clientID), "mcp") {
		return clientTypeMCP
	}

	return clientTypeCLI
}

func sessionStatus(revoked bool) string {
	if revoked {
		return sessionStatusRevoked
	}

	return sessionStatusActive
}

type sessionRecord struct {
	revoke  func()
	account string
	view    SessionView
}

// recordsLocked lists every unexpired session: OAuth sign-in sessions and bearer/access-token sessions.
func (b *InMemoryBackend) recordsLocked() []sessionRecord {
	now := b.now()
	out := []sessionRecord{}

	for _, s := range b.sessions.All() {
		if !now.Before(s.RefreshExpiresAt) {
			continue
		}

		last := s.LastUsedAt
		if last.IsZero() {
			last = s.CreatedAt
		}

		out = append(out, sessionRecord{
			account: s.Account,
			revoke:  func() { s.Revoked = true },
			view: SessionView{
				ExpiresAt: s.RefreshExpiresAt.Unix(), IssuedAt: s.CreatedAt.Unix(), LastUsedAt: last.Unix(),
				PrincipalArn: s.PrincipalArn, SessionArn: sessionArnOf(s), ClientID: s.ClientID,
				ClientType: clientTypeOf(s.ClientID), IssuedInRegion: s.Region, Role: roleOf(s.PrincipalArn),
				Status: sessionStatus(s.Revoked), UserAgent: s.UserAgent,
			},
		})
	}

	for _, t := range b.accessTokens.All() {
		if !now.Before(t.ExpiresAt) {
			continue
		}

		out = append(out, sessionRecord{
			account: t.Account,
			revoke:  func() { t.Revoked = true },
			view: SessionView{
				ExpiresAt:    t.ExpiresAt.Unix(),
				IssuedAt:     t.IssuedAt.Unix(),
				PrincipalArn: t.Subject,
				SessionArn:   t.SessionArn,
				Resource:     t.Audience,
				Role:         roleOf(t.Subject),
				Status:       sessionStatus(t.Revoked),
			},
		})
	}

	return out
}

// targetPrincipal resolves PrincipalArn: empty means the caller; the account wildcard is arn:aws:iam::<acct>:*.
func targetPrincipal(c caller, principal string) (string, bool, error) {
	if principal == "" {
		return c.arn, false, nil
	}

	m := iamPrincipalPattern.FindStringSubmatch(principal)
	if m == nil {
		return "", false, validation("principalArn must be an IAM user, role, root or account wildcard ARN")
	}

	if m[1] != c.account {
		return "", false, accessDenied(oauthInsufficientPerms, statusForbidden,
			"principalArn belongs to a different account")
	}

	return principal, m[2] == "*", nil
}

func (b *InMemoryBackend) authorizedCaller(ctx context.Context) (caller, error) {
	c := b.callerOf(ctx)
	if c.anon {
		return c, accessDenied(oauthInsufficientPerms, statusForbidden, "anonymous callers cannot manage sessions")
	}

	return c, nil
}

func visible(rec sessionRecord, c caller, principal string, wildcard bool) bool {
	return rec.account == c.account && (wildcard || rec.view.PrincipalArn == principal)
}

// GetSession returns one session of the principal; any other session is reported as not found.
func (b *InMemoryBackend) GetSession(ctx context.Context, sessionArn, principal string) (*SessionView, error) {
	if sessionArn == "" {
		return nil, validation("sessionArn is required")
	}

	c, err := b.authorizedCaller(ctx)
	if err != nil {
		return nil, err
	}

	target, wildcard, err := targetPrincipal(c, principal)
	if err != nil {
		return nil, err
	}

	b.mu.RLock("GetSession")
	defer b.mu.RUnlock()

	for _, rec := range b.recordsLocked() {
		if rec.view.SessionArn == sessionArn && visible(rec, c, target, wildcard) {
			v := rec.view

			return &v, nil
		}
	}

	return nil, notFound("session " + sessionArn + " not found")
}

// ListSessions lists the principal's sessions, oldest first.
func (b *InMemoryBackend) ListSessions(
	ctx context.Context, f SessionFilter, token string, maxResults int,
) (page.Page[SessionView], error) {
	if maxResults < 0 || maxResults > maxSessionList {
		return page.Page[SessionView]{}, validation("maxResults must be between 1 and 100")
	}

	if f.Status != "" && f.Status != sessionStatusActive && f.Status != sessionStatusRevoked {
		return page.Page[SessionView]{}, validation("status must be ACTIVE or REVOKED")
	}

	c, err := b.authorizedCaller(ctx)
	if err != nil {
		return page.Page[SessionView]{}, err
	}

	target, wildcard, err := targetPrincipal(c, f.PrincipalArn)
	if err != nil {
		return page.Page[SessionView]{}, err
	}

	if err = page.ValidateToken(token); err != nil {
		return page.Page[SessionView]{}, validation("invalid nextToken")
	}

	b.mu.RLock("ListSessions")
	defer b.mu.RUnlock()

	vals := []SessionView{}

	for _, rec := range b.recordsLocked() {
		if visible(rec, c, target, wildcard) && matchesSessionFilter(rec.view, f) {
			vals = append(vals, rec.view)
		}
	}

	sort.Slice(vals, func(i, j int) bool {
		if vals[i].IssuedAt != vals[j].IssuedAt {
			return vals[i].IssuedAt < vals[j].IssuedAt
		}

		return vals[i].SessionArn < vals[j].SessionArn
	})

	return page.New(vals, token, maxResults, defaultSessionList), nil
}

func matchesSessionFilter(v SessionView, f SessionFilter) bool {
	switch {
	case f.ClientID != "" && v.ClientID != f.ClientID:
		return false
	case f.Status != "" && v.Status != f.Status:
		return false
	case f.IssuedAfter != nil && v.IssuedAt < *f.IssuedAfter:
		return false
	case f.IssuedBefore != nil && v.IssuedAt >= *f.IssuedBefore:
		return false
	}

	return true
}

// BatchRevokeSessions revokes up to five sessions; unknown ones are reported per session.
func (b *InMemoryBackend) BatchRevokeSessions(
	ctx context.Context, sessionArns []string, principal string,
) ([]string, []RevokeFailure, error) {
	if len(sessionArns) == 0 || len(sessionArns) > maxRevokeSessions {
		return nil, nil, validation("sessionArns must hold 1 to 5 ARNs")
	}

	c, err := b.authorizedCaller(ctx)
	if err != nil {
		return nil, nil, err
	}

	target, wildcard, err := targetPrincipal(c, principal)
	if err != nil {
		return nil, nil, err
	}

	b.mu.Lock("BatchRevokeSessions")
	defer b.mu.Unlock()

	recs := b.recordsLocked()
	revoked := []string{}
	failed := []RevokeFailure{}

	for _, sa := range sessionArns {
		idx := -1

		for i, rec := range recs {
			if rec.view.SessionArn == sa && visible(rec, c, target, wildcard) {
				idx = i

				break
			}
		}

		if idx < 0 {
			failed = append(failed, RevokeFailure{
				SessionArn: sa, Code: errCodeNotFound, Message: "session " + sa + " not found",
			})

			continue
		}

		recs[idx].revoke()
		revoked = append(revoked, sa)
	}

	return revoked, failed, nil
}
