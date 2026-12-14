package workspaces

import (
	"slices"
	"strings"
)

const (
	runtimeStatusAvailable = "AVAILABLE"
	runtimeStatusPending   = "PENDING"
	runtimeStatusUnknown   = "UNKNOWN"
	runtimeErrNotRunning   = "WORKSPACE_NOT_RUNNING"
)

func agenticMutableState(state string) bool {
	switch state {
	case stateAvailable, stateStopped, stateUnhealthy, "IMPAIRED":
		return true
	default:
		return false
	}
}

func (b *InMemoryBackend) agenticDefaultWorkspaceLocked() *storedAgenticWorkspace {
	models := sortedCopy(b.agenticAccountViewLocked().ModelIDs)
	if slices.Contains(models, defaultModelID) {
		models = []string{defaultModelID}
	} else if len(models) > 1 {
		models = models[:1]
	}

	return &storedAgenticWorkspace{
		Mode: managementAmazonManaged, AgentRuntimeID: defaultAgentRuntimeID, ModelIDs: models,
	}
}

func (b *InMemoryBackend) agenticWorkspaceExistsLocked(id string) (*storedWorkspace, error) {
	if id == "" {
		return nil, validationErr("WorkspaceId is required")
	}

	w, ok := b.workspaces.Get(id)
	if !ok {
		return nil, notFoundErr("WorkSpace %s was not found.", id)
	}

	return w, nil
}

func (b *InMemoryBackend) mutateAgenticWorkspace(
	op, workspaceID string, fn func(cfg *storedAgenticWorkspace) error,
) error {
	b.mu.Lock(op)
	defer b.mu.Unlock()

	w, err := b.agenticWorkspaceExistsLocked(workspaceID)
	if err != nil {
		return err
	}

	if state := b.stateOf(w); !agenticMutableState(state) {
		return conflictErr(
			workspaceID,
			"WorkSpace %s is in state %s, which doesn't allow this change.",
			workspaceID,
			state,
		)
	}

	cfg, ok := b.agenticWorkspaces.Get(workspaceID)
	if !ok {
		cfg = b.agenticDefaultWorkspaceLocked()
		cfg.WorkspaceID = workspaceID
	}

	next := *cfg
	next.ModelIDs = slices.Clone(cfg.ModelIDs)
	next.ConnectorIDs = slices.Clone(cfg.ConnectorIDs)
	next.ContextIDs = slices.Clone(cfg.ContextIDs)

	if err = fn(&next); err != nil {
		return err
	}

	b.agenticWorkspaces.Put(&next)

	return nil
}

// AssociateWorkspaceModels adds account-listed models to a WorkSpace.
func (b *InMemoryBackend) AssociateWorkspaceModels(workspaceID string, ids []string) error {
	ids, err := requireIDs("ModelIds", ids)
	if err != nil {
		return err
	}

	return b.mutateAgenticWorkspaceWithAccount("AssociateWorkspaceModels", workspaceID,
		func(cfg *storedAgenticWorkspace, acct *storedAgenticAccount) error {
			for _, id := range ids {
				if !slices.Contains(acct.ModelIDs, id) {
					return validationErr("Model %s is not on the account's model list.", id)
				}
			}

			merged := appendMissing(cfg.ModelIDs, ids)
			if len(merged) > maxModelsPerWorkspace {
				return quotaErr("a WorkSpace can have at most %d models", maxModelsPerWorkspace)
			}

			cfg.ModelIDs = merged

			return nil
		})
}

// DisassociateWorkspaceModels removes models from a WorkSpace, which must keep at least one.
func (b *InMemoryBackend) DisassociateWorkspaceModels(workspaceID string, ids []string) error {
	ids, err := requireIDs("ModelIds", ids)
	if err != nil {
		return err
	}

	return b.mutateAgenticWorkspace("DisassociateWorkspaceModels", workspaceID,
		func(cfg *storedAgenticWorkspace) error {
			remaining := removeStrings(cfg.ModelIDs, ids)
			if len(remaining) == 0 {
				return validationErr("a WorkSpace must keep at least one model")
			}

			cfg.ModelIDs = remaining

			return nil
		})
}

// AssociateWorkspaceAgenticConnectors adds account-activated connectors to a WorkSpace.
func (b *InMemoryBackend) AssociateWorkspaceAgenticConnectors(workspaceID string, ids []string) error {
	ids, err := requireIDs("AgenticConnectorIds", ids)
	if err != nil {
		return err
	}

	return b.mutateAgenticWorkspaceWithAccount("AssociateWorkspaceAgenticConnectors", workspaceID,
		func(cfg *storedAgenticWorkspace, acct *storedAgenticAccount) error {
			for _, id := range ids {
				if _, ok := agenticConnectorByID(id); !ok {
					return notFoundErr("Connector %s was not found.", id)
				}

				if acct.Connector[id].Status != connectorActivated {
					return validationErr("Connector %s is not activated for the account.", id)
				}
			}

			merged := appendMissing(cfg.ConnectorIDs, ids)
			if len(merged) > maxConnectorsPerWs {
				return quotaErr("a WorkSpace can have at most %d connectors", maxConnectorsPerWs)
			}

			cfg.ConnectorIDs = merged

			return nil
		})
}

// DisassociateWorkspaceAgenticConnectors removes connectors from a WorkSpace.
func (b *InMemoryBackend) DisassociateWorkspaceAgenticConnectors(workspaceID string, ids []string) error {
	ids, err := requireIDs("AgenticConnectorIds", ids)
	if err != nil {
		return err
	}

	return b.mutateAgenticWorkspace("DisassociateWorkspaceAgenticConnectors", workspaceID,
		func(cfg *storedAgenticWorkspace) error {
			cfg.ConnectorIDs = removeStrings(cfg.ConnectorIDs, ids)

			return nil
		})
}

// AssociateWorkspaceAgenticContexts adds existing contexts to a WorkSpace.
func (b *InMemoryBackend) AssociateWorkspaceAgenticContexts(workspaceID string, ids []string) error {
	ids, err := requireIDs("AgenticContextIds", ids)
	if err != nil {
		return err
	}

	return b.mutateAgenticWorkspaceWithAccount("AssociateWorkspaceAgenticContexts", workspaceID,
		func(cfg *storedAgenticWorkspace, _ *storedAgenticAccount) error {
			for _, id := range ids {
				if !b.agenticContexts.Has(id) {
					return notFoundErr("Context %s was not found.", id)
				}
			}

			merged := appendMissing(cfg.ContextIDs, ids)
			if len(merged) > maxContextsPerWs {
				return quotaErr("a WorkSpace can have at most %d contexts", maxContextsPerWs)
			}

			cfg.ContextIDs = merged

			return nil
		})
}

// DisassociateWorkspaceAgenticContexts removes contexts from a WorkSpace.
func (b *InMemoryBackend) DisassociateWorkspaceAgenticContexts(workspaceID string, ids []string) error {
	ids, err := requireIDs("AgenticContextIds", ids)
	if err != nil {
		return err
	}

	return b.mutateAgenticWorkspace("DisassociateWorkspaceAgenticContexts", workspaceID,
		func(cfg *storedAgenticWorkspace) error {
			cfg.ContextIDs = removeStrings(cfg.ContextIDs, ids)

			return nil
		})
}

// AssociateEnforcedPolicy replaces a WorkSpace's agent- or WorkSpace-enforced policy.
func (b *InMemoryBackend) AssociateEnforcedPolicy(kind, workspaceID, policyID string) error {
	if policyID == "" {
		return validationErr("PolicyId is required")
	}

	return b.mutateAgenticWorkspace(policyOp(kind, "Associate"), workspaceID,
		func(cfg *storedAgenticWorkspace) error {
			if _, ok := b.policyLocked(kind, policyID); !ok {
				return notFoundErr("Policy %s was not found.", policyID)
			}

			if kind == policyKindAgent {
				cfg.AgentPolicyID = policyID
			} else {
				cfg.WorkspacePolicyID = policyID
			}

			return nil
		})
}

func (b *InMemoryBackend) mutateAgenticWorkspaceWithAccount(
	op, workspaceID string, fn func(cfg *storedAgenticWorkspace, acct *storedAgenticAccount) error,
) error {
	return b.mutateAgenticWorkspace(op, workspaceID, func(cfg *storedAgenticWorkspace) error {
		return fn(cfg, b.agenticAccountViewLocked())
	})
}

func runtimeStateFor(state string) *AgenticRuntimeStateView {
	switch state {
	case stateAvailable:
		return &AgenticRuntimeStateView{Status: runtimeStatusAvailable}
	case statePending:
		return &AgenticRuntimeStateView{Status: runtimeStatusPending, ErrorMessage: "The WorkSpace is starting."}
	default:
		return &AgenticRuntimeStateView{
			Status: runtimeStatusUnknown, ErrorCode: runtimeErrNotRunning,
			ErrorMessage: "The WorkSpace is not running, so the agent's health is unknown.",
		}
	}
}

func policyAssociation(id string) *AgenticPolicyAssociationView {
	if id == "" {
		return nil
	}

	return &AgenticPolicyAssociationView{PolicyID: id, SyncStatus: syncStatusInSync}
}

// GetAgenticWorkspaceConfiguration describes the agentic configuration of a WorkSpace.
func (b *InMemoryBackend) GetAgenticWorkspaceConfiguration(workspaceID string) (AgenticWorkspaceView, error) {
	b.mu.RLock("GetAgenticWorkspaceConfiguration")
	defer b.mu.RUnlock()

	w, err := b.agenticWorkspaceExistsLocked(workspaceID)
	if err != nil {
		return AgenticWorkspaceView{}, err
	}

	cfg, ok := b.agenticWorkspaces.Get(workspaceID)
	if !ok {
		cfg = b.agenticDefaultWorkspaceLocked()
	}

	rt, _ := agentRuntimeByID(cfg.AgentRuntimeID)
	view := AgenticWorkspaceView{
		Runtime:         AgenticNamed(rt),
		Mode:            cfg.Mode,
		AgentPolicy:     policyAssociation(cfg.AgentPolicyID),
		WorkspacePolicy: policyAssociation(cfg.WorkspacePolicyID),
		RuntimeState:    runtimeStateFor(b.stateOf(w)),
		Models:          []AgenticNamed{},
		Connectors:      []AgenticNamed{},
		Contexts:        []AgenticContextView{},
	}

	for _, id := range sortedCopy(cfg.ModelIDs) {
		n := AgenticNamed{ID: id}
		if m, found := catalogModelByID(id); found {
			n.Name = m.Name
		}

		view.Models = append(view.Models, n)
	}

	for _, id := range sortedCopy(cfg.ConnectorIDs) {
		if c, found := agenticConnectorByID(id); found {
			view.Connectors = append(view.Connectors, AgenticNamed{ID: c.ID, Name: c.Name})
		}
	}

	for _, id := range sortedCopy(cfg.ContextIDs) {
		if c, found := b.agenticContexts.Get(id); found {
			view.Contexts = append(view.Contexts, contextViewOf(c, false))
		}
	}

	slices.SortFunc(view.Contexts, func(a, c AgenticContextView) int { return strings.Compare(a.ID, c.ID) })

	return view, nil
}
