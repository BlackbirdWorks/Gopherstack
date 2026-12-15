package autoscaling_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	assdk "github.com/aws/aws-sdk-go-v2/service/autoscaling"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/autoscaling"
)

func TestPutAccountSetting_Validation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		key     string
		value   string
		wantErr bool
	}{
		{name: "enabled", key: "feature-a", value: "enabled"},
		{name: "disabled", key: "feature-a", value: "disabled"},
		{name: "bad value", key: "feature-a", value: "on", wantErr: true},
		{name: "empty value", key: "feature-a", value: "", wantErr: true},
		{name: "empty name", key: "", value: "enabled", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)
			_, err := client.PutAccountSetting(t.Context(), &assdk.PutAccountSettingInput{
				Name: aws.String(tt.key), Value: aws.String(tt.value),
			})

			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestDescribeAccountSettings(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)
	ctx := t.Context()

	out, err := client.DescribeAccountSettings(ctx, &assdk.DescribeAccountSettingsInput{})
	require.NoError(t, err)
	assert.Empty(t, out.Settings)

	for _, n := range []string{"c", "a", "b"} {
		_, err = client.PutAccountSetting(ctx, &assdk.PutAccountSettingInput{
			Name: aws.String(n), Value: aws.String("enabled"),
		})
		require.NoError(t, err)
	}

	_, err = client.PutAccountSetting(ctx, &assdk.PutAccountSettingInput{
		Name: aws.String("a"), Value: aws.String("disabled"),
	})
	require.NoError(t, err)

	tests := []struct {
		name      string
		in        *assdk.DescribeAccountSettingsInput
		wantNames []string
		wantNext  bool
	}{
		{name: "all", in: &assdk.DescribeAccountSettingsInput{}, wantNames: []string{"a", "b", "c"}},
		{name: "by name", in: &assdk.DescribeAccountSettingsInput{Name: aws.String("a")}, wantNames: []string{"a"}},
		{name: "missing", in: &assdk.DescribeAccountSettingsInput{Name: aws.String("zzz")}},
		{
			name:      "paged",
			in:        &assdk.DescribeAccountSettingsInput{MaxRecords: aws.Int32(2)},
			wantNames: []string{"a", "b"},
			wantNext:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, descErr := client.DescribeAccountSettings(ctx, tt.in)
			require.NoError(t, descErr)

			names := make([]string, 0, len(got.Settings))
			for _, s := range got.Settings {
				names = append(names, aws.ToString(s.Name))
				assert.Equal(t, "none", aws.ToString(s.EnforcementType))

				if aws.ToString(s.Name) == "a" {
					assert.Equal(t, "disabled", aws.ToString(s.Value))
				}
			}

			assert.Equal(t, tt.wantNames == nil, len(names) == 0)
			assert.ElementsMatch(t, tt.wantNames, names)
			assert.Equal(t, tt.wantNext, got.NextToken != nil)
		})
	}
}

func TestAccountSettings_SnapshotRestore(t *testing.T) {
	t.Parallel()

	b := autoscaling.NewInMemoryBackend()
	require.NoError(t, b.PutAccountSetting("feature-a", "enabled"))

	snap := b.Snapshot(t.Context())
	fresh := autoscaling.NewInMemoryBackend()
	require.NoError(t, fresh.Restore(t.Context(), snap))

	got := fresh.DescribeAccountSettings("")
	require.Len(t, got, 1)
	assert.Equal(t, "enabled", got[0].Value)
}
