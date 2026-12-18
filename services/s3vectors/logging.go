package s3vectors

import (
	"errors"
	"strings"
)

const (
	dateSourceEvent    = "EventTime"
	dateSourceDelivery = "DeliveryTime"
	maxLogPrefix       = 1024
)

// ErrLogTargetInvalid is returned by a LogTargetChecker when the target bucket cannot receive access logs.
var ErrLogTargetInvalid = errors.New("invalid log target bucket")

// LogTargetChecker validates a server access logging target general purpose bucket.
type LogTargetChecker interface {
	CheckLogTarget(bucket, region string) error
}

// SetLogTargetChecker wires the S3 lookup used when logging is enabled.
func (b *InMemoryBackend) SetLogTargetChecker(c LogTargetChecker) {
	b.mu.Lock("SetLogTargetChecker")
	defer b.mu.Unlock()

	b.logTargets = c
}

// LoggingConfig is a vector bucket's server access logging target.
type LoggingConfig struct {
	TargetBucket        string `json:"targetBucket"`
	TargetPrefix        string `json:"targetPrefix"`
	PartitionDateSource string `json:"partitionDateSource,omitempty"`
}

type partitionedPrefixWire struct {
	PartitionDateSource string `json:"partitionDateSource"`
}

type targetKeyFormatWire struct {
	PartitionedPrefix *partitionedPrefixWire `json:"partitionedPrefix,omitempty"`
}

type loggingEnabledWire struct {
	TargetObjectKeyFormat *targetKeyFormatWire `json:"targetObjectKeyFormat,omitempty"`
	TargetBucket          string               `json:"targetBucket"`
	TargetPrefix          string               `json:"targetPrefix"`
}

type loggingStatusWire struct {
	LoggingEnabled *loggingEnabledWire `json:"loggingEnabled,omitempty"`
}

type putLoggingIn struct {
	Status *loggingStatusWire `json:"vectorBucketLoggingStatus"`
	bucketRef
}

func toLoggingStatus(c *LoggingConfig) loggingStatusWire {
	if c == nil {
		return loggingStatusWire{}
	}

	le := &loggingEnabledWire{TargetBucket: c.TargetBucket, TargetPrefix: c.TargetPrefix}
	if c.PartitionDateSource != "" {
		le.TargetObjectKeyFormat = &targetKeyFormatWire{
			PartitionedPrefix: &partitionedPrefixWire{PartitionDateSource: c.PartitionDateSource},
		}
	}

	return loggingStatusWire{LoggingEnabled: le}
}

func parseLoggingStatus(s *loggingStatusWire) (LoggingConfig, bool, error) {
	if s == nil {
		return LoggingConfig{}, false, invalid("vectorBucketLoggingStatus is required")
	}

	le := s.LoggingEnabled
	if le == nil {
		return LoggingConfig{}, false, nil
	}

	if le.TargetBucket == "" {
		return LoggingConfig{}, false, invalid("loggingEnabled.targetBucket is required")
	}

	if len(le.TargetPrefix) > maxLogPrefix {
		return LoggingConfig{}, false, invalid(
			"loggingEnabled.targetPrefix must be at most %d characters",
			maxLogPrefix,
		)
	}

	cfg := LoggingConfig{TargetBucket: le.TargetBucket, TargetPrefix: le.TargetPrefix}

	if f := le.TargetObjectKeyFormat; f != nil && f.PartitionedPrefix != nil {
		src := f.PartitionedPrefix.PartitionDateSource
		if src != dateSourceEvent && src != dateSourceDelivery {
			return LoggingConfig{}, false, invalid("partitionDateSource must be EventTime or DeliveryTime")
		}

		cfg.PartitionDateSource = src
	}

	return cfg, true, nil
}

func (b *InMemoryBackend) putBucketLogging(sc scope, in *putLoggingIn) (any, error) {
	cfg, enabled, err := parseLoggingStatus(in.Status)
	if err != nil {
		return nil, err
	}

	b.mu.Lock("putBucketLogging")
	defer b.mu.Unlock()

	bk, err := b.resolveBucket(sc, in.bucketRef)
	if err != nil {
		return nil, err
	}

	if enabled && b.logTargets != nil {
		if err = b.logTargets.CheckLogTarget(cfg.TargetBucket, bk.Region); err != nil {
			return nil, invalid("%s", strings.TrimPrefix(err.Error(), ErrLogTargetInvalid.Error()+": "))
		}
	}

	bk.Logging = nil
	if enabled {
		bk.Logging = &cfg
	}

	return struct{}{}, nil
}

func (b *InMemoryBackend) getBucketLogging(sc scope, ref bucketRef) (any, error) {
	b.mu.RLock("getBucketLogging")
	defer b.mu.RUnlock()

	bk, err := b.resolveBucket(sc, ref)
	if err != nil {
		return nil, err
	}

	return map[string]any{"vectorBucketLoggingStatus": toLoggingStatus(bk.Logging)}, nil
}
