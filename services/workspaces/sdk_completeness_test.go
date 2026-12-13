package workspaces_test

import (
	"testing"

	workspacessdk "github.com/aws/aws-sdk-go-v2/service/workspaces"

	"github.com/blackbirdworks/gopherstack/pkgs/sdkcheck"
	"github.com/blackbirdworks/gopherstack/services/workspaces"
)

// TestSDKCompleteness verifies that every operation exposed by the AWS SDK v2
// workspaces client is either listed in GetSupportedOperations() or explicitly
// acknowledged in the notImplemented slice.
func TestSDKCompleteness(t *testing.T) {
	t.Parallel()

	backend := workspaces.NewInMemoryBackend("000000000000", "us-east-1")
	h := workspaces.NewHandler(backend)

	notImplemented := []string{
		"AssociateAccountModels",
		"AssociateAgentEnforcedPolicy",
		"AssociateWorkspaceAgenticConnectors",
		"AssociateWorkspaceAgenticContexts",
		"AssociateWorkspaceEnforcedPolicy",
		"AssociateWorkspaceModels",
		"BatchGetAgentEnforcedPolicy",
		"BatchGetAgentRuntime",
		"BatchGetAgenticConnector",
		"BatchGetAgenticContextMetadata",
		"BatchGetAgenticPersonaConfiguration",
		"BatchGetModel",
		"BatchGetWorkspaceEnforcedPolicy",
		"CreateAgentEnforcedPolicy",
		"CreateAgenticContext",
		"CreateAgenticPersonaConfiguration",
		"CreateWorkspaceEnforcedPolicy",
		"DeleteAgentEnforcedPolicy",
		"DeleteAgenticContext",
		"DeleteAgenticPersonaConfiguration",
		"DeleteWorkspaceEnforcedPolicy",
		"DisassociateAccountModels",
		"DisassociateWorkspaceAgenticConnectors",
		"DisassociateWorkspaceAgenticContexts",
		"DisassociateWorkspaceModels",
		"GetAgenticAccountSetup",
		"GetAgenticContext",
		"GetAgenticWorkspaceConfiguration",
		"ListAccountModels",
		"ListAgentEnforcedPolicies",
		"ListAgenticConnectors",
		"ListAgenticContexts",
		"ListAgenticPersonaConfigurations",
		"ListSupportedModels",
		"ListWorkspaceEnforcedPolicies",
		"StartAgenticAccountSetup",
		"UpdateAgenticConnectorActivationStatus",
	}

	sdkcheck.CheckCompleteness(
		t,
		&workspacessdk.Client{},
		h.GetSupportedOperations(),
		notImplemented,
	)
}
