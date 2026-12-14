package ecs

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
)

const (
	deploymentRolloutStateInProgress = "IN_PROGRESS"
	deploymentRolloutStateCompleted  = "COMPLETED"
	deploymentRolloutStateFailed     = "FAILED"
)

// validateDeploymentController returns an error for unsupported controller types.
func validateDeploymentController(dc *DeploymentController) error {
	if dc == nil {
		return nil
	}

	switch strings.ToUpper(dc.Type) {
	case deploymentControllerRolling, "":
		return nil
	case deploymentControllerExternal:
		return nil
	case deploymentControllerCodeDeploy:
		return fmt.Errorf(
			"%w: CODE_DEPLOY deployment controller is not supported; use ROLLING or EXTERNAL",
			ErrInvalidParameter,
		)
	default:
		return fmt.Errorf(
			"%w: unknown deployment controller type %q; valid values: ROLLING, EXTERNAL",
			ErrInvalidParameter, dc.Type,
		)
	}
}

// serviceRevisionArnFor derives the ARN of the service revision captured by a
// deployment from the owning service's ARN, following the
// arn:aws:ecs:region:account:service-revision/cluster/service/id scheme.
func serviceRevisionArnFor(svc *Service, revisionID string) string {
	return strings.Replace(svc.ServiceArn, ":service/", ":service-revision/", 1) + "/" + revisionID
}

// newPrimaryDeployment builds the initial PRIMARY deployment for a newly created service.
func newPrimaryDeployment(svc *Service) Deployment {
	now := float64UnixNow()
	revisionID := uuid.NewString()

	return Deployment{
		ID:                   "ecs-svc/" + uuid.NewString(),
		Status:               deploymentStatusPrimary,
		TaskDefinition:       svc.TaskDefinition,
		LaunchType:           svc.LaunchType,
		PlatformVersion:      deploymentPlatformVersion(svc),
		RolloutState:         deploymentRolloutStateInProgress,
		RolloutStateReason:   "ECS deployment ecs-svc created.",
		ServiceRevisionArn:   serviceRevisionArnFor(svc, revisionID),
		DesiredCount:         svc.DesiredCount,
		CreatedAt:            &now,
		UpdatedAt:            &now,
		VolumeConfigurations: svc.VolumeConfigurations,
	}
}

func deploymentPlatformVersion(svc *Service) string {
	if svc.PlatformVersion != "" {
		return svc.PlatformVersion
	}

	return platformVersionLatest
}

// newActiveDeployment builds a new primary deployment on service update.
// The previous PRIMARY deployment is expected to be demoted to ACTIVE separately.
func newActiveDeployment(svc *Service) Deployment {
	now := float64UnixNow()
	revisionID := uuid.NewString()

	return Deployment{
		ID:                   "ecs-svc/" + uuid.NewString(),
		Status:               deploymentStatusPrimary,
		TaskDefinition:       svc.TaskDefinition,
		LaunchType:           svc.LaunchType,
		PlatformVersion:      deploymentPlatformVersion(svc),
		RolloutState:         deploymentRolloutStateInProgress,
		RolloutStateReason:   "ECS deployment ecs-svc created.",
		ServiceRevisionArn:   serviceRevisionArnFor(svc, revisionID),
		DesiredCount:         svc.DesiredCount,
		CreatedAt:            &now,
		UpdatedAt:            &now,
		VolumeConfigurations: svc.VolumeConfigurations,
	}
}

// buildServiceRevision projects a service's current configuration and a specific
// deployment record into the ServiceRevision shape returned by DescribeServiceRevisions.
func buildServiceRevision(svc *Service, d Deployment) ServiceRevision {
	return ServiceRevision{
		CapacityProviderStrategy:    svc.CapacityProviderStrategy,
		ClusterArn:                  svc.ClusterArn,
		CreatedAt:                   d.CreatedAt,
		LaunchType:                  d.LaunchType,
		LoadBalancers:               svc.LoadBalancers,
		NetworkConfiguration:        svc.NetworkConfiguration,
		Monitoring:                  svc.Monitoring,
		PlatformVersion:             d.PlatformVersion,
		ServiceArn:                  svc.ServiceArn,
		ServiceConnectConfiguration: svc.ServiceConnectConfiguration,
		ServiceRegistries:           svc.ServiceRegistries,
		GatewayConnectors:           svc.GatewayConnectors,
		ServiceRevisionArn:          d.ServiceRevisionArn,
		TaskDefinition:              d.TaskDefinition,
	}
}

// createServiceDefaults resolves CreateServiceInput's own documented
// per-field defaults for launchType, schedulingStrategy, propagateTags, and
// AvailabilityZoneRebalancing (which defaults to ENABLED when unspecified).
func createServiceDefaults(input CreateServiceInput) (string, string, string, string) {
	launchType := input.LaunchType
	if launchType == "" {
		launchType = launchTypeFargate
	}

	schedulingStrategy := input.SchedulingStrategy
	if schedulingStrategy == "" {
		schedulingStrategy = "REPLICA"
	}

	propagateTags := input.PropagateTags
	if propagateTags == "" {
		propagateTags = propagateTagsNone
	}

	azRebalancing := input.AvailabilityZoneRebalancing
	if azRebalancing == "" {
		azRebalancing = azRebalancingEnabled
	}

	return launchType, schedulingStrategy, propagateTags, azRebalancing
}

// resolveServiceTaskDefinitionArnLocked resolves taskDefinition to its ARN,
// or returns "" when taskDefinition is empty (an EXTERNAL-controller
// service, already validated as allowed to omit it -- see CreateService's
// isExternal check). Must be called with the backend lock held.
func (b *InMemoryBackend) resolveServiceTaskDefinitionArnLocked(taskDefinition string) (string, error) {
	if taskDefinition == "" {
		return "", nil
	}

	td, err := b.findTaskDefinitionLocked(taskDefinition)
	if err != nil {
		return "", err
	}

	return td.TaskDefinitionArn, nil
}

// sweepServiceTransitionsLocked advances services past their modeled DRAINING
// deadline to INACTIVE, then evicts services that have sat INACTIVE past
// inactiveServiceTTL. This backend has no background goroutine for service
// deletion lifecycle, so both transitions are lazily evaluated here at the
// top of every op that reads or gates on service status -- the same pattern
// services/dax/clusters.go's sweepClusterTransitionsLocked uses. Caller must
// hold the write lock.
func (b *InMemoryBackend) sweepServiceTransitionsLocked(now time.Time) {
	var evict []*Service

	for _, svc := range b.services.All() {
		if svc.Status == statusDraining && !svc.DrainDeadline.IsZero() && !now.Before(svc.DrainDeadline) {
			svc.Status = statusInactive
			svc.DrainDeadline = time.Time{}
			svc.InactiveAt = now
		}

		if svc.Status == statusInactive && !svc.InactiveAt.IsZero() && now.Sub(svc.InactiveAt) >= inactiveServiceTTL {
			evict = append(evict, svc)
		}
	}

	b.advanceAllDeploymentLifecyclesLocked(now)

	for _, svc := range evict {
		b.services.Delete(servicesKeyFn(svc))
		delete(b.serviceIndex, svcRef{cluster: clusterKey(svc.ClusterArn), name: svc.ServiceName})
	}
}

func validateCreateServiceInput(input *CreateServiceInput) error {
	if err := validateServiceBasics(input.ServiceName, input.DesiredCount); err != nil {
		return err
	}

	if err := validateDeploymentController(input.DeploymentController); err != nil {
		return err
	}

	return validateGatewayConnectors(input.GatewayConnectors)
}

// CreateService creates a new ECS service.
func (b *InMemoryBackend) CreateService(input CreateServiceInput) (*Service, error) {
	if err := validateCreateServiceInput(&input); err != nil {
		return nil, err
	}

	// CreateServiceInput.TaskDefinition doc comment (ecs@v1.96.0
	// api_op_CreateService.go): "A task definition must be specified if the
	// service uses either the ECS or CODE_DEPLOY deployment controllers" --
	// EXTERNAL services manage their task definition per task set instead.
	isExternal := input.DeploymentController != nil &&
		strings.EqualFold(input.DeploymentController.Type, deploymentControllerExternal)
	if input.TaskDefinition == "" && !isExternal {
		return nil, fmt.Errorf("%w: taskDefinition is required", ErrInvalidParameter)
	}

	if err := validateServiceConfig(input.PlatformVersion, input.DeploymentConfiguration); err != nil {
		return nil, err
	}

	clusterName := clusterKey(b.resolveCluster(input.Cluster))

	b.mu.Lock("CreateService")
	defer b.mu.Unlock()

	b.sweepServiceTransitionsLocked(time.Now())
	b.ensureClusterLocked(clusterName)

	if !b.clusters.Has(clusterName) {
		return nil, fmt.Errorf("%w: Cluster not found", ErrClusterNotFound)
	}

	// api_op_DeleteService.go: "If you attempt to create a new service with
	// the same name as an existing service in either ACTIVE or DRAINING
	// status, you receive an error" -- an INACTIVE existing service does not
	// block re-creation under the same name.
	if existing, ok := b.services.Get(scopedKey(clusterName, input.ServiceName)); ok &&
		existing.Status != statusInactive {
		if input.ClientToken != "" && existing.ClientToken == input.ClientToken {
			cp := cloneServiceForSnapshot(existing)
			cp.Tags = copyTags(b.resourceTags[resourceTagKey(existing.ServiceArn)])

			return &cp, nil
		}

		return nil, fmt.Errorf("%w: service %s already exists", ErrInvalidParameter, input.ServiceName)
	}

	if err := b.validateServiceReferencesLocked(input.CapacityProviderStrategy, input.ServiceRegistries); err != nil {
		return nil, err
	}

	taskDefinitionArn, err := b.resolveCheckedServiceTaskDefLocked(input.TaskDefinition, input.VolumeConfigurations)
	if err != nil {
		return nil, err
	}

	svc := b.newServiceLocked(clusterName, input, taskDefinitionArn)

	svc.Deployments = []Deployment{newPrimaryDeployment(svc)}

	b.services.Put(svc)
	b.serviceIndex[svcRef{cluster: clusterName, name: input.ServiceName}] = true
	b.reconcileGatewayRoutesLocked(svc)

	b.addServiceRevisionLocked(svc)
	b.syncServiceDeploymentsLocked(svc)

	// Mirror tags into the resourceTags side map so TagResource/UntagResource/
	// ListTagsForResource (and DescribeServices with Include=[TAGS], which reads
	// tags from this map -- see enrichService below) see the tags applied at
	// creation; svc.Tags and resourceTags are independent copies that must stay
	// synchronized.
	if len(input.Tags) > 0 {
		b.setResourceTagsLocked(svc.ServiceArn, input.Tags)
	}

	cp := cloneServiceForSnapshot(svc)
	cp.Tags = copyTags(b.resourceTags[resourceTagKey(svc.ServiceArn)])

	return &cp, nil
}

// newServiceLocked builds the Service record for CreateService.
func (b *InMemoryBackend) newServiceLocked(
	clusterName string,
	input CreateServiceInput,
	taskDefinitionArn string,
) *Service {
	launchType, schedulingStrategy, propagateTags, azRebalancing := createServiceDefaults(input)

	return &Service{
		CreatedAt: time.Now(),
		ServiceArn: arn.Build(
			"ecs",
			b.region,
			b.accountID,
			fmt.Sprintf("service/%s/%s", clusterName, input.ServiceName),
		),
		ServiceName: input.ServiceName,
		ClusterArn: arn.Build(
			"ecs",
			b.region,
			b.accountID,
			fmt.Sprintf("cluster/%s", clusterName),
		),
		TaskDefinition:                taskDefinitionArn,
		Status:                        statusActive,
		LaunchType:                    launchType,
		SchedulingStrategy:            schedulingStrategy,
		PropagateTags:                 propagateTags,
		AvailabilityZoneRebalancing:   azRebalancing,
		PlatformVersion:               input.PlatformVersion,
		RoleArn:                       input.RoleArn,
		ClientToken:                   input.ClientToken,
		EnableECSManagedTags:          input.EnableECSManagedTags,
		Tags:                          input.Tags,
		LoadBalancers:                 input.LoadBalancers,
		ServiceRegistries:             input.ServiceRegistries,
		GatewayConnectors:             input.GatewayConnectors,
		DeploymentConfiguration:       input.DeploymentConfiguration.withAWSDefaults(),
		DeploymentController:          input.DeploymentController,
		NetworkConfiguration:          input.NetworkConfiguration,
		CapacityProviderStrategy:      input.CapacityProviderStrategy,
		PlacementConstraints:          input.PlacementConstraints,
		PlacementStrategy:             input.PlacementStrategy,
		ServiceConnectConfiguration:   input.ServiceConnectConfiguration,
		HealthCheckGracePeriodSeconds: healthCheckGracePeriodOrDefault(input.HealthCheckGracePeriodSeconds),
		Monitoring:                    input.Monitoring,
		DesiredCount:                  input.DesiredCount,
		EnableExecuteCommand:          input.EnableExecuteCommand,
		VolumeConfigurations:          input.VolumeConfigurations,
	}
}

// DescribeServices returns services for the given cluster, optionally filtered by name.
// Unknown service names are returned as failures, not errors, matching AWS behaviour.
func (b *InMemoryBackend) DescribeServices(
	cluster string,
	serviceNames []string,
) ([]Service, []Failure, error) {
	clusterName := clusterKey(b.resolveCluster(cluster))

	b.mu.Lock("DescribeServices")
	defer b.mu.Unlock()

	b.sweepServiceTransitionsLocked(time.Now())

	if !b.clusters.Has(clusterName) {
		return nil, nil, fmt.Errorf("%w: %s", ErrClusterNotFound, cluster)
	}

	if len(serviceNames) == 0 {
		svcs := b.servicesByCluster.Get(clusterName)
		out := make([]Service, 0, len(svcs))
		for _, s := range svcs {
			out = append(out, b.enrichService(s, clusterName))
		}

		return out, nil, nil
	}

	out := make([]Service, 0, len(serviceNames))
	failures := make([]Failure, 0, len(serviceNames))

	for _, name := range serviceNames {
		// Support ARN lookup by extracting the service name.
		key := serviceKey(name)

		s, found := b.services.Get(scopedKey(clusterName, key))
		if !found {
			failures = append(failures, Failure{
				Arn:    name,
				Reason: statusMissing,
				Detail: fmt.Sprintf("service %s not found", name),
			})

			continue
		}

		out = append(out, b.enrichService(s, clusterName))
	}

	return out, failures, nil
}

// DescribeServiceRevisions returns the service revisions captured by past and
// current deployments across all clusters that match the given ARNs.
// Unknown ARNs are reported as failures, matching AWS behaviour for batch describes.
func (b *InMemoryBackend) DescribeServiceRevisions(arns []string) ([]ServiceRevision, []Failure) {
	b.mu.RLock("DescribeServiceRevisions")
	defer b.mu.RUnlock()

	byArn := make(map[string]ServiceRevision)

	for _, svc := range b.services.All() {
		for _, d := range svc.Deployments {
			if d.ServiceRevisionArn == "" {
				continue
			}

			byArn[d.ServiceRevisionArn] = buildServiceRevision(svc, d)
		}
	}

	out := make([]ServiceRevision, 0, len(arns))
	failures := make([]Failure, 0)

	for _, arn := range arns {
		rev, ok := byArn[arn]
		if !ok {
			failures = append(failures, Failure{
				Arn:    arn,
				Reason: statusMissing,
				Detail: fmt.Sprintf("service revision %s not found", arn),
			})

			continue
		}

		out = append(out, rev)
	}

	return out, failures
}

// serviceKey extracts service name from an ARN or returns name as-is.
func serviceKey(serviceRef string) string {
	for i := len(serviceRef) - 1; i >= 0; i-- {
		if serviceRef[i] == '/' {
			return serviceRef[i+1:]
		}
	}

	return serviceRef
}

// enrichService fills in runtime-computed counts for a service and
// updates each deployment's RunningCount/PendingCount + RolloutState.
// Must be called with at least an RLock held.
func (b *InMemoryBackend) enrichService(s *Service, clusterName string) Service {
	cp := *s

	running := 0
	pending := 0

	var liveTasks []*Task

	for _, t := range b.tasksByCluster.Get(clusterName) {
		if t.Group == "service:"+s.ServiceName {
			switch t.LastStatus {
			case statusRunning:
				running++
				liveTasks = append(liveTasks, t)
			case statusPending, statusProvisioning, statusActivating:
				pending++
				liveTasks = append(liveTasks, t)
			}
		}
	}

	cp.RunningCount = running
	cp.PendingCount = pending

	// Update per-deployment counts and advance RolloutState to COMPLETED
	// when the PRIMARY deployment has reached its desired count.
	deployments := make([]Deployment, len(s.Deployments))

	for i, d := range s.Deployments {
		d.RunningCount, d.PendingCount = 0, 0

		for _, t := range liveTasks {
			if !deploymentOwnsTask(s.Deployments, i, t) {
				continue
			}

			if t.LastStatus == statusRunning {
				d.RunningCount++
			} else {
				d.PendingCount++
			}
		}

		if d.Status == deploymentStatusPrimary &&
			d.RolloutState == deploymentRolloutStateInProgress &&
			!b.lifecycleHoldsLocked(s, d) &&
			d.RunningCount >= d.DesiredCount && d.DesiredCount > 0 {
			d.RolloutState = deploymentRolloutStateCompleted
			d.RolloutStateReason = fmt.Sprintf(
				"ECS deployment ecs-svc completed. %d out of %d tasks running.",
				d.RunningCount, d.DesiredCount,
			)
		}

		deployments[i] = d
	}

	cp.Deployments = deployments

	return cp
}

func applyServiceBindingUpdates(svc *Service, input UpdateServiceInput) {
	if len(input.LoadBalancers) > 0 {
		svc.LoadBalancers = input.LoadBalancers
	}

	if len(input.ServiceRegistries) > 0 {
		svc.ServiceRegistries = input.ServiceRegistries
	}

	if input.GatewayConnectors != nil {
		svc.GatewayConnectors = input.GatewayConnectors
	}
}

func applyServiceConfigUpdates(svc *Service, input UpdateServiceInput) {
	if len(input.CapacityProviderStrategy) > 0 {
		svc.CapacityProviderStrategy = input.CapacityProviderStrategy
	}

	if len(input.PlacementConstraints) > 0 {
		svc.PlacementConstraints = input.PlacementConstraints
	}

	if len(input.PlacementStrategy) > 0 {
		svc.PlacementStrategy = input.PlacementStrategy
	}

	if input.ServiceConnectConfiguration != nil {
		svc.ServiceConnectConfiguration = input.ServiceConnectConfiguration
	}

	if input.NetworkConfiguration != nil {
		svc.NetworkConfiguration = input.NetworkConfiguration
	}

	if input.PropagateTags != "" {
		svc.PropagateTags = input.PropagateTags
	}

	applyServiceBindingUpdates(svc, input)

	if input.PlatformVersion != "" {
		svc.PlatformVersion = input.PlatformVersion
	}

	if input.EnableECSManagedTags != nil {
		svc.EnableECSManagedTags = *input.EnableECSManagedTags
	}

	if input.EnableExecuteCommand != nil {
		svc.EnableExecuteCommand = *input.EnableExecuteCommand
	}

	// UpdateServiceInput.AvailabilityZoneRebalancing's own doc comment: "For
	// update service requests, when no value is specified ... Amazon ECS
	// defaults to the existing service's AvailabilityZoneRebalancing value" --
	// so an empty input leaves svc.AvailabilityZoneRebalancing untouched.
	if input.AvailabilityZoneRebalancing != "" {
		svc.AvailabilityZoneRebalancing = input.AvailabilityZoneRebalancing
	}

	if input.HealthCheckGracePeriodSeconds != nil {
		svc.HealthCheckGracePeriodSeconds = input.HealthCheckGracePeriodSeconds
	}

	if input.Monitoring != nil {
		svc.Monitoring = input.Monitoring
	}
}

// healthCheckGracePeriodOrDefault applies CreateServiceInput's own doc
// comment, which states that if a grace period value isn't specified, the
// default value of 0 is used.
func healthCheckGracePeriodOrDefault(v *int) *int {
	if v != nil {
		return v
	}

	zero := 0

	return &zero
}

// UpdateService updates an existing ECS service.
func (b *InMemoryBackend) UpdateService(input UpdateServiceInput) (*Service, error) {
	if input.Service == "" {
		return nil, fmt.Errorf("%w: service is required", ErrInvalidParameter)
	}

	if err := validateServiceConfig(input.PlatformVersion, input.DeploymentConfiguration); err != nil {
		return nil, err
	}

	clusterName := clusterKey(b.resolveCluster(input.Cluster))
	serviceKey := serviceKey(input.Service)

	b.mu.Lock("UpdateService")
	defer b.mu.Unlock()

	if !b.clusters.Has(clusterName) {
		return nil, fmt.Errorf("%w: %s", ErrClusterNotFound, input.Cluster)
	}

	svc, ok := b.services.Get(scopedKey(clusterName, serviceKey))
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrServiceNotFound, input.Service)
	}

	if err := b.validateServiceReferencesLocked(input.CapacityProviderStrategy, input.ServiceRegistries); err != nil {
		return nil, err
	}

	if err := validateGatewayConnectors(input.GatewayConnectors); err != nil {
		return nil, err
	}

	if input.DesiredCount != nil {
		svc.DesiredCount = *input.DesiredCount
	}

	rotateDeployment, err := b.applyServiceTaskDefAndVolumesLocked(svc, input)
	if err != nil {
		return nil, err
	}

	// UpdateServiceInput.ForceNewDeployment's own doc comment: "you can use
	// this option to start a new deployment with no service definition
	// changes" -- so a deployment must be rotated even when TaskDefinition
	// wasn't itself changed, reusing the service's current one.
	if input.PlatformVersion != "" && input.PlatformVersion != svc.PlatformVersion {
		svc.PlatformVersion = input.PlatformVersion
		rotateDeployment = true
	}

	if rotateDeployment || input.ForceNewDeployment {
		// Create a new PRIMARY deployment and demote the old one to ACTIVE.
		svc.Deployments = rotatePrimaryDeployment(svc)
	}

	if input.DeploymentConfiguration != nil {
		svc.DeploymentConfiguration = input.DeploymentConfiguration
	}

	oldRegistries := svc.ServiceRegistries

	applyServiceConfigUpdates(svc, input)

	if len(input.ServiceRegistries) > 0 {
		b.moveServiceRegistrationsLocked(clusterName, svc, oldRegistries)
	}

	b.reconcileGatewayRoutesLocked(svc)

	b.addServiceRevisionLocked(svc)
	b.syncServiceDeploymentsLocked(svc)

	cp := cloneServiceForSnapshot(svc)
	// resourceTags (kept in sync by TagResource/UntagResource) is authoritative,
	// not the creation-time svc.Tags snapshot -- see CreateService.
	cp.Tags = copyTags(b.resourceTags[resourceTagKey(svc.ServiceArn)])

	return &cp, nil
}

// rotatePrimaryDeployment demotes the existing PRIMARY deployment to ACTIVE and
// prepends a fresh PRIMARY for the new task definition.
func rotatePrimaryDeployment(svc *Service) []Deployment {
	deployments := make([]Deployment, 0, len(svc.Deployments)+1)
	newPrimary := newActiveDeployment(svc)
	deployments = append(deployments, newPrimary)

	for _, d := range svc.Deployments {
		if d.Status == deploymentStatusPrimary {
			d.Status = statusActive
		}

		deployments = append(deployments, d)
	}

	return deployments
}

// DeleteService removes a service from the cluster.
func (b *InMemoryBackend) DeleteService(cluster, serviceName string, force ...bool) (*Service, error) {
	clusterName := clusterKey(b.resolveCluster(cluster))
	key := serviceKey(serviceName)
	forced := len(force) > 0 && force[0]

	b.mu.Lock("DeleteService")
	defer b.mu.Unlock()

	b.sweepServiceTransitionsLocked(time.Now())

	if !b.clusters.Has(clusterName) {
		return nil, fmt.Errorf("%w: %s", ErrClusterNotFound, cluster)
	}

	svc, ok := b.services.Get(scopedKey(clusterName, key))
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrServiceNotFound, serviceName)
	}

	// Already draining/inactive from a prior DeleteService call -- idempotent
	// no-op, matching CloudFormation DeleteStack's treatment of an
	// already-deleted resource rather than re-arming the drain deadline.
	if svc.Status == statusDraining || svc.Status == statusInactive {
		cp := cloneServiceForSnapshot(svc)
		cp.Tags = copyTags(b.resourceTags[resourceTagKey(svc.ServiceArn)])

		return &cp, nil
	}

	if !forced && (svc.DesiredCount != 0 || svc.RunningCount != 0) {
		return nil, fmt.Errorf(
			"%w: the service %s is still active (desiredCount=%d, runningCount=%d); "+
				"update it to a desired count of zero or delete with force",
			ErrInvalidParameter, serviceName, svc.DesiredCount, svc.RunningCount,
		)
	}

	// Capture the authoritative tags before deleteResourceTagsLocked below
	// clears the resourceTags side-map entry, so the deleted-service snapshot
	// returned to the caller still reflects the tags that were in effect
	// (matching real AWS, which echoes the deleted resource's tags on
	// DeleteService, not an empty set).
	tags := copyTags(b.resourceTags[resourceTagKey(svc.ServiceArn)])

	// api_op_DeleteService.go: "the service status moves from ACTIVE to
	// DRAINING, and the service is no longer visible in ... ListServices...
	// After all tasks have transitioned to either STOPPING or STOPPED
	// status, the service status moves from DRAINING to INACTIVE." This
	// backend already requires RunningCount==0 to reach here unforced, so it
	// models the DRAINING window as a fixed lazy delay (serviceDrainDelay)
	// rather than gating on task convergence. The service record itself is
	// kept (not removed from b.services) so DescribeServices keeps reporting
	// it, matching real AWS's "still viewable" DRAINING/INACTIVE behavior.
	svc.Status = statusDraining
	svc.DrainDeadline = time.Now().Add(serviceDrainDelay)
	b.deregisterServiceFromCloudMapLocked(clusterName, svc)
	b.reconcileGatewayRoutesLocked(svc)
	b.deleteTaskSetsForServiceLocked(svc.ServiceArn)
	b.deleteServiceDeploymentsForServiceLocked(svc.ServiceArn)
	b.deleteResourceTagsLocked(svc.ServiceArn)

	cp := cloneServiceForSnapshot(svc)
	cp.Tags = tags

	return &cp, nil
}

// getServicesForReconciler returns a snapshot of all services for the reconciler.
// Uses the flat serviceIndex for O(len) single-pass iteration without nested loops
// or a pre-counting pass.
func (b *InMemoryBackend) getServicesForReconciler() []serviceSnapshot {
	b.mu.RLock("GetServicesForReconciler")
	defer b.mu.RUnlock()

	out := make([]serviceSnapshot, 0, len(b.serviceIndex))
	runningByCluster := make(map[string]map[string]int)

	for ref := range b.serviceIndex {
		svc, ok := b.services.Get(scopedKey(ref.cluster, ref.name))
		if !ok {
			continue
		}

		counts, seen := runningByCluster[ref.cluster]
		if !seen {
			counts = b.runningTasksByGroupLocked(ref.cluster)
			runningByCluster[ref.cluster] = counts
		}

		out = append(out, serviceSnapshot{
			clusterName: ref.cluster,
			service:     cloneServiceForSnapshot(svc),
			running:     counts["service:"+ref.name],
			rolling:     b.rollingPlanLocked(ref.cluster, svc),
		})
	}

	return out
}

// runningTasksByGroupLocked counts RUNNING tasks per group in one pass over the
// cluster. Must be called with at least the read lock held.
func (b *InMemoryBackend) runningTasksByGroupLocked(clusterName string) map[string]int {
	counts := make(map[string]int)

	for _, t := range b.tasksByCluster.Get(clusterName) {
		if t.LastStatus == statusRunning || isLaunchingStatus(t.LastStatus) {
			counts[t.Group]++
		}
	}

	return counts
}

// cloneServiceForSnapshot copies svc for use outside the lock. `*svc` alone is
// not enough: Deployments is written in place by element (see
// recordServiceTaskFailureLocked's `svc.Deployments[idx].FailedTasks++` and
// evaluateCircuitBreakerLocked's `dep.RolloutState = ...`), so a shallow copy's
// Deployments slice would still alias the live backing array the reconciler
// reads from unlocked -- exactly the class of race gopherstack-urw6 audits for.
// Must be called with at least the read lock held.
func cloneServiceForSnapshot(svc *Service) Service {
	cp := *svc
	cp.Deployments = append([]Deployment(nil), svc.Deployments...)

	return cp
}

// serviceSnapshot is a point-in-time copy of a service for the reconciler.
type serviceSnapshot struct {
	clusterName string
	rolling     rollingPlan
	service     Service
	running     int
}

// CountRunningTasksForService counts running tasks for a service on a cluster.
func (b *InMemoryBackend) CountRunningTasksForService(clusterName, serviceName string) int {
	b.mu.RLock("CountRunningTasksForService")
	defer b.mu.RUnlock()

	count := 0
	group := "service:" + serviceName

	for _, t := range b.tasksByCluster.Get(clusterName) {
		if t.Group == group && t.LastStatus == statusRunning {
			count++
		}
	}

	return count
}

// StartTaskForService launches a task on behalf of a service.
// It reads the service's PropagateTags, Tags, and EnableECSManagedTags settings so
// that tasks spawned by the reconciler honour the same tag propagation as tasks
// started directly via RunTask.
func (b *InMemoryBackend) StartTaskForService(
	clusterName, serviceName, taskDefinitionArn string,
) error {
	_, err := b.startServiceTask(clusterName, serviceName, taskDefinitionArn)

	return err
}

func (b *InMemoryBackend) startServiceTask(
	clusterName, serviceName, taskDefinitionArn string,
) (string, error) {
	// Snapshot service config without holding the lock during RunTask.
	var svcPropagateTags string
	var svcTags []Tag
	var svcEnableExec, svcManagedTags bool
	var svcPlatformVersion string
	var svcLaunchType string
	var svcPlacementConstraints []PlacementConstraint
	var svcPlacementStrategy []PlacementStrategy
	var startedBy string
	var svcVolumes []VolumeConfiguration

	func() {
		b.mu.RLock("StartTaskForService-svcSnap")
		defer b.mu.RUnlock()

		if svc, found := b.services.Get(scopedKey(clusterName, serviceName)); found {
			if idx := primaryDeploymentIndex(svc); idx >= 0 {
				startedBy = svc.Deployments[idx].ID
			}

			svcPropagateTags = svc.PropagateTags
			// resourceTags (kept in sync by TagResource/UntagResource) is
			// authoritative, not the creation-time svc.Tags snapshot -- see
			// CreateService. A PropagateTags=SERVICE task must inherit the
			// service's CURRENT tags, including any applied via TagResource
			// after creation, not just the tags supplied at CreateService time.
			svcTags = copyTags(b.resourceTags[resourceTagKey(svc.ServiceArn)])
			svcEnableExec = svc.EnableExecuteCommand
			svcManagedTags = svc.EnableECSManagedTags
			svcPlatformVersion = svc.PlatformVersion
			svcLaunchType = svc.LaunchType
			svcPlacementConstraints = svc.PlacementConstraints
			svcPlacementStrategy = svc.PlacementStrategy
			svcVolumes = svc.VolumeConfigurations
		}
	}()

	tasks, failures, err := b.RunTask(RunTaskInput{
		Cluster:                 clusterName,
		TaskDefinition:          taskDefinitionArn,
		Count:                   1,
		Group:                   "service:" + serviceName,
		StartedBy:               startedBy,
		LaunchType:              svcLaunchType,
		PropagateTags:           svcPropagateTags,
		serviceNameForTags:      serviceName,
		serviceTagsForPropagate: svcTags,
		EnableExecuteCommand:    svcEnableExec,
		EnableECSManagedTags:    svcManagedTags,
		PlatformVersion:         svcPlatformVersion,
		PlacementConstraints:    svcPlacementConstraints,
		PlacementStrategy:       svcPlacementStrategy,
		VolumeConfigurations:    svcVolumes,
	})
	if err != nil {
		return "", err
	}

	// Count==1 above, so RunTask returns either one task or one placement
	// failure (see createTaskEntriesLocked), never both.
	if len(tasks) == 0 && len(failures) > 0 {
		return "", fmt.Errorf(
			"%w for service %s: %s: %s",
			errTaskPlacementFailed, serviceName, failures[0].Reason, failures[0].Detail,
		)
	}

	if len(tasks) == 0 {
		return "", nil
	}

	return tasks[0].TaskArn, nil
}

// StopOldestServiceTask stops the oldest running task for a service.
func (b *InMemoryBackend) StopOldestServiceTask(clusterName, serviceName string) error {
	var (
		oldest      *Task
		instanceArn string
	)

	func() {
		b.mu.Lock("StopOldestServiceTask")
		defer b.mu.Unlock()

		group := "service:" + serviceName

		for _, t := range b.tasksByCluster.Get(clusterName) {
			if t.Group == group && t.LastStatus == statusRunning {
				if oldest == nil ||
					(t.StartedAt != nil && oldest.StartedAt != nil && t.StartedAt.Before(*oldest.StartedAt)) {
					oldest = t
				}
			}
		}

		if oldest == nil {
			return
		}

		now := time.Now()
		oldest.LastStatus = statusStopped
		oldest.DesiredStatus = statusStopped
		oldest.StoppedAt = &now
		oldest.StoppedReason = "service scale-in"
		oldest.StopCode = stopCodeServiceSchedulerInitiated
		syncContainerStatuses(oldest, nil)
		b.emitTaskStateLocked(oldest)
		b.deregisterTaskFromELBv2Locked(oldest, clusterName)
		b.deregisterTaskFromCloudMapLocked(oldest, clusterName)
		b.releaseTaskHostPortsLocked(clusterName, oldest)
		b.releaseTaskVolumesLocked(oldest)
		delete(b.lifecycle, oldest.TaskArn)

		// Decrement the cached running counter (scale-in always stops a running task).
		if c, _ := b.clusters.Get(clusterName); c != nil {
			c.RunningTasksCount--
		}

		instanceArn = oldest.ContainerInstanceArn
	}()

	if oldest == nil {
		return nil
	}

	taskArn := oldest.TaskArn

	// Docker API calls happen outside the lock so other backend operations are
	// not serialized behind potentially slow container stops.
	if b.runner != nil {
		_ = b.runner.StopTask(oldest)
	}

	func() {
		b.mu.Lock("StopOldestServiceTask-unindex")
		defer b.mu.Unlock()

		b.taskProtections.Delete(taskArn)
		b.unindexTaskFromInstance(clusterName, instanceArn, taskArn)

		if svc, ok := b.services.Get(scopedKey(clusterName, serviceName)); ok {
			b.addServiceEventLocked(svc, taskListMessage(serviceName, "stopped", []string{taskArn}))
		}
	}()

	return nil
}

// ListServicesByNamespace returns service ARNs whose Service Connect
// configuration is attached to the given Cloud Map namespace. Real
// ListServicesByNamespaceInput has no Cluster member at all -- "Tasks can
// connect to services across all of the clusters in the namespace"
// (api_op_ListServicesByNamespace.go doc comment) -- so this searches every
// cluster, not one scoped by a (fabricated) cluster parameter. Namespace
// matches against Service.ServiceConnectConfiguration.Namespace, the real
// field this op filters by; it is not a substring match against the
// service's own name, which has nothing to do with Service Connect
// namespaces.
func (b *InMemoryBackend) ListServicesByNamespace(namespace string) ([]string, error) {
	b.mu.RLock("ListServicesByNamespace")
	defer b.mu.RUnlock()

	all := b.services.All()
	out := make([]string, 0, len(all))

	for _, svc := range all {
		if svc.ServiceConnectConfiguration != nil && svc.ServiceConnectConfiguration.Namespace == namespace {
			out = append(out, svc.ServiceArn)
		}
	}

	return out, nil
}

// ListServices returns service ARNs for a cluster, optionally filtered by launch type and scheduling strategy.
func (b *InMemoryBackend) ListServices(
	cluster, launchType, schedulingStrategy string,
) ([]string, error) {
	clusterName := clusterKey(b.resolveCluster(cluster))

	b.mu.Lock("ListServices")
	defer b.mu.Unlock()

	b.sweepServiceTransitionsLocked(time.Now())

	if !b.clusters.Has(clusterName) {
		return nil, fmt.Errorf("%w: %s", ErrClusterNotFound, cluster)
	}

	svcs := b.servicesByCluster.Get(clusterName)
	arns := make([]string, 0, len(svcs))

	for _, svc := range svcs {
		// api_op_DeleteService.go: a DRAINING or INACTIVE service "is no
		// longer visible in ... the ListServices API operation".
		if svc.Status != statusActive {
			continue
		}

		if launchType != "" && svc.LaunchType != launchType {
			continue
		}

		if schedulingStrategy != "" && svc.SchedulingStrategy != schedulingStrategy {
			continue
		}

		arns = append(arns, svc.ServiceArn)
	}

	// Stable order so offset-based (cursor) pagination is consistent across calls;
	// b.services is a map, whose iteration order is otherwise random.
	sort.Strings(arns)

	return arns, nil
}

func validateServiceBasics(name string, desiredCount int) error {
	if name == "" {
		return fmt.Errorf("%w: serviceName is required", ErrInvalidParameter)
	}

	if desiredCount < 0 {
		return fmt.Errorf("%w: desiredCount must be greater than or equal to 0", ErrInvalidParameter)
	}

	return nil
}

// validateServiceVolumesLocked checks a service's volumeConfigurations against its task definition.
func (b *InMemoryBackend) validateServiceVolumesLocked(taskDefinitionArn string, cfgs []VolumeConfiguration) error {
	if taskDefinitionArn == "" {
		return nil
	}

	td, err := b.findTaskDefinitionLocked(taskDefinitionArn)
	if err != nil {
		return err
	}

	return b.checkVolumeConfigurations(td, cfgs, true)
}

// resolveCheckedServiceTaskDefLocked resolves a service's task definition ARN and checks its volumeConfigurations.
func (b *InMemoryBackend) resolveCheckedServiceTaskDefLocked(
	taskDefinition string, cfgs []VolumeConfiguration,
) (string, error) {
	arn, err := b.resolveServiceTaskDefinitionArnLocked(taskDefinition)
	if err != nil {
		return "", err
	}

	return arn, b.validateServiceVolumesLocked(arn, cfgs)
}

// applyServiceTaskDefAndVolumesLocked applies UpdateService's taskDefinition and volumeConfigurations and reports
// whether either calls for a new deployment.
func (b *InMemoryBackend) applyServiceTaskDefAndVolumesLocked(svc *Service, input UpdateServiceInput) (bool, error) {
	rotate := false
	taskDef := svc.TaskDefinition

	if input.TaskDefinition != nil {
		td, err := b.findTaskDefinitionLocked(*input.TaskDefinition)
		if err != nil {
			return false, err
		}

		taskDef = td.TaskDefinitionArn
		rotate = true
	}

	volumes := svc.VolumeConfigurations
	if len(input.VolumeConfigurations) > 0 {
		volumes = input.VolumeConfigurations
		rotate = true
	}

	if err := b.validateServiceVolumesLocked(taskDef, volumes); err != nil {
		return false, err
	}

	svc.TaskDefinition = taskDef
	svc.VolumeConfigurations = volumes

	return rotate, nil
}
