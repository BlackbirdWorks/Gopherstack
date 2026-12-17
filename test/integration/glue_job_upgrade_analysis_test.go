package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	gluesdk "github.com/aws/aws-sdk-go-v2/service/glue"
	gluetypes "github.com/aws/aws-sdk-go-v2/service/glue/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegration_Glue_JobUpgradeAnalysis(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	client := createGlueClient(t)
	ctx := t.Context()
	job := "it-upgrade-" + uuid.NewString()[:8]

	_, err := client.CreateJob(ctx, &gluesdk.CreateJobInput{
		Name: aws.String(job), Role: aws.String("arn:aws:iam::000000000000:role/GlueServiceRole"),
		GlueVersion: aws.String("3.0"),
		Command:     &gluetypes.JobCommand{Name: aws.String("glueetl"), PythonVersion: aws.String("3")},
	})
	require.NoError(t, err)

	t.Cleanup(func() {
		cctx, cancel := cleanupContext(t)
		defer cancel()

		_, _ = client.DeleteJob(cctx, &gluesdk.DeleteJobInput{JobName: aws.String(job)})
	})

	start, err := client.StartJobUpgradeAnalysis(ctx, &gluesdk.StartJobUpgradeAnalysisInput{JobName: aws.String(job)})
	require.NoError(t, err)

	id := start.AnalysisId
	status := func() gluetypes.Status {
		out, gErr := client.GetJobUpgradeAnalysis(
			ctx,
			&gluesdk.GetJobUpgradeAnalysisInput{JobName: aws.String(job), AnalysisId: id},
		)
		if gErr != nil {
			return ""
		}

		return out.Status
	}

	require.Eventually(t, func() bool { return status() == gluetypes.StatusWaitingForConsent },
		10*time.Second, 100*time.Millisecond)

	_, err = client.StartJobUpgradeAnalysis(ctx, &gluesdk.StartJobUpgradeAnalysisInput{
		JobName: aws.String(job), AnalysisId: id, UpgradeConsent: gluetypes.UpgradeConsentApprove,
	})
	require.NoError(t, err)

	require.Eventually(
		t,
		func() bool { return status() == gluetypes.StatusSucceeded },
		10*time.Second,
		100*time.Millisecond,
	)

	got, err := client.GetJob(ctx, &gluesdk.GetJobInput{JobName: aws.String(job)})
	require.NoError(t, err)
	assert.Equal(t, "5.0", aws.ToString(got.Job.GlueVersion))

	_, err = client.StopJobUpgradeAnalysis(
		ctx,
		&gluesdk.StopJobUpgradeAnalysisInput{JobName: aws.String(job), AnalysisId: id},
	)
	require.Error(t, err)

	_, err = client.GetJobUpgradeAnalysis(ctx, &gluesdk.GetJobUpgradeAnalysisInput{
		JobName: aws.String(job), AnalysisId: aws.String("nope"),
	})
	require.Error(t, err)
}
