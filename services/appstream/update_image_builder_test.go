package appstream_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	appstreamsdk "github.com/aws/aws-sdk-go-v2/service/appstream"
	"github.com/aws/aws-sdk-go-v2/service/appstream/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateImageBuilder(t *testing.T) {
	t.Parallel()

	enabled := []types.AgentAccessSetting{
		{AgentAction: types.AgentActionComputerVision, Permission: types.PermissionEnabled},
	}

	tests := []struct {
		in         func(name string) *appstreamsdk.UpdateImageBuilderInput
		check      func(t *testing.T, ib *types.ImageBuilder)
		name       string
		wantErr    string
		keepRun    bool
		missing    bool
		withConfig bool
	}{
		{
			name: "display name and description",
			in: func(n string) *appstreamsdk.UpdateImageBuilderInput {
				return &appstreamsdk.UpdateImageBuilderInput{
					Name: &n, DisplayName: aws.String("shown"), Description: aws.String("desc"),
				}
			},
			check: func(t *testing.T, ib *types.ImageBuilder) {
				t.Helper()
				assert.Equal(t, "shown", aws.ToString(ib.DisplayName))
				assert.Equal(t, "desc", aws.ToString(ib.Description))
			},
		},
		{
			name: "agent access merge keeps stored members",
			in: func(n string) *appstreamsdk.UpdateImageBuilderInput {
				return &appstreamsdk.UpdateImageBuilderInput{
					Name: &n,
					AgentAccessConfig: &types.ImageBuilderAgentAccessConfigForUpdate{
						ScreenImageFormat: types.ScreenImageFormatJpeg,
					},
				}
			},
			withConfig: true,
			check: func(t *testing.T, ib *types.ImageBuilder) {
				t.Helper()
				require.NotNil(t, ib.AgentAccessConfig)
				assert.Equal(t, types.ScreenImageFormatJpeg, ib.AgentAccessConfig.ScreenImageFormat)
				assert.Equal(t, types.ScreenResolutionW1280xH720, ib.AgentAccessConfig.ScreenResolution)
				assert.Len(t, ib.AgentAccessConfig.Settings, 1)
			},
		},
		{
			name: "attributes to delete",
			in: func(n string) *appstreamsdk.UpdateImageBuilderInput {
				return &appstreamsdk.UpdateImageBuilderInput{
					Name: &n,
					AttributesToDelete: []types.ImageBuilderAttribute{
						types.ImageBuilderAttributeAgentAccessConfig,
					},
				}
			},
			withConfig: true,
			check: func(t *testing.T, ib *types.ImageBuilder) {
				t.Helper()
				assert.Nil(t, ib.AgentAccessConfig)
			},
		},
		{
			name: "invalid attribute",
			in: func(n string) *appstreamsdk.UpdateImageBuilderInput {
				return &appstreamsdk.UpdateImageBuilderInput{
					Name: &n, AttributesToDelete: []types.ImageBuilderAttribute{"BOGUS"},
				}
			},
			wantErr: "InvalidParameter",
		},
		{
			name: "running builder rejected",
			in: func(n string) *appstreamsdk.UpdateImageBuilderInput {
				return &appstreamsdk.UpdateImageBuilderInput{Name: &n, Description: aws.String("x")}
			},
			keepRun: true,
			wantErr: "ResourceInUse",
		},
		{
			name: "unknown builder",
			in: func(string) *appstreamsdk.UpdateImageBuilderInput {
				return &appstreamsdk.UpdateImageBuilderInput{Name: aws.String("nope")}
			},
			missing: true,
			wantErr: "ResourceNotFound",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			client := newRealClient(t)
			name := "upd-ib"

			create := &appstreamsdk.CreateImageBuilderInput{
				Name: &name, InstanceType: aws.String("stream.standard.medium"), ImageName: aws.String("some-image"),
			}
			if tt.withConfig {
				create.AgentAccessConfig = &types.ImageBuilderAgentAccessConfig{
					ScreenImageFormat: types.ScreenImageFormatPng,
					ScreenResolution:  types.ScreenResolutionW1280xH720,
					Settings:          enabled,
				}
			}

			_, err := client.CreateImageBuilder(ctx, create)
			require.NoError(t, err)

			if !tt.keepRun {
				_, err = client.StopImageBuilder(ctx, &appstreamsdk.StopImageBuilderInput{Name: &name})
				require.NoError(t, err)
			}

			out, err := client.UpdateImageBuilder(ctx, tt.in(name))
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			tt.check(t, out.ImageBuilder)

			desc, err := client.DescribeImageBuilders(
				ctx,
				&appstreamsdk.DescribeImageBuildersInput{Names: []string{name}},
			)
			require.NoError(t, err)
			require.Len(t, desc.ImageBuilders, 1)
			tt.check(t, &desc.ImageBuilders[0])
		})
	}
}
