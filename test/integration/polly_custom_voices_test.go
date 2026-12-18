package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	pollysdk "github.com/aws/aws-sdk-go-v2/service/polly"
	pollytypes "github.com/aws/aws-sdk-go-v2/service/polly/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegration_Polly_CustomVoicesAndTags(t *testing.T) {
	t.Parallel()

	client := createPollyClient(t)
	ctx := t.Context()

	created, err := client.CreateVoice(ctx, &pollysdk.CreateVoiceInput{
		Name:          aws.String("integ-" + uuid.NewString()[:8]),
		LanguageCode:  pollytypes.CustomVoiceLanguageCodeEnUs,
		TermsAccepted: true,
		Tags:          map[string]string{"env": "integ"},
		VoiceCreationData: &pollytypes.VoiceCreationData{Recordings: []pollytypes.Recording{{
			Format: pollytypes.AudioFormatWav,
			Data:   &pollytypes.RecordingData{Bytes: []byte("RIFF")},
		}}},
	})
	require.NoError(t, err)

	id := aws.String(string(created.Voice.Id))

	require.Eventually(t, func() bool {
		g, gErr := client.GetVoice(ctx, &pollysdk.GetVoiceInput{VoiceId: id})

		return gErr == nil && g.Voice.Status == pollytypes.VoiceStatusActive
	}, 30*time.Second, 100*time.Millisecond, "voice should become active")

	_, err = client.TagResource(ctx, &pollysdk.TagResourceInput{
		ResourceArn: created.Voice.Arn, Tags: map[string]string{"team": "audio"},
	})
	require.NoError(t, err)

	tags, err := client.ListTagsForResource(ctx, &pollysdk.ListTagsForResourceInput{ResourceArn: created.Voice.Arn})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"env": "integ", "team": "audio"}, tags.Tags)

	_, err = client.UntagResource(
		ctx,
		&pollysdk.UntagResourceInput{ResourceArn: created.Voice.Arn, TagKeys: []string{"env"}},
	)
	require.NoError(t, err)

	described, err := client.DescribeVoices(ctx, &pollysdk.DescribeVoicesInput{})
	require.NoError(t, err)

	var found bool

	for _, v := range described.Voices {
		found = found || v.Id == created.Voice.Id
	}

	assert.True(t, found, "DescribeVoices should include the custom voice")

	_, err = client.DeleteVoice(ctx, &pollysdk.DeleteVoiceInput{VoiceId: id})
	require.NoError(t, err)

	_, err = client.GetVoice(ctx, &pollysdk.GetVoiceInput{VoiceId: id})
	require.Error(t, err)
}
