package s3tables

import (
	"fmt"
	"maps"
	"slices"
	"sort"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	maxStorageLensTags    = 50
	maxStorageLensScope   = 50
	defaultStorageLensMax = 100
	sseAlgorithmKMS       = "aws:kms"
)

func storageLensCategories() []string {
	return []string{"StorageMetrics", "ActivityMetrics", "MaintenanceMetrics"}
}

func storageLensFormats() []string { return []string{"CSV", "Parquet"} }

// LensEncryption is the SDK EncryptionConfiguration shape.
type LensEncryption struct {
	SseAlgorithm string `json:"sseAlgorithm"`
	KmsKeyArn    string `json:"kmsKeyArn,omitempty"`
}

// LensFlag is the {isEnabled} shape.
type LensFlag struct {
	IsEnabled *bool `json:"isEnabled"`
}

// LensS3Destination is the SDK S3BucketDestination shape.
type LensS3Destination struct {
	Encryption          *LensEncryption `json:"encryption,omitempty"`
	AccountID           string          `json:"accountId"`
	Arn                 string          `json:"arn"`
	Format              string          `json:"format"`
	OutputSchemaVersion string          `json:"outputSchemaVersion"`
	Prefix              string          `json:"prefix,omitempty"`
}

// LensTableDestination is the SDK StorageLensTableDestination shape.
type LensTableDestination struct {
	IsEnabled  *bool           `json:"isEnabled"`
	Encryption *LensEncryption `json:"encryption,omitempty"`
}

// LensDataExport is the SDK StorageLensDataExport shape.
type LensDataExport struct {
	CloudWatchMetrics           *LensFlag             `json:"cloudWatchMetrics,omitempty"`
	S3BucketDestination         *LensS3Destination    `json:"s3BucketDestination,omitempty"`
	StorageLensTableDestination *LensTableDestination `json:"storageLensTableDestination,omitempty"`
}

// LensScope is the SDK StorageLensScope shape.
type LensScope struct {
	Regions      []string `json:"regions,omitempty"`
	TableBuckets []string `json:"tableBuckets,omitempty"`
}

// LensAwsOrg is the SDK StorageLensAwsOrg shape.
type LensAwsOrg struct {
	Arn string `json:"arn,omitempty"`
}

// StorageLensConfig is the SDK StorageLensConfiguration shape.
type StorageLensConfig struct {
	AwsOrg                    *LensAwsOrg     `json:"awsOrg,omitempty"`
	DataExport                *LensDataExport `json:"dataExport,omitempty"`
	Exclude                   *LensScope      `json:"exclude,omitempty"`
	Include                   *LensScope      `json:"include,omitempty"`
	IsEnabled                 *bool           `json:"isEnabled"`
	ID                        string          `json:"id"`
	StorageLensArn            string          `json:"storageLensArn,omitempty"`
	AdvancedMetricsCategories []string        `json:"advancedMetricsCategories"`
}

// StorageLens is a stored S3 Storage Lens for Tables configuration.
type StorageLens struct {
	ID         string            `json:"id"`
	ARN        string            `json:"arn"`
	HomeRegion string            `json:"homeRegion"`
	Config     StorageLensConfig `json:"config"`
}

// StorageLensSummary is the list-view projection of a StorageLens.
type StorageLensSummary struct {
	IsEnabled  *bool
	ID         string
	ARN        string
	HomeRegion string
}

func storageLensKeyFn(v *StorageLens) string { return v.ID }

func (b *InMemoryBackend) storageLensARN(id string) string {
	return arn.Build("s3tables", b.region, b.accountID, "storage-lens/"+id)
}

func validateLensEncryption(e *LensEncryption) error {
	if e == nil {
		return nil
	}
	switch e.SseAlgorithm {
	case "AES256":
	case sseAlgorithmKMS:
		if e.KmsKeyArn == "" {
			return fmt.Errorf("%w: kmsKeyArn is required when sseAlgorithm is aws:kms", errInvalidRequest)
		}
	default:
		return fmt.Errorf("%w: sseAlgorithm must be AES256 or aws:kms", errInvalidRequest)
	}

	return nil
}

func validateLensScope(name string, s *LensScope) error {
	if s == nil {
		return nil
	}
	if len(s.Regions)+len(s.TableBuckets) == 0 {
		return fmt.Errorf("%w: %s must contain at least one table bucket or Region", errInvalidRequest, name)
	}
	if len(s.Regions) > maxStorageLensScope || len(s.TableBuckets) > maxStorageLensScope {
		return fmt.Errorf(
			"%w: %s accepts at most %d regions and table buckets",
			errInvalidRequest,
			name,
			maxStorageLensScope,
		)
	}

	return nil
}

func validateLensDataExport(d *LensDataExport) error {
	if d == nil {
		return nil
	}
	if d.CloudWatchMetrics == nil && d.S3BucketDestination == nil && d.StorageLensTableDestination == nil {
		return fmt.Errorf("%w: dataExport must specify at least one destination", errInvalidRequest)
	}
	if cw := d.CloudWatchMetrics; cw != nil && cw.IsEnabled == nil {
		return fmt.Errorf("%w: cloudWatchMetrics.isEnabled is required", errInvalidRequest)
	}
	if t := d.StorageLensTableDestination; t != nil {
		if t.IsEnabled == nil {
			return fmt.Errorf("%w: storageLensTableDestination.isEnabled is required", errInvalidRequest)
		}
		if err := validateLensEncryption(t.Encryption); err != nil {
			return err
		}
	}
	s3 := d.S3BucketDestination
	if s3 == nil {
		return nil
	}
	if s3.AccountID == "" || s3.Arn == "" || s3.OutputSchemaVersion != "V_1" ||
		!slices.Contains(storageLensFormats(), s3.Format) {
		return fmt.Errorf(
			"%w: s3BucketDestination needs accountId, arn, format (CSV or Parquet) and outputSchemaVersion V_1",
			errInvalidRequest,
		)
	}

	return validateLensEncryption(s3.Encryption)
}

func validateStorageLensConfig(id string, c *StorageLensConfig) error {
	if id == "" || c.ID != id {
		return fmt.Errorf("%w: storageLensId must match storageLensConfiguration.id", errInvalidRequest)
	}
	if c.IsEnabled == nil || c.AdvancedMetricsCategories == nil {
		return fmt.Errorf("%w: isEnabled and advancedMetricsCategories are required", errInvalidRequest)
	}
	seen := make(map[string]bool, len(c.AdvancedMetricsCategories))
	for _, cat := range c.AdvancedMetricsCategories {
		if !slices.Contains(storageLensCategories(), cat) || seen[cat] {
			return fmt.Errorf("%w: advancedMetricsCategories must hold distinct valid categories", errInvalidRequest)
		}
		seen[cat] = true
	}
	if c.Include != nil && c.Exclude != nil {
		return fmt.Errorf("%w: specify include or exclude, not both", errInvalidRequest)
	}
	if err := validateLensScope("include", c.Include); err != nil {
		return err
	}
	if err := validateLensScope("exclude", c.Exclude); err != nil {
		return err
	}
	if c.AwsOrg != nil && (c.Include != nil || c.Exclude != nil) {
		return fmt.Errorf("%w: an organization-level configuration can't include or exclude", errInvalidRequest)
	}

	return validateLensDataExport(c.DataExport)
}

// PutStorageLensConfiguration creates or replaces a configuration; nil tags leave existing tags alone.
func (b *InMemoryBackend) PutStorageLensConfiguration(
	id string, cfg StorageLensConfig, tags map[string]string,
) (string, error) {
	if err := validateStorageLensConfig(id, &cfg); err != nil {
		return "", err
	}
	if len(tags) > maxStorageLensTags {
		return "", fmt.Errorf("%w: a configuration can have up to %d tags", errInvalidRequest, maxStorageLensTags)
	}

	b.muState.Lock("PutStorageLensConfiguration")
	defer b.muState.Unlock()

	lensARN := b.storageLensARN(id)
	cfg.StorageLensArn = lensARN
	home := b.region
	if existing, ok := b.storageLenses.Get(id); ok {
		home = existing.HomeRegion
	}
	b.storageLenses.Put(&StorageLens{ID: id, ARN: lensARN, HomeRegion: home, Config: cfg})
	if tags != nil {
		b.tags[lensARN] = maps.Clone(tags)
	}

	return lensARN, nil
}

// GetStorageLensConfiguration returns the stored configuration.
func (b *InMemoryBackend) GetStorageLensConfiguration(id string) (*StorageLensConfig, error) {
	b.muState.RLock("GetStorageLensConfiguration")
	defer b.muState.RUnlock()

	l, ok := b.storageLenses.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: storage lens configuration %q not found", ErrStorageLensNotFound, id)
	}
	cfg := l.Config

	return &cfg, nil
}

// DeleteStorageLensConfiguration removes a configuration and its tags.
func (b *InMemoryBackend) DeleteStorageLensConfiguration(id string) error {
	b.muState.Lock("DeleteStorageLensConfiguration")
	defer b.muState.Unlock()

	l, ok := b.storageLenses.Get(id)
	if !ok {
		return fmt.Errorf("%w: storage lens configuration %q not found", ErrStorageLensNotFound, id)
	}
	delete(b.tags, l.ARN)
	b.storageLenses.Delete(id)

	return nil
}

// ListStorageLensConfigurations lists configurations whose home Region is this backend's, by ID.
func (b *InMemoryBackend) ListStorageLensConfigurations(token string) (page.Page[StorageLensSummary], error) {
	if err := page.ValidateToken(token); err != nil {
		return page.Page[StorageLensSummary]{}, fmt.Errorf("%w: invalid nextToken", ErrInvalidContinuationToken)
	}

	b.muState.RLock("ListStorageLensConfigurations")
	defer b.muState.RUnlock()

	all := make([]StorageLensSummary, 0, b.storageLenses.Len())
	for _, l := range b.storageLenses.All() {
		all = append(
			all,
			StorageLensSummary{ID: l.ID, ARN: l.ARN, HomeRegion: l.HomeRegion, IsEnabled: l.Config.IsEnabled},
		)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })

	return page.New(all, token, 0, defaultStorageLensMax), nil
}
