package polly_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	pollysdk "github.com/aws/aws-sdk-go-v2/service/polly"
	pollytypes "github.com/aws/aws-sdk-go-v2/service/polly/types"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
	"github.com/blackbirdworks/gopherstack/services/polly"
	s3backend "github.com/blackbirdworks/gopherstack/services/s3"
)

func pollyCode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func s3Recording(url string) []pollytypes.Recording {
	return []pollytypes.Recording{{
		Format: pollytypes.AudioFormatWav,
		Data:   &pollytypes.RecordingData{S3Url: aws.String(url)},
	}}
}

func createVoiceInput(name string, recs []pollytypes.Recording) *pollysdk.CreateVoiceInput {
	return &pollysdk.CreateVoiceInput{
		Name:              aws.String(name),
		LanguageCode:      pollytypes.CustomVoiceLanguageCodeEnUs,
		TermsAccepted:     true,
		VoiceCreationData: &pollytypes.VoiceCreationData{Recordings: recs},
	}
}

func TestCustomVoiceLifecycle(t *testing.T) {
	t.Parallel()

	b := polly.NewInMemoryBackend()
	client := newTestPollySDKClient(t, polly.NewHandler(b))
	ctx := t.Context()

	in := createVoiceInput("narrator", s3Recording("s3://bucket/a.wav"))
	in.ClientToken = aws.String("tok")
	in.Tags = map[string]string{"env": "dev"}
	in.CustomerManagedEncryption = &pollytypes.CustomerManagedEncryption{
		KmsKeyArn: aws.String("arn:aws:kms:us-east-1:000000000000:key/abc"),
	}

	created, err := client.CreateVoice(ctx, in)
	require.NoError(t, err)

	voice := created.Voice
	assert.Equal(t, pollytypes.VoiceStatusPending, voice.Status)
	assert.Equal(t, pollytypes.VoiceOriginCustomer, voice.Origin)
	assert.Regexp(t, `^vc-[0-9a-f]{10}$`, string(voice.Id))
	assert.Equal(t, "arn:aws:polly:us-east-1:000000000000:voice/"+string(voice.Id), aws.ToString(voice.Arn))
	assert.NotNil(t, voice.CreationTime)
	assert.Equal(t, "s3://bucket/a.wav", aws.ToString(voice.VoiceCreationData.Recordings[0].Data.S3Url))

	replay, err := client.CreateVoice(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, string(voice.Id), string(replay.Voice.Id))

	other := createVoiceInput("different", s3Recording("s3://bucket/a.wav"))
	other.ClientToken = aws.String("tok")
	_, err = client.CreateVoice(ctx, other)
	require.Error(t, err)
	assert.Equal(t, "ConflictException", pollyCode(t, err))

	got, err := client.GetVoice(ctx, &pollysdk.GetVoiceInput{VoiceId: aws.String(string(voice.Id))})
	require.NoError(t, err)
	assert.Equal(t, pollytypes.VoiceStatusActive, got.Voice.Status)
	assert.Equal(t, "narrator", aws.ToString(got.Voice.Name))
	assert.Equal(
		t,
		"arn:aws:kms:us-east-1:000000000000:key/abc",
		aws.ToString(got.Voice.CustomerManagedEncryption.KmsKeyArn),
	)

	described, err := client.DescribeVoices(
		ctx,
		&pollysdk.DescribeVoicesInput{LanguageCode: pollytypes.LanguageCodeEnUs},
	)
	require.NoError(t, err)

	var found *pollytypes.Voice

	for i := range described.Voices {
		if string(described.Voices[i].Id) == string(voice.Id) {
			found = &described.Voices[i]
		}
	}

	require.NotNil(t, found)
	assert.Equal(t, pollytypes.VoiceOriginCustomer, found.Origin)
	assert.Empty(t, found.Gender)

	tags, err := client.ListTagsForResource(ctx, &pollysdk.ListTagsForResourceInput{ResourceArn: voice.Arn})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"env": "dev"}, tags.Tags)

	_, err = client.SynthesizeSpeech(ctx, &pollysdk.SynthesizeSpeechInput{
		Text: aws.String("hi"), VoiceId: pollytypes.VoiceId(string(voice.Id)),
		OutputFormat: pollytypes.OutputFormatMp3, Engine: pollytypes.EngineNeural,
	})
	require.NoError(t, err)

	_, err = client.SynthesizeSpeech(ctx, &pollysdk.SynthesizeSpeechInput{
		Text: aws.String("hi"), VoiceId: pollytypes.VoiceId(string(voice.Id)),
		OutputFormat: pollytypes.OutputFormatMp3,
	})
	require.Error(t, err)
	assert.Equal(t, "EngineNotSupportedException", pollyCode(t, err))

	_, err = client.DeleteVoice(ctx, &pollysdk.DeleteVoiceInput{VoiceId: aws.String(string(voice.Id))})
	require.NoError(t, err)

	_, err = client.GetVoice(ctx, &pollysdk.GetVoiceInput{VoiceId: aws.String(string(voice.Id))})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", pollyCode(t, err))

	_, err = client.DeleteVoice(ctx, &pollysdk.DeleteVoiceInput{VoiceId: aws.String(string(voice.Id))})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", pollyCode(t, err))
}

func TestCustomVoiceLifecycleDelay(t *testing.T) {
	t.Parallel()

	b := polly.NewInMemoryBackend()
	b.SetLifecycleDelay(time.Minute)

	client := newTestPollySDKClient(t, polly.NewHandler(b))
	ctx := t.Context()

	created, err := client.CreateVoice(ctx, createVoiceInput("slow", s3Recording("s3://bucket/a.wav")))
	require.NoError(t, err)

	got, err := client.GetVoice(ctx, &pollysdk.GetVoiceInput{VoiceId: aws.String(string(created.Voice.Id))})
	require.NoError(t, err)
	assert.Equal(t, pollytypes.VoiceStatusPending, got.Voice.Status)

	_, err = client.SynthesizeSpeech(ctx, &pollysdk.SynthesizeSpeechInput{
		Text: aws.String("hi"), VoiceId: pollytypes.VoiceId(string(created.Voice.Id)),
		OutputFormat: pollytypes.OutputFormatMp3, Engine: pollytypes.EngineNeural,
	})
	require.Error(t, err)
	assert.Equal(t, "ValidationException", pollyCode(t, err))
}

type s3Siblings struct{ backend *s3backend.InMemoryBackend }

func (s s3Siblings) GetS3Handler() service.Registerable { return s3backend.NewHandler(s.backend) }

func TestCustomVoiceMissingRecordingFails(t *testing.T) {
	t.Parallel()

	s3b := s3backend.NewInMemoryBackend(nil)
	_, err := s3b.CreateBucket(t.Context(), &awss3.CreateBucketInput{Bucket: aws.String("bucket")})
	require.NoError(t, err)

	_, err = s3b.PutObject(t.Context(), &awss3.PutObjectInput{
		Bucket: aws.String("bucket"), Key: aws.String("present.wav"), Body: bytes.NewReader([]byte("riff")),
	})
	require.NoError(t, err)

	b := polly.NewInMemoryBackend()
	b.SetAppConfig(s3Siblings{backend: s3b})

	client := newTestPollySDKClient(t, polly.NewHandler(b))

	tests := []struct {
		name string
		url  string
		want pollytypes.VoiceStatus
	}{
		{"present", "s3://bucket/present.wav", pollytypes.VoiceStatusActive},
		{"missing", "s3://bucket/missing.wav", pollytypes.VoiceStatusFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			created, cerr := client.CreateVoice(t.Context(), createVoiceInput(tt.name, s3Recording(tt.url)))
			require.NoError(t, cerr)

			got, gerr := client.GetVoice(
				t.Context(),
				&pollysdk.GetVoiceInput{VoiceId: aws.String(string(created.Voice.Id))},
			)
			require.NoError(t, gerr)
			assert.Equal(t, tt.want, got.Voice.Status)

			if tt.want == pollytypes.VoiceStatusFailed {
				assert.Contains(t, aws.ToString(got.Voice.StatusReason), tt.url)
			}
		})
	}
}

func TestCreateVoiceValidation(t *testing.T) {
	t.Parallel()

	good := s3Recording("s3://bucket/a.wav")
	big := []pollytypes.Recording{{
		Format: pollytypes.AudioFormatMp3,
		Data:   &pollytypes.RecordingData{Bytes: make([]byte, 5*1024*1024+1)},
	}}

	tests := []struct {
		mutate func(*pollysdk.CreateVoiceInput)
		name   string
	}{
		{func(in *pollysdk.CreateVoiceInput) { in.TermsAccepted = false }, "terms not accepted"},
		{func(in *pollysdk.CreateVoiceInput) { in.Name = aws.String("bad name!") }, "bad name"},
		{func(in *pollysdk.CreateVoiceInput) { in.VoiceCreationData.Recordings = big }, "oversized bytes"},
		{func(in *pollysdk.CreateVoiceInput) {
			in.VoiceCreationData.Recordings = s3Recording("http://bucket/a.wav")
		}, "bad url"},
		{func(in *pollysdk.CreateVoiceInput) {
			in.CustomerManagedEncryption = &pollytypes.CustomerManagedEncryption{KmsKeyArn: aws.String("nope")}
		}, "bad key"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestPollySDKClient(t, polly.NewHandler(polly.NewInMemoryBackend()))
			in := createVoiceInput("v", good)
			tt.mutate(in)

			_, err := client.CreateVoice(t.Context(), in)
			require.Error(t, err)
			assert.Equal(t, "ValidationException", pollyCode(t, err))
		})
	}
}

func TestPollyTags(t *testing.T) {
	t.Parallel()

	client := newTestPollySDKClient(t, polly.NewHandler(polly.NewInMemoryBackend()))
	ctx := t.Context()

	_, err := client.PutLexicon(ctx, &pollysdk.PutLexiconInput{
		Name: aws.String("lex"),
		Content: aws.String(`<?xml version="1.0" encoding="UTF-8"?><lexicon version="1.0" ` +
			`xmlns="http://www.w3.org/2005/01/pronunciation-lexicon" alphabet="ipa" xml:lang="en-US">` +
			`<lexeme><grapheme>W3C</grapheme><alias>World Wide Web Consortium</alias></lexeme></lexicon>`),
	})
	require.NoError(t, err)

	lex, err := client.GetLexicon(ctx, &pollysdk.GetLexiconInput{Name: aws.String("lex")})
	require.NoError(t, err)

	arn := lex.LexiconAttributes.LexiconArn

	_, err = client.TagResource(ctx, &pollysdk.TagResourceInput{
		ResourceArn: arn, Tags: map[string]string{"a": "1", "b": "2"},
	})
	require.NoError(t, err)

	_, err = client.UntagResource(ctx, &pollysdk.UntagResourceInput{ResourceArn: arn, TagKeys: []string{"a", "zz"}})
	require.NoError(t, err)

	tags, err := client.ListTagsForResource(ctx, &pollysdk.ListTagsForResourceInput{ResourceArn: arn})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"b": "2"}, tags.Tags)

	tooMany := map[string]string{}
	for i := range 51 {
		tooMany[string(rune('a'+i%26))+string(rune('a'+i/26))] = "v"
	}

	_, err = client.TagResource(ctx, &pollysdk.TagResourceInput{ResourceArn: arn, Tags: tooMany})
	require.Error(t, err)
	assert.Equal(t, "TooManyTagsException", pollyCode(t, err))

	_, err = client.TagResource(ctx, &pollysdk.TagResourceInput{
		ResourceArn: arn, Tags: map[string]string{"aws:x": "1"},
	})
	require.Error(t, err)
	assert.Equal(t, "InvalidTagParameterException", pollyCode(t, err))

	_, err = client.TagResource(ctx, &pollysdk.TagResourceInput{
		ResourceArn: aws.String("arn:aws:polly:us-east-1:000000000000:lexicon/none"), Tags: map[string]string{"a": "1"},
	})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", pollyCode(t, err))

	_, err = client.PutLexicon(ctx, &pollysdk.PutLexiconInput{
		Name: aws.String("lex"),
		Content: aws.String(`<?xml version="1.0" encoding="UTF-8"?><lexicon version="1.0" ` +
			`xmlns="http://www.w3.org/2005/01/pronunciation-lexicon" alphabet="ipa" xml:lang="en-US">` +
			`<lexeme><grapheme>AWS</grapheme><alias>Amazon Web Services</alias></lexeme></lexicon>`),
	})
	require.NoError(t, err)

	tags, err = client.ListTagsForResource(ctx, &pollysdk.ListTagsForResourceInput{ResourceArn: arn})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"b": "2"}, tags.Tags)
}

func TestCustomVoicePersistence(t *testing.T) {
	t.Parallel()

	b := polly.NewInMemoryBackend()
	v, err := b.CreateVoice(polly.CreateVoiceInput{
		Name: "persisted", LanguageCode: "en-US", TermsAccepted: true,
		Recordings: []polly.RecordingInput{{Format: "wav", S3URL: "s3://bucket/a.wav"}},
		Tags:       map[string]string{"k": "v"},
	})
	require.NoError(t, err)

	restored := polly.NewInMemoryBackend()
	require.NoError(t, restored.Restore(t.Context(), b.Snapshot(t.Context())))

	got, err := restored.GetVoice(v.ID)
	require.NoError(t, err)
	assert.Equal(t, "persisted", got.Name)
	assert.Equal(t, map[string]string{"k": "v"}, got.Tags)
}
