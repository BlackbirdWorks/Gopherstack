package lightsail_test

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	lightsailsdk "github.com/aws/aws-sdk-go-v2/service/lightsail"
	lightsailtypes "github.com/aws/aws-sdk-go-v2/service/lightsail/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/lightsail"
)

const subdomainHop = time.Second

func newSubdomainClient(t *testing.T) (*lightsailsdk.Client, *lightsail.InMemoryBackend) {
	t.Helper()

	backend := lightsail.NewInMemoryBackend(t.Context(), rtTestAccountID, rtTestRegion)
	t.Cleanup(backend.Close)
	backend.SetTransitionDelay(subdomainHop)

	return newRoundTripClient(t, lightsail.NewHandler(backend)), backend
}

func settle() {
	time.Sleep(2 * subdomainHop)
	synctest.Wait()
}

func createSubdomain(t *testing.T, c *lightsailsdk.Client, name string) {
	t.Helper()

	_, err := c.CreateSubdomain(t.Context(), &lightsailsdk.CreateSubdomainInput{SubdomainName: aws.String(name)})
	require.NoError(t, err)
}

func getSubdomain(t *testing.T, c *lightsailsdk.Client, name string) lightsailtypes.Subdomain {
	t.Helper()

	out, err := c.GetSubdomains(t.Context(), &lightsailsdk.GetSubdomainsInput{SubdomainName: aws.String(name)})
	require.NoError(t, err)
	require.Len(t, out.Subdomains, 1)

	return out.Subdomains[0]
}

func apiErrorCode(err error) string {
	if ae, ok := errors.AsType[smithy.APIError](err); ok {
		return ae.ErrorCode()
	}

	return ""
}

func TestSubdomainLifecycle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, _ := newSubdomainClient(t)
		ctx := t.Context()

		created, err := c.CreateSubdomain(ctx, &lightsailsdk.CreateSubdomainInput{
			SubdomainName: aws.String("mysite"),
			Tags:          []lightsailtypes.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
		})
		require.NoError(t, err)
		assert.Equal(t, lightsailtypes.SubdomainStateCreating, created.Subdomain.State)
		assert.Equal(t, "mysite.amazonlightsail.com", aws.ToString(created.Subdomain.Fqdn))
		assert.Equal(t, lightsailtypes.OperationTypeCreateSubdomain, created.Operation.OperationType)
		assert.Equal(t, lightsailtypes.ResourceTypeSubdomain, created.Operation.ResourceType)
		assert.Equal(t, int32(1), aws.ToInt32(created.Subdomain.Depth))
		assert.Contains(t, aws.ToString(created.Subdomain.Arn), ":Subdomain/")
		require.Len(t, created.Subdomain.Tags, 1)

		settle()
		assert.Equal(t, lightsailtypes.SubdomainStateUnattached, getSubdomain(t, c, "mysite").State)

		createSubdomain(t, c, "blog.mysite")
		settle()

		all, err := c.GetSubdomains(ctx, &lightsailsdk.GetSubdomainsInput{})
		require.NoError(t, err)
		require.Len(t, all.Subdomains, 1)
		require.Len(t, all.Subdomains[0].Children, 1)
		child := all.Subdomains[0].Children[0]
		assert.Equal(t, "blog.mysite", aws.ToString(child.SubdomainName))
		assert.Equal(t, "mysite.amazonlightsail.com", aws.ToString(child.ParentFqdn))
		assert.Equal(t, int32(2), aws.ToInt32(child.Depth))

		del, err := c.DeleteSubdomain(ctx, &lightsailsdk.DeleteSubdomainInput{SubdomainName: aws.String("mysite")})
		require.NoError(t, err)
		assert.Equal(t, lightsailtypes.OperationTypeDeleteSubdomain, del.Operation.OperationType)
		assert.Equal(t, lightsailtypes.SubdomainStateImplicit, getSubdomain(t, c, "mysite").State)

		_, err = c.DeleteSubdomain(ctx, &lightsailsdk.DeleteSubdomainInput{SubdomainName: aws.String("blog.mysite")})
		require.NoError(t, err)

		_, err = c.GetSubdomains(ctx, &lightsailsdk.GetSubdomainsInput{SubdomainName: aws.String("mysite")})
		assert.Equal(t, "NotFoundException", apiErrorCode(err))
	})
}

func TestSubdomainImplicitParent(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, _ := newSubdomainClient(t)

		createSubdomain(t, c, "blog.shop")
		assert.Equal(t, lightsailtypes.SubdomainStateImplicit, getSubdomain(t, c, "shop").State)

		createSubdomain(t, c, "shop")
		assert.Equal(t, lightsailtypes.SubdomainStateCreating, getSubdomain(t, c, "shop").State)
		settle()
		assert.Equal(t, lightsailtypes.SubdomainStateUnattached, getSubdomain(t, c, "shop").State)

		check, err := c.CheckSubdomainAvailability(t.Context(), &lightsailsdk.CheckSubdomainAvailabilityInput{
			SubdomainName: aws.String("shop"),
		})
		require.NoError(t, err)
		assert.False(t, aws.ToBool(check.Available))
	})
}

func TestSubdomainNameValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		sub     string
		wantErr bool
	}{
		{name: "simple", sub: "mysite"},
		{name: "nested", sub: "blog.mysite"},
		{name: "hyphen", sub: "my-site1"},
		{name: "upper", sub: "MySite", wantErr: true},
		{name: "underscore", sub: "my_site", wantErr: true},
		{name: "three labels", sub: "a.b.c", wantErr: true},
		{name: "leading hyphen", sub: "-site", wantErr: true},
		{name: "trailing hyphen", sub: "site-", wantErr: true},
		{name: "punycode", sub: "xn--site", wantErr: true},
		{name: "reserved", sub: "www", wantErr: true},
		{name: "empty label", sub: "blog.", wantErr: true},
		{name: "too long", sub: strings.Repeat("a", 40), wantErr: true},
		{name: "max length", sub: strings.Repeat("a", 39)},
		{name: "web address", sub: "mysite.amazonlightsail.com", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, _ := newSubdomainClient(t)

			_, checkErr := c.CheckSubdomainAvailability(t.Context(), &lightsailsdk.CheckSubdomainAvailabilityInput{
				SubdomainName: aws.String(tt.sub),
			})
			_, createErr := c.CreateSubdomain(t.Context(), &lightsailsdk.CreateSubdomainInput{
				SubdomainName: aws.String(tt.sub),
			})

			if tt.wantErr {
				assert.Equal(t, "InvalidInputException", apiErrorCode(checkErr))
				assert.Equal(t, "InvalidInputException", apiErrorCode(createErr))

				return
			}

			require.NoError(t, checkErr)
			require.NoError(t, createErr)
		})
	}
}

func TestSubdomainDuplicateAndQuota(t *testing.T) {
	t.Parallel()

	c, _ := newSubdomainClient(t)

	createSubdomain(t, c, "taken")

	_, err := c.CreateSubdomain(t.Context(), &lightsailsdk.CreateSubdomainInput{SubdomainName: aws.String("taken")})
	assert.Equal(t, "InvalidInputException", apiErrorCode(err))

	check, err := c.CheckSubdomainAvailability(t.Context(), &lightsailsdk.CheckSubdomainAvailabilityInput{
		SubdomainName: aws.String("taken"),
	})
	require.NoError(t, err)
	assert.False(t, aws.ToBool(check.Available))
	assert.Nil(t, check.ReservationExpiresAt)

	for i := range 29 {
		createSubdomain(t, c, "site"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}

	_, err = c.CreateSubdomain(t.Context(), &lightsailsdk.CreateSubdomainInput{SubdomainName: aws.String("overflow")})
	assert.Equal(t, "InvalidInputException", apiErrorCode(err))
}

func TestSubdomainReservations(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, _ := newSubdomainClient(t)
		ctx := t.Context()
		reserve := func(name string) (*lightsailsdk.CheckSubdomainAvailabilityOutput, error) {
			return c.CheckSubdomainAvailability(ctx, &lightsailsdk.CheckSubdomainAvailabilityInput{
				SubdomainName: aws.String(name), Reserve: aws.Bool(true),
			})
		}

		first, err := reserve("held")
		require.NoError(t, err)
		require.True(t, aws.ToBool(first.Available))
		assert.Equal(t, 15*time.Minute, time.Until(*first.ReservationExpiresAt).Round(time.Second))

		time.Sleep(5 * time.Minute)

		again, err := reserve("held")
		require.NoError(t, err)
		assert.True(t, first.ReservationExpiresAt.Equal(*again.ReservationExpiresAt))

		nested, err := reserve("blog.held")
		require.NoError(t, err)
		assert.True(t, first.ReservationExpiresAt.Equal(*nested.ReservationExpiresAt))

		for _, n := range []string{"r2", "r3", "r4", "r5"} {
			_, err = reserve(n)
			require.NoError(t, err)
		}

		_, err = reserve("r6")
		assert.Equal(t, "InvalidInputException", apiErrorCode(err))

		time.Sleep(11 * time.Minute)

		_, err = reserve("r6")
		require.NoError(t, err)

		createSubdomain(t, c, "r6")

		_, err = reserve("r7")
		require.NoError(t, err)
	})
}

func createDistribution(t *testing.T, c *lightsailsdk.Client, name, bucket string) string {
	t.Helper()

	ctx := t.Context()

	_, err := c.CreateBucket(ctx, &lightsailsdk.CreateBucketInput{
		BucketName: aws.String(bucket), BundleId: aws.String("small_1_0"),
	})
	require.NoError(t, err)

	_, err = c.CreateDistribution(ctx, &lightsailsdk.CreateDistributionInput{
		DistributionName: aws.String(name), BundleId: aws.String("small_1_0"),
		Origin:               &lightsailtypes.InputOrigin{Name: aws.String(bucket)},
		DefaultCacheBehavior: &lightsailtypes.CacheBehavior{Behavior: lightsailtypes.BehaviorEnum("cache")},
	})
	require.NoError(t, err)

	out, err := c.GetDistributions(ctx, &lightsailsdk.GetDistributionsInput{DistributionName: aws.String(name)})
	require.NoError(t, err)
	require.Len(t, out.Distributions, 1)

	return aws.ToString(out.Distributions[0].Arn)
}

func TestSubdomainAssociation(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, _ := newSubdomainClient(t)
		ctx := t.Context()

		dist1 := createDistribution(t, c, "dist-1", "bucket-1")
		dist2 := createDistribution(t, c, "dist-2", "bucket-2")

		createSubdomain(t, c, "app")
		createSubdomain(t, c, "other")
		settle()

		update := func(name string, action lightsailtypes.SubdomainAssociationAction, target string) (
			*lightsailsdk.UpdateSubdomainAssociationOutput, error,
		) {
			in := &lightsailsdk.UpdateSubdomainAssociationInput{
				SubdomainName: aws.String(name), Action: action,
			}
			if target != "" {
				in.TargetResourceArn = aws.String(target)
			}

			return c.UpdateSubdomainAssociation(ctx, in)
		}

		_, err := update("app", lightsailtypes.SubdomainAssociationActionDisassociate, "")
		assert.Equal(t, "InvalidInputException", apiErrorCode(err))

		_, err = update("app", lightsailtypes.SubdomainAssociationActionAssociate, "")
		assert.Equal(t, "InvalidInputException", apiErrorCode(err))

		_, err = update("app", lightsailtypes.SubdomainAssociationActionAssociate, dist1+"-missing")
		assert.Equal(t, "NotFoundException", apiErrorCode(err))

		out, err := update("app", lightsailtypes.SubdomainAssociationActionAssociate, dist1)
		require.NoError(t, err)
		assert.Equal(t, lightsailtypes.SubdomainStateAttaching, out.Subdomain.State)
		assert.Equal(t, lightsailtypes.OperationTypeUpdateSubdomainAssociation, out.Operation.OperationType)
		assert.Equal(t, dist1, aws.ToString(out.Subdomain.AttachingResource.Arn))

		dists, err := c.GetDistributions(
			ctx,
			&lightsailsdk.GetDistributionsInput{DistributionName: aws.String("dist-1")},
		)
		require.NoError(t, err)
		require.NotNil(t, dists.Distributions[0].Subdomain)
		assert.Equal(t, lightsailtypes.LightsailDistributionSubdomainStateEnumAttaching,
			dists.Distributions[0].Subdomain.State)

		settle()

		attached := getSubdomain(t, c, "app")
		assert.Equal(t, lightsailtypes.SubdomainStateAttached, attached.State)
		assert.Equal(t, "dist-1", aws.ToString(attached.AttachedResource.Name))
		assert.NotNil(t, attached.AttachedResource.AttachedAt)
		assert.Nil(t, attached.AttachingResource)

		dists, err = c.GetDistributions(
			ctx,
			&lightsailsdk.GetDistributionsInput{DistributionName: aws.String("dist-1")},
		)
		require.NoError(t, err)
		assert.Equal(t, lightsailtypes.LightsailDistributionSubdomainStateEnumAttached,
			dists.Distributions[0].Subdomain.State)

		_, err = update("other", lightsailtypes.SubdomainAssociationActionAssociate, dist1)
		assert.Equal(t, "InvalidInputException", apiErrorCode(err))

		_, err = c.DeleteSubdomain(ctx, &lightsailsdk.DeleteSubdomainInput{SubdomainName: aws.String("app")})
		assert.Equal(t, "InvalidInputException", apiErrorCode(err))

		xfer, err := update("app", lightsailtypes.SubdomainAssociationActionTransfer, dist2)
		require.NoError(t, err)
		assert.Equal(t, lightsailtypes.SubdomainStateTransferring, xfer.Subdomain.State)
		settle()
		assert.Equal(t, "dist-2", aws.ToString(getSubdomain(t, c, "app").AttachedResource.Name))

		_, err = update("app", lightsailtypes.SubdomainAssociationActionTransfer, dist1)
		assert.Equal(t, "InvalidInputException", apiErrorCode(err))

		time.Sleep(25 * time.Hour)

		_, err = update("app", lightsailtypes.SubdomainAssociationActionTransfer, dist1)
		require.NoError(t, err)
		settle()

		det, err := update("app", lightsailtypes.SubdomainAssociationActionDisassociate, "")
		require.NoError(t, err)
		assert.Equal(t, lightsailtypes.SubdomainStateDetaching, det.Subdomain.State)
		settle()

		done := getSubdomain(t, c, "app")
		assert.Equal(t, lightsailtypes.SubdomainStateUnattached, done.State)
		assert.Nil(t, done.AttachedResource)

		_, err = c.DeleteSubdomain(ctx, &lightsailsdk.DeleteSubdomainInput{SubdomainName: aws.String("app")})
		require.NoError(t, err)
	})
}

func TestSubdomainAssociationRejectsCustomDomain(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, _ := newSubdomainClient(t)
		ctx := t.Context()

		dist := createDistribution(t, c, "dist-cert", "bucket-cert")

		_, err := c.CreateCertificate(ctx, &lightsailsdk.CreateCertificateInput{
			CertificateName: aws.String("cert-1"), DomainName: aws.String("example.com"),
		})
		require.NoError(t, err)
		settle()

		_, err = c.AttachCertificateToDistribution(ctx, &lightsailsdk.AttachCertificateToDistributionInput{
			DistributionName: aws.String("dist-cert"), CertificateName: aws.String("cert-1"),
		})
		require.NoError(t, err)

		createSubdomain(t, c, "app")
		settle()

		_, err = c.UpdateSubdomainAssociation(ctx, &lightsailsdk.UpdateSubdomainAssociationInput{
			SubdomainName: aws.String("app"), Action: lightsailtypes.SubdomainAssociationActionAssociate,
			TargetResourceArn: aws.String(dist),
		})
		assert.Equal(t, "InvalidInputException", apiErrorCode(err))
	})
}

func TestSubdomainPersistence(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c, backend := newSubdomainClient(t)

		createSubdomain(t, c, "keep")
		createSubdomain(t, c, "blog.keep")
		_, err := c.CheckSubdomainAvailability(t.Context(), &lightsailsdk.CheckSubdomainAvailabilityInput{
			SubdomainName: aws.String("held"), Reserve: aws.Bool(true),
		})
		require.NoError(t, err)
		settle()

		snap := backend.Snapshot(t.Context())
		require.NotEmpty(t, snap)

		restored := lightsail.NewInMemoryBackend(t.Context(), rtTestAccountID, rtTestRegion)
		t.Cleanup(restored.Close)
		require.NoError(t, restored.Restore(t.Context(), snap))

		rc := newRoundTripClient(t, lightsail.NewHandler(restored))
		assert.Equal(t, lightsailtypes.SubdomainStateUnattached, getSubdomain(t, rc, "keep").State)
		assert.Len(t, getSubdomain(t, rc, "keep").Children, 1)

		again, err := rc.CheckSubdomainAvailability(t.Context(), &lightsailsdk.CheckSubdomainAvailabilityInput{
			SubdomainName: aws.String("held"), Reserve: aws.Bool(true),
		})
		require.NoError(t, err)
		assert.True(t, aws.ToBool(again.Available))
	})
}
