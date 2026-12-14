package mgn

import (
	"context"
	"net/http"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

type remoteSourceActionWire struct {
	Tags                 map[string]string `json:"tags,omitempty"`
	TimeoutSeconds       *int32            `json:"timeoutSeconds,omitempty"`
	Arn                  string            `json:"arn"`
	Description          string            `json:"description,omitempty"`
	Name                 string            `json:"name"`
	OperatingSystem      string            `json:"operatingSystem,omitempty"`
	RemoteSourceActionID string            `json:"remoteSourceActionID"`
	SsmParameterName     string            `json:"ssmParameterName"`
}

func toRemoteSourceActionWire(a *RemoteSourceAction) remoteSourceActionWire {
	return remoteSourceActionWire{
		Tags: tagsClone(a.Tags), TimeoutSeconds: a.TimeoutSeconds, Arn: a.Arn, Description: a.Description,
		Name: a.Name, OperatingSystem: a.OperatingSystem, RemoteSourceActionID: a.ID,
		SsmParameterName: a.SsmParameterName,
	}
}

func epochOrNil(t time.Time) *float64 {
	if t.IsZero() {
		return nil
	}

	v := awstime.Epoch(t)

	return &v
}

type remoteSourceActionJobWire struct {
	Tags                    map[string]string `json:"tags,omitempty"`
	StartedAt               *float64          `json:"startedAt,omitempty"`
	EndedAt                 *float64          `json:"endedAt,omitempty"`
	Arn                     string            `json:"arn"`
	ConnectorArn            string            `json:"connectorArn"`
	RemoteSourceActionJobID string            `json:"remoteSourceActionJobID"`
	Status                  string            `json:"status"`
	StatusReason            string            `json:"statusReason,omitempty"`
	RemoteSourceActionArns  []string          `json:"remoteSourceActionArns"`
	SourceServerArns        []string          `json:"sourceServerArns"`
}

func toRSAJobWire(j *RemoteSourceActionJob) remoteSourceActionJobWire {
	return remoteSourceActionJobWire{
		Tags: tagsClone(j.Tags), StartedAt: epochOrNil(j.StartedAt), EndedAt: epochOrNil(j.EndedAt), Arn: j.Arn,
		ConnectorArn: j.ConnectorArn, RemoteSourceActionJobID: j.ID, Status: j.Status, StatusReason: j.StatusReason,
		RemoteSourceActionArns: j.ActionArns, SourceServerArns: j.ServerArns,
	}
}

type rsaInvocationWire struct {
	StartedAt              *float64 `json:"startedAt,omitempty"`
	EndedAt                *float64 `json:"endedAt,omitempty"`
	RemoteSourceActionArn  string   `json:"remoteSourceActionArn"`
	SourceServerArn        string   `json:"sourceServerArn"`
	SsmCommandInvocationID string   `json:"ssmCommandInvocationID"`
	Status                 string   `json:"status"`
}

type rsaInvocationResultWire struct {
	StartedAt               *float64 `json:"startedAt,omitempty"`
	EndedAt                 *float64 `json:"endedAt,omitempty"`
	ConnectorOwnerAccountID string   `json:"connectorOwnerAccountID"`
	RemoteSourceActionID    string   `json:"remoteSourceActionID"`
	Status                  string   `json:"status"`
}

type createRemoteSourceActionRequest struct {
	TimeoutSeconds   *int32            `json:"timeoutSeconds"`
	Tags             map[string]string `json:"tags"`
	AccountID        string            `json:"accountID"`
	Name             string            `json:"name"`
	SsmParameterName string            `json:"ssmParameterName"`
	Description      string            `json:"description"`
	OperatingSystem  string            `json:"operatingSystem"`
}

type updateRemoteSourceActionRequest struct {
	Name                 *string `json:"name"`
	Description          *string `json:"description"`
	OperatingSystem      *string `json:"operatingSystem"`
	SsmParameterName     *string `json:"ssmParameterName"`
	TimeoutSeconds       *int32  `json:"timeoutSeconds"`
	AccountID            string  `json:"accountID"`
	RemoteSourceActionID string  `json:"remoteSourceActionID"`
}

type deleteRemoteSourceActionRequest struct {
	AccountID            string `json:"accountID"`
	RemoteSourceActionID string `json:"remoteSourceActionID"`
}

type listRSARequest struct {
	Filters *struct {
		RemoteSourceActionIDs    []string `json:"remoteSourceActionIDs"`
		RemoteSourceActionJobIDs []string `json:"remoteSourceActionJobIDs"`
	} `json:"filters"`
	AccountID  string `json:"accountID"`
	NextToken  string `json:"nextToken"`
	MaxResults int32  `json:"maxResults"`
}

type startRemoteSourceActionJobRequest struct {
	Tags                   map[string]string `json:"tags"`
	AccountID              string            `json:"accountID"`
	ConnectorArn           string            `json:"connectorArn"`
	ClientToken            string            `json:"clientToken"`
	RemoteSourceActionArns []string          `json:"remoteSourceActionArns"`
	SourceServerArns       []string          `json:"sourceServerArns"`
}

type listRSAInvocationsRequest struct {
	Filters *struct {
		SourceServerArns       []string `json:"sourceServerArns"`
		RemoteSourceActionArns []string `json:"remoteSourceActionArns"`
		Statuses               []string `json:"statuses"`
	} `json:"filters"`
	AccountID               string `json:"accountID"`
	RemoteSourceActionJobID string `json:"remoteSourceActionJobID"`
	NextToken               string `json:"nextToken"`
	MaxResults              int32  `json:"maxResults"`
}

type listRSAInvocationResultsRequest struct {
	AccountID      string `json:"accountID"`
	SourceServerID string `json:"sourceServerID"`
	NextToken      string `json:"nextToken"`
	MaxResults     int32  `json:"maxResults"`
}

func (h *Handler) handleCreateRemoteSourceAction(_ context.Context, _ *http.Request, body []byte) ([]byte, error) {
	var req createRemoteSourceActionRequest
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	a, err := h.Backend.CreateRemoteSourceAction(CreateRemoteSourceActionInput(req))
	if err != nil {
		return nil, err
	}

	return marshalResponse(toRemoteSourceActionWire(a))
}

func (h *Handler) handleUpdateRemoteSourceAction(_ context.Context, _ *http.Request, body []byte) ([]byte, error) {
	var req updateRemoteSourceActionRequest
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	a, err := h.Backend.UpdateRemoteSourceAction(UpdateRemoteSourceActionInput{
		Name: req.Name, Description: req.Description, OperatingSystem: req.OperatingSystem,
		SsmParameterName: req.SsmParameterName, TimeoutSeconds: req.TimeoutSeconds,
		AccountID: req.AccountID, ID: req.RemoteSourceActionID,
	})
	if err != nil {
		return nil, err
	}

	return marshalResponse(toRemoteSourceActionWire(a))
}

func (h *Handler) handleDeleteRemoteSourceAction(_ context.Context, _ *http.Request, body []byte) ([]byte, error) {
	var req deleteRemoteSourceActionRequest
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	if err := h.Backend.DeleteRemoteSourceAction(req.AccountID, req.RemoteSourceActionID); err != nil {
		return nil, err
	}

	return []byte{}, nil
}

func (h *Handler) handleListRemoteSourceActions(_ context.Context, _ *http.Request, body []byte) ([]byte, error) {
	var req listRSARequest
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	var ids []string
	if req.Filters != nil {
		ids = req.Filters.RemoteSourceActionIDs
	}

	pg, err := h.Backend.ListRemoteSourceActions(req.AccountID, ids, req.NextToken, int(req.MaxResults))
	if err != nil {
		return nil, err
	}

	items := make([]remoteSourceActionWire, len(pg.Data))
	for i, a := range pg.Data {
		items[i] = toRemoteSourceActionWire(a)
	}

	return marshalResponse(struct {
		NextToken string                   `json:"nextToken,omitempty"`
		Items     []remoteSourceActionWire `json:"items"`
	}{pg.Next, items})
}

func (h *Handler) handleStartRemoteSourceActionJob(_ context.Context, _ *http.Request, body []byte) ([]byte, error) {
	var req startRemoteSourceActionJobRequest
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	j, err := h.Backend.StartRemoteSourceActionJob(StartRemoteSourceActionJobInput{
		Tags: req.Tags, AccountID: req.AccountID, ConnectorArn: req.ConnectorArn, ClientToken: req.ClientToken,
		ActionArns: req.RemoteSourceActionArns, ServerArns: req.SourceServerArns,
	})
	if err != nil {
		return nil, err
	}

	return marshalResponse(struct {
		Job remoteSourceActionJobWire `json:"remoteSourceActionJob"`
	}{toRSAJobWire(j)})
}

func (h *Handler) handleListRemoteSourceActionJobs(_ context.Context, _ *http.Request, body []byte) ([]byte, error) {
	var req listRSARequest
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	var ids []string
	if req.Filters != nil {
		ids = req.Filters.RemoteSourceActionJobIDs
	}

	pg, err := h.Backend.ListRemoteSourceActionJobs(req.AccountID, ids, req.NextToken, int(req.MaxResults))
	if err != nil {
		return nil, err
	}

	items := make([]remoteSourceActionJobWire, len(pg.Data))
	for i, j := range pg.Data {
		items[i] = toRSAJobWire(j)
	}

	return marshalResponse(struct {
		NextToken string                      `json:"nextToken,omitempty"`
		Items     []remoteSourceActionJobWire `json:"items"`
	}{pg.Next, items})
}

func (h *Handler) handleListRemoteSourceActionInvocations(
	_ context.Context, _ *http.Request, body []byte,
) ([]byte, error) {
	var req listRSAInvocationsRequest
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	var f RSAInvocationFilters
	if req.Filters != nil {
		f = RSAInvocationFilters{
			ActionArns: req.Filters.RemoteSourceActionArns, ServerArns: req.Filters.SourceServerArns,
			Statuses: req.Filters.Statuses,
		}
	}

	pg, err := h.Backend.ListRemoteSourceActionInvocations(
		req.AccountID, req.RemoteSourceActionJobID, f, req.NextToken, int(req.MaxResults))
	if err != nil {
		return nil, err
	}

	items := make([]rsaInvocationWire, len(pg.Data))
	for i, inv := range pg.Data {
		items[i] = rsaInvocationWire{
			StartedAt: epochOrNil(inv.StartedAt), EndedAt: epochOrNil(inv.EndedAt),
			RemoteSourceActionArn: inv.ActionArn, SourceServerArn: inv.ServerArn,
			SsmCommandInvocationID: inv.SsmCommandID, Status: inv.Status,
		}
	}

	return marshalResponse(struct {
		NextToken string              `json:"nextToken,omitempty"`
		Items     []rsaInvocationWire `json:"items"`
	}{pg.Next, items})
}

func (h *Handler) handleListRemoteSourceActionInvocationResults(
	_ context.Context, _ *http.Request, body []byte,
) ([]byte, error) {
	var req listRSAInvocationResultsRequest
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	pg, err := h.Backend.ListRemoteSourceActionInvocationResults(
		req.AccountID, req.SourceServerID, req.NextToken, int(req.MaxResults))
	if err != nil {
		return nil, err
	}

	items := make([]rsaInvocationResultWire, len(pg.Data))
	for i, r := range pg.Data {
		items[i] = rsaInvocationResultWire{
			StartedAt: epochOrNil(r.StartedAt), EndedAt: epochOrNil(r.EndedAt),
			ConnectorOwnerAccountID: r.ConnectorOwnerAccountID, RemoteSourceActionID: r.RemoteSourceActionID,
			Status: r.Status,
		}
	}

	return marshalResponse(struct {
		NextToken string                    `json:"nextToken,omitempty"`
		Items     []rsaInvocationResultWire `json:"items"`
	}{pg.Next, items})
}

type launchConfigurationDefaultsWire struct {
	SmallVolumeConfiguration *SourceServerVolumeConfiguration `json:"smallVolumeConfiguration,omitempty"`
	LargeVolumeConfiguration *SourceServerVolumeConfiguration `json:"largeVolumeConfiguration,omitempty"`
	SourceServerID           string                           `json:"sourceServerID"`
	SmallVolumeMaxSize       int64                            `json:"smallVolumeMaxSize"`
}

func toLaunchConfigurationDefaultsWire(d *LaunchConfigurationDefaults) launchConfigurationDefaultsWire {
	return launchConfigurationDefaultsWire{
		SmallVolumeConfiguration: d.SmallVolumeConfiguration, LargeVolumeConfiguration: d.LargeVolumeConfiguration,
		SourceServerID: d.SourceServerID, SmallVolumeMaxSize: d.SmallVolumeMaxSize,
	}
}

type launchConfigurationDefaultsRequest struct {
	SmallVolumeConfiguration *SourceServerVolumeConfiguration `json:"smallVolumeConfiguration"`
	LargeVolumeConfiguration *SourceServerVolumeConfiguration `json:"largeVolumeConfiguration"`
	SmallVolumeMaxSize       *int64                           `json:"smallVolumeMaxSize"`
	AccountID                string                           `json:"accountID"`
	SourceServerID           string                           `json:"sourceServerID"`
}

func (h *Handler) handleGetLaunchConfigurationDefaults(
	_ context.Context,
	_ *http.Request,
	body []byte,
) ([]byte, error) {
	var req launchConfigurationDefaultsRequest
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	d, err := h.Backend.GetLaunchConfigurationDefaults(req.AccountID, req.SourceServerID)
	if err != nil {
		return nil, err
	}

	return marshalResponse(toLaunchConfigurationDefaultsWire(d))
}

func (h *Handler) handleUpdateLaunchConfigurationDefaults(
	_ context.Context, _ *http.Request, body []byte,
) ([]byte, error) {
	var req launchConfigurationDefaultsRequest
	if err := decodeJSONBody(body, &req); err != nil {
		return nil, err
	}

	d, err := h.Backend.UpdateLaunchConfigurationDefaults(UpdateLaunchConfigurationDefaultsInput(req))
	if err != nil {
		return nil, err
	}

	return marshalResponse(toLaunchConfigurationDefaultsWire(d))
}
