package ecrpublic_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	ecrpublicsdk "github.com/aws/aws-sdk-go-v2/service/ecrpublic"
	"github.com/aws/aws-sdk-go-v2/service/ecrpublic/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/ecrpublic"
)

func requireAPIError(t *testing.T, err error, code string) {
	t.Helper()

	var apiErr smithy.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, code, apiErr.ErrorCode())
}

// newPremiumClient returns a client for a registry that is already verified.
func newPremiumClient(t *testing.T) *ecrpublicsdk.Client {
	t.Helper()

	client := newTestClient(t, newTestHandler())
	_, err := client.PutRegistryCatalogData(t.Context(), &ecrpublicsdk.PutRegistryCatalogDataInput{
		DisplayName: aws.String("Acme"),
	})
	require.NoError(t, err)

	return client
}

func createPremium(t *testing.T, client *ecrpublicsdk.Client, name string) {
	t.Helper()

	_, err := client.CreatePremiumRepository(t.Context(), &ecrpublicsdk.CreatePremiumRepositoryInput{
		RepositoryName:      aws.String(name),
		MarketplaceProducts: []string{"prod-1"},
	})
	require.NoError(t, err)
}

func setState(t *testing.T, client *ecrpublicsdk.Client, name string, state types.RepositoryState) {
	t.Helper()

	_, err := client.SetRepositoryState(t.Context(), &ecrpublicsdk.SetRepositoryStateInput{
		RepositoryName: aws.String(name),
		RepositoryType: types.RepositoryTypePremium,
		State:          state,
	})
	require.NoError(t, err)
}

func pushImage(t *testing.T, client *ecrpublicsdk.Client, repo, tag string) string {
	t.Helper()

	const seed = "a"

	ctx := t.Context()
	cfg := pushLayer(ctx, t, client, repo, []byte("config-"+seed))
	layer := pushLayer(ctx, t, client, repo, []byte("layer-"+seed))

	out, err := client.PutImage(ctx, &ecrpublicsdk.PutImageInput{
		RepositoryName: aws.String(repo),
		ImageManifest:  aws.String(buildManifest(cfg, layer)),
		ImageTag:       aws.String(tag),
	})
	require.NoError(t, err)

	return aws.ToString(out.Image.ImageId.ImageDigest)
}

func TestDescribeRegistries_PremiumStatus(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, newTestHandler())

	before, err := client.DescribeRegistries(t.Context(), &ecrpublicsdk.DescribeRegistriesInput{})
	require.NoError(t, err)
	require.Len(t, before.Registries, 1)
	assert.False(t, aws.ToBool(before.Registries[0].Verified))
	assert.Empty(t, before.Registries[0].PremiumStatus)

	_, err = client.PutRegistryCatalogData(t.Context(), &ecrpublicsdk.PutRegistryCatalogDataInput{
		DisplayName: aws.String("Acme"),
	})
	require.NoError(t, err)

	after, err := client.DescribeRegistries(t.Context(), &ecrpublicsdk.DescribeRegistriesInput{})
	require.NoError(t, err)
	assert.True(t, aws.ToBool(after.Registries[0].Verified))
	assert.Equal(t, types.RegistryPremiumStatusEnabled, after.Registries[0].PremiumStatus)
}

func TestCreatePremiumRepository(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mutate   func(*ecrpublicsdk.CreatePremiumRepositoryInput)
		name     string
		wantCode string
		verified bool
	}{
		{name: "ok", verified: true},
		{name: "unverified", wantCode: "ValidationException"},
		{
			name: "no products", verified: true, wantCode: "InvalidParameterException",
			mutate: func(in *ecrpublicsdk.CreatePremiumRepositoryInput) { in.MarketplaceProducts = []string{} },
		},
		{
			name: "six products", verified: true, wantCode: "InvalidParameterException",
			mutate: func(in *ecrpublicsdk.CreatePremiumRepositoryInput) {
				in.MarketplaceProducts = []string{"a", "b", "c", "d", "e", "f"}
			},
		},
		{
			name: "duplicate product", verified: true, wantCode: "InvalidParameterException",
			mutate: func(in *ecrpublicsdk.CreatePremiumRepositoryInput) {
				in.MarketplaceProducts = []string{"a", "a"}
			},
		},
		{
			name: "bad name", verified: true, wantCode: "InvalidParameterException",
			mutate: func(in *ecrpublicsdk.CreatePremiumRepositoryInput) { in.RepositoryName = aws.String("Bad Name") },
		},
		{
			name: "too many categories", verified: true, wantCode: "InvalidParameterException",
			mutate: func(in *ecrpublicsdk.CreatePremiumRepositoryInput) {
				in.CatalogData = &types.RepositoryCatalogDataInput{Categories: []types.RepositoryCategory{
					types.RepositoryCategoryBaseImages, types.RepositoryCategoryDatabases,
					types.RepositoryCategoryAiMl, types.RepositoryCategorySecurity,
				}}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := newTestClient(t, newTestHandler())

			if tc.verified {
				client = newPremiumClient(t)
			}

			in := &ecrpublicsdk.CreatePremiumRepositoryInput{
				RepositoryName:      aws.String("prem"),
				MarketplaceProducts: []string{"prod-1", "prod-2"},
				Tags:                []types.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
				CatalogData: &types.RepositoryCatalogDataInput{
					Description: aws.String("desc"),
					Categories:  []types.RepositoryCategory{types.RepositoryCategoryDatabases},
				},
			}
			if tc.mutate != nil {
				tc.mutate(in)
			}

			out, err := client.CreatePremiumRepository(t.Context(), in)
			if tc.wantCode != "" {
				require.Error(t, err)
				requireAPIError(t, err, tc.wantCode)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, out.PremiumRepository)
			assert.Equal(t, types.RepositoryStateDraft, out.PremiumRepository.State)
			assert.Equal(t, []string{"prod-1", "prod-2"}, out.PremiumRepository.MarketplaceProducts)
			assert.Equal(t, "arn:aws:ecr-public::"+testAccountID+":repository/prem",
				aws.ToString(out.PremiumRepository.RepositoryArn))
			assert.NotNil(t, out.PremiumRepository.CreatedAt)
			assert.Equal(t, "desc", aws.ToString(out.CatalogData.Description))
			assert.Equal(t, []types.RepositoryCategory{types.RepositoryCategoryDatabases}, out.CatalogData.Categories)

			tags, err := client.ListTagsForResource(t.Context(), &ecrpublicsdk.ListTagsForResourceInput{
				ResourceArn: out.PremiumRepository.RepositoryArn,
			})
			require.NoError(t, err)
			assert.Len(t, tags.Tags, 1)
		})
	}
}

func TestPremiumRepository_NamespaceIsolation(t *testing.T) {
	t.Parallel()

	client := newPremiumClient(t)
	ctx := t.Context()

	createPremium(t, client, "prem")

	_, err := client.CreateRepository(ctx, &ecrpublicsdk.CreateRepositoryInput{RepositoryName: aws.String("prem")})
	requireAPIError(t, err, "RepositoryAlreadyExistsException")

	_, err = client.CreateRepository(ctx, &ecrpublicsdk.CreateRepositoryInput{RepositoryName: aws.String("free")})
	require.NoError(t, err)

	_, err = client.CreatePremiumRepository(ctx, &ecrpublicsdk.CreatePremiumRepositoryInput{
		RepositoryName: aws.String("free"), MarketplaceProducts: []string{"p"},
	})
	requireAPIError(t, err, "RepositoryAlreadyExistsException")

	free, err := client.DescribeRepositories(ctx, &ecrpublicsdk.DescribeRepositoriesInput{})
	require.NoError(t, err)
	require.Len(t, free.Repositories, 1)
	assert.Equal(t, "free", aws.ToString(free.Repositories[0].RepositoryName))

	_, err = client.DescribeRepositories(ctx, &ecrpublicsdk.DescribeRepositoriesInput{
		RepositoryNames: []string{"prem"},
	})
	requireAPIError(t, err, "RepositoryNotFoundException")

	_, err = client.DeleteRepository(ctx, &ecrpublicsdk.DeleteRepositoryInput{RepositoryName: aws.String("prem")})
	requireAPIError(t, err, "RepositoryNotFoundException")

	_, err = client.GetRepositoryCatalogData(ctx, &ecrpublicsdk.GetRepositoryCatalogDataInput{
		RepositoryName: aws.String("prem"),
	})
	requireAPIError(t, err, "RepositoryNotFoundException")

	_, err = client.GetPremiumRepositoryCatalogData(ctx, &ecrpublicsdk.GetPremiumRepositoryCatalogDataInput{
		RepositoryName: aws.String("free"),
	})
	requireAPIError(t, err, "RepositoryNotFoundException")

	_, err = client.DeletePremiumRepository(ctx, &ecrpublicsdk.DeletePremiumRepositoryInput{
		RepositoryName: aws.String("free"),
	})
	requireAPIError(t, err, "RepositoryNotFoundException")
}

func TestDescribePremiumRepositories(t *testing.T) {
	t.Parallel()

	client := newPremiumClient(t)
	ctx := t.Context()

	for _, n := range []string{"c-repo", "a-repo", "b-repo"} {
		createPremium(t, client, n)
	}

	tests := []struct {
		in       *ecrpublicsdk.DescribePremiumRepositoriesInput
		name     string
		wantCode string
		want     []string
	}{
		{
			name: "all sorted",
			in:   &ecrpublicsdk.DescribePremiumRepositoriesInput{},
			want: []string{"a-repo", "b-repo", "c-repo"},
		},
		{
			name: "by name",
			in:   &ecrpublicsdk.DescribePremiumRepositoriesInput{RepositoryNames: []string{"b-repo"}},
			want: []string{"b-repo"},
		},
		{
			name:     "unknown name",
			in:       &ecrpublicsdk.DescribePremiumRepositoriesInput{RepositoryNames: []string{"nope"}},
			wantCode: "RepositoryNotFoundException",
		},
		{
			name: "names with max results",
			in: &ecrpublicsdk.DescribePremiumRepositoriesInput{
				RepositoryNames: []string{"a-repo"}, MaxResults: aws.Int32(1),
			},
			wantCode: "InvalidParameterException",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, err := client.DescribePremiumRepositories(ctx, tc.in)
			if tc.wantCode != "" {
				requireAPIError(t, err, tc.wantCode)

				return
			}

			require.NoError(t, err)

			got := make([]string, 0, len(out.Repositories))
			for _, r := range out.Repositories {
				got = append(got, aws.ToString(r.RepositoryName))
			}

			assert.Equal(t, tc.want, got)
		})
	}

	t.Run("pagination", func(t *testing.T) {
		t.Parallel()

		var got []string

		p := ecrpublicsdk.NewDescribePremiumRepositoriesPaginator(
			client,
			&ecrpublicsdk.DescribePremiumRepositoriesInput{
				MaxResults: aws.Int32(2),
			},
		)
		for p.HasMorePages() {
			out, err := p.NextPage(ctx)
			require.NoError(t, err)

			for _, r := range out.Repositories {
				got = append(got, aws.ToString(r.RepositoryName))
			}
		}

		assert.Equal(t, []string{"a-repo", "b-repo", "c-repo"}, got)
	})
}

func TestSetRepositoryState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		repoType types.RepositoryType
		wantCode string
		path     []types.RepositoryState
	}{
		{
			name:     "draft to available",
			repoType: types.RepositoryTypePremium,
			path:     []types.RepositoryState{types.RepositoryStateAvailable},
		},
		{
			name: "available to hidden and back", repoType: types.RepositoryTypePremium,
			path: []types.RepositoryState{
				types.RepositoryStateAvailable, types.RepositoryStateHidden, types.RepositoryStateAvailable,
			},
		},
		{
			name:     "same state",
			repoType: types.RepositoryTypePremium,
			path:     []types.RepositoryState{types.RepositoryStateDraft},
		},
		{
			name: "draft to hidden", repoType: types.RepositoryTypePremium,
			path: []types.RepositoryState{types.RepositoryStateHidden}, wantCode: "InvalidParameterException",
		},
		{
			name: "back to draft", repoType: types.RepositoryTypePremium,
			path:     []types.RepositoryState{types.RepositoryStateAvailable, types.RepositoryStateDraft},
			wantCode: "InvalidParameterException",
		},
		{
			name: "free type", repoType: types.RepositoryTypeFree,
			path: []types.RepositoryState{types.RepositoryStateAvailable}, wantCode: "InvalidParameterException",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := newPremiumClient(t)
			createPremium(t, client, "prem")

			var (
				out *ecrpublicsdk.SetRepositoryStateOutput
				err error
			)

			for _, st := range tc.path {
				out, err = client.SetRepositoryState(t.Context(), &ecrpublicsdk.SetRepositoryStateInput{
					RepositoryName: aws.String("prem"), RepositoryType: tc.repoType, State: st,
				})
			}

			if tc.wantCode != "" {
				requireAPIError(t, err, tc.wantCode)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.path[len(tc.path)-1], out.State)

			desc, err := client.DescribePremiumRepositories(
				t.Context(),
				&ecrpublicsdk.DescribePremiumRepositoriesInput{},
			)
			require.NoError(t, err)
			assert.Equal(t, out.State, desc.Repositories[0].State)
		})
	}

	t.Run("not found", func(t *testing.T) {
		t.Parallel()

		_, err := newPremiumClient(t).SetRepositoryState(t.Context(), &ecrpublicsdk.SetRepositoryStateInput{
			RepositoryName: aws.String("nope"), RepositoryType: types.RepositoryTypePremium,
			State: types.RepositoryStateAvailable,
		})
		requireAPIError(t, err, "RepositoryNotFoundException")
	})
}

func TestPutPremiumRepositoryProducts(t *testing.T) {
	t.Parallel()

	client := newPremiumClient(t)
	ctx := t.Context()

	createPremium(t, client, "prem")

	put := func(products ...string) error {
		_, err := client.PutPremiumRepositoryProducts(ctx, &ecrpublicsdk.PutPremiumRepositoryProductsInput{
			RepositoryName: aws.String("prem"), MarketplaceProducts: products,
		})

		return err
	}

	require.NoError(t, put("prod-2"), "removal is allowed while in DRAFT")
	require.NoError(t, put("prod-2", "prod-3"))
	requireAPIError(t, put([]string{}...), "InvalidParameterException")

	setState(t, client, "prem", types.RepositoryStateAvailable)

	requireAPIError(t, put("prod-3"), "InvalidParameterException")
	require.NoError(t, put("prod-2", "prod-3", "prod-4"))

	out, err := client.DescribePremiumRepositories(ctx, &ecrpublicsdk.DescribePremiumRepositoriesInput{})
	require.NoError(t, err)
	assert.Equal(t, []string{"prod-2", "prod-3", "prod-4"}, out.Repositories[0].MarketplaceProducts)

	_, err = client.PutPremiumRepositoryProducts(ctx, &ecrpublicsdk.PutPremiumRepositoryProductsInput{
		RepositoryName: aws.String("nope"), MarketplaceProducts: []string{"p"},
	})
	requireAPIError(t, err, "RepositoryNotFoundException")
}

func TestPutPremiumRepositoryCatalogData(t *testing.T) {
	t.Parallel()

	client := newPremiumClient(t)
	ctx := t.Context()

	_, err := client.CreatePremiumRepository(ctx, &ecrpublicsdk.CreatePremiumRepositoryInput{
		RepositoryName:      aws.String("prem"),
		MarketplaceProducts: []string{"p"},
		CatalogData: &types.RepositoryCatalogDataInput{
			AboutText: aws.String("about"), Description: aws.String("desc"), Architectures: []string{"x86-64"},
			LogoImageBlob: []byte("png"),
		},
	})
	require.NoError(t, err)

	out, err := client.PutPremiumRepositoryCatalogData(ctx, &ecrpublicsdk.PutPremiumRepositoryCatalogDataInput{
		RepositoryName: aws.String("prem"),
		CatalogData:    &types.RepositoryCatalogDataInput{Description: aws.String("new desc")},
	})
	require.NoError(t, err)
	assert.Equal(t, "new desc", aws.ToString(out.CatalogData.Description))
	assert.Equal(t, "about", aws.ToString(out.CatalogData.AboutText), "omitted fields are unchanged")
	assert.Equal(t, []string{"x86-64"}, out.CatalogData.Architectures)
	assert.NotEmpty(t, aws.ToString(out.CatalogData.LogoUrl))

	out, err = client.PutPremiumRepositoryCatalogData(ctx, &ecrpublicsdk.PutPremiumRepositoryCatalogDataInput{
		RepositoryName: aws.String("prem"),
		CatalogData:    &types.RepositoryCatalogDataInput{LogoImageBlob: []byte{}},
	})
	require.NoError(t, err)
	assert.Empty(t, aws.ToString(out.CatalogData.LogoUrl), "an empty logo blob removes the logo")

	got, err := client.GetPremiumRepositoryCatalogData(ctx, &ecrpublicsdk.GetPremiumRepositoryCatalogDataInput{
		RepositoryName: aws.String("prem"),
	})
	require.NoError(t, err)
	assert.Equal(t, "new desc", aws.ToString(got.CatalogData.Description))
	assert.Equal(t, "prem", aws.ToString(got.RepositoryName))

	_, err = client.PutPremiumRepositoryCatalogData(ctx, &ecrpublicsdk.PutPremiumRepositoryCatalogDataInput{
		RepositoryName: aws.String("prem"),
		CatalogData:    &types.RepositoryCatalogDataInput{Categories: []types.RepositoryCategory{"NOPE"}},
	})
	requireAPIError(t, err, "InvalidParameterException")
}

func TestPremiumRepositoryPolicy(t *testing.T) {
	t.Parallel()

	client := newPremiumClient(t)
	ctx := t.Context()

	createPremium(t, client, "prem")

	_, err := client.GetPremiumRepositoryPolicy(ctx, &ecrpublicsdk.GetPremiumRepositoryPolicyInput{
		RepositoryName: aws.String("prem"),
	})
	requireAPIError(t, err, "RepositoryPolicyNotFoundException")

	_, err = client.SetPremiumRepositoryPolicy(ctx, &ecrpublicsdk.SetPremiumRepositoryPolicyInput{
		RepositoryName: aws.String("prem"), PolicyText: aws.String("not json"),
	})
	requireAPIError(t, err, "InvalidParameterException")

	const policy = `{"Version":"2012-10-17","Statement":[]}`

	set, err := client.SetPremiumRepositoryPolicy(ctx, &ecrpublicsdk.SetPremiumRepositoryPolicyInput{
		RepositoryName: aws.String("prem"), PolicyText: aws.String(policy),
	})
	require.NoError(t, err)
	assert.JSONEq(t, policy, aws.ToString(set.PolicyText))
	assert.Equal(t, testAccountID, aws.ToString(set.RegistryId))

	got, err := client.GetPremiumRepositoryPolicy(ctx, &ecrpublicsdk.GetPremiumRepositoryPolicyInput{
		RepositoryName: aws.String("prem"),
	})
	require.NoError(t, err)
	assert.JSONEq(t, policy, aws.ToString(got.PolicyText))

	del, err := client.DeletePremiumRepositoryPolicy(ctx, &ecrpublicsdk.DeletePremiumRepositoryPolicyInput{
		RepositoryName: aws.String("prem"),
	})
	require.NoError(t, err)
	assert.JSONEq(t, policy, aws.ToString(del.PolicyText))

	_, err = client.DeletePremiumRepositoryPolicy(ctx, &ecrpublicsdk.DeletePremiumRepositoryPolicyInput{
		RepositoryName: aws.String("prem"),
	})
	requireAPIError(t, err, "RepositoryPolicyNotFoundException")

	_, err = client.GetRepositoryPolicy(ctx, &ecrpublicsdk.GetRepositoryPolicyInput{RepositoryName: aws.String("prem")})
	requireAPIError(t, err, "RepositoryNotFoundException")
}

func TestAssociateRepositories(t *testing.T) {
	t.Parallel()

	assoc := func(client *ecrpublicsdk.Client, free, prem string) error {
		_, err := client.AssociateRepositories(t.Context(), &ecrpublicsdk.AssociateRepositoriesInput{
			RepositoryName: aws.String(free), RepositoryType: types.RepositoryTypeFree,
			AssociatedRepositoryName: aws.String(prem), AssociatedRepositoryType: types.RepositoryTypePremium,
		})

		return err
	}

	setup := func(t *testing.T) *ecrpublicsdk.Client {
		t.Helper()

		client := newPremiumClient(t)
		createPremium(t, client, "prem")
		createPremium(t, client, "prem2")

		for _, n := range []string{"free", "free2"} {
			_, err := client.CreateRepository(
				t.Context(),
				&ecrpublicsdk.CreateRepositoryInput{RepositoryName: aws.String(n)},
			)
			require.NoError(t, err)
		}

		return client
	}

	t.Run("associate and describe both sides", func(t *testing.T) {
		t.Parallel()

		client := setup(t)
		require.NoError(t, assoc(client, "free", "prem"))

		prem, err := client.DescribePremiumRepositories(t.Context(), &ecrpublicsdk.DescribePremiumRepositoriesInput{
			RepositoryNames: []string{"prem"},
		})
		require.NoError(t, err)
		require.Len(t, prem.Repositories[0].AssociatedRepositories, 1)
		assert.Equal(t, "free", aws.ToString(prem.Repositories[0].AssociatedRepositories[0].RepositoryName))
		assert.Equal(t, types.RepositoryTypeFree, prem.Repositories[0].AssociatedRepositories[0].RepositoryType)

		free, err := client.DescribeRepositories(t.Context(), &ecrpublicsdk.DescribeRepositoriesInput{
			RepositoryNames: []string{"free"},
		})
		require.NoError(t, err)
		require.Len(t, free.Repositories[0].AssociatedRepositories, 1)
		assert.Equal(t, "prem", aws.ToString(free.Repositories[0].AssociatedRepositories[0].RepositoryName))
	})

	t.Run("already exists", func(t *testing.T) {
		t.Parallel()

		client := setup(t)
		require.NoError(t, assoc(client, "free", "prem"))
		requireAPIError(t, assoc(client, "free", "prem"), "AssociationAlreadyExistsException")
	})

	t.Run("limit exceeded", func(t *testing.T) {
		t.Parallel()

		client := setup(t)
		require.NoError(t, assoc(client, "free", "prem"))
		requireAPIError(t, assoc(client, "free", "prem2"), "LimitExceededException")
		requireAPIError(t, assoc(client, "free2", "prem"), "LimitExceededException")
	})

	t.Run("same type", func(t *testing.T) {
		t.Parallel()

		_, err := setup(t).AssociateRepositories(t.Context(), &ecrpublicsdk.AssociateRepositoriesInput{
			RepositoryName: aws.String("free"), RepositoryType: types.RepositoryTypeFree,
			AssociatedRepositoryName: aws.String("free2"), AssociatedRepositoryType: types.RepositoryTypeFree,
		})
		requireAPIError(t, err, "InvalidParameterException")
	})

	t.Run("missing repository", func(t *testing.T) {
		t.Parallel()

		requireAPIError(t, assoc(setup(t), "free", "nope"), "RepositoryNotFoundException")
		requireAPIError(t, assoc(setup(t), "prem", "prem2"), "RepositoryNotFoundException")
	})

	t.Run("disassociate", func(t *testing.T) {
		t.Parallel()

		client := setup(t)
		dis := func() error {
			_, err := client.DisassociateRepositories(t.Context(), &ecrpublicsdk.DisassociateRepositoriesInput{
				RepositoryName: aws.String("free"), RepositoryType: types.RepositoryTypeFree,
				AssociatedRepositoryName: aws.String("prem"), AssociatedRepositoryType: types.RepositoryTypePremium,
			})

			return err
		}

		requireAPIError(t, dis(), "AssociationNotFoundException")
		require.NoError(t, assoc(client, "free", "prem"))
		require.NoError(t, dis())
		requireAPIError(t, dis(), "AssociationNotFoundException")
		require.NoError(t, assoc(client, "free2", "prem"))
	})

	t.Run("delete clears association", func(t *testing.T) {
		t.Parallel()

		client := setup(t)
		require.NoError(t, assoc(client, "free", "prem"))

		_, err := client.DeletePremiumRepository(t.Context(), &ecrpublicsdk.DeletePremiumRepositoryInput{
			RepositoryName: aws.String("prem"),
		})
		require.NoError(t, err)

		free, err := client.DescribeRepositories(t.Context(), &ecrpublicsdk.DescribeRepositoriesInput{
			RepositoryNames: []string{"free"},
		})
		require.NoError(t, err)
		assert.Empty(t, free.Repositories[0].AssociatedRepositories)
	})
}

func TestPremiumRepository_ImageStatusAndEntitlement(t *testing.T) {
	t.Parallel()

	client := newPremiumClient(t)
	ctx := t.Context()

	createPremium(t, client, "prem")

	digest := pushImage(t, client, "prem", "v1")
	alias := registryAlias(t, client)

	entitled := func() error {
		_, err := client.DescribeEntitledImages(ctx, &ecrpublicsdk.DescribeEntitledImagesInput{
			RegistryAlias: aws.String(alias), RepositoryName: aws.String("prem"),
		})

		return err
	}

	setStatus := func(st types.ImageStatus, days *int32) (*ecrpublicsdk.SetImageStatusOutput, error) {
		return client.SetImageStatus(ctx, &ecrpublicsdk.SetImageStatusInput{
			RepositoryName: aws.String("prem"), RepositoryType: types.RepositoryTypePremium,
			ImageId: &types.ImageIdentifier{ImageTag: aws.String("v1")}, Status: st, DeprecationPeriodDays: days,
		})
	}

	requireAPIError(t, entitled(), "EntitlementNotFoundException")

	_, err := setStatus(types.ImageStatusDeprecated, aws.Int32(90))
	requireAPIError(t, err, "ValidationException")

	setState(t, client, "prem", types.RepositoryStateAvailable)

	_, err = client.BatchDeleteImage(ctx, &ecrpublicsdk.BatchDeleteImageInput{
		RepositoryName: aws.String("prem"), ImageIds: []types.ImageIdentifier{{ImageTag: aws.String("v1")}},
	})
	requireAPIError(t, err, "DeletionNotAllowedException")

	for name, tc := range map[string]struct {
		days   *int32
		status types.ImageStatus
	}{
		"deprecate without days":  {status: types.ImageStatusDeprecated},
		"deprecate days too low":  {status: types.ImageStatusDeprecated, days: aws.Int32(89)},
		"deprecate days too high": {status: types.ImageStatusDeprecated, days: aws.Int32(366)},
		"active with days":        {status: types.ImageStatusActive, days: aws.Int32(90)},
		"bad status":              {status: "BOGUS"},
	} {
		_, err = setStatus(tc.status, tc.days)
		require.Error(t, err, name)
		requireAPIError(t, err, "InvalidParameterException")
	}

	dep, err := setStatus(types.ImageStatusDeprecated, aws.Int32(90))
	require.NoError(t, err)
	assert.Equal(t, types.ImageStatusDeprecated, dep.Status)
	assert.Equal(t, digest, aws.ToString(dep.ImageId.ImageDigest))
	require.NotNil(t, dep.ScheduledDeletionAt)
	assert.WithinDuration(t, time.Now().Add(90*24*time.Hour), *dep.ScheduledDeletionAt, time.Minute)

	imgs, err := client.DescribeEntitledImages(ctx, &ecrpublicsdk.DescribeEntitledImagesInput{
		RegistryAlias: aws.String(alias), RepositoryName: aws.String("prem"),
	})
	require.NoError(t, err)
	require.Len(t, imgs.ImageDetails, 1)
	assert.Equal(t, types.ImageStatusDeprecated, imgs.ImageDetails[0].ImageStatus)
	assert.Equal(t, []string{"v1"}, imgs.ImageDetails[0].ImageTags)
	assert.NotNil(t, imgs.ImageDetails[0].ScheduledDeletionAt)

	byTag, err := client.DescribeEntitledImages(ctx, &ecrpublicsdk.DescribeEntitledImagesInput{
		RegistryAlias: aws.String(alias), RepositoryName: aws.String("prem"),
		ImageIds: []types.ImageIdentifier{{ImageTag: aws.String("v1")}},
	})
	require.NoError(t, err)
	assert.Len(t, byTag.ImageDetails, 1)

	_, err = client.DescribeEntitledImages(ctx, &ecrpublicsdk.DescribeEntitledImagesInput{
		RegistryAlias: aws.String(alias), RepositoryName: aws.String("prem"),
		ImageIds: []types.ImageIdentifier{{ImageTag: aws.String("nope")}},
	})
	requireAPIError(t, err, "ImageNotFoundException")

	tags, err := client.DescribeEntitledImageTags(ctx, &ecrpublicsdk.DescribeEntitledImageTagsInput{
		RegistryAlias: aws.String(alias), RepositoryName: aws.String("prem"),
	})
	require.NoError(t, err)
	require.Len(t, tags.ImageTagDetails, 1)
	assert.Equal(t, "v1", aws.ToString(tags.ImageTagDetails[0].ImageTag))
	assert.Equal(t, types.ImageStatusDeprecated, tags.ImageTagDetails[0].ImageDetail.ImageStatus)

	act, err := setStatus(types.ImageStatusActive, nil)
	require.NoError(t, err)
	assert.Equal(t, types.ImageStatusActive, act.Status)
	assert.Nil(t, act.ScheduledDeletionAt)

	_, err = client.SetImageStatus(ctx, &ecrpublicsdk.SetImageStatusInput{
		RepositoryName: aws.String("prem"), RepositoryType: types.RepositoryTypePremium,
		ImageId: &types.ImageIdentifier{ImageTag: aws.String("nope")}, Status: types.ImageStatusActive,
	})
	requireAPIError(t, err, "ImageNotFoundException")

	_, err = client.SetImageStatus(ctx, &ecrpublicsdk.SetImageStatusInput{
		RepositoryName: aws.String("prem"), RepositoryType: types.RepositoryTypeFree,
		ImageId: &types.ImageIdentifier{ImageTag: aws.String("v1")}, Status: types.ImageStatusActive,
	})
	requireAPIError(t, err, "InvalidParameterException")

	_, err = client.DescribeEntitledImages(ctx, &ecrpublicsdk.DescribeEntitledImagesInput{
		RegistryAlias: aws.String("someone-else"), RepositoryName: aws.String("prem"),
	})
	requireAPIError(t, err, "EntitlementNotFoundException")
}

func registryAlias(t *testing.T, client *ecrpublicsdk.Client) string {
	t.Helper()

	out, err := client.DescribeRegistries(t.Context(), &ecrpublicsdk.DescribeRegistriesInput{})
	require.NoError(t, err)

	return aws.ToString(out.Registries[0].Aliases[0].Name)
}

func TestDescribeEntitledRepositories(t *testing.T) {
	t.Parallel()

	client := newPremiumClient(t)
	ctx := t.Context()

	for _, n := range []string{"b-repo", "a-repo", "draft-repo"} {
		createPremium(t, client, n)
	}

	setState(t, client, "b-repo", types.RepositoryStateAvailable)
	setState(t, client, "a-repo", types.RepositoryStateAvailable)
	setState(t, client, "a-repo", types.RepositoryStateHidden)

	out, err := client.DescribeEntitledRepositories(ctx, &ecrpublicsdk.DescribeEntitledRepositoriesInput{})
	require.NoError(t, err)
	require.Len(t, out.Repositories, 2, "DRAFT repositories are not entitled")
	assert.Equal(t, "a-repo", aws.ToString(out.Repositories[0].RepositoryName))
	assert.Equal(t, types.RepositoryStateHidden, out.Repositories[0].State)
	assert.Equal(t, "prod-1", aws.ToString(out.Repositories[0].EntitledViaProductId))
	assert.Equal(t, "Acme", aws.ToString(out.Repositories[0].RegistryDisplayName))
	assert.Equal(t, registryAlias(t, client), aws.ToString(out.Repositories[0].RegistryAlias))

	page, err := client.DescribeEntitledRepositories(ctx, &ecrpublicsdk.DescribeEntitledRepositoriesInput{
		MaxResults: aws.Int32(1),
	})
	require.NoError(t, err)
	require.Len(t, page.Repositories, 1)
	assert.NotNil(t, page.NextToken)
}

func TestDescribeImageScanFindings(t *testing.T) {
	t.Parallel()

	client := newPremiumClient(t)
	ctx := t.Context()

	createPremium(t, client, "prem")
	digest := pushImage(t, client, "prem", "v1")

	_, err := client.CreateRepository(ctx, &ecrpublicsdk.CreateRepositoryInput{RepositoryName: aws.String("free")})
	require.NoError(t, err)

	pushImage(t, client, "free", "v1")

	tests := []struct {
		name     string
		repo     string
		tag      string
		repoType types.RepositoryType
		wantCode string
	}{
		{name: "premium by tag", repo: "prem", tag: "v1", repoType: types.RepositoryTypePremium},
		{name: "premium type omitted", repo: "prem", tag: "v1"},
		{name: "free repo", repo: "free", tag: "v1", wantCode: "UnsupportedCommandException"},
		{
			name:     "free type",
			repo:     "prem",
			tag:      "v1",
			repoType: types.RepositoryTypeFree,
			wantCode: "UnsupportedCommandException",
		},
		{name: "missing image", repo: "prem", tag: "nope", wantCode: "ImageNotFoundException"},
		{name: "missing repo", repo: "nope", tag: "v1", wantCode: "RepositoryNotFoundException"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, derr := client.DescribeImageScanFindings(ctx, &ecrpublicsdk.DescribeImageScanFindingsInput{
				RepositoryName: aws.String(tc.repo),
				ImageId:        &types.ImageIdentifier{ImageTag: aws.String(tc.tag)},
				RepositoryType: tc.repoType,
			})
			if tc.wantCode != "" {
				requireAPIError(t, derr, tc.wantCode)

				return
			}

			require.NoError(t, derr)
			assert.Equal(t, types.ScanStatusComplete, out.ImageScanStatus.Status)
			assert.Equal(t, digest, aws.ToString(out.ImageId.ImageDigest))
			assert.Empty(t, out.ImageScanFindings.Findings)
			assert.NotNil(t, out.ImageScanFindings.ImageScanCompletedAt)
		})
	}
}

func TestSetImageStatus_ManifestListOrdering(t *testing.T) {
	t.Parallel()

	client := newPremiumClient(t)
	ctx := t.Context()

	createPremium(t, client, "prem")

	child := pushImage(t, client, "prem", "child")
	index := `{"schemaVersion":2,"mediaType":"` + ociIndexMediaType + `","manifests":[{"digest":"` + child + `"}]}`

	_, err := client.PutImage(ctx, &ecrpublicsdk.PutImageInput{
		RepositoryName: aws.String("prem"), ImageManifest: aws.String(index), ImageTag: aws.String("index"),
		ImageManifestMediaType: aws.String(ociIndexMediaType),
	})
	require.NoError(t, err)

	setState(t, client, "prem", types.RepositoryStateAvailable)

	set := func(tag string, st types.ImageStatus, days int32) error {
		in := &ecrpublicsdk.SetImageStatusInput{
			RepositoryName: aws.String("prem"), RepositoryType: types.RepositoryTypePremium,
			ImageId: &types.ImageIdentifier{ImageTag: aws.String(tag)}, Status: st,
		}
		if st == types.ImageStatusDeprecated {
			in.DeprecationPeriodDays = aws.Int32(days)
		}

		_, serr := client.SetImageStatus(ctx, in)

		return serr
	}

	requireAPIError(t, set("child", types.ImageStatusDeprecated, 90), "ValidationException")
	require.NoError(t, set("index", types.ImageStatusDeprecated, 90))
	require.NoError(t, set("child", types.ImageStatusDeprecated, 90))
}

func TestPremiumImageExpiry(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		b := ecrpublic.NewInMemoryBackend(testAccountID, testRegion)

		_, err := b.PutRegistryCatalogData("Acme")
		require.NoError(t, err)

		_, err = b.CreatePremiumRepository("prem", []string{"p"}, nil, nil)
		require.NoError(t, err)

		upload, _, err := b.InitiateLayerUpload("", "prem")
		require.NoError(t, err)

		data := []byte("layer")
		_, err = b.UploadLayerPart("", "prem", upload, 0, int64(len(data)-1), data)
		require.NoError(t, err)

		digest, err := b.CompleteLayerUpload("", "prem", upload, []string{layerDigest(data)})
		require.NoError(t, err)

		_, err = b.PutImage("", "prem", ecrpublic.PutImageRequest{
			ImageManifest: buildManifest(digest, digest), ImageTag: "v1",
		})
		require.NoError(t, err)

		_, err = b.SetRepositoryState("", "prem", "PREMIUM", "AVAILABLE")
		require.NoError(t, err)

		regs, err := b.DescribeRegistries()
		require.NoError(t, err)

		alias := regs[0].Aliases[0].Name

		_, err = b.SetImageStatus(
			"",
			"prem",
			"PREMIUM",
			ecrpublic.ImageIdentifier{ImageTag: "v1"},
			"DEPRECATED",
			aws.Int32(90),
		)
		require.NoError(t, err)

		_, err = b.DeletePremiumRepository("", "prem")
		require.ErrorIs(t, err, ecrpublic.ErrRepositoryNotEmpty)

		time.Sleep(91 * 24 * time.Hour)

		imgs, err := b.DescribeEntitledImages(alias, "prem", nil)
		require.NoError(t, err)
		assert.Empty(t, imgs, "deprecated images vanish after the deletion time")

		_, err = b.DeletePremiumRepository("", "prem")
		require.NoError(t, err)
	})
}

func TestPublisherReports(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		b := ecrpublic.NewInMemoryBackend(testAccountID, testRegion)

		none, err := b.ListPublisherReports("", "")
		require.NoError(t, err)
		assert.Empty(t, none, "no premium repository, no reports")

		_, err = b.PutRegistryCatalogData("Acme")
		require.NoError(t, err)

		_, err = b.CreatePremiumRepository("prem", []string{"p"}, nil, nil)
		require.NoError(t, err)

		soon, err := b.ListPublisherReports("", "")
		require.NoError(t, err)
		assert.Empty(t, soon, "no period has completed yet")

		time.Sleep(70 * 24 * time.Hour)

		all, err := b.ListPublisherReports("", "")
		require.NoError(t, err)
		require.NotEmpty(t, all)

		weekly, err := b.ListPublisherReports("WEEKLY", "SUMMARY")
		require.NoError(t, err)
		require.NotEmpty(t, weekly)

		for _, r := range weekly {
			assert.Equal(t, "WEEKLY", r.Granularity)
			assert.Equal(t, "SUMMARY", r.ReportType)
			assert.Positive(t, r.SizeInBytes)
		}

		again, err := b.ListPublisherReports("", "")
		require.NoError(t, err)
		assert.Len(t, again, len(all), "listing again does not duplicate reports")

		url, err := b.GetDownloadURLForPublisherReport(all[0].ReportID)
		require.NoError(t, err)
		assert.Contains(t, url, all[0].ReportID)

		_, err = b.GetDownloadURLForPublisherReport("missing")
		require.ErrorIs(t, err, ecrpublic.ErrPublisherReportNotFound)

		_, err = b.ListPublisherReports("DAILY", "")
		require.ErrorIs(t, err, ecrpublic.ErrInvalidParameter)

		time.Sleep(400 * 24 * time.Hour)

		later, err := b.ListPublisherReports("", "")
		require.NoError(t, err)

		for _, r := range later {
			assert.WithinDuration(t, time.Now(), r.CreatedAt, 366*24*time.Hour, "only the last 365 days are listed")
		}
	})
}

func TestListPublisherReports_SDK(t *testing.T) {
	t.Parallel()

	client := newPremiumClient(t)
	ctx := t.Context()

	out, err := client.ListPublisherReports(ctx, &ecrpublicsdk.ListPublisherReportsInput{})
	require.NoError(t, err)
	assert.Empty(t, out.Reports)

	_, err = client.ListPublisherReports(ctx, &ecrpublicsdk.ListPublisherReportsInput{
		Granularity: "DAILY",
	})
	requireAPIError(t, err, "InvalidParameterException")

	_, err = client.ListPublisherReports(ctx, &ecrpublicsdk.ListPublisherReportsInput{
		NextToken: aws.String("bogus"),
	})
	requireAPIError(t, err, "InvalidParameterException")

	_, err = client.GetDownloadUrlForPublisherReport(ctx, &ecrpublicsdk.GetDownloadUrlForPublisherReportInput{
		ReportId: aws.String("missing"),
	})
	requireAPIError(t, err, "PublisherReportNotFoundException")
}

func TestPremiumRepository_PersistenceRoundTrip(t *testing.T) {
	t.Parallel()

	src := ecrpublic.NewInMemoryBackend(testAccountID, testRegion)

	_, err := src.PutRegistryCatalogData("Acme")
	require.NoError(t, err)

	_, err = src.CreatePremiumRepository("prem", []string{"p1", "p2"}, &ecrpublic.CatalogData{
		Description: "d", Categories: []string{"DATABASES"},
	}, map[string]string{"k": "v"})
	require.NoError(t, err)

	_, err = src.CreateRepository("free", nil, nil)
	require.NoError(t, err)
	require.NoError(t, src.AssociateRepositories("",
		ecrpublic.AssociatedRepository{RepositoryName: "free", RepositoryType: "FREE"},
		ecrpublic.AssociatedRepository{RepositoryName: "prem", RepositoryType: "PREMIUM"}))
	_, err = src.SetRepositoryState("", "prem", "PREMIUM", "AVAILABLE")
	require.NoError(t, err)
	_, err = src.SetPremiumRepositoryPolicy("", "prem", `{"Version":"2012-10-17"}`)
	require.NoError(t, err)

	dst := ecrpublic.NewInMemoryBackend(testAccountID, testRegion)
	require.NoError(t, dst.Restore(t.Context(), src.Snapshot(t.Context())))

	repos, err := dst.DescribePremiumRepositories("", nil)
	require.NoError(t, err)
	require.Len(t, repos, 1)
	assert.Equal(t, "AVAILABLE", repos[0].State)
	assert.Equal(t, []string{"p1", "p2"}, repos[0].MarketplaceProducts)
	assert.Equal(t, "free", repos[0].AssociatedRepositoryName)
	assert.Equal(t, []string{"DATABASES"}, repos[0].CatalogData.Categories)

	policy, err := dst.GetPremiumRepositoryPolicy("", "prem")
	require.NoError(t, err)
	assert.JSONEq(t, `{"Version":"2012-10-17"}`, policy)

	free, err := dst.DescribeRepositories("", nil)
	require.NoError(t, err)
	require.Len(t, free, 1)
	assert.Equal(t, "prem", free[0].AssociatedRepositoryName)
}
