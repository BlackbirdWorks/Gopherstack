package transcribe

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

func syncLocale(in *SyncRequest) string {
	if in.Language != "" {
		return syncLocales()[in.Language]
	}

	if len(in.LanguageOptions) > 0 {
		return syncLocales()[in.LanguageOptions[0]]
	}

	return languageEnUS
}

// syncFilterWords resolves the filter entry for the effective language into its word list.
func (b *InMemoryBackend) syncFilterWords(in *SyncRequest, locale string) ([]string, string) {
	for _, e := range in.Filters {
		if e.Language != baseLanguage(locale) {
			continue
		}

		if e.Name == "" {
			return e.Words, ""
		}

		f, err := b.GetVocabularyFilter(e.Name)
		if err != nil {
			return nil, ""
		}

		return f.Words, f.VocabularyFilterFileURI
	}

	return nil, ""
}

func (b *InMemoryBackend) syncSpec(in *SyncRequest) jobSpec {
	locale := syncLocale(in)
	words, uri := b.syncFilterWords(in, locale)

	spec := jobSpec{
		Kind: kindTranscription, Name: "sync", Language: locale, MediaURI: in.MediaFileURI,
		Media: in.MediaBytes, ShowSpeakers: in.ShowSpeakerLabels, IdentifyChannels: in.ChannelIdentification,
		Redaction: in.ContentRedaction != nil, FilterMethod: in.FilterMethod, FilterWords: words, FilterURI: uri,
		MinMillis: syncMinMillis, MaxMillis: syncMaxMillis,
	}

	if in.MediaFileURI != "" {
		spec.MaxMediaBytes = syncMaxS3Bytes
	}

	return spec
}

func syncItems(in *SyncRequest, channels [][]Word, locale string) []SyncItem {
	var items []SyncItem

	add := func(w Word, label string) {
		it := SyncItem{
			Content: w.Text, StartTime: w.Start, EndTime: w.End, ID: int32(min(len(items), math.MaxInt32)),
			LanguageCode: locale, ChannelLabel: label,
		}
		if len(in.Filters) > 0 {
			match := w.Filtered
			it.VocabularyFilterMatch = &match
		}

		items = append(items, it)
	}

	if in.ChannelIdentification {
		for c, words := range channels {
			for _, w := range words {
				add(w, "ch_"+strconv.Itoa(c))
			}
		}

		return items
	}

	for _, w := range mergeChannels(channels) {
		add(w, "")
	}

	return items
}

func syncResults(in *SyncRequest, channels [][]Word, locale string) *SyncResults {
	parts := make([]string, 0, len(channels))
	for _, words := range channels {
		parts = append(parts, wordsText(words))
	}

	text := strings.Join(parts, " ")
	if !in.ChannelIdentification {
		text = wordsText(mergeChannels(channels))
	}

	return &SyncResults{Transcript: strings.TrimSpace(text), Items: syncItems(in, channels, locale)}
}

func syncMetadata(in *SyncRequest, res transcribed, locale string) *SyncMetadata {
	md := &SyncMetadata{MediaFormat: res.format}

	if res.rate > 0 {
		rate := int32(min(res.rate, math.MaxInt32))
		md.MediaSampleRateHertz = &rate
	}

	if in.ChannelIdentification {
		n := int32(dualChannel)
		if res.srcChannels > 0 {
			n = int32(min(res.srcChannels, math.MaxInt32))
		}

		md.NumberOfChannels = &n
	}

	if in.ShowSpeakerLabels {
		zero := int32(0)
		md.SpeakersCount = &zero
	}

	if in.LanguageDetectionMode != "" {
		md.LanguageCode = locale
		md.LanguageCodes = []SyncLanguageCodeItem{{
			LanguageCode: locale, DurationInSeconds: float32(res.duration) / millisPerSecond,
		}}
	}

	return md
}

func syncResponse(in *SyncRequest, res transcribed, locale string) *SyncTranscriptResponse {
	channels := res.channels
	if len(channels) == 0 {
		channels = [][]Word{nil}
	}

	if in.ChannelIdentification {
		for len(channels) < dualChannel {
			channels = append(channels, nil)
		}
	}

	out := &SyncTranscriptResponse{Metadata: syncMetadata(in, res, locale)}
	results := syncResults(in, channels, locale)

	if cr := in.ContentRedaction; cr != nil {
		out.RedactedResults = results
		if cr.RedactionOutput != roleRedacted {
			out.Results = results
		}

		return out
	}

	out.Results = results

	return out
}

// syncOutputKeys resolves the unredacted and redacted object keys for an OutputMediaFileUri.
func syncOutputKeys(location, requestID string) (string, string, string) {
	rest := strings.TrimPrefix(location, "s3://")
	bucket, key, _ := strings.Cut(rest, "/")

	if key == "" || strings.HasSuffix(key, "/") {
		key += requestID + ".json"
	}

	dir, file := "", key
	if i := strings.LastIndex(key, "/"); i >= 0 {
		dir, file = key[:i+1], key[i+1:]
	}

	return bucket, key, dir + syncRedactedPrefix + file
}

// deliverSync writes the transcript to the requested S3 location and returns the location to report.
func (b *InMemoryBackend) deliverSync(in *SyncRequest, resp *SyncTranscriptResponse) (string, error) {
	bucket, key, redactedKey := syncOutputKeys(in.OutputMediaFileURI, uuid.NewString())

	type file struct {
		body SyncTranscriptResponse
		key  string
	}

	var files []file

	if resp.Results != nil {
		files = append(
			files,
			file{key: key, body: SyncTranscriptResponse{Metadata: resp.Metadata, Results: resp.Results}},
		)
	}

	if resp.RedactedResults != nil {
		files = append(files, file{key: redactedKey, body: SyncTranscriptResponse{
			Metadata: resp.Metadata, RedactedResults: resp.RedactedResults,
		}})
	}

	b.mu.RLock("TranscribeAudio")
	defer b.mu.RUnlock()

	for _, f := range files {
		data, err := json.Marshal(f.body, jsonx.V1())
		if err != nil {
			return "", err
		}

		if !b.putOutputLocked(bucket, f.key, data) {
			return "", syncBad("%s", outputWriteFailure)
		}
	}

	return "s3://" + bucket + "/" + files[0].key, nil
}

// TranscribeAudio transcribes the media in one call; with an output location it writes the transcript there.
func (b *InMemoryBackend) TranscribeAudio(ctx context.Context, in *SyncRequest) (*SyncResponse, error) {
	if err := b.validateSyncRequest(in); err != nil {
		return nil, err
	}

	spec := b.syncSpec(in)

	b.mu.RLock("TranscribeAudio")
	deps := b.deps()
	b.mu.RUnlock()

	res, bad := transcribeMedia(ctx, deps, spec)
	if bad.failure != "" {
		return nil, fmt.Errorf("%w: %s", ErrValidation, bad.failure)
	}

	resp := syncResponse(in, res, spec.Language)

	if in.OutputMediaFileURI == "" {
		return &SyncResponse{TranscriptResponse: resp}, nil
	}

	location, err := b.deliverSync(in, resp)
	if err != nil {
		return nil, err
	}

	return &SyncResponse{OutputMediaFileURI: location}, nil
}
