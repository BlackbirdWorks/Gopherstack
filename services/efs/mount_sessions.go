package efs

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

const (
	networkOriginAWS      = "AWS_NETWORK"
	networkOriginExternal = "EXTERNAL_NETWORK"
	nfsPort               = 2049
	mountTokenLength      = 64
)

// MountSessionEndpoint is one endpoint of a mount session.
type MountSessionEndpoint struct {
	IssuedAt           time.Time
	AvailabilityZoneID string
	IPv4Address        string
	IPv6Address        string
	MountToken         string
	Port               int32
}

// MountSession is the result of CreateMountSession.
type MountSession struct {
	FileSystemID                string
	PreferredAvailabilityZoneID string
	Endpoints                   []MountSessionEndpoint
}

// CreateMountSession issues one endpoint per mount target of an available file system.
func (b *InMemoryBackend) CreateMountSession(
	ctx context.Context, fileSystemID, networkOrigin, preferredAZ string,
) (*MountSession, error) {
	switch networkOrigin {
	case "", networkOriginAWS:
	case networkOriginExternal:
		return nil, fmt.Errorf("%w: NetworkOrigin %s is not supported", ErrBadRequest, networkOriginExternal)
	default:
		return nil, fmt.Errorf("%w: NetworkOrigin must be %s", ErrBadRequest, networkOriginAWS)
	}

	region := getRegion(ctx, b.region)

	b.mu.RLock("CreateMountSession")
	defer b.mu.RUnlock()

	fs, ok := b.fileSystems.Get(regionKey(region, fileSystemID))
	if !ok {
		return nil, fmt.Errorf("%w: file system %s not found", ErrNotFound, fileSystemID)
	}

	if err := b.checkFileSystemAvailable(fs); err != nil {
		return nil, err
	}

	now := time.Now()
	out := &MountSession{FileSystemID: fileSystemID, PreferredAvailabilityZoneID: preferredAZ}

	for _, mt := range b.mountTargetsByRegion.Get(region) {
		if mt.FileSystemID != fileSystemID || mt.LifeCycleState != statusAvailable ||
			(mt.IPAddress == "" && mt.IPv6Address == "") {
			continue
		}

		out.Endpoints = append(out.Endpoints, MountSessionEndpoint{
			AvailabilityZoneID: mt.AvailabilityZoneID,
			IPv4Address:        mt.IPAddress,
			IPv6Address:        mt.IPv6Address,
			MountToken:         awsid.NewN("", mountTokenLength),
			Port:               nfsPort,
			IssuedAt:           now,
		})
	}

	slices.SortStableFunc(out.Endpoints, func(a, c MountSessionEndpoint) int {
		return preferenceRank(a, preferredAZ) - preferenceRank(c, preferredAZ)
	})

	return out, nil
}

func preferenceRank(e MountSessionEndpoint, preferredAZ string) int {
	if preferredAZ != "" && e.AvailabilityZoneID == preferredAZ {
		return 0
	}

	return 1
}

func mountSessionEndpointsWire(eps []MountSessionEndpoint) []map[string]any {
	out := make([]map[string]any, 0, len(eps))

	for _, e := range eps {
		m := map[string]any{
			"AvailabilityZoneId": e.AvailabilityZoneID,
			"MountToken":         e.MountToken,
			"Port":               e.Port,
			"IssuedAt":           awstime.Epoch(e.IssuedAt),
		}
		if e.IPv4Address != "" {
			m["Ipv4Address"] = e.IPv4Address
		}

		if e.IPv6Address != "" {
			m["Ipv6Address"] = e.IPv6Address
		}

		out = append(out, m)
	}

	return out
}
