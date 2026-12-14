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

func newProjectsClient(t *testing.T) *bedrocksdk.Client {
	t.Helper()

	return newTestBedrockClient(t, bedrock.NewHandler(bedrock.NewInMemoryBackend("000000000000", "us-east-1")))
}

func TestProjectLifecycle(t *testing.T) {
	t.Parallel()

	client := newProjectsClient(t)
	ctx := t.Context()

	created, err := client.CreateProject(ctx, &bedrocksdk.CreateProjectInput{
		Name: aws.String("alpha"),
		Tags: []types.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
	})
	require.NoError(t, err)
	assert.Equal(t, types.ProjectStatusActive, created.Status)
	assert.Equal(t, types.DataRetentionModeInherit, created.DataRetention.Mode)
	assert.Contains(t, aws.ToString(created.Id), "proj_")
	assert.Contains(t, aws.ToString(created.Arn), ":project/"+aws.ToString(created.Id))
	assert.False(t, created.CreatedAt.IsZero())

	tagged, err := client.ListTagsForResource(ctx, &bedrocksdk.ListTagsForResourceInput{ResourceARN: created.Arn})
	require.NoError(t, err)
	require.Len(t, tagged.Tags, 1)

	byARN, err := client.GetProject(ctx, &bedrocksdk.GetProjectInput{ProjectIdentifier: created.Arn})
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(created.Id), aws.ToString(byARN.Id))

	updated, err := client.UpdateProject(ctx, &bedrocksdk.UpdateProjectInput{
		ProjectIdentifier: created.Id,
		Name:              aws.String("beta"),
		DataRetention:     &types.ProjectDataRetention{Mode: types.DataRetentionModeNone},
	})
	require.NoError(t, err)
	assert.Equal(t, "beta", aws.ToString(updated.Name))
	assert.Equal(t, types.DataRetentionModeNone, updated.DataRetention.Mode)

	archived, err := client.ArchiveProject(ctx, &bedrocksdk.ArchiveProjectInput{ProjectIdentifier: created.Id})
	require.NoError(t, err)
	assert.Equal(t, types.ProjectStatusArchived, archived.Status)
	require.NotNil(t, archived.ArchivedAt)

	_, err = client.UpdateProject(ctx, &bedrocksdk.UpdateProjectInput{
		ProjectIdentifier: created.Id, Name: aws.String("gamma"),
	})
	assert.Equal(t, "ConflictException", apiErrorCode(err))
}

func TestListProjects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		filter types.ProjectStatus
		want   int
	}{
		{name: "all", want: 4},
		{name: "active", filter: types.ProjectStatusActive, want: 3},
		{name: "archived", filter: types.ProjectStatusArchived, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newProjectsClient(t)
			ctx := t.Context()

			var first *bedrocksdk.CreateProjectOutput

			for _, n := range []string{"a", "b", "c"} {
				out, err := client.CreateProject(ctx, &bedrocksdk.CreateProjectInput{Name: aws.String(n)})
				require.NoError(t, err)

				if first == nil {
					first = out
				}
			}

			_, err := client.ArchiveProject(ctx, &bedrocksdk.ArchiveProjectInput{ProjectIdentifier: first.Id})
			require.NoError(t, err)

			var got []types.ProjectSummary

			pager := bedrocksdk.NewListProjectsPaginator(client, &bedrocksdk.ListProjectsInput{
				MaxResults: aws.Int32(2), StatusFilter: tt.filter,
			})
			for pager.HasMorePages() {
				page, perr := pager.NextPage(ctx)
				require.NoError(t, perr)

				got = append(got, page.ProjectSummaries...)
			}

			assert.Len(t, got, tt.want)
		})
	}
}

func TestProjectErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		call func(*bedrocksdk.Client) error
		name string
		want string
	}{
		{
			name: "get missing",
			want: "ResourceNotFoundException",
			call: func(c *bedrocksdk.Client) error {
				_, err := c.GetProject(
					t.Context(),
					&bedrocksdk.GetProjectInput{ProjectIdentifier: aws.String("proj_nope")},
				)

				return err
			},
		},
		{
			name: "foreign arn",
			want: "ValidationException",
			call: func(c *bedrocksdk.Client) error {
				_, err := c.GetProject(t.Context(), &bedrocksdk.GetProjectInput{
					ProjectIdentifier: aws.String("arn:aws:bedrock:eu-west-1:111111111111:project/proj_x"),
				})

				return err
			},
		},
		{
			name: "bad retention mode",
			want: "ValidationException",
			call: func(c *bedrocksdk.Client) error {
				_, err := c.CreateProject(t.Context(), &bedrocksdk.CreateProjectInput{
					Name: aws.String("x"), DataRetention: &types.ProjectDataRetention{Mode: "forever"},
				})

				return err
			},
		},
		{
			name: "archive default",
			want: "ValidationException",
			call: func(c *bedrocksdk.Client) error {
				_, err := c.ArchiveProject(t.Context(), &bedrocksdk.ArchiveProjectInput{
					ProjectIdentifier: aws.String("default"),
				})

				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, apiErrorCode(tt.call(newProjectsClient(t))))
		})
	}
}

func TestDataRetentionStorage(t *testing.T) {
	t.Parallel()

	cfg := &types.DataRetentionStorageConfiguration{
		KmsKeyArn:     aws.String("arn:aws:kms:us-east-1:000000000000:key/1234abcd-12ab-34cd-56ef-1234567890ab"),
		S3BucketArn:   aws.String("arn:aws:s3:::retention-bucket"),
		S3BucketOwner: aws.String("000000000000"),
	}

	client := newProjectsClient(t)
	ctx := t.Context()

	proj, err := client.CreateProject(ctx, &bedrocksdk.CreateProjectInput{Name: aws.String("p")})
	require.NoError(t, err)

	tests := []struct {
		put    func() (types.DataRetentionStorageScope, error)
		get    func() (types.DataRetentionStorageScope, error)
		del    func() error
		name   string
		scope  types.DataRetentionStorageScope
		bucket bool
	}{
		{
			name: "account", scope: types.DataRetentionStorageScopeAccount, bucket: true,
			put: func() (types.DataRetentionStorageScope, error) {
				o, e := client.PutAccountDataRetentionStorage(ctx, &bedrocksdk.PutAccountDataRetentionStorageInput{
					ModelProvider:      types.DataRetentionStorageModelProviderAnthropic,
					StorageDestination: types.DataRetentionStorageDestinationCustomerManaged, StorageConfiguration: cfg,
				})
				if e != nil {
					return "", e
				}

				return o.Scope, nil
			},
			get: func() (types.DataRetentionStorageScope, error) {
				o, e := client.GetAccountDataRetentionStorage(ctx, &bedrocksdk.GetAccountDataRetentionStorageInput{
					ModelProvider: types.DataRetentionStorageModelProviderAnthropic,
				})
				if e != nil {
					return "", e
				}

				return o.Scope, nil
			},
			del: func() error {
				_, e := client.DeleteAccountDataRetentionStorage(
					ctx,
					&bedrocksdk.DeleteAccountDataRetentionStorageInput{
						ModelProvider: types.DataRetentionStorageModelProviderAnthropic,
					},
				)

				return e
			},
		},
		{
			name: "organization", scope: types.DataRetentionStorageScopeOrganization,
			put: func() (types.DataRetentionStorageScope, error) {
				o, e := client.PutOrganizationDataRetentionStorage(ctx,
					&bedrocksdk.PutOrganizationDataRetentionStorageInput{
						ModelProvider:      types.DataRetentionStorageModelProviderOpenai,
						StorageDestination: types.DataRetentionStorageDestinationAmazonManaged,
					})
				if e != nil {
					return "", e
				}

				return o.Scope, nil
			},
			get: func() (types.DataRetentionStorageScope, error) {
				o, e := client.GetOrganizationDataRetentionStorage(ctx,
					&bedrocksdk.GetOrganizationDataRetentionStorageInput{
						ModelProvider: types.DataRetentionStorageModelProviderOpenai,
					})
				if e != nil {
					return "", e
				}

				return o.Scope, nil
			},
			del: func() error {
				_, e := client.DeleteOrganizationDataRetentionStorage(ctx,
					&bedrocksdk.DeleteOrganizationDataRetentionStorageInput{
						ModelProvider: types.DataRetentionStorageModelProviderOpenai,
					})

				return e
			},
		},
		{
			name: "project", scope: types.DataRetentionStorageScopeProject, bucket: true,
			put: func() (types.DataRetentionStorageScope, error) {
				o, e := client.PutProjectDataRetentionStorage(ctx, &bedrocksdk.PutProjectDataRetentionStorageInput{
					ProjectIdentifier: proj.Arn, ModelProvider: types.DataRetentionStorageModelProviderAnthropic,
					StorageDestination: types.DataRetentionStorageDestinationCustomerManaged, StorageConfiguration: cfg,
				})
				if e != nil {
					return "", e
				}

				assert.Equal(t, aws.ToString(proj.Arn), aws.ToString(o.ProjectArn))

				return o.Scope, nil
			},
			get: func() (types.DataRetentionStorageScope, error) {
				o, e := client.GetProjectDataRetentionStorage(ctx, &bedrocksdk.GetProjectDataRetentionStorageInput{
					ProjectIdentifier: proj.Id, ModelProvider: types.DataRetentionStorageModelProviderAnthropic,
				})
				if e != nil {
					return "", e
				}

				return o.Scope, nil
			},
			del: func() error {
				_, e := client.DeleteProjectDataRetentionStorage(
					ctx,
					&bedrocksdk.DeleteProjectDataRetentionStorageInput{
						ProjectIdentifier: proj.Id, ModelProvider: types.DataRetentionStorageModelProviderAnthropic,
					},
				)

				return e
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, "ResourceNotFoundException", apiErrorCode(tt.del()))

			scope, putErr := tt.put()
			require.NoError(t, putErr)
			assert.Equal(t, tt.scope, scope)

			scope, getErr := tt.get()
			require.NoError(t, getErr)
			assert.Equal(t, tt.scope, scope)

			require.NoError(t, tt.del())

			_, getErr = tt.get()
			assert.Equal(t, "ResourceNotFoundException", apiErrorCode(getErr))
		})
	}
}

func TestDataRetentionStorageValidation(t *testing.T) {
	t.Parallel()

	good := types.DataRetentionStorageConfiguration{
		KmsKeyArn:     aws.String("arn:aws:kms:us-east-1:000000000000:key/1234abcd-12ab-34cd-56ef-1234567890ab"),
		S3BucketArn:   aws.String("arn:aws:s3:::retention-bucket"),
		S3BucketOwner: aws.String("000000000000"),
	}

	tests := []struct {
		mutate      func(c *types.DataRetentionStorageConfiguration)
		name        string
		destination types.DataRetentionStorageDestination
		noConfig    bool
	}{
		{name: "customer managed without config", destination: "customer_managed", noConfig: true},
		{name: "amazon managed with config", destination: "amazon_managed"},
		{name: "unknown destination", destination: "somewhere", noConfig: true},
		{
			name: "kms alias", destination: "customer_managed",
			mutate: func(c *types.DataRetentionStorageConfiguration) {
				c.KmsKeyArn = aws.String("arn:aws:kms:us-east-1:000000000000:alias/x")
			},
		},
		{
			name: "bad bucket", destination: "customer_managed",
			mutate: func(c *types.DataRetentionStorageConfiguration) { c.S3BucketArn = aws.String("bucket") },
		},
		{
			name: "bad owner", destination: "customer_managed",
			mutate: func(c *types.DataRetentionStorageConfiguration) { c.S3BucketOwner = aws.String("1") },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := good
			if tt.mutate != nil {
				tt.mutate(&cfg)
			}

			in := &bedrocksdk.PutAccountDataRetentionStorageInput{
				ModelProvider: types.DataRetentionStorageModelProviderAnthropic, StorageDestination: tt.destination,
			}
			if !tt.noConfig {
				in.StorageConfiguration = &cfg
			}

			_, err := newProjectsClient(t).PutAccountDataRetentionStorage(t.Context(), in)
			assert.Equal(t, "ValidationException", apiErrorCode(err))
		})
	}
}

func TestProjectsSurviveSnapshotRestore(t *testing.T) {
	t.Parallel()

	src := bedrock.NewInMemoryBackend("000000000000", "us-east-1")
	p, err := src.CreateProject("persisted", "none", []bedrock.Tag{{Key: "k", Value: "v"}})
	require.NoError(t, err)

	_, err = src.PutDataRetentionStorage("account", "", "openai", "amazon_managed", nil)
	require.NoError(t, err)

	_, err = src.ArchiveProject(p.ID)
	require.NoError(t, err)

	dst := bedrock.NewInMemoryBackend("000000000000", "us-east-1")
	require.NoError(t, dst.Restore(t.Context(), src.Snapshot(t.Context())))

	got, err := dst.GetProject(p.Arn)
	require.NoError(t, err)
	assert.Equal(t, "archived", got.Status)
	assert.Equal(t, "none", got.DataRetentionMode)
	assert.Equal(t, []bedrock.Tag{{Key: "k", Value: "v"}}, got.Tags)

	rec, err := dst.GetDataRetentionStorage("account", "", "openai")
	require.NoError(t, err)
	assert.Equal(t, "amazon_managed", rec.StorageDestination)

	_, err = dst.GetProject("default")
	require.NoError(t, err)
}
