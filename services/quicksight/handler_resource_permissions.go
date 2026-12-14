package quicksight

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

const (
	opDescribeResourcePermissions = "DescribeResourcePermissions"
	opUpdateResourcePermissions   = "UpdateResourcePermissions"

	pathSegAccountResourcePermissions = "account-resource-permissions"

	keyRoleType               = "RoleType"
	keyCustomerManagedRoleArn = "CustomerManagedRoleArn"
)

// classifyResourcePermissionsPaths routes /accounts/{id}/account-resource-permissions.
func classifyResourcePermissionsPaths(method string, segs []string, n int) (string, string) {
	if n != nSegsAccountRes {
		return opUnknown, ""
	}

	switch method {
	case http.MethodGet:
		return opDescribeResourcePermissions, seg(segs, segAccountID)
	case http.MethodPut:
		return opUpdateResourcePermissions, seg(segs, segAccountID)
	}

	return opUnknown, ""
}

func resourcePermissionsResponse(r ResourcePermissionsRole) map[string]any {
	m := map[string]any{keyRoleType: r.RoleType, keyRequestID: reqIDPlaceholder, keyStatus: http.StatusOK}
	if r.CustomerManagedRoleArn != "" {
		m[keyCustomerManagedRoleArn] = r.CustomerManagedRoleArn
	}

	return m
}

func (h *Handler) handleDescribeResourcePermissions(c *echo.Context) error {
	return writeJSON(c, http.StatusOK, resourcePermissionsResponse(h.Backend.DescribeResourcePermissions()))
}

func (h *Handler) handleUpdateResourcePermissions(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	r, err := h.Backend.UpdateResourcePermissions(
		strField(body, keyRoleType),
		strField(body, keyCustomerManagedRoleArn),
	)
	if err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, resourcePermissionsResponse(r))
}
