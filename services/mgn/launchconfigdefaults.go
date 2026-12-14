package mgn

import (
	"slices"
)

func volumeTypes() []string {
	return []string{"io1", "io2", "gp3", "gp2", "st1", "sc1", "standard", "gp3a", "io2a"}
}

func deleteOnTerminates() []string {
	return []string{DeleteOnTerminationEnabled, DeleteOnTerminationDisabled}
}

// DeleteOnTermination values.
const (
	DeleteOnTerminationEnabled  = "ENABLED"
	DeleteOnTerminationDisabled = "DISABLED"
)

// SourceServerVolumeConfiguration mirrors types.SourceServerVolumeConfiguration.
type SourceServerVolumeConfiguration struct {
	Iops                     *int64 `json:"iops,omitempty"`
	Throughput               *int64 `json:"throughput,omitempty"`
	VolumeInitializationRate *int64 `json:"volumeInitializationRate,omitempty"`
	VolumeType               string `json:"volumeType,omitempty"`
	DeleteOnTermination      string `json:"deleteOnTermination,omitempty"`
}

// LaunchConfigurationDefaults holds a source server's volume defaults for launched instances.
type LaunchConfigurationDefaults struct {
	SmallVolumeConfiguration *SourceServerVolumeConfiguration `json:"smallVolumeConfiguration,omitempty"`
	LargeVolumeConfiguration *SourceServerVolumeConfiguration `json:"largeVolumeConfiguration,omitempty"`
	SourceServerID           string                           `json:"sourceServerId"`
	SmallVolumeMaxSize       int64                            `json:"smallVolumeMaxSize"`
}

func launchConfigDefaultsKeyFn(v *LaunchConfigurationDefaults) string { return v.SourceServerID }

func (c *SourceServerVolumeConfiguration) isEmpty() bool {
	return c == nil || *c == SourceServerVolumeConfiguration{}
}

func cloneVolumeConfiguration(c *SourceServerVolumeConfiguration) *SourceServerVolumeConfiguration {
	if c.isEmpty() {
		return nil
	}

	cp := *c

	return &cp
}

func (d *LaunchConfigurationDefaults) clone() *LaunchConfigurationDefaults {
	return &LaunchConfigurationDefaults{
		SourceServerID:           d.SourceServerID,
		SmallVolumeMaxSize:       d.SmallVolumeMaxSize,
		SmallVolumeConfiguration: cloneVolumeConfiguration(d.SmallVolumeConfiguration),
		LargeVolumeConfiguration: cloneVolumeConfiguration(d.LargeVolumeConfiguration),
	}
}

func validateVolumeConfiguration(field string, c *SourceServerVolumeConfiguration) error {
	if c == nil {
		return nil
	}

	if c.VolumeType != "" && !slices.Contains(volumeTypes(), c.VolumeType) {
		return validationError(field + ".volumeType is not a supported EBS volume type")
	}

	if c.DeleteOnTermination != "" && !slices.Contains(deleteOnTerminates(), c.DeleteOnTermination) {
		return validationError(field + ".deleteOnTermination must be ENABLED or DISABLED")
	}

	for _, n := range []*int64{c.Iops, c.Throughput, c.VolumeInitializationRate} {
		if n != nil && *n < 0 {
			return validationError(field + " numeric members must not be negative")
		}
	}

	return nil
}

// GetLaunchConfigurationDefaults returns a source server's defaults; a server never updated has empty ones.
func (b *InMemoryBackend) GetLaunchConfigurationDefaults(
	accountID, sourceServerID string,
) (*LaunchConfigurationDefaults, error) {
	if err := b.checkAccount(accountID); err != nil {
		return nil, err
	}

	b.mu.RLock("GetLaunchConfigurationDefaults")
	defer b.mu.RUnlock()

	if _, ok := b.sourceServers.Get(sourceServerID); !ok {
		return nil, notFoundError(resourceSourceServer, sourceServerID)
	}

	if d, ok := b.launchConfigDefaults.Get(sourceServerID); ok {
		return d.clone(), nil
	}

	return &LaunchConfigurationDefaults{SourceServerID: sourceServerID}, nil
}

// UpdateLaunchConfigurationDefaultsInput carries UpdateLaunchConfigurationDefaults' members; nil members are kept.
type UpdateLaunchConfigurationDefaultsInput struct {
	SmallVolumeConfiguration *SourceServerVolumeConfiguration
	LargeVolumeConfiguration *SourceServerVolumeConfiguration
	SmallVolumeMaxSize       *int64
	AccountID                string
	SourceServerID           string
}

// UpdateLaunchConfigurationDefaults replaces each supplied member wholesale and keeps the omitted ones.
func (b *InMemoryBackend) UpdateLaunchConfigurationDefaults(
	in UpdateLaunchConfigurationDefaultsInput,
) (*LaunchConfigurationDefaults, error) {
	if err := b.checkAccount(in.AccountID); err != nil {
		return nil, err
	}

	if err := validateVolumeConfiguration("smallVolumeConfiguration", in.SmallVolumeConfiguration); err != nil {
		return nil, err
	}

	if err := validateVolumeConfiguration("largeVolumeConfiguration", in.LargeVolumeConfiguration); err != nil {
		return nil, err
	}

	if in.SmallVolumeMaxSize != nil && *in.SmallVolumeMaxSize < 0 {
		return nil, validationError("smallVolumeMaxSize must not be negative")
	}

	b.mu.Lock("UpdateLaunchConfigurationDefaults")
	defer b.mu.Unlock()

	if _, ok := b.sourceServers.Get(in.SourceServerID); !ok {
		return nil, notFoundError(resourceSourceServer, in.SourceServerID)
	}

	d, ok := b.launchConfigDefaults.Get(in.SourceServerID)
	if !ok {
		d = &LaunchConfigurationDefaults{SourceServerID: in.SourceServerID}
		b.launchConfigDefaults.Put(d)
	}

	if in.SmallVolumeConfiguration != nil {
		d.SmallVolumeConfiguration = cloneVolumeConfiguration(in.SmallVolumeConfiguration)
	}

	if in.LargeVolumeConfiguration != nil {
		d.LargeVolumeConfiguration = cloneVolumeConfiguration(in.LargeVolumeConfiguration)
	}

	if in.SmallVolumeMaxSize != nil {
		d.SmallVolumeMaxSize = *in.SmallVolumeMaxSize
	}

	return d.clone(), nil
}
