package emr

import (
	"context"
	"fmt"
	"slices"
	"time"

	awsarn "github.com/aws/aws-sdk-go-v2/aws/arn"
)

const (
	systemTablesModeAll  = "ALL"
	systemTablesModeNone = "NONE"
	systemTableDisabled  = "DISABLED"
	systemTableProvision = "PROVISIONING"
	systemTableActive    = "ACTIVE"
	systemTablesDelay    = 2 * time.Second
)

func systemTablesPlatforms() []string { return []string{"EMR_EC2", "EMR_SERVERLESS", "EMR_EKS"} }

func systemTableTypes() []string {
	return []string{"JOB_RUNS", "JOB_LIFECYCLE", "SESSIONS", "SESSION_LIFECYCLE"}
}

// SystemTablesState is the stored system tables configuration of one platform in one region.
type SystemTablesState struct {
	EnabledAt time.Time `json:"enabledAt,omitzero"`
	Region    string    `json:"region"`
	Platform  string    `json:"platform"`
	Mode      string    `json:"mode"`
	KmsKeyArn string    `json:"kmsKeyArn,omitempty"`
}

func systemTablesKeyFn(v *SystemTablesState) string { return regionKey(v.Region, v.Platform) }

type systemTablesSelection struct {
	Mode string `json:"Mode"`
}

type systemTablesEncryption struct {
	KmsKeyArn string `json:"KmsKeyArn,omitempty"`
}

type systemTablesConfiguration struct {
	SystemTables            *systemTablesSelection  `json:"SystemTables"`
	EncryptionConfiguration *systemTablesEncryption `json:"EncryptionConfiguration,omitempty"`
	Platform                string                  `json:"Platform"`
}

type systemTable struct {
	TableType    string `json:"TableType"`
	Status       string `json:"Status"`
	StatusReason string `json:"StatusReason,omitempty"`
}

type systemTablesConfigurationSummary struct {
	SystemTables            systemTablesSelection   `json:"SystemTables"`
	EncryptionConfiguration *systemTablesEncryption `json:"EncryptionConfiguration,omitempty"`
	Platform                string                  `json:"Platform"`
	Tables                  []systemTable           `json:"Tables"`
}

func systemTablesSummary(platform string, st *SystemTablesState, now time.Time) systemTablesConfigurationSummary {
	out := systemTablesConfigurationSummary{
		Platform:     platform,
		SystemTables: systemTablesSelection{Mode: systemTablesModeNone},
		Tables:       make([]systemTable, 0, len(systemTableTypes())),
	}
	status := systemTableDisabled

	if st != nil && st.Mode == systemTablesModeAll {
		out.SystemTables.Mode = systemTablesModeAll
		status = systemTableActive

		if now.Sub(st.EnabledAt) < systemTablesDelay {
			status = systemTableProvision
		}

		if st.KmsKeyArn != "" {
			out.EncryptionConfiguration = &systemTablesEncryption{KmsKeyArn: st.KmsKeyArn}
		}
	}

	for _, t := range systemTableTypes() {
		out.Tables = append(out.Tables, systemTable{TableType: t, Status: status})
	}

	return out
}

func validateSystemTablesPlatform(p string) error {
	if !slices.Contains(systemTablesPlatforms(), p) {
		return fmt.Errorf("%w: Platform must be one of %v", ErrValidation, systemTablesPlatforms())
	}

	return nil
}

func validateSystemTablesRequest(platforms []systemTablesConfiguration) (string, error) {
	if len(platforms) == 0 {
		return "", fmt.Errorf("%w: Platforms must contain at least one platform", ErrValidation)
	}

	seen := make(map[string]bool, len(platforms))
	requestKey := ""

	for i := range platforms {
		p := &platforms[i]
		if err := validateSystemTablesPlatform(p.Platform); err != nil {
			return "", err
		}

		if seen[p.Platform] {
			return "", fmt.Errorf("%w: platform %s is specified more than once", ErrValidation, p.Platform)
		}

		seen[p.Platform] = true

		if p.SystemTables == nil ||
			(p.SystemTables.Mode != systemTablesModeAll && p.SystemTables.Mode != systemTablesModeNone) {
			return "", fmt.Errorf("%w: SystemTables.Mode must be %s or %s",
				ErrValidation, systemTablesModeAll, systemTablesModeNone)
		}

		key, err := validateSystemTablesKey(p)
		if err != nil {
			return "", err
		}

		if key != "" && requestKey != "" && key != requestKey {
			return "", fmt.Errorf("%w: all platforms that specify a KmsKeyArn must use the same key", ErrValidation)
		}

		if key != "" {
			requestKey = key
		}
	}

	return requestKey, nil
}

func validateSystemTablesKey(p *systemTablesConfiguration) (string, error) {
	if p.EncryptionConfiguration == nil || p.EncryptionConfiguration.KmsKeyArn == "" {
		return "", nil
	}

	if p.SystemTables.Mode != systemTablesModeAll {
		return "", fmt.Errorf(
			"%w: EncryptionConfiguration is valid only when Mode is %s",
			ErrValidation,
			systemTablesModeAll,
		)
	}

	key := p.EncryptionConfiguration.KmsKeyArn

	parsed, err := awsarn.Parse(key)
	if err != nil || parsed.Service != "kms" || len(parsed.Resource) < len("key/") || parsed.Resource[:4] != "key/" {
		return "", fmt.Errorf("%w: KmsKeyArn must be the full ARN of a KMS key", ErrValidation)
	}

	return key, nil
}

// GetSystemTablesConfiguration returns the system tables configuration of one or every platform.
func (b *InMemoryBackend) GetSystemTablesConfiguration(
	ctx context.Context, platform string,
) ([]systemTablesConfigurationSummary, error) {
	platforms := systemTablesPlatforms()

	if platform != "" {
		if err := validateSystemTablesPlatform(platform); err != nil {
			return nil, err
		}

		platforms = []string{platform}
	}

	region := getRegion(ctx, b.region)

	b.mu.RLock("GetSystemTablesConfiguration")
	defer b.mu.RUnlock()

	return b.systemTablesSummariesLocked(region, platforms), nil
}

func (b *InMemoryBackend) systemTablesSummariesLocked(
	region string,
	platforms []string,
) []systemTablesConfigurationSummary {
	now := time.Now()
	out := make([]systemTablesConfigurationSummary, 0, len(platforms))

	for _, p := range platforms {
		st, _ := b.systemTables.Get(regionKey(region, p))
		out = append(out, systemTablesSummary(p, st, now))
	}

	return out
}

// PutSystemTablesConfiguration replaces the system tables configuration of each listed platform.
func (b *InMemoryBackend) PutSystemTablesConfiguration(
	ctx context.Context, platforms []systemTablesConfiguration,
) ([]systemTablesConfigurationSummary, error) {
	requestKey, err := validateSystemTablesRequest(platforms)
	if err != nil {
		return nil, err
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("PutSystemTablesConfiguration")
	defer b.mu.Unlock()

	locked, lockedKey := b.systemTablesEncryptionLocked(region, platforms)
	if locked && requestKey != lockedKey && (requestKey != "" || lockedKey != "") {
		return nil, fmt.Errorf(
			"%w: the encryption of system tables that already exist cannot be changed",
			ErrValidation,
		)
	}

	now := time.Now()

	for i := range platforms {
		p := &platforms[i]
		prev, existed := b.systemTables.Get(regionKey(region, p.Platform))
		next := &SystemTablesState{Region: region, Platform: p.Platform, Mode: p.SystemTables.Mode}

		if next.Mode == systemTablesModeAll {
			next.KmsKeyArn = requestKey
			next.EnabledAt = now

			if existed && prev.Mode == systemTablesModeAll {
				next.EnabledAt = prev.EnabledAt
			}
		}

		b.systemTables.Put(next)
	}

	return b.systemTablesSummariesLocked(region, systemTablesPlatforms()), nil
}

// systemTablesEncryptionLocked reports whether system tables already exist in region (any platform
// outside the request still ALL, or a request platform that is ALL and stays ALL) and their key.
func (b *InMemoryBackend) systemTablesEncryptionLocked(
	region string, platforms []systemTablesConfiguration,
) (bool, string) {
	requested := make(map[string]string, len(platforms))
	for i := range platforms {
		requested[platforms[i].Platform] = platforms[i].SystemTables.Mode
	}

	for _, p := range systemTablesPlatforms() {
		st, ok := b.systemTables.Get(regionKey(region, p))
		if !ok || st.Mode != systemTablesModeAll {
			continue
		}

		if mode, inRequest := requested[p]; inRequest && mode != systemTablesModeAll {
			continue
		}

		return true, st.KmsKeyArn
	}

	return false, ""
}
