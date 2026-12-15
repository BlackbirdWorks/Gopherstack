package polly

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/idempotency"
)

const (
	voiceOriginAWS      = "aws"
	voiceOriginCustomer = "customer"
	voiceStatusPending  = "pending"
	voiceStatusActive   = "active"
	voiceStatusFailed   = "failed"
	customVoicePrefix   = "vc-"
	customVoiceIDLen    = 10
	maxRecordingBytes   = 5 * 1024 * 1024
	maxCustomVoiceName  = 64
	customVoiceEngine   = engineNeural
)

var (
	customVoiceNameRE = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	customVoiceIDRE   = regexp.MustCompile(`^vc-[0-9a-f]+$`)
)

func customVoiceLanguages() map[string]string {
	return map[string]string{
		"de-DE": "German", "en-US": "US English", "es-US": "US Spanish", "fr-FR": "French",
		"hi-IN": "Hindi", "it-IT": "Italian", "pt-BR": "Brazilian Portuguese",
	}
}

func recordingFormats() []string { return []string{"wav", "flac", "ogg_vorbis", "mp3"} }

// VoiceRecording is one training recording of a custom voice; audio bytes are never kept.
type VoiceRecording struct {
	Format string `json:"Format"`
	S3URL  string `json:"S3Url,omitempty"`
}

// CustomVoice is a customer-created voice.
type CustomVoice struct {
	CreationTime      time.Time         `json:"CreationTime"`
	EncryptionContext map[string]string `json:"EncryptionContext,omitempty"`
	Tags              map[string]string `json:"Tags,omitempty"`
	ID                string            `json:"Id"`
	Name              string            `json:"Name"`
	LanguageCode      string            `json:"LanguageCode"`
	Status            string            `json:"Status"`
	StatusReason      string            `json:"StatusReason,omitempty"`
	KMSKeyARN         string            `json:"KmsKeyArn,omitempty"`
	ClientToken       string            `json:"ClientToken,omitempty"`
	TokenFingerprint  string            `json:"TokenFingerprint,omitempty"`
	Recordings        []VoiceRecording  `json:"Recordings"`
}

// RecordingInput is one CreateVoice recording; Bytes is only size-checked.
type RecordingInput struct {
	Format    string
	S3URL     string
	ByteCount int
	HasBytes  bool
}

// CreateVoiceInput holds CreateVoice parameters.
type CreateVoiceInput struct {
	EncryptionContext map[string]string
	Tags              map[string]string
	Name              string
	LanguageCode      string
	ClientToken       string
	KMSKeyARN         string
	Recordings        []RecordingInput
	TermsAccepted     bool
}

func customVoiceKeyFn(v *CustomVoice) string { return v.ID }

func (b *InMemoryBackend) customVoiceARN(id string) string {
	return arn.Build("polly", b.region, b.accountID, "voice/"+id)
}

func parseRecordingURL(raw string) (string, string, bool) {
	rest, ok := strings.CutPrefix(raw, "s3://")
	if !ok {
		return "", "", false
	}

	bucket, key, found := strings.Cut(rest, "/")

	return bucket, key, found && bucket != "" && key != ""
}

func validateCreateVoice(in CreateVoiceInput) error {
	if in.Name == "" || len(in.Name) > maxCustomVoiceName || !customVoiceNameRE.MatchString(in.Name) {
		return fmt.Errorf(
			"%w: Name must be 1-%d letters, digits, hyphens or underscores",
			ErrValidation,
			maxCustomVoiceName,
		)
	}

	if _, ok := customVoiceLanguages()[in.LanguageCode]; !ok {
		return fmt.Errorf("%w: LanguageCode %q is not supported for custom voices", ErrValidation, in.LanguageCode)
	}

	if !in.TermsAccepted {
		return fmt.Errorf("%w: TermsAccepted must be true to create a voice", ErrValidation)
	}

	if len(in.Recordings) == 0 {
		return fmt.Errorf("%w: VoiceCreationData must contain at least one recording", ErrValidation)
	}

	for _, r := range in.Recordings {
		if err := validateRecording(r); err != nil {
			return err
		}
	}

	if in.KMSKeyARN != "" && !arn.HasService(in.KMSKeyARN, "kms") {
		return fmt.Errorf("%w: KmsKeyArn must be a KMS key ARN", ErrValidation)
	}

	for k := range in.EncryptionContext {
		if strings.HasPrefix(strings.ToLower(k), "aws:") {
			return fmt.Errorf("%w: encryption context keys must not use the reserved prefix", ErrValidation)
		}
	}

	return validateTagMap(in.Tags)
}

func validateRecording(r RecordingInput) error {
	if !slices.Contains(recordingFormats(), r.Format) {
		return fmt.Errorf("%w: recording Format %q is not valid", ErrValidation, r.Format)
	}

	if r.HasBytes == (r.S3URL != "") {
		return fmt.Errorf("%w: a recording must set exactly one of Bytes and S3Url", ErrValidation)
	}

	if r.HasBytes && r.ByteCount > maxRecordingBytes {
		return fmt.Errorf("%w: recording Bytes must not exceed 5 MB", ErrValidation)
	}

	if r.S3URL != "" {
		if _, _, ok := parseRecordingURL(r.S3URL); !ok {
			return fmt.Errorf("%w: S3Url must be of the form s3://bucket/key", ErrValidation)
		}
	}

	return nil
}

func voiceParamsFingerprint(in CreateVoiceInput) string {
	return idempotency.Fingerprint(struct {
		In CreateVoiceInput
	}{in})
}

// CreateVoice starts a custom voice in pending status.
func (b *InMemoryBackend) CreateVoice(in CreateVoiceInput) (*CustomVoice, error) {
	if err := validateCreateVoice(in); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateVoice")
	defer b.mu.Unlock()

	fp := voiceParamsFingerprint(in)

	if in.ClientToken != "" {
		for _, v := range b.customVoices.All() {
			if v.ClientToken != in.ClientToken {
				continue
			}

			if v.TokenFingerprint != fp {
				return nil, fmt.Errorf("%w: ClientToken was already used with different parameters", ErrConflict)
			}

			return cloneCustomVoice(v), nil
		}
	}

	recs := make([]VoiceRecording, 0, len(in.Recordings))
	for _, r := range in.Recordings {
		recs = append(recs, VoiceRecording{Format: r.Format, S3URL: r.S3URL})
	}

	v := &CustomVoice{
		ID:                awsid.NewN(customVoicePrefix, customVoiceIDLen),
		Name:              in.Name,
		LanguageCode:      in.LanguageCode,
		Status:            voiceStatusPending,
		CreationTime:      b.nowFunc().UTC(),
		Recordings:        recs,
		KMSKeyARN:         in.KMSKeyARN,
		EncryptionContext: maps.Clone(in.EncryptionContext),
		Tags:              maps.Clone(in.Tags),
		ClientToken:       in.ClientToken,
		TokenFingerprint:  fp,
	}
	b.customVoices.Put(v)

	return cloneCustomVoice(v), nil
}

func cloneCustomVoice(v *CustomVoice) *CustomVoice {
	c := *v
	c.Recordings = slices.Clone(v.Recordings)
	c.Tags = maps.Clone(v.Tags)
	c.EncryptionContext = maps.Clone(v.EncryptionContext)

	return &c
}

// settleVoiceLocked moves a pending voice to active (or failed when a recording object is missing).
func (b *InMemoryBackend) settleVoiceLocked(v *CustomVoice) {
	if v.Status != voiceStatusPending {
		return
	}

	if b.lifecycleDelay > 0 && b.nowFunc().Sub(v.CreationTime) < b.lifecycleDelay {
		return
	}

	for _, r := range v.Recordings {
		if r.S3URL == "" {
			continue
		}

		if err := b.checkRecordingLocked(r.S3URL); err != nil {
			v.Status = voiceStatusFailed
			v.StatusReason = fmt.Sprintf("Unable to read recording %s: %s", r.S3URL, err.Error())

			return
		}
	}

	v.Status = voiceStatusActive
}

func (b *InMemoryBackend) checkRecordingLocked(url string) error {
	s3, ok := b.resolveS3Backend()
	if !ok {
		return nil
	}

	bucket, key, _ := parseRecordingURL(url)

	_, err := s3.HeadObject(
		context.Background(),
		&awss3.HeadObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)},
	)

	return err
}

func validCustomVoiceID(id string) bool { return customVoiceIDRE.MatchString(id) }

// GetVoice returns a custom voice, advancing its lifecycle.
func (b *InMemoryBackend) GetVoice(id string) (*CustomVoice, error) {
	b.mu.Lock("GetVoice")
	defer b.mu.Unlock()

	v, err := b.customVoiceLocked(id)
	if err != nil {
		return nil, err
	}

	b.settleVoiceLocked(v)

	return cloneCustomVoice(v), nil
}

func (b *InMemoryBackend) customVoiceLocked(id string) (*CustomVoice, error) {
	if !validCustomVoiceID(id) {
		return nil, fmt.Errorf("%w: VoiceId %q is not a custom voice ID", ErrValidation, id)
	}

	v, ok := b.customVoices.Get(id)
	if !ok {
		return nil, fmt.Errorf("%w: voice %q", ErrResourceNotFound, id)
	}

	return v, nil
}

// DeleteVoice removes a custom voice.
func (b *InMemoryBackend) DeleteVoice(id string) error {
	b.mu.Lock("DeleteVoice")
	defer b.mu.Unlock()

	if _, err := b.customVoiceLocked(id); err != nil {
		return err
	}

	b.customVoices.Delete(id)

	return nil
}

// customVoiceCatalogLocked renders custom voices as DescribeVoices entries.
func (b *InMemoryBackend) customVoiceCatalogLocked(filter DescribeVoicesFilter) []Voice {
	var out []Voice

	for _, v := range b.customVoices.All() {
		b.settleVoiceLocked(v)

		voice := b.customVoiceWire(v)
		if filter.Gender != "" || !matchesVoice(voice, filter) {
			continue
		}

		out = append(out, voice)
	}

	slices.SortFunc(out, func(x, y Voice) int { return strings.Compare(x.ID, y.ID) })

	return out
}

func (b *InMemoryBackend) customVoiceWire(v *CustomVoice) Voice {
	return Voice{
		ID:               v.ID,
		Name:             v.Name,
		LanguageCode:     v.LanguageCode,
		LanguageName:     customVoiceLanguages()[v.LanguageCode],
		SupportedEngines: []string{customVoiceEngine},
		Origin:           voiceOriginCustomer,
		Status:           v.Status,
		StatusReason:     v.StatusReason,
		ARN:              b.customVoiceARN(v.ID),
	}
}

func (b *InMemoryBackend) checkCustomVoiceSupport(v *CustomVoice, engine, languageCode string) error {
	if v.Status != voiceStatusActive {
		return fmt.Errorf("%w: voice %q is %s, not active", ErrValidation, v.ID, v.Status)
	}

	if engine != customVoiceEngine {
		return fmt.Errorf("%w: voice %q does not support engine %q", ErrEngineNotSupported, v.ID, engine)
	}

	if languageCode != "" && languageCode != v.LanguageCode {
		return fmt.Errorf("%w: voice %q does not support language %q", ErrLanguageNotSupported, v.ID, languageCode)
	}

	return nil
}
