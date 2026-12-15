package emr

import "context"

type getSystemTablesConfigurationInput struct {
	Platform string `json:"Platform"`
}

type systemTablesConfigurationsOutput struct {
	Configurations []systemTablesConfigurationSummary `json:"Configurations"`
}

func (h *Handler) handleGetSystemTablesConfiguration(
	ctx context.Context,
	in *getSystemTablesConfigurationInput,
) (*systemTablesConfigurationsOutput, error) {
	cfgs, err := h.Backend.GetSystemTablesConfiguration(ctx, in.Platform)
	if err != nil {
		return nil, err
	}

	return &systemTablesConfigurationsOutput{Configurations: cfgs}, nil
}

type putSystemTablesConfigurationInput struct {
	Platforms []systemTablesConfiguration `json:"Platforms"`
}

func (h *Handler) handlePutSystemTablesConfiguration(
	ctx context.Context,
	in *putSystemTablesConfigurationInput,
) (*systemTablesConfigurationsOutput, error) {
	cfgs, err := h.Backend.PutSystemTablesConfiguration(ctx, in.Platforms)
	if err != nil {
		return nil, err
	}

	return &systemTablesConfigurationsOutput{Configurations: cfgs}, nil
}
