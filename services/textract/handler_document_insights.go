package textract

import (
	"context"
	"fmt"
)

type s3URIConfig struct {
	S3Uri string `json:"S3Uri"`
}

type startDocumentInsightsInput struct {
	Tags                      map[string]string `json:"Tags"`
	InputConfiguration        *s3URIConfig      `json:"InputConfiguration"`
	OutputConfiguration       *s3URIConfig      `json:"OutputConfiguration"`
	EncryptionConfiguration   *EncryptionConfig `json:"EncryptionConfiguration"`
	NotificationConfiguration *struct {
		EventBridgeConfiguration *StateConfig `json:"EventBridgeConfiguration"`
	} `json:"NotificationConfiguration"`
	ProjectArn string         `json:"ProjectArn"`
	Blueprints []BlueprintRef `json:"Blueprints"`
}

type startDocumentInsightsResponse struct {
	JobArn string `json:"JobArn"`
}

func (h *Handler) handleStartDocumentInsights(
	ctx context.Context, in *startDocumentInsightsInput,
) (*startDocumentInsightsResponse, error) {
	if in.InputConfiguration == nil || in.OutputConfiguration == nil {
		return nil, fmt.Errorf("%w: InputConfiguration and OutputConfiguration are required", errInvalidRequest)
	}
	bucket, key, ok := splitS3URI(in.InputConfiguration.S3Uri)
	if !ok || key == "" {
		return nil, fmt.Errorf("%w: InputConfiguration.S3Uri must be an s3:// object URI", errInvalidRequest)
	}
	if _, _, ok = splitS3URI(in.OutputConfiguration.S3Uri); !ok {
		return nil, fmt.Errorf("%w: OutputConfiguration.S3Uri must be an s3:// URI", errInvalidRequest)
	}
	if err := validateEncryption(in.EncryptionConfiguration); err != nil {
		return nil, err
	}
	var eventBridge bool
	if n := in.NotificationConfiguration; n != nil {
		if n.EventBridgeConfiguration == nil || !validState(n.EventBridgeConfiguration.State) {
			return nil, fmt.Errorf("%w: EventBridgeConfiguration.State must be ENABLED or DISABLED", errInvalidRequest)
		}
		eventBridge = n.EventBridgeConfiguration.State == stateEnabled
	}
	if err := h.checkS3Object(ctx, bucket, key); err != nil {
		return nil, err
	}

	job, err := h.Backend.StartDocumentInsights(ctx, StartDocumentInsightsInput{
		InputS3URI:    in.InputConfiguration.S3Uri,
		OutputS3URI:   in.OutputConfiguration.S3Uri,
		ProjectArn:    in.ProjectArn,
		Blueprints:    in.Blueprints,
		Encryption:    in.EncryptionConfiguration,
		Tags:          in.Tags,
		EventBridgeOn: eventBridge,
	})
	if err != nil {
		return nil, err
	}

	return &startDocumentInsightsResponse{JobArn: job.ARN}, nil
}

type getDocumentInsightsInput struct {
	JobArn string `json:"JobArn"`
}

type getDocumentInsightsResponse struct {
	OutputConfiguration *s3URIConfig `json:"OutputConfiguration,omitempty"`
	Status              string       `json:"Status"`
	ErrorType           string       `json:"ErrorType,omitempty"`
	ErrorMessage        string       `json:"ErrorMessage,omitempty"`
}

func (h *Handler) handleGetDocumentInsights(
	ctx context.Context, in *getDocumentInsightsInput,
) (*getDocumentInsightsResponse, error) {
	if in.JobArn == "" {
		return nil, fmt.Errorf("%w: JobArn is required", errInvalidRequest)
	}

	j, err := h.Backend.GetDocumentInsights(ctx, in.JobArn)
	if err != nil {
		return nil, err
	}

	return &getDocumentInsightsResponse{
		Status:              j.Status,
		ErrorType:           j.ErrorType,
		ErrorMessage:        j.ErrorMessage,
		OutputConfiguration: &s3URIConfig{S3Uri: j.OutputS3URI},
	}, nil
}
