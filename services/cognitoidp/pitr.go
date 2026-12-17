package cognitoidp

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

// RestoreStatusType values.
const (
	restoreStatusGenerating = "PREVIEW_GENERATING"
	restoreStatusGenerated  = "PREVIEW_GENERATED"
	restoreStatusCancelled  = "PREVIEW_CANCELLED"
	restoreStatusFailed     = "PREVIEW_GENERATION_FAILED"
	restoreStatusExpired    = "PREVIEW_EXPIRED"
	restoreStatusRestoring  = "RESTORING"
	restoreStatusCompleted  = "RESTORE_COMPLETED"
)

const (
	pitrMinAge                = 15 * time.Minute
	pitrPreviewDelay          = 2 * time.Second
	pitrRestoreDuration       = 2 * time.Second
	pitrPreviewTTL            = 24 * time.Hour
	pitrDay                   = 24 * time.Hour
	pitrMonth                 = 30 * pitrDay
	pitrActivePerAccount      = 5
	pitrPreviewsPerPoolDay    = 3
	pitrPreviewsPerAccountDay = 10
	pitrPreviewsPerPoolMonth  = 10
	pitrMaxRecords            = 2048
	restoreIDLen              = 32
)

func (r *Restoration) pausesWrites() bool {
	switch r.Status {
	case restoreStatusGenerating, restoreStatusGenerated, restoreStatusRestoring:
		return true
	default:
		return false
	}
}

func (s *pitrState) recount() {
	n := int32(0)

	for _, r := range s.restorations {
		if r.pausesWrites() {
			n++
		}
	}

	s.active.Store(n)
}

func (s *pitrState) writesPaused(poolID string) bool {
	for _, r := range s.restorations {
		if r.UserPoolID == poolID && r.pausesWrites() {
			return true
		}
	}

	return false
}

// advance moves recoveries through the states that change with time. Caller holds b.mu in write mode.
func (s *pitrState) advance(b *InMemoryBackend) {
	now := b.now()

	for _, r := range s.restorations {
		switch r.Status {
		case restoreStatusGenerating, restoreStatusGenerated:
			if !now.Before(r.InitiatedAt.Add(pitrPreviewTTL)) {
				r.Status = restoreStatusExpired
				r.Image = nil

				continue
			}

			if r.Status == restoreStatusGenerating && !now.Before(r.PreviewReadyAt) {
				s.generatePreview(r)
			}
		case restoreStatusRestoring:
			if !now.Before(r.RestoringUntil) {
				r.Status = restoreStatusCompleted
			}
		}
	}

	s.recount()
}

func (s *pitrState) generatePreview(r *Restoration) {
	h := s.histories[r.UserPoolID]
	if h == nil || h.cur == nil || r.Image == nil {
		r.Status = restoreStatusFailed
		r.Image = nil

		return
	}

	r.Preview = previewCounts(r.Image, h.cur)
	r.Status = restoreStatusGenerated
}

// pruneRestorations drops finished records past the quota look-back and caps the record count.
func (s *pitrState) pruneRestorations(now time.Time) {
	for id, r := range s.restorations {
		if !r.pausesWrites() && now.Sub(r.InitiatedAt) > pitrMonth {
			delete(s.restorations, id)
		}
	}

	if len(s.restorations) <= pitrMaxRecords {
		return
	}

	finished := make([]*Restoration, 0, len(s.restorations))

	for _, r := range s.restorations {
		if !r.pausesWrites() {
			finished = append(finished, r)
		}
	}

	slices.SortFunc(finished, func(a, c *Restoration) int { return a.InitiatedAt.Compare(c.InitiatedAt) })

	for _, r := range finished {
		if len(s.restorations) <= pitrMaxRecords {
			return
		}

		delete(s.restorations, r.RestoreID)
	}
}

func (b *InMemoryBackend) poolReplicationCompleteLocked(poolID string) bool {
	for _, rep := range b.userPoolReplicasByPool.Get(poolID) {
		if rep.Status != replicaStatusActive {
			return false
		}
	}

	return true
}

func (b *InMemoryBackend) importJobInProgressLocked(poolID string) bool {
	for _, job := range b.userImportJobsByPool.Get(poolID) {
		if job.Status == userImportJobStatusInProgress || job.Status == userImportJobStatusPending {
			return true
		}
	}

	return false
}

type previewTally struct{ active, poolDay, accountDay, poolMonth int }

// tally counts recoveries against the quota windows and rejects a pool that already has an active or
// recently completed recovery.
func (s *pitrState) tally(poolID string, now time.Time) (previewTally, error) {
	var t previewTally

	for _, r := range s.restorations {
		inPool := r.UserPoolID == poolID
		age := now.Sub(r.InitiatedAt)

		if r.pausesWrites() {
			t.active++

			if inPool {
				return t, fmt.Errorf("%w: user pool %q already has an active recovery", ErrLimitExceeded, poolID)
			}
		}

		if inPool && (r.Status == restoreStatusRestoring || r.Status == restoreStatusCompleted) &&
			now.Sub(r.StartedAt) < pitrDay {
			return t, fmt.Errorf("%w: user pool %q completed a recovery in the last 24 hours", ErrLimitExceeded, poolID)
		}

		if age < pitrDay {
			t.accountDay++

			if inPool {
				t.poolDay++
			}
		}

		if inPool && age < pitrMonth {
			t.poolMonth++
		}
	}

	return t, nil
}

func (s *pitrState) checkQuotasLocked(poolID string, now time.Time) error {
	t, err := s.tally(poolID, now)
	if err != nil {
		return err
	}

	switch {
	case t.active >= pitrActivePerAccount:
		return fmt.Errorf(
			"%w: at most %d recoveries can be active in an account",
			ErrLimitExceeded,
			pitrActivePerAccount,
		)
	case t.poolDay >= pitrPreviewsPerPoolDay:
		return fmt.Errorf("%w: at most %d recovery previews per user pool every 24 hours",
			ErrLimitExceeded, pitrPreviewsPerPoolDay)
	case t.accountDay >= pitrPreviewsPerAccountDay:
		return fmt.Errorf("%w: at most %d recovery previews per account every 24 hours",
			ErrLimitExceeded, pitrPreviewsPerAccountDay)
	case t.poolMonth >= pitrPreviewsPerPoolMonth:
		return fmt.Errorf("%w: at most %d recovery previews per user pool every 30 days",
			ErrLimitExceeded, pitrPreviewsPerPoolMonth)
	}

	return nil
}

func (b *InMemoryBackend) checkRecoveryPointLocked(p *UserPool, h *poolHistory, at, now time.Time) error {
	switch {
	case now.Sub(at) < pitrMinAge:
		return fmt.Errorf("%w: RestoreTimestamp must be at least 15 minutes in the past", ErrInvalidParameter)
	case at.Before(p.CreatedAt):
		return fmt.Errorf(
			"%w: RestoreTimestamp is earlier than the creation of user pool %q",
			ErrInvalidParameter,
			p.ID,
		)
	case now.Sub(at) > tierRetention(poolTier(p)):
		return fmt.Errorf("%w: RestoreTimestamp is outside the recovery period of the %s feature plan",
			ErrInvalidParameter, poolTier(p))
	case !h.tierCovers(at, now):
		return fmt.Errorf("%w: user pool %q was not on a feature plan that supports recovery to RestoreTimestamp",
			ErrFeatureUnavailableInTier, p.ID)
	case at.Before(h.BaseAt):
		return fmt.Errorf("%w: RestoreTimestamp is earlier than the retained user data history", ErrInvalidParameter)
	}

	return nil
}

// InitiatePointInTimeRecovery pauses writes to the pool and starts generating a recovery preview for at.
func (b *InMemoryBackend) InitiatePointInTimeRecovery(poolID string, at time.Time) (*Restoration, error) {
	b.mu.Lock("InitiatePointInTimeRecovery")
	defer b.mu.Unlock()

	p, ok := b.pools.Get(poolID)
	if !ok {
		return nil, fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, poolID)
	}

	if tierRetention(poolTier(p)) == 0 {
		return nil, fmt.Errorf("%w: point-in-time recovery requires the Essentials or Plus feature plan",
			ErrFeatureUnavailableInTier)
	}

	s := b.pitr
	now := b.now()

	h := s.histories[poolID]
	if h == nil || h.cur == nil {
		return nil, fmt.Errorf("%w: user pool %q does not support point-in-time recovery", ErrInvalidParameter, poolID)
	}

	if !b.poolReplicationCompleteLocked(poolID) {
		return nil, fmt.Errorf("%w: replication of user pool %q is not complete", ErrInvalidParameter, poolID)
	}

	if err := b.checkRecoveryPointLocked(p, h, at, now); err != nil {
		return nil, err
	}

	if b.importJobInProgressLocked(poolID) {
		return nil, fmt.Errorf("%w: a user import job is in progress in user pool %q", ErrInvalidParameter, poolID)
	}

	if err := s.checkQuotasLocked(poolID, now); err != nil {
		return nil, err
	}

	img, _ := h.imageAt(at)
	r := &Restoration{
		RestoreID:        awsid.NewN("", restoreIDLen),
		UserPoolID:       poolID,
		Status:           restoreStatusGenerating,
		InitiatedAt:      now,
		RestoreTimestamp: at,
		PreviewReadyAt:   now.Add(pitrPreviewDelay),
		Image:            img,
	}
	s.restorations[r.RestoreID] = r
	s.recount()

	return cloneRestoration(r), nil
}

func cloneRestoration(r *Restoration) *Restoration {
	cp := *r
	cp.Image = nil
	cp.Preview = slices.Clone(r.Preview)

	return &cp
}

func (b *InMemoryBackend) restorationLocked(poolID, restoreID string) (*Restoration, error) {
	if _, ok := b.pools.Get(poolID); !ok {
		return nil, fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, poolID)
	}

	r, ok := b.pitr.restorations[restoreID]
	if !ok || r.UserPoolID != poolID {
		return nil, fmt.Errorf("%w: recovery %q not found in user pool %q", ErrRestorationNotFound, restoreID, poolID)
	}

	return r, nil
}

// DescribePointInTimeRecovery returns a recovery with its current status and preview.
func (b *InMemoryBackend) DescribePointInTimeRecovery(poolID, restoreID string) (*Restoration, error) {
	b.mu.Lock("DescribePointInTimeRecovery")
	defer b.mu.Unlock()

	r, err := b.restorationLocked(poolID, restoreID)
	if err != nil {
		return nil, err
	}

	return cloneRestoration(r), nil
}

// StartPointInTimeRecovery applies a recovery whose preview is ready; writes stay paused until it completes.
func (b *InMemoryBackend) StartPointInTimeRecovery(poolID, restoreID string) (*Restoration, error) {
	b.mu.Lock("StartPointInTimeRecovery")
	defer b.mu.Unlock()

	r, err := b.restorationLocked(poolID, restoreID)
	if err != nil {
		return nil, err
	}

	if r.Status != restoreStatusGenerated {
		return nil, fmt.Errorf("%w: recovery %q is %s; only a PREVIEW_GENERATED recovery can be started",
			ErrInvalidParameter, restoreID, r.Status)
	}

	b.applyImageLocked(poolID, r.Image)

	now := b.now()
	r.Image = nil
	r.Status = restoreStatusRestoring
	r.StartedAt = now
	r.RestoringUntil = now.Add(pitrRestoreDuration)
	b.pitr.recount()

	return cloneRestoration(r), nil
}

// CancelPointInTimeRecovery discards a recovery that has not been started and resumes writes.
func (b *InMemoryBackend) CancelPointInTimeRecovery(poolID, restoreID string) (*Restoration, error) {
	b.mu.Lock("CancelPointInTimeRecovery")
	defer b.mu.Unlock()

	r, err := b.restorationLocked(poolID, restoreID)
	if err != nil {
		return nil, err
	}

	if r.Status != restoreStatusGenerating && r.Status != restoreStatusGenerated {
		return nil, fmt.Errorf(
			"%w: recovery %q is %s and cannot be cancelled",
			ErrInvalidParameter,
			restoreID,
			r.Status,
		)
	}

	r.Image = nil
	r.Status = restoreStatusCancelled
	b.pitr.recount()

	return cloneRestoration(r), nil
}

// ListPointInTimeRecoveries returns a pool's recoveries, newest first.
func (b *InMemoryBackend) ListPointInTimeRecoveries(poolID string) ([]*Restoration, error) {
	b.mu.Lock("ListPointInTimeRecoveries")
	defer b.mu.Unlock()

	if _, ok := b.pools.Get(poolID); !ok {
		return nil, fmt.Errorf("%w: pool %q not found", ErrUserPoolNotFound, poolID)
	}

	var out []*Restoration

	for _, r := range b.pitr.restorations {
		if r.UserPoolID == poolID {
			out = append(out, cloneRestoration(r))
		}
	}

	slices.SortFunc(out, func(a, c *Restoration) int {
		if d := c.InitiatedAt.Compare(a.InitiatedAt); d != 0 {
			return d
		}

		return strings.Compare(a.RestoreID, c.RestoreID)
	})

	return out, nil
}

// applyImageLocked makes the pool's user data match target. Users who changed their password after the
// recovery point keep their current password. Caller holds b.mu in write mode.
func (b *InMemoryBackend) applyImageLocked(poolID string, target *poolImage) {
	for _, u := range slices.Clone(b.usersByPool.Get(poolID)) {
		if _, ok := target.Users[u.Username]; !ok {
			b.deleteUserStateLocked(poolID, u.Username)
		}
	}

	for name, t := range target.Users {
		cp := cloneUser(t)

		if cur, ok := b.users.Get(userKey(poolID, name)); ok {
			if userEqual(cur, cp) {
				continue
			}

			keepCurrentPassword(cp, cur)
		}

		b.users.Put(cp)
	}

	b.applyGroupsLocked(poolID, target)
	b.applyPasskeysLocked(poolID, target)
}

func keepCurrentPassword(restored, cur *User) {
	if cur.PasswordHash == restored.PasswordHash {
		return
	}

	restored.PasswordHash = cur.PasswordHash
	restored.SRPSalt = cur.SRPSalt
	restored.SRPVerifier = cur.SRPVerifier
	restored.PasswordHistory = slices.Clone(cur.PasswordHistory)
	restored.TemporaryPassword = cur.TemporaryPassword
	restored.TempPasswordIssuedAt = cur.TempPasswordIssuedAt

	if restored.Status == UserStatusForceChangePassword && cur.Status == UserStatusConfirmed {
		restored.Status = cur.Status
	}
}

func (b *InMemoryBackend) applyGroupsLocked(poolID string, target *poolImage) {
	for _, g := range slices.Clone(b.groupsByPool.Get(poolID)) {
		if _, ok := target.Groups[g.GroupName]; !ok {
			b.groups.Delete(groupKey(poolID, g.GroupName))
		}
	}

	for _, g := range target.Groups {
		cp := *g
		b.groups.Put(&cp)
	}

	members := make(map[string]map[string]struct{}, len(target.Members))

	for group, names := range target.Members {
		if _, ok := target.Groups[group]; !ok {
			continue
		}

		for _, name := range names {
			if _, ok := b.users.Get(userKey(poolID, name)); !ok {
				continue
			}

			if members[group] == nil {
				members[group] = make(map[string]struct{})
			}

			members[group][name] = struct{}{}
		}
	}

	if len(members) == 0 {
		delete(b.groupMembers, poolID)

		return
	}

	b.groupMembers[poolID] = members
}

func (b *InMemoryBackend) applyPasskeysLocked(poolID string, target *poolImage) {
	prefix := poolID + ":"

	for key := range b.webauthnCredentials {
		if strings.HasPrefix(key, prefix) {
			delete(b.webauthnCredentials, key)
		}
	}

	for name, creds := range target.Passkeys {
		if _, ok := b.users.Get(userKey(poolID, name)); !ok {
			continue
		}

		if cp := clonePasskeys(creds); len(cp) > 0 {
			b.webauthnCredentials[userStateKey(poolID, name)] = cp
		}
	}
}

// recoveryPausedOps are the operations that write user data, which a recovery blocks on its pool.
var recoveryPausedOps = setOf( //nolint:gochecknoglobals // static lookup table
	`SignUp ConfirmSignUp ResendConfirmationCode AdminCreateUser AdminDeleteUser DeleteUser
	AdminConfirmSignUp AdminSetUserPassword AdminResetUserPassword ForgotPassword ConfirmForgotPassword
	ChangePassword UpdateUserAttributes AdminUpdateUserAttributes DeleteUserAttributes
	AdminDeleteUserAttributes VerifyUserAttribute GetUserAttributeVerificationCode AdminEnableUser
	AdminDisableUser CreateGroup UpdateGroup DeleteGroup AdminAddUserToGroup AdminRemoveUserFromGroup
	SetUserMFAPreference AdminSetUserMFAPreference SetUserSettings AdminSetUserSettings
	AssociateSoftwareToken VerifySoftwareToken AdminDeleteSoftwareToken CompleteWebAuthnRegistration
	DeleteWebAuthnCredential AdminLinkProviderForUser AdminDisableProviderForUser CreateUserImportJob
	StartUserImportJob`,
)

// recoveryPausedChallenges are the challenge responses that cannot complete while a recovery is running.
var recoveryPausedChallenges = setOf( //nolint:gochecknoglobals // static lookup table
	"NEW_PASSWORD_REQUIRED MFA_SETUP SOFTWARE_TOKEN_MFA",
)

func setOf(words string) map[string]struct{} {
	out := make(map[string]struct{})

	for w := range strings.FieldsSeq(words) {
		out[w] = struct{}{}
	}

	return out
}

type recoveryGateRequest struct {
	UserPoolID    string `json:"UserPoolId"`
	ClientID      string `json:"ClientId"`
	AccessToken   string `json:"AccessToken"`
	ChallengeName string `json:"ChallengeName"`
}

func recoveryGated(action string, req *recoveryGateRequest) bool {
	switch action {
	case "RespondToAuthChallenge", "AdminRespondToAuthChallenge":
		_, ok := recoveryPausedChallenges[req.ChallengeName]

		return ok
	default:
		_, ok := recoveryPausedOps[action]

		return ok
	}
}

// checkRecoveryWriteGate rejects a write operation on a pool whose point-in-time recovery has paused writes.
func (b *InMemoryBackend) checkRecoveryWriteGate(action string, body []byte) error {
	if b.pitr.active.Load() == 0 {
		return nil
	}

	var req recoveryGateRequest

	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil || !recoveryGated(action, &req) {
		return nil
	}

	b.mu.Lock("RecoveryWriteGate")
	defer b.mu.Unlock()

	poolID := b.gatePoolLocked(&req)
	if poolID == "" || !b.pitr.writesPaused(poolID) {
		return nil
	}

	return errRecoveryPaused(poolID)
}

func errRecoveryPaused(poolID string) error {
	return fmt.Errorf("%w: user pool %q is paused for a point-in-time recovery; write operations are blocked",
		ErrConcurrentModification, poolID)
}

// federatedAttributesUnchanged reports whether a federated sign-in would leave the stored attributes as they are.
func federatedAttributesUnchanged(user *User, mapped map[string]string, identities string) bool {
	for k, v := range mapped {
		if user.Attributes[k] != v {
			return false
		}
	}

	return user.Attributes[attrIdentities] == identities
}

func (b *InMemoryBackend) gatePoolLocked(req *recoveryGateRequest) string {
	switch {
	case req.UserPoolID != "":
		return req.UserPoolID
	case req.ClientID != "":
		if c, ok := b.clients.Get(req.ClientID); ok {
			return c.UserPoolID
		}
	case req.AccessToken != "":
		if u, err := b.findUserByAccessTokenLocked(req.AccessToken); err == nil {
			return u.UserPoolID
		}
	}

	return ""
}
