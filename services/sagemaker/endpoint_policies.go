package sagemaker

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

// EndpointPolicy is the resource-based policy attached to an endpoint.
type EndpointPolicy struct {
	EndpointName   string `json:"EndpointName"`
	ResourcePolicy string `json:"ResourcePolicy"`
}

func endpointPolicyKey(v *EndpointPolicy) string { return v.EndpointName }

func (b *InMemoryBackend) endpointPoliciesStore(r string) *store.Table[EndpointPolicy] {
	return regionTable(b.registry, b.endpointPolicies, "endpointPolicies", r, endpointPolicyKey)
}

func (b *InMemoryBackend) endpointPoliciesStoreRO(r string) *store.Table[EndpointPolicy] {
	return regionTableRO(b.endpointPolicies, r, endpointPolicyKey)
}

func validateEndpointPolicyDocument(doc string) error {
	var parsed struct {
		Statement jsontext.Value `json:"Statement"`
	}

	if err := json.Unmarshal([]byte(doc), &parsed, jsonx.V1()); err != nil || len(parsed.Statement) == 0 {
		return validationErr("ResourcePolicy must be a JSON policy document with a Statement")
	}

	return nil
}

// PutEndpointPolicy attaches a policy to an endpoint, replacing any existing one.
func (b *InMemoryBackend) PutEndpointPolicy(ctx context.Context, name, policy string) (string, error) {
	if err := validateEndpointPolicyDocument(policy); err != nil {
		return "", err
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("PutEndpointPolicy")
	defer b.mu.Unlock()

	ep, ok := b.endpointsStore(region).Get(name)
	if !ok {
		return "", b.couldNotFind(ErrEndpointNotFound, region, "endpoint", "endpoint/", name)
	}

	if ep.EndpointStatus == statusDeleting || ep.EndpointStatus == statusFailed {
		return "", validationErr("can't attach a policy to endpoint %q with status %s", name, ep.EndpointStatus)
	}

	b.endpointPoliciesStore(region).Put(&EndpointPolicy{EndpointName: name, ResourcePolicy: policy})

	return ep.EndpointArn, nil
}

// EndpointPolicyView is an endpoint ARN with its policy document.
type EndpointPolicyView struct {
	EndpointARN string
	Policy      string
}

// GetEndpointPolicy returns an endpoint's policy; an endpoint without one is a validation error.
func (b *InMemoryBackend) GetEndpointPolicy(ctx context.Context, name string) (EndpointPolicyView, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("GetEndpointPolicy")
	defer b.mu.RUnlock()

	ep, ok := b.endpointsStoreRO(region).Get(name)
	if !ok {
		return EndpointPolicyView{}, b.couldNotFind(ErrEndpointNotFound, region, "endpoint", "endpoint/", name)
	}

	p, ok := b.endpointPoliciesStoreRO(region).Get(name)
	if !ok {
		return EndpointPolicyView{}, validationErr("endpoint %q has no resource policy", name)
	}

	return EndpointPolicyView{EndpointARN: ep.EndpointArn, Policy: p.ResourcePolicy}, nil
}

// DeleteEndpointPolicy removes an endpoint's policy; it succeeds when there is none.
func (b *InMemoryBackend) DeleteEndpointPolicy(ctx context.Context, name string) error {
	region := getRegion(ctx, b.region)

	b.mu.Lock("DeleteEndpointPolicy")
	defer b.mu.Unlock()

	if _, ok := b.endpointsStore(region).Get(name); !ok {
		return b.couldNotFind(ErrEndpointNotFound, region, "endpoint", "endpoint/", name)
	}

	b.endpointPoliciesStore(region).Delete(name)

	return nil
}
