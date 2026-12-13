package transcribe

import (
	"github.com/aws/aws-sdk-go-v2/service/transcribe/schemas"
	"github.com/aws/smithy-go"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

const cborServiceName = "Transcribe"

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
		{schemas.CreateCallAnalyticsCategory, schemas.CreateCallAnalyticsCategoryResponse},
		{schemas.CreateLanguageModel, schemas.CreateLanguageModelResponse},
		{schemas.CreateMedicalVocabulary, schemas.CreateMedicalVocabularyResponse},
		{schemas.CreateVocabulary, schemas.CreateVocabularyResponse},
		{schemas.CreateVocabularyFilter, schemas.CreateVocabularyFilterResponse},
		{schemas.DeleteCallAnalyticsCategory, schemas.DeleteCallAnalyticsCategoryResponse},
		{schemas.DeleteCallAnalyticsJob, schemas.DeleteCallAnalyticsJobResponse},
		{schemas.DeleteLanguageModel, nil},
		{schemas.DeleteMedicalScribeJob, nil},
		{schemas.DeleteMedicalTranscriptionJob, nil},
		{schemas.DeleteMedicalVocabulary, nil},
		{schemas.DeleteTranscriptionJob, nil},
		{schemas.DeleteVocabulary, nil},
		{schemas.DeleteVocabularyFilter, nil},
		{schemas.DescribeLanguageModel, schemas.DescribeLanguageModelResponse},
		{schemas.GetCallAnalyticsCategory, schemas.GetCallAnalyticsCategoryResponse},
		{schemas.GetCallAnalyticsJob, schemas.GetCallAnalyticsJobResponse},
		{schemas.GetMedicalScribeJob, schemas.GetMedicalScribeJobResponse},
		{schemas.GetMedicalTranscriptionJob, schemas.GetMedicalTranscriptionJobResponse},
		{schemas.GetMedicalVocabulary, schemas.GetMedicalVocabularyResponse},
		{schemas.GetTranscriptionJob, schemas.GetTranscriptionJobResponse},
		{schemas.GetVocabulary, schemas.GetVocabularyResponse},
		{schemas.GetVocabularyFilter, schemas.GetVocabularyFilterResponse},
		{schemas.ListCallAnalyticsCategories, schemas.ListCallAnalyticsCategoriesResponse},
		{schemas.ListCallAnalyticsJobs, schemas.ListCallAnalyticsJobsResponse},
		{schemas.ListLanguageModels, schemas.ListLanguageModelsResponse},
		{schemas.ListMedicalScribeJobs, schemas.ListMedicalScribeJobsResponse},
		{schemas.ListMedicalTranscriptionJobs, schemas.ListMedicalTranscriptionJobsResponse},
		{schemas.ListMedicalVocabularies, schemas.ListMedicalVocabulariesResponse},
		{schemas.ListTagsForResource, schemas.ListTagsForResourceResponse},
		{schemas.ListTranscriptionJobs, schemas.ListTranscriptionJobsResponse},
		{schemas.ListVocabularies, schemas.ListVocabulariesResponse},
		{schemas.ListVocabularyFilters, schemas.ListVocabularyFiltersResponse},
		{schemas.StartCallAnalyticsJob, schemas.StartCallAnalyticsJobResponse},
		{schemas.StartMedicalScribeJob, schemas.StartMedicalScribeJobResponse},
		{schemas.StartMedicalTranscriptionJob, schemas.StartMedicalTranscriptionJobResponse},
		{schemas.StartTranscriptionJob, schemas.StartTranscriptionJobResponse},
		{schemas.TagResource, schemas.TagResourceResponse},
		{schemas.TranscribeAudio, schemas.TranscribeAudioResponse},
		{schemas.UntagResource, schemas.UntagResourceResponse},
		{schemas.UpdateCallAnalyticsCategory, schemas.UpdateCallAnalyticsCategoryResponse},
		{schemas.UpdateLanguageModel, schemas.UpdateLanguageModelResponse},
		{schemas.UpdateMedicalVocabulary, schemas.UpdateMedicalVocabularyResponse},
		{schemas.UpdateVocabulary, schemas.UpdateVocabularyResponse},
		{schemas.UpdateVocabularyFilter, schemas.UpdateVocabularyFilterResponse},
	}
}
