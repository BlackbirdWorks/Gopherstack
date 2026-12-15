package opensearch

import (
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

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

// finishClonedLocked ends the domain's cloned upgrade and settles the engine version and history entry.
func (b *InMemoryBackend) finishClonedLocked(d *Domain, st *clonedupgrade.State, outcome clonedupgrade.Outcome) {
	status, version := upgradeStatusSucceeded, st.TargetVersion

	if outcome == clonedupgrade.Abandoned {
		status, version = upgradeStatusFailed, st.PreviousVersion
	}

	d.EngineVersion = version
	d.ClonedUpgrade = nil

	hist := b.upgradeHistory[upgradeHistoryKey(d.Name)]

	for i := range slices.Backward(hist) {
		if hist[i].UpgradeStatus != upgradeStatusInProgress {
			continue
		}

		hist[i].UpgradeStatus = status

		for j := range hist[i].StepsList {
			if hist[i].StepsList[j].UpgradeStepStatus == upgradeStatusInProgress {
				hist[i].StepsList[j].UpgradeStepStatus = status
				hist[i].StepsList[j].ProgressPercent = upgradeProgressComplete
			}
		}

		return
	}
}

// settleClonedLocked ends a cloned upgrade whose retention period has elapsed.
func (b *InMemoryBackend) settleClonedLocked(d *Domain) {
	if st := d.ClonedUpgrade; st != nil {
		if out := st.Settle(b.clock()); out != clonedupgrade.Active {
			b.finishClonedLocked(d, st, out)
		}
	}
}

// UpgradeDomainCloned starts a cloned blue/green upgrade: the clone runs the target version beside the primary.
func (b *InMemoryBackend) UpgradeDomainCloned(domainName, target string, retentionHours *int32) (string, error) {
	b.mu.Lock("UpgradeDomainCloned")
	defer b.mu.Unlock()

	d, ok := b.domains.Get(domainName)
	if !ok || deleteWindowElapsed(d, b.clock()) {
		return "", fmt.Errorf("%w: Domain not found: %s", ErrDomainNotFound, domainName)
	}

	b.settleClonedLocked(d)

	if d.ClonedUpgrade != nil {
		return "", fmt.Errorf("%w: a cloned blue/green upgrade is already in progress on %s", ErrValidation, domainName)
	}

	hours := defaultCloneRetention
	if retentionHours != nil {
		hours = *retentionHours
	}

	changeID := uuid.NewString()

	st, err := clonedupgrade.Start(b.clock(), d.EngineVersion, target, hours, changeID)
	if err != nil {
		return "", cloneValidation(err)
	}

	d.ClonedUpgrade = st
	d.LastChangeID = changeID

	step := func(name, status string, pct float64) UpgradeStepItem {
		return UpgradeStepItem{UpgradeStep: name, UpgradeStepStatus: status, ProgressPercent: pct}
	}

	key := upgradeHistoryKey(domainName)
	b.upgradeHistory[key] = append(b.upgradeHistory[key], &UpgradeHistory{
		UpgradeName: target, StartTimestamp: float64(b.clock().Unix()), UpgradeStatus: upgradeStatusInProgress,
		StepsList: []UpgradeStepItem{
			step(upgradeStepPreCheck, upgradeStatusSucceeded, upgradeProgressComplete),
			step(upgradeStepSnapshot, upgradeStatusSucceeded, upgradeProgressComplete),
			step(upgradeStepUpgrade, upgradeStatusInProgress, 0),
		},
	})

	if len(b.upgradeHistory[key]) > maxUpgradeHistoryPerDomain {
		b.upgradeHistory[key] = b.upgradeHistory[key][len(b.upgradeHistory[key])-maxUpgradeHistoryPerDomain:]
	}

	return changeID, nil
}

// UpdateClone shifts traffic, cuts over or changes retention of the domain's cloned blue/green upgrade.
func (b *InMemoryBackend) UpdateClone(domainName string, req *clonedupgrade.Request) (*CloneUpdateResult, error) {
	b.mu.Lock("UpdateClone")
	defer b.mu.Unlock()

	d, ok := b.domains.Get(domainName)
	if !ok || deleteWindowElapsed(d, b.clock()) {
		return nil, fmt.Errorf("%w: Domain not found: %s", ErrDomainNotFound, domainName)
	}

	b.settleClonedLocked(d)

	if d.ClonedUpgrade == nil {
		return nil, fmt.Errorf("%w: no cloned blue/green upgrade is in progress on %s", ErrValidation, domainName)
	}

	changeID := uuid.NewString()

	next, outcome, resp, err := clonedupgrade.Apply(d.ClonedUpgrade, b.clock(), req, changeID)
	if err != nil {
		return nil, cloneValidation(err)
	}

	d.LastChangeID = changeID

	if outcome != clonedupgrade.Active {
		b.finishClonedLocked(d, next, outcome)
	} else {
		d.ClonedUpgrade = next
		d.EngineVersion = next.ServingVersion()
	}

	return &CloneUpdateResult{ChangeID: changeID, Response: resp}, nil
}
