package s3tables

import (
	"maps"
	"strings"
	"sync/atomic"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/lockmetrics"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

const (
	statusEnabled                                 = "enabled"
	keySettings                                   = "settings"
	storageClassStandard                          = "STANDARD"
	maintenanceTypeIcebergCompaction              = "icebergCompaction"
	maintenanceTypeIcebergSnapshotManagement      = "icebergSnapshotManagement"
	maintenanceTypeIcebergUnreferencedFileRemoval = "icebergUnreferencedFileRemoval"
	metadataJSONSuffix                            = ".metadata.json"
	metadataJSONGzipSuffix                        = ".metadata.json.gz"
	defaultSSEAlgorithm                           = "AES256"

	// recordExpirationStatusDisabled is the types.TableRecordExpirationStatus
	// wire value ("disabled") used both as GetTableRecordExpirationConfiguration's
	// default when no configuration has been set, and to normalize whatever
	// case a PutTableRecordExpirationConfiguration caller supplies.
	recordExpirationStatusDisabled = "disabled"

	// maintenanceJobStatusNotYetRun and recordExpirationJobStatusNotYetRun
	// are the types.JobStatus / types.TableRecordExpirationJobStatus wire
	// values this backend reports for every configured maintenance/record
	// expiration setting: this in-memory backend runs no actual background
	// jobs, so nothing has ever run. Note the two enums use different
	// casing on the wire ("Not_Yet_Run" vs "NotYetRun" -- confirmed via
	// aws-sdk-go-v2/service/s3tables/types's enums.go).
	maintenanceJobStatusNotYetRun      = "Not_Yet_Run"
	recordExpirationJobStatusNotYetRun = "NotYetRun"
	recordExpirationJobStatusDisabled  = "Disabled"

	// Default page sizes for List operations, applied when the caller does
	// not specify (or specifies a non-positive) maxBuckets/maxNamespaces/
	// maxTables -- real S3 Tables likewise caps unlimited requests to a
	// server-side default rather than returning every resource in one page.
	s3tablesDefaultMaxBuckets    = 1000
	s3tablesDefaultMaxNamespaces = 1000
	s3tablesDefaultMaxTables     = 1000
)

// InMemoryBackend is an in-memory store for S3 Tables resources.
type InMemoryBackend struct {
	metadataWriter atomic.Pointer[MetadataWriter]
	// registry holds every store.Table below that has no field hidden from
	// plain JSON marshaling -- see store_setup.go's file doc comment.
	registry *store.Registry

	tableBuckets *store.Table[TableBucket] // keyed by ARN

	storageLenses *store.Table[StorageLens]   // keyed by lens ID; guarded by muState
	bucketLogging *store.Table[BucketLogging] // keyed by bucket ARN; guarded by muState

	namespaces         *store.Table[Namespace] // keyed by tableBucketARN + "::" + namespace
	namespacesByBucket *store.Index[Namespace] // secondary: tableBucketARN -> namespaces

	tables            *store.Table[Table] // keyed by ARN
	tablesByComposite *store.Index[Table] // secondary: bucketARN::ns::name -> table (replaces the old tableIndex map)
	tablesByBucket    *store.Index[Table] // secondary: tableBucketARN -> tables

	// bucketReplication, tableReplication, and tableRecordExpiry are
	// off-registry: their value types hide their primary-key field
	// (json:"-"), so registry.SnapshotAll would silently drop it --
	// persistence.go builds a separate ephemeral DTO registry for them
	// instead (see that file's doc comment).
	bucketReplication *store.Table[BucketReplicationConfig] // keyed by bucket ARN
	tableReplication  *store.Table[TableReplicationConfig]  // keyed by table ARN
	tableRecordExpiry *store.Table[TableRecordExpiryConfig] // keyed by table ARN

	tableChannels *store.Table[TableChannel] // keyed by table ARN; guarded by muState

	tableMigrations *store.Table[TableMigration] // keyed by migration ID; guarded by muState

	migrationSource atomic.Pointer[MigrationSource]
	clock           atomic.Pointer[func() time.Time]

	// tags (a non-*T value map) does not fit store.Table's keyed-*T shape,
	// so it remains a plain map -- see persistence.go for how it round-trips
	// alongside the tables above.
	tags map[string]map[string]string // keyed by ARN

	// Lock ordering: muBuckets → muNamespaces → muTables → muState
	muBuckets    *lockmetrics.RWMutex // covers tableBuckets
	muNamespaces *lockmetrics.RWMutex // covers namespaces
	muTables     *lockmetrics.RWMutex // covers tables + tablesByComposite + tablesByBucket
	muState      *lockmetrics.RWMutex // covers replication, expiry, tags
	accountID    string
	region       string
}

// NewInMemoryBackend creates a new in-memory S3 Tables backend.
func NewInMemoryBackend(accountID, region string) *InMemoryBackend {
	b := &InMemoryBackend{
		registry:     store.NewRegistry(),
		tags:         make(map[string]map[string]string),
		accountID:    accountID,
		region:       region,
		muBuckets:    lockmetrics.New("s3tables.buckets"),
		muNamespaces: lockmetrics.New("s3tables.namespaces"),
		muTables:     lockmetrics.New("s3tables.tables"),
		muState:      lockmetrics.New("s3tables.state"),
	}

	registerAllTables(b)

	return b
}

// tableCompositeKey returns the composite index key for a table.
func tableCompositeKey(tableBucketARN, nsStr, name string) string {
	return tableBucketARN + "::" + nsStr + "::" + name
}

// TableBucketARN builds an ARN for a TableBucket.
func (b *InMemoryBackend) TableBucketARN(name string) string {
	return arn.Build("s3tables", b.region, b.accountID, "bucket/"+name)
}

// TableARN builds an ARN for a Table.
func (b *InMemoryBackend) TableARN(bucketName, namespaceName, tableName string) string {
	return arn.Build("s3tables", b.region, b.accountID,
		"bucket/"+bucketName+"/table/"+namespaceName+"/"+tableName)
}

// Region returns the AWS region this backend is configured for.
func (b *InMemoryBackend) Region() string { return b.region }

// AccountID returns the account ID for this backend.
func (b *InMemoryBackend) AccountID() string { return b.accountID }

// Reset clears all stored state.
func (b *InMemoryBackend) Reset() {
	b.muBuckets.Lock("Reset")
	b.muNamespaces.Lock("Reset")
	b.muTables.Lock("Reset")
	b.muState.Lock("Reset")
	defer b.muBuckets.Unlock()
	defer b.muNamespaces.Unlock()
	defer b.muTables.Unlock()
	defer b.muState.Unlock()

	b.registry.ResetAll()
	b.bucketReplication.Reset()
	b.tableReplication.Reset()
	b.tableRecordExpiry.Reset()

	b.tags = make(map[string]map[string]string)
}

func namespaceKey(tableBucketARN, namespace string) string {
	return tableBucketARN + "::" + namespace
}

// TagResource adds or updates tags on a resource (bucket or table ARN).
func (b *InMemoryBackend) TagResource(resourceArn string, newTags map[string]string) error {
	b.muState.Lock("TagResource")
	defer b.muState.Unlock()

	existing := b.tags[resourceArn]
	if existing == nil {
		existing = make(map[string]string)
	}

	maps.Copy(existing, newTags)

	b.tags[resourceArn] = existing

	return nil
}

// UntagResource removes tags from a resource.
func (b *InMemoryBackend) UntagResource(resourceArn string, tagKeys []string) error {
	b.muState.Lock("UntagResource")
	defer b.muState.Unlock()

	existing := b.tags[resourceArn]
	if existing == nil {
		return nil
	}

	for _, k := range tagKeys {
		delete(existing, k)
	}

	return nil
}

// ListTagsForResource returns all tags for a resource.
func (b *InMemoryBackend) ListTagsForResource(resourceArn string) (map[string]string, error) {
	b.muState.RLock("ListTagsForResource")
	defer b.muState.RUnlock()

	existing := b.tags[resourceArn]
	if existing == nil {
		return map[string]string{}, nil
	}

	result := make(map[string]string, len(existing))
	maps.Copy(result, existing)

	return result, nil
}

// TaggedEntry pairs a resource ARN with its tags.
type TaggedEntry struct {
	Tags map[string]string
	ARN  string
}

// TaggedResources lists every tag-store ARN that carries at least one tag.
func (b *InMemoryBackend) TaggedResources() []TaggedEntry {
	return b.entries(false)
}

// InventoryResources lists every table bucket and table plus every tagged ARN of the tag store.
func (b *InMemoryBackend) InventoryResources() []TaggedEntry {
	return b.entries(true)
}

func (b *InMemoryBackend) entries(withUntagged bool) []TaggedEntry {
	b.muState.RLock("TaggedResources")
	defer b.muState.RUnlock()

	out := make([]TaggedEntry, 0, len(b.tags))
	seen := make(map[string]struct{}, len(b.tags))

	for key, t := range b.tags {
		if len(t) == 0 {
			continue
		}

		seen[key] = struct{}{}
		out = append(out, TaggedEntry{ARN: key, Tags: maps.Clone(t)})
	}

	if withUntagged {
		for _, key := range b.resourceARNsLocked() {
			if _, ok := seen[key]; !ok {
				seen[key] = struct{}{}
				out = append(out, TaggedEntry{ARN: key})
			}
		}
	}

	return out
}

func (b *InMemoryBackend) resourceARNsLocked() []string {
	out := make([]string, 0, b.tableBuckets.Len()+b.tables.Len())

	for _, tb := range b.tableBuckets.All() {
		out = append(out, tb.ARN)
	}

	for _, t := range b.tables.All() {
		out = append(out, t.ARN)
	}

	return out
}

// tableByComposite looks up a table by its bucket/namespace/name composite
// key via the byComposite secondary index. The index enforces at most one
// match per composite key (CreateTable/RenameTable reject collisions), so
// the first (only) match is returned.
func (b *InMemoryBackend) tableByComposite(tableBucketARN, nsStr, name string) (*Table, bool) {
	matches := b.tablesByComposite.Get(tableCompositeKey(tableBucketARN, nsStr, name))
	if len(matches) == 0 {
		return nil, false
	}

	return matches[0], true
}

func cloneStringSlice(s []string) []string {
	if s == nil {
		return []string{}
	}

	out := make([]string, len(s))
	copy(out, s)

	return out
}

func cloneAnyMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}

	return maps.Clone(m)
}

// joinNamespace joins a namespace slice with "." for use as a map key.
func joinNamespace(ns []string) string {
	return strings.Join(ns, ".")
}

// splitNamespace splits a dot-separated namespace string back into a slice.
func splitNamespace(ns string) []string {
	if ns == "" {
		return []string{}
	}

	return strings.Split(ns, ".")
}
