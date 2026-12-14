package ecs

import (
	"context"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

type gatewayView struct {
	Configuration         GatewayConfiguration `json:"configuration"`
	Name                  string               `json:"name"`
	GatewayArn            string               `json:"gatewayArn"`
	InfrastructureRoleArn string               `json:"infrastructureRoleArn"`
	AccessType            string               `json:"accessType"`
	PropagateTags         string               `json:"propagateTags"`
	Status                string               `json:"status"`
	Tags                  []Tag                `json:"tags,omitempty"`
	CreatedAt             float64              `json:"createdAt"`
	UpdatedAt             float64              `json:"updatedAt"`
	DeletionProtection    bool                 `json:"deletionProtection"`
}

type gatewaySummaryView struct {
	GatewayArn string  `json:"gatewayArn"`
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	CreatedAt  float64 `json:"createdAt"`
}

type gatewayRefOutput struct {
	GatewayArn string `json:"gatewayArn"`
	Name       string `json:"name"`
	Status     string `json:"status"`
}

type gatewayAssociationView struct {
	ClusterArn string `json:"clusterArn"`
	GatewayArn string `json:"gatewayArn"`
	Status     string `json:"status"`
}

type gatewayRouteView struct {
	GatewayRouteArn          string `json:"gatewayRouteArn"`
	ServiceArn               string `json:"serviceArn"`
	ServiceContainerPortName string `json:"serviceContainerPortName"`
	Status                   string `json:"status"`
}

type gatewayRouteSummaryView struct {
	ClusterArn               string `json:"clusterArn"`
	GatewayArn               string `json:"gatewayArn"`
	GatewayRouteArn          string `json:"gatewayRouteArn"`
	ServiceArn               string `json:"serviceArn"`
	ServiceContainerPortName string `json:"serviceContainerPortName"`
	Status                   string `json:"status"`
}

func toGatewayView(g Gateway, tags []Tag) gatewayView {
	return gatewayView{
		Configuration:         g.Configuration,
		Name:                  g.Name,
		GatewayArn:            g.GatewayArn,
		InfrastructureRoleArn: g.InfrastructureRoleArn,
		AccessType:            g.AccessType,
		PropagateTags:         g.PropagateTags,
		Status:                g.Status,
		Tags:                  tags,
		CreatedAt:             awstime.Epoch(g.CreatedAt),
		UpdatedAt:             awstime.Epoch(g.UpdatedAt),
		DeletionProtection:    g.DeletionProtection,
	}
}

func toGatewayRefOutput(g *Gateway) *gatewayRefOutput {
	return &gatewayRefOutput{GatewayArn: g.GatewayArn, Name: g.Name, Status: g.Status}
}

func toGatewayAssociationView(a *GatewayClusterAssociation) *gatewayAssociationView {
	return &gatewayAssociationView{ClusterArn: a.ClusterArn, GatewayArn: a.GatewayArn, Status: a.Status}
}

type createGatewayRequest struct {
	DeletionProtection    *bool                `json:"deletionProtection"`
	Name                  string               `json:"name"`
	InfrastructureRoleArn string               `json:"infrastructureRoleArn"`
	ClientToken           string               `json:"clientToken"`
	PropagateTags         string               `json:"propagateTags"`
	Configuration         GatewayConfiguration `json:"configuration"`
	Tags                  []Tag                `json:"tags"`
}

func (h *Handler) handleCreateGateway(_ context.Context, in *createGatewayRequest) (*gatewayRefOutput, error) {
	g, err := h.Backend.CreateGateway(CreateGatewayInput{
		DeletionProtection:    in.DeletionProtection,
		Name:                  in.Name,
		InfrastructureRoleArn: in.InfrastructureRoleArn,
		ClientToken:           in.ClientToken,
		PropagateTags:         in.PropagateTags,
		Configuration:         in.Configuration,
		Tags:                  in.Tags,
	})
	if err != nil {
		return nil, err
	}

	return toGatewayRefOutput(g), nil
}

type updateGatewayRequest struct {
	Configuration         *GatewayUpdateConfiguration `json:"configuration"`
	DeletionProtection    *bool                       `json:"deletionProtection"`
	Gateway               string                      `json:"gateway"`
	InfrastructureRoleArn string                      `json:"infrastructureRoleArn"`
	PropagateTags         string                      `json:"propagateTags"`
}

func (h *Handler) handleUpdateGateway(_ context.Context, in *updateGatewayRequest) (*gatewayRefOutput, error) {
	g, err := h.Backend.UpdateGateway(UpdateGatewayInput{
		Configuration:         in.Configuration,
		DeletionProtection:    in.DeletionProtection,
		Gateway:               in.Gateway,
		InfrastructureRoleArn: in.InfrastructureRoleArn,
		PropagateTags:         in.PropagateTags,
	})
	if err != nil {
		return nil, err
	}

	return toGatewayRefOutput(g), nil
}

type gatewayRefRequest struct {
	Gateway string `json:"gateway"`
}

type describeGatewayOutput struct {
	Gateway gatewayView `json:"gateway"`
}

func (h *Handler) handleDescribeGateway(_ context.Context, in *gatewayRefRequest) (*describeGatewayOutput, error) {
	g, tags, err := h.Backend.DescribeGateway(in.Gateway)
	if err != nil {
		return nil, err
	}

	return &describeGatewayOutput{Gateway: toGatewayView(*g, tags)}, nil
}

func (h *Handler) handleDeleteGateway(_ context.Context, in *gatewayRefRequest) (*gatewayRefOutput, error) {
	g, err := h.Backend.DeleteGateway(in.Gateway)
	if err != nil {
		return nil, err
	}

	return toGatewayRefOutput(g), nil
}

type listGatewaysRequest struct {
	NextToken  string   `json:"nextToken"`
	Names      []string `json:"names"`
	Status     []string `json:"status"`
	MaxResults int      `json:"maxResults"`
}

type listGatewaysOutput struct {
	NextToken string               `json:"nextToken,omitempty"`
	Gateways  []gatewaySummaryView `json:"gateways"`
}

func (h *Handler) handleListGateways(_ context.Context, in *listGatewaysRequest) (*listGatewaysOutput, error) {
	gateways, next, err := h.Backend.ListGateways(in.Names, in.Status, in.MaxResults, in.NextToken)
	if err != nil {
		return nil, err
	}

	out := &listGatewaysOutput{NextToken: next, Gateways: make([]gatewaySummaryView, 0, len(gateways))}
	for _, g := range gateways {
		out.Gateways = append(out.Gateways, gatewaySummaryView{
			GatewayArn: g.GatewayArn, Name: g.Name, Status: g.Status, CreatedAt: awstime.Epoch(g.CreatedAt),
		})
	}

	return out, nil
}

type describeGatewayResourcesRequest struct {
	Gateway    string `json:"gateway"`
	NextToken  string `json:"nextToken"`
	MaxResults int    `json:"maxResults"`
}

type gatewayResourcesView struct {
	GatewayArn string                   `json:"gatewayArn"`
	Resources  gatewayInfrastructureSet `json:"resources"`
}

type gatewayInfrastructureSet struct {
	HostSharedAlb []struct{} `json:"hostSharedAlb"`
}

type describeGatewayResourcesOutput struct {
	NextToken        string               `json:"nextToken,omitempty"`
	GatewayResources gatewayResourcesView `json:"gatewayResources"`
}

func (h *Handler) handleDescribeGatewayResources(
	_ context.Context, in *describeGatewayResourcesRequest,
) (*describeGatewayResourcesOutput, error) {
	res, err := h.Backend.DescribeGatewayResources(in.Gateway, in.MaxResults, in.NextToken)
	if err != nil {
		return nil, err
	}

	return &describeGatewayResourcesOutput{
		NextToken: res.NextToken,
		GatewayResources: gatewayResourcesView{
			GatewayArn: res.GatewayArn,
			Resources:  gatewayInfrastructureSet{HostSharedAlb: []struct{}{}},
		},
	}, nil
}

type gatewayClusterRequest struct {
	Cluster string `json:"cluster"`
	Gateway string `json:"gateway"`
}

type gatewayAssociationOutput struct {
	ClusterArn string `json:"clusterArn"`
	GatewayArn string `json:"gatewayArn"`
	Status     string `json:"status"`
}

func (h *Handler) handleAssociateGatewayWithCluster(
	_ context.Context, in *gatewayClusterRequest,
) (*gatewayAssociationOutput, error) {
	a, err := h.Backend.AssociateGatewayWithCluster(in.Cluster, in.Gateway)
	if err != nil {
		return nil, err
	}

	return (*gatewayAssociationOutput)(toGatewayAssociationView(a)), nil
}

func (h *Handler) handleDisassociateGatewayFromCluster(
	_ context.Context, in *gatewayClusterRequest,
) (*gatewayAssociationOutput, error) {
	a, err := h.Backend.DisassociateGatewayFromCluster(in.Cluster, in.Gateway)
	if err != nil {
		return nil, err
	}

	return (*gatewayAssociationOutput)(toGatewayAssociationView(a)), nil
}

type listGatewayClusterAssociationsRequest struct {
	Cluster    string   `json:"cluster"`
	Gateway    string   `json:"gateway"`
	NextToken  string   `json:"nextToken"`
	Status     []string `json:"status"`
	MaxResults int      `json:"maxResults"`
}

type listGatewayClusterAssociationsOutput struct {
	NextToken                  string                   `json:"nextToken,omitempty"`
	GatewayClusterAssociations []gatewayAssociationView `json:"gatewayClusterAssociations"`
}

func (h *Handler) handleListGatewayClusterAssociations(
	_ context.Context, in *listGatewayClusterAssociationsRequest,
) (*listGatewayClusterAssociationsOutput, error) {
	assocs, next, err := h.Backend.ListGatewayClusterAssociations(
		GatewayFilter{Cluster: in.Cluster, Gateway: in.Gateway, Status: in.Status}, in.MaxResults, in.NextToken,
	)
	if err != nil {
		return nil, err
	}

	out := &listGatewayClusterAssociationsOutput{
		NextToken: next, GatewayClusterAssociations: make([]gatewayAssociationView, 0, len(assocs)),
	}
	for i := range assocs {
		out.GatewayClusterAssociations = append(out.GatewayClusterAssociations, *toGatewayAssociationView(&assocs[i]))
	}

	return out, nil
}

type listGatewayRoutesRequest struct {
	Cluster                  string   `json:"cluster"`
	Gateway                  string   `json:"gateway"`
	NextToken                string   `json:"nextToken"`
	Service                  string   `json:"service"`
	ServiceContainerPortName string   `json:"serviceContainerPortName"`
	Status                   []string `json:"status"`
	MaxResults               int      `json:"maxResults"`
}

type listGatewayRoutesOutput struct {
	NextToken     string                    `json:"nextToken,omitempty"`
	GatewayRoutes []gatewayRouteSummaryView `json:"gatewayRoutes"`
}

func (h *Handler) handleListGatewayRoutes(
	_ context.Context, in *listGatewayRoutesRequest,
) (*listGatewayRoutesOutput, error) {
	routes, next, err := h.Backend.ListGatewayRoutes(GatewayFilter{
		Cluster: in.Cluster, Gateway: in.Gateway, Service: in.Service,
		PortName: in.ServiceContainerPortName, Status: in.Status,
	}, in.MaxResults, in.NextToken)
	if err != nil {
		return nil, err
	}

	out := &listGatewayRoutesOutput{NextToken: next, GatewayRoutes: make([]gatewayRouteSummaryView, 0, len(routes))}
	for _, r := range routes {
		out.GatewayRoutes = append(out.GatewayRoutes, gatewayRouteSummaryView{
			ClusterArn: r.ClusterArn, GatewayArn: r.GatewayArn, GatewayRouteArn: r.GatewayRouteArn,
			ServiceArn: r.ServiceArn, ServiceContainerPortName: r.ServiceContainerPortName, Status: r.Status,
		})
	}

	return out, nil
}

type describeGatewayRouteRequest struct {
	GatewayRouteArn string `json:"gatewayRouteArn"`
}

type describeGatewayRouteOutput struct {
	GatewayRoute gatewayRouteView `json:"gatewayRoute"`
}

func (h *Handler) handleDescribeGatewayRoute(
	_ context.Context, in *describeGatewayRouteRequest,
) (*describeGatewayRouteOutput, error) {
	r, err := h.Backend.DescribeGatewayRoute(in.GatewayRouteArn)
	if err != nil {
		return nil, err
	}

	return &describeGatewayRouteOutput{GatewayRoute: gatewayRouteView{
		GatewayRouteArn: r.GatewayRouteArn, ServiceArn: r.ServiceArn,
		ServiceContainerPortName: r.ServiceContainerPortName, Status: r.Status,
	}}, nil
}
