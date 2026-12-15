package efs_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	efssdk "github.com/aws/aws-sdk-go-v2/service/efs"
	efstypes "github.com/aws/aws-sdk-go-v2/service/efs/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateMountSession(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in        func(fsID string) *efssdk.CreateMountSessionInput
		name      string
		wantErr   string
		wantCount int
	}{
		{
			name: "one endpoint per mount target",
			in: func(id string) *efssdk.CreateMountSessionInput {
				return &efssdk.CreateMountSessionInput{FileSystemId: &id}
			},
			wantCount: 2,
		},
		{
			name: "aws network origin",
			in: func(id string) *efssdk.CreateMountSessionInput {
				return &efssdk.CreateMountSessionInput{
					FileSystemId:  &id,
					NetworkOrigin: efstypes.NetworkOriginAwsNetwork,
				}
			},
			wantCount: 2,
		},
		{
			name: "external network origin",
			in: func(id string) *efssdk.CreateMountSessionInput {
				return &efssdk.CreateMountSessionInput{
					FileSystemId:  &id,
					NetworkOrigin: efstypes.NetworkOriginExternalNetwork,
				}
			},
			wantErr: "BadRequest",
		},
		{
			name: "unknown file system",
			in: func(string) *efssdk.CreateMountSessionInput {
				return &efssdk.CreateMountSessionInput{FileSystemId: aws.String("fs-nope")}
			},
			wantErr: "FileSystemNotFound",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestEFSSDKClient(t, newTestEFSHandler())
			ctx := t.Context()

			fs, err := client.CreateFileSystem(
				ctx,
				&efssdk.CreateFileSystemInput{CreationToken: aws.String("ms-" + tt.name)},
			)
			require.NoError(t, err)

			for i, subnet := range []string{"subnet-a", "subnet-b", "subnet-c"} {
				in := &efssdk.CreateMountTargetInput{FileSystemId: fs.FileSystemId, SubnetId: aws.String(subnet)}
				if i < 2 {
					in.IpAddress = aws.String("10.0.0." + string(rune('1'+i)))
				}

				_, err = client.CreateMountTarget(ctx, in)
				require.NoError(t, err)
			}

			out, err := client.CreateMountSession(ctx, tt.in(aws.ToString(fs.FileSystemId)))
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, aws.ToString(fs.FileSystemId), aws.ToString(out.FileSystemId))
			require.Len(t, out.Endpoints, tt.wantCount)

			tokens := map[string]bool{}

			for _, e := range out.Endpoints {
				assert.EqualValues(t, 2049, e.Port)
				assert.NotEmpty(t, aws.ToString(e.Ipv4Address))
				assert.NotNil(t, e.IssuedAt)
				tokens[aws.ToString(e.MountToken)] = true
			}

			assert.Len(t, tokens, tt.wantCount, "every endpoint gets its own token")
		})
	}
}

func TestCreateMountSession_PreferredZoneFirst(t *testing.T) {
	t.Parallel()

	client := newTestEFSSDKClient(t, newTestEFSHandler())
	ctx := t.Context()

	fs, err := client.CreateFileSystem(ctx, &efssdk.CreateFileSystemInput{CreationToken: aws.String("pz")})
	require.NoError(t, err)

	zones := make([]string, 0, 3)

	for _, subnet := range []string{"subnet-a", "subnet-b", "subnet-c"} {
		mt, mtErr := client.CreateMountTarget(ctx, &efssdk.CreateMountTargetInput{
			FileSystemId: fs.FileSystemId,
			SubnetId:     aws.String(subnet),
			IpAddress:    aws.String("10.0.1." + subnet[len(subnet)-1:]),
		})
		require.NoError(t, mtErr)

		zones = append(zones, aws.ToString(mt.AvailabilityZoneId))
	}

	want := zones[len(zones)-1]

	out, err := client.CreateMountSession(ctx, &efssdk.CreateMountSessionInput{
		FileSystemId: fs.FileSystemId, PreferredAvailabilityZoneId: aws.String(want),
	})
	require.NoError(t, err)
	require.NotEmpty(t, out.Endpoints)
	assert.Equal(t, want, aws.ToString(out.Endpoints[0].AvailabilityZoneId))
	assert.Equal(t, want, aws.ToString(out.PreferredAvailabilityZoneId))
}
