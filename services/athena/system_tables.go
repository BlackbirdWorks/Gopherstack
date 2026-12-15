package athena

import (
	"fmt"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

const (
	systemTableAll             = "ALL"
	systemTableQueryExecutions = "QUERY_EXECUTIONS"
)

// SystemTableConfiguration is the account-level system tables setting.
type SystemTableConfiguration struct {
	TableName      string  `json:"TableName"`
	KmsKeyArn      string  `json:"KmsKeyArn,omitempty"`
	CreatedAt      float64 `json:"CreatedAt"`
	LastModifiedAt float64 `json:"LastModifiedAt"`
}

// SystemTableStatus reports whether one system table is enabled.
type SystemTableStatus struct {
	TableName string `json:"TableName"`
	Enabled   bool   `json:"Enabled"`
}

func systemTableKeyFn(v *SystemTableConfiguration) string { return v.TableName }

func (b *InMemoryBackend) systemTableConfigARN() string {
	return arn.Build("athena", b.region, b.accountID, "system-table-configuration/"+systemTableAll)
}

func validateSystemTableName(name string) error {
	if name != systemTableAll {
		return fmt.Errorf("%w: TableName must be %s", ErrValidation, systemTableAll)
	}

	return nil
}

func validateKmsKeyArn(keyArn string) error {
	if keyArn != "" && !arn.HasService(keyArn, "kms") {
		return fmt.Errorf("%w: KmsKeyArn must be a KMS key ARN", ErrValidation)
	}

	return nil
}

// CreateSystemTableConfiguration enables system tables for the account.
func (b *InMemoryBackend) CreateSystemTableConfiguration(
	name, kmsKeyArn string, tags map[string]string,
) (*SystemTableConfiguration, error) {
	if err := validateSystemTableName(name); err != nil {
		return nil, err
	}

	if err := validateKmsKeyArn(kmsKeyArn); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateSystemTableConfiguration")
	defer b.mu.Unlock()

	if b.systemTables.Has(name) {
		return nil, fmt.Errorf(
			"%w: system table configuration already exists; use UpdateSystemTableConfiguration",
			ErrAlreadyExists,
		)
	}

	now := awstime.Epoch(time.Now())
	cfg := &SystemTableConfiguration{TableName: name, KmsKeyArn: kmsKeyArn, CreatedAt: now, LastModifiedAt: now}
	b.systemTables.Put(cfg)

	if len(tags) > 0 {
		b.resourceTags[b.systemTableConfigARN()] = copyTags(tags)
	}

	out := *cfg

	return &out, nil
}

// GetSystemTableConfiguration returns the account configuration.
func (b *InMemoryBackend) GetSystemTableConfiguration(name string) (*SystemTableConfiguration, error) {
	if err := validateSystemTableName(name); err != nil {
		return nil, err
	}

	b.mu.RLock("GetSystemTableConfiguration")
	defer b.mu.RUnlock()

	cfg, ok := b.systemTables.Get(name)
	if !ok {
		return nil, fmt.Errorf("%w: system tables are not enabled for this account", ErrResourceNotFound)
	}

	out := *cfg

	return &out, nil
}

// UpdateSystemTableConfiguration changes the key; an omitted key is retained.
func (b *InMemoryBackend) UpdateSystemTableConfiguration(name, kmsKeyArn string) (*SystemTableConfiguration, error) {
	if err := validateSystemTableName(name); err != nil {
		return nil, err
	}

	if err := validateKmsKeyArn(kmsKeyArn); err != nil {
		return nil, err
	}

	b.mu.Lock("UpdateSystemTableConfiguration")
	defer b.mu.Unlock()

	cfg, ok := b.systemTables.Get(name)
	if !ok {
		return nil, fmt.Errorf("%w: system tables are not enabled for this account", ErrResourceNotFound)
	}

	if kmsKeyArn != "" {
		cfg.KmsKeyArn = kmsKeyArn
	}

	cfg.LastModifiedAt = awstime.Epoch(time.Now())
	out := *cfg

	return &out, nil
}

// DeleteSystemTableConfiguration disables system tables; a missing configuration is not an error.
func (b *InMemoryBackend) DeleteSystemTableConfiguration(name string) error {
	if err := validateSystemTableName(name); err != nil {
		return err
	}

	b.mu.Lock("DeleteSystemTableConfiguration")
	defer b.mu.Unlock()

	b.systemTables.Delete(name)
	delete(b.resourceTags, b.systemTableConfigARN())

	return nil
}

// ListSystemTableStatuses reports every system table with the account-wide enablement.
func (b *InMemoryBackend) ListSystemTableStatuses() []SystemTableStatus {
	b.mu.RLock("ListSystemTableStatuses")
	defer b.mu.RUnlock()

	return []SystemTableStatus{{TableName: systemTableQueryExecutions, Enabled: b.systemTables.Has(systemTableAll)}}
}
