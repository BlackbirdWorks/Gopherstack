package glue

import (
	"context"
	"encoding/json/jsontext"
	"fmt"

	gluetypes "github.com/aws/aws-sdk-go-v2/service/glue/types"
)

type createJobInput struct {
	Tags                 map[string]string     `json:"Tags,omitempty"`
	DefaultArguments     map[string]string     `json:"DefaultArguments,omitempty"`
	SourceControlDetails *SourceControlDetails `json:"SourceControlDetails,omitempty"`
	jobExtraMembers
	Command              JobCommand           `json:"Command,omitzero"`
	JobMode              string               `json:"JobMode,omitempty"`
	Name                 string               `json:"Name"`
	Description          string               `json:"Description,omitempty"`
	GlueVersion          string               `json:"GlueVersion,omitempty"`
	WorkerType           string               `json:"WorkerType,omitempty"`
	Role                 string               `json:"Role,omitempty"`
	Connections          ConnectionsList      `json:"Connections,omitzero"`
	MaxRetries           int                  `json:"MaxRetries,omitempty"`
	Timeout              int                  `json:"Timeout,omitempty"`
	MaxCapacity          float64              `json:"MaxCapacity,omitempty"`
	ExecutionProperty    ExecutionProperty    `json:"ExecutionProperty,omitzero"`
	NumberOfWorkers      int                  `json:"NumberOfWorkers,omitempty"`
	NotificationProperty NotificationProperty `json:"NotificationProperty,omitzero"`
	// AllocatedCapacity is deprecated in favor of MaxCapacity (glue@v1.157.0
	// api_op_CreateJob.go), but a client can still send it; used only when
	// MaxCapacity is unset.
	AllocatedCapacity int32 `json:"AllocatedCapacity,omitempty"`
}

// jobExtraMembers are the CreateJob/JobUpdate members shared by both inputs.
type jobExtraMembers struct {
	NonOverridableArguments   map[string]string         `json:"NonOverridableArguments,omitempty"`
	CodeGenConfigurationNodes map[string]jsontext.Value `json:"CodeGenConfigurationNodes,omitempty"`
	JobRunQueuingEnabled      *bool                     `json:"JobRunQueuingEnabled,omitempty"`
	LogURI                    string                    `json:"LogUri,omitempty"`
	SecurityConfiguration     string                    `json:"SecurityConfiguration,omitempty"`
	ExecutionClass            string                    `json:"ExecutionClass,omitempty"`
	MaintenanceWindow         string                    `json:"MaintenanceWindow,omitempty"`
}

func (m jobExtraMembers) apply(j *Job) {
	j.NonOverridableArguments = m.NonOverridableArguments
	j.CodeGenConfigurationNodes = m.CodeGenConfigurationNodes
	j.JobRunQueuingEnabled = m.JobRunQueuingEnabled
	j.LogURI = m.LogURI
	j.SecurityConfiguration = m.SecurityConfiguration
	j.ExecutionClass = m.ExecutionClass
	j.MaintenanceWindow = m.MaintenanceWindow
}

type createJobOutput struct {
	Name string `json:"Name"`
}

func (h *Handler) handleCreateJob(_ context.Context, in *createJobInput) (*createJobOutput, error) {
	if err := firstErr(
		checkEnum("ExecutionClass", gluetypes.ExecutionClass(in.ExecutionClass)),
		checkEnum("JobMode", gluetypes.JobMode(in.JobMode)),
		checkEnum("WorkerType", gluetypes.WorkerType(in.WorkerType)),
	); err != nil {
		return nil, err
	}

	maxCapacity := in.MaxCapacity
	if maxCapacity == 0 && in.AllocatedCapacity != 0 {
		maxCapacity = float64(in.AllocatedCapacity)
	}

	job := Job{
		SourceControlDetails: in.SourceControlDetails,
		Name:                 in.Name,
		Description:          in.Description,
		Role:                 in.Role,
		Command:              in.Command,
		DefaultArguments:     in.DefaultArguments,
		GlueVersion:          in.GlueVersion,
		WorkerType:           in.WorkerType,
		JobMode:              in.JobMode,
		NumberOfWorkers:      in.NumberOfWorkers,
		MaxCapacity:          maxCapacity,
		MaxRetries:           in.MaxRetries,
		Timeout:              in.Timeout,
		Tags:                 in.Tags,
		ExecutionProperty:    in.ExecutionProperty,
		Connections:          in.Connections,
		NotificationProperty: in.NotificationProperty,
	}
	in.apply(&job)

	j, err := h.Backend.CreateJob(job)
	if err != nil {
		return nil, err
	}

	return &createJobOutput{Name: j.Name}, nil
}

type getJobInput struct {
	JobName string `json:"JobName"`
}

type getJobOutput struct {
	Job *jobWire `json:"Job"`
}

func (h *Handler) handleGetJob(_ context.Context, in *getJobInput) (*getJobOutput, error) {
	j, err := h.Backend.GetJob(in.JobName)
	if err != nil {
		return nil, err
	}

	return &getJobOutput{Job: toJobWire(j)}, nil
}

// defaultGetJobsLimit is used when GetJobsInput.MaxResults is unset.
const defaultGetJobsLimit = 100

type getJobsInput struct {
	NextToken  string `json:"NextToken,omitempty"`
	MaxResults int32  `json:"MaxResults,omitempty"`
}

type getJobsOutput struct {
	NextToken string     `json:"NextToken,omitempty"`
	Jobs      []*jobWire `json:"Jobs"`
}

func (h *Handler) handleGetJobs(_ context.Context, in *getJobsInput) (*getJobsOutput, error) {
	jobs := h.Backend.GetJobs()

	limit := int(in.MaxResults)
	if limit <= 0 {
		limit = defaultGetJobsLimit
	}

	page, next := paginateSlice(jobs, in.NextToken, limit)

	return &getJobsOutput{Jobs: toJobWireList(page), NextToken: next}, nil
}

// jobUpdatePayload models the allowed fields for Glue's JobUpdate shape.
// It intentionally omits create-only fields such as Name and Tags.
type jobUpdatePayload struct {
	DefaultArguments map[string]string `json:"DefaultArguments,omitempty"`
	jobExtraMembers
	Command              JobCommand           `json:"Command,omitzero"`
	WorkerType           string               `json:"WorkerType,omitempty"`
	Role                 string               `json:"Role,omitempty"`
	GlueVersion          string               `json:"GlueVersion,omitempty"`
	Description          string               `json:"Description,omitempty"`
	Connections          ConnectionsList      `json:"Connections,omitzero"`
	NumberOfWorkers      int                  `json:"NumberOfWorkers,omitempty"`
	MaxRetries           int                  `json:"MaxRetries,omitempty"`
	Timeout              int                  `json:"Timeout,omitempty"`
	MaxCapacity          float64              `json:"MaxCapacity,omitempty"`
	ExecutionProperty    ExecutionProperty    `json:"ExecutionProperty,omitzero"`
	NotificationProperty NotificationProperty `json:"NotificationProperty,omitzero"`
}

type updateJobInput struct {
	JobName   string           `json:"JobName"`
	JobUpdate jobUpdatePayload `json:"JobUpdate"`
}

type updateJobOutput struct {
	JobName string `json:"JobName"`
}

func (h *Handler) handleUpdateJob(_ context.Context, in *updateJobInput) (*updateJobOutput, error) {
	upd := Job{
		Description:          in.JobUpdate.Description,
		Role:                 in.JobUpdate.Role,
		Command:              in.JobUpdate.Command,
		DefaultArguments:     in.JobUpdate.DefaultArguments,
		GlueVersion:          in.JobUpdate.GlueVersion,
		WorkerType:           in.JobUpdate.WorkerType,
		NumberOfWorkers:      in.JobUpdate.NumberOfWorkers,
		MaxCapacity:          in.JobUpdate.MaxCapacity,
		MaxRetries:           in.JobUpdate.MaxRetries,
		Timeout:              in.JobUpdate.Timeout,
		ExecutionProperty:    in.JobUpdate.ExecutionProperty,
		Connections:          in.JobUpdate.Connections,
		NotificationProperty: in.JobUpdate.NotificationProperty,
	}
	in.JobUpdate.apply(&upd)

	if err := h.Backend.UpdateJob(in.JobName, upd); err != nil {
		return nil, err
	}

	return &updateJobOutput{JobName: in.JobName}, nil
}

type deleteJobInput struct {
	JobName string `json:"JobName"`
}

type deleteJobOutput struct {
	JobName string `json:"JobName"`
}

func (h *Handler) handleDeleteJob(_ context.Context, in *deleteJobInput) (*deleteJobOutput, error) {
	if err := h.Backend.DeleteJob(in.JobName); err != nil {
		return nil, err
	}

	return &deleteJobOutput{JobName: in.JobName}, nil
}

type startJobRunInput struct {
	Arguments                  map[string]string     `json:"Arguments,omitempty"`
	NotificationProperty       *NotificationProperty `json:"NotificationProperty,omitempty"`
	JobRunQueuingEnabled       *bool                 `json:"JobRunQueuingEnabled,omitempty"`
	JobName                    string                `json:"JobName"`
	WorkerType                 string                `json:"WorkerType,omitempty"`
	JobRunID                   string                `json:"JobRunId,omitempty"`
	SecurityConfiguration      string                `json:"SecurityConfiguration,omitempty"`
	ExecutionClass             string                `json:"ExecutionClass,omitempty"`
	ExecutionRoleSessionPolicy string                `json:"ExecutionRoleSessionPolicy,omitempty"`
	NumberOfWorkers            int                   `json:"NumberOfWorkers,omitempty"`
	MaxCapacity                float64               `json:"MaxCapacity,omitempty"`
	Timeout                    int                   `json:"Timeout,omitempty"`
	// AllocatedCapacity is deprecated in favor of MaxCapacity (glue@v1.157.0
	// api_op_StartJobRun.go); used only when MaxCapacity is unset.
	AllocatedCapacity int32 `json:"AllocatedCapacity,omitempty"`
}

type startJobRunOutput struct {
	JobRunID string `json:"JobRunId"`
}

func (h *Handler) handleStartJobRun(_ context.Context, in *startJobRunInput) (*startJobRunOutput, error) {
	if err := firstErr(
		checkEnum("ExecutionClass", gluetypes.ExecutionClass(in.ExecutionClass)),
		checkEnum("WorkerType", gluetypes.WorkerType(in.WorkerType)),
	); err != nil {
		return nil, err
	}

	maxCapacity := in.MaxCapacity
	if maxCapacity == 0 && in.AllocatedCapacity != 0 {
		maxCapacity = float64(in.AllocatedCapacity)
	}

	run, err := h.Backend.StartJobRunWithOptions(in.JobName, in.Arguments, StartJobRunOptions{
		WorkerType:                 in.WorkerType,
		SecurityConfiguration:      in.SecurityConfiguration,
		NotificationProperty:       in.NotificationProperty,
		NumberOfWorkers:            in.NumberOfWorkers,
		MaxCapacity:                maxCapacity,
		Timeout:                    in.Timeout,
		JobRunQueuingEnabled:       in.JobRunQueuingEnabled,
		ExecutionClass:             in.ExecutionClass,
		ExecutionRoleSessionPolicy: in.ExecutionRoleSessionPolicy,
		PreviousRunID:              in.JobRunID,
	})
	if err != nil {
		return nil, err
	}

	return &startJobRunOutput{JobRunID: run.ID}, nil
}

type getJobRunInput struct {
	JobName              string `json:"JobName"`
	RunID                string `json:"RunId"`
	PredecessorsIncluded bool   `json:"PredecessorsIncluded,omitempty"`
}

type getJobRunOutput struct {
	JobRun *JobRun `json:"JobRun"`
}

func (h *Handler) handleGetJobRun(_ context.Context, in *getJobRunInput) (*getJobRunOutput, error) {
	run, err := h.Backend.GetJobRun(in.JobName, in.RunID)
	if err != nil {
		return nil, err
	}

	if !in.PredecessorsIncluded {
		run.PredecessorRuns = nil
	}

	return &getJobRunOutput{JobRun: run}, nil
}

type getJobRunsInput struct {
	JobName    string `json:"JobName"`
	NextToken  string `json:"NextToken,omitempty"`
	MaxResults int32  `json:"MaxResults,omitempty"`
}

type getJobRunsOutput struct {
	NextToken string    `json:"NextToken,omitempty"`
	JobRuns   []*JobRun `json:"JobRuns"`
}

func (h *Handler) handleGetJobRuns(_ context.Context, in *getJobRunsInput) (*getJobRunsOutput, error) {
	runs, err := h.Backend.GetJobRuns(in.JobName)
	if err != nil {
		return nil, err
	}

	for _, r := range runs {
		r.PredecessorRuns = nil
	}

	runs, next, err := pagedSlice(runs, in.NextToken, in.MaxResults, defaultListPageSize)
	if err != nil {
		return nil, err
	}

	return &getJobRunsOutput{JobRuns: runs, NextToken: next}, nil
}

type batchStopJobRunInput struct {
	JobName   string   `json:"JobName"`
	JobRunIDs []string `json:"JobRunIds"`
}

type batchStopJobRunOutput struct {
	Errors                []BatchStopJobRunError                `json:"Errors"`
	SuccessfulSubmissions []BatchStopJobRunSuccessfulSubmission `json:"SuccessfulSubmissions"`
}

func (h *Handler) handleBatchStopJobRun(_ context.Context, in *batchStopJobRunInput) (*batchStopJobRunOutput, error) {
	successes, errs := h.Backend.BatchStopJobRun(in.JobName, in.JobRunIDs)

	return &batchStopJobRunOutput{SuccessfulSubmissions: successes, Errors: errs}, nil
}

type getJobBookmarkInput struct {
	JobName string `json:"JobName"`
}

type getJobBookmarkOutput struct {
	JobBookmarkEntry *JobBookmark `json:"JobBookmarkEntry"`
}

func (h *Handler) handleGetJobBookmark(_ context.Context, in *getJobBookmarkInput) (*getJobBookmarkOutput, error) {
	bm, err := h.Backend.GetJobBookmark(in.JobName)
	if err != nil {
		return nil, err
	}

	return &getJobBookmarkOutput{JobBookmarkEntry: bm}, nil
}

type resetJobBookmarkInput struct {
	JobName string `json:"JobName"`
}

type resetJobBookmarkOutput struct {
	JobBookmarkEntry *JobBookmark `json:"JobBookmarkEntry"`
}

func (h *Handler) handleResetJobBookmark(
	_ context.Context,
	in *resetJobBookmarkInput,
) (*resetJobBookmarkOutput, error) {
	bm, err := h.Backend.ResetJobBookmarkWithResult(in.JobName)
	if err != nil {
		return nil, err
	}

	return &resetJobBookmarkOutput{JobBookmarkEntry: bm}, nil
}

// batchGetJobsInput holds input for BatchGetJobs.
type batchGetJobsInput struct {
	JobNames []string `json:"JobNames"`
}

// batchGetJobsOutput holds the result for BatchGetJobs.
type batchGetJobsOutput struct {
	Jobs         []*jobWire `json:"Jobs"`
	JobsNotFound []string   `json:"JobsNotFound"`
}

func (h *Handler) handleBatchGetJobs(
	_ context.Context,
	in *batchGetJobsInput,
) (*batchGetJobsOutput, error) {
	var found []*Job
	var missing []string

	for _, name := range in.JobNames {
		j, err := h.Backend.GetJob(name)
		if err != nil {
			missing = append(missing, name)
		} else {
			found = append(found, j)
		}
	}

	return &batchGetJobsOutput{Jobs: toJobWireList(found), JobsNotFound: missing}, nil
}

// defaultListJobsLimit is used when ListJobsInput.MaxResults is unset.
const defaultListJobsLimit = 100

// listJobsInput holds input for ListJobs.
type listJobsInput struct {
	Tags       map[string]string `json:"Tags,omitempty"`
	NextToken  string            `json:"NextToken,omitempty"`
	MaxResults int32             `json:"MaxResults,omitempty"`
}

// listJobsOutput holds the result for ListJobs.
type listJobsOutput struct {
	NextToken string   `json:"NextToken,omitempty"`
	JobNames  []string `json:"JobNames"`
}

func (h *Handler) handleListJobs(_ context.Context, in *listJobsInput) (*listJobsOutput, error) {
	jobs := h.Backend.GetJobs()

	if len(in.Tags) > 0 {
		filtered := make([]*Job, 0, len(jobs))

		for _, j := range jobs {
			if matchesTagFilter(j.Tags, in.Tags) {
				filtered = append(filtered, j)
			}
		}

		jobs = filtered
	}

	limit := int(in.MaxResults)
	if limit <= 0 {
		limit = defaultListJobsLimit
	}

	page, next := paginateSlice(jobs, in.NextToken, limit)

	names := make([]string, 0, len(page))
	for _, j := range page {
		names = append(names, j.Name)
	}

	return &listJobsOutput{JobNames: names, NextToken: next}, nil
}

// jobSourceControlInput holds the shared input shape for
// UpdateJobFromSourceControl and UpdateSourceControlFromJob.
type jobSourceControlInput struct {
	AuthStrategy    string `json:"AuthStrategy,omitempty"`
	AuthToken       string `json:"AuthToken,omitempty"`
	BranchName      string `json:"BranchName,omitempty"`
	CommitID        string `json:"CommitId,omitempty"`
	Folder          string `json:"Folder,omitempty"`
	JobName         string `json:"JobName"`
	Provider        string `json:"Provider,omitempty"`
	RepositoryName  string `json:"RepositoryName,omitempty"`
	RepositoryOwner string `json:"RepositoryOwner,omitempty"`
}

func (in *jobSourceControlInput) toSourceControlDetails() SourceControlDetails {
	return SourceControlDetails{
		AuthStrategy: in.AuthStrategy,
		AuthToken:    in.AuthToken,
		Branch:       in.BranchName,
		Folder:       in.Folder,
		LastCommitID: in.CommitID,
		Owner:        in.RepositoryOwner,
		Provider:     in.Provider,
		Repository:   in.RepositoryName,
	}
}

// updateJobFromSourceControlInput holds input for UpdateJobFromSourceControl.
type updateJobFromSourceControlInput = jobSourceControlInput

// updateJobFromSourceControlOutput holds the result for UpdateJobFromSourceControl.
type updateJobFromSourceControlOutput struct {
	JobName string `json:"JobName"`
}

// handleUpdateJobFromSourceControl syncs a job's definition from its linked
// remote repository. AWS pulls the job definition into Glue; this emulator has
// no real repository to pull from, so it validates the job exists and records
// the source-control linkage as real state on the job.
func (h *Handler) handleUpdateJobFromSourceControl(
	_ context.Context,
	in *updateJobFromSourceControlInput,
) (*updateJobFromSourceControlOutput, error) {
	if in.JobName == "" {
		return nil, fmt.Errorf("%w: JobName is required", ErrValidation)
	}

	if err := h.Backend.UpdateJobFromSourceControl(in.JobName, in.toSourceControlDetails()); err != nil {
		return nil, err
	}

	return &updateJobFromSourceControlOutput{JobName: in.JobName}, nil
}

// updateSourceControlFromJobInput holds input for UpdateSourceControlFromJob.
type updateSourceControlFromJobInput = jobSourceControlInput

// updateSourceControlFromJobOutput holds the result for UpdateSourceControlFromJob.
type updateSourceControlFromJobOutput struct {
	JobName string `json:"JobName"`
}

// handleUpdateSourceControlFromJob pushes a job's current definition to its
// linked remote repository. As with UpdateJobFromSourceControl, there is no
// real repository here, so it validates the job exists and records the same
// source-control linkage as real state on the job.
func (h *Handler) handleUpdateSourceControlFromJob(
	_ context.Context,
	in *updateSourceControlFromJobInput,
) (*updateSourceControlFromJobOutput, error) {
	if in.JobName == "" {
		return nil, fmt.Errorf("%w: JobName is required", ErrValidation)
	}

	if err := h.Backend.UpdateSourceControlFromJob(in.JobName, in.toSourceControlDetails()); err != nil {
		return nil, err
	}

	return &updateSourceControlFromJobOutput{JobName: in.JobName}, nil
}

// Wire names are lowerCamel: glue@v1.179.0 schemas.go GetJobUpgradeAnalysisResponse_*.
type startJobUpgradeAnalysisInput struct {
	JobName        string `json:"jobName"`
	AnalysisID     string `json:"analysisId,omitempty"`
	UpgradeConsent string `json:"upgradeConsent,omitempty"`
}

type startJobUpgradeAnalysisOutput struct {
	AnalysisID string `json:"analysisId"`
	JobName    string `json:"jobName"`
}

func (h *Handler) handleStartJobUpgradeAnalysis(
	_ context.Context, in *startJobUpgradeAnalysisInput,
) (*startJobUpgradeAnalysisOutput, error) {
	id, err := h.Backend.StartJobUpgradeAnalysis(in.JobName, in.AnalysisID, in.UpgradeConsent)
	if err != nil {
		return nil, err
	}

	return &startJobUpgradeAnalysisOutput{AnalysisID: id, JobName: in.JobName}, nil
}

type jobUpgradeAnalysisKey struct {
	AnalysisID string `json:"analysisId"`
	JobName    string `json:"jobName"`
}

type getJobUpgradeAnalysisOutput struct {
	AnalysisID                    string `json:"analysisId"`
	JobName                       string `json:"jobName"`
	Status                        string `json:"status"`
	TargetVersion                 string `json:"targetVersion"`
	AnalysisType                  string `json:"analysisType"`
	AutoUpgradeEligibilitySummary string `json:"autoUpgradeEligibilitySummary,omitempty"`
	AutoUpgradeEvaluationSummary  string `json:"autoUpgradeEvaluationSummary,omitempty"`
	ErrorMessage                  string `json:"errorMessage,omitempty"`
	SourceVersion                 string `json:"sourceVersion"`
}

func (h *Handler) handleGetJobUpgradeAnalysis(
	_ context.Context, in *jobUpgradeAnalysisKey,
) (*getJobUpgradeAnalysisOutput, error) {
	a, err := h.Backend.GetJobUpgradeAnalysis(in.JobName, in.AnalysisID)
	if err != nil {
		return nil, err
	}

	return &getJobUpgradeAnalysisOutput{
		AnalysisID:                    a.AnalysisID,
		JobName:                       a.JobName,
		Status:                        a.Status,
		TargetVersion:                 a.TargetVersion,
		AnalysisType:                  upgradeAnalysisTypeAuto,
		AutoUpgradeEligibilitySummary: a.EligibilitySummary,
		AutoUpgradeEvaluationSummary:  a.EvaluationSummary,
		ErrorMessage:                  a.ErrorMessage,
		SourceVersion:                 a.SourceVersion,
	}, nil
}

type stopJobUpgradeAnalysisOutput struct{}

func (h *Handler) handleStopJobUpgradeAnalysis(
	_ context.Context, in *jobUpgradeAnalysisKey,
) (*stopJobUpgradeAnalysisOutput, error) {
	if err := h.Backend.StopJobUpgradeAnalysis(in.JobName, in.AnalysisID); err != nil {
		return nil, err
	}

	return &stopJobUpgradeAnalysisOutput{}, nil
}
