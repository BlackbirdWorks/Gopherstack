package bedrockagentcore_test

import (
	"testing"

	sdk "github.com/aws/aws-sdk-go-v2/service/bedrockagentcore"

	"github.com/blackbirdworks/gopherstack/pkgs/sdkcheck"
	"github.com/blackbirdworks/gopherstack/services/bedrockagentcore"
)

func TestSDKCompleteness(t *testing.T) {
	t.Parallel()

	h := bedrockagentcore.NewHandler(bedrockagentcore.NewInMemoryBackend(testAccount, testRegion))
	sdkcheck.CheckCompleteness(t, &sdk.Client{}, h.GetSupportedOperations(), notImplemented())
}

func notImplemented() []string {
	return []string{
		"DeleteBatchEvaluation",
		"DeleteCapacityProviderSession",
		"DeleteRecommendation",
		"Evaluate",
		"GetBatchEvaluation",
		"GetPaymentInstrumentBalance",
		"GetRecommendation",
		"GetResourcePaymentToken",
		"IngestData",
		"InvokeBrowser",
		"InvokeHarness",
		"ListBatchEvaluations",
		"ListMemoryExtractionJobs",
		"ListRecommendations",
		"ProcessPayment",
		"SaveBrowserSessionProfile",
		"StartBatchEvaluation",
		"StartMemoryExtractionJob",
		"StartRecommendation",
		"StopBatchEvaluation",
		"UpdateBrowserStream",
		"DeleteDatasetGeneration",
		"GetAgentInsight",
		"GetDatasetGeneration",
		"InvokeWebSearch",
		"ListAgentInsights",
		"ListDatasetGenerations",
		"StartDatasetGeneration",
		"UpdateAgentInsight",
	}
}
