package s3tables

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	managedByServiceS3 = "s3.amazonaws.com"

	replicaFailureNotReplica = "The destination table is no longer a replica of the source table."
	replicaFailureMissing    = "The destination table does not exist."
)

// ReplicationDestinationStatus is one destination of GetTableReplicationStatus.
type ReplicationDestinationStatus struct {
	DestinationTableBucketARN string
	DestinationTableARN       string
	Status                    string
	FailureMessage            string
}

// replicateLocked creates a replica of src in every in-process destination bucket of rules.
// Callers hold muBuckets (R), muNamespaces, muTables and muState (W).
func (b *InMemoryBackend) replicateLocked(src *Table, rules []ReplicationRule) {
	seen := map[string]bool{}
	nsStr := joinNamespace(src.Namespace)

	for _, rule := range rules {
		for _, dest := range rule.Destinations {
			destARN := dest.DestinationTableBucketARN
			if seen[destARN] || destARN == src.TableBucketARN {
				continue
			}

			seen[destARN] = true

			tb, ok := b.tableBuckets.Get(destARN)
			if !ok {
				continue
			}

			b.ensureReplicaLocked(src, tb, nsStr)
		}
	}
}

func (b *InMemoryBackend) ensureReplicaLocked(src *Table, tb *TableBucket, nsStr string) {
	key := namespaceKey(tb.ARN, nsStr)
	if !b.namespaces.Has(key) {
		b.namespaces.Put(&Namespace{
			Namespace:      cloneStringSlice(src.Namespace),
			TableBucketARN: tb.ARN,
			TableBucketID:  tb.BucketID,
			OwnerAccountID: b.accountID,
			CreatedBy:      b.accountID,
			CreatedAt:      time.Now().UTC(),
			NamespaceID:    uuid.NewString(),
		})
	}

	if _, exists := b.tableByComposite(tb.ARN, nsStr, src.Name); exists {
		return
	}

	now := time.Now().UTC()
	replica := &Table{
		ARN:                      b.TableARN(tb.Name, nsStr, src.Name),
		Name:                     src.Name,
		Namespace:                cloneStringSlice(src.Namespace),
		TableBucketARN:           tb.ARN,
		TableBucketID:            tb.BucketID,
		Format:                   src.Format,
		VersionToken:             uuid.NewString(),
		WarehouseLocation:        "s3://" + warehouseBucketName(tb.BucketID) + "/" + nsStr + "/" + src.Name,
		CreatedAt:                now,
		ModifiedAt:               now,
		OwnerAccountID:           b.accountID,
		StorageClass:             tb.StorageClass,
		Metadata:                 cloneAnyMap(src.Metadata),
		MaintenanceConfiguration: defaultMaintenanceConfiguration(),
		ReplicaOf:                src.ARN,
	}

	if loc, err := b.materializeMetadata(replica, tb.BucketID); err == nil {
		replica.MetadataLocation = loc
	}

	b.tables.Put(replica)
}

// DisassociateTableReplication makes a replica table standalone and writable.
func (b *InMemoryBackend) DisassociateTableReplication(tableArn string) error {
	b.muTables.Lock("DisassociateTableReplication")
	defer b.muTables.Unlock()

	t, ok := b.tables.Get(tableArn)
	if !ok {
		return fmt.Errorf("%w: table %q not found", ErrTableNotFound, tableArn)
	}

	if t.ReplicaOf == "" {
		return fmt.Errorf("%w: table %q is not a replica table", ErrTableNotReplica, tableArn)
	}

	t.ReplicaOf = ""
	t.VersionToken = uuid.NewString()
	t.ModifiedAt = time.Now().UTC()

	return nil
}

// TableReplicationDestinations reports the replication state of each destination of a source table.
func (b *InMemoryBackend) TableReplicationDestinations(tableArn string) ([]ReplicationDestinationStatus, error) {
	b.muBuckets.RLock("TableReplicationDestinations")
	defer b.muBuckets.RUnlock()

	b.muTables.RLock("TableReplicationDestinations")
	defer b.muTables.RUnlock()

	b.muState.RLock("TableReplicationDestinations")
	defer b.muState.RUnlock()

	src, ok := b.tables.Get(tableArn)
	if !ok {
		return nil, fmt.Errorf("%w: table %q not found", ErrTableNotFound, tableArn)
	}

	cfg, ok := b.tableReplication.Get(tableArn)
	if !ok {
		return []ReplicationDestinationStatus{}, nil
	}

	nsStr := joinNamespace(src.Namespace)
	out := []ReplicationDestinationStatus{}

	for _, rule := range cfg.Rules {
		for _, dest := range rule.Destinations {
			st := ReplicationDestinationStatus{
				DestinationTableBucketARN: dest.DestinationTableBucketARN,
				Status:                    replicationStatusCompletedLower,
			}

			if b.tableBuckets.Has(dest.DestinationTableBucketARN) {
				b.destinationState(src, nsStr, &st)
			}

			out = append(out, st)
		}
	}

	return out, nil
}

func (b *InMemoryBackend) destinationState(src *Table, nsStr string, st *ReplicationDestinationStatus) {
	replica, ok := b.tableByComposite(st.DestinationTableBucketARN, nsStr, src.Name)

	switch {
	case !ok:
		st.Status = replicationStatusFailedLower
		st.FailureMessage = replicaFailureMissing
	case replica.ReplicaOf != src.ARN:
		st.DestinationTableARN = replica.ARN
		st.Status = replicationStatusFailedLower
		st.FailureMessage = replicaFailureNotReplica
	default:
		st.DestinationTableARN = replica.ARN
	}
}

func (b *InMemoryBackend) bucketReplicationRulesLocked(bucketARN string) []ReplicationRule {
	cfg, ok := b.bucketReplication.Get(bucketARN)
	if !ok {
		return nil
	}

	return cfg.Rules
}
