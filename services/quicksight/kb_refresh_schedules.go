package quicksight

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"time"
)

const (
	kbIntervalDaily   = "DAILY"
	kbIntervalWeekly  = "WEEKLY"
	kbIntervalMonthly = "MONTHLY"
	kbIntervalHourly  = "HOURLY"

	kbScheduleEnabled  = "ENABLED"
	kbScheduleDisabled = "DISABLED"

	kbLastDayOfMonth = "LAST_DAY_OF_MONTH"
	kbMaxDayOfMonth  = 28
)

func isKBDayOfWeek(d string) bool {
	switch d {
	case "SUNDAY", "MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY":
		return true
	}

	return false
}

var kbScheduleIDPattern = regexp.MustCompile(`^[\w\-]+$`)

func kbRefreshScheduleKey(accountID, kbID, scheduleID string) string {
	return accountID + "/" + kbID + "/" + scheduleID
}

type storedKBRefreshSchedule struct {
	StartTime       time.Time `json:"startTime"`
	KnowledgeBaseID string    `json:"knowledgeBaseId"`
	ScheduleID      string    `json:"scheduleId"`
	Interval        string    `json:"interval"`
	DayOfWeek       string    `json:"dayOfWeek,omitempty"`
	DayOfMonth      string    `json:"dayOfMonth,omitempty"`
	State           string    `json:"state"`
}

// KBRefreshSchedule is one knowledge base refresh schedule.
type KBRefreshSchedule = storedKBRefreshSchedule

func validateKBSchedule(s *KBRefreshSchedule) error {
	if !kbScheduleIDPattern.MatchString(s.ScheduleID) {
		return fmt.Errorf("%w: ScheduleId %q is not valid", ErrValidation, s.ScheduleID)
	}

	if s.State != kbScheduleEnabled && s.State != kbScheduleDisabled {
		return fmt.Errorf("%w: State must be %s or %s", ErrValidation, kbScheduleEnabled, kbScheduleDisabled)
	}

	switch s.Interval {
	case kbIntervalDaily:
		return nil
	case kbIntervalHourly:
		return fmt.Errorf("%w: hourly refresh is not enabled for this account", ErrValidation)
	case kbIntervalWeekly:
		if !isKBDayOfWeek(s.DayOfWeek) {
			return fmt.Errorf("%w: a WEEKLY schedule requires RefreshOnDay.DayOfWeek", ErrValidation)
		}
	case kbIntervalMonthly:
		if n, err := strconv.Atoi(
			s.DayOfMonth,
		); s.DayOfMonth != kbLastDayOfMonth &&
			(err != nil || n < 1 || n > kbMaxDayOfMonth) {
			return fmt.Errorf("%w: a MONTHLY schedule requires RefreshOnDay.DayOfMonth of 1-%d or %s",
				ErrValidation, kbMaxDayOfMonth, kbLastDayOfMonth)
		}
	default:
		return fmt.Errorf("%w: Interval %q is not valid", ErrValidation, s.Interval)
	}

	return nil
}

func (b *InMemoryBackend) kbForScheduleLocked(kbID string) (*storedKnowledgeBase, error) {
	k, ok := b.knowledgeBases.Get(knowledgeBaseKey(b.accountID, kbID))
	if !ok {
		return nil, ErrKnowledgeBaseNotFound
	}

	return k, nil
}

// CreateKnowledgeBaseRefreshSchedule adds a schedule; it returns the knowledge base ARN.
func (b *InMemoryBackend) CreateKnowledgeBaseRefreshSchedule(kbID string, s KBRefreshSchedule) (string, error) {
	s.KnowledgeBaseID = kbID
	if err := validateKBSchedule(&s); err != nil {
		return "", err
	}

	b.mu.Lock("CreateKnowledgeBaseRefreshSchedule")
	defer b.mu.Unlock()

	k, err := b.kbForScheduleLocked(kbID)
	if err != nil {
		return "", err
	}

	key := kbRefreshScheduleKey(b.accountID, kbID, s.ScheduleID)
	if b.kbRefreshSchedules.Has(key) {
		return "", fmt.Errorf("%w: schedule %s already exists", ErrKBRefreshScheduleExists, s.ScheduleID)
	}

	b.kbRefreshSchedules.Put(&s)

	return k.Arn, nil
}

// DescribeKnowledgeBaseRefreshSchedule returns one schedule and the knowledge base ARN.
func (b *InMemoryBackend) DescribeKnowledgeBaseRefreshSchedule(
	kbID, scheduleID string,
) (KBRefreshSchedule, string, error) {
	b.mu.RLock("DescribeKnowledgeBaseRefreshSchedule")
	defer b.mu.RUnlock()

	k, err := b.kbForScheduleLocked(kbID)
	if err != nil {
		return KBRefreshSchedule{}, "", err
	}

	s, ok := b.kbRefreshSchedules.Get(kbRefreshScheduleKey(b.accountID, kbID, scheduleID))
	if !ok {
		return KBRefreshSchedule{}, "", fmt.Errorf(
			"%w: schedule %s not found",
			ErrKBRefreshScheduleNotFound,
			scheduleID,
		)
	}

	return *s, k.Arn, nil
}

// ListKnowledgeBaseRefreshSchedules lists a knowledge base's schedules ordered by ID.
func (b *InMemoryBackend) ListKnowledgeBaseRefreshSchedules(
	kbID string,
	maxResults int32,
	nextToken string,
) ([]KBRefreshSchedule, string, string, error) {
	b.mu.RLock("ListKnowledgeBaseRefreshSchedules")
	defer b.mu.RUnlock()

	k, err := b.kbForScheduleLocked(kbID)
	if err != nil {
		return nil, "", "", err
	}

	var all []KBRefreshSchedule

	for _, s := range b.kbRefreshSchedules.All() {
		if s.KnowledgeBaseID == kbID {
			all = append(all, *s)
		}
	}

	sort.Slice(all, func(i, j int) bool { return all[i].ScheduleID < all[j].ScheduleID })

	page, next := paginateOffset(all, maxResults, nextToken)

	return page, next, k.Arn, nil
}

// UpdateKnowledgeBaseRefreshSchedule replaces a schedule's definition.
func (b *InMemoryBackend) UpdateKnowledgeBaseRefreshSchedule(kbID string, s KBRefreshSchedule) (string, error) {
	s.KnowledgeBaseID = kbID
	if err := validateKBSchedule(&s); err != nil {
		return "", err
	}

	b.mu.Lock("UpdateKnowledgeBaseRefreshSchedule")
	defer b.mu.Unlock()

	k, err := b.kbForScheduleLocked(kbID)
	if err != nil {
		return "", err
	}

	if !b.kbRefreshSchedules.Has(kbRefreshScheduleKey(b.accountID, kbID, s.ScheduleID)) {
		return "", fmt.Errorf("%w: schedule %s not found", ErrKBRefreshScheduleNotFound, s.ScheduleID)
	}

	b.kbRefreshSchedules.Put(&s)

	return k.Arn, nil
}

// DeleteKnowledgeBaseRefreshSchedule removes a schedule.
func (b *InMemoryBackend) DeleteKnowledgeBaseRefreshSchedule(kbID, scheduleID string) (string, error) {
	b.mu.Lock("DeleteKnowledgeBaseRefreshSchedule")
	defer b.mu.Unlock()

	k, err := b.kbForScheduleLocked(kbID)
	if err != nil {
		return "", err
	}

	key := kbRefreshScheduleKey(b.accountID, kbID, scheduleID)
	if !b.kbRefreshSchedules.Has(key) {
		return "", fmt.Errorf("%w: schedule %s not found", ErrKBRefreshScheduleNotFound, scheduleID)
	}

	b.kbRefreshSchedules.Delete(key)

	return k.Arn, nil
}

// removeKBRefreshSchedulesLocked drops a deleted knowledge base's schedules.
func (b *InMemoryBackend) removeKBRefreshSchedulesLocked(kbID string) {
	for _, s := range b.kbRefreshSchedules.All() {
		if s.KnowledgeBaseID == kbID {
			b.kbRefreshSchedules.Delete(kbRefreshScheduleKey(b.accountID, kbID, s.ScheduleID))
		}
	}
}
