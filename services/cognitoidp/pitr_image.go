package cognitoidp

import (
	"bytes"
	"encoding/json/v2"
	"maps"
	"slices"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

// poolImage is the recoverable user data of one user pool: the entities a point-in-time recovery
// restores. As a delta, a nil map value means the entity was removed.
type poolImage struct {
	Users    map[string]*User                          `json:"users,omitempty"`
	Groups   map[string]*Group                         `json:"groups,omitempty"`
	Members  map[string][]string                       `json:"members,omitempty"`
	Passkeys map[string]map[string]*WebAuthnCredential `json:"passkeys,omitempty"`
}

func (img *poolImage) empty() bool {
	return len(img.Users) == 0 && len(img.Groups) == 0 && len(img.Members) == 0 && len(img.Passkeys) == 0
}

func (img *poolImage) copyShallow() *poolImage {
	return &poolImage{
		Users:    maps.Clone(img.Users),
		Groups:   maps.Clone(img.Groups),
		Members:  maps.Clone(img.Members),
		Passkeys: maps.Clone(img.Passkeys),
	}
}

// apply folds the changes in ch into img. Entity values are immutable once stored, so maps are
// updated but the values they point at are shared.
func (img *poolImage) apply(ch *poolImage) {
	applyChanges(&img.Users, ch.Users, func(u *User) bool { return u == nil })
	applyChanges(&img.Groups, ch.Groups, func(g *Group) bool { return g == nil })
	applyChanges(&img.Members, ch.Members, func(m []string) bool { return m == nil })
	applyChanges(&img.Passkeys, ch.Passkeys, func(m map[string]*WebAuthnCredential) bool { return m == nil })
}

func applyChanges[V any](dst *map[string]V, ch map[string]V, removed func(V) bool) {
	if len(ch) == 0 {
		return
	}

	if *dst == nil {
		*dst = make(map[string]V, len(ch))
	}

	for k, v := range ch {
		if removed(v) {
			delete(*dst, k)

			continue
		}

		(*dst)[k] = v
	}
}

func cloneUser(u *User) *User {
	cp := *u
	cp.Attributes = maps.Clone(u.Attributes)
	cp.PasswordHistory = slices.Clone(u.PasswordHistory)
	cp.UserMFASettingList = slices.Clone(u.UserMFASettingList)
	cp.MFAOptions = slices.Clone(u.MFAOptions)
	cp.LinkedProviders = slices.Clone(u.LinkedProviders)

	return &cp
}

// userEqual reports whether a and b hold the same user data; nil and empty collections are equal.
// A field added to User must be compared here (TestUserEqualCoversEveryField).
func userEqual(a, b *User) bool {
	return userTimesEqual(a, b) && userStringsEqual(a, b) && userCollectionsEqual(a, b) &&
		a.Enabled == b.Enabled && a.TOTPVerified == b.TOTPVerified
}

func userTimesEqual(a, b *User) bool {
	return a.CreatedAt.Equal(b.CreatedAt) &&
		a.UpdatedAt.Equal(b.UpdatedAt) &&
		a.ConfirmCodeExpiresAt.Equal(b.ConfirmCodeExpiresAt) &&
		a.LastAuthTime.Equal(b.LastAuthTime) &&
		a.TempPasswordIssuedAt.Equal(b.TempPasswordIssuedAt)
}

func userStringsEqual(a, b *User) bool {
	return a.UserPoolID == b.UserPoolID &&
		a.Sub == b.Sub &&
		a.Username == b.Username &&
		a.PasswordHash == b.PasswordHash &&
		a.TemporaryPassword == b.TemporaryPassword &&
		a.Status == b.Status &&
		a.ConfirmCode == b.ConfirmCode &&
		a.PreferredMfaSetting == b.PreferredMfaSetting &&
		a.TOTPSecret == b.TOTPSecret &&
		a.SRPSalt == b.SRPSalt &&
		a.SRPVerifier == b.SRPVerifier
}

func userCollectionsEqual(a, b *User) bool {
	return maps.Equal(a.Attributes, b.Attributes) &&
		slices.Equal(a.PasswordHistory, b.PasswordHistory) &&
		slices.Equal(a.UserMFASettingList, b.UserMFASettingList) &&
		slices.Equal(a.MFAOptions, b.MFAOptions) &&
		slices.Equal(a.LinkedProviders, b.LinkedProviders)
}

func mfaEqual(a, b *User) bool {
	return a.PreferredMfaSetting == b.PreferredMfaSetting &&
		a.TOTPSecret == b.TOTPSecret &&
		a.TOTPVerified == b.TOTPVerified &&
		slices.Equal(a.UserMFASettingList, b.UserMFASettingList) &&
		slices.Equal(a.MFAOptions, b.MFAOptions)
}

func hasMFA(u *User) bool {
	return u != nil && (u.PreferredMfaSetting != "" || u.TOTPSecret != "" || u.TOTPVerified ||
		len(u.UserMFASettingList) > 0 || len(u.MFAOptions) > 0)
}

// userEqualIgnoringMFA compares everything but the MFA settings, which the preview counts as their own entity.
func userEqualIgnoringMFA(a, b *User) bool {
	x, y := *a, *b
	x.PreferredMfaSetting, y.PreferredMfaSetting = "", ""
	x.TOTPSecret, y.TOTPSecret = "", ""
	x.TOTPVerified, y.TOTPVerified = false, false
	x.UserMFASettingList, y.UserMFASettingList = nil, nil
	x.MFAOptions, y.MFAOptions = nil, nil

	return userEqual(&x, &y)
}

func groupEqual(a, b *Group) bool {
	return a.CreatedAt.Equal(b.CreatedAt) &&
		a.LastModifiedAt.Equal(b.LastModifiedAt) &&
		a.GroupName == b.GroupName &&
		a.UserPoolID == b.UserPoolID &&
		a.Description == b.Description &&
		a.RoleArn == b.RoleArn &&
		a.Precedence == b.Precedence
}

func passkeyBytes(c *WebAuthnCredential) []byte {
	raw, err := json.Marshal(c, jsonx.V1())
	if err != nil {
		return nil
	}

	return raw
}

func passkeyEqual(a, b *WebAuthnCredential) bool {
	return bytes.Equal(passkeyBytes(a), passkeyBytes(b))
}

func passkeysEqual(a, b map[string]*WebAuthnCredential) bool {
	return maps.EqualFunc(a, b, passkeyEqual)
}

// clonePasskey deep-copies through JSON so the stored credential never aliases live key material.
func clonePasskey(c *WebAuthnCredential) *WebAuthnCredential {
	var cp WebAuthnCredential

	if err := json.Unmarshal(passkeyBytes(c), &cp, jsonx.V1()); err != nil {
		return nil
	}

	return &cp
}

func clonePasskeys(m map[string]*WebAuthnCredential) map[string]*WebAuthnCredential {
	if len(m) == 0 {
		return nil
	}

	out := make(map[string]*WebAuthnCredential, len(m))

	for id, c := range m {
		if cp := clonePasskey(c); cp != nil {
			out[id] = cp
		}
	}

	return out
}

func sortedMembers(set map[string]struct{}) []string {
	if len(set) == 0 {
		return nil
	}

	return slices.Sorted(maps.Keys(set))
}

func membersMatch(set map[string]struct{}, sorted []string) bool {
	if len(set) != len(sorted) {
		return false
	}

	for _, name := range sorted {
		if _, ok := set[name]; !ok {
			return false
		}
	}

	return true
}

// diffPoolLocked returns what changed in poolID's live user data relative to cur, or nil.
// Caller holds b.mu.
func (b *InMemoryBackend) diffPoolLocked(poolID string, cur *poolImage) *poolImage {
	ch := &poolImage{}

	b.diffUsersLocked(poolID, cur, ch)
	b.diffGroupsLocked(poolID, cur, ch)
	diffMembers(b.groupMembers[poolID], cur, ch)
	b.diffPasskeysLocked(poolID, cur, ch)

	if ch.empty() {
		return nil
	}

	return ch
}

func (b *InMemoryBackend) diffUsersLocked(poolID string, cur, ch *poolImage) {
	live := b.usersByPool.Get(poolID)
	matched := 0

	for _, u := range live {
		prev, ok := cur.Users[u.Username]
		if ok {
			matched++
		}

		if ok && userEqual(prev, u) {
			continue
		}

		if ch.Users == nil {
			ch.Users = make(map[string]*User)
		}

		ch.Users[u.Username] = cloneUser(u)
	}

	if matched == len(cur.Users) {
		return
	}

	present := make(map[string]struct{}, len(live))
	for _, u := range live {
		present[u.Username] = struct{}{}
	}

	for name := range cur.Users {
		if _, ok := present[name]; ok {
			continue
		}

		if ch.Users == nil {
			ch.Users = make(map[string]*User)
		}

		ch.Users[name] = nil
	}
}

func (b *InMemoryBackend) diffGroupsLocked(poolID string, cur, ch *poolImage) {
	live := b.groupsByPool.Get(poolID)
	matched := 0

	for _, g := range live {
		prev, ok := cur.Groups[g.GroupName]
		if ok {
			matched++
		}

		if ok && groupEqual(prev, g) {
			continue
		}

		if ch.Groups == nil {
			ch.Groups = make(map[string]*Group)
		}

		cp := *g
		ch.Groups[g.GroupName] = &cp
	}

	if matched == len(cur.Groups) {
		return
	}

	present := make(map[string]struct{}, len(live))
	for _, g := range live {
		present[g.GroupName] = struct{}{}
	}

	for name := range cur.Groups {
		if _, ok := present[name]; ok {
			continue
		}

		if ch.Groups == nil {
			ch.Groups = make(map[string]*Group)
		}

		ch.Groups[name] = nil
	}
}

func diffMembers(live map[string]map[string]struct{}, cur, ch *poolImage) {
	for group, set := range live {
		if len(set) == 0 || membersMatch(set, cur.Members[group]) {
			continue
		}

		if ch.Members == nil {
			ch.Members = make(map[string][]string)
		}

		ch.Members[group] = sortedMembers(set)
	}

	for group := range cur.Members {
		if len(live[group]) > 0 {
			continue
		}

		if ch.Members == nil {
			ch.Members = make(map[string][]string)
		}

		ch.Members[group] = nil
	}
}

func (b *InMemoryBackend) diffPasskeysLocked(poolID string, cur, ch *poolImage) {
	if len(b.webauthnCredentials) == 0 && len(cur.Passkeys) == 0 {
		return
	}

	prefix := poolID + ":"
	seen := make(map[string]struct{})

	for key, creds := range b.webauthnCredentials {
		name, ok := strings.CutPrefix(key, prefix)
		if !ok || len(creds) == 0 {
			continue
		}

		seen[name] = struct{}{}

		if passkeysEqual(cur.Passkeys[name], creds) {
			continue
		}

		if ch.Passkeys == nil {
			ch.Passkeys = make(map[string]map[string]*WebAuthnCredential)
		}

		ch.Passkeys[name] = clonePasskeys(creds)
	}

	for name := range cur.Passkeys {
		if _, ok := seen[name]; ok {
			continue
		}

		if ch.Passkeys == nil {
			ch.Passkeys = make(map[string]map[string]*WebAuthnCredential)
		}

		ch.Passkeys[name] = nil
	}
}

// entity names of RestorePreviewType.Entity.
const (
	previewEntityUsers    = "Users"
	previewEntityGroups   = "Groups"
	previewEntityUserMFAs = "User MFAs"
	previewEntityPasskeys = "Passkeys"
)

// previewCounts returns how many entities of each type restoring target over cur creates, updates and deletes.
func previewCounts(target, cur *poolImage) []restorePreview {
	return []restorePreview{
		countUsers(target, cur),
		countGroups(target, cur),
		countUserMFAs(target, cur),
		countPasskeys(target, cur),
	}
}

func countUsers(target, cur *poolImage) restorePreview {
	p := restorePreview{Entity: previewEntityUsers}

	for name, t := range target.Users {
		c, ok := cur.Users[name]

		switch {
		case !ok:
			p.Create++
		case !userEqualIgnoringMFA(t, c):
			p.Update++
		}
	}

	for name := range cur.Users {
		if _, ok := target.Users[name]; !ok {
			p.Delete++
		}
	}

	return p
}

func countGroups(target, cur *poolImage) restorePreview {
	p := restorePreview{Entity: previewEntityGroups}

	for name, t := range target.Groups {
		c, ok := cur.Groups[name]

		switch {
		case !ok:
			p.Create++
		case !groupEqual(t, c) || !slices.Equal(target.Members[name], cur.Members[name]):
			p.Update++
		}
	}

	for name := range cur.Groups {
		if _, ok := target.Groups[name]; !ok {
			p.Delete++
		}
	}

	return p
}

func countUserMFAs(target, cur *poolImage) restorePreview {
	p := restorePreview{Entity: previewEntityUserMFAs}

	for name, t := range target.Users {
		c := cur.Users[name]

		switch {
		case !hasMFA(t):
		case !hasMFA(c):
			p.Create++
		case !mfaEqual(t, c):
			p.Update++
		}
	}

	for name, c := range cur.Users {
		if hasMFA(c) && !hasMFA(target.Users[name]) {
			p.Delete++
		}
	}

	return p
}

func countPasskeys(target, cur *poolImage) restorePreview {
	p := restorePreview{Entity: previewEntityPasskeys}

	for name, creds := range target.Passkeys {
		for id, t := range creds {
			c, ok := cur.Passkeys[name][id]

			switch {
			case !ok:
				p.Create++
			case !passkeyEqual(t, c):
				p.Update++
			}
		}
	}

	for name, creds := range cur.Passkeys {
		for id := range creds {
			if _, ok := target.Passkeys[name][id]; !ok {
				p.Delete++
			}
		}
	}

	return p
}
