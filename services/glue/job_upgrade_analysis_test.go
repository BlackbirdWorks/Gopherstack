package glue_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	gluesdk "github.com/aws/aws-sdk-go-v2/service/glue"
	"github.com/aws/aws-sdk-go-v2/service/glue/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/glue"
)

type upgradeFixture struct {
	client *gluesdk.Client
	clock  *atomic.Int64
}

func newUpgradeFixture(t *testing.T, cmd, version, python string) upgradeFixture {
	t.Helper()

	be := glue.NewInMemoryBackend(testAccountID, testRegion)
	clock := &atomic.Int64{}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	be.SetClock(func() time.Time { return base.Add(time.Duration(clock.Load())) })

	client := newTestGlueClient(t, glue.NewHandler(be))
	_, err := client.CreateJob(t.Context(), &gluesdk.CreateJobInput{
		Name: aws.String("j"), Role: aws.String("arn:aws:iam::000000000000:role/r"),
		GlueVersion: aws.String(version),
		Command:     &types.JobCommand{Name: aws.String(cmd), PythonVersion: aws.String(python)},
	})
	require.NoError(t, err)

	return upgradeFixture{client: client, clock: clock}
}

func (f upgradeFixture) advance(d time.Duration) { f.clock.Add(int64(d)) }

func (f upgradeFixture) get(t *testing.T, id string) *gluesdk.GetJobUpgradeAnalysisOutput {
	t.Helper()

	out, err := f.client.GetJobUpgradeAnalysis(t.Context(), &gluesdk.GetJobUpgradeAnalysisInput{
		JobName: aws.String("j"), AnalysisId: aws.String(id),
	})
	require.NoError(t, err)

	return out
}

func TestJobUpgradeAnalysis_Lifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		cmd           string
		version       string
		python        string
		consent       types.UpgradeConsent
		wantStatus    types.Status
		wantJobAfter  string
		wantErrSubstr string
		stop          bool
	}{
		{name: "approve", cmd: "glueetl", version: "3.0", python: "3", consent: types.UpgradeConsentApprove,
			wantStatus: types.StatusSucceeded, wantJobAfter: "5.0"},
		{name: "decline", cmd: "glueetl", version: "3.0", python: "3", consent: types.UpgradeConsentDecline,
			wantStatus: types.StatusStopped, wantJobAfter: "3.0"},
		{name: "stopped", cmd: "glueetl", version: "3.0", python: "3", stop: true,
			wantStatus: types.StatusStopped, wantJobAfter: "3.0"},
		{name: "python2 blocks", cmd: "glueetl", version: "1.0", python: "2",
			wantStatus: types.StatusFailed, wantJobAfter: "1.0", wantErrSubstr: "Python 2"},
		{name: "shell ineligible", cmd: "pythonshell", version: "3.0", python: "3",
			wantStatus: types.StatusFailed, wantJobAfter: "3.0", wantErrSubstr: "not a Spark job"},
		{name: "already latest", cmd: "glueetl", version: "5.0", python: "3",
			wantStatus: types.StatusFailed, wantJobAfter: "5.0", wantErrSubstr: "already"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newUpgradeFixture(t, tt.cmd, tt.version, tt.python)
			ctx := t.Context()
			start, err := f.client.StartJobUpgradeAnalysis(ctx, &gluesdk.StartJobUpgradeAnalysisInput{
				JobName: aws.String("j"),
			})
			require.NoError(t, err)
			assert.Equal(t, "j", aws.ToString(start.JobName))
			id := aws.ToString(start.AnalysisId)

			first := f.get(t, id)
			assert.Equal(t, types.AnalysisTypeAutoUpgrade, first.AnalysisType)
			assert.Equal(t, "5.0", aws.ToString(first.TargetVersion))
			assert.Equal(t, tt.version, aws.ToString(first.SourceVersion))
			assert.NotEmpty(t, aws.ToString(first.AutoUpgradeEligibilitySummary))

			f.advance(time.Second)

			if tt.stop {
				_, err = f.client.StopJobUpgradeAnalysis(ctx, &gluesdk.StopJobUpgradeAnalysisInput{
					JobName: aws.String("j"), AnalysisId: aws.String(id),
				})
				require.NoError(t, err)
			}

			if tt.consent != "" {
				require.Equal(t, types.StatusWaitingForConsent, f.get(t, id).Status)
				_, err = f.client.StartJobUpgradeAnalysis(ctx, &gluesdk.StartJobUpgradeAnalysisInput{
					JobName: aws.String("j"), AnalysisId: aws.String(id), UpgradeConsent: tt.consent,
				})
				require.NoError(t, err)
				f.advance(time.Second)
			}

			got := f.get(t, id)
			assert.Equal(t, tt.wantStatus, got.Status)
			assert.Contains(t, aws.ToString(got.ErrorMessage), tt.wantErrSubstr)

			job, err := f.client.GetJob(ctx, &gluesdk.GetJobInput{JobName: aws.String("j")})
			require.NoError(t, err)
			assert.Equal(t, tt.wantJobAfter, aws.ToString(job.Job.GlueVersion))
		})
	}
}

func TestJobUpgradeAnalysis_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func(t *testing.T, f upgradeFixture) error
		code string
	}{
		{name: "start unknown job", code: "EntityNotFoundException", run: func(t *testing.T, f upgradeFixture) error {
			t.Helper()

			_, err := f.client.StartJobUpgradeAnalysis(
				t.Context(),
				&gluesdk.StartJobUpgradeAnalysisInput{JobName: aws.String("nope")},
			)

			return err
		}},
		{
			name: "get unknown analysis",
			code: "EntityNotFoundException",
			run: func(t *testing.T, f upgradeFixture) error {
				t.Helper()

				_, err := f.client.GetJobUpgradeAnalysis(t.Context(), &gluesdk.GetJobUpgradeAnalysisInput{
					JobName: aws.String("j"), AnalysisId: aws.String("x"),
				})

				return err
			},
		},
		{name: "second active analysis", code: "ConflictException", run: func(t *testing.T, f upgradeFixture) error {
			t.Helper()

			in := &gluesdk.StartJobUpgradeAnalysisInput{JobName: aws.String("j")}
			if _, err := f.client.StartJobUpgradeAnalysis(t.Context(), in); err != nil {
				return err
			}
			_, err := f.client.StartJobUpgradeAnalysis(t.Context(), in)

			return err
		}},
		{name: "resume while observing", code: "ConflictException", run: func(t *testing.T, f upgradeFixture) error {
			t.Helper()

			out, err := f.client.StartJobUpgradeAnalysis(
				t.Context(),
				&gluesdk.StartJobUpgradeAnalysisInput{JobName: aws.String("j")},
			)
			require.NoError(t, err)
			_, err = f.client.StartJobUpgradeAnalysis(t.Context(), &gluesdk.StartJobUpgradeAnalysisInput{
				JobName: aws.String("j"), AnalysisId: out.AnalysisId, UpgradeConsent: types.UpgradeConsentApprove,
			})

			return err
		}},
		{
			name: "resume without consent",
			code: "InvalidInputException",
			run: func(t *testing.T, f upgradeFixture) error {
				t.Helper()

				out, err := f.client.StartJobUpgradeAnalysis(
					t.Context(),
					&gluesdk.StartJobUpgradeAnalysisInput{JobName: aws.String("j")},
				)
				require.NoError(t, err)
				_, err = f.client.StartJobUpgradeAnalysis(t.Context(), &gluesdk.StartJobUpgradeAnalysisInput{
					JobName: aws.String("j"), AnalysisId: out.AnalysisId,
				})

				return err
			},
		},
		{name: "stop finished", code: "ConflictException", run: func(t *testing.T, f upgradeFixture) error {
			t.Helper()

			out, err := f.client.StartJobUpgradeAnalysis(
				t.Context(),
				&gluesdk.StartJobUpgradeAnalysisInput{JobName: aws.String("j")},
			)
			require.NoError(t, err)
			stop := &gluesdk.StopJobUpgradeAnalysisInput{JobName: aws.String("j"), AnalysisId: out.AnalysisId}
			_, err = f.client.StopJobUpgradeAnalysis(t.Context(), stop)
			require.NoError(t, err)
			_, err = f.client.StopJobUpgradeAnalysis(t.Context(), stop)

			return err
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newUpgradeFixture(t, "glueetl", "3.0", "3")
			err := tt.run(t, f)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.code)
		})
	}
}

func TestJobUpgradeAnalysis_DeleteJobRemovesAnalyses(t *testing.T) {
	t.Parallel()

	f := newUpgradeFixture(t, "glueetl", "3.0", "3")
	ctx := t.Context()
	out, err := f.client.StartJobUpgradeAnalysis(ctx, &gluesdk.StartJobUpgradeAnalysisInput{JobName: aws.String("j")})
	require.NoError(t, err)

	_, err = f.client.DeleteJob(ctx, &gluesdk.DeleteJobInput{JobName: aws.String("j")})
	require.NoError(t, err)

	_, err = f.client.GetJobUpgradeAnalysis(ctx, &gluesdk.GetJobUpgradeAnalysisInput{
		JobName: aws.String("j"), AnalysisId: out.AnalysisId,
	})
	require.Error(t, err)
}
