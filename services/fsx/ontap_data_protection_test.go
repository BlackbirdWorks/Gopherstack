package fsx_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	fsxsdk "github.com/aws/aws-sdk-go-v2/service/fsx"
	"github.com/aws/aws-sdk-go-v2/service/fsx/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/fsx"
)

const testSecretARN = "arn:aws:secretsmanager:us-east-1:000000000000:secret:peer-pass-AbCdEf"

func newProtectionClient(t *testing.T) (*fsx.InMemoryBackend, *fsxsdk.Client) {
	t.Helper()

	b := fsx.NewInMemoryBackend("000000000000", "us-east-1")

	return b, newTestFSxClient(t, fsx.NewHandler(b))
}

func apiCode(t *testing.T, err error) string {
	t.Helper()

	var apiErr interface{ ErrorCode() string }

	require.ErrorAs(t, err, &apiErr)

	return apiErr.ErrorCode()
}

func TestClusterPeerLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, client *fsxsdk.Client, fsID, svmID string)
		name string
	}{
		{
			name: "create_describe_update_delete",
			run: func(t *testing.T, client *fsxsdk.Client, fsID, svmID string) {
				t.Helper()

				created, err := client.CreateClusterPeer(t.Context(), &fsxsdk.CreateClusterPeerInput{
					FileSystemId:        aws.String(fsID),
					AllowedSvmMode:      types.AllowedSvmModeSpecified,
					AllowedSvmIds:       []string{svmID},
					PassphraseSecretArn: aws.String(testSecretARN),
					PeerAddresses:       []string{"10.0.0.1"},
					PeerClusterName:     aws.String("remote"),
					Tags:                []types.Tag{{Key: aws.String("env"), Value: aws.String("test")}},
				})
				require.NoError(t, err)

				cp := created.ClusterPeer
				id := aws.ToString(cp.ClusterPeerId)
				assert.Equal(t, types.ClusterPeerLifecycleCreated, cp.Lifecycle)
				assert.Equal(t, []string{svmID}, cp.AllowedSvmIds)
				assert.NotEmpty(t, aws.ToString(cp.UUID))
				assert.NotNil(t, cp.AuthenticationStatus)

				tags, err := client.ListTagsForResource(t.Context(), &fsxsdk.ListTagsForResourceInput{
					ResourceARN: cp.ResourceARN,
				})
				require.NoError(t, err)
				require.Len(t, tags.Tags, 1)

				desc, err := client.DescribeClusterPeers(t.Context(), &fsxsdk.DescribeClusterPeersInput{
					ClusterPeerIds: []string{id},
					Filters: []types.ClusterPeerFilter{
						{Name: types.ClusterPeerFilterNameFileSystemId, Values: []string{fsID}},
					},
				})
				require.NoError(t, err)
				require.Len(t, desc.ClusterPeers, 1)

				upd, err := client.UpdateClusterPeer(t.Context(), &fsxsdk.UpdateClusterPeerInput{
					ClusterPeerId:   aws.String(id),
					PeerAddresses:   []string{"10.0.0.2", "10.0.0.3"},
					PeerClusterName: aws.String("renamed"),
				})
				require.NoError(t, err)
				assert.Equal(t, []string{"10.0.0.2", "10.0.0.3"}, upd.ClusterPeer.PeerAddresses)
				assert.Equal(t, "renamed", aws.ToString(upd.ClusterPeer.PeerClusterName))

				del, err := client.DeleteClusterPeer(
					t.Context(),
					&fsxsdk.DeleteClusterPeerInput{ClusterPeerId: aws.String(id)},
				)
				require.NoError(t, err)
				assert.Equal(t, types.ClusterPeerLifecycleDeleting, del.Lifecycle)

				_, err = client.DescribeClusterPeers(
					t.Context(),
					&fsxsdk.DescribeClusterPeersInput{ClusterPeerIds: []string{id}},
				)
				require.Error(t, err)
				assert.Equal(t, "ClusterPeerNotFound", apiCode(t, err))
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *fsxsdk.Client, fsID, svmID string) {
				t.Helper()

				base := func() *fsxsdk.CreateClusterPeerInput {
					return &fsxsdk.CreateClusterPeerInput{
						FileSystemId:        aws.String(fsID),
						AllowedSvmMode:      types.AllowedSvmModeAll,
						PassphraseSecretArn: aws.String(testSecretARN),
						PeerAddresses:       []string{"10.0.0.1"},
					}
				}

				cases := []struct {
					mutate func(*fsxsdk.CreateClusterPeerInput)
					name   string
					code   string
				}{
					{
						func(in *fsxsdk.CreateClusterPeerInput) { in.AllowedSvmIds = []string{svmID} },
						"ids_with_all",
						"BadRequest",
					},
					{
						func(in *fsxsdk.CreateClusterPeerInput) { in.AllowedSvmMode = types.AllowedSvmModeSpecified },
						"specified_no_ids",
						"BadRequest",
					},
					{
						func(in *fsxsdk.CreateClusterPeerInput) { in.PassphraseSecretArn = aws.String("arn:aws:s3:::x") },
						"bad_secret",
						"BadRequest",
					},
					{
						func(in *fsxsdk.CreateClusterPeerInput) { in.FileSystemId = aws.String("fs-0123456789abcdef0") },
						"missing_fs",
						"FileSystemNotFound",
					},
					{func(in *fsxsdk.CreateClusterPeerInput) {
						in.AllowedSvmMode = types.AllowedSvmModeSpecified
						in.AllowedSvmIds = []string{"svm-0123456789abcdef0"}
					}, "missing_svm", "StorageVirtualMachineNotFound"},
				}
				for _, tc := range cases {
					in := base()
					tc.mutate(in)

					_, err := client.CreateClusterPeer(t.Context(), in)
					require.Error(t, err, tc.name)
					assert.Equal(t, tc.code, apiCode(t, err), tc.name)
				}
			},
		},
		{
			name: "not_found",
			run: func(t *testing.T, client *fsxsdk.Client, _, _ string) {
				t.Helper()

				_, err := client.UpdateClusterPeer(
					t.Context(),
					&fsxsdk.UpdateClusterPeerInput{ClusterPeerId: aws.String("x")},
				)
				assert.Equal(t, "ClusterPeerNotFound", apiCode(t, err))

				_, err = client.DeleteClusterPeer(
					t.Context(),
					&fsxsdk.DeleteClusterPeerInput{ClusterPeerId: aws.String("x")},
				)
				assert.Equal(t, "ClusterPeerNotFound", apiCode(t, err))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, client := newProtectionClient(t)
			vol := createTestOntapVolume(t, client, "cp")
			tt.run(t, client, aws.ToString(vol.Volume.FileSystemId),
				aws.ToString(vol.Volume.OntapConfiguration.StorageVirtualMachineId))
		})
	}
}

func TestSnapmirrorPolicyLifecycle(t *testing.T) {
	t.Parallel()

	rule := func(label string, count int32) types.SnapmirrorPolicyRetentionRule {
		return types.SnapmirrorPolicyRetentionRule{Label: aws.String(label), Count: aws.Int32(count)}
	}

	tests := []struct {
		run  func(t *testing.T, client *fsxsdk.Client, fsID, svmID string)
		name string
	}{
		{
			name: "create_update_delete",
			run: func(t *testing.T, client *fsxsdk.Client, fsID, svmID string) {
				t.Helper()

				created, err := client.CreateSnapmirrorPolicy(t.Context(), &fsxsdk.CreateSnapmirrorPolicyInput{
					Name:                      aws.String("p1"),
					FileSystemId:              aws.String(fsID),
					RetentionRules:            []types.SnapmirrorPolicyRetentionRule{rule("daily", 7)},
					NetworkCompressionEnabled: aws.Bool(true),
					ThrottleInKbps:            aws.Int64(100),
					TransferSchedule:          aws.String("hourly"),
				})
				require.NoError(t, err)

				p := created.SnapmirrorPolicy
				id := aws.ToString(p.SnapmirrorPolicyId)
				assert.Equal(t, types.SnapmirrorPolicyScopeFilesystem, p.Scope)
				assert.Equal(t, fsID, aws.ToString(p.FileSystemId))
				assert.True(t, aws.ToBool(p.NetworkCompressionEnabled))

				svmPolicy, err := client.CreateSnapmirrorPolicy(t.Context(), &fsxsdk.CreateSnapmirrorPolicyInput{
					Name:                    aws.String("p1"),
					StorageVirtualMachineId: aws.String(svmID),
					SnapshotCopyMode:        types.SnapmirrorPolicySnapshotCopyModeCopyAllSourceSnapshots,
				})
				require.NoError(t, err)
				assert.Equal(t, types.SnapmirrorPolicyScopeSvm, svmPolicy.SnapmirrorPolicy.Scope)
				assert.Equal(t, svmID, aws.ToString(svmPolicy.SnapmirrorPolicy.StorageVirtualMachineId))

				bySvm, err := client.DescribeSnapmirrorPolicies(t.Context(), &fsxsdk.DescribeSnapmirrorPoliciesInput{
					Filters: []types.SnapmirrorPolicyFilter{
						{Name: types.SnapmirrorPolicyFilterNameStorageVirtualMachineId, Values: []string{svmID}},
					},
				})
				require.NoError(t, err)
				require.Len(t, bySvm.SnapmirrorPolicies, 1)

				upd, err := client.UpdateSnapmirrorPolicy(t.Context(), &fsxsdk.UpdateSnapmirrorPolicyInput{
					SnapmirrorPolicyId: aws.String(id),
					RetentionRules:     []types.SnapmirrorPolicyRetentionRule{rule("weekly", 4), rule("daily", 3)},
					TransferSchedule:   aws.String(""),
					ThrottleInKbps:     aws.Int64(0),
				})
				require.NoError(t, err)
				assert.Len(t, upd.SnapmirrorPolicy.RetentionRules, 2)
				assert.Empty(t, aws.ToString(upd.SnapmirrorPolicy.TransferSchedule))

				cleared, err := client.UpdateSnapmirrorPolicy(t.Context(), &fsxsdk.UpdateSnapmirrorPolicyInput{
					SnapmirrorPolicyId: aws.String(id),
					RetentionRules:     []types.SnapmirrorPolicyRetentionRule{},
				})
				require.NoError(t, err)
				assert.Empty(t, cleared.SnapmirrorPolicy.RetentionRules)

				del, err := client.DeleteSnapmirrorPolicy(
					t.Context(),
					&fsxsdk.DeleteSnapmirrorPolicyInput{SnapmirrorPolicyId: aws.String(id)},
				)
				require.NoError(t, err)
				assert.Equal(t, types.SnapmirrorPolicyLifecycleDeleting, del.Lifecycle)
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *fsxsdk.Client, fsID, svmID string) {
				t.Helper()

				cases := []struct {
					in   *fsxsdk.CreateSnapmirrorPolicyInput
					name string
					code string
				}{
					{&fsxsdk.CreateSnapmirrorPolicyInput{Name: aws.String("a")}, "no_scope", "BadRequest"},
					{&fsxsdk.CreateSnapmirrorPolicyInput{
						Name: aws.String(
							"a",
						),
						FileSystemId:            aws.String(fsID),
						StorageVirtualMachineId: aws.String(svmID),
					}, "both_scopes", "BadRequest"},
					{&fsxsdk.CreateSnapmirrorPolicyInput{
						Name: aws.String("a"), FileSystemId: aws.String(fsID),
						SnapshotCopyMode: types.SnapmirrorPolicySnapshotCopyModeCopyAllSourceSnapshots,
						RetentionRules:   []types.SnapmirrorPolicyRetentionRule{rule("x", 1)},
					}, "rules_with_copy_all", "BadRequest"},
					{&fsxsdk.CreateSnapmirrorPolicyInput{
						Name: aws.String("a"), FileSystemId: aws.String(fsID),
						SnapshotCopyMode: types.SnapmirrorPolicySnapshotCopyModeNoCreateSnapshotOnSource,
					}, "no_create_needs_rules", "BadRequest"},
					{&fsxsdk.CreateSnapmirrorPolicyInput{
						Name: aws.String("a"), StorageVirtualMachineId: aws.String("svm-0123456789abcdef0"),
					}, "missing_svm", "StorageVirtualMachineNotFound"},
				}
				for _, tc := range cases {
					_, err := client.CreateSnapmirrorPolicy(t.Context(), tc.in)
					require.Error(t, err, tc.name)
					assert.Equal(t, tc.code, apiCode(t, err), tc.name)
				}

				_, err := client.CreateSnapmirrorPolicy(t.Context(), &fsxsdk.CreateSnapmirrorPolicyInput{
					Name: aws.String("dup"), FileSystemId: aws.String(fsID),
				})
				require.NoError(t, err)
				_, err = client.CreateSnapmirrorPolicy(t.Context(), &fsxsdk.CreateSnapmirrorPolicyInput{
					Name: aws.String("dup"), FileSystemId: aws.String(fsID),
				})
				assert.Equal(t, "BadRequest", apiCode(t, err))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, client := newProtectionClient(t)
			vol := createTestOntapVolume(t, client, "sp")
			tt.run(t, client, aws.ToString(vol.Volume.FileSystemId),
				aws.ToString(vol.Volume.OntapConfiguration.StorageVirtualMachineId))
		})
	}
}

func TestSnapmirrorRelationshipLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, client *fsxsdk.Client, vol *types.Volume, fsID string)
		name string
	}{
		{
			name: "create_update_delete",
			run: func(t *testing.T, client *fsxsdk.Client, vol *types.Volume, fsID string) {
				t.Helper()

				policy, err := client.CreateSnapmirrorPolicy(t.Context(), &fsxsdk.CreateSnapmirrorPolicyInput{
					Name: aws.String("rp"), FileSystemId: aws.String(fsID),
				})
				require.NoError(t, err)
				policyID := aws.ToString(policy.SnapmirrorPolicy.SnapmirrorPolicyId)

				created, err := client.CreateSnapmirrorRelationship(
					t.Context(),
					&fsxsdk.CreateSnapmirrorRelationshipInput{
						Source:      &types.CreateSnapmirrorSource{Path: aws.String("srcsvm:srcvol")},
						Destination: &types.CreateSnapmirrorDestination{VolumeId: vol.VolumeId},
						PolicyId:    aws.String(policyID),
					},
				)
				require.NoError(t, err)

				r := created.SnapmirrorRelationship
				id := aws.ToString(r.SnapmirrorRelationshipId)
				assert.Equal(t, types.SnapmirrorRelationshipLifecycleCreated, r.Lifecycle)
				assert.Equal(t, types.SnapmirrorRelationshipStateSnapmirrored, r.State)
				assert.Equal(t, "rp", aws.ToString(r.SnapmirrorPolicy.PolicyName))
				assert.Equal(t, "rel-svm:rel", aws.ToString(r.Destination.Path))
				assert.Equal(t, fsID, aws.ToString(r.FileSystemId))

				_, err = client.DeleteSnapmirrorPolicy(
					t.Context(),
					&fsxsdk.DeleteSnapmirrorPolicyInput{SnapmirrorPolicyId: aws.String(policyID)},
				)
				require.Error(t, err)
				assert.Equal(t, "BadRequest", apiCode(t, err))

				byVol, err := client.DescribeSnapmirrorRelationships(
					t.Context(),
					&fsxsdk.DescribeSnapmirrorRelationshipsInput{
						Filters: []types.SnapmirrorRelationshipFilter{
							{
								Name:   types.SnapmirrorRelationshipFilterNameDestinationVolumeId,
								Values: []string{aws.ToString(vol.VolumeId)},
							},
						},
					},
				)
				require.NoError(t, err)
				require.Len(t, byVol.SnapmirrorRelationships, 1)

				upd, err := client.UpdateSnapmirrorRelationship(t.Context(), &fsxsdk.UpdateSnapmirrorRelationshipInput{
					SnapmirrorRelationshipId: aws.String(id),
					State:                    types.UpdatableSnapmirrorRelationshipStatePaused,
					ThrottleInKbps:           aws.Int64(50),
					TransferSchedule:         aws.String("daily"),
				})
				require.NoError(t, err)
				assert.Equal(t, types.SnapmirrorRelationshipStatePaused, upd.SnapmirrorRelationship.State)
				assert.EqualValues(t, 50, aws.ToInt64(upd.SnapmirrorRelationship.ThrottleInKbps))

				del, err := client.DeleteSnapmirrorRelationship(t.Context(), &fsxsdk.DeleteSnapmirrorRelationshipInput{
					SnapmirrorRelationshipId: aws.String(id),
				})
				require.NoError(t, err)
				assert.Equal(t, types.SnapmirrorRelationshipLifecycleDeleting, del.Lifecycle)

				_, err = client.DeleteSnapmirrorPolicy(
					t.Context(),
					&fsxsdk.DeleteSnapmirrorPolicyInput{SnapmirrorPolicyId: aws.String(policyID)},
				)
				require.NoError(t, err)
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *fsxsdk.Client, vol *types.Volume, _ string) {
				t.Helper()

				cases := []struct {
					in   *fsxsdk.CreateSnapmirrorRelationshipInput
					name string
					code string
				}{
					{&fsxsdk.CreateSnapmirrorRelationshipInput{
						Source:      &types.CreateSnapmirrorSource{Path: aws.String("nocolon")},
						Destination: &types.CreateSnapmirrorDestination{VolumeId: vol.VolumeId},
					}, "bad_source_path", "BadRequest"},
					{&fsxsdk.CreateSnapmirrorRelationshipInput{
						Source: &types.CreateSnapmirrorSource{Path: aws.String("a:b")},
						Destination: &types.CreateSnapmirrorDestination{
							VolumeId: aws.String("fsvol-0123456789abcdef0"),
						},
					}, "missing_volume", "VolumeNotFound"},
					{&fsxsdk.CreateSnapmirrorRelationshipInput{
						Source:      &types.CreateSnapmirrorSource{Path: aws.String("a:b")},
						Destination: &types.CreateSnapmirrorDestination{VolumeId: vol.VolumeId},
						PolicyId:    aws.String("nope"),
					}, "missing_policy", "SnapmirrorPolicyNotFound"},
				}
				for _, tc := range cases {
					_, err := client.CreateSnapmirrorRelationship(t.Context(), tc.in)
					require.Error(t, err, tc.name)
					assert.Equal(t, tc.code, apiCode(t, err), tc.name)
				}

				ok := func() *fsxsdk.CreateSnapmirrorRelationshipInput {
					return &fsxsdk.CreateSnapmirrorRelationshipInput{
						Source:      &types.CreateSnapmirrorSource{Path: aws.String("a:b")},
						Destination: &types.CreateSnapmirrorDestination{VolumeId: vol.VolumeId},
					}
				}
				_, err := client.CreateSnapmirrorRelationship(t.Context(), ok())
				require.NoError(t, err)
				_, err = client.CreateSnapmirrorRelationship(t.Context(), ok())
				assert.Equal(t, "BadRequest", apiCode(t, err))

				_, err = client.UpdateSnapmirrorRelationship(t.Context(), &fsxsdk.UpdateSnapmirrorRelationshipInput{
					SnapmirrorRelationshipId: aws.String("x"),
				})
				assert.Equal(t, "SnapmirrorRelationshipNotFound", apiCode(t, err))
			},
		},
		{
			name: "cascade_on_volume_delete",
			run: func(t *testing.T, client *fsxsdk.Client, vol *types.Volume, _ string) {
				t.Helper()

				_, err := client.CreateSnapmirrorRelationship(t.Context(), &fsxsdk.CreateSnapmirrorRelationshipInput{
					Source:      &types.CreateSnapmirrorSource{Path: aws.String("a:b")},
					Destination: &types.CreateSnapmirrorDestination{VolumeId: vol.VolumeId},
				})
				require.NoError(t, err)

				_, err = client.DeleteVolume(t.Context(), &fsxsdk.DeleteVolumeInput{VolumeId: vol.VolumeId})
				require.NoError(t, err)

				out, err := client.DescribeSnapmirrorRelationships(
					t.Context(),
					&fsxsdk.DescribeSnapmirrorRelationshipsInput{},
				)
				require.NoError(t, err)
				assert.Empty(t, out.SnapmirrorRelationships)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, client := newProtectionClient(t)
			created := createTestOntapVolume(t, client, "rel")
			tt.run(t, client, created.Volume, aws.ToString(created.Volume.FileSystemId))
		})
	}
}

func TestSnapshotPolicyLifecycle(t *testing.T) {
	t.Parallel()

	sched := func(name string) types.SnapshotPolicySchedule {
		return types.SnapshotPolicySchedule{
			Name:  aws.String(name),
			Count: aws.Int32(5),
			RetentionPeriod: &types.SnapshotPolicyRetentionPeriod{
				Type:  types.SnapshotPolicyRetentionPeriodTypeDays,
				Value: aws.Int32(7),
			},
		}
	}

	tests := []struct {
		run  func(t *testing.T, client *fsxsdk.Client, fsID, svmID string)
		name string
	}{
		{
			name: "create_update_delete",
			run: func(t *testing.T, client *fsxsdk.Client, fsID, svmID string) {
				t.Helper()

				created, err := client.CreateSnapshotPolicy(t.Context(), &fsxsdk.CreateSnapshotPolicyInput{
					Name:         aws.String("sp"),
					FileSystemId: aws.String(fsID),
					Schedules:    []types.SnapshotPolicySchedule{sched("hourly")},
				})
				require.NoError(t, err)

				p := created.SnapshotPolicy
				id := aws.ToString(p.SnapshotPolicyId)
				assert.True(t, aws.ToBool(p.Enabled))
				assert.Equal(t, types.SnapshotPolicyScopeFilesystem, p.Scope)
				require.Len(t, p.Schedules, 1)
				assert.EqualValues(t, 7, aws.ToInt32(p.Schedules[0].RetentionPeriod.Value))

				_, err = client.CreateSnapshotPolicy(t.Context(), &fsxsdk.CreateSnapshotPolicyInput{
					Name:                    aws.String("sp"),
					StorageVirtualMachineId: aws.String(svmID),
					Enabled:                 aws.Bool(false),
					Schedules:               []types.SnapshotPolicySchedule{sched("daily")},
				})
				require.NoError(t, err)

				all, err := client.DescribeSnapshotPolicies(
					t.Context(),
					&fsxsdk.DescribeSnapshotPoliciesInput{MaxResults: aws.Int32(1)},
				)
				require.NoError(t, err)
				require.Len(t, all.SnapshotPolicies, 1)
				require.NotNil(t, all.NextToken)

				page2, err := client.DescribeSnapshotPolicies(t.Context(), &fsxsdk.DescribeSnapshotPoliciesInput{
					MaxResults: aws.Int32(1), NextToken: all.NextToken,
				})
				require.NoError(t, err)
				require.Len(t, page2.SnapshotPolicies, 1)
				assert.Nil(t, page2.NextToken)

				upd, err := client.UpdateSnapshotPolicy(t.Context(), &fsxsdk.UpdateSnapshotPolicyInput{
					SnapshotPolicyId: aws.String(id), Enabled: aws.Bool(false),
				})
				require.NoError(t, err)
				assert.False(t, aws.ToBool(upd.SnapshotPolicy.Enabled))

				del, err := client.DeleteSnapshotPolicy(
					t.Context(),
					&fsxsdk.DeleteSnapshotPolicyInput{SnapshotPolicyId: aws.String(id)},
				)
				require.NoError(t, err)
				assert.Equal(t, types.SnapshotPolicyLifecycleDeleting, del.Lifecycle)
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *fsxsdk.Client, fsID, _ string) {
				t.Helper()

				infinite := sched("x")
				infinite.RetentionPeriod = &types.SnapshotPolicyRetentionPeriod{
					Type: types.SnapshotPolicyRetentionPeriodTypeInfinite, Value: aws.Int32(1),
				}

				cases := []struct {
					in   *fsxsdk.CreateSnapshotPolicyInput
					name string
					code string
				}{
					{&fsxsdk.CreateSnapshotPolicyInput{
						Name: aws.String(
							"a",
						),
						FileSystemId: aws.String(fsID),
						Schedules:    []types.SnapshotPolicySchedule{},
					}, "no_schedules", "BadRequest"},
					{&fsxsdk.CreateSnapshotPolicyInput{
						Name: aws.String("a"), Schedules: []types.SnapshotPolicySchedule{sched("x")},
					}, "no_scope", "BadRequest"},
					{&fsxsdk.CreateSnapshotPolicyInput{
						Name: aws.String(
							"a",
						),
						FileSystemId: aws.String(fsID),
						Schedules:    []types.SnapshotPolicySchedule{infinite},
					}, "infinite_with_value", "BadRequest"},
					{&fsxsdk.CreateSnapshotPolicyInput{
						Name: aws.String("a"), FileSystemId: aws.String("fs-0123456789abcdef0"),
						Schedules: []types.SnapshotPolicySchedule{sched("x")},
					}, "missing_fs", "FileSystemNotFound"},
				}
				for _, tc := range cases {
					_, err := client.CreateSnapshotPolicy(t.Context(), tc.in)
					require.Error(t, err, tc.name)
					assert.Equal(t, tc.code, apiCode(t, err), tc.name)
				}

				_, err := client.DeleteSnapshotPolicy(
					t.Context(),
					&fsxsdk.DeleteSnapshotPolicyInput{SnapshotPolicyId: aws.String("x")},
				)
				assert.Equal(t, "SnapshotPolicyNotFound", apiCode(t, err))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, client := newProtectionClient(t)
			vol := createTestOntapVolume(t, client, "pol")
			tt.run(t, client, aws.ToString(vol.Volume.FileSystemId),
				aws.ToString(vol.Volume.OntapConfiguration.StorageVirtualMachineId))
		})
	}
}

func TestStorageVirtualMachinePeerLifecycle(t *testing.T) {
	t.Parallel()

	apps := []types.StorageVirtualMachinePeerApplication{types.StorageVirtualMachinePeerApplicationSnapmirror}

	tests := []struct {
		run  func(t *testing.T, client *fsxsdk.Client, svmID string)
		name string
	}{
		{
			name: "same_cluster_suspend_resume_delete",
			run: func(t *testing.T, client *fsxsdk.Client, svmID string) {
				t.Helper()

				created, err := client.CreateStorageVirtualMachinePeer(
					t.Context(),
					&fsxsdk.CreateStorageVirtualMachinePeerInput{
						StorageVirtualMachineId: aws.String(svmID),
						PeerSvmName:             aws.String("other"),
						Applications:            apps,
						PeerSvmAlias:            aws.String("alias"),
					},
				)
				require.NoError(t, err)

				p := created.StorageVirtualMachinePeer
				id := aws.ToString(p.StorageVirtualMachinePeerId)
				assert.Equal(t, types.StorageVirtualMachinePeerStatePeered, p.State)
				assert.Equal(t, types.StorageVirtualMachinePeerLifecycleCreated, p.Lifecycle)

				susp, err := client.UpdateStorageVirtualMachinePeer(
					t.Context(),
					&fsxsdk.UpdateStorageVirtualMachinePeerInput{
						StorageVirtualMachinePeerId: aws.String(id),
						State:                       types.StorageVirtualMachinePeerUpdateStateSuspended,
						Applications: []types.StorageVirtualMachinePeerApplication{
							types.StorageVirtualMachinePeerApplicationFlexcache,
						},
						PeerSvmAlias: aws.String("renamed"),
					},
				)
				require.NoError(t, err)
				assert.Equal(t, types.StorageVirtualMachinePeerStateSuspended, susp.StorageVirtualMachinePeer.State)
				assert.Equal(t, "renamed", aws.ToString(susp.StorageVirtualMachinePeer.PeerSvmAlias))
				assert.Equal(
					t,
					[]types.StorageVirtualMachinePeerApplication{types.StorageVirtualMachinePeerApplicationFlexcache},
					susp.StorageVirtualMachinePeer.Applications,
				)

				_, err = client.UpdateStorageVirtualMachinePeer(
					t.Context(),
					&fsxsdk.UpdateStorageVirtualMachinePeerInput{
						StorageVirtualMachinePeerId: aws.String(id),
						State:                       types.StorageVirtualMachinePeerUpdateStateRejected,
					},
				)
				require.Error(t, err)
				assert.Equal(t, "BadRequest", apiCode(t, err))

				back, err := client.UpdateStorageVirtualMachinePeer(
					t.Context(),
					&fsxsdk.UpdateStorageVirtualMachinePeerInput{
						StorageVirtualMachinePeerId: aws.String(id),
						State:                       types.StorageVirtualMachinePeerUpdateStatePeered,
					},
				)
				require.NoError(t, err)
				assert.Equal(t, types.StorageVirtualMachinePeerStatePeered, back.StorageVirtualMachinePeer.State)

				del, err := client.DeleteStorageVirtualMachinePeer(
					t.Context(),
					&fsxsdk.DeleteStorageVirtualMachinePeerInput{
						StorageVirtualMachinePeerId: aws.String(id),
					},
				)
				require.NoError(t, err)
				assert.Equal(t, types.StorageVirtualMachinePeerLifecycleDeleting, del.Lifecycle)
			},
		},
		{
			name: "remote_cluster_initiated_then_rejected",
			run: func(t *testing.T, client *fsxsdk.Client, svmID string) {
				t.Helper()

				created, err := client.CreateStorageVirtualMachinePeer(
					t.Context(),
					&fsxsdk.CreateStorageVirtualMachinePeerInput{
						StorageVirtualMachineId: aws.String(svmID),
						PeerSvmName:             aws.String("other"),
						PeerClusterName:         aws.String("remote"),
						Applications:            apps,
					},
				)
				require.NoError(t, err)
				assert.Equal(t, types.StorageVirtualMachinePeerStateInitiated, created.StorageVirtualMachinePeer.State)

				rej, err := client.UpdateStorageVirtualMachinePeer(
					t.Context(),
					&fsxsdk.UpdateStorageVirtualMachinePeerInput{
						StorageVirtualMachinePeerId: created.StorageVirtualMachinePeer.StorageVirtualMachinePeerId,
						State:                       types.StorageVirtualMachinePeerUpdateStateRejected,
					},
				)
				require.NoError(t, err)
				assert.Equal(t, types.StorageVirtualMachinePeerStateRejected, rej.StorageVirtualMachinePeer.State)

				desc, err := client.DescribeStorageVirtualMachinePeers(
					t.Context(),
					&fsxsdk.DescribeStorageVirtualMachinePeersInput{
						Filters: []types.StorageVirtualMachinePeerFilter{
							{
								Name:   types.StorageVirtualMachinePeerFilterNameStorageVirtualMachineId,
								Values: []string{svmID},
							},
						},
					},
				)
				require.NoError(t, err)
				assert.Len(t, desc.StorageVirtualMachinePeers, 1)
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *fsxsdk.Client, svmID string) {
				t.Helper()

				_, err := client.CreateStorageVirtualMachinePeer(
					t.Context(),
					&fsxsdk.CreateStorageVirtualMachinePeerInput{
						StorageVirtualMachineId: aws.String(svmID), PeerSvmName: aws.String("o"),
						Applications: []types.StorageVirtualMachinePeerApplication{},
					},
				)
				assert.Equal(t, "BadRequest", apiCode(t, err))

				_, err = client.CreateStorageVirtualMachinePeer(
					t.Context(),
					&fsxsdk.CreateStorageVirtualMachinePeerInput{
						StorageVirtualMachineId: aws.String(
							"svm-0123456789abcdef0",
						),
						PeerSvmName:  aws.String("o"),
						Applications: apps,
					},
				)
				assert.Equal(t, "StorageVirtualMachineNotFound", apiCode(t, err))

				_, err = client.DeleteStorageVirtualMachinePeer(
					t.Context(),
					&fsxsdk.DeleteStorageVirtualMachinePeerInput{
						StorageVirtualMachinePeerId: aws.String("x"),
					},
				)
				assert.Equal(t, "StorageVirtualMachinePeerNotFound", apiCode(t, err))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, client := newProtectionClient(t)
			vol := createTestOntapVolume(t, client, "peer")
			tt.run(t, client, aws.ToString(vol.Volume.OntapConfiguration.StorageVirtualMachineId))
		})
	}
}

func TestOntapProtectionPersistenceAndCascade(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		deleteFS     bool
		wantPolicies int
	}{
		{name: "delete_svm", wantPolicies: 1},
		{name: "delete_file_system", deleteFS: true, wantPolicies: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, client := newProtectionClient(t)
			created := createTestOntapVolume(t, client, "cas")
			fsID := aws.ToString(created.Volume.FileSystemId)
			svmID := aws.ToString(created.Volume.OntapConfiguration.StorageVirtualMachineId)
			schedules := []types.SnapshotPolicySchedule{{Name: aws.String("hourly"), Count: aws.Int32(1)}}

			_, err := client.CreateSnapshotPolicy(t.Context(), &fsxsdk.CreateSnapshotPolicyInput{
				Name: aws.String("fs-pol"), FileSystemId: aws.String(fsID), Schedules: schedules,
			})
			require.NoError(t, err)

			_, err = client.CreateSnapshotPolicy(t.Context(), &fsxsdk.CreateSnapshotPolicyInput{
				Name: aws.String("svm-pol"), StorageVirtualMachineId: aws.String(svmID), Schedules: schedules,
			})
			require.NoError(t, err)

			_, err = client.CreateStorageVirtualMachinePeer(t.Context(), &fsxsdk.CreateStorageVirtualMachinePeerInput{
				StorageVirtualMachineId: aws.String(svmID),
				PeerSvmName:             aws.String("other"),
				Applications: []types.StorageVirtualMachinePeerApplication{
					types.StorageVirtualMachinePeerApplicationSnapmirror,
				},
			})
			require.NoError(t, err)

			restored := fsx.NewInMemoryBackend("000000000000", "us-east-1")
			require.NoError(t, restored.Restore(t.Context(), b.Snapshot(t.Context())))

			restoredClient := newTestFSxClient(t, fsx.NewHandler(restored))
			peers, err := restoredClient.DescribeStorageVirtualMachinePeers(
				t.Context(),
				&fsxsdk.DescribeStorageVirtualMachinePeersInput{},
			)
			require.NoError(t, err)
			assert.Len(t, peers.StorageVirtualMachinePeers, 1)

			pols, err := restoredClient.DescribeSnapshotPolicies(t.Context(), &fsxsdk.DescribeSnapshotPoliciesInput{})
			require.NoError(t, err)
			assert.Len(t, pols.SnapshotPolicies, 2)

			_, err = client.DeleteVolume(t.Context(), &fsxsdk.DeleteVolumeInput{VolumeId: created.Volume.VolumeId})
			require.NoError(t, err)

			_, err = client.DeleteStorageVirtualMachine(t.Context(), &fsxsdk.DeleteStorageVirtualMachineInput{
				StorageVirtualMachineId: aws.String(svmID),
			})
			require.NoError(t, err)

			if tt.deleteFS {
				_, err = client.DeleteFileSystem(
					t.Context(),
					&fsxsdk.DeleteFileSystemInput{FileSystemId: aws.String(fsID)},
				)
				require.NoError(t, err)
			}

			policies, err := client.DescribeSnapshotPolicies(t.Context(), &fsxsdk.DescribeSnapshotPoliciesInput{})
			require.NoError(t, err)
			assert.Len(t, policies.SnapshotPolicies, tt.wantPolicies)

			svmPeers, err := client.DescribeStorageVirtualMachinePeers(
				t.Context(),
				&fsxsdk.DescribeStorageVirtualMachinePeersInput{},
			)
			require.NoError(t, err)
			assert.Empty(t, svmPeers.StorageVirtualMachinePeers)
		})
	}
}
