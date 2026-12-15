package acmpca

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	multiRegionPrimary = "PRIMARY"
	multiRegionReplica = "REPLICA"

	replicaReasonConflict   = "CONFLICT"
	replicaReasonInvalidTag = "INVALID_TAG"
	replicaReasonOther      = "OTHER"

	maxBatchReplicas = 20
	maxReplicaTagKey = 128
	maxReplicaTagVal = 256
	replicaOpName    = "CreateCertificateAuthorityReplica"
)

var regionNamePattern = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]$`)

// ReplicaRequest is one replica to create.
type ReplicaRequest struct {
	Tags             map[string]string
	Region           string
	IdempotencyToken string
}

// Replica is a replica CA summary.
type Replica struct {
	ARN    string
	Region string
	Status string
}

// ReplicaFailure explains why one replica Region could not be created.
type ReplicaFailure struct {
	Region  string
	Reason  string
	Message string
}

func (f *ReplicaFailure) err() error {
	switch f.Reason {
	case replicaReasonConflict:
		return fmt.Errorf("%w: %s", ErrConflict, f.Message)
	case replicaReasonInvalidTag:
		return fmt.Errorf("%w: %s", ErrInvalidTag, f.Message)
	default:
		return fmt.Errorf("%w: %s", ErrInvalidRequest, f.Message)
	}
}

func validReplicaTags(tags map[string]string) error {
	if len(tags) > maxTagsPerCA {
		return fmt.Errorf("%w: at most %d tags are allowed", ErrInvalidTag, maxTagsPerCA)
	}

	for k, v := range tags {
		if k == "" || len(k) > maxReplicaTagKey || strings.HasPrefix(strings.ToLower(k), "aws:") ||
			len(v) > maxReplicaTagVal {
			return fmt.Errorf("%w: tag %q is not valid", ErrInvalidTag, k)
		}
	}

	return nil
}

func (b *InMemoryBackend) primaryForReplicasLocked(region, primaryARN string) (*CertificateAuthority, error) {
	if err := validARN(primaryARN, "CertificateAuthorityArn"); err != nil {
		return nil, err
	}

	ca, ok := b.caGet(region, primaryARN)
	if !ok {
		return nil, fmt.Errorf("%w: CA %s not found", ErrCANotFound, primaryARN)
	}

	if ca.MultiRegionType == multiRegionReplica {
		return nil, fmt.Errorf(
			"%w: %s is a replica; call this operation in the primary CA's Region",
			ErrInvalidRequest,
			primaryARN,
		)
	}

	return ca, nil
}

func (b *InMemoryBackend) replicasOf(primaryARN string) []*CertificateAuthority {
	var out []*CertificateAuthority

	for _, ca := range b.cas.All() {
		if ca.PrimaryARN == primaryARN && ca.Status != caStatusDeleted {
			out = append(out, ca)
		}
	}

	return out
}

func replicaARN(primary *CertificateAuthority, region, accountID string) string {
	_, resource, _ := strings.Cut(primary.ARN, ":certificate-authority/")

	return arn.Build("acm-pca", region, accountID, caResourceIDPrefix+resource)
}

func summarize(ca *CertificateAuthority) Replica {
	return Replica{ARN: ca.ARN, Region: ca.region, Status: ca.currentStatus()}
}

// createReplicaLocked creates one replica; the returned summary reports CREATING as AWS does.
func (b *InMemoryBackend) createReplicaLocked(
	primary *CertificateAuthority, req ReplicaRequest, now time.Time,
) (Replica, *ReplicaFailure) {
	fail := func(reason, msg string) (Replica, *ReplicaFailure) {
		return Replica{}, &ReplicaFailure{Region: req.Region, Reason: reason, Message: msg}
	}

	if !regionNamePattern.MatchString(req.Region) {
		return fail(replicaReasonOther, fmt.Sprintf("%q is not a valid Region", req.Region))
	}

	if req.Region == primary.region {
		return fail(replicaReasonOther, "the replica Region must differ from the Region of the primary CA")
	}

	token := primary.ARN + "|" + req.Region + "|" + req.IdempotencyToken

	if cachedARN, ok := b.idempotentResourceARN(
		primary.region,
		replicaOpName,
		token,
		now,
	); ok &&
		req.IdempotencyToken != "" {
		if existing, found := b.caGet(req.Region, cachedARN); found {
			r := summarize(existing)
			r.Status = caStatusCreating

			return r, nil
		}
	}

	if slices.ContainsFunc(
		b.replicasOf(primary.ARN),
		func(c *CertificateAuthority) bool { return c.region == req.Region },
	) {
		return fail(replicaReasonConflict, fmt.Sprintf("Region %s already has a replica of the CA", req.Region))
	}

	if err := validReplicaTags(req.Tags); err != nil {
		return fail(replicaReasonInvalidTag, err.Error())
	}

	replica := *primary
	replica.ARN = replicaARN(primary, req.Region, b.accountID)
	replica.region = req.Region
	replica.MultiRegionType = multiRegionReplica
	replica.PrimaryARN = primary.ARN
	replica.CreatedAt = now
	replica.LastStateChangeAt = now
	b.caPut(&replica)

	primary.MultiRegionType = multiRegionPrimary

	b.rememberIdempotency(primary.region, replicaOpName, token, replica.ARN, now)

	out := summarize(&replica)
	out.Status = caStatusCreating

	return out, nil
}

// CreateCertificateAuthorityReplica replicates an ACTIVE CA into another Region.
func (b *InMemoryBackend) CreateCertificateAuthorityReplica(
	ctx context.Context, primaryARN string, req ReplicaRequest,
) (Replica, error) {
	region := getRegion(ctx, b.region)

	b.mu.Lock(replicaOpName)
	defer b.mu.Unlock()

	primary, err := b.primaryForReplicasLocked(region, primaryARN)
	if err != nil {
		return Replica{}, err
	}

	if primary.currentStatus() != caStatusActive {
		return Replica{}, fmt.Errorf("%w: CA must be ACTIVE (current: %s)", ErrInvalidState, primary.currentStatus())
	}

	replica, failure := b.createReplicaLocked(primary, req, time.Now().UTC())
	if failure != nil {
		return Replica{}, failure.err()
	}

	return replica, nil
}

// BatchCreateCertificateAuthorityReplica creates replicas in up to 20 Regions, reporting each Region's outcome.
func (b *InMemoryBackend) BatchCreateCertificateAuthorityReplica(
	ctx context.Context, primaryARN string, reqs []ReplicaRequest,
) ([]Replica, []ReplicaFailure, error) {
	if len(reqs) == 0 || len(reqs) > maxBatchReplicas {
		return nil, nil, fmt.Errorf("%w: Replicas must have 1-%d entries", ErrInvalidArgs, maxBatchReplicas)
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("BatchCreateCertificateAuthorityReplica")
	defer b.mu.Unlock()

	primary, err := b.primaryForReplicasLocked(region, primaryARN)
	if err != nil {
		return nil, nil, err
	}

	if primary.currentStatus() != caStatusActive {
		return nil, nil, fmt.Errorf("%w: CA must be ACTIVE (current: %s)", ErrInvalidState, primary.currentStatus())
	}

	now := time.Now().UTC()

	var (
		ok     []Replica
		failed []ReplicaFailure
	)

	for _, req := range reqs {
		replica, failure := b.createReplicaLocked(primary, req, now)
		if failure != nil {
			failed = append(failed, *failure)

			continue
		}

		ok = append(ok, replica)
	}

	return ok, failed, nil
}

// ListCertificateAuthorityReplicas lists a primary CA's non-deleted replicas by Region.
func (b *InMemoryBackend) ListCertificateAuthorityReplicas(
	ctx context.Context, primaryARN, nextToken string, maxResults int,
) (page.Page[Replica], error) {
	if err := page.ValidateToken(nextToken); err != nil {
		return page.Page[Replica]{}, fmt.Errorf("%w: NextToken is invalid", ErrInvalidNextToken)
	}

	region := getRegion(ctx, b.region)

	b.mu.RLock("ListCertificateAuthorityReplicas")
	defer b.mu.RUnlock()

	primary, err := b.primaryForReplicasLocked(region, primaryARN)
	if err != nil {
		return page.Page[Replica]{}, err
	}

	var all []Replica
	for _, c := range b.replicasOf(primary.ARN) {
		all = append(all, summarize(c))
	}

	slices.SortFunc(all, func(x, y Replica) int { return strings.Compare(x.Region, y.Region) })

	return page.New(all, nextToken, maxResults, defaultMaxItems), nil
}
