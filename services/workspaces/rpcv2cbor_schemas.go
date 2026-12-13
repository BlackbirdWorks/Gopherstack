package workspaces

import (
	"slices"

	"github.com/aws/aws-sdk-go-v2/service/workspaces/schemas"
	"github.com/aws/smithy-go"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

const cborServiceName = "WorkspacesService"

func cborRoute() service.RPCv2CBORBridge {
	return service.RPCv2CBORBridge{Name: cborServiceName}
}

func newCBORBridge() service.RPCv2CBORBridge {
	return service.RPCv2CBORBridge{Name: cborServiceName, Outputs: cborOutputSchemas}
}

func cborOutputSchemas() map[string]*smithy.Schema {
	return service.OperationSchemas(slices.Concat(cborPairs0(), cborPairs1())...)
}

func cborPairs0() [][2]*smithy.Schema {
	return [][2]*smithy.Schema{
		{schemas.AcceptAccountLinkInvitation, schemas.AcceptAccountLinkInvitationResult},
		{schemas.AssociateAccountModels, schemas.AssociateAccountModelsResult},
		{schemas.AssociateAgentEnforcedPolicy, schemas.AssociateAgentEnforcedPolicyResult},
		{schemas.AssociateConnectionAlias, schemas.AssociateConnectionAliasResult},
		{schemas.AssociateIpGroups, schemas.AssociateIpGroupsResult},
		{schemas.AssociateWorkspaceAgenticConnectors, schemas.AssociateWorkspaceAgenticConnectorsResult},
		{schemas.AssociateWorkspaceAgenticContexts, schemas.AssociateWorkspaceAgenticContextsResult},
		{schemas.AssociateWorkspaceApplication, schemas.AssociateWorkspaceApplicationResult},
		{schemas.AssociateWorkspaceEnforcedPolicy, schemas.AssociateWorkspaceEnforcedPolicyResult},
		{schemas.AssociateWorkspaceModels, schemas.AssociateWorkspaceModelsResult},
		{schemas.AuthorizeIpRules, schemas.AuthorizeIpRulesResult},
		{schemas.BatchGetAgentEnforcedPolicy, schemas.BatchGetAgentEnforcedPolicyResult},
		{schemas.BatchGetAgentRuntime, schemas.BatchGetAgentRuntimeResult},
		{schemas.BatchGetAgenticConnector, schemas.BatchGetAgenticConnectorResult},
		{schemas.BatchGetAgenticContextMetadata, schemas.BatchGetAgenticContextMetadataResult},
		{schemas.BatchGetAgenticPersonaConfiguration, schemas.BatchGetAgenticPersonaConfigurationResult},
		{schemas.BatchGetModel, schemas.BatchGetModelResult},
		{schemas.BatchGetWorkspaceEnforcedPolicy, schemas.BatchGetWorkspaceEnforcedPolicyResult},
		{schemas.CopyWorkspaceImage, schemas.CopyWorkspaceImageResult},
		{schemas.CreateAccountLinkInvitation, schemas.CreateAccountLinkInvitationResult},
		{schemas.CreateAgentEnforcedPolicy, schemas.CreateAgentEnforcedPolicyResult},
		{schemas.CreateAgenticContext, schemas.CreateAgenticContextResult},
		{schemas.CreateAgenticPersonaConfiguration, schemas.CreateAgenticPersonaConfigurationResult},
		{schemas.CreateConnectClientAddIn, schemas.CreateConnectClientAddInResult},
		{schemas.CreateConnectionAlias, schemas.CreateConnectionAliasResult},
		{schemas.CreateIpGroup, schemas.CreateIpGroupResult},
		{schemas.CreateStandbyWorkspaces, schemas.CreateStandbyWorkspacesResult},
		{schemas.CreateTags, schemas.CreateTagsResult},
		{schemas.CreateUpdatedWorkspaceImage, schemas.CreateUpdatedWorkspaceImageResult},
		{schemas.CreateWorkspaceBundle, schemas.CreateWorkspaceBundleResult},
		{schemas.CreateWorkspaceEnforcedPolicy, schemas.CreateWorkspaceEnforcedPolicyResult},
		{schemas.CreateWorkspaceImage, schemas.CreateWorkspaceImageResult},
		{schemas.CreateWorkspaces, schemas.CreateWorkspacesResult},
		{schemas.CreateWorkspacesPool, schemas.CreateWorkspacesPoolResult},
		{schemas.DeleteAccountLinkInvitation, schemas.DeleteAccountLinkInvitationResult},
		{schemas.DeleteAgentEnforcedPolicy, schemas.DeleteAgentEnforcedPolicyResult},
		{schemas.DeleteAgenticContext, schemas.DeleteAgenticContextResult},
		{schemas.DeleteAgenticPersonaConfiguration, schemas.DeleteAgenticPersonaConfigurationResult},
		{schemas.DeleteClientBranding, schemas.DeleteClientBrandingResult},
		{schemas.DeleteConnectClientAddIn, schemas.DeleteConnectClientAddInResult},
		{schemas.DeleteConnectionAlias, schemas.DeleteConnectionAliasResult},
		{schemas.DeleteIpGroup, schemas.DeleteIpGroupResult},
		{schemas.DeleteTags, schemas.DeleteTagsResult},
		{schemas.DeleteWorkspaceBundle, schemas.DeleteWorkspaceBundleResult},
		{schemas.DeleteWorkspaceEnforcedPolicy, schemas.DeleteWorkspaceEnforcedPolicyResult},
		{schemas.DeleteWorkspaceImage, schemas.DeleteWorkspaceImageResult},
		{schemas.DeployWorkspaceApplications, schemas.DeployWorkspaceApplicationsResult},
		{schemas.DeregisterWorkspaceDirectory, schemas.DeregisterWorkspaceDirectoryResult},
		{schemas.DescribeAccount, schemas.DescribeAccountResult},
		{schemas.DescribeAccountModifications, schemas.DescribeAccountModificationsResult},
		{schemas.DescribeApplicationAssociations, schemas.DescribeApplicationAssociationsResult},
		{schemas.DescribeApplications, schemas.DescribeApplicationsResult},
		{schemas.DescribeBundleAssociations, schemas.DescribeBundleAssociationsResult},
		{schemas.DescribeClientBranding, schemas.DescribeClientBrandingResult},
		{schemas.DescribeClientProperties, schemas.DescribeClientPropertiesResult},
		{schemas.DescribeConnectClientAddIns, schemas.DescribeConnectClientAddInsResult},
		{schemas.DescribeConnectionAliasPermissions, schemas.DescribeConnectionAliasPermissionsResult},
		{schemas.DescribeConnectionAliases, schemas.DescribeConnectionAliasesResult},
		{schemas.DescribeCustomWorkspaceImageImport, schemas.DescribeCustomWorkspaceImageImportResult},
		{schemas.DescribeImageAssociations, schemas.DescribeImageAssociationsResult},
		{schemas.DescribeIpGroups, schemas.DescribeIpGroupsResult},
		{schemas.DescribeTags, schemas.DescribeTagsResult},
		{schemas.DescribeWorkspaceAssociations, schemas.DescribeWorkspaceAssociationsResult},
		{schemas.DescribeWorkspaceBundles, schemas.DescribeWorkspaceBundlesResult},
		{schemas.DescribeWorkspaceDirectories, schemas.DescribeWorkspaceDirectoriesResult},
		{schemas.DescribeWorkspaceImagePermissions, schemas.DescribeWorkspaceImagePermissionsResult},
		{schemas.DescribeWorkspaceImages, schemas.DescribeWorkspaceImagesResult},
		{schemas.DescribeWorkspaceSnapshots, schemas.DescribeWorkspaceSnapshotsResult},
		{schemas.DescribeWorkspaces, schemas.DescribeWorkspacesResult},
		{schemas.DescribeWorkspacesConnectionStatus, schemas.DescribeWorkspacesConnectionStatusResult},
		{schemas.DescribeWorkspacesPoolSessions, schemas.DescribeWorkspacesPoolSessionsResult},
		{schemas.DescribeWorkspacesPools, schemas.DescribeWorkspacesPoolsResult},
		{schemas.DisassociateAccountModels, schemas.DisassociateAccountModelsResult},
		{schemas.DisassociateConnectionAlias, schemas.DisassociateConnectionAliasResult},
		{schemas.DisassociateIpGroups, schemas.DisassociateIpGroupsResult},
		{schemas.DisassociateWorkspaceAgenticConnectors, schemas.DisassociateWorkspaceAgenticConnectorsResult},
		{schemas.DisassociateWorkspaceAgenticContexts, schemas.DisassociateWorkspaceAgenticContextsResult},
		{schemas.DisassociateWorkspaceApplication, schemas.DisassociateWorkspaceApplicationResult},
		{schemas.DisassociateWorkspaceModels, schemas.DisassociateWorkspaceModelsResult},
		{schemas.GetAccountLink, schemas.GetAccountLinkResult},
		{schemas.GetAgenticAccountSetup, schemas.GetAgenticAccountSetupResult},
		{schemas.GetAgenticContext, schemas.GetAgenticContextResult},
		{schemas.GetAgenticWorkspaceConfiguration, schemas.GetAgenticWorkspaceConfigurationResult},
		{schemas.ImportClientBranding, schemas.ImportClientBrandingResult},
		{schemas.ImportCustomWorkspaceImage, schemas.ImportCustomWorkspaceImageResult},
		{schemas.ImportWorkspaceImage, schemas.ImportWorkspaceImageResult},
		{schemas.ListAccountLinks, schemas.ListAccountLinksResult},
		{schemas.ListAccountModels, schemas.ListAccountModelsResult},
		{schemas.ListAgentEnforcedPolicies, schemas.ListAgentEnforcedPoliciesResult},
		{schemas.ListAgenticConnectors, schemas.ListAgenticConnectorsResult},
	}
}

func cborPairs1() [][2]*smithy.Schema {
	return [][2]*smithy.Schema{
		{schemas.ListAgenticContexts, schemas.ListAgenticContextsResult},
		{schemas.ListAgenticPersonaConfigurations, schemas.ListAgenticPersonaConfigurationsResult},
		{schemas.ListAvailableManagementCidrRanges, schemas.ListAvailableManagementCidrRangesResult},
		{schemas.ListSupportedModels, schemas.ListSupportedModelsResult},
		{schemas.ListWorkspaceEnforcedPolicies, schemas.ListWorkspaceEnforcedPoliciesResult},
		{schemas.MigrateWorkspace, schemas.MigrateWorkspaceResult},
		{schemas.ModifyAccount, schemas.ModifyAccountResult},
		{schemas.ModifyCertificateBasedAuthProperties, schemas.ModifyCertificateBasedAuthPropertiesResult},
		{schemas.ModifyClientProperties, schemas.ModifyClientPropertiesResult},
		{schemas.ModifyEndpointEncryptionMode, schemas.ModifyEndpointEncryptionModeResponse},
		{schemas.ModifySamlProperties, schemas.ModifySamlPropertiesResult},
		{schemas.ModifySelfservicePermissions, schemas.ModifySelfservicePermissionsResult},
		{schemas.ModifyStreamingProperties, schemas.ModifyStreamingPropertiesResult},
		{schemas.ModifyWorkspaceAccessProperties, schemas.ModifyWorkspaceAccessPropertiesResult},
		{schemas.ModifyWorkspaceCreationProperties, schemas.ModifyWorkspaceCreationPropertiesResult},
		{schemas.ModifyWorkspaceProperties, schemas.ModifyWorkspacePropertiesResult},
		{schemas.ModifyWorkspaceState, schemas.ModifyWorkspaceStateResult},
		{schemas.RebootWorkspaces, schemas.RebootWorkspacesResult},
		{schemas.RebuildWorkspaces, schemas.RebuildWorkspacesResult},
		{schemas.RegisterWorkspaceDirectory, schemas.RegisterWorkspaceDirectoryResult},
		{schemas.RejectAccountLinkInvitation, schemas.RejectAccountLinkInvitationResult},
		{schemas.RestoreWorkspace, schemas.RestoreWorkspaceResult},
		{schemas.RevokeIpRules, schemas.RevokeIpRulesResult},
		{schemas.StartAgenticAccountSetup, schemas.StartAgenticAccountSetupResult},
		{schemas.StartWorkspaces, schemas.StartWorkspacesResult},
		{schemas.StartWorkspacesPool, schemas.StartWorkspacesPoolResult},
		{schemas.StopWorkspaces, schemas.StopWorkspacesResult},
		{schemas.StopWorkspacesPool, schemas.StopWorkspacesPoolResult},
		{schemas.TerminateWorkspaces, schemas.TerminateWorkspacesResult},
		{schemas.TerminateWorkspacesPool, schemas.TerminateWorkspacesPoolResult},
		{schemas.TerminateWorkspacesPoolSession, schemas.TerminateWorkspacesPoolSessionResult},
		{schemas.UpdateAgenticConnectorActivationStatus, schemas.UpdateAgenticConnectorActivationStatusResult},
		{schemas.UpdateConnectClientAddIn, schemas.UpdateConnectClientAddInResult},
		{schemas.UpdateConnectionAliasPermission, schemas.UpdateConnectionAliasPermissionResult},
		{schemas.UpdateRulesOfIpGroup, schemas.UpdateRulesOfIpGroupResult},
		{schemas.UpdateWorkspaceBundle, schemas.UpdateWorkspaceBundleResult},
		{schemas.UpdateWorkspaceImagePermission, schemas.UpdateWorkspaceImagePermissionResult},
		{schemas.UpdateWorkspacesPool, schemas.UpdateWorkspacesPoolResult},
	}
}
