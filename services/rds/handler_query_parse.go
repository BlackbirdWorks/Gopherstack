package rds

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

type tagSpecification struct {
	ResourceType string
	Tags         []Tag
}

func parseOptBool(vals url.Values, key string) *bool {
	raw := vals.Get(key)
	if raw == "" {
		return nil
	}
	v := raw == formTrue

	return &v
}

func parseOptInt(vals url.Values, key string) *int {
	raw := vals.Get(key)
	if raw == "" {
		return nil
	}
	v := parseInt(raw)

	return &v
}

func parseTagList(vals url.Values, prefix string) []Tag {
	var tags []Tag
	for i := 1; ; i++ {
		key := vals.Get(fmt.Sprintf("%s.Tag.%d.Key", prefix, i))
		if key == "" {
			return tags
		}
		tags = append(tags, Tag{Key: key, Value: vals.Get(fmt.Sprintf("%s.Tag.%d.Value", prefix, i))})
	}
}

func parseTagSpecifications(vals url.Values, prefix string) []tagSpecification {
	var specs []tagSpecification
	for i := 1; ; i++ {
		base := fmt.Sprintf("%s.item.%d", prefix, i)
		rt := vals.Get(base + ".ResourceType")
		tags := parseTagList(vals, base+".Tags")
		if rt == "" && len(tags) == 0 {
			return specs
		}
		specs = append(specs, tagSpecification{ResourceType: rt, Tags: tags})
	}
}

func parseEntryMap(vals url.Values, prefix string) map[string]string {
	var out map[string]string
	for i := 1; ; i++ {
		k := vals.Get(fmt.Sprintf("%s.entry.%d.key", prefix, i))
		if k == "" {
			return out
		}
		if out == nil {
			out = map[string]string{}
		}
		out[k] = vals.Get(fmt.Sprintf("%s.entry.%d.value", prefix, i))
	}
}

func parseRoutingInput(vals url.Values, prefix string) *RoutingInput {
	in := &RoutingInput{
		NetworkType:         vals.Get(prefix + ".NetworkType"),
		Parameters:          parseEntryMap(vals, prefix+".Parameters"),
		VpcSecurityGroupIDs: parseMultiValueParam(vals, prefix+".VpcSecurityGroupIds.VpcSecurityGroupId"),
		VpcSubnetIDs:        parseMultiValueParam(vals, prefix+".VpcSubnetIds.SubnetIdentifier"),
	}
	if in.NetworkType == "" && in.Parameters == nil && in.VpcSecurityGroupIDs == nil && in.VpcSubnetIDs == nil {
		return nil
	}

	return in
}

func parseTimeParam(vals url.Values, key string) (time.Time, error) {
	raw := vals.Get(key)
	if raw == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %s %q is not a valid timestamp", ErrInvalidParameter, key, raw)
	}

	return t.UTC(), nil
}

func parseMemberProvisioning(vals url.Values, prefix string) *MemberProvisioning {
	p := &MemberProvisioning{
		DBSubnetGroupName:      vals.Get(prefix + ".DBSubnetGroupName"),
		EngineLifecycleSupport: vals.Get(prefix + ".EngineLifecycleSupport"),
		KmsKeyID:               vals.Get(prefix + ".KmsKeyId"),
		Tags:                   parseTagList(vals, prefix+".Tags"),
		CopyTagsToSnapshot:     vals.Get(prefix+".CopyTagsToSnapshot") == formTrue,
		DeletionProtection:     vals.Get(prefix+".DeletionProtection") == formTrue,
	}
	if p.DBSubnetGroupName == "" && p.EngineLifecycleSupport == "" &&
		p.KmsKeyID == "" && len(p.Tags) == 0 && !p.CopyTagsToSnapshot && !p.DeletionProtection {
		return nil
	}

	return p
}

func parseMemberOverrides(vals url.Values) []MemberClusterOverride {
	var out []MemberClusterOverride
	for i := 1; ; i++ {
		base := fmt.Sprintf("MemberClusterOverrides.MemberClusterOverride.%d", i)
		src := vals.Get(base + ".SourceDBClusterResourceId")
		id := vals.Get(base + ".DBClusterIdentifier")
		prov := parseMemberProvisioning(vals, base+".ProvisioningConfiguration")
		if src == "" && id == "" && prov == nil {
			return out
		}
		out = append(
			out,
			MemberClusterOverride{SourceClusterResource: src, DBClusterIdentifier: id, Provisioning: prov},
		)
	}
}

// applyAutoBackupTags tags backupARN with every TagSpecification that targets automated backups.
func (h *Handler) applyAutoBackupTags(vals url.Values, prefix, backupARN string) {
	if backupARN == "" {
		return
	}
	for _, spec := range parseTagSpecifications(vals, prefix) {
		if strings.Contains(spec.ResourceType, "auto-backup") && len(spec.Tags) > 0 {
			h.Backend.AddTagsToResource(backupARN, spec.Tags)
		}
	}
}

func deleteAutomatedBackupsParam(vals url.Values) bool {
	return vals.Get("DeleteAutomatedBackups") != "false"
}
