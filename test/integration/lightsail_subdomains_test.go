package integration_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	lightsailsdk "github.com/aws/aws-sdk-go-v2/service/lightsail"
	lightsailtypes "github.com/aws/aws-sdk-go-v2/service/lightsail/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIntegration_Lightsail_Subdomains drives the subdomain operations through the real SDK.
func TestIntegration_Lightsail_Subdomains(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	ctx := t.Context()
	client := createLightsailClient(t)
	top := "integ" + uuid.NewString()[:8]
	nested := "blog." + top

	check, err := client.CheckSubdomainAvailability(ctx, &lightsailsdk.CheckSubdomainAvailabilityInput{
		SubdomainName: aws.String(top), Reserve: aws.Bool(true),
	})
	require.NoError(t, err)
	assert.True(t, aws.ToBool(check.Available))
	assert.NotNil(t, check.ReservationExpiresAt)

	created, err := client.CreateSubdomain(ctx, &lightsailsdk.CreateSubdomainInput{SubdomainName: aws.String(top)})
	require.NoError(t, err)
	assert.Equal(t, top+".amazonlightsail.com", aws.ToString(created.Subdomain.Fqdn))

	_, err = client.CreateSubdomain(ctx, &lightsailsdk.CreateSubdomainInput{SubdomainName: aws.String(nested)})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		out, getErr := client.GetSubdomains(ctx, &lightsailsdk.GetSubdomainsInput{SubdomainName: aws.String(top)})

		return getErr == nil && len(out.Subdomains) == 1 &&
			out.Subdomains[0].State == lightsailtypes.SubdomainStateUnattached &&
			len(out.Subdomains[0].Children) == 1
	}, 5*time.Second, 20*time.Millisecond)

	_, err = client.DeleteSubdomain(ctx, &lightsailsdk.DeleteSubdomainInput{SubdomainName: aws.String(nested)})
	require.NoError(t, err)

	_, err = client.DeleteSubdomain(ctx, &lightsailsdk.DeleteSubdomainInput{SubdomainName: aws.String(top)})
	require.NoError(t, err)

	_, err = client.UpdateSubdomainAssociation(ctx, &lightsailsdk.UpdateSubdomainAssociationInput{
		SubdomainName: aws.String(top), Action: lightsailtypes.SubdomainAssociationActionDisassociate,
	})
	require.Error(t, err)
}
