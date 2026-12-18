package securityhub

import (
	"slices"
	"time"
)

const (
	freeTrialFeatureV2 = "SECURITY_HUB_V2"
	freeTrialActive    = "ACTIVE"
	freeTrialInactive  = "INACTIVE"
	freeTrialDuration  = 30 * 24 * time.Hour
	maxFreeTrialPage   = 50
)

// FreeTrialStatus is one feature's trial window for an account.
type FreeTrialStatus struct {
	FeatureType string
	Status      string
	StartedAt   string
	ExpiresAt   string
}

// AccountFreeTrialStatus lists the trials of one account.
type AccountFreeTrialStatus struct {
	AccountID     string
	EvaluatedAt   string
	FreeTrialList []FreeTrialStatus
}

// ListFreeTrialStatusesV2 reports the 30-day Security Hub V2 trial that
// starts when the V2 hub is enabled; accountIDs and statuses narrow the result.
func (b *InMemoryBackend) ListFreeTrialStatusesV2(
	accountIDs, statuses []string, nextToken string, maxResults int,
) ([]AccountFreeTrialStatus, string) {
	b.mu.RLock("ListFreeTrialStatusesV2")
	defer b.mu.RUnlock()

	now := time.Now().UTC()
	all := []AccountFreeTrialStatus{}

	if len(accountIDs) == 0 || slices.Contains(accountIDs, b.accountID) {
		entry := AccountFreeTrialStatus{
			AccountID:     b.accountID,
			EvaluatedAt:   now.Format(time.RFC3339),
			FreeTrialList: []FreeTrialStatus{},
		}

		if b.hubV2Enabled && b.hubV2 != nil {
			if started, err := time.Parse(time.RFC3339, b.hubV2.CreatedAt); err == nil {
				entry.FreeTrialList = append(entry.FreeTrialList, trialWindow(started, now))
			}
		}

		entry.FreeTrialList = slices.DeleteFunc(entry.FreeTrialList, func(t FreeTrialStatus) bool {
			return len(statuses) > 0 && !slices.Contains(statuses, t.Status)
		})

		if len(entry.FreeTrialList) > 0 || len(statuses) == 0 {
			all = append(all, entry)
		}
	}

	return paginateSlice(all, nextToken, maxResults, maxFreeTrialPage)
}

func trialWindow(started, now time.Time) FreeTrialStatus {
	expires := started.Add(freeTrialDuration)
	status := freeTrialActive

	if !now.Before(expires) {
		status = freeTrialInactive
	}

	return FreeTrialStatus{
		FeatureType: freeTrialFeatureV2,
		Status:      status,
		StartedAt:   started.Format(time.RFC3339),
		ExpiresAt:   expires.Format(time.RFC3339),
	}
}
