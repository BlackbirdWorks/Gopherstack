package acmpca

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const minARNParts = 6

// CAAssociation links an AWS resource to a service-affiliated CA.
type CAAssociation struct {
	CreatedAt   time.Time `json:"createdAt"`
	CAARN       string    `json:"caArn"`
	ResourceARN string    `json:"resourceArn"`
	region      string
}

func associationID(caARN, resourceARN string) string { return caARN + "|" + resourceARN }

func associationKeyFn(v *CAAssociation) string {
	return regionKey(v.region, associationID(v.CAARN, v.ResourceARN))
}

func validARN(value, field string) error {
	if len(strings.SplitN(value, ":", minARNParts)) < minARNParts || !strings.HasPrefix(value, "arn:") {
		return fmt.Errorf("%w: %s is not a valid ARN", ErrInvalidArn, field)
	}

	return nil
}

func (b *InMemoryBackend) validateAssociationRequest(caARN, resourceARN string) error {
	if err := validARN(caARN, "CertificateAuthorityArn"); err != nil {
		return err
	}

	return validARN(resourceARN, "AssociatedResourceArn")
}

// CreateCertificateAuthorityAssociation associates resourceARN with a service-affiliated CA; repeating it is a no-op.
func (b *InMemoryBackend) CreateCertificateAuthorityAssociation(
	ctx context.Context, caARN, resourceARN string,
) error {
	if err := b.validateAssociationRequest(caARN, resourceARN); err != nil {
		return err
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("CreateCertificateAuthorityAssociation")
	defer b.mu.Unlock()

	ca, ok := b.caGet(region, caARN)
	if !ok {
		return fmt.Errorf("%w: CA %s not found", ErrCANotFound, caARN)
	}

	if ca.UsageMode != usageModeServiceAffiliated {
		return fmt.Errorf("%w: CA %s is not service-affiliated", ErrInvalidRequest, caARN)
	}

	if ca.Status == caStatusDeleted {
		return fmt.Errorf("%w: CA is DELETED", ErrInvalidState)
	}

	key := regionKey(region, associationID(caARN, resourceARN))
	if b.associations.Has(key) {
		return nil
	}

	b.associations.Put(&CAAssociation{
		CAARN: caARN, ResourceARN: resourceARN, CreatedAt: time.Now().UTC(), region: region,
	})

	return nil
}

// DeleteCertificateAuthorityAssociation removes an association; removing a missing one succeeds.
func (b *InMemoryBackend) DeleteCertificateAuthorityAssociation(
	ctx context.Context, caARN, resourceARN string,
) error {
	if err := b.validateAssociationRequest(caARN, resourceARN); err != nil {
		return err
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("DeleteCertificateAuthorityAssociation")
	defer b.mu.Unlock()

	if _, ok := b.caGet(region, caARN); !ok {
		return fmt.Errorf("%w: CA %s not found", ErrCANotFound, caARN)
	}

	b.associations.Delete(regionKey(region, associationID(caARN, resourceARN)))

	return nil
}

// ListCertificateAuthorityAssociations lists a CA's associations, oldest first.
func (b *InMemoryBackend) ListCertificateAuthorityAssociations(
	ctx context.Context, caARN, nextToken string, maxResults int,
) (page.Page[CAAssociation], string, error) {
	if err := validARN(caARN, "CertificateAuthorityArn"); err != nil {
		return page.Page[CAAssociation]{}, "", err
	}

	if err := page.ValidateToken(nextToken); err != nil {
		return page.Page[CAAssociation]{}, "", fmt.Errorf("%w: NextToken is invalid", ErrInvalidNextToken)
	}

	region := getRegion(ctx, b.region)

	b.mu.RLock("ListCertificateAuthorityAssociations")
	defer b.mu.RUnlock()

	ca, ok := b.caGet(region, caARN)
	if !ok {
		return page.Page[CAAssociation]{}, "", fmt.Errorf("%w: CA %s not found", ErrCANotFound, caARN)
	}

	var all []CAAssociation

	for _, a := range b.associations.All() {
		if a.region == region && a.CAARN == caARN {
			all = append(all, *a)
		}
	}

	slices.SortFunc(all, func(x, y CAAssociation) int {
		if c := x.CreatedAt.Compare(y.CreatedAt); c != 0 {
			return c
		}

		return strings.Compare(x.ResourceARN, y.ResourceARN)
	})

	return page.New(all, nextToken, maxResults, defaultMaxItems), ca.ServiceAffiliationCode, nil
}

func (b *InMemoryBackend) deleteAssociationsLocked(region, caARN string) {
	for _, a := range b.associations.All() {
		if a.region == region && a.CAARN == caARN {
			b.associations.Delete(associationKeyFn(a))
		}
	}
}
