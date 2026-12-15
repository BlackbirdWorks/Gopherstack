package elasticsearch

import (
	"errors"
	"net/http"

	"github.com/blackbirdworks/gopherstack/pkgs/clonedupgrade"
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

// handleUpdateClone serves POST /2015-01-01/es/domain/{DomainName}/clone.
func (h *Handler) handleUpdateClone(w http.ResponseWriter, r *http.Request, domainName string) {
	var req clonedupgrade.Request
	if !h.decodeRequest(w, r, &req) {
		return
	}

	res, err := h.Backend.UpdateClone(h.reqContext(r), domainName, &req)
	if err != nil {
		h.writeOperationError(r, w, err)

		return
	}

	h.writeJSON(r, w, struct {
		*clonedupgrade.Response
		ChangeID   string `json:"ChangeId"`
		DomainName string `json:"DomainName"`
	}{Response: res.Response, ChangeID: res.ChangeID, DomainName: domainName})
}
