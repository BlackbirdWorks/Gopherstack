package codedeploy

import (
	"github.com/aws/aws-sdk-go-v2/service/codedeploy/schemas"
	"github.com/aws/smithy-go"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

const cborServiceName = "CodeDeploy_20141006"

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
		{schemas.AddTagsToOnPremisesInstances, nil},
		{schemas.BatchGetApplicationRevisions, schemas.BatchGetApplicationRevisionsOutput},
		{schemas.BatchGetApplications, schemas.BatchGetApplicationsOutput},
		{schemas.BatchGetDeploymentGroups, schemas.BatchGetDeploymentGroupsOutput},
		{schemas.BatchGetDeploymentInstances, schemas.BatchGetDeploymentInstancesOutput},
		{schemas.BatchGetDeploymentTargets, schemas.BatchGetDeploymentTargetsOutput},
		{schemas.BatchGetDeployments, schemas.BatchGetDeploymentsOutput},
		{schemas.BatchGetOnPremisesInstances, schemas.BatchGetOnPremisesInstancesOutput},
		{schemas.ContinueDeployment, nil},
		{schemas.CreateApplication, schemas.CreateApplicationOutput},
		{schemas.CreateDeployment, schemas.CreateDeploymentOutput},
		{schemas.CreateDeploymentConfig, schemas.CreateDeploymentConfigOutput},
		{schemas.CreateDeploymentGroup, schemas.CreateDeploymentGroupOutput},
		{schemas.DeleteApplication, nil},
		{schemas.DeleteDeploymentConfig, nil},
		{schemas.DeleteDeploymentGroup, schemas.DeleteDeploymentGroupOutput},
		{schemas.DeleteGitHubAccountToken, schemas.DeleteGitHubAccountTokenOutput},
		{schemas.DeleteResourcesByExternalId, schemas.DeleteResourcesByExternalIdOutput},
		{schemas.DeregisterOnPremisesInstance, nil},
		{schemas.GetApplication, schemas.GetApplicationOutput},
		{schemas.GetApplicationRevision, schemas.GetApplicationRevisionOutput},
		{schemas.GetDeployment, schemas.GetDeploymentOutput},
		{schemas.GetDeploymentConfig, schemas.GetDeploymentConfigOutput},
		{schemas.GetDeploymentGroup, schemas.GetDeploymentGroupOutput},
		{schemas.GetDeploymentInstance, schemas.GetDeploymentInstanceOutput},
		{schemas.GetDeploymentTarget, schemas.GetDeploymentTargetOutput},
		{schemas.GetOnPremisesInstance, schemas.GetOnPremisesInstanceOutput},
		{schemas.ListApplicationRevisions, schemas.ListApplicationRevisionsOutput},
		{schemas.ListApplications, schemas.ListApplicationsOutput},
		{schemas.ListDeploymentConfigs, schemas.ListDeploymentConfigsOutput},
		{schemas.ListDeploymentGroups, schemas.ListDeploymentGroupsOutput},
		{schemas.ListDeploymentInstances, schemas.ListDeploymentInstancesOutput},
		{schemas.ListDeploymentTargets, schemas.ListDeploymentTargetsOutput},
		{schemas.ListDeployments, schemas.ListDeploymentsOutput},
		{schemas.ListGitHubAccountTokenNames, schemas.ListGitHubAccountTokenNamesOutput},
		{schemas.ListOnPremisesInstances, schemas.ListOnPremisesInstancesOutput},
		{schemas.ListTagsForResource, schemas.ListTagsForResourceOutput},
		{schemas.PutLifecycleEventHookExecutionStatus, schemas.PutLifecycleEventHookExecutionStatusOutput},
		{schemas.RegisterApplicationRevision, nil},
		{schemas.RegisterOnPremisesInstance, nil},
		{schemas.RemoveTagsFromOnPremisesInstances, nil},
		{schemas.SkipWaitTimeForInstanceTermination, nil},
		{schemas.StopDeployment, schemas.StopDeploymentOutput},
		{schemas.TagResource, schemas.TagResourceOutput},
		{schemas.UntagResource, schemas.UntagResourceOutput},
		{schemas.UpdateApplication, nil},
		{schemas.UpdateDeploymentGroup, schemas.UpdateDeploymentGroupOutput},
	}
}
