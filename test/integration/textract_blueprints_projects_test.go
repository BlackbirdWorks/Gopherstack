package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	textractsdk "github.com/aws/aws-sdk-go-v2/service/textract"
	textracttypes "github.com/aws/aws-sdk-go-v2/service/textract/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_Textract_BlueprintsProjectsInsights drives the blueprint, project and document
// insights lifecycle through the real SDK.
func TestIntegration_Textract_BlueprintsProjectsInsights(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createTextractClient(t)
	suffix := uuid.NewString()[:8]

	bp, err := client.CreateBlueprint(ctx, &textractsdk.CreateBlueprintInput{
		BlueprintName: aws.String("integ-bp-" + suffix),
		Schema:        aws.String(`{"class":"invoice","properties":{"total":{"type":"number"}}}`),
	})
	require.NoError(t, err)

	version, err := client.CreateBlueprintVersion(ctx, &textractsdk.CreateBlueprintVersionInput{
		BlueprintArn: bp.BlueprintArn,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, aws.ToString(version.BlueprintVersion))

	got, err := client.GetBlueprint(ctx, &textractsdk.GetBlueprintInput{BlueprintArn: bp.BlueprintArn})
	require.NoError(t, err)
	assert.Equal(t, "integ-bp-"+suffix, aws.ToString(got.BlueprintName))

	proj, err := client.CreateProject(ctx, &textractsdk.CreateProjectInput{
		ProjectName:        aws.String("integ-proj-" + suffix),
		ProjectDescription: aws.String("integration"),
		ExtractionConfiguration: &textracttypes.ExtractionConfiguration{
			BoundingBox: &textracttypes.BoundingBoxConfiguration{State: textracttypes.StateEnabled},
			Granularity: &textracttypes.ExtractionGranularity{Types: []textracttypes.ExtractionGranularityType{
				textracttypes.ExtractionGranularityTypeDocument,
			}},
			OutputFormat: &textracttypes.OutputFormat{
				AdditionalFileFormat: &textracttypes.OutputAdditionalFileFormat{State: textracttypes.StateDisabled},
				TextFormat: &textracttypes.OutputTextFormat{Types: []textracttypes.OutputTextFormatType{
					textracttypes.OutputTextFormatTypeMarkdown,
				}},
			},
		},
	})
	require.NoError(t, err)

	gp, err := client.GetProject(ctx, &textractsdk.GetProjectInput{ProjectArn: proj.ProjectArn})
	require.NoError(t, err)
	assert.Equal(t, "integration", aws.ToString(gp.ProjectDescription))

	_, err = client.UpdateProject(ctx, &textractsdk.UpdateProjectInput{
		ProjectArn:         proj.ProjectArn,
		ProjectDescription: aws.String("updated"),
	})
	require.NoError(t, err)

	gp, err = client.GetProject(ctx, &textractsdk.GetProjectInput{ProjectArn: proj.ProjectArn})
	require.NoError(t, err)
	assert.Equal(t, "updated", aws.ToString(gp.ProjectDescription))

	listed, err := client.ListProjects(ctx, &textractsdk.ListProjectsInput{})
	require.NoError(t, err)

	found := false

	for _, p := range listed.Projects {
		found = found || aws.ToString(p.ProjectArn) == aws.ToString(proj.ProjectArn)
	}

	assert.True(t, found, "created project should be listed")

	_, err = client.DeleteProject(ctx, &textractsdk.DeleteProjectInput{ProjectArn: proj.ProjectArn})
	require.NoError(t, err)

	_, err = client.GetProject(ctx, &textractsdk.GetProjectInput{ProjectArn: proj.ProjectArn})
	require.Error(t, err)

	_, err = client.DeleteBlueprint(ctx, &textractsdk.DeleteBlueprintInput{BlueprintArn: bp.BlueprintArn})
	require.NoError(t, err)
}
