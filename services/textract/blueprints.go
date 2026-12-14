package textract

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const blueprintIDLen = 12

func buildBlueprintARN(region, accountID, id string) string {
	return arn.Build("textract", region, accountID, "blueprint/"+id)
}

func cloneBlueprint(bp *Blueprint) *Blueprint {
	cp := *bp
	cp.Tags = cloneTags(bp.Tags)
	cp.KmsEncryptionContext = maps.Clone(bp.KmsEncryptionContext)
	cp.Versions = slices.Clone(bp.Versions)

	return &cp
}

func validateBlueprintSchema(schema string) error {
	var doc map[string]any
	if err := json.Unmarshal([]byte(schema), &doc, jsonx.V1()); err != nil || doc == nil {
		return fmt.Errorf("%w: Schema must be a JSON object", errInvalidRequest)
	}

	return nil
}

// CreateBlueprintInput carries the CreateBlueprint request members.
type CreateBlueprintInput struct {
	Tags               map[string]string
	Encryption         *EncryptionConfig
	Name               string
	Schema             string
	ClientRequestToken string
}

// CreateBlueprint stores a new blueprint, replaying an identical request that reuses a ClientRequestToken.
func (b *InMemoryBackend) CreateBlueprint(ctx context.Context, in CreateBlueprintInput) (*Blueprint, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, fmt.Errorf("%w: BlueprintName is required", errInvalidRequest)
	}
	if err := validateBlueprintSchema(in.Schema); err != nil {
		return nil, err
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("CreateBlueprint")
	defer b.mu.Unlock()

	for _, bp := range b.blueprints.All() {
		if bp.Region != region {
			continue
		}
		if in.ClientRequestToken != "" && bp.ClientRequestToken == in.ClientRequestToken {
			if bp.Name != in.Name {
				return nil, fmt.Errorf(
					"%w: ClientRequestToken was used with a different request",
					ErrIdempotentMismatch,
				)
			}

			return cloneBlueprint(bp), nil
		}
		if bp.Name == in.Name {
			return nil, fmt.Errorf("%w: blueprint %q already exists", ErrConflict, in.Name)
		}
	}

	now := time.Now().UTC()
	bp := &Blueprint{
		ARN:                buildBlueprintARN(region, b.accountID, awsid.NewN("", blueprintIDLen)),
		Region:             region,
		Name:               in.Name,
		Schema:             in.Schema,
		Tags:               cloneTags(in.Tags),
		CreationTime:       now,
		LastModifiedTime:   now,
		ClientRequestToken: in.ClientRequestToken,
	}
	if in.Encryption != nil {
		bp.KmsKeyID = in.Encryption.KmsKeyID
		bp.KmsEncryptionContext = maps.Clone(in.Encryption.KmsEncryptionContext)
	}
	b.blueprints.Put(bp)

	return cloneBlueprint(bp), nil
}

// CreateBlueprintVersion snapshots the blueprint's current schema as the next numbered version.
func (b *InMemoryBackend) CreateBlueprintVersion(
	_ context.Context, blueprintARN, clientToken string,
) (*Blueprint, *BlueprintVersion, error) {
	b.mu.Lock("CreateBlueprintVersion")
	defer b.mu.Unlock()

	bp, ok := b.blueprints.Get(blueprintARN)
	if !ok {
		return nil, nil, fmt.Errorf("%w: blueprint %s not found", ErrResourceNotFound, blueprintARN)
	}

	if clientToken != "" {
		for i := range bp.Versions {
			if bp.Versions[i].ClientRequestToken == clientToken {
				v := bp.Versions[i]

				return cloneBlueprint(bp), &v, nil
			}
		}
	}

	bp.VersionCounter++
	v := BlueprintVersion{
		Version:            strconv.Itoa(bp.VersionCounter),
		Schema:             bp.Schema,
		CreationTime:       time.Now().UTC(),
		ClientRequestToken: clientToken,
	}
	bp.Versions = append(bp.Versions, v)
	bp.LastModifiedTime = v.CreationTime

	return cloneBlueprint(bp), &v, nil
}

// GetBlueprint returns the blueprint, resolving version to that snapshot's schema.
// An empty version returns the working copy.
func (b *InMemoryBackend) GetBlueprint(_ context.Context, blueprintARN, version string) (*Blueprint, error) {
	b.mu.RLock("GetBlueprint")
	defer b.mu.RUnlock()

	bp, ok := b.blueprints.Get(blueprintARN)
	if !ok {
		return nil, fmt.Errorf("%w: blueprint %s not found", ErrResourceNotFound, blueprintARN)
	}

	out := cloneBlueprint(bp)
	if version == "" {
		return out, nil
	}

	idx := slices.IndexFunc(bp.Versions, func(v BlueprintVersion) bool { return v.Version == version })
	if idx < 0 {
		return nil, fmt.Errorf("%w: blueprint %s has no version %s", ErrResourceNotFound, blueprintARN, version)
	}
	out.Schema = bp.Versions[idx].Schema
	out.Versions = []BlueprintVersion{bp.Versions[idx]}

	return out, nil
}

// UpdateBlueprint replaces the working-copy schema and/or encryption settings.
func (b *InMemoryBackend) UpdateBlueprint(
	_ context.Context, blueprintARN string, schema *string, enc *EncryptionConfig,
) (*Blueprint, error) {
	if schema != nil {
		if err := validateBlueprintSchema(*schema); err != nil {
			return nil, err
		}
	}

	b.mu.Lock("UpdateBlueprint")
	defer b.mu.Unlock()

	bp, ok := b.blueprints.Get(blueprintARN)
	if !ok {
		return nil, fmt.Errorf("%w: blueprint %s not found", ErrResourceNotFound, blueprintARN)
	}
	if schema != nil {
		bp.Schema = *schema
	}
	if enc != nil {
		bp.KmsKeyID = enc.KmsKeyID
		if enc.KmsEncryptionContext != nil {
			bp.KmsEncryptionContext = maps.Clone(enc.KmsEncryptionContext)
		}
	}
	bp.LastModifiedTime = time.Now().UTC()

	return cloneBlueprint(bp), nil
}

func (b *InMemoryBackend) blueprintReferencedLocked(blueprintARN, version string) bool {
	for _, p := range b.projects.All() {
		if p.Custom == nil {
			continue
		}
		refs := slices.Concat(p.Custom.Blueprints, p.Custom.FallbackBlueprints)
		if slices.ContainsFunc(refs, func(r BlueprintRef) bool {
			return r.BlueprintArn == blueprintARN && (version == "" || r.BlueprintVersion == version)
		}) {
			return true
		}
	}

	return false
}

// DeleteBlueprint removes one version, or the whole blueprint when version is empty.
func (b *InMemoryBackend) DeleteBlueprint(_ context.Context, blueprintARN, version string) error {
	b.mu.Lock("DeleteBlueprint")
	defer b.mu.Unlock()

	bp, ok := b.blueprints.Get(blueprintARN)
	if !ok {
		return fmt.Errorf("%w: blueprint %s not found", ErrResourceNotFound, blueprintARN)
	}

	if version != "" {
		idx := slices.IndexFunc(bp.Versions, func(v BlueprintVersion) bool { return v.Version == version })
		if idx < 0 {
			return fmt.Errorf("%w: blueprint %s has no version %s", ErrResourceNotFound, blueprintARN, version)
		}
		if b.blueprintReferencedLocked(blueprintARN, version) {
			return fmt.Errorf("%w: blueprint version %s is used by a project", ErrConflict, version)
		}
		bp.Versions = slices.Delete(bp.Versions, idx, idx+1)
		bp.LastModifiedTime = time.Now().UTC()

		return nil
	}

	if b.blueprintReferencedLocked(blueprintARN, "") {
		return fmt.Errorf("%w: blueprint %s is used by a project", ErrConflict, blueprintARN)
	}
	b.blueprints.Delete(blueprintARN)

	return nil
}

// ListBlueprintsInput carries the ListBlueprints filters and paging.
type ListBlueprintsInput struct {
	BlueprintArn  string
	ProjectArn    string
	ResourceOwner string
	NextToken     string
	MaxResults    int
}

// ListBlueprints lists the region's blueprints by name.
func (b *InMemoryBackend) ListBlueprints(ctx context.Context, in ListBlueprintsInput) (page.Page[Blueprint], error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("ListBlueprints")
	defer b.mu.RUnlock()

	var linked map[string]bool
	if in.ProjectArn != "" {
		p, ok := b.projects.Get(in.ProjectArn)
		if !ok {
			return page.Page[Blueprint]{}, fmt.Errorf("%w: project %s not found", ErrResourceNotFound, in.ProjectArn)
		}
		linked = make(map[string]bool)
		if p.Custom != nil {
			for _, r := range slices.Concat(p.Custom.Blueprints, p.Custom.FallbackBlueprints) {
				linked[r.BlueprintArn] = true
			}
		}
	}

	all := make([]Blueprint, 0, b.blueprints.Len())
	if in.ResourceOwner != resourceOwnerSvc {
		for _, bp := range b.blueprints.All() {
			switch {
			case bp.Region != region,
				in.BlueprintArn != "" && bp.ARN != in.BlueprintArn,
				linked != nil && !linked[bp.ARN]:
				continue
			}
			all = append(all, *cloneBlueprint(bp))
		}
	}
	slices.SortFunc(all, func(a, c Blueprint) int { return strings.Compare(a.Name, c.Name) })

	return page.New(all, in.NextToken, in.MaxResults, listBlueprintsLimit), nil
}
