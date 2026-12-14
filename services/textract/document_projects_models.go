package textract

import "time"

const (
	stateEnabled        = "ENABLED"
	stateDisabled       = "DISABLED"
	projectStatusDone   = "COMPLETED"
	resourceOwnerAcct   = "ACCOUNT"
	resourceOwnerSvc    = "SERVICE"
	outputFormatCSV     = "CSV"
	detectionDisabled   = "DISABLED"
	listBlueprintsLimit = 1000
)

// StateConfig is the {State} shape shared by several project settings.
type StateConfig struct {
	State string `json:"State"`
}

// EncryptionConfig is the SDK EncryptionConfiguration shape.
type EncryptionConfig struct {
	KmsEncryptionContext map[string]string `json:"KmsEncryptionContext,omitempty"`
	KmsKeyID             string            `json:"KmsKeyId"`
}

// GranularityConfig is the SDK ExtractionGranularity shape.
type GranularityConfig struct {
	Types []string `json:"Types,omitempty"`
}

// TextFormatConfig is the SDK OutputTextFormat shape.
type TextFormatConfig struct {
	Types []string `json:"Types,omitempty"`
}

// OutputFormatConfig is the SDK OutputFormat shape.
type OutputFormatConfig struct {
	AdditionalFileFormat *StateConfig      `json:"AdditionalFileFormat"`
	TextFormat           *TextFormatConfig `json:"TextFormat"`
}

// ExtractionConfig is the SDK ExtractionConfiguration shape.
type ExtractionConfig struct {
	BoundingBox  *StateConfig        `json:"BoundingBox"`
	Granularity  *GranularityConfig  `json:"Granularity"`
	OutputFormat *OutputFormatConfig `json:"OutputFormat"`
}

// BlueprintRef is the SDK BlueprintItem shape.
type BlueprintRef struct {
	BlueprintArn     string `json:"BlueprintArn"`
	BlueprintVersion string `json:"BlueprintVersion,omitempty"`
}

// CustomConfig is the SDK CustomConfiguration shape.
type CustomConfig struct {
	Blueprints         []BlueprintRef `json:"Blueprints"`
	FallbackBlueprints []BlueprintRef `json:"FallbackBlueprints,omitempty"`
}

// GenerativeConfig is the SDK GenerativeConfiguration shape.
type GenerativeConfig struct {
	FigureCaption *StateConfig `json:"FigureCaption,omitempty"`
	Summarization *StateConfig `json:"Summarization,omitempty"`
}

// PIIEntitiesConfig is the SDK PIIEntitiesConfiguration shape.
type PIIEntitiesConfig struct {
	RedactionMaskMode string   `json:"RedactionMaskMode"`
	PiiEntityTypes    []string `json:"PiiEntityTypes"`
}

// SensitiveDataConfig is the SDK SensitiveDataConfiguration shape.
type SensitiveDataConfig struct {
	PiiEntitiesConfiguration *PIIEntitiesConfig `json:"PiiEntitiesConfiguration,omitempty"`
	DetectionMode            string             `json:"DetectionMode"`
}

// BlueprintVersion is one immutable snapshot of a blueprint's schema.
type BlueprintVersion struct {
	CreationTime       time.Time `json:"creationTime"`
	Version            string    `json:"version"`
	Schema             string    `json:"schema"`
	ClientRequestToken string    `json:"clientRequestToken,omitempty"`
}

// Blueprint is a Textract custom-extraction blueprint. Schema is the mutable
// working copy; Versions holds the published snapshots.
type Blueprint struct {
	CreationTime         time.Time          `json:"creationTime"`
	LastModifiedTime     time.Time          `json:"lastModifiedTime"`
	Tags                 map[string]string  `json:"tags,omitempty"`
	KmsEncryptionContext map[string]string  `json:"kmsEncryptionContext,omitempty"`
	ARN                  string             `json:"arn"`
	Region               string             `json:"region"`
	Name                 string             `json:"name"`
	Schema               string             `json:"schema"`
	KmsKeyID             string             `json:"kmsKeyId,omitempty"`
	ClientRequestToken   string             `json:"clientRequestToken,omitempty"`
	Versions             []BlueprintVersion `json:"versions,omitempty"`
	VersionCounter       int                `json:"versionCounter,omitempty"`
}

// Project is a Textract project grouping extraction settings.
type Project struct {
	CreationTime       time.Time            `json:"creationTime"`
	LastModifiedTime   time.Time            `json:"lastModifiedTime"`
	Tags               map[string]string    `json:"tags,omitempty"`
	Extraction         *ExtractionConfig    `json:"extraction,omitempty"`
	Custom             *CustomConfig        `json:"custom,omitempty"`
	Encryption         *EncryptionConfig    `json:"encryption,omitempty"`
	Generative         *GenerativeConfig    `json:"generative,omitempty"`
	SensitiveData      *SensitiveDataConfig `json:"sensitiveData,omitempty"`
	Splitter           *StateConfig         `json:"splitter,omitempty"`
	ARN                string               `json:"arn"`
	Region             string               `json:"region"`
	Name               string               `json:"name"`
	Description        string               `json:"description,omitempty"`
	Status             string               `json:"status"`
	ClientRequestToken string               `json:"clientRequestToken,omitempty"`
}

// InsightsJob is an asynchronous document insights job.
type InsightsJob struct {
	CreationTime  time.Time         `json:"creationTime"`
	Tags          map[string]string `json:"tags,omitempty"`
	Encryption    *EncryptionConfig `json:"encryption,omitempty"`
	ARN           string            `json:"arn"`
	Region        string            `json:"region"`
	Status        string            `json:"status"`
	InputS3URI    string            `json:"inputS3Uri"`
	OutputS3URI   string            `json:"outputS3Uri"`
	ProjectArn    string            `json:"projectArn,omitempty"`
	ErrorType     string            `json:"errorType,omitempty"`
	ErrorMessage  string            `json:"errorMessage,omitempty"`
	Blueprints    []BlueprintRef    `json:"blueprints,omitempty"`
	EventBridgeOn bool              `json:"eventBridgeOn,omitempty"`
}
