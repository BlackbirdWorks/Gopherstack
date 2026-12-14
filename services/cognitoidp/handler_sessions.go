package cognitoidp

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

type tokenSessionConfigWire struct {
	MaxPerUser int32 `json:"MaxPerUser"`
}

type ssoSessionConfigWire struct {
	MaxValidityMinutes int32 `json:"MaxValidityMinutes"`
}

type getUserPoolSessionConfigurationInput struct {
	UserPoolID string `json:"UserPoolId"`
}

type userPoolSessionConfigurationOutput struct {
	TokenSession        *tokenSessionConfigWire `json:"TokenSession,omitempty"`
	UserPoolID          string                  `json:"UserPoolId,omitempty"`
	UserSessionTracking string                  `json:"UserSessionTracking,omitempty"`
}

type setUserPoolSessionConfigurationInput struct {
	UserPoolID          string                 `json:"UserPoolId"`
	UserSessionTracking string                 `json:"UserSessionTracking"`
	TokenSession        tokenSessionConfigWire `json:"TokenSession"`
}

type getUserPoolClientSessionConfigurationInput struct {
	ClientID   string `json:"ClientId"`
	UserPoolID string `json:"UserPoolId"`
}

type userPoolClientSessionConfigurationOutput struct {
	SSOSession *ssoSessionConfigWire `json:"SSOSession,omitempty"`
	ClientID   string                `json:"ClientId,omitempty"`
	UserPoolID string                `json:"UserPoolId,omitempty"`
}

type setUserPoolClientSessionConfigurationInput struct {
	ClientID   string               `json:"ClientId"`
	UserPoolID string               `json:"UserPoolId"`
	SSOSession ssoSessionConfigWire `json:"SSOSession"`
}

type sessionDescriptionWire struct {
	ClientID         string  `json:"ClientId,omitempty"`
	SessionID        string  `json:"SessionId,omitempty"`
	SessionType      string  `json:"SessionType,omitempty"`
	CreateDate       float64 `json:"CreateDate"`
	LastActiveDate   float64 `json:"LastActiveDate"`
	IsCurrentSession bool    `json:"IsCurrentSession"`
}

type adminListUserSessionsInput struct {
	UserPoolID string `json:"UserPoolId"`
	Username   string `json:"Username"`
	NextToken  string `json:"NextToken,omitempty"`
}

type listUserSessionsInput struct {
	AccessToken string `json:"AccessToken"`
	NextToken   string `json:"NextToken,omitempty"`
}

type listUserSessionsOutput struct {
	NextToken string                   `json:"NextToken,omitempty"`
	Sessions  []sessionDescriptionWire `json:"Sessions"`
}

type adminRevokeUserSessionInput struct {
	UserPoolID               string `json:"UserPoolId"`
	Username                 string `json:"Username"`
	SessionID                string `json:"SessionId"`
	RevokeAssociatedSessions string `json:"RevokeAssociatedSessions,omitempty"`
}

type revokeUserSessionInput struct {
	AccessToken              string `json:"AccessToken"`
	SessionID                string `json:"SessionId"`
	RevokeAssociatedSessions string `json:"RevokeAssociatedSessions,omitempty"`
}

type emptySessionOutput struct{}

func toUserPoolSessionConfigurationOutput(c UserPoolSessionConfig) *userPoolSessionConfigurationOutput {
	return &userPoolSessionConfigurationOutput{
		TokenSession:        &tokenSessionConfigWire{MaxPerUser: c.MaxPerUser},
		UserPoolID:          c.UserPoolID,
		UserSessionTracking: c.UserSessionTracking,
	}
}

func toClientSessionConfigurationOutput(c ClientSessionConfig) *userPoolClientSessionConfigurationOutput {
	return &userPoolClientSessionConfigurationOutput{
		SSOSession: &ssoSessionConfigWire{MaxValidityMinutes: c.MaxValidityMinutes},
		ClientID:   c.ClientID,
		UserPoolID: c.UserPoolID,
	}
}

func toSessionDescriptionWires(views []SessionView) []sessionDescriptionWire {
	out := make([]sessionDescriptionWire, len(views))
	for i, v := range views {
		out[i] = sessionDescriptionWire{
			ClientID:         v.ClientID,
			SessionID:        v.SessionID,
			SessionType:      sessionTypeToken,
			CreateDate:       awstime.Epoch(v.CreatedAt),
			LastActiveDate:   awstime.Epoch(v.LastActiveAt),
			IsCurrentSession: v.IsCurrentSession,
		}
	}

	return out
}

func (h *Handler) handleGetUserPoolSessionConfiguration(
	_ context.Context, in *getUserPoolSessionConfigurationInput,
) (*userPoolSessionConfigurationOutput, error) {
	c, err := h.Backend.GetUserPoolSessionConfiguration(in.UserPoolID)
	if err != nil {
		return nil, err
	}

	return toUserPoolSessionConfigurationOutput(c), nil
}

func (h *Handler) handleSetUserPoolSessionConfiguration(
	_ context.Context, in *setUserPoolSessionConfigurationInput,
) (*userPoolSessionConfigurationOutput, error) {
	c, err := h.Backend.SetUserPoolSessionConfiguration(
		in.UserPoolID,
		in.UserSessionTracking,
		in.TokenSession.MaxPerUser,
	)
	if err != nil {
		return nil, err
	}

	return toUserPoolSessionConfigurationOutput(c), nil
}

func (h *Handler) handleGetUserPoolClientSessionConfiguration(
	_ context.Context, in *getUserPoolClientSessionConfigurationInput,
) (*userPoolClientSessionConfigurationOutput, error) {
	c, err := h.Backend.GetUserPoolClientSessionConfiguration(in.UserPoolID, in.ClientID)
	if err != nil {
		return nil, err
	}

	return toClientSessionConfigurationOutput(c), nil
}

func (h *Handler) handleSetUserPoolClientSessionConfiguration(
	_ context.Context, in *setUserPoolClientSessionConfigurationInput,
) (*userPoolClientSessionConfigurationOutput, error) {
	c, err := h.Backend.SetUserPoolClientSessionConfiguration(
		in.UserPoolID,
		in.ClientID,
		in.SSOSession.MaxValidityMinutes,
	)
	if err != nil {
		return nil, err
	}

	return toClientSessionConfigurationOutput(c), nil
}

func (h *Handler) handleAdminListUserSessions(
	_ context.Context, in *adminListUserSessionsInput,
) (*listUserSessionsOutput, error) {
	views, err := h.Backend.AdminListUserSessions(in.UserPoolID, in.Username)
	if err != nil {
		return nil, err
	}

	return &listUserSessionsOutput{Sessions: toSessionDescriptionWires(views)}, nil
}

func (h *Handler) handleListUserSessions(
	_ context.Context, in *listUserSessionsInput,
) (*listUserSessionsOutput, error) {
	views, err := h.Backend.ListUserSessions(in.AccessToken)
	if err != nil {
		return nil, err
	}

	return &listUserSessionsOutput{Sessions: toSessionDescriptionWires(views)}, nil
}

func (h *Handler) handleAdminRevokeUserSession(
	_ context.Context, in *adminRevokeUserSessionInput,
) (*emptySessionOutput, error) {
	if err := h.Backend.AdminRevokeUserSession(
		in.UserPoolID, in.Username, in.SessionID, in.RevokeAssociatedSessions); err != nil {
		return nil, err
	}

	return &emptySessionOutput{}, nil
}

func (h *Handler) handleRevokeUserSession(_ context.Context, in *revokeUserSessionInput) (*emptySessionOutput, error) {
	if err := h.Backend.RevokeUserSession(in.AccessToken, in.SessionID, in.RevokeAssociatedSessions); err != nil {
		return nil, err
	}

	return &emptySessionOutput{}, nil
}

func (h *Handler) sessionOps() map[string]service.JSONOpFunc {
	return map[string]service.JSONOpFunc{
		"GetUserPoolSessionConfiguration":       service.WrapOp(h.handleGetUserPoolSessionConfiguration),
		"SetUserPoolSessionConfiguration":       service.WrapOp(h.handleSetUserPoolSessionConfiguration),
		"GetUserPoolClientSessionConfiguration": service.WrapOp(h.handleGetUserPoolClientSessionConfiguration),
		"SetUserPoolClientSessionConfiguration": service.WrapOp(h.handleSetUserPoolClientSessionConfiguration),
		"AdminListUserSessions":                 service.WrapOp(h.handleAdminListUserSessions),
		"ListUserSessions":                      service.WrapOp(h.handleListUserSessions),
		"AdminRevokeUserSession":                service.WrapOp(h.handleAdminRevokeUserSession),
		"RevokeUserSession":                     service.WrapOp(h.handleRevokeUserSession),
	}
}
