package elasticsearch_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	elasticsearchsdk "github.com/aws/aws-sdk-go-v2/service/elasticsearchservice"
	"github.com/aws/aws-sdk-go-v2/service/elasticsearchservice/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/elasticsearch"
)

const (
	cloneSource = "7.4"
	cloneTarget = "7.10"
)

func startClonedUpgrade(
	t *testing.T,
	client *elasticsearchsdk.Client,
	hours *int32,
) *elasticsearchsdk.UpgradeElasticsearchDomainOutput {
	t.Helper()

	opts := &types.ClonedBlueGreenOptions{}
	if hours != nil {
		opts.RetentionOptions = &types.RetentionOptionsMemberRetentionInHours{Value: *hours}
	}

	out, err := client.UpgradeElasticsearchDomain(t.Context(), &elasticsearchsdk.UpgradeElasticsearchDomainInput{
		DomainName: aws.String("clone"), TargetVersion: aws.String(cloneTarget),
		DeploymentStrategyOptions: &types.DeploymentStrategyOverrideOptions{
			DeploymentStrategy: types.DeploymentStrategyOverrideClonedBlueGreen, ClonedBlueGreenOptions: opts,
		},
	})
	require.NoError(t, err)

	return out
}

func newCloneDomain(t *testing.T) (*elasticsearch.InMemoryBackend, *elasticsearchsdk.Client) {
	t.Helper()

	b, client := newCloneClient(t)

	_, err := client.CreateElasticsearchDomain(t.Context(), &elasticsearchsdk.CreateElasticsearchDomainInput{
		DomainName: aws.String("clone"), ElasticsearchVersion: aws.String(cloneSource),
	})
	require.NoError(t, err)

	return b, client
}

func domainVersion(t *testing.T, client *elasticsearchsdk.Client) (string, bool) {
	t.Helper()

	out, err := client.DescribeElasticsearchDomain(t.Context(), &elasticsearchsdk.DescribeElasticsearchDomainInput{
		DomainName: aws.String("clone"),
	})
	require.NoError(t, err)

	return aws.ToString(out.DomainStatus.ElasticsearchVersion), aws.ToBool(out.DomainStatus.UpgradeProcessing)
}

func TestUpdateCloneLifecycle(t *testing.T) {
	t.Parallel()

	_, client := newCloneDomain(t)

	started := startClonedUpgrade(t, client, aws.Int32(48))
	require.NotNil(t, started.DeploymentStrategyOptions)
	require.NotNil(t, started.ChangeProgressDetails)

	version, processing := domainVersion(t, client)
	assert.Equal(t, cloneSource, version)
	assert.True(t, processing)

	progress, err := client.DescribeDomainChangeProgress(
		t.Context(),
		&elasticsearchsdk.DescribeDomainChangeProgressInput{
			DomainName: aws.String("clone"),
		},
	)
	require.NoError(t, err)

	det := progress.ChangeProgressStatus.ClonedBlueGreenUpgradeDetails
	require.NotNil(t, det)
	assert.EqualValues(t, 48, aws.ToInt32(det.RetentionInHours))
	assert.EqualValues(t, 0, det.TrafficSplit.CloneReadTrafficPercent)
	assert.EqualValues(t, 100, det.TrafficSplit.PrimaryReadTrafficPercent)
	assert.Nil(t, det.ScheduledAction)

	split, err := client.UpdateClone(t.Context(), &elasticsearchsdk.UpdateCloneInput{
		DomainName: aws.String("clone"),
		TrafficSplitOptions: &types.TrafficSplitRequestOptions{
			Strategy: types.TrafficStrategyShiftReadTrafficPercent, CloneReadTrafficPercent: 30,
		},
	})
	require.NoError(t, err)
	assert.NotEmpty(t, aws.ToString(split.ChangeId))
	assert.Equal(t, "clone", aws.ToString(split.DomainName))
	assert.EqualValues(t, 30, split.TrafficSplitOptions.Current.CloneReadTrafficPercent)
	assert.EqualValues(t, 70, split.TrafficSplitOptions.Target.PrimaryReadTrafficPercent)
	assert.Equal(t, types.TrafficSplitStatusCompleted, split.TrafficSplitOptions.Status)
	assert.Nil(t, split.CutoverOptions)

	progress, err = client.DescribeDomainChangeProgress(
		t.Context(),
		&elasticsearchsdk.DescribeDomainChangeProgressInput{
			DomainName: aws.String("clone"),
		},
	)
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(split.ChangeId), aws.ToString(progress.ChangeProgressStatus.ChangeId))
	assert.EqualValues(
		t,
		30,
		progress.ChangeProgressStatus.ClonedBlueGreenUpgradeDetails.TrafficSplit.CloneReadTrafficPercent,
	)

	cut, err := client.UpdateClone(t.Context(), &elasticsearchsdk.UpdateCloneInput{
		DomainName:     aws.String("clone"),
		CutoverOptions: &types.CutoverRequestOptions{Target: types.CutoverTargetClonedCluster},
	})
	require.NoError(t, err)
	assert.Equal(t, types.CutoverStatusCompleted, cut.CutoverOptions.Status)
	assert.Equal(t, types.CutoverTargetClonedCluster, cut.CutoverOptions.Target)

	hours, ok := cut.RetentionOptions.(*types.RetentionOptionsMemberRetentionInHours)
	require.True(t, ok)
	assert.EqualValues(t, 48, hours.Value)

	version, processing = domainVersion(t, client)
	assert.Equal(t, cloneTarget, version)
	assert.True(t, processing)

	progress, err = client.DescribeDomainChangeProgress(
		t.Context(),
		&elasticsearchsdk.DescribeDomainChangeProgressInput{
			DomainName: aws.String("clone"),
		},
	)
	require.NoError(t, err)

	det = progress.ChangeProgressStatus.ClonedBlueGreenUpgradeDetails
	require.NotNil(t, det.ScheduledAction)
	assert.Equal(t, types.ClonedBlueGreenScheduledActionTypeDeletePrimaryCluster, det.ScheduledAction.Action)
	assert.EqualValues(t, 100, det.TrafficSplit.CloneReadTrafficPercent)

	_, err = client.UpdateClone(t.Context(), &elasticsearchsdk.UpdateCloneInput{
		DomainName:       aws.String("clone"),
		RetentionOptions: &types.RetentionOptionsMemberRetentionInHours{Value: 6},
	})
	require.NoError(t, err)

	_, err = client.UpdateClone(t.Context(), &elasticsearchsdk.UpdateCloneInput{
		DomainName: aws.String("clone"),
		RetentionOptions: &types.RetentionOptionsMemberRetentionAction{
			Value: types.RetentionActionDeletePrimaryCluster,
		},
	})
	require.NoError(t, err)

	version, processing = domainVersion(t, client)
	assert.Equal(t, cloneTarget, version)
	assert.False(t, processing)

	status, err := client.GetUpgradeStatus(
		t.Context(),
		&elasticsearchsdk.GetUpgradeStatusInput{DomainName: aws.String("clone")},
	)
	require.NoError(t, err)
	assert.Equal(t, types.UpgradeStatusSucceeded, status.StepStatus)

	_, err = client.UpdateClone(t.Context(), &elasticsearchsdk.UpdateCloneInput{
		DomainName:     aws.String("clone"),
		CutoverOptions: &types.CutoverRequestOptions{Target: types.CutoverTargetClonedCluster},
	})
	require.Error(t, err, "no upgrade left to update")
}

func TestUpdateCloneOutcomes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		in          func(*elasticsearchsdk.UpdateCloneInput)
		wantVersion string
		wantStatus  types.UpgradeStatus
		cutover     bool
	}{
		{
			name: "cutover to primary", wantVersion: cloneSource, wantStatus: types.UpgradeStatusFailed,
			in: func(i *elasticsearchsdk.UpdateCloneInput) {
				i.CutoverOptions = &types.CutoverRequestOptions{Target: types.CutoverTargetPrimaryCluster}
			},
		},
		{
			name: "rollback after cutover", wantVersion: cloneSource, wantStatus: types.UpgradeStatusFailed,
			cutover: true,
			in: func(i *elasticsearchsdk.UpdateCloneInput) {
				i.RetentionOptions = &types.RetentionOptionsMemberRetentionAction{
					Value: types.RetentionActionRollbackToPrimaryCluster,
				}
			},
		},
		{
			name: "delete primary after cutover", wantVersion: cloneTarget, wantStatus: types.UpgradeStatusSucceeded,
			cutover: true,
			in: func(i *elasticsearchsdk.UpdateCloneInput) {
				i.RetentionOptions = &types.RetentionOptionsMemberRetentionAction{
					Value: types.RetentionActionDeletePrimaryCluster,
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, client := newCloneDomain(t)
			startClonedUpgrade(t, client, nil)

			if tc.cutover {
				_, err := client.UpdateClone(t.Context(), &elasticsearchsdk.UpdateCloneInput{
					DomainName:     aws.String("clone"),
					CutoverOptions: &types.CutoverRequestOptions{Target: types.CutoverTargetClonedCluster},
				})
				require.NoError(t, err)
			}

			in := &elasticsearchsdk.UpdateCloneInput{DomainName: aws.String("clone")}
			tc.in(in)

			_, err := client.UpdateClone(t.Context(), in)
			require.NoError(t, err)

			version, processing := domainVersion(t, client)
			assert.Equal(t, tc.wantVersion, version)
			assert.False(t, processing)

			hist, err := client.GetUpgradeHistory(
				t.Context(),
				&elasticsearchsdk.GetUpgradeHistoryInput{DomainName: aws.String("clone")},
			)
			require.NoError(t, err)
			require.Len(t, hist.UpgradeHistories, 1)
			assert.Equal(t, tc.wantStatus, hist.UpgradeHistories[0].UpgradeStatus)
		})
	}
}

func TestUpdateCloneValidation(t *testing.T) {
	t.Parallel()

	shift := &types.TrafficSplitRequestOptions{
		Strategy:                types.TrafficStrategyShiftReadTrafficPercent,
		CloneReadTrafficPercent: 10,
	}
	cut := &types.CutoverRequestOptions{Target: types.CutoverTargetClonedCluster}

	tests := []struct {
		in      func(*elasticsearchsdk.UpdateCloneInput)
		name    string
		domain  string
		started bool
	}{
		{
			name:   "no upgrade",
			domain: "clone",
			in:     func(i *elasticsearchsdk.UpdateCloneInput) { i.TrafficSplitOptions = shift },
		},
		{
			name:    "unknown domain",
			domain:  "other",
			started: true,
			in:      func(i *elasticsearchsdk.UpdateCloneInput) { i.TrafficSplitOptions = shift },
		},
		{name: "no option", domain: "clone", started: true, in: func(*elasticsearchsdk.UpdateCloneInput) {}},
		{name: "two options", domain: "clone", started: true, in: func(i *elasticsearchsdk.UpdateCloneInput) {
			i.TrafficSplitOptions, i.CutoverOptions = shift, cut
		}},
		{name: "percent too high", domain: "clone", started: true, in: func(i *elasticsearchsdk.UpdateCloneInput) {
			i.TrafficSplitOptions = &types.TrafficSplitRequestOptions{
				Strategy:                types.TrafficStrategyShiftReadTrafficPercent,
				CloneReadTrafficPercent: 101,
			}
		}},
		{name: "bad strategy", domain: "clone", started: true, in: func(i *elasticsearchsdk.UpdateCloneInput) {
			i.TrafficSplitOptions = &types.TrafficSplitRequestOptions{Strategy: "bogus", CloneReadTrafficPercent: 5}
		}},
		{name: "bad cutover target", domain: "clone", started: true, in: func(i *elasticsearchsdk.UpdateCloneInput) {
			i.CutoverOptions = &types.CutoverRequestOptions{Target: "bogus"}
		}},
		{name: "zero hours", domain: "clone", started: true, in: func(i *elasticsearchsdk.UpdateCloneInput) {
			i.RetentionOptions = &types.RetentionOptionsMemberRetentionInHours{Value: 0}
		}},
		{name: "action before cutover", domain: "clone", started: true, in: func(i *elasticsearchsdk.UpdateCloneInput) {
			i.RetentionOptions = &types.RetentionOptionsMemberRetentionAction{
				Value: types.RetentionActionDeletePrimaryCluster,
			}
		}},
		{name: "bad action", domain: "clone", started: true, in: func(i *elasticsearchsdk.UpdateCloneInput) {
			i.RetentionOptions = &types.RetentionOptionsMemberRetentionAction{Value: "bogus"}
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, client := newCloneDomain(t)
			if tc.started {
				startClonedUpgrade(t, client, nil)
			}

			in := &elasticsearchsdk.UpdateCloneInput{DomainName: aws.String(tc.domain)}
			tc.in(in)

			_, err := client.UpdateClone(t.Context(), in)
			require.Error(t, err)
		})
	}
}

func TestUpgradeDomainClonedStart(t *testing.T) {
	t.Parallel()

	tests := []struct {
		strategy *types.DeploymentStrategyOverrideOptions
		name     string
		wantErr  bool
	}{
		{
			name:     "bad strategy",
			wantErr:  true,
			strategy: &types.DeploymentStrategyOverrideOptions{DeploymentStrategy: "bogus"},
		},
		{name: "retention action", wantErr: true, strategy: &types.DeploymentStrategyOverrideOptions{
			DeploymentStrategy: types.DeploymentStrategyOverrideClonedBlueGreen,
			ClonedBlueGreenOptions: &types.ClonedBlueGreenOptions{
				RetentionOptions: &types.RetentionOptionsMemberRetentionAction{
					Value: types.RetentionActionDeletePrimaryCluster,
				},
			},
		}},
		{name: "zero retention", wantErr: true, strategy: &types.DeploymentStrategyOverrideOptions{
			DeploymentStrategy: types.DeploymentStrategyOverrideClonedBlueGreen,
			ClonedBlueGreenOptions: &types.ClonedBlueGreenOptions{
				RetentionOptions: &types.RetentionOptionsMemberRetentionInHours{Value: 0},
			},
		}},
		{name: "default retention", strategy: &types.DeploymentStrategyOverrideOptions{
			DeploymentStrategy: types.DeploymentStrategyOverrideClonedBlueGreen,
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, client := newCloneDomain(t)

			_, err := client.UpgradeElasticsearchDomain(t.Context(), &elasticsearchsdk.UpgradeElasticsearchDomainInput{
				DomainName: aws.String(
					"clone",
				), TargetVersion: aws.String(cloneTarget), DeploymentStrategyOptions: tc.strategy,
			})
			if tc.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)

			progress, err := client.DescribeDomainChangeProgress(
				t.Context(),
				&elasticsearchsdk.DescribeDomainChangeProgressInput{
					DomainName: aws.String("clone"),
				},
			)
			require.NoError(t, err)
			assert.EqualValues(
				t,
				24,
				aws.ToInt32(progress.ChangeProgressStatus.ClonedBlueGreenUpgradeDetails.RetentionInHours),
			)
		})
	}
}

func TestUpgradeDomainClonedExclusive(t *testing.T) {
	t.Parallel()

	_, client := newCloneDomain(t)
	startClonedUpgrade(t, client, nil)

	_, err := client.UpgradeElasticsearchDomain(t.Context(), &elasticsearchsdk.UpgradeElasticsearchDomainInput{
		DomainName: aws.String("clone"), TargetVersion: aws.String(cloneTarget),
	})
	require.Error(t, err, "plain upgrade while a clone is active")

	_, err = client.UpgradeElasticsearchDomain(t.Context(), &elasticsearchsdk.UpgradeElasticsearchDomainInput{
		DomainName: aws.String("clone"), TargetVersion: aws.String(cloneTarget),
		DeploymentStrategyOptions: &types.DeploymentStrategyOverrideOptions{
			DeploymentStrategy: types.DeploymentStrategyOverrideClonedBlueGreen,
		},
	})
	require.Error(t, err, "second clone")

	_, err = client.UpgradeElasticsearchDomain(t.Context(), &elasticsearchsdk.UpgradeElasticsearchDomainInput{
		DomainName: aws.String("clone"), TargetVersion: aws.String(cloneTarget), PerformCheckOnly: aws.Bool(true),
		DeploymentStrategyOptions: &types.DeploymentStrategyOverrideOptions{
			DeploymentStrategy: types.DeploymentStrategyOverrideClonedBlueGreen,
		},
	})
	require.NoError(t, err, "check-only never starts a clone")
}

func TestUpdateCloneRetentionExpiry(t *testing.T) {
	t.Parallel()

	b, client := newCloneDomain(t)

	now := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)
	b.SetClock(func() time.Time { return now })

	startClonedUpgrade(t, client, aws.Int32(2))

	_, err := client.UpdateClone(t.Context(), &elasticsearchsdk.UpdateCloneInput{
		DomainName:     aws.String("clone"),
		CutoverOptions: &types.CutoverRequestOptions{Target: types.CutoverTargetClonedCluster},
	})
	require.NoError(t, err)

	now = now.Add(90 * time.Minute)

	progress, err := client.DescribeDomainChangeProgress(
		t.Context(),
		&elasticsearchsdk.DescribeDomainChangeProgressInput{
			DomainName: aws.String("clone"),
		},
	)
	require.NoError(t, err)
	assert.EqualValues(t, 1, aws.ToInt32(progress.ChangeProgressStatus.ClonedBlueGreenUpgradeDetails.RetentionInHours))

	now = now.Add(31 * time.Minute)

	progress, err = client.DescribeDomainChangeProgress(
		t.Context(),
		&elasticsearchsdk.DescribeDomainChangeProgressInput{
			DomainName: aws.String("clone"),
		},
	)
	require.NoError(t, err)
	assert.Nil(t, progress.ChangeProgressStatus.ClonedBlueGreenUpgradeDetails)

	hist, err := client.GetUpgradeHistory(
		t.Context(),
		&elasticsearchsdk.GetUpgradeHistoryInput{DomainName: aws.String("clone")},
	)
	require.NoError(t, err)
	assert.Equal(t, types.UpgradeStatusSucceeded, hist.UpgradeHistories[0].UpgradeStatus)
}

func TestUpdateCloneSurvivesRestore(t *testing.T) {
	t.Parallel()

	b, client := newCloneDomain(t)
	startClonedUpgrade(t, client, aws.Int32(12))

	_, err := client.UpdateClone(t.Context(), &elasticsearchsdk.UpdateCloneInput{
		DomainName: aws.String("clone"),
		TrafficSplitOptions: &types.TrafficSplitRequestOptions{
			Strategy: types.TrafficStrategyShiftReadTrafficPercent, CloneReadTrafficPercent: 40,
		},
	})
	require.NoError(t, err)

	snap := b.Snapshot(t.Context())

	b2, client2 := newCloneClient(t)
	require.NoError(t, b2.Restore(t.Context(), snap))

	progress, err := client2.DescribeDomainChangeProgress(
		t.Context(),
		&elasticsearchsdk.DescribeDomainChangeProgressInput{
			DomainName: aws.String("clone"),
		},
	)
	require.NoError(t, err)
	assert.EqualValues(
		t,
		40,
		progress.ChangeProgressStatus.ClonedBlueGreenUpgradeDetails.TrafficSplit.CloneReadTrafficPercent,
	)
}

func newCloneClient(t *testing.T) (*elasticsearch.InMemoryBackend, *elasticsearchsdk.Client) {
	t.Helper()

	b := elasticsearch.NewInMemoryBackend("123456789012", rtTestRegion)

	return b, newTestElasticsearchClient(t, elasticsearch.NewHandler(b))
}
