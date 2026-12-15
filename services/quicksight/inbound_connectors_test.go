package quicksight_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	quicksightsdk "github.com/aws/aws-sdk-go-v2/service/quicksight"
	"github.com/aws/aws-sdk-go-v2/service/quicksight/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createConnector(t *testing.T, c *quicksightsdk.Client, id string) {
	t.Helper()

	_, err := c.CreateInboundConnector(t.Context(), &quicksightsdk.CreateInboundConnectorInput{
		AwsAccountId: aws.String(
			accessLayerAccount,
		),
		InboundConnectorId: aws.String(id),
		Name:               aws.String("conn " + id),
		InboundConnectorConfiguration: &types.InboundConnectorConfig{
			InboundConnectorType: types.InboundConnectorTypeQuickDesktop,
		},
	})
	require.NoError(t, err)
}

func TestInboundConnectors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T)
		name string
	}{
		{name: "lifecycle", run: func(t *testing.T) {
			t.Helper()

			c := newAccessLayerClient(t)
			createConnector(t, c, "c1")
			createConnector(t, c, "c2")

			_, err := c.CreateInboundConnector(t.Context(), &quicksightsdk.CreateInboundConnectorInput{
				AwsAccountId: aws.String(
					accessLayerAccount,
				),
				InboundConnectorId: aws.String("c1"),
				Name:               aws.String("dup"),
				InboundConnectorConfiguration: &types.InboundConnectorConfig{
					InboundConnectorType: types.InboundConnectorTypeQuickDesktop,
				},
			})
			assert.Equal(t, "ResourceExistsException", apiErrorCode(err))

			desc, err := c.DescribeInboundConnector(t.Context(), &quicksightsdk.DescribeInboundConnectorInput{
				AwsAccountId: aws.String(accessLayerAccount), InboundConnectorId: aws.String("c1"),
			})
			require.NoError(t, err)
			assert.Equal(t, types.InboundConnectorStatusEnabled, desc.InboundConnector.Status)
			assert.NotEmpty(t, aws.ToString(desc.InboundConnector.TenantUrl))
			assert.Equal(
				t,
				types.InboundConnectorTypeQuickDesktop,
				desc.InboundConnector.InboundConnectorConfiguration.InboundConnectorType,
			)

			upd, err := c.UpdateInboundConnector(t.Context(), &quicksightsdk.UpdateInboundConnectorInput{
				AwsAccountId: aws.String(accessLayerAccount), InboundConnectorId: aws.String("c1"),
				Name: aws.String("renamed"), InboundConnectorStatus: types.InboundConnectorStatusDisabled,
			})
			require.NoError(t, err)
			assert.Equal(t, types.InboundConnectorStatusDisabled, upd.InboundConnectorStatus)

			list, err := c.ListInboundConnectors(t.Context(), &quicksightsdk.ListInboundConnectorsInput{
				AwsAccountId: aws.String(accessLayerAccount), MaxResults: aws.Int32(1),
				Type: []types.InboundConnectorType{types.InboundConnectorTypeQuickDesktop},
			})
			require.NoError(t, err)
			require.Len(t, list.InboundConnectorSummaries, 1)
			require.NotNil(t, list.NextToken)
			assert.Equal(t, "renamed", aws.ToString(list.InboundConnectorSummaries[0].Name))

			_, err = c.DeleteInboundConnector(t.Context(), &quicksightsdk.DeleteInboundConnectorInput{
				AwsAccountId: aws.String(accessLayerAccount), InboundConnectorId: aws.String("c1"),
			})
			require.NoError(t, err)

			_, err = c.DescribeInboundConnector(t.Context(), &quicksightsdk.DescribeInboundConnectorInput{
				AwsAccountId: aws.String(accessLayerAccount), InboundConnectorId: aws.String("c1"),
			})
			assert.Equal(t, "ResourceNotFoundException", apiErrorCode(err))
		}},
		{name: "application associations", run: func(t *testing.T) {
			t.Helper()

			c := newAccessLayerClient(t)
			createConnector(t, c, "c1")

			appA := createApp(t, c, "app-a")
			appB := createApp(t, c, "app-b")

			_, err := c.UpdateInboundConnectorApplicationAssociations(
				t.Context(),
				&quicksightsdk.UpdateInboundConnectorApplicationAssociationsInput{
					AwsAccountId: aws.String(accessLayerAccount), InboundConnectorId: aws.String("c1"),
					AssociateAccessControlApplications: []string{*appA.Arn, *appB.Arn},
				},
			)
			require.NoError(t, err)

			list, err := c.ListInboundConnectorApplicationAssociations(
				t.Context(),
				&quicksightsdk.ListInboundConnectorApplicationAssociationsInput{
					AwsAccountId: aws.String(accessLayerAccount), InboundConnectorId: aws.String("c1"),
				},
			)
			require.NoError(t, err)
			require.Len(t, list.ApplicationAssociations, 2)

			_, err = c.UpdateInboundConnectorApplicationAssociations(
				t.Context(),
				&quicksightsdk.UpdateInboundConnectorApplicationAssociationsInput{
					AwsAccountId:                          aws.String(accessLayerAccount),
					InboundConnectorId:                    aws.String("c1"),
					DisassociateAccessControlApplications: []string{*appA.Arn},
					AssociateAccessControlApplications: []string{
						"arn:aws:quicksight:us-east-1:000000000000:access-control-application/ghost",
					},
				},
			)
			assert.Equal(
				t,
				"ResourceNotFoundException",
				apiErrorCode(err),
				"unknown application leaves associations untouched",
			)

			_, err = c.DeleteAccessControlApplication(t.Context(), &quicksightsdk.DeleteAccessControlApplicationInput{
				AwsAccountId: aws.String(accessLayerAccount), ApplicationId: aws.String("app-b"),
			})
			require.NoError(t, err)

			list, err = c.ListInboundConnectorApplicationAssociations(
				t.Context(),
				&quicksightsdk.ListInboundConnectorApplicationAssociationsInput{
					AwsAccountId: aws.String(accessLayerAccount), InboundConnectorId: aws.String("c1"),
				},
			)
			require.NoError(t, err)
			require.Len(t, list.ApplicationAssociations, 1)
			assert.Equal(
				t,
				aws.ToString(appA.Arn),
				aws.ToString(list.ApplicationAssociations[0].AccessControlApplicationArn),
			)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.run(t)
		})
	}
}
