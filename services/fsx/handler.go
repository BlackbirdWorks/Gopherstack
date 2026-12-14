package fsx

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/awserr"
	"github.com/blackbirdworks/gopherstack/pkgs/awsmeta"
	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/regionpeers"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

const (
	fsxTargetPrefix = "AWSSimbaAPIService_v20180301."
	matchPriority   = service.PriorityHeaderExact

	opCreateFileSystem           = "CreateFileSystem"
	opCreateFileSystemFromBackup = "CreateFileSystemFromBackup"
	opDescribeFileSystems        = "DescribeFileSystems"
	opDeleteFileSystem           = "DeleteFileSystem"
	opUpdateFileSystem           = "UpdateFileSystem"
	opCreateBackup               = "CreateBackup"
	opDescribeBackups            = "DescribeBackups"
	opDeleteBackup               = "DeleteBackup"
	opCopyBackup                 = "CopyBackup"
	opTagResource                = "TagResource"
	opUntagResource              = "UntagResource"
	opListTagsForResource        = "ListTagsForResource"

	opAssociateFileSystemAliases    = "AssociateFileSystemAliases"
	opDisassociateFileSystemAliases = "DisassociateFileSystemAliases"
	opDescribeFileSystemAliases     = "DescribeFileSystemAliases"

	opCreateDataRepositoryAssociation = "CreateDataRepositoryAssociation"
	opDeleteDataRepositoryAssociation = "DeleteDataRepositoryAssociation"
	opDescribeDataRepositoryAssocs    = "DescribeDataRepositoryAssociations"
	opUpdateDataRepositoryAssociation = "UpdateDataRepositoryAssociation"

	opCancelDataRepositoryTask    = "CancelDataRepositoryTask"
	opCreateDataRepositoryTask    = "CreateDataRepositoryTask"
	opDescribeDataRepositoryTasks = "DescribeDataRepositoryTasks"

	opCreateFileCache    = "CreateFileCache"
	opDeleteFileCache    = "DeleteFileCache"
	opDescribeFileCaches = "DescribeFileCaches"
	opUpdateFileCache    = "UpdateFileCache"

	opCreateSnapshot              = "CreateSnapshot"
	opDeleteSnapshot              = "DeleteSnapshot"
	opDescribeSnapshots           = "DescribeSnapshots"
	opUpdateSnapshot              = "UpdateSnapshot"
	opCopySnapshotAndUpdateVolume = "CopySnapshotAndUpdateVolume"

	opCreateStorageVirtualMachine    = "CreateStorageVirtualMachine"
	opDeleteStorageVirtualMachine    = "DeleteStorageVirtualMachine"
	opDescribeStorageVirtualMachines = "DescribeStorageVirtualMachines"
	opUpdateStorageVirtualMachine    = "UpdateStorageVirtualMachine"

	opCreateVolume              = "CreateVolume"
	opCreateVolumeFromBackup    = "CreateVolumeFromBackup"
	opDeleteVolume              = "DeleteVolume"
	opDescribeVolumes           = "DescribeVolumes"
	opRestoreVolumeFromSnapshot = "RestoreVolumeFromSnapshot"
	opUpdateVolume              = "UpdateVolume"

	opCreateAndAttachS3AccessPoint     = "CreateAndAttachS3AccessPoint"
	opDetachAndDeleteS3AccessPoint     = "DetachAndDeleteS3AccessPoint"
	opDescribeS3AccessPointAttachments = "DescribeS3AccessPointAttachments"

	opDescribeSharedVpcConfiguration = "DescribeSharedVpcConfiguration"
	opUpdateSharedVpcConfiguration   = "UpdateSharedVpcConfiguration"

	opReleaseFileSystemNfsV3Locks     = "ReleaseFileSystemNfsV3Locks"
	opStartMisconfiguredStateRecovery = "StartMisconfiguredStateRecovery"

	opCreateClusterPeer    = "CreateClusterPeer"
	opUpdateClusterPeer    = "UpdateClusterPeer"
	opDeleteClusterPeer    = "DeleteClusterPeer"
	opDescribeClusterPeers = "DescribeClusterPeers"

	opCreateSnapmirrorPolicy     = "CreateSnapmirrorPolicy"
	opUpdateSnapmirrorPolicy     = "UpdateSnapmirrorPolicy"
	opDeleteSnapmirrorPolicy     = "DeleteSnapmirrorPolicy"
	opDescribeSnapmirrorPolicies = "DescribeSnapmirrorPolicies"

	opCreateSnapmirrorRelationship    = "CreateSnapmirrorRelationship"
	opUpdateSnapmirrorRelationship    = "UpdateSnapmirrorRelationship"
	opDeleteSnapmirrorRelationship    = "DeleteSnapmirrorRelationship"
	opDescribeSnapmirrorRelationships = "DescribeSnapmirrorRelationships"

	opCreateSnapshotPolicy     = "CreateSnapshotPolicy"
	opUpdateSnapshotPolicy     = "UpdateSnapshotPolicy"
	opDeleteSnapshotPolicy     = "DeleteSnapshotPolicy"
	opDescribeSnapshotPolicies = "DescribeSnapshotPolicies"

	opCreateStorageVirtualMachinePeer    = "CreateStorageVirtualMachinePeer"
	opUpdateStorageVirtualMachinePeer    = "UpdateStorageVirtualMachinePeer"
	opDeleteStorageVirtualMachinePeer    = "DeleteStorageVirtualMachinePeer"
	opDescribeStorageVirtualMachinePeers = "DescribeStorageVirtualMachinePeers"
)

var errUnknownOperation = errors.New("UnsupportedOperation")

// Handler handles FSx HTTP requests.
type Handler struct {
	Backend StorageBackend
	ops     map[string]service.JSONOpFunc
	peers   *regionpeers.Set[Handler]
	root    *Handler
}

// NewHandler constructs a new Handler.
func NewHandler(b StorageBackend) *Handler {
	h := &Handler{Backend: b}
	h.ops = h.buildOps()

	return h
}

// Name returns the service name.
func (h *Handler) Name() string { return "FSx" }

// Reset resets the backend.
func (h *Handler) Reset() {
	h.Backend.Reset()

	for _, p := range h.peers.Drain() {
		p.Backend.Reset()
	}
}

// GetSupportedOperations returns the list of supported operations.
func (h *Handler) GetSupportedOperations() []string {
	return []string{
		opCreateFileSystem,
		opCreateFileSystemFromBackup,
		opDescribeFileSystems,
		opDeleteFileSystem,
		opUpdateFileSystem,
		opCreateBackup,
		opDescribeBackups,
		opDeleteBackup,
		opCopyBackup,
		opTagResource,
		opUntagResource,
		opListTagsForResource,
		opAssociateFileSystemAliases,
		opDisassociateFileSystemAliases,
		opDescribeFileSystemAliases,
		opCreateDataRepositoryAssociation,
		opDeleteDataRepositoryAssociation,
		opDescribeDataRepositoryAssocs,
		opUpdateDataRepositoryAssociation,
		opCancelDataRepositoryTask,
		opCreateDataRepositoryTask,
		opDescribeDataRepositoryTasks,
		opCreateFileCache,
		opDeleteFileCache,
		opDescribeFileCaches,
		opUpdateFileCache,
		opCreateSnapshot,
		opDeleteSnapshot,
		opDescribeSnapshots,
		opUpdateSnapshot,
		opCopySnapshotAndUpdateVolume,
		opCreateStorageVirtualMachine,
		opDeleteStorageVirtualMachine,
		opDescribeStorageVirtualMachines,
		opUpdateStorageVirtualMachine,
		opCreateVolume,
		opCreateVolumeFromBackup,
		opDeleteVolume,
		opDescribeVolumes,
		opRestoreVolumeFromSnapshot,
		opUpdateVolume,
		opCreateAndAttachS3AccessPoint,
		opDetachAndDeleteS3AccessPoint,
		opDescribeS3AccessPointAttachments,
		opDescribeSharedVpcConfiguration,
		opUpdateSharedVpcConfiguration,
		opReleaseFileSystemNfsV3Locks,
		opStartMisconfiguredStateRecovery,
		opCreateClusterPeer,
		opUpdateClusterPeer,
		opDeleteClusterPeer,
		opDescribeClusterPeers,
		opCreateSnapmirrorPolicy,
		opUpdateSnapmirrorPolicy,
		opDeleteSnapmirrorPolicy,
		opDescribeSnapmirrorPolicies,
		opCreateSnapmirrorRelationship,
		opUpdateSnapmirrorRelationship,
		opDeleteSnapmirrorRelationship,
		opDescribeSnapmirrorRelationships,
		opCreateSnapshotPolicy,
		opUpdateSnapshotPolicy,
		opDeleteSnapshotPolicy,
		opDescribeSnapshotPolicies,
		opCreateStorageVirtualMachinePeer,
		opUpdateStorageVirtualMachinePeer,
		opDeleteStorageVirtualMachinePeer,
		opDescribeStorageVirtualMachinePeers,
	}
}

// RouteMatcher returns a matcher that accepts FSx requests by X-Amz-Target.
func (h *Handler) RouteMatcher() service.Matcher {
	return func(c *echo.Context) bool {
		target := c.Request().Header.Get("X-Amz-Target")

		return strings.HasPrefix(target, fsxTargetPrefix)
	}
}

// MatchPriority returns the routing priority.
func (h *Handler) MatchPriority() int { return matchPriority }

// ExtractOperation extracts the FSx operation from the X-Amz-Target header.
func (h *Handler) ExtractOperation(c *echo.Context) string {
	target := c.Request().Header.Get("X-Amz-Target")

	return strings.TrimPrefix(target, fsxTargetPrefix)
}

// ExtractResource extracts a resource identifier from the request body.
func (h *Handler) ExtractResource(c *echo.Context) string {
	body, err := httputils.ReadBody(c.Request())
	if err != nil || len(body) == 0 {
		return ""
	}

	var req struct {
		FileSystemID string `json:"FileSystemId"`
		BackupID     string `json:"BackupId"`
		ResourceARN  string `json:"ResourceARN"`
	}

	_ = json.Unmarshal(body, &req, jsonx.V1())

	switch {
	case req.ResourceARN != "":
		return req.ResourceARN
	case req.FileSystemID != "":
		return req.FileSystemID
	case req.BackupID != "":
		return req.BackupID
	}

	return ""
}

// Snapshot implements persistence.Persistable; other regions ride in an additive "regions" key.
func (h *Handler) Snapshot(ctx context.Context) []byte {
	return h.peers.Snapshot(h.Backend.Snapshot(ctx), func(p *Handler) []byte { return p.Backend.Snapshot(ctx) })
}

// Restore implements persistence.Persistable.
func (h *Handler) Restore(ctx context.Context, data []byte) error {
	if err := h.Backend.Restore(ctx, data); err != nil {
		return err
	}

	return h.peers.Restore(
		data,
		func(p *Handler, d []byte) error { return p.Backend.Restore(ctx, d) },
		func(p *Handler) { p.Backend.Reset() },
	)
}

// Handler returns the echo handler func.
func (h *Handler) Handler() echo.HandlerFunc {
	return func(c *echo.Context) error {
		if p := h.peers.Get(awsmeta.Region(c.Request().Context())); p != nil {
			return p.Handler()(c)
		}

		return service.HandleTarget(
			c, logger.Load(c.Request().Context()),
			"FSx", "application/x-amz-json-1.1",
			h.GetSupportedOperations(),
			h.dispatch,
			h.handleError,
		)
	}
}

func (h *Handler) buildOps() map[string]service.JSONOpFunc {
	return map[string]service.JSONOpFunc{
		opCreateFileSystem:           service.WrapOp(h.handleCreateFileSystem),
		opCreateFileSystemFromBackup: service.WrapOp(h.handleCreateFileSystemFromBackup),
		opDescribeFileSystems:        service.WrapOp(h.handleDescribeFileSystems),
		opDeleteFileSystem:           service.WrapOp(h.handleDeleteFileSystem),
		opUpdateFileSystem:           service.WrapOp(h.handleUpdateFileSystem),
		opCreateBackup:               service.WrapOp(h.handleCreateBackup),
		opDescribeBackups:            service.WrapOp(h.handleDescribeBackups),
		opDeleteBackup:               service.WrapOp(h.handleDeleteBackup),
		opCopyBackup:                 service.WrapOp(h.handleCopyBackup),
		opTagResource:                service.WrapOp(h.handleTagResource),
		opUntagResource:              service.WrapOp(h.handleUntagResource),
		opListTagsForResource:        service.WrapOp(h.handleListTagsForResource),

		opAssociateFileSystemAliases:    service.WrapOp(h.handleAssociateFileSystemAliases),
		opDisassociateFileSystemAliases: service.WrapOp(h.handleDisassociateFileSystemAliases),
		opDescribeFileSystemAliases:     service.WrapOp(h.handleDescribeFileSystemAliases),

		opCreateDataRepositoryAssociation: service.WrapOp(h.handleCreateDataRepositoryAssociation),
		opDeleteDataRepositoryAssociation: service.WrapOp(h.handleDeleteDataRepositoryAssociation),
		opDescribeDataRepositoryAssocs:    service.WrapOp(h.handleDescribeDataRepositoryAssociations),
		opUpdateDataRepositoryAssociation: service.WrapOp(h.handleUpdateDataRepositoryAssociation),

		opCancelDataRepositoryTask:    service.WrapOp(h.handleCancelDataRepositoryTask),
		opCreateDataRepositoryTask:    service.WrapOp(h.handleCreateDataRepositoryTask),
		opDescribeDataRepositoryTasks: service.WrapOp(h.handleDescribeDataRepositoryTasks),

		opCreateFileCache:    service.WrapOp(h.handleCreateFileCache),
		opDeleteFileCache:    service.WrapOp(h.handleDeleteFileCache),
		opDescribeFileCaches: service.WrapOp(h.handleDescribeFileCaches),
		opUpdateFileCache:    service.WrapOp(h.handleUpdateFileCache),

		opCreateSnapshot:              service.WrapOp(h.handleCreateSnapshot),
		opDeleteSnapshot:              service.WrapOp(h.handleDeleteSnapshot),
		opDescribeSnapshots:           service.WrapOp(h.handleDescribeSnapshots),
		opUpdateSnapshot:              service.WrapOp(h.handleUpdateSnapshot),
		opCopySnapshotAndUpdateVolume: service.WrapOp(h.handleCopySnapshotAndUpdateVolume),

		opCreateStorageVirtualMachine:    service.WrapOp(h.handleCreateStorageVirtualMachine),
		opDeleteStorageVirtualMachine:    service.WrapOp(h.handleDeleteStorageVirtualMachine),
		opDescribeStorageVirtualMachines: service.WrapOp(h.handleDescribeStorageVirtualMachines),
		opUpdateStorageVirtualMachine:    service.WrapOp(h.handleUpdateStorageVirtualMachine),

		opCreateVolume:              service.WrapOp(h.handleCreateVolume),
		opCreateVolumeFromBackup:    service.WrapOp(h.handleCreateVolumeFromBackup),
		opDeleteVolume:              service.WrapOp(h.handleDeleteVolume),
		opDescribeVolumes:           service.WrapOp(h.handleDescribeVolumes),
		opRestoreVolumeFromSnapshot: service.WrapOp(h.handleRestoreVolumeFromSnapshot),
		opUpdateVolume:              service.WrapOp(h.handleUpdateVolume),

		opCreateAndAttachS3AccessPoint:     service.WrapOp(h.handleCreateAndAttachS3AccessPoint),
		opDetachAndDeleteS3AccessPoint:     service.WrapOp(h.handleDetachAndDeleteS3AccessPoint),
		opDescribeS3AccessPointAttachments: service.WrapOp(h.handleDescribeS3AccessPointAttachments),

		opDescribeSharedVpcConfiguration: service.WrapOp(h.handleDescribeSharedVpcConfiguration),
		opUpdateSharedVpcConfiguration:   service.WrapOp(h.handleUpdateSharedVpcConfiguration),

		opReleaseFileSystemNfsV3Locks:     service.WrapOp(h.handleReleaseFileSystemNfsV3Locks),
		opStartMisconfiguredStateRecovery: service.WrapOp(h.handleStartMisconfiguredStateRecovery),

		opCreateClusterPeer:    service.WrapOp(h.handleCreateClusterPeer),
		opUpdateClusterPeer:    service.WrapOp(h.handleUpdateClusterPeer),
		opDeleteClusterPeer:    service.WrapOp(h.handleDeleteClusterPeer),
		opDescribeClusterPeers: service.WrapOp(h.handleDescribeClusterPeers),

		opCreateSnapmirrorPolicy:     service.WrapOp(h.handleCreateSnapmirrorPolicy),
		opUpdateSnapmirrorPolicy:     service.WrapOp(h.handleUpdateSnapmirrorPolicy),
		opDeleteSnapmirrorPolicy:     service.WrapOp(h.handleDeleteSnapmirrorPolicy),
		opDescribeSnapmirrorPolicies: service.WrapOp(h.handleDescribeSnapmirrorPolicies),

		opCreateSnapmirrorRelationship:    service.WrapOp(h.handleCreateSnapmirrorRelationship),
		opUpdateSnapmirrorRelationship:    service.WrapOp(h.handleUpdateSnapmirrorRelationship),
		opDeleteSnapmirrorRelationship:    service.WrapOp(h.handleDeleteSnapmirrorRelationship),
		opDescribeSnapmirrorRelationships: service.WrapOp(h.handleDescribeSnapmirrorRelationships),

		opCreateSnapshotPolicy:     service.WrapOp(h.handleCreateSnapshotPolicy),
		opUpdateSnapshotPolicy:     service.WrapOp(h.handleUpdateSnapshotPolicy),
		opDeleteSnapshotPolicy:     service.WrapOp(h.handleDeleteSnapshotPolicy),
		opDescribeSnapshotPolicies: service.WrapOp(h.handleDescribeSnapshotPolicies),

		opCreateStorageVirtualMachinePeer:    service.WrapOp(h.handleCreateStorageVirtualMachinePeer),
		opUpdateStorageVirtualMachinePeer:    service.WrapOp(h.handleUpdateStorageVirtualMachinePeer),
		opDeleteStorageVirtualMachinePeer:    service.WrapOp(h.handleDeleteStorageVirtualMachinePeer),
		opDescribeStorageVirtualMachinePeers: service.WrapOp(h.handleDescribeStorageVirtualMachinePeers),
	}
}

func (h *Handler) dispatch(ctx context.Context, action string, body []byte) ([]byte, error) {
	fn, ok := h.ops[action]
	if !ok {
		return nil, fmt.Errorf("%w: %s", errUnknownOperation, action)
	}

	body, err := decodeNextToken(body)
	if err != nil {
		return nil, err
	}

	result, err := fn(ctx, body)
	if err != nil {
		return nil, err
	}

	out, err := json.Marshal(result, jsonx.V1())
	if err != nil {
		return nil, err
	}

	return encodeNextToken(out), nil
}

func (h *Handler) handleError(_ context.Context, c *echo.Context, _ string, err error) error {
	if code, ok := notFoundErrorCode(err); ok {
		return c.JSON(http.StatusBadRequest, errorResponse(code, err.Error()))
	}

	switch {
	case errors.Is(err, ErrTagLimitExceeded):
		return c.JSON(http.StatusBadRequest, errorResponse("ServiceLimitExceeded", err.Error()))
	case errors.Is(err, ErrTagInvalid):
		return c.JSON(http.StatusBadRequest, errorResponse("BadRequest", err.Error()))
	case errors.Is(err, ErrMissingFileSystemConfiguration):
		return c.JSON(http.StatusBadRequest, errorResponse("MissingFileSystemConfiguration", err.Error()))
	case errors.Is(err, ErrMissingVolumeConfiguration):
		return c.JSON(http.StatusBadRequest, errorResponse("MissingVolumeConfiguration", err.Error()))
	case errors.Is(err, ErrIncompatibleParameter):
		return c.JSON(http.StatusBadRequest, errorResponse("IncompatibleParameterError", err.Error()))
	case errors.Is(err, ErrInvalidNetworkSettings):
		return c.JSON(http.StatusBadRequest, errorResponse("InvalidNetworkSettings", err.Error()))
	case errors.Is(err, ErrDataRepositoryTaskExecuting):
		return c.JSON(http.StatusBadRequest, errorResponse("DataRepositoryTaskExecuting", err.Error()))
	case errors.Is(err, ErrMissingFileCacheConfiguration):
		return c.JSON(http.StatusBadRequest, errorResponse("MissingFileCacheConfiguration", err.Error()))
	case errors.Is(err, awserr.ErrInvalidParameter):
		// BadRequest is real FSx's generic client-error code (see
		// types/errors.go in the SDK); there is no "ValidationError"
		// exception type in FSx.
		return c.JSON(http.StatusBadRequest, errorResponse("BadRequest", err.Error()))
	case errors.Is(err, errUnknownOperation):
		return c.JSON(http.StatusBadRequest, errorResponse("UnsupportedOperation", err.Error()))
	default:
		return c.JSON(http.StatusInternalServerError, errorResponse("InternalFailure", err.Error()))
	}
}

// notFoundErrorCode maps not-found sentinels to AWS error codes. The generic
// awserr.ErrNotFound entry must stay last: every specific sentinel wraps it.
func notFoundErrorCode(err error) (string, bool) {
	for _, m := range notFoundCodes() {
		if errors.Is(err, m.err) {
			return m.code, true
		}
	}

	return "", false
}

type notFoundCode struct {
	err  error
	code string
}

func notFoundCodes() []notFoundCode {
	return []notFoundCode{
		{ErrBackupNotFound, "BackupNotFound"},
		{ErrSnapshotNotFound, "SnapshotNotFound"},
		{ErrStorageVirtualMachineNotFound, "StorageVirtualMachineNotFound"},
		{ErrVolumeNotFound, "VolumeNotFound"},
		{ErrClusterPeerNotFound, "ClusterPeerNotFound"},
		{ErrSnapmirrorPolicyNotFound, "SnapmirrorPolicyNotFound"},
		{ErrSnapmirrorRelationshipNotFound, "SnapmirrorRelationshipNotFound"},
		{ErrSnapshotPolicyNotFound, "SnapshotPolicyNotFound"},
		{ErrStorageVirtualMachinePeerNotFound, "StorageVirtualMachinePeerNotFound"},
		{ErrFileCacheNotFound, "FileCacheNotFound"},
		{ErrDataRepositoryAssociationNotFound, "DataRepositoryAssociationNotFound"},
		{ErrDataRepositoryTaskNotFound, "DataRepositoryTaskNotFound"},
		{ErrS3AccessPointNotFound, "InvalidRequest"},
		{ErrS3AccessPointAttachmentNotFound, "S3AccessPointAttachmentNotFound"},
		{ErrResourceNotFound, "ResourceNotFound"},
		{awserr.ErrNotFound, "FileSystemNotFound"},
	}
}

func notFoundMessage(code string) string {
	return map[string]string{
		"ClusterPeerNotFound":               "No cluster peers were found based upon the supplied parameters.",
		"SnapmirrorPolicyNotFound":          "No SnapMirror policies were found based upon the supplied parameters.",
		"SnapmirrorRelationshipNotFound":    "No SnapMirror relationships were found based upon the supplied parameters.",
		"SnapshotPolicyNotFound":            "No snapshot policies were found based upon the supplied parameters.",
		"StorageVirtualMachinePeerNotFound": "No SVM peers were found based upon the supplied parameters.",
		"BackupNotFound":                    "No Amazon FSx backups were found based upon the supplied parameters.",
		"DataRepositoryAssociationNotFound": "No data repository associations were found based upon the supplied parameters.",
		"DataRepositoryTaskNotFound":        "The data repository task or tasks you specified could not be found.",
		"FileCacheNotFound":                 "No caches were found based upon supplied parameters.",
		"FileSystemNotFound":                "No Amazon FSx file systems were found based upon supplied parameters.",
		"ResourceNotFound":                  "The resource specified by the Amazon Resource Name (ARN) can't be found.",
		"S3AccessPointAttachmentNotFound":   "The access point specified was not found.",
		"SnapshotNotFound":                  "No Amazon FSx snapshots were found based on the supplied parameters.",
		"StorageVirtualMachineNotFound":     "No FSx for ONTAP SVMs were found based upon the supplied parameters.",
		"VolumeNotFound":                    "No Amazon FSx volumes were found based upon the supplied parameters.",
	}[code]
}

func errorResponse(code, msg string) map[string]string {
	msg = strings.TrimPrefix(msg, code+": ")
	if msg == code || msg == "" {
		if def := notFoundMessage(code); def != "" {
			msg = def
		}
	}

	return map[string]string{"__type": code, "message": msg}
}
