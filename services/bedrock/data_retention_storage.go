package bedrock

import (
	"fmt"
	"regexp"
	"slices"
	"time"
)

const (
	retentionScopeAccount      = "account"
	retentionScopeOrganization = "organization"
	retentionScopeProject      = "project"

	retentionDestCustomerManaged = "customer_managed"
	retentionDestAmazonManaged   = "amazon_managed"

	retentionStatusActive       = "active"
	retentionStatusAccessDenied = "access_denied"
)

var (
	retentionS3BucketRE = regexp.MustCompile(`^arn:aws[a-z-]*:s3:::[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	retentionOwnerRE    = regexp.MustCompile(`^[0-9]{12}$`)
	retentionKMSKeyRE   = regexp.MustCompile(`^arn:aws[a-z-]*:kms:[a-z0-9-]+:[0-9]{12}:key/.+$`)
)

// DataRetentionStorageConfiguration is the customer-managed delivery target.
type DataRetentionStorageConfiguration struct {
	KmsKeyArn     string `json:"kmsKeyArn"`
	S3BucketArn   string `json:"s3BucketArn"`
	S3BucketOwner string `json:"s3BucketOwner"`
}

// DataRetentionStorage is one stored retention-storage record per scope and model provider.
type DataRetentionStorage struct {
	UpdatedAt            time.Time                          `json:"updatedAt"`
	StorageConfiguration *DataRetentionStorageConfiguration `json:"storageConfiguration,omitempty"`
	Scope                string                             `json:"scope"`
	ProjectID            string                             `json:"projectId,omitempty"`
	ModelProvider        string                             `json:"modelProvider"`
	StorageDestination   string                             `json:"storageDestination"`
}

// DataRetentionStorageView is a stored record with its projectArn and resource validation states.
type DataRetentionStorageView struct {
	DataRetentionStorage
	ProjectArn     string
	KmsKeyStatus   string
	S3BucketStatus string
}

func retentionStorageKeyFn(v *DataRetentionStorage) string {
	return retentionStorageKey(v.Scope, v.ProjectID, v.ModelProvider)
}

func retentionStorageKey(scope, projectID, provider string) string {
	return scope + "|" + projectID + "|" + provider
}

func validateRetentionProvider(provider string) error {
	if !slices.Contains([]string{"anthropic", "openai"}, provider) {
		return fmt.Errorf("%w: modelProvider must be one of anthropic|openai", ErrValidation)
	}

	return nil
}

func validateRetentionStorage(destination string, cfg *DataRetentionStorageConfiguration) error {
	switch destination {
	case retentionDestAmazonManaged:
		if cfg != nil {
			return fmt.Errorf("%w: storageConfiguration is not allowed when storageDestination is amazon_managed",
				ErrValidation)
		}
	case retentionDestCustomerManaged:
		if cfg == nil {
			return fmt.Errorf("%w: storageConfiguration is required when storageDestination is customer_managed",
				ErrValidation)
		}

		return validateRetentionConfiguration(cfg)
	default:
		return fmt.Errorf("%w: storageDestination must be one of customer_managed|amazon_managed", ErrValidation)
	}

	return nil
}

func validateRetentionConfiguration(cfg *DataRetentionStorageConfiguration) error {
	if cfg.KmsKeyArn == "" || cfg.S3BucketArn == "" || cfg.S3BucketOwner == "" {
		return fmt.Errorf("%w: kmsKeyArn, s3BucketArn and s3BucketOwner are required", ErrValidation)
	}

	if !arnIsKMSKey(cfg.KmsKeyArn) {
		return fmt.Errorf("%w: kmsKeyArn must be a KMS key ARN, not an alias", ErrValidation)
	}

	if !retentionS3BucketRE.MatchString(cfg.S3BucketArn) {
		return fmt.Errorf("%w: s3BucketArn %q is not a valid bucket ARN", ErrValidation, cfg.S3BucketArn)
	}

	if !retentionOwnerRE.MatchString(cfg.S3BucketOwner) {
		return fmt.Errorf("%w: s3BucketOwner must be a 12-digit account ID", ErrValidation)
	}

	return nil
}

func arnIsKMSKey(v string) bool { return retentionKMSKeyRE.MatchString(v) }

// retentionView attaches the validation states; a customer-managed key KMS cannot resolve is access_denied.
func (b *InMemoryBackend) retentionView(rec *DataRetentionStorage) *DataRetentionStorageView {
	v := &DataRetentionStorageView{DataRetentionStorage: *rec}

	if rec.StorageConfiguration != nil {
		cp := *rec.StorageConfiguration
		v.StorageConfiguration = &cp
		v.S3BucketStatus = retentionStatusActive
		v.KmsKeyStatus = retentionStatusActive

		if _, err := b.kmsARN(cp.KmsKeyArn); err != nil {
			v.KmsKeyStatus = retentionStatusAccessDenied
		}
	}

	if rec.ProjectID != "" {
		v.ProjectArn = b.projectARN(rec.ProjectID)
	}

	return v
}

// scopeProjectLocked resolves the addressed project for project-scope calls.
func (b *InMemoryBackend) scopeProjectLocked(scope, identifier string) (string, error) {
	if scope != retentionScopeProject {
		return "", nil
	}

	p, err := b.resolveNamedProjectLocked(identifier)
	if err != nil {
		return "", err
	}

	return p.ID, nil
}

// PutDataRetentionStorage stores the retention-storage record for a scope and model provider.
func (b *InMemoryBackend) PutDataRetentionStorage(
	scope, projectIdentifier, provider, destination string,
	cfg *DataRetentionStorageConfiguration,
) (*DataRetentionStorageView, error) {
	if err := validateRetentionProvider(provider); err != nil {
		return nil, err
	}

	if err := validateRetentionStorage(destination, cfg); err != nil {
		return nil, err
	}

	b.mu.Lock("PutDataRetentionStorage")
	defer b.mu.Unlock()

	projectID, err := b.scopeProjectLocked(scope, projectIdentifier)
	if err != nil {
		return nil, err
	}

	if projectID != "" {
		p, _ := b.projects.Get(projectID)
		if err = projectMutable(p); err != nil {
			return nil, err
		}
	}

	rec := &DataRetentionStorage{
		Scope:              scope,
		ProjectID:          projectID,
		ModelProvider:      provider,
		StorageDestination: destination,
		UpdatedAt:          time.Now().UTC(),
	}

	if cfg != nil {
		cp := *cfg
		rec.StorageConfiguration = &cp
	}

	b.dataRetentionStorages.Put(rec)

	return b.retentionView(rec), nil
}

// GetDataRetentionStorage returns the stored record, or ResourceNotFoundException when none is configured.
func (b *InMemoryBackend) GetDataRetentionStorage(
	scope, projectIdentifier, provider string,
) (*DataRetentionStorageView, error) {
	if err := validateRetentionProvider(provider); err != nil {
		return nil, err
	}

	b.mu.Lock("GetDataRetentionStorage")
	defer b.mu.Unlock()

	projectID, err := b.scopeProjectLocked(scope, projectIdentifier)
	if err != nil {
		return nil, err
	}

	rec, ok := b.dataRetentionStorages.Get(retentionStorageKey(scope, projectID, provider))
	if !ok {
		return nil, fmt.Errorf("%w: no %s data retention storage configured for %s", ErrNotFound, scope, provider)
	}

	return b.retentionView(rec), nil
}

// DeleteDataRetentionStorage removes the stored record.
func (b *InMemoryBackend) DeleteDataRetentionStorage(scope, projectIdentifier, provider string) error {
	if err := validateRetentionProvider(provider); err != nil {
		return err
	}

	b.mu.Lock("DeleteDataRetentionStorage")
	defer b.mu.Unlock()

	projectID, err := b.scopeProjectLocked(scope, projectIdentifier)
	if err != nil {
		return err
	}

	if projectID != "" {
		p, _ := b.projects.Get(projectID)
		if err = projectMutable(p); err != nil {
			return err
		}
	}

	if !b.dataRetentionStorages.Delete(retentionStorageKey(scope, projectID, provider)) {
		return fmt.Errorf("%w: no %s data retention storage configured for %s", ErrNotFound, scope, provider)
	}

	return nil
}
