package datasync

import (
	"github.com/aws/aws-sdk-go-v2/service/datasync/schemas"
	"github.com/aws/smithy-go"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

const cborServiceName = "FmrsService"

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
		{schemas.CancelTaskExecution, schemas.CancelTaskExecutionResponse},
		{schemas.CreateAgent, schemas.CreateAgentResponse},
		{schemas.CreateLocationAzureBlob, schemas.CreateLocationAzureBlobResponse},
		{schemas.CreateLocationEfs, schemas.CreateLocationEfsResponse},
		{schemas.CreateLocationFsxLustre, schemas.CreateLocationFsxLustreResponse},
		{schemas.CreateLocationFsxOntap, schemas.CreateLocationFsxOntapResponse},
		{schemas.CreateLocationFsxOpenZfs, schemas.CreateLocationFsxOpenZfsResponse},
		{schemas.CreateLocationFsxWindows, schemas.CreateLocationFsxWindowsResponse},
		{schemas.CreateLocationHdfs, schemas.CreateLocationHdfsResponse},
		{schemas.CreateLocationNfs, schemas.CreateLocationNfsResponse},
		{schemas.CreateLocationObjectStorage, schemas.CreateLocationObjectStorageResponse},
		{schemas.CreateLocationS3, schemas.CreateLocationS3Response},
		{schemas.CreateLocationSmb, schemas.CreateLocationSmbResponse},
		{schemas.CreateTask, schemas.CreateTaskResponse},
		{schemas.DeleteAgent, schemas.DeleteAgentResponse},
		{schemas.DeleteLocation, schemas.DeleteLocationResponse},
		{schemas.DeleteTask, schemas.DeleteTaskResponse},
		{schemas.DescribeAgent, schemas.DescribeAgentResponse},
		{schemas.DescribeLocationAzureBlob, schemas.DescribeLocationAzureBlobResponse},
		{schemas.DescribeLocationEfs, schemas.DescribeLocationEfsResponse},
		{schemas.DescribeLocationFsxLustre, schemas.DescribeLocationFsxLustreResponse},
		{schemas.DescribeLocationFsxOntap, schemas.DescribeLocationFsxOntapResponse},
		{schemas.DescribeLocationFsxOpenZfs, schemas.DescribeLocationFsxOpenZfsResponse},
		{schemas.DescribeLocationFsxWindows, schemas.DescribeLocationFsxWindowsResponse},
		{schemas.DescribeLocationHdfs, schemas.DescribeLocationHdfsResponse},
		{schemas.DescribeLocationNfs, schemas.DescribeLocationNfsResponse},
		{schemas.DescribeLocationObjectStorage, schemas.DescribeLocationObjectStorageResponse},
		{schemas.DescribeLocationS3, schemas.DescribeLocationS3Response},
		{schemas.DescribeLocationSmb, schemas.DescribeLocationSmbResponse},
		{schemas.DescribeTask, schemas.DescribeTaskResponse},
		{schemas.DescribeTaskExecution, schemas.DescribeTaskExecutionResponse},
		{schemas.ListAgents, schemas.ListAgentsResponse},
		{schemas.ListLocations, schemas.ListLocationsResponse},
		{schemas.ListTagsForResource, schemas.ListTagsForResourceResponse},
		{schemas.ListTaskExecutions, schemas.ListTaskExecutionsResponse},
		{schemas.ListTasks, schemas.ListTasksResponse},
		{schemas.StartTaskExecution, schemas.StartTaskExecutionResponse},
		{schemas.TagResource, schemas.TagResourceResponse},
		{schemas.UntagResource, schemas.UntagResourceResponse},
		{schemas.UpdateAgent, schemas.UpdateAgentResponse},
		{schemas.UpdateLocationAzureBlob, schemas.UpdateLocationAzureBlobResponse},
		{schemas.UpdateLocationEfs, schemas.UpdateLocationEfsResponse},
		{schemas.UpdateLocationFsxLustre, schemas.UpdateLocationFsxLustreResponse},
		{schemas.UpdateLocationFsxOntap, schemas.UpdateLocationFsxOntapResponse},
		{schemas.UpdateLocationFsxOpenZfs, schemas.UpdateLocationFsxOpenZfsResponse},
		{schemas.UpdateLocationFsxWindows, schemas.UpdateLocationFsxWindowsResponse},
		{schemas.UpdateLocationHdfs, schemas.UpdateLocationHdfsResponse},
		{schemas.UpdateLocationNfs, schemas.UpdateLocationNfsResponse},
		{schemas.UpdateLocationObjectStorage, schemas.UpdateLocationObjectStorageResponse},
		{schemas.UpdateLocationS3, schemas.UpdateLocationS3Response},
		{schemas.UpdateLocationSmb, schemas.UpdateLocationSmbResponse},
		{schemas.UpdateTask, schemas.UpdateTaskResponse},
		{schemas.UpdateTaskExecution, schemas.UpdateTaskExecutionResponse},
	}
}
