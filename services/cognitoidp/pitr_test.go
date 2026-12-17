package cognitoidp_test

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	cognitoidpsdk "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/cognitoidp"
)

type pitrEnv struct {
	backend *cognitoidp.InMemoryBackend
	client  *cognitoidpsdk.Client
	offset  atomic.Int64
}

func newPitrEnv(t *testing.T) *pitrEnv {
	t.Helper()

	backend := cognitoidp.NewInMemoryBackend("000000000000", "us-east-1", "http://localhost:8000")
	env := &pitrEnv{backend: backend}
	backend.SetClock(env.now)
	env.client = newTestCognitoIDPClient(t, cognitoidp.NewHandler(backend, "us-east-1"))

	return env
}

func (e *pitrEnv) now() time.Time { return time.Now().Add(time.Duration(e.offset.Load())) }

func (e *pitrEnv) advance(d time.Duration) { e.offset.Add(int64(d)) }

func (e *pitrEnv) pool(t *testing.T, tier types.UserPoolTierType) string {
	t.Helper()

	out, err := e.client.CreateUserPool(t.Context(), &cognitoidpsdk.CreateUserPoolInput{
		PoolName: aws.String("pitr"), UserPoolTier: tier,
	})
	require.NoError(t, err)

	return aws.ToString(out.UserPool.Id)
}

func (e *pitrEnv) user(t *testing.T, pool, name, email string) {
	t.Helper()

	_, err := e.client.AdminCreateUser(t.Context(), &cognitoidpsdk.AdminCreateUserInput{
		UserPoolId: aws.String(pool), Username: aws.String(name), MessageAction: types.MessageActionTypeSuppress,
		UserAttributes: []types.AttributeType{{Name: aws.String("email"), Value: aws.String(email)}},
	})
	require.NoError(t, err)
}

func (e *pitrEnv) email(t *testing.T, pool, name string) string {
	t.Helper()

	out, err := e.client.AdminGetUser(t.Context(), &cognitoidpsdk.AdminGetUserInput{
		UserPoolId: aws.String(pool), Username: aws.String(name),
	})
	require.NoError(t, err)

	for _, a := range out.UserAttributes {
		if aws.ToString(a.Name) == "email" {
			return aws.ToString(a.Value)
		}
	}

	return ""
}

func (e *pitrEnv) usernames(t *testing.T, pool string) []string {
	t.Helper()

	out, err := e.client.ListUsers(t.Context(), &cognitoidpsdk.ListUsersInput{UserPoolId: aws.String(pool)})
	require.NoError(t, err)

	names := make([]string, 0, len(out.Users))
	for _, u := range out.Users {
		names = append(names, aws.ToString(u.Username))
	}

	return names
}

func (e *pitrEnv) initiate(
	t *testing.T, pool string, at time.Time,
) (*cognitoidpsdk.InitiatePointInTimeRecoveryOutput, error) {
	t.Helper()

	return e.client.InitiatePointInTimeRecovery(t.Context(), &cognitoidpsdk.InitiatePointInTimeRecoveryInput{
		UserPoolId: aws.String(pool), RestoreTimestamp: aws.Time(at),
	})
}

func (e *pitrEnv) status(t *testing.T, pool, id string) types.RestoreStatusType {
	t.Helper()

	out, err := e.client.DescribePointInTimeRecovery(t.Context(), &cognitoidpsdk.DescribePointInTimeRecoveryInput{
		UserPoolId: aws.String(pool), RestoreId: aws.String(id),
	})
	require.NoError(t, err)

	return out.Restoration.RestoreStatus
}

func pitrErrCode(err error) string {
	if apiErr, ok := errors.AsType[smithy.APIError](err); ok {
		return apiErr.ErrorCode()
	}

	return ""
}

func previewOf(r *types.RestorationType) map[string][3]int64 {
	out := make(map[string][3]int64)
	for _, p := range r.RestorePreview {
		out[aws.ToString(p.Entity)] = [3]int64{p.CreateCount, p.UpdateCount, p.DeleteCount}
	}

	return out
}

func TestPointInTimeRecovery_RoundTrip(t *testing.T) {
	t.Parallel()

	env := newPitrEnv(t)
	ctx := t.Context()
	pool := env.pool(t, types.UserPoolTierTypeEssentials)

	env.user(t, pool, "alice", "alice@old.example")
	env.user(t, pool, "bob", "bob@old.example")

	_, err := env.client.CreateGroup(ctx, &cognitoidpsdk.CreateGroupInput{
		UserPoolId: aws.String(pool), GroupName: aws.String("admins"),
	})
	require.NoError(t, err)
	_, err = env.client.AdminAddUserToGroup(ctx, &cognitoidpsdk.AdminAddUserToGroupInput{
		UserPoolId: aws.String(pool), GroupName: aws.String("admins"), Username: aws.String("alice"),
	})
	require.NoError(t, err)

	env.advance(time.Minute)
	recoveryPoint := env.now()
	env.advance(time.Minute)

	_, err = env.client.AdminDeleteUser(ctx, &cognitoidpsdk.AdminDeleteUserInput{
		UserPoolId: aws.String(pool), Username: aws.String("alice"),
	})
	require.NoError(t, err)
	_, err = env.client.AdminUpdateUserAttributes(ctx, &cognitoidpsdk.AdminUpdateUserAttributesInput{
		UserPoolId: aws.String(pool), Username: aws.String("bob"),
		UserAttributes: []types.AttributeType{{Name: aws.String("email"), Value: aws.String("bob@new.example")}},
	})
	require.NoError(t, err)
	env.user(t, pool, "carol", "carol@new.example")
	_, err = env.client.CreateGroup(ctx, &cognitoidpsdk.CreateGroupInput{
		UserPoolId: aws.String(pool), GroupName: aws.String("ops"),
	})
	require.NoError(t, err)

	env.advance(time.Hour)

	initiated, err := env.initiate(t, pool, recoveryPoint)
	require.NoError(t, err)
	restoreID := aws.ToString(initiated.Restoration.RestoreId)
	require.NotEmpty(t, restoreID)
	assert.Equal(t, types.RestoreStatusTypePreviewGenerating, initiated.Restoration.RestoreStatus)
	assert.WithinDuration(t, recoveryPoint, aws.ToTime(initiated.Restoration.RestoreTimestamp), time.Second)
	assert.WithinDuration(t, env.now(), aws.ToTime(initiated.Restoration.TriggerTimestamp), time.Minute)

	_, err = env.client.AdminCreateUser(ctx, &cognitoidpsdk.AdminCreateUserInput{
		UserPoolId: aws.String(pool), Username: aws.String("dave"),
	})
	require.Error(t, err)
	assert.Equal(t, "ConcurrentModificationException", pitrErrCode(err))
	assert.Equal(t, "bob@new.example", env.email(t, pool, "bob"), "reads and data stay untouched while paused")

	env.advance(10 * time.Second)

	described, err := env.client.DescribePointInTimeRecovery(ctx, &cognitoidpsdk.DescribePointInTimeRecoveryInput{
		UserPoolId: aws.String(pool), RestoreId: aws.String(restoreID),
	})
	require.NoError(t, err)
	assert.Equal(t, types.RestoreStatusTypePreviewGenerated, described.Restoration.RestoreStatus)
	assert.Equal(t, map[string][3]int64{
		"Users":     {1, 1, 1},
		"Groups":    {0, 1, 1},
		"User MFAs": {0, 0, 0},
		"Passkeys":  {0, 0, 0},
	}, previewOf(described.Restoration))

	started, err := env.client.StartPointInTimeRecovery(ctx, &cognitoidpsdk.StartPointInTimeRecoveryInput{
		UserPoolId: aws.String(pool), RestoreId: aws.String(restoreID),
	})
	require.NoError(t, err)
	assert.Equal(t, types.RestoreStatusTypeRestoring, started.Restoration.RestoreStatus)
	assert.ElementsMatch(t, []string{"alice", "bob"}, env.usernames(t, pool))
	assert.Equal(t, "bob@old.example", env.email(t, pool, "bob"))

	_, err = env.client.CreateGroup(ctx, &cognitoidpsdk.CreateGroupInput{
		UserPoolId: aws.String(pool), GroupName: aws.String("late"),
	})
	assert.Equal(t, "ConcurrentModificationException", pitrErrCode(err), "writes stay paused while restoring")

	env.advance(10 * time.Second)
	assert.Equal(t, types.RestoreStatusTypeRestoreCompleted, env.status(t, pool, restoreID))

	members, err := env.client.ListUsersInGroup(ctx, &cognitoidpsdk.ListUsersInGroupInput{
		UserPoolId: aws.String(pool), GroupName: aws.String("admins"),
	})
	require.NoError(t, err)
	require.Len(t, members.Users, 1)
	assert.Equal(t, "alice", aws.ToString(members.Users[0].Username))

	groups, err := env.client.ListGroups(ctx, &cognitoidpsdk.ListGroupsInput{UserPoolId: aws.String(pool)})
	require.NoError(t, err)
	require.Len(t, groups.Groups, 1)
	assert.Equal(t, "admins", aws.ToString(groups.Groups[0].GroupName))

	env.user(t, pool, "erin", "erin@new.example")
}

func TestPointInTimeRecovery_KeepsNewerPassword(t *testing.T) {
	t.Parallel()

	env := newPitrEnv(t)
	pool := env.pool(t, types.UserPoolTierTypeEssentials)
	env.user(t, pool, "alice", "alice@example.com")
	require.NoError(t, env.backend.AdminSetUserPassword(pool, "alice", "OldPassword1!", true))

	env.advance(time.Minute)
	recoveryPoint := env.now()
	env.advance(time.Minute)

	require.NoError(t, env.backend.AdminSetUserPassword(pool, "alice", "NewPassword1!", true))
	_, err := env.client.AdminUpdateUserAttributes(t.Context(), &cognitoidpsdk.AdminUpdateUserAttributesInput{
		UserPoolId: aws.String(pool), Username: aws.String("alice"),
		UserAttributes: []types.AttributeType{{Name: aws.String("email"), Value: aws.String("changed@example.com")}},
	})
	require.NoError(t, err)

	before, err := env.backend.AdminGetUser(pool, "alice")
	require.NoError(t, err)

	env.advance(time.Hour)

	initiated, err := env.initiate(t, pool, recoveryPoint)
	require.NoError(t, err)
	id := aws.ToString(initiated.Restoration.RestoreId)

	env.advance(10 * time.Second)

	_, err = env.client.StartPointInTimeRecovery(t.Context(), &cognitoidpsdk.StartPointInTimeRecoveryInput{
		UserPoolId: aws.String(pool), RestoreId: aws.String(id),
	})
	require.NoError(t, err)

	after, err := env.backend.AdminGetUser(pool, "alice")
	require.NoError(t, err)
	assert.Equal(t, before.PasswordHash, after.PasswordHash, "a password changed after the recovery point is kept")
	assert.Equal(t, before.SRPVerifier, after.SRPVerifier)
	assert.Equal(t, "alice@example.com", env.email(t, pool, "alice"))
}

func TestPointInTimeRecovery_CancelAndExpire(t *testing.T) {
	t.Parallel()

	tests := []struct {
		act  func(t *testing.T, env *pitrEnv, pool, id string)
		name string
		want types.RestoreStatusType
	}{
		{
			name: "cancel",
			want: types.RestoreStatusTypePreviewCancelled,
			act: func(t *testing.T, env *pitrEnv, pool, id string) {
				t.Helper()

				out, err := env.client.CancelPointInTimeRecovery(
					t.Context(),
					&cognitoidpsdk.CancelPointInTimeRecoveryInput{
						UserPoolId: aws.String(pool), RestoreId: aws.String(id),
					},
				)
				require.NoError(t, err)
				assert.Equal(t, types.RestoreStatusTypePreviewCancelled, out.Restoration.RestoreStatus)
			},
		},
		{
			name: "expire",
			want: types.RestoreStatusTypePreviewExpired,
			act: func(_ *testing.T, env *pitrEnv, _, _ string) {
				env.advance(25 * time.Hour)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := newPitrEnv(t)
			pool := env.pool(t, types.UserPoolTierTypeEssentials)
			env.user(t, pool, "alice", "alice@example.com")
			env.advance(time.Minute)
			point := env.now()
			env.advance(30 * time.Minute)
			env.user(t, pool, "bob", "bob@example.com")
			env.advance(time.Minute)

			initiated, err := env.initiate(t, pool, point)
			require.NoError(t, err)
			id := aws.ToString(initiated.Restoration.RestoreId)

			tc.act(t, env, pool, id)

			assert.Equal(t, tc.want, env.status(t, pool, id))
			assert.ElementsMatch(t, []string{"alice", "bob"}, env.usernames(t, pool), "user data is unchanged")
			env.user(t, pool, "carol", "carol@example.com")

			_, err = env.client.StartPointInTimeRecovery(t.Context(), &cognitoidpsdk.StartPointInTimeRecoveryInput{
				UserPoolId: aws.String(pool), RestoreId: aws.String(id),
			})
			assert.Equal(t, "InvalidParameterException", pitrErrCode(err))

			_, err = env.client.CancelPointInTimeRecovery(t.Context(), &cognitoidpsdk.CancelPointInTimeRecoveryInput{
				UserPoolId: aws.String(pool), RestoreId: aws.String(id),
			})
			assert.Equal(t, "InvalidParameterException", pitrErrCode(err))
		})
	}
}

func TestPointInTimeRecovery_InitiateErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		setup func(t *testing.T, env *pitrEnv, pool string)
		at    func(env *pitrEnv) time.Time
		name  string
		tier  types.UserPoolTierType
		pool  string
		code  string
	}{
		{
			name: "unknown pool",
			pool: "us-east-1_missing",
			at:   func(env *pitrEnv) time.Time { return env.now().Add(-time.Hour) },
			code: "ResourceNotFoundException",
		},
		{
			name: "lite tier",
			tier: types.UserPoolTierTypeLite,
			at:   func(env *pitrEnv) time.Time { return env.now().Add(-time.Hour) },
			code: "FeatureUnavailableInTierException",
		},
		{
			name: "too recent",
			tier: types.UserPoolTierTypeEssentials,
			at:   func(env *pitrEnv) time.Time { return env.now().Add(-time.Minute) },
			code: "InvalidParameterException",
		},
		{
			name: "before the pool existed",
			tier: types.UserPoolTierTypeEssentials,
			at:   func(env *pitrEnv) time.Time { return env.now().Add(-2 * time.Hour) },
			code: "InvalidParameterException",
		},
		{
			name: "beyond essentials window",
			tier: types.UserPoolTierTypeEssentials,
			at:   func(env *pitrEnv) time.Time { return env.now().Add(-30 * time.Hour) },
			setup: func(_ *testing.T, env *pitrEnv, _ string) {
				env.advance(48 * time.Hour)
			},
			code: "InvalidParameterException",
		},
		{
			name: "import job in progress",
			tier: types.UserPoolTierTypeEssentials,
			at:   func(env *pitrEnv) time.Time { return env.now().Add(-20 * time.Minute) },
			setup: func(t *testing.T, env *pitrEnv, pool string) {
				t.Helper()

				env.advance(time.Hour)

				job, err := env.client.CreateUserImportJob(t.Context(), &cognitoidpsdk.CreateUserImportJobInput{
					UserPoolId: aws.String(pool), JobName: aws.String("j"),
					CloudWatchLogsRoleArn: aws.String("arn:aws:iam::000000000000:role/r"),
				})
				require.NoError(t, err)
				_, err = env.client.StartUserImportJob(t.Context(), &cognitoidpsdk.StartUserImportJobInput{
					UserPoolId: aws.String(pool), JobId: job.UserImportJob.JobId,
				})
				require.NoError(t, err)
			},
			code: "InvalidParameterException",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := newPitrEnv(t)
			pool := tc.pool

			if tc.tier != "" {
				pool = env.pool(t, tc.tier)
			}

			env.advance(time.Minute)

			if tc.setup != nil {
				tc.setup(t, env, pool)
			}

			_, err := env.initiate(t, pool, tc.at(env))
			require.Error(t, err)
			assert.Equal(t, tc.code, pitrErrCode(err))
		})
	}
}

func TestPointInTimeRecovery_Quotas(t *testing.T) {
	t.Parallel()

	t.Run("one active per pool", func(t *testing.T) {
		t.Parallel()

		env := newPitrEnv(t)
		pool := env.pool(t, types.UserPoolTierTypeEssentials)
		env.advance(time.Hour)

		_, err := env.initiate(t, pool, env.now().Add(-30*time.Minute))
		require.NoError(t, err)

		_, err = env.initiate(t, pool, env.now().Add(-30*time.Minute))
		assert.Equal(t, "LimitExceededException", pitrErrCode(err))
	})

	t.Run("previews per pool per day", func(t *testing.T) {
		t.Parallel()

		env := newPitrEnv(t)
		pool := env.pool(t, types.UserPoolTierTypeEssentials)
		env.advance(time.Hour)

		for range 3 {
			out, err := env.initiate(t, pool, env.now().Add(-30*time.Minute))
			require.NoError(t, err)

			_, err = env.client.CancelPointInTimeRecovery(t.Context(), &cognitoidpsdk.CancelPointInTimeRecoveryInput{
				UserPoolId: aws.String(pool), RestoreId: out.Restoration.RestoreId,
			})
			require.NoError(t, err)
		}

		_, err := env.initiate(t, pool, env.now().Add(-30*time.Minute))
		assert.Equal(t, "LimitExceededException", pitrErrCode(err))

		env.advance(25 * time.Hour)

		_, err = env.initiate(t, pool, env.now().Add(-30*time.Minute))
		assert.NoError(t, err, "the 24-hour window has passed")
	})

	t.Run("one completed recovery per day", func(t *testing.T) {
		t.Parallel()

		env := newPitrEnv(t)
		pool := env.pool(t, types.UserPoolTierTypeEssentials)
		env.advance(time.Hour)

		out, err := env.initiate(t, pool, env.now().Add(-30*time.Minute))
		require.NoError(t, err)

		env.advance(10 * time.Second)

		_, err = env.client.StartPointInTimeRecovery(t.Context(), &cognitoidpsdk.StartPointInTimeRecoveryInput{
			UserPoolId: aws.String(pool), RestoreId: out.Restoration.RestoreId,
		})
		require.NoError(t, err)

		env.advance(10 * time.Second)
		assert.Equal(
			t,
			types.RestoreStatusTypeRestoreCompleted,
			env.status(t, pool, aws.ToString(out.Restoration.RestoreId)),
		)

		_, err = env.initiate(t, pool, env.now().Add(-30*time.Minute))
		assert.Equal(t, "LimitExceededException", pitrErrCode(err))
	})

	t.Run("five active per account", func(t *testing.T) {
		t.Parallel()

		env := newPitrEnv(t)
		pools := make([]string, 0, 6)

		for range 6 {
			pools = append(pools, env.pool(t, types.UserPoolTierTypeEssentials))
		}

		env.advance(time.Hour)

		for _, p := range pools[:5] {
			_, err := env.initiate(t, p, env.now().Add(-30*time.Minute))
			require.NoError(t, err)
		}

		_, err := env.initiate(t, pools[5], env.now().Add(-30*time.Minute))
		assert.Equal(t, "LimitExceededException", pitrErrCode(err))
	})

	t.Run("deleted pool frees its slot", func(t *testing.T) {
		t.Parallel()

		env := newPitrEnv(t)
		pools := make([]string, 0, 6)

		for range 6 {
			pools = append(pools, env.pool(t, types.UserPoolTierTypeEssentials))
		}

		env.advance(time.Hour)

		for _, p := range pools[:5] {
			_, err := env.initiate(t, p, env.now().Add(-30*time.Minute))
			require.NoError(t, err)
		}

		_, err := env.client.DeleteUserPool(
			t.Context(),
			&cognitoidpsdk.DeleteUserPoolInput{UserPoolId: aws.String(pools[0])},
		)
		require.NoError(t, err)

		_, err = env.initiate(t, pools[5], env.now().Add(-30*time.Minute))
		assert.NoError(t, err)
	})
}

func TestPointInTimeRecovery_FeaturePlanWindow(t *testing.T) {
	t.Parallel()

	t.Run("plus recovers days back", func(t *testing.T) {
		t.Parallel()

		env := newPitrEnv(t)
		pool := env.pool(t, types.UserPoolTierTypePlus)
		env.user(t, pool, "alice", "alice@example.com")
		env.advance(24 * time.Hour)
		point := env.now()
		env.advance(24 * time.Hour)
		env.user(t, pool, "bob", "bob@example.com")
		env.advance(7 * 24 * time.Hour)

		out, err := env.initiate(t, pool, point)
		require.NoError(t, err)

		env.advance(10 * time.Second)

		_, err = env.client.StartPointInTimeRecovery(t.Context(), &cognitoidpsdk.StartPointInTimeRecoveryInput{
			UserPoolId: aws.String(pool), RestoreId: out.Restoration.RestoreId,
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"alice"}, env.usernames(t, pool))
	})

	t.Run("plan upgraded after the recovery point", func(t *testing.T) {
		t.Parallel()

		env := newPitrEnv(t)
		pool := env.pool(t, types.UserPoolTierTypeEssentials)
		env.advance(5 * 24 * time.Hour)

		_, err := env.client.UpdateUserPool(t.Context(), &cognitoidpsdk.UpdateUserPoolInput{
			UserPoolId: aws.String(pool), UserPoolTier: types.UserPoolTierTypePlus,
		})
		require.NoError(t, err)
		env.advance(time.Hour)

		_, err = env.initiate(t, pool, env.now().Add(-3*24*time.Hour))
		assert.Equal(t, "FeatureUnavailableInTierException", pitrErrCode(err))
	})

	t.Run("history older than the retained deltas", func(t *testing.T) {
		t.Parallel()

		env := newPitrEnv(t)
		pool := env.pool(t, types.UserPoolTierTypeEssentials)
		env.user(t, pool, "alice", "0@example.com")
		start := env.now()

		for range 1100 {
			env.advance(time.Second)
			require.NoError(t, env.backend.AdminUpdateUserAttributes(
				pool, "alice", map[string]string{"email": env.now().String()}))
		}

		env.advance(time.Hour)

		_, err := env.initiate(t, pool, start.Add(time.Minute))
		assert.Equal(t, "InvalidParameterException", pitrErrCode(err))
	})
}

func TestPointInTimeRecovery_List(t *testing.T) {
	t.Parallel()

	env := newPitrEnv(t)
	pool := env.pool(t, types.UserPoolTierTypeEssentials)
	other := env.pool(t, types.UserPoolTierTypeEssentials)
	env.advance(time.Hour)

	ids := make([]string, 0, 3)

	for range 3 {
		out, err := env.initiate(t, pool, env.now().Add(-30*time.Minute))
		require.NoError(t, err)
		ids = append(ids, aws.ToString(out.Restoration.RestoreId))

		_, err = env.client.CancelPointInTimeRecovery(t.Context(), &cognitoidpsdk.CancelPointInTimeRecoveryInput{
			UserPoolId: aws.String(pool), RestoreId: out.Restoration.RestoreId,
		})
		require.NoError(t, err)

		env.advance(time.Minute)
	}

	_, err := env.initiate(t, other, env.now().Add(-30*time.Minute))
	require.NoError(t, err)

	var listed []string

	token := (*string)(nil)

	for {
		out, listErr := env.client.ListPointInTimeRecoveries(t.Context(), &cognitoidpsdk.ListPointInTimeRecoveriesInput{
			UserPoolId: aws.String(pool), MaxResults: aws.Int32(2), NextToken: token,
		})
		require.NoError(t, listErr)

		for _, r := range out.Restorations {
			listed = append(listed, aws.ToString(r.RestoreId))
			assert.Equal(t, types.RestoreStatusTypePreviewCancelled, r.RestoreStatus)
			assert.NotNil(t, r.RestoreTimestamp)
		}

		if out.NextToken == nil {
			break
		}

		token = out.NextToken
	}

	assert.Equal(t, []string{ids[2], ids[1], ids[0]}, listed, "newest first, only this pool")

	_, err = env.client.ListPointInTimeRecoveries(t.Context(), &cognitoidpsdk.ListPointInTimeRecoveriesInput{
		UserPoolId: aws.String(pool), MaxResults: aws.Int32(61),
	})
	assert.Equal(t, "InvalidParameterException", pitrErrCode(err))

	_, err = env.client.ListPointInTimeRecoveries(t.Context(), &cognitoidpsdk.ListPointInTimeRecoveriesInput{
		UserPoolId: aws.String("us-east-1_missing"),
	})
	assert.Equal(t, "ResourceNotFoundException", pitrErrCode(err))
}

func TestPointInTimeRecovery_UnknownRecovery(t *testing.T) {
	t.Parallel()

	env := newPitrEnv(t)
	pool := env.pool(t, types.UserPoolTierTypeEssentials)

	tests := []struct {
		call func() error
		name string
	}{
		{name: "describe", call: func() error {
			_, err := env.client.DescribePointInTimeRecovery(
				t.Context(),
				&cognitoidpsdk.DescribePointInTimeRecoveryInput{
					UserPoolId: aws.String(pool), RestoreId: aws.String("nope"),
				},
			)

			return err
		}},
		{name: "start", call: func() error {
			_, err := env.client.StartPointInTimeRecovery(t.Context(), &cognitoidpsdk.StartPointInTimeRecoveryInput{
				UserPoolId: aws.String(pool), RestoreId: aws.String("nope"),
			})

			return err
		}},
		{name: "cancel", call: func() error {
			_, err := env.client.CancelPointInTimeRecovery(t.Context(), &cognitoidpsdk.CancelPointInTimeRecoveryInput{
				UserPoolId: aws.String(pool), RestoreId: aws.String("nope"),
			})

			return err
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, "ResourceNotFoundException", pitrErrCode(tc.call()))
		})
	}
}

func TestPointInTimeRecovery_PausedWrites(t *testing.T) {
	t.Parallel()

	tests := []struct {
		body    map[string]any
		name    string
		action  string
		blocked bool
	}{
		{name: "create user", action: "AdminCreateUser", blocked: true,
			body: map[string]any{"UserPoolId": "$pool", "Username": "x"}},
		{name: "create group", action: "CreateGroup", blocked: true,
			body: map[string]any{"UserPoolId": "$pool", "GroupName": "g"}},
		{name: "sign up by client", action: "SignUp", blocked: true,
			body: map[string]any{"ClientId": "$client", "Username": "x", "Password": "Password1!"}},
		{name: "new password challenge", action: "RespondToAuthChallenge", blocked: true,
			body: map[string]any{"ClientId": "$client", "ChallengeName": "NEW_PASSWORD_REQUIRED"}},
		{name: "mfa setup challenge", action: "AdminRespondToAuthChallenge", blocked: true,
			body: map[string]any{"UserPoolId": "$pool", "ClientId": "$client", "ChallengeName": "MFA_SETUP"}},
		{name: "import job", action: "CreateUserImportJob", blocked: true,
			body: map[string]any{"UserPoolId": "$pool", "JobName": "j",
				"CloudWatchLogsRoleArn": "arn:aws:iam::000000000000:role/r"}},
		{name: "read user", action: "AdminGetUser", blocked: false,
			body: map[string]any{"UserPoolId": "$pool", "Username": "alice"}},
		{name: "list users", action: "ListUsers", blocked: false, body: map[string]any{"UserPoolId": "$pool"}},
		{name: "other challenge", action: "RespondToAuthChallenge", blocked: false,
			body: map[string]any{"ClientId": "$client", "ChallengeName": "CUSTOM_CHALLENGE"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := newPitrEnv(t)
			h := cognitoidp.NewHandler(env.backend, "us-east-1")
			pool := env.pool(t, types.UserPoolTierTypeEssentials)
			env.user(t, pool, "alice", "alice@example.com")

			app, err := env.client.CreateUserPoolClient(t.Context(), &cognitoidpsdk.CreateUserPoolClientInput{
				UserPoolId: aws.String(pool), ClientName: aws.String("c"),
			})
			require.NoError(t, err)

			env.advance(time.Hour)

			_, err = env.initiate(t, pool, env.now().Add(-30*time.Minute))
			require.NoError(t, err)

			body := make(map[string]any, len(tc.body))
			for k, v := range tc.body {
				switch v {
				case "$pool":
					v = pool
				case "$client":
					v = aws.ToString(app.UserPoolClient.ClientId)
				}

				body[k] = v
			}

			rec := doCognitoRequest(t, h, tc.action, body)
			assert.Equal(
				t,
				tc.blocked,
				rec.Code == 400 && strings.Contains(rec.Body.String(), "ConcurrentModificationException"),
				rec.Body.String(),
			)
		})
	}
}

func TestPointInTimeRecovery_SurvivesEmulatorSnapshot(t *testing.T) {
	t.Parallel()

	env := newPitrEnv(t)
	pool := env.pool(t, types.UserPoolTierTypeEssentials)
	env.user(t, pool, "alice", "alice@example.com")
	env.advance(time.Minute)
	point := env.now()
	env.advance(30 * time.Minute)
	env.user(t, pool, "bob", "bob@example.com")
	env.advance(time.Minute)

	cancelled, err := env.initiate(t, pool, point)
	require.NoError(t, err)
	_, err = env.client.CancelPointInTimeRecovery(t.Context(), &cognitoidpsdk.CancelPointInTimeRecoveryInput{
		UserPoolId: aws.String(pool), RestoreId: cancelled.Restoration.RestoreId,
	})
	require.NoError(t, err)

	env.advance(time.Minute)
	env.user(t, pool, "carol", "carol@example.com")
	env.advance(time.Minute)

	snap := env.backend.Snapshot(t.Context())
	require.NotEmpty(t, snap)

	restored := newPitrEnv(t)
	restored.offset.Store(env.offset.Load())
	require.NoError(t, restored.backend.Restore(t.Context(), snap))

	assert.ElementsMatch(t, []string{"alice", "bob", "carol"}, restored.usernames(t, pool))

	listed, err := restored.client.ListPointInTimeRecoveries(t.Context(), &cognitoidpsdk.ListPointInTimeRecoveriesInput{
		UserPoolId: aws.String(pool),
	})
	require.NoError(t, err)
	require.Len(t, listed.Restorations, 1)
	assert.Equal(t, types.RestoreStatusTypePreviewCancelled, listed.Restorations[0].RestoreStatus)

	restored.advance(time.Minute)

	out, err := restored.initiate(t, pool, point)
	require.NoError(t, err)

	restored.advance(10 * time.Second)
	assert.Equal(
		t,
		types.RestoreStatusTypePreviewGenerated,
		restored.status(t, pool, aws.ToString(out.Restoration.RestoreId)),
	)

	_, err = restored.client.StartPointInTimeRecovery(t.Context(), &cognitoidpsdk.StartPointInTimeRecoveryInput{
		UserPoolId: aws.String(pool), RestoreId: out.Restoration.RestoreId,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"alice"}, restored.usernames(t, pool), "history recorded before the snapshot restores")
}

func TestPointInTimeRecovery_SnapshotWhilePaused(t *testing.T) {
	t.Parallel()

	env := newPitrEnv(t)
	pool := env.pool(t, types.UserPoolTierTypeEssentials)
	env.user(t, pool, "alice", "alice@example.com")
	env.advance(time.Minute)
	point := env.now()
	env.advance(30 * time.Minute)
	env.user(t, pool, "bob", "bob@example.com")
	env.advance(time.Minute)

	out, err := env.initiate(t, pool, point)
	require.NoError(t, err)

	snap := env.backend.Snapshot(t.Context())

	restored := newPitrEnv(t)
	restored.offset.Store(env.offset.Load())
	require.NoError(t, restored.backend.Restore(t.Context(), snap))

	_, err = restored.client.CreateGroup(t.Context(), &cognitoidpsdk.CreateGroupInput{
		UserPoolId: aws.String(pool), GroupName: aws.String("g"),
	})
	assert.Equal(t, "ConcurrentModificationException", pitrErrCode(err), "the pause survives the restore")

	restored.advance(10 * time.Second)

	_, err = restored.client.StartPointInTimeRecovery(t.Context(), &cognitoidpsdk.StartPointInTimeRecoveryInput{
		UserPoolId: aws.String(pool), RestoreId: out.Restoration.RestoreId,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"alice"}, restored.usernames(t, pool))
}
