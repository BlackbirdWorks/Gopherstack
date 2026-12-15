package integration_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/acmpca"
	pcatypes "github.com/aws/aws-sdk-go-v2/service/acmpca/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pcaConfig(cn string) *pcatypes.CertificateAuthorityConfiguration {
	return &pcatypes.CertificateAuthorityConfiguration{
		KeyAlgorithm:     pcatypes.KeyAlgorithmEcPrime256v1,
		SigningAlgorithm: pcatypes.SigningAlgorithmSha256withecdsa,
		Subject:          &pcatypes.ASN1Subject{CommonName: aws.String(cn)},
	}
}

func TestIntegration_ACMPCA_ReplicasAndAssociations(t *testing.T) {
	t.Parallel()

	client := createACMPCAClient(t)
	ctx := t.Context()

	primary, err := client.CreateCertificateAuthority(ctx, &acmpca.CreateCertificateAuthorityInput{
		CertificateAuthorityType:          pcatypes.CertificateAuthorityTypeRoot,
		CertificateAuthorityConfiguration: pcaConfig("integ-primary-" + uuid.NewString()[:8]),
	})
	require.NoError(t, err)

	rep, err := client.CreateCertificateAuthorityReplica(ctx, &acmpca.CreateCertificateAuthorityReplicaInput{
		CertificateAuthorityArn: primary.CertificateAuthorityArn, ReplicaRegion: aws.String("eu-west-1"),
	})
	require.NoError(t, err)
	assert.Equal(t, "eu-west-1", aws.ToString(rep.Replica.Region))

	batch, err := client.BatchCreateCertificateAuthorityReplica(
		ctx,
		&acmpca.BatchCreateCertificateAuthorityReplicaInput{
			CertificateAuthorityArn: primary.CertificateAuthorityArn,
			Replicas: []pcatypes.BatchCreateCertificateAuthorityReplicaRequestEntry{
				{ReplicaRegion: aws.String("eu-west-1"), IdempotencyToken: aws.String("t1")},
				{ReplicaRegion: aws.String("ap-south-1"), IdempotencyToken: aws.String("t2")},
			},
		},
	)
	require.NoError(t, err)
	require.Len(t, batch.Successful, 1)
	require.Len(t, batch.Failed, 1)
	assert.Equal(t, pcatypes.ReplicaFailureReasonConflict, batch.Failed[0].FailureReason)

	replicas, err := client.ListCertificateAuthorityReplicas(ctx, &acmpca.ListCertificateAuthorityReplicasInput{
		CertificateAuthorityArn: primary.CertificateAuthorityArn,
	})
	require.NoError(t, err)
	assert.Len(t, replicas.Replicas, 2)

	affiliated, err := client.CreateCertificateAuthority(ctx, &acmpca.CreateCertificateAuthorityInput{
		CertificateAuthorityType:          pcatypes.CertificateAuthorityTypeRoot,
		UsageMode:                         pcatypes.CertificateAuthorityUsageModeServiceAffiliated,
		ServiceAffiliation:                &pcatypes.ServiceAffiliation{ServiceAffiliationCode: aws.String("example")},
		CertificateAuthorityConfiguration: pcaConfig("integ-affiliated-" + uuid.NewString()[:8]),
	})
	require.NoError(t, err)

	resource := aws.String("arn:aws:example:us-east-1:000000000000:thing/integ")

	_, err = client.CreateCertificateAuthorityAssociation(ctx, &acmpca.CreateCertificateAuthorityAssociationInput{
		CertificateAuthorityArn: affiliated.CertificateAuthorityArn, AssociatedResourceArn: resource,
	})
	require.NoError(t, err)

	assocs, err := client.ListCertificateAuthorityAssociations(ctx, &acmpca.ListCertificateAuthorityAssociationsInput{
		CertificateAuthorityArn: affiliated.CertificateAuthorityArn,
	})
	require.NoError(t, err)
	require.Len(t, assocs.Associations, 1)

	_, err = client.DeleteCertificateAuthorityAssociation(ctx, &acmpca.DeleteCertificateAuthorityAssociationInput{
		CertificateAuthorityArn: affiliated.CertificateAuthorityArn, AssociatedResourceArn: resource,
	})
	require.NoError(t, err)

	assocs, err = client.ListCertificateAuthorityAssociations(ctx, &acmpca.ListCertificateAuthorityAssociationsInput{
		CertificateAuthorityArn: affiliated.CertificateAuthorityArn,
	})
	require.NoError(t, err)
	assert.Empty(t, assocs.Associations)
}
