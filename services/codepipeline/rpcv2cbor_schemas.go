package codepipeline

import (
	"github.com/aws/aws-sdk-go-v2/service/codepipeline/schemas"
	"github.com/aws/smithy-go"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

const cborServiceName = "CodePipeline_20150709"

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
		{schemas.AcknowledgeJob, schemas.AcknowledgeJobOutput},
		{schemas.AcknowledgeThirdPartyJob, schemas.AcknowledgeThirdPartyJobOutput},
		{schemas.CreateCustomActionType, schemas.CreateCustomActionTypeOutput},
		{schemas.CreatePipeline, schemas.CreatePipelineOutput},
		{schemas.DeleteCustomActionType, nil},
		{schemas.DeletePipeline, nil},
		{schemas.DeleteWebhook, schemas.DeleteWebhookOutput},
		{schemas.DeregisterWebhookWithThirdParty, schemas.DeregisterWebhookWithThirdPartyOutput},
		{schemas.DisableStageTransition, nil},
		{schemas.EnableStageTransition, nil},
		{schemas.GetActionType, schemas.GetActionTypeOutput},
		{schemas.GetJobDetails, schemas.GetJobDetailsOutput},
		{schemas.GetPipeline, schemas.GetPipelineOutput},
		{schemas.GetPipelineExecution, schemas.GetPipelineExecutionOutput},
		{schemas.GetPipelineState, schemas.GetPipelineStateOutput},
		{schemas.GetThirdPartyJobDetails, schemas.GetThirdPartyJobDetailsOutput},
		{schemas.ListActionExecutions, schemas.ListActionExecutionsOutput},
		{schemas.ListActionTypes, schemas.ListActionTypesOutput},
		{schemas.ListDeployActionExecutionTargets, schemas.ListDeployActionExecutionTargetsOutput},
		{schemas.ListPipelineExecutions, schemas.ListPipelineExecutionsOutput},
		{schemas.ListPipelines, schemas.ListPipelinesOutput},
		{schemas.ListRuleExecutions, schemas.ListRuleExecutionsOutput},
		{schemas.ListRuleTypes, schemas.ListRuleTypesOutput},
		{schemas.ListTagsForResource, schemas.ListTagsForResourceOutput},
		{schemas.ListWebhooks, schemas.ListWebhooksOutput},
		{schemas.OverrideStageCondition, nil},
		{schemas.PollForJobs, schemas.PollForJobsOutput},
		{schemas.PollForThirdPartyJobs, schemas.PollForThirdPartyJobsOutput},
		{schemas.PutActionRevision, schemas.PutActionRevisionOutput},
		{schemas.PutApprovalResult, schemas.PutApprovalResultOutput},
		{schemas.PutJobFailureResult, nil},
		{schemas.PutJobSuccessResult, nil},
		{schemas.PutThirdPartyJobFailureResult, nil},
		{schemas.PutThirdPartyJobSuccessResult, nil},
		{schemas.PutWebhook, schemas.PutWebhookOutput},
		{schemas.RegisterWebhookWithThirdParty, schemas.RegisterWebhookWithThirdPartyOutput},
		{schemas.RetryStageExecution, schemas.RetryStageExecutionOutput},
		{schemas.RollbackStage, schemas.RollbackStageOutput},
		{schemas.StartPipelineExecution, schemas.StartPipelineExecutionOutput},
		{schemas.StopPipelineExecution, schemas.StopPipelineExecutionOutput},
		{schemas.TagResource, schemas.TagResourceOutput},
		{schemas.UntagResource, schemas.UntagResourceOutput},
		{schemas.UpdateActionType, nil},
		{schemas.UpdatePipeline, schemas.UpdatePipelineOutput},
	}
}
