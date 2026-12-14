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

func TestUpdateTrainingPlan(t *testing.T) {
	t.Parallel()

	targets := func(names ...smtypes.SageMakerResourceName) []smtypes.SageMakerResourceName { return names }

	tests := []struct {
		run  func(t *testing.T, client *sagemakersdk.Client, planARN string)
		name string
	}{
		{
			name: "add then remove one target",
			run: func(t *testing.T, client *sagemakersdk.Client, planARN string) {
				t.Helper()

				added, err := client.UpdateTrainingPlan(t.Context(), &sagemakersdk.UpdateTrainingPlanInput{
					TrainingPlanArn: aws.String(planARN),
					TargetResources: targets(
						smtypes.SageMakerResourceNameTrainingJob,
						smtypes.SageMakerResourceNameHyperpodCluster,
						smtypes.SageMakerResourceNameEndpoint,
					),
				})
				require.NoError(t, err)
				assert.Len(t, added.TargetResources, 3)

				status := map[string]smtypes.ResourceAssociationStatus{}
				for _, a := range added.ResourceAssociations {
					status[string(a.TargetResource)] = a.Status
				}

				assert.Equal(
					t,
					smtypes.ResourceAssociationStatusPending,
					status[string(smtypes.SageMakerResourceNameEndpoint)],
				)

				eventually(t, func() bool {
					desc, descErr := client.DescribeTrainingPlan(
						t.Context(),
						&sagemakersdk.DescribeTrainingPlanInput{TrainingPlanName: aws.String("plan")},
					)
					if descErr != nil || len(desc.ResourceAssociations) != 3 {
						return false
					}

					for _, a := range desc.ResourceAssociations {
						if a.Status != smtypes.ResourceAssociationStatusActive {
							return false
						}
					}

					return true
				})

				_, err = client.UpdateTrainingPlan(t.Context(), &sagemakersdk.UpdateTrainingPlanInput{
					TrainingPlanArn: aws.String(planARN),
					TargetResources: targets(
						smtypes.SageMakerResourceNameTrainingJob,
						smtypes.SageMakerResourceNameEndpoint,
					),
				})
				require.NoError(t, err)

				eventually(t, func() bool {
					desc, descErr := client.DescribeTrainingPlan(
						t.Context(),
						&sagemakersdk.DescribeTrainingPlanInput{TrainingPlanName: aws.String("plan")},
					)

					return descErr == nil && len(desc.ResourceAssociations) == 2 && len(desc.TargetResources) == 2
				})
			},
		},
		{
			name: "rejects invalid changes",
			run: func(t *testing.T, client *sagemakersdk.Client, planARN string) {
				t.Helper()

				for _, bad := range [][]smtypes.SageMakerResourceName{
					targets(smtypes.SageMakerResourceNameTrainingJob, smtypes.SageMakerResourceNameHyperpodCluster),
					targets(smtypes.SageMakerResourceNameHyperpodCluster),
					targets(
						smtypes.SageMakerResourceNameEndpoint, smtypes.SageMakerResourceNameStudioApps,
						smtypes.SageMakerResourceNameTrainingJob, smtypes.SageMakerResourceNameHyperpodCluster,
					),
					targets("bogus"),
				} {
					_, err := client.UpdateTrainingPlan(t.Context(), &sagemakersdk.UpdateTrainingPlanInput{
						TrainingPlanArn: aws.String(planARN), TargetResources: bad,
					})
					requireAPIError(t, err, "ValidationException")
				}
			},
		},
		{
			name: "missing plan",
			run: func(t *testing.T, client *sagemakersdk.Client, _ string) {
				t.Helper()

				_, err := client.UpdateTrainingPlan(t.Context(), &sagemakersdk.UpdateTrainingPlanInput{
					TrainingPlanArn: aws.String("arn:aws:sagemaker:us-east-1:000000000000:training-plan/none"),
					TargetResources: targets(smtypes.SageMakerResourceNameTrainingJob),
				})
				requireAPIError(t, err, "ResourceNotFound")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				client := newFastClient(t)
				plan, err := client.CreateTrainingPlan(t.Context(), &sagemakersdk.CreateTrainingPlanInput{
					TrainingPlanName: aws.String("plan"), TrainingPlanOfferingId: aws.String("tpo-trn2-48xlarge-14d"),
				})
				require.NoError(t, err)
				tt.run(t, client, aws.ToString(plan.TrainingPlanArn))
			})
		})
	}
}
