package transcribe

import "context"

type syncMediaWire struct {
	MediaFileURI string `json:"MediaFileUri"`
	MediaBytes   []byte `json:"MediaBytes"`
}

type syncVocabularyWire struct {
	VocabularyName *string `json:"VocabularyName"`
	Language       string  `json:"Language"`
	Phrases        []struct {
		Text      string `json:"Text"`
		DisplayAs string `json:"DisplayAs"`
	} `json:"Phrases"`
}

type syncFilterWire struct {
	VocabularyFilterName *string  `json:"VocabularyFilterName"`
	Language             string   `json:"Language"`
	Words                []string `json:"Words"`
}

type syncOutputConfigWire struct {
	OutputMediaFileURI string `json:"OutputMediaFileUri"`
}

type transcribeAudioInput struct {
	ShowSpeakerLabels     *bool                 `json:"ShowSpeakerLabels"`
	ChannelIdentification *bool                 `json:"ChannelIdentification"`
	MaxSpeakerLabels      *int32                `json:"MaxSpeakerLabels"`
	ContentRedaction      *ContentRedaction     `json:"ContentRedaction"`
	OutputConfiguration   *syncOutputConfigWire `json:"OutputConfiguration"`
	VocabularyFilters     *struct {
		VocabularyFilterMethod string           `json:"VocabularyFilterMethod"`
		Filters                []syncFilterWire `json:"Filters"`
	} `json:"VocabularyFilterSettings"`
	Language              string               `json:"Language"`
	LanguageDetectionMode string               `json:"LanguageDetectionMode"`
	Media                 syncMediaWire        `json:"Media"`
	LanguageOptions       []string             `json:"LanguageOptions"`
	VocabularySettings    []syncVocabularyWire `json:"VocabularySettings"`
}

type transcribeAudioOutput struct {
	OutputConfiguration *syncOutputConfigWire   `json:"OutputConfiguration,omitempty"`
	TranscriptResponse  *SyncTranscriptResponse `json:"TranscriptResponse,omitempty"`
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}

	return *p
}

func (in *transcribeAudioInput) request() *SyncRequest {
	req := &SyncRequest{
		ChannelIdentification: deref(in.ChannelIdentification), ShowSpeakerLabels: deref(in.ShowSpeakerLabels),
		MaxSpeakerLabels: in.MaxSpeakerLabels, MediaBytes: in.Media.MediaBytes, MediaFileURI: in.Media.MediaFileURI,
		Language: in.Language, LanguageDetectionMode: in.LanguageDetectionMode, LanguageOptions: in.LanguageOptions,
		ContentRedaction: in.ContentRedaction,
	}

	if in.OutputConfiguration != nil {
		req.OutputMediaFileURI = in.OutputConfiguration.OutputMediaFileURI
	}

	for _, v := range in.VocabularySettings {
		e := SyncVocabularyEntry{Language: v.Language, Name: deref(v.VocabularyName)}
		for _, p := range v.Phrases {
			e.Phrases = append(e.Phrases, SyncPhrase{Text: p.Text, DisplayAs: p.DisplayAs})
		}

		req.Vocabularies = append(req.Vocabularies, e)
	}

	if f := in.VocabularyFilters; f != nil {
		req.FilterMethod = f.VocabularyFilterMethod

		for _, e := range f.Filters {
			req.Filters = append(req.Filters, SyncFilterEntry{
				Language: e.Language, Name: deref(e.VocabularyFilterName), Words: e.Words,
			})
		}
	}

	return req
}

func (h *Handler) handleTranscribeAudio(ctx context.Context, in *transcribeAudioInput) (*transcribeAudioOutput, error) {
	out, err := h.Backend.TranscribeAudio(ctx, in.request())
	if err != nil {
		return nil, err
	}

	if out.OutputMediaFileURI != "" {
		return &transcribeAudioOutput{
			OutputConfiguration: &syncOutputConfigWire{OutputMediaFileURI: out.OutputMediaFileURI},
		}, nil
	}

	return &transcribeAudioOutput{TranscriptResponse: out.TranscriptResponse}, nil
}
