package quicksight

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awserr"
)

const (
	policyTypeLimitsProfile     = "LIMITS_PROFILE"
	policyTypeCustomPermissions = "CUSTOM_PERMISSIONS"

	principalTypeUser    = "USER"
	principalTypeGroup   = "GROUP"
	principalTypeAccount = "ACCOUNT"

	policyResourceLimitsProfile     = "limits-profile/"
	policyResourceCustomPermissions = "custom-permissions/"
)

func policyAssignmentKey(accountID, policyType, principalArn string) string {
	return accountID + "/" + policyType + "/" + principalArn
}

type storedPolicyAssignment struct {
	UpdatedAt    time.Time `json:"updatedAt"`
	PrincipalArn string    `json:"principalArn"`
	PolicyArn    string    `json:"policyArn"`
	PolicyType   string    `json:"policyType"`
	PolicyName   string    `json:"policyName"`
	Revision     int64     `json:"revision"`
}

// PolicyAssignment is a principal's assignment of one governance policy.
type PolicyAssignment struct {
	UpdatedAt    time.Time
	PrincipalArn string
	PolicyArn    string
	PolicyType   string
	PolicyName   string
	PrincipalTyp string
	Revision     int64
}

// PolicyAssignmentFailure is one failed entry of a batch policy assignment call.
type PolicyAssignmentFailure struct {
	PrincipalArn string
	ErrorCode    string
	ErrorMessage string
}

// PutAssignmentResult is one successful entry of a put call.
type PutAssignmentResult struct {
	PrincipalArn      string
	ReplacedPolicyArn string
	Revision          int64
}

// PolicyAssignmentPut is one requested assignment.
type PolicyAssignmentPut struct {
	Revision          *int64
	PrincipalArn      string
	ExistingPolicyArn string
}

// principalTypeOf derives the principal type from an ARN: a user or group
// resource, or the account itself.
func principalTypeOf(principalArn string) (string, bool) {
	parts := strings.SplitN(principalArn, ":", arnFieldCount)
	if len(parts) != 6 || parts[0] != keyArnLower || parts[5] == "" {
		return "", false
	}

	res := parts[5]

	switch {
	case strings.HasPrefix(res, "user/") || strings.Contains(res, "/user/"):
		return principalTypeUser, true
	case strings.HasPrefix(res, "group/") || strings.Contains(res, "/group/"):
		return principalTypeGroup, true
	case res == "root":
		return principalTypeAccount, true
	}

	return "", false
}

// policyOfLocked resolves a policy ARN to its type and current name.
func (b *InMemoryBackend) policyOfLocked(policyArn string) (string, string, error) {
	parts := strings.SplitN(policyArn, ":", arnFieldCount)
	if len(parts) != 6 || parts[0] != keyArnLower || parts[2] != "quicksight" {
		return "", "", fmt.Errorf("%w: PolicyArn %q is not a QuickSight policy ARN", ErrValidation, policyArn)
	}

	switch res := parts[5]; {
	case strings.HasPrefix(res, policyResourceCustomPermissions):
		cp, ok := b.customPermissions.Get(
			customPermissionsKey(b.accountID, strings.TrimPrefix(res, policyResourceCustomPermissions)),
		)
		if !ok || cp.Arn != policyArn {
			return "", "", fmt.Errorf("%w: policy %s not found", ErrCustomPermissionsNotFound, policyArn)
		}

		return policyTypeCustomPermissions, cp.Name, nil
	case strings.HasPrefix(res, policyResourceLimitsProfile):
		lp, ok := b.limitsProfiles.Get(
			limitsProfileKey(b.accountID, strings.TrimPrefix(res, policyResourceLimitsProfile)),
		)
		if !ok || lp.Arn != policyArn {
			return "", "", fmt.Errorf("%w: policy %s not found", ErrLimitsProfileNotFound, policyArn)
		}

		return policyTypeLimitsProfile, lp.ProfileName, nil
	}

	return "", "", fmt.Errorf("%w: PolicyArn must name a custom permissions profile or a limits profile", ErrValidation)
}

func (b *InMemoryBackend) viewAssignmentLocked(a *storedPolicyAssignment) PolicyAssignment {
	name := a.PolicyName
	if _, live, err := b.policyOfLocked(a.PolicyArn); err == nil {
		name = live
	}

	pt, _ := principalTypeOf(a.PrincipalArn)

	return PolicyAssignment{
		UpdatedAt: a.UpdatedAt, PrincipalArn: a.PrincipalArn, PolicyArn: a.PolicyArn,
		PolicyType: a.PolicyType, PolicyName: name, PrincipalTyp: pt, Revision: a.Revision,
	}
}

// putAssignmentLocked assigns policyArn to one principal. The caller resolved
// the policy already.
func (b *InMemoryBackend) putAssignmentLocked(
	policyArn, policyType, policyName string,
	in PolicyAssignmentPut,
) (PutAssignmentResult, error) {
	if _, ok := principalTypeOf(in.PrincipalArn); !ok {
		return PutAssignmentResult{}, fmt.Errorf("%w: PrincipalArn %q is not a user, group or account ARN",
			ErrValidation, in.PrincipalArn)
	}

	key := policyAssignmentKey(b.accountID, policyType, in.PrincipalArn)
	cur, has := b.policyAssignments.Get(key)

	if in.ExistingPolicyArn != "" && (!has || cur.PolicyArn != in.ExistingPolicyArn) {
		return PutAssignmentResult{}, fmt.Errorf("%w: principal is not currently assigned policy %s",
			ErrStateConflict, in.ExistingPolicyArn)
	}

	if has && cur.PolicyArn != policyArn && in.ExistingPolicyArn == "" {
		return PutAssignmentResult{}, fmt.Errorf(
			"%w: principal already has policy %s; pass it as ExistingPolicyArn to replace it",
			ErrStateConflict,
			cur.PolicyArn,
		)
	}

	if has && in.Revision != nil && *in.Revision != cur.Revision {
		return PutAssignmentResult{}, fmt.Errorf("%w: revision %d is stale (current %d)",
			ErrStateConflict, *in.Revision, cur.Revision)
	}

	res := PutAssignmentResult{PrincipalArn: in.PrincipalArn, Revision: 1}
	if has {
		res.Revision = cur.Revision + 1
		if cur.PolicyArn != policyArn {
			res.ReplacedPolicyArn = cur.PolicyArn
		}
	}

	b.policyAssignments.Put(&storedPolicyAssignment{
		UpdatedAt: time.Now().UTC(), PrincipalArn: in.PrincipalArn, PolicyArn: policyArn,
		PolicyType: policyType, PolicyName: policyName, Revision: res.Revision,
	})

	return res, nil
}

// PutPolicyAssignment assigns a policy to one principal.
func (b *InMemoryBackend) PutPolicyAssignment(policyArn string, in PolicyAssignmentPut) (PutAssignmentResult, error) {
	b.mu.Lock("PutPolicyAssignment")
	defer b.mu.Unlock()

	policyType, name, err := b.policyOfLocked(policyArn)
	if err != nil {
		return PutAssignmentResult{}, err
	}

	return b.putAssignmentLocked(policyArn, policyType, name, in)
}

// BatchPutPolicyAssignments assigns a policy to several principals; each entry succeeds or fails alone.
func (b *InMemoryBackend) BatchPutPolicyAssignments(
	policyArn string,
	entries []PolicyAssignmentPut,
) ([]PutAssignmentResult, []PolicyAssignmentFailure, error) {
	b.mu.Lock("BatchPutPolicyAssignmentByPolicy")
	defer b.mu.Unlock()

	policyType, name, err := b.policyOfLocked(policyArn)
	if err != nil {
		return nil, nil, err
	}

	var (
		ok     []PutAssignmentResult
		failed []PolicyAssignmentFailure
	)

	for _, e := range entries {
		res, perr := b.putAssignmentLocked(policyArn, policyType, name, e)
		if perr != nil {
			failed = append(failed, failureOf(e.PrincipalArn, perr))

			continue
		}

		ok = append(ok, res)
	}

	return ok, failed, nil
}

func isNotFound(err error) bool { return errors.Is(err, awserr.ErrNotFound) }

func isConflict(err error) bool { return errors.Is(err, awserr.ErrConflict) }

func failureOf(principalArn string, err error) PolicyAssignmentFailure {
	code := errValidation

	switch {
	case isNotFound(err):
		code = errResourceNotFound
	case isConflict(err):
		code = errConflictException
	}

	return PolicyAssignmentFailure{PrincipalArn: principalArn, ErrorCode: code, ErrorMessage: errMessage(err)}
}

// GetPolicyAssignment returns the principal's assignment of the given policy type.
func (b *InMemoryBackend) GetPolicyAssignment(policyType, principalArn string) (PolicyAssignment, error) {
	if policyType != policyTypeLimitsProfile && policyType != policyTypeCustomPermissions {
		return PolicyAssignment{}, fmt.Errorf("%w: PolicyType must be %s or %s",
			ErrValidation, policyTypeLimitsProfile, policyTypeCustomPermissions)
	}

	b.mu.RLock("GetPolicyAssignment")
	defer b.mu.RUnlock()

	a, ok := b.policyAssignments.Get(policyAssignmentKey(b.accountID, policyType, principalArn))
	if !ok {
		return PolicyAssignment{}, fmt.Errorf(
			"%w: no %s assignment for %s",
			ErrPolicyAssignmentNotFound,
			policyType,
			principalArn,
		)
	}

	return b.viewAssignmentLocked(a), nil
}

func (b *InMemoryBackend) deleteAssignmentLocked(policyArn, principalArn string, revision *int64) error {
	policyType, err := policyTypeOfArn(policyArn)
	if err != nil {
		return err
	}

	key := policyAssignmentKey(b.accountID, policyType, principalArn)

	cur, ok := b.policyAssignments.Get(key)
	if !ok || cur.PolicyArn != policyArn {
		return fmt.Errorf("%w: %s is not assigned policy %s", ErrPolicyAssignmentNotFound, principalArn, policyArn)
	}

	if revision != nil && *revision != cur.Revision {
		return fmt.Errorf("%w: revision %d is stale (current %d)", ErrStateConflict, *revision, cur.Revision)
	}

	b.policyAssignments.Delete(key)

	return nil
}

// policyTypeOfArn reads the policy type from the ARN without requiring the
// policy to still exist, so assignments of a deleted policy can be removed.
func policyTypeOfArn(policyArn string) (string, error) {
	parts := strings.SplitN(policyArn, ":", arnFieldCount)
	if len(parts) == 6 && parts[0] == "arn" && parts[2] == "quicksight" {
		switch res := parts[5]; {
		case strings.HasPrefix(res, policyResourceCustomPermissions):
			return policyTypeCustomPermissions, nil
		case strings.HasPrefix(res, policyResourceLimitsProfile):
			return policyTypeLimitsProfile, nil
		}
	}

	return "", fmt.Errorf("%w: PolicyArn must name a custom permissions profile or a limits profile", ErrValidation)
}

// DeletePolicyAssignment removes one principal's assignment of a policy.
func (b *InMemoryBackend) DeletePolicyAssignment(policyArn, principalArn string, revision *int64) error {
	b.mu.Lock("DeletePolicyAssignment")
	defer b.mu.Unlock()

	return b.deleteAssignmentLocked(policyArn, principalArn, revision)
}

// BatchDeletePolicyAssignments removes a policy from several principals; each entry succeeds or fails alone.
func (b *InMemoryBackend) BatchDeletePolicyAssignments(
	policyArn string,
	principalArns []string,
) ([]string, []PolicyAssignmentFailure, error) {
	b.mu.Lock("BatchDeletePolicyAssignmentByPolicy")
	defer b.mu.Unlock()

	if _, err := policyTypeOfArn(policyArn); err != nil {
		return nil, nil, err
	}

	var (
		ok     []string
		failed []PolicyAssignmentFailure
	)

	for _, p := range principalArns {
		if err := b.deleteAssignmentLocked(policyArn, p, nil); err != nil {
			failed = append(failed, failureOf(p, err))

			continue
		}

		ok = append(ok, p)
	}

	return ok, failed, nil
}

// ListPrincipalsForPolicy lists the principals a policy is assigned to, ordered by principal ARN.
func (b *InMemoryBackend) ListPrincipalsForPolicy(
	policyArn, principalType string,
	maxResults int32,
	nextToken string,
) ([]PolicyAssignment, string, error) {
	if principalType != "" && principalType != principalTypeUser && principalType != principalTypeGroup &&
		principalType != principalTypeAccount {
		return nil, "", fmt.Errorf("%w: PrincipalType %q is not valid", ErrValidation, principalType)
	}

	b.mu.RLock("ListPrincipalsForPolicy")
	defer b.mu.RUnlock()

	if _, err := policyTypeOfArn(policyArn); err != nil {
		return nil, "", err
	}

	var all []PolicyAssignment

	for _, a := range b.policyAssignments.All() {
		if a.PolicyArn != policyArn {
			continue
		}

		v := b.viewAssignmentLocked(a)
		if principalType == "" || v.PrincipalTyp == principalType {
			all = append(all, v)
		}
	}

	sort.Slice(all, func(i, j int) bool { return all[i].PrincipalArn < all[j].PrincipalArn })

	page, next := paginateOffset(all, maxResults, nextToken)

	return page, next, nil
}
