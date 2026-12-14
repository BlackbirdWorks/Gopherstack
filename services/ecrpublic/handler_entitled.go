package ecrpublic

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

func (h *Handler) buildEntitledOps() map[string]service.JSONOpFunc {
	return map[string]service.JSONOpFunc{
		"DescribeEntitledRepositories": service.WrapOp(h.handleDescribeEntitledRepositories),
		"DescribeEntitledImages":       service.WrapOp(h.handleDescribeEntitledImages),
		"DescribeEntitledImageTags":    service.WrapOp(h.handleDescribeEntitledImageTags),
		"SetImageStatus":               service.WrapOp(h.handleSetImageStatus),
		"DescribeImageScanFindings":    service.WrapOp(h.handleDescribeImageScanFindings),
	}
}

// EntitledRepositoryWire mirrors types.EntitledRepository.
type EntitledRepositoryWire struct {
	EntitledViaProductID string `json:"entitledViaProductId,omitempty"`
	RegistryAlias        string `json:"registryAlias,omitempty"`
	RegistryDisplayName  string `json:"registryDisplayName,omitempty"`
	RepositoryArn        string `json:"repositoryArn,omitempty"`
	RepositoryName       string `json:"repositoryName,omitempty"`
	RepositoryURI        string `json:"repositoryUri,omitempty"`
	State                string `json:"state,omitempty"`
}

// EntitledImageDetailWire mirrors types.EntitledImageDetail.
type EntitledImageDetailWire struct {
	ArtifactMediaType      string   `json:"artifactMediaType,omitempty"`
	ImageDigest            string   `json:"imageDigest,omitempty"`
	ImageManifestMediaType string   `json:"imageManifestMediaType,omitempty"`
	ImageStatus            string   `json:"imageStatus,omitempty"`
	RepositoryName         string   `json:"repositoryName,omitempty"`
	ImageTags              []string `json:"imageTags,omitempty"`
	ImagePushedAt          float64  `json:"imagePushedAt,omitempty"`
	ImageSizeInBytes       int64    `json:"imageSizeInBytes,omitempty"`
	ScheduledDeletionAt    float64  `json:"scheduledDeletionAt,omitempty"`
}

type describeEntitledRepositoriesInput struct {
	NextToken  string `json:"nextToken,omitempty"`
	MaxResults int32  `json:"maxResults,omitempty"`
}

type describeEntitledRepositoriesOutput struct {
	NextToken    string                   `json:"nextToken,omitempty"`
	Repositories []EntitledRepositoryWire `json:"repositories"`
}

func (h *Handler) handleDescribeEntitledRepositories(
	ctx context.Context, in *describeEntitledRepositoriesInput,
) (*describeEntitledRepositoriesOutput, error) {
	repos := h.Backend.DescribeEntitledRepositories()

	logger.Load(ctx).InfoContext(ctx,
		"ecrpublic: would call aws-marketplace SearchAgreements; entitling the registry owner to own premium repos",
		"repositories", len(repos))

	repos, next, err := paginateDescribe(repos, in.MaxResults, in.NextToken, false)
	if err != nil {
		return nil, err
	}

	out := make([]EntitledRepositoryWire, 0, len(repos))
	for _, r := range repos {
		out = append(out, EntitledRepositoryWire(r))
	}

	return &describeEntitledRepositoriesOutput{Repositories: out, NextToken: next}, nil
}

type describeEntitledImagesInput struct {
	NextToken      string                `json:"nextToken,omitempty"`
	RegistryAlias  string                `json:"registryAlias"`
	RepositoryName string                `json:"repositoryName"`
	ImageIDs       []ImageIdentifierWire `json:"imageIds,omitempty"`
	MaxResults     int32                 `json:"maxResults,omitempty"`
}

type describeEntitledImagesOutput struct {
	NextToken      string                    `json:"nextToken,omitempty"`
	RegistryAlias  string                    `json:"registryAlias,omitempty"`
	RepositoryName string                    `json:"repositoryName,omitempty"`
	ImageDetails   []EntitledImageDetailWire `json:"imageDetails"`
}

func (h *Handler) handleDescribeEntitledImages(
	_ context.Context, in *describeEntitledImagesInput,
) (*describeEntitledImagesOutput, error) {
	ids := make([]ImageIdentifier, 0, len(in.ImageIDs))
	for _, w := range in.ImageIDs {
		ids = append(ids, imageIdentifierFromWire(w))
	}

	details, err := h.Backend.DescribeEntitledImages(in.RegistryAlias, in.RepositoryName, ids)
	if err != nil {
		return nil, err
	}

	details, next, err := paginateDescribe(details, in.MaxResults, in.NextToken, len(ids) > 0)
	if err != nil {
		return nil, err
	}

	out := make([]EntitledImageDetailWire, 0, len(details))
	for _, d := range details {
		out = append(out, EntitledImageDetailWire{
			ArtifactMediaType:      d.ArtifactMediaType,
			ImageDigest:            d.ImageDigest,
			ImageManifestMediaType: d.ImageManifestMediaType,
			ImagePushedAt:          awstime.Epoch(d.ImagePushedAt),
			ImageSizeInBytes:       d.ImageSizeInBytes,
			ImageStatus:            d.ImageStatus,
			ImageTags:              d.ImageTags,
			RepositoryName:         d.RepositoryName,
			ScheduledDeletionAt:    epochOrZero(d.ScheduledDeletionAt),
		})
	}

	return &describeEntitledImagesOutput{
		ImageDetails:   out,
		NextToken:      next,
		RegistryAlias:  in.RegistryAlias,
		RepositoryName: in.RepositoryName,
	}, nil
}

type describeEntitledImageTagsInput struct {
	NextToken      string `json:"nextToken,omitempty"`
	RegistryAlias  string `json:"registryAlias"`
	RepositoryName string `json:"repositoryName"`
	MaxResults     int32  `json:"maxResults,omitempty"`
}

type describeEntitledImageTagsOutput struct {
	NextToken       string               `json:"nextToken,omitempty"`
	RegistryAlias   string               `json:"registryAlias,omitempty"`
	RepositoryName  string               `json:"repositoryName,omitempty"`
	ImageTagDetails []ImageTagDetailWire `json:"imageTagDetails"`
}

func (h *Handler) handleDescribeEntitledImageTags(
	_ context.Context, in *describeEntitledImageTagsInput,
) (*describeEntitledImageTagsOutput, error) {
	details, err := h.Backend.DescribeEntitledImageTags(in.RegistryAlias, in.RepositoryName)
	if err != nil {
		return nil, err
	}

	details, next, err := paginateDescribe(details, in.MaxResults, in.NextToken, false)
	if err != nil {
		return nil, err
	}

	out := make([]ImageTagDetailWire, 0, len(details))
	for _, d := range details {
		out = append(out, toImageTagDetailWire(d))
	}

	return &describeEntitledImageTagsOutput{
		ImageTagDetails: out,
		NextToken:       next,
		RegistryAlias:   in.RegistryAlias,
		RepositoryName:  in.RepositoryName,
	}, nil
}

type setImageStatusInput struct {
	DeprecationPeriodDays *int32              `json:"deprecationPeriodDays,omitempty"`
	ImageID               ImageIdentifierWire `json:"imageId"`
	RegistryID            string              `json:"registryId,omitempty"`
	RepositoryName        string              `json:"repositoryName"`
	RepositoryType        string              `json:"repositoryType"`
	Status                string              `json:"status"`
}

type setImageStatusOutput struct {
	ImageID             ImageIdentifierWire `json:"imageId"`
	RepositoryName      string              `json:"repositoryName,omitempty"`
	RepositoryType      string              `json:"repositoryType,omitempty"`
	Status              string              `json:"status,omitempty"`
	ScheduledDeletionAt float64             `json:"scheduledDeletionAt,omitempty"`
}

func (h *Handler) handleSetImageStatus(_ context.Context, in *setImageStatusInput) (*setImageStatusOutput, error) {
	res, err := h.Backend.SetImageStatus(
		in.RegistryID, in.RepositoryName, in.RepositoryType,
		imageIdentifierFromWire(in.ImageID), in.Status, in.DeprecationPeriodDays,
	)
	if err != nil {
		return nil, err
	}

	return &setImageStatusOutput{
		ImageID:             toImageIdentifierWire(res.ImageID),
		RepositoryName:      res.RepositoryName,
		RepositoryType:      in.RepositoryType,
		ScheduledDeletionAt: epochOrZero(res.ScheduledDeletionAt),
		Status:              res.Status,
	}, nil
}

type describeImageScanFindingsInput struct {
	ImageID        ImageIdentifierWire `json:"imageId"`
	NextToken      string              `json:"nextToken,omitempty"`
	RegistryID     string              `json:"registryId,omitempty"`
	RepositoryName string              `json:"repositoryName"`
	RepositoryType string              `json:"repositoryType,omitempty"`
	MaxResults     int32               `json:"maxResults,omitempty"`
}

type imageScanStatusWire struct {
	Description string `json:"description,omitempty"`
	Status      string `json:"status"`
}

type imageScanFindingsWire struct {
	FindingSeverityCounts map[string]int32 `json:"findingSeverityCounts"`
	Findings              []any            `json:"findings"`
	ImageScanCompletedAt  float64          `json:"imageScanCompletedAt"`
}

type describeImageScanFindingsOutput struct {
	ImageID           ImageIdentifierWire   `json:"imageId"`
	ImageScanStatus   imageScanStatusWire   `json:"imageScanStatus"`
	RegistryID        string                `json:"registryId,omitempty"`
	RepositoryName    string                `json:"repositoryName,omitempty"`
	ImageScanFindings imageScanFindingsWire `json:"imageScanFindings"`
}

func (h *Handler) handleDescribeImageScanFindings(
	_ context.Context, in *describeImageScanFindingsInput,
) (*describeImageScanFindingsOutput, error) {
	scan, err := h.Backend.DescribeImageScanFindings(
		in.RegistryID, in.RepositoryName, in.RepositoryType, imageIdentifierFromWire(in.ImageID),
	)
	if err != nil {
		return nil, err
	}

	return &describeImageScanFindingsOutput{
		ImageID: toImageIdentifierWire(scan.ImageID),
		ImageScanFindings: imageScanFindingsWire{
			FindingSeverityCounts: map[string]int32{},
			Findings:              []any{},
			ImageScanCompletedAt:  awstime.Epoch(scan.CompletedAt),
		},
		ImageScanStatus: imageScanStatusWire{Description: scan.Description, Status: scan.Status},
		RegistryID:      h.registryIDOrDefault(in.RegistryID),
		RepositoryName:  in.RepositoryName,
	}, nil
}
