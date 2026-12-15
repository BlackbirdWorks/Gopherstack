package inspector2

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	onDemandResourceAMI = "AMI"

	onDemandInProgress = "IN_PROGRESS"
	onDemandSuccessful = "SUCCESSFUL"
	onDemandFailed     = "FAILED"

	onDemandReasonUnsupportedOS      = "UNSUPPORTED_OS"
	onDemandReasonResourceTerminated = "RESOURCE_TERMINATED"

	defaultOnDemandScanPage = 50
)

var amiIDPattern = regexp.MustCompile(`^ami-[0-9a-f]{8}([0-9a-f]{9})?$`)

// AMIInfo is what an AMI resolver reports about an image.
type AMIInfo struct {
	Platform string
}

// AMIResolver looks an AMI up in the sibling EC2 service.
type AMIResolver interface {
	LookupAMI(region, imageID string) (AMIInfo, bool)
}

// OnDemandScan is one scan started with StartOnDemandScan.
type OnDemandScan struct {
	StartedAt     time.Time `json:"startedAt"`
	CompletedAt   time.Time `json:"completedAt,omitzero"`
	ScanID        string    `json:"scanId"`
	ResourceID    string    `json:"resourceId"`
	ResourceType  string    `json:"resourceType"`
	Status        string    `json:"status"`
	StatusReason  string    `json:"statusReason,omitempty"`
	AWSAccountKey string    `json:"accountId,omitempty"`
}

func onDemandScanKeyFn(v *OnDemandScan) string { return v.ScanID }

// SetAMIResolver wires the EC2 lookup used to validate and classify scanned AMIs.
func (b *InMemoryBackend) SetAMIResolver(r AMIResolver) {
	b.mu.Lock("SetAMIResolver")
	defer b.mu.Unlock()

	b.amiResolver = r
}

func validateOnDemandTarget(resourceType, resourceID string) error {
	if resourceType != onDemandResourceAMI {
		return fmt.Errorf("%w: resourceType must be AMI", ErrValidation)
	}

	if !amiIDPattern.MatchString(resourceID) {
		return fmt.Errorf("%w: resourceId must be an AMI id such as ami-0123456789abcdef0", ErrValidation)
	}

	return nil
}

// settleOnDemandScanLocked finishes an in-progress scan once the lifecycle delay has passed.
func (b *InMemoryBackend) settleOnDemandScanLocked(s *OnDemandScan) {
	if s.Status != onDemandInProgress {
		return
	}

	done := s.StartedAt.Add(b.lifecycleDelay)
	if b.now().Before(done) {
		return
	}

	s.CompletedAt = done
	s.Status = onDemandSuccessful

	if b.amiResolver == nil {
		return
	}

	info, ok := b.amiResolver.LookupAMI(b.region, s.ResourceID)

	switch {
	case !ok:
		s.Status, s.StatusReason = onDemandFailed, onDemandReasonResourceTerminated
	case strings.EqualFold(info.Platform, "windows"):
		s.Status, s.StatusReason = onDemandFailed, onDemandReasonUnsupportedOS
	}
}

// StartOnDemandScan starts a scan of an AMI and returns its id.
func (b *InMemoryBackend) StartOnDemandScan(resourceType, resourceID string) (string, error) {
	if err := validateOnDemandTarget(resourceType, resourceID); err != nil {
		return "", err
	}

	b.mu.Lock("StartOnDemandScan")
	defer b.mu.Unlock()

	if b.amiResolver != nil {
		if _, ok := b.amiResolver.LookupAMI(b.region, resourceID); !ok {
			return "", fmt.Errorf("%w: AMI %s not found", ErrReportNotFound, resourceID)
		}
	}

	for _, s := range b.onDemandScans.All() {
		b.settleOnDemandScanLocked(s)

		if s.ResourceID == resourceID && s.Status == onDemandInProgress {
			return "", fmt.Errorf("%w: a scan of %s is already in progress", ErrOnDemandScanInProgress, resourceID)
		}
	}

	scan := &OnDemandScan{
		ScanID: uuid.NewString(), ResourceID: resourceID, ResourceType: resourceType,
		Status: onDemandInProgress, StartedAt: b.now().UTC(),
	}
	b.onDemandScans.Put(scan)
	b.settleOnDemandScanLocked(scan)

	return scan.ScanID, nil
}

// GetOnDemandScanStatus returns the scan, settling it first.
func (b *InMemoryBackend) GetOnDemandScanStatus(resourceType, resourceID, scanID string) (OnDemandScan, error) {
	if err := validateOnDemandTarget(resourceType, resourceID); err != nil {
		return OnDemandScan{}, err
	}

	b.mu.Lock("GetOnDemandScanStatus")
	defer b.mu.Unlock()

	s, ok := b.onDemandScans.Get(scanID)
	if !ok || s.ResourceID != resourceID || s.ResourceType != resourceType {
		return OnDemandScan{}, fmt.Errorf("%w: scan %s not found", ErrReportNotFound, scanID)
	}

	b.settleOnDemandScanLocked(s)

	return *s, nil
}

// ListOnDemandScans lists a resource's scans, newest first.
func (b *InMemoryBackend) ListOnDemandScans(
	resourceType, resourceID, nextToken string, maxResults int,
) (page.Page[OnDemandScan], error) {
	if err := validateOnDemandTarget(resourceType, resourceID); err != nil {
		return page.Page[OnDemandScan]{}, err
	}

	b.mu.Lock("ListOnDemandScans")
	defer b.mu.Unlock()

	var all []OnDemandScan

	for _, s := range b.onDemandScans.All() {
		if s.ResourceID != resourceID || s.ResourceType != resourceType {
			continue
		}

		b.settleOnDemandScanLocked(s)
		all = append(all, *s)
	}

	slices.SortFunc(all, func(a, c OnDemandScan) int {
		if d := c.StartedAt.Compare(a.StartedAt); d != 0 {
			return d
		}

		return strings.Compare(a.ScanID, c.ScanID)
	})

	return page.New(all, nextToken, maxResults, defaultOnDemandScanPage), nil
}
