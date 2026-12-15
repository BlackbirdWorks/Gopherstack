package kinesisanalyticsv2

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

type s3PrefixWire struct {
	BucketARN      string `json:"BucketARN"`
	KeyPrefix      string `json:"KeyPrefix,omitempty"`
	ExportedPrefix string `json:"ExportedPrefix,omitempty"`
}

type encryptionWire struct {
	KeyType string `json:"KeyType"`
	KeyID   string `json:"KeyId,omitempty"`
}

type createSnapshotRequest struct {
	ApplicationName     string `json:"ApplicationName"`
	SnapshotName        string `json:"SnapshotName"`
	SnapshotDescription string `json:"SnapshotDescription"`
	Tags                []Tag  `json:"Tags"`
}

type deleteEnhancedSnapshotRequest struct {
	SnapshotName              string       `json:"SnapshotName"`
	SnapshotCreationTimestamp jsonx.Number `json:"SnapshotCreationTimestamp"`
}

type exportSnapshotRequest struct {
	ExportDestinationConfiguration *struct {
		DestinationS3PrefixLocation        *s3PrefixWire   `json:"DestinationS3PrefixLocation"`
		DestinationEncryptionConfiguration *encryptionWire `json:"DestinationEncryptionConfiguration"`
		DestinationType                    string          `json:"DestinationType"`
		ExportRoleArn                      string          `json:"ExportRoleArn"`
	} `json:"ExportDestinationConfiguration"`
	SnapshotName string `json:"SnapshotName"`
}

type importSnapshotRequest struct {
	ImportSourceConfiguration *struct {
		SourceS3PrefixLocation        *s3PrefixWire   `json:"SourceS3PrefixLocation"`
		SourceEncryptionConfiguration *encryptionWire `json:"SourceEncryptionConfiguration"`
		ImportRoleArn                 string          `json:"ImportRoleArn"`
		SourceType                    string          `json:"SourceType"`
	} `json:"ImportSourceConfiguration"`
	DestinationEncryptionConfiguration *encryptionWire `json:"DestinationEncryptionConfiguration"`
	SnapshotName                       string          `json:"SnapshotName"`
	SnapshotDescription                string          `json:"SnapshotDescription"`
	SnapshotFormat                     string          `json:"SnapshotFormat"`
	Tags                               []Tag           `json:"Tags"`
}

type snapshotAcceptedWire struct {
	SnapshotArn             string `json:"SnapshotArn,omitempty"`
	SnapshotOperationID     string `json:"SnapshotOperationId"`
	SnapshotOperationStatus string `json:"SnapshotOperationStatus"`
	SnapshotStatus          string `json:"SnapshotStatus,omitempty"`
}

type snapshotSourceWire struct {
	S3PrefixLocation             *s3PrefixWire `json:"S3PrefixLocation,omitempty"`
	SourceApplicationDescription *struct {
		ApplicationName              string  `json:"ApplicationName"`
		ApplicationCreationTimestamp float64 `json:"ApplicationCreationTimestamp"`
		ApplicationVersionID         int64   `json:"ApplicationVersionId"`
	} `json:"SourceApplicationDescription,omitempty"`
}

type snapshotInfoWire struct {
	SnapshotSourceDescription                  *snapshotSourceWire `json:"SnapshotSourceDescription,omitempty"`
	SnapshotEncryptionConfigurationDescription *encryptionWire     `json:"SnapshotEncryptionConfigurationDescription,omitempty"` //nolint:lll // SDK member name
	SnapshotArn                                string              `json:"SnapshotArn"`
	SnapshotName                               string              `json:"SnapshotName"`
	SnapshotStatus                             string              `json:"SnapshotStatus"`
	SnapshotFormat                             string              `json:"SnapshotFormat"`
	SnapshotInitiator                          string              `json:"SnapshotInitiator"`
	SnapshotInitiatorOperation                 string              `json:"SnapshotInitiatorOperation"`
	SourceApplicationName                      string              `json:"SourceApplicationName,omitempty"`
	RuntimeEnvironment                         string              `json:"RuntimeEnvironment,omitempty"`
	SnapshotDescription                        string              `json:"SnapshotDescription,omitempty"`
	SnapshotCreationTimestamp                  float64             `json:"SnapshotCreationTimestamp"`
}

type snapshotInfoDetailsWire struct {
	snapshotInfoWire

	SnapshotSizeInBytes int64 `json:"SnapshotSizeInBytes,omitempty"`
}

type failureDetailsWire struct {
	ErrorInfo struct {
		ErrorCode   string `json:"ErrorCode"`
		ErrorString string `json:"ErrorString"`
	} `json:"ErrorInfo"`
}

type snapshotLocationWire struct {
	LocationType     string       `json:"LocationType"`
	S3PrefixLocation s3PrefixWire `json:"S3PrefixLocation"`
}

type snapshotOperationInfoWire struct {
	SnapshotOperation       string  `json:"SnapshotOperation"`
	SnapshotOperationID     string  `json:"SnapshotOperationId"`
	SnapshotOperationStatus string  `json:"SnapshotOperationStatus"`
	StartTime               float64 `json:"StartTime"`
	EndTime                 float64 `json:"EndTime,omitempty"`
}

type snapshotOperationDetailsWire struct {
	DestinationEncryptionConfigurationDescription *encryptionWire       `json:"DestinationEncryptionConfigurationDescription,omitempty"` //nolint:lll // SDK member name
	SourceEncryptionConfigurationDescription      *encryptionWire       `json:"SourceEncryptionConfigurationDescription,omitempty"`      //nolint:lll // SDK member name
	SnapshotDestinationLocationDescription        *snapshotLocationWire `json:"SnapshotDestinationLocationDescription,omitempty"`        //nolint:lll // SDK member name
	SnapshotSourceLocationDescription             *snapshotLocationWire `json:"SnapshotSourceLocationDescription,omitempty"`             //nolint:lll // SDK member name
	SnapshotOperationFailureDetails               *failureDetailsWire   `json:"SnapshotOperationFailureDetails,omitempty"`
	SnapshotArn                                   string                `json:"SnapshotArn"`
	snapshotOperationInfoWire
}

func decodeBody(c *echo.Context, h *Handler, body []byte, v any) error {
	if err := json.Unmarshal(body, v, jsonx.V1()); err != nil {
		return h.writeError(c, http.StatusBadRequest, "InvalidRequestException", "invalid request body: "+err.Error())
	}

	return nil
}

func toEncSpec(e *encryptionWire) *EncryptionSpec {
	if e == nil {
		return nil
	}

	return &EncryptionSpec{KeyType: e.KeyType, KeyID: e.KeyID}
}

func toEncWire(keyType, keyID string) *encryptionWire {
	if keyType == "" {
		return nil
	}

	return &encryptionWire{KeyType: keyType, KeyID: keyID}
}

func toAcceptedWire(a *SnapshotAccepted) snapshotAcceptedWire {
	return snapshotAcceptedWire{
		SnapshotArn:             a.SnapshotARN,
		SnapshotOperationID:     a.OperationID,
		SnapshotOperationStatus: a.OperationStatus,
		SnapshotStatus:          a.SnapshotStatus,
	}
}

func toSnapshotInfoWire(v *SnapshotView) snapshotInfoWire {
	w := snapshotInfoWire{
		SnapshotArn:                v.ARN,
		SnapshotName:               v.Name,
		SnapshotStatus:             v.Status,
		SnapshotFormat:             v.Format,
		SnapshotInitiator:          v.Initiator,
		SnapshotInitiatorOperation: v.InitiatorOperation,
		SourceApplicationName:      v.SourceApplicationName,
		SnapshotCreationTimestamp:  awstime.Epoch(v.CreatedAt),
	}

	return w
}

func toSnapshotDetailsWire(v *SnapshotView) snapshotInfoDetailsWire {
	w := snapshotInfoDetailsWire{snapshotInfoWire: toSnapshotInfoWire(v)}
	w.RuntimeEnvironment = v.RuntimeEnvironment
	w.SnapshotDescription = v.Description
	w.SnapshotEncryptionConfigurationDescription = toEncWire(v.KeyType, v.KeyID)
	w.SourceApplicationName = ""
	w.SnapshotSizeInBytes = v.SizeBytes

	src := &snapshotSourceWire{}

	switch {
	case v.SourceBucketARN != "":
		src.S3PrefixLocation = &s3PrefixWire{BucketARN: v.SourceBucketARN, KeyPrefix: v.SourceKeyPrefix}
	case v.SourceApplicationName != "":
		src.SourceApplicationDescription = &struct {
			ApplicationName              string  `json:"ApplicationName"`
			ApplicationCreationTimestamp float64 `json:"ApplicationCreationTimestamp"`
			ApplicationVersionID         int64   `json:"ApplicationVersionId"`
		}{
			ApplicationName:              v.SourceApplicationName,
			ApplicationCreationTimestamp: awstime.Epoch(v.SourceApplicationCreation),
			ApplicationVersionID:         v.SourceApplicationVersion,
		}
	default:
		src = nil
	}

	w.SnapshotSourceDescription = src

	return w
}

func toOperationInfoWire(v *SnapshotOperationView) snapshotOperationInfoWire {
	return snapshotOperationInfoWire{
		SnapshotOperation:       v.Operation,
		SnapshotOperationID:     v.ID,
		SnapshotOperationStatus: v.Status,
		StartTime:               awstime.Epoch(v.StartTime),
		EndTime:                 awstime.Epoch(v.EndTime()),
	}
}

func toOperationDetailsWire(v *SnapshotOperationView) snapshotOperationDetailsWire {
	w := snapshotOperationDetailsWire{
		snapshotOperationInfoWire: toOperationInfoWire(v),
		SnapshotArn:               v.SnapshotARN,
		DestinationEncryptionConfigurationDescription: toEncWire(v.DstKeyType, v.DstKeyID),
		SourceEncryptionConfigurationDescription:      toEncWire(v.SrcKeyType, v.SrcKeyID),
	}

	if v.FailureCode != "" && v.Status == operationFailed {
		fd := &failureDetailsWire{}
		fd.ErrorInfo.ErrorCode, fd.ErrorInfo.ErrorString = v.FailureCode, v.FailureMessage
		w.SnapshotOperationFailureDetails = fd
	}

	if v.DstBucketARN != "" {
		w.SnapshotDestinationLocationDescription = &snapshotLocationWire{
			LocationType: storageLocationS3,
			S3PrefixLocation: s3PrefixWire{
				BucketARN: v.DstBucketARN, KeyPrefix: v.DstKeyPrefix, ExportedPrefix: v.ExportedPrefix,
			},
		}
	}

	if v.SrcBucketARN != "" {
		w.SnapshotSourceLocationDescription = &snapshotLocationWire{
			LocationType:     storageLocationS3,
			S3PrefixLocation: s3PrefixWire{BucketARN: v.SrcBucketARN, KeyPrefix: v.SrcKeyPrefix},
		}
	}

	return w
}

func (h *Handler) handleCreateSnapshot(ctx context.Context, c *echo.Context, body []byte) error {
	var in createSnapshotRequest
	if err := decodeBody(c, h, body, &in); err != nil {
		return err
	}

	res, err := h.Backend.CreateSnapshot(ctx, in.ApplicationName, in.SnapshotName, in.SnapshotDescription, in.Tags)
	if err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, toAcceptedWire(res))
}

func (h *Handler) handleDeleteSnapshot(ctx context.Context, c *echo.Context, body []byte) error {
	var in deleteEnhancedSnapshotRequest
	if err := decodeBody(c, h, body, &in); err != nil {
		return err
	}

	secs, err := in.SnapshotCreationTimestamp.Float64()
	if in.SnapshotCreationTimestamp == "" || err != nil {
		return h.handleError(c, fmt.Errorf("%w: SnapshotCreationTimestamp is required", ErrValidation))
	}

	res, err := h.Backend.DeleteSnapshot(ctx, in.SnapshotName, secs)
	if err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, toAcceptedWire(res))
}

func (h *Handler) handleExportSnapshot(ctx context.Context, c *echo.Context, body []byte) error {
	var in exportSnapshotRequest
	if err := decodeBody(c, h, body, &in); err != nil {
		return err
	}

	cfg := in.ExportDestinationConfiguration
	if cfg == nil || cfg.DestinationS3PrefixLocation == nil {
		return h.handleError(c, fmt.Errorf("%w: ExportDestinationConfiguration is required", ErrValidation))
	}

	res, err := h.Backend.ExportSnapshot(ctx, in.SnapshotName, ExportSpec{
		DestinationType: cfg.DestinationType,
		ExportRoleArn:   cfg.ExportRoleArn,
		Destination: S3PrefixSpec{
			BucketARN: cfg.DestinationS3PrefixLocation.BucketARN, KeyPrefix: cfg.DestinationS3PrefixLocation.KeyPrefix,
		},
		Encryption: toEncSpec(cfg.DestinationEncryptionConfiguration),
	})
	if err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, toAcceptedWire(res))
}

func (h *Handler) handleImportSnapshot(ctx context.Context, c *echo.Context, body []byte) error {
	var in importSnapshotRequest
	if err := decodeBody(c, h, body, &in); err != nil {
		return err
	}

	cfg := in.ImportSourceConfiguration
	if cfg == nil || cfg.SourceS3PrefixLocation == nil {
		return h.handleError(c, fmt.Errorf("%w: ImportSourceConfiguration is required", ErrValidation))
	}

	res, err := h.Backend.ImportSnapshot(ctx, in.SnapshotName, ImportSpec{
		SourceType:     cfg.SourceType,
		ImportRoleArn:  cfg.ImportRoleArn,
		SnapshotFormat: in.SnapshotFormat,
		Description:    in.SnapshotDescription,
		Source: S3PrefixSpec{
			BucketARN: cfg.SourceS3PrefixLocation.BucketARN, KeyPrefix: cfg.SourceS3PrefixLocation.KeyPrefix,
		},
		SourceEnc: toEncSpec(cfg.SourceEncryptionConfiguration),
		DestEnc:   toEncSpec(in.DestinationEncryptionConfiguration),
		Tags:      in.Tags,
	})
	if err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, toAcceptedWire(res))
}

func (h *Handler) handleDescribeSnapshot(ctx context.Context, c *echo.Context, body []byte) error {
	var in struct {
		SnapshotName string `json:"SnapshotName"`
	}
	if err := decodeBody(c, h, body, &in); err != nil {
		return err
	}

	v, err := h.Backend.DescribeSnapshot(ctx, in.SnapshotName)
	if err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, struct {
		SnapshotInfoDetails snapshotInfoDetailsWire `json:"SnapshotInfoDetails"`
	}{SnapshotInfoDetails: toSnapshotDetailsWire(&v)})
}

func (h *Handler) handleDescribeSnapshotOperation(ctx context.Context, c *echo.Context, body []byte) error {
	var in struct {
		SnapshotName        string `json:"SnapshotName"`
		SnapshotOperationID string `json:"SnapshotOperationId"`
	}
	if err := decodeBody(c, h, body, &in); err != nil {
		return err
	}

	v, err := h.Backend.DescribeSnapshotOperation(ctx, in.SnapshotName, in.SnapshotOperationID)
	if err != nil {
		return h.handleError(c, err)
	}

	return c.JSON(http.StatusOK, struct {
		SnapshotOperationInfoDetails snapshotOperationDetailsWire `json:"SnapshotOperationInfoDetails"`
	}{SnapshotOperationInfoDetails: toOperationDetailsWire(&v)})
}

func (h *Handler) handleListSnapshots(ctx context.Context, c *echo.Context, body []byte) error {
	var in struct {
		NextToken                  string `json:"NextToken"`
		SnapshotInitiator          string `json:"SnapshotInitiator"`
		SnapshotInitiatorOperation string `json:"SnapshotInitiatorOperation"`
		SnapshotStatus             string `json:"SnapshotStatus"`
		SourceApplicationName      string `json:"SourceApplicationName"`
		Limit                      int    `json:"Limit"`
	}
	if err := decodeBody(c, h, body, &in); err != nil {
		return err
	}

	views, next, err := h.Backend.ListSnapshots(ctx, SnapshotListFilter{
		SourceApplicationName: in.SourceApplicationName,
		Initiator:             in.SnapshotInitiator,
		InitiatorOperation:    in.SnapshotInitiatorOperation,
		Status:                in.SnapshotStatus,
	}, in.NextToken, in.Limit)
	if err != nil {
		return h.handleError(c, err)
	}

	list := make([]snapshotInfoWire, 0, len(views))
	for i := range views {
		list = append(list, toSnapshotInfoWire(&views[i]))
	}

	return c.JSON(http.StatusOK, struct {
		NextToken        string             `json:"NextToken,omitempty"`
		SnapshotInfoList []snapshotInfoWire `json:"SnapshotInfoList"`
	}{NextToken: next, SnapshotInfoList: list})
}

func (h *Handler) handleListSnapshotOperations(ctx context.Context, c *echo.Context, body []byte) error {
	var in struct {
		SnapshotName            string `json:"SnapshotName"`
		NextToken               string `json:"NextToken"`
		SnapshotOperation       string `json:"SnapshotOperation"`
		SnapshotOperationStatus string `json:"SnapshotOperationStatus"`
		Limit                   int    `json:"Limit"`
	}
	if err := decodeBody(c, h, body, &in); err != nil {
		return err
	}

	views, next, err := h.Backend.ListSnapshotOperations(
		ctx, in.SnapshotName, in.SnapshotOperation, in.SnapshotOperationStatus, in.NextToken, in.Limit)
	if err != nil {
		return h.handleError(c, err)
	}

	list := make([]snapshotOperationInfoWire, 0, len(views))
	for i := range views {
		list = append(list, toOperationInfoWire(&views[i]))
	}

	return c.JSON(http.StatusOK, struct {
		NextToken                 string                      `json:"NextToken,omitempty"`
		SnapshotOperationInfoList []snapshotOperationInfoWire `json:"SnapshotOperationInfoList"`
	}{NextToken: next, SnapshotOperationInfoList: list})
}
