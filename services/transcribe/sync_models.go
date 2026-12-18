package transcribe

// SyncPhrase is one inline custom vocabulary phrase of a TranscribeAudio request.
type SyncPhrase struct {
	Text      string
	DisplayAs string
}

// SyncVocabularyEntry is one VocabularySettings entry: a named vocabulary or inline phrases.
type SyncVocabularyEntry struct {
	Language string
	Name     string
	Phrases  []SyncPhrase
}

// SyncFilterEntry is one VocabularyFilterSettings filter: a named filter or inline words.
type SyncFilterEntry struct {
	Language string
	Name     string
	Words    []string
}

// SyncRequest is a validated-on-entry TranscribeAudio request.
type SyncRequest struct {
	MaxSpeakerLabels      *int32
	ContentRedaction      *ContentRedaction
	OutputMediaFileURI    string
	MediaFileURI          string
	Language              string
	LanguageDetectionMode string
	FilterMethod          string
	MediaBytes            []byte
	LanguageOptions       []string
	Vocabularies          []SyncVocabularyEntry
	Filters               []SyncFilterEntry
	ShowSpeakerLabels     bool
	ChannelIdentification bool
}

// SyncItem is one word of a TranscribeAudio transcript.
type SyncItem struct {
	VocabularyFilterMatch *bool   `json:"VocabularyFilterMatch,omitempty"`
	ChannelLabel          string  `json:"ChannelLabel,omitempty"`
	Content               string  `json:"Content"`
	LanguageCode          string  `json:"LanguageCode,omitempty"`
	SpeakerLabel          string  `json:"SpeakerLabel,omitempty"`
	EndTime               float64 `json:"EndTime"`
	StartTime             float64 `json:"StartTime"`
	ID                    int32   `json:"Id"`
}

// SyncResults is TranscribeAudioResults.
type SyncResults struct {
	Transcript string     `json:"Transcript"`
	Items      []SyncItem `json:"Items"`
}

// SyncLanguageCodeItem is one identified language with its spoken duration.
type SyncLanguageCodeItem struct {
	LanguageCode      string  `json:"LanguageCode"`
	DurationInSeconds float32 `json:"DurationInSeconds"`
}

// SyncMetadata is TranscribeAudioMetadata.
type SyncMetadata struct {
	MediaSampleRateHertz *int32                 `json:"MediaSampleRateHertz,omitempty"`
	NumberOfChannels     *int32                 `json:"NumberOfChannels,omitempty"`
	SpeakersCount        *int32                 `json:"SpeakersCount,omitempty"`
	LanguageCode         string                 `json:"LanguageCode,omitempty"`
	MediaFormat          string                 `json:"MediaFormat,omitempty"`
	LanguageCodes        []SyncLanguageCodeItem `json:"LanguageCodes,omitempty"`
}

// SyncTranscriptResponse is the in-response transcript.
type SyncTranscriptResponse struct {
	Metadata        *SyncMetadata `json:"Metadata,omitempty"`
	Results         *SyncResults  `json:"Results,omitempty"`
	RedactedResults *SyncResults  `json:"RedactedResults,omitempty"`
}

// SyncResponse carries either the transcript or, with an output location, only where it was written.
type SyncResponse struct {
	TranscriptResponse *SyncTranscriptResponse
	OutputMediaFileURI string
}
