package rds

import "github.com/blackbirdworks/gopherstack/pkgs/awserr"

var (
	ErrBranchAlreadyExists            = awserr.New("BranchAlreadyExists", awserr.ErrAlreadyExists)
	ErrBranchNotFound                 = awserr.New("BranchNotFound", awserr.ErrNotFound)
	ErrBranchQuotaExceeded            = awserr.New("BranchQuotaExceeded", awserr.ErrConflict)
	ErrInvalidBranchSource            = awserr.New("InvalidBranchSource", awserr.ErrInvalidParameter)
	ErrInvalidBranchState             = awserr.New("InvalidBranchState", awserr.ErrConflict)
	ErrDataGroupEndpointAlreadyExists = awserr.New(
		"DataGroupEndpointAlreadyExistsFault",
		awserr.ErrAlreadyExists,
	)
	ErrDataGroupEndpointNameRequired = awserr.New(
		"DataGroupEndpointNameRequiredFault",
		awserr.ErrInvalidParameter,
	)
	ErrDataGroupNameInUse               = awserr.New("DataGroupNameInUseFault", awserr.ErrAlreadyExists)
	ErrDataGroupNotFound                = awserr.New("DataGroupNotFoundFault", awserr.ErrNotFound)
	ErrDataGroupRestoreWindowNotFound   = awserr.New("DataGroupRestoreWindowNotFoundFault", awserr.ErrNotFound)
	ErrInvalidDataGroupState            = awserr.New("InvalidDataGroupStateFault", awserr.ErrConflict)
	ErrClusterSnapshotDataGroupNotFound = awserr.New(
		"DBClusterSnapshotDataGroupNotFoundFault",
		awserr.ErrNotFound,
	)
	ErrDBCapacityReservationAlreadyExists = awserr.New(
		"DBCapacityReservationAlreadyExists",
		awserr.ErrAlreadyExists,
	)
	ErrDBCapacityReservationNotFound    = awserr.New("DBCapacityReservationNotFound", awserr.ErrNotFound)
	ErrDBCapacityReservationUnsupported = awserr.New(
		"DBCapacityReservationUnsupported",
		awserr.ErrInvalidParameter,
	)
	ErrInvalidDBCapacityReservationState   = awserr.New("InvalidDBCapacityReservationState", awserr.ErrConflict)
	ErrDBClusterGroupAlreadyExists         = awserr.New("DBClusterGroupAlreadyExists", awserr.ErrAlreadyExists)
	ErrDBClusterGroupNotFound              = awserr.New("DBClusterGroupNotFound", awserr.ErrNotFound)
	ErrDBClusterGroupSnapshotAlreadyExists = awserr.New(
		"DBClusterGroupSnapshotAlreadyExists",
		awserr.ErrAlreadyExists,
	)
	ErrDBClusterGroupSnapshotNotFound        = awserr.New("DBClusterGroupSnapshotNotFound", awserr.ErrNotFound)
	ErrDBClusterGroupAutomatedBackupNotFound = awserr.New(
		"DBClusterGroupAutomatedBackupNotFound",
		awserr.ErrNotFound,
	)
	ErrInvalidDBClusterGroupState                = awserr.New("InvalidDBClusterGroupState", awserr.ErrConflict)
	ErrInvalidDBClusterGroupSnapshotState        = awserr.New("InvalidDBClusterGroupSnapshotState", awserr.ErrConflict)
	ErrInvalidDBClusterGroupAutomatedBackupState = awserr.New(
		"InvalidDBClusterGroupAutomatedBackupState",
		awserr.ErrConflict,
	)
	ErrInvalidIntegrationState = awserr.New("InvalidIntegrationStateFault", awserr.ErrConflict)
)
