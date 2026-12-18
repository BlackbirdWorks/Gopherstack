package sagemaker

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

type opHandlerFunc func(h *Handler, ctx context.Context, body []byte) ([]byte, error)

func newFamilyOpsSupported() []string {
	var ops []string

	for _, f := range [][]string{
		leaderboardOpsSupported(), globalInferenceGatewayOpsSupported(), inferenceRouterOpsSupported(),
		modelMonitorConfigOpsSupported(), trainingSessionOpsSupported(), clusterExtensionOpsSupported(),
		clusterOperationOpsSupported(), endpointPolicyOpsSupported(),
		{"UpdateTrainingPlan"},
	} {
		ops = append(ops, f...)
	}

	return ops
}

//nolint:gochecknoglobals // read-only dispatch table initialized once at package load
var newFamilyOpHandlers = map[string]opHandlerFunc{
	"CreateLeaderboard":              (*Handler).handleCreateLeaderboard,
	"GetLeaderboard":                 (*Handler).handleGetLeaderboard,
	"ListLeaderboards":               (*Handler).handleListLeaderboards,
	"DeleteLeaderboard":              (*Handler).handleDeleteLeaderboard,
	"AddCandidate":                   (*Handler).handleAddCandidate,
	"GetCandidate":                   (*Handler).handleGetCandidate,
	"ListCandidates":                 (*Handler).handleListCandidates,
	"DeleteCandidate":                (*Handler).handleDeleteCandidate,
	"CreateGlobalInferenceGateway":   (*Handler).handleCreateGlobalInferenceGateway,
	"DescribeGlobalInferenceGateway": (*Handler).handleDescribeGlobalInferenceGateway,
	"UpdateGlobalInferenceGateway":   (*Handler).handleUpdateGlobalInferenceGateway,
	"DeleteGlobalInferenceGateway":   (*Handler).handleDeleteGlobalInferenceGateway,
	"ListGlobalInferenceGateways":    (*Handler).handleListGlobalInferenceGateways,
	"AddInferenceGateway":            (*Handler).handleAddInferenceGateway,
	"RemoveInferenceGateway":         (*Handler).handleRemoveInferenceGateway,
	"ListInferenceGateways":          (*Handler).handleListInferenceGateways,
	"CreateInferenceRouter":          (*Handler).handleCreateInferenceRouter,
	"DescribeInferenceRouter":        (*Handler).handleDescribeInferenceRouter,
	"UpdateInferenceRouter":          (*Handler).handleUpdateInferenceRouter,
	"DeleteInferenceRouter":          (*Handler).handleDeleteInferenceRouter,
	"ListInferenceRouters":           (*Handler).handleListInferenceRouters,
	"CreateModelMonitorConfig":       (*Handler).handleCreateModelMonitorConfig,
	"GetModelMonitorConfig":          (*Handler).handleGetModelMonitorConfig,
	"UpdateModelMonitorConfig":       (*Handler).handleUpdateModelMonitorConfig,
	"DeleteModelMonitorConfig":       (*Handler).handleDeleteModelMonitorConfig,
	"ListModelMonitorConfigs":        (*Handler).handleListModelMonitorConfigs,
	"GetModelMonitorExecution":       (*Handler).handleGetModelMonitorExecution,
	"ListModelMonitorExecutions":     (*Handler).handleListModelMonitorExecutions,
	"CreateTrainingSession":          (*Handler).handleCreateTrainingSession,
	"DescribeTrainingSession":        (*Handler).handleDescribeTrainingSession,
	"StopTrainingSession":            (*Handler).handleStopTrainingSession,
	"DeleteTrainingSession":          (*Handler).handleDeleteTrainingSession,
	"ListTrainingSessions":           (*Handler).handleListTrainingSessions,
	"CreateClusterExtension":         (*Handler).handleCreateClusterExtension,
	"DescribeClusterExtension":       (*Handler).handleDescribeClusterExtension,
	"UpdateClusterExtension":         (*Handler).handleUpdateClusterExtension,
	"DeleteClusterExtension":         (*Handler).handleDeleteClusterExtension,
	"ListClusterExtensions":          (*Handler).handleListClusterExtensions,
	"DescribeClusterOperation":       (*Handler).handleDescribeClusterOperation,
	"ListClusterOperations":          (*Handler).handleListClusterOperations,
	"MoveClusterNodes":               (*Handler).handleMoveClusterNodes,
	"PutEndpointPolicy":              (*Handler).handlePutEndpointPolicy,
	"GetEndpointPolicy":              (*Handler).handleGetEndpointPolicy,
	"DeleteEndpointPolicy":           (*Handler).handleDeleteEndpointPolicy,
	"UpdateTrainingPlan":             (*Handler).handleUpdateTrainingPlan,
}

func (h *Handler) dispatchNewFamilyOps(ctx context.Context, op string, body []byte) ([]byte, bool, error) {
	fn, ok := newFamilyOpHandlers[op]
	if !ok {
		return nil, false, nil
	}

	r, err := fn(h, ctx, body)

	return r, true, err
}

type updateTrainingPlanRequest struct {
	TrainingPlanArn string   `json:"TrainingPlanArn"`
	TargetResources []string `json:"TargetResources"`
}

func (h *Handler) handleUpdateTrainingPlan(ctx context.Context, body []byte) ([]byte, error) {
	req, err := decodeBody[updateTrainingPlanRequest](body)
	if err != nil {
		return nil, err
	}

	if err = requireStrings("TrainingPlanArn", req.TrainingPlanArn); err != nil {
		return nil, err
	}

	res, err := h.Backend.UpdateTrainingPlan(ctx, req.TrainingPlanArn, req.TargetResources)
	if err != nil {
		return nil, err
	}

	return marshalWire(map[string]any{
		keyStatus: res.Status, "TrainingPlanArn": res.TrainingPlanArn,
		"TargetResources": res.TargetResources, "ResourceAssociations": res.ResourceAssociations,
	})
}

// previewTables holds the per-region tables of the newer resource families.
type previewTables struct {
	leaderboards           map[string]*store.Table[Leaderboard]
	leaderboardCandidates  map[string]*store.Table[LeaderboardCandidate]
	globalGateways         map[string]*store.Table[GlobalInferenceGateway]
	inferenceRouters       map[string]*store.Table[InferenceRouter]
	modelMonitorConfigs    map[string]*store.Table[ModelMonitorConfig]
	modelMonitorExecutions map[string]*store.Table[ModelMonitorExecution]
	trainingSessions       map[string]*store.Table[TrainingSession]
	clusterExtensions      map[string]*store.Table[ClusterExtension]
	clusterOperations      map[string]*store.Table[ClusterOperation]
	endpointPolicies       map[string]*store.Table[EndpointPolicy]
}

func (b *InMemoryBackend) initPreviewTables() {
	b.previewTables = previewTables{
		leaderboards:           make(map[string]*store.Table[Leaderboard]),
		leaderboardCandidates:  make(map[string]*store.Table[LeaderboardCandidate]),
		globalGateways:         make(map[string]*store.Table[GlobalInferenceGateway]),
		inferenceRouters:       make(map[string]*store.Table[InferenceRouter]),
		modelMonitorConfigs:    make(map[string]*store.Table[ModelMonitorConfig]),
		modelMonitorExecutions: make(map[string]*store.Table[ModelMonitorExecution]),
		trainingSessions:       make(map[string]*store.Table[TrainingSession]),
		clusterExtensions:      make(map[string]*store.Table[ClusterExtension]),
		clusterOperations:      make(map[string]*store.Table[ClusterOperation]),
		endpointPolicies:       make(map[string]*store.Table[EndpointPolicy]),
	}
}
