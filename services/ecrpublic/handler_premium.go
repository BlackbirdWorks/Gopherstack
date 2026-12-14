package ecrpublic

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

func (h *Handler) buildPremiumOps() map[string]service.JSONOpFunc {
	return map[string]service.JSONOpFunc{
		"CreatePremiumRepository":         service.WrapOp(h.handleCreatePremiumRepository),
		"DescribePremiumRepositories":     service.WrapOp(h.handleDescribePremiumRepositories),
		"DeletePremiumRepository":         service.WrapOp(h.handleDeletePremiumRepository),
		"GetPremiumRepositoryCatalogData": service.WrapOp(h.handleGetPremiumRepositoryCatalogData),
		"PutPremiumRepositoryCatalogData": service.WrapOp(h.handlePutPremiumRepositoryCatalogData),
		"PutPremiumRepositoryProducts":    service.WrapOp(h.handlePutPremiumRepositoryProducts),
		"GetPremiumRepositoryPolicy":      service.WrapOp(h.handleGetPremiumRepositoryPolicy),
		"SetPremiumRepositoryPolicy":      service.WrapOp(h.handleSetPremiumRepositoryPolicy),
		"DeletePremiumRepositoryPolicy":   service.WrapOp(h.handleDeletePremiumRepositoryPolicy),
		"SetRepositoryState":              service.WrapOp(h.handleSetRepositoryState),
		"AssociateRepositories":           service.WrapOp(h.handleAssociateRepositories),
		"DisassociateRepositories":        service.WrapOp(h.handleDisassociateRepositories),
	}
}

type createPremiumRepositoryInput struct {
	CatalogData         *CatalogDataInputWire `json:"catalogData,omitempty"`
	RepositoryName      string                `json:"repositoryName"`
	MarketplaceProducts []string              `json:"marketplaceProducts"`
	Tags                []TagWire             `json:"tags,omitempty"`
}

type createPremiumRepositoryOutput struct {
	CatalogData       CatalogDataWire       `json:"catalogData"`
	PremiumRepository PremiumRepositoryWire `json:"premiumRepository"`
}

func (h *Handler) handleCreatePremiumRepository(
	_ context.Context, in *createPremiumRepositoryInput,
) (*createPremiumRepositoryOutput, error) {
	repo, err := h.Backend.CreatePremiumRepository(
		in.RepositoryName, in.MarketplaceProducts, toCatalogDataInput(in.CatalogData), tagsFromWire(in.Tags),
	)
	if err != nil {
		return nil, err
	}

	return &createPremiumRepositoryOutput{
		CatalogData:       toCatalogDataWire(&repo.CatalogData),
		PremiumRepository: toPremiumRepositoryWire(repo),
	}, nil
}

type describePremiumRepositoriesInput struct {
	NextToken       string   `json:"nextToken,omitempty"`
	RegistryID      string   `json:"registryId,omitempty"`
	RepositoryNames []string `json:"repositoryNames,omitempty"`
	MaxResults      int32    `json:"maxResults,omitempty"`
}

type describePremiumRepositoriesOutput struct {
	NextToken    string                  `json:"nextToken,omitempty"`
	Repositories []PremiumRepositoryWire `json:"repositories"`
}

func (h *Handler) handleDescribePremiumRepositories(
	_ context.Context, in *describePremiumRepositoriesInput,
) (*describePremiumRepositoriesOutput, error) {
	repos, err := h.Backend.DescribePremiumRepositories(in.RegistryID, in.RepositoryNames)
	if err != nil {
		return nil, err
	}

	repos, next, err := paginateDescribe(repos, in.MaxResults, in.NextToken, len(in.RepositoryNames) > 0)
	if err != nil {
		return nil, err
	}

	out := make([]PremiumRepositoryWire, 0, len(repos))
	for _, r := range repos {
		out = append(out, toPremiumRepositoryWire(r))
	}

	return &describePremiumRepositoriesOutput{Repositories: out, NextToken: next}, nil
}

type premiumRepositoryRefInput struct {
	RegistryID     string `json:"registryId,omitempty"`
	RepositoryName string `json:"repositoryName"`
}

type deletePremiumRepositoryOutput struct {
	PremiumRepository PremiumRepositoryWire `json:"premiumRepository"`
}

func (h *Handler) handleDeletePremiumRepository(
	_ context.Context, in *premiumRepositoryRefInput,
) (*deletePremiumRepositoryOutput, error) {
	repo, err := h.Backend.DeletePremiumRepository(in.RegistryID, in.RepositoryName)
	if err != nil {
		return nil, err
	}

	return &deletePremiumRepositoryOutput{PremiumRepository: toPremiumRepositoryWire(repo)}, nil
}

type premiumCatalogDataOutput struct {
	RegistryID     string          `json:"registryId,omitempty"`
	RepositoryName string          `json:"repositoryName,omitempty"`
	CatalogData    CatalogDataWire `json:"catalogData"`
}

func (h *Handler) handleGetPremiumRepositoryCatalogData(
	_ context.Context, in *premiumRepositoryRefInput,
) (*premiumCatalogDataOutput, error) {
	cd, err := h.Backend.GetPremiumRepositoryCatalogData(in.RegistryID, in.RepositoryName)
	if err != nil {
		return nil, err
	}

	return &premiumCatalogDataOutput{
		CatalogData:    toCatalogDataWire(cd),
		RegistryID:     h.registryIDOrDefault(in.RegistryID),
		RepositoryName: in.RepositoryName,
	}, nil
}

type putPremiumRepositoryCatalogDataInput struct {
	CatalogData    *CatalogDataInputWire `json:"catalogData"`
	RegistryID     string                `json:"registryId,omitempty"`
	RepositoryName string                `json:"repositoryName"`
}

func (h *Handler) handlePutPremiumRepositoryCatalogData(
	_ context.Context, in *putPremiumRepositoryCatalogDataInput,
) (*premiumCatalogDataOutput, error) {
	var patch CatalogPatch
	if w := in.CatalogData; w != nil {
		patch = CatalogPatch{
			AboutText: w.AboutText, Description: w.Description, UsageText: w.UsageText,
			LogoImageBlob: w.LogoImageBlob, Architectures: w.Architectures,
			OperatingSystems: w.OperatingSystems, Categories: w.Categories,
		}
	}

	cd, err := h.Backend.PutPremiumRepositoryCatalogData(in.RegistryID, in.RepositoryName, patch)
	if err != nil {
		return nil, err
	}

	return &premiumCatalogDataOutput{
		CatalogData:    toCatalogDataWire(cd),
		RegistryID:     h.registryIDOrDefault(in.RegistryID),
		RepositoryName: in.RepositoryName,
	}, nil
}

type putPremiumRepositoryProductsInput struct {
	RegistryID          string   `json:"registryId,omitempty"`
	RepositoryName      string   `json:"repositoryName"`
	MarketplaceProducts []string `json:"marketplaceProducts"`
}

type putPremiumRepositoryProductsOutput struct {
	RegistryID          string   `json:"registryId,omitempty"`
	RepositoryName      string   `json:"repositoryName,omitempty"`
	MarketplaceProducts []string `json:"marketplaceProducts"`
}

func (h *Handler) handlePutPremiumRepositoryProducts(
	_ context.Context, in *putPremiumRepositoryProductsInput,
) (*putPremiumRepositoryProductsOutput, error) {
	products, err := h.Backend.PutPremiumRepositoryProducts(in.RegistryID, in.RepositoryName, in.MarketplaceProducts)
	if err != nil {
		return nil, err
	}

	return &putPremiumRepositoryProductsOutput{
		MarketplaceProducts: products,
		RegistryID:          h.registryIDOrDefault(in.RegistryID),
		RepositoryName:      in.RepositoryName,
	}, nil
}

func (h *Handler) premiumPolicyOutput(registryID, name, text string) *repositoryPolicyOutput {
	return &repositoryPolicyOutput{
		PolicyText:     text,
		RegistryID:     h.registryIDOrDefault(registryID),
		RepositoryName: name,
	}
}

func (h *Handler) handleGetPremiumRepositoryPolicy(
	_ context.Context, in *premiumRepositoryRefInput,
) (*repositoryPolicyOutput, error) {
	text, err := h.Backend.GetPremiumRepositoryPolicy(in.RegistryID, in.RepositoryName)
	if err != nil {
		return nil, err
	}

	return h.premiumPolicyOutput(in.RegistryID, in.RepositoryName, text), nil
}

func (h *Handler) handleSetPremiumRepositoryPolicy(
	_ context.Context, in *setRepositoryPolicyInput,
) (*repositoryPolicyOutput, error) {
	text, err := h.Backend.SetPremiumRepositoryPolicy(in.RegistryID, in.RepositoryName, in.PolicyText)
	if err != nil {
		return nil, err
	}

	return h.premiumPolicyOutput(in.RegistryID, in.RepositoryName, text), nil
}

func (h *Handler) handleDeletePremiumRepositoryPolicy(
	_ context.Context, in *premiumRepositoryRefInput,
) (*repositoryPolicyOutput, error) {
	text, err := h.Backend.DeletePremiumRepositoryPolicy(in.RegistryID, in.RepositoryName)
	if err != nil {
		return nil, err
	}

	return h.premiumPolicyOutput(in.RegistryID, in.RepositoryName, text), nil
}

type setRepositoryStateInput struct {
	RegistryID     string `json:"registryId,omitempty"`
	RepositoryName string `json:"repositoryName"`
	RepositoryType string `json:"repositoryType"`
	State          string `json:"state"`
}

type setRepositoryStateOutput struct {
	RegistryID     string `json:"registryId,omitempty"`
	RepositoryName string `json:"repositoryName,omitempty"`
	RepositoryType string `json:"repositoryType,omitempty"`
	State          string `json:"state,omitempty"`
}

func (h *Handler) handleSetRepositoryState(
	_ context.Context, in *setRepositoryStateInput,
) (*setRepositoryStateOutput, error) {
	state, err := h.Backend.SetRepositoryState(in.RegistryID, in.RepositoryName, in.RepositoryType, in.State)
	if err != nil {
		return nil, err
	}

	return &setRepositoryStateOutput{
		RegistryID:     h.registryIDOrDefault(in.RegistryID),
		RepositoryName: in.RepositoryName,
		RepositoryType: in.RepositoryType,
		State:          state,
	}, nil
}

type associationInput struct {
	AssociatedRepositoryName string `json:"associatedRepositoryName"`
	AssociatedRepositoryType string `json:"associatedRepositoryType"`
	RegistryID               string `json:"registryId,omitempty"`
	RepositoryName           string `json:"repositoryName"`
	RepositoryType           string `json:"repositoryType"`
}

type associationOutput struct {
	AssociatedRepositoryName string `json:"associatedRepositoryName,omitempty"`
	AssociatedRepositoryType string `json:"associatedRepositoryType,omitempty"`
	RegistryID               string `json:"registryId,omitempty"`
	RepositoryName           string `json:"repositoryName,omitempty"`
	RepositoryType           string `json:"repositoryType,omitempty"`
}

func (h *Handler) associate(
	in *associationInput, fn func(string, AssociatedRepository, AssociatedRepository) error,
) (*associationOutput, error) {
	err := fn(
		in.RegistryID,
		AssociatedRepository{RepositoryName: in.RepositoryName, RepositoryType: in.RepositoryType},
		AssociatedRepository{RepositoryName: in.AssociatedRepositoryName, RepositoryType: in.AssociatedRepositoryType},
	)
	if err != nil {
		return nil, err
	}

	return &associationOutput{
		AssociatedRepositoryName: in.AssociatedRepositoryName,
		AssociatedRepositoryType: in.AssociatedRepositoryType,
		RegistryID:               h.registryIDOrDefault(in.RegistryID),
		RepositoryName:           in.RepositoryName,
		RepositoryType:           in.RepositoryType,
	}, nil
}

func (h *Handler) handleAssociateRepositories(
	_ context.Context, in *associationInput,
) (*associationOutput, error) {
	return h.associate(in, h.Backend.AssociateRepositories)
}

func (h *Handler) handleDisassociateRepositories(
	_ context.Context, in *associationInput,
) (*associationOutput, error) {
	return h.associate(in, h.Backend.DisassociateRepositories)
}
