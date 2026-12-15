package kinesisanalyticsv2

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

// SnapshotView is an enhanced snapshot with its derived status.
type SnapshotView struct {
	Status string
	EnhancedSnapshot
}

// SnapshotOperationView is a snapshot operation with its derived status.
type SnapshotOperationView struct {
	Status string
	SnapshotOperation
}

// SnapshotListFilter holds the mutually exclusive ListSnapshots filters.
type SnapshotListFilter struct {
	SourceApplicationName string
	Initiator             string
	InitiatorOperation    string
	Status                string
}

func viewSnapshot(s *EnhancedSnapshot, now time.Time) SnapshotView {
	cp := *s
	cp.Tags = cloneTags(s.Tags)

	return SnapshotView{EnhancedSnapshot: cp, Status: s.StatusAt(now)}
}

func viewOperation(o *SnapshotOperation, now time.Time) SnapshotOperationView {
	return SnapshotOperationView{SnapshotOperation: *o, Status: o.StatusAt(now)}
}

// EndTime reports when the operation finished; zero while in progress.
func (v SnapshotOperationView) EndTime() time.Time {
	if v.Status == snapOpStatusInProgress {
		return time.Time{}
	}

	return v.SettleAt
}

// DescribeSnapshot returns one enhanced snapshot.
func (b *InMemoryBackend) DescribeSnapshot(ctx context.Context, name string) (SnapshotView, error) {
	region := getRegion(ctx, b.defaultRegion)
	now := time.Now().UTC()

	b.settleSnapshotOps(ctx)

	b.mu.RLock("DescribeSnapshot")
	defer b.mu.RUnlock()

	s, err := b.visibleSnapshotLocked(region, name, now)
	if err != nil {
		return SnapshotView{}, err
	}

	return viewSnapshot(s, now), nil
}

// DescribeSnapshotOperation returns one operation recorded against a snapshot.
func (b *InMemoryBackend) DescribeSnapshotOperation(
	ctx context.Context, name, operationID string,
) (SnapshotOperationView, error) {
	region := getRegion(ctx, b.defaultRegion)
	now := time.Now().UTC()

	b.settleSnapshotOps(ctx)

	b.mu.RLock("DescribeSnapshotOperation")
	defer b.mu.RUnlock()

	if _, err := b.visibleSnapshotLocked(region, name, now); err != nil {
		return SnapshotOperationView{}, err
	}

	op, ok := b.snapshotOperations.Get(enhancedSnapshotKey(region, name) + "#" + operationID)
	if !ok {
		return SnapshotOperationView{}, fmt.Errorf("%w: operation %s not found", ErrNotFound, operationID)
	}

	return viewOperation(op, now), nil
}

func validInitiators() []string { return []string{initiatorUser, "SYSTEM"} }

func validInitiatorOps() []string {
	return []string{snapOpCreate, snapOpImport, "SystemCreateSnapshot"}
}

func validSnapStatuses() []string {
	return []string{snapshotStatusCreating, snapshotStatusReady, snapshotStatusDeleting, operationFailed}
}

func validSnapOps() []string {
	return []string{snapOpCreate, snapOpDelete, snapOpImport, snapOpExport, "SystemCreateSnapshot"}
}

func validSnapOpStatuses() []string {
	return []string{snapOpStatusInProgress, snapOpStatusSuccessful, operationFailed, "CANCELLED"}
}

func checkEnum(field, value string, allowed []string) error {
	if value != "" && !slices.Contains(allowed, value) {
		return fmt.Errorf("%w: unsupported %s %q", ErrValidation, field, value)
	}

	return nil
}

func countSet(vals ...string) int {
	n := 0

	for _, v := range vals {
		if v != "" {
			n++
		}
	}

	return n
}

// ListSnapshots lists enhanced snapshots, newest first.
func (b *InMemoryBackend) ListSnapshots(
	ctx context.Context, f SnapshotListFilter, nextToken string, limit int,
) ([]SnapshotView, string, error) {
	if countSet(f.SourceApplicationName, f.Initiator, f.InitiatorOperation, f.Status) > 1 {
		return nil, "", fmt.Errorf("%w: specify at most one filter", ErrValidation)
	}

	for _, c := range []error{
		checkEnum("SnapshotInitiator", f.Initiator, validInitiators()),
		checkEnum("SnapshotInitiatorOperation", f.InitiatorOperation, validInitiatorOps()),
		checkEnum("SnapshotStatus", f.Status, validSnapStatuses()),
	} {
		if c != nil {
			return nil, "", c
		}
	}

	region := getRegion(ctx, b.defaultRegion)
	now := time.Now().UTC()

	b.settleSnapshotOps(ctx)

	b.mu.RLock("ListSnapshots")
	defer b.mu.RUnlock()

	var out []SnapshotView

	for _, s := range b.enhancedSnapshots.All() {
		if s.Region != region || s.goneAt(now) {
			continue
		}

		v := viewSnapshot(s, now)
		if matchesSnapshotFilter(&v, f) {
			out = append(out, v)
		}
	}

	slices.SortFunc(out, func(a, c SnapshotView) int {
		if r := c.CreatedAt.Compare(a.CreatedAt); r != 0 {
			return r
		}

		return cmp.Compare(a.Name, c.Name)
	})

	p := page.New(out, nextToken, limit, kav2DefaultPageSize)

	return p.Data, p.Next, nil
}

func matchesSnapshotFilter(v *SnapshotView, f SnapshotListFilter) bool {
	switch {
	case f.SourceApplicationName != "":
		return v.SourceApplicationName == f.SourceApplicationName
	case f.Initiator != "":
		return v.Initiator == f.Initiator
	case f.InitiatorOperation != "":
		return v.InitiatorOperation == f.InitiatorOperation
	case f.Status != "":
		return v.Status == f.Status
	}

	return true
}

// ListSnapshotOperations lists the operations of a snapshot, oldest first.
func (b *InMemoryBackend) ListSnapshotOperations(
	ctx context.Context, name, operation, status, nextToken string, limit int,
) ([]SnapshotOperationView, string, error) {
	if countSet(operation, status) > 1 {
		return nil, "", fmt.Errorf(
			"%w: specify only one of SnapshotOperation or SnapshotOperationStatus",
			ErrValidation,
		)
	}

	if err := checkEnum("SnapshotOperation", operation, validSnapOps()); err != nil {
		return nil, "", err
	}

	if err := checkEnum("SnapshotOperationStatus", status, validSnapOpStatuses()); err != nil {
		return nil, "", err
	}

	region := getRegion(ctx, b.defaultRegion)
	now := time.Now().UTC()

	b.settleSnapshotOps(ctx)

	b.mu.RLock("ListSnapshotOperations")
	defer b.mu.RUnlock()

	if _, err := b.visibleSnapshotLocked(region, name, now); err != nil {
		return nil, "", err
	}

	var out []SnapshotOperationView

	for _, op := range b.snapshotOperationsBySnapshot.Get(enhancedSnapshotKey(region, name)) {
		v := viewOperation(op, now)
		if (operation == "" || v.Operation == operation) && (status == "" || v.Status == status) {
			out = append(out, v)
		}
	}

	slices.SortFunc(out, func(a, c SnapshotOperationView) int {
		if r := a.StartTime.Compare(c.StartTime); r != 0 {
			return r
		}

		if r := cmp.Compare(len(a.ID), len(c.ID)); r != 0 {
			return r
		}

		return cmp.Compare(a.ID, c.ID)
	})

	p := page.New(out, nextToken, limit, kav2DefaultPageSize)

	return p.Data, p.Next, nil
}
