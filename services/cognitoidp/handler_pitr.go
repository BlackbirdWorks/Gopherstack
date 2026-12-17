package cognitoidp

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

func pointInTimeRecoveryOperations() []string {
	return []string{
		"InitiatePointInTimeRecovery",
		"DescribePointInTimeRecovery",
		"StartPointInTimeRecovery",
		"CancelPointInTimeRecovery",
		"ListPointInTimeRecoveries",
	}
}

func (h *Handler) pointInTimeRecoveryOps() map[string]service.JSONOpFunc {
	return map[string]service.JSONOpFunc{
		"InitiatePointInTimeRecovery": service.WrapOp(h.handleInitiatePointInTimeRecovery),
		"DescribePointInTimeRecovery": service.WrapOp(h.handleDescribePointInTimeRecovery),
		"StartPointInTimeRecovery":    service.WrapOp(h.handleStartPointInTimeRecovery),
		"CancelPointInTimeRecovery":   service.WrapOp(h.handleCancelPointInTimeRecovery),
		"ListPointInTimeRecoveries":   service.WrapOp(h.handleListPointInTimeRecoveries),
	}
}

func toRestorationType(r *Restoration) *restorationType {
	out := &restorationType{
		RestoreID:        r.RestoreID,
		RestoreStatus:    r.Status,
		RestoreTimestamp: awstime.Epoch(r.RestoreTimestamp),
		TriggerTimestamp: awstime.Epoch(r.InitiatedAt),
	}

	for _, p := range r.Preview {
		out.RestorePreview = append(out.RestorePreview, restorePreviewType{
			Entity: p.Entity, CreateCount: p.Create, UpdateCount: p.Update, DeleteCount: p.Delete,
		})
	}

	return out
}

func epochToTime(sec float64) time.Time {
	whole, frac := math.Modf(sec)

	return time.Unix(int64(whole), int64(math.Round(frac*float64(time.Second)))).UTC()
}

func (h *Handler) handleInitiatePointInTimeRecovery(
	_ context.Context, in *initiatePointInTimeRecoveryInput,
) (*restorationOutput, error) {
	if in.UserPoolID == "" || in.RestoreTimestamp == nil {
		return nil, fmt.Errorf("%w: UserPoolId and RestoreTimestamp are required", ErrInvalidParameter)
	}

	r, err := h.Backend.InitiatePointInTimeRecovery(in.UserPoolID, epochToTime(*in.RestoreTimestamp))
	if err != nil {
		return nil, err
	}

	return &restorationOutput{Restoration: toRestorationType(r)}, nil
}

func (h *Handler) handleDescribePointInTimeRecovery(
	_ context.Context, in *pointInTimeRecoveryInput,
) (*restorationOutput, error) {
	if in.UserPoolID == "" || in.RestoreID == "" {
		return nil, fmt.Errorf("%w: UserPoolId and RestoreId are required", ErrInvalidParameter)
	}

	r, err := h.Backend.DescribePointInTimeRecovery(in.UserPoolID, in.RestoreID)
	if err != nil {
		return nil, err
	}

	return &restorationOutput{Restoration: toRestorationType(r)}, nil
}

func (h *Handler) handleStartPointInTimeRecovery(
	_ context.Context, in *pointInTimeRecoveryInput,
) (*restorationOutput, error) {
	if in.UserPoolID == "" || in.RestoreID == "" {
		return nil, fmt.Errorf("%w: UserPoolId and RestoreId are required", ErrInvalidParameter)
	}

	r, err := h.Backend.StartPointInTimeRecovery(in.UserPoolID, in.RestoreID)
	if err != nil {
		return nil, err
	}

	return &restorationOutput{Restoration: toRestorationType(r)}, nil
}

func (h *Handler) handleCancelPointInTimeRecovery(
	_ context.Context, in *pointInTimeRecoveryInput,
) (*restorationOutput, error) {
	if in.UserPoolID == "" || in.RestoreID == "" {
		return nil, fmt.Errorf("%w: UserPoolId and RestoreId are required", ErrInvalidParameter)
	}

	r, err := h.Backend.CancelPointInTimeRecovery(in.UserPoolID, in.RestoreID)
	if err != nil {
		return nil, err
	}

	return &restorationOutput{Restoration: toRestorationType(r)}, nil
}

func (h *Handler) handleListPointInTimeRecoveries(
	_ context.Context, in *listPointInTimeRecoveriesInput,
) (*listPointInTimeRecoveriesOutput, error) {
	if in.UserPoolID == "" {
		return nil, fmt.Errorf("%w: UserPoolId is required", ErrInvalidParameter)
	}

	limit, err := validateCognitoMaxResults(in.MaxResults)
	if err != nil {
		return nil, err
	}

	all, err := h.Backend.ListPointInTimeRecoveries(in.UserPoolID)
	if err != nil {
		return nil, err
	}

	pg := page.New(all, in.NextToken, limit, cognitoMaxResultsCap)

	out := &listPointInTimeRecoveriesOutput{
		NextToken:    pg.Next,
		Restorations: make([]restorationDescriptionType, 0, len(pg.Data)),
	}

	for _, r := range pg.Data {
		out.Restorations = append(out.Restorations, restorationDescriptionType{
			RestoreID:        r.RestoreID,
			RestoreStatus:    r.Status,
			RestoreTimestamp: awstime.Epoch(r.RestoreTimestamp),
		})
	}

	return out, nil
}
