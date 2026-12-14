package s3tables

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
)

func (h *Handler) routeStorageLens(segs []string, method string) (string, dispatchFunc) {
	switch len(segs) {
	case 1:
		if method == http.MethodGet {
			return "ListStorageLensConfigurations", h.handleListStorageLensConfigurations
		}
	case 2: //nolint:mnd // storagelens + id
		switch method {
		case http.MethodGet:
			return "GetStorageLensConfiguration", h.handleGetStorageLensConfiguration
		case http.MethodPut:
			return "PutStorageLensConfiguration", h.handlePutStorageLensConfiguration
		case http.MethodDelete:
			return "DeleteStorageLensConfiguration", h.handleDeleteStorageLensConfiguration
		}
	}

	return "", nil
}

func storageLensID(r *http.Request) (string, error) {
	segs := rawPathSegments(r)
	if len(segs) < 2 { //nolint:mnd // storagelens + id
		return "", fmt.Errorf("%w: missing storageLensId", errInvalidRequest)
	}

	return segs[1], nil
}

type putStorageLensRequest struct {
	Tags                     map[string]string  `json:"tags"`
	StorageLensConfiguration *StorageLensConfig `json:"storageLensConfiguration"`
}

func (h *Handler) handlePutStorageLensConfiguration(ctx context.Context, r *http.Request, body []byte) ([]byte, error) {
	id, err := storageLensID(r)
	if err != nil {
		return nil, err
	}
	var req putStorageLensRequest
	if err = json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidRequest, err)
	}
	if req.StorageLensConfiguration == nil {
		return nil, fmt.Errorf("%w: storageLensConfiguration is required", errInvalidRequest)
	}

	lensARN, err := h.Backend.PutStorageLensConfiguration(id, *req.StorageLensConfiguration, req.Tags)
	if err != nil {
		return nil, err
	}
	logger.Load(ctx).InfoContext(ctx, "s3tables: put storage lens configuration", keyArn, lensARN)

	return json.Marshal(map[string]string{keyArn: lensARN}, jsonx.V1())
}

func (h *Handler) handleGetStorageLensConfiguration(_ context.Context, r *http.Request, _ []byte) ([]byte, error) {
	id, err := storageLensID(r)
	if err != nil {
		return nil, err
	}
	cfg, err := h.Backend.GetStorageLensConfiguration(id)
	if err != nil {
		return nil, err
	}

	return json.Marshal(map[string]any{"storageLensConfiguration": cfg}, jsonx.V1())
}

func (h *Handler) handleDeleteStorageLensConfiguration(ctx context.Context, r *http.Request, _ []byte) ([]byte, error) {
	id, err := storageLensID(r)
	if err != nil {
		return nil, err
	}
	if err = h.Backend.DeleteStorageLensConfiguration(id); err != nil {
		return nil, err
	}
	logger.Load(ctx).InfoContext(ctx, "s3tables: deleted storage lens configuration", "storageLensId", id)

	return nil, nil
}

type storageLensSummaryWire struct {
	IsEnabled      *bool  `json:"isEnabled,omitempty"`
	HomeRegion     string `json:"homeRegion"`
	ID             string `json:"id"`
	StorageLensArn string `json:"storageLensArn"`
}

func (h *Handler) handleListStorageLensConfigurations(_ context.Context, r *http.Request, _ []byte) ([]byte, error) {
	pg, err := h.Backend.ListStorageLensConfigurations(r.URL.Query().Get("nextToken"))
	if err != nil {
		return nil, err
	}
	out := make([]storageLensSummaryWire, 0, len(pg.Data))
	for _, s := range pg.Data {
		out = append(out, storageLensSummaryWire{
			ID: s.ID, StorageLensArn: s.ARN, HomeRegion: s.HomeRegion, IsEnabled: s.IsEnabled,
		})
	}
	resp := map[string]any{"storageLensConfigurations": out}
	if pg.Next != "" {
		resp["nextToken"] = pg.Next
	}

	return json.Marshal(resp, jsonx.V1())
}

type bucketLoggingStatusWire struct {
	LoggingEnabled *LoggingEnabled `json:"loggingEnabled,omitempty"`
}

type putBucketLoggingRequest struct {
	TableBucketLoggingStatus *bucketLoggingStatusWire `json:"tableBucketLoggingStatus"`
}

func (h *Handler) handlePutTableBucketLogging(ctx context.Context, r *http.Request, body []byte) ([]byte, error) {
	segs := rawPathSegments(r)
	if len(segs) < 2 { //nolint:mnd // minimum required segments
		return nil, fmt.Errorf("%w: missing tableBucketARN", errInvalidRequest)
	}
	var req putBucketLoggingRequest
	if err := json.Unmarshal(body, &req, jsonx.V1()); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidRequest, err)
	}
	if req.TableBucketLoggingStatus == nil {
		return nil, fmt.Errorf("%w: tableBucketLoggingStatus is required", errInvalidRequest)
	}
	if err := h.Backend.PutTableBucketLogging(segs[1], req.TableBucketLoggingStatus.LoggingEnabled); err != nil {
		return nil, err
	}
	logger.Load(ctx).InfoContext(ctx, "s3tables: put table bucket logging", keyArn, segs[1])

	return nil, nil
}

func (h *Handler) handleGetTableBucketLogging(_ context.Context, r *http.Request, _ []byte) ([]byte, error) {
	segs := rawPathSegments(r)
	if len(segs) < 2 { //nolint:mnd // minimum required segments
		return nil, fmt.Errorf("%w: missing tableBucketARN", errInvalidRequest)
	}
	l, err := h.Backend.GetTableBucketLogging(segs[1])
	if err != nil {
		return nil, err
	}

	return json.Marshal(
		map[string]any{"tableBucketLoggingStatus": bucketLoggingStatusWire{LoggingEnabled: l}},
		jsonx.V1(),
	)
}
