package s3tables

import (
	"fmt"
)

// LoggingEnabled is the SDK LoggingEnabled shape.
type LoggingEnabled struct {
	TargetObjectKeyFormat *TargetObjectKeyFormat `json:"targetObjectKeyFormat"`
	TargetBucket          string                 `json:"targetBucket"`
	TargetPrefix          string                 `json:"targetPrefix"`
}

// TargetObjectKeyFormat is the SDK TargetObjectKeyFormat shape.
type TargetObjectKeyFormat struct {
	PartitionedPrefix *PartitionedPrefix `json:"partitionedPrefix"`
}

// PartitionedPrefix is the SDK PartitionedPrefix shape.
type PartitionedPrefix struct {
	PartitionDateSource string `json:"partitionDateSource"`
}

// BucketLogging is the server access logging configuration of a table bucket.
type BucketLogging struct {
	LoggingEnabled *LoggingEnabled `json:"loggingEnabled,omitempty"`
	TableBucketARN string          `json:"tableBucketARN"`
}

func bucketLoggingKeyFn(v *BucketLogging) string { return v.TableBucketARN }

func validateLoggingEnabled(l *LoggingEnabled) error {
	if l == nil {
		return nil
	}
	if l.TargetBucket == "" || l.TargetObjectKeyFormat == nil || l.TargetObjectKeyFormat.PartitionedPrefix == nil {
		return fmt.Errorf(
			"%w: loggingEnabled needs targetBucket, targetPrefix and targetObjectKeyFormat",
			errInvalidRequest,
		)
	}
	switch l.TargetObjectKeyFormat.PartitionedPrefix.PartitionDateSource {
	case "EventTime", "DeliveryTime":
	default:
		return fmt.Errorf("%w: partitionDateSource must be EventTime or DeliveryTime", errInvalidRequest)
	}

	return nil
}

// PutTableBucketLogging sets the logging status; a nil loggingEnabled disables logging.
func (b *InMemoryBackend) PutTableBucketLogging(bucketARN string, l *LoggingEnabled) error {
	if err := validateLoggingEnabled(l); err != nil {
		return err
	}

	b.muBuckets.RLock("PutTableBucketLogging")
	defer b.muBuckets.RUnlock()

	b.muState.Lock("PutTableBucketLogging")
	defer b.muState.Unlock()

	if !b.tableBuckets.Has(bucketARN) {
		return fmt.Errorf("%w: table bucket %q not found", ErrTableBucketNotFound, bucketARN)
	}
	if l == nil {
		b.bucketLogging.Delete(bucketARN)

		return nil
	}
	b.bucketLogging.Put(&BucketLogging{TableBucketARN: bucketARN, LoggingEnabled: l})

	return nil
}

// GetTableBucketLogging returns the logging status; nil means logging is disabled.
func (b *InMemoryBackend) GetTableBucketLogging(bucketARN string) (*LoggingEnabled, error) {
	b.muBuckets.RLock("GetTableBucketLogging")
	defer b.muBuckets.RUnlock()

	b.muState.RLock("GetTableBucketLogging")
	defer b.muState.RUnlock()

	if !b.tableBuckets.Has(bucketARN) {
		return nil, fmt.Errorf("%w: table bucket %q not found", ErrTableBucketNotFound, bucketARN)
	}
	cur, ok := b.bucketLogging.Get(bucketARN)
	if !ok {
		return nil, nil //nolint:nilnil // nil means logging disabled
	}
	cp := *cur.LoggingEnabled

	return &cp, nil
}
