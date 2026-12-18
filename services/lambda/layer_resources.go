package lambda

import (
	"fmt"
	"maps"
	"regexp"
	"strings"
	"time"

	arnpkg "github.com/blackbirdworks/gopherstack/pkgs/arn"
)

const (
	layerStatePending     = "Pending"
	layerStateActive      = "Active"
	layerStateDeleting    = "Deleting"
	layerStateNone        = "None"
	layerUpdateInProgress = "InProgress"
	layerUpdateSuccessful = "Successful"
	maxLayerNameLen       = 140
	layerARNFields        = 7
	arnResourceLayer      = "layer"
	layerARNService       = lambdaWorkerService
)

var layerNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// LayerResource is a layer-level resource; layer versions live in InMemoryBackend.layers.
type LayerResource struct {
	Tags             map[string]string `json:"Tags,omitempty"`
	Name             string            `json:"Name"`
	Description      string            `json:"Description,omitempty"`
	LastModified     string            `json:"LastModified"`
	State            string            `json:"State"`
	LastUpdateStatus string            `json:"LastUpdateStatus"`
}

// LayerOutput is the shared response of CreateLayer, GetLayer, UpdateLayer and DeleteLayer.
type LayerOutput struct {
	Description      string `json:"Description,omitempty"`
	LastModified     string `json:"LastModified"`
	LastUpdateStatus string `json:"LastUpdateStatus,omitempty"`
	LayerArn         string `json:"LayerArn"`
	LayerName        string `json:"LayerName"`
	State            string `json:"State"`
}

func layerResourceKeyFn(v *LayerResource) string { return v.Name }

// layerARNName returns the layer name of an unversioned layer ARN.
func layerARNName(resourceARN string) (string, bool) {
	parts := strings.Split(resourceARN, ":")
	if len(parts) != layerARNFields || !arnpkg.HasService(resourceARN, layerARNService) ||
		parts[5] != arnResourceLayer {
		return "", false
	}

	return parts[6], true
}

// layerNameFromParam resolves a LayerName that is either a bare name or a layer ARN.
func layerNameFromParam(param string) (string, error) {
	name := param

	if strings.Contains(param, ":") {
		arnName, ok := layerARNName(param)
		if !ok {
			return "", fmt.Errorf("%w: %q is not a layer ARN", ErrInvalidParameterValue, param)
		}

		name = arnName
	}

	if name == "" || len(name) > maxLayerNameLen || !layerNamePattern.MatchString(name) {
		return "", fmt.Errorf("%w: LayerName must match [a-zA-Z0-9_-]+ and be at most %d characters",
			ErrInvalidParameterValue, maxLayerNameLen)
	}

	return name, nil
}

// layerNameFromARN returns the layer name of an unversioned layer ARN, or "" when resourceARN is not one.
func layerNameFromARN(resourceARN string) string {
	name, _ := layerARNName(resourceARN)

	return name
}

func settleLayerLocked(r *LayerResource) {
	if r.State == layerStatePending {
		r.State = layerStateActive
	}

	if r.LastUpdateStatus == layerUpdateInProgress {
		r.LastUpdateStatus = layerUpdateSuccessful
	}
}

func (b *InMemoryBackend) layerOutput(r *LayerResource) *LayerOutput {
	return &LayerOutput{
		Description:      r.Description,
		LastModified:     r.LastModified,
		LastUpdateStatus: r.LastUpdateStatus,
		LayerArn:         b.buildLayerARN(r.Name),
		LayerName:        r.Name,
		State:            r.State,
	}
}

func (b *InMemoryBackend) layerResourceLocked(name string) (*LayerResource, error) {
	r, ok := b.layerResources.Get(name)
	if !ok {
		return nil, ErrLayerNotFound
	}

	settleLayerLocked(r)

	return r, nil
}

// CreateLayer creates the layer resource, adopting any versions already published under the name.
func (b *InMemoryBackend) CreateLayer(name, description string, tags map[string]string) (*LayerOutput, error) {
	b.mu.Lock("CreateLayer")
	defer b.mu.Unlock()

	if b.layerResources.Has(name) {
		return nil, fmt.Errorf("%w: layer %s already exists", ErrFunctionAlreadyExists, name)
	}

	r := &LayerResource{
		Name:             name,
		Description:      description,
		LastModified:     time.Now().UTC().Format(time.RFC3339),
		State:            layerStatePending,
		LastUpdateStatus: layerUpdateInProgress,
		Tags:             maps.Clone(tags),
	}
	b.layerResources.Put(r)

	return b.layerOutput(r), nil
}

// GetLayer returns the layer resource; a name that only has versions is ErrLayerNotFound.
func (b *InMemoryBackend) GetLayer(name string) (*LayerOutput, error) {
	b.mu.Lock("GetLayer")
	defer b.mu.Unlock()

	r, err := b.layerResourceLocked(name)
	if err != nil {
		return nil, err
	}

	return b.layerOutput(r), nil
}

// UpdateLayer replaces the description when one is supplied; nil keeps the current one.
func (b *InMemoryBackend) UpdateLayer(name string, description *string) (*LayerOutput, error) {
	b.mu.Lock("UpdateLayer")
	defer b.mu.Unlock()

	r, err := b.layerResourceLocked(name)
	if err != nil {
		return nil, err
	}

	if r.State != layerStateActive {
		return nil, fmt.Errorf("%w: layer %s is %s, not Active", ErrFunctionAlreadyExists, name, r.State)
	}

	if description != nil {
		r.Description = *description
	}

	r.LastModified = time.Now().UTC().Format(time.RFC3339)
	r.LastUpdateStatus = layerUpdateInProgress

	return b.layerOutput(r), nil
}

// DeleteLayer removes the layer resource with all its versions, permissions and tags.
func (b *InMemoryBackend) DeleteLayer(name string) (*LayerOutput, error) {
	b.mu.Lock("DeleteLayer")
	defer b.mu.Unlock()

	r, err := b.layerResourceLocked(name)
	if err != nil {
		return nil, err
	}

	out := b.layerOutput(r)
	out.State = layerStateDeleting
	out.LastUpdateStatus = ""

	delete(b.layers, name)
	delete(b.layerVersionCounters, name)
	delete(b.layerPolicies, name)
	b.layerResources.Delete(name)

	return out, nil
}

// LayerTags returns a copy of the layer's tags.
func (b *InMemoryBackend) LayerTags(name string) (map[string]string, error) {
	b.mu.RLock("LayerTags")
	defer b.mu.RUnlock()

	r, ok := b.layerResources.Get(name)
	if !ok {
		return nil, ErrLayerNotFound
	}

	return maps.Clone(r.Tags), nil
}

// TagLayer merges tags into the layer's tag set.
func (b *InMemoryBackend) TagLayer(name string, tags map[string]string) error {
	b.mu.Lock("TagLayer")
	defer b.mu.Unlock()

	r, ok := b.layerResources.Get(name)
	if !ok {
		return ErrLayerNotFound
	}

	merged := maps.Clone(r.Tags)
	if merged == nil {
		merged = make(map[string]string, len(tags))
	}

	maps.Copy(merged, tags)
	r.Tags = merged

	return nil
}

// UntagLayer removes tag keys from the layer.
func (b *InMemoryBackend) UntagLayer(name string, keys []string) error {
	b.mu.Lock("UntagLayer")
	defer b.mu.Unlock()

	r, ok := b.layerResources.Get(name)
	if !ok {
		return ErrLayerNotFound
	}

	kept := maps.Clone(r.Tags)
	for _, k := range keys {
		delete(kept, k)
	}

	r.Tags = kept

	return nil
}
