package s3files_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	s3filessdk "github.com/aws/aws-sdk-go-v2/service/s3files"
	"github.com/aws/aws-sdk-go-v2/service/s3files/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateMountSession(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in        func(fsID string) *s3filessdk.CreateMountSessionInput
		name      string
		wantErr   string
		wantCount int
	}{
		{
			name: "default",
			in: func(id string) *s3filessdk.CreateMountSessionInput {
				return &s3filessdk.CreateMountSessionInput{FileSystemId: &id}
			},
			wantCount: 2,
		},
		{
			name: "external network",
			in: func(id string) *s3filessdk.CreateMountSessionInput {
				return &s3filessdk.CreateMountSessionInput{
					FileSystemId:  &id,
					NetworkOrigin: types.NetworkOriginExternalNetwork,
				}
			},
			wantErr: "ValidationException",
		},
		{
			name: "unknown file system",
			in: func(string) *s3filessdk.CreateMountSessionInput {
				return &s3filessdk.CreateMountSessionInput{FileSystemId: aws.String("fs-nope")}
			},
			wantErr: "ResourceNotFoundException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			ctx := t.Context()
			fsID := f.fileSystem(t)

			for _, subnet := range []string{testSubnet, "subnet-bbbb"} {
				_, err := f.client.CreateMountTarget(ctx, &s3filessdk.CreateMountTargetInput{
					FileSystemId: aws.String(fsID), SubnetId: aws.String(subnet),
				})
				require.NoError(t, err)
			}

			out, err := f.client.CreateMountSession(ctx, tt.in(fsID))
			if tt.wantErr != "" {
				assert.Equal(t, tt.wantErr, apiCode(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, fsID, aws.ToString(out.FileSystemId))
			require.Len(t, out.Endpoints, tt.wantCount)

			tokens := map[string]bool{}

			for _, e := range out.Endpoints {
				assert.EqualValues(t, 2049, aws.ToInt32(e.Port))
				assert.NotEmpty(t, aws.ToString(e.Ipv4Address))
				assert.NotNil(t, e.IssuedAt)
				tokens[aws.ToString(e.MountToken)] = true
			}

			assert.Len(t, tokens, tt.wantCount)
		})
	}
}

func TestCreateMountSession_NotAvailable(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.backend.SetLifecycleDelay(time.Hour)

	fsID := f.fileSystem(t)

	_, err := f.client.CreateMountSession(
		t.Context(),
		&s3filessdk.CreateMountSessionInput{FileSystemId: aws.String(fsID)},
	)
	assert.Equal(t, "ConflictException", apiCode(err))
}
