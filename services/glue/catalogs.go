package glue

import (
	"fmt"
	"maps"
	"sort"
	"time"
)

func cloneCatalogEntry(c *CatalogEntry) *CatalogEntry {
	cp := *c
	if c.Parameters != nil {
		cp.Parameters = make(map[string]string, len(c.Parameters))
		maps.Copy(cp.Parameters, c.Parameters)
	}

	cp.Tags = maps.Clone(c.Tags)

	return &cp
}

func (b *InMemoryBackend) CreateCatalog(
	catalogID, name, description string,
	params map[string]string,
) error {
	return b.CreateCatalogWithTags(catalogID, name, description, params, nil)
}

// CreateCatalogWithTags is CreateCatalog plus the request's Tags.
func (b *InMemoryBackend) CreateCatalogWithTags(
	catalogID, name, description string,
	params, tags map[string]string,
) error {
	b.mu.Lock("CreateCatalogWithTags")
	defer b.mu.Unlock()

	if err := validateTags(tags); err != nil {
		return err
	}

	if b.catalogs.Has(catalogID) {
		return fmt.Errorf("catalog %q already exists: %w", catalogID, ErrAlreadyExists)
	}
	b.catalogs.Put(&CatalogEntry{
		CatalogID:   catalogID,
		Name:        name,
		Description: description,
		Parameters:  params,
		Tags:        maps.Clone(tags),
		ResourceArn: b.catalogARN(name),
		CreateTime:  float64(time.Now().Unix()),
	})

	return nil
}

func (b *InMemoryBackend) GetCatalog(catalogID string) (*CatalogEntry, error) {
	b.mu.RLock("GetCatalog")
	defer b.mu.RUnlock()

	c, ok := b.catalogs.Get(catalogID)
	if !ok {
		return nil, fmt.Errorf("catalog %q not found: %w", catalogID, ErrNotFound)
	}

	return cloneCatalogEntry(c), nil
}

func (b *InMemoryBackend) GetCatalogs() []*CatalogEntry {
	b.mu.RLock("GetCatalogs")
	defer b.mu.RUnlock()

	src := b.catalogs.All()
	out := make([]*CatalogEntry, 0, len(src))
	for _, c := range src {
		out = append(out, cloneCatalogEntry(c))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CatalogID < out[j].CatalogID })

	return out
}

func (b *InMemoryBackend) UpdateCatalog(
	catalogID, description string,
	params map[string]string,
) error {
	b.mu.Lock("UpdateCatalog")
	defer b.mu.Unlock()

	c, ok := b.catalogs.Get(catalogID)
	if !ok {
		return fmt.Errorf("catalog %q not found: %w", catalogID, ErrNotFound)
	}
	c.Description = description
	if params != nil {
		c.Parameters = params
	}

	return nil
}

func (b *InMemoryBackend) DeleteCatalog(catalogID string) error {
	b.mu.Lock("DeleteCatalog")
	defer b.mu.Unlock()

	if !b.catalogs.Has(catalogID) {
		return fmt.Errorf("catalog %q not found: %w", catalogID, ErrNotFound)
	}
	b.catalogs.Delete(catalogID)

	return nil
}

func (b *InMemoryBackend) PutDataCatalogEncryptionSettings(
	catalogID string,
	settings DataCatalogEncryptionSettings,
) error {
	b.mu.Lock("PutDataCatalogEncryptionSettings")
	defer b.mu.Unlock()

	key := catalogID
	if key == "" {
		key = b.accountID
	}
	b.catalogEncryptionSettings[key] = &settings

	return nil
}

func (b *InMemoryBackend) GetDataCatalogEncryptionSettings(
	catalogID string,
) (*DataCatalogEncryptionSettings, error) {
	b.mu.RLock("GetDataCatalogEncryptionSettings")
	defer b.mu.RUnlock()

	key := catalogID
	if key == "" {
		key = b.accountID
	}
	if s, ok := b.catalogEncryptionSettings[key]; ok {
		cp := *s

		return &cp, nil
	}
	// Return empty default settings (AWS returns defaults even if never set)
	return &DataCatalogEncryptionSettings{}, nil
}

// PutDataCatalogExportConfiguration merges the given export categories into the
// catalog-wide S3 Tables export configuration; a category left nil keeps its
// setting. The export pipeline is synchronous, so a state equals its setting.
func (b *InMemoryBackend) PutDataCatalogExportConfiguration(
	in DataCatalogExportConfiguration,
) (*DataCatalogExportConfiguration, error) {
	for _, t := range []*ExportToggle{in.Assets, in.DataQuality, in.Lineage} {
		if t != nil && t.S3TablesExport != exportSettingEnabled && t.S3TablesExport != exportSettingDisabled {
			return nil, fmt.Errorf("%w: S3TablesExport must be ENABLED or DISABLED", ErrValidation)
		}
	}

	b.mu.Lock("PutDataCatalogExportConfiguration")
	defer b.mu.Unlock()

	now := float64(time.Now().Unix())
	cur := b.dataCatalogExportConfig

	next := &DataCatalogExportConfiguration{CreatedAt: now, UpdatedAt: now}
	if cur != nil {
		*next = *cur
		next.UpdatedAt = now
	}

	next.Assets = mergeToggle(next.Assets, in.Assets)
	next.DataQuality = mergeToggle(next.DataQuality, in.DataQuality)
	next.Lineage = mergeToggle(next.Lineage, in.Lineage)

	if in.EncryptionConfiguration != nil {
		enc := *in.EncryptionConfiguration
		next.EncryptionConfiguration = &enc
	}

	b.dataCatalogExportConfig = next

	return cloneExportConfig(next), nil
}

func mergeToggle(cur, in *ExportToggle) *ExportToggle {
	if in != nil {
		cp := *in

		return &cp
	}

	if cur != nil {
		cp := *cur

		return &cp
	}

	return &ExportToggle{S3TablesExport: exportSettingDisabled}
}

func cloneExportConfig(c *DataCatalogExportConfiguration) *DataCatalogExportConfiguration {
	cp := *c
	cp.Assets = mergeToggle(c.Assets, nil)
	cp.DataQuality = mergeToggle(c.DataQuality, nil)
	cp.Lineage = mergeToggle(c.Lineage, nil)

	if c.EncryptionConfiguration != nil {
		enc := *c.EncryptionConfiguration
		cp.EncryptionConfiguration = &enc
	}

	return &cp
}

// GetDataCatalogExportConfiguration returns the current export
// configuration, or every category DISABLED if never set.
func (b *InMemoryBackend) GetDataCatalogExportConfiguration() (*DataCatalogExportConfiguration, error) {
	b.mu.RLock("GetDataCatalogExportConfiguration")
	defer b.mu.RUnlock()

	if b.dataCatalogExportConfig == nil {
		return cloneExportConfig(&DataCatalogExportConfiguration{}), nil
	}

	return cloneExportConfig(b.dataCatalogExportConfig), nil
}

// migrateLegacyExportConfig folds the pre-categories ExportSetting into Assets.
func migrateLegacyExportConfig(c *DataCatalogExportConfiguration) *DataCatalogExportConfiguration {
	if c == nil {
		return nil
	}

	if c.Assets == nil && c.ExportSetting != "" {
		c.Assets = &ExportToggle{S3TablesExport: c.ExportSetting}
	}

	c.ExportSetting = ""
	c.Status = ""

	return c
}

// ImportCatalogToGlue marks the given catalog (or the account-level catalog
// when catalogID is empty) as imported from a Hive metastore.
func (b *InMemoryBackend) ImportCatalogToGlue(catalogID string) error {
	b.mu.Lock("ImportCatalogToGlue")
	defer b.mu.Unlock()

	key := catalogID
	if key == "" {
		key = b.accountID
	}

	b.catalogImports[key] = &CatalogImportStatus{
		ImportCompleted: true,
		ImportTime:      float64(time.Now().Unix()),
		ImportedBy:      glueServiceName,
	}

	return nil
}

// GetCatalogImportStatus returns the import status for the given catalog.
// When catalogID is empty, the account-level status is returned.
// Returns nil (no error) when no import has been triggered yet.
func (b *InMemoryBackend) GetCatalogImportStatus(catalogID string) *CatalogImportStatus {
	b.mu.RLock("GetCatalogImportStatus")
	defer b.mu.RUnlock()

	key := catalogID
	if key == "" {
		key = b.accountID
	}

	if s, ok := b.catalogImports[key]; ok {
		cp := *s

		return &cp
	}

	return &CatalogImportStatus{ImportCompleted: false}
}
