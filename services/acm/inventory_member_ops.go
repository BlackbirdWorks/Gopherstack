package acm

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/blackbirdworks/gopherstack/pkgs/regionpeers"
)

var memberCAArnPattern = regexp.MustCompile(`^arn:aws:acm-pca:[a-z0-9-]+:\d{12}:certificate-authority/[\w+=,.@-]+$`)

var memberCertArnPattern = regexp.MustCompile(`^arn:aws:acm:[a-z0-9-]+:\d{12}:certificate/[\w+=,.@-]+$`)

const unauthorized = "Unauthorized"

// MemberTarget is a certificate or certificate authority in a member account.
type MemberTarget struct {
	Region  string
	Account string
}

// authorizeMember runs the caller, configuration, scope and own-account checks shared by every member operation.
func (b *InMemoryBackend) authorizeMember(ctx context.Context, targetARN string, authority bool) (MemberTarget, error) {
	pattern, noun := memberCertArnPattern, "certificate"
	if authority {
		pattern, noun = memberCAArnPattern, "certificate authority"
	}

	region, account := arnRegion(targetARN), arnAccount(targetARN)

	if !pattern.MatchString(targetARN) || !regionpeers.ValidRegion(region) {
		return MemberTarget{}, accessDenied(unauthorized)
	}

	caller, err := b.authorizeOrgCaller(ctx)
	if err != nil {
		return MemberTarget{}, err
	}

	b.mu.RLock("authorizeMember")
	cfg, ok := b.inventoryConfig.Get(inventoryConfigID)

	var c *InventoryConfig
	if ok {
		c = cfg.clone()
	}

	b.mu.RUnlock()

	if c == nil {
		return MemberTarget{}, accessDenied("The organization has no certificate inventory configuration.")
	}

	if got := getRegion(ctx, b.region); got != c.HomeRegion {
		return MemberTarget{}, fmt.Errorf(
			"%w: Call this operation in the home Region %s",
			ErrCertNotFound,
			c.HomeRegion,
		)
	}

	if c.LifecycleStatus != inventoryStatusEnabled {
		return MemberTarget{}, accessDenied("Certificate actions for organizations are turned off.")
	}

	if account == caller.account {
		return MemberTarget{}, accessDenied(
			"The " + noun + " is in the caller's own account. Call the operation in that account instead.")
	}

	if err = checkMemberScope(c, caller.info, account, region, noun); err != nil {
		return MemberTarget{}, err
	}

	return MemberTarget{Region: region, Account: account}, nil
}

func checkMemberScope(c *InventoryConfig, info OrgInfo, account, region, noun string) error {
	if c.RegionalScope.Mode == scopeInclude && !slices.Contains(c.RegionalScope.Regions, region) ||
		c.RegionalScope.Mode == scopeExclude && slices.Contains(c.RegionalScope.Regions, region) {
		return accessDenied("The " + noun + "'s Region is outside the RegionalScope of the configuration.")
	}

	if !inScope(c, info, account, region) {
		return accessDenied(
			"The " + noun + "'s account is not an active member of the organization, or is outside the AccountScope.")
	}

	return nil
}

// mapMemberError reduces an error from the member account to the codes the member operations declare.
func mapMemberError(err error) error {
	if err == nil {
		return nil
	}

	msg := stripExceptionPrefixes(err.Error())

	switch {
	case errors.Is(err, ErrCertNotFound), errors.Is(err, ErrAcmeResourceNotFound):
		return fmt.Errorf("%w: %s", ErrCertNotFound, msg)
	case errors.Is(err, ErrConflict), errors.Is(err, ErrInvalidState), errors.Is(err, ErrAlreadyRevoked),
		errors.Is(err, ErrNotEligible), errors.Is(err, ErrRequestInProgress), errors.Is(err, ErrResourceInUse):
		return fmt.Errorf("%w: %s", ErrConflict, msg)
	case errors.Is(err, ErrInvalidParameter), errors.Is(err, ErrInvalidArn), errors.Is(err, ErrLimitExceeded),
		errors.Is(err, ErrRequestCertInvalidParameter), errors.Is(err, ErrInvalidArgs):
		return fmt.Errorf("%w: %s", ErrInvalidParameter, msg)
	default:
		return err
	}
}

// DeleteMemberCertificate deletes a certificate in a member account.
func (b *InMemoryBackend) DeleteMemberCertificate(ctx context.Context, certARN string) error {
	t, err := b.authorizeMember(ctx, certARN, false)
	if err != nil {
		return err
	}

	return mapMemberError(b.DeleteCertificate(WithRegion(ctx, t.Region), certARN))
}

// RenewMemberCertificate renews a certificate in a member account.
func (b *InMemoryBackend) RenewMemberCertificate(ctx context.Context, certARN string) error {
	t, err := b.authorizeMember(ctx, certARN, false)
	if err != nil {
		return err
	}

	return mapMemberError(b.RenewCertificate(WithRegion(ctx, t.Region), certARN))
}

// RevokeMemberCertificate revokes a certificate in a member account and returns its ARN.
func (b *InMemoryBackend) RevokeMemberCertificate(ctx context.Context, certARN, reason string) (string, error) {
	t, err := b.authorizeMember(ctx, certARN, false)
	if err != nil {
		return "", err
	}

	if err = b.RevokeCertificate(WithRegion(ctx, t.Region), certARN, reason); err != nil {
		return "", mapMemberError(err)
	}

	return certARN, nil
}

func (b *InMemoryBackend) UpdateMemberCertificateOptions(
	ctx context.Context,
	certARN, export, validationMethod string,
) error {
	if err := validateMemberOptions(export, validationMethod); err != nil {
		return err
	}

	t, err := b.authorizeMember(ctx, certARN, false)
	if err != nil {
		return err
	}

	b.mu.Lock("UpdateMemberCertificateOptions")
	defer b.mu.Unlock()

	cert, ok := b.certs.Get(regionKey(t.Region, certARN))
	if !ok {
		return fmt.Errorf("%w: Could not find certificate %s", ErrCertNotFound, certARN)
	}

	if export != "" {
		current := cert.ExportPref
		if current == "" {
			current = inventoryStatusDisabled
		}

		if export != current {
			return validationErr("Export cannot be changed after the certificate is requested")
		}
	}

	if validationMethod != "" && validationMethod != cert.ValidationMethod {
		if cert.Status != statusPendingValidation {
			return fmt.Errorf(
				"%w: The validation method can change only while the certificate is PENDING_VALIDATION",
				ErrConflict,
			)
		}

		cert.ValidationMethod = validationMethod
		for i := range cert.DomainValidationOptions {
			cert.DomainValidationOptions[i].ValidationMethod = validationMethod
		}
	}

	return nil
}

func validateMemberOptions(export, validationMethod string) error {
	if export == "" && validationMethod == "" {
		return validationErr("Set at least one option")
	}

	if export != "" && export != inventoryStatusEnabled && export != inventoryStatusDisabled {
		return validationErr("Export %q is not valid", export)
	}

	if validationMethod != "" &&
		!slices.Contains([]string{validationMethodDNS, validationMethodEMAIL, validationMethodHTTP}, validationMethod) {
		return validationErr("ValidationMethod %q is not valid", validationMethod)
	}

	return nil
}

func (b *InMemoryBackend) memberCAAdmin(ctx context.Context, caARN string) (PrivateCAAdmin, error) {
	if _, err := b.authorizeMember(ctx, caARN, true); err != nil {
		return nil, err
	}

	_, admin := b.orgState()
	if admin == nil {
		return nil, accessDenied(
			"AWS Certificate Manager is not authorized to act in the certificate authority's account.",
		)
	}

	return admin, nil
}

// DeleteMemberCertificateAuthority deletes a private CA in a member account.
func (b *InMemoryBackend) DeleteMemberCertificateAuthority(ctx context.Context, caARN string, days int32) error {
	admin, err := b.memberCAAdmin(ctx, caARN)
	if err != nil {
		return err
	}

	return mapMemberError(admin.DeleteCertificateAuthority(ctx, caARN, days))
}

// RestoreMemberCertificateAuthority restores a deleted private CA in a member account.
func (b *InMemoryBackend) RestoreMemberCertificateAuthority(ctx context.Context, caARN string) error {
	admin, err := b.memberCAAdmin(ctx, caARN)
	if err != nil {
		return err
	}

	return mapMemberError(admin.RestoreCertificateAuthority(ctx, caARN))
}

// UpdateMemberCertificateAuthority updates the status or revocation configuration of a private CA in a member account.
func (b *InMemoryBackend) UpdateMemberCertificateAuthority(
	ctx context.Context, caARN, status string, revocation *CARevocation,
) error {
	admin, err := b.memberCAAdmin(ctx, caARN)
	if err != nil {
		return err
	}

	return mapMemberError(admin.UpdateCertificateAuthority(ctx, caARN, status, revocation))
}

// RevokeMemberIssuedCertificate revokes a certificate issued by a private CA in a member account.
func (b *InMemoryBackend) RevokeMemberIssuedCertificate(ctx context.Context, caARN, serial, reason string) error {
	admin, err := b.memberCAAdmin(ctx, caARN)
	if err != nil {
		return err
	}

	return mapMemberError(admin.RevokeIssuedCertificate(ctx, caARN, serial, reason))
}
