package rds

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
)

// CreateIntegration creates a new zero-ETL integration.
func (b *InMemoryBackend) CreateIntegration(
	name, sourceARN, targetARN, kmsKeyID, dataFilter, description string,
) (*Integration, error) {
	b.mu.Lock("CreateIntegration")
	defer b.mu.Unlock()

	if name == "" {
		return nil, fmt.Errorf("%w: IntegrationName is required", ErrInvalidParameter)
	}
	if _, exists := b.integrations.Get(name); exists {
		return nil, fmt.Errorf("%w: %s", ErrIntegrationAlreadyExists, name)
	}

	intg := &Integration{
		IntegrationArn:         arn.Build("rds", b.region, b.accountID, fmt.Sprintf("integration:%s", name)),
		IntegrationName:        name,
		SourceArn:              sourceARN,
		TargetArn:              targetARN,
		KmsKeyID:               kmsKeyID,
		DataFilter:             dataFilter,
		IntegrationDescription: description,
		Status:                 integrationStatusActive,
		CreatedAt:              time.Now(),
	}
	b.integrations.Put(intg)
	cp := *intg

	return &cp, nil
}

// DeleteIntegration deletes an integration by name or ARN identifier.
func (b *InMemoryBackend) DeleteIntegration(identifier string) (*Integration, error) {
	b.mu.Lock("DeleteIntegration")
	defer b.mu.Unlock()

	for _, intg := range b.integrations.All() {
		if intg.IntegrationName == identifier || intg.IntegrationArn == identifier {
			cp := *intg
			cp.Status = integrationStatusDeleting
			b.integrations.Delete(intg.IntegrationName)
			// Cascade-clean tags now that Integration surfaces Tags on the
			// wire (see handler_integrations.go's toXMLIntegration): without
			// this, b.tags[intg.IntegrationArn] would be an unreachable
			// ghost entry that grows unboundedly across create/delete
			// cycles, exactly the leak class this emulator's other
			// resources' delete paths already guard against.
			delete(b.tags, intg.IntegrationArn)

			return &cp, nil
		}
	}

	return nil, fmt.Errorf("%w: %s", ErrIntegrationNotFound, identifier)
}

// DescribeIntegrations returns integrations, optionally filtered by identifier.
func (b *InMemoryBackend) DescribeIntegrations(identifier string) ([]Integration, error) {
	b.mu.RLock("DescribeIntegrations")
	defer b.mu.RUnlock()

	result := make([]Integration, 0, b.integrations.Len())
	for _, intg := range b.integrations.All() {
		if identifier != "" && intg.IntegrationName != identifier &&
			intg.IntegrationArn != identifier {
			continue
		}
		result = append(result, *intg)
	}

	if identifier != "" && len(result) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrIntegrationNotFound, identifier)
	}

	slices.SortFunc(result, func(a, b Integration) int {
		if a.IntegrationName < b.IntegrationName {
			return -1
		}
		if a.IntegrationName > b.IntegrationName {
			return 1
		}

		return 0
	})

	return result, nil
}

// ModifyIntegration modifies an integration's description or data filter.
// ModifyIntegration also applies IntegrationName -- a real, documented
// rename field (rds@v1.124.1 api_op_ModifyIntegration.go:46) that was
// previously not accepted as a parameter at all, so every real client's
// rename request was silently dropped regardless of the value sent.
func (b *InMemoryBackend) ModifyIntegration(
	identifier, dataFilter, description, newName string,
) (*Integration, error) {
	b.mu.Lock("ModifyIntegration")
	defer b.mu.Unlock()

	for _, intg := range b.integrations.All() {
		if intg.IntegrationName != identifier && intg.IntegrationArn != identifier {
			continue
		}

		if dataFilter != "" {
			intg.DataFilter = dataFilter
		}
		if description != "" {
			intg.IntegrationDescription = description
		}
		if newName != "" && newName != intg.IntegrationName {
			if _, taken := b.integrations.Get(newName); taken {
				return nil, fmt.Errorf("%w: %s", ErrIntegrationAlreadyExists, newName)
			}

			b.integrations.Delete(intg.IntegrationName)
			intg.IntegrationName = newName
			b.integrations.Put(intg)
		}

		cp := *intg

		return &cp, nil
	}

	return nil, fmt.Errorf("%w: %s", ErrIntegrationNotFound, identifier)
}

const (
	integrationStatusActive   = "active"
	integrationStatusDeleting = instanceStatusDeleting
)

const maxResyncTables = 99

func validateResyncTables(tables []string) error {
	if len(tables) > maxResyncTables {
		return fmt.Errorf("%w: Tables accepts at most %d entries", ErrInvalidParameter, maxResyncTables)
	}
	for _, t := range tables {
		parts := strings.Split(t, ".")
		if len(parts) != 3 || slices.Contains(parts, "") {
			return fmt.Errorf("%w: table %q must be database.schema.table", ErrInvalidParameter, t)
		}
	}

	return nil
}

// ResyncIntegration resynchronizes all or some tables of an active integration.
func (b *InMemoryBackend) ResyncIntegration(identifier string, full bool, tables []string) (*Integration, error) {
	if full == (len(tables) > 0) {
		return nil, fmt.Errorf("%w: specify exactly one of FullResync and Tables", ErrInvalidParameterCombination)
	}
	if err := validateResyncTables(tables); err != nil {
		return nil, err
	}

	b.mu.Lock("ResyncIntegration")
	defer b.mu.Unlock()

	for _, intg := range b.integrations.All() {
		if intg.IntegrationName != identifier && intg.IntegrationArn != identifier {
			continue
		}
		if intg.Status != integrationStatusActive {
			return nil, fmt.Errorf("%w: integration %s is %s", ErrInvalidIntegrationState, identifier, intg.Status)
		}
		intg.ResyncTime, intg.ResyncFull, intg.ResyncTables = time.Now().UTC(), full, slices.Clone(tables)
		cp := *intg

		return &cp, nil
	}

	return nil, fmt.Errorf("%w: %s", ErrIntegrationNotFound, identifier)
}
