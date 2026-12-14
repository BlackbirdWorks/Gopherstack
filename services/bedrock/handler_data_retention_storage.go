package bedrock

import (
	"fmt"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
)

func validationErr(msg string) error { return fmt.Errorf("%w: %s", ErrValidation, msg) }

type retentionStorageConfigWire struct {
	KmsKeyArn     string `json:"kmsKeyArn"`
	S3BucketArn   string `json:"s3BucketArn"`
	S3BucketOwner string `json:"s3BucketOwner"`
}

type retentionStorageWire struct {
	StorageConfiguration *retentionStorageConfigWire `json:"storageConfiguration,omitempty"`
	KmsKeyStatus         string                      `json:"kmsKeyStatus,omitempty"`
	ModelProvider        string                      `json:"modelProvider"`
	ProjectArn           string                      `json:"projectArn,omitempty"`
	S3BucketStatus       string                      `json:"s3BucketStatus,omitempty"`
	Scope                string                      `json:"scope"`
	StorageDestination   string                      `json:"storageDestination"`
	UpdatedAt            string                      `json:"updatedAt"`
}

func retentionStorageToWire(v *DataRetentionStorageView) retentionStorageWire {
	w := retentionStorageWire{
		KmsKeyStatus:       v.KmsKeyStatus,
		ModelProvider:      v.ModelProvider,
		ProjectArn:         v.ProjectArn,
		S3BucketStatus:     v.S3BucketStatus,
		Scope:              v.Scope,
		StorageDestination: v.StorageDestination,
		UpdatedAt:          v.UpdatedAt.Format(time.RFC3339),
	}

	if c := v.StorageConfiguration; c != nil {
		w.StorageConfiguration = &retentionStorageConfigWire{
			KmsKeyArn: c.KmsKeyArn, S3BucketArn: c.S3BucketArn, S3BucketOwner: c.S3BucketOwner,
		}
	}

	return w
}

type putRetentionStorageInput struct {
	StorageConfiguration *retentionStorageConfigWire `json:"storageConfiguration"`
	StorageDestination   string                      `json:"storageDestination"`
}

func (h *Handler) routeRetentionStorage(c *echo.Context, rt projectRoute, body []byte) error {
	switch c.Request().Method {
	case http.MethodPut:
		return h.handlePutRetentionStorage(c, rt, body)
	case http.MethodGet:
		v, err := h.Backend.GetDataRetentionStorage(rt.scope, rt.identifier, rt.provider)
		if err != nil {
			return h.writeError(c, err)
		}

		return c.JSON(http.StatusOK, retentionStorageToWire(v))
	default:
		if err := h.Backend.DeleteDataRetentionStorage(rt.scope, rt.identifier, rt.provider); err != nil {
			return h.writeError(c, err)
		}

		return c.JSON(http.StatusOK, map[string]any{})
	}
}

func (h *Handler) handlePutRetentionStorage(c *echo.Context, rt projectRoute, body []byte) error {
	in, err := parseBody[putRetentionStorageInput](body)
	if err != nil {
		return badBody(c)
	}

	var cfg *DataRetentionStorageConfiguration
	if in.StorageConfiguration != nil {
		cfg = &DataRetentionStorageConfiguration{
			KmsKeyArn:     in.StorageConfiguration.KmsKeyArn,
			S3BucketArn:   in.StorageConfiguration.S3BucketArn,
			S3BucketOwner: in.StorageConfiguration.S3BucketOwner,
		}
	}

	v, opErr := h.Backend.PutDataRetentionStorage(
		rt.scope, rt.identifier, rt.provider, in.StorageDestination, cfg)
	if opErr != nil {
		return h.writeError(c, opErr)
	}

	return c.JSON(http.StatusOK, retentionStorageToWire(v))
}
