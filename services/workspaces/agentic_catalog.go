package workspaces

import "time"

const (
	agenticAccountKey = "account"

	agenticSetupNotSetUp    = "NOT_SET_UP"
	agenticSetupSettingUp   = "SETTING_UP"
	agenticSetupReady       = "READY"
	agenticSetupSetupFailed = "SETUP_FAILED"

	connectorActivated   = "ACTIVATED"
	connectorDeactivated = "DEACTIVATED"

	ownerSelf = "SELF"

	policyKindAgent     = "AGENT"
	policyKindWorkspace = "WORKSPACE"

	contextTypeSteering = "STEERING"
	contextTypeSkill    = "SKILL"
	contextTypeWorkflow = "WORKFLOW"

	managementAmazonManaged = "AMAZON_MANAGED"
	managementSelfManaged   = "SELF_MANAGED"

	accountModelAssociated = "ASSOCIATED"
	syncStatusInSync       = "IN_SYNC"
	errCodeNotFound        = "NOT_FOUND"

	defaultAgentRuntimeID = "claude-code"
	defaultModelID        = "amazon.nova-pro-v1:0"

	amazonAgentPolicyID     = "agentpolicy-amazon-default"
	amazonWorkspacePolicyID = "wspolicy-amazon-default"

	maxModelsPerRequest     = 25
	maxModelsPerAccount     = 25
	maxModelsPerWorkspace   = 25
	maxConnectorsPerWs      = 25
	maxContextsPerWs        = 50
	maxActivatedConnectors  = 25
	maxPersonaConfigs       = 100
	maxAgenticContexts      = 500
	maxEnforcedPolicies     = 100
	maxAgenticTags          = 50
	maxContextBodyBytes     = 1 << 20
	maxPolicyBodyChars      = 65536
	maxAgenticNameLen       = 128
	maxTargetFileNameLen    = 255
	agenticListDefaultLimit = 100
	agenticListMaxLimit     = 100
	connectorListMaxLimit   = 25
)

type catalogModel struct {
	ID   string
	Name string
}

type catalogRuntime struct {
	ID   string
	Name string
}

type catalogOAuth struct {
	AuthorizationURL string
	ClientID         string
	ClientSecretArn  string
	TokenURL         string
	Scopes           []string
}

type catalogConnector struct {
	OAuth        *catalogOAuth
	ID           string
	Name         string
	Description  string
	AuthType     string
	ServerType   string
	URL          string
	Command      string
	Args         []string
	AllowedTools []string
	BlockedTools []string
}

// supportedModelCatalog is sorted by ID.
func supportedModelCatalog() []catalogModel {
	return []catalogModel{
		{ID: "amazon.nova-lite-v1:0", Name: "Amazon Nova Lite"},
		{ID: defaultModelID, Name: "Amazon Nova Pro"},
		{ID: "anthropic.claude-haiku-4-5-20251001-v1:0", Name: "Claude Haiku 4.5"},
		{ID: "anthropic.claude-sonnet-4-5-20250929-v1:0", Name: "Claude Sonnet 4.5"},
	}
}

func catalogModelByID(id string) (catalogModel, bool) {
	for _, m := range supportedModelCatalog() {
		if m.ID == id {
			return m, true
		}
	}

	return catalogModel{}, false
}

func agentRuntimeCatalog() []catalogRuntime {
	return []catalogRuntime{{ID: defaultAgentRuntimeID, Name: "Claude Code"}}
}

func agentRuntimeByID(id string) (catalogRuntime, bool) {
	for _, r := range agentRuntimeCatalog() {
		if r.ID == id {
			return r, true
		}
	}

	return catalogRuntime{}, false
}

// agenticConnectorCatalog is sorted by ID.
func agenticConnectorCatalog() []catalogConnector {
	return []catalogConnector{
		{
			ID:          "aws-documentation",
			Name:        "AWS Documentation",
			Description: "Search and read AWS documentation.",
			AuthType:    "NONE",
			ServerType:  "HOSTED",
			URL:         "https://knowledge-mcp.global.api.aws",
		},
		{
			ID:          "filesystem",
			Name:        "Filesystem",
			Description: "Read and write files on the WorkSpace.",
			AuthType:    "NONE",
			ServerType:  "LOCAL",
			Command:     "npx",
			Args:        []string{"-y", "@modelcontextprotocol/server-filesystem", "/home"},
			BlockedTools: []string{
				"move_file",
			},
		},
		{
			ID:          "github",
			Name:        "GitHub",
			Description: "Work with GitHub repositories and issues.",
			AuthType:    "OAUTH",
			ServerType:  "HOSTED",
			URL:         "https://api.githubcopilot.com/mcp/",
			OAuth: &catalogOAuth{ //nolint:gosec // public OAuth endpoints, not credentials
				AuthorizationURL: "https://github.com/login/oauth/authorize",
				TokenURL:         "https://github.com/login/oauth/access_token",
				ClientID:         "workspaces-agentic-github",
				Scopes:           []string{"repo", "read:org"},
			},
		},
	}
}

func agenticConnectorByID(id string) (catalogConnector, bool) {
	for _, c := range agenticConnectorCatalog() {
		if c.ID == id {
			return c, true
		}
	}

	return catalogConnector{}, false
}

func agenticCatalogEpoch() time.Time { return time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC) }

func amazonEnforcedPolicy(kind, id string) (*storedEnforcedPolicy, bool) {
	switch {
	case kind == policyKindAgent && id == amazonAgentPolicyID:
		return &storedEnforcedPolicy{
			ID: id, Kind: kind, Name: "Amazon default agent policy", Owner: ownerAmazon,
			PolicyBody: `{"Version":"1","Rules":[]}`, CreatedAt: agenticCatalogEpoch(),
		}, true
	case kind == policyKindWorkspace && id == amazonWorkspacePolicyID:
		return &storedEnforcedPolicy{
			ID: id, Kind: kind, Name: "Amazon default WorkSpace policy", Owner: ownerAmazon,
			PolicyBody: `{"Version":"1","Rules":[]}`, CreatedAt: agenticCatalogEpoch(),
		}, true
	default:
		return nil, false
	}
}

func amazonEnforcedPolicies(kind string) []*storedEnforcedPolicy {
	id := amazonAgentPolicyID
	if kind == policyKindWorkspace {
		id = amazonWorkspacePolicyID
	}

	p, _ := amazonEnforcedPolicy(kind, id)

	return []*storedEnforcedPolicy{p}
}
