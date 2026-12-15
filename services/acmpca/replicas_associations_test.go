package acmpca_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	acmpcasdk "github.com/aws/aws-sdk-go-v2/service/acmpca"
	acmpcatypes "github.com/aws/aws-sdk-go-v2/service/acmpca/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/acmpca"
)

const replicaRegion = "eu-west-1"

func inRegion(region string) func(*acmpcasdk.Options) {
	return func(o *acmpcasdk.Options) { o.Region = region }
}

func pcaCode(t *testing.T, err error) string {
	t.Helper()

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae)

	return ae.ErrorCode()
}

func newReplicaClient(t *testing.T) (*acmpca.InMemoryBackend, *acmpcasdk.Client) {
	t.Helper()

	backend := acmpca.NewInMemoryBackend(testAccountID, testRegion)

	return backend, newTestACMPCASDKClient(t, acmpca.NewHandler(backend))
}

func TestCertificateAuthorityReplicas(t *testing.T) {
	t.Parallel()

	backend, client := newReplicaClient(t)
	ctx := t.Context()
	primary := createTestRootCA(t, client, "Replicated CA")

	created, err := client.CreateCertificateAuthorityReplica(ctx, &acmpcasdk.CreateCertificateAuthorityReplicaInput{
		CertificateAuthorityArn: aws.String(primary),
		ReplicaRegion:           aws.String(replicaRegion),
		Tags:                    []acmpcatypes.Tag{{Key: aws.String("env"), Value: aws.String("dev")}},
	})
	require.NoError(t, err)

	rep := created.Replica
	assert.Equal(t, replicaRegion, aws.ToString(rep.Region))
	assert.Equal(t, acmpcatypes.CertificateAuthorityStatusCreating, rep.Status)
	assert.Contains(t, aws.ToString(rep.Arn), ":"+replicaRegion+":")
	assert.Equal(
		t,
		primary[len("arn:aws:acm-pca:"+testRegion):],
		aws.ToString(rep.Arn)[len("arn:aws:acm-pca:"+replicaRegion):],
	)

	desc, err := client.DescribeCertificateAuthority(ctx, &acmpcasdk.DescribeCertificateAuthorityInput{
		CertificateAuthorityArn: rep.Arn,
	}, inRegion(replicaRegion))
	require.NoError(t, err)
	assert.Equal(t, acmpcatypes.CertificateAuthorityStatusActive, desc.CertificateAuthority.Status)
	assert.Equal(
		t,
		acmpcatypes.MultiRegionTypeReplica,
		desc.CertificateAuthority.MultiRegionConfiguration.MultiRegionType,
	)

	pdesc, err := client.DescribeCertificateAuthority(ctx, &acmpcasdk.DescribeCertificateAuthorityInput{
		CertificateAuthorityArn: aws.String(primary),
	})
	require.NoError(t, err)
	assert.Equal(
		t,
		acmpcatypes.MultiRegionTypePrimary,
		pdesc.CertificateAuthority.MultiRegionConfiguration.MultiRegionType,
	)

	tags, err := client.ListTags(
		ctx,
		&acmpcasdk.ListTagsInput{CertificateAuthorityArn: rep.Arn},
		inRegion(replicaRegion),
	)
	require.NoError(t, err)
	assert.Len(t, tags.Tags, 1)

	_, err = client.CreateCertificateAuthorityReplica(ctx, &acmpcasdk.CreateCertificateAuthorityReplicaInput{
		CertificateAuthorityArn: aws.String(primary), ReplicaRegion: aws.String(replicaRegion),
	})
	require.Error(t, err)
	assert.Equal(t, "ConflictException", pcaCode(t, err))

	listed, err := client.ListCertificateAuthorityReplicas(ctx, &acmpcasdk.ListCertificateAuthorityReplicasInput{
		CertificateAuthorityArn: aws.String(primary),
	})
	require.NoError(t, err)
	require.Len(t, listed.Replicas, 1)
	assert.Equal(t, acmpcatypes.CertificateAuthorityStatusActive, listed.Replicas[0].Status)

	_, err = client.ListCertificateAuthorityReplicas(ctx, &acmpcasdk.ListCertificateAuthorityReplicasInput{
		CertificateAuthorityArn: rep.Arn,
	}, inRegion(replicaRegion))
	require.Error(t, err)
	assert.Equal(t, "InvalidRequestException", pcaCode(t, err))

	data := backend.Snapshot(ctx)
	restored := acmpca.NewInMemoryBackend(testAccountID, testRegion)
	require.NoError(t, restored.Restore(ctx, data))

	rc := newTestACMPCASDKClient(t, acmpca.NewHandler(restored))
	relisted, err := rc.ListCertificateAuthorityReplicas(ctx, &acmpcasdk.ListCertificateAuthorityReplicasInput{
		CertificateAuthorityArn: aws.String(primary),
	})
	require.NoError(t, err)
	assert.Len(t, relisted.Replicas, 1)
}

func TestCertificateAuthorityReplicaIdempotency(t *testing.T) {
	t.Parallel()

	_, client := newReplicaClient(t)
	primary := createTestRootCA(t, client, "Idem CA")
	in := &acmpcasdk.CreateCertificateAuthorityReplicaInput{
		CertificateAuthorityArn: aws.String(primary),
		ReplicaRegion:           aws.String(replicaRegion),
		IdempotencyToken:        aws.String("tok-1"),
	}

	first, err := client.CreateCertificateAuthorityReplica(t.Context(), in)
	require.NoError(t, err)

	second, err := client.CreateCertificateAuthorityReplica(t.Context(), in)
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(first.Replica.Arn), aws.ToString(second.Replica.Arn))
}

func TestCertificateAuthorityReplicaErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		region string
		code   string
		bad    bool
	}{
		{"same region", testRegion, "InvalidRequestException", false},
		{"bad region", "mars", "InvalidRequestException", false},
		{"missing ca", replicaRegion, "ResourceNotFoundException", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, client := newReplicaClient(t)
			arn := "arn:aws:acm-pca:" + testRegion + ":" + testAccountID + ":certificate-authority/missing"

			if !tt.bad {
				arn = createTestRootCA(t, client, "Err CA")
			}

			_, err := client.CreateCertificateAuthorityReplica(
				t.Context(),
				&acmpcasdk.CreateCertificateAuthorityReplicaInput{
					CertificateAuthorityArn: aws.String(arn), ReplicaRegion: aws.String(tt.region),
				},
			)
			require.Error(t, err)
			assert.Equal(t, tt.code, pcaCode(t, err))
		})
	}

	t.Run("not active", func(t *testing.T) {
		t.Parallel()

		_, client := newReplicaClient(t)
		out, err := client.CreateCertificateAuthority(t.Context(), &acmpcasdk.CreateCertificateAuthorityInput{
			CertificateAuthorityType: acmpcatypes.CertificateAuthorityTypeSubordinate,
			CertificateAuthorityConfiguration: &acmpcatypes.CertificateAuthorityConfiguration{
				KeyAlgorithm:     acmpcatypes.KeyAlgorithmEcPrime256v1,
				SigningAlgorithm: acmpcatypes.SigningAlgorithmSha256withecdsa,
				Subject:          &acmpcatypes.ASN1Subject{CommonName: aws.String("Sub")},
			},
		})
		require.NoError(t, err)

		_, err = client.CreateCertificateAuthorityReplica(
			t.Context(),
			&acmpcasdk.CreateCertificateAuthorityReplicaInput{
				CertificateAuthorityArn: out.CertificateAuthorityArn, ReplicaRegion: aws.String(replicaRegion),
			},
		)
		require.Error(t, err)
		assert.Equal(t, "InvalidStateException", pcaCode(t, err))
	})

	t.Run("invalid tag", func(t *testing.T) {
		t.Parallel()

		_, client := newReplicaClient(t)
		primary := createTestRootCA(t, client, "Tag CA")

		_, err := client.CreateCertificateAuthorityReplica(
			t.Context(),
			&acmpcasdk.CreateCertificateAuthorityReplicaInput{
				CertificateAuthorityArn: aws.String(primary), ReplicaRegion: aws.String(replicaRegion),
				Tags: []acmpcatypes.Tag{{Key: aws.String("aws:reserved"), Value: aws.String("x")}},
			},
		)
		require.Error(t, err)
		assert.Equal(t, "InvalidTagException", pcaCode(t, err))
	})
}

func TestBatchCreateCertificateAuthorityReplica(t *testing.T) {
	t.Parallel()

	_, client := newReplicaClient(t)
	ctx := t.Context()
	primary := createTestRootCA(t, client, "Batch CA")

	_, err := client.CreateCertificateAuthorityReplica(ctx, &acmpcasdk.CreateCertificateAuthorityReplicaInput{
		CertificateAuthorityArn: aws.String(primary), ReplicaRegion: aws.String("us-west-2"),
	})
	require.NoError(t, err)

	out, err := client.BatchCreateCertificateAuthorityReplica(
		ctx,
		&acmpcasdk.BatchCreateCertificateAuthorityReplicaInput{
			CertificateAuthorityArn: aws.String(primary),
			Replicas: []acmpcatypes.BatchCreateCertificateAuthorityReplicaRequestEntry{
				{ReplicaRegion: aws.String("eu-west-1"), IdempotencyToken: aws.String("a")},
				{ReplicaRegion: aws.String("us-west-2"), IdempotencyToken: aws.String("b")},
				{ReplicaRegion: aws.String("ap-south-1"), IdempotencyToken: aws.String("c"),
					Tags: []acmpcatypes.Tag{{Key: aws.String("aws:x"), Value: aws.String("y")}}},
				{ReplicaRegion: aws.String("eu-west-1"), IdempotencyToken: aws.String("d")},
			},
		},
	)
	require.NoError(t, err)
	require.Len(t, out.Successful, 1)
	assert.Equal(t, "eu-west-1", aws.ToString(out.Successful[0].Region))

	reasons := map[string]acmpcatypes.ReplicaFailureReason{}
	for _, f := range out.Failed {
		reasons[aws.ToString(f.Region)] = f.FailureReason
	}

	assert.Equal(t, acmpcatypes.ReplicaFailureReasonConflict, reasons["us-west-2"])
	assert.Equal(t, acmpcatypes.ReplicaFailureReasonInvalidTag, reasons["ap-south-1"])
	assert.Equal(t, acmpcatypes.ReplicaFailureReasonConflict, reasons["eu-west-1"])

	listed, err := client.ListCertificateAuthorityReplicas(ctx, &acmpcasdk.ListCertificateAuthorityReplicasInput{
		CertificateAuthorityArn: aws.String(primary), MaxResults: aws.Int32(1),
	})
	require.NoError(t, err)
	require.Len(t, listed.Replicas, 1)
	require.NotNil(t, listed.NextToken)

	next, err := client.ListCertificateAuthorityReplicas(ctx, &acmpcasdk.ListCertificateAuthorityReplicasInput{
		CertificateAuthorityArn: aws.String(primary), NextToken: listed.NextToken,
	})
	require.NoError(t, err)
	assert.Len(t, next.Replicas, 1)

	_, err = client.BatchCreateCertificateAuthorityReplica(ctx, &acmpcasdk.BatchCreateCertificateAuthorityReplicaInput{
		CertificateAuthorityArn: aws.String(primary),
	})
	require.Error(t, err)
}

func createServiceAffiliatedCA(t *testing.T, client *acmpcasdk.Client) string {
	t.Helper()

	out, err := client.CreateCertificateAuthority(t.Context(), &acmpcasdk.CreateCertificateAuthorityInput{
		CertificateAuthorityType: acmpcatypes.CertificateAuthorityTypeRoot,
		UsageMode:                acmpcatypes.CertificateAuthorityUsageModeServiceAffiliated,
		ServiceAffiliation: &acmpcatypes.ServiceAffiliation{
			ServiceAffiliationCode: aws.String("example-service"),
		},
		CertificateAuthorityConfiguration: &acmpcatypes.CertificateAuthorityConfiguration{
			KeyAlgorithm:     acmpcatypes.KeyAlgorithmEcPrime256v1,
			SigningAlgorithm: acmpcatypes.SigningAlgorithmSha256withecdsa,
			Subject:          &acmpcatypes.ASN1Subject{CommonName: aws.String("Affiliated")},
		},
	})
	require.NoError(t, err)

	return aws.ToString(out.CertificateAuthorityArn)
}

func TestCertificateAuthorityAssociations(t *testing.T) {
	t.Parallel()

	_, client := newReplicaClient(t)
	ctx := t.Context()
	caARN := createServiceAffiliatedCA(t, client)

	desc, err := client.DescribeCertificateAuthority(ctx, &acmpcasdk.DescribeCertificateAuthorityInput{
		CertificateAuthorityArn: aws.String(caARN),
	})
	require.NoError(t, err)
	assert.Equal(t, acmpcatypes.CertificateAuthorityUsageModeServiceAffiliated, desc.CertificateAuthority.UsageMode)
	assert.Equal(
		t,
		"example-service",
		aws.ToString(desc.CertificateAuthority.ServiceAffiliation.ServiceAffiliationCode),
	)

	resources := []string{
		"arn:aws:example:us-east-1:000000000000:thing/a",
		"arn:aws:example:us-east-1:000000000000:thing/b",
	}

	for range 2 {
		for _, r := range resources {
			_, err = client.CreateCertificateAuthorityAssociation(
				ctx,
				&acmpcasdk.CreateCertificateAuthorityAssociationInput{
					CertificateAuthorityArn: aws.String(caARN), AssociatedResourceArn: aws.String(r),
				},
			)
			require.NoError(t, err)
		}
	}

	listed, err := client.ListCertificateAuthorityAssociations(
		ctx,
		&acmpcasdk.ListCertificateAuthorityAssociationsInput{
			CertificateAuthorityArn: aws.String(caARN), MaxResults: aws.Int32(1),
		},
	)
	require.NoError(t, err)
	require.Len(t, listed.Associations, 1)
	require.NotNil(t, listed.NextToken)
	assert.Equal(t, "example-service", aws.ToString(listed.ServiceAffiliation.ServiceAffiliationCode))
	assert.Equal(t, resources[0], aws.ToString(listed.Associations[0].AssociatedResourceArn))
	assert.NotNil(t, listed.Associations[0].CreatedAt)

	_, err = client.DeleteCertificateAuthorityAssociation(ctx, &acmpcasdk.DeleteCertificateAuthorityAssociationInput{
		CertificateAuthorityArn: aws.String(caARN), AssociatedResourceArn: aws.String(resources[0]),
	})
	require.NoError(t, err)

	_, err = client.DeleteCertificateAuthorityAssociation(ctx, &acmpcasdk.DeleteCertificateAuthorityAssociationInput{
		CertificateAuthorityArn: aws.String(caARN), AssociatedResourceArn: aws.String(resources[0]),
	})
	require.NoError(t, err)

	remaining, err := client.ListCertificateAuthorityAssociations(
		ctx,
		&acmpcasdk.ListCertificateAuthorityAssociationsInput{
			CertificateAuthorityArn: aws.String(caARN),
		},
	)
	require.NoError(t, err)
	require.Len(t, remaining.Associations, 1)
	assert.Equal(t, resources[1], aws.ToString(remaining.Associations[0].AssociatedResourceArn))
}

func TestCertificateAuthorityAssociationErrors(t *testing.T) {
	t.Parallel()

	_, client := newReplicaClient(t)
	general := createTestRootCA(t, client, "General")
	resource := "arn:aws:example:us-east-1:000000000000:thing/a"

	tests := []struct {
		name     string
		ca       string
		resource string
		code     string
	}{
		{"not affiliated", general, resource, "InvalidRequestException"},
		{
			"missing ca",
			"arn:aws:acm-pca:" + testRegion + ":" + testAccountID + ":certificate-authority/nope",
			resource,
			"ResourceNotFoundException",
		},
		{"bad ca arn", "nope", resource, "InvalidArnException"},
		{"bad resource arn", general, "nope", "InvalidArnException"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := client.CreateCertificateAuthorityAssociation(
				t.Context(),
				&acmpcasdk.CreateCertificateAuthorityAssociationInput{
					CertificateAuthorityArn: aws.String(tt.ca), AssociatedResourceArn: aws.String(tt.resource),
				},
			)
			require.Error(t, err)
			assert.Equal(t, tt.code, pcaCode(t, err))
		})
	}

	t.Run("affiliation required", func(t *testing.T) {
		t.Parallel()

		_, err := client.CreateCertificateAuthority(t.Context(), &acmpcasdk.CreateCertificateAuthorityInput{
			CertificateAuthorityType: acmpcatypes.CertificateAuthorityTypeRoot,
			UsageMode:                acmpcatypes.CertificateAuthorityUsageModeServiceAffiliated,
			CertificateAuthorityConfiguration: &acmpcatypes.CertificateAuthorityConfiguration{
				KeyAlgorithm:     acmpcatypes.KeyAlgorithmEcPrime256v1,
				SigningAlgorithm: acmpcatypes.SigningAlgorithmSha256withecdsa,
				Subject:          &acmpcatypes.ASN1Subject{CommonName: aws.String("x")},
			},
		})
		require.Error(t, err)
		assert.Equal(t, "InvalidArgsException", pcaCode(t, err))
	})
}
