package quicksight

import "github.com/labstack/echo/v5"

func resourcePermissionsOps() []string {
	return []string{opDescribeResourcePermissions, opUpdateResourcePermissions}
}

// isAccessLayerOp reports whether op belongs to the policy assignment, access control application,
// inbound connector, knowledge base refresh schedule or account resource permissions families.
func isAccessLayerOp(op string) bool {
	return isPolicyAssignmentOp(op) || isAccessControlOp(op) || isInboundConnectorOp(op) ||
		isKBRefreshScheduleOp(op) || op == opDescribeResourcePermissions || op == opUpdateResourcePermissions
}

func (h *Handler) dispatchAccessLayer(c *echo.Context, op string) error {
	switch {
	case isPolicyAssignmentOp(op):
		return h.dispatchPolicyAssignment(c, op)
	case isAccessControlOp(op):
		return h.dispatchAccessControl(c, op)
	case isInboundConnectorOp(op):
		return h.dispatchInboundConnector(c, op)
	case isKBRefreshScheduleOp(op):
		return h.dispatchKBRefreshSchedule(c, op)
	case op == opDescribeResourcePermissions:
		return h.handleDescribeResourcePermissions(c)
	}

	return h.handleUpdateResourcePermissions(c)
}
