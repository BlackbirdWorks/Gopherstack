package sagemaker

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

const (
	routerStatusCreating  = "Creating"
	routerStatusInService = "InService"
	routerStatusUpdating  = "Updating"
	routerStatusDeleting  = "Deleting"

	routingStatusRoutable   = "Routable"
	routingStatusUnroutable = "Unroutable"
	routingStatusUnknown    = "Unknown"

	routingPreferenceLocalRegionFirst  = "LocalRegionFirst"
	routingPreferenceInstancePoolOrder = "InstancePoolOrder"

	routerMaxNameLen = 63
)

// RoutingDestination is an endpoint or inference component that serves a routing target.
type RoutingDestination struct {
	ResourceArn   string `json:"ResourceArn"`
	RoutingStatus string `json:"RoutingStatus,omitempty"`
}

// RoutingTargetNotificationConfig holds the SNS topics an async routing target publishes to.
type RoutingTargetNotificationConfig struct {
	ErrorTopic   string `json:"ErrorTopic,omitempty"`
	SuccessTopic string `json:"SuccessTopic,omitempty"`
}

// RoutingTargetAsyncOutputConfig is the S3 and notification configuration of an async routing target.
type RoutingTargetAsyncOutputConfig struct {
	NotificationConfig *RoutingTargetNotificationConfig `json:"NotificationConfig,omitempty"`
	S3FailurePath      string                           `json:"S3FailurePath"`
	S3OutputPath       string                           `json:"S3OutputPath"`
	KmsKeyID           string                           `json:"KmsKeyId,omitempty"`
}

// RoutingTargetAsyncClientConfig tunes how the router submits async requests.
type RoutingTargetAsyncClientConfig struct {
	MaxTimeInBacklogSeconds *int32 `json:"MaxTimeInBacklogSeconds,omitempty"`
}

// RoutingTargetAsyncConfig makes a routing target asynchronous.
type RoutingTargetAsyncConfig struct {
	OutputConfig *RoutingTargetAsyncOutputConfig `json:"OutputConfig"`
	ClientConfig *RoutingTargetAsyncClientConfig `json:"ClientConfig,omitempty"`
}

// RoutingTarget is a model served by an inference router and its destinations.
type RoutingTarget struct {
	AsyncInferenceConfig *RoutingTargetAsyncConfig `json:"AsyncInferenceConfig,omitempty"`
	Name                 string                    `json:"Name"`
	RoutingPreference    string                    `json:"RoutingPreference,omitempty"`
	Destinations         []RoutingDestination      `json:"Destinations"`
}

// InferenceRouter routes requests across endpoints and inference components.
type InferenceRouter struct {
	CreationTime     awstime.EpochTime `json:"CreationTime"`
	LastModifiedTime awstime.EpochTime `json:"LastModifiedTime"`
	Tags             map[string]string `json:"Tags,omitempty"`
	idemKey
	Arn            string          `json:"InferenceRouterArn"`
	Name           string          `json:"InferenceRouterName"`
	Status         string          `json:"Status"`
	StatusReason   string          `json:"StatusReason,omitempty"`
	RoutingTargets []RoutingTarget `json:"RoutingTargets"`
}

func inferenceRouterKey(v *InferenceRouter) string { return v.Name }

func cloneRoutingTargets(in []RoutingTarget) []RoutingTarget {
	out := make([]RoutingTarget, len(in))

	for i, t := range in {
		t.Destinations = slices.Clone(t.Destinations)
		out[i] = t
	}

	return out
}

func cloneInferenceRouter(r *InferenceRouter) *InferenceRouter {
	cp := *r
	cp.RoutingTargets = cloneRoutingTargets(r.RoutingTargets)

	return &cp
}

func (b *InMemoryBackend) inferenceRoutersStore(r string) *store.Table[InferenceRouter] {
	return regionTable(b.registry, b.inferenceRouters, "inferenceRouters", r, inferenceRouterKey)
}

func (b *InMemoryBackend) inferenceRoutersStoreRO(r string) *store.Table[InferenceRouter] {
	return regionTableRO(b.inferenceRouters, r, inferenceRouterKey)
}

// destinationRef is a destination ARN resolved to a resource kind and name.
type destinationRef struct {
	kind  string
	name  string
	local bool
}

// destinationLocal returns the endpoint or inference component name a destination ARN points at.
func (b *InMemoryBackend) destinationLocal(region, resourceARN string) destinationRef {
	r, account, ok := arnRegionAccount(resourceARN)
	if !ok {
		return destinationRef{}
	}

	for _, k := range []string{resourceNameEndpoint, "inference-component"} {
		if n, found := arnResource(resourceARN, k); found {
			return destinationRef{kind: k, name: n, local: r == region && account == b.accountID}
		}
	}

	return destinationRef{}
}

// validateRoutingTargetsLocked validates targets and rejects local endpoints of the wrong mode.
func (b *InMemoryBackend) validateRoutingTargetsLocked(region string, targets []RoutingTarget) error {
	if len(targets) == 0 {
		return validationErr("RoutingTargets is required")
	}

	seen := map[string]bool{}

	for _, t := range targets {
		if t.Name == "" || seen[t.Name] {
			return validationErr("routing target names are required and must be unique")
		}

		seen[t.Name] = true

		if t.RoutingPreference != "" && t.RoutingPreference != routingPreferenceLocalRegionFirst &&
			t.RoutingPreference != routingPreferenceInstancePoolOrder {
			return validationErr("unsupported RoutingPreference %q", t.RoutingPreference)
		}

		if err := b.validateAsyncConfig(t.AsyncInferenceConfig); err != nil {
			return err
		}

		if err := b.validateDestinationsLocked(region, t); err != nil {
			return err
		}
	}

	return nil
}

func (b *InMemoryBackend) validateAsyncConfig(c *RoutingTargetAsyncConfig) error {
	if c == nil {
		return nil
	}

	o := c.OutputConfig
	if o == nil || o.S3OutputPath == "" || o.S3FailurePath == "" {
		return validationErr("AsyncInferenceConfig.OutputConfig requires S3OutputPath and S3FailurePath")
	}

	return nil
}

func (b *InMemoryBackend) validateDestinationsLocked(region string, t RoutingTarget) error {
	if len(t.Destinations) == 0 {
		return validationErr("routing target %q requires at least one destination", t.Name)
	}

	seen := map[string]bool{}

	for _, d := range t.Destinations {
		dest := b.destinationLocal(region, d.ResourceArn)
		if dest.kind == "" || seen[d.ResourceArn] {
			return validationErr("destination %q must be a unique endpoint or inference component ARN", d.ResourceArn)
		}

		seen[d.ResourceArn] = true

		if dest.kind != resourceNameEndpoint || !dest.local {
			continue
		}

		ep, ok := b.endpointsStoreRO(region).Get(dest.name)
		if !ok {
			continue
		}

		if isAsync := ep.AsyncInferenceConfig != nil; isAsync != (t.AsyncInferenceConfig != nil) {
			return validationErr("endpoint %q does not match the mode of routing target %q", dest.name, t.Name)
		}
	}

	return nil
}

// routingStatus reports whether the router can reach a destination.
func (b *InMemoryBackend) routingStatus(region, resourceARN string) string {
	dest := b.destinationLocal(region, resourceARN)
	if !dest.local {
		return routingStatusUnknown
	}

	if dest.kind == resourceNameEndpoint {
		if ep, ok := b.endpointsStoreRO(region).Get(dest.name); ok && ep.EndpointStatus == statusInService {
			return routingStatusRoutable
		}

		return routingStatusUnroutable
	}

	if c, ok := b.inferenceComponentsStoreRO(region).
		Get(dest.name); ok &&
		c.InferenceComponentStatus == statusInService {
		return routingStatusRoutable
	}

	return routingStatusUnroutable
}

func normalizeRoutingTargets(in []RoutingTarget) []RoutingTarget {
	out := cloneRoutingTargets(in)

	for i := range out {
		if out[i].RoutingPreference == "" {
			out[i].RoutingPreference = routingPreferenceLocalRegionFirst
		}

		for j := range out[i].Destinations {
			out[i].Destinations[j].RoutingStatus = ""
		}
	}

	return out
}

// CreateInferenceRouterOptions holds CreateInferenceRouter input.
type CreateInferenceRouterOptions struct {
	Tags           map[string]string
	Idem           idemKey
	Name           string
	RoutingTargets []RoutingTarget
}

// CreateInferenceRouter creates an inference router in Creating status.
func (b *InMemoryBackend) CreateInferenceRouter(
	ctx context.Context,
	opts CreateInferenceRouterOptions,
) (string, error) {
	if len(opts.Name) > routerMaxNameLen || !resourceNamePattern.MatchString(opts.Name) {
		return "", validationErr(
			"InferenceRouterName must be 1 to %d alphanumeric or hyphen characters",
			routerMaxNameLen,
		)
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("CreateInferenceRouter")
	defer b.mu.Unlock()

	tbl := b.inferenceRoutersStore(region)

	if cur, ok := tbl.Get(opts.Name); ok {
		same, err := opts.Idem.matches(cur.idemKey)
		if err != nil {
			return "", err
		}

		if same {
			return cur.Arn, nil
		}

		return "", resourceInUse("inference router %q already exists", opts.Name)
	}

	if err := b.validateRoutingTargetsLocked(region, opts.RoutingTargets); err != nil {
		return "", err
	}

	now := awstime.NewEpochTime(time.Now())
	routerARN := arn.Build(sagemakerService, region, b.accountID, "inference-router/"+opts.Name)
	tbl.Put(&InferenceRouter{
		Arn:              routerARN,
		Name:             opts.Name,
		Status:           routerStatusCreating,
		RoutingTargets:   normalizeRoutingTargets(opts.RoutingTargets),
		Tags:             mergeTags(nil, opts.Tags),
		CreationTime:     now,
		LastModifiedTime: now,
		idemKey:          opts.Idem,
	})
	b.settleRouterLocked(region, opts.Name, routerStatusCreating)

	return routerARN, nil
}

func (b *InMemoryBackend) settleRouterLocked(region, name, from string) {
	b.advanceLocked("InferenceRouter.settle", func() {
		cur, ok := b.inferenceRoutersStore(region).Get(name)
		if !ok || cur.Status != from {
			return
		}

		cur.Status = routerStatusInService
		cur.LastModifiedTime = awstime.NewEpochTime(time.Now())
	})
}

// DescribeInferenceRouter returns a router with each destination's current routing status.
func (b *InMemoryBackend) DescribeInferenceRouter(ctx context.Context, name string) (*InferenceRouter, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("DescribeInferenceRouter")
	defer b.mu.RUnlock()

	r, ok := b.inferenceRoutersStoreRO(region).Get(name)
	if !ok {
		return nil, resourceNotFound("inference router", name)
	}

	cp := cloneInferenceRouter(r)

	for i := range cp.RoutingTargets {
		for j := range cp.RoutingTargets[i].Destinations {
			d := &cp.RoutingTargets[i].Destinations[j]
			d.RoutingStatus = b.routingStatus(region, d.ResourceArn)
		}
	}

	return cp, nil
}

// UpdateInferenceRouter replaces all routing targets.
func (b *InMemoryBackend) UpdateInferenceRouter(
	ctx context.Context,
	name string,
	targets []RoutingTarget,
) (string, error) {
	region := getRegion(ctx, b.region)

	b.mu.Lock("UpdateInferenceRouter")
	defer b.mu.Unlock()

	r, ok := b.inferenceRoutersStore(region).Get(name)
	if !ok {
		return "", resourceNotFound("inference router", name)
	}

	if r.Status != routerStatusInService {
		return "", conflictErr("inference router %q is %s", name, r.Status)
	}

	if err := b.validateRoutingTargetsLocked(region, targets); err != nil {
		return "", err
	}

	r.RoutingTargets = normalizeRoutingTargets(targets)
	r.Status = routerStatusUpdating
	r.LastModifiedTime = awstime.NewEpochTime(time.Now())
	b.settleRouterLocked(region, name, routerStatusUpdating)

	return r.Arn, nil
}

// DeleteInferenceRouter deletes a router; its destinations are untouched.
func (b *InMemoryBackend) DeleteInferenceRouter(ctx context.Context, name string) error {
	region := getRegion(ctx, b.region)

	b.mu.Lock("DeleteInferenceRouter")
	defer b.mu.Unlock()

	r, ok := b.inferenceRoutersStore(region).Get(name)
	if !ok {
		return resourceNotFound("inference router", name)
	}

	if r.Status != routerStatusInService {
		return conflictErr("inference router %q is %s", name, r.Status)
	}

	r.Status = routerStatusDeleting
	b.advanceLocked("DeleteInferenceRouter.transition", func() {
		if cur, found := b.inferenceRoutersStore(region).Get(name); found && cur.Status == routerStatusDeleting {
			b.inferenceRoutersStore(region).Delete(name)
		}
	})

	return nil
}

// ListInferenceRouters lists routers, newest first.
func (b *InMemoryBackend) ListInferenceRouters(
	ctx context.Context,
	nextToken string,
	maxResults int32,
) ([]*InferenceRouter, string) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("ListInferenceRouters")
	defer b.mu.RUnlock()

	all := b.inferenceRoutersStoreRO(region).All()
	list := make([]*InferenceRouter, 0, len(all))

	for _, r := range all {
		list = append(list, cloneInferenceRouter(r))
	}

	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreationTime.Equal(list[j].CreationTime.Time) {
			return list[i].CreationTime.After(list[j].CreationTime.Time)
		}

		return strings.Compare(list[i].Name, list[j].Name) < 0
	})

	return paginateSlice(list, nextToken, maxResults)
}
