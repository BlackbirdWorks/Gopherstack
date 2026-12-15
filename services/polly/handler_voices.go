package polly

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

const (
	opCreateVoice         = "CreateVoice"
	opDeleteVoice         = "DeleteVoice"
	opGetVoice            = "GetVoice"
	opListTagsForResource = "ListTagsForResource"
	opTagResource         = "TagResource"
	opUntagResource       = "UntagResource"
	queryResourceARN      = "arn"
)

type recordingDataWire struct {
	S3URL string `json:"S3Url,omitempty"`
	Bytes []byte `json:"Bytes,omitempty"`
}

type recordingWire struct {
	Format string            `json:"Format"`
	Data   recordingDataWire `json:"Data"`
}

type createVoiceRequest struct {
	Tags              map[string]string `json:"Tags"`
	VoiceCreationData *struct {
		Recordings []recordingWire `json:"Recordings"`
	} `json:"VoiceCreationData"`
	CustomerManagedEncryption *struct {
		EncryptionContext map[string]string `json:"EncryptionContext"`
		KMSKeyARN         string            `json:"KmsKeyArn"`
	} `json:"CustomerManagedEncryption"`
	Name          string `json:"Name"`
	LanguageCode  string `json:"LanguageCode"`
	ClientToken   string `json:"ClientToken"`
	TermsAccepted bool   `json:"TermsAccepted"`
}

type tagResourceRequest struct {
	Tags        map[string]string `json:"Tags"`
	ResourceARN string            `json:"ResourceArn"`
}

type untagResourceRequest struct {
	ResourceARN string   `json:"ResourceArn"`
	TagKeys     []string `json:"TagKeys"`
}

func (r createVoiceRequest) input() CreateVoiceInput {
	in := CreateVoiceInput{
		Name: r.Name, LanguageCode: r.LanguageCode, ClientToken: r.ClientToken,
		TermsAccepted: r.TermsAccepted, Tags: r.Tags,
	}

	if r.VoiceCreationData != nil {
		for _, rec := range r.VoiceCreationData.Recordings {
			in.Recordings = append(in.Recordings, RecordingInput{
				Format: rec.Format, S3URL: rec.Data.S3URL,
				ByteCount: len(rec.Data.Bytes), HasBytes: len(rec.Data.Bytes) > 0,
			})
		}
	}

	if r.CustomerManagedEncryption != nil {
		in.KMSKeyARN = r.CustomerManagedEncryption.KMSKeyARN
		in.EncryptionContext = r.CustomerManagedEncryption.EncryptionContext
	}

	return in
}

func (b *InMemoryBackend) voiceDetail(v *CustomVoice) map[string]any {
	voice := b.customVoiceWire(v)

	recs := make([]map[string]any, 0, len(v.Recordings))
	for _, r := range v.Recordings {
		data := map[string]any{}
		if r.S3URL != "" {
			data["S3Url"] = r.S3URL
		}

		recs = append(recs, map[string]any{"Format": r.Format, "Data": data})
	}

	out := map[string]any{
		"Arn":               voice.ARN,
		"CreationTime":      awstime.Epoch(v.CreationTime),
		"Id":                voice.ID,
		"LanguageCode":      voice.LanguageCode,
		"LanguageName":      voice.LanguageName,
		keyName:             voice.Name,
		"Origin":            voice.Origin,
		"Status":            voice.Status,
		"SupportedEngines":  voice.SupportedEngines,
		"VoiceCreationData": map[string]any{"Recordings": recs},
	}

	if v.StatusReason != "" {
		out["StatusReason"] = v.StatusReason
	}

	if v.KMSKeyARN != "" {
		enc := map[string]any{"KmsKeyArn": v.KMSKeyARN}
		if len(v.EncryptionContext) > 0 {
			enc["EncryptionContext"] = v.EncryptionContext
		}

		out["CustomerManagedEncryption"] = enc
	}

	return out
}

func (h *Handler) createVoice(c *echo.Context) error {
	var in createVoiceRequest
	if err := decodeRequest(c, &in); err != nil {
		return err
	}

	v, err := h.Backend.CreateVoice(in.input())
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]any{"Voice": h.Backend.voiceDetail(v)})
}

func (h *Handler) getVoice(c *echo.Context, id string) error {
	v, err := h.Backend.GetVoice(id)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]any{"Voice": h.Backend.voiceDetail(v)})
}

func (h *Handler) deleteVoice(c *echo.Context, id string) error {
	if err := h.Backend.DeleteVoice(id); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, struct{}{})
}

func (h *Handler) tagResource(c *echo.Context) error {
	var in tagResourceRequest
	if err := decodeRequest(c, &in); err != nil {
		return err
	}

	if err := h.Backend.TagResource(in.ResourceARN, in.Tags); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, struct{}{})
}

func (h *Handler) untagResource(c *echo.Context) error {
	var in untagResourceRequest
	if err := decodeRequest(c, &in); err != nil {
		return err
	}

	if err := h.Backend.UntagResource(in.ResourceARN, in.TagKeys); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, struct{}{})
}

func (h *Handler) listTagsForResource(c *echo.Context) error {
	tags, err := h.Backend.ListTagsForResource(c.QueryParam(queryResourceARN))
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]any{"Tags": tags})
}
