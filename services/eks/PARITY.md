---
# PARITY MANIFEST SCHEMA — see services/_PARITY_TEMPLATE.md for the schema doc.
service: eks
sdk_module: aws-sdk-go-v2/service/eks@v1.107.1
last_audit_commit: 649ebb9aa
last_audit_date: 2026-10-11
# ERROR path verified 2026-08-29 (wrapper-key-sweep pass): extracted every
# op's deserializeOpError<Op> switch (eks@v1.90.4 deserializers.go, 65 ops
# N-of-N). Handler.handleError is one global 4-sentinel table applied to all
# ops -- found systemic bug: ErrValidation's code was "InvalidParameterValueException",
# which does not exist anywhere in this SDK (0 occurrences); fixed to
# "InvalidParameterException", the code every op that models parameter
# validation actually uses (both errors.go and the handler.go literal fixed).
# Also fixed 4 wrong-code call sites where a real code was used but the
# specific op does not model it: CreateFargateProfile's cluster-not-found and
# duplicate-profile paths, CreateCapability's cluster-not-found path, and
# CreateNodegroup's cluster-not-found path all emitted ResourceNotFoundException/
# ResourceInUseException, unmodeled by those 3 ops -- now ErrValidation
# (InvalidParameterException), the only client-fault code each models.
# TagResource/UntagResource/ListTagsForResource route through a dedicated
# handleTagError instead of the global table: their own switches model only
# BadRequestException/NotFoundException, an entirely different exception
# family from the rest of this service. See error_sentinel_fixes_test.go
# (real-SDK errors.As assertions, each confirmed failing pre-fix).
# fargate_profiles_test.go/node_groups_test.go had 3 pre-existing tests
# asserting the old wrong status codes as correct; corrected alongside the fix.
overall: A            # route-matcher pass + gaps/deferred closeout pass + gopherstack-wf8f (typed capability config, honest insights, idempotency, resource limits) + gopherstack-lruaw (5 CertificateAuthority ops implemented, closing the last route-table gap) + gopherstack-21my (per-item field sweep: subscription tags, nodegroup ModifiedAt/UpdateStrategy, access-policy-association ModifiedAt)
# Per-op or per-op-family status. Values: ok | partial | gap | deferred.
# wire=response/request shape vs SDK; errors=code+HTTP status; state=real mutate/read; persist=in backendSnapshot.
ops:
  CreateCluster: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-wf8f (2026-09-11): now enforces ResourceLimitExceededException for the real 'Clusters: 100'/account/region quota, plus structural 'Control plane security groups per cluster: 4' and 'Public endpoint access CIDR ranges per cluster: 40' caps (docs.aws.amazon.com/general/latest/gr/eks.html#limits_eks, WebFetch'd 2026-09-11) via limits.go's WithResourceLimits. Also gained ClientRequestToken idempotency (item 3): a replayed token+identical body short-circuits before the backend and returns the original CreateCluster response; a replayed token with different params returns InvalidParameterException without creating anything. gopherstack-tp8x (2026-08-21): fixed the y1zn-deferred kubernetesNetworkConfig/networkingConfig split. Merged ElasticLoadBalancing *ElasticLoadBalancingConfig into the KubernetesNetworkConfig model/JSON struct as a sibling of IPFamily/ServiceIPv4CIDR/ServiceIPv6CIDR (matching types.KubernetesNetworkConfigRequest/Response, eks@v1.90.4 types/types.go:1597,1645); deleted the separate NetworkingConfig type and Cluster.NetworkingConfig field entirely, across clusters.go (ClusterOptionalConfig, resolveClusterOptionalConfig -- now returns 3 values not 4, new cloneKubernetesNetworkConfig helper for the nested-pointer deep copy), models.go, and handler_clusters.go (kubernetesNetworkConfigJSON gained ElasticLoadBalancing, networkingConfigJSON type deleted, createClusterBody.NetworkingConfig field deleted, buildClusterOptConfig's NetworkingConfig-building block deleted, appendClusterOptionalInfra's separate networkingConfig emission deleted, clusterNetConfigJSON now emits elasticLoadBalancing as part of the same object). A real client's ElasticLoadBalancing setting inside kubernetesNetworkConfig now round-trips both directions. Locked by TestCreateDescribeCluster_ElasticLoadBalancing_RealClient (real SDK client, both CreateCluster and DescribeCluster) and TestNetworkingConfig_RoundTrip (rewritten -- the old version sent/asserted the wrong top-level 'networkingConfig' key, ratifying the bug). gopherstack-tp8x (2026-08-21, follow-up): the Cluster shape change above went in without bumping eksSnapshotVersion, so a pre-fix snapshot's Cluster.NetworkingConfig.ElasticLoadBalancing would have silently vanished on restore into the new shape instead of the mismatch being caught. Bumped eksSnapshotVersion 1->2 (persistence.go) to force discard of any snapshot from before this shape changed."}
  DescribeCluster: {wire: fixed, errors: ok, state: ok, persist: ok, note: "see CreateCluster's gopherstack-tp8x note -- same clusterNetConfigJSON fix, shared by both ops."}
  ListClusters: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "now supports maxResults/nextToken pagination via pkgs/page (was returning the full list in one page). gopherstack ignored-parameter sweep (2026-08-29): Include (blank vs 'all') was declared by ListClustersInput but never read -- every cluster, including ones registered via RegisterCluster, was always returned. Now blank Include excludes clusters with a non-nil ConnectorConfig (connected/external clusters); Include=[all] includes them, matching the SDK doc. Backend ListClusters signature gained an includeExternal bool param"}
  DeleteCluster: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateClusterConfig: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "gopherstack-wf8f item 3 (2026-09-11): ClientRequestToken idempotency wired -- a same-token replay (including its VPC-endpoint sub-update) short-circuits and re-returns the original Update record rather than re-running UpdateClusterVpcEndpoint. was routed as bare-path PUT /clusters/{name}; real path is POST /clusters/{name}/update-config. gopherstack-muzq (2026-08-21): the returned Update record was stamped InProgress and never advanced -- DescribeUpdate polled InProgress forever; now scheduled to Successful via scheduleUpdateTransition. gopherstack-7opw (2026-09-08): applyVpcEndpointUpdate wrote its rejection via handleError and returned that (always-nil) result; handleUpdateClusterConfig tested it and fell through to write a spurious second 200 on top of the committed error body (gopherstack-8haq shape). Only reachable via a concurrent DeleteCluster racing between UpdateClusterConfig and UpdateClusterVpcEndpoint's identical existence checks on the same cluster, so no unintended mutation was possible. Fixed to return the raw error; handleUpdateClusterConfig now maps and writes it exactly once."}
  UpdateClusterVersion: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "gopherstack-wf8f item 3 (2026-09-11): ClientRequestToken idempotency wired. was routed at fictional POST /clusters/{name}/update-version; real path is POST /clusters/{name}/updates (shared with ListUpdates GET). gopherstack-muzq (2026-08-21): same InProgress-forever bug and fix as UpdateClusterConfig"}
  RegisterCluster: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-wf8f (2026-09-11): fixed a real wire bug found while writing this pass's ClientRequestToken idempotency real-client test -- ConnectorConfig.ActivationExpiry was emitted as an RFC3339 string; real aws-sdk-go-v2/service/eks/types.ConnectorConfigResponse.ActivationExpiry (types.go:1165) is *time.Time, and its deserializer requires an epoch-seconds JSON number, so every real client's RegisterCluster/DescribeCluster/ListClusters(Include=all) call on a connected cluster failed to decode outright ('expected Timestamp to be a JSON Number, got string instead') -- gopherstack apparently never had a real-client test exercising RegisterCluster's response before this pass. Fixed: models.go's ConnectorConfig.ActivationExpiry retyped from string to a new activationExpiry wrapper (still time.Time-backed), connectorConfigToJSON (handler_clusters.go, new) emits .Time().Unix() like every other timestamp in this service. This retype did NOT bump eksSnapshotVersion: activationExpiry's own UnmarshalJSON decodes both the old bare-RFC3339-string shape and its own current shape, so a version-2 snapshot from before this fix still restores correctly (see persistence.go's doc comment and TestRestore_Version2Fixture_TolerantDecode). Now also enforces ResourceLimitExceededException for the real 'Registered clusters: 10'/account/region quota and has ClientRequestToken idempotency (item 3). was routed at /clusters/{placeholder}/register; real path is global POST /cluster-registrations (name comes from body, always did)"}
  DeregisterCluster: {wire: fixed, errors: ok, state: ok, persist: ok, note: "was routed as POST /clusters/{name}/deregister; real path is DELETE /cluster-registrations/{name}"}
  DescribeClusterVersions: {wire: fixed, errors: ok, state: ok, persist: n/a, note: "gopherstack-g479 (2026-08-21): endOfStandardSupportDate/endOfExtendedSupportDate were static YYYY-MM-DD strings in a hand-built map[string]any table; real deserializers.go parses json.Number via ParseEpochSeconds. Confirmed against aws-sdk-go-v2/service/eks@v1.90.4's deserializers.go; failed with 'expected Timestamp to be a JSON Number, got string instead' pre-fix. Found via a new go/types-based map-literal kind scanner (map[string]any{} literals had zero automated coverage before this pass)."}
  AssociateEncryptionConfig: {wire: fixed, errors: ok, state: fixed, persist: fixed, note: "gopherstack-wf8f item 3 (2026-09-11): ClientRequestToken idempotency wired. gopherstack-g479 (2026-08-21): the returned Update.params was a hand-built {\"encryptionConfig\": ...} object; real Update.Params is an array of {type, value} pairs (deserializers.go's deserializeDocumentUpdate, case \"params\") with UpdateParamTypeEncryptionConfig = \"EncryptionConfig\". Failed with 'unexpected JSON type map[...]' pre-fix. gopherstack-yiy60 (2026-09-24): the returned Update.id was a fabricated random 8-hex-char string never persisted via storeUpdateLocked -- DescribeUpdate on it always 404'd. Same bug class and fix as Associate/DisassociateIdentityProviderConfig (gopherstack-mb53): now builds and stores a real *Update (InProgress -> Successful on the same 100ms transition), and AssociateEncryptionConfig's signature grew a *Update return value."}
  CreateNodegroup: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-wf8f (2026-09-11): now enforces ResourceLimitExceededException for the real 'Managed node groups per cluster: 30' quota (limits.go) and has ClientRequestToken idempotency (item 3). gopherstack-21my (2026-09-18, per-item sweep): Nodegroup.ModifiedAt (eks@v1.98.0 deserializers.go, case \"modifiedAt\") had no backing field at all -- now set to CreatedAt on create and advanced on UpdateNodegroupConfig/UpdateNodegroupVersion. NodegroupUpdateConfig.UpdateStrategy (case \"updateStrategy\") was accepted on neither Create nor Update and never echoed -- now threaded through both. See DescribeNodegroup/UpdateNodegroupConfig/UpdateNodegroupVersion notes (same fix, shared nodegroupToJSON)."}
  DescribeNodegroup: {wire: fixed, errors: ok, state: ok, persist: ok, note: "see CreateNodegroup's gopherstack-21my note -- same ModifiedAt/UpdateStrategy fix."}
  ListNodegroups: {wire: fixed, errors: ok, state: ok, persist: ok, note: "now supports maxResults/nextToken pagination"}
  DeleteNodegroup: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateNodegroupConfig: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "gopherstack-wf8f item 3 (2026-09-11): ClientRequestToken idempotency wired (covers both the config mutation and the fabricated Update record it creates). was reachable on a bare POST to the nodegroup path with no suffix check, so real SDK traffic to .../update-config fell through with a corrupted nodegroupName (the literal suffix baked in); now requires the real /update-config suffix. gopherstack-muzq (2026-08-21): the Update record built in the handler was stamped InProgress and never advanced; now scheduled to Successful. gopherstack-21my (2026-09-18): see CreateNodegroup's note -- ModifiedAt now advanced here, UpdateStrategy now threaded through. NodeRepairConfig/WarmPoolConfig stored and echoed (2026-09-30)."}
  UpdateNodegroupVersion: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "gopherstack-wf8f item 3 (2026-09-11): ClientRequestToken idempotency wired. gopherstack-muzq (2026-08-21): the returned Update record was stamped InProgress and never advanced -- DescribeUpdate polled InProgress forever; now scheduled to Successful via scheduleUpdateTransition. gopherstack-21my (2026-09-18): Nodegroup.ModifiedAt now advanced here too."}
  CreateAddon: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "gopherstack-wf8f item 3 (2026-09-11): ClientRequestToken idempotency wired. 2026-08-21 (gopherstack-y1zn): addonToJSON (shared by Create/Describe/Delete) emitted \"marketplaceVersion\" and \"resolveConflicts\"; types.Addon has neither (real Marketplace field is the nested \"marketplaceInformation\" object, not tracked by this backend; resolveConflicts is CreateAddon/UpdateAddon request-only, never echoed). Both removed. Proven via TestAddon_NoMarketplaceVersionOrResolveConflicts_RealClient, hand-reverted/confirmed-failing/restored/md5sum-verified. 2026-09-07 (gopherstack-bs4t): CreateAddonInput.PodIdentityAssociations was declared by the model but never read by createAddonBody, so create-time associations were silently dropped. Fixed -- see the gopherstack-bs4t/wmuv note below."}
  DescribeAddon: {wire: fixed, errors: ok, state: ok, persist: ok, note: "see CreateAddon's gopherstack-y1zn note -- same addonToJSON fix."}
  ListAddons: {wire: fixed, errors: ok, state: ok, persist: ok, note: "now supports maxResults/nextToken pagination"}
  DeleteAddon: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "see CreateAddon's gopherstack-y1zn note -- same addonToJSON fix. 2026-09-07 (gopherstack-wmuv): did not clean up the deleted add-on's owned pod identity associations, leaking a tags handle and an orphaned association. Fixed -- see the gopherstack-bs4t/wmuv note below."}
  UpdateAddon: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "gopherstack-wf8f item 3 (2026-09-11): ClientRequestToken idempotency wired. was PUT to bare addon path; real op is POST .../addons/{addonName}/update. 2026-09-07 (gopherstack-tu95): PodIdentityAssociations was declared on the wire but never read -- its documented tri-state (absent=no change, []=delete all, populated=replace) was unimplemented. Addon also never surfaced its owned associations back (types.Addon.PodIdentityAssociations), so a delete could not be observed. See PodIdentityAssociation tri-state entry below."}
  DescribeAddonVersions: {wire: fixed, errors: ok, state: n/a, persist: n/a, note: "path was /addon-versions; real path is /addons/supported-versions — was completely unreachable by the real SDK client"}
  DescribeAddonConfiguration: {wire: fixed, errors: ok, state: n/a, persist: n/a, note: "path was /addon-configuration; real path is /addons/configuration-schemas — was completely unreachable. gopherstack-g479 (2026-08-21): configurationSchema was ALSO a nested JSON object where the real member (deserializers.go, case \"configurationSchema\": value.(string)) is the schema as a raw JSON string; failed with 'expected String to be of type string, got map[string]interface {} instead' pre-fix. Found via a new go/types-based map-literal kind scanner."}
  CreateAccessEntry: {wire: ok, errors: fixed, state: ok, persist: ok, note: "gopherstack-wf8f (2026-09-11): now enforces ResourceLimitExceededException for the real 'Access entries per cluster: 3,000' quota (not AWS-adjustable, but still enforced with a WithResourceLimits test override) and has ClientRequestToken idempotency (item 3)"}
  DescribeAccessEntry: {wire: fixed, errors: ok, state: ok, persist: ok, note: "added ModifiedAt (real aws-sdk-go-v2/service/eks/types.AccessEntry.ModifiedAt was entirely unmodeled); set on create and every update"}
  ListAccessEntries: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "now supports maxResults/nextToken pagination. gopherstack ignored-parameter sweep (2026-08-29): AssociatedPolicyArn was declared by ListAccessEntriesInput ('only the access entries associated to that access policy are returned') but never read -- every access entry in the cluster was always returned. Now filters via a per-entry ListAssociatedAccessPolicies lookup"}
  DeleteAccessEntry: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdateAccessEntry: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-wf8f item 3 (2026-09-11): ClientRequestToken idempotency wired. was routed as PUT; real method is POST to the same leaf path. Also now sets ModifiedAt"}
  AssociateAccessPolicy: {wire: fixed, errors: ok, state: fixed, persist: fixed, note: "gopherstack-21my (2026-09-18, per-item sweep): AssociatedAccessPolicy.ModifiedAt (eks@v1.98.0 deserializers.go, case \"modifiedAt\") had no backing field on AccessPolicyAssociation at all -- now set alongside AssociatedAt on first association and advanced (AssociatedAt preserved) on a replacing re-association. See ListAssociatedAccessPolicies."}
  DisassociateAccessPolicy: {wire: ok, errors: ok, state: ok, persist: ok}
  ListAssociatedAccessPolicies: {wire: fixed, errors: ok, state: ok, persist: n/a, note: "now supports maxResults/nextToken pagination. gopherstack-21my (2026-09-18, per-item sweep): see AssociateAccessPolicy's note -- ModifiedAt now emitted per item."}
  ListAccessPolicies: {wire: fixed, errors: ok, state: n/a, persist: n/a, note: "wire key for each entry was 'policyArn'; real aws-sdk-go-v2/service/eks/types.AccessPolicy field (deserializers.go's awsRestjson1_deserializeDocumentAccessPolicy) is 'arn' -- 'policyArn' is the correct key for AssociatedAccessPolicy elsewhere in this API but was wrong here. Also now supports maxResults/nextToken pagination"}
  CreateFargateProfile: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "gopherstack-wf8f (2026-09-11): now enforces ResourceLimitExceededException for the real 'Fargate profiles per cluster: 10', 'Selectors per Fargate profile: 5', and 'Label pairs per Fargate profile selector: 5' quotas (limits.go) and has ClientRequestToken idempotency (item 3). added Health (real aws-sdk-go-v2/service/eks/types.FargateProfile.Health was entirely absent from the wire response, not just unmodeled in the struct)"}
  DescribeFargateProfile: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same Health fix as CreateFargateProfile"}
  ListFargateProfiles: {wire: fixed, errors: ok, state: ok, persist: ok, note: "now supports maxResults/nextToken pagination; no UpdateFargateProfile exists in the real API either"}
  DeleteFargateProfile: {wire: ok, errors: ok, state: ok, persist: ok}
  CreatePodIdentityAssociation: {wire: fixed, errors: fixed, state: ok, persist: ok, note: "gopherstack-wf8f (2026-09-11): now enforces ResourceLimitExceededException for the real 'Up to 5,000 EKS Pod Identity associations per cluster' quota (docs.aws.amazon.com/eks/latest/userguide/pod-identities.html#pod-id-limits, WebFetch'd 2026-09-11) and has ClientRequestToken idempotency (item 3). added ModifiedAt/ExternalId/Policy/DisableSessionTags -- all real aws-sdk-go-v2/service/eks/types.PodIdentityAssociation fields that were entirely unmodeled"}
  DescribePodIdentityAssociation: {wire: fixed, errors: ok, state: ok, persist: ok, note: "same field additions as CreatePodIdentityAssociation"}
  ListPodIdentityAssociations: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "was emitting the FULL PodIdentityAssociation shape (roleArn/createdAt/tags included); real ListPodIdentityAssociations returns the PodIdentityAssociationSummary shape which deliberately omits those fields -- verified against types.PodIdentityAssociationSummary. Also now supports maxResults/nextToken pagination. gopherstack ignored-parameter sweep (2026-08-29): Namespace/ServiceAccount were declared by ListPodIdentityAssociationsInput but never read -- every association in the cluster was always returned regardless"}
  DeletePodIdentityAssociation: {wire: ok, errors: ok, state: ok, persist: ok}
  UpdatePodIdentityAssociation: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-wf8f (2026-09-11): declares ResourceLimitExceededException on the wire but has nothing to enforce -- it mutates an existing association and cannot itself push any count over a cardinality quota (see limits.go's doc comment); ClientRequestToken idempotency wired (item 3). was routed as PUT; real method is POST to the same leaf path. Now also accepts Policy/DisableSessionTags and sets ModifiedAt"}
  AssumeRoleForPodIdentity: {wire: ok, errors: ok, state: ok, persist: n/a, note: "eks-auth API (POST /clusters/{name}/assume-role-for-pod-identity, aws-sdk-go-v2/service/eksauth v1.21.4, verified by the SDK client in pod_identity_auth_test.go). The token is an RS256 service-account JWT verified against the cluster signing key (iss, aud pods.eks.amazonaws.com, exp, nbf, subject); the association is matched by namespace and service account; credentials come from the emulator STS via AssumeRoleForServiceWith (trust checked for pods.eks.amazonaws.com), with eks-cluster-arn/name and kubernetes-* session tags unless DisableSessionTags, the association policy as session policy, and a chained hop with ExternalId for targetRoleArn. Errors: InvalidTokenException, ExpiredTokenException, AccessDeniedException (all 400 per the API reference), ResourceNotFoundException 404, ServiceUnavailableException 503 when STS is not wired. Request-level SigV4 principal checks (eks-auth:AssumeRoleForPodIdentity) are not enforced."}
  AssociateIdentityProviderConfig: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "gopherstack-wf8f item 3 (2026-09-11): ClientRequestToken idempotency wired. now captures groupsPrefix/usernamePrefix/requiredClaims (previously dropped) and generates a real ARN (previously unset). gopherstack-muzq (2026-08-21): Status was stamped CREATING and nothing ever advanced it -- no ticker, no later call, while sibling cluster/addon/nodegroup resources transition correctly; now scheduled to ACTIVE mirroring scheduleClusterActivation. gopherstack-i8lo (2026-08-22): oidc.identityProviderConfigName (OidcIdentityProviderConfigRequest, eks@v1.90.4 types/types.go:2120, required) was decoded but never validated -- a missing name silently defaulted to clientId instead of being rejected; ClientId/IssuerUrl (types.go:2115,2132) were already validated. Now rejects a missing identityProviderConfigName with InvalidParameterException."}
  DescribeIdentityProviderConfig: {wire: fixed, errors: ok, state: ok, persist: n/a, note: "response was a flat {clusterName,name,type,status,oidc,createdAt} object; real shape (aws-sdk-go-v2/service/eks/types.IdentityProviderConfigResponse) nests the full OidcIdentityProviderConfig under an 'oidc' key with identityProviderConfigName/identityProviderConfigArn/clientId/issuerUrl/usernameClaim/usernamePrefix/groupsClaim/groupsPrefix/requiredClaims/tags/status fields, none of which matched gopherstack's flat shape. Route-match looseness (any 3rd path segment) is unchanged, still intentional"}
  ListIdentityProviderConfigs: {wire: fixed, errors: ok, state: ok, persist: ok, note: "now supports maxResults/nextToken pagination (envelope shape {name,type} pairs was already correct)"}
  DisassociateIdentityProviderConfig: {wire: ok, errors: ok, state: ok, persist: ok, note: "gopherstack-wf8f item 3 (2026-09-11): ClientRequestToken idempotency wired"}
  CreateCapability: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-wf8f item 1 (2026-09-11): Configuration is now typed, not an untyped map[string]any passthrough. aws-sdk-go-v2/service/eks@v1.98.0's CapabilityConfigurationRequest/Response (types.go:645,655) carry only an ArgoCd member in this pinned SDK version -- ACK/KRO have zero typed Configuration schema at all (confirmed: no Ack*/Kro*-prefixed structs anywhere in types.go beyond the CapabilityType enum values), so a Configuration on a non-ARGOCD capType is now rejected (InvalidParameterException) rather than silently accepted. ArgoCdConfigRequest{AwsIdc{IdcInstanceArn(required),IdcRegion},Namespace,NetworkAccess{VpceIds},RbacRoleMappings[{Role,Identities[{Id,Type}]}]} validated per validators.go's validateArgoCdConfigRequest/validateArgoCdAwsIdcConfigRequest/validateArgoCdRoleMapping/validateSsoIdentity (AwsIdc and AwsIdc.IdcInstanceArn required; each RbacRoleMappings entry needs Role+non-nil Identities; each Identity needs Id+Type) -- proven by TestCapabilityConfiguration_ArgoCd_MissingAwsIdc_InvalidParameterException (wf8f_test.go). Server-computed response-only members (ArgoCdAwsIdcConfigResponse.IdcManagedApplicationArn, ArgoCdConfigResponse.ServerUrl is derived from the documented endpoint format (Working with Argo CD, "Endpoint format"); IdcManagedApplicationArn stays absent (see items_still_open). Also now enforces the real 'one capability of each type per cluster' structural rule (capabilities.html, WebFetch'd 2026-09-11: 'You cannot create multiple capability resources of the same type on the same cluster') as ResourceLimitExceededException -- previously two same-typed capabilities in one cluster were silently accepted. ClientRequestToken idempotency wired (item 3; 24h window enforced 2026-09-30). Real-client round-trip proven by TestCapabilityConfiguration_ArgoCd_RealClient_RoundTrip. Structural history: was a GLOBAL (non-cluster-scoped) resource keyed only by 'name' at POST /capabilities, which does not exist in the real API at all (fabricated path). Real Capability is cluster-scoped (unique CapabilityName per cluster) at /clusters/{clusterName}/capabilities and requires ClusterName+CapabilityName+Type+RoleArn+DeletePropagationPolicy. Rebuilt: composite-keyed store (capabilityKey), cluster-scoped route, required-field validation, capabilityName/clusterName/arn/type/roleArn/deletePropagationPolicy/createdAt/tags on the wire (was emitting only name/version/status under the wrong field name 'name' instead of 'capabilityName')."}
  DescribeCapability: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-wf8f item 1 (2026-09-11): emits the typed argoCd configuration object -- see CreateCapability's note."}
  ListCapabilities: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "was returning bare capability-name strings; real ListCapabilities returns CapabilitySummary objects (capabilityName/arn/status/type/version/createdAt/modifiedAt) -- verified against types.CapabilitySummary. Also now supports maxResults/nextToken pagination"}
  DeleteCapability: {wire: fixed, errors: fixed, state: fixed, persist: fixed}
  UpdateCapability: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-wf8f item 1 (2026-09-11): fixed a real wire bug found while writing this pass's real-client tests -- UpdateCapabilityOutput carries an async Update object under the 'update' key (types.go:3257, deserializers.go's awsRestjson1_deserializeOpDocumentUpdateCapabilityOutput case 'update'), matching UpdateAddon's identical shape; the handler was returning the mutated Capability directly under 'capability', which a real client's deserializer does not recognize at all (it would decode Update as nil and surface nothing). Fixed to mirror handleUpdateAddon's fabricated-Update-map pattern exactly (this backend creates no real Update store record for capability updates either -- see the pre-existing ListUpdates.CapabilityName gap below). Configuration updates now merge per UpdateCapabilityConfiguration/UpdateArgoCdConfig/UpdateRoleMappings' documented semantics ('you only need to specify the fields you want to update'; AddOrUpdateRoleMappings replaces an existing role's identities or appends a new mapping; RemoveRoleMappings removes named identities from a role, dropping the mapping entirely once empty) -- proven by TestCapabilityConfiguration_UpdateArgoCd_RoleMappingMergeSemantics (add-then-remove, both directions). ClientRequestToken idempotency wired (item 3). was PUT; real method is POST to the same leaf path. ModifiedAt now set on every update."}
  CreateEksAnywhereSubscription: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-wf8f (2026-09-11): now enforces ResourceLimitExceededException for the real 'EKS Anywhere Enterprise Subscriptions: 10'/account/region quota and has ClientRequestToken idempotency (item 3). path was /subscriptions; real path is /eks-anywhere-subscriptions — was completely unreachable. Also now validates the required 'term' field (unit must be MONTHS, duration must be 12 or 36 -- verified against types.EksAnywhereSubscriptionTerm) and models autoRenew/effectiveDate/expirationDate, none of which were previously modeled at all. gopherstack-21my (2026-09-18, per-item sweep): types.EksAnywhereSubscription.Tags (deserializers.go case \"tags\") was tracked on the backend model from create but subscriptionToJSON never emitted it on any of the three responses -- fixed. LicenseArns/Licenses ([]License{Id,Token}) remain unmodeled -- see items_still_open."}
  DescribeEksAnywhereSubscription: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-21my (2026-09-18, per-item sweep): see CreateEksAnywhereSubscription's gopherstack-21my note -- same Tags fix (shared subscriptionToJSON)."}
  ListEksAnywhereSubscriptions: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "now supports maxResults/nextToken pagination. gopherstack ignored-parameter sweep (2026-08-29): IncludeStatus was declared by ListEksAnywhereSubscriptionsInput but never read -- every subscription was always returned regardless of status. gopherstack-21my (2026-09-18, per-item sweep): see CreateEksAnywhereSubscription's note -- same Tags fix."}
  DeleteEksAnywhereSubscription: {wire: fixed, errors: ok, state: ok, persist: ok}
  UpdateEksAnywhereSubscription: {wire: fixed, errors: ok, state: ok, persist: ok, note: "gopherstack-wf8f item 3 (2026-09-11): ClientRequestToken idempotency wired. was PUT; real method is POST to the same leaf path"}
  DescribeInsight: {wire: fixed, errors: ok, state: ok, persist: n/a, note: "gopherstack-wf8f item 2 (2026-09-11): content is no longer fabricated. Real EKS insights (types.Insight/InsightSummary, verified against types.go/deserializers.go) are computed from live analysis of the cluster's Kubernetes API server -- categories UPGRADE_READINESS (deprecated-API usage, add-on compatibility, control-plane/node version skew) and MISCONFIGURATION (EKS Hybrid Nodes networking); this backend has no Kubernetes API server or hybrid-nodes model, so neither category's real checks are runnable. What IS honestly derivable: the cluster's real Version field against the static supported-version table DescribeClusterVersions already exposes (clusters.go's new clusterVersionSupportTable, shared by both ops so they cannot drift). Two UPGRADE_READINESS insights are now derived from exactly that data (insights.go's deriveUpgradeReadinessInsights): 'Kubernetes version end of standard support' (PASSING/WARNING/ERROR based on real published endOfStandardSupportDate vs now, WARNING inside a disclosed 90-day backend policy window) and 'Cluster Kubernetes version behind latest supported version' (compares minor version to the table's Default-flagged entry). A cluster whose Version isn't a table entry gets neither insight -- nothing fabricated in its place. kubernetesVersion and name (InsightSummary/Insight members) are now honestly populated from the same real data, closing the prior 'no honest source' gap. Also fixed the pre-existing invented clusterName leak (neither Insight nor InsightSummary carries it on the wire) and a status-reason bug: insightToJSON was echoing Recommendation (remediation advice) into insightStatus.reason instead of an actual reason for the status -- Insight gained a real StatusReason field, InsightStatus.Reason now carries genuine reasoning text. DescribeInsight now genuinely 404s for an unknown insight ID (previously always-200 for any ID on a valid cluster). Every insight kind NOT derivable is disclosed in gaps below rather than invented. Real-client-proven by TestInsights_DerivedFromRealClusterVersion/TestInsights_UnknownVersion_NoFabricatedInsights/TestInsights_VersionBehindLatest_ReportsGap (wf8f_test.go)."}
  ListInsights: {wire: fixed, errors: ok, state: fixed, persist: n/a, note: "gopherstack-wf8f item 2 (2026-09-11): same honest-derivation rework as DescribeInsight -- see its note. kubernetesVersions filter (InsightsFilter.kubernetesVersions) is now implemented, closing the prior gap: Insight genuinely has a KubernetesVersion field now. was GET; real method is POST (carries an optional filter body) — was unreachable by the real SDK client. Now also reads maxResults/nextToken from the POST body (not query params, since ListInsights carries no query string) and paginates. Real ListInsights returns types.InsightSummary, which omits recommendation/additionalInfo/categorySpecificSummary/resources entirely -- verified against types.InsightSummary. gopherstack ignored-parameter sweep (2026-08-29): the body's 'filter' key (InsightsFilter.categories/statuses/kubernetesVersions) was not parsed at all; now filters by all three."}
  StartInsightsRefresh: {wire: fixed, errors: ok, state: n/a, persist: n/a, note: "was routed/shaped as a per-insight, per-refresh-id nested resource (/insights/{id}/refresh); real API is a cluster-level singleton at /clusters/{name}/insights-refresh with no id at all. Response was also wrongly nested under an 'insightsRefresh' envelope key; real fields (message/status/startedAt/endedAt) are at the response root"}
  DescribeInsightsRefresh: {wire: fixed, errors: ok, state: n/a, persist: n/a, note: "same fixes as StartInsightsRefresh"}
  TagResource: {wire: ok, errors: ok, state: ok, persist: ok, note: "extended to find Capability ARNs too"}
  UntagResource: {wire: ok, errors: ok, state: ok, persist: ok}
  ListTagsForResource: {wire: ok, errors: ok, state: ok, persist: ok, note: "genuinely has no maxResults/nextToken in the real API (ListTagsForResourceInput has neither field) -- not a gap"}
  DescribeUpdate: {wire: ok, errors: ok, state: ok, persist: ok}
  ListUpdates: {wire: fixed, errors: ok, state: fixed, persist: ok, note: "now supports maxResults/nextToken pagination. gopherstack ignored-parameter sweep (2026-08-29): NodegroupName was declared by ListUpdatesInput but never read; added Update.NodegroupName (backend-internal, json:\"-\", not part of the real wire shape) populated by UpdateNodegroupVersion/UpdateNodegroupConfig, and ListUpdates now filters by it. AddonName/CapabilityName remain unfixed -- no Update record is ever created for UpdateAddon/UpdateCapability in this backend (they return the mutated Addon/Capability directly, not an async Update the way the real API does), so there is nothing yet to filter; fixing those needs a separate, larger change to UpdateAddon/UpdateCapability's response shape"}
  CancelUpdate: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-wf8f item 3 (2026-09-11): ClientRequestToken idempotency wired -- fixes a real latent bug where a genuine same-token retry after a successful cancel would have hit CancelUpdate's own not-cancellable-twice InvalidRequestException instead of replaying the original success. implemented for real: POST /clusters/{name}/updates/{updateId}/cancel-update. Real EKS only performs cancellation for VersionRollback update types that are still InProgress (Kubernetes version rollback on EKS Auto Mode clusters, per the op's doc comment); any other type/status now returns InvalidRequestException (new ErrInvalidRequest sentinel) rather than silently no-opping or 404ing. On success sets Status=Cancelled and a Cancellation{Status,Reason} record, matching types.Update.Cancellation/types.Cancellation. No public op creates a VersionRollback update in this SDK version (it is an AWS-internal transition), so the success path is only reachable by seeding an update via the existing exported StoreUpdate — tests exercise this directly"}
  ActivateCertificateAuthority: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-lruaw (2026-09-11): implemented from scratch (see the 5-op family note below). POST /clusters/{name}/certificate-authorities/{id}/activate; ClientRequestToken travels in the JSON body (serializers.go's awsRestjson1_serializeOpDocumentActivateCertificateAuthorityInput). Real error set is InvalidParameterException/ResourceNotFoundException/ServerException/ServiceUnavailableException only -- no ResourceInUseException, no ResourceLimitExceededException -- so a CA that is not eligible (signingStatus != NOT_USED, or distributionStatus != COMPLETE) rejects with InvalidParameterException, matching the op's own doc comment ('must already be present on the cluster and fully distributed'). On success the target transitions NOT_USED -> ACTIVATING -> (async) IN_USE, and the previous IN_USE CA in the same cluster (if any) is retired to NOT_USED with RollbackAvailable=true (undocumented rollback-window TTL not modeled -- see gaps, same conservative treatment as the ClientRequestToken 24h window). Returns CertificateAuthoritySummary + an async Update (types.UpdateTypeCertificateAuthorityUpdate)."}
  CreateCertificateAuthority: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-lruaw (2026-09-11): implemented from scratch. POST /clusters/{name}/certificate-authorities, body {clientRequestToken}. Enforces the real 'at most two certificate authorities at a time' structural cap stated in the op's own doc comment (maxCertificateAuthoritiesPerCluster, certificate_authorities.go -- not in limits.go's resourceLimits/WithResourceLimits struct because it is not a numbered, adjustable Service Quotas entry, same treatment as CreateCapability's one-per-type rule) as ResourceLimitExceededException. Generates a REAL self-signed ECDSA P-256 x509 CA certificate for the CertificateAuthority.Data field (generateCertificateAuthorityCert) rather than a fabricated string -- verified this op family's Input/Output shapes accept/return no client-supplied key, CSR, or certificate at all (neither api_op_*CertificateAuthorit*.go nor types/types.go declares such a member), so there is no real CSR-upload wire feature to emulate; only the resulting Data/Validity ever reach the wire, and the private key is discarded immediately after signing. New CA starts SigningStatus=NOT_USED, DistributionStatus=IN_PROGRESS -> async COMPLETE. Returns CertificateAuthoritySummary + an async Update."}
  DeleteCertificateAuthority: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-lruaw (2026-09-11): implemented from scratch. DELETE /clusters/{name}/certificate-authorities/{id} -- the only op in this service whose ClientRequestToken travels as a QUERY parameter, not a JSON body (serializers.go's awsRestjson1_serializeOpHttpBindingsDeleteCertificateAuthorityInput uses encoder.SetQuery, not the body encoder every other op uses; DELETE carries no request document at all). Rejects with ResourceInUseException when the target CA's signingStatus is IN_USE, matching the doc comment ('You can't delete the certificate authority that's currently signing certificates'). The doc comment's other protection case ('a successor that Amazon EKS appended can't be deleted while it's the only successor') can never trigger in this backend: every CA here has CreatedBy=CUSTOMER (only the public CreateCertificateAuthority op creates one; nothing auto-provisions an EKS-created CA) -- disclosed in gaps, not silently dropped. Returns the deleted CA's summary (DistributionStatus stamped DELETING, mirroring DeleteFargateProfile's statusDeleting pattern) + an async Update."}
  DescribeCertificateAuthority: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-lruaw (2026-09-11): implemented from scratch. GET /clusters/{name}/certificate-authorities/{id}, only ResourceNotFoundException/ServerException/ServiceUnavailableException declared. Returns the full types.CertificateAuthority shape (data/validity/rollbackAvailable/activatedAt/activatedBy in addition to the summary fields) -- verified field-by-field against deserializers.go's awsRestjson1_deserializeDocumentCertificateAuthority. ScheduledEvents is emitted on a pending successor CA from the outgoing CA validity (first = 6 months, final = 45 days before NotAfter, per the certificate-authority-rotation user guide); rollbackAvailable ends at the final auto-activation."}
  ListCertificateAuthorities: {wire: fixed, errors: fixed, state: fixed, persist: fixed, note: "gopherstack-lruaw (2026-09-11): implemented from scratch. GET /clusters/{name}/certificate-authorities, maxResults/nextToken query-param pagination via pkgs/page, matching every other GET-based List op in this service. Returns types.CertificateAuthoritySummary entries (verified against deserializers.go's awsRestjson1_deserializeDocumentCertificateAuthoritySummary), sorted by ID for deterministic responses."}
gaps: []
items_still_open: []
structural_gaps:
  - "EksAnywhereSubscription.LicenseArns/Licenses (2026-10-07): issued by AWS licensing for a real subscription purchase; no per-license record exists to derive."
  - "EKS docker engine (gopherstack-7neth): Fargate profiles stay metadata-only (no virtual-kubelet; pods never run on Fargate), and nodegroup instanceTypes/amiType/launchTemplate/diskSize/min-max autoscaling have no k3s meaning (nodes are k3s agent containers sized by desiredSize only). Add-ons other than coredns/vpc-cni/kube-proxy (aws-ebs-csi-driver, aws-efs-csi-driver, eks-pod-identity-agent, ...) install no workload and report ACTIVE on the timer; vpc-cni maps to k3s flannel and kube-proxy to the k3s-embedded proxy. The k3s server node stays visible and schedulable in `kubectl get nodes`. Access policies with no Kubernetes equivalent (AmazonEKSAutoNodePolicy, hybrid/node policies) create no binding, and AmazonEKSAdminViewPolicy is a get/list/watch */* ClusterRole approximation. Tokens signed with an access key unknown to IAM/STS are accepted as the account root (the emulator's own GetCallerIdentity behaviour) without a signature check, and the presigned STS host is never called."
  - "Insight/DescribeInsight content beyond the two derivable UPGRADE_READINESS checks, Nodegroup.Health.Issues and FargateProfile.Health.Issues, and DeleteCertificateAuthority's only-successor protection (EKS-appended successors come from EKS-driven rotation, never CUSTOMER-created) need a live API server or EKS-initiated events."
  - "UpdateClusterVersion Force and UpdateNodegroupVersion Force override readiness checks and Pod disruption budgets that only a live cluster has; RollbackConfig.TimeoutMinutes is validated (120-10080) but no rollback timer runs. kube-apiserver, kube-controller-manager, kube-scheduler, zonal-shift, scaling-tier, remote-network and outpost members are stored and echoed, not enforced by a control plane."
  - "CreateCluster.BootstrapSelfManagedAddons installs vpc-cni/coredns/kube-proxy as Kubernetes manifests, not EKS add-on resources, and types.Cluster does not echo the flag, so no client-observable state exists."
deferred:
  - "gopherstack-wf8f (2026-09-11) closeout of the prior pass's error-code-granularity item: ResourceLimitExceededException is now enforced (item 4) for every op that declares it and has a real, published AWS quota this backend can plausibly hit (CreateAccessEntry, CreateCapability, CreateCluster, CreateEksAnywhereSubscription, CreateFargateProfile, CreateNodegroup, CreatePodIdentityAssociation, RegisterCluster -- see limits.go). ClientException/ServerException/ServiceUnavailableException/ThrottlingException are declared by this SDK's deserializers.go on some ops but remain structurally unreachable from this backend: re-ran cmd/errtargetaudit -dir eks this pass (0 class-A findings, matching the 2026-08-31 eks-is-clean sweep) and found no new reachable case for any of them -- ClientException/ServerException model IAM-permission-denial and server-side-fault conditions this backend has no authorization-denial or fault-injection mechanism for; ServiceUnavailableException/ThrottlingException model transient infrastructure conditions an in-memory backend structurally cannot produce. Consistent with every other gopherstack service's treatment of these codes, not unique to eks"
leaks: {status: clean, note: "worker.Group timers (cluster/nodegroup/fargate/addon CREATING->ACTIVE transitions, plus gopherstack-lruaw's new certificate authority distribution/activation transitions) stopped via Handler.Shutdown->Backend.Close->work.Stop(); tags.Tags Prometheus-label objects closed on Delete/Reset for every resource type including Capability (closeIDPAndSubscriptionTagsLocked and DeleteCluster's cascade). CertificateAuthority carries no tags.Tags (real types.CertificateAuthority/CertificateAuthoritySummary have no tags member), so Reset/Delete need no new tag-closing code for it. No new goroutine/ticker primitive was introduced this pass -- scheduleCertificateAuthorityDistribution/scheduleCertificateAuthorityActivation reuse the existing b.work (*worker.Group), the same mechanism as every sibling CREATING->ACTIVE transition"}
---

## Notes

### 2026-10-03: optional real Kubernetes clusters (`--eks-engine docker`, gopherstack-7neth)

Default `stub` is unchanged. In `docker` mode CreateCluster starts one privileged
`rancher/k3s` container (tag mapped from `version`, 1.29-1.36; unmapped versions
are rejected, see 2026-10-29; `EKS_K3S_IMAGE` overrides) with the API port published on a
free host port, mirroring LocalStack's k3s-backed EKS
(docs.localstack.cloud/aws/services/eks/). CREATING becomes ACTIVE only once
`/cacerts` and an authenticated `/readyz` succeed, otherwise FAILED.
DescribeCluster then returns the real `endpoint` (`https://EKS_CLUSTER_HOST:port`) and
`certificateAuthority.data` (k3s server CA, base64 PEM).

Static-token auth: `EKS_CLUSTER_TOKEN` (default `gopherstack-eks-cluster-token`, same idea as
LocalStack's `K3D_CLUSTER_TOKEN`) is the k3s `token-auth-file` cluster-admin bearer and is also accepted
by the authenticating endpoint described below. The default token is publicly known, so ports bind
127.0.0.1 only. Setting `EKS_CLUSTER_HOST` to a non-loopback host binds all interfaces and REQUIRES
`EKS_CLUSTER_TOKEN`: with the default token the docker engine refuses to start and clusters stay
metadata-only (warning logged). The raw k3s port (published for readiness probing) also accepts the
static token and bypasses IAM; it is not advertised in DescribeCluster.

Container state is runtime-only: Restore relaunches EMPTY clusters (restored nodegroups and
engine-backed add-ons return to CREATING and re-earn ACTIVE); DeleteCluster/Reset/Restore/Close remove
the server and agent containers. No persistence version change (Cluster gained an additive `creatorArn`).

### 2026-10-18: IAM-token endpoint, nodegroup agents, add-on health, access-policy RBAC (gopherstack-49qct.2, gopherstack-7neth)

DescribeCluster's `endpoint` is now an in-process TLS proxy in front of k3s (leaf signed by the cluster CA that
`certificateAuthority.data` returns), so `aws eks update-kubeconfig` + kubectl + the Terraform kubernetes
provider work with `aws eks get-token`. Per request the proxy accepts: no credentials (forwarded as
system:anonymous, so /version and /healthz work), the static admin token, or a `k8s-aws-v1.` token.
A token is the base64url presigned `sts:GetCallerIdentity` URL; it is verified by re-presigning with the real
SigV4 signer (signed headers must be `host;x-k8s-aws-id`, `x-k8s-aws-id` must equal the cluster name,
`X-Amz-Expires` <= 60, age <= 15 min, <= 5 min future skew) against the secret of the access key as resolved by
the emulator's IAM/STS (`CredentialResolver`, wired by `wireEKSTokenAuth` in internal/app). A real
`aws eks get-token` token was verified against the verifier. The principal maps to a Kubernetes user:
access entries first (authMode API / API_AND_CONFIG_MAP), then the `kube-system/aws-auth` ConfigMap
mapRoles/mapUsers (CONFIG_MAP / API_AND_CONFIG_MAP, read from the live cluster, 2s cache); the cluster
creator (CreateCluster caller, root when the request carries no principal) gets `system:masters` when
bootstrapClusterCreatorAdminPermissions is true (now defaults to true when accessConfig omits it, as in AWS).
`{{SessionName}}`, `{{SessionNameRaw}}` and `{{AccessKeyID}}` are expanded in usernames. The proxy forwards
with the k3s admin credential plus `Impersonate-User/Group/Extra-*`, stripping any client-sent
Authorization or Impersonate-* headers. Unmapped principals get 401.

A per-cluster reconciler (kicked by every nodegroup/addon/access-entry mutation, plus a 5s resync) converges
the real cluster: access-policy associations become ClusterRoleBindings (cluster scope) or RoleBindings
(namespace scope) from the entry's synthetic group `gopherstack:eks:access:<id>` to cluster-admin / admin /
edit / view (AmazonEKS{ClusterAdmin,Admin,Edit,View}Policy) or a get/list/watch ClusterRole
(AmazonEKSAdminViewPolicy); stale labelled bindings are pruned. Nodegroups run `desiredSize` real k3s agent
containers (same image, joined with a per-cluster token to the server container IP found via exec) labelled
`eks.amazonaws.com/nodegroup`/`capacityType`, with user labels applied through the API and taints through
`--node-taint`/API patches; the nodegroup is ACTIVE when that many nodes are Ready, CREATE_FAILED after
10 minutes, and UpdateNodegroupConfig/DeleteNodegroup scale agents and delete Node objects. Agents were chosen
over server-node labels because they give real node counts, taints and scheduling. coredns (real deployment
availability), vpc-cni and kube-proxy (a Ready node) statuses follow measured health: CREATING -> ACTIVE,
ACTIVE <-> DEGRADED with a health issue, CREATE_FAILED after 10 minutes. On a host without docker.io access
(pause image pull fails) coredns therefore stays CREATING, not a fabricated ACTIVE. Proof:
`TestAuthenticateIAMToken`, `TestK8sIdentityMapping`, `TestK8sProxy`, `TestReconcile_*`,
`TestDockerCluster_IAMAuthNodegroupsRBAC` (real k3s: IAM token -> namespaces, view policy 200/403, creator
admin, agent nodegroup ACTIVE, deletion removes containers).

### 2026-09-30: items_still_open burn-down

Fixed: ClientRequestToken 24h expiry (expired records are ignored and purged on
store, bounded; `TestClientRequestToken_24hWindow`); Nodegroup
NodeRepairConfig/WarmPoolConfig stored and echoed with the documented
count/percentage exclusions (`TestNodegroup_NodeRepairAndWarmPoolConfig`);
UpdateAddon/UpdateCapability now store real Update records so ListUpdates
AddonName/CapabilityName filters and DescribeUpdate work
(`TestListUpdates_AddonAndCapabilityFilters`).

### 2026-09-19: route-audit not-found-code re-verification -- already correct

Re-derived every op's declared not-found code from deserializers.go: only
TagResource/UntagResource/ListTagsForResource model NotFoundException (handleTagError already emits it); all other 55 ops model ResourceNotFoundException (handleError already emits it). No mismatch found; added TestDescribeCluster_UnknownName_ResourceNotFoundException to error_sentinel_fixes_test.go to cover the untested representative of the larger family.

### 2026-09-19 (gopherstack-op3e census): "/tags/" prefix shadow (amplify) -- false positive

cmd/routecollisions flags amplify as an unguarded winner over eks's
"/tags/" claim; amplify actually scopes by ARN service segment. Confirmed
with a real eks SDK client through a shared registry
(tags_routing_cross_service_test.go): still gets eks's own
NotFoundException. No code change.

### 2026-09-18: enumcheck census

38 findings, 0 real, 38 false positives. All are the tool's ambiguous
same-wire-key ("status"/"type") ammunition across Addon/Cluster/Nodegroup/
FargateProfile/Capability/Update/UpdateParam/Cancellation/InsightsRefresh —
every emitted value is a verified member of the field's real governing
enum (e.g. `statusInProgress = "InProgress"` on `Update.Status` matches
`types.UpdateStatusInProgress`). Two notable false-positive shapes:
`AnywhereSubscription.Status = "ACTIVE"` matches `EksAnywhereSubscriptionStatus`
(types/enums.go:628), an enum the tool's candidate list omitted entirely;
`DescribeAddonConfiguration`'s `"type": "object"` is a JSON-schema literal
string, not an EKS enum at all.

### gopherstack-21my (2026-09-18): per-item field sweep

Swept all 19 List ops and 14 Describe ops' item shapes against
`aws-sdk-go-v2/service/eks@v1.98.0`'s `deserializers.go` (the wrapper-key
layer was already checked by an earlier pass). `cmd/overwidecandidates`
flagged `ListCapabilities`/`ListCertificateAuthorities`/`ListInsights`/
`ListPodIdentityAssociations` as narrow-Summary candidates -- all four
already had a dedicated, comment-verified `*ToJSON` narrowing function and
were clean.

Three real bugs found, all "required member left zero" (never wrong-key or
wrong-nesting):

- `EksAnywhereSubscription.Tags` (deserializers.go case `"tags"`) was tracked
  on the backend model from `CreateEksAnywhereSubscription` but
  `subscriptionToJSON` never emitted it on Create/Describe/List -- a real
  client's tags always decoded empty. Fixed.
- `Nodegroup.ModifiedAt` (case `"modifiedAt"`) had no backing Go field at
  all -- now set on create and advanced by `UpdateNodegroupConfig`/
  `UpdateNodegroupVersion`. `NodegroupUpdateConfig.UpdateStrategy` (case
  `"updateStrategy"`) was accepted by neither Create nor Update and never
  echoed -- now threaded through both.
- `AssociatedAccessPolicy.ModifiedAt` (case `"modifiedAt"`) had no backing
  field on `AccessPolicyAssociation` -- now set alongside `AssociatedAt` on
  first association and advanced (AssociatedAt preserved) on replacement.

Three genuinely unmodeled subsystems recorded in `items_still_open` rather
than fabricated: `Nodegroup.NodeRepairConfig`/`WarmPoolConfig` (full
lifecycle features), `EksAnywhereSubscription.LicenseArns`/`Licenses` (no
per-license record model), `Nodegroup`/`FargateProfile` `Health.Issues`
(no health-check engine).

New tests (real `aws-sdk-go-v2/service/eks` client, typed field
assertions): `TestNodegroup_ModifiedAtAndUpdateStrategy_RealClient`
(`nodegroup_update_config_test.go`), `TestEksAnywhereSubscription_Tags_RealClient`
(`subscription_tags_test.go`), `TestAssociatedAccessPolicy_ModifiedAt_RealClient`
(`access_policy_association_modified_at_test.go`). All three fields were
absent from their Go structs pre-fix (not just mis-keyed), so the tests
could not have compiled, let alone passed, against the prior code.

`Nodegroup` gained `ModifiedAt time.Time`; `NodegroupUpdateConfig` gained
`UpdateStrategy string`; `AccessPolicyAssociation` gained `ModifiedAt
time.Time`. All three additive, no `omitempty` needed elsewhere changed; no
snapshot version bump (old snapshots restore with a zero `ModifiedAt`/empty
`UpdateStrategy`, matching every other additive-field precedent in this
file). Three rows added to `pkgs/persistence/testdata/snapshot_inventory.json`'s
eks block in existing alphabetical order.

Gates: `go build ./...` (opensearch, owned by a concurrent pass, was
mid-edit and failing independently of this change); `go vet
./services/eks/...` clean; `go test -race -count=1 ./services/eks/...` ok;
`go test -count=1 ./pkgs/persistence/...` -- only reported violation is
`opensearch` (same concurrent pass); `golangci-lint run
--new-from-rev=HEAD ./services/eks/...` 0 issues (full-run: 1 pre-existing
`fieldalignment` finding in `clusters.go`, untouched by this pass); `go run
./cmd/parityfmtcheck -dir services` clean.

### gopherstack-lruaw (2026-09-11): implemented the 5 CertificateAuthority ops

Closes the gap gopherstack-wf8f disclosed: `ActivateCertificateAuthority`,
`CreateCertificateAuthority`, `DeleteCertificateAuthority`,
`DescribeCertificateAuthority`, `ListCertificateAuthorities` (EKS Hybrid
Nodes on-prem CA rotation support, new in `eks@v1.98.0`) were entirely
unimplemented and listed in `sdk_completeness_test.go`'s not-implemented
manifest. Every wire fact (paths/methods, request/response field names, and
each op's own error set) was re-derived directly from
`aws-sdk-go-v2/service/eks@v1.98.0`'s `api_op_*CertificateAuthorit*.go`,
`types/types.go`, `types/enums.go`, `validators.go`, `serializers.go`, and
`deserializers.go` -- not guessed. See the per-op `ops:` entries above for
file-level detail; summary of the notable findings:

- **No CSR/certificate-upload wire feature exists.** The task's working
  assumption going in was that `Activate` would take a client-signed
  certificate completing a CSR `Create` handed back. Reading the real SDK
  disproved this: `ActivateCertificateAuthorityInput` has exactly three
  members (`CertificateAuthorityId`, `ClusterName`, `ClientRequestToken`) --
  no certificate, no CSR. Real EKS generates and manages this CA's key
  material entirely server-side; the client only ever names an existing CA
  by ID. Building a CSR-verification flow would have been inventing a wire
  feature that does not exist. Instead, `CreateCertificateAuthority`
  generates a REAL self-signed ECDSA P-256 x509 CA certificate
  (`generateCertificateAuthorityCert`, `certificate_authorities.go`) for the
  `data` field -- a genuinely valid, parseable CA certificate, just not one a
  client ever supplies or verifies, matching the real op's actual contract.
- **`DeleteCertificateAuthority` is the only op in this entire service whose
  `ClientRequestToken` serializes as a query parameter, not a JSON body**
  (`serializers.go`'s `awsRestjson1_serializeOpHttpBindingsDeleteCertificateAuthorityInput`
  uses `encoder.SetQuery`, since `DELETE` carries no request document at
  all). `handleDeleteCertificateAuthority` reads it via `c.QueryParam`.
- **All three write ops' JSON bodies carry `clientRequestToken` as their
  ONLY member.** `Handler.withIdempotency`'s fingerprint hashes the request
  body after stripping `clientRequestToken` -- for every pre-existing op that
  uses it, the body has other real fields (e.g. `fargateProfileName`) that
  keep two different requests' fingerprints apart. Here the real body always
  canonicalizes to `{}` regardless of which cluster or certificate authority
  the URL actually names, so fingerprinting the real body verbatim would let
  a client that reused one token across two different clusters or CAs
  silently replay the FIRST call's response for a completely different
  request. Fixed by folding the route's own `clusterName`/`certificateAuthorityId`
  into a synthesized fingerprint payload
  (`certificateAuthorityIdempotencyFingerprintBody`,
  `handler_certificate_authorities.go`) for all three write ops -- a reused
  token against different identity now correctly gets the same
  "already used with different parameters" `InvalidParameterException` every
  other eks op's idempotency dedup already returns for a genuine parameter
  mismatch, instead of either a wrong silent replay or a silently-allowed
  fresh create. Proven by
  `TestCertificateAuthority_ClientRequestToken_Create_DifferentCluster_Rejected`
  and `TestCertificateAuthority_ClientRequestToken_Delete_DifferentID_Rejected`
  (`certificate_authorities_test.go`).
- **Structural rules taken directly from doc comments, not invented:** Create
  enforces the "at most two certificate authorities at a time" cap
  (`maxCertificateAuthoritiesPerCluster`) as `ResourceLimitExceededException`;
  Delete enforces "can't delete the certificate authority that's currently
  signing" as `ResourceInUseException`; Activate enforces "must already be
  present ... and fully distributed" as `InvalidParameterException`. The EKS
  Service Quotas page (WebFetch'd 2026-09-11) has no numbered entry for
  certificate authorities at all -- consistent with this being a fixed
  structural rule, not an AWS-adjustable quota, so it lives outside
  `limits.go`'s `resourceLimits`/`WithResourceLimits`, the same treatment
  `CreateCapability`'s one-per-type rule already gets.
- Persisted via a new `certificateAuthorities` `store.Table` +
  `byCluster` index (`store_setup.go`), composite-keyed like every other
  cluster-nested resource in this service. Purely additive to the registry:
  `eksSnapshotVersion` was NOT bumped (see `persistence.go`'s doc comment);
  `pkgs/persistence/testdata/snapshot_inventory.json`'s `eks` entry was
  regenerated via `go test ./pkgs/persistence/... -run TestSnapshotVersionGuard -update`
  and the diff is exactly the 12 new `CertificateAuthority.*` field lines,
  nothing else.
- Real-client lifecycle (create -> distribution COMPLETE -> activate ->
  ACTIVATING -> IN_USE -> outgoing CA retired to NOT_USED with
  `RollbackAvailable`), every declared error path, pagination, and both
  idempotency fixes above are covered by
  `certificate_authorities_test.go` against the real `aws-sdk-go-v2` eks
  client over `httptest`, following `wf8f_test.go`'s existing pattern.

**2026-08-13 (gopherstack-jqh2 pass 3):** re-extracted all 65 ops' real
method+path directly from `eks@v1.90.4` serializers.go and drove them
through `ExtractOperation` via the new `handler_sdk_route_table_test.go`
(`TestExtractOperation_SDKRouteTable`, one subtest per op, `t.Parallel()`).
All 65 resolved correctly, including the several same-path/different-method
collisions this service's routing depends on (`/clusters/{name}/updates`
GET/POST, `/clusters/{clusterName}/insights-refresh` GET/POST,
`/clusters/{clusterName}/{access-entries,capabilities,
pod-identity-associations,eks-anywhere-subscriptions}/{id}`
GET/DELETE/POST). No pre-existing table existed to check. This confirms the
extensive 2026-07-12/07-23 route-matcher fixes documented below held under
the strong per-op SDK diff method — no new routing bugs found. This test is
now the permanent regression guard for route-table drift.

Protocol: REST-JSON (restjson1). All wire-shape and route facts in this file were
verified directly against `aws-sdk-go-v2/service/eks@v1.89.0`'s `serializers.go`
(`httpbinding.SplitURI(...)` + `request.Method = "..."` per
`awsRestjson1_serializeOp<Op>.HandleSerialize`) and `deserializers.go`
(`awsRestjson1_deserializeOpDocument<Op>Output` field switch statements), not
against gopherstack's own output — per the parity-principles memory.

### This pass (2026-07-23): gaps/deferred closeout

Starting point was the prior route-matcher/wire-shape audit's 5 gaps + 2
deferred items. All 5 gaps and both deferred items were addressed:

1. **CancelUpdate** — implemented for real (route, backend state transition,
   `Cancellation` record, `InvalidRequestException` for non-cancellable
   updates). See the `CancelUpdate` ops entry above for the full writeup.
2. **Pagination** — every List op that supports `maxResults`/`nextToken` in
   the real API (all of them except the genuinely-unpaginated
   `ListTagsForResource`) now does, via a shared `eksPaginationParams`/
   `eksPageResponse` helper pair in `helpers.go` built on `pkgs/page`.
   `ListInsights` is POST-only or so its pagination params come from the JSON
   body, not query params — handled as a special case.
3. **CreateEksAnywhereSubscription 'term'** — now required and validated
   (`unit` must be `MONTHS`, `duration` must be 12 or 36); the subscription
   record also now models `autoRenew`/`effectiveDate`/`expirationDate`, none
   of which existed before.
4. **Capability Configuration/Health/ModifiedAt/ClientRequestToken** —
   `ModifiedAt` and `Health` (always an empty-issues object, since this
   backend never generates real capability health problems) are now modeled
   and set on create/update. `Configuration` is modeled as an untyped
   passthrough map (see gaps: no per-type schema). `ClientRequestToken` is
   accepted on the wire but not used for idempotency (see gaps).
5. **Insight fabricated content** — left as-is; this is an inherent emulator
   limitation (there is no real EKS control plane to analyze), not something
   fixable by more wire-shape work. Documented as a permanent gap rather than
   silently dropped.

Deferred item 1 (full field-by-field audit of AccessEntry/FargateProfile/
PodIdentityAssociation/IdentityProviderConfig) turned up real wire bugs, not
just missing-but-harmless fields:

- **AccessEntry**: `ModifiedAt` was completely absent (real
  `types.AccessEntry.ModifiedAt`).
- **FargateProfile**: `Health` was completely absent from the wire response
  (real `types.FargateProfile.Health`), not merely unmodeled internally.
- **PodIdentityAssociation**: `ModifiedAt`/`ExternalId`/`Policy`/
  `DisableSessionTags` were absent. More importantly, **ListPodIdentityAssociations
  was emitting the wrong shape entirely** — the full `PodIdentityAssociation`
  object (including `roleArn`/`createdAt`/`tags`) instead of the real API's
  `PodIdentityAssociationSummary`, which deliberately omits those fields.
- **IdentityProviderConfig**: **DescribeIdentityProviderConfig's response
  shape was wrong** — gopherstack returned a flat
  `{clusterName,name,type,status,oidc,createdAt}` object; the real API nests
  everything under `{identityProviderConfig: {oidc: {...}}}` with
  `identityProviderConfigName`/`identityProviderConfigArn`/`clientId`/
  `issuerUrl`/`usernameClaim`/`usernamePrefix`/`groupsClaim`/`groupsPrefix`/
  `requiredClaims`/`tags`/`status` fields inside the `oidc` object. None of
  gopherstack's flat top-level keys matched what a real SDK client expects to
  unmarshal.
- **ListAccessPolicies** (found incidentally while touching this area): each
  entry's ARN field was keyed `"policyArn"`; the real
  `types.AccessPolicy` wire key is `"arn"` (`"policyArn"` is correct for the
  *different* `AssociatedAccessPolicy` type used by
  `ListAssociatedAccessPolicies`, which was already correct).
- **ListCapabilities** (found incidentally): was returning bare capability-name
  strings; the real API returns `CapabilitySummary` objects.

Deferred item 2 (error-code granularity) got a narrow, real fix: `CancelUpdate`
on a non-cancellable update now returns `InvalidRequestException` (new
`ErrInvalidRequest` sentinel, `awserr.ErrConflict`-backed) rather than a
generic `InvalidParameterValueException` or silently succeeding — this
matches the real API's documented "cancellation is only performed if the
update can be cancelled" behavior. Broader error-code coverage
(`ClientException`, `ResourceLimitExceededException`, `ServerException`)
remains deferred; see `deferred:` above.

### Route-matcher bug class (prior pass, 2026-07-12)

This service had a large number of the "whole family unroutable by a real SDK
client" bug class the audit brief called out (the same class that hit
services/backup). Two flavors:

1. **Wrong path.** `pathSubscriptions` was `/subscriptions` (real:
   `/eks-anywhere-subscriptions`), `pathAddonVersions` was `/addon-versions`
   (real: `/addons/supported-versions`), `pathAddonConfiguration` was
   `/addon-configuration` (real: `/addons/configuration-schemas`),
   `RegisterCluster`/`DeregisterCluster` were nested under
   `/clusters/{name}/register` / `/deregister` (real: global
   `/cluster-registrations` POST, `/cluster-registrations/{name}` DELETE — no
   cluster-scoping in the real API since the cluster doesn't exist in EKS yet
   when you register it), `UpdateClusterConfig` was a bare-path PUT on
   `/clusters/{name}` (real: POST `/clusters/{name}/update-config`),
   `UpdateClusterVersion` was posted to a fictional `/update-version` segment
   (real: POST `/clusters/{name}/updates`, the same path `ListUpdates` GETs),
   `UpdateNodegroupConfig`/`UpdateAddon` were missing their real
   `/update-config` / `/update` path suffixes entirely, and `Capability` was a
   fabricated **global** (non-cluster-scoped) resource at `/capabilities` when
   the real API is cluster-scoped at `/clusters/{clusterName}/capabilities`.
   Every one of these was **completely unreachable** by a real
   `aws-sdk-go-v2` client — the SDK would send requests to paths gopherstack's
   `RouteMatcher`/`parseEKSPath` never recognized.

2. **Wrong method.** Every `Update*` op whose real path is shared with its
   sibling `Describe`/`Delete` op (`UpdateAccessEntry`,
   `UpdateEksAnywhereSubscription`, `UpdatePodIdentityAssociation`,
   `UpdateCapability`) is **POST** in the real API, not PUT — gopherstack had
   routed all four as PUT. `ListInsights` is **POST** (it carries an optional
   filter body), not GET — gopherstack required GET.

`StartInsightsRefresh`/`DescribeInsightsRefresh` additionally had a wrong
*shape*: real EKS insights-refresh is a cluster-level singleton (no
per-refresh id at all, `/clusters/{name}/insights-refresh`) with response
fields (`message`, `status`, `startedAt`, `endedAt`) directly at the response
root; gopherstack invented a nested `insights/{id}/refresh[/{refreshId}]`
resource and wrapped the response in a nonexistent `insightsRefresh` envelope
key.

### Traps for the next auditor

- `DescribeIdentityProviderConfig`'s route match is intentionally loose (any
  POST to the 3rd path segment after `identity-provider-configs`, not just
  literal `describe`) — this is over-permissive but harmless since no other
  real op uses that path shape; don't "fix" it without checking test coverage
  first.
- `RegisterCluster`'s cluster name comes from the **request body**, never the
  URL — the handler already read `in.Name` from the body even before this
  pass's fix; only the route *path* was wrong (pointed at a
  `/clusters/{name}/register` shape that made the URL-derived name irrelevant
  anyway).
- `ListAccessPolicies`, `DescribeAddonVersions`, `DescribeAddonConfiguration`,
  `DescribeClusterVersions` are genuinely **global, static** endpoints (no
  `clusterName` in the path) — don't try to cluster-scope them.
- Timestamps are epoch-seconds JSON numbers everywhere (`createdAt`,
  `startedAt`, `endedAt`, etc.) via `.Unix()`, matching the SDK's
  `smithytime.ParseEpochSeconds` deserializers — already correct throughout,
  not something this pass needed to touch.
- `CancelUpdate`'s success path (VersionRollback + InProgress) cannot be
  reached through any other public op in this SDK version — AWS generates
  VersionRollback updates internally when a node rollback is triggered on an
  Auto Mode cluster, not via a documented Create/StartRollback op. Tests seed
  it directly via `Handler.Backend.StoreUpdate`.
- `page.New`'s `nextToken` is the empty string (omitted from the JSON
  response body via `eksPageResponse`) once a List's results are exhausted —
  don't expect a literal `null` in the map like the real SDK's Go struct
  (`*string` marshals to `null`); gopherstack's map-based JSON just omits the
  key, which decodes identically on the client side (`NextToken` stays nil).

## gopherstack-muzq (2026-08-21): resources stuck in a transitional status forever

Continues gopherstack-oc9v/gopherstack-muzq's cross-service sweep for resources
stamped with a transitional status at construction that nothing in the backend
ever advances -- a client polling for readiness never exits its loop, even
though the emulator answers 200 with a well-formed body every time.

**Two confirmed instances in this service, both fixed:**

- `AssociateIdentityProviderConfig` stamped `IdentityProviderConfig.Status` as
  `CREATING` and nothing else in the backend ever wrote to that field --
  `clusters.go`/`addons.go`/`node_groups.go`'s sibling `CREATING`→`ACTIVE`
  transitions (via `b.work.After` + a `*TransitionDelay` constant) are the
  correct pattern in this exact service; `identity_providers.go` alone never
  had one. Fixed by adding `identityProviderTransitionDelay` and scheduling the
  transition the same way, right after `Put`. The existing
  `TestIDPConfigCreatesAsCreating` asserted `CREATING` immediately after
  associate -- true, but it never checked the status ever changed -- and was
  strengthened with a `require.Eventually` block confirming `ACTIVE`.
- `UpdateClusterConfig`/`UpdateClusterVersion`/`UpdateNodegroupVersion`, plus
  the node-group-config handler's inline `Update` construction, all stamped
  the returned `Update.Status` as `InProgress` and nothing ever advanced it --
  the only other writer of an `Update`'s `Status` is `CancelUpdate`, which only
  handles `VersionRollback`-type updates and only transitions to `Cancelled`.
  A real client's `DescribeUpdate` waiter (the standard EKS "did my update
  finish" poll) never saw a terminal status. Fixed via a new
  `scheduleUpdateTransition` helper (mirroring `scheduleClusterActivation`)
  called from all four sites, advancing `InProgress`→`Successful`.
  `TestDescribeUpdate_Status_Successful` is a striking case of this bug class:
  the test is *named* after the terminal state but its body asserted
  `InProgress` and stopped there. Also strengthened:
  `TestUpdateClusterConfig_Status_InProgress`,
  `TestUpdateNodegroupVersion_Status_InProgress`; added
  `TestNodegroup_UpdateConfig_UpdateRecordReachesSuccessful` for the handler
  path, which had no status test at all.

Both fixes reuse `b.work` (`*worker.Group`, already present on
`InMemoryBackend` and used by every sibling `*TransitionDelay` mechanism in
this service) -- no new async infrastructure was introduced.

Cleared (real advancing path found, not a bug): `CreateCluster`/`CreateAddon`/
`CreateFargateProfile`/`CreateNodegroup` all correctly schedule their own
`CREATING`→`ACTIVE` transitions already. `UpdateClusterVpcEndpoint` sets
`Successful` synchronously at creation (no async work exists for a pure
config-flag flip) -- correct as-is, not a bug.

Verified by hand-revert: each fix's file was reverted to its pre-fix `git
show HEAD:<path>` content, the corresponding test failed with the predicted
symptom (`Condition never satisfied` -- the status stayed transitional), then
was restored and confirmed `md5sum`-identical to the fixed version.

### 2026-08-22 (gopherstack-i8lo): missing required-member validation

`AssociateIdentityProviderConfig`'s `oidc.identityProviderConfigName` is
marked `// This member is required.` on `OidcIdentityProviderConfigRequest`
(`aws-sdk-go-v2/service/eks@v1.90.4` `types/types.go:2120`, alongside
`ClientId:2115` and `IssuerUrl:2132`, also both required). The handler
(`handler_identity_providers.go`) already rejected a missing `clientId`/
`issuerUrl`, but a missing `identityProviderConfigName` silently defaulted to
`clientId` instead of being rejected -- so a request omitting a required
member was accepted and produced a config keyed under a name the caller never
supplied, something real AWS's `validateOpAssociateIdentityProviderConfigInput`
(`validators.go`) would reject before the request ever reaches the service.

Fixed by adding the same `== ""` rejection used for the other two required
fields, and removing the `clientId`-fallback default.

The existing `TestEKS_AssociateIdentityProviderConfig/associate_idp_config_success`
fixture (`identity_providers_test.go`) supplied only `issuerUrl`/`clientId`
and omitted `identityProviderConfigName` while asserting `200 OK` -- exactly
the fixture-ratifies-the-defect pattern this campaign keeps finding. Fixed to
include the name, and a new `associate_idp_config_missing_config_name`
subtest (expecting `400`) was added alongside it; `cluster_not_found` and
`duplicate` subtests, which also omitted the name, were updated to supply
one so they still test what their names say. `TestParseAssocPaths`
(`handler_test.go`) sent `"configName"` (a field the handler never decodes --
the real key is `identityProviderConfigName`), which also silently relied on
the same fallback; corrected to the real field name.

Confirmed via hand-revert: reverting `handler_identity_providers.go` to
`git show HEAD:services/eks/handler_identity_providers.go` made the new
`missing_config_name` subtest fail (`expected: 400, actual: 200`); restored
and `md5sum`-verified identical to the fix.

## Map-walk pagination sweep (2026-08-30, fix/wrapper-key-sweep-rds-cloudwatch-sqs-sns)

Audited every `sort.Slice` call and every `pkgs/page.New` call site (the
handler-level offset-index pager `eksPaginationParams`/`eksPageResponse`
feed) in `services/eks` for the "sort on a tie-prone field over
`store.Table.All()` (a map walk, unstable between calls), no unique
tiebreak" bug class. Discriminator: `.All()` is the bug source;
`store.Index.Get(clusterName)` (used by every cluster-scoped List* in this
service) is insertion-ordered and stable across calls, so a tie-prone sort
over it is provably harmless.

**Structurally almost entirely clean**: of 13 `page.New` call sites
(fargate profiles, access entries, access policies, associated access
policies, identity provider configs, addons, insights, clusters, pod
identity associations, capabilities, updates, node groups, subscriptions),
12 read from a `store.Index.Get(clusterName)` lookup (stable, matches the
discriminator), a `store.Table.Snapshot()` (`ListClusters` — deterministic
key-sorted, not `.All()`), a raw per-key slice lookup (associated access
policies), or a fully hardcoded static/derived list (`ListAccessPolicies`,
`ListInsights` — no backing store at all). None of these sort on a
non-unique key over an unstable source.

**One bug found and fixed**: `ListEksAnywhereSubscriptions`
(subscriptions.go) is the *only* eks List op that reads
`b.subscriptions.All()` (a genuine `store.Table` map walk) rather than an
index — subscriptions have no cluster to scope an index by. It sorted by
`Name` alone; `CreateEksAnywhereSubscription` never checks Name for
uniqueness (unlike real AWS, which does — a separate, pre-existing parity
gap not fixed here, out of scope), so two subscriptions can legitimately
share a Name. Proven via a new `AddSubscriptionInternal`-seeded test
(`subscriptions_test.go`) constructing 12 same-named subscriptions and
walking pages of 5 through the real HTTP handler 30x; failed on iteration 0
against unmodified code (7 of 12 survived one walk). Fixed: added `ID` (the
table's own key, `uuid`-derived, always unique) as the tiebreak.

Gates: `go build ./services/eks/...`, `go vet ./services/eks/...`,
`go test -race -count=1 ./services/eks/...` (pass), `golangci-lint run
./services/eks/...` (0 issues).

## 2026-08-30 enumcheck typed-response-struct extension: 34 findings, all false positives

`cmd/enumcheck` was extended to see an enum value carried on a named
response struct's own composite literal, not only a `map[string]any` entry.
Run against `services/eks`, it surfaced 34 needs-review findings, all under
one wire key ("status" or "type") that is genuinely ambiguous SDK-wide —
shared by 11 (status) or 5 (type) unrelated real enums in
`eks@v1.90.4/types/enums.go`. Hand-checked every distinct value against the
enum its owning field's name actually indicates (`Cluster.Status` →
`ClusterStatus`, `Addon.Status` → `AddonStatus`, `Update.Status`/`.Type` →
`UpdateStatus`/`UpdateType`, `InsightsRefresh.Status` →
`InsightsRefreshStatus`, `AnywhereSubscription.Status` →
`EksAnywhereSubscriptionStatus`, etc.): every value is a real, legal member
of its true single candidate (e.g. `"InProgress"` = `UpdateStatusInProgress`,
`"AddonUpdate"` = `UpdateTypeAddonUpdate`, `"COMPLETED"` =
`InsightsRefreshStatusCompleted`) — it only fails the ambiguous-key tier's
"legal in every candidate" check because the other ~10 unrelated enums
sharing the wire key don't declare that member. No bug found; nothing
changed in this service.

## 2026-08-31 cmd/errtargetaudit sweep: 49 findings, all false positives (tool mechanism identified)

`go run ./cmd/errtargetaudit -dir eks` (65/65 operations resolved, no
coverage warning) reported 49 class-A findings — 48 operations "sending"
`NotFoundException`, one (`TagResource`) "sending" `InvalidParameterException`
— against real ground truth confirmed per-op in
`aws-sdk-go-v2/service/eks@v1.90.4/deserializers.go`
(`awsRestjson1_deserializeOpError<Op>` shape): every one of the 48 does
legitimately declare `ResourceNotFoundException`, not `NotFoundException`
(only `ListTagsForResource`/`TagResource`/`UntagResource` — the older tagging
API family — genuinely declare `NotFoundException`); `TagResource` genuinely
declares no `InvalidParameterException` (only `BadRequestException`/
`NotFoundException`).

**Traced to the actual runtime behavior first, not just the tool's static
resolution.** `handler.go`'s central `handleError` maps
`errors.Is(err, ErrNotFound)` → `"ResourceNotFoundException"` for every
non-tag operation — correct. `handler_tags.go`'s separate `handleTagError`
maps the *same* `ErrNotFound` identifier → `"NotFoundException"` for
`TagResource`/`UntagResource`/`ListTagsForResource` only — also correct,
with its own dated comment explaining why (the tagging API's deserializer
models a different exception family). Both are genuinely correct at their
own call sites; a real client hitting any of the 48 flagged operations
receives `ResourceNotFoundException`, matching what that operation declares.

**Root cause of the false positives: the tool's `sentinelCodes` builds one
flat map keyed by sentinel *identifier name* across the whole package**
(`cmd/errtargetaudit/classifiers.go`'s `sentinelCodes`/`addSwitchSentinelCodes`).
Both `handleError` and `handleTagError` contain an
`errors.Is(err, ErrNotFound)` branch; since both use the identifier
`ErrNotFound`, the second file scanned overwrote the first's entry for the
whole package, so every one of the 48 non-tag call sites got attributed the
*tag* mapper's code. The `TagResource` finding is the mirror case: the
`constructorCode` classifier resolved `validateTagMap`'s `return
ErrValidation` to the *service-wide* `ErrValidation`→`InvalidParameterException`
entry (correct for the resource-family ops that legitimately use it), but at
`TagResource`'s actual call site (`handler_tags.go`'s
`handleTagResource`) `validateTagMap`'s error is never dispatched through
`errors.Is`/`handleError` at all — it's caught by a bare `!= nil` check and
answered with a hardcoded `"BadRequestException"` literal, so
`ErrValidation`'s mapped code is unreachable from this operation regardless
of what the sentinel resolves to.

This is a **new, more precise instance** of the shared-mapper/unreachable-
branch false-positive shape from the prior calibration pass (`gopherstack-uox6`'s
CLASS-A ERROR SWEEP 4): not one mapper with an unreachable branch, but *two
separate mapper functions* colliding on the same sentinel identifier, where
the tool has no way to know which mapper a given operation's dispatch chain
actually reaches. Filed as a P2 tool-precision issue rather than acted on
further here (this pass's scope is the three named services, not the tool).

**Verdict: eks is clean.** No source changes. All 49 findings verified false
via the mechanism above, not dismissed by pattern alone — re-running the
tool post-investigation (no code changed) reproduces the identical 49,
confirming the tool's static resolution, not eks's runtime behavior, is the
source.

No web pages fetched this pass — everything came from the pinned SDK module
cache.

Gates: no source changes to eks; `go build ./services/eks/...`, `go vet
./services/eks/...`, `go test -race -count=1 ./services/eks/...`,
`golangci-lint run ./services/eks/...` all re-confirmed clean (unchanged from
before this pass).

## 2026-09-07 (gopherstack-tu95): UpdateAddon.PodIdentityAssociations tri-state was unimplemented

`UpdateAddonInput.PodIdentityAssociations` (aws-sdk-go-v2/service/eks@v1.90.4
`api_op_UpdateAddon.go`) is documented tri-state: "If this value is left
blank, no change. If an empty array is provided, existing associations owned
by the add-on are deleted." `updateAddonBody` in `handler_addons.go` never
declared the field at all, so it was silently dropped on every request
regardless of value. `types.Addon.PodIdentityAssociations []string` (the
association IDs owned by the add-on) was also never surfaced by `Addon` or
`addonToJSON`, so even a correct delete could not have been observed via
DescribeAddon.

Fixed both. `updateAddonBody.PodIdentityAssociations` is now
`[]addonPodIdentityAssociationBody` (roleArn/serviceAccount, matching
`types.AddonPodIdentityAssociations` -- no namespace member); its absent-vs-
`[]`-vs-populated tri-state is read directly off Go's `encoding/json`
nil-vs-non-nil-slice unmarshal behavior (a `[]T` field is left nil when its
JSON key is absent, and set to a non-nil, possibly-empty slice when the key
is present), the same idiom already used by
`services/backup/handler_frameworks.go`'s `UpdateFramework`/
`FrameworkControls`. The handler converts a non-nil `[]addonPodIdentityAssociationBody`
into `*[]PodIdentityAssociationSpec` (nil pointer = no change) and passes it
to `Backend.UpdateAddon`, which -- when non-nil -- deletes every
`PodIdentityAssociation` with `OwnerARN == addon.ARN` and creates one per
spec, recording the resulting association IDs on `addon.PodIdentityAssociations`.
`addonToJSON` now always emits `podIdentityAssociations` (empty array when
nil) so DescribeAddon can observe the result.

Addon-owned associations always land in the `kube-system` namespace
(`addonPodIdentityNamespace` const): this backend does not track a per-addon
`NamespaceConfig` override (CreateAddon's `NamespaceConfig` was wired later, see 2026-09-07 below), so there is no per-addon
namespace to use instead. `CreateAddon`'s `PodIdentityAssociations`
was wired later (`TestAddon_CreateAddon_PodIdentityAssociations_Populated`).

Regression tests (`addon_pod_identity_test.go`), all HTTP-handler-driven,
each proven failing against unmodified code before this fix (reverted the
three production files, ran, confirmed 4 failures, restored):
- `TestAddon_UpdateAddon_PodIdentityAssociations_AbsentLeavesUnchanged`
- `TestAddon_UpdateAddon_PodIdentityAssociations_EmptyDeletesOnlyThisAddon`
  (creates associations on two addons, deletes one via `[]`, asserts the
  other addon's associations survive unchanged and ListPodIdentityAssociations
  returns exactly the survivor)
- `TestAddon_UpdateAddon_PodIdentityAssociations_PopulatedReplaces`
- `TestAddon_UpdateAddon_PodIdentityAssociations_RejectsMissingFields`
  (a populated entry missing roleArn/serviceAccount is rejected
  InvalidParameterException, no partial associations created)

`Addon` gained the `PodIdentityAssociations []string` field; the
`pkgs/persistence` snapshot-version guard confirms this is additive-only
(every existing field unchanged) and needs no `eksSnapshotVersion` bump --
only its golden `testdata/snapshot_inventory.json` fixture needs a
`-update` refresh, deliberately left for a separate pass.

## 2026-09-07 (gopherstack-bs4t, gopherstack-wmuv): CreateAddon dropped PodIdentityAssociations; DeleteAddon leaked its owned associations

Two follow-ups from gopherstack-tu95's UpdateAddon fix above, both in
`services/eks/addons.go`.

**gopherstack-bs4t.** `CreateAddonInput.PodIdentityAssociations`
(`api_op_CreateAddon.go`) is documented as a plain create-time list: "An
array of EKS Pod Identity associations to be created. Each association maps
a Kubernetes service account to an IAM role." -- no tri-state wording at
all, unlike `UpdateAddonInput`'s field. `createAddonBody` in
`handler_addons.go` never declared the field, so create-time associations
were silently dropped. Fixed: `createAddonBody` now carries
`PodIdentityAssociations []addonPodIdentityAssociationBody` (the same body
type `updateAddonBody` already used), converted to `[]PodIdentityAssociationSpec`
and passed as a new trailing parameter to `Backend.CreateAddon`, which
validates it (`validatePodIdentityAssociationSpecs`, extracted from
`UpdateAddon`'s inline check and now shared by both) and reuses
`replaceAddonPodIdentityAssociationsLocked` to create one association per
spec (its delete-owned-first step is a no-op on a brand-new addon).

**gopherstack-wmuv.** `DeleteAddonInput.Preserve`'s doc comment: "Specifying
this option preserves the add-on software on your cluster but Amazon EKS
stops managing any settings for the add-on. If an IAM account is associated
with the add-on, it isn't removed." The `DeleteAddon` op doc comment itself
says nothing about pod identity associations; `Preserve`'s doc is the only
evidence, and its wording only makes sense if the default (`preserve=false`)
path *does* remove the associated IAM account -- confirming wmuv's claim
by negative implication. `DeleteAddon` never read a `preserve` flag at all
and never touched `PodIdentityAssociation`, so owned associations survived
their deleted owner and leaked a `tags.Tags` Prometheus-label handle. Fixed:
`DeleteAddonInput`'s `preserve` query parameter (serializers.go's
`awsRestjson1_serializeOpHttpBindingsDeleteAddonInput` -- `encoder.SetQuery("preserve")`,
only emitted when true) is now read in `handleDeleteAddon` via
`strconv.ParseBool` and passed to `Backend.DeleteAddon`, which -- unless
`preserve` is set -- calls `replaceAddonPodIdentityAssociationsLocked` with
a nil spec list to delete every association owned by the add-on (`OwnerARN
== addon.ARN`) before removing it, reusing the exact same helper as
gopherstack-tu95 and gopherstack-bs4t rather than a third parallel
implementation.

Both `CreateAddon` errors that podIdentityAssociations validation feeds
(missing `roleArn`/`serviceAccount`) confirmed declared for `CreateAddon` in
`deserializeOpErrorCreateAddon` (`InvalidParameterException`, already the
shared `ErrValidation` sentinel).

Regression tests (`addon_pod_identity_test.go`), all HTTP-handler-driven:
- `TestAddon_CreateAddon_PodIdentityAssociations_Populated` (create with two
  associations, asserts DescribeAddon reports exactly those two, each
  association's roleArn/serviceAccount and ownerArn verified via
  DescribePodIdentityAssociation/ListPodIdentityAssociations) -- fails
  against unmodified code (0 associations instead of 2)
- `TestAddon_CreateAddon_PodIdentityAssociations_Absent` (create without the
  field, asserts `[]`)
- `TestAddon_CreateAddon_PodIdentityAssociations_RejectsMissingFields`
  (a populated entry missing serviceAccount is rejected
  InvalidParameterException and leaves no partially created addon) -- fails
  against unmodified code (200 instead of 400, addon exists)
- `TestAddon_DeleteAddon_CleansUpOwnedPodIdentityAssociations` (creates a
  second addon with its own association, deletes the first, asserts via
  ListPodIdentityAssociations that only the second addon's association
  survives) -- fails against unmodified code (3 survivors instead of 1)
- `TestAddon_DeleteAddon_Preserve_KeepsOwnedPodIdentityAssociations`
  (deletes with `?preserve=true`, asserts both associations still present)

`Addon`/`PodIdentityAssociationSpec` gained no new fields (bs4t/wmuv reuse
the `PodIdentityAssociations []string` field gopherstack-tu95 already added
to `Addon`); the `pkgs/persistence` snapshot-version guard was re-run
read-only and reports no drift.

Gates: `go build ./...`, `go vet ./services/eks/...`,
`go test -race -count=1 ./services/eks/...`, and
`golangci-lint run services/eks/...` all clean.

## 2026-09-07 (gopherstack-gala): CreateAddonInput.NamespaceConfig was unwired; addon-owned pod identity always landed in kube-system

Follow-up from gopherstack-tu95's "see open item below" note above.
`CreateAddonInput.NamespaceConfig *types.AddonNamespaceConfigRequest`
(`api_op_CreateAddon.go`): "The namespace configuration for the addon. If
specified, this will override the default namespace for the addon." --
confirmed a real, create-only field: `UpdateAddonInput` (`api_op_UpdateAddon.go`)
has no such member, so a real client cannot change an add-on's namespace
after creation. `Addon.NamespaceConfig *types.AddonNamespaceConfigResponse`
(`types.go:141`) echoes it back; both are `{"namespace": string}` on the wire
(`serializers.go` `awsRestjson1_serializeDocumentAddonNamespaceConfigRequest`,
`deserializers.go` `awsRestjson1_deserializeDocumentAddonNamespaceConfigResponse`,
confirmed against `request_snapshot_test.go`/`response_snapshot_test.go`).
`AddonInfo.DefaultNamespace` (`types.go:207`, on `DescribeAddonVersions`'
output) documents that the *default* namespace is genuinely per-addon ("if no
custom namespace is specified"), not uniformly `kube-system` -- `kube-system`
is simply the correct default for the AWS-managed add-ons this backend's
`DescribeAddonVersions` enumerates (vpc-cni, coredns, kube-proxy,
aws-ebs-csi-driver, aws-efs-csi-driver all install there in real EKS).

`createAddonBody` never declared `NamespaceConfig`, so it was silently
dropped, `Addon` never carried a namespace, and
`replaceAddonPodIdentityAssociationsLocked` (`addons.go`) always used the
`addonPodIdentityNamespace` constant. Fixed: `Addon` gained `Namespace
string` (`models.go`); `CreateAddon` takes it as a new parameter and stores
it; `createAddonBody` gained `NamespaceConfig *addonNamespaceConfigBody`;
`addonToJSON` emits `namespaceConfig: {namespace: ...}` when set;
`replaceAddonPodIdentityAssociationsLocked` now uses `addon.Namespace` when
non-empty, falling back to `addonPodIdentityNamespace` otherwise --
preserving the `kube-system` default gopherstack-tu95 chose. `UpdateAddonInput`
correctly has no `NamespaceConfig`, so `updateAddonBody` was deliberately left
without one: an inbound `namespaceConfig` key on an update body is silently
ignored by `encoding/json`, matching the real API's immutability.

Pod identity association resolution is affected (which namespace an
addon-owned association is installed into), not authorization/policy
resolution itself -- no IAM/trust-policy semantics changed.

Regression tests (`addon_namespace_test.go`), each proven failing against
unmodified code (captured before the fix):
- `TestAddon_NamespaceConfig_RoundTrip` (real `ekssdk.Client`
  CreateAddon+DescribeAddon) -- failed: `NamespaceConfig` nil on readback
  (`Expected value not to be nil`)
- `TestAddon_NamespaceConfig_PodIdentityAssociationUsesCustomNamespace` --
  failed: association namespace was `"kube-system"`, wanted `"efs-csi"`
- `TestAddon_NamespaceConfig_ImmutableOnUpdate` -- failed: `addon` had no
  `"namespaceConfig"` key at all yet (`NamespaceConfig` wasn't wired on
  create either)
- `TestAddon_NamespaceConfig_Absent_OmitsNamespaceConfig` and
  `TestAddon_NamespaceConfig_Absent_PodIdentityAssociationDefaultsToKubeSystem`
  passed unmodified (locking in the preserved default, not new behavior)
- `TestAddon_NamespaceConfig_PersistenceRoundTrip` (new, passes against the
  fix; see below)

`Addon` gained the `Namespace string` field: additive-only (every existing
field unchanged), snapshotted generically as plain JSON by
`pkgs/store/registry.go`'s `Registry.SnapshotAll`/`RestoreAll`, so no
`eksSnapshotVersion` bump. As with gopherstack-tu95's `PodIdentityAssociations`
addition, only the shared `pkgs/persistence/testdata/snapshot_inventory.json`
golden fixture needs a `-update` refresh (`go test ./pkgs/persistence/...
-run TestSnapshotVersionGuard -update`); left for a separate pass since that
file is outside `services/eks/` and also carries an unrelated pre-existing
`codedeploy` drift on this branch not caused by this change.

Gates: `go vet ./services/eks/...`, `go test -race ./services/eks/...`, and
`golangci-lint run ./services/eks/...` all clean.

## 2026-09-08 (gopherstack-7opw follow-up): the call-site mapping at handler_updates.go:164 is deliberately unpinned

`handleUpdateClusterConfig`'s error-mapping of `applyVpcEndpointUpdate`'s
return value (`handler_updates.go:164-166`) has no regression test that
exercises the call site itself. `TestApplyVpcEndpointUpdate_BackendError_
ReturnsRawError` (`handler_updates_internal_test.go`) pins `applyVpcEndpointUpdate`'s
new raw-error return, but it calls that helper directly -- it never goes
through `handleUpdateClusterConfig`. Confirmed the gap is real: temporarily
changing line 164's condition to `vpcErr != nil && false` (deleting the
mapping) still compiles and the entire `services/eks` suite, including that
test, still passes.

Root cause: within one synchronous `handleUpdateClusterConfig` call,
`UpdateClusterConfig` and `UpdateClusterVpcEndpoint` perform the identical
cluster-existence check on the same `clusterName`, and `UpdateClusterVpcEndpoint`
(`updates.go:150`) has no other error path -- confirmed by reading it in
full, every branch after the existence check only mutates `c.VpcConfig` and
appends `UpdateParam`s, none of it fallible. So the vpc step structurally
cannot fail once the config step has already succeeded in the same call.
The only way to reach the error branch is a concurrent `DeleteCluster`
landing in the real gap between the two backend calls (each acquires and
releases the backend's single coarse `lockmetrics.RWMutex` independently --
confirmed `DeleteCluster`, `UpdateClusterConfig`, and `UpdateClusterVpcEndpoint`
all lock the same `b.mu`), which is exactly what the existing white-box test
reproduces by driving the two backend calls itself with a `DeleteCluster`
inserted between them.

Why that cannot be turned into a call-site test without a production
change: `Handler.Backend` is a concrete `*InMemoryBackend`
(`handler.go:155`), not an interface, so there is no seam to inject a
failure into the second call while `handleUpdateClusterConfig` is running.
`handler_updates.go:159-164` calls `UpdateClusterConfig` then
`applyVpcEndpointUpdate` back-to-back with no blocking operation (no
channel, no lock wait exposed to test code, no timer) between them for a
test to synchronize on -- `testing/synctest` only lets a test control
interleaving at goroutines' durable-blocking points, and none exists in
that gap. A test that instead raced a real goroutine calling `DeleteCluster`
against a real goroutine calling `handleUpdateClusterConfig`, hoping the
scheduler lands the delete in that few-instruction window, would be
non-deterministic (it could pass or fail depending on scheduling, and the
window is far too narrow to hit reliably even under `-race`) -- exactly the
kind of contrived, flaky test this repo's no-`time.Sleep`-in-tests
convention exists to rule out, so it was not written.

What would be required to pin it: a deliberate testability seam, e.g.
(a) an interface for the subset of `*InMemoryBackend` methods
`handleUpdateClusterConfig` calls, so a test double can inject a failure
from `UpdateClusterVpcEndpoint` while `UpdateClusterConfig` succeeds, or
(b) a test-only hook/callback invoked between the two calls (in the style of
`b.work.After`'s scheduler) that a test can use to delete the cluster at
exactly that point. Both are production-code changes and were explicitly
out of scope for this pass -- introducing either purely for this one test
was judged not worth the added surface for a call site whose only failure
mode is an unreachable-in-practice race. Left as an honest, documented gap
rather than a test that would pass for the wrong reason.

## gopherstack-wf8f (2026-09-11): typed Capability.Configuration, honest Insight derivation, ClientRequestToken idempotency, ResourceLimitExceededException quotas

Four-item follow-up (see this file's `gaps:`/`deferred:` entries from the
2026-07-23 pass, and `bd memories eks`'s recorded
`parity-eks-capability-configuration-uses-untyped-passthrough` note).

**Item 1 (typed Capability.Configuration).** `models.go` gained
`ArgoCdConfig`/`ArgoCdAwsIdcConfig`/`ArgoCdNetworkAccessConfig`/
`ArgoCdRoleMapping`/`SsoIdentity`/`CapabilityConfiguration`, mirroring
`aws-sdk-go-v2/service/eks@v1.98.0/types.go`'s `ArgoCdConfigRequest`/
`ArgoCdConfigResponse` union field-for-field. `Capability.Configuration`
changed `map[string]any` -> `*CapabilityConfiguration`
(`capability_configuration.go` holds the request/response wire bodies,
validation, and the `UpdateCapabilityConfiguration` add/remove role-mapping
merge logic). ACK and KRO capabilities carry no `Configuration` schema at
all in this pinned SDK version -- confirmed by grep, not assumed --
so a `Configuration.ArgoCd` on a non-`ARGOCD` capability is now rejected.
`ServerUrl` is derived from the documented endpoint format;
`IdcManagedApplicationArn` is left empty (see `items_still_open:`). Found and fixed along the way: `UpdateCapabilityOutput` actually
wraps an async `Update`, not the `Capability`, under the `update` key --
the handler was returning the wrong envelope key entirely, invisible to any
test until this pass's real-client `TestCapabilityConfiguration_*` tests
were written. `bd remember --key
parity-eks-capability-configuration-uses-untyped-passthrough` updated to
reflect the typed replacement.

**Item 2 (honest Insight derivation).** `insights.go` rewritten:
`DescribeInsight`/`ListInsights` no longer return two hardcoded, fabricated
insights (`upgrade-readiness` always `PASSING`, `deprecated-apis` always
`PASSING` with zero source). Two `UPGRADE_READINESS` insights are now
honestly derived per-cluster from real state this backend has --
`clusters.go`'s `clusterVersionSupportTable` (the same table
`DescribeClusterVersions` already exposed) compared against the cluster's
real `Version`: a version-end-of-support check (real
`endOfStandardSupportDate`, `PASSING`/`WARNING`/`ERROR`) and a
version-behind-latest check. A cluster on a version outside the table gets
zero insights, not fabricated ones. `MISCONFIGURATION` and every
deprecated-API-usage insight remain undeliverable (no Kubernetes API server
to analyze), disclosed rather than invented. Also fixed:
`insightStatus.reason` was echoing `Recommendation` (remediation text)
instead of an actual reason for the status (`Insight` gained a real
`StatusReason` field); `DescribeInsight`'s invented `clusterName` leak
(`ListInsights` was already fixed for this, `DescribeInsight` was
out-of-scope last pass); `kubernetesVersion`/`name` now honestly populated
instead of left absent; `ListInsights`' `Filter.kubernetesVersions` now
implemented (previously unapplied for lack of a version field to filter on
-- the field now genuinely exists).

**Item 3 (ClientRequestToken idempotency).** New `idempotency.go`: a
generic `store.Table[idempotencyRecord]` keyed by op+token, with
`Handler.withIdempotency` wrapping a handler's real work -- a replayed
token+identical-body short-circuits before the backend and replays the
original response verbatim (so a replay can never itself trip a duplicate-
resource `ResourceInUseException`/`ResourceLimitExceededException`); a
replayed token with different params is rejected with
`InvalidParameterException` without touching the backend (no SDK op in this
service declares a distinct mismatch code -- grepped every `api_op_*.go`
and `types/errors.go`, confirmed absent, so the general client-fault code
is used per parity-principles' "do not invent a code"). Wired to every op
in this service that declares `ClientRequestToken` except the 5
unimplemented CertificateAuthority ops (disclosed as a separate,
newly-discovered gap): `AssociateEncryptionConfig`,
`AssociateIdentityProviderConfig`, `CancelUpdate`, `CreateAccessEntry`,
`CreateAddon`, `CreateCapability`, `CreateCluster`,
`CreateEksAnywhereSubscription`, `CreateFargateProfile`,
`CreateNodegroup`, `CreatePodIdentityAssociation`,
`DisassociateIdentityProviderConfig`, `RegisterCluster`,
`UpdateAccessEntry`, `UpdateAddon`, `UpdateCapability`,
`UpdateClusterConfig`, `UpdateClusterVersion`,
`UpdateEksAnywhereSubscription`, `UpdateNodegroupConfig`,
`UpdateNodegroupVersion`, `UpdatePodIdentityAssociation` (21 ops). The
documented 24-hour token-validity window is enforced since 2026-09-30. The new `idempotency` store table is purely
additive (a missing table key restores as empty, per
`pkgs/store.Registry.RestoreAll`'s documented behavior) and needed no
version bump. `Capability.Configuration`'s retype (map[string]any ->
*CapabilityConfiguration) looked at first like it would force one too --
`pkgs/persistence`'s `TestSnapshotVersionGuard` correctly flags any
existing-field retype as needing confirmation -- but `eksSnapshotVersion`
stayed at 2: `Capability.UnmarshalJSON` (capability_configuration.go)
decodes a version-2 snapshot's map-shaped Configuration natively (its json
keys are exactly what the SDK's own camelCase wire keys already were) and
degrades any genuinely unrepresentable shape to `nil` rather than failing
the whole restore, and `ConnectorConfig.ActivationExpiry`'s new
`activationExpiry` wrapper type (models.go) decodes both its own shape and
the pre-existing bare-RFC3339-string shape. See `persistence.go`'s doc
comment and `TestRestore_Version2Fixture_TolerantDecode`
(persistence_test.go) for the proof, built against a hand-written
version-2 fixture using both old shapes, not against this pass's own
output.

**Item 4 (error-code sweep).** `ResourceLimitExceededException` is now
enforced (new `limits.go`, `WithResourceLimits`/`ResourceLimits`
constructor-option pattern matching `services/efs`/`services/glue`) for
every op that declares it on the wire and has a real, checkable AWS quota:
`CreateCluster` (Clusters: 100/region; Control plane security groups: 4;
Public endpoint access CIDR ranges: 40), `RegisterCluster` (Registered
clusters: 10), `CreateNodegroup` (Managed node groups per cluster: 30),
`CreateFargateProfile` (Fargate profiles per cluster: 10; Selectors per
profile: 5; Label pairs per selector: 5), `CreateAccessEntry` (Access
entries per cluster: 3,000), `CreateEksAnywhereSubscription` (EKS Anywhere
Enterprise Subscriptions: 10), `CreatePodIdentityAssociation` (5,000 pod
identity associations per cluster), and `CreateCapability` (one capability
of each type per cluster -- a fixed structural rule, not a numeric Service
Quota). All values are the real, published AWS defaults (WebFetch'd
2026-09-11, cited per-op above and in `limits.go`'s doc comment), not
invented numbers. `UpdatePodIdentityAssociation` declares the exception on
the wire but has nothing to enforce (mutates an existing association,
cannot push any count over a quota). Re-ran `cmd/errtargetaudit -dir eks`:
0 class-A findings, confirming `ClientException`/`ServerException`/
`ServiceUnavailableException`/`ThrottlingException` remain genuinely
unreachable from this backend (disclosed in `deferred:`), and that no other
error-code regressions were introduced by this pass's changes. Found and
fixed incidentally while writing this item's real-client
`ResourceLimitExceeded_*` tests: `RegisterCluster`'s
`ConnectorConfig.ActivationExpiry` was emitted as an RFC3339 string; real
`types.ConnectorConfigResponse.ActivationExpiry` is `*time.Time` requiring
an epoch-seconds JSON number on the wire, so every real client's
`RegisterCluster`/`DescribeCluster` call on a connected cluster failed to
decode outright -- this service apparently had zero real-client test
coverage of `RegisterCluster`'s response shape before this pass.

**Newly discovered, out-of-scope gap:** this pinned SDK version
(`eks@v1.98.0`, up from the `v1.90.4` the last full audit cited) adds 5
EKS-Hybrid-Nodes-on-prem-CA ops
(`Activate/Create/Delete/DescribeCertificateAuthority`,
`ListCertificateAuthorities`) this service has never implemented at all --
found by diffing the SDK's `api_op_*.go` file count (70) against
gopherstack's route table (65 ops, now 65 handled + 5 genuinely absent).
Not part of gopherstack-wf8f's four items; disclosed here rather than
silently left for the next auditor to rediscover.

Gates: `go build ./...`, `go vet ./services/eks/...`, `go test -race
-count=1 ./services/eks/... ./pkgs/persistence/...`, `golangci-lint run
./services/eks/...` all clean. `pkgs/persistence`'s
`TestSnapshotVersionGuard` regenerated with `-update` (only `eks` rows
changed in `testdata/snapshot_inventory.json`; no other service, including
`kinesis`, was touched).

### gopherstack-wf8f follow-up (2026-09-11): reverted the eksSnapshotVersion bump

The pass above originally bumped `eksSnapshotVersion` 2 -> 3 for the two
retypes it made (`Capability.Configuration`, `ConnectorConfig.
ActivationExpiry`), reasoning that `TestSnapshotVersionGuard` "correctly
refuses to treat either as purely additive." That reasoning conflated two
different things the guard distinguishes: "not purely additive" (true, and
still true) does not mean "needs a version bump" -- it means "needs a
human to confirm whether a bump is actually required"
(`snapshotversion_guard_test.go:226-234`'s documented soft-violation path).
A bump was the wrong default: it discards every user's persisted eks state
on the next restart for a change that did not need to.

Reverted properly instead of just flipping the constant back: both retyped
fields now have tolerant decoders so a genuine version-2 snapshot (the
shape every eks snapshot on disk actually is, since this constant had
never moved before this pass) still restores correctly.

- `ConnectorConfig.ActivationExpiry` is now a new `activationExpiry` type
  (models.go) -- functionally still a `time.Time` (`.Time()` accessor) but
  with its own `UnmarshalJSON` that accepts a bare RFC3339 string (the
  field's pre-gopherstack-wf8f shape, when the Go type was plain `string`)
  in addition to its own current representation. The WIRE fix from the
  original pass (`connectorConfigToJSON` emitting epoch seconds) is
  unaffected -- that was always a separate concern from the snapshot
  representation, which this codebase has never kept in lockstep with the
  wire shape for any timestamp field.
- `Capability.Configuration` needed no wrapper type, only a custom
  `Capability.UnmarshalJSON` (capability_configuration.go): the typed
  `*CapabilityConfiguration`'s json keys (`argoCd`/`awsIdc`/
  `idcInstanceArn`/`namespace`/`networkAccess`/`vpceIds`/
  `rbacRoleMappings`/`role`/`identities`/`id`/`type`/`serverUrl`) are
  exactly the keys the old `map[string]any` held, because that map was
  always the raw request body re-echoed under the SDK's own camelCase wire
  names -- the same names this pass's typed struct tags reuse verbatim. So
  a version-2 snapshot's map-shaped `argoCd` configuration decodes natively
  into the typed struct with zero translation. The remaining risk was
  mechanical, not semantic: `pkgs/store`'s `restoreJSON` unmarshals an
  entire table as one `[]*Capability` before calling `Table.Restore` at
  all (table.go:268-277), so if some OTHER, genuinely unrepresentable
  Configuration shape existed on disk, one bad `Capability.Configuration`
  would have aborted restoring every other capability in the snapshot --
  and eks's own `Restore` treats a table-restore error as fatal to the
  *entire* eks snapshot, not just that table. `Capability.UnmarshalJSON`
  catches that case and sets `Configuration: nil` instead of propagating
  the error -- chosen over failing the restore because (a) an
  unrepresentable shape has no correct typed value to invent, so `nil` is
  the honest answer, matching this pass's no-fabrication rule elsewhere,
  and (b) letting one capability's oddity blow up unrelated clusters/
  nodegroups/every-other-capability in the same snapshot would be far
  worse than dropping one field. In practice no released version of this
  backend ever populated `Capability.Configuration` on any code path
  before this pass (confirmed by reading the pre-existing `CreateCapability`
  -- it took no `Configuration` parameter at all), so no real snapshot
  actually exercises either the native-decode or the degrade-to-nil path
  today; both are proven with a hand-written fixture instead
  (`TestRestore_Version2Fixture_TolerantDecode`, persistence_test.go),
  using a deliberately-array-shaped `configuration` value (not an object at
  all) as the "cannot be represented" case, since a merely
  differently-shaped-but-still-an-object map would decode successfully
  with its unknown keys silently ignored (ordinary `encoding/json`
  behavior) rather than error -- there is no way to construct a
  "wrong-shaped object" fixture that actually exercises the degrade path;
  only a wrong JSON *kind* (array/string/number in place of an object)
  does.

`eksSnapshotVersion` is back to 2; `persistence.go`'s doc comment now
points at both tolerant decoders as the landmine instead of explaining a
bump. `pkgs/persistence/testdata/snapshot_inventory.json` regenerated
again with `-update`: only `eks` rows changed, and `"version": 2` is
unchanged in the diff (confirmed by diffing against the pre-this-pass
golden, not just the intermediate version-3 one).

Gates: `go build ./...`, `go vet ./services/eks/...`, `go test -race
-count=1 ./services/eks/... ./pkgs/persistence/...`, `golangci-lint run
./services/eks/...` all clean.

## 2026-09-12 (gopherstack-n3zi)

Added `realclient_access_and_addon_management_test.go`, covering this service's last 31
typed-client-blind ops (AssociateIdentityProviderConfig, CancelUpdate,
DeleteAccessEntry, DeleteAddon, DeleteCapability,
DeleteEksAnywhereSubscription, DeleteFargateProfile,
DeletePodIdentityAssociation, DeregisterCluster, DescribeAccessEntry,
DescribeAddonVersions, DescribeEksAnywhereSubscription,
DescribeFargateProfile, DescribeIdentityProviderConfig, DescribeInsight,
DescribeInsightsRefresh, DescribePodIdentityAssociation,
DisassociateAccessPolicy, DisassociateIdentityProviderConfig,
ListAccessPolicies, ListAddons, ListAssociatedAccessPolicies,
ListCapabilities, ListIdentityProviderConfigs, StartInsightsRefresh,
UpdateAccessEntry, UpdateAddon, UpdateClusterConfig,
UpdateEksAnywhereSubscription, UpdateNodegroupConfig,
UpdatePodIdentityAssociation) -- typed coverage 39/70 -> 70/70 (0
uncovered). **One real bug found and fixed**, caught only by a decoded
typed-client assertion (the call always returned 200, nothing status-code-
only would have caught it): `UpdateEksAnywhereSubscription`'s request
decoder read fabricated `licenseQuantity`/`licenseType` fields that don't
exist on the real wire at all (those belong only to
`CreateEksAnywhereSubscriptionInput` -- the real
`UpdateEksAnywhereSubscriptionInput`, eks@v1.90.4
api_op_UpdateEksAnywhereSubscription.go, has exactly one member,
`AutoRenew`, and it's required) -- so a real client's `AutoRenew` value,
the entire point of this op, was silently dropped and never applied
regardless of what was requested. Fixed the request decoder to the real
flat `autoRenew` field and changed the backend's
`UpdateEksAnywhereSubscription` signature to accept and apply it directly;
no pre-existing test called this path with the old fields, so none needed
correcting. Two test-authoring corrections along the way (not bugs): the
real `EksAnywhereSubscription` type has no `Name` field at all (only
`Id`/`Arn`/etc, `Status` is `*string` not a typed enum), and
`StartInsightsRefreshOutput`/`DescribeInsightsRefreshOutput` carry no
`ClusterName` field. Gates: `go build ./...` (whole module), `go vet`, `go
test -race -count=1` (eks + pkgs/persistence), `golangci-lint run
--new-from-rev=HEAD` (0 issues) all clean. `go run ./cmd/paritylint` stays
at 0 FAIL. No persisted struct fields changed (a backend method's
parameter list, not `AnywhereSubscription`'s own fields); no version bump.

## 2026-09-13 (gopherstack-xhu2t reqfielddiff campaign, non-query-protocol slice)

`cmd/reqfielddiff` flagged 8 tier-1 fields. Two were false positives:
`ListCapabilities.MaxResults` and `ListCertificateAuthorities.MaxResults` are
already read via the shared `eksPaginationParams`/`page.New` helpers
(handler_capabilities.go/handler_certificate_authorities.go), a query-read
blind spot the tool can't see through a shared parsing helper rather than a
named decode struct (same class as gopherstack-99nj).

The other six were real, all in `CreateCluster`'s `createClusterBody`, which
never even declared `Logging`/`UpgradePolicy`/`DeletionProtection` fields:

- `CreateCluster.DeletionProtection`: now decoded, stored on `Cluster`, and
  enforced -- `DeleteCluster` now rejects (`ResourceInUseException`, the same
  sentinel as the nodegroup/fargate-profile-still-attached cases) while it's
  enabled, matching the real doc text ("the cluster cannot be deleted unless
  deletion protection is first disabled"). Echoed on `DescribeCluster`.
- `CreateCluster.Logging`: now decoded (reusing
  `updateClusterConfigLogging`'s shape, the same one `UpdateClusterConfig`
  already applies) and stored as `Cluster.ClusterLogging` at creation time
  instead of only being settable after the fact via `UpdateClusterConfig`.
- `CreateCluster.UpgradePolicy`: now decoded and stored as
  `Cluster.UpgradePolicySupportType`, echoed as `upgradePolicy.supportType`
  on every `DescribeCluster`/`CreateCluster` response. Defaults to `EXTENDED`
  when unset or on a pre-existing snapshot with no persisted value, matching
  the real doc text ("New clusters, by default, have extended support
  enabled").
- `DescribeClusterVersions.DefaultOnly`: this backend's static version-
  support table already carries a `Default` bool per entry (used to build
  `defaultVersion` in the response) but the query param was never read;
  `DescribeClusterVersions` now takes a `defaultOnly bool` and filters the
  table by it.
- `UpdateNodegroupVersion.ReleaseVersion`: decoded nowhere; the backend now
  applies it to the nodegroup the same way `CreateNodegroup`'s own
  `ReleaseVersion` already does, and records it in the returned `Update`'s
  params alongside `Version`.
- `CreateCluster.BootstrapSelfManagedAddons` is a genuine gap, not fixed --
  recorded in `items_still_open` (this backend never auto-installs default
  addons at cluster-creation time in the first place, so the flag has no
  state to act on, and the field isn't even echoed on the real `Cluster`
  response shape).

New `TestRealClient_ClusterCreateOptions` (DeletionProtection/Logging/
UpgradePolicy, table-driven),
`TestRealClient_DescribeClusterVersionsDefaultOnly`, and
`TestRealClient_UpdateNodegroupVersionReleaseVersion`
(realclient_cluster_create_options_test.go) drive all five through the real
`aws-sdk-go-v2/service/eks` client and assert the observable effect (delete
now rejected, logging/upgradePolicy round-trip on Describe, DefaultOnly
narrows the version list, ReleaseVersion lands on DescribeNodegroup).

`Cluster` gained two persisted fields (`DeletionProtection`,
`UpgradePolicySupportType`); two rows added by hand to
`pkgs/persistence/testdata/snapshot_inventory.json` in the eks block's
existing alphabetical order. No snapshot version bump -- both fields are
`omitempty` and additive, so a pre-existing snapshot decodes with
`DeletionProtection=false`/`UpgradePolicySupportType=""`, and the latter is
defaulted to `EXTENDED` in the response builder regardless of whether it
came from a fresh create or an old restored snapshot.

Gates: `go build ./...` (whole module) clean; `go vet ./services/eks/...`
clean; `go test -race -count=1 -p 2 ./services/eks/...` and
`./pkgs/persistence/...` both `ok`; `golangci-lint run --concurrency 2
--new-from-rev=HEAD ./services/eks/...` 0 issues; `go run ./cmd/paritylint`
0 FAIL.

## 2026-09-24: ec2-transit-gateway-multicast-route-server fixture fix -- Associate/DisassociateIdentityProviderConfig never stored a real Update record (gopherstack-mb53)

Both ops fabricated a random 8-hex-char `id` for the `update` object in their
response and never persisted it via `storeUpdateLocked`/`scheduleUpdateTransition`
(the pattern every other async EKS op -- `UpdateClusterVersion`,
`AssociateEncryptionConfig`, addon/nodegroup updates -- already follows). A
client polling `DescribeUpdate` on that ID (as `terraform-provider-aws`'s
`aws_eks_identity_provider_config` create/delete waiter does) always got
`ResourceNotFoundException` and never converged. Both ops now build and store
a real `*Update` (`Type` = `AssociateIdentityProviderConfig` /
`DisassociateIdentityProviderConfig`, `InProgress` -> `Successful` on the same
100ms transition delay as every sibling op) and return its real ID.
`AssociateIdentityProviderConfig`'s signature grew a `*Update` return value;
the one non-test caller (`services/cloudformation/resources_eks.go`, owned by
a different concurrent pass) was given the minimal 2-line fix to keep the
module building -- see this session's report for that exception.

Note: `AssociateEncryptionConfig` has the identical fabricated-ID bug and is
NOT fixed here -- out of scope for this pass, left for a follow-up.

## 2026-09-24: AssociateEncryptionConfig never stored a real Update record (gopherstack-yiy60)

The follow-up flagged above. `AssociateEncryptionConfig` fabricated a random
8-hex-char `id` for its `update` response object and never persisted it via
`storeUpdateLocked`/`scheduleUpdateTransition`, so a client polling
`DescribeUpdate` on that ID always got `ResourceNotFoundException` and never
converged -- identical bug class to `ec2-transit-gateway-multicast-route-server`'s
Associate/DisassociateIdentityProviderConfig fix. `AssociateEncryptionConfig`
now builds and stores a real `*Update` (`Type` = `AssociateEncryptionConfig`,
`InProgress` -> `Successful` on the same 100ms transition delay, `Params`
carrying the applied `EncryptionConfig` as before) and returns its real ID.
The backend method's signature grew a `*Update` return value; the only
non-test caller is `handleAssociateEncryptionConfig`
(`handler_updates.go`), updated in the same commit -- no CloudFormation
call site exists for this op.

## Notes (2026-10-03 pass — gopherstack-uox6 value-semantics audit)

Fixed (describe_addon_versions_filters_test.go): DescribeAddonVersions honours addonName, kubernetesVersion and types. Recorded: Owners/Publishers are not modeled on the static add-on table; DescribeClusterVersions clusterVersions/includeAll/versionStatus/clusterType are not read.

## 2026-10-04 (gopherstack-jrfzw multi-region)

EKS is region-isolated: each non-home region gets a lazily built sibling `Handler` (own clusters, nodegroups, addons, access entries, updates; region-correct ARNs) via `pkgs/regionpeers`. Siblings reuse the home docker cluster-engine config (shared runtime and bounded port allocator; only the home backend closes the runtime) and are stopped on shutdown, reset and restore. Snapshots gain an additive `regions` key only when a sibling exists (no version bump; older snapshots restore). Proof: `TestHandler_MultiRegionIsolation`, `TestHandler_MultiRegionPersistence`, `TestHandler_MultiRegionLegacyRestore`, `TestHandler_MultiRegionDockerClusters`, `TestRegionIsolation/eks`. EKS makes no EC2/IAM calls, so no cross-service routing changed; the tagging bridge now lists and resolves by ARN region.

## 2026-10-04 (reqfielddiff tier-1 re-examined: CreateCluster.BootstrapSelfManagedAddons)

Still recorded: with the default (true) EKS installs vpc-cni, coredns and kube-proxy as self-managed add-ons, which ListAddons/DescribeAddon never report (they are visible only through the Kubernetes API), and types.Cluster does not echo the flag; no EKS API call can observe the difference.

## 2026-10-05 (gopherstack-uox6 pass 5, value semantics)

CreateCluster stores EndpointPublicAccess true, PublicAccessCidrs 0.0.0.0/0 and ipv4 KubernetesNetworkConfig when omitted; CreateNodegroup stores t3.medium, diskSize 20 (50 for Windows AMIs) and scaling 1/2/2 when omitted without a launch template; addons carry ModifiedAt, advanced by UpdateAddon.

## 2026-10-05 (reqfielddiff tier-2 pagination)

FIXED: DescribeAddonVersions and DescribeClusterVersions honour maxResults (1-100, default 100)/nextToken and reject a bad value or token with InvalidParameterException (both ops declare it). Proof: `TestDescribeVersions_Paging`. RECORDED: DescribeAddonVersions owners/publishers and DescribeClusterVersions clusterType/clusterVersions/includeAll/status/versionStatus are still not applied, and the cluster version rows carry no status field.

## 2026-10-09 -- Argo CD IdcManagedApplicationArn

`SetIdcApplicationManager` (wired in `internal/app/eks_idc_wiring.go`) creates an ssoadmin application in the capability's `IdcRegion` (default: the cluster region) for `AwsIdc.IdcInstanceArn`, reports it as `IdcManagedApplicationArn`, and removes it on DeleteCapability/DeleteCluster. An unknown instance fails CreateCapability with InvalidParameterException. The application name and provider ARN are emulator choices (not documented). Proof: `TestCapability_IdcManagedApplication`, root `TestEKSArgoCdIdcManagedApplication`.

## 2026-10-10 realism pass (CLI/SDK probing)

- Fixed: cluster version updates no longer flip `Version` instantly: the cluster (and nodegroup/addon) goes `UPDATING` while the update is `InProgress`, then back to `ACTIVE` with the new version. Update IDs are UUIDs. Restore re-arms transitions for resources snapshotted mid-CREATING/InProgress.
- Fixed: partial `scalingConfig` on `CreateNodegroup` overwrote the documented defaults with zeros (`{}` produced min/max/desired 0).
- Added validation: cluster/nodegroup/Fargate profile names, Kubernetes version format (1.20-1.60), IAM role ARN shape, nodegroup scaling (min <= desired <= max, max >= 1), cluster upgrades one minor at a time ("Unsupported Kubernetes minor version update from X to Y"), GET list `nextToken`/`maxResults` (1-100).
- Fixed: error text no longer repeats the code; wording matches AWS ("No cluster found for name: X.", "No node group found for name: X.", "Cluster already exists with name: X", "NodeGroup already exists with name X and cluster name Y").
- Added opt-in `InMemoryBackend.SetLifecycleDelay(d)` (0 keeps the built-in 100ms): scales every CREATING/UPDATING dwell and makes cluster/nodegroup/Fargate/addon deletes dwell in `DELETING` before disappearing. Needs root wiring (flag/env).
- Kept lenient: >= 2 subnets in `vpcConfig` (fixtures pass one), unknown add-on names (the catalog is a subset of real add-ons), exact role ARN account-id length.

## 2026-10-11 (deep realism pass)

- Fixed: `certificateAuthority.data` was 8 hex chars; it is now a base64 PEM certificate so kubeconfigs and `kubectl` accept it.
- Added: `CreateAccessEntry` requires an IAM role principal for non-STANDARD types; `AssociateIdentityProviderConfig` requires an `https://` issuerUrl (SDK doc on `OidcIdentityProviderConfigRequest.IssuerUrl`).
- Kept lenient: no-op `UpdateClusterConfig` is accepted (the "no changes needed" error text is not in the SDK).

## 2026-10-11 IRSA (gopherstack-cefu7.30)

- Each cluster's `identity.oidc.issuer` is now `https://oidc.eks.<region>.amazonaws.com/id/<32 hex>` (was 16 hex) and is backed by a real RS256 signing key. The key is derived deterministically from the issuer string (`irsa_key.go`), so it survives snapshot/restore with no snapshot field or version bump. It is derivable by anyone who knows the issuer: fine for an emulator, not a secret.
- Served on the main port, unauthenticated: `GET /_gopherstack/eks/oidc/id/<id>/.well-known/openid-configuration` and `/keys` (JWKS), plus the same under `Host: oidc.eks.<region>.amazonaws.com` at `/id/<id>/...`. Lookup spans all regions.
- Token minting (emulator extension, not an AWS API): `POST /_gopherstack/eks/<cluster>/serviceaccount-token` with JSON `{namespace, name, audience | audiences, ttlSeconds, podName}`; defaults `sts.amazonaws.com`, 3600s. Returns `{token, issuer, expirationTimestamp}`. Claims: `iss`, `sub=system:serviceaccount:<ns>:<name>`, `aud`, `exp`, `iat`, `nbf`, `jti`, `kubernetes.io{namespace,serviceaccount{name,uid},pod{name,uid}}`.
- STS `AssumeRoleWithWebIdentity` verifies these tokens against the issuer's keys (see `services/sts/PARITY.md`). Wired by `wireEKSIRSAToSTS` in `internal/app/eks_irsa.go`.
- Tests: `irsa_test.go` (`TestMintServiceAccountToken`, `TestOIDCIssuerKeys`, `TestOIDCKeysSurviveRestore`, `TestOIDCEndpoints`, `TestOIDCRouteMatcher`) and `test/integration/eks_irsa_test.go` (SDK, `stscreds.WebIdentityRoleProvider`).

### 2026-10-29: engine knobs (gopherstack-49qct.74)

Docker-engine settings (env vars; all invalid values are rejected, never silently ignored):

- `EKS_K3S_IMAGE`: full image for every cluster (any Kubernetes version accepted).
- `EKS_K3S_IMAGE_TAGS`: `1.31=v1.31.5-k3s1,1.32=...` pins the `rancher/k3s` tag per Kubernetes minor; each tag must be
  `v1.<minor>.x-k3sN` for its own minor. Precedence: `EKS_K3S_IMAGE`, then the pin, then the built-in 1.29-1.36 tags.
  A version with none of these (e.g. 1.20, valid in the stub engine) now fails CreateCluster with
  `InvalidParameterException` instead of silently running the 1.32 image.
- `EKS_LB_PORTS`: default container ports to publish (`8080,8443`); 1-65535, not 6443, at most 16.
- `EKS_KUBECONFIG` + `EKS_KUBECONFIG_CONTEXT` (default: current-context): existing-cluster provider. No k3s or docker runtime
  is used; once ACTIVE, DescribeCluster returns that cluster's `server` and CA (`certificate-authority-data`, or the
  `certificate-authority` file read and base64-encoded; relative paths resolve against the kubeconfig's directory).
  Every emulated cluster fronts the same external cluster (no per-name namespacing: nothing isolates them), nodegroups/
  add-ons stay metadata-only, the IAM token proxy is not in front, and DeleteCluster never touches the external cluster.
  Credentials come from the user's own kubeconfig, not `aws eks get-token`.

Cluster tags (read at CreateCluster and on Restore; later TagResource edits do not reconfigure a running node; ignored by
the stub engine; an invalid value fails CreateCluster with `InvalidParameterException`):

- `gopherstack:volume-mount` = `host:container[:ro|rw],...`: bind mounts into the k3s server container. Paths must be
  absolute without `..`; container path unique and not `/`; at most 16. Host mounts are off by default: with `EKS_VOLUME_MOUNT_ALLOW` empty the tag fails with
  `InvalidParameterException` ("host volume mounts are disabled; set EKS_VOLUME_MOUNT_ALLOW"). `EKS_VOLUME_MOUNT_ALLOW` is a
  comma list of absolute host path prefixes (not `/`, no `..`); every mount's host path must exist and, after
  `filepath.Clean` + `EvalSymlinks`, lie inside an allowed prefix (also symlink-resolved), so symlink escapes and
  sibling-prefix paths are rejected.
- `gopherstack:lb-ports` = `8080,8443`: replaces the `EKS_LB_PORTS` default for the cluster. Each port is published on a
  free host port (same bind host as the API port); k3s servicelb is enabled for such clusters (Traefik stays off), so a
  `type: LoadBalancer` Service on that port is reachable on the host. Published ports are not an AWS field, so they are
  served at `GET /_gopherstack/eks/clusters/<name>/ports[?region=]` (`{clusterName, ports:[{host, containerPort, hostPort}]}`).

Proof: `TestParse*`, `TestDockerCluster_LaunchOptions`, `TestDockerCluster_CreateRejectsInvalidOptions`,
`TestSDK_CreateClusterOptionErrors`, `TestExistingCluster_*` (eks SDK client -> DescribeCluster -> HTTPS call against a
fixture cluster), and the real-k3s `TestDockerCluster_RealK3s` (docker inspect mount, `docker port`).

## Emulator choices where the vendor is silent

- DescribeClusterVersions IncludeAll has no documented default exclusion (checked api_op_DescribeClusterVersions.go and API_DescribeClusterVersions.html), so it stays a no-op; DescribeAddonVersions owner/publisher filter values and the ConfigUpdate UpdateParam encoding are not stated by the pinned SDK or the API reference.
