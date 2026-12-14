package workspaces

import (
	"slices"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

func personaViewOf(p *storedPersona) AgenticPersonaView {
	return AgenticPersonaView{
		ID: p.ID, Name: p.Name, Description: p.Description, Mode: p.Mode, AgentRuntimeID: p.AgentRuntimeID,
		AgentPolicyID: p.AgentPolicyID, WorkspacePolicyID: p.WorkspacePolicyID, CreatedAt: p.CreatedAt,
		ModelIDs: slices.Clone(p.ModelIDs), ConnectorIDs: slices.Clone(p.ConnectorIDs),
		ContextIDs: slices.Clone(p.ContextIDs),
	}
}

func validatePersonaShape(spec *AgenticCreateSpec) error {
	if err := validateAgenticName(spec.Name); err != nil {
		return err
	}

	if len(spec.Models) == 0 || len(uniqueStrings(spec.Models)) > maxModelsPerWorkspace {
		return validationErr("ModelIds must contain between 1 and %d models", maxModelsPerWorkspace)
	}

	if len(uniqueStrings(spec.Connectors)) > maxConnectorsPerWs {
		return validationErr("AgenticConnectorIds can contain at most %d connectors", maxConnectorsPerWs)
	}

	if len(uniqueStrings(spec.Contexts)) > maxContextsPerWs {
		return validationErr("AgenticContextIds can contain at most %d contexts", maxContextsPerWs)
	}

	if spec.Mode != "" && spec.Mode != managementAmazonManaged && spec.Mode != managementSelfManaged {
		return validationErr("AgenticManagementMode must be AMAZON_MANAGED or SELF_MANAGED")
	}

	return validateAgenticTags(spec.Tags)
}

func (b *InMemoryBackend) validatePersonaRefsLocked(spec *AgenticCreateSpec) error {
	acct := b.agenticAccountViewLocked()

	for _, id := range spec.Models {
		if !slices.Contains(acct.ModelIDs, id) {
			return validationErr("Model %s is not on the account's model list.", id)
		}
	}

	for _, id := range spec.Connectors {
		if _, ok := agenticConnectorByID(id); !ok {
			return notFoundErr("Connector %s was not found.", id)
		}

		if acct.Connector[id].Status != connectorActivated {
			return validationErr("Connector %s is not activated for the account.", id)
		}
	}

	for _, id := range spec.Contexts {
		if !b.agenticContexts.Has(id) {
			return notFoundErr("Context %s was not found.", id)
		}
	}

	return b.validatePolicyRefsLocked(spec.AgentPolicy, spec.WsPolicy)
}

func (b *InMemoryBackend) validatePolicyRefsLocked(agentPolicy, wsPolicy string) error {
	if agentPolicy != "" {
		if _, ok := b.policyLocked(policyKindAgent, agentPolicy); !ok {
			return notFoundErr("Policy %s was not found.", agentPolicy)
		}
	}

	if wsPolicy != "" {
		if _, ok := b.policyLocked(policyKindWorkspace, wsPolicy); !ok {
			return notFoundErr("Policy %s was not found.", wsPolicy)
		}
	}

	return nil
}

// CreateAgenticPersonaConfiguration creates a persona configuration and returns its identifier.
func (b *InMemoryBackend) CreateAgenticPersonaConfiguration(spec *AgenticCreateSpec) (string, error) {
	spec.Models = uniqueStrings(spec.Models)
	spec.Connectors = uniqueStrings(spec.Connectors)
	spec.Contexts = uniqueStrings(spec.Contexts)

	if err := validatePersonaShape(spec); err != nil {
		return "", err
	}

	b.mu.Lock("CreateAgenticPersonaConfiguration")
	defer b.mu.Unlock()

	cp := *spec
	cp.ClientToken = ""
	fp := agenticFingerprint(cp)

	prior, replay, err := b.agenticReplay("CreateAgenticPersonaConfiguration", spec.ClientToken, fp)
	if err != nil {
		return "", err
	}

	if replay {
		if _, ok := b.agenticPersonas.Get(prior); !ok {
			return "", notFoundErr("The persona configuration created with this ClientToken was deleted.")
		}

		return prior, nil
	}

	for _, p := range b.agenticPersonas.All() {
		if p.Name == spec.Name {
			return "", conflictErr(p.ID, "A persona configuration named %q already exists.", spec.Name)
		}
	}

	if b.agenticPersonas.Len() >= maxPersonaConfigs {
		return "", quotaErr("an account can have at most %d persona configurations", maxPersonaConfigs)
	}

	if err = b.validatePersonaRefsLocked(spec); err != nil {
		return "", err
	}

	mode := spec.Mode
	if mode == "" {
		mode = managementAmazonManaged
	}

	p := &storedPersona{
		ID: awsid.New("persona-"), Name: spec.Name, Description: spec.Description, Mode: mode,
		AgentRuntimeID: defaultAgentRuntimeID, AgentPolicyID: spec.AgentPolicy, WorkspacePolicyID: spec.WsPolicy,
		ModelIDs: spec.Models, ConnectorIDs: spec.Connectors, ContextIDs: spec.Contexts, CreatedAt: b.now(),
	}
	b.agenticPersonas.Put(p)
	b.putTagsLocked(p.ID, spec.Tags)
	b.idemRecord("CreateAgenticPersonaConfiguration", spec.ClientToken, fp, p.ID)

	return p.ID, nil
}

// BatchGetAgenticPersonaConfiguration returns persona configurations, reporting unknown identifiers as errors.
func (b *InMemoryBackend) BatchGetAgenticPersonaConfiguration(
	ids []string,
) ([]AgenticPersonaView, []AgenticBatchError, error) {
	ids, err := requireIDs("AgenticPersonaConfigurationIds", ids)
	if err != nil {
		return nil, nil, err
	}

	b.mu.RLock("BatchGetAgenticPersonaConfiguration")
	defer b.mu.RUnlock()

	found := make([]AgenticPersonaView, 0, len(ids))
	missing := []AgenticBatchError{}

	for _, id := range ids {
		if p, ok := b.agenticPersonas.Get(id); ok {
			found = append(found, personaViewOf(p))
		} else {
			missing = append(missing, AgenticBatchError{
				ID: id, Message: "Persona configuration " + id + " was not found.",
			})
		}
	}

	return found, missing, nil
}

// ListAgenticPersonaConfigurations lists persona configurations sorted by ID.
func (b *InMemoryBackend) ListAgenticPersonaConfigurations(
	nextToken string, maxResults *int32,
) ([]AgenticPersonaView, string, error) {
	b.mu.RLock("ListAgenticPersonaConfigurations")
	all := b.agenticPersonas.All()
	views := make([]AgenticPersonaView, 0, len(all))

	for _, p := range all {
		views = append(views, personaViewOf(p))
	}

	b.mu.RUnlock()

	slices.SortFunc(views, func(a, c AgenticPersonaView) int { return strings.Compare(a.ID, c.ID) })

	pg, err := paginateAgentic(views, nextToken, maxResults, agenticListMaxLimit, agenticListDefaultLimit)
	if err != nil {
		return nil, "", err
	}

	return pg.Data, pg.Next, nil
}

// DeleteAgenticPersonaConfiguration deletes a persona configuration; existing WorkSpaces keep their copy.
func (b *InMemoryBackend) DeleteAgenticPersonaConfiguration(id string) error {
	if id == "" {
		return validationErr("AgenticPersonaConfigurationId is required")
	}

	b.mu.Lock("DeleteAgenticPersonaConfiguration")
	defer b.mu.Unlock()

	if !b.agenticPersonas.Has(id) {
		return notFoundErr("Persona configuration %s was not found.", id)
	}

	b.agenticPersonas.Delete(id)
	delete(b.tags, id)

	return nil
}
