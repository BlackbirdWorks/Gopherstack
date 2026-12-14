package glue

import "context"

type catalogDiscoveryErrorWire struct {
	ErrorCode    string `json:"ErrorCode,omitempty"`
	ErrorMessage string `json:"ErrorMessage,omitempty"`
}

type catalogDiscoveryOutput struct {
	Mode   string                      `json:"Mode"`
	Errors []catalogDiscoveryErrorWire `json:"Errors"`
}

func toCatalogDiscoveryOutput(s CatalogDiscoveryState) *catalogDiscoveryOutput {
	errs := make([]catalogDiscoveryErrorWire, 0, len(s.Errors))
	for _, e := range s.Errors {
		errs = append(errs, catalogDiscoveryErrorWire(e))
	}

	return &catalogDiscoveryOutput{Mode: s.Mode, Errors: errs}
}

type getCatalogDiscoveryInput struct{}

func (h *Handler) handleGetCatalogDiscovery(
	_ context.Context, _ *getCatalogDiscoveryInput,
) (*catalogDiscoveryOutput, error) {
	return toCatalogDiscoveryOutput(h.Backend.GetCatalogDiscovery()), nil
}

type putCatalogDiscoveryInput struct {
	Mode string `json:"Mode"`
}

func (h *Handler) handlePutCatalogDiscovery(
	_ context.Context, in *putCatalogDiscoveryInput,
) (*catalogDiscoveryOutput, error) {
	s, err := h.Backend.PutCatalogDiscovery(in.Mode)
	if err != nil {
		return nil, err
	}

	return toCatalogDiscoveryOutput(s), nil
}

type systemTableInput struct {
	SystemTableType string `json:"SystemTableType"`
}

type systemTableEncryptionWire struct {
	EncryptionType string `json:"EncryptionType"`
	KmsKeyArn      string `json:"KmsKeyArn,omitempty"`
}

type getSystemTableOutput struct {
	EncryptionConfiguration *systemTableEncryptionWire `json:"EncryptionConfiguration,omitempty"`
	AdditionalConfiguration map[string]string          `json:"AdditionalConfiguration,omitempty"`
	SystemTableType         string                     `json:"SystemTableType"`
	Status                  string                     `json:"Status"`
	StatusDetails           string                     `json:"StatusDetails,omitempty"`
	TableArn                string                     `json:"TableArn,omitempty"`
}

func (h *Handler) handleGetSystemTable(_ context.Context, in *systemTableInput) (*getSystemTableOutput, error) {
	s, err := h.Backend.GetSystemTable(in.SystemTableType)
	if err != nil {
		return nil, err
	}

	out := &getSystemTableOutput{
		AdditionalConfiguration: s.AdditionalConfiguration,
		SystemTableType:         s.SystemTableType,
		Status:                  s.Status,
		StatusDetails:           s.StatusDetails,
		TableArn:                s.TableArn,
	}
	if s.Encryption != nil {
		out.EncryptionConfiguration = &systemTableEncryptionWire{
			EncryptionType: s.Encryption.EncryptionType, KmsKeyArn: s.Encryption.KmsKeyArn,
		}
	}

	return out, nil
}

type updateSystemTableInput struct {
	EncryptionConfiguration *systemTableEncryptionWire `json:"EncryptionConfiguration"`
	AdditionalConfiguration map[string]string          `json:"AdditionalConfiguration"`
	SystemTableType         string                     `json:"SystemTableType"`
	Action                  string                     `json:"Action"`
}

func (h *Handler) handleUpdateSystemTable(_ context.Context, in *updateSystemTableInput) (*emptyGlueOutput, error) {
	var enc *SystemTableEncryption
	if in.EncryptionConfiguration != nil {
		enc = &SystemTableEncryption{
			EncryptionType: in.EncryptionConfiguration.EncryptionType,
			KmsKeyArn:      in.EncryptionConfiguration.KmsKeyArn,
		}
	}
	if err := h.Backend.UpdateSystemTable(in.SystemTableType, in.Action, enc, in.AdditionalConfiguration); err != nil {
		return nil, err
	}

	return &emptyGlueOutput{}, nil
}

type postLineageEventInput struct {
	Event string `json:"Event"`
}

func (h *Handler) handlePostLineageEvent(_ context.Context, in *postLineageEventInput) (*emptyGlueOutput, error) {
	if err := h.Backend.PostLineageEvent(in.Event); err != nil {
		return nil, err
	}

	return &emptyGlueOutput{}, nil
}

type getLineageNodeInput struct {
	Identifier string `json:"Identifier"`
}

type lineageNodeRef struct {
	ID string `json:"Id"`
}

type lineageFormWire struct {
	TypeName string `json:"TypeName"`
	Content  string `json:"Content"`
}

type getLineageNodeOutput struct {
	ID               string            `json:"Id"`
	TypeName         string            `json:"TypeName"`
	Name             string            `json:"Name,omitempty"`
	Description      string            `json:"Description,omitempty"`
	SourceIdentifier string            `json:"SourceIdentifier,omitempty"`
	UpstreamNodes    []lineageNodeRef  `json:"UpstreamNodes"`
	DownstreamNodes  []lineageNodeRef  `json:"DownstreamNodes"`
	FormsOutput      []lineageFormWire `json:"FormsOutput"`
	EventTimestamp   float64           `json:"EventTimestamp,omitempty"`
}

func lineageRefs(ids []string) []lineageNodeRef {
	out := make([]lineageNodeRef, 0, len(ids))
	for _, id := range ids {
		out = append(out, lineageNodeRef{ID: id})
	}

	return out
}

func (h *Handler) handleGetLineageNode(_ context.Context, in *getLineageNodeInput) (*getLineageNodeOutput, error) {
	n, err := h.Backend.GetLineageNode(in.Identifier)
	if err != nil {
		return nil, err
	}

	forms := make([]lineageFormWire, 0, len(n.Forms))
	for _, f := range n.Forms {
		forms = append(forms, lineageFormWire(f))
	}

	return &getLineageNodeOutput{
		ID:               n.ID,
		TypeName:         n.TypeName,
		Name:             n.Name,
		Description:      n.Description,
		SourceIdentifier: n.SourceIdentifier,
		UpstreamNodes:    lineageRefs(n.Upstream),
		DownstreamNodes:  lineageRefs(n.Downstream),
		FormsOutput:      forms,
		EventTimestamp:   n.EventTimestamp,
	}, nil
}
