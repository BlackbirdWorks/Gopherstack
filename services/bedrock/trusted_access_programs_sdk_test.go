package bedrock_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	bedrocksdk "github.com/aws/aws-sdk-go-v2/service/bedrock"
	"github.com/aws/aws-sdk-go-v2/service/bedrock/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/bedrock"
)

const (
	progAccountApproved = "demo-account-approved"
	progOrgApproved     = "demo-org-approved"
	progRequestable     = "demo-requestable"
	progRevoked         = "demo-revoked"
	codeValidation      = "ValidationException"
	codeNotFound        = "ResourceNotFoundException"
	codeConflict        = "ConflictException"
)

func newTrustedAccessClient(t *testing.T) (*bedrocksdk.Client, *bedrock.InMemoryBackend) {
	t.Helper()

	backend := bedrock.NewInMemoryBackend("000000000000", "us-east-1")

	return newTestBedrockClient(t, bedrock.NewHandler(backend)), backend
}

func TestTrustedAccessProgramCatalog(t *testing.T) {
	t.Parallel()

	client, _ := newTrustedAccessClient(t)

	list, listErr := client.ListTrustedAccessPrograms(t.Context(), &bedrocksdk.ListTrustedAccessProgramsInput{})
	require.NoError(t, listErr)
	require.Len(t, list.ProgramSummaries, 5)

	ids := make([]string, 0, len(list.ProgramSummaries))
	for _, s := range list.ProgramSummaries {
		ids = append(ids, aws.ToString(s.ProgramId))
		assert.Equal(t, "000000000000", aws.ToString(s.ResolvedFor.AccountId))
		assert.Nil(t, s.ResolvedFor.ProjectArn)
	}

	assert.IsIncreasing(t, ids)

	tests := []struct {
		name       string
		id         string
		status     types.TrustedAccessProgramStatus
		source     types.TrustedAccessProgramScope
		eligScope  types.TrustedAccessProgramScope
		wantReason bool
	}{
		{"account approved", progAccountApproved, types.TrustedAccessProgramStatusEligible,
			types.TrustedAccessProgramScopeAccount, types.TrustedAccessProgramScopeAccount, false},
		{"org approved", progOrgApproved, types.TrustedAccessProgramStatusEligible,
			types.TrustedAccessProgramScopeOrganization, types.TrustedAccessProgramScopeOrganization, false},
		{"requestable", progRequestable, types.TrustedAccessProgramStatusRequestable,
			types.TrustedAccessProgramScopeProgramDefault, "", true},
		{"revoked", progRevoked, types.TrustedAccessProgramStatusRevoked,
			types.TrustedAccessProgramScopeAccount, types.TrustedAccessProgramScopeAccount, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := client.GetTrustedAccessProgram(t.Context(),
				&bedrocksdk.GetTrustedAccessProgramInput{ProgramIdentifier: aws.String(tt.id)})
			require.NoError(t, err)
			assert.Equal(t, tt.status, got.Status)
			assert.Equal(t, tt.source, got.Source)
			assert.Equal(t, tt.eligScope, got.EligibilityScope)
			assert.Equal(t, types.TrustedAccessProgramOptInInherit, got.OptIn)
			assert.Nil(t, got.UpdatedAt)
			assert.Equal(t, tt.wantReason, aws.ToString(got.StatusReason) != "")
			assert.Equal(t, tt.id, aws.ToString(got.ProgramId))
		})
	}
}

func TestTrustedAccessProgramNotFoundAndValidation(t *testing.T) {
	t.Parallel()

	client, _ := newTrustedAccessClient(t)
	ctx := t.Context()

	tests := []struct {
		call func() error
		name string
		code string
	}{
		{func() error {
			_, err := client.GetTrustedAccessProgram(ctx,
				&bedrocksdk.GetTrustedAccessProgramInput{ProgramIdentifier: aws.String("nope")})

			return err
		}, "get unknown", codeNotFound},
		{func() error {
			_, err := client.GetTrustedAccessProgramAccountEnrollment(ctx,
				&bedrocksdk.GetTrustedAccessProgramAccountEnrollmentInput{ProgramIdentifier: aws.String("nope")})

			return err
		}, "enrollment unknown", codeNotFound},
		{func() error {
			_, err := client.GetTrustedAccessProgram(ctx, &bedrocksdk.GetTrustedAccessProgramInput{
				ProgramIdentifier: aws.String(progRequestable), ProjectIdentifier: aws.String("proj_missing"),
			})

			return err
		}, "unknown project", codeNotFound},
		{func() error {
			_, err := client.GetTrustedAccessProgram(ctx, &bedrocksdk.GetTrustedAccessProgramInput{
				ProgramIdentifier: aws.String(progRequestable), ProjectIdentifier: aws.String("default"),
			})

			return err
		}, "default project", codeValidation},
		{func() error {
			_, err := client.ListTrustedAccessPrograms(ctx, &bedrocksdk.ListTrustedAccessProgramsInput{
				ProjectIdentifier: aws.String("arn:aws:bedrock:eu-west-1:000000000000:project/proj_x"),
			})

			return err
		}, "foreign project arn", codeValidation},
		{func() error {
			_, err := client.PutTrustedAccessProgramAccountEnrollment(ctx,
				&bedrocksdk.PutTrustedAccessProgramAccountEnrollmentInput{
					ProgramIdentifier: aws.String(progAccountApproved), OptIn: "bogus",
				})

			return err
		}, "bad optin", codeValidation},
		{func() error {
			_, err := client.PutTrustedAccessProgramAccountEnrollment(ctx,
				&bedrocksdk.PutTrustedAccessProgramAccountEnrollmentInput{
					ProgramIdentifier: aws.String(progRequestable), OptIn: types.TrustedAccessProgramOptInEnabled,
				})

			return err
		}, "enable requestable", codeConflict},
		{func() error {
			_, err := client.PutTrustedAccessProgramAccountEnrollment(ctx,
				&bedrocksdk.PutTrustedAccessProgramAccountEnrollmentInput{
					ProgramIdentifier: aws.String(progRevoked), OptIn: types.TrustedAccessProgramOptInEnabled,
				})

			return err
		}, "enable revoked", codeConflict},
		{func() error {
			_, err := client.PutTrustedAccessProgramOrganizationEnrollment(ctx,
				&bedrocksdk.PutTrustedAccessProgramOrganizationEnrollmentInput{
					ProgramIdentifier: aws.String(progAccountApproved), OptIn: types.TrustedAccessProgramOptInEnabled,
				})

			return err
		}, "account approval not enough for org", codeConflict},
		{func() error {
			_, err := client.StartTrustedAccessProgramAccountApplication(ctx,
				&bedrocksdk.StartTrustedAccessProgramAccountApplicationInput{
					ProgramIdentifier: aws.String("demo-contact-team"),
				})

			return err
		}, "no self service", codeValidation},
		{func() error {
			_, err := client.StartTrustedAccessProgramOrganizationApplication(ctx,
				&bedrocksdk.StartTrustedAccessProgramOrganizationApplicationInput{
					ProgramIdentifier: aws.String("nope"),
				})

			return err
		}, "application unknown", codeNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.call()
			require.Error(t, err)
			assert.Equal(t, tt.code, apiErrorCode(err))
		})
	}
}

func TestTrustedAccessEnrollmentRoundTrip(t *testing.T) {
	t.Parallel()

	client, backend := newTrustedAccessClient(t)
	ctx := t.Context()

	proj, err := client.CreateProject(ctx, &bedrocksdk.CreateProjectInput{Name: aws.String("ta")})
	require.NoError(t, err)

	missing, err := client.GetTrustedAccessProgramAccountEnrollment(ctx,
		&bedrocksdk.GetTrustedAccessProgramAccountEnrollmentInput{ProgramIdentifier: aws.String(progAccountApproved)})
	require.NoError(t, err)
	assert.Equal(t, types.TrustedAccessProgramOptInInherit, missing.OptIn)
	assert.Nil(t, missing.UpdatedAt)

	put, err := client.PutTrustedAccessProgramAccountEnrollment(ctx,
		&bedrocksdk.PutTrustedAccessProgramAccountEnrollmentInput{
			ProgramIdentifier: aws.String(progAccountApproved), OptIn: types.TrustedAccessProgramOptInEnabled,
		})
	require.NoError(t, err)
	require.NotNil(t, put.UpdatedAt)

	again, err := client.PutTrustedAccessProgramAccountEnrollment(ctx,
		&bedrocksdk.PutTrustedAccessProgramAccountEnrollmentInput{
			ProgramIdentifier: aws.String(progAccountApproved), OptIn: types.TrustedAccessProgramOptInEnabled,
		})
	require.NoError(t, err)
	assert.True(t, put.UpdatedAt.Equal(*again.UpdatedAt))

	prog, err := client.GetTrustedAccessProgram(ctx, &bedrocksdk.GetTrustedAccessProgramInput{
		ProgramIdentifier: aws.String(progAccountApproved), ProjectIdentifier: proj.Id,
	})
	require.NoError(t, err)
	assert.Equal(t, types.TrustedAccessProgramStatusEnabled, prog.Status)
	assert.Equal(t, types.TrustedAccessProgramScopeAccount, prog.Source)
	assert.Equal(t, aws.ToString(proj.Arn), aws.ToString(prog.ResolvedFor.ProjectArn))
	require.NotNil(t, prog.UpdatedAt)

	_, err = client.PutTrustedAccessProgramProjectEnrollment(
		ctx,
		&bedrocksdk.PutTrustedAccessProgramProjectEnrollmentInput{
			ProgramIdentifier: aws.String(progAccountApproved), ProjectIdentifier: proj.Arn,
			OptIn: types.TrustedAccessProgramOptInDisabled,
		},
	)
	require.NoError(t, err)

	projEnroll, err := client.GetTrustedAccessProgramProjectEnrollment(ctx,
		&bedrocksdk.GetTrustedAccessProgramProjectEnrollmentInput{
			ProgramIdentifier: aws.String(progAccountApproved), ProjectIdentifier: proj.Id,
		})
	require.NoError(t, err)
	assert.Equal(t, types.TrustedAccessProgramOptInDisabled, projEnroll.OptIn)

	prog, err = client.GetTrustedAccessProgram(ctx, &bedrocksdk.GetTrustedAccessProgramInput{
		ProgramIdentifier: aws.String(progAccountApproved), ProjectIdentifier: proj.Id,
	})
	require.NoError(t, err)
	assert.Equal(t, types.TrustedAccessProgramStatusDisabled, prog.Status)
	assert.Equal(t, types.TrustedAccessProgramScopeProject, prog.Source)

	acct, err := client.GetTrustedAccessProgram(ctx, &bedrocksdk.GetTrustedAccessProgramInput{
		ProgramIdentifier: aws.String(progAccountApproved),
	})
	require.NoError(t, err)
	assert.Equal(t, types.TrustedAccessProgramStatusEnabled, acct.Status)

	_, err = client.PutTrustedAccessProgramOrganizationEnrollment(ctx,
		&bedrocksdk.PutTrustedAccessProgramOrganizationEnrollmentInput{
			ProgramIdentifier: aws.String(progOrgApproved), OptIn: types.TrustedAccessProgramOptInEnabled,
		})
	require.NoError(t, err)

	orgGet, err := client.GetTrustedAccessProgramOrganizationEnrollment(ctx,
		&bedrocksdk.GetTrustedAccessProgramOrganizationEnrollmentInput{ProgramIdentifier: aws.String(progOrgApproved)})
	require.NoError(t, err)
	assert.Equal(t, types.TrustedAccessProgramOptInEnabled, orgGet.OptIn)

	inherited, err := client.GetTrustedAccessProgram(ctx, &bedrocksdk.GetTrustedAccessProgramInput{
		ProgramIdentifier: aws.String(progOrgApproved),
	})
	require.NoError(t, err)
	assert.Equal(t, types.TrustedAccessProgramStatusEnabled, inherited.Status)
	assert.Equal(t, types.TrustedAccessProgramScopeOrganization, inherited.Source)

	_, err = client.PutTrustedAccessProgramAccountEnrollment(ctx,
		&bedrocksdk.PutTrustedAccessProgramAccountEnrollmentInput{
			ProgramIdentifier: aws.String(progRevoked), OptIn: types.TrustedAccessProgramOptInDisabled,
		})
	require.NoError(t, err)

	revoked, err := client.GetTrustedAccessProgram(ctx, &bedrocksdk.GetTrustedAccessProgramInput{
		ProgramIdentifier: aws.String(progRevoked),
	})
	require.NoError(t, err)
	assert.Equal(t, types.TrustedAccessProgramStatusRevoked, revoked.Status)
	assert.Equal(t, types.TrustedAccessProgramOptInDisabled, revoked.OptIn)
	require.NotNil(t, revoked.UpdatedAt)

	restored := bedrock.NewInMemoryBackend("000000000000", "us-east-1")
	require.NoError(t, restored.Restore(ctx, backend.Snapshot(ctx)))

	rc := newTestBedrockClient(t, bedrock.NewHandler(restored))
	after, err := rc.GetTrustedAccessProgramAccountEnrollment(ctx,
		&bedrocksdk.GetTrustedAccessProgramAccountEnrollmentInput{ProgramIdentifier: aws.String(progAccountApproved)})
	require.NoError(t, err)
	assert.Equal(t, types.TrustedAccessProgramOptInEnabled, after.OptIn)
	assert.True(t, put.UpdatedAt.Equal(*after.UpdatedAt))
}

func TestTrustedAccessArchivedProject(t *testing.T) {
	t.Parallel()

	client, _ := newTrustedAccessClient(t)
	ctx := t.Context()

	proj, err := client.CreateProject(ctx, &bedrocksdk.CreateProjectInput{Name: aws.String("old")})
	require.NoError(t, err)
	_, err = client.ArchiveProject(ctx, &bedrocksdk.ArchiveProjectInput{ProjectIdentifier: proj.Id})
	require.NoError(t, err)

	_, err = client.GetTrustedAccessProgramProjectEnrollment(ctx,
		&bedrocksdk.GetTrustedAccessProgramProjectEnrollmentInput{
			ProgramIdentifier: aws.String(progAccountApproved), ProjectIdentifier: proj.Id,
		})
	require.NoError(t, err)

	_, err = client.PutTrustedAccessProgramProjectEnrollment(
		ctx,
		&bedrocksdk.PutTrustedAccessProgramProjectEnrollmentInput{
			ProgramIdentifier: aws.String(progAccountApproved), ProjectIdentifier: proj.Id,
			OptIn: types.TrustedAccessProgramOptInInherit,
		},
	)
	assert.Equal(t, codeValidation, apiErrorCode(err))

	_, err = client.StartTrustedAccessProgramProjectApplication(ctx,
		&bedrocksdk.StartTrustedAccessProgramProjectApplicationInput{
			ProgramIdentifier: aws.String(progRequestable), ProjectIdentifier: proj.Id,
		})
	assert.Equal(t, codeValidation, apiErrorCode(err))
}

func TestTrustedAccessApplications(t *testing.T) {
	t.Parallel()

	client, _ := newTrustedAccessClient(t)
	ctx := t.Context()

	proj, projErr := client.CreateProject(ctx, &bedrocksdk.CreateProjectInput{Name: aws.String("app")})
	require.NoError(t, projErr)

	tests := []struct {
		call func() (types.TrustedAccessProgramApplicationResult, error)
		name string
	}{
		{func() (types.TrustedAccessProgramApplicationResult, error) {
			o, err := client.StartTrustedAccessProgramAccountApplication(
				ctx,
				&bedrocksdk.StartTrustedAccessProgramAccountApplicationInput{
					ProgramIdentifier: aws.String(progRequestable),
				},
			)
			if err != nil {
				return nil, err
			}

			return o.Result, nil
		}, "account"},
		{func() (types.TrustedAccessProgramApplicationResult, error) {
			o, err := client.StartTrustedAccessProgramOrganizationApplication(ctx,
				&bedrocksdk.StartTrustedAccessProgramOrganizationApplicationInput{
					ProgramIdentifier: aws.String(progRequestable),
				})
			if err != nil {
				return nil, err
			}

			return o.Result, nil
		}, "organization"},
		{func() (types.TrustedAccessProgramApplicationResult, error) {
			o, err := client.StartTrustedAccessProgramProjectApplication(ctx,
				&bedrocksdk.StartTrustedAccessProgramProjectApplicationInput{
					ProgramIdentifier: aws.String(progRequestable), ProjectIdentifier: proj.Id,
				})
			if err != nil {
				return nil, err
			}

			return o.Result, nil
		}, "project"},
	}

	seen := map[string]bool{}

	for _, tt := range tests {
		res, err := tt.call()
		require.NoError(t, err, tt.name)

		hand, ok := res.(*types.TrustedAccessProgramApplicationResultMemberProviderHandoff)
		require.True(t, ok, tt.name)
		assert.Contains(t, aws.ToString(hand.Value.EnrollmentUrl), progRequestable)
		require.NotNil(t, hand.Value.ApplicationTokenExpiresAt, tt.name)
		assert.NotEmpty(t, aws.ToString(hand.Value.ApplicationToken))
		assert.False(t, seen[aws.ToString(hand.Value.ApplicationToken)])
		seen[aws.ToString(hand.Value.ApplicationToken)] = true
	}

	still, err := client.GetTrustedAccessProgram(ctx, &bedrocksdk.GetTrustedAccessProgramInput{
		ProgramIdentifier: aws.String(progRequestable),
	})
	require.NoError(t, err)
	assert.Equal(t, types.TrustedAccessProgramStatusRequestable, still.Status)
}
