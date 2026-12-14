package ecs

import "time"

const (
	gatewayStatusActive         = "ACTIVE"
	gatewayStatusUpdateProgress = "UPDATE_IN_PROGRESS"
	gatewayStatusUpdateComplete = "UPDATE_COMPLETE"
	gatewayStatusDeleted        = "DELETED"

	gatewayAssocActive         = "ACTIVE"
	gatewayAssocDisassociating = "DISASSOCIATING"

	gatewayRouteStatusActive = "ACTIVE"

	accessTypePublic  = "PUBLIC"
	accessTypePrivate = "PRIVATE"

	gatewaySchemeInternetFacing = "internet-facing"
	gatewaySchemeInternal       = "internal"

	gatewayPropagateTagsGateway = "GATEWAY"
	gatewayPropagateTagsNone    = "NONE"

	gatewayDefaultMaxAlbCount = 10
	gatewayDefaultPort        = 443
	gatewayDefaultProtocol    = "HTTPS"
	gatewayDefaultDesync      = "defensive"
	gatewayDefaultIPType      = "dualstack"

	gatewayMaxClusterAssociations = 5
	gatewayUpdateDelay            = time.Second
)

// GatewayS3Destination is the S3 target for a gateway's load balancer access logs.
type GatewayS3Destination struct {
	Bucket string `json:"bucket"`
	Prefix string `json:"prefix,omitempty"`
}

// GatewayAccessLogDestination is the destination union of GatewayAccessLogs.
type GatewayAccessLogDestination struct {
	S3 *GatewayS3Destination `json:"s3,omitempty"`
}

// GatewayAccessLogs configures access logging of a gateway's load balancers.
type GatewayAccessLogs struct {
	Destination *GatewayAccessLogDestination `json:"destination,omitempty"`
}

// GatewayNetworkConfiguration is the load balancer network configuration of a gateway.
type GatewayNetworkConfiguration struct {
	InboundSecurityGroup string   `json:"inboundSecurityGroup,omitempty"`
	IPAddressType        string   `json:"ipAddressType,omitempty"`
	Subnets              []string `json:"subnets,omitempty"`
}

// GatewayTestTrafficHeader is the header rule that identifies test traffic.
type GatewayTestTrafficHeader struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

// GatewayTestTrafficRules routes test traffic during progressive deployments.
type GatewayTestTrafficRules struct {
	Header *GatewayTestTrafficHeader `json:"header,omitempty"`
}

// GatewayAlbConfiguration is the hostSharedAlb gateway configuration.
type GatewayAlbConfiguration struct {
	AccessLogs           *GatewayAccessLogs           `json:"accessLogs,omitempty"`
	CurrentAlbCount      *int                         `json:"currentAlbCount,omitempty"`
	MaxAlbCount          *int                         `json:"maxAlbCount,omitempty"`
	NetworkConfiguration *GatewayNetworkConfiguration `json:"networkConfiguration,omitempty"`
	Port                 *int                         `json:"port,omitempty"`
	TestTrafficRules     *GatewayTestTrafficRules     `json:"testTrafficRules,omitempty"`
	HTTPDesync           string                       `json:"httpDesync,omitempty"`
	Protocol             string                       `json:"protocol,omitempty"`
	Scheme               string                       `json:"scheme,omitempty"`
	WebACLArn            string                       `json:"webACLArn,omitempty"`
}

// GatewayConfiguration is the configuration union of a gateway.
type GatewayConfiguration struct {
	HostSharedAlb *GatewayAlbConfiguration `json:"hostSharedAlb,omitempty"`
}

// GatewayUpdateNetworkConfiguration is the mutable part of the gateway network configuration.
type GatewayUpdateNetworkConfiguration struct {
	InboundSecurityGroup string `json:"inboundSecurityGroup,omitempty"`
}

// GatewayUpdateAlbConfiguration is the mutable part of the hostSharedAlb configuration.
type GatewayUpdateAlbConfiguration struct {
	AccessLogs           *GatewayAccessLogs                 `json:"accessLogs,omitempty"`
	MaxAlbCount          *int                               `json:"maxAlbCount,omitempty"`
	NetworkConfiguration *GatewayUpdateNetworkConfiguration `json:"networkConfiguration,omitempty"`
	TestTrafficRules     *GatewayTestTrafficRules           `json:"testTrafficRules,omitempty"`
	HTTPDesync           string                             `json:"httpDesync,omitempty"`
	WebACLArn            string                             `json:"webACLArn,omitempty"`
}

// GatewayUpdateConfiguration is the configuration union accepted by UpdateGateway.
type GatewayUpdateConfiguration struct {
	HostSharedAlb *GatewayUpdateAlbConfiguration `json:"hostSharedAlb,omitempty"`
}

// Gateway is an ECS ingress gateway.
type Gateway struct {
	CreatedAt             time.Time            `json:"createdAt"`
	UpdatedAt             time.Time            `json:"updatedAt"`
	SettleAt              time.Time            `json:"settleAt,omitzero"`
	Configuration         GatewayConfiguration `json:"configuration"`
	Name                  string               `json:"name"`
	GatewayArn            string               `json:"gatewayArn"`
	InfrastructureRoleArn string               `json:"infrastructureRoleArn"`
	AccessType            string               `json:"accessType"`
	PropagateTags         string               `json:"propagateTags"`
	Status                string               `json:"status"`
	ClientToken           string               `json:"clientToken,omitempty"`
	DeletionProtection    bool                 `json:"deletionProtection"`
}

// GatewayClusterAssociation links a gateway to a cluster.
type GatewayClusterAssociation struct {
	GatewayName string `json:"gatewayName"`
	GatewayArn  string `json:"gatewayArn"`
	ClusterName string `json:"clusterName"`
	ClusterArn  string `json:"clusterArn"`
	Status      string `json:"status"`
}

// GatewayRoute is the ingress route a gateway keeps for one service port.
type GatewayRoute struct {
	GatewayRouteArn          string `json:"gatewayRouteArn"`
	GatewayName              string `json:"gatewayName"`
	GatewayArn               string `json:"gatewayArn"`
	ClusterName              string `json:"clusterName"`
	ClusterArn               string `json:"clusterArn"`
	ServiceName              string `json:"serviceName"`
	ServiceArn               string `json:"serviceArn"`
	ServiceContainerPortName string `json:"serviceContainerPortName"`
	Status                   string `json:"status"`
}

// GatewayConnectorDeregistrationDelay is the target deregistration delay of a connector.
type GatewayConnectorDeregistrationDelay struct {
	TimeoutSeconds *int `json:"timeoutSeconds,omitempty"`
}

// GatewayConnectorFilters restricts the gateway ingress paths a connector applies to.
type GatewayConnectorFilters struct {
	AccessTypes []string `json:"accessTypes,omitempty"`
}

// GatewayConnectorHealthCheckMatcher holds the success codes of a connector health check.
type GatewayConnectorHealthCheckMatcher struct {
	GrpcCode string `json:"grpcCode,omitempty"`
	HTTPCode string `json:"httpCode,omitempty"`
}

// GatewayConnectorHealthCheck is the health check of a connector's targets.
type GatewayConnectorHealthCheck struct {
	HealthCheckIntervalSeconds *int                                `json:"healthCheckIntervalSeconds,omitempty"`
	HealthCheckPort            *int                                `json:"healthCheckPort,omitempty"`
	HealthCheckTimeoutSeconds  *int                                `json:"healthCheckTimeoutSeconds,omitempty"`
	HealthyThresholdCount      *int                                `json:"healthyThresholdCount,omitempty"`
	UnhealthyThresholdCount    *int                                `json:"unhealthyThresholdCount,omitempty"`
	Matcher                    *GatewayConnectorHealthCheckMatcher `json:"matcher,omitempty"`
	HealthCheckPath            string                              `json:"healthCheckPath,omitempty"`
	HealthCheckProtocol        string                              `json:"healthCheckProtocol,omitempty"`
}

// GatewayConnector attaches a service port to a gateway ingress path.
type GatewayConnector struct {
	DeregistrationDelay *GatewayConnectorDeregistrationDelay `json:"deregistrationDelay,omitempty"`
	Filters             *GatewayConnectorFilters             `json:"filters,omitempty"`
	HealthCheck         *GatewayConnectorHealthCheck         `json:"healthCheck,omitempty"`
	PortName            string                               `json:"portName"`
}
