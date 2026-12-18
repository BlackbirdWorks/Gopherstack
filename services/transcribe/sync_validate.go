package transcribe

import (
	"fmt"
	"slices"
	"strings"
)

const (
	syncMaxInlineBytes    = 25 * 1024 * 1024
	syncMaxS3Bytes        = 500 * 1024 * 1024
	syncMinMillis         = 500
	syncMaxMillis         = 3600 * millisPerSecond
	syncMaxPhrases        = 100
	syncRedactionDisabled = "sa-east-1"
	syncDetectIdentify    = "IDENTIFY_LANGUAGE"
	syncRedactedPrefix    = "redacted-"
)

func syncLocales() map[string]string {
	return map[string]string{
		"en": "en-US", "es": "es-US", "fr": "fr-FR", "it": "it-IT", "de": "de-DE", "ja": "ja-JP",
		"pt": "pt-BR", "ko": "ko-KR", "zh-CN": localeZhCN, "zh-TW": "zh-TW", "zh-HK": "zh-HK",
	}
}

func syncRedactionLanguages() []string { return []string{"en", "es", "fr", "it", "de", "pt"} }

// baseLanguage returns the TranscribeAudio base language of a locale (zh locales stay whole).
func baseLanguage(locale string) string {
	if strings.HasPrefix(locale, "zh-") {
		return locale
	}

	base, _, _ := strings.Cut(locale, "-")

	return base
}

func syncBad(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, args...))
}

func validSyncLanguage(code string) bool {
	_, ok := syncLocales()[code]

	return ok
}

func validateSyncMedia(in *SyncRequest) error {
	switch {
	case len(in.MediaBytes) > 0 && in.MediaFileURI != "":
		return syncBad("Specify exactly one of MediaBytes or MediaFileUri")
	case len(in.MediaBytes) == 0 && in.MediaFileURI == "":
		return syncBad("Media is required: specify MediaBytes or MediaFileUri")
	case len(in.MediaBytes) > syncMaxInlineBytes:
		return syncBad("MediaBytes must be at most %d bytes", syncMaxInlineBytes)
	}

	if in.MediaFileURI != "" {
		if _, _, ok := parseMediaURI(in.MediaFileURI); !ok {
			return syncBad("MediaFileUri %q is not a valid Amazon S3 location", in.MediaFileURI)
		}
	}

	return nil
}

func validateSyncLanguage(in *SyncRequest) error {
	detect := in.LanguageDetectionMode != ""

	switch {
	case detect == (in.Language != ""):
		return syncBad("Specify exactly one of Language or LanguageDetectionMode")
	case in.Language != "" && !validSyncLanguage(in.Language):
		return syncBad("Language %q is not supported", in.Language)
	case detect && in.LanguageDetectionMode != syncDetectIdentify:
		return syncBad("LanguageDetectionMode must be %s", syncDetectIdentify)
	case !detect && len(in.LanguageOptions) > 0:
		return syncBad("LanguageOptions can be used only with LanguageDetectionMode")
	}

	if len(in.LanguageOptions) == 0 {
		return nil
	}

	if len(in.LanguageOptions) < minLanguageOptions {
		return syncBad("LanguageOptions must list at least %d languages", minLanguageOptions)
	}

	seen := map[string]bool{}

	for _, l := range in.LanguageOptions {
		if !validSyncLanguage(l) {
			return syncBad("LanguageOptions contains unsupported language %q", l)
		}

		if seen[l] {
			return syncBad("LanguageOptions lists %q more than once", l)
		}

		seen[l] = true
	}

	return nil
}

func validateSyncSpeakers(in *SyncRequest) error {
	switch {
	case in.MaxSpeakerLabels != nil && !in.ShowSpeakerLabels:
		return syncBad("ShowSpeakerLabels must be true when MaxSpeakerLabels is set")
	case in.ShowSpeakerLabels && in.MaxSpeakerLabels == nil:
		return syncBad("MaxSpeakerLabels is required when ShowSpeakerLabels is true")
	case in.ShowSpeakerLabels && in.ChannelIdentification:
		return syncBad("ShowSpeakerLabels and ChannelIdentification cannot both be enabled")
	}

	if m := in.MaxSpeakerLabels; m != nil && (*m < maxSpeakerLabelsMin || *m > maxSpeakerLabelsMax) {
		return syncBad("MaxSpeakerLabels must be between %d and %d", maxSpeakerLabelsMin, maxSpeakerLabelsMax)
	}

	return nil
}

func validateSyncRedaction(in *SyncRequest, region string) error {
	if in.ContentRedaction == nil {
		return nil
	}

	if err := validateContentRedaction(in.ContentRedaction); err != nil {
		return err
	}

	if region == syncRedactionDisabled {
		return syncBad("ContentRedaction is not available in %s", region)
	}

	langs := in.LanguageOptions
	if in.Language != "" {
		langs = []string{in.Language}
	}

	if len(langs) == 0 {
		return syncBad("ContentRedaction with LanguageDetectionMode requires LanguageOptions")
	}

	for _, l := range langs {
		if !slices.Contains(syncRedactionLanguages(), l) {
			return syncBad("ContentRedaction does not support language %q", l)
		}
	}

	return nil
}

func validateSyncOutput(in *SyncRequest) error {
	if in.OutputMediaFileURI == "" {
		return nil
	}

	bucket, _, _ := strings.Cut(strings.TrimPrefix(in.OutputMediaFileURI, "s3://"), "/")
	if !strings.HasPrefix(in.OutputMediaFileURI, "s3://") || bucket == "" {
		return syncBad("OutputMediaFileUri %q is not a valid Amazon S3 location", in.OutputMediaFileURI)
	}

	return nil
}

// checkEntryLanguages enforces the per-language entry rules shared by vocabularies and filters.
func checkEntryLanguages(in *SyncRequest, what string, languages []string) error {
	seen := map[string]bool{}

	for _, l := range languages {
		if !validSyncLanguage(l) {
			return syncBad("%s entry has unsupported Language %q", what, l)
		}

		if seen[l] {
			return syncBad("%s lists language %q more than once", what, l)
		}

		seen[l] = true
	}

	if in.Language != "" {
		if len(languages) != 1 || languages[0] != in.Language {
			return syncBad("with Language %q, %s needs exactly one entry for that language", in.Language, what)
		}

		return nil
	}

	for _, l := range languages {
		if len(in.LanguageOptions) > 0 && !slices.Contains(in.LanguageOptions, l) {
			return syncBad("%s language %q is not in LanguageOptions", what, l)
		}
	}

	return nil
}

func (b *InMemoryBackend) validateSyncVocabularies(in *SyncRequest) error {
	if len(in.Vocabularies) == 0 {
		return nil
	}

	langs := make([]string, 0, len(in.Vocabularies))
	named := in.Vocabularies[0].Name != ""

	for _, e := range in.Vocabularies {
		langs = append(langs, e.Language)

		if (e.Name != "") == (len(e.Phrases) > 0) {
			return syncBad("each VocabularySettings entry needs exactly one of VocabularyName or Phrases")
		}

		if (e.Name != "") != named {
			return syncBad("VocabularySettings entries must all use VocabularyName or all use Phrases")
		}

		if len(e.Phrases) > syncMaxPhrases {
			return syncBad("a VocabularySettings entry can hold at most %d phrases", syncMaxPhrases)
		}

		for _, p := range e.Phrases {
			if strings.TrimSpace(p.Text) == "" {
				return syncBad("VocabularySettings phrases need non-empty Text")
			}
		}
	}

	if err := checkEntryLanguages(in, "VocabularySettings", langs); err != nil {
		return err
	}

	for _, e := range in.Vocabularies {
		if e.Name == "" {
			continue
		}

		if err := b.checkNamedVocabulary(e); err != nil {
			return err
		}
	}

	return nil
}

func (b *InMemoryBackend) checkNamedVocabulary(e SyncVocabularyEntry) error {
	v, err := b.GetVocabulary(e.Name)
	if err != nil {
		return syncBad("vocabulary %q was not found", e.Name)
	}

	if v.VocabularyState != vocabStateReady {
		return syncBad("vocabulary %q is %s, not READY", e.Name, v.VocabularyState)
	}

	if baseLanguage(v.LanguageCode) != e.Language {
		return syncBad("vocabulary %q language %s does not match %q", e.Name, v.LanguageCode, e.Language)
	}

	return nil
}

func (b *InMemoryBackend) validateSyncFilters(in *SyncRequest) error {
	if len(in.Filters) == 0 {
		if in.FilterMethod != "" {
			return syncBad("VocabularyFilterSettings.Filters is required")
		}

		return nil
	}

	if !slices.Contains(supportedVocabularyFilterMethods(), in.FilterMethod) {
		return syncBad(
			"VocabularyFilterMethod %q must be one of %v",
			in.FilterMethod,
			supportedVocabularyFilterMethods(),
		)
	}

	langs := make([]string, 0, len(in.Filters))
	named := in.Filters[0].Name != ""

	for _, e := range in.Filters {
		langs = append(langs, e.Language)

		if (e.Name != "") == (len(e.Words) > 0) {
			return syncBad("each filter needs exactly one of VocabularyFilterName or Words")
		}

		if (e.Name != "") != named {
			return syncBad("filters must all use VocabularyFilterName or all use Words")
		}
	}

	if err := checkEntryLanguages(in, "VocabularyFilterSettings", langs); err != nil {
		return err
	}

	for _, e := range in.Filters {
		if e.Name == "" {
			continue
		}

		f, err := b.GetVocabularyFilter(e.Name)
		if err != nil {
			return syncBad("vocabulary filter %q was not found", e.Name)
		}

		if baseLanguage(f.LanguageCode) != e.Language {
			return syncBad("vocabulary filter %q language %s does not match %q", e.Name, f.LanguageCode, e.Language)
		}
	}

	return nil
}

func (b *InMemoryBackend) validateSyncRequest(in *SyncRequest) error {
	for _, check := range []func(*SyncRequest) error{
		validateSyncMedia, validateSyncLanguage, validateSyncSpeakers, validateSyncOutput,
		b.validateSyncVocabularies, b.validateSyncFilters,
	} {
		if err := check(in); err != nil {
			return err
		}
	}

	return validateSyncRedaction(in, b.region)
}
