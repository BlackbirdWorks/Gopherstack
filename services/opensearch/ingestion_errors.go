package opensearch

import (
	"fmt"
	"net/http"
)

type opError struct {
	code   string
	msg    string
	status int
}

func (e *opError) Error() string { return e.code + ": " + e.msg }

func newOpError(code string, status int, format string, a ...any) error {
	return &opError{code: code, status: status, msg: fmt.Sprintf(format, a...)}
}

func opValidation(format string, a ...any) error {
	return newOpError(errValidation, http.StatusBadRequest, format, a...)
}

func opNotFound(format string, a ...any) error {
	return newOpError(errResourceNotFound, http.StatusNotFound, format, a...)
}

func opConflict(format string, a ...any) error {
	return newOpError("ConflictException", http.StatusConflict, format, a...)
}

func opAlreadyExists(scope, format string, a ...any) error {
	if scope == ingestScopeCollection {
		return opConflict(format, a...)
	}

	return newOpError("ResourceAlreadyExistsException", http.StatusConflict, format, a...)
}
