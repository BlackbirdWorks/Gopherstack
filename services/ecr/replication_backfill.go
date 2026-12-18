package ecr

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/blackbirdworks/gopherstack/pkgs/awserr"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	backfillPreparing  = "PREPARING"
	backfillInProgress = "IN_PROGRESS"
	backfillComplete   = "COMPLETE"
	backfillFailed     = "FAILED"
	backfillStopping   = "STOPPING"
	backfillStopped    = "STOPPED"

	maxActiveBackfills           = 10
	backfillRetention            = 90 * 24 * time.Hour
	defaultBackfillListLimit     = 25
	maxBackfillListLimit         = 50
	defaultBackfillResultsLimit  = 100
	maxBackfillResultsLimit      = 1000
	backfillFailureNotConfigured = "DestinationNotConfigured"
)

var (
	// ErrReplicationBackfillNotFound is returned for an unknown backfill id.
	ErrReplicationBackfillNotFound = awserr.New("ReplicationBackfillNotFoundException", awserr.ErrNotFound)
	// ErrReplicationBackfillInProgress is returned when the destination Region already has an active backfill.
	ErrReplicationBackfillInProgress = awserr.New("ReplicationBackfillInProgressException", awserr.ErrConflict)
	// ErrReplicationBackfillInvalidStatus is returned when stopping a backfill that cannot be stopped.
	ErrReplicationBackfillInvalidStatus = awserr.New("ReplicationBackfillInvalidStatusException", awserr.ErrConflict)
	// ErrBackfillValidation is the ValidationException the backfill operations raise.
	ErrBackfillValidation = awserr.New("ValidationException", awserr.ErrInvalidParameter)
)

// BackfillResult is the per-image outcome of a replication backfill.
type BackfillResult struct {
	RepositoryName string `json:"repositoryName"`
	ImageDigest    string `json:"imageDigest"`
	ImageTag       string `json:"imageTag,omitempty"`
	Status         string `json:"status"`
	FailureCode    string `json:"failureCode,omitempty"`
}

// ReplicationBackfill is one replication backfill of existing images to a destination.
type ReplicationBackfill struct {
	StartedAt       time.Time        `json:"startedAt"`
	EndedAt         time.Time        `json:"endedAt,omitzero"`
	ID              string           `json:"id"`
	RegistryID      string           `json:"registryId"`
	DestRegion      string           `json:"destRegion"`
	DestRegistryID  string           `json:"destRegistryId"`
	Status          string           `json:"status"`
	FailureCode     string           `json:"failureCode,omitempty"`
	FailureCodes    []string         `json:"failureCodes,omitempty"`
	Results         []BackfillResult `json:"results,omitempty"`
	Pending         []BackfillResult `json:"pending,omitempty"`
	InFlight        []BackfillResult `json:"inFlight,omitempty"`
	TotalCount      int32            `json:"totalCount"`
	CompletedCount  int32            `json:"completedCount"`
	FailedCount     int32            `json:"failedCount"`
	ProgressVisible bool             `json:"progressVisible"`
}

func replicationBackfillKeyFn(r *ReplicationBackfill) string { return r.ID }

func backfillActive(status string) bool {
	return status == backfillPreparing || status == backfillInProgress || status == backfillStopping
}

func (b *InMemoryBackend) destinationConfiguredLocked(region, registryID string) bool {
	if b.replicationConfig == nil {
		return false
	}

	for _, rule := range b.replicationConfig.Rules {
		for _, d := range rule.Destinations {
			id := d.RegistryID
			if id == "" {
				id = b.accountID
			}

			if d.Region == region && id == registryID {
				return true
			}
		}
	}

	return false
}

// StartReplicationBackfill records a PREPARING backfill; each later observation advances it one step.
func (b *InMemoryBackend) StartReplicationBackfill(
	_ context.Context, registryID, region, destRegistryID string,
) (*ReplicationBackfill, error) {
	if region == "" || destRegistryID == "" {
		return nil, fmt.Errorf("%w: destination region and registryId are required", ErrBackfillValidation)
	}

	b.mu.Lock("StartReplicationBackfill")
	defer b.mu.Unlock()

	if registryID == "" {
		registryID = b.accountID
	}

	if registryID != b.accountID {
		return nil, fmt.Errorf("%w: registry %s not found", ErrBackfillValidation, registryID)
	}

	if !b.destinationConfiguredLocked(region, destRegistryID) {
		return nil, fmt.Errorf(
			"%w: destination %s/%s is not in the registry replication configuration",
			ErrBackfillValidation, region, destRegistryID)
	}

	active := 0

	for _, r := range b.replicationBackfills.All() {
		if !backfillActive(r.Status) {
			continue
		}

		if r.DestRegion == region {
			return nil, fmt.Errorf(
				"%w: a backfill is already in progress for %s",
				ErrReplicationBackfillInProgress,
				region,
			)
		}

		active++
	}

	if active >= maxActiveBackfills {
		return nil, fmt.Errorf(
			"%w: at most %d replication backfills can be in progress",
			ErrLimitExceeded,
			maxActiveBackfills,
		)
	}

	rec := &ReplicationBackfill{
		ID: uuid.NewString(), RegistryID: registryID, DestRegion: region, DestRegistryID: destRegistryID,
		Status: backfillPreparing, StartedAt: time.Now(),
	}
	b.replicationBackfills.Put(rec)

	cp := *rec

	return &cp, nil
}

// planBackfillLocked lists one replication per image and tag the replication rules select.
func (b *InMemoryBackend) planBackfillLocked(rec *ReplicationBackfill) []BackfillResult {
	var plan []BackfillResult

	for _, repo := range b.repos.All() {
		dests := b.replicationDestinationsForRepoLocked(repo.RepositoryName)
		if !slices.ContainsFunc(dests, func(d ReplicationDestination) bool {
			return d.Region == rec.DestRegion && d.RegistryID == rec.DestRegistryID
		}) {
			continue
		}

		tagsByDigest := map[string][]string{}
		for tag, digest := range b.tagIndex[repo.RepositoryName] {
			tagsByDigest[digest] = append(tagsByDigest[digest], tag)
		}

		for _, img := range b.imagesByRepo.Get(repo.RepositoryName) {
			tags := tagsByDigest[img.ImageDigest]
			slices.Sort(tags)

			if len(tags) == 0 {
				tags = []string{""}
			}

			for _, tag := range tags {
				plan = append(plan, BackfillResult{
					RepositoryName: repo.RepositoryName, ImageDigest: img.ImageDigest, ImageTag: tag,
					Status: replicationStatusComplete,
				})
			}
		}
	}

	slices.SortFunc(plan, func(a, c BackfillResult) int {
		return strings.Compare(a.RepositoryName+"\x00"+a.ImageDigest+"\x00"+a.ImageTag,
			c.RepositoryName+"\x00"+c.ImageDigest+"\x00"+c.ImageTag)
	})

	return plan
}

func (b *InMemoryBackend) inFlightLocked(plan []BackfillResult, now time.Time) ([]BackfillResult, []BackfillResult) {
	var inFlight, rest []BackfillResult

	for _, r := range plan {
		img, ok := b.images.Get(imageTableKey(r.RepositoryName, r.ImageDigest))
		if ok && b.replicationSettleDelay > 0 && now.Sub(img.ImagePushedAt) < b.replicationSettleDelay {
			inFlight = append(inFlight, r)

			continue
		}

		rest = append(rest, r)
	}

	return inFlight, rest
}

func (b *InMemoryBackend) finishBackfillLocked(rec *ReplicationBackfill, status string) {
	rec.Status = status
	rec.EndedAt = time.Now()
	rec.Pending, rec.InFlight = nil, nil
}

func (b *InMemoryBackend) advanceBackfillLocked(rec *ReplicationBackfill) {
	switch rec.Status {
	case backfillPreparing:
		if !b.destinationConfiguredLocked(rec.DestRegion, rec.DestRegistryID) {
			rec.FailureCode = backfillFailureNotConfigured
			b.finishBackfillLocked(rec, backfillFailed)

			return
		}

		rec.Pending = b.planBackfillLocked(rec)
		rec.TotalCount = int32(len(rec.Pending)) //nolint:gosec // bounded by the number of stored images
		rec.ProgressVisible = true
		rec.Status = backfillInProgress
	case backfillInProgress:
		rec.Results = append(rec.Results, rec.Pending...)
		rec.CompletedCount += int32(len(rec.Pending)) //nolint:gosec // bounded by the number of stored images
		b.finishBackfillLocked(rec, backfillComplete)
	case backfillStopping:
		rec.Results = append(rec.Results, rec.InFlight...)
		rec.CompletedCount += int32(len(rec.InFlight)) //nolint:gosec // bounded by the number of stored images
		b.finishBackfillLocked(rec, backfillStopped)
	}
}

func (b *InMemoryBackend) backfillForRegistryLocked(registryID, id string) (*ReplicationBackfill, error) {
	if registryID != "" && registryID != b.accountID {
		return nil, fmt.Errorf("%w: %s", ErrReplicationBackfillNotFound, id)
	}

	rec, ok := b.replicationBackfills.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrReplicationBackfillNotFound, id)
	}

	return rec, nil
}

// StopReplicationBackfill stops a PREPARING or IN_PROGRESS backfill.
func (b *InMemoryBackend) StopReplicationBackfill(
	_ context.Context, registryID, id string,
) (*ReplicationBackfill, error) {
	b.mu.Lock("StopReplicationBackfill")
	defer b.mu.Unlock()

	rec, err := b.backfillForRegistryLocked(registryID, id)
	if err != nil {
		return nil, err
	}

	switch rec.Status {
	case backfillPreparing:
		b.finishBackfillLocked(rec, backfillStopped)
	case backfillInProgress:
		rec.InFlight, _ = b.inFlightLocked(rec.Pending, time.Now())
		if len(rec.InFlight) > 0 {
			rec.Status = backfillStopping
			rec.Pending = nil
		} else {
			b.finishBackfillLocked(rec, backfillStopped)
		}
	default:
		return nil, fmt.Errorf("%w: backfill %s is %s", ErrReplicationBackfillInvalidStatus, id, rec.Status)
	}

	cp := *rec

	return &cp, nil
}

// ListReplicationBackfills pages backfills newest first, applying one step to each active one.
func (b *InMemoryBackend) ListReplicationBackfills(
	_ context.Context, registryID, nextToken string, maxResults int,
) (page.Page[ReplicationBackfill], error) {
	if maxResults < 0 || maxResults > maxBackfillListLimit {
		return page.Page[ReplicationBackfill]{}, fmt.Errorf(
			"%w: maxResults must be between 1 and %d", ErrBackfillValidation, maxBackfillListLimit)
	}

	b.mu.Lock("ListReplicationBackfills")
	defer b.mu.Unlock()

	if registryID != "" && registryID != b.accountID {
		return page.Page[ReplicationBackfill]{}, nil
	}

	cutoff := time.Now().Add(-backfillRetention)
	all := make([]ReplicationBackfill, 0, b.replicationBackfills.Len())

	for _, rec := range b.replicationBackfills.All() {
		if backfillActive(rec.Status) {
			b.advanceBackfillLocked(rec)
		}

		if !rec.EndedAt.IsZero() && rec.EndedAt.Before(cutoff) {
			continue
		}

		all = append(all, *rec)
	}

	slices.SortFunc(all, func(a, c ReplicationBackfill) int {
		if d := c.StartedAt.Compare(a.StartedAt); d != 0 {
			return d
		}

		return strings.Compare(a.ID, c.ID)
	})

	return page.New(all, nextToken, maxResults, defaultBackfillListLimit), nil
}

// DescribeReplicationBackfillResults returns the backfill and one page of its results.
func (b *InMemoryBackend) DescribeReplicationBackfillResults(
	_ context.Context, registryID, id, statusFilter, nextToken string, maxResults int,
) (*ReplicationBackfill, page.Page[BackfillResult], error) {
	if maxResults < 0 || maxResults > maxBackfillResultsLimit {
		return nil, page.Page[BackfillResult]{}, fmt.Errorf(
			"%w: maxResults must be between 1 and %d", ErrBackfillValidation, maxBackfillResultsLimit)
	}

	if statusFilter != "" && statusFilter != replicationStatusComplete && statusFilter != backfillFailed {
		return nil, page.Page[BackfillResult]{}, fmt.Errorf(
			"%w: resultStatusFilter must be COMPLETE or FAILED", ErrBackfillValidation)
	}

	b.mu.Lock("DescribeReplicationBackfillResults")
	defer b.mu.Unlock()

	rec, err := b.backfillForRegistryLocked(registryID, id)
	if err != nil {
		return nil, page.Page[BackfillResult]{}, err
	}

	if backfillActive(rec.Status) {
		b.advanceBackfillLocked(rec)
	}

	var results []BackfillResult

	if !backfillActive(rec.Status) {
		for _, r := range rec.Results {
			if statusFilter == "" || r.Status == statusFilter {
				results = append(results, r)
			}
		}
	}

	cp := *rec

	return &cp, page.New(results, nextToken, maxResults, defaultBackfillResultsLimit), nil
}
