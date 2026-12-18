package guardduty_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	guarddutysdk "github.com/aws/aws-sdk-go-v2/service/guardduty"
	"github.com/aws/aws-sdk-go-v2/service/guardduty/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/guardduty"
)

func TestListInvestigationRecords(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in      func(detectorID, invID string) *guarddutysdk.ListInvestigationRecordsInput
		name    string
		wantErr string
	}{
		{
			name: "running has no records",
			in: func(d, i string) *guarddutysdk.ListInvestigationRecordsInput {
				return &guarddutysdk.ListInvestigationRecordsInput{DetectorId: &d, InvestigationId: &i}
			},
		},
		{
			name: "max results",
			in: func(d, i string) *guarddutysdk.ListInvestigationRecordsInput {
				return &guarddutysdk.ListInvestigationRecordsInput{
					DetectorId: &d, InvestigationId: &i, MaxResults: aws.Int32(5),
				}
			},
		},
		{
			name: "max results too large",
			in: func(d, i string) *guarddutysdk.ListInvestigationRecordsInput {
				return &guarddutysdk.ListInvestigationRecordsInput{
					DetectorId: &d, InvestigationId: &i, MaxResults: aws.Int32(51),
				}
			},
			wantErr: "BadRequestException",
		},
		{
			name: "unknown investigation",
			in: func(d, _ string) *guarddutysdk.ListInvestigationRecordsInput {
				return &guarddutysdk.ListInvestigationRecordsInput{DetectorId: &d, InvestigationId: aws.String("nope")}
			},
			wantErr: "ResourceNotFoundException",
		},
		{
			name: "unknown detector",
			in: func(_, i string) *guarddutysdk.ListInvestigationRecordsInput {
				return &guarddutysdk.ListInvestigationRecordsInput{DetectorId: aws.String("nope"), InvestigationId: &i}
			},
			wantErr: "BadRequestException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestGuardDutyClient(
				t,
				guardduty.NewHandler(guardduty.NewInMemoryBackend("000000000000", "us-east-1")),
			)

			det, err := c.CreateDetector(t.Context(), &guarddutysdk.CreateDetectorInput{
				Enable: aws.Bool(true),
				Features: []types.DetectorFeatureConfiguration{
					{Name: types.DetectorFeatureAiAnalyst, Status: types.FeatureStatusEnabled},
				},
			})
			require.NoError(t, err)

			inv, err := c.CreateInvestigation(t.Context(), &guarddutysdk.CreateInvestigationInput{
				DetectorId: det.DetectorId, TriggerPrompt: aws.String("investigate"),
			})
			require.NoError(t, err)

			out, err := c.ListInvestigationRecords(
				t.Context(),
				tt.in(aws.ToString(det.DetectorId), aws.ToString(inv.InvestigationId)),
			)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, aws.ToString(inv.InvestigationId), aws.ToString(out.InvestigationId))
			assert.Equal(t, types.InvestigationStatusRunning, out.Status)
			assert.Empty(t, out.Records)
			assert.Nil(t, out.NextToken)
		})
	}
}
