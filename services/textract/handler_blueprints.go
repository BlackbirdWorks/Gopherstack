package textract

import (
	"context"
	"fmt"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

type createBlueprintInput struct {
	Tags                    map[string]string `json:"Tags"`
	EncryptionConfiguration *EncryptionConfig `json:"EncryptionConfiguration"`
	BlueprintName           string            `json:"BlueprintName"`
	Schema                  string            `json:"Schema"`
	ClientRequestToken      string            `json:"ClientRequestToken"`
}

type blueprintARNResponse struct {
	BlueprintArn string `json:"BlueprintArn"`
}

func (h *Handler) handleCreateBlueprint(ctx context.Context, in *createBlueprintInput) (*blueprintARNResponse, error) {
	if in.BlueprintName == "" || in.Schema == "" {
		return nil, fmt.Errorf("%w: BlueprintName and Schema are required", errInvalidRequest)
	}
	if err := validateEncryption(in.EncryptionConfiguration); err != nil {
		return nil, err
	}

	bp, err := h.Backend.CreateBlueprint(ctx, CreateBlueprintInput{
		Name: in.BlueprintName, Schema: in.Schema, Tags: in.Tags,
		Encryption: in.EncryptionConfiguration, ClientRequestToken: in.ClientRequestToken,
	})
	if err != nil {
		return nil, err
	}

	return &blueprintARNResponse{BlueprintArn: bp.ARN}, nil
}

type createBlueprintVersionInput struct {
	BlueprintArn       string `json:"BlueprintArn"`
	ClientRequestToken string `json:"ClientRequestToken"`
}

type createBlueprintVersionResponse struct {
	BlueprintArn     string `json:"BlueprintArn"`
	BlueprintVersion string `json:"BlueprintVersion"`
}

func (h *Handler) handleCreateBlueprintVersion(
	ctx context.Context, in *createBlueprintVersionInput,
) (*createBlueprintVersionResponse, error) {
	if in.BlueprintArn == "" {
		return nil, fmt.Errorf("%w: BlueprintArn is required", errInvalidRequest)
	}

	bp, v, err := h.Backend.CreateBlueprintVersion(ctx, in.BlueprintArn, in.ClientRequestToken)
	if err != nil {
		return nil, err
	}

	return &createBlueprintVersionResponse{BlueprintArn: bp.ARN, BlueprintVersion: v.Version}, nil
}

type getBlueprintInput struct {
	BlueprintArn     string `json:"BlueprintArn"`
	BlueprintVersion string `json:"BlueprintVersion"`
}

type getBlueprintResponse struct {
	KmsEncryptionContext map[string]string `json:"KmsEncryptionContext,omitempty"`
	BlueprintArn         string            `json:"BlueprintArn"`
	BlueprintName        string            `json:"BlueprintName"`
	Schema               string            `json:"Schema"`
	BlueprintVersion     string            `json:"BlueprintVersion,omitempty"`
	KmsKeyID             string            `json:"KmsKeyId,omitempty"`
	CreationTime         float64           `json:"CreationTime"`
	LastModifiedTime     float64           `json:"LastModifiedTime"`
}

func (h *Handler) handleGetBlueprint(ctx context.Context, in *getBlueprintInput) (*getBlueprintResponse, error) {
	if in.BlueprintArn == "" {
		return nil, fmt.Errorf("%w: BlueprintArn is required", errInvalidRequest)
	}

	bp, err := h.Backend.GetBlueprint(ctx, in.BlueprintArn, in.BlueprintVersion)
	if err != nil {
		return nil, err
	}

	return &getBlueprintResponse{
		BlueprintArn:         bp.ARN,
		BlueprintName:        bp.Name,
		Schema:               bp.Schema,
		BlueprintVersion:     in.BlueprintVersion,
		KmsKeyID:             bp.KmsKeyID,
		KmsEncryptionContext: bp.KmsEncryptionContext,
		CreationTime:         awstime.Epoch(bp.CreationTime),
		LastModifiedTime:     awstime.Epoch(bp.LastModifiedTime),
	}, nil
}

type updateBlueprintInput struct {
	EncryptionConfiguration *EncryptionConfig `json:"EncryptionConfiguration"`
	Schema                  *string           `json:"Schema"`
	BlueprintArn            string            `json:"BlueprintArn"`
}

func (h *Handler) handleUpdateBlueprint(ctx context.Context, in *updateBlueprintInput) (*blueprintARNResponse, error) {
	if in.BlueprintArn == "" {
		return nil, fmt.Errorf("%w: BlueprintArn is required", errInvalidRequest)
	}
	if err := validateEncryption(in.EncryptionConfiguration); err != nil {
		return nil, err
	}

	bp, err := h.Backend.UpdateBlueprint(ctx, in.BlueprintArn, in.Schema, in.EncryptionConfiguration)
	if err != nil {
		return nil, err
	}

	return &blueprintARNResponse{BlueprintArn: bp.ARN}, nil
}

type deleteBlueprintInput struct {
	BlueprintArn     string `json:"BlueprintArn"`
	BlueprintVersion string `json:"BlueprintVersion"`
}

func (h *Handler) handleDeleteBlueprint(ctx context.Context, in *deleteBlueprintInput) (*emptyResponse, error) {
	if in.BlueprintArn == "" {
		return nil, fmt.Errorf("%w: BlueprintArn is required", errInvalidRequest)
	}
	if err := h.Backend.DeleteBlueprint(ctx, in.BlueprintArn, in.BlueprintVersion); err != nil {
		return nil, err
	}

	return &emptyResponse{}, nil
}

type listBlueprintsInput struct {
	ProjectFilter *struct {
		ProjectArn string `json:"ProjectArn"`
	} `json:"ProjectFilter"`
	BlueprintArn  string `json:"BlueprintArn"`
	NextToken     string `json:"NextToken"`
	ResourceOwner string `json:"ResourceOwner"`
	MaxResults    int    `json:"MaxResults"`
}

type blueprintSummary struct {
	BlueprintArn     string  `json:"BlueprintArn"`
	BlueprintName    string  `json:"BlueprintName"`
	BlueprintVersion string  `json:"BlueprintVersion,omitempty"`
	ResourceOwner    string  `json:"ResourceOwner"`
	CreationTime     float64 `json:"CreationTime"`
	LastModifiedTime float64 `json:"LastModifiedTime"`
}

type listBlueprintsResponse struct {
	NextToken  string             `json:"NextToken,omitempty"`
	Blueprints []blueprintSummary `json:"Blueprints"`
}

func (h *Handler) handleListBlueprints(ctx context.Context, in *listBlueprintsInput) (*listBlueprintsResponse, error) {
	if err := validateNextToken(in.NextToken); err != nil {
		return nil, err
	}
	if in.ResourceOwner != "" && in.ResourceOwner != resourceOwnerAcct && in.ResourceOwner != resourceOwnerSvc {
		return nil, fmt.Errorf("%w: ResourceOwner must be ACCOUNT or SERVICE", errInvalidRequest)
	}

	q := ListBlueprintsInput{
		BlueprintArn: in.BlueprintArn, ResourceOwner: in.ResourceOwner,
		NextToken: in.NextToken, MaxResults: in.MaxResults,
	}
	if in.ProjectFilter != nil {
		q.ProjectArn = in.ProjectFilter.ProjectArn
	}

	pg, err := h.Backend.ListBlueprints(ctx, q)
	if err != nil {
		return nil, err
	}

	out := make([]blueprintSummary, 0, len(pg.Data))
	for i := range pg.Data {
		bp := &pg.Data[i]
		s := blueprintSummary{
			BlueprintArn:     bp.ARN,
			BlueprintName:    bp.Name,
			ResourceOwner:    resourceOwnerAcct,
			CreationTime:     awstime.Epoch(bp.CreationTime),
			LastModifiedTime: awstime.Epoch(bp.LastModifiedTime),
		}
		if n := len(bp.Versions); n > 0 {
			s.BlueprintVersion = bp.Versions[n-1].Version
		}
		out = append(out, s)
	}

	return &listBlueprintsResponse{Blueprints: out, NextToken: pg.Next}, nil
}

func validateEncryption(c *EncryptionConfig) error {
	if c != nil && c.KmsKeyID == "" {
		return fmt.Errorf("%w: EncryptionConfiguration.KmsKeyId is required", errInvalidRequest)
	}

	return nil
}
