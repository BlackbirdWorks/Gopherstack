package opensearch

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/clonedupgrade"
	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const deploymentStrategyCloned = "ClonedBlueGreen"

type deploymentStrategyWire struct {
	ClonedBlueGreenOptions *struct {
		RetentionOptions *clonedupgrade.Retention `json:"RetentionOptions,omitempty"`
	} `json:"ClonedBlueGreenOptions,omitempty"`
	DeploymentStrategy string `json:"DeploymentStrategy"`
}

var (
	errStrategyUnsupported = errors.New("DeploymentStrategy must be " + deploymentStrategyCloned)
	errRetentionAtStart    = errors.New("only RetentionInHours is accepted when the upgrade starts")
)

// startRetention validates the strategy and returns the retention hours the cloned upgrade starts with.
func (w *deploymentStrategyWire) startRetention() (clonedupgrade.Retention, error) {
	if w.DeploymentStrategy != deploymentStrategyCloned {
		return clonedupgrade.Retention{}, errStrategyUnsupported
	}

	if w.ClonedBlueGreenOptions == nil || w.ClonedBlueGreenOptions.RetentionOptions == nil {
		return clonedupgrade.Retention{}, nil
	}

	r := w.ClonedBlueGreenOptions.RetentionOptions
	if r.RetentionInHours == nil || r.RetentionAction != "" {
		return clonedupgrade.Retention{}, errRetentionAtStart
	}

	return *r, nil
}

func (h *Handler) writeBackendError(r *http.Request, w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		h.writeError(r, w, http.StatusBadRequest, errValidation, err.Error())
	default:
		h.writeError(r, w, http.StatusNotFound, errResourceNotFound, err.Error())
	}
}

// handleUpdateClone serves POST /2021-01-01/opensearch/domain/{DomainName}/clone.
func (h *Handler) handleUpdateClone(w http.ResponseWriter, r *http.Request, trimmed string) bool {
	domainName, _ := strings.CutSuffix(trimmed, "/clone")

	body, err := httputils.ReadBody(r)
	if err != nil {
		h.writeError(r, w, http.StatusBadRequest, errValidation, "failed to read body")

		return true
	}

	var req clonedupgrade.Request
	if len(body) > 0 {
		if err = json.Unmarshal(body, &req, jsonx.V1()); err != nil {
			h.writeError(r, w, http.StatusBadRequest, errValidation, "malformed request body")

			return true
		}
	}

	res, err := h.Backend.UpdateClone(domainName, &req)
	if err != nil {
		h.writeBackendError(r, w, err)

		return true
	}

	h.writeJSON(r, w, struct {
		*clonedupgrade.Response
		ChangeID   string `json:"ChangeId"`
		DomainName string `json:"DomainName"`
	}{Response: res.Response, ChangeID: res.ChangeID, DomainName: domainName})

	return true
}
