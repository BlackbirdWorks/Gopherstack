package s3files

import (
	"context"
	"net/http"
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

// CreateMountSession issues one endpoint per available mount target of an available file system.
func (b *InMemoryBackend) CreateMountSession(
	ctx context.Context, fileSystemRef, networkOrigin, preferredAZ string,
) (*MountSession, error) {
	switch networkOrigin {
	case "", networkOriginAWS:
	case networkOriginExternal:
		return nil, validation("NetworkOrigin " + networkOriginExternal + " is not supported")
	default:
		return nil, validation("NetworkOrigin must be " + networkOriginAWS)
	}

	region := getRegion(ctx, b.region)

	b.mu.RLock("CreateMountSession")
	defer b.mu.RUnlock()

	fs, err := b.liveFileSystem(region, fileSystemRef)
	if err != nil {
		return nil, err
	}

	if state, _ := b.state(&fs.Lifecycle); state != statusAvailable {
		return nil, conflict("file-system", fs.ID, "File system "+fs.ID+" is "+state+", not "+statusAvailable)
	}

	now := b.now()
	out := &MountSession{FileSystemID: fs.ID, PreferredAvailabilityZoneID: preferredAZ}

	for _, mt := range b.mountTargets.All() {
		if mt.FileSystemID != fs.ID || mt.Region != region || (mt.IPv4Address == "" && mt.IPv6Address == "") {
			continue
		}

		if state, gone := b.state(&mt.Lifecycle); gone || state != statusAvailable {
			continue
		}

		out.Endpoints = append(out.Endpoints, MountSessionEndpoint{
			AvailabilityZoneID: mt.AvailabilityZoneID,
			IPv4Address:        mt.IPv4Address,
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

type createMountSessionRequest struct {
	NetworkOrigin               string `json:"networkOrigin"`
	PreferredAvailabilityZoneID string `json:"preferredAvailabilityZoneId"`
}

func (h *Handler) createMountSession(ctx context.Context, _ *http.Request, id string, body []byte) (int, any, error) {
	var req createMountSessionRequest
	if err := decode(body, &req); err != nil {
		return 0, nil, err
	}

	ms, err := h.Backend.CreateMountSession(ctx, id, req.NetworkOrigin, req.PreferredAvailabilityZoneID)
	if err != nil {
		return 0, nil, err
	}

	endpoints := make([]map[string]any, 0, len(ms.Endpoints))

	for _, e := range ms.Endpoints {
		m := map[string]any{
			"availabilityZoneId": e.AvailabilityZoneID,
			"mountToken":         e.MountToken,
			"port":               e.Port,
			"issuedAt":           awstime.Epoch(e.IssuedAt),
		}
		if e.IPv4Address != "" {
			m["ipv4Address"] = e.IPv4Address
		}

		if e.IPv6Address != "" {
			m["ipv6Address"] = e.IPv6Address
		}

		endpoints = append(endpoints, m)
	}

	resp := map[string]any{"fileSystemId": ms.FileSystemID, "endpoints": endpoints}
	if ms.PreferredAvailabilityZoneID != "" {
		resp["preferredAvailabilityZoneId"] = ms.PreferredAvailabilityZoneID
	}

	return http.StatusOK, resp, nil
}
