package sagemaker_test

import (
	"testing"
	"testing/synctest"

	"github.com/aws/aws-sdk-go-v2/aws"
	sagemakersdk "github.com/aws/aws-sdk-go-v2/service/sagemaker"
	smtypes "github.com/aws/aws-sdk-go-v2/service/sagemaker/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const monitorRole = "arn:aws:iam::000000000000:role/monitor"

func monitorInput(name string) *sagemakersdk.CreateModelMonitorConfigInput {
	return &sagemakersdk.CreateModelMonitorConfigInput{
		ModelMonitorConfigName: aws.String(name),
		RoleArn:                aws.String(monitorRole),
		MonitoringSource: &smtypes.MonitoringSourceMemberSageMakerEndpoint{
			Value: smtypes.SageMakerEndpointSource{EndpointName: aws.String("ep")},
		},
		ScheduleConfig: &smtypes.ModelMonitorScheduleConfig{ScheduleExpression: aws.String("rate(1 hour)")},
		EvaluationConfig: &smtypes.EvaluationConfigMemberEvalCriteria{Value: smtypes.EvalCriteriaConfig{
			EvalCriteriaArn:     aws.String("arn:aws:sagemaker:us-east-1:000000000000:hub-content/crit"),
			EvalCriteriaVersion: aws.String("1.0.0"),
			Sampling:            &smtypes.ModelMonitorSampling{SamplingPercentage: aws.Float64(10)},
		}},
		Tags: []smtypes.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
	}
}

func TestModelMonitorConfigLifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, client *sagemakersdk.Client)
		name string
	}{
		{
			name: "create get update list",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				created, err := client.CreateModelMonitorConfig(t.Context(), monitorInput("mm"))
				require.NoError(t, err)

				got, err := client.GetModelMonitorConfig(t.Context(), &sagemakersdk.GetModelMonitorConfigInput{
					ModelMonitorConfigNameOrArn: created.ModelMonitorConfigArn,
				})
				require.NoError(t, err)
				assert.Equal(t, smtypes.ModelMonitorConfigStatusActive, got.Status)
				assert.EqualValues(t, 1, aws.ToInt64(got.Version))

				src, ok := got.MonitoringSource.(*smtypes.MonitoringSourceMemberSageMakerEndpoint)
				require.True(t, ok)
				assert.Equal(t, "ep", aws.ToString(src.Value.EndpointName))
				_, ok = got.EvaluationConfig.(*smtypes.EvaluationConfigMemberEvalCriteria)
				assert.True(t, ok)

				upd, err := client.UpdateModelMonitorConfig(t.Context(), &sagemakersdk.UpdateModelMonitorConfigInput{
					ModelMonitorConfigNameOrArn: aws.String("mm"),
					Enabled:                     aws.Bool(false),
					ScheduleConfig: &smtypes.ModelMonitorScheduleConfig{
						ScheduleExpression: aws.String("cron(0 * * * ? *)"),
					},
				})
				require.NoError(t, err)
				assert.Equal(t, smtypes.ModelMonitorConfigStatusInactive, upd.Status)
				assert.EqualValues(t, 2, aws.ToInt64(upd.Version))

				list, err := client.ListModelMonitorConfigs(t.Context(), &sagemakersdk.ListModelMonitorConfigsInput{
					TargetName: aws.String("ep"), TargetType: smtypes.ModelMonitorTargetTypeSagemakerEndpoint,
				})
				require.NoError(t, err)
				require.Len(t, list.ModelMonitorConfigSummaries, 1)
				assert.Equal(t, "ep", aws.ToString(list.ModelMonitorConfigSummaries[0].Target.TargetName))

				other, err := client.ListModelMonitorConfigs(t.Context(), &sagemakersdk.ListModelMonitorConfigsInput{
					TargetName: aws.String("ep"), TargetType: smtypes.ModelMonitorTargetTypeBedrockModel,
				})
				require.NoError(t, err)
				assert.Empty(t, other.ModelMonitorConfigSummaries)

				tags, err := client.ListTags(
					t.Context(),
					&sagemakersdk.ListTagsInput{ResourceArn: created.ModelMonitorConfigArn},
				)
				require.NoError(t, err)
				assert.Len(t, tags.Tags, 1)
			},
		},
		{
			name: "idempotent create and update",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				in := monitorInput("idem")
				in.ClientToken = aws.String("tok")
				first, err := client.CreateModelMonitorConfig(t.Context(), in)
				require.NoError(t, err)
				second, err := client.CreateModelMonitorConfig(t.Context(), in)
				require.NoError(t, err)
				assert.Equal(t, aws.ToString(first.ModelMonitorConfigArn), aws.ToString(second.ModelMonitorConfigArn))

				up := &sagemakersdk.UpdateModelMonitorConfigInput{
					ModelMonitorConfigNameOrArn: aws.String(
						"idem",
					),
					Enabled:     aws.Bool(false),
					ClientToken: aws.String("u1"),
				}
				a, err := client.UpdateModelMonitorConfig(t.Context(), up)
				require.NoError(t, err)
				b, err := client.UpdateModelMonitorConfig(t.Context(), up)
				require.NoError(t, err)
				assert.Equal(t, aws.ToInt64(a.Version), aws.ToInt64(b.Version))

				in.RoleArn = aws.String(monitorRole + "2")
				_, err = client.CreateModelMonitorConfig(t.Context(), in)
				requireAPIError(t, err, "ValidationException")
			},
		},
		{
			name: "validation",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				in := monitorInput("bad")
				in.ScheduleConfig = &smtypes.ModelMonitorScheduleConfig{ScheduleExpression: aws.String("every day")}
				_, err := client.CreateModelMonitorConfig(t.Context(), in)
				requireAPIError(t, err, "ValidationException")

				in = monitorInput("bad")
				in.EvaluationConfig = &smtypes.EvaluationConfigMemberEvalCriteria{Value: smtypes.EvalCriteriaConfig{
					EvalCriteriaArn: aws.String(
						"arn",
					),
					Sampling: &smtypes.ModelMonitorSampling{SamplingPercentage: aws.Float64(500)},
				}}
				_, err = client.CreateModelMonitorConfig(t.Context(), in)
				requireAPIError(t, err, "ValidationException")

				_, err = client.CreateModelMonitorConfig(t.Context(), monitorInput("ok"))
				require.NoError(t, err)
				_, err = client.CreateModelMonitorConfig(t.Context(), monitorInput("ok"))
				requireAPIError(t, err, "ResourceInUse")

				_, err = client.GetModelMonitorConfig(t.Context(), &sagemakersdk.GetModelMonitorConfigInput{
					ModelMonitorConfigNameOrArn: aws.String("ghost"),
				})
				requireAPIError(t, err, "ResourceNotFound")
			},
		},
		{
			name: "delete is asynchronous",
			run: func(t *testing.T, client *sagemakersdk.Client) {
				t.Helper()

				_, err := client.CreateModelMonitorConfig(t.Context(), monitorInput("gone"))
				require.NoError(t, err)

				_, err = client.DeleteModelMonitorConfig(t.Context(), &sagemakersdk.DeleteModelMonitorConfigInput{
					ModelMonitorConfigNameOrArn: aws.String("gone"),
				})
				require.NoError(t, err)

				eventually(t, func() bool {
					list, listErr := client.ListModelMonitorConfigs(
						t.Context(),
						&sagemakersdk.ListModelMonitorConfigsInput{
							TargetName: aws.String("ep"), TargetType: smtypes.ModelMonitorTargetTypeSagemakerEndpoint,
						},
					)

					return listErr == nil && len(list.ModelMonitorConfigSummaries) == 0
				})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				tt.run(t, newFastClient(t))
			})
		})
	}
}
