package azureblob

import (
	"bytes"
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// Values of x-ms-sequence-number-action.
const (
	SeqActionMax       = "max"
	SeqActionUpdate    = "update"
	SeqActionIncrement = "increment"

	headerSeqAction   = "X-Ms-Sequence-Number-Action"
	headerSeqLE       = "X-Ms-If-Sequence-Number-Le"
	headerSeqLT       = "X-Ms-If-Sequence-Number-Lt"
	headerSeqEQ       = "X-Ms-If-Sequence-Number-Eq"
	querySnapshotPrev = "prevsnapshot"
)

func errSeqCondition() *StorageError {
	return storageErr(http.StatusPreconditionFailed, "SequenceNumberConditionNotMet",
		"The sequence number condition specified was not met.")
}

// checkSequence evaluates the x-ms-if-sequence-number-* conditions against the blob's sequence number.
func (p Precond) checkSequence(cur int64) error {
	if (p.SeqLE != nil && cur > *p.SeqLE) || (p.SeqLT != nil && cur >= *p.SeqLT) ||
		(p.SeqEQ != nil && cur != *p.SeqEQ) {
		return errSeqCondition()
	}

	return nil
}

// sequenceFromRequest reads the x-ms-if-sequence-number-* headers into p.
func sequenceFromRequest(r *http.Request, p *Precond) *apiError {
	for name, dst := range map[string]**int64{headerSeqLE: &p.SeqLE, headerSeqLT: &p.SeqLT, headerSeqEQ: &p.SeqEQ} {
		raw := r.Header.Get(name)
		if raw == "" {
			continue
		}

		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			return errInvalidHeader(name)
		}

		*dst = &n
	}

	return nil
}

// SetSequenceNumber applies x-ms-sequence-number-action to a page blob. max and update need a value; increment
// refuses one.
func (b *InMemoryBackend) SetSequenceNumber(
	container, blob, action string, value *int64, pre ...Precond,
) (BlobInfo, error) {
	b.mu.Lock("SetSequenceNumber")
	defer b.mu.Unlock()

	s, err := b.writableBlobLocked(container, blob, firstPre(pre), true)
	if err != nil {
		return BlobInfo{}, err
	}

	if s.BlobType != BlobTypePage {
		return BlobInfo{}, errInvalidBlobType()
	}

	switch strings.ToLower(action) {
	case SeqActionMax, SeqActionUpdate:
		if value == nil {
			return BlobInfo{}, storageErr(http.StatusBadRequest, "MissingRequiredHeader",
				"An HTTP header that's mandatory for this request is not specified (x-ms-blob-sequence-number).")
		}

		if strings.EqualFold(action, SeqActionUpdate) || *value > s.SequenceNumber {
			s.SequenceNumber = *value
		}
	case SeqActionIncrement:
		if value != nil {
			return BlobInfo{}, storageErr(http.StatusBadRequest, "InvalidHeaderValue",
				"The sequence number must not be specified with the increment action.")
		}

		s.SequenceNumber++
	default:
		return BlobInfo{}, storageErr(http.StatusBadRequest, "InvalidHeaderValue",
			"The value for one of the HTTP headers is not in the correct format (x-ms-sequence-number-action).")
	}

	b.touchBlobLocked(s)

	return s.info(b.now()), nil
}

// PageDiff is the result of Get Page Ranges Diff: pages written since the previous snapshot and pages cleared.
type PageDiff struct {
	Changed []PageRange
	Cleared []PageRange
}

// readPages assembles [start,end] of a page blob, zero for unwritten pages.
func (b *storedBlob) readPages(start, end int64) []byte {
	out := make([]byte, end-start+1)

	for _, e := range b.Pages {
		eEnd := e.Offset + int64(len(e.Data))
		if eEnd <= start || e.Offset > end {
			continue
		}

		lo := max(e.Offset, start)
		hi := min(eEnd, end+1)
		copy(out[lo-start:], e.Data[lo-e.Offset:hi-e.Offset])
	}

	return out
}

// rangeSubtract returns the parts of in not covered by minus.
func rangeSubtract(in []PageRange, minus []PageRange) []PageRange {
	out := in

	for _, m := range minus {
		var next []PageRange

		for _, r := range out {
			if m.End < r.Start || m.Start > r.End {
				next = append(next, r)

				continue
			}

			if m.Start > r.Start {
				next = append(next, PageRange{Start: r.Start, End: m.Start - 1})
			}

			if m.End < r.End {
				next = append(next, PageRange{Start: m.End + 1, End: r.End})
			}
		}

		out = next
	}

	return out
}

func rangeIntersect(a, b []PageRange) []PageRange {
	var out []PageRange

	for _, x := range a {
		for _, y := range b {
			lo, hi := max(x.Start, y.Start), min(x.End, y.End)
			if lo <= hi {
				out = append(out, PageRange{Start: lo, End: hi})
			}
		}
	}

	return out
}

func mergeAdjacent(in []PageRange) []PageRange {
	var out []PageRange

	for _, r := range in {
		if n := len(out); n > 0 && out[n-1].End+1 == r.Start {
			out[n-1].End = r.End

			continue
		}

		out = append(out, r)
	}

	return out
}

// GetPageRangesDiff lists the pages of a page blob (or snapshot) that differ from an earlier snapshot: Changed
// holds pages that are valid now and are new or hold different bytes, Cleared pages that were valid then and are
// not now. The bytes are compared rather than the write history.
func (b *InMemoryBackend) GetPageRangesDiff(
	container, blob, snapshot, prevSnapshot string, from, to *int64, pre ...Precond,
) (PageDiff, BlobInfo, error) {
	b.mu.RLock("GetPageRangesDiff")
	defer b.mu.RUnlock()

	cur, err := b.readableLocked(container, blob, snapshot, firstPre(pre))
	if err != nil {
		return PageDiff{}, BlobInfo{}, err
	}

	if cur.BlobType != BlobTypePage {
		return PageDiff{}, BlobInfo{}, errInvalidBlobType()
	}

	base := b.containers[container].Blobs[blob]

	prev, ok := base.Snapshots[prevSnapshot]
	if !ok {
		return PageDiff{}, BlobInfo{}, storageErr(http.StatusConflict, "PreviousSnapshotNotFound",
			"The previous snapshot specified for the diff does not exist.")
	}

	if snapshot != "" && prevSnapshot >= snapshot {
		return PageDiff{}, BlobInfo{}, storageErr(http.StatusBadRequest, "PreviousSnapshotCannotBeNewer",
			"The previous snapshot is newer than the snapshot being compared.")
	}

	lo, hi := int64(0), cur.PageLength-1
	if from != nil {
		lo = *from
	}

	if to != nil {
		hi = *to
	}

	if lo < 0 || hi < lo || hi >= cur.PageLength {
		return PageDiff{}, BlobInfo{}, errInvalidPageRange()
	}

	window := []PageRange{{Start: lo, End: hi}}
	curRanges := rangeIntersect(cur.ranges(), window)
	prevRanges := rangeIntersect(prev.ranges(), window)

	diff := PageDiff{
		Changed: rangeSubtract(curRanges, prevRanges),
		Cleared: rangeSubtract(prevRanges, curRanges),
	}

	for _, both := range rangeIntersect(curRanges, prevRanges) {
		diff.Changed = append(diff.Changed, differingPages(cur, prev, both)...)
	}

	diff.Changed = mergeAdjacent(sortRanges(diff.Changed))
	diff.Cleared = mergeAdjacent(sortRanges(diff.Cleared))

	return diff, cur.info(b.now()), nil
}

func sortRanges(in []PageRange) []PageRange {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b PageRange) int { return cmp.Compare(a.Start, b.Start) })

	return out
}

// differingPages returns the 512-byte pages inside r whose bytes differ between the two blobs.
func differingPages(cur, prev *storedBlob, r PageRange) []PageRange {
	a, p := cur.readPages(r.Start, r.End), prev.readPages(r.Start, r.End)

	var out []PageRange

	for off := int64(0); off < int64(len(a)); off += PageSize {
		if bytes.Equal(a[off:off+PageSize], p[off:off+PageSize]) {
			continue
		}

		out = append(out, PageRange{Start: r.Start + off, End: r.Start + off + PageSize - 1})
	}

	return out
}
