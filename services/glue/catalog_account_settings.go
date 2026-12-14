package glue

import (
	"fmt"
	"maps"
	"slices"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
)

const (
	catalogDiscoveryOptedIn  = "OPTED_IN"
	catalogDiscoveryOptedOut = "OPTED_OUT"
	catalogDiscoveryKey      = "catalogDiscovery"

	systemTableActionEnable  = "ENABLE"
	systemTableActionDisable = "DISABLE"
	systemTableStatusActive  = "ACTIVE"
	systemTableInactive      = "INACTIVE"
	systemTableSSES3         = "SSE_S3"
	systemTableSSEKMS        = "SSE_KMS"
)

func systemTableTypes() []string { return []string{"GLUE_JOB_RUNS", "GLUE_SESSIONS"} }

// CatalogDiscoveryState is the account-level catalog discovery mode.
type CatalogDiscoveryState struct {
	Key    string                  `json:"Key"`
	Mode   string                  `json:"Mode"`
	Errors []CatalogDiscoveryError `json:"Errors,omitempty"`
}

// CatalogDiscoveryError is a problem reported by the last discovery change.
type CatalogDiscoveryError struct {
	ErrorCode    string `json:"ErrorCode,omitempty"`
	ErrorMessage string `json:"ErrorMessage,omitempty"`
}

func catalogDiscoveryKeyFn(v *CatalogDiscoveryState) string { return v.Key }

// GetCatalogDiscovery returns the mode (OPTED_OUT until first set) and errors of the last change.
func (b *InMemoryBackend) GetCatalogDiscovery() CatalogDiscoveryState {
	b.mu.RLock("GetCatalogDiscovery")
	defer b.mu.RUnlock()

	s, ok := b.catalogDiscovery.Get(catalogDiscoveryKey)
	if !ok {
		return CatalogDiscoveryState{Key: catalogDiscoveryKey, Mode: catalogDiscoveryOptedOut}
	}

	out := *s
	out.Errors = slices.Clone(s.Errors)

	return out
}

// PutCatalogDiscovery sets the mode; the change completes synchronously so it never conflicts or reports errors.
func (b *InMemoryBackend) PutCatalogDiscovery(mode string) (CatalogDiscoveryState, error) {
	if mode != catalogDiscoveryOptedIn && mode != catalogDiscoveryOptedOut {
		return CatalogDiscoveryState{}, fmt.Errorf("%w: Mode must be OPTED_IN or OPTED_OUT", ErrValidation)
	}

	b.mu.Lock("PutCatalogDiscovery")
	defer b.mu.Unlock()

	s := &CatalogDiscoveryState{Key: catalogDiscoveryKey, Mode: mode}
	b.catalogDiscovery.Put(s)

	return *s, nil
}

// SystemTableEncryption is the SystemTableEncryptionConfiguration shape.
type SystemTableEncryption struct {
	EncryptionType string `json:"EncryptionType"`
	KmsKeyArn      string `json:"KmsKeyArn,omitempty"`
}

// SystemTable is the stored state of one Glue system table.
type SystemTable struct {
	AdditionalConfiguration map[string]string      `json:"AdditionalConfiguration,omitempty"`
	Encryption              *SystemTableEncryption `json:"Encryption,omitempty"`
	SystemTableType         string                 `json:"SystemTableType"`
	Status                  string                 `json:"Status"`
	StatusDetails           string                 `json:"StatusDetails,omitempty"`
	TableArn                string                 `json:"TableArn,omitempty"`
}

func systemTableKeyFn(v *SystemTable) string { return v.SystemTableType }

func validSystemTableType(t string) error {
	if !slices.Contains(systemTableTypes(), t) {
		return fmt.Errorf("%w: SystemTableType must be GLUE_JOB_RUNS or GLUE_SESSIONS", ErrValidation)
	}

	return nil
}

func cloneSystemTable(s *SystemTable) *SystemTable {
	cp := *s
	cp.AdditionalConfiguration = maps.Clone(s.AdditionalConfiguration)
	if s.Encryption != nil {
		e := *s.Encryption
		cp.Encryption = &e
	}

	return &cp
}

// GetSystemTable returns the table's state; a table never enabled is INACTIVE.
func (b *InMemoryBackend) GetSystemTable(tableType string) (*SystemTable, error) {
	if err := validSystemTableType(tableType); err != nil {
		return nil, err
	}

	b.mu.RLock("GetSystemTable")
	defer b.mu.RUnlock()

	s, ok := b.systemTables.Get(tableType)
	if !ok {
		return &SystemTable{SystemTableType: tableType, Status: systemTableInactive}, nil
	}

	return cloneSystemTable(s), nil
}

// UpdateSystemTable enables or disables a system table.
func (b *InMemoryBackend) UpdateSystemTable(
	tableType, action string,
	enc *SystemTableEncryption,
	additional map[string]string,
) error {
	if err := validSystemTableType(tableType); err != nil {
		return err
	}
	if action != systemTableActionEnable && action != systemTableActionDisable {
		return fmt.Errorf("%w: Action must be ENABLE or DISABLE", ErrValidation)
	}
	if action == systemTableActionDisable && enc != nil {
		return fmt.Errorf("%w: EncryptionConfiguration is valid only with the ENABLE action", ErrValidation)
	}
	if err := validateSystemTableEncryption(enc); err != nil {
		return err
	}

	b.mu.Lock("UpdateSystemTable")
	defer b.mu.Unlock()

	cur, _ := b.systemTables.Get(tableType)
	s := &SystemTable{SystemTableType: tableType}
	if cur != nil {
		s = cloneSystemTable(cur)
	}

	if action == systemTableActionDisable {
		s.Status = systemTableInactive
		b.systemTables.Put(s)

		return nil
	}

	if enc == nil {
		enc = &SystemTableEncryption{EncryptionType: systemTableSSES3}
	}
	s.Encryption = enc
	if additional != nil {
		s.AdditionalConfiguration = maps.Clone(additional)
	}
	s.Status = systemTableStatusActive
	s.TableArn = arn.Build("glue", b.region, b.accountID, "table/glue_system/"+tableType)
	b.systemTables.Put(s)

	return nil
}

func validateSystemTableEncryption(enc *SystemTableEncryption) error {
	if enc == nil {
		return nil
	}
	switch enc.EncryptionType {
	case systemTableSSES3:
		if enc.KmsKeyArn != "" {
			return fmt.Errorf("%w: KmsKeyArn must not be specified with SSE_S3", ErrValidation)
		}
	case systemTableSSEKMS:
		if enc.KmsKeyArn == "" {
			return fmt.Errorf("%w: KmsKeyArn is required with SSE_KMS", ErrValidation)
		}
	default:
		return fmt.Errorf("%w: EncryptionType must be SSE_S3 or SSE_KMS", ErrValidation)
	}

	return nil
}
