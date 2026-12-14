package sagemaker

import (
	"context"
	"encoding/json/v2"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

const (
	extensionStatusCreating = "Creating"
	extensionStatusActive   = "Active"
	extensionStatusUpdating = "Updating"
	extensionStatusDeleting = "Deleting"

	defaultExtensionVersion    = "1.0.0"
	nodeProvisioningContinuous = "Continuous"
)

var extensionVersionPattern = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)

// ClusterExtension is an extension installed on a HyperPod cluster.
type ClusterExtension struct {
	CreationTime        awstime.EpochTime `json:"CreationTime"`
	LastModifiedTime    awstime.EpochTime `json:"LastModifiedTime"`
	Tags                map[string]string `json:"Tags,omitempty"`
	Arn                 string            `json:"ExtensionArn"`
	ClusterArn          string            `json:"ClusterArn"`
	Name                string            `json:"ExtensionName"`
	Version             string            `json:"ExtensionVersion"`
	Status              string            `json:"Status"`
	ConfigurationValues string            `json:"ConfigurationValues,omitempty"`
	LastUpdate          idemKey           `json:"LastUpdate"`
	idemKey
}

func clusterExtensionKey(v *ClusterExtension) string { return v.Arn }

func (b *InMemoryBackend) clusterExtensionsStore(r string) *store.Table[ClusterExtension] {
	return regionTable(b.registry, b.clusterExtensions, "clusterExtensions", r, clusterExtensionKey)
}

func (b *InMemoryBackend) clusterExtensionsStoreRO(r string) *store.Table[ClusterExtension] {
	return regionTableRO(b.clusterExtensions, r, clusterExtensionKey)
}

func parseVersion(v string) [3]int {
	var out [3]int

	for i, part := range strings.SplitN(v, ".", len(out)) {
		out[i], _ = strconv.Atoi(part)
	}

	return out
}

func versionLess(a, b string) bool {
	x, y := parseVersion(a), parseVersion(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}

	return false
}

func validateConfigurationValues(v string) error {
	if v == "" {
		return nil
	}

	var obj map[string]any
	if err := json.Unmarshal([]byte(v), &obj, jsonx.V1()); err != nil || obj == nil {
		return validationErr("ConfigurationValues must be a JSON object serialized as a string")
	}

	return nil
}

// mergeConfigurationValues applies an RFC 7386 merge patch: null removes a setting.
func mergeConfigurationValues(current, patch string) (string, error) {
	cur := map[string]any{}

	if current != "" {
		if err := json.Unmarshal([]byte(current), &cur, jsonx.V1()); err != nil {
			return "", validationErr("stored ConfigurationValues are invalid")
		}
	}

	var p map[string]any
	if err := json.Unmarshal([]byte(patch), &p, jsonx.V1()); err != nil {
		return "", validationErr("ConfigurationValues must be a JSON object serialized as a string")
	}

	merged := mergePatch(cur, p)
	if len(merged) == 0 {
		return "", nil
	}

	raw, err := json.Marshal(merged, jsonx.V1())
	if err != nil {
		return "", err
	}

	return string(raw), nil
}

func mergePatch(dst, patch map[string]any) map[string]any {
	for k, v := range patch {
		switch pv := v.(type) {
		case nil:
			delete(dst, k)
		case map[string]any:
			sub, _ := dst[k].(map[string]any)
			if sub == nil {
				sub = map[string]any{}
			}

			dst[k] = mergePatch(sub, pv)
		default:
			dst[k] = v
		}
	}

	return dst
}

// resolveExtensionLocked finds an extension of a cluster by ARN.
func (b *InMemoryBackend) resolveExtensionLocked(region, clusterARN, extensionARN string) (*ClusterExtension, error) {
	e, ok := b.clusterExtensionsStoreRO(region).Get(extensionARN)
	if !ok || e.ClusterArn != clusterARN {
		return nil, resourceNotFound("cluster extension", extensionARN)
	}

	return e, nil
}

// CreateClusterExtensionOptions holds CreateClusterExtension input.
type CreateClusterExtensionOptions struct {
	Tags                map[string]string
	ClusterArn          string
	ExtensionName       string
	ExtensionVersion    string
	ConfigurationValues string
	Idem                idemKey
}

// CreateClusterExtension installs an extension on a Slurm, Continuous-provisioning cluster.
func (b *InMemoryBackend) CreateClusterExtension(
	ctx context.Context,
	opts CreateClusterExtensionOptions,
) (string, error) {
	version := opts.ExtensionVersion
	if version == "" {
		version = defaultExtensionVersion
	}

	if !extensionVersionPattern.MatchString(version) {
		return "", validationErr("ExtensionVersion must be in MAJOR.MINOR.PATCH format")
	}

	if err := validateConfigurationValues(opts.ConfigurationValues); err != nil {
		return "", err
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("CreateClusterExtension")
	defer b.mu.Unlock()

	c, err := b.resolveClusterLocked(region, opts.ClusterArn)
	if err != nil {
		return "", err
	}

	extARN := arn.Build(
		sagemakerService,
		region,
		b.accountID,
		"cluster-extension/"+c.ClusterName+"/"+opts.ExtensionName,
	)
	tbl := b.clusterExtensionsStore(region)

	if cur, ok := tbl.Get(extARN); ok {
		same, idemErr := opts.Idem.matches(cur.idemKey)
		if idemErr != nil {
			return "", idemErr
		}

		if same {
			return cur.Arn, nil
		}

		return "", resourceInUse("cluster %q already has an extension named %q", c.ClusterName, opts.ExtensionName)
	}

	if c.Orchestrator == nil || c.Orchestrator.Slurm == nil || c.NodeProvisioningMode != nodeProvisioningContinuous {
		return "", validationErr(
			"extensions require a Slurm cluster with NodeProvisioningMode %s",
			nodeProvisioningContinuous,
		)
	}

	now := awstime.NewEpochTime(time.Now())
	tbl.Put(&ClusterExtension{
		Arn:                 extARN,
		ClusterArn:          c.ClusterArn,
		Name:                opts.ExtensionName,
		Version:             version,
		Status:              extensionStatusCreating,
		ConfigurationValues: opts.ConfigurationValues,
		Tags:                mergeTags(nil, opts.Tags),
		CreationTime:        now,
		LastModifiedTime:    now,
		idemKey:             opts.Idem,
	})
	b.settleExtensionLocked(region, extARN, extensionStatusCreating)

	return extARN, nil
}

func (b *InMemoryBackend) settleExtensionLocked(region, extARN, from string) {
	b.advanceLocked("ClusterExtension.settle", func() {
		cur, ok := b.clusterExtensionsStore(region).Get(extARN)
		if !ok || cur.Status != from {
			return
		}

		cur.Status = extensionStatusActive
		cur.LastModifiedTime = awstime.NewEpochTime(time.Now())
	})
}

// ClusterExtensionView is a described extension with its node counts.
type ClusterExtensionView struct {
	ClusterExtension
	ActiveCount int32
	TotalCount  int32
}

// DescribeClusterExtension returns an extension and a summary of the nodes running it.
func (b *InMemoryBackend) DescribeClusterExtension(
	ctx context.Context,
	clusterARN, extensionARN string,
) (*ClusterExtensionView, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("DescribeClusterExtension")
	defer b.mu.RUnlock()

	c, err := b.resolveClusterLocked(region, clusterARN)
	if err != nil {
		return nil, err
	}

	e, err := b.resolveExtensionLocked(region, c.ClusterArn, extensionARN)
	if err != nil {
		return nil, err
	}

	view := &ClusterExtensionView{
		ClusterExtension: *e,
	}

	for _, n := range c.Nodes {
		view.TotalCount++

		if e.Status != extensionStatusCreating && n.NodeStatus == statusRunning {
			view.ActiveCount++
		}
	}

	return view, nil
}

// UpdateClusterExtension changes the version (upgrade only) and/or merges configuration values.
func (b *InMemoryBackend) UpdateClusterExtension(
	ctx context.Context, clusterARN, extensionARN, version, config string, idem idemKey,
) (string, error) {
	if version != "" && !extensionVersionPattern.MatchString(version) {
		return "", validationErr("ExtensionVersion must be in MAJOR.MINOR.PATCH format")
	}

	if err := validateConfigurationValues(config); err != nil {
		return "", err
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("UpdateClusterExtension")
	defer b.mu.Unlock()

	c, err := b.resolveClusterLocked(region, clusterARN)
	if err != nil {
		return "", err
	}

	e, err := b.resolveExtensionLocked(region, c.ClusterArn, extensionARN)
	if err != nil {
		return "", err
	}

	same, err := idem.matches(e.LastUpdate)
	if err != nil || same {
		return e.Arn, err
	}

	if e.Status == extensionStatusDeleting {
		return "", conflictErr("extension %q is being deleted", e.Name)
	}

	if version != "" && versionLess(version, e.Version) {
		return "", validationErr(
			"can't update to version %s, which is earlier than the installed version %s",
			version,
			e.Version,
		)
	}

	if config != "" {
		merged, mergeErr := mergeConfigurationValues(e.ConfigurationValues, config)
		if mergeErr != nil {
			return "", mergeErr
		}

		e.ConfigurationValues = merged
	}

	if version != "" {
		e.Version = version
	}

	e.Status = extensionStatusUpdating
	e.LastModifiedTime = awstime.NewEpochTime(time.Now())
	e.LastUpdate = idem
	b.settleExtensionLocked(region, e.Arn, extensionStatusUpdating)

	return e.Arn, nil
}

// DeleteClusterExtension marks an extension Deleting and removes it shortly after.
func (b *InMemoryBackend) DeleteClusterExtension(ctx context.Context, clusterARN, extensionARN string) (string, error) {
	region := getRegion(ctx, b.region)

	b.mu.Lock("DeleteClusterExtension")
	defer b.mu.Unlock()

	c, err := b.resolveClusterLocked(region, clusterARN)
	if err != nil {
		return "", err
	}

	e, err := b.resolveExtensionLocked(region, c.ClusterArn, extensionARN)
	if err != nil {
		return "", err
	}

	if e.Status != extensionStatusDeleting {
		e.Status = extensionStatusDeleting
		b.advanceLocked("DeleteClusterExtension.transition", func() {
			if cur, ok := b.clusterExtensionsStore(region).
				Get(extensionARN); ok &&
				cur.Status == extensionStatusDeleting {
				b.clusterExtensionsStore(region).Delete(extensionARN)
			}
		})
	}

	return e.Arn, nil
}

// ListClusterExtensions lists a cluster's extensions in creation order.
func (b *InMemoryBackend) ListClusterExtensions(
	ctx context.Context, clusterARN string, after, before *time.Time, nextToken string, maxResults int32,
) ([]*ClusterExtension, string, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("ListClusterExtensions")
	defer b.mu.RUnlock()

	c, err := b.resolveClusterLocked(region, clusterARN)
	if err != nil {
		return nil, "", err
	}

	var list []*ClusterExtension

	for _, e := range b.clusterExtensionsStoreRO(region).All() {
		if e.ClusterArn == c.ClusterArn && timeWindowOK(e.CreationTime.Time, after, before) {
			cp := *e
			list = append(list, &cp)
		}
	}

	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreationTime.Equal(list[j].CreationTime.Time) {
			return list[i].CreationTime.Before(list[j].CreationTime.Time)
		}

		return list[i].Name < list[j].Name
	})

	page, next := paginateSlice(list, nextToken, maxResults)

	return page, next, nil
}
