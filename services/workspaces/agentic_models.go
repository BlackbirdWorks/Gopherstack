package workspaces

import "time"

type storedAgenticContext struct {
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	ContextType    string    `json:"contextType"`
	TargetFilePath string    `json:"targetFilePath"`
	ContextBody    string    `json:"contextBody"`
	Description    string    `json:"description,omitempty"`
}

type storedEnforcedPolicy struct {
	CreatedAt  time.Time `json:"createdAt"`
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Name       string    `json:"name"`
	Owner      string    `json:"owner"`
	PolicyBody string    `json:"policyBody"`
}

type storedPersona struct {
	CreatedAt         time.Time `json:"createdAt"`
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Description       string    `json:"description,omitempty"`
	Mode              string    `json:"mode"`
	AgentRuntimeID    string    `json:"agentRuntimeId"`
	AgentPolicyID     string    `json:"agentPolicyId,omitempty"`
	WorkspacePolicyID string    `json:"workspacePolicyId,omitempty"`
	ModelIDs          []string  `json:"modelIds"`
	ConnectorIDs      []string  `json:"connectorIds,omitempty"`
	ContextIDs        []string  `json:"contextIds,omitempty"`
}

type storedAgenticWorkspace struct {
	WorkspaceID       string   `json:"workspaceId"`
	Mode              string   `json:"mode"`
	AgentRuntimeID    string   `json:"agentRuntimeId"`
	AgentPolicyID     string   `json:"agentPolicyId,omitempty"`
	WorkspacePolicyID string   `json:"workspacePolicyId,omitempty"`
	ModelIDs          []string `json:"modelIds"`
	ConnectorIDs      []string `json:"connectorIds,omitempty"`
	ContextIDs        []string `json:"contextIds,omitempty"`
}

type storedConnectorState struct {
	UpdatedAt time.Time `json:"updatedAt"`
	Status    string    `json:"status"`
}

type storedAgenticAccount struct {
	SettleAt  time.Time                       `json:"settleAt"`
	Connector map[string]storedConnectorState `json:"connectors,omitempty"`
	Key       string                          `json:"key"`
	Status    string                          `json:"status"`
	ModelIDs  []string                        `json:"modelIds"`
}

// AgenticNamed is an identifier/name pair.
type AgenticNamed struct {
	ID   string
	Name string
}

// AgenticConnectorView is a catalog connector joined with the account's activation state.
type AgenticConnectorView struct {
	UpdatedAt time.Time
	Status    string
	Catalog   catalogConnector
}

// AgenticContextView describes a context; Body is set only by GetAgenticContext.
type AgenticContextView struct {
	CreatedAt      time.Time
	UpdatedAt      time.Time
	ID             string
	Name           string
	ContextType    string
	TargetFilePath string
	Body           string
	Description    string
	BodySize       int32
}

// AgenticPolicyView describes an enforced policy.
type AgenticPolicyView struct {
	CreatedAt  time.Time
	ID         string
	Name       string
	Owner      string
	PolicyBody string
}

// AgenticPersonaView describes a persona configuration.
type AgenticPersonaView struct {
	CreatedAt         time.Time
	ID                string
	Name              string
	Description       string
	Mode              string
	AgentRuntimeID    string
	AgentPolicyID     string
	WorkspacePolicyID string
	ModelIDs          []string
	ConnectorIDs      []string
	ContextIDs        []string
}

// AgenticPolicyAssociationView is a policy attached to a WorkSpace.
type AgenticPolicyAssociationView struct {
	PolicyID   string
	SyncStatus string
}

// AgenticRuntimeStateView is the agent health of a WorkSpace.
type AgenticRuntimeStateView struct {
	Status       string
	ErrorCode    string
	ErrorMessage string
}

// AgenticWorkspaceView is the agentic configuration of one WorkSpace.
type AgenticWorkspaceView struct {
	AgentPolicy     *AgenticPolicyAssociationView
	WorkspacePolicy *AgenticPolicyAssociationView
	RuntimeState    *AgenticRuntimeStateView
	Runtime         AgenticNamed
	Mode            string
	Models          []AgenticNamed
	Connectors      []AgenticNamed
	Contexts        []AgenticContextView
}

// AgenticSetupView is the agentic account setup status.
type AgenticSetupView struct {
	Status string
}

// AgenticCreateSpec holds the common create-time fields shared by the agentic resources.
type AgenticCreateSpec struct {
	Tags        map[string]string
	ContextBody *string
	ClientToken string
	Name        string
	Description string
	ContextType string
	TargetFile  string
	PolicyBody  string
	Mode        string
	AgentPolicy string
	WsPolicy    string
	Models      []string
	Connectors  []string
	Contexts    []string
}

// AgenticBatchError is one identifier a batch get could not return.
type AgenticBatchError struct {
	ID      string
	Message string
}
