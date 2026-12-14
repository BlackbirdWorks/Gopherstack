package workspaces

import "slices"

type agenticRefs struct {
	agentPolicy string
	wsPolicy    string
	contexts    []string
	connectors  []string
	models      []string
}

func (b *InMemoryBackend) personaRefs(p *storedPersona) agenticRefs {
	return agenticRefs{
		contexts: p.ContextIDs, connectors: p.ConnectorIDs, models: p.ModelIDs,
		agentPolicy: p.AgentPolicyID, wsPolicy: p.WorkspacePolicyID,
	}
}

func (b *InMemoryBackend) workspaceRefs(c *storedAgenticWorkspace) agenticRefs {
	return agenticRefs{
		contexts: c.ContextIDs, connectors: c.ConnectorIDs, models: c.ModelIDs,
		agentPolicy: c.AgentPolicyID, wsPolicy: c.WorkspacePolicyID,
	}
}

// agenticUserLocked returns the ID of the first persona configuration or live WorkSpace whose references contain id.
func (b *InMemoryBackend) agenticUserLocked(pick func(agenticRefs) []string, id string) string {
	for _, p := range b.agenticPersonas.All() {
		if slices.Contains(pick(b.personaRefs(p)), id) {
			return p.ID
		}
	}

	for _, c := range b.agenticWorkspaces.All() {
		if !b.workspaces.Has(c.WorkspaceID) {
			continue
		}

		if slices.Contains(pick(b.workspaceRefs(c)), id) {
			return c.WorkspaceID
		}
	}

	return ""
}

func (b *InMemoryBackend) agenticPolicyUserLocked(kind, id string) string {
	pick := func(r agenticRefs) []string {
		if kind == policyKindAgent {
			return []string{r.agentPolicy}
		}

		return []string{r.wsPolicy}
	}

	return b.agenticUserLocked(pick, id)
}

func (b *InMemoryBackend) agenticReplay(op, token, fp string) (string, bool, error) {
	id, hit, err := b.idem.Lookup(op, token, fp)
	if err != nil {
		return "", false, validationErr("ClientToken was already used with different parameters")
	}

	return id, hit, nil
}
