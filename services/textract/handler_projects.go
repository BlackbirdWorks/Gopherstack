package textract

import (
	"context"
	"fmt"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

type createProjectInput struct {
	Tags                       map[string]string    `json:"Tags"`
	ExtractionConfiguration    *ExtractionConfig    `json:"ExtractionConfiguration"`
	CustomConfiguration        *CustomConfig        `json:"CustomConfiguration"`
	EncryptionConfiguration    *EncryptionConfig    `json:"EncryptionConfiguration"`
	GenerativeConfiguration    *GenerativeConfig    `json:"GenerativeConfiguration"`
	SensitiveDataConfiguration *SensitiveDataConfig `json:"SensitiveDataConfiguration"`
	SplitterConfiguration      *StateConfig         `json:"SplitterConfiguration"`
	ProjectName                string               `json:"ProjectName"`
	ProjectDescription         string               `json:"ProjectDescription"`
	ClientRequestToken         string               `json:"ClientRequestToken"`
}

type projectStatusResponse struct {
	ProjectArn string `json:"ProjectArn"`
	Status     string `json:"Status,omitempty"`
}

func (h *Handler) handleCreateProject(ctx context.Context, in *createProjectInput) (*projectStatusResponse, error) {
	if in.ProjectName == "" || in.ExtractionConfiguration == nil {
		return nil, fmt.Errorf("%w: ProjectName and ExtractionConfiguration are required", errInvalidRequest)
	}
	if err := validateEncryption(in.EncryptionConfiguration); err != nil {
		return nil, err
	}

	p, err := h.Backend.CreateProject(ctx, &Project{
		Name:               in.ProjectName,
		Description:        in.ProjectDescription,
		ClientRequestToken: in.ClientRequestToken,
		Tags:               in.Tags,
		Extraction:         in.ExtractionConfiguration,
		Custom:             in.CustomConfiguration,
		Encryption:         in.EncryptionConfiguration,
		Generative:         in.GenerativeConfiguration,
		SensitiveData:      in.SensitiveDataConfiguration,
		Splitter:           in.SplitterConfiguration,
	})
	if err != nil {
		return nil, err
	}

	return &projectStatusResponse{ProjectArn: p.ARN, Status: p.Status}, nil
}

type updateProjectInput struct {
	ExtractionConfiguration    *ExtractionConfig    `json:"ExtractionConfiguration"`
	CustomConfiguration        *CustomConfig        `json:"CustomConfiguration"`
	EncryptionConfiguration    *EncryptionConfig    `json:"EncryptionConfiguration"`
	GenerativeConfiguration    *GenerativeConfig    `json:"GenerativeConfiguration"`
	SensitiveDataConfiguration *SensitiveDataConfig `json:"SensitiveDataConfiguration"`
	SplitterConfiguration      *StateConfig         `json:"SplitterConfiguration"`
	ProjectDescription         *string              `json:"ProjectDescription"`
	ProjectArn                 string               `json:"ProjectArn"`
}

func (h *Handler) handleUpdateProject(ctx context.Context, in *updateProjectInput) (*projectStatusResponse, error) {
	if in.ProjectArn == "" {
		return nil, fmt.Errorf("%w: ProjectArn is required", errInvalidRequest)
	}
	if err := validateEncryption(in.EncryptionConfiguration); err != nil {
		return nil, err
	}

	patch := &Project{
		Extraction:    in.ExtractionConfiguration,
		Custom:        in.CustomConfiguration,
		Encryption:    in.EncryptionConfiguration,
		Generative:    in.GenerativeConfiguration,
		SensitiveData: in.SensitiveDataConfiguration,
		Splitter:      in.SplitterConfiguration,
	}
	if in.ProjectDescription != nil {
		patch.Description = *in.ProjectDescription
	}

	p, err := h.Backend.UpdateProject(ctx, in.ProjectArn, patch, in.ProjectDescription != nil)
	if err != nil {
		return nil, err
	}

	return &projectStatusResponse{ProjectArn: p.ARN, Status: p.Status}, nil
}

type projectARNInput struct {
	ProjectArn string `json:"ProjectArn"`
}

type getProjectResponse struct {
	ExtractionConfiguration    *ExtractionConfig    `json:"ExtractionConfiguration,omitempty"`
	CustomConfiguration        *CustomConfig        `json:"CustomConfiguration,omitempty"`
	EncryptionConfiguration    *EncryptionConfig    `json:"EncryptionConfiguration,omitempty"`
	GenerativeConfiguration    *GenerativeConfig    `json:"GenerativeConfiguration,omitempty"`
	SensitiveDataConfiguration *SensitiveDataConfig `json:"SensitiveDataConfiguration,omitempty"`
	SplitterConfiguration      *StateConfig         `json:"SplitterConfiguration,omitempty"`
	ProjectArn                 string               `json:"ProjectArn"`
	ProjectName                string               `json:"ProjectName"`
	ProjectDescription         string               `json:"ProjectDescription,omitempty"`
	Status                     string               `json:"Status"`
	CreationTime               float64              `json:"CreationTime"`
	LastModifiedTime           float64              `json:"LastModifiedTime"`
}

func (h *Handler) handleGetProject(ctx context.Context, in *projectARNInput) (*getProjectResponse, error) {
	if in.ProjectArn == "" {
		return nil, fmt.Errorf("%w: ProjectArn is required", errInvalidRequest)
	}

	p, err := h.Backend.GetProject(ctx, in.ProjectArn)
	if err != nil {
		return nil, err
	}

	return &getProjectResponse{
		ProjectArn:                 p.ARN,
		ProjectName:                p.Name,
		ProjectDescription:         p.Description,
		Status:                     p.Status,
		CreationTime:               awstime.Epoch(p.CreationTime),
		LastModifiedTime:           awstime.Epoch(p.LastModifiedTime),
		ExtractionConfiguration:    p.Extraction,
		CustomConfiguration:        p.Custom,
		EncryptionConfiguration:    p.Encryption,
		GenerativeConfiguration:    p.Generative,
		SensitiveDataConfiguration: p.SensitiveData,
		SplitterConfiguration:      p.Splitter,
	}, nil
}

func (h *Handler) handleDeleteProject(ctx context.Context, in *projectARNInput) (*emptyResponse, error) {
	if in.ProjectArn == "" {
		return nil, fmt.Errorf("%w: ProjectArn is required", errInvalidRequest)
	}
	if err := h.Backend.DeleteProject(ctx, in.ProjectArn); err != nil {
		return nil, err
	}

	return &emptyResponse{}, nil
}

type listProjectsInput struct {
	BlueprintFilter *struct {
		BlueprintArn     string `json:"BlueprintArn"`
		BlueprintVersion string `json:"BlueprintVersion"`
	} `json:"BlueprintFilter"`
	NextToken  string `json:"NextToken"`
	MaxResults int    `json:"MaxResults"`
}

type projectSummary struct {
	ProjectArn       string  `json:"ProjectArn"`
	ProjectName      string  `json:"ProjectName"`
	CreationTime     float64 `json:"CreationTime"`
	LastModifiedTime float64 `json:"LastModifiedTime"`
}

type listProjectsResponse struct {
	NextToken string           `json:"NextToken,omitempty"`
	Projects  []projectSummary `json:"Projects"`
}

func (h *Handler) handleListProjects(ctx context.Context, in *listProjectsInput) (*listProjectsResponse, error) {
	if err := validateNextToken(in.NextToken); err != nil {
		return nil, err
	}

	q := ListProjectsInput{NextToken: in.NextToken, MaxResults: in.MaxResults}
	if in.BlueprintFilter != nil {
		q.BlueprintArn = in.BlueprintFilter.BlueprintArn
		q.BlueprintVersion = in.BlueprintFilter.BlueprintVersion
	}

	pg := h.Backend.ListProjects(ctx, q)
	out := make([]projectSummary, 0, len(pg.Data))
	for i := range pg.Data {
		p := &pg.Data[i]
		out = append(out, projectSummary{
			ProjectArn:       p.ARN,
			ProjectName:      p.Name,
			CreationTime:     awstime.Epoch(p.CreationTime),
			LastModifiedTime: awstime.Epoch(p.LastModifiedTime),
		})
	}

	return &listProjectsResponse{Projects: out, NextToken: pg.Next}, nil
}
