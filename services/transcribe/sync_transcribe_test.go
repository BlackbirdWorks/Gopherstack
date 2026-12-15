package transcribe_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	transcribesdk "github.com/aws/aws-sdk-go-v2/service/transcribe"
	sdktypes "github.com/aws/aws-sdk-go-v2/service/transcribe/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/transcribe"
)

func syncEngine() *scriptedEngine {
	return &scriptedEngine{
		words: map[string][]transcribe.Word{"tone": {
			{Text: "hello", Start: 0.1, End: 0.4, Confidence: 0.9},
			{Text: "world", Start: 0.5, End: 0.9, Confidence: 1},
		}},
		langs: map[string]bool{"en-US": true, "es-US": true},
	}
}

func bytesMedia(data []byte) sdktypes.SyncMedia {
	return &sdktypes.SyncMediaMemberMediaBytes{Value: data}
}

func apiCode(err error) string {
	if ae, ok := errors.AsType[smithy.APIError](err); ok {
		return ae.ErrorCode()
	}

	return ""
}

func itemContents(items []sdktypes.SyncItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, aws.ToString(it.Content))
	}

	return out
}

func TestTranscribeAudioResults(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in        func(*transcribesdk.TranscribeAudioInput)
		name      string
		wantText  string
		wantLangs string
		wantChans []string
		wantMatch []bool
		wantNChan int32
	}{
		{name: "inline wav", wantText: "hello world"},
		{
			name: "language detection", wantText: "hello world", wantLangs: "es-US",
			in: func(i *transcribesdk.TranscribeAudioInput) {
				i.Language = ""
				i.LanguageDetectionMode = sdktypes.LanguageDetectionModeIdentifyLanguage
				i.LanguageOptions = []sdktypes.SyncLanguage{sdktypes.SyncLanguageEs, sdktypes.SyncLanguageEn}
			},
		},
		{
			name: "channel identification", wantText: "hello world hello world", wantNChan: 2,
			wantChans: []string{"ch_0", "ch_0", "ch_1", "ch_1"},
			in: func(i *transcribesdk.TranscribeAudioInput) {
				i.ChannelIdentification = aws.Bool(true)
				i.Media = bytesMedia(wavFile(2, 1))
			},
		},
		{
			name: "inline filter mask", wantText: "*** world", wantMatch: []bool{false, false},
			in: func(i *transcribesdk.TranscribeAudioInput) {
				i.VocabularyFilterSettings = &sdktypes.VocabularyFilterSettings{
					VocabularyFilterMethod: sdktypes.VocabularyFilterMethodMask,
					Filters: []sdktypes.VocabularyFilterEntry{
						{Language: sdktypes.SyncLanguageEn, Words: []string{"Hello"}},
					},
				}
			},
		},
		{
			name: "inline filter tag", wantText: "hello world", wantMatch: []bool{true, false},
			in: func(i *transcribesdk.TranscribeAudioInput) {
				i.VocabularyFilterSettings = &sdktypes.VocabularyFilterSettings{
					VocabularyFilterMethod: sdktypes.VocabularyFilterMethodTag,
					Filters: []sdktypes.VocabularyFilterEntry{
						{Language: sdktypes.SyncLanguageEn, Words: []string{"hello"}},
					},
				}
			},
		},
		{
			name: "inline filter remove", wantText: "world", wantMatch: []bool{false},
			in: func(i *transcribesdk.TranscribeAudioInput) {
				i.VocabularyFilterSettings = &sdktypes.VocabularyFilterSettings{
					VocabularyFilterMethod: sdktypes.VocabularyFilterMethodRemove,
					Filters: []sdktypes.VocabularyFilterEntry{
						{Language: sdktypes.SyncLanguageEn, Words: []string{"hello"}},
					},
				}
			},
		},
		{
			name: "inline vocabulary", wantText: "hello world",
			in: func(i *transcribesdk.TranscribeAudioInput) {
				i.VocabularySettings = []sdktypes.VocabularySettingsEntry{{
					Language: sdktypes.SyncLanguageEn,
					Phrases:  []sdktypes.VocabularyPhrase{{Text: aws.String("hello"), DisplayAs: aws.String("Hello")}},
				}}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := newJobEnv(t, syncEngine())
			in := &transcribesdk.TranscribeAudioInput{
				Media:    bytesMedia(wavFile(1, 1)),
				Language: sdktypes.SyncLanguageEn,
			}

			if tc.in != nil {
				tc.in(in)
			}

			out, err := env.tr.TranscribeAudio(t.Context(), in)
			require.NoError(t, err)
			require.NotNil(t, out.TranscriptResponse)
			assert.Nil(t, out.OutputConfiguration)
			assert.Nil(t, out.TranscriptResponse.RedactedResults)

			res := out.TranscriptResponse.Results
			require.NotNil(t, res)
			assert.Equal(t, tc.wantText, aws.ToString(res.Transcript))

			md := out.TranscriptResponse.Metadata
			require.NotNil(t, md)
			assert.Equal(t, sdktypes.MediaFormatWav, md.MediaFormat)
			assert.Equal(t, int32(16000), aws.ToInt32(md.MediaSampleRateHertz))
			assert.Equal(t, tc.wantNChan, aws.ToInt32(md.NumberOfChannels))
			assert.Equal(t, tc.wantLangs, string(md.LanguageCode))

			if tc.wantLangs != "" {
				require.Len(t, md.LanguageCodes, 1)
				assert.InDelta(t, 1.0, aws.ToFloat32(md.LanguageCodes[0].DurationInSeconds), 0.01)
			}

			for i, it := range res.Items {
				assert.EqualValues(t, i, aws.ToInt32(it.Id))
			}

			if tc.wantChans != nil {
				labels := make([]string, 0, len(res.Items))
				for _, it := range res.Items {
					labels = append(labels, aws.ToString(it.ChannelLabel))
				}

				assert.Equal(t, tc.wantChans, labels)
			}

			if tc.wantMatch != nil {
				got := make([]bool, 0, len(res.Items))
				for _, it := range res.Items {
					got = append(got, aws.ToBool(it.VocabularyFilterMatch))
				}

				assert.Equal(t, tc.wantMatch, got)
			}

			if tc.name == "inline wav" {
				assert.Equal(t, []string{"hello", "world"}, itemContents(res.Items))
				assert.InDelta(t, 0.1, aws.ToFloat64(res.Items[0].StartTime), 0.001)
				assert.InDelta(t, 0.9, aws.ToFloat64(res.Items[1].EndTime), 0.001)
				assert.Equal(t, sdktypes.SyncLanguageCodeEnUs, res.Items[0].LanguageCode)
			}
		})
	}
}

func TestTranscribeAudioS3MediaAndNamedFilter(t *testing.T) {
	t.Parallel()

	env := newJobEnv(t, syncEngine())
	env.put(t, "talk.wav", wavFile(1, 1))

	_, err := env.tr.CreateVocabularyFilter(t.Context(), &transcribesdk.CreateVocabularyFilterInput{
		VocabularyFilterName: aws.String("bad"), LanguageCode: sdktypes.LanguageCodeEnUs, Words: []string{"world"},
	})
	require.NoError(t, err)

	out, err := env.tr.TranscribeAudio(t.Context(), &transcribesdk.TranscribeAudioInput{
		Media:    &sdktypes.SyncMediaMemberMediaFileUri{Value: "s3://media-in/talk.wav"},
		Language: sdktypes.SyncLanguageEn,
		VocabularyFilterSettings: &sdktypes.VocabularyFilterSettings{
			VocabularyFilterMethod: sdktypes.VocabularyFilterMethodMask,
			Filters: []sdktypes.VocabularyFilterEntry{
				{Language: sdktypes.SyncLanguageEn, VocabularyFilterName: aws.String("bad")},
			},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "hello ***", aws.ToString(out.TranscriptResponse.Results.Transcript))
}

func TestTranscribeAudioNamedVocabulary(t *testing.T) {
	t.Parallel()

	env := newJobEnv(t, syncEngine())

	_, err := env.tr.CreateVocabulary(t.Context(), &transcribesdk.CreateVocabularyInput{
		VocabularyName: aws.String("terms"), LanguageCode: sdktypes.LanguageCodeEnUs, Phrases: []string{"hello"},
	})
	require.NoError(t, err)

	call := func(name string, lang sdktypes.SyncLanguage) error {
		_, callErr := env.tr.TranscribeAudio(t.Context(), &transcribesdk.TranscribeAudioInput{
			Media: bytesMedia(wavFile(1, 1)), Language: lang,
			VocabularySettings: []sdktypes.VocabularySettingsEntry{{Language: lang, VocabularyName: aws.String(name)}},
		})

		return callErr
	}

	require.Error(t, call("terms", sdktypes.SyncLanguageEn), "still PENDING inside the lifecycle delay")
	assert.Equal(t, "BadRequestException", apiCode(call("terms", sdktypes.SyncLanguageEn)))

	env.clock.Advance(2 * jobDelay)
	require.NoError(t, call("terms", sdktypes.SyncLanguageEn))
	assert.Equal(t, "BadRequestException", apiCode(call("terms", sdktypes.SyncLanguageEs)))
	assert.Equal(t, "BadRequestException", apiCode(call("absent", sdktypes.SyncLanguageEn)))
}

func TestTranscribeAudioOutputConfiguration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		redaction *sdktypes.ContentRedaction
		name      string
		location  string
		wantKeys  []string
		wantURI   string
		wantNone  []string
	}{
		{
			name:     "exact key",
			location: "s3://media-out/one.json",
			wantKeys: []string{"one.json"},
			wantURI:  "s3://media-out/one.json",
		},
		{
			name:     "nested key",
			location: "s3://media-out/a/b/one.json",
			wantKeys: []string{"a/b/one.json"},
			wantURI:  "s3://media-out/a/b/one.json",
		},
		{
			name: "redacted only", location: "s3://media-out/r/one.json",
			redaction: &sdktypes.ContentRedaction{
				RedactionType:   sdktypes.RedactionTypePii,
				RedactionOutput: sdktypes.RedactionOutputRedacted,
			},
			wantKeys: []string{
				"r/redacted-one.json",
			}, wantNone: []string{"r/one.json"}, wantURI: "s3://media-out/r/redacted-one.json",
		},
		{
			name: "redacted and unredacted", location: "s3://media-out/r/one.json",
			redaction: &sdktypes.ContentRedaction{
				RedactionType:   sdktypes.RedactionTypePii,
				RedactionOutput: sdktypes.RedactionOutputRedactedAndUnredacted,
			},
			wantKeys: []string{"r/one.json", "r/redacted-one.json"}, wantURI: "s3://media-out/r/one.json",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := newJobEnv(t, nil)

			out, err := env.tr.TranscribeAudio(t.Context(), &transcribesdk.TranscribeAudioInput{
				Media: bytesMedia(wavFile(1, 1)), Language: sdktypes.SyncLanguageEn, ContentRedaction: tc.redaction,
				OutputConfiguration: &sdktypes.SyncOutputConfiguration{OutputMediaFileUri: aws.String(tc.location)},
			})
			require.NoError(t, err)
			assert.Nil(t, out.TranscriptResponse)
			require.NotNil(t, out.OutputConfiguration)
			assert.Equal(t, tc.wantURI, aws.ToString(out.OutputConfiguration.OutputMediaFileUri))

			for _, k := range tc.wantKeys {
				assert.Contains(t, string(env.getOut(t, k)), `"Metadata"`)
			}

			for _, k := range tc.wantNone {
				_, getErr := env.s3.GetObject(
					t.Context(),
					&s3.GetObjectInput{Bucket: aws.String("media-out"), Key: aws.String(k)},
				)
				require.Error(t, getErr)
			}
		})
	}
}

func TestTranscribeAudioOutputPrefix(t *testing.T) {
	t.Parallel()

	for _, loc := range []string{"s3://media-out/transcripts/", "s3://media-out"} {
		t.Run(strings.TrimPrefix(loc, "s3://media-out"), func(t *testing.T) {
			t.Parallel()

			env := newJobEnv(t, nil)

			out, err := env.tr.TranscribeAudio(t.Context(), &transcribesdk.TranscribeAudioInput{
				Media: bytesMedia(wavFile(1, 1)), Language: sdktypes.SyncLanguageEn,
				OutputConfiguration: &sdktypes.SyncOutputConfiguration{OutputMediaFileUri: aws.String(loc)},
			})
			require.NoError(t, err)

			uri := aws.ToString(out.OutputConfiguration.OutputMediaFileUri)
			assert.True(t, strings.HasPrefix(uri, "s3://media-out/"), uri)
			assert.True(t, strings.HasSuffix(uri, ".json"), uri)
			assert.NotEqual(t, ".json", uri[strings.LastIndex(uri, "/")+1:])

			key := strings.TrimPrefix(uri, "s3://media-out/")
			assert.Contains(t, string(env.getOut(t, key)), `"Results"`)
		})
	}
}

func TestTranscribeAudioRedactionWithoutEngine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		output       sdktypes.RedactionOutput
		wantResults  bool
		wantRedacted bool
	}{
		{name: "redacted", output: sdktypes.RedactionOutputRedacted, wantRedacted: true},
		{
			name: "both", output: sdktypes.RedactionOutputRedactedAndUnredacted,
			wantResults: true, wantRedacted: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := newJobEnv(t, nil)

			out, err := env.tr.TranscribeAudio(t.Context(), &transcribesdk.TranscribeAudioInput{
				Media: bytesMedia(wavFile(1, 1)), Language: sdktypes.SyncLanguageEn,
				ContentRedaction: &sdktypes.ContentRedaction{
					RedactionType: sdktypes.RedactionTypePii, RedactionOutput: tc.output,
				},
			})
			require.NoError(t, err)
			assert.Equal(t, tc.wantResults, out.TranscriptResponse.Results != nil)
			assert.Equal(t, tc.wantRedacted, out.TranscriptResponse.RedactedResults != nil)
		})
	}
}

func TestTranscribeAudioEngineLimits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   func(*transcribesdk.TranscribeAudioInput)
		name string
	}{
		{name: "speaker labels", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.ShowSpeakerLabels, i.MaxSpeakerLabels = aws.Bool(true), aws.Int32(2)
		}},
		{name: "redaction", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.ContentRedaction = &sdktypes.ContentRedaction{
				RedactionType: sdktypes.RedactionTypePii, RedactionOutput: sdktypes.RedactionOutputRedacted,
			}
		}},
		{name: "too short", in: func(i *transcribesdk.TranscribeAudioInput) { i.Media = bytesMedia(wavFile(1, 0.2)) }},
		{
			name: "not audio",
			in:   func(i *transcribesdk.TranscribeAudioInput) { i.Media = bytesMedia([]byte("plain text, not media")) },
		},
		{name: "missing object", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.Media = &sdktypes.SyncMediaMemberMediaFileUri{Value: "s3://media-in/none.wav"}
		}},
		{
			name: "unsupported engine language",
			in:   func(i *transcribesdk.TranscribeAudioInput) { i.Language = sdktypes.SyncLanguageKo },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := newJobEnv(t, syncEngine())
			in := &transcribesdk.TranscribeAudioInput{
				Media:    bytesMedia(wavFile(1, 1)),
				Language: sdktypes.SyncLanguageEn,
			}
			tc.in(in)

			_, err := env.tr.TranscribeAudio(t.Context(), in)
			assert.Equal(t, "BadRequestException", apiCode(err))
		})
	}
}

func TestTranscribeAudioValidation(t *testing.T) {
	t.Parallel()

	redact := &sdktypes.ContentRedaction{
		RedactionType:   sdktypes.RedactionTypePii,
		RedactionOutput: sdktypes.RedactionOutputRedacted,
	}
	phrases := []sdktypes.VocabularyPhrase{{Text: aws.String("a")}}
	filter := func(
		m sdktypes.VocabularyFilterMethod, e ...sdktypes.VocabularyFilterEntry,
	) *sdktypes.VocabularyFilterSettings {
		return &sdktypes.VocabularyFilterSettings{VocabularyFilterMethod: m, Filters: e}
	}

	tests := []struct {
		in   func(*transcribesdk.TranscribeAudioInput)
		name string
	}{
		{name: "no language", in: func(i *transcribesdk.TranscribeAudioInput) { i.Language = "" }},
		{name: "both language forms", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.LanguageDetectionMode = sdktypes.LanguageDetectionModeIdentifyLanguage
		}},
		{name: "options without detection", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.LanguageOptions = []sdktypes.SyncLanguage{sdktypes.SyncLanguageEn, sdktypes.SyncLanguageEs}
		}},
		{name: "one option", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.Language = ""
			i.LanguageDetectionMode = sdktypes.LanguageDetectionModeIdentifyLanguage
			i.LanguageOptions = []sdktypes.SyncLanguage{sdktypes.SyncLanguageEn}
		}},
		{name: "duplicate options", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.Language = ""
			i.LanguageDetectionMode = sdktypes.LanguageDetectionModeIdentifyLanguage
			i.LanguageOptions = []sdktypes.SyncLanguage{sdktypes.SyncLanguageEn, sdktypes.SyncLanguageEn}
		}},
		{
			name: "speakers without max",
			in:   func(i *transcribesdk.TranscribeAudioInput) { i.ShowSpeakerLabels = aws.Bool(true) },
		},
		{
			name: "max without speakers",
			in:   func(i *transcribesdk.TranscribeAudioInput) { i.MaxSpeakerLabels = aws.Int32(3) },
		},
		{name: "max out of range", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.ShowSpeakerLabels, i.MaxSpeakerLabels = aws.Bool(true), aws.Int32(99)
		}},
		{name: "speakers and channels", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.ShowSpeakerLabels, i.MaxSpeakerLabels, i.ChannelIdentification = aws.Bool(
				true,
			), aws.Int32(
				2,
			), aws.Bool(
				true,
			)
		}},
		{name: "redaction unsupported language", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.Language, i.ContentRedaction = sdktypes.SyncLanguageJa, redact
		}},
		{name: "redaction detection without options", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.Language, i.ContentRedaction = "", redact
			i.LanguageDetectionMode = sdktypes.LanguageDetectionModeIdentifyLanguage
		}},
		{name: "redaction bad output", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.ContentRedaction = &sdktypes.ContentRedaction{
				RedactionType:   sdktypes.RedactionTypePii,
				RedactionOutput: "bogus",
			}
		}},
		{name: "bad media uri", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.Media = &sdktypes.SyncMediaMemberMediaFileUri{Value: "not-a-uri"}
		}},
		{name: "bad output uri", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.OutputConfiguration = &sdktypes.SyncOutputConfiguration{OutputMediaFileUri: aws.String("http://x/y")}
		}},
		{name: "vocabulary neither", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.VocabularySettings = []sdktypes.VocabularySettingsEntry{{Language: sdktypes.SyncLanguageEn}}
		}},
		{name: "vocabulary both", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.VocabularySettings = []sdktypes.VocabularySettingsEntry{{
				Language: sdktypes.SyncLanguageEn, Phrases: phrases, VocabularyName: aws.String("x"),
			}}
		}},
		{name: "vocabulary wrong language", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.VocabularySettings = []sdktypes.VocabularySettingsEntry{
				{Language: sdktypes.SyncLanguageEs, Phrases: phrases},
			}
		}},
		{name: "vocabulary two entries", in: func(i *transcribesdk.TranscribeAudioInput) {
			e := sdktypes.VocabularySettingsEntry{Language: sdktypes.SyncLanguageEn, Phrases: phrases}
			i.VocabularySettings = []sdktypes.VocabularySettingsEntry{e, e}
		}},
		{name: "vocabulary too many phrases", in: func(i *transcribesdk.TranscribeAudioInput) {
			many := make([]sdktypes.VocabularyPhrase, 101)
			for n := range many {
				many[n] = sdktypes.VocabularyPhrase{Text: aws.String("w")}
			}

			i.VocabularySettings = []sdktypes.VocabularySettingsEntry{
				{Language: sdktypes.SyncLanguageEn, Phrases: many},
			}
		}},
		{name: "vocabulary blank phrase", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.VocabularySettings = []sdktypes.VocabularySettingsEntry{{
				Language: sdktypes.SyncLanguageEn, Phrases: []sdktypes.VocabularyPhrase{{Text: aws.String(" ")}},
			}}
		}},
		{name: "filter bad method", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.VocabularyFilterSettings = filter(
				"bogus",
				sdktypes.VocabularyFilterEntry{Language: sdktypes.SyncLanguageEn, Words: []string{"a"}},
			)
		}},
		{name: "filter neither", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.VocabularyFilterSettings = filter(
				sdktypes.VocabularyFilterMethodMask,
				sdktypes.VocabularyFilterEntry{Language: sdktypes.SyncLanguageEn},
			)
		}},
		{name: "filter mixed", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.VocabularyFilterSettings = filter(
				sdktypes.VocabularyFilterMethodMask,
				sdktypes.VocabularyFilterEntry{Language: sdktypes.SyncLanguageEn, Words: []string{"a"}},
				sdktypes.VocabularyFilterEntry{
					Language:             sdktypes.SyncLanguageEs,
					VocabularyFilterName: aws.String("n"),
				},
			)
		}},
		{name: "filter missing", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.VocabularyFilterSettings = filter(
				sdktypes.VocabularyFilterMethodMask,
				sdktypes.VocabularyFilterEntry{
					Language:             sdktypes.SyncLanguageEn,
					VocabularyFilterName: aws.String("none"),
				},
			)
		}},
		{name: "filter no entries", in: func(i *transcribesdk.TranscribeAudioInput) {
			i.VocabularyFilterSettings = &sdktypes.VocabularyFilterSettings{
				VocabularyFilterMethod: sdktypes.VocabularyFilterMethodMask,
				Filters:                []sdktypes.VocabularyFilterEntry{},
			}
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := newJobEnv(t, nil)
			in := &transcribesdk.TranscribeAudioInput{
				Media:    bytesMedia(wavFile(1, 1)),
				Language: sdktypes.SyncLanguageEn,
			}
			tc.in(in)

			_, err := env.tr.TranscribeAudio(t.Context(), in)
			assert.Equal(t, "BadRequestException", apiCode(err))
		})
	}
}

func TestTranscribeAudioMediaSelection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		req  transcribe.SyncRequest
	}{
		{name: "no media", req: transcribe.SyncRequest{Language: "en"}},
		{name: "both media", req: transcribe.SyncRequest{
			Language: "en", MediaBytes: wavFile(1, 1), MediaFileURI: "s3://media-in/a.wav",
		}},
		{name: "over inline cap", req: transcribe.SyncRequest{
			Language: "en", MediaBytes: append(wavFile(1, 0.1), bytes.Repeat([]byte{0}, 26*1024*1024)...),
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := transcribe.NewInMemoryBackend().TranscribeAudio(t.Context(), &tc.req)
			require.ErrorIs(t, err, transcribe.ErrValidation)
		})
	}
}
