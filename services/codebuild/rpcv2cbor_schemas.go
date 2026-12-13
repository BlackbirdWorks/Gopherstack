package codebuild

import (
	"github.com/aws/aws-sdk-go-v2/service/codebuild/schemas"
	"github.com/aws/smithy-go"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

const cborServiceName = "CodeBuild_20161006"

func cborRoute() service.RPCv2CBORBridge {
	return service.RPCv2CBORBridge{Name: cborServiceName}
}

func newCBORBridge() service.RPCv2CBORBridge {
	return service.RPCv2CBORBridge{Name: cborServiceName, Outputs: cborOutputSchemas}
}

func cborOutputSchemas() map[string]*smithy.Schema {
	return service.OperationSchemas(cborPairs0()...)
}

func cborPairs0() [][2]*smithy.Schema {
	return [][2]*smithy.Schema{
		{schemas.BatchDeleteBuilds, schemas.BatchDeleteBuildsOutput},
		{schemas.BatchGetBuildBatches, schemas.BatchGetBuildBatchesOutput},
		{schemas.BatchGetBuilds, schemas.BatchGetBuildsOutput},
		{schemas.BatchGetCommandExecutions, schemas.BatchGetCommandExecutionsOutput},
		{schemas.BatchGetFleets, schemas.BatchGetFleetsOutput},
		{schemas.BatchGetProjects, schemas.BatchGetProjectsOutput},
		{schemas.BatchGetReportGroups, schemas.BatchGetReportGroupsOutput},
		{schemas.BatchGetReports, schemas.BatchGetReportsOutput},
		{schemas.BatchGetSandboxes, schemas.BatchGetSandboxesOutput},
		{schemas.CreateFleet, schemas.CreateFleetOutput},
		{schemas.CreateProject, schemas.CreateProjectOutput},
		{schemas.CreateReportGroup, schemas.CreateReportGroupOutput},
		{schemas.CreateWebhook, schemas.CreateWebhookOutput},
		{schemas.DeleteBuildBatch, schemas.DeleteBuildBatchOutput},
		{schemas.DeleteFleet, schemas.DeleteFleetOutput},
		{schemas.DeleteProject, schemas.DeleteProjectOutput},
		{schemas.DeleteReport, schemas.DeleteReportOutput},
		{schemas.DeleteReportGroup, schemas.DeleteReportGroupOutput},
		{schemas.DeleteResourcePolicy, schemas.DeleteResourcePolicyOutput},
		{schemas.DeleteSourceCredentials, schemas.DeleteSourceCredentialsOutput},
		{schemas.DeleteWebhook, schemas.DeleteWebhookOutput},
		{schemas.DescribeCodeCoverages, schemas.DescribeCodeCoveragesOutput},
		{schemas.DescribeTestCases, schemas.DescribeTestCasesOutput},
		{schemas.GetReportGroupTrend, schemas.GetReportGroupTrendOutput},
		{schemas.GetResourcePolicy, schemas.GetResourcePolicyOutput},
		{schemas.ImportSourceCredentials, schemas.ImportSourceCredentialsOutput},
		{schemas.InvalidateProjectCache, schemas.InvalidateProjectCacheOutput},
		{schemas.ListBuildBatches, schemas.ListBuildBatchesOutput},
		{schemas.ListBuildBatchesForProject, schemas.ListBuildBatchesForProjectOutput},
		{schemas.ListBuilds, schemas.ListBuildsOutput},
		{schemas.ListBuildsForProject, schemas.ListBuildsForProjectOutput},
		{schemas.ListCommandExecutionsForSandbox, schemas.ListCommandExecutionsForSandboxOutput},
		{schemas.ListCuratedEnvironmentImages, schemas.ListCuratedEnvironmentImagesOutput},
		{schemas.ListFleets, schemas.ListFleetsOutput},
		{schemas.ListProjects, schemas.ListProjectsOutput},
		{schemas.ListReportGroups, schemas.ListReportGroupsOutput},
		{schemas.ListReports, schemas.ListReportsOutput},
		{schemas.ListReportsForReportGroup, schemas.ListReportsForReportGroupOutput},
		{schemas.ListSandboxes, schemas.ListSandboxesOutput},
		{schemas.ListSandboxesForProject, schemas.ListSandboxesForProjectOutput},
		{schemas.ListSharedProjects, schemas.ListSharedProjectsOutput},
		{schemas.ListSharedReportGroups, schemas.ListSharedReportGroupsOutput},
		{schemas.ListSourceCredentials, schemas.ListSourceCredentialsOutput},
		{schemas.PutResourcePolicy, schemas.PutResourcePolicyOutput},
		{schemas.RetryBuild, schemas.RetryBuildOutput},
		{schemas.RetryBuildBatch, schemas.RetryBuildBatchOutput},
		{schemas.StartBuild, schemas.StartBuildOutput},
		{schemas.StartBuildBatch, schemas.StartBuildBatchOutput},
		{schemas.StartCommandExecution, schemas.StartCommandExecutionOutput},
		{schemas.StartSandbox, schemas.StartSandboxOutput},
		{schemas.StartSandboxConnection, schemas.StartSandboxConnectionOutput},
		{schemas.StopBuild, schemas.StopBuildOutput},
		{schemas.StopBuildBatch, schemas.StopBuildBatchOutput},
		{schemas.StopSandbox, schemas.StopSandboxOutput},
		{schemas.UpdateFleet, schemas.UpdateFleetOutput},
		{schemas.UpdateProject, schemas.UpdateProjectOutput},
		{schemas.UpdateProjectVisibility, schemas.UpdateProjectVisibilityOutput},
		{schemas.UpdateReportGroup, schemas.UpdateReportGroupOutput},
		{schemas.UpdateWebhook, schemas.UpdateWebhookOutput},
	}
}
