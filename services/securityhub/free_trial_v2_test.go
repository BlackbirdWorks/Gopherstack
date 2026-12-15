package securityhub_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	securityhubsdk "github.com/aws/aws-sdk-go-v2/service/securityhub"
	types "github.com/aws/aws-sdk-go-v2/service/securityhub/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/securityhub"
)

func TestListFreeTrialStatusesV2(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		accountIDs []string
		statuses   []types.FreeTrialStatusValue
		wantAccts  int
		wantTrials int
		enable     bool
	}{
		{name: "enabled", enable: true, wantAccts: 1, wantTrials: 1},
		{name: "not enabled", wantAccts: 1},
		{name: "other account", enable: true, accountIDs: []string{"111111111111"}},
		{name: "own account", enable: true, accountIDs: []string{"000000000000"}, wantAccts: 1, wantTrials: 1},
		{
			name:       "active filter",
			enable:     true,
			statuses:   []types.FreeTrialStatusValue{types.FreeTrialStatusValueActive},
			wantAccts:  1,
			wantTrials: 1,
		},
		{
			name: "inactive filter", enable: true,
			statuses: []types.FreeTrialStatusValue{types.FreeTrialStatusValueInactive},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := securityhub.NewInMemoryBackend("000000000000", "us-east-1")
			client := newTestSecurityHubClient(t, securityhub.NewHandler(backend))

			if tt.enable {
				_, err := client.EnableSecurityHubV2(t.Context(), &securityhubsdk.EnableSecurityHubV2Input{})
				require.NoError(t, err)
			}

			out, err := client.ListFreeTrialStatusesV2(t.Context(), &securityhubsdk.ListFreeTrialStatusesV2Input{
				AccountIds: tt.accountIDs,
				Statuses:   tt.statuses,
			})
			require.NoError(t, err)
			require.Len(t, out.AccountFreeTrialStatuses, tt.wantAccts)

			if tt.wantAccts == 0 {
				return
			}

			acct := out.AccountFreeTrialStatuses[0]
			assert.Equal(t, "000000000000", aws.ToString(acct.AccountId))
			assert.NotNil(t, acct.EvaluatedAt)
			require.Len(t, acct.FreeTrialStatuses, tt.wantTrials)

			if tt.wantTrials == 1 {
				trial := acct.FreeTrialStatuses[0]
				assert.Equal(t, types.FreeTrialTypeSecurityHubV2, trial.FeatureType)
				assert.Equal(t, types.FreeTrialStatusValueActive, trial.Status)
				assert.Equal(t, 30*24*time.Hour, trial.ExpiresAt.Sub(*trial.StartedAt))
			}
		})
	}
}

func TestListFreeTrialStatusesV2Invalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input securityhubsdk.ListFreeTrialStatusesV2Input
	}{
		{name: "bad status", input: securityhubsdk.ListFreeTrialStatusesV2Input{
			Statuses: []types.FreeTrialStatusValue{"EXPIRED"},
		}},
		{name: "bad token", input: securityhubsdk.ListFreeTrialStatusesV2Input{NextToken: aws.String("x")}},
		{name: "too many", input: securityhubsdk.ListFreeTrialStatusesV2Input{MaxResults: aws.Int32(51)}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend := securityhub.NewInMemoryBackend("000000000000", "us-east-1")
			client := newTestSecurityHubClient(t, securityhub.NewHandler(backend))

			_, err := client.ListFreeTrialStatusesV2(t.Context(), &tt.input)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "InvalidInputException")
		})
	}
}

func TestFreeTrialStatusExpires(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status string
		wait   time.Duration
	}{
		{name: "within window", wait: 29 * 24 * time.Hour, status: "ACTIVE"},
		{name: "past window", wait: 31 * 24 * time.Hour, status: "INACTIVE"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				backend := securityhub.NewInMemoryBackend("000000000000", "us-east-1")
				require.NoError(t, backend.EnableSecurityHubV2(nil))
				time.Sleep(tt.wait)

				items, _ := backend.ListFreeTrialStatusesV2(nil, nil, "", 0)
				require.Len(t, items, 1)
				require.Len(t, items[0].FreeTrialList, 1)
				assert.Equal(t, tt.status, items[0].FreeTrialList[0].Status)
			})
		})
	}
}
