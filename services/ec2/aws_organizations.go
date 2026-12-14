package ec2

import (
	"fmt"
	"slices"
)

const (
	orgFeatureImagePathStamping = "image-organization-path-stamping"
	orgFeatureStateEnabled      = "enabled"
	orgFeatureStateDisabled     = "disabled"
	orgIntegrationKey           = "integration"
)

// AwsOrganizationsIntegration is the Region's EC2 integration with AWS Organizations.
type AwsOrganizationsIntegration struct {
	Key               string   `json:"key,omitempty"`
	EnabledFeatures   []string `json:"enabledFeatures,omitempty"`
	ManagementEnabled bool     `json:"managementEnabled"`
}

func validateOrgFeature(feature string) error {
	if feature == "" {
		return fmt.Errorf("%w: Feature is required", ErrMissingParameter)
	}

	if feature != orgFeatureImagePathStamping {
		return fmt.Errorf("%w: Feature %q is not valid", ErrInvalidParameter, feature)
	}

	return nil
}

func (b *InMemoryBackend) orgIntegrationLocked() *AwsOrganizationsIntegration {
	if row, ok := b.awsOrganizations.Get(orgIntegrationKey); ok {
		return row
	}

	row := &AwsOrganizationsIntegration{Key: orgIntegrationKey}
	b.awsOrganizations.Put(row)

	return row
}

// EnableAwsOrganizationsManagement turns on the integration, enabling the given features.
func (b *InMemoryBackend) EnableAwsOrganizationsManagement(features []string) error {
	for _, f := range features {
		if err := validateOrgFeature(f); err != nil {
			return err
		}
	}

	b.mu.Lock("EnableAwsOrganizationsManagement")
	defer b.mu.Unlock()

	row := b.orgIntegrationLocked()
	row.ManagementEnabled = true

	for _, f := range features {
		if !slices.Contains(row.EnabledFeatures, f) {
			row.EnabledFeatures = append(slices.Clone(row.EnabledFeatures), f)
		}
	}

	return nil
}

// DisableAwsOrganizationsManagement turns off the integration once every feature is disabled.
func (b *InMemoryBackend) DisableAwsOrganizationsManagement() error {
	b.mu.Lock("DisableAwsOrganizationsManagement")
	defer b.mu.Unlock()

	row := b.orgIntegrationLocked()
	if len(row.EnabledFeatures) > 0 {
		return fmt.Errorf("%w: disable every feature of the integration first", ErrOperationNotPermitted)
	}

	row.ManagementEnabled = false

	return nil
}

// EnableAwsOrganizationsFeature enables a feature of an enabled integration.
func (b *InMemoryBackend) EnableAwsOrganizationsFeature(feature string) error {
	if err := validateOrgFeature(feature); err != nil {
		return err
	}

	b.mu.Lock("EnableAwsOrganizationsFeature")
	defer b.mu.Unlock()

	row := b.orgIntegrationLocked()
	if !row.ManagementEnabled {
		return fmt.Errorf("%w: enable the integration with AWS Organizations first", ErrOperationNotPermitted)
	}

	if !slices.Contains(row.EnabledFeatures, feature) {
		row.EnabledFeatures = append(slices.Clone(row.EnabledFeatures), feature)
	}

	return nil
}

// DisableAwsOrganizationsFeature disables a feature of the integration.
func (b *InMemoryBackend) DisableAwsOrganizationsFeature(feature string) error {
	if err := validateOrgFeature(feature); err != nil {
		return err
	}

	b.mu.Lock("DisableAwsOrganizationsFeature")
	defer b.mu.Unlock()

	row := b.orgIntegrationLocked()
	row.EnabledFeatures = slices.DeleteFunc(
		slices.Clone(row.EnabledFeatures),
		func(f string) bool { return f == feature },
	)

	return nil
}

// GetAwsOrganizationsFeatureState reports whether a feature is enabled.
func (b *InMemoryBackend) GetAwsOrganizationsFeatureState(feature string) (string, error) {
	if err := validateOrgFeature(feature); err != nil {
		return "", err
	}

	b.mu.RLock("GetAwsOrganizationsFeatureState")
	defer b.mu.RUnlock()

	if row, ok := b.awsOrganizations.Get(orgIntegrationKey); ok && slices.Contains(row.EnabledFeatures, feature) {
		return orgFeatureStateEnabled, nil
	}

	return orgFeatureStateDisabled, nil
}
