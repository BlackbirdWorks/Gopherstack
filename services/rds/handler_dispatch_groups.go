package rds

import "net/url"

// dispatchClusterGroupOps routes DB cluster group operations.
func (h *Handler) dispatchClusterGroupOps(action string, vals url.Values) (any, error) {
	switch action {
	case "CreateDBClusterGroup":
		return h.handleCreateDBClusterGroup(vals)
	case "ModifyDBClusterGroup":
		return h.handleModifyDBClusterGroup(vals)
	case "DeleteDBClusterGroup":
		return h.handleDeleteDBClusterGroup(vals)
	case "DescribeDBClusterGroups":
		return h.handleDescribeDBClusterGroups(vals)
	case "AddDBClusterToDBClusterGroup":
		return h.handleAddDBClusterToDBClusterGroup(vals)
	case "RemoveDBClusterFromDBClusterGroup":
		return h.handleRemoveDBClusterFromDBClusterGroup(vals)
	case "CreateDBClusterGroupSnapshot":
		return h.handleCreateDBClusterGroupSnapshot(vals)
	case "DeleteDBClusterGroupSnapshot":
		return h.handleDeleteDBClusterGroupSnapshot(vals)
	case "DescribeDBClusterGroupSnapshots":
		return h.handleDescribeDBClusterGroupSnapshots(vals)
	default:
		return h.dispatchGroupBackupOps(action, vals)
	}
}

// dispatchGroupBackupOps routes DB cluster group backup and restore operations.
func (h *Handler) dispatchGroupBackupOps(action string, vals url.Values) (any, error) {
	switch action {
	case "DescribeDBClusterGroupAutomatedBackups":
		return h.handleDescribeDBClusterGroupAutomatedBackups(vals)
	case "DeleteDBClusterGroupAutomatedBackup":
		return h.handleDeleteDBClusterGroupAutomatedBackup(vals)
	case "DescribeDBClusterGroupAutomatedBackupMembers":
		return h.handleDescribeDBClusterGroupAutomatedBackupMembers(vals)
	case "RestoreDBClusterGroupFromSnapshot":
		return h.handleRestoreDBClusterGroupFromSnapshot(vals)
	case "RestoreDBClusterGroupToPointInTime":
		return h.handleRestoreDBClusterGroupToPointInTime(vals)
	default:
		return h.dispatchCapacityBranchOps(action, vals)
	}
}

// dispatchCapacityBranchOps routes capacity reservation, branch and integration resync operations.
func (h *Handler) dispatchCapacityBranchOps(action string, vals url.Values) (any, error) {
	switch action {
	case "CreateDBCapacityReservation":
		return h.handleCreateDBCapacityReservation(vals)
	case "ModifyDBCapacityReservation":
		return h.handleModifyDBCapacityReservation(vals)
	case "CancelDBCapacityReservation":
		return h.handleCancelDBCapacityReservation(vals)
	case "DescribeDBCapacityReservations":
		return h.handleDescribeDBCapacityReservations(vals)
	case "CreateBranch":
		return h.handleCreateBranch(vals)
	case "DeleteBranch":
		return h.handleDeleteBranch(vals)
	case "DescribeBranches":
		return h.handleDescribeBranches(vals)
	case "ResyncIntegration":
		return h.handleResyncIntegration(vals)
	default:
		return h.dispatchDataGroupOps(action, vals)
	}
}

// dispatchDataGroupOps routes data group operations.
func (h *Handler) dispatchDataGroupOps(action string, vals url.Values) (any, error) {
	switch action {
	case "CreateDataGroup":
		return h.handleCreateDataGroup(vals)
	case "DeleteDataGroup":
		return h.handleDeleteDataGroup(vals)
	case "ModifyDataGroup":
		return h.handleModifyDataGroup(vals)
	case "MoveDataGroup":
		return h.handleMoveDataGroup(vals)
	case "DescribeDataGroups":
		return h.handleDescribeDataGroups(vals)
	case "DescribeDataGroupRestoreWindows":
		return h.handleDescribeDataGroupRestoreWindows(vals)
	case "DescribeDBClusterSnapshotDataGroups":
		return h.handleDescribeDBClusterSnapshotDataGroups(vals)
	default:
		return h.dispatchExtended16(action, vals)
	}
}
