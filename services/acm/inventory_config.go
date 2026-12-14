package acm

import (
	"context"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/regionpeers"
)

const (
	inventoryConfigID       = "org"
	inventorySettleDelay    = 2 * time.Second
	inventoryBillingPeriod  = 30 * 24 * time.Hour
	inventoryDefaultRetain  = int32(90)
	inventoryMinRetain      = int32(90)
	inventoryMaxRetain      = int32(365)
	inventoryDefaultLead    = int32(7)
	inventoryStatusEnabled  = "ENABLED"
	inventoryStatusDisabled = "DISABLED"
	provEnabling            = "ENABLING"
	provEnabled             = "ENABLED"
	provDisabled            = "DISABLED"
	provFailed              = "FAILED"
	reasonTrustedAccess     = "TRUSTED_ACCESS_DISABLED"
	tierEssentials          = "ESSENTIALS"
	tierPro                 = "PRO"
	tierStatusPending       = "PENDING"
	tierStatusActive        = "ACTIVE"
	scopeAll                = "ALL"
	scopeInclude            = "INCLUDE"
	scopeExclude            = "EXCLUDE"
	deliveryPending         = "PENDING_VERIFICATION"
	deliveryVerified        = "VERIFIED"
	frequencyOnce           = "ONCE"
)

var snsTopicARNPattern = regexp.MustCompile(`^arn:aws:sns:([a-z0-9-]+):(\d{12}):([A-Za-z0-9_-]{1,256})$`)

// InventoryAccountScope selects which organization accounts the inventory collects from.
type InventoryAccountScope struct {
	Mode       string   `json:"mode"`
	AccountIDs []string `json:"accountIds,omitempty"`
	OUIDs      []string `json:"organizationalUnitIds,omitempty"`
}

// InventoryRegionalScope selects which Regions the inventory collects from.
type InventoryRegionalScope struct {
	Mode    string   `json:"mode"`
	Regions []string `json:"regions,omitempty"`
}

// InventoryExpiry is the certificate expiry notification setting.
type InventoryExpiry struct {
	Channel      string `json:"channel,omitempty"`
	TopicArn     string `json:"topicArn,omitempty"`
	Frequency    string `json:"frequency"`
	LeadTimeDays int32  `json:"leadTimeDays"`
	Enabled      bool   `json:"enabled"`
}

// InventoryConfig is the organization's certificate inventory configuration.
type InventoryConfig struct {
	SettleAt          time.Time              `json:"settleAt"`
	ScheduledAt       time.Time              `json:"scheduledAt"`
	DeliveryUpdatedAt time.Time              `json:"deliveryUpdatedAt"`
	TierStatus        string                 `json:"tierStatus,omitempty"`
	LifecycleProv     string                 `json:"lifecycleProvisioning"`
	DeliveryMessage   string                 `json:"deliveryMessage,omitempty"`
	ID                string                 `json:"id"`
	HomeRegion        string                 `json:"homeRegion"`
	Status            string                 `json:"status"`
	Provisioning      string                 `json:"provisioning"`
	ReasonCode        string                 `json:"reasonCode,omitempty"`
	LifecycleStatus   string                 `json:"lifecycleStatus"`
	DeliveryStatus    string                 `json:"deliveryStatus,omitempty"`
	LifecycleReason   string                 `json:"lifecycleReason,omitempty"`
	Tier              string                 `json:"tier,omitempty"`
	ScheduledTier     string                 `json:"scheduledTier,omitempty"`
	RequestedTier     string                 `json:"requestedTier,omitempty"`
	AccountScope      InventoryAccountScope  `json:"accountScope"`
	Expiry            InventoryExpiry        `json:"expiry"`
	RegionalScope     InventoryRegionalScope `json:"regionalScope"`
	DataRetentionDays int32                  `json:"dataRetentionDays"`
	Scheduled         bool                   `json:"scheduled,omitempty"`
}

func inventoryConfigKeyFn(v *InventoryConfig) string { return v.ID }

// InventoryExpiryInput is the ExpiryNotification member of PutInventoryConfiguration.
type InventoryExpiryInput struct {
	Enabled      *bool
	LeadTimeDays *int32
	Channel      string
	TopicArn     string
	Frequency    string
}

// PutInventoryParams is the PutInventoryConfiguration input.
type PutInventoryParams struct {
	DataRetentionDays *int32
	Expiry            *InventoryExpiryInput
	Status            string
	Tier              string
	Lifecycle         string
	AccountScope      InventoryAccountScope
	RegionalScope     InventoryRegionalScope
}

func validationErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidParameter, fmt.Sprintf(format, args...))
}

func validateInventoryScopes(a InventoryAccountScope, r InventoryRegionalScope) error {
	if err := validateAccountScope(a); err != nil {
		return err
	}

	return validateRegionalScope(r)
}

func validateAccountScope(a InventoryAccountScope) error {
	switch a.Mode {
	case "ALL_ACCOUNTS":
		if len(a.AccountIDs) > 0 || len(a.OUIDs) > 0 {
			return validationErr(
				"AccountIds and OrganizationalUnitIds are not allowed when AccountScope Mode is ALL_ACCOUNTS",
			)
		}
	case scopeInclude, scopeExclude:
		if len(a.AccountIDs) == 0 && len(a.OUIDs) == 0 {
			return validationErr("AccountScope with Mode %s needs AccountIds or OrganizationalUnitIds", a.Mode)
		}
	default:
		return validationErr("AccountScope Mode %q is not valid", a.Mode)
	}

	for _, id := range a.AccountIDs {
		if len(id) != accountIDLength {
			return validationErr("AccountIds entry %q is not a 12-digit account ID", id)
		}
	}

	return nil
}

func validateRegionalScope(r InventoryRegionalScope) error {
	switch r.Mode {
	case "ALL_REGIONS":
		if len(r.Regions) > 0 {
			return validationErr("Regions is not allowed when RegionalScope Mode is ALL_REGIONS")
		}
	case scopeInclude, scopeExclude:
		if len(r.Regions) == 0 {
			return validationErr("RegionalScope with Mode %s needs Regions", r.Mode)
		}
	default:
		return validationErr("RegionalScope Mode %q is not valid", r.Mode)
	}

	for _, reg := range r.Regions {
		if !regionpeers.ValidRegion(reg) {
			return validationErr("Regions entry %q is not a Region code", reg)
		}
	}

	return nil
}

const accountIDLength = 12

func validatePutInventory(p *PutInventoryParams) error {
	if err := validateInventoryScopes(p.AccountScope, p.RegionalScope); err != nil {
		return err
	}

	if p.Status != inventoryStatusEnabled && p.Status != inventoryStatusDisabled {
		return validationErr("Status %q is not valid", p.Status)
	}

	if d := p.DataRetentionDays; d != nil && (*d < inventoryMinRetain || *d > inventoryMaxRetain) {
		return validationErr("DataRetentionDays must be between %d and %d", inventoryMinRetain, inventoryMaxRetain)
	}

	if p.Tier != "" && p.Tier != tierEssentials && p.Tier != tierPro {
		return validationErr("InventoryTier %q is not valid", p.Tier)
	}

	if p.Lifecycle != "" && p.Lifecycle != inventoryStatusEnabled && p.Lifecycle != inventoryStatusDisabled {
		return validationErr("LifecycleManagement Status %q is not valid", p.Lifecycle)
	}

	if p.Lifecycle == inventoryStatusEnabled && p.Status == inventoryStatusDisabled {
		return validationErr("Certificate actions cannot be turned on while Status is DISABLED")
	}

	return validateExpiryInput(p.Expiry)
}

func validateExpiryInput(e *InventoryExpiryInput) error {
	if e == nil {
		return nil
	}

	if e.Frequency != "" && !slices.Contains([]string{frequencyOnce, "DAILY", "WEEKLY"}, e.Frequency) {
		return validationErr("ExpiryNotification Frequency %q is not valid", e.Frequency)
	}

	if e.LeadTimeDays != nil && !slices.Contains([]int32{7, 30, 60, 90}, *e.LeadTimeDays) {
		return validationErr("ExpiryNotification LeadTimeDays must be 7, 30, 60, or 90")
	}

	if e.Channel != "" && e.Channel != "SNS" {
		return validationErr("ExpiryNotification Channel %q is not valid", e.Channel)
	}

	if e.Enabled != nil && *e.Enabled && (e.Channel == "" || e.TopicArn == "") {
		return validationErr("ExpiryNotification Channel and TopicArn are required when Enabled is true")
	}

	return nil
}

func validateTopic(topic, home, managementAccount string) error {
	m := snsTopicARNPattern.FindStringSubmatch(topic)
	if m == nil || len(topic) > 2048 {
		return validationErr("ExpiryNotification TopicArn must be a standard Amazon SNS topic ARN")
	}

	if m[1] != home || m[2] != managementAccount {
		return validationErr("ExpiryNotification TopicArn must be in the management account and the home Region")
	}

	return nil
}

const tierProRank = 2

func tierRank(t string) int {
	switch t {
	case tierEssentials:
		return 1
	case tierPro:
		return tierProRank
	default:
		return 0
	}
}

func (c *InventoryConfig) clone() *InventoryConfig {
	cp := *c
	cp.AccountScope.AccountIDs = slices.Clone(c.AccountScope.AccountIDs)
	cp.AccountScope.OUIDs = slices.Clone(c.AccountScope.OUIDs)
	cp.RegionalScope.Regions = slices.Clone(c.RegionalScope.Regions)

	return &cp
}

// settleInventoryLocked resolves pending provisioning, plan and verification states whose delay has passed.
func (b *InMemoryBackend) settleInventoryLocked(ctx context.Context, cfg *InventoryConfig, trusted bool) {
	now := time.Now().UTC()

	if cfg.Scheduled && !now.Before(cfg.ScheduledAt) {
		cfg.Scheduled = false

		if cfg.ScheduledTier == "" {
			cfg.Tier, cfg.TierStatus = "", ""
			cfg.Status, cfg.Provisioning = inventoryStatusDisabled, provDisabled
		} else {
			cfg.Tier, cfg.TierStatus = cfg.ScheduledTier, tierStatusActive
		}

		cfg.ScheduledTier = ""
	}

	if now.Before(cfg.SettleAt) {
		return
	}

	if cfg.TierStatus == tierStatusPending {
		cfg.TierStatus = tierStatusActive
	}

	cfg.Provisioning, cfg.ReasonCode = settleProvisioning(cfg.Provisioning, cfg.ReasonCode, trusted)
	cfg.LifecycleProv, cfg.LifecycleReason = settleProvisioning(cfg.LifecycleProv, cfg.LifecycleReason, trusted)

	if cfg.DeliveryStatus == deliveryPending {
		logger.Load(ctx).
			InfoContext(ctx, "acm: would verify the inventory expiry notification topic", "topic", cfg.Expiry.TopicArn)

		cfg.DeliveryStatus, cfg.DeliveryUpdatedAt = deliveryVerified, now
	}
}

func settleProvisioning(status, reason string, trusted bool) (string, string) {
	if status != provEnabling {
		return status, reason
	}

	if !trusted {
		return provFailed, reasonTrustedAccess
	}

	return provEnabled, ""
}

// GetInventoryConfiguration returns the organization's inventory configuration.
func (b *InMemoryBackend) GetInventoryConfiguration(ctx context.Context) (*InventoryConfig, error) {
	caller, err := b.authorizeOrgCaller(ctx)
	if err != nil {
		return nil, err
	}

	b.mu.Lock("GetInventoryConfiguration")
	defer b.mu.Unlock()

	cfg, err := b.requireConfigLocked(caller)
	if err != nil {
		return nil, err
	}

	b.settleInventoryLocked(ctx, cfg, caller.info.TrustedAccess)

	return cfg.clone(), nil
}

func (b *InMemoryBackend) requireConfigLocked(caller orgCaller) (*InventoryConfig, error) {
	cfg, ok := b.inventoryConfig.Get(inventoryConfigID)
	if !ok {
		if !caller.isManager {
			return nil, accessDenied("The organization has no certificate inventory configuration.")
		}

		return nil, fmt.Errorf("%w: The organization has no certificate inventory configuration", ErrCertNotFound)
	}

	return cfg, nil
}

// PutInventoryConfiguration creates or updates the organization's inventory configuration.
func (b *InMemoryBackend) PutInventoryConfiguration(
	ctx context.Context,
	p PutInventoryParams,
) (*InventoryConfig, error) {
	caller, err := b.authorizeOrgCaller(ctx)
	if err != nil {
		return nil, err
	}

	if err = validatePutInventory(&p); err != nil {
		return nil, err
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("PutInventoryConfiguration")
	defer b.mu.Unlock()

	cfg, exists := b.inventoryConfig.Get(inventoryConfigID)
	if !exists {
		return b.createInventoryLocked(ctx, caller, region, &p)
	}

	b.settleInventoryLocked(ctx, cfg, caller.info.TrustedAccess)

	if region != cfg.HomeRegion {
		return nil, fmt.Errorf("%w: Call PutInventoryConfiguration in the home Region %s", ErrConflict, cfg.HomeRegion)
	}

	cand := cfg.clone()
	if err = b.applyPutLocked(caller, cand, &p, time.Now().UTC()); err != nil {
		return nil, err
	}

	if reflect.DeepEqual(cfg, cand) {
		b.reverifyLocked(cfg)

		return cfg.clone(), nil
	}

	if cfg.Provisioning == provEnabling || cfg.LifecycleProv == provEnabling {
		return nil, fmt.Errorf("%w: A previous change is still being set up", ErrConflict)
	}

	cand.SettleAt = time.Now().UTC().Add(inventorySettleDelay)
	b.inventoryConfig.Put(cand)

	return cand.clone(), nil
}

func (b *InMemoryBackend) reverifyLocked(cfg *InventoryConfig) {
	if cfg.Expiry.Enabled && cfg.Status == inventoryStatusEnabled {
		cfg.DeliveryStatus = deliveryPending
		cfg.SettleAt = time.Now().UTC().Add(inventorySettleDelay)
	}
}

func (b *InMemoryBackend) createInventoryLocked(
	_ context.Context, caller orgCaller, region string, p *PutInventoryParams,
) (*InventoryConfig, error) {
	if p.Status == inventoryStatusDisabled {
		return nil, fmt.Errorf("%w: The first call must have Status ENABLED", ErrConflict)
	}

	if !caller.isManager {
		return nil, accessDenied("Only the management account can make the first call, because it starts the plan.")
	}

	cfg := &InventoryConfig{
		ID:                inventoryConfigID,
		HomeRegion:        region,
		Status:            inventoryStatusDisabled,
		Provisioning:      provDisabled,
		LifecycleStatus:   inventoryStatusDisabled,
		LifecycleProv:     provDisabled,
		DataRetentionDays: inventoryDefaultRetain,
		Expiry:            InventoryExpiry{Frequency: frequencyOnce, LeadTimeDays: inventoryDefaultLead},
	}

	if err := b.applyPutLocked(caller, cfg, p, time.Now().UTC()); err != nil {
		return nil, err
	}

	cfg.SettleAt = time.Now().UTC().Add(inventorySettleDelay)
	b.inventoryConfig.Put(cfg)

	return cfg.clone(), nil
}

func (b *InMemoryBackend) applyPutLocked(
	caller orgCaller,
	cfg *InventoryConfig,
	p *PutInventoryParams,
	now time.Time,
) error {
	cfg.AccountScope = InventoryAccountScope{
		Mode:       p.AccountScope.Mode,
		AccountIDs: slices.Clone(p.AccountScope.AccountIDs),
		OUIDs:      slices.Clone(p.AccountScope.OUIDs),
	}
	cfg.RegionalScope = InventoryRegionalScope{
		Mode:    p.RegionalScope.Mode,
		Regions: slices.Clone(p.RegionalScope.Regions),
	}

	cfg.DataRetentionDays = inventoryDefaultRetain
	if p.DataRetentionDays != nil {
		cfg.DataRetentionDays = *p.DataRetentionDays
	}

	if err := applyTierLocked(caller, cfg, p, now); err != nil {
		return err
	}

	if err := applyExpiryLocked(caller, cfg, p); err != nil {
		return err
	}

	b.applyStatusLocked(cfg, p)

	return nil
}

func applyTierLocked(caller orgCaller, cfg *InventoryConfig, p *PutInventoryParams, now time.Time) error {
	if p.Status == inventoryStatusDisabled {
		return disableTier(caller, cfg, now)
	}

	if p.Tier == "" {
		if cfg.Tier == "" {
			return validationErr("InventoryTier is required while the organization has no plan")
		}

		return nil
	}

	if !caller.isManager && (cfg.Scheduled && cfg.ScheduledTier == "" || p.Tier != cfg.RequestedTier) {
		return accessDenied("Only the management account can start, change, or end the plan.")
	}

	switch {
	case cfg.Tier == "" || tierRank(p.Tier) > tierRank(cfg.Tier):
		cfg.Tier, cfg.TierStatus, cfg.Scheduled, cfg.ScheduledTier = p.Tier, tierStatusPending, false, ""
	case tierRank(p.Tier) < tierRank(cfg.Tier):
		if !cfg.Scheduled || cfg.ScheduledTier != p.Tier {
			cfg.Scheduled, cfg.ScheduledTier, cfg.ScheduledAt = true, p.Tier, now.Add(inventoryBillingPeriod)
		}
	case cfg.Scheduled:
		return fmt.Errorf("%w: The plan %s is scheduled to change and cannot be named", ErrConflict, p.Tier)
	}

	cfg.RequestedTier = p.Tier

	return nil
}

func disableTier(caller orgCaller, cfg *InventoryConfig, now time.Time) error {
	if cfg.Tier == "" {
		return nil
	}

	if cfg.Scheduled && cfg.ScheduledTier == "" {
		return nil
	}

	if !caller.isManager {
		return accessDenied("Only the management account can start, change, or end the plan.")
	}

	cfg.Scheduled, cfg.ScheduledTier, cfg.ScheduledAt = true, "", now.Add(inventoryBillingPeriod)
	cfg.RequestedTier = ""

	return nil
}

func applyExpiryLocked(caller orgCaller, cfg *InventoryConfig, p *PutInventoryParams) error {
	e := p.Expiry
	if e == nil {
		return nil
	}

	next := InventoryExpiry{Frequency: frequencyOnce, LeadTimeDays: inventoryDefaultLead}
	next.Enabled = e.Enabled != nil && *e.Enabled

	if e.Frequency != "" {
		next.Frequency = e.Frequency
	}

	if e.LeadTimeDays != nil {
		next.LeadTimeDays = *e.LeadTimeDays
	}

	next.Channel, next.TopicArn = e.Channel, e.TopicArn

	if next.Enabled {
		if err := validateTopic(next.TopicArn, cfg.HomeRegion, caller.info.ManagementAccountID); err != nil {
			return err
		}
	}

	if !reflect.DeepEqual(next, cfg.Expiry) {
		cfg.Expiry = next
		cfg.DeliveryStatus, cfg.DeliveryMessage = "", ""

		if next.Enabled {
			cfg.DeliveryStatus = deliveryPending
		}
	}

	return nil
}

func (b *InMemoryBackend) applyStatusLocked(cfg *InventoryConfig, p *PutInventoryParams) {
	if p.Status == inventoryStatusDisabled {
		cfg.LifecycleStatus, cfg.LifecycleProv, cfg.LifecycleReason = inventoryStatusDisabled, provDisabled, ""

		if cfg.Tier == "" {
			cfg.Status, cfg.Provisioning, cfg.ReasonCode = inventoryStatusDisabled, provDisabled, ""
			cfg.Expiry.Enabled, cfg.DeliveryStatus = false, ""
		}

		return
	}

	if cfg.Status != inventoryStatusEnabled {
		cfg.Status, cfg.Provisioning, cfg.ReasonCode = inventoryStatusEnabled, provEnabling, ""
	} else if cfg.Provisioning == provFailed {
		cfg.Provisioning, cfg.ReasonCode = provEnabling, ""
	}

	if p.Lifecycle != "" && p.Lifecycle != cfg.LifecycleStatus {
		cfg.LifecycleStatus = p.Lifecycle

		if p.Lifecycle == inventoryStatusEnabled {
			cfg.LifecycleProv, cfg.LifecycleReason = provEnabling, ""
		} else {
			cfg.LifecycleProv, cfg.LifecycleReason = provDisabled, ""
		}
	}
}
