package workspaces

import (
	"maps"
	"slices"
)

func defaultAgenticAccount() *storedAgenticAccount {
	return &storedAgenticAccount{
		Key:       agenticAccountKey,
		Status:    agenticSetupNotSetUp,
		ModelIDs:  []string{defaultModelID},
		Connector: map[string]storedConnectorState{},
	}
}

func (b *InMemoryBackend) agenticAccountViewLocked() *storedAgenticAccount {
	stored, ok := b.agenticAccount.Get(agenticAccountKey)
	if !ok {
		return defaultAgenticAccount()
	}

	cp := *stored
	cp.ModelIDs = slices.Clone(stored.ModelIDs)
	cp.Connector = make(map[string]storedConnectorState, len(stored.Connector))

	maps.Copy(cp.Connector, stored.Connector)

	b.settleSetup(&cp)

	return &cp
}

func (b *InMemoryBackend) agenticAccountForWriteLocked() *storedAgenticAccount {
	stored, ok := b.agenticAccount.Get(agenticAccountKey)
	if !ok {
		stored = defaultAgenticAccount()
		b.agenticAccount.Put(stored)
	}

	if stored.Connector == nil {
		stored.Connector = map[string]storedConnectorState{}
	}

	b.settleSetup(stored)

	return stored
}

func (b *InMemoryBackend) settleSetup(a *storedAgenticAccount) {
	if a.Status == agenticSetupSettingUp && !b.now().Before(a.SettleAt) {
		a.Status = agenticSetupReady
	}
}

// GetAgenticAccountSetup returns the agentic setup status of the account.
func (b *InMemoryBackend) GetAgenticAccountSetup() (AgenticSetupView, error) {
	b.mu.RLock("GetAgenticAccountSetup")
	defer b.mu.RUnlock()

	return AgenticSetupView{Status: b.agenticAccountViewLocked().Status}, nil
}

// StartAgenticAccountSetup starts account setup when the account is NOT_SET_UP or SETUP_FAILED.
func (b *InMemoryBackend) StartAgenticAccountSetup(string) (AgenticSetupView, error) {
	b.mu.Lock("StartAgenticAccountSetup")
	defer b.mu.Unlock()

	a := b.agenticAccountForWriteLocked()

	if a.Status == agenticSetupNotSetUp || a.Status == agenticSetupSetupFailed {
		a.Status = agenticSetupSettingUp
		a.SettleAt = b.now()

		if d := b.settleDeadline(); !d.IsZero() {
			a.SettleAt = d
		}

		b.settleSetup(a)
	}

	return AgenticSetupView{Status: a.Status}, nil
}

// ListSupportedModels returns the supported model catalog, sorted by ID.
func (b *InMemoryBackend) ListSupportedModels(
	nextToken string, maxResults *int32,
) ([]AgenticNamed, string, error) {
	all := make([]AgenticNamed, 0, len(supportedModelCatalog()))
	for _, m := range supportedModelCatalog() {
		all = append(all, AgenticNamed(m))
	}

	pg, err := paginateAgentic(all, nextToken, maxResults, agenticListMaxLimit, agenticListDefaultLimit)
	if err != nil {
		return nil, "", err
	}

	return pg.Data, pg.Next, nil
}

// BatchGetModel returns catalog models, reporting unknown identifiers as errors.
func (b *InMemoryBackend) BatchGetModel(ids []string) ([]AgenticNamed, []AgenticBatchError, error) {
	ids, err := requireIDs("ModelIds", ids)
	if err != nil {
		return nil, nil, err
	}

	found := make([]AgenticNamed, 0, len(ids))
	missing := []AgenticBatchError{}

	for _, id := range ids {
		if m, ok := catalogModelByID(id); ok {
			found = append(found, AgenticNamed(m))
		} else {
			missing = append(missing, AgenticBatchError{ID: id, Message: "Model " + id + " was not found."})
		}
	}

	return found, missing, nil
}

// AssociateAccountModels adds catalog models to the account's model list.
func (b *InMemoryBackend) AssociateAccountModels(ids []string) error {
	ids, err := requireIDs("ModelIds", ids)
	if err != nil {
		return err
	}

	if len(ids) > maxModelsPerRequest {
		return validationErr("a request can specify at most %d models", maxModelsPerRequest)
	}

	for _, id := range ids {
		if _, ok := catalogModelByID(id); !ok {
			return notFoundErr("Model %s is not in the supported model catalog.", id)
		}
	}

	b.mu.Lock("AssociateAccountModels")
	defer b.mu.Unlock()

	a := b.agenticAccountForWriteLocked()
	merged := appendMissing(a.ModelIDs, ids)

	if len(merged) > maxModelsPerAccount {
		return quotaErr("an account can have at most %d models", maxModelsPerAccount)
	}

	a.ModelIDs = merged

	return nil
}

// DisassociateAccountModels removes models from the account's model list.
func (b *InMemoryBackend) DisassociateAccountModels(ids []string) error {
	ids, err := requireIDs("ModelIds", ids)
	if err != nil {
		return err
	}

	if len(ids) > maxModelsPerRequest {
		return validationErr("a request can specify at most %d models", maxModelsPerRequest)
	}

	b.mu.Lock("DisassociateAccountModels")
	defer b.mu.Unlock()

	a := b.agenticAccountForWriteLocked()

	remaining := removeStrings(a.ModelIDs, ids)
	if len(remaining) == 0 {
		return validationErr("the account must keep at least one model")
	}

	a.ModelIDs = remaining

	return nil
}

// ListAccountModels returns the account's model list sorted by ID; Name is empty for models no longer in the catalog.
func (b *InMemoryBackend) ListAccountModels(nextToken string, maxResults *int32) ([]AgenticNamed, string, error) {
	b.mu.RLock("ListAccountModels")
	ids := sortedCopy(b.agenticAccountViewLocked().ModelIDs)
	b.mu.RUnlock()

	all := make([]AgenticNamed, 0, len(ids))
	for _, id := range ids {
		n := AgenticNamed{ID: id}
		if m, ok := catalogModelByID(id); ok {
			n.Name = m.Name
		}

		all = append(all, n)
	}

	pg, err := paginateAgentic(all, nextToken, maxResults, agenticListMaxLimit, agenticListDefaultLimit)
	if err != nil {
		return nil, "", err
	}

	return pg.Data, pg.Next, nil
}

func connectorViewOf(c catalogConnector, a *storedAgenticAccount) AgenticConnectorView {
	v := AgenticConnectorView{Catalog: c, Status: connectorDeactivated}
	if st, ok := a.Connector[c.ID]; ok {
		v.Status = st.Status
		v.UpdatedAt = st.UpdatedAt
	}

	return v
}

// ListAgenticConnectors lists catalog connectors with the account's activation status.
func (b *InMemoryBackend) ListAgenticConnectors(
	status, nextToken string, maxResults *int32,
) ([]AgenticConnectorView, string, error) {
	b.mu.RLock("ListAgenticConnectors")
	acct := b.agenticAccountViewLocked()
	b.mu.RUnlock()

	all := []AgenticConnectorView{}

	for _, c := range agenticConnectorCatalog() {
		v := connectorViewOf(c, acct)
		if status == "" || v.Status == status {
			all = append(all, v)
		}
	}

	pg, err := paginateAgentic(all, nextToken, maxResults, connectorListMaxLimit, connectorListMaxLimit)
	if err != nil {
		return nil, "", err
	}

	return pg.Data, pg.Next, nil
}

// BatchGetAgenticConnector returns connectors by ID, reporting unknown identifiers as errors.
func (b *InMemoryBackend) BatchGetAgenticConnector(
	ids []string,
) ([]AgenticConnectorView, []AgenticBatchError, error) {
	ids, err := requireIDs("AgenticConnectorIds", ids)
	if err != nil {
		return nil, nil, err
	}

	b.mu.RLock("BatchGetAgenticConnector")
	acct := b.agenticAccountViewLocked()
	b.mu.RUnlock()

	found := make([]AgenticConnectorView, 0, len(ids))
	missing := []AgenticBatchError{}

	for _, id := range ids {
		if c, ok := agenticConnectorByID(id); ok {
			found = append(found, connectorViewOf(c, acct))
		} else {
			missing = append(missing, AgenticBatchError{ID: id, Message: "Connector " + id + " was not found."})
		}
	}

	return found, missing, nil
}

// UpdateAgenticConnectorActivationStatus activates or deactivates a connector for the account.
func (b *InMemoryBackend) UpdateAgenticConnectorActivationStatus(
	id, status string,
) (AgenticConnectorView, error) {
	if id == "" {
		return AgenticConnectorView{}, validationErr("AgenticConnectorId is required")
	}

	if status != connectorActivated && status != connectorDeactivated {
		return AgenticConnectorView{}, validationErr("ActivationStatus must be ACTIVATED or DEACTIVATED")
	}

	c, ok := agenticConnectorByID(id)
	if !ok {
		return AgenticConnectorView{}, notFoundErr("Connector %s was not found.", id)
	}

	b.mu.Lock("UpdateAgenticConnectorActivationStatus")
	defer b.mu.Unlock()

	a := b.agenticAccountForWriteLocked()

	if a.Status != agenticSetupReady {
		return AgenticConnectorView{}, conflictErr("", "the account setup must be READY (it is %s)", a.Status)
	}

	cur := a.Connector[id]
	if status == connectorActivated && cur.Status != connectorActivated && countActivated(a) >= maxActivatedConnectors {
		return AgenticConnectorView{}, quotaErr(
			"an account can have at most %d activated connectors",
			maxActivatedConnectors,
		)
	}

	if cur.Status != status {
		a.Connector[id] = storedConnectorState{Status: status, UpdatedAt: b.now()}
	}

	return connectorViewOf(c, a), nil
}

func countActivated(a *storedAgenticAccount) int {
	n := 0

	for _, st := range a.Connector {
		if st.Status == connectorActivated {
			n++
		}
	}

	return n
}

// BatchGetAgentRuntime returns agent runtimes by ID, reporting unknown identifiers as errors.
func (b *InMemoryBackend) BatchGetAgentRuntime(ids []string) ([]AgenticNamed, []AgenticBatchError, error) {
	ids, err := requireIDs("AgentRuntimeIds", ids)
	if err != nil {
		return nil, nil, err
	}

	found := make([]AgenticNamed, 0, len(ids))
	missing := []AgenticBatchError{}

	for _, id := range ids {
		if r, ok := agentRuntimeByID(id); ok {
			found = append(found, AgenticNamed(r))
		} else {
			missing = append(missing, AgenticBatchError{ID: id, Message: "Agent runtime " + id + " was not found."})
		}
	}

	return found, missing, nil
}
