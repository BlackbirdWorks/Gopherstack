package ec2

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

const multiAZConfigType = "multi-az-1"

// zoneNameForID resolves a zone ID such as use1-az2 to its name within region.
func zoneNameForID(region, id string) string {
	for c := 'a'; c <= 'z'; c++ {
		if name := region + string(c); availabilityZoneID(name) == id {
			return name
		}
	}

	return ""
}

type standbyZoneItem struct {
	AvailabilityZone   string `xml:"availabilityZone"`
	AvailabilityZoneID string `xml:"availabilityZoneId"`
}

type multiAZConfigItem struct {
	ConfigurationType string            `xml:"configurationType"`
	StandbyZones      []standbyZoneItem `xml:"standbyAvailabilityZoneSet>item"`
}

func toMultiAZConfigItem(vol *Volume) *multiAZConfigItem {
	if vol.MultiAZStandbyAZ == "" {
		return nil
	}

	return &multiAZConfigItem{
		ConfigurationType: multiAZConfigType,
		StandbyZones: []standbyZoneItem{{
			AvailabilityZone: vol.MultiAZStandbyAZ, AvailabilityZoneID: availabilityZoneID(vol.MultiAZStandbyAZ),
		}},
	}
}

// ResolveMultiAZStandby validates a Multi-AZ volume configuration and returns the standby zone name.
// activeAZ may be empty (the region's first zone); an all-empty configuration yields "".
func (b *InMemoryBackend) ResolveMultiAZStandby(activeAZ, cfgType, zone, zoneID string) (string, error) {
	if cfgType == "" && zone == "" && zoneID == "" {
		return "", nil
	}

	if cfgType != multiAZConfigType {
		return "", fmt.Errorf("%w: ConfigurationType must be %s", ErrInvalidParameter, multiAZConfigType)
	}

	if (zone == "") == (zoneID == "") {
		return "", fmt.Errorf("%w: exactly one standby Availability Zone must be specified", ErrInvalidParameter)
	}

	standby := zone
	if zone == "" {
		if standby = zoneNameForID(b.Region, zoneID); standby == "" {
			return "", fmt.Errorf("%w: the zone ID %q does not exist", ErrInvalidZone, zoneID)
		}
	}

	if err := b.validateZoneName(standby); err != nil {
		return "", err
	}

	if activeAZ == "" {
		activeAZ = b.Region + "a"
	}

	if standby == activeAZ {
		return "", fmt.Errorf("%w: the standby Availability Zone must differ from the volume's Availability Zone",
			ErrInvalidParameter)
	}

	return standby, nil
}

// SetVolumeMultiAZStandby makes a volume Multi-AZ with the given standby zone.
func (b *InMemoryBackend) SetVolumeMultiAZStandby(volumeID, standbyAZ string) error {
	b.mu.Lock("SetVolumeMultiAZStandby")
	defer b.mu.Unlock()

	vol, ok := b.volumes.Get(volumeID)
	if !ok {
		return fmt.Errorf("%w: %s", ErrVolumeNotFound, volumeID)
	}

	vol.MultiAZStandbyAZ = standbyAZ

	return nil
}

// VolumeFailover is the zone swap FailoverVolumes performed on one volume.
type VolumeFailover struct {
	VolumeID        string
	SourceActiveAZ  string
	SourceStandbyAZ string
}

// FailoverVolumes promotes the standby replica of one Multi-AZ volume, or of every Multi-AZ volume
// attached to instanceID whose active replica is in the instance's zone, swapping active and standby zones.
func (b *InMemoryBackend) FailoverVolumes(
	volumeID, instanceID, sourceActiveAZ, sourceActiveAZID string,
) ([]VolumeFailover, error) {
	b.mu.Lock("FailoverVolumes")
	defer b.mu.Unlock()

	if sourceActiveAZID != "" {
		if sourceActiveAZ != "" {
			return nil, fmt.Errorf("%w: specify either SourceActiveAvailabilityZone or SourceActiveAvailabilityZoneId",
				ErrInvalidParameterCombination)
		}

		if sourceActiveAZ = zoneNameForID(b.Region, sourceActiveAZID); sourceActiveAZ == "" {
			return nil, fmt.Errorf("%w: the zone ID %q does not exist", ErrInvalidZone, sourceActiveAZID)
		}
	}

	targets, err := b.failoverTargetsLocked(volumeID, instanceID)
	if err != nil {
		return nil, err
	}

	if sourceActiveAZ != "" {
		targets = slices.DeleteFunc(targets, func(v *Volume) bool { return v.AZ != sourceActiveAZ })
		if len(targets) == 0 && volumeID != "" {
			return nil, fmt.Errorf("%w: volume %s is not active in %s", ErrInvalidParameter, volumeID, sourceActiveAZ)
		}
	}

	out := make([]VolumeFailover, 0, len(targets))

	for _, vol := range targets {
		out = append(
			out,
			VolumeFailover{VolumeID: vol.ID, SourceActiveAZ: vol.AZ, SourceStandbyAZ: vol.MultiAZStandbyAZ},
		)
		vol.AZ, vol.MultiAZStandbyAZ = vol.MultiAZStandbyAZ, vol.AZ
	}

	return out, nil
}

func (b *InMemoryBackend) failoverTargetsLocked(volumeID, instanceID string) ([]*Volume, error) {
	if volumeID != "" {
		vol, ok := b.volumes.Get(volumeID)
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrVolumeNotFound, volumeID)
		}

		if vol.MultiAZStandbyAZ == "" {
			return nil, fmt.Errorf("%w: volume %s is not a Multi-AZ volume", ErrInvalidParameter, volumeID)
		}

		if vol.State == volumeStateCreating {
			return nil, fmt.Errorf("%w: volume %s is in the creating state", ErrVolumeNotAvailable, volumeID)
		}

		return []*Volume{vol}, nil
	}

	inst, ok := b.instances.Get(instanceID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrInstanceNotFound, instanceID)
	}

	az := b.Region + "a"
	if sub, subOK := b.subnets.Get(inst.SubnetID); subOK && sub.AvailabilityZone != "" {
		az = sub.AvailabilityZone
	}

	var targets []*Volume

	for _, vol := range b.volumes.All() {
		if vol.MultiAZStandbyAZ != "" && vol.AZ == az && vol.Attachment != nil &&
			vol.Attachment.InstanceID == instanceID {
			targets = append(targets, vol)
		}
	}

	slices.SortFunc(targets, func(x, y *Volume) int { return strings.Compare(x.ID, y.ID) })

	return targets, nil
}

type failoverZoneItem struct {
	AvailabilityZone   string `xml:"availabilityZone"`
	AvailabilityZoneID string `xml:"availabilityZoneId"`
}

type volumeFailoverItem struct {
	VolumeID                       string             `xml:"volumeId"`
	SourceActiveAvailabilityZone   string             `xml:"sourceActiveAvailabilityZone"`
	SourceActiveAvailabilityZoneID string             `xml:"sourceActiveAvailabilityZoneId"`
	TargetActiveAvailabilityZone   string             `xml:"targetActiveAvailabilityZone"`
	TargetActiveAvailabilityZoneID string             `xml:"targetActiveAvailabilityZoneId"`
	SourceStandbyZones             []failoverZoneItem `xml:"sourceStandbyAvailabilityZoneSet>item"`
	TargetStandbyZones             []failoverZoneItem `xml:"targetStandbyAvailabilityZoneSet>item"`
}

type failoverVolumesResponse struct {
	XMLName         xml.Name             `xml:"FailoverVolumesResponse"`
	Xmlns           string               `xml:"xmlns,attr"`
	RequestID       string               `xml:"requestId"`
	VolumeFailovers []volumeFailoverItem `xml:"volumeFailoverSet>item"`
}

func (h *Handler) handleFailoverVolumes(vals url.Values, reqID string) (any, error) {
	volumeID, instanceID := vals.Get("VolumeId"), vals.Get("InstanceId")

	switch {
	case volumeID == "" && instanceID == "":
		return nil, fmt.Errorf("%w: either VolumeId or InstanceId is required", ErrMissingParameter)
	case volumeID != "" && instanceID != "":
		return nil, fmt.Errorf("%w: specify either VolumeId or InstanceId, not both", ErrInvalidParameterCombination)
	}

	res, err := h.Backend.FailoverVolumes(volumeID, instanceID,
		vals.Get("SourceActiveAvailabilityZone"), vals.Get("SourceActiveAvailabilityZoneId"))
	if err != nil {
		return nil, err
	}

	items := make([]volumeFailoverItem, 0, len(res))
	for _, f := range res {
		items = append(items, volumeFailoverItem{
			VolumeID:                       f.VolumeID,
			SourceActiveAvailabilityZone:   f.SourceActiveAZ,
			SourceActiveAvailabilityZoneID: availabilityZoneID(f.SourceActiveAZ),
			TargetActiveAvailabilityZone:   f.SourceStandbyAZ,
			TargetActiveAvailabilityZoneID: availabilityZoneID(f.SourceStandbyAZ),
			SourceStandbyZones: []failoverZoneItem{{
				AvailabilityZone: f.SourceStandbyAZ, AvailabilityZoneID: availabilityZoneID(f.SourceStandbyAZ),
			}},
			TargetStandbyZones: []failoverZoneItem{{
				AvailabilityZone: f.SourceActiveAZ, AvailabilityZoneID: availabilityZoneID(f.SourceActiveAZ),
			}},
		})
	}

	return &failoverVolumesResponse{Xmlns: ec2XMLNS, RequestID: reqID, VolumeFailovers: items}, nil
}
