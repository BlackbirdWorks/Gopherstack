package workspaces

import (
	"fmt"
	"net/http"
)

const (
	errValidation   = "ValidationException"
	errConflict     = "ConflictException"
	errServiceQuota = "ServiceQuotaExceededException"
)

type apiError struct {
	code       string
	msg        string
	resourceID string
	status     int
}

func (e *apiError) Error() string { return e.code + ": " + e.msg }

func newAPIError(code string, status int, resourceID, format string, a ...any) error {
	return &apiError{code: code, status: status, resourceID: resourceID, msg: fmt.Sprintf(format, a...)}
}

func validationErr(format string, a ...any) error {
	return newAPIError(errValidation, http.StatusBadRequest, "", format, a...)
}

func conflictErr(resourceID, format string, a ...any) error {
	return newAPIError(errConflict, http.StatusConflict, resourceID, format, a...)
}

func notFoundErr(format string, a ...any) error {
	return newAPIError(errResourceNotFound, http.StatusNotFound, "", format, a...)
}

func quotaErr(format string, a ...any) error {
	return newAPIError(errServiceQuota, http.StatusBadRequest, "", format, a...)
}
