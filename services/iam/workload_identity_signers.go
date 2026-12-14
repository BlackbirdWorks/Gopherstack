package iam

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	wiMaxSignersPerSlot = 5
	wiTrustRetention    = 12 * time.Hour
	wiDefaultCreateHrs  = 1
	wiDefaultUpdateHrs  = 24
	wiDefaultEnableHrs  = 1
	wiMaxSigningDelay   = 24 * 365
)

// WorkloadIdentitySignerKey identifies an X.509 signer by its Private CA.
type WorkloadIdentitySignerKey struct {
	AccountID              string
	CertificateAuthorityID string
}

func validateSignerKey(k WorkloadIdentitySignerKey) error {
	if !isAccountID(k.AccountID) {
		return fmt.Errorf("%w: AccountId must be a 12-digit account ID", ErrInvalidInput)
	}

	if k.CertificateAuthorityID == "" {
		return fmt.Errorf("%w: CertificateAuthorityId is required", ErrInvalidInput)
	}

	return nil
}

func signingDelay(hours *int32, def int32) (time.Duration, error) {
	n := def
	if hours != nil {
		n = *hours
	}

	if n < 0 || n > wiMaxSigningDelay {
		return 0, fmt.Errorf("%w: SigningDelayInHours must be between 0 and %d", ErrInvalidInput, wiMaxSigningDelay)
	}

	return time.Duration(n) * time.Hour, nil
}

func signerStatus(s *WorkloadIdentitySigner, now time.Time) string {
	if s.EndSigningTime != nil && !now.Before(*s.EndSigningTime) {
		if s.DiscoveryExpirationTime != nil && !now.Before(*s.DiscoveryExpirationTime) {
			return wiStatusInactive
		}

		return wiStatusValidating
	}

	if now.Before(s.StartSigningTime) {
		return wiStatusInTransition
	}

	return wiStatusActive
}

func (b *InMemoryBackend) x509Views(p *WorkloadIdentityProvider, includeRetired bool) []WorkloadIdentitySignerView {
	now := b.wiNow()
	out := make([]WorkloadIdentitySignerView, 0, len(p.X509Signers))

	for i := range p.X509Signers {
		status := signerStatus(&p.X509Signers[i], now)
		if status == wiStatusInactive && !includeRetired {
			continue
		}

		out = append(out, WorkloadIdentitySignerView{
			WorkloadIdentitySigner: cloneSigners(p.X509Signers[i : i+1])[0],
			SignerType:             wiSignerTypeX509,
			Status:                 status,
		})
	}

	return out
}

func findSigner(signers []WorkloadIdentitySigner, k WorkloadIdentitySignerKey) int {
	return slices.IndexFunc(signers, func(s WorkloadIdentitySigner) bool {
		return s.CertificateAuthorityID == k.CertificateAuthorityID
	})
}

// CreateWorkloadIdentityProviderOutboundSigner attaches a Private CA to the provider's empty X.509 slot.
func (b *InMemoryBackend) CreateWorkloadIdentityProviderOutboundSigner(
	ctx context.Context, providerArn string, k WorkloadIdentitySignerKey, delayHours *int32,
) error {
	if err := validateSignerKey(k); err != nil {
		return err
	}

	delay, err := signingDelay(delayHours, wiDefaultCreateHrs)
	if err != nil {
		return err
	}

	return b.mutateWIProvider(providerArn, "CreateWorkloadIdentityProviderOutboundSigner",
		func(p *WorkloadIdentityProvider) error {
			if len(p.X509Signers) > 0 {
				return fmt.Errorf("%w: the X.509 signer slot of provider %q already holds a signer",
					ErrWorkloadIdentityAlreadyExists, providerArn)
			}

			logger.Load(ctx).InfoContext(ctx,
				"iam: would verify the Private CA with AWS Private CA", "certificateAuthorityId", k.CertificateAuthorityID)

			p.X509Signers = append(p.X509Signers, WorkloadIdentitySigner{
				AccountID:              k.AccountID,
				CertificateAuthorityID: k.CertificateAuthorityID,
				StartSigningTime:       b.wiNow().Add(delay),
			})

			return nil
		})
}

func isStopped(s *WorkloadIdentitySigner, now time.Time) bool {
	return s.EndSigningTime != nil && !now.Before(*s.EndSigningTime)
}

func pendingIndexes(signers []WorkloadIdentitySigner, now time.Time) []int {
	var out []int

	for i := range signers {
		if signers[i].EndSigningTime == nil && now.Before(signers[i].StartSigningTime) {
			out = append(out, i)
		}
	}

	return out
}

func currentIndex(signers []WorkloadIdentitySigner, now time.Time) int {
	return slices.IndexFunc(signers, func(s WorkloadIdentitySigner) bool {
		return !now.Before(s.StartSigningTime) && (s.EndSigningTime == nil || now.Before(*s.EndSigningTime))
	})
}

func stopSigner(s *WorkloadIdentitySigner, end time.Time, stoppedBy string) {
	e := end
	d := end.Add(wiTrustRetention)
	s.EndSigningTime = &e
	s.DiscoveryExpirationTime = &d
	s.StoppedBy = stoppedBy
}

// UpdateWorkloadIdentityProviderOutboundSigner rotates the X.509 slot to the given Private CA.
func (b *InMemoryBackend) UpdateWorkloadIdentityProviderOutboundSigner(
	providerArn string, k WorkloadIdentitySignerKey, delayHours *int32,
) error {
	if err := validateSignerKey(k); err != nil {
		return err
	}

	delay, err := signingDelay(delayHours, wiDefaultUpdateHrs)
	if err != nil {
		return err
	}

	return b.mutateWIProvider(providerArn, "UpdateWorkloadIdentityProviderOutboundSigner",
		func(p *WorkloadIdentityProvider) error {
			if len(p.X509Signers) == 0 {
				return fmt.Errorf("%w: provider %q has no X.509 outbound signer to rotate",
					ErrWorkloadIdentityNotFound, providerArn)
			}

			now := b.wiNow()

			return rotateSigners(p, k, now, delay)
		})
}

func rotateSigners(p *WorkloadIdentityProvider, k WorkloadIdentitySignerKey, now time.Time, delay time.Duration) error {
	start := now.Add(delay)
	cur := currentIndex(p.X509Signers, now)
	idx := findSigner(p.X509Signers, k)

	if idx >= 0 && idx == cur {
		for _, pi := range pendingIndexes(p.X509Signers, now) {
			stopSigner(&p.X509Signers[pi], now, stoppedByCancel)
		}

		p.X509Signers[cur].EndSigningTime = nil
		p.X509Signers[cur].DiscoveryExpirationTime = nil
		p.X509Signers[cur].StoppedBy = ""

		return nil
	}

	if idx < 0 {
		if err := makeRoomForSigner(p, now); err != nil {
			return err
		}

		p.X509Signers = append(p.X509Signers, WorkloadIdentitySigner{
			AccountID:              k.AccountID,
			CertificateAuthorityID: k.CertificateAuthorityID,
		})
		idx = len(p.X509Signers) - 1
		cur = currentIndex(p.X509Signers[:idx], now)
	}

	for _, pi := range pendingIndexes(p.X509Signers, now) {
		if pi != idx {
			stopSigner(&p.X509Signers[pi], now, stoppedByCancel)
		}
	}

	in := &p.X509Signers[idx]
	in.StartSigningTime = start
	in.EndSigningTime = nil
	in.DiscoveryExpirationTime = nil
	in.StoppedBy = ""

	if cur >= 0 && cur != idx {
		stopSigner(&p.X509Signers[cur], start, stoppedByRotate)
	}

	return nil
}

func makeRoomForSigner(p *WorkloadIdentityProvider, now time.Time) error {
	for len(p.X509Signers) >= wiMaxSignersPerSlot {
		oldest := -1

		for i := range p.X509Signers {
			if signerStatus(&p.X509Signers[i], now) != wiStatusInactive {
				continue
			}

			if oldest < 0 || p.X509Signers[i].StartSigningTime.Before(p.X509Signers[oldest].StartSigningTime) {
				oldest = i
			}
		}

		if oldest < 0 {
			return fmt.Errorf("%w: the X.509 signer slot already holds %d entries and none is inactive",
				ErrLimitExceeded, wiMaxSignersPerSlot)
		}

		p.X509Signers = slices.Delete(p.X509Signers, oldest, oldest+1)
	}

	return nil
}

// DeleteWorkloadIdentityProviderOutboundSigner removes a retiring or retired X.509 signer.
func (b *InMemoryBackend) DeleteWorkloadIdentityProviderOutboundSigner(
	providerArn string, k WorkloadIdentitySignerKey,
) error {
	if err := validateSignerKey(k); err != nil {
		return err
	}

	return b.mutateWIProvider(providerArn, "DeleteWorkloadIdentityProviderOutboundSigner",
		func(p *WorkloadIdentityProvider) error {
			idx := findSigner(p.X509Signers, k)
			if idx < 0 || p.X509Signers[idx].AccountID != k.AccountID {
				return fmt.Errorf("%w: provider %q has no X.509 signer for certificate authority %q",
					ErrWorkloadIdentityNotFound, providerArn, k.CertificateAuthorityID)
			}

			status := signerStatus(&p.X509Signers[idx], b.wiNow())
			if status == wiStatusActive || status == wiStatusInTransition {
				return fmt.Errorf("%w: disable the %s signer before deleting it", ErrInvalidInput, status)
			}

			p.X509Signers = slices.Delete(p.X509Signers, idx, idx+1)

			return nil
		})
}

// DisableWorkloadIdentityProviderOutboundSigner stops every X.509 signer that is signing or about to sign.
func (b *InMemoryBackend) DisableWorkloadIdentityProviderOutboundSigner(providerArn, signerType string) error {
	if err := validateSignerType(signerType); err != nil {
		return err
	}

	return b.mutateWIProvider(providerArn, "DisableWorkloadIdentityProviderOutboundSigner",
		func(p *WorkloadIdentityProvider) error {
			now := b.wiNow()

			for i := range p.X509Signers {
				if !isStopped(&p.X509Signers[i], now) {
					stopSigner(&p.X509Signers[i], now, stoppedByDisable)
				}
			}

			return nil
		})
}

// EnableWorkloadIdentityProviderOutboundSigner resumes the most recently disabled X.509 signer.
func (b *InMemoryBackend) EnableWorkloadIdentityProviderOutboundSigner(
	providerArn, signerType string, delayHours *int32,
) error {
	if err := validateSignerType(signerType); err != nil {
		return err
	}

	delay, err := signingDelay(delayHours, wiDefaultEnableHrs)
	if err != nil {
		return err
	}

	return b.mutateWIProvider(providerArn, "EnableWorkloadIdentityProviderOutboundSigner",
		func(p *WorkloadIdentityProvider) error {
			resume := -1

			for i := range p.X509Signers {
				s := &p.X509Signers[i]
				if s.StoppedBy != stoppedByDisable || s.EndSigningTime == nil {
					continue
				}

				if resume < 0 || s.EndSigningTime.After(*p.X509Signers[resume].EndSigningTime) {
					resume = i
				}
			}

			if resume < 0 {
				return nil
			}

			s := &p.X509Signers[resume]
			s.StartSigningTime = b.wiNow().Add(delay)
			s.EndSigningTime = nil
			s.DiscoveryExpirationTime = nil
			s.StoppedBy = ""

			return nil
		})
}

func validateSignerType(t string) error {
	switch t {
	case wiSignerTypeX509:
		return nil
	case wiSignerTypeJWT:
		return fmt.Errorf("%w: JWT signing keys are managed by IAM", ErrInvalidInput)
	default:
		return fmt.Errorf("%w: SignerType %q is not valid", ErrInvalidInput, t)
	}
}

// ListWorkloadIdentityProviderOutboundSigners lists every signer, JWT first, retired entries included.
func (b *InMemoryBackend) ListWorkloadIdentityProviderOutboundSigners(
	providerArn, marker string, maxItems int,
) (page.Page[WorkloadIdentitySignerView], error) {
	p, err := b.GetWorkloadIdentityProvider(providerArn)
	if err != nil {
		return page.Page[WorkloadIdentitySignerView]{}, err
	}

	views := make([]WorkloadIdentitySignerView, 0, len(p.JWTSigners)+len(p.X509Signers))

	for _, j := range p.JWTSigners {
		views = append(views, WorkloadIdentitySignerView{WorkloadIdentitySigner: j, SignerType: wiSignerTypeJWT})
	}

	x509 := b.x509Views(&p.WorkloadIdentityProvider, true)
	slices.SortFunc(x509, func(a, c WorkloadIdentitySignerView) int {
		if d := a.StartSigningTime.Compare(c.StartSigningTime); d != 0 {
			return d
		}

		return strings.Compare(a.CertificateAuthorityID, c.CertificateAuthorityID)
	})

	views = append(views, x509...)

	return page.New(views, marker, maxItems, iamDefaultMaxItems), nil
}
