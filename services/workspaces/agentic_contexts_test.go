package workspaces_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	wssdk "github.com/aws/aws-sdk-go-v2/service/workspaces"
	"github.com/aws/aws-sdk-go-v2/service/workspaces/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createCtx(t *testing.T, client *wssdk.Client, name string, ct types.AgenticContextType) string {
	t.Helper()

	out, err := client.CreateAgenticContext(t.Context(), &wssdk.CreateAgenticContextInput{
		Name: aws.String(name), ContextType: ct,
		TargetFilePath: aws.String(name + ".md"), ContextBody: aws.String("# " + name),
		Description: aws.String("desc " + name),
	})
	require.NoError(t, err)

	return aws.ToString(out.AgenticContextId)
}

func TestAgenticContext_Lifecycle(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)

	id := createCtx(t, client, "review", types.AgenticContextTypeSkill)

	got, err := client.GetAgenticContext(t.Context(), &wssdk.GetAgenticContextInput{AgenticContextId: aws.String(id)})
	require.NoError(t, err)

	c := got.AgenticContext
	assert.Equal(t, id, aws.ToString(c.Id))
	assert.Equal(t, "review", aws.ToString(c.Name))
	assert.Equal(t, types.AgenticContextTypeSkill, c.ContextType)
	assert.Equal(t, "review.md", aws.ToString(c.TargetFilePath))
	assert.Equal(t, "# review", aws.ToString(c.ContextBody))
	assert.EqualValues(t, len("# review"), aws.ToInt32(c.ContextBodySizeBytes))
	assert.Equal(t, "desc review", aws.ToString(c.Description))
	require.NotNil(t, c.CreatedAt)
	require.NotNil(t, c.UpdatedAt)

	meta, err := client.BatchGetAgenticContextMetadata(t.Context(), &wssdk.BatchGetAgenticContextMetadataInput{
		AgenticContextIds: []string{id, "ctx-missing", id},
	})
	require.NoError(t, err)
	require.Len(t, meta.AgenticContextMetadata, 1)
	assert.Equal(t, id, aws.ToString(meta.AgenticContextMetadata[0].Id))
	require.Len(t, meta.Errors, 1)
	assert.Equal(t, "ctx-missing", aws.ToString(meta.Errors[0].AgenticContextId))
	assert.Equal(t, types.AgenticContextErrorCodeNotFound, meta.Errors[0].ErrorCode)

	_, err = client.DeleteAgenticContext(
		t.Context(),
		&wssdk.DeleteAgenticContextInput{AgenticContextId: aws.String(id)},
	)
	require.NoError(t, err)

	_, err = client.GetAgenticContext(t.Context(), &wssdk.GetAgenticContextInput{AgenticContextId: aws.String(id)})

	var nf *types.ResourceNotFoundException
	require.ErrorAs(t, err, &nf)

	_, err = client.DeleteAgenticContext(
		t.Context(),
		&wssdk.DeleteAgenticContextInput{AgenticContextId: aws.String(id)},
	)
	require.ErrorAs(t, err, &nf)
}

func TestCreateAgenticContext_Validation(t *testing.T) {
	t.Parallel()

	base := func() *wssdk.CreateAgenticContextInput {
		return &wssdk.CreateAgenticContextInput{
			Name: aws.String("n"), ContextType: types.AgenticContextTypeSteering,
			TargetFilePath: aws.String("n.md"), ContextBody: aws.String("body"),
		}
	}

	tests := []struct {
		mutate func(*wssdk.CreateAgenticContextInput)
		name   string
	}{
		{name: "empty name", mutate: func(in *wssdk.CreateAgenticContextInput) { in.Name = aws.String("") }},
		{name: "bad type", mutate: func(in *wssdk.CreateAgenticContextInput) { in.ContextType = "OTHER" }},
		{
			name:   "path with slash",
			mutate: func(in *wssdk.CreateAgenticContextInput) { in.TargetFilePath = aws.String("a/b.md") },
		},
		{name: "dot path", mutate: func(in *wssdk.CreateAgenticContextInput) { in.TargetFilePath = aws.String(".") }},
		{
			name:   "dotdot path",
			mutate: func(in *wssdk.CreateAgenticContextInput) { in.TargetFilePath = aws.String("..") },
		},
		{name: "long path", mutate: func(in *wssdk.CreateAgenticContextInput) {
			in.TargetFilePath = aws.String(strings.Repeat("a", 256))
		}},
		{name: "missing body", mutate: func(in *wssdk.CreateAgenticContextInput) { in.ContextBody = nil }},
		{name: "huge body", mutate: func(in *wssdk.CreateAgenticContextInput) {
			in.ContextBody = aws.String(strings.Repeat("x", 1<<20+1))
		}},
		{name: "duplicate tag keys", mutate: func(in *wssdk.CreateAgenticContextInput) {
			in.Tags = []types.Tag{
				{Key: aws.String("k"), Value: aws.String("1")},
				{Key: aws.String("k"), Value: aws.String("2")},
			}
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := newTestHandlerAndClient(t)
			in := base()
			tc.mutate(in)

			_, err := client.CreateAgenticContext(t.Context(), in)

			var ve *types.ValidationException
			require.ErrorAs(t, err, &ve)
		})
	}
}

func TestCreateAgenticContext_ClientToken(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)

	in := func(body string) *wssdk.CreateAgenticContextInput {
		return &wssdk.CreateAgenticContextInput{
			Name: aws.String("tok"), ContextType: types.AgenticContextTypeWorkflow, ClientToken: aws.String("t1"),
			TargetFilePath: aws.String("tok.md"), ContextBody: aws.String(body),
		}
	}

	first, err := client.CreateAgenticContext(t.Context(), in("a"))
	require.NoError(t, err)

	replay, err := client.CreateAgenticContext(t.Context(), in("a"))
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(first.AgenticContextId), aws.ToString(replay.AgenticContextId))

	_, err = client.CreateAgenticContext(t.Context(), in("different"))

	var ve *types.ValidationException
	require.ErrorAs(t, err, &ve)

	_, err = client.DeleteAgenticContext(t.Context(), &wssdk.DeleteAgenticContextInput{
		AgenticContextId: first.AgenticContextId,
	})
	require.NoError(t, err)

	_, err = client.CreateAgenticContext(t.Context(), in("a"))

	var nf *types.ResourceNotFoundException
	require.ErrorAs(t, err, &nf, "a token whose context was deleted")
}

func TestCreateAgenticContext_DuplicateName(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)
	id := createCtx(t, client, "dup", types.AgenticContextTypeSteering)

	_, err := client.CreateAgenticContext(t.Context(), &wssdk.CreateAgenticContextInput{
		Name: aws.String("dup"), ContextType: types.AgenticContextTypeSkill,
		TargetFilePath: aws.String("other.md"), ContextBody: aws.String("x"),
	})

	var conflict *types.ConflictException
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, id, aws.ToString(conflict.ResourceId))
}

func TestListAgenticContexts_FilterAndPaging(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)

	for i, ct := range []types.AgenticContextType{
		types.AgenticContextTypeSkill, types.AgenticContextTypeSteering,
		types.AgenticContextTypeSkill, types.AgenticContextTypeWorkflow, types.AgenticContextTypeSkill,
	} {
		createCtx(t, client, "c"+string(rune('a'+i)), ct)
	}

	tests := []struct {
		name     string
		filter   types.AgenticContextType
		pageSize int32
		want     int
	}{
		{name: "all", pageSize: 100, want: 5},
		{name: "skills", filter: types.AgenticContextTypeSkill, pageSize: 100, want: 3},
		{name: "workflow", filter: types.AgenticContextTypeWorkflow, pageSize: 100, want: 1},
		{name: "paged", pageSize: 2, want: 5},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var (
				total int
				token *string
			)

			for {
				out, err := client.ListAgenticContexts(t.Context(), &wssdk.ListAgenticContextsInput{
					ContextType: tc.filter, MaxResults: aws.Int32(tc.pageSize), NextToken: token,
				})
				require.NoError(t, err)

				total += len(out.AgenticContextSummaries)

				if token = out.NextToken; token == nil {
					break
				}
			}

			assert.Equal(t, tc.want, total)
		})
	}
}

func TestAgenticContext_Tags(t *testing.T) {
	t.Parallel()

	client := newTestHandlerAndClient(t)

	out, err := client.CreateAgenticContext(t.Context(), &wssdk.CreateAgenticContextInput{
		Name: aws.String("tagged"), ContextType: types.AgenticContextTypeSteering,
		TargetFilePath: aws.String("t.md"), ContextBody: aws.String("b"),
		Tags: []types.Tag{{Key: aws.String("team"), Value: aws.String("a")}},
	})
	require.NoError(t, err)

	tags, err := client.DescribeTags(t.Context(), &wssdk.DescribeTagsInput{ResourceId: out.AgenticContextId})
	require.NoError(t, err)
	require.Len(t, tags.TagList, 1)
	assert.Equal(t, "team", aws.ToString(tags.TagList[0].Key))

	_, err = client.DeleteAgenticContext(t.Context(), &wssdk.DeleteAgenticContextInput{
		AgenticContextId: out.AgenticContextId,
	})
	require.NoError(t, err)

	tags, err = client.DescribeTags(t.Context(), &wssdk.DescribeTagsInput{ResourceId: out.AgenticContextId})
	require.NoError(t, err)
	assert.Empty(t, tags.TagList)
}

func isValidation(err error) bool {
	var ve *types.ValidationException

	return errors.As(err, &ve)
}

func isNotFound(err error) bool {
	var nf *types.ResourceNotFoundException

	return errors.As(err, &nf)
}
