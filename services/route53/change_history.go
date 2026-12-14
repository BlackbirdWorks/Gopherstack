package route53

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	hostedZoneTierStandard = "STANDARD"
	hostedZoneTierAdvanced = "ADVANCED"

	changeOperationCreateHostedZone = "CreateHostedZone"
	changeOperationChangeRRSets     = "ChangeResourceRecordSets"

	sortOrderAscending  = "ASCENDING"
	sortOrderDescending = "DESCENDING"

	changeBatchDefaultMax = 100
	changeBatchMaxList    = 1000
	rrsetChangeMaxList    = 100
	paginationTokenTTL    = 24 * time.Hour
	tokenParts            = 4
)

// RecordChange is one change inside a recorded change batch.
type RecordChange struct {
	Action            ChangeAction      `json:"action"`
	ResourceRecordSet ResourceRecordSet `json:"resourceRecordSet"`
}

// ChangeBatchRecord is one entry of a hosted zone's change history.
type ChangeBatchRecord struct {
	SubmittedAt  time.Time      `json:"submittedAt"`
	ChangeID     string         `json:"changeId"`
	HostedZoneID string         `json:"hostedZoneId"`
	Operation    string         `json:"operation"`
	Comment      string         `json:"comment,omitempty"`
	RequestID    string         `json:"requestId"`
	Changes      []RecordChange `json:"changes,omitempty"`
}

func changeBatchKeyFn(v *ChangeBatchRecord) string     { return v.HostedZoneID + "/" + v.ChangeID }
func changeBatchZoneKeyFn(v *ChangeBatchRecord) string { return v.HostedZoneID }

// ChangeHistoryQuery filters ListHostedZoneChangeBatches and ListResourceRecordSetChanges.
type ChangeHistoryQuery struct {
	SubmittedAfter  *time.Time
	SubmittedBefore *time.Time
	RecordName      string
	RecordType      string
	SortOrder       string
	StartAfterID    string
	NextToken       string
	MaxResults      int
}

func normalizeHostedZoneTier(tier string) string {
	if tier == "" {
		return hostedZoneTierStandard
	}

	return tier
}

func zoneTierOf(hz *HostedZone) string { return normalizeHostedZoneTier(hz.Tier) }

func validateHostedZoneTier(tier string) error {
	switch tier {
	case "", hostedZoneTierStandard, hostedZoneTierAdvanced:
		return nil
	}

	return fmt.Errorf("%w: HostedZoneTier must be STANDARD or ADVANCED", ErrInvalidInput)
}

func trimChangePrefix(id string) string { return strings.TrimPrefix(id, "/change/") }

func (b *InMemoryBackend) deleteChangeBatchesLocked(zoneID string) {
	for _, rec := range slices.Clone(b.changeBatchesByZone.Get(zoneID)) {
		b.changeBatches.Delete(changeBatchKeyFn(rec))
	}
}

// recordChangeBatchLocked stores a change batch when the zone's tier includes Change History.
// Callers must hold b.mu for writing.
func (b *InMemoryBackend) recordChangeBatchLocked(
	zd *zoneData,
	changeID, operation, comment string,
	changes []Change,
) {
	if zoneTierOf(&zd.zone) != hostedZoneTierAdvanced {
		return
	}

	rec := &ChangeBatchRecord{
		SubmittedAt:  time.Now().UTC(),
		ChangeID:     changeID,
		HostedZoneID: zd.zone.ID,
		Operation:    operation,
		Comment:      comment,
		RequestID:    uuid.NewString(),
	}

	for _, ch := range changes {
		rrs := ch.ResourceRecordSet
		rrs.Records = slices.Clone(rrs.Records)
		rec.Changes = append(rec.Changes, RecordChange{Action: ch.Action, ResourceRecordSet: rrs})
	}

	b.changeBatches.Put(rec)
}

// UpdateHostedZoneTier moves a hosted zone to the STANDARD or ADVANCED tier.
func (b *InMemoryBackend) UpdateHostedZoneTier(zoneID, tier string, dryRun bool) error {
	if tier == "" {
		return fmt.Errorf("%w: HostedZoneTier is required", ErrInvalidInput)
	}

	if err := validateHostedZoneTier(tier); err != nil {
		return err
	}

	b.mu.Lock("UpdateHostedZoneTier")
	defer b.mu.Unlock()

	zd, ok := b.zones.Get(zoneID)
	if !ok {
		return fmt.Errorf("%w: hosted zone %s not found", ErrHostedZoneNotFound, zoneID)
	}

	if dryRun || zoneTierOf(&zd.zone) == tier {
		return nil
	}

	if tier == hostedZoneTierAdvanced {
		now := time.Now().UTC()
		zd.zone.Tier = hostedZoneTierAdvanced
		zd.zone.ChangeHistoryEnabledAt = &now

		return nil
	}

	zd.zone.Tier = ""
	zd.zone.ChangeHistoryEnabledAt = nil
	b.deleteChangeBatchesLocked(zoneID)

	return nil
}

// ChangeHistoryRetentionStart returns when the zone's Change History began, or false when it is off.
func ChangeHistoryRetentionStart(hz *HostedZone) (time.Time, bool) {
	if zoneTierOf(hz) != hostedZoneTierAdvanced || hz.ChangeHistoryEnabledAt == nil {
		return time.Time{}, false
	}

	return *hz.ChangeHistoryEnabledAt, true
}

func (q *ChangeHistoryQuery) fingerprint(zoneID string) string {
	after, before := "", ""
	if q.SubmittedAfter != nil {
		after = q.SubmittedAfter.UTC().Format(time.RFC3339Nano)
	}

	if q.SubmittedBefore != nil {
		before = q.SubmittedBefore.UTC().Format(time.RFC3339Nano)
	}

	sum := sha256.Sum256([]byte(strings.Join(
		[]string{zoneID, after, before, q.RecordName, q.RecordType, q.SortOrder, q.StartAfterID}, "|")))

	return hex.EncodeToString(sum[:8])
}

func encodeChangeToken(zoneID string, offset int, q *ChangeHistoryQuery) string {
	raw := strings.Join([]string{
		strconv.Itoa(offset), q.fingerprint(zoneID), strconv.FormatInt(time.Now().Unix(), 10), zoneID,
	}, "|")

	return base64.StdEncoding.EncodeToString([]byte(raw))
}

// decodeChangeToken returns the page offset a NextToken resumes at.
func decodeChangeToken(zoneID, token string, q *ChangeHistoryQuery) (int, error) {
	if token == "" {
		return 0, nil
	}

	raw, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return 0, fmt.Errorf("%w: NextToken is not valid", ErrInvalidPaginationToken)
	}

	parts := strings.Split(string(raw), "|")
	if len(parts) != tokenParts {
		return 0, fmt.Errorf("%w: NextToken is not valid", ErrInvalidPaginationToken)
	}

	offset, offErr := strconv.Atoi(parts[0])
	issued, issuedErr := strconv.ParseInt(parts[2], 10, 64)

	if offErr != nil || issuedErr != nil || offset < 0 || parts[3] != zoneID {
		return 0, fmt.Errorf("%w: NextToken is not valid", ErrInvalidPaginationToken)
	}

	if time.Since(time.Unix(issued, 0)) > paginationTokenTTL {
		return 0, fmt.Errorf("%w: NextToken has expired", ErrInvalidPaginationToken)
	}

	if parts[1] != q.fingerprint(zoneID) {
		return 0, fmt.Errorf("%w: request parameters must match those of the request that returned NextToken",
			ErrInvalidInput)
	}

	return offset, nil
}

// changeHistoryZoneLocked returns the zone and its retention start; ErrFeatureNotEnabled when off.
func (b *InMemoryBackend) changeHistoryZoneLocked(zoneID string) (*zoneData, time.Time, error) {
	zd, ok := b.zones.Get(zoneID)
	if !ok {
		return nil, time.Time{}, fmt.Errorf("%w: hosted zone %s not found", ErrHostedZoneNotFound, zoneID)
	}

	since, enabled := ChangeHistoryRetentionStart(&zd.zone)
	if !enabled {
		return nil, time.Time{}, fmt.Errorf(
			"%w: Change History is not turned on for hosted zone %s", ErrFeatureNotEnabled, zoneID)
	}

	return zd, since, nil
}

func validateChangeHistoryRange(q *ChangeHistoryQuery, since time.Time) error {
	if q.SubmittedAfter != nil && q.SubmittedAfter.Before(since) {
		return fmt.Errorf("%w: SubmittedAfter must not be earlier than %s",
			ErrInvalidInput, since.Format(time.RFC3339Nano))
	}

	floor := since
	if q.SubmittedAfter != nil {
		floor = *q.SubmittedAfter
	}

	if q.SubmittedBefore != nil && q.SubmittedBefore.Before(floor.Add(time.Millisecond)) {
		return fmt.Errorf("%w: SubmittedBefore must be at least one millisecond after the start of the range",
			ErrInvalidInput)
	}

	switch q.SortOrder {
	case "", sortOrderAscending, sortOrderDescending:
	default:
		return fmt.Errorf("%w: SortOrder must be ASCENDING or DESCENDING", ErrInvalidInput)
	}

	return nil
}

// selectBatchesLocked returns the zone's retained batches in the requested order.
func (b *InMemoryBackend) selectBatchesLocked(
	zoneID string,
	since time.Time,
	q *ChangeHistoryQuery,
) []*ChangeBatchRecord {
	var out []*ChangeBatchRecord

	for _, rec := range b.changeBatchesByZone.Get(zoneID) {
		if rec.SubmittedAt.Before(since) {
			continue
		}

		if q.SubmittedAfter != nil && rec.SubmittedAt.Before(*q.SubmittedAfter) {
			continue
		}

		if q.SubmittedBefore != nil && !rec.SubmittedAt.Before(*q.SubmittedBefore) {
			continue
		}

		out = append(out, rec)
	}

	slices.SortFunc(out, func(a, c *ChangeBatchRecord) int {
		if d := a.SubmittedAt.Compare(c.SubmittedAt); d != 0 {
			return d
		}

		return strings.Compare(a.ChangeID, c.ChangeID)
	})

	if q.SortOrder != sortOrderAscending {
		slices.Reverse(out)
	}

	return out
}

func cloneBatch(rec *ChangeBatchRecord) ChangeBatchRecord {
	cp := *rec
	cp.Changes = make([]RecordChange, len(rec.Changes))

	for i, ch := range rec.Changes {
		cp.Changes[i] = ch
		cp.Changes[i].ResourceRecordSet.Records = slices.Clone(ch.ResourceRecordSet.Records)
	}

	return cp
}

// ListHostedZoneChangeBatches pages a zone's change history.
func (b *InMemoryBackend) ListHostedZoneChangeBatches(
	zoneID string,
	q ChangeHistoryQuery,
) ([]ChangeBatchRecord, string, error) {
	b.mu.RLock("ListHostedZoneChangeBatches")
	defer b.mu.RUnlock()

	_, since, err := b.changeHistoryZoneLocked(zoneID)
	if err != nil {
		return nil, "", err
	}

	if q.StartAfterID != "" &&
		(q.SortOrder != sortOrderAscending || q.SubmittedAfter != nil || q.SubmittedBefore != nil) {
		return nil, "", fmt.Errorf(
			"%w: StartAfterChangeId requires SortOrder ASCENDING and no SubmittedAfter or SubmittedBefore",
			ErrInvalidInput,
		)
	}

	if err = validateChangeHistoryRange(&q, since); err != nil {
		return nil, "", err
	}

	offset, err := decodeChangeToken(zoneID, q.NextToken, &q)
	if err != nil {
		return nil, "", err
	}

	all := b.selectBatchesLocked(zoneID, since, &q)

	if q.StartAfterID != "" {
		idx := slices.IndexFunc(
			all,
			func(r *ChangeBatchRecord) bool { return r.ChangeID == trimChangePrefix(q.StartAfterID) },
		)
		if idx < 0 {
			return nil, "", fmt.Errorf(
				"%w: StartAfterChangeId is not in the retained change history of this hosted zone",
				ErrInvalidInput,
			)
		}

		all = all[idx+1:]
	}

	limit := q.MaxResults
	if limit <= 0 {
		limit = changeBatchDefaultMax
	}

	limit = min(limit, changeBatchMaxList)

	out, next := pageChanges(all, offset, limit, zoneID, &q, cloneBatch)

	return out, next, nil
}

func pageChanges[T any, R any](
	all []T, offset, limit int, zoneID string, q *ChangeHistoryQuery, conv func(T) R,
) ([]R, string) {
	if offset > len(all) {
		offset = len(all)
	}

	end := min(offset+limit, len(all))
	out := make([]R, 0, end-offset)

	for _, v := range all[offset:end] {
		out = append(out, conv(v))
	}

	next := ""
	if end < len(all) {
		next = encodeChangeToken(zoneID, end, q)
	}

	return out, next
}

// GetHostedZoneChangeBatch returns one retained change batch of the zone.
func (b *InMemoryBackend) GetHostedZoneChangeBatch(zoneID, changeID string) (*ChangeBatchRecord, error) {
	b.mu.RLock("GetHostedZoneChangeBatch")
	defer b.mu.RUnlock()

	_, since, err := b.changeHistoryZoneLocked(zoneID)
	if err != nil {
		return nil, err
	}

	rec, ok := b.changeBatches.Get(zoneID + "/" + trimChangePrefix(changeID))
	if !ok || rec.SubmittedAt.Before(since) {
		return nil, fmt.Errorf("%w: change %s is not in the change history of hosted zone %s",
			ErrChangeNotFound, changeID, zoneID)
	}

	cp := cloneBatch(rec)

	return &cp, nil
}

// RecordSetChangeEntry is one change in ListResourceRecordSetChanges, flattened with its batch metadata.
type RecordSetChangeEntry struct {
	SubmittedAt       time.Time
	ChangeID          string
	Operation         string
	RequestID         string
	Action            ChangeAction
	ResourceRecordSet ResourceRecordSet
}

// ListResourceRecordSetChanges pages the individual changes in a zone's change history.
func (b *InMemoryBackend) ListResourceRecordSetChanges(
	zoneID string,
	q ChangeHistoryQuery,
) ([]RecordSetChangeEntry, string, error) {
	if (q.RecordName == "") != (q.RecordType == "") {
		return nil, "", fmt.Errorf("%w: RecordName and RecordType must be specified together", ErrInvalidInput)
	}

	b.mu.RLock("ListResourceRecordSetChanges")
	defer b.mu.RUnlock()

	zd, since, err := b.changeHistoryZoneLocked(zoneID)
	if err != nil {
		return nil, "", err
	}

	if err = validateChangeHistoryRange(&q, since); err != nil {
		return nil, "", err
	}

	if q.RecordName != "" {
		q.RecordName = normaliseName(q.RecordName)
		if err = validateChangeZone(zd, ResourceRecordSet{Name: q.RecordName}); err != nil {
			return nil, "", fmt.Errorf(
				"%w: RecordName must be the hosted zone name or a subdomain of it",
				ErrInvalidInput,
			)
		}
	}

	offset, err := decodeChangeToken(zoneID, q.NextToken, &q)
	if err != nil {
		return nil, "", err
	}

	var entries []RecordSetChangeEntry

	for _, rec := range b.selectBatchesLocked(zoneID, since, &q) {
		for _, ch := range rec.Changes {
			if q.RecordName != "" &&
				(ch.ResourceRecordSet.Name != q.RecordName || ch.ResourceRecordSet.Type != q.RecordType) {
				continue
			}

			rrs := ch.ResourceRecordSet
			rrs.Records = slices.Clone(rrs.Records)
			entries = append(entries, RecordSetChangeEntry{
				SubmittedAt: rec.SubmittedAt, ChangeID: rec.ChangeID, Operation: rec.Operation,
				RequestID: rec.RequestID, Action: ch.Action, ResourceRecordSet: rrs,
			})
		}
	}

	limit := q.MaxResults
	if limit <= 0 {
		limit = rrsetChangeMaxList
	}

	limit = min(limit, rrsetChangeMaxList)

	out, next := pageChanges(
		entries,
		offset,
		limit,
		zoneID,
		&q,
		func(e RecordSetChangeEntry) RecordSetChangeEntry { return e },
	)

	return out, next, nil
}
