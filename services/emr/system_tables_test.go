package emr_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	emrsdk "github.com/aws/aws-sdk-go-v2/service/emr"
	emrtypes "github.com/aws/aws-sdk-go-v2/service/emr/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/emr"
)

const (
	stKeyA = "arn:aws:kms:us-east-1:000000000000:key/aaaaaaaa-1111"
	stKeyB = "arn:aws:kms:us-east-1:000000000000:key/bbbbbbbb-2222"
)

func stCfg(
	p emrtypes.SystemTablesPlatform,
	mode emrtypes.SystemTablesMode,
	key string,
) emrtypes.SystemTablesConfiguration {
	c := emrtypes.SystemTablesConfiguration{Platform: p, SystemTables: &emrtypes.SystemTablesSelection{Mode: mode}}
	if key != "" {
		c.EncryptionConfiguration = &emrtypes.SystemTablesEncryptionConfiguration{KmsKeyArn: aws.String(key)}
	}

	return c
}

func TestGetSystemTablesConfiguration_Default(t *testing.T) {
	t.Parallel()

	client := newTestEMRClient(t, emr.NewHandler(emr.NewInMemoryBackend("000000000000", "us-east-1")))

	tests := []struct {
		name      string
		platform  emrtypes.SystemTablesPlatform
		wantCount int
		wantErr   bool
	}{
		{name: "all platforms", wantCount: 3},
		{name: "one platform", platform: emrtypes.SystemTablesPlatformEmrEks, wantCount: 1},
		{name: "bad platform", platform: "NOPE", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out, err := client.GetSystemTablesConfiguration(t.Context(), &emrsdk.GetSystemTablesConfigurationInput{
				Platform: tt.platform,
			})
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			require.Len(t, out.Configurations, tt.wantCount)

			for _, c := range out.Configurations {
				assert.Equal(t, emrtypes.SystemTablesModeNone, c.SystemTables.Mode)
				assert.Nil(t, c.EncryptionConfiguration)
				require.Len(t, c.Tables, 4)

				for _, tbl := range c.Tables {
					assert.Equal(t, emrtypes.SystemTableStatusDisabled, tbl.Status)
				}
			}
		})
	}
}

func TestPutSystemTablesConfiguration(t *testing.T) {
	t.Parallel()

	ec2, sls := emrtypes.SystemTablesPlatformEmrEc2, emrtypes.SystemTablesPlatformEmrServerless
	all, none := emrtypes.SystemTablesModeAll, emrtypes.SystemTablesModeNone

	tests := []struct {
		name    string
		first   []emrtypes.SystemTablesConfiguration
		second  []emrtypes.SystemTablesConfiguration
		wantErr bool
	}{
		{name: "enable one", second: []emrtypes.SystemTablesConfiguration{stCfg(ec2, all, "")}},
		{
			name:   "enable with key",
			second: []emrtypes.SystemTablesConfiguration{stCfg(ec2, all, stKeyA), stCfg(sls, all, stKeyA)},
		},
		{name: "empty request", second: []emrtypes.SystemTablesConfiguration{}, wantErr: true},
		{
			name:    "duplicate platform",
			second:  []emrtypes.SystemTablesConfiguration{stCfg(ec2, all, ""), stCfg(ec2, none, "")},
			wantErr: true,
		},
		{name: "key with none", second: []emrtypes.SystemTablesConfiguration{stCfg(ec2, none, stKeyA)}, wantErr: true},
		{name: "bad key", second: []emrtypes.SystemTablesConfiguration{stCfg(ec2, all, "alias/x")}, wantErr: true},
		{
			name:    "two keys",
			second:  []emrtypes.SystemTablesConfiguration{stCfg(ec2, all, stKeyA), stCfg(sls, all, stKeyB)},
			wantErr: true,
		},
		{
			name:    "change key of existing tables",
			first:   []emrtypes.SystemTablesConfiguration{stCfg(ec2, all, stKeyA)},
			second:  []emrtypes.SystemTablesConfiguration{stCfg(sls, all, stKeyB)},
			wantErr: true,
		},
		{
			name:   "change key after disabling all",
			first:  []emrtypes.SystemTablesConfiguration{stCfg(ec2, all, stKeyA)},
			second: []emrtypes.SystemTablesConfiguration{stCfg(ec2, none, ""), stCfg(sls, all, stKeyB)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestEMRClient(t, emr.NewHandler(emr.NewInMemoryBackend("000000000000", "us-east-1")))

			if tt.first != nil {
				_, err := client.PutSystemTablesConfiguration(
					t.Context(),
					&emrsdk.PutSystemTablesConfigurationInput{Platforms: tt.first},
				)
				require.NoError(t, err)
			}

			out, err := client.PutSystemTablesConfiguration(
				t.Context(),
				&emrsdk.PutSystemTablesConfigurationInput{Platforms: tt.second},
			)
			if tt.wantErr {
				var ire *emrtypes.InvalidRequestException
				require.ErrorAs(t, err, &ire)

				return
			}

			require.NoError(t, err)
			require.Len(t, out.Configurations, 3, "every platform is returned")

			got, err := client.GetSystemTablesConfiguration(t.Context(), &emrsdk.GetSystemTablesConfigurationInput{})
			require.NoError(t, err)
			assert.Equal(t, out.Configurations, got.Configurations)

			for _, want := range tt.second {
				for _, c := range got.Configurations {
					if c.Platform != want.Platform {
						continue
					}

					assert.Equal(t, want.SystemTables.Mode, c.SystemTables.Mode)

					if want.SystemTables.Mode == all {
						assert.Equal(t, emrtypes.SystemTableStatusProvisioning, c.Tables[0].Status)
					}

					if want.EncryptionConfiguration != nil {
						require.NotNil(t, c.EncryptionConfiguration)
						assert.Equal(
							t,
							aws.ToString(want.EncryptionConfiguration.KmsKeyArn),
							aws.ToString(c.EncryptionConfiguration.KmsKeyArn),
						)
					}
				}
			}
		})
	}
}
