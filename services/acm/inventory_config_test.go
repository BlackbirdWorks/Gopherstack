package acm_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	acmsdk "github.com/aws/aws-sdk-go-v2/service/acm"
	"github.com/aws/aws-sdk-go-v2/service/acm/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/acm"
)

func TestInventory_CallerChecks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		org     acm.OrgReader
		name    string
		account string
		region  string
		code    string
	}{
		{name: "no_reader", org: nil, account: acctMgmt, region: homeRegion, code: "AccessDeniedException"},
		{name: "no_organization", org: fakeOrg{}, account: acctMgmt, region: homeRegion, code: "AccessDeniedException"},
		{
			name:    "stranger",
			org:     newFakeOrg(true),
			account: acctStranger,
			region:  homeRegion,
			code:    "AccessDeniedException",
		},
		{
			name:    "plain_member",
			org:     newFakeOrg(true),
			account: acctMember,
			region:  homeRegion,
			code:    "AccessDeniedException",
		},
		{
			name:    "admin_before_config",
			org:     newFakeOrg(true),
			account: acctAdmin,
			region:  homeRegion,
			code:    "AccessDeniedException",
		},
		{
			name:    "management_before_config",
			org:     newFakeOrg(true),
			account: acctMgmt,
			region:  homeRegion,
			code:    "ResourceNotFoundException",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c := newOrgEnv(t, tc.org, nil).client(t, tc.account, tc.region)
			_, err := c.GetInventoryConfiguration(t.Context(), &acmsdk.GetInventoryConfigurationInput{})
			requireAPICode(t, err, tc.code)

			_, err = c.SearchInventory(t.Context(), &acmsdk.SearchInventoryInput{})
			requireAPICode(t, err, tc.code)
		})
	}
}

func TestInventory_InsightsBeforeConfig(t *testing.T) {
	t.Parallel()

	env := newOrgEnv(t, newFakeOrg(true), nil)
	out, err := env.client(t, acctMgmt, homeRegion).GetInventoryInsights(t.Context(), &acmsdk.GetInventoryInsightsInput{
		RequestedAggregates: []types.InventoryAggregateRequest{
			&types.InventoryAggregateRequestMemberExpiryWindow{},
			&types.InventoryAggregateRequestMemberRegion{},
		},
	})
	require.NoError(t, err)
	assert.EqualValues(t, 0, aws.ToInt64(out.CertificateCount))
	assert.Nil(t, out.UpdatedAt)
	require.Len(t, out.Aggregates, 2)
	assert.Equal(t, types.InventoryAggregateStatusFailed, out.Aggregates[0].Status)
	assert.Equal(t, types.InventoryAggregateStatusComplete, out.Aggregates[1].Status)
	assert.Empty(t, out.Aggregates[1].Groups)

	_, err = env.client(t, acctAdmin, homeRegion).GetInventoryInsights(t.Context(), &acmsdk.GetInventoryInsightsInput{
		RequestedAggregates: []types.InventoryAggregateRequest{},
	})
	requireAPICode(t, err, "AccessDeniedException")
}

func TestInventory_PutValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mutate func(in *acmsdk.PutInventoryConfigurationInput)
		name   string
		code   string
	}{
		{
			name: "all_accounts_with_ids",
			code: "ValidationException",
			mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
				in.AccountScope.AccountIds = []string{acctMember}
			},
		},
		{
			name: "include_without_ids",
			code: "ValidationException",
			mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
				in.AccountScope.Mode = types.AccountScopeModeInclude
			},
		},
		{name: "bad_account_id", code: "ValidationException", mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
			in.AccountScope = &types.AccountScope{Mode: types.AccountScopeModeInclude, AccountIds: []string{"123"}}
		}},
		{
			name: "all_regions_with_list",
			code: "ValidationException",
			mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
				in.RegionalScope.Regions = []string{"us-east-1"}
			},
		},
		{name: "bad_region", code: "ValidationException", mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
			in.RegionalScope = &types.RegionalScope{Mode: types.RegionalScopeModeInclude, Regions: []string{"nowhere"}}
		}},
		{name: "retention_low", code: "ValidationException", mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
			in.DataRetentionDays = aws.Int32(30)
		}},
		{name: "retention_high", code: "ValidationException", mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
			in.DataRetentionDays = aws.Int32(400)
		}},
		{name: "no_tier", code: "ValidationException", mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
			in.InventoryTier = ""
		}},
		{
			name: "lifecycle_while_disabled",
			code: "ValidationException",
			mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
				in.Status = types.InventoryStatusDisabled
				in.LifecycleManagement = &types.LifecycleManagement{Status: types.LifecycleManagementStatusEnabled}
			},
		},
		{
			name: "first_call_disabled",
			code: "ConflictException",
			mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
				in.Status = types.InventoryStatusDisabled
			},
		},
		{
			name: "notification_without_topic",
			code: "ValidationException",
			mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
				in.ExpiryNotification = &types.InventoryExpiryNotification{
					Enabled: aws.Bool(true),
					Channel: types.InventoryNotificationChannelSns,
				}
			},
		},
		{
			name: "notification_topic_wrong_account",
			code: "ValidationException",
			mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
				in.ExpiryNotification = &types.InventoryExpiryNotification{
					Enabled: aws.Bool(true), Channel: types.InventoryNotificationChannelSns,
					TopicArn: aws.String("arn:aws:sns:us-east-1:" + acctMember + ":t"),
				}
			},
		},
		{
			name: "notification_fifo_topic",
			code: "ValidationException",
			mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
				in.ExpiryNotification = &types.InventoryExpiryNotification{
					Enabled: aws.Bool(true), Channel: types.InventoryNotificationChannelSns,
					TopicArn: aws.String("arn:aws:sns:us-east-1:" + acctMgmt + ":t.fifo"),
				}
			},
		},
		{
			name: "notification_lead_time",
			code: "ValidationException",
			mutate: func(in *acmsdk.PutInventoryConfigurationInput) {
				in.ExpiryNotification = &types.InventoryExpiryNotification{LeadTimeDays: aws.Int32(10)}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			in := basePut()
			tc.mutate(in)

			_, err := newOrgEnv(
				t,
				newFakeOrg(true),
				nil,
			).client(t, acctMgmt, homeRegion).
				PutInventoryConfiguration(t.Context(), in)
			requireAPICode(t, err, tc.code)
		})
	}
}

func TestInventory_PutFlow(t *testing.T) {
	t.Parallel()

	env := newOrgEnv(t, newFakeOrg(true), nil)
	mgmt := env.client(t, acctMgmt, homeRegion)

	in := basePut()
	in.ExpiryNotification = &types.InventoryExpiryNotification{
		Enabled: aws.Bool(true), Channel: types.InventoryNotificationChannelSns,
		TopicArn: aws.String("arn:aws:sns:us-east-1:" + acctMgmt + ":certs"), LeadTimeDays: aws.Int32(30),
		Frequency: types.InventoryNotificationFrequencyWeekly,
	}

	put, err := mgmt.PutInventoryConfiguration(t.Context(), in)
	require.NoError(t, err)
	assert.Equal(t, types.ProvisioningStatusEnabling, put.Configuration.ProvisioningStatus)
	assert.Equal(t, homeRegion, aws.ToString(put.Configuration.HomeRegion))
	assert.EqualValues(t, 90, aws.ToInt32(put.Configuration.DataRetentionDays))
	assert.Equal(t, types.LifecycleManagementStatusDisabled, put.Configuration.LifecycleManagement.Status)

	got, err := mgmt.GetInventoryConfiguration(t.Context(), &acmsdk.GetInventoryConfigurationInput{})
	require.NoError(t, err)
	require.NotNil(t, got.Configuration.InventoryTierConfiguration)
	assert.Equal(t, types.InventoryTierEssentials, got.Configuration.InventoryTierConfiguration.Tier)
	assert.Equal(t, types.InventoryTierStatusPending, got.Configuration.InventoryTierConfiguration.Status)
	assert.True(t, aws.ToBool(got.Configuration.ExpiryNotification.Enabled))
	assert.EqualValues(t, 30, aws.ToInt32(got.Configuration.ExpiryNotification.LeadTimeDays))
	require.NotNil(t, got.Configuration.LastDeliveryStatus)
	assert.Equal(
		t,
		types.InventoryNotificationDeliveryStatusCodePendingVerification,
		got.Configuration.LastDeliveryStatus.Status,
	)

	_, err = mgmt.PutInventoryConfiguration(t.Context(), in)
	require.NoError(t, err, "repeating the stored configuration is accepted")

	changed := basePut()
	changed.DataRetentionDays = aws.Int32(120)
	changed.ExpiryNotification = in.ExpiryNotification
	_, err = mgmt.PutInventoryConfiguration(t.Context(), changed)
	requireAPICode(t, err, "ConflictException")

	_, err = env.client(t, acctMgmt, "us-west-2").PutInventoryConfiguration(t.Context(), in)
	requireAPICode(t, err, "ConflictException")
}

func TestInventory_DelegatedAdminPlan(t *testing.T) {
	t.Parallel()

	env := newOrgEnv(t, newFakeOrg(true), nil)
	env.putConfig(t)

	admin := env.client(t, acctAdmin, homeRegion)

	got, err := admin.GetInventoryConfiguration(t.Context(), &acmsdk.GetInventoryConfigurationInput{})
	require.NoError(t, err)
	assert.Equal(t, homeRegion, aws.ToString(got.Configuration.HomeRegion))

	same := basePut()
	_, err = admin.PutInventoryConfiguration(t.Context(), same)
	require.NoError(t, err, "naming the plan last requested is allowed")

	other := basePut()
	other.InventoryTier = types.InventoryTierPro
	_, err = admin.PutInventoryConfiguration(t.Context(), other)
	requireAPICode(t, err, "AccessDeniedException")

	first := newOrgEnv(t, newFakeOrg(true), nil)
	_, err = first.client(t, acctAdmin, homeRegion).PutInventoryConfiguration(t.Context(), basePut())
	requireAPICode(t, err, "AccessDeniedException")
}

func settledCtx(t *testing.T) (*acm.InMemoryBackend, acm.PutInventoryParams) {
	t.Helper()

	b := acm.NewInMemoryBackend(acctMgmt, homeRegion)
	b.SetOrgReader(newFakeOrg(true))

	return b, acm.PutInventoryParams{
		AccountScope:  acm.InventoryAccountScope{Mode: "ALL_ACCOUNTS"},
		RegionalScope: acm.InventoryRegionalScope{Mode: "ALL_REGIONS"},
		Status:        "ENABLED",
		Tier:          "ESSENTIALS",
	}
}

func TestInventory_ProvisioningSettles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		wantProv string
		wantCode string
		trusted  bool
	}{
		{name: "trusted_access_on", trusted: true, wantProv: "ENABLED"},
		{name: "trusted_access_off", trusted: false, wantProv: "FAILED", wantCode: "TRUSTED_ACCESS_DISABLED"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				b, p := settledCtx(t)
				b.SetOrgReader(newFakeOrg(tc.trusted))
				p.Lifecycle = "ENABLED"
				ctx := callCtx(acctMgmt, homeRegion)

				cfg, err := b.PutInventoryConfiguration(ctx, p)
				require.NoError(t, err)
				assert.Equal(t, "ENABLING", cfg.Provisioning)

				time.Sleep(3 * time.Second)

				cfg, err = b.GetInventoryConfiguration(ctx)
				require.NoError(t, err)
				assert.Equal(t, tc.wantProv, cfg.Provisioning)
				assert.Equal(t, tc.wantCode, cfg.ReasonCode)
				assert.Equal(t, "ACTIVE", cfg.TierStatus)
			})
		})
	}
}

func TestInventory_PlanChanges(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		b, p := settledCtx(t)
		p.Tier = "PRO"
		ctx := callCtx(acctMgmt, homeRegion)

		_, err := b.PutInventoryConfiguration(ctx, p)
		require.NoError(t, err)
		time.Sleep(3 * time.Second)

		p.Tier = "ESSENTIALS"
		cfg, err := b.PutInventoryConfiguration(ctx, p)
		require.NoError(t, err)
		assert.True(t, cfg.Scheduled)
		assert.Equal(t, "ESSENTIALS", cfg.ScheduledTier)
		assert.Equal(t, "PRO", cfg.Tier)

		p.Tier = "PRO"
		_, err = b.PutInventoryConfiguration(ctx, p)
		require.ErrorIs(t, err, acm.ErrConflict, "naming the plan in effect while a downgrade is scheduled")

		time.Sleep(31 * 24 * time.Hour)

		cfg, err = b.GetInventoryConfiguration(ctx)
		require.NoError(t, err)
		assert.Equal(t, "ESSENTIALS", cfg.Tier)
		assert.False(t, cfg.Scheduled)

		p.Status, p.Tier = "DISABLED", ""
		cfg, err = b.PutInventoryConfiguration(ctx, p)
		require.NoError(t, err)
		assert.Equal(t, "ENABLED", cfg.Status, "collection stays on until the plan ends")
		assert.True(t, cfg.Scheduled)
		assert.Empty(t, cfg.ScheduledTier)

		time.Sleep(31 * 24 * time.Hour)

		cfg, err = b.GetInventoryConfiguration(ctx)
		require.NoError(t, err)
		assert.Equal(t, "DISABLED", cfg.Status)
		assert.Empty(t, cfg.Tier)
	})
}
