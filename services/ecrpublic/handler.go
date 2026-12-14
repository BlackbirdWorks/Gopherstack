package ecrpublic

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/awserr"
	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

// ecrPublicTargetPrefix is the X-Amz-Target service prefix, confirmed against
// aws-sdk-go-v2/service/ecrpublic@v1.47.1 api_client.go:
// options.Protocol = awsjson.New11(schemas.SpencerFrontendService).
const ecrPublicTargetPrefix = "SpencerFrontendService."

var errUnknownAction = errors.New("UnknownOperationException")

// Handler is the HTTP handler for the Amazon ECR Public control-plane API.
type Handler struct {
	Backend       Backend
	ops           map[string]service.JSONOpFunc
	AccountID     string
	DefaultRegion string
}

// NewHandler creates a new Amazon ECR Public handler.
func NewHandler(backend Backend) *Handler {
	h := &Handler{Backend: backend}
	h.ops = h.buildOps()

	return h
}

// Reset clears backend state.
func (h *Handler) Reset() { h.Backend.Reset() }

// Name returns the service name.
func (h *Handler) Name() string { return "ECRPublic" }

// GetSupportedOperations returns the list of supported operations, matching
// aws-sdk-go-v2/service/ecrpublic@v1.47.1's client method set exactly.
func (h *Handler) GetSupportedOperations() []string {
	ops := make([]string, 0, len(h.ops))
	for op := range h.ops {
		ops = append(ops, op)
	}

	return ops
}

// ChaosServiceName returns the lowercase AWS service name for fault rule matching.
func (h *Handler) ChaosServiceName() string { return "ecrpublic" }

// ChaosOperations returns all operations that can be fault-injected.
func (h *Handler) ChaosOperations() []string { return h.GetSupportedOperations() }

// ChaosRegions returns all regions this handler handles. Amazon ECR Public is
// us-east-1-only, matching the real service.
func (h *Handler) ChaosRegions() []string { return []string{"us-east-1"} }

// RouteMatcher matches requests carrying the SpencerFrontendService X-Amz-Target prefix.
func (h *Handler) RouteMatcher() service.Matcher {
	return func(c *echo.Context) bool {
		return strings.HasPrefix(c.Request().Header.Get("X-Amz-Target"), ecrPublicTargetPrefix)
	}
}

// MatchPriority returns the routing priority for header-exact matching.
func (h *Handler) MatchPriority() int { return service.PriorityHeaderExact }

// ExtractOperation extracts the action name from the X-Amz-Target header.
func (h *Handler) ExtractOperation(c *echo.Context) string {
	target := c.Request().Header.Get("X-Amz-Target")

	return strings.TrimPrefix(target, ecrPublicTargetPrefix)
}

// ExtractResource extracts the repository name from the request body, when present.
func (h *Handler) ExtractResource(c *echo.Context) string {
	body, err := httputils.ReadBody(c.Request())
	if err != nil {
		return ""
	}

	var req struct {
		RepositoryName string `json:"repositoryName"`
	}

	_ = json.Unmarshal(body, &req, jsonx.V1())

	return req.RepositoryName
}

// Handler returns the Echo handler function for Amazon ECR Public requests.
func (h *Handler) Handler() echo.HandlerFunc {
	return func(c *echo.Context) error {
		ctx := c.Request().Context()

		return service.HandleTarget(
			c, logger.Load(ctx),
			"ECRPublic", "application/x-amz-json-1.1",
			h.GetSupportedOperations(),
			h.dispatch,
			h.handleError,
		)
	}
}

// registryIDOrDefault returns registryID if set, else the backend's own account ID.
func (h *Handler) registryIDOrDefault(registryID string) string {
	if registryID != "" {
		return registryID
	}

	return h.Backend.AccountID()
}

func (h *Handler) buildOps() map[string]service.JSONOpFunc {
	ops := make(map[string]service.JSONOpFunc)

	maps.Copy(ops, h.buildRepositoryOps())
	maps.Copy(ops, h.buildCatalogOps())
	maps.Copy(ops, h.buildPolicyOps())
	maps.Copy(ops, h.buildTagOps())
	maps.Copy(ops, h.buildAuthOps())
	maps.Copy(ops, h.buildImageOps())
	maps.Copy(ops, h.buildLayerOps())
	maps.Copy(ops, h.buildPremiumOps())
	maps.Copy(ops, h.buildEntitledOps())
	maps.Copy(ops, h.buildReportOps())

	return ops
}

func (h *Handler) dispatch(ctx context.Context, action string, body []byte) ([]byte, error) {
	fn, ok := h.ops[action]
	if !ok {
		return nil, fmt.Errorf("%w: %s", errUnknownAction, action)
	}

	result, err := fn(ctx, body)
	if err != nil {
		return nil, err
	}

	return json.Marshal(result, jsonx.V1())
}

func (h *Handler) handleError(_ context.Context, c *echo.Context, _ string, err error) error {
	status, errType := classifyError(err)

	return c.JSON(status, map[string]string{"__type": errType, "message": h.errorMessage(err, errType)})
}

// errorMessage drops the exception-name prefix the sentinel errors carry and
// words the repository-scoped errors the way ECR Public does.
const errTypeRepositoryNotFound = "RepositoryNotFoundException"

func (h *Handler) errorMessage(err error, errType string) string {
	detail := strings.TrimPrefix(err.Error(), errType)
	detail = strings.TrimPrefix(detail, ": ")
	// Escaped so a name can never close the quotes in the message (repository names never contain them).
	detail = strings.ReplaceAll(detail, "'", `\'`)
	registry := h.Backend.AccountID()

	switch errType {
	case errTypeRepositoryNotFound:
		return fmt.Sprintf(
			"The repository with name '%s' does not exist in the registry with id '%s'", detail, registry)
	case "RepositoryAlreadyExistsException":
		return fmt.Sprintf(
			"The repository with name '%s' already exists in the registry with id '%s'",
			detail,
			registry,
		)
	case "RepositoryNotEmptyException":
		return fmt.Sprintf(
			"The repository with name '%s' in registry with id '%s' cannot be deleted because it still contains images",
			detail, registry)
	case "RepositoryPolicyNotFoundException":
		return fmt.Sprintf(
			"Repository policy does not exist for the repository with name '%s' in the registry with id '%s'",
			detail, registry)
	case "RegistryNotFoundException":
		return fmt.Sprintf("The registry with id '%s' does not exist", detail)
	}

	if detail == "" {
		return errType
	}

	return detail
}

// classifyError maps a backend/dispatch error to its HTTP status and AWS
// exception name. Every entry's status/name was confirmed against this
// service's response_snapshot/*.error.snap fixtures.
func classifyError(err error) (int, string) {
	singleErrStatus := []struct {
		err     error
		errType string
	}{
		{ErrRepositoryNotFound, errTypeRepositoryNotFound},
		{ErrRepositoryAlreadyExists, "RepositoryAlreadyExistsException"},
		{ErrRepositoryNotEmpty, "RepositoryNotEmptyException"},
		{ErrRepositoryPolicyNotFound, "RepositoryPolicyNotFoundException"},
		{ErrRegistryNotFound, "RegistryNotFoundException"},
		{ErrTooManyTags, "TooManyTagsException"},
		{ErrInvalidTagParameter, "InvalidTagParameterException"},
		{ErrUploadNotFound, "UploadNotFoundException"},
		{ErrEmptyUpload, "EmptyUploadException"},
		{ErrLayerPartTooSmall, "LayerPartTooSmallException"},
		{ErrInvalidLayerPart, "InvalidLayerPartException"},
		{ErrInvalidLayer, "InvalidLayerException"},
		{ErrLayerAlreadyExists, "LayerAlreadyExistsException"},
		{ErrLayersNotFound, "LayersNotFoundException"},
		{ErrImageNotFound, "ImageNotFoundException"},
		{ErrReferencedImagesMissing, "ReferencedImagesNotFoundException"},
		{ErrImageAlreadyExists, "ImageAlreadyExistsException"},
		{ErrImageDigestDoesNotMatch, "ImageDigestDoesNotMatchException"},
		{ErrImageTagAlreadyExists, "ImageTagAlreadyExistsException"},
		{ErrValidation, "ValidationException"},
		{ErrAssociationAlreadyExists, "AssociationAlreadyExistsException"},
		{ErrAssociationNotFound, "AssociationNotFoundException"},
		{ErrLimitExceeded, "LimitExceededException"},
		{ErrDeletionNotAllowed, "DeletionNotAllowedException"},
		{ErrEntitlementNotFound, "EntitlementNotFoundException"},
		{ErrPublisherReportNotFound, "PublisherReportNotFoundException"},
		{ErrScanNotFound, "ScanNotFoundException"},
		{ErrUnsupportedCommand, "UnsupportedCommandException"},
		{ErrInvalidParameter, "InvalidParameterException"},
	}

	for _, e := range singleErrStatus {
		if errors.Is(err, e.err) {
			return http.StatusBadRequest, e.errType
		}
	}

	switch {
	case errors.Is(err, errUnknownAction):
		return http.StatusBadRequest, "UnknownOperationException"
	case jsonx.IsSyntaxError(err), jsonx.IsTypeError(err):
		return http.StatusBadRequest, "InvalidParameterException"
	case errors.Is(err, awserr.ErrNotFound):
		return http.StatusBadRequest, "RepositoryNotFoundException"
	default:
		return http.StatusInternalServerError, "ServerException"
	}
}
