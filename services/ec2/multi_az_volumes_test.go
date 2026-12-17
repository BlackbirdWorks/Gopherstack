package ec2_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	ec2sdk "github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/ec2"
)

func createMultiAZVolume(t *testing.T, client *ec2sdk.Client, active, standby string) string {
	t.Helper()

	out, err := client.CreateVolume(t.Context(), &ec2sdk.CreateVolumeInput{
		AvailabilityZone: aws.String(active), Size: aws.Int32(10),
		MultiAvailabilityZoneConfiguration: &types.MultiAvailabilityZoneVolumeConfigurationRequest{
			ConfigurationType: types.MultiAzConfigurationTypeMultiAz1,
			StandbyAvailabilityZones: []types.StandbyVolumeAvailabilityZoneRequest{
				{AvailabilityZone: aws.String(standby)},
			},
		},
	})
	require.NoError(t, err)

	return aws.ToString(out.VolumeId)
}

func TestFailoverVolumes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, client *ec2sdk.Client)
		name string
	}{
		{name: "single volume swaps zones", run: func(t *testing.T, client *ec2sdk.Client) {
			t.Helper()

			id := createMultiAZVolume(t, client, "us-east-1a", "us-east-1b")

			desc, err := client.DescribeVolumes(t.Context(), &ec2sdk.DescribeVolumesInput{VolumeIds: []string{id}})
			require.NoError(t, err)

			cfg := desc.Volumes[0].MultiAvailabilityZoneConfiguration
			require.NotNil(t, cfg)
			assert.Equal(t, types.MultiAzConfigurationTypeMultiAz1, cfg.ConfigurationType)
			require.Len(t, cfg.StandbyAvailabilityZones, 1)
			assert.Equal(t, "us-east-1b", aws.ToString(cfg.StandbyAvailabilityZones[0].AvailabilityZone))
			assert.Equal(t, "use1-az2", aws.ToString(cfg.StandbyAvailabilityZones[0].AvailabilityZoneId))

			out, err := client.FailoverVolumes(t.Context(), &ec2sdk.FailoverVolumesInput{VolumeId: aws.String(id)})
			require.NoError(t, err)
			require.Len(t, out.VolumeFailovers, 1)

			f := out.VolumeFailovers[0]
			assert.Equal(t, id, aws.ToString(f.VolumeId))
			assert.Equal(t, "us-east-1a", aws.ToString(f.SourceActiveAvailabilityZone))
			assert.Equal(t, "use1-az1", aws.ToString(f.SourceActiveAvailabilityZoneId))
			assert.Equal(t, "us-east-1b", aws.ToString(f.TargetActiveAvailabilityZone))
			require.Len(t, f.TargetStandbyAvailabilityZones, 1)
			assert.Equal(t, "us-east-1a", aws.ToString(f.TargetStandbyAvailabilityZones[0].AvailabilityZone))
			require.Len(t, f.SourceStandbyAvailabilityZones, 1)
			assert.Equal(t, "us-east-1b", aws.ToString(f.SourceStandbyAvailabilityZones[0].AvailabilityZone))

			desc, err = client.DescribeVolumes(t.Context(), &ec2sdk.DescribeVolumesInput{VolumeIds: []string{id}})
			require.NoError(t, err)
			assert.Equal(t, "us-east-1b", aws.ToString(desc.Volumes[0].AvailabilityZone))
			assert.Equal(
				t,
				"us-east-1a",
				aws.ToString(
					desc.Volumes[0].MultiAvailabilityZoneConfiguration.StandbyAvailabilityZones[0].AvailabilityZone,
				),
			)

			back, err := client.FailoverVolumes(t.Context(), &ec2sdk.FailoverVolumesInput{
				VolumeId: aws.String(id), SourceActiveAvailabilityZoneId: aws.String("use1-az2"),
			})
			require.NoError(t, err)
			assert.Equal(t, "us-east-1a", aws.ToString(back.VolumeFailovers[0].TargetActiveAvailabilityZone))
		}},
		{name: "standby by zone id", run: func(t *testing.T, client *ec2sdk.Client) {
			t.Helper()

			out, err := client.CreateVolume(t.Context(), &ec2sdk.CreateVolumeInput{
				AvailabilityZone: aws.String("us-east-1a"), Size: aws.Int32(10),
				MultiAvailabilityZoneConfiguration: &types.MultiAvailabilityZoneVolumeConfigurationRequest{
					ConfigurationType: types.MultiAzConfigurationTypeMultiAz1,
					StandbyAvailabilityZones: []types.StandbyVolumeAvailabilityZoneRequest{
						{AvailabilityZoneId: aws.String("use1-az3")},
					},
				},
			})
			require.NoError(t, err)
			require.NotNil(t, out.MultiAvailabilityZoneConfiguration)
			assert.Equal(t, "us-east-1c",
				aws.ToString(out.MultiAvailabilityZoneConfiguration.StandbyAvailabilityZones[0].AvailabilityZone))
		}},
		{name: "instance fails over attached volumes in its zone", run: func(t *testing.T, client *ec2sdk.Client) {
			t.Helper()

			run, err := client.RunInstances(t.Context(), &ec2sdk.RunInstancesInput{
				ImageId: aws.String("ami-parity-test"), InstanceType: types.InstanceTypeT3Micro,
				MinCount: aws.Int32(1), MaxCount: aws.Int32(1),
			})
			require.NoError(t, err)

			inst := aws.ToString(run.Instances[0].InstanceId)
			az := aws.ToString(run.Instances[0].Placement.AvailabilityZone)
			other := "us-east-1c"

			if az == other {
				other = "us-east-1b"
			}

			attached := createMultiAZVolume(t, client, az, other)
			_ = createMultiAZVolume(t, client, az, other)
			single, err := client.CreateVolume(t.Context(), &ec2sdk.CreateVolumeInput{
				AvailabilityZone: aws.String(az), Size: aws.Int32(10),
			})
			require.NoError(t, err)

			for i, v := range []string{attached, aws.ToString(single.VolumeId)} {
				_, err = client.AttachVolume(t.Context(), &ec2sdk.AttachVolumeInput{
					VolumeId: aws.String(
						v,
					), InstanceId: aws.String(inst), Device: aws.String("/dev/sdf" + string(rune('f'+i))),
				})
				require.NoError(t, err)
			}

			out, err := client.FailoverVolumes(t.Context(), &ec2sdk.FailoverVolumesInput{InstanceId: aws.String(inst)})
			require.NoError(t, err)
			require.Len(t, out.VolumeFailovers, 1)
			assert.Equal(t, attached, aws.ToString(out.VolumeFailovers[0].VolumeId))
			assert.Equal(t, other, aws.ToString(out.VolumeFailovers[0].TargetActiveAvailabilityZone))

			again, err := client.FailoverVolumes(
				t.Context(),
				&ec2sdk.FailoverVolumesInput{InstanceId: aws.String(inst)},
			)
			require.NoError(t, err)
			assert.Empty(t, again.VolumeFailovers)
		}},
		{name: "errors", run: func(t *testing.T, client *ec2sdk.Client) {
			t.Helper()

			id := createMultiAZVolume(t, client, "us-east-1a", "us-east-1b")
			plain, err := client.CreateVolume(t.Context(), &ec2sdk.CreateVolumeInput{
				AvailabilityZone: aws.String("us-east-1a"), Size: aws.Int32(10),
			})
			require.NoError(t, err)

			_, err = client.FailoverVolumes(t.Context(), &ec2sdk.FailoverVolumesInput{})
			requireEC2Code(t, err, "MissingParameter")

			_, err = client.FailoverVolumes(t.Context(), &ec2sdk.FailoverVolumesInput{
				VolumeId: aws.String(id), InstanceId: aws.String("i-1"),
			})
			requireEC2Code(t, err, "InvalidParameterCombination")

			_, err = client.FailoverVolumes(t.Context(), &ec2sdk.FailoverVolumesInput{VolumeId: plain.VolumeId})
			requireEC2Code(t, err, "InvalidParameterValue")

			_, err = client.FailoverVolumes(t.Context(), &ec2sdk.FailoverVolumesInput{VolumeId: aws.String("vol-0")})
			requireEC2Code(t, err, "InvalidVolume.NotFound")

			_, err = client.FailoverVolumes(t.Context(), &ec2sdk.FailoverVolumesInput{
				VolumeId: aws.String(id), SourceActiveAvailabilityZone: aws.String("us-east-1b"),
			})
			requireEC2Code(t, err, "InvalidParameterValue")

			_, err = client.FailoverVolumes(t.Context(), &ec2sdk.FailoverVolumesInput{InstanceId: aws.String("i-0")})
			requireEC2Code(t, err, "InvalidInstanceID.NotFound")

			_, err = client.CreateVolume(t.Context(), &ec2sdk.CreateVolumeInput{
				AvailabilityZone: aws.String("us-east-1a"), Size: aws.Int32(10),
				MultiAvailabilityZoneConfiguration: &types.MultiAvailabilityZoneVolumeConfigurationRequest{
					ConfigurationType: types.MultiAzConfigurationTypeMultiAz1,
					StandbyAvailabilityZones: []types.StandbyVolumeAvailabilityZoneRequest{
						{AvailabilityZone: aws.String("us-east-1a")},
					},
				},
			})
			requireEC2Code(t, err, "InvalidParameterValue")
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := ec2.NewHandler(ec2.NewInMemoryBackend("000000000000", "us-east-1"))
			h.AccountID = "000000000000"
			tt.run(t, newTestEC2Client(t, h))
		})
	}
}
