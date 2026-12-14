package ecs

import (
	"encoding/json/v2"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

// ---- Load balancer, logging, secrets, and volume models ----

// LoadBalancer wires ECS tasks to ALB/NLB target groups.
type LoadBalancer struct {
	TargetGroupArn   string `json:"targetGroupArn,omitempty"`
	LoadBalancerName string `json:"loadBalancerName,omitempty"`
	ContainerName    string `json:"containerName,omitempty"`
	ContainerPort    int    `json:"containerPort,omitempty"`
}

const (
	deploymentControllerRolling    = "ROLLING"
	deploymentControllerExternal   = "EXTERNAL"
	deploymentControllerCodeDeploy = "CODE_DEPLOY"
)

// DeploymentController specifies the deployment controller type for a service.
type DeploymentController struct {
	Type string `json:"type"`
}

// LogConfiguration specifies the logging driver and options for a container.
type LogConfiguration struct {
	LogDriver     string            `json:"logDriver"`
	Options       map[string]string `json:"options,omitempty"`
	SecretOptions []SecretOption    `json:"secretOptions,omitempty"`
}

// SecretOption is a secret key/value pair for log driver authentication.
type SecretOption struct {
	Name      string `json:"name"`
	ValueFrom string `json:"valueFrom"`
}

// FirelensConfiguration specifies FireLens routing for container logs.
type FirelensConfiguration struct {
	Options map[string]string `json:"options,omitempty"`
	Type    string            `json:"type"`
}

// SecretReference resolves a SecretsManager ARN or SSM path into an env var.
type SecretReference struct {
	Name      string `json:"name"`
	ValueFrom string `json:"valueFrom"`
}

// EFSVolumeConfiguration holds EFS-specific volume options.
type EFSVolumeConfiguration struct {
	AuthorizationConfig *EFSAuthorizationConfig `json:"authorizationConfig,omitempty"`
	FileSystemID        string                  `json:"fileSystemId"`
	RootDirectory       string                  `json:"rootDirectory,omitempty"`
	TransitEncryption   string                  `json:"transitEncryption,omitempty"`
}

// EFSAuthorizationConfig holds EFS authorization settings.
type EFSAuthorizationConfig struct {
	AccessPointID string `json:"accessPointId,omitempty"`
	IAM           string `json:"iam,omitempty"`
}

// HostVolumeProperties holds host-bind volume path.
type HostVolumeProperties struct {
	SourcePath string `json:"sourcePath,omitempty"`
}

// Volume defines a storage volume for a task definition.
type Volume struct {
	Host                   *HostVolumeProperties   `json:"host,omitempty"`
	DockerVolumeConfig     *DockerVolumeConfig     `json:"dockerVolumeConfiguration,omitempty"`
	EFSVolumeConfiguration *EFSVolumeConfiguration `json:"efsVolumeConfiguration,omitempty"`
	Name                   string                  `json:"name"`
	ConfiguredAtLaunch     bool                    `json:"configuredAtLaunch,omitempty"`
}

// DockerVolumeConfig is a Docker-managed volume (types.DockerVolumeConfiguration).
type DockerVolumeConfig struct {
	Autoprovision *bool             `json:"autoprovision,omitempty"`
	DriverOpts    map[string]string `json:"driverOpts,omitempty"`
	Labels        map[string]string `json:"labels,omitempty"`
	Driver        string            `json:"driver,omitempty"`
	Scope         string            `json:"scope,omitempty"`
}

// MountPoint maps a volume into a container.
type MountPoint struct {
	SourceVolume  string `json:"sourceVolume,omitempty"`
	ContainerPath string `json:"containerPath,omitempty"`
	ReadOnly      bool   `json:"readOnly,omitempty"`
}

// VolumeFrom specifies a container whose volumes to mount.
type VolumeFrom struct {
	SourceContainer string `json:"sourceContainer,omitempty"`
	ReadOnly        bool   `json:"readOnly,omitempty"`
}

const (
	assignPublicIPEnabled  = "ENABLED"
	assignPublicIPDisabled = "DISABLED"
)

// AwsvpcConfiguration holds awsvpc mode network settings.
type AwsvpcConfiguration struct {
	AssignPublicIP string   `json:"assignPublicIp,omitempty"`
	Subnets        []string `json:"subnets"`
	SecurityGroups []string `json:"securityGroups,omitempty"`
}

// NetworkConfiguration holds the network settings for a task or service.
type NetworkConfiguration struct {
	AwsvpcConfiguration *AwsvpcConfiguration `json:"awsvpcConfiguration,omitempty"`
}

// HealthCheck configures the container health check.
type HealthCheck struct {
	Command     []string `json:"command"`
	Interval    int      `json:"interval,omitempty"`
	Timeout     int      `json:"timeout,omitempty"`
	Retries     int      `json:"retries,omitempty"`
	StartPeriod int      `json:"startPeriod,omitempty"`
}

// RepositoryCredentials references a SecretsManager secret for private registry pulls.
type RepositoryCredentials struct {
	CredentialsParameter string `json:"credentialsParameter"`
}

// ServiceRegistry wires tasks into a CloudMap namespace for service discovery.
type ServiceRegistry struct {
	RegistryArn   string `json:"registryArn,omitempty"`
	ContainerName string `json:"containerName,omitempty"`
	Port          int    `json:"port,omitempty"`
	ContainerPort int    `json:"containerPort,omitempty"`
}

// ---- Container runtime and deployment models ----

// NetworkInterface holds the network interface details for a running container.
type NetworkInterface struct {
	AttachmentID       string `json:"attachmentId,omitempty"`
	PrivateIpv4Address string `json:"privateIpv4Address,omitempty"`
	Ipv6Address        string `json:"ipv6Address,omitempty"`
}

// NetworkBinding maps a container port to a host port. Field names verified
// against ecs@v1.96.0 deserializers.go's awsAwsjson11_deserializeDocumentNetworkBinding
// (bindIP, containerPort, containerPortRange, hostPort, hostPortRange, protocol).
type NetworkBinding struct {
	BindIP             string `json:"bindIP,omitempty"`
	Protocol           string `json:"protocol,omitempty"`
	ContainerPortRange string `json:"containerPortRange,omitempty"`
	HostPortRange      string `json:"hostPortRange,omitempty"`
	ContainerPort      int    `json:"containerPort,omitempty"`
	HostPort           int    `json:"hostPort,omitempty"`
}

// Container holds the runtime status of a single container within a task.
type Container struct {
	ContainerArn      string             `json:"containerArn,omitempty"`
	TaskArn           string             `json:"taskArn,omitempty"`
	Name              string             `json:"name"`
	Image             string             `json:"image,omitempty"`
	ImageDigest       string             `json:"imageDigest,omitempty"`
	RuntimeID         string             `json:"runtimeId,omitempty"`
	LastStatus        string             `json:"lastStatus"`
	HealthStatus      string             `json:"healthStatus,omitempty"`
	CPU               string             `json:"cpu,omitempty"`
	Memory            string             `json:"memory,omitempty"`
	MemoryReservation string             `json:"memoryReservation,omitempty"`
	Reason            string             `json:"reason,omitempty"`
	ExitCode          *int               `json:"exitCode,omitempty"`
	NetworkInterfaces []NetworkInterface `json:"networkInterfaces,omitempty"`
	NetworkBindings   []NetworkBinding   `json:"networkBindings,omitempty"`
}

// Deployment represents an active or completed deployment on an ECS service.
type Deployment struct {
	CreatedAt            *float64              `json:"createdAt,omitempty"`
	UpdatedAt            *float64              `json:"updatedAt,omitempty"`
	ID                   string                `json:"id"`
	Status               string                `json:"status"`
	TaskDefinition       string                `json:"taskDefinition"`
	LaunchType           string                `json:"launchType,omitempty"`
	PlatformVersion      string                `json:"platformVersion,omitempty"`
	RolloutState         string                `json:"rolloutState,omitempty"`
	RolloutStateReason   string                `json:"rolloutStateReason,omitempty"`
	ServiceRevisionArn   string                `json:"serviceRevisionArn,omitempty"`
	VolumeConfigurations []VolumeConfiguration `json:"volumeConfigurations,omitempty"`
	DesiredCount         int                   `json:"desiredCount"`
	PendingCount         int                   `json:"pendingCount"`
	RunningCount         int                   `json:"runningCount"`
	FailedTasks          int                   `json:"failedTasks"`

	completionEmitted bool
}

// ServiceRevision describes the workload configuration captured by a single
// deployment of an ECS service, as returned by DescribeServiceRevisions.
type ServiceRevision struct {
	CreatedAt                   *float64                       `json:"createdAt,omitempty"`
	NetworkConfiguration        *NetworkConfiguration          `json:"networkConfiguration,omitempty"`
	ServiceConnectConfiguration *ServiceConnectConfiguration   `json:"serviceConnectConfiguration,omitempty"`
	Monitoring                  *MonitoringConfiguration       `json:"monitoring,omitempty"`
	ClusterArn                  string                         `json:"clusterArn,omitempty"`
	LaunchType                  string                         `json:"launchType,omitempty"`
	PlatformVersion             string                         `json:"platformVersion,omitempty"`
	ServiceArn                  string                         `json:"serviceArn,omitempty"`
	ServiceRevisionArn          string                         `json:"serviceRevisionArn,omitempty"`
	TaskDefinition              string                         `json:"taskDefinition,omitempty"`
	CapacityProviderStrategy    []CapacityProviderStrategyItem `json:"capacityProviderStrategy,omitempty"`
	LoadBalancers               []LoadBalancer                 `json:"loadBalancers,omitempty"`
	ServiceRegistries           []ServiceRegistry              `json:"serviceRegistries,omitempty"`
	GatewayConnectors           []GatewayConnector             `json:"gatewayConnectors,omitempty"`
}

// ---- Capacity provider strategy and cluster setting models ----

// CapacityProviderStrategyItem represents a single item in a default capacity provider strategy.
type CapacityProviderStrategyItem struct {
	CapacityProvider string `json:"capacityProvider"`
	Base             int    `json:"base,omitempty"`
	Weight           int    `json:"weight,omitempty"`
}

// ClusterSetting represents a single cluster setting name/value pair.
type ClusterSetting struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// TaskProtection represents the protection state for a task.
type TaskProtection struct {
	ExpirationDate    *time.Time `json:"expirationDate,omitempty"`
	TaskArn           string     `json:"taskArn"`
	ProtectionEnabled bool       `json:"protectionEnabled"`
}

// UpdateExpressGatewayServiceInput holds input for UpdateExpressGatewayService.
// Mirrors the real UpdateExpressGatewayServiceInput shape: most fields describe
// the next service-revision configuration (CPU/Memory/HealthCheckPath/
// NetworkConfiguration/PrimaryContainer/ScalingTarget/TaskDefinitionArn/
// TaskRoleArn/ExecutionRoleArn), while InfrastructureRoleArn is the only field
// that mutates the service itself rather than spawning a new revision.
type UpdateExpressGatewayServiceInput struct {
	NetworkConfiguration  *ExpressGatewayServiceNetworkConfiguration
	PrimaryContainer      *ExpressGatewayContainer
	ScalingTarget         *ExpressGatewayScalingTarget
	CPU                   *string
	Memory                *string
	HealthCheckPath       *string
	ExecutionRoleArn      *string
	TaskDefinitionArn     *string
	TaskRoleArn           *string
	ServiceArn            string
	InfrastructureRoleArn string
}

// ---- Fargate/inference resource models ----

// RuntimePlatform specifies the CPU architecture and OS family for a task definition.
type RuntimePlatform struct {
	CPUArchitecture       string `json:"cpuArchitecture,omitempty"`
	OperatingSystemFamily string `json:"operatingSystemFamily,omitempty"`
}

// EphemeralStorage specifies the amount of ephemeral storage for a Fargate task.
type EphemeralStorage struct {
	SizeInGiB int `json:"sizeInGiB"`
}

// ProxyConfiguration is the App Mesh proxy configuration of a task definition.
type ProxyConfiguration struct {
	ContainerName string         `json:"containerName"`
	Type          string         `json:"type,omitempty"`
	Properties    []KeyValuePair `json:"properties,omitempty"`
}

// InferenceAccelerator specifies an Elastic Inference accelerator for a task definition.
type InferenceAccelerator struct {
	DeviceName string `json:"deviceName"`
	DeviceType string `json:"deviceType"`
}

// ResourceRequirement specifies a GPU or InferenceAccelerator requirement for a container.
type ResourceRequirement struct {
	Type  string `json:"type"`  // GPU or InferenceAccelerator
	Value string `json:"value"` // quantity (e.g. "1")
}

// EnvironmentFile specifies an S3 ARN containing environment variables for a container.
type EnvironmentFile struct {
	Type  string `json:"type"`  // always "s3"
	Value string `json:"value"` // S3 ARN
}

// DeploymentAlarms configures CloudWatch alarm-based rollback for a service deployment.
type DeploymentAlarms struct {
	AlarmNames []string `json:"alarmNames"`
	Enable     bool     `json:"enable"`
	Rollback   bool     `json:"rollback"`
}

// ---- Cluster/capacity-provider/task update input models ----

// UpdateClusterInput holds input for UpdateCluster. Note this does not
// include CapacityProviders/DefaultCapacityProviderStrategy: the real
// UpdateClusterRequest has no such fields (only cluster, settings,
// configuration, serviceConnectDefaults) -- capacity-provider association is
// exclusively managed by the separate PutClusterCapacityProviders operation.
// configuration is still not modeled by this backend.
type UpdateClusterInput struct {
	ServiceConnectDefaults *ClusterServiceConnectDefaults
	Configuration          *ClusterConfiguration
	Cluster                string
	Settings               []ClusterSetting
}

// UpdateCapacityProviderInput holds input for UpdateCapacityProvider. Note
// this has no Status or Tags: the real UpdateCapacityProviderRequest only
// has name, cluster, autoScalingGroupProvider, and managedInstancesProvider.
type UpdateCapacityProviderInput struct {
	AutoScalingGroupProvider *AutoScalingGroupProviderUpdate
	Name                     string
}

// StartTaskInput holds input for StartTask (place a task on a specific container instance).
type StartTaskInput struct {
	Overrides            *TaskOverride
	NetworkConfiguration *NetworkConfiguration
	Cluster              string
	TaskDefinition       string
	Group                string
	StartedBy            string
	PropagateTags        string
	ContainerInstances   []string
	Tags                 []Tag
	EnableExecuteCommand bool
	EnableECSManagedTags bool
}

// ---- Tag, capacity provider, account setting, and attribute models ----

// Tag is a key/value metadata pair.
type Tag struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ManagedScaling configures managed scaling for an ASG-backed capacity provider.
type ManagedScaling struct {
	Status                    string `json:"status,omitempty"`
	TargetCapacityPercent     int    `json:"targetCapacity,omitempty"`
	MinimumScalingStepSize    int    `json:"minimumScalingStepSize,omitempty"`
	MaximumScalingStepSize    int    `json:"maximumScalingStepSize,omitempty"`
	InstanceWarmupPeriod      int    `json:"instanceWarmupPeriod,omitempty"`
	TargetCapacityUtilization int    `json:"targetCapacityUtilization,omitempty"`
}

// AutoScalingGroupProvider configures an ASG-backed capacity provider.
type AutoScalingGroupProvider struct {
	AutoScalingGroupArn          string          `json:"autoScalingGroupArn"`
	ManagedScaling               *ManagedScaling `json:"managedScaling,omitempty"`
	ManagedTerminationProtection string          `json:"managedTerminationProtection,omitempty"`
	ManagedDraining              string          `json:"managedDraining,omitempty"`
}

// AutoScalingGroupProviderUpdate holds the mutable subset of
// AutoScalingGroupProvider that UpdateCapacityProvider can change. Unlike
// AutoScalingGroupProvider (used at creation time), it has no
// AutoScalingGroupArn: the ASG a capacity provider wraps cannot be swapped
// after creation, matching the real UpdateCapacityProviderRequest's
// AutoScalingGroupProviderUpdate shape.
type AutoScalingGroupProviderUpdate struct {
	ManagedScaling               *ManagedScaling
	ManagedTerminationProtection string
	ManagedDraining              string
}

// CapacityProvider represents an ECS capacity provider.
type CapacityProvider struct {
	CreatedAt                time.Time                 `json:"createdAt"`
	CapacityProviderArn      string                    `json:"capacityProviderArn"`
	Name                     string                    `json:"name"`
	Status                   string                    `json:"status"`
	UpdateStatus             string                    `json:"updateStatus,omitempty"`
	UpdateStatusReason       string                    `json:"updateStatusReason,omitempty"`
	AutoScalingGroupProvider *AutoScalingGroupProvider `json:"autoScalingGroupProvider,omitempty"`
	Tags                     []Tag                     `json:"tags,omitempty"`
}

// AccountSetting represents an ECS account setting for a principal.
type AccountSetting struct {
	Name         string `json:"name"`
	Value        string `json:"value"`
	PrincipalArn string `json:"principalArn,omitempty"`
}

// Attribute represents a custom ECS resource attribute.
type Attribute struct {
	Name       string `json:"name"`
	Value      string `json:"value,omitempty"`
	TargetID   string `json:"targetId,omitempty"`
	TargetType string `json:"targetType,omitempty"`
}

// ServiceDeployment represents an ECS service deployment.
type ServiceDeployment struct {
	Alarms                   *ServiceDeploymentAlarms `json:"alarms,omitempty"`
	circuitBreaker           *ServiceDeploymentCircuitBreaker
	StartedAt                *time.Time                 `json:"startedAt,omitempty"`
	StoppedAt                *time.Time                 `json:"stoppedAt,omitempty"`
	FinishedAt               *time.Time                 `json:"finishedAt,omitempty"`
	Rollback                 *ServiceDeploymentRollback `json:"rollback,omitempty"`
	UpdatedAt                *time.Time                 `json:"updatedAt,omitempty"`
	deploymentConfiguration  *DeploymentConfiguration
	CreatedAt                *time.Time `json:"createdAt,omitempty"`
	BakeStartedAt            *time.Time `json:"bakeStartedAt,omitempty"`
	targetRevision           *ServiceRevisionSummary
	ClusterArn               string `json:"clusterArn"`
	Status                   string `json:"status"`
	StatusReason             string `json:"statusReason,omitempty"`
	TargetServiceRevisionArn string `json:"targetServiceRevisionArn,omitempty"`
	LifecycleStage           string `json:"lifecycleStage,omitempty"`
	ServiceArn               string `json:"serviceArn"`
	ServiceDeploymentArn     string `json:"serviceDeploymentArn"`
	sourceRevisions          []ServiceRevisionSummary
	LifecycleHookDetails     []LifecycleHookDetail `json:"lifecycleHookDetails,omitempty"`
	LifecycleCursor          int                   `json:"lifecycleCursor,omitempty"`
	LifecycleEntered         bool                  `json:"lifecycleEntered,omitempty"`
}

// ServiceDeploymentRollback mirrors types.Rollback.
type ServiceDeploymentRollback struct {
	StartedAt          *time.Time `json:"startedAt,omitempty"`
	Reason             string     `json:"reason,omitempty"`
	ServiceRevisionArn string     `json:"serviceRevisionArn,omitempty"`
}

// ServiceDeploymentCircuitBreaker mirrors types.ServiceDeploymentCircuitBreaker.
type ServiceDeploymentCircuitBreaker struct {
	Status       string
	FailureCount int
	Threshold    int
}

// ServiceRevisionSummary mirrors the counts of types.ServiceRevisionSummary.
type ServiceRevisionSummary struct {
	Arn                string
	PendingTaskCount   int
	RequestedTaskCount int
	RunningTaskCount   int
}

// ExpressGatewayServiceNetworkConfiguration is the VPC network configuration
// for an Express service's tasks. Mirrors
// types.ExpressGatewayServiceNetworkConfiguration.
type ExpressGatewayServiceNetworkConfiguration struct {
	SecurityGroups []string `json:"securityGroups,omitempty"`
	Subnets        []string `json:"subnets,omitempty"`
}

// ExpressGatewayServiceAwsLogsConfiguration is the CloudWatch Logs
// configuration for an Express service's primary container. Mirrors
// types.ExpressGatewayServiceAwsLogsConfiguration.
type ExpressGatewayServiceAwsLogsConfiguration struct {
	LogGroup        string `json:"logGroup"`
	LogStreamPrefix string `json:"logStreamPrefix"`
}

// ExpressGatewayRepositoryCredentials references the private-registry
// credentials for an Express service's primary container image. Mirrors
// types.ExpressGatewayRepositoryCredentials.
type ExpressGatewayRepositoryCredentials struct {
	CredentialsParameter string `json:"credentialsParameter"`
}

// ExpressGatewayContainer is the primary container configuration for an
// Express service revision. Mirrors types.ExpressGatewayContainer.
type ExpressGatewayContainer struct {
	AwsLogsConfiguration  *ExpressGatewayServiceAwsLogsConfiguration `json:"awsLogsConfiguration,omitempty"`
	RepositoryCredentials *ExpressGatewayRepositoryCredentials       `json:"repositoryCredentials,omitempty"`
	ContainerPort         *int                                       `json:"containerPort,omitempty"`
	Image                 string                                     `json:"image"`
	Command               []string                                   `json:"command,omitempty"`
	Environment           []KeyValuePair                             `json:"environment,omitempty"`
	Secrets               []SecretReference                          `json:"secrets,omitempty"`
}

// ExpressGatewayScalingTarget is the auto-scaling configuration for an
// Express service revision. Mirrors types.ExpressGatewayScalingTarget.
type ExpressGatewayScalingTarget struct {
	AutoScalingTargetValue *int   `json:"autoScalingTargetValue,omitempty"`
	MaxTaskCount           *int   `json:"maxTaskCount,omitempty"`
	MinTaskCount           *int   `json:"minTaskCount,omitempty"`
	AutoScalingMetric      string `json:"autoScalingMetric,omitempty"`
}

// IngressPathSummary is an access endpoint for an Express service revision.
// This backend does not emulate the managed ALB/target-group infrastructure
// an Express service provisions, so IngressPaths is always empty -- see
// ECSExpressGatewayService.ActiveConfigurations in models.go and the
// managed-infrastructure note on ExpressGatewayServiceConfiguration. Mirrors
// types.IngressPathSummary.
type IngressPathSummary struct {
	AccessType string `json:"accessType,omitempty"`
	Endpoint   string `json:"endpoint,omitempty"`
}

// ExpressGatewayServiceConfiguration is a single service-revision snapshot of
// an Express service's compute/network/scaling configuration. Every
// Create/UpdateExpressGatewayService call produces one of these, appended to
// (or replacing, per real AWS "one active revision" semantics -- see
// CreateExpressGatewayService/UpdateExpressGatewayService in
// express_gateway.go) ExpressGatewayService.ActiveConfigurations. Mirrors
// types.ExpressGatewayServiceConfiguration.
type ExpressGatewayServiceConfiguration struct {
	CreatedAt            time.Time                                  `json:"createdAt"`
	NetworkConfiguration *ExpressGatewayServiceNetworkConfiguration `json:"networkConfiguration,omitempty"`
	PrimaryContainer     *ExpressGatewayContainer                   `json:"primaryContainer,omitempty"`
	ScalingTarget        *ExpressGatewayScalingTarget               `json:"scalingTarget,omitempty"`
	ServiceRevisionArn   string                                     `json:"serviceRevisionArn,omitempty"`
	CPU                  string                                     `json:"cpu,omitempty"`
	Memory               string                                     `json:"memory,omitempty"`
	HealthCheckPath      string                                     `json:"healthCheckPath,omitempty"`
	ExecutionRoleArn     string                                     `json:"executionRoleArn,omitempty"`
	TaskRoleArn          string                                     `json:"taskRoleArn,omitempty"`
	TaskDefinitionArn    string                                     `json:"taskDefinitionArn,omitempty"`
	IngressPaths         []IngressPathSummary                       `json:"ingressPaths,omitempty"`
}

// ExpressGatewayServiceStatus is the current status of an Express service.
// Mirrors types.ExpressGatewayServiceStatus (StatusCode + StatusReason),
// which real AWS nests as an object rather than a bare status string.
type ExpressGatewayServiceStatus struct {
	StatusCode   string `json:"statusCode,omitempty"`
	StatusReason string `json:"statusReason,omitempty"`
}

// ExpressGatewayService represents an ECS express gateway service. Mirrors
// types.ECSExpressGatewayService. Note ExecutionRoleArn/TaskRoleArn/CPU/
// Memory/etc. are NOT top-level fields on the real shape -- they live on each
// entry of ActiveConfigurations (see ExpressGatewayServiceConfiguration);
// this struct previously invented a top-level ExecutionRoleArn field that
// does not exist on the wire.
type ExpressGatewayService struct {
	CreatedAt             time.Time                            `json:"createdAt"`
	UpdatedAt             time.Time                            `json:"updatedAt"`
	ServiceArn            string                               `json:"serviceArn"`
	ServiceName           string                               `json:"serviceName"`
	Cluster               string                               `json:"cluster"`
	Status                string                               `json:"status"`
	StatusReason          string                               `json:"statusReason,omitempty"`
	InfrastructureRoleArn string                               `json:"infrastructureRoleArn"`
	CurrentDeployment     string                               `json:"currentDeployment,omitempty"`
	ActiveConfigurations  []ExpressGatewayServiceConfiguration `json:"activeConfigurations,omitempty"`
	Tags                  []Tag                                `json:"tags,omitempty"`
}

// Failure represents a resource-level failure returned in batch operations.
type Failure struct {
	Arn    string `json:"arn,omitempty"`
	Detail string `json:"detail,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// CreateCapacityProviderInput holds input for CreateCapacityProvider.
type CreateCapacityProviderInput struct {
	Name                     string
	AutoScalingGroupProvider *AutoScalingGroupProvider
	Tags                     []Tag
}

// CreateExpressGatewayServiceInput holds input for CreateExpressGatewayService.
type CreateExpressGatewayServiceInput struct {
	NetworkConfiguration  *ExpressGatewayServiceNetworkConfiguration
	PrimaryContainer      *ExpressGatewayContainer
	ScalingTarget         *ExpressGatewayScalingTarget
	ExecutionRoleArn      string
	InfrastructureRoleArn string
	Cluster               string
	ServiceName           string
	CPU                   string
	Memory                string
	HealthCheckPath       string
	TaskDefinitionArn     string
	TaskRoleArn           string
	Tags                  []Tag
}

// ---- Service Connect and task override models ----

// ServiceConnectClientAlias represents an alias for a service connect client.
type ServiceConnectClientAlias struct {
	DNSName string `json:"dnsName,omitempty"`
	Port    int    `json:"port"`
}

// ServiceConnectService represents a service in a service connect configuration.
type ServiceConnectService struct {
	PortName      string                      `json:"portName"`
	DiscoveryName string                      `json:"discoveryName,omitempty"`
	ClientAliases []ServiceConnectClientAlias `json:"clientAliases,omitempty"`
}

// ServiceConnectConfiguration represents the service connect configuration for a service.
type ServiceConnectConfiguration struct {
	Namespace string                  `json:"namespace,omitempty"`
	Services  []ServiceConnectService `json:"services,omitempty"`
	Enabled   bool                    `json:"enabled"`
}

// ContainerOverride represents a container override for a task.
type ContainerOverride struct {
	CPU         *int              `json:"cpu,omitempty"`
	Memory      *int              `json:"memory,omitempty"`
	Name        string            `json:"name"`
	Command     []string          `json:"command,omitempty"`
	Environment []KeyValuePair    `json:"environment,omitempty"`
	Secrets     []SecretReference `json:"secrets,omitempty"`
}

// TaskOverride represents overrides for a task run.
type TaskOverride struct {
	TaskRoleArn        string              `json:"taskRoleArn,omitempty"`
	ExecutionRoleArn   string              `json:"executionRoleArn,omitempty"`
	CPU                string              `json:"cpu,omitempty"`
	Memory             string              `json:"memory,omitempty"`
	EphemeralStorage   *EphemeralStorage   `json:"ephemeralStorage,omitempty"`
	ContainerOverrides []ContainerOverride `json:"containerOverrides,omitempty"`
}

// ---- Deployment configuration and placement models ----

// DeploymentCircuitBreaker configures the deployment circuit breaker for a service.
type DeploymentCircuitBreaker struct {
	Enable   bool `json:"enable"`
	Rollback bool `json:"rollback"`
}

// DeploymentConfiguration holds deployment settings for a service.
// MinimumHealthyPercent and MaximumPercent default to the AWS values of 100 and 200.
type DeploymentConfiguration struct {
	DeploymentCircuitBreaker *DeploymentCircuitBreaker `json:"deploymentCircuitBreaker,omitempty"`
	MinimumHealthyPercent    *int                      `json:"minimumHealthyPercent,omitempty"`
	MaximumPercent           *int                      `json:"maximumPercent,omitempty"`
	Alarms                   *DeploymentAlarms         `json:"alarms,omitempty"`
	BakeTimeInMinutes        *int                      `json:"bakeTimeInMinutes,omitempty"`
	CanaryConfiguration      *CanaryConfiguration      `json:"canaryConfiguration,omitempty"`
	LinearConfiguration      *LinearConfiguration      `json:"linearConfiguration,omitempty"`
	Strategy                 string                    `json:"strategy,omitempty"`
	LifecycleHooks           []DeploymentLifecycleHook `json:"lifecycleHooks,omitempty"`
}

// CanaryConfiguration mirrors types.CanaryConfiguration.
type CanaryConfiguration struct {
	CanaryBakeTimeInMinutes *int     `json:"canaryBakeTimeInMinutes,omitempty"`
	CanaryPercent           *float64 `json:"canaryPercent,omitempty"`
}

// LinearConfiguration mirrors types.LinearConfiguration.
type LinearConfiguration struct {
	StepBakeTimeInMinutes *int     `json:"stepBakeTimeInMinutes,omitempty"`
	StepPercent           *float64 `json:"stepPercent,omitempty"`
}

// DeploymentLifecycleHook mirrors types.DeploymentLifecycleHook.
type DeploymentLifecycleHook struct {
	HookDetails          any                             `json:"hookDetails,omitempty"`
	TimeoutConfiguration *DeploymentLifecycleHookTimeout `json:"timeoutConfiguration,omitempty"`
	HookTargetArn        string                          `json:"hookTargetArn,omitempty"`
	RoleArn              string                          `json:"roleArn,omitempty"`
	TargetType           string                          `json:"targetType,omitempty"`
	LifecycleStages      []string                        `json:"lifecycleStages,omitempty"`
}

// DeploymentLifecycleHookTimeout mirrors types.DeploymentLifecycleHookTimeoutConfiguration.
type DeploymentLifecycleHookTimeout struct {
	TimeoutInMinutes *int   `json:"timeoutInMinutes,omitempty"`
	Action           string `json:"action,omitempty"`
}

// LifecycleHookDetail mirrors types.DeploymentLifecycleHookDetail; Stage is internal.
type LifecycleHookDetail struct {
	ExpiresAt     *time.Time `json:"expiresAt,omitempty"`
	HookID        string     `json:"hookId"`
	Status        string     `json:"status"`
	TargetArn     string     `json:"targetArn,omitempty"`
	TargetType    string     `json:"targetType,omitempty"`
	TimeoutAction string     `json:"timeoutAction,omitempty"`
	Stage         string     `json:"stage,omitempty"`
}

// ServiceDeploymentAlarms mirrors types.ServiceDeploymentAlarms.
type ServiceDeploymentAlarms struct {
	Status              string   `json:"status"`
	AlarmNames          []string `json:"alarmNames,omitempty"`
	TriggeredAlarmNames []string `json:"triggeredAlarmNames,omitempty"`
}

const (
	defaultMinimumHealthyPercent = 100
	defaultMaximumPercent        = 200
)

// withAWSDefaults fills in AWS-mandated defaults for unset deployment configuration fields.
func (dc *DeploymentConfiguration) withAWSDefaults() *DeploymentConfiguration {
	if dc == nil {
		minPct := defaultMinimumHealthyPercent
		maxPct := defaultMaximumPercent

		return &DeploymentConfiguration{
			MinimumHealthyPercent: &minPct,
			MaximumPercent:        &maxPct,
		}
	}

	out := *dc

	if out.MinimumHealthyPercent == nil {
		minPct := defaultMinimumHealthyPercent
		out.MinimumHealthyPercent = &minPct
	}

	if out.MaximumPercent == nil {
		maxPct := defaultMaximumPercent
		out.MaximumPercent = &maxPct
	}

	return &out
}

// PlacementConstraint specifies a placement constraint for a task or service.
type PlacementConstraint struct {
	Type       string `json:"type,omitempty"`
	Expression string `json:"expression,omitempty"`
}

// PlacementStrategy specifies a placement strategy for tasks.
type PlacementStrategy struct {
	Type  string `json:"type,omitempty"`
	Field string `json:"field,omitempty"`
}

// TaskAttachment represents an ENI or other attachment on a task (e.g. Fargate ENI).
type TaskAttachment struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	Status  string         `json:"status"`
	Details []KeyValuePair `json:"details,omitempty"`
}

// ---- Core cluster/task-definition/service/task models ----

// ClusterServiceConnectDefaults holds the cluster-level default Service
// Connect namespace, echoed back on Cluster (mirrors
// types.ClusterServiceConnectDefaults in the SDK).
type ClusterServiceConnectDefaults struct {
	Namespace string `json:"namespace,omitempty"`
}

// Cluster represents an ECS cluster.
type Cluster struct {
	CreatedAt                         time.Time                      `json:"createdAt"`
	ServiceConnectDefaults            *ClusterServiceConnectDefaults `json:"serviceConnectDefaults,omitempty"`
	Configuration                     *ClusterConfiguration          `json:"configuration,omitempty"`
	ClusterArn                        string                         `json:"clusterArn"`
	ClusterName                       string                         `json:"clusterName"`
	Status                            string                         `json:"status"`
	DefaultCapacityProviderStrategy   []CapacityProviderStrategyItem `json:"defaultCapacityProviderStrategy,omitempty"`
	Settings                          []ClusterSetting               `json:"settings,omitempty"`
	CapacityProviders                 []string                       `json:"capacityProviders,omitempty"`
	ActiveServicesCount               int                            `json:"activeServicesCount"`
	PendingTasksCount                 int                            `json:"pendingTasksCount"`
	RegisteredContainerInstancesCount int                            `json:"registeredContainerInstancesCount"`
	RunningTasksCount                 int                            `json:"runningTasksCount"`
}

// ClusterConfiguration is a cluster's execute-command and managed-storage settings.
type ClusterConfiguration struct {
	ExecuteCommandConfiguration *ExecuteCommandConfiguration `json:"executeCommandConfiguration,omitempty"`
	ManagedStorageConfiguration *ManagedStorageConfiguration `json:"managedStorageConfiguration,omitempty"`
}

// ExecuteCommandConfiguration configures ECS Exec for a cluster.
type ExecuteCommandConfiguration struct {
	LogConfiguration *ExecuteCommandLogConfiguration `json:"logConfiguration,omitempty"`
	KmsKeyID         string                          `json:"kmsKeyId,omitempty"`
	Logging          string                          `json:"logging,omitempty"`
}

// ExecuteCommandLogConfiguration is the OVERRIDE log destination for ECS Exec.
type ExecuteCommandLogConfiguration struct {
	CloudWatchLogGroupName      string `json:"cloudWatchLogGroupName,omitempty"`
	S3BucketName                string `json:"s3BucketName,omitempty"`
	S3KeyPrefix                 string `json:"s3KeyPrefix,omitempty"`
	CloudWatchEncryptionEnabled bool   `json:"cloudWatchEncryptionEnabled,omitempty"`
	S3EncryptionEnabled         bool   `json:"s3EncryptionEnabled,omitempty"`
}

// ManagedStorageConfiguration holds the KMS keys encrypting a cluster's managed storage.
type ManagedStorageConfiguration struct {
	FargateEphemeralStorageKmsKeyID string `json:"fargateEphemeralStorageKmsKeyId,omitempty"`
	KmsKeyID                        string `json:"kmsKeyId,omitempty"`
}

// ContainerDefinition represents a container definition in a task definition.
type ContainerDefinition struct {
	LogConfiguration       *LogConfiguration       `json:"logConfiguration,omitempty"`
	StartTimeout           *int                    `json:"startTimeout,omitempty"`
	HealthCheck            *HealthCheck            `json:"healthCheck,omitempty"`
	RepositoryCredentials  *RepositoryCredentials  `json:"repositoryCredentials,omitempty"`
	LinuxParameters        *LinuxParameters        `json:"linuxParameters,omitempty"`
	StopTimeout            *int                    `json:"stopTimeout,omitempty"`
	DockerLabels           map[string]string       `json:"dockerLabels,omitempty"`
	RestartPolicy          *ContainerRestartPolicy `json:"restartPolicy,omitempty"`
	FirelensConfiguration  *FirelensConfiguration  `json:"firelensConfiguration,omitempty"`
	User                   string                  `json:"user,omitempty"`
	Hostname               string                  `json:"hostname,omitempty"`
	Name                   string                  `json:"name"`
	WorkingDirectory       string                  `json:"workingDirectory,omitempty"`
	Image                  string                  `json:"image"`
	Secrets                []SecretReference       `json:"secrets,omitempty"`
	Environment            []KeyValuePair          `json:"environment,omitempty"`
	Ulimits                []Ulimit                `json:"ulimits,omitempty"`
	DNSServers             []string                `json:"dnsServers,omitempty"`
	DNSSearchDomains       []string                `json:"dnsSearchDomains,omitempty"`
	ExtraHosts             []HostEntry             `json:"extraHosts,omitempty"`
	SystemControls         []SystemControl         `json:"systemControls,omitempty"`
	DockerSecurityOptions  []string                `json:"dockerSecurityOptions,omitempty"`
	VolumesFrom            []VolumeFrom            `json:"volumesFrom,omitempty"`
	MountPoints            []MountPoint            `json:"mountPoints,omitempty"`
	PortMappings           []PortMapping           `json:"portMappings,omitempty"`
	ResourceRequirements   []ResourceRequirement   `json:"resourceRequirements,omitempty"`
	EnvironmentFiles       []EnvironmentFile       `json:"environmentFiles,omitempty"`
	DependsOn              []ContainerDependency   `json:"dependsOn,omitempty"`
	Command                []string                `json:"command,omitempty"`
	EntryPoint             []string                `json:"entryPoint,omitempty"`
	Memory                 int                     `json:"memory,omitempty"`
	MemoryReservation      int                     `json:"memoryReservation,omitempty"`
	CPU                    int                     `json:"cpu,omitempty"`
	Essential              bool                    `json:"essential"`
	DisableNetworking      bool                    `json:"disableNetworking,omitempty"`
	Privileged             bool                    `json:"privileged,omitempty"`
	ReadonlyRootFilesystem bool                    `json:"readonlyRootFilesystem,omitempty"`
	Interactive            bool                    `json:"interactive,omitempty"`
	PseudoTerminal         bool                    `json:"pseudoTerminal,omitempty"`
}

// Ulimit is a container resource limit (types.Ulimit).
type Ulimit struct {
	Name      string `json:"name"`
	SoftLimit int    `json:"softLimit"`
	HardLimit int    `json:"hardLimit"`
}

// HostEntry is an /etc/hosts entry (types.HostEntry).
type HostEntry struct {
	Hostname  string `json:"hostname"`
	IPAddress string `json:"ipAddress"`
}

// SystemControl is a namespaced kernel parameter (types.SystemControl).
type SystemControl struct {
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
}

// ContainerRestartPolicy is the per-container restart policy (types.ContainerRestartPolicy).
type ContainerRestartPolicy struct {
	IgnoredExitCodes     []int `json:"ignoredExitCodes,omitempty"`
	RestartAttemptPeriod int   `json:"restartAttemptPeriod,omitempty"`
	Enabled              bool  `json:"enabled"`
}

// LinuxParameters holds Linux-specific container options (types.LinuxParameters).
type LinuxParameters struct {
	Capabilities       *KernelCapabilities `json:"capabilities,omitempty"`
	InitProcessEnabled *bool               `json:"initProcessEnabled,omitempty"`
	MaxSwap            *int                `json:"maxSwap,omitempty"`
	SharedMemorySize   *int                `json:"sharedMemorySize,omitempty"`
	Swappiness         *int                `json:"swappiness,omitempty"`
	Devices            []Device            `json:"devices,omitempty"`
	Tmpfs              []Tmpfs             `json:"tmpfs,omitempty"`
}

// KernelCapabilities lists Linux capabilities to add or drop.
type KernelCapabilities struct {
	Add  []string `json:"add,omitempty"`
	Drop []string `json:"drop,omitempty"`
}

// Device maps a host device into a container.
type Device struct {
	HostPath      string   `json:"hostPath"`
	ContainerPath string   `json:"containerPath,omitempty"`
	Permissions   []string `json:"permissions,omitempty"`
}

// Tmpfs is a tmpfs mount (size in MiB).
type Tmpfs struct {
	ContainerPath string   `json:"containerPath"`
	MountOptions  []string `json:"mountOptions,omitempty"`
	Size          int      `json:"size"`
}

// UnmarshalJSON defaults Essential to true when the key is omitted, per
// types.ContainerDefinition.Essential's documented default.
func (c *ContainerDefinition) UnmarshalJSON(data []byte) error {
	type plain ContainerDefinition

	p := plain{Essential: true}
	if err := json.Unmarshal(data, &p, jsonx.V1()); err != nil {
		return err
	}

	*c = ContainerDefinition(p)

	return nil
}

// ContainerDependency specifies a start/stop dependency between containers.
type ContainerDependency struct {
	ContainerName string `json:"containerName"`
	Condition     string `json:"condition"`
}

// KeyValuePair is a name/value pair.
type KeyValuePair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// PortMapping maps a container port to a host port.
type PortMapping struct {
	Name               string `json:"name,omitempty"`
	Protocol           string `json:"protocol,omitempty"`
	AppProtocol        string `json:"appProtocol,omitempty"`
	ContainerPortRange string `json:"containerPortRange,omitempty"`
	ContainerPort      int    `json:"containerPort,omitempty"`
	HostPort           int    `json:"hostPort,omitempty"`
}

// TaskDefinition represents an ECS task definition.
type TaskDefinition struct {
	ProxyConfiguration      *ProxyConfiguration    `json:"proxyConfiguration,omitempty"`
	RuntimePlatform         *RuntimePlatform       `json:"runtimePlatform,omitempty"`
	EphemeralStorage        *EphemeralStorage      `json:"ephemeralStorage,omitempty"`
	RegisteredAt            time.Time              `json:"registeredAt"`
	TaskDefinitionArn       string                 `json:"taskDefinitionArn"`
	Family                  string                 `json:"family"`
	TaskRoleArn             string                 `json:"taskRoleArn,omitempty"`
	ExecutionRoleArn        string                 `json:"executionRoleArn,omitempty"`
	NetworkMode             string                 `json:"networkMode,omitempty"`
	Status                  string                 `json:"status"`
	PlatformFamily          string                 `json:"platformFamily,omitempty"`
	CPU                     string                 `json:"cpu,omitempty"`
	Memory                  string                 `json:"memory,omitempty"`
	IpcMode                 string                 `json:"ipcMode,omitempty"`
	PidMode                 string                 `json:"pidMode,omitempty"`
	ContainerDefinitions    []ContainerDefinition  `json:"containerDefinitions"`
	Volumes                 []Volume               `json:"volumes,omitempty"`
	PlacementConstraints    []PlacementConstraint  `json:"placementConstraints,omitempty"`
	RequiresCompatibilities []string               `json:"requiresCompatibilities,omitempty"`
	InferenceAccelerators   []InferenceAccelerator `json:"inferenceAccelerators,omitempty"`
	Revision                int                    `json:"revision"`
	EnableFaultInjection    bool                   `json:"enableFaultInjection,omitempty"`
}

// MetricConfiguration is a single service-level CloudWatch metric resolution
// setting (mirrors types.MetricConfiguration).
type MetricConfiguration struct {
	MetricNames       []string `json:"metricNames"`
	ResolutionSeconds int      `json:"resolutionSeconds"`
}

// MonitoringConfiguration is the optional per-service CloudWatch metric
// resolution config (mirrors types.MonitoringConfiguration). It is stored
// and echoed back on ServiceRevision -- this backend does not emit real
// CloudWatch metrics, so no resolution behaviour is simulated.
type MonitoringConfiguration struct {
	MetricConfigurations []MetricConfiguration `json:"metricConfigurations,omitempty"`
}

// Service represents an ECS service.
type Service struct {
	Events    []ServiceEvent `json:"-"`
	CreatedAt time.Time      `json:"createdAt"`
	// DrainDeadline is when a Status of DRAINING resolves to INACTIVE,
	// lazily applied by sweepServiceTransitionsLocked. Zero when Status is
	// not DRAINING.
	DrainDeadline time.Time `json:"drainDeadline"`
	// InactiveAt is when Status became INACTIVE; sweepServiceTransitionsLocked
	// evicts the service inactiveServiceTTL past this point. Zero when Status
	// is not INACTIVE.
	InactiveAt                    time.Time                      `json:"inactiveAt"`
	HealthCheckGracePeriodSeconds *int                           `json:"healthCheckGracePeriodSeconds,omitempty"`
	ServiceConnectConfiguration   *ServiceConnectConfiguration   `json:"serviceConnectConfiguration,omitempty"`
	DeploymentConfiguration       *DeploymentConfiguration       `json:"deploymentConfiguration,omitempty"`
	DeploymentController          *DeploymentController          `json:"deploymentController,omitempty"`
	NetworkConfiguration          *NetworkConfiguration          `json:"networkConfiguration,omitempty"`
	Monitoring                    *MonitoringConfiguration       `json:"monitoring,omitempty"`
	ServiceArn                    string                         `json:"serviceArn"`
	ServiceName                   string                         `json:"serviceName"`
	ClusterArn                    string                         `json:"clusterArn"`
	TaskDefinition                string                         `json:"taskDefinition"`
	Status                        string                         `json:"status"`
	LaunchType                    string                         `json:"launchType,omitempty"`
	SchedulingStrategy            string                         `json:"schedulingStrategy,omitempty"`
	PropagateTags                 string                         `json:"propagateTags,omitempty"`
	AvailabilityZoneRebalancing   string                         `json:"availabilityZoneRebalancing,omitempty"`
	PlatformVersion               string                         `json:"platformVersion,omitempty"`
	RoleArn                       string                         `json:"roleArn,omitempty"`
	ClientToken                   string                         `json:"clientToken,omitempty"`
	Tags                          []Tag                          `json:"tags,omitempty"`
	LoadBalancers                 []LoadBalancer                 `json:"loadBalancers,omitempty"`
	ServiceRegistries             []ServiceRegistry              `json:"serviceRegistries,omitempty"`
	GatewayConnectors             []GatewayConnector             `json:"gatewayConnectors,omitempty"`
	PlacementConstraints          []PlacementConstraint          `json:"placementConstraints,omitempty"`
	PlacementStrategy             []PlacementStrategy            `json:"placementStrategy,omitempty"`
	CapacityProviderStrategy      []CapacityProviderStrategyItem `json:"capacityProviderStrategy,omitempty"`
	Deployments                   []Deployment                   `json:"deployments,omitempty"`
	VolumeConfigurations          []VolumeConfiguration          `json:"volumeConfigurations,omitempty"`
	DesiredCount                  int                            `json:"desiredCount"`
	PendingCount                  int                            `json:"pendingCount"`
	RunningCount                  int                            `json:"runningCount"`
	EnableExecuteCommand          bool                           `json:"enableExecuteCommand,omitempty"`
	EnableECSManagedTags          bool                           `json:"enableECSManagedTags,omitempty"`
	steadyReported                bool
}

// ServiceEvent is one DescribeServices event message.
type ServiceEvent struct {
	CreatedAt time.Time
	ID        string
	Message   string
}

// Task represents an ECS task.
type Task struct {
	StartedAt            *time.Time            `json:"startedAt,omitempty"`
	StoppedAt            *time.Time            `json:"stoppedAt,omitempty"`
	ConnectivityAt       *time.Time            `json:"connectivityAt,omitempty"`
	CreatedAt            *time.Time            `json:"createdAt,omitempty"`
	PullStartedAt        *time.Time            `json:"pullStartedAt,omitempty"`
	PullStoppedAt        *time.Time            `json:"pullStoppedAt,omitempty"`
	Overrides            *TaskOverride         `json:"overrides,omitempty"`
	NetworkConfiguration *NetworkConfiguration `json:"networkConfiguration,omitempty"`
	ebsVolumes           map[string]ebsMount
	EphemeralStorage     *EphemeralStorage `json:"ephemeralStorage,omitempty"`
	Group                string            `json:"group,omitempty"`
	PlatformVersion      string            `json:"platformVersion,omitempty"`
	TaskDefinitionArn    string            `json:"taskDefinitionArn"`
	LastStatus           string            `json:"lastStatus"`
	DesiredStatus        string            `json:"desiredStatus"`
	Connectivity         string            `json:"connectivity,omitempty"`
	StoppedReason        string            `json:"stoppedReason,omitempty"`
	StopCode             string            `json:"stopCode,omitempty"`
	HealthStatus         string            `json:"healthStatus,omitempty"`
	TaskArn              string            `json:"taskArn"`
	LaunchType           string            `json:"launchType,omitempty"`
	ContainerInstanceArn string            `json:"containerInstanceArn,omitempty"`
	StartedBy            string            `json:"startedBy,omitempty"`
	ClusterArn           string            `json:"clusterArn"`
	PlatformFamily       string            `json:"platformFamily,omitempty"`
	RuntimeID            string            `json:"runtimeId,omitempty"`
	PropagateTags        string            `json:"propagateTags,omitempty"`
	// TaskRoleArn is the effective IAM role ARN for task containers.
	// Resolved from Overrides.TaskRoleArn if set, else from the task definition.
	TaskRoleArn string `json:"taskRoleArn,omitempty"`
	// CPU and Memory are the task-level sizes (task definition, overridden per run).
	CPU    string `json:"cpu,omitempty"`
	Memory string `json:"memory,omitempty"`
	// CapacityProviderName is the capacity provider actually selected to run this
	// task. Set from RunTaskInput.CapacityProviderStrategy (the first entry, as a
	// documented simplification: this backend does not model weight/base-driven
	// distribution across multiple providers -- see RunTask in tasks.go).
	CapacityProviderName string           `json:"capacityProviderName,omitempty"`
	Tags                 []Tag            `json:"tags,omitempty"`
	Attachments          []TaskAttachment `json:"attachments,omitempty"`
	Containers           []Container      `json:"containers,omitempty"`
	version              int64
	EnableExecuteCommand bool `json:"enableExecuteCommand,omitempty"`
	// AwaitingCapacity marks a PROVISIONING task waiting for a managed-scaling provider to add instances.
	AwaitingCapacity bool `json:"awaitingCapacity,omitempty"`
	runtimeHealth    bool
}

// CreateClusterInput holds input for CreateCluster.
type CreateClusterInput struct {
	ServiceConnectDefaults          *ClusterServiceConnectDefaults
	Configuration                   *ClusterConfiguration
	ClusterName                     string
	Settings                        []ClusterSetting
	CapacityProviders               []string
	DefaultCapacityProviderStrategy []CapacityProviderStrategyItem
	Tags                            []Tag
}

// RegisterTaskDefinitionInput holds input for RegisterTaskDefinition.
type RegisterTaskDefinitionInput struct {
	ProxyConfiguration      *ProxyConfiguration    `json:"proxyConfiguration,omitempty"`
	RuntimePlatform         *RuntimePlatform       `json:"runtimePlatform,omitempty"`
	EphemeralStorage        *EphemeralStorage      `json:"ephemeralStorage,omitempty"`
	Family                  string                 `json:"family"`
	TaskRoleArn             string                 `json:"taskRoleArn,omitempty"`
	ExecutionRoleArn        string                 `json:"executionRoleArn,omitempty"`
	NetworkMode             string                 `json:"networkMode,omitempty"`
	CPU                     string                 `json:"cpu,omitempty"`
	Memory                  string                 `json:"memory,omitempty"`
	PlatformFamily          string                 `json:"platformFamily,omitempty"`
	IpcMode                 string                 `json:"ipcMode,omitempty"`
	PidMode                 string                 `json:"pidMode,omitempty"`
	ContainerDefinitions    []ContainerDefinition  `json:"containerDefinitions"`
	Volumes                 []Volume               `json:"volumes,omitempty"`
	PlacementConstraints    []PlacementConstraint  `json:"placementConstraints,omitempty"`
	RequiresCompatibilities []string               `json:"requiresCompatibilities,omitempty"`
	InferenceAccelerators   []InferenceAccelerator `json:"inferenceAccelerators,omitempty"`
	Tags                    []Tag                  `json:"tags,omitempty"`
	EnableFaultInjection    bool                   `json:"enableFaultInjection,omitempty"`
}

// CreateServiceInput holds input for CreateService.
type CreateServiceInput struct {
	DeploymentConfiguration       *DeploymentConfiguration       `json:"deploymentConfiguration,omitempty"`
	DeploymentController          *DeploymentController          `json:"deploymentController,omitempty"`
	NetworkConfiguration          *NetworkConfiguration          `json:"networkConfiguration,omitempty"`
	ServiceConnectConfiguration   *ServiceConnectConfiguration   `json:"serviceConnectConfiguration,omitempty"`
	HealthCheckGracePeriodSeconds *int                           `json:"healthCheckGracePeriodSeconds,omitempty"`
	Monitoring                    *MonitoringConfiguration       `json:"monitoring,omitempty"`
	ServiceName                   string                         `json:"serviceName"`
	Cluster                       string                         `json:"cluster,omitempty"`
	TaskDefinition                string                         `json:"taskDefinition"`
	LaunchType                    string                         `json:"launchType,omitempty"`
	SchedulingStrategy            string                         `json:"schedulingStrategy,omitempty"`
	PropagateTags                 string                         `json:"propagateTags,omitempty"`
	AvailabilityZoneRebalancing   string                         `json:"availabilityZoneRebalancing,omitempty"`
	PlatformVersion               string                         `json:"platformVersion,omitempty"`
	RoleArn                       string                         `json:"roleArn,omitempty"`
	ClientToken                   string                         `json:"clientToken,omitempty"`
	Tags                          []Tag                          `json:"tags,omitempty"`
	LoadBalancers                 []LoadBalancer                 `json:"loadBalancers,omitempty"`
	ServiceRegistries             []ServiceRegistry              `json:"serviceRegistries,omitempty"`
	GatewayConnectors             []GatewayConnector             `json:"gatewayConnectors,omitempty"`
	CapacityProviderStrategy      []CapacityProviderStrategyItem `json:"capacityProviderStrategy,omitempty"`
	PlacementConstraints          []PlacementConstraint          `json:"placementConstraints,omitempty"`
	PlacementStrategy             []PlacementStrategy            `json:"placementStrategy,omitempty"`
	VolumeConfigurations          []VolumeConfiguration          `json:"volumeConfigurations,omitempty"`
	DesiredCount                  int                            `json:"desiredCount"`
	EnableExecuteCommand          bool                           `json:"enableExecuteCommand,omitempty"`
	EnableECSManagedTags          bool                           `json:"enableECSManagedTags,omitempty"`
}

// UpdateServiceInput holds input for UpdateService.
type UpdateServiceInput struct {
	EnableExecuteCommand          *bool                          `json:"enableExecuteCommand,omitempty"`
	EnableECSManagedTags          *bool                          `json:"enableECSManagedTags,omitempty"`
	DesiredCount                  *int                           `json:"desiredCount,omitempty"`
	HealthCheckGracePeriodSeconds *int                           `json:"healthCheckGracePeriodSeconds,omitempty"`
	DeploymentConfiguration       *DeploymentConfiguration       `json:"deploymentConfiguration,omitempty"`
	NetworkConfiguration          *NetworkConfiguration          `json:"networkConfiguration,omitempty"`
	ServiceConnectConfiguration   *ServiceConnectConfiguration   `json:"serviceConnectConfiguration,omitempty"`
	Monitoring                    *MonitoringConfiguration       `json:"monitoring,omitempty"`
	Cluster                       string                         `json:"cluster,omitempty"`
	Service                       string                         `json:"service"`
	TaskDefinition                *string                        `json:"taskDefinition,omitempty"`
	PropagateTags                 string                         `json:"propagateTags,omitempty"`
	AvailabilityZoneRebalancing   string                         `json:"availabilityZoneRebalancing,omitempty"`
	PlatformVersion               string                         `json:"platformVersion,omitempty"`
	LoadBalancers                 []LoadBalancer                 `json:"loadBalancers,omitempty"`
	ServiceRegistries             []ServiceRegistry              `json:"serviceRegistries,omitempty"`
	GatewayConnectors             []GatewayConnector             `json:"gatewayConnectors,omitempty"`
	CapacityProviderStrategy      []CapacityProviderStrategyItem `json:"capacityProviderStrategy,omitempty"`
	PlacementConstraints          []PlacementConstraint          `json:"placementConstraints,omitempty"`
	PlacementStrategy             []PlacementStrategy            `json:"placementStrategy,omitempty"`
	VolumeConfigurations          []VolumeConfiguration          `json:"volumeConfigurations,omitempty"`
	ForceNewDeployment            bool                           `json:"forceNewDeployment,omitempty"`
}

// RunTaskInput holds input for RunTask.
type RunTaskInput struct {
	PinnedTaskID             string                `json:"-"`
	Overrides                *TaskOverride         `json:"overrides,omitempty"`
	NetworkConfiguration     *NetworkConfiguration `json:"networkConfiguration,omitempty"`
	Cluster                  string                `json:"cluster,omitempty"`
	TaskDefinition           string                `json:"taskDefinition"`
	LaunchType               string                `json:"launchType,omitempty"`
	Group                    string                `json:"group,omitempty"`
	StartedBy                string                `json:"startedBy,omitempty"`
	PlatformVersion          string                `json:"platformVersion,omitempty"`
	PropagateTags            string                `json:"propagateTags,omitempty"`
	serviceNameForTags       string
	Tags                     []Tag `json:"tags,omitempty"`
	serviceTagsForPropagate  []Tag
	PlacementConstraints     []PlacementConstraint          `json:"placementConstraints,omitempty"`
	PlacementStrategy        []PlacementStrategy            `json:"placementStrategy,omitempty"`
	VolumeConfigurations     []VolumeConfiguration          `json:"volumeConfigurations,omitempty"`
	CapacityProviderStrategy []CapacityProviderStrategyItem `json:"capacityProviderStrategy,omitempty"`
	Count                    int                            `json:"count,omitempty"`
	EnableECSManagedTags     bool                           `json:"enableECSManagedTags,omitempty"`
	EnableExecuteCommand     bool                           `json:"enableExecuteCommand,omitempty"`
}

// ListTaskDefinitionsInput holds optional filters for ListTaskDefinitions.
type ListTaskDefinitionsInput struct {
	FamilyPrefix string
	// Status filters by task definition status: "ACTIVE", "INACTIVE", or
	// "DELETE_IN_PROGRESS". Empty string matches only ACTIVE (AWS default).
	Status string
	// Sort is "ASC" (default) or "DESC"; see ListTaskDefinitionsFiltered.
	Sort string
}

// ---- Container instance and task set models ----

// ContainerInstance represents a registered ECS container instance.
type ContainerInstance struct {
	RegisteredAt time.Time `json:"registeredAt"`
	// InactiveAt is when DeregisterContainerInstance moved the instance to INACTIVE.
	InactiveAt time.Time `json:"inactiveAt,omitzero"`
	// AllocatedPorts tracks host ports currently reserved on this instance by
	// bridge/host-mode EC2-launch-type tasks, keyed by "<protocol>/<hostPort>"
	// (e.g. "tcp/51000") -- see host_ports.go. Not part of any real ECS wire
	// shape (AWS exposes reserved ports via DescribeContainerInstances'
	// remainingResources instead); this is purely gopherstack's internal
	// placement-bookkeeping, persisted additively so reservations survive a
	// restart instead of going stale.
	AllocatedPorts map[string]bool `json:"allocatedPorts,omitempty"`
	// RegisteredResources is the capacity the instance reported at registration; empty (legacy) means unmetered.
	RegisteredResources []Resource `json:"registeredResources,omitempty"`
	// RemainingResources is derived on read from RegisteredResources and the instance's live tasks.
	RemainingResources   []Resource   `json:"-"`
	VersionInfo          *VersionInfo `json:"versionInfo,omitempty"`
	ContainerInstanceArn string       `json:"containerInstanceArn"`
	EC2InstanceID        string       `json:"ec2InstanceId"`
	ClusterArn           string       `json:"clusterArn"`
	Status               string       `json:"status"`
	AgentUpdateStatus    string       `json:"agentUpdateStatus,omitempty"`
	// ManagedBy names the capacity provider whose scaler registered this instance.
	ManagedBy string `json:"managedBy,omitempty"`
	// Attributes is derived from the cluster attribute table on read.
	Attributes        []Attribute `json:"-"`
	Version           int64       `json:"version"`
	RunningTasksCount int         `json:"runningTasksCount"`
	PendingTasksCount int         `json:"pendingTasksCount"`
	AgentConnected    bool        `json:"agentConnected"`
}

// VersionInfo is the container agent and Docker version reported at registration.
type VersionInfo struct {
	AgentHash     string `json:"agentHash,omitempty"`
	AgentVersion  string `json:"agentVersion,omitempty"`
	DockerVersion string `json:"dockerVersion,omitempty"`
}

// ContainerInstanceDetails carries the optional RegisterContainerInstance members.
type ContainerInstanceDetails struct {
	VersionInfo *VersionInfo
	ManagedBy   string
	Resources   []Resource
	Attributes  []Attribute
	Tags        []Tag
}

// TaskSetScale specifies a scale for a task set.
type TaskSetScale struct {
	Unit  string  `json:"unit"`
	Value float64 `json:"value"`
}

// TaskSet represents an ECS task set within a service.
type TaskSet struct {
	NetworkConfiguration     *NetworkConfiguration          `json:"networkConfiguration,omitempty"`
	CreatedAt                time.Time                      `json:"createdAt"`
	UpdatedAt                time.Time                      `json:"updatedAt"`
	StabilityStatusAt        time.Time                      `json:"stabilityStatusAt"`
	Status                   string                         `json:"status"`
	TaskSetArn               string                         `json:"taskSetArn"`
	ID                       string                         `json:"id"`
	ServiceArn               string                         `json:"serviceArn"`
	ClusterArn               string                         `json:"clusterArn"`
	TaskDefinition           string                         `json:"taskDefinition"`
	ExternalID               string                         `json:"externalId,omitempty"`
	PlatformVersion          string                         `json:"platformVersion,omitempty"`
	LaunchType               string                         `json:"launchType,omitempty"`
	StabilityStatus          string                         `json:"stabilityStatus,omitempty"`
	Scale                    TaskSetScale                   `json:"scale"`
	LoadBalancers            []LoadBalancer                 `json:"loadBalancers,omitempty"`
	ServiceRegistries        []ServiceRegistry              `json:"serviceRegistries,omitempty"`
	CapacityProviderStrategy []CapacityProviderStrategyItem `json:"capacityProviderStrategy,omitempty"`
}

// Session represents an ECS Exec interactive session.
type Session struct {
	SessionID  string `json:"sessionId"`
	StreamURL  string `json:"streamUrl"`
	TokenValue string `json:"tokenValue"`
}

// ExecuteCommandOutput is the output from ExecuteCommand.
type ExecuteCommandOutput struct {
	Session       Session `json:"session"`
	ClusterArn    string  `json:"clusterArn"`
	ContainerArn  string  `json:"containerArn"`
	ContainerName string  `json:"containerName"`
	TaskArn       string  `json:"taskArn"`
	Interactive   bool    `json:"interactive"`
}

// CreateTaskSetInput holds input for CreateTaskSet.
type CreateTaskSetInput struct {
	NetworkConfiguration     *NetworkConfiguration
	Scale                    *TaskSetScale
	Cluster                  string
	Service                  string
	TaskDefinition           string
	ExternalID               string
	PlatformVersion          string
	LaunchType               string
	LoadBalancers            []LoadBalancer
	ServiceRegistries        []ServiceRegistry
	CapacityProviderStrategy []CapacityProviderStrategyItem
	Tags                     []Tag
}
