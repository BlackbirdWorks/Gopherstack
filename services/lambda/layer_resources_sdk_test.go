package lambda_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	lambdasdk "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/lambda"
)

const layerTestARNPrefix = "arn:aws:lambda:us-east-1:123456789012:layer:"

func newLayerSDKClient(t *testing.T) (*lambdasdk.Client, *lambda.InMemoryBackend) {
	t.Helper()

	bk := newLayerBackend(t)
	h := lambda.NewHandler(bk)
	h.DefaultRegion = "us-east-1"
	h.AccountID = "123456789012"

	return newTestLambdaClient(t, h), bk
}

func sdkErrCode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func publishVersion(t *testing.T, client *lambdasdk.Client, name string, runtimes ...types.Runtime) {
	t.Helper()

	_, err := client.PublishLayerVersion(t.Context(), &lambdasdk.PublishLayerVersionInput{
		LayerName:          aws.String(name),
		Content:            &types.LayerVersionContentInput{ZipFile: []byte("PK")},
		CompatibleRuntimes: runtimes,
	})
	require.NoError(t, err)
}

func TestLayerLifecycle(t *testing.T) {
	t.Parallel()

	client, _ := newLayerSDKClient(t)
	ctx := t.Context()

	created, err := client.CreateLayer(ctx, &lambdasdk.CreateLayerInput{
		LayerName:   aws.String("lib"),
		Description: aws.String("first"),
		Tags:        map[string]string{"team": "a"},
	})
	require.NoError(t, err)
	assert.Equal(t, types.LayerStatePending, created.State)
	assert.Equal(t, types.LastUpdateStatusInProgress, created.LastUpdateStatus)
	assert.Equal(t, layerTestARNPrefix+"lib", aws.ToString(created.LayerArn))
	assert.Equal(t, "first", aws.ToString(created.Description))
	assert.NotEmpty(t, aws.ToString(created.LastModified))

	got, err := client.GetLayer(ctx, &lambdasdk.GetLayerInput{LayerName: aws.String("lib")})
	require.NoError(t, err)
	assert.Equal(t, types.LayerStateActive, got.State)
	assert.Equal(t, types.LastUpdateStatusSuccessful, got.LastUpdateStatus)

	byARN, err := client.GetLayer(ctx, &lambdasdk.GetLayerInput{LayerName: created.LayerArn})
	require.NoError(t, err)
	assert.Equal(t, "lib", aws.ToString(byARN.LayerName))

	updated, err := client.UpdateLayer(ctx, &lambdasdk.UpdateLayerInput{
		LayerName: aws.String("lib"), Description: aws.String("second"),
	})
	require.NoError(t, err)
	assert.Equal(t, "second", aws.ToString(updated.Description))
	assert.Equal(t, types.LastUpdateStatusInProgress, updated.LastUpdateStatus)

	kept, err := client.UpdateLayer(ctx, &lambdasdk.UpdateLayerInput{LayerName: aws.String("lib")})
	require.NoError(t, err)
	assert.Equal(t, "second", aws.ToString(kept.Description))

	cleared, err := client.UpdateLayer(ctx, &lambdasdk.UpdateLayerInput{
		LayerName: aws.String("lib"), Description: aws.String(""),
	})
	require.NoError(t, err)
	assert.Empty(t, aws.ToString(cleared.Description))

	deleted, err := client.DeleteLayer(ctx, &lambdasdk.DeleteLayerInput{LayerName: aws.String("lib")})
	require.NoError(t, err)
	assert.Equal(t, types.LayerStateDeleting, deleted.State)
	assert.Equal(t, created.LayerArn, deleted.LayerArn)

	_, err = client.GetLayer(ctx, &lambdasdk.GetLayerInput{LayerName: aws.String("lib")})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", sdkErrCode(t, err))
}

func TestLayerErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		call func(*testing.T, *lambdasdk.Client) error
		name string
		code string
	}{
		{
			name: "duplicate create",
			call: func(t *testing.T, c *lambdasdk.Client) error {
				t.Helper()

				_, err := c.CreateLayer(t.Context(), &lambdasdk.CreateLayerInput{LayerName: aws.String("dup")})
				require.NoError(t, err)

				_, err = c.CreateLayer(t.Context(), &lambdasdk.CreateLayerInput{LayerName: aws.String("dup")})

				return err
			},
			code: "ResourceConflictException",
		},
		{
			name: "invalid name",
			call: func(t *testing.T, c *lambdasdk.Client) error {
				t.Helper()

				_, err := c.CreateLayer(t.Context(), &lambdasdk.CreateLayerInput{LayerName: aws.String("bad name!")})

				return err
			},
			code: "InvalidParameterValueException",
		},
		{
			name: "get missing",
			call: func(t *testing.T, c *lambdasdk.Client) error {
				t.Helper()

				_, err := c.GetLayer(t.Context(), &lambdasdk.GetLayerInput{LayerName: aws.String("nope")})

				return err
			},
			code: "ResourceNotFoundException",
		},
		{
			name: "update missing",
			call: func(t *testing.T, c *lambdasdk.Client) error {
				t.Helper()

				_, err := c.UpdateLayer(t.Context(), &lambdasdk.UpdateLayerInput{LayerName: aws.String("nope")})

				return err
			},
			code: "ResourceNotFoundException",
		},
		{
			name: "delete missing",
			call: func(t *testing.T, c *lambdasdk.Client) error {
				t.Helper()

				_, err := c.DeleteLayer(t.Context(), &lambdasdk.DeleteLayerInput{LayerName: aws.String("nope")})

				return err
			},
			code: "ResourceNotFoundException",
		},
		{
			name: "versions without resource",
			call: func(t *testing.T, c *lambdasdk.Client) error {
				t.Helper()

				publishVersion(t, c, "legacy")

				_, err := c.GetLayer(t.Context(), &lambdasdk.GetLayerInput{LayerName: aws.String("legacy")})
				require.Error(t, err)

				_, err = c.DeleteLayer(t.Context(), &lambdasdk.DeleteLayerInput{LayerName: aws.String("legacy")})

				return err
			},
			code: "ResourceNotFoundException",
		},
		{
			name: "version arn as name",
			call: func(t *testing.T, c *lambdasdk.Client) error {
				t.Helper()

				_, err := c.GetLayer(t.Context(), &lambdasdk.GetLayerInput{
					LayerName: aws.String(layerTestARNPrefix + "lib:1"),
				})

				return err
			},
			code: "InvalidParameterValueException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, _ := newLayerSDKClient(t)

			err := tt.call(t, client)
			require.Error(t, err)
			assert.Equal(t, tt.code, sdkErrCode(t, err))
		})
	}
}

func TestLayerResourceWithVersions(t *testing.T) {
	t.Parallel()

	client, _ := newLayerSDKClient(t)
	ctx := t.Context()

	publishVersion(t, client, "legacy", types.RuntimePython312)
	publishVersion(t, client, "managed", types.RuntimePython312)

	_, err := client.CreateLayer(ctx, &lambdasdk.CreateLayerInput{
		LayerName: aws.String("managed"), Description: aws.String("adopted"),
	})
	require.NoError(t, err)

	_, err = client.CreateLayer(ctx, &lambdasdk.CreateLayerInput{LayerName: aws.String("empty")})
	require.NoError(t, err)

	tests := []struct {
		name   string
		states []types.LayerStateFilter
		want   []string
	}{
		{name: "all", want: []string{"empty", "legacy", "managed"}},
		{name: "none", states: []types.LayerStateFilter{types.LayerStateFilterNone}, want: []string{"legacy"}},
		{
			name:   "active",
			states: []types.LayerStateFilter{types.LayerStateFilterActive},
			want:   []string{"empty", "managed"},
		},
		{name: "pending", states: []types.LayerStateFilter{types.LayerStateFilterPending}},
		{
			name:   "none and active",
			states: []types.LayerStateFilter{types.LayerStateFilterNone, types.LayerStateFilterActive},
			want:   []string{"empty", "legacy", "managed"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out, listErr := client.ListLayers(ctx, &lambdasdk.ListLayersInput{States: tt.states})
			require.NoError(t, listErr)

			var names []string
			for _, l := range out.Layers {
				names = append(names, aws.ToString(l.LayerName))
			}

			assert.Equal(t, tt.want, names)
		})
	}
}

func TestLayerResourceListAndDelete(t *testing.T) {
	t.Parallel()

	client, _ := newLayerSDKClient(t)
	ctx := t.Context()

	publishVersion(t, client, "managed", types.RuntimePython312)

	_, err := client.CreateLayer(ctx, &lambdasdk.CreateLayerInput{
		LayerName: aws.String("managed"), Description: aws.String("adopted"),
	})
	require.NoError(t, err)

	_, err = client.CreateLayer(ctx, &lambdasdk.CreateLayerInput{LayerName: aws.String("empty")})
	require.NoError(t, err)

	out, err := client.ListLayers(ctx, &lambdasdk.ListLayersInput{CompatibleRuntime: types.RuntimePython312})
	require.NoError(t, err)
	require.Len(t, out.Layers, 1)
	assert.Equal(t, "managed", aws.ToString(out.Layers[0].LayerName))
	assert.Equal(t, "adopted", aws.ToString(out.Layers[0].Description))
	assert.Equal(t, types.LayerStateActive, out.Layers[0].State)
	assert.EqualValues(t, 1, out.Layers[0].LatestMatchingVersion.Version)

	versions, err := client.ListLayerVersions(ctx, &lambdasdk.ListLayerVersionsInput{LayerName: aws.String("empty")})
	require.NoError(t, err)
	assert.Empty(t, versions.LayerVersions)

	_, err = client.DeleteLayer(ctx, &lambdasdk.DeleteLayerInput{LayerName: aws.String("managed")})
	require.NoError(t, err)

	_, err = client.GetLayerVersion(ctx, &lambdasdk.GetLayerVersionInput{
		LayerName: aws.String("managed"), VersionNumber: aws.Int64(1),
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", sdkErrCode(t, err))

	_, err = client.ListLayerVersions(ctx, &lambdasdk.ListLayerVersionsInput{LayerName: aws.String("managed")})
	require.Error(t, err)

	publishVersion(t, client, "managed")

	again, err := client.ListLayerVersions(ctx, &lambdasdk.ListLayerVersionsInput{LayerName: aws.String("managed")})
	require.NoError(t, err)
	require.Len(t, again.LayerVersions, 1)
	assert.EqualValues(t, 1, again.LayerVersions[0].Version)
}

func TestLayerTags(t *testing.T) {
	t.Parallel()

	client, _ := newLayerSDKClient(t)
	ctx := t.Context()

	created, err := client.CreateLayer(ctx, &lambdasdk.CreateLayerInput{
		LayerName: aws.String("tagged"), Tags: map[string]string{"a": "1"},
	})
	require.NoError(t, err)

	tags, err := client.ListTags(ctx, &lambdasdk.ListTagsInput{Resource: created.LayerArn})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"a": "1"}, tags.Tags)

	_, err = client.TagResource(ctx, &lambdasdk.TagResourceInput{
		Resource: created.LayerArn, Tags: map[string]string{"b": "2"},
	})
	require.NoError(t, err)

	_, err = client.UntagResource(ctx, &lambdasdk.UntagResourceInput{
		Resource: created.LayerArn, TagKeys: []string{"a"},
	})
	require.NoError(t, err)

	tags, err = client.ListTags(ctx, &lambdasdk.ListTagsInput{Resource: created.LayerArn})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"b": "2"}, tags.Tags)

	_, err = client.DeleteLayer(ctx, &lambdasdk.DeleteLayerInput{LayerName: aws.String("tagged")})
	require.NoError(t, err)

	_, err = client.ListTags(ctx, &lambdasdk.ListTagsInput{Resource: created.LayerArn})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", sdkErrCode(t, err))
}

func TestLayerResourcePersists(t *testing.T) {
	t.Parallel()

	client, bk := newLayerSDKClient(t)
	ctx := t.Context()

	_, err := client.CreateLayer(ctx, &lambdasdk.CreateLayerInput{
		LayerName: aws.String("kept"), Description: aws.String("d"), Tags: map[string]string{"k": "v"},
	})
	require.NoError(t, err)

	restored, restoredBk := newLayerSDKClient(t)
	require.NoError(t, restoredBk.Restore(ctx, bk.Snapshot(ctx)))

	got, err := restored.GetLayer(ctx, &lambdasdk.GetLayerInput{LayerName: aws.String("kept")})
	require.NoError(t, err)
	assert.Equal(t, "d", aws.ToString(got.Description))

	tags, err := restored.ListTags(ctx, &lambdasdk.ListTagsInput{Resource: got.LayerArn})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"k": "v"}, tags.Tags)
}
