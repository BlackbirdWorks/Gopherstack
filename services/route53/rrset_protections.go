package route53

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	maxProtectionsPerRequest = 100
	maxProtectionComment     = 256
	protectionListDefaultMax = 300

	protectionCodeInvalidInput   = "InvalidInput"
	protectionCodeAlreadyExists  = "ProtectionAlreadyExists"
	protectionCodeNotFound       = "ProtectionNotFound"
	protectionDuplicateEntryText = "the same name and type appear more than once in the request"
)

// RecordSetProtection blocks changes to the record sets of one name and type in a hosted zone.
type RecordSetProtection struct {
	CreatedAt    time.Time `json:"createdAt"`
	HostedZoneID string    `json:"hostedZoneId"`
	RecordName   string    `json:"recordName"`
	RecordType   string    `json:"recordType"`
	Comment      string    `json:"comment,omitempty"`
}

// ProtectionEntry is one name/type (and optional comment) in a protection request.
type ProtectionEntry struct {
	RecordName string
	RecordType string
	Comment    string
}

// ProtectionFailure describes one entry a protection request could not process.
type ProtectionFailure struct {
	Code       string
	Message    string
	RecordName string
	RecordType string
}

// ProtectionBatchError is the error for a rejected protection batch: either
// ErrProtectionAlreadyExists (every entry already protected) or
// ErrInvalidProtectionBatch with per-entry failures.
type ProtectionBatchError struct {
	Cause    error
	Failures []ProtectionFailure
}

// ErrInvalidProtectionBatch maps to InvalidResourceRecordSetProtectionBatch.
var ErrInvalidProtectionBatch = errors.New("InvalidResourceRecordSetProtectionBatch")

func (e *ProtectionBatchError) Error() string { return e.Cause.Error() }
func (e *ProtectionBatchError) Unwrap() error { return e.Cause }

func protectionKey(zoneID, name, rrType string) string { return zoneID + "|" + rrType + "|" + name }

func protectionKeyFn(v *RecordSetProtection) string {
	return protectionKey(v.HostedZoneID, v.RecordName, v.RecordType)
}

func protectionZoneKeyFn(v *RecordSetProtection) string { return v.HostedZoneID }

func (b *InMemoryBackend) zoneProtectionsLen(zoneID string) int {
	return len(b.protectionsByZone.Get(zoneID))
}

// protectedRecordTypes are the types a protection can target.
func protectableType(rrType string) bool {
	return validRecordTypes[rrType] && rrType != "DNAME"
}

func validateProtectionEntry(zd *zoneData, e ProtectionEntry) (string, bool) {
	name := normaliseName(e.RecordName)

	switch {
	case e.RecordName == "" || validateDomainName(e.RecordName) != nil:
		return "the name is not a valid DNS name", false
	case name != zd.zone.Name && !strings.HasSuffix(name, "."+zd.zone.Name):
		return "the name is not in the hosted zone", false
	case !protectableType(e.RecordType):
		return "the record type can't be protected", false
	case len(e.Comment) > maxProtectionComment:
		return "the comment is longer than 256 characters", false
	}

	return "", true
}

func entryFailure(e ProtectionEntry, code, msg string) ProtectionFailure {
	return ProtectionFailure{
		Code:       code,
		Message:    msg,
		RecordName: normaliseName(e.RecordName),
		RecordType: e.RecordType,
	}
}

// CreateResourceRecordSetProtections atomically creates protections for a hosted zone.
func (b *InMemoryBackend) CreateResourceRecordSetProtections(zoneID string, entries []ProtectionEntry) error {
	if len(entries) == 0 || len(entries) > maxProtectionsPerRequest {
		return fmt.Errorf(
			"%w: Protections must contain between 1 and %d entries",
			ErrInvalidInput,
			maxProtectionsPerRequest,
		)
	}

	b.mu.Lock("CreateResourceRecordSetProtections")
	defer b.mu.Unlock()

	zd, ok := b.zones.Get(zoneID)
	if !ok {
		return fmt.Errorf("%w: hosted zone %s not found", ErrHostedZoneNotFound, zoneID)
	}

	var invalid []ProtectionFailure

	seen := map[string]bool{}

	for _, e := range entries {
		key := protectionKey(zoneID, normaliseName(e.RecordName), e.RecordType)
		if msg, valid := validateProtectionEntry(zd, e); !valid {
			invalid = append(invalid, entryFailure(e, protectionCodeInvalidInput, msg))

			continue
		}

		if seen[key] {
			invalid = append(invalid, entryFailure(e, protectionCodeInvalidInput, protectionDuplicateEntryText))

			continue
		}

		seen[key] = true
	}

	if len(invalid) > 0 {
		return &ProtectionBatchError{Cause: ErrInvalidProtectionBatch, Failures: invalid}
	}

	var existing []ProtectionFailure

	for _, e := range entries {
		if b.protections.Has(protectionKey(zoneID, normaliseName(e.RecordName), e.RecordType)) {
			existing = append(
				existing,
				entryFailure(e, protectionCodeAlreadyExists, "a protection already exists for the name and type"),
			)
		}
	}

	switch {
	case len(existing) == len(entries):
		return &ProtectionBatchError{Cause: ErrProtectionAlreadyExists, Failures: existing}
	case len(existing) > 0:
		return &ProtectionBatchError{Cause: ErrInvalidProtectionBatch, Failures: existing}
	}

	now := time.Now().UTC()

	for _, e := range entries {
		b.protections.Put(&RecordSetProtection{
			CreatedAt: now, HostedZoneID: zoneID, RecordName: normaliseName(e.RecordName),
			RecordType: e.RecordType, Comment: e.Comment,
		})
	}

	return nil
}

// DeleteResourceRecordSetProtections atomically deletes protections from a hosted zone.
func (b *InMemoryBackend) DeleteResourceRecordSetProtections(zoneID string, keys []ProtectionEntry) error {
	if len(keys) == 0 || len(keys) > maxProtectionsPerRequest {
		return fmt.Errorf(
			"%w: Protections must contain between 1 and %d entries",
			ErrInvalidInput,
			maxProtectionsPerRequest,
		)
	}

	b.mu.Lock("DeleteResourceRecordSetProtections")
	defer b.mu.Unlock()

	if !b.zones.Has(zoneID) {
		return fmt.Errorf("%w: hosted zone %s not found", ErrHostedZoneNotFound, zoneID)
	}

	var failures []ProtectionFailure

	seen := map[string]bool{}

	for _, k := range keys {
		key := protectionKey(zoneID, normaliseName(k.RecordName), k.RecordType)

		switch {
		case seen[key]:
			failures = append(failures, entryFailure(k, protectionCodeInvalidInput, protectionDuplicateEntryText))
		case !b.protections.Has(key):
			failures = append(
				failures,
				entryFailure(k, protectionCodeNotFound, "no protection exists for the name and type"),
			)
		}

		seen[key] = true
	}

	if len(failures) > 0 {
		return &ProtectionBatchError{Cause: ErrInvalidProtectionBatch, Failures: failures}
	}

	for k := range seen {
		b.protections.Delete(k)
	}

	return nil
}

// ListResourceRecordSetProtections pages a zone's protections ordered like ListResourceRecordSets.
func (b *InMemoryBackend) ListResourceRecordSetProtections(
	zoneID, startName, startType, nextToken string,
	maxResults int,
) (page.Page[RecordSetProtection], error) {
	if startType != "" && startName == "" {
		return page.Page[RecordSetProtection]{}, fmt.Errorf(
			"%w: StartRecordType requires StartRecordName",
			ErrInvalidInput,
		)
	}

	if nextToken != "" {
		if err := page.ValidateToken(nextToken); err != nil {
			return page.Page[RecordSetProtection]{}, fmt.Errorf("%w: NextToken is not valid", ErrInvalidPaginationToken)
		}

		startName, startType = "", ""
	}

	b.mu.RLock("ListResourceRecordSetProtections")
	defer b.mu.RUnlock()

	if !b.zones.Has(zoneID) {
		return page.Page[RecordSetProtection]{}, fmt.Errorf(
			"%w: hosted zone %s not found",
			ErrHostedZoneNotFound,
			zoneID,
		)
	}

	all := make([]RecordSetProtection, 0, len(b.protectionsByZone.Get(zoneID)))
	for _, p := range b.protectionsByZone.Get(zoneID) {
		all = append(all, *p)
	}

	slices.SortFunc(all, func(a, c RecordSetProtection) int {
		if d := strings.Compare(dnsOrderKey(a.RecordName), dnsOrderKey(c.RecordName)); d != 0 {
			return d
		}

		return strings.Compare(a.RecordType, c.RecordType)
	})

	if startName != "" {
		name := normaliseName(startName)
		all = slices.DeleteFunc(all, func(p RecordSetProtection) bool {
			k, sk := dnsOrderKey(p.RecordName), dnsOrderKey(name)
			if k != sk {
				return k < sk
			}

			return startType != "" && p.RecordType < startType
		})
	}

	return page.New(all, nextToken, maxResults, protectionListDefaultMax), nil
}

// checkProtectedChangesLocked rejects a change batch that touches a protected name and type.
func (b *InMemoryBackend) checkProtectedChangesLocked(zoneID string, changes []Change) error {
	for _, ch := range changes {
		key := protectionKey(zoneID, normaliseName(ch.ResourceRecordSet.Name), ch.ResourceRecordSet.Type)
		if p, ok := b.protections.Get(key); ok {
			msg := fmt.Sprintf("Tried to change resource record set [name='%s', type='%s'] but it is protected",
				p.RecordName, p.RecordType)
			if p.Comment != "" {
				msg += ": " + p.Comment
			}

			return fmt.Errorf("%w: %s", ErrInvalidAction, msg)
		}
	}

	return nil
}
