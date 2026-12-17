package cognitoidp

import "time"

// Restoration is one point-in-time recovery of a user pool (RestorationType).
type Restoration struct {
	InitiatedAt      time.Time        `json:"initiatedAt"`
	RestoreTimestamp time.Time        `json:"restoreTimestamp"`
	PreviewReadyAt   time.Time        `json:"previewReadyAt"`
	StartedAt        time.Time        `json:"startedAt,omitzero"`
	RestoringUntil   time.Time        `json:"restoringUntil,omitzero"`
	Image            *poolImage       `json:"image,omitempty"`
	RestoreID        string           `json:"restoreId"`
	UserPoolID       string           `json:"userPoolId"`
	Status           string           `json:"status"`
	Preview          []restorePreview `json:"preview,omitempty"`
}

type restorePreview struct {
	Entity string `json:"entity"`
	Create int64  `json:"create"`
	Update int64  `json:"update"`
	Delete int64  `json:"delete"`
}

type initiatePointInTimeRecoveryInput struct {
	RestoreTimestamp *float64 `json:"RestoreTimestamp,omitempty"`
	UserPoolID       string   `json:"UserPoolId,omitempty"`
}

type pointInTimeRecoveryInput struct {
	UserPoolID string `json:"UserPoolId,omitempty"`
	RestoreID  string `json:"RestoreId,omitempty"`
}

type listPointInTimeRecoveriesInput struct {
	UserPoolID string `json:"UserPoolId,omitempty"`
	NextToken  string `json:"NextToken,omitempty"`
	MaxResults int    `json:"MaxResults,omitempty"`
}

type restorePreviewType struct {
	Entity      string `json:"Entity"`
	CreateCount int64  `json:"CreateCount"`
	UpdateCount int64  `json:"UpdateCount"`
	DeleteCount int64  `json:"DeleteCount"`
}

type restorationType struct {
	RestoreID        string               `json:"RestoreId"`
	RestoreStatus    string               `json:"RestoreStatus"`
	RestorePreview   []restorePreviewType `json:"RestorePreview,omitempty"`
	RestoreTimestamp float64              `json:"RestoreTimestamp"`
	TriggerTimestamp float64              `json:"TriggerTimestamp"`
}

type restorationDescriptionType struct {
	RestoreID        string  `json:"RestoreId"`
	RestoreStatus    string  `json:"RestoreStatus"`
	RestoreTimestamp float64 `json:"RestoreTimestamp"`
}

type restorationOutput struct {
	Restoration *restorationType `json:"Restoration"`
}

type listPointInTimeRecoveriesOutput struct {
	NextToken    string                       `json:"NextToken,omitempty"`
	Restorations []restorationDescriptionType `json:"Restorations"`
}
