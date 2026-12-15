package s3tables

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
)

func (h *Handler) handlePutRows(ctx context.Context, r *http.Request, body []byte) ([]byte, error) {
	tableArn := r.URL.Query().Get(keyTableArnLower)
	if tableArn == "" {
		return nil, fmt.Errorf("%w: tableARN is required", errInvalidRequest)
	}

	if err := verifyPayloadChecksum(r.Header, body); err != nil {
		return nil, err
	}

	n, err := h.Backend.PutRows(tableArn, r.URL.Query().Get("channelId"), r.Header.Get("X-Amz-Payload-Format"), body)
	if err != nil {
		return nil, err
	}

	logger.Load(ctx).InfoContext(ctx, "s3tables: put rows", "tableArn", tableArn, "rows", n)

	return json.Marshal(map[string]any{"acceptedRows": n}, jsonx.V1())
}

func (h *Handler) handleGetChannel(_ context.Context, r *http.Request, _ []byte) ([]byte, error) {
	tableArn := r.URL.Query().Get(keyTableArnLower)
	if tableArn == "" {
		return nil, fmt.Errorf("%w: tableARN is required", errInvalidRequest)
	}

	info, err := h.Backend.GetChannel(tableArn, r.URL.Query().Get("channelId"))
	if err != nil {
		return nil, err
	}

	return json.Marshal(map[string]any{
		"state":                           info.State,
		"approximateNumberOfBufferedRows": info.BufferedRows,
	}, jsonx.V1())
}
