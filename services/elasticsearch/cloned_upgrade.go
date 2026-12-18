package elasticsearch

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/blackbirdworks/gopherstack/pkgs/clonedupgrade"
)

const (
	upgradeStatusInProgress = "IN_PROGRESS"
	upgradeStatusFailed     = "FAILED"
	defaultCloneRetention   = int32(24)
)

// CloneUpdateResult is the outcome of UpdateClone.
type CloneUpdateResult struct {
	Response *clonedupgrade.Response
	ChangeID string
}

func cloneValidation(err error) error {
	if errors.Is(err, clonedupgrade.ErrInvalid) {
		return fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}

	return err
}

func (r UpgradeRecord) status() string {
	if r.Status == "" {
		return upgradeStatusSucceeded
	}

	return r.Status
}

// clonedActive reports whether the domain has a cloned upgrade that has not yet ended.
func (b *InMemoryBackend) clonedActive(d *Domain) bool {
	return d.ClonedUpgrade != nil && d.ClonedUpgrade.Settle(b.clock()) == clonedupgrade.Active
}

// finishClonedLocked ends the domain's cloned upgrade and settles the version and history record.
func (b *InMemoryBackend) finishClonedLocked(d *Domain, st *clonedupgrade.State, outcome clonedupgrade.Outcome) {
	status, version := upgradeStatusSucceeded, st.TargetVersion

	if outcome == clonedupgrade.Abandoned {
		status, version = upgradeStatusFailed, st.PreviousVersion
	}

	d.ElasticsearchVersion = version
	d.ClonedUpgrade = nil

	for i := len(d.Upgrades) - 1; i >= 0; i-- {
		if d.Upgrades[i].Status == upgradeStatusInProgress {
			d.Upgrades[i].Status = status

			return
		}
	}
}

func (b *InMemoryBackend) settleClonedLocked(d *Domain) {
	if st := d.ClonedUpgrade; st != nil {
		if out := st.Settle(b.clock()); out != clonedupgrade.Active {
			b.finishClonedLocked(d, st, out)
		}
	}
}

// nextChangeLocked opens a new configuration change on the domain and returns its ChangeId.
func (b *InMemoryBackend) nextChangeLocked(region string, d *Domain) string {
	d.ConfigUpdatedAt = b.clock()
	d.ConfigVersion++

	return changeIDForVersion(region, d, d.ConfigVersion)
}

// UpgradeElasticsearchDomainCloned starts a cloned blue/green upgrade beside the primary cluster.
func (b *InMemoryBackend) UpgradeElasticsearchDomainCloned(
	ctx context.Context, domainName, targetVersion string, retentionHours *int32,
) (string, error) {
	region := getRegion(ctx, b.region)
	b.mu.Lock("UpgradeElasticsearchDomainCloned")
	defer b.mu.Unlock()

	d, exists := b.domainGet(region, domainName)
	if !exists {
		return "", fmt.Errorf("%w: Domain not found: %s", ErrDomainNotFound, domainName)
	}

	b.settleClonedLocked(d)

	if d.ClonedUpgrade != nil {
		return "", fmt.Errorf("%w: a cloned blue/green upgrade is already in progress on %s", ErrValidation, domainName)
	}

	if err := validateUpgradeTarget(d.ElasticsearchVersion, targetVersion); err != nil {
		return "", err
	}

	hours := defaultCloneRetention
	if retentionHours != nil {
		hours = *retentionHours
	}

	changeID := b.nextChangeLocked(region, d)

	st, err := clonedupgrade.Start(b.clock(), d.ElasticsearchVersion, targetVersion, hours, changeID)
	if err != nil {
		return "", cloneValidation(err)
	}

	d.ClonedUpgrade = st
	d.Upgrades = append(d.Upgrades, UpgradeRecord{
		Name: "Upgrade from " + d.ElasticsearchVersion + " to " + targetVersion, StartTimestamp: b.clock(),
		Steps: []string{upgradeStepPreCheck, upgradeStepSnapshot, upgradeStepUpgrade}, Status: upgradeStatusInProgress,
	})

	if len(d.Upgrades) > maxUpgradeHistoryPerDomain {
		d.Upgrades = slices.Clone(d.Upgrades[len(d.Upgrades)-maxUpgradeHistoryPerDomain:])
	}

	return changeID, nil
}

// UpdateClone shifts traffic, cuts over or changes retention of the domain's cloned upgrade.
func (b *InMemoryBackend) UpdateClone(
	ctx context.Context, domainName string, req *clonedupgrade.Request,
) (*CloneUpdateResult, error) {
	region := getRegion(ctx, b.region)
	b.mu.Lock("UpdateClone")
	defer b.mu.Unlock()

	d, exists := b.domainGet(region, domainName)
	if !exists {
		return nil, fmt.Errorf("%w: Domain not found: %s", ErrDomainNotFound, domainName)
	}

	b.settleClonedLocked(d)

	if d.ClonedUpgrade == nil {
		return nil, fmt.Errorf("%w: no cloned blue/green upgrade is in progress on %s", ErrValidation, domainName)
	}

	next, outcome, resp, err := clonedupgrade.Apply(d.ClonedUpgrade, b.clock(), req, "")
	if err != nil {
		return nil, cloneValidation(err)
	}

	changeID := b.nextChangeLocked(region, d)
	next.ChangeID = changeID

	if outcome != clonedupgrade.Active {
		b.finishClonedLocked(d, next, outcome)
	} else {
		d.ClonedUpgrade = next
		d.ElasticsearchVersion = next.ServingVersion()
	}

	return &CloneUpdateResult{ChangeID: changeID, Response: resp}, nil
}

func stepStatus(rec UpgradeRecord, step string) string {
	if rec.status() == upgradeStatusInProgress && step == upgradeStepUpgrade {
		return upgradeStatusInProgress
	}

	return rec.status()
}

func stepProgress(rec UpgradeRecord, step string) float64 {
	if rec.status() == upgradeStatusInProgress && step == upgradeStepUpgrade {
		return 0
	}

	return upgradeProgressComplete
}
