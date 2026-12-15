package redshift

import (
	"encoding/json/v2"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

type slIamPrincipalWire struct {
	Arn              string `json:"arn"`
	ResolvedUniqueID string `json:"resolvedUniqueId,omitempty"`
}

type slPrincipalWire struct {
	Iam *slIamPrincipalWire `json:"iam,omitempty"`
}

type slRoleAssociationRequest struct {
	Principal *slPrincipalWire `json:"principal"`
	RoleType  string           `json:"roleType"`
	TargetArn string           `json:"targetArn"`
}

type slRoleAssociationResponse struct {
	Principal slPrincipalWire `json:"principal"`
	RoleType  string          `json:"roleType"`
	TargetArn string          `json:"targetArn"`
}

type slExpressParamWire struct {
	ParameterKey   string `json:"parameterKey"`
	ParameterValue string `json:"parameterValue"`
}

type slExpressS3PublishWire struct {
	S3TableGranularity string   `json:"s3TableGranularity,omitempty"`
	S3TableNamespace   string   `json:"s3TableNamespace,omitempty"`
	S3Tables           []string `json:"s3Tables,omitempty"`
	EnabledAll         bool     `json:"enabledAll"`
}

type slExpressLoggingWire struct {
	S3TablePublishStatus *slExpressS3PublishWire `json:"s3TablePublishStatus,omitempty"`
	LogExports           []string                `json:"logExports"`
}

type slExpressEndpointWire struct {
	Address string `json:"address"`
	Port    int    `json:"port"`
}

type slExpressConfigurationWire struct {
	LoggingConfiguration slExpressLoggingWire  `json:"loggingConfiguration"`
	Endpoint             slExpressEndpointWire `json:"endpoint"`
	DBName               string                `json:"dbName"`
	WorkgroupArn         string                `json:"workgroupArn"`
	WorkgroupName        string                `json:"workgroupName"`
	ConfigParameters     []slExpressParamWire  `json:"configParameters"`
	MaxCapacity          int32                 `json:"maxCapacity,omitempty"`
}

type slExpressLoggingRequest struct {
	LogExports         *[]string `json:"logExports"`
	LogDestinationType string    `json:"logDestinationType"`
	S3TableAction      string    `json:"s3TableAction"`
	S3TableGranularity string    `json:"s3TableGranularity"`
	S3TableKmsKeyID    string    `json:"s3TableKmsKeyId"`
	S3TableNames       []string  `json:"s3TableNames"`
}

func (h *ServerlessHandler) toExpressWire(v *ExpressView) map[string]any {
	logging := slExpressLoggingWire{LogExports: v.LogExports}
	if v.S3Published {
		logging.S3TablePublishStatus = &slExpressS3PublishWire{
			EnabledAll:         v.S3TablesAll,
			S3TableGranularity: v.S3TableGranularity,
			S3TableNamespace:   "express_default",
			S3Tables:           v.S3Tables,
		}
	}

	params := make([]slExpressParamWire, 0, len(v.Params))
	for _, p := range v.Params {
		params = append(params, slExpressParamWire{ParameterKey: p.Key, ParameterValue: p.Value})
	}

	return map[string]any{"expressConfiguration": slExpressConfigurationWire{
		LoggingConfiguration: logging,
		Endpoint:             slExpressEndpointWire{Address: h.Backend.ExpressEndpointAddress(), Port: expressPort},
		DBName:               expressDBName,
		WorkgroupArn:         v.WorkgroupArn,
		WorkgroupName:        expressWorkgroupName,
		ConfigParameters:     params,
		MaxCapacity:          v.MaxCapacity,
	}}
}

func principalArnOf(p *slPrincipalWire) string {
	if p == nil || p.Iam == nil {
		return ""
	}

	return p.Iam.Arn
}

func (h *ServerlessHandler) decodeRoleAssociation(c *echo.Context, body []byte) (*slRoleAssociationRequest, error) {
	var req slRoleAssociationRequest
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, slBadRequest(c, "invalid request body")
	}

	if principalArnOf(req.Principal) == "" || req.RoleType == "" || req.TargetArn == "" {
		return nil, slBadRequest(c, "principal, roleType and targetArn are required")
	}

	return &req, nil
}

func (h *ServerlessHandler) handleCreateRoleAssociation(c *echo.Context, body []byte) error {
	req, err := h.decodeRoleAssociation(c, body)
	if err != nil {
		return err
	}

	assoc, err := h.Backend.CreateRoleAssociation(req.TargetArn, req.RoleType, principalArnOf(req.Principal))
	if err != nil {
		return slHandleErr(c, err)
	}

	return c.JSON(http.StatusOK, slRoleAssociationResponse{
		Principal: slPrincipalWire{
			Iam: &slIamPrincipalWire{Arn: assoc.PrincipalArn, ResolvedUniqueID: assoc.ResolvedUniqueID},
		},
		RoleType:  assoc.RoleType,
		TargetArn: req.TargetArn,
	})
}

func (h *ServerlessHandler) handleDeleteRoleAssociation(c *echo.Context, body []byte) error {
	req, err := h.decodeRoleAssociation(c, body)
	if err != nil {
		return err
	}

	assoc, err := h.Backend.DeleteRoleAssociation(req.TargetArn, req.RoleType, principalArnOf(req.Principal))
	if err != nil {
		return slHandleErr(c, err)
	}

	iam := &slIamPrincipalWire{Arn: principalArnOf(req.Principal)}
	if assoc != nil {
		iam.ResolvedUniqueID = assoc.ResolvedUniqueID
	}

	return c.JSON(http.StatusOK, slRoleAssociationResponse{
		Principal: slPrincipalWire{Iam: iam}, RoleType: req.RoleType, TargetArn: req.TargetArn,
	})
}

func (h *ServerlessHandler) handleListRoleAssociations(c *echo.Context, body []byte) error {
	var req struct {
		TargetArn string `json:"targetArn"`
		RoleType  string `json:"roleType"`
	}
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return slBadRequest(c, "invalid request body")
	}

	if req.TargetArn == "" {
		return slBadRequest(c, "targetArn is required")
	}

	groups, err := h.Backend.ListRoleAssociations(req.TargetArn, req.RoleType)
	if err != nil {
		return slHandleErr(c, err)
	}

	type entry struct {
		RoleType   string            `json:"roleType"`
		Principals []slPrincipalWire `json:"principals"`
	}

	entries := make([]entry, 0, len(groups))

	for _, g := range groups {
		e := entry{RoleType: g.RoleType, Principals: make([]slPrincipalWire, 0, len(g.Principals))}
		for _, p := range g.Principals {
			e.Principals = append(e.Principals, slPrincipalWire{
				Iam: &slIamPrincipalWire{Arn: p.PrincipalArn, ResolvedUniqueID: p.ResolvedUniqueID},
			})
		}

		entries = append(entries, e)
	}

	return c.JSON(http.StatusOK, map[string]any{"roleAssociations": entries, "targetArn": req.TargetArn})
}

func (h *ServerlessHandler) handleGetExpressConfiguration(c *echo.Context, _ []byte) error {
	view := h.Backend.GetExpressConfiguration()

	return c.JSON(http.StatusOK, h.toExpressWire(&view))
}

func (h *ServerlessHandler) handleUpdateExpressConfiguration(c *echo.Context, body []byte) error {
	var req struct {
		MaxCapacity          *int32                   `json:"maxCapacity"`
		LoggingConfiguration *slExpressLoggingRequest `json:"loggingConfiguration"`
		ConfigParameters     *[]slExpressParamWire    `json:"configParameters"`
	}
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return slBadRequest(c, "invalid request body")
	}

	u := ExpressUpdate{MaxCapacity: req.MaxCapacity}

	if req.ConfigParameters != nil {
		u.HasParams = true
		for _, p := range *req.ConfigParameters {
			u.Params = append(u.Params, ExpressParam{Key: p.ParameterKey, Value: p.ParameterValue})
		}
	}

	if l := req.LoggingConfiguration; l != nil {
		u.Logging = &ExpressLoggingUpdate{
			LogDestinationType: l.LogDestinationType,
			S3TableAction:      l.S3TableAction,
			S3TableGranularity: l.S3TableGranularity,
			S3TableKmsKeyID:    l.S3TableKmsKeyID,
			S3TableNames:       l.S3TableNames,
			HasLogExports:      l.LogExports != nil,
		}
		if l.LogExports != nil {
			u.Logging.LogExports = *l.LogExports
		}
	}

	view, err := h.Backend.UpdateExpressConfiguration(u)
	if err != nil {
		return slHandleErr(c, err)
	}

	return c.JSON(http.StatusOK, h.toExpressWire(&view))
}
