package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	bedrocksdk "github.com/aws/aws-sdk-go-v2/service/bedrock"
	bedrocktypes "github.com/aws/aws-sdk-go-v2/service/bedrock/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_Bedrock_ProjectsAndRetentionStorage drives projects and data
// retention storage through the real SDK.
func TestIntegration_Bedrock_ProjectsAndRetentionStorage(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createBedrockClient(t)

	proj, err := client.CreateProject(ctx, &bedrocksdk.CreateProjectInput{
		Name: aws.String("integ-" + uuid.NewString()[:8]),
		Tags: []bedrocktypes.Tag{{Key: aws.String("suite"), Value: aws.String("integration")}},
	})
	require.NoError(t, err, "CreateProject should succeed")
	assert.Equal(t, bedrocktypes.ProjectStatusActive, proj.Status)

	tags, err := client.ListTagsForResource(ctx, &bedrocksdk.ListTagsForResourceInput{ResourceARN: proj.Arn})
	require.NoError(t, err)
	assert.Len(t, tags.Tags, 1)

	updated, err := client.UpdateProject(ctx, &bedrocksdk.UpdateProjectInput{
		ProjectIdentifier: proj.Arn,
		DataRetention:     &bedrocktypes.ProjectDataRetention{Mode: bedrocktypes.DataRetentionModeNone},
	})
	require.NoError(t, err)
	assert.Equal(t, bedrocktypes.DataRetentionModeNone, updated.DataRetention.Mode)

	put, err := client.PutProjectDataRetentionStorage(ctx, &bedrocksdk.PutProjectDataRetentionStorageInput{
		ProjectIdentifier:  proj.Id,
		ModelProvider:      bedrocktypes.DataRetentionStorageModelProviderAnthropic,
		StorageDestination: bedrocktypes.DataRetentionStorageDestinationAmazonManaged,
	})
	require.NoError(t, err, "PutProjectDataRetentionStorage should succeed")
	assert.Equal(t, aws.ToString(proj.Arn), aws.ToString(put.ProjectArn))
	assert.Equal(t, bedrocktypes.DataRetentionStorageScopeProject, put.Scope)

	got, err := client.GetProjectDataRetentionStorage(ctx, &bedrocksdk.GetProjectDataRetentionStorageInput{
		ProjectIdentifier: proj.Id, ModelProvider: bedrocktypes.DataRetentionStorageModelProviderAnthropic,
	})
	require.NoError(t, err)
	assert.Equal(t, bedrocktypes.DataRetentionStorageDestinationAmazonManaged, got.StorageDestination)

	listed, err := client.ListProjects(ctx, &bedrocksdk.ListProjectsInput{})
	require.NoError(t, err)

	found := false

	for _, s := range listed.ProjectSummaries {
		found = found || aws.ToString(s.Id) == aws.ToString(proj.Id)
	}

	assert.True(t, found, "created project should be listed")

	archived, err := client.ArchiveProject(ctx, &bedrocksdk.ArchiveProjectInput{ProjectIdentifier: proj.Id})
	require.NoError(t, err)
	assert.Equal(t, bedrocktypes.ProjectStatusArchived, archived.Status)

	_, err = client.DeleteProjectDataRetentionStorage(ctx, &bedrocksdk.DeleteProjectDataRetentionStorageInput{
		ProjectIdentifier: proj.Id, ModelProvider: bedrocktypes.DataRetentionStorageModelProviderAnthropic,
	})
	require.Error(t, err, "an archived project rejects mutations")
}
