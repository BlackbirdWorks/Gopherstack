package app

import (
	"context"
	"testing"
	"time"

	daxv2 "github.com/aws/aws-dax-go-v2/dax"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	v2dynamodb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	v2types "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/chaos"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
	daxbackend "github.com/blackbirdworks/gopherstack/services/dax"
	iambackend "github.com/blackbirdworks/gopherstack/services/iam"
)

const (
	daxAuthzTable = "dax-authz"
	daxClusterARN = "arn:aws:dax:us-east-1:000000000000:cache/wired"
	daxPolicyHead = `{"Version":"2012-10-17","Statement":[`
	daxGetOnlyDoc = daxPolicyHead + `{"Effect":"Allow","Action":"dax:GetItem","Resource":"` + daxClusterARN + `"}]}`
	daxAllowAll   = `{"Effect":"Allow","Action":"dax:*","Resource":"*"}`
	daxAllowDoc   = daxPolicyHead + daxAllowAll + `]}`
	daxOtherARN   = "arn:aws:dax:us-east-1:000000000000:cache/other"
	daxWrongDoc   = daxPolicyHead + `{"Effect":"Allow","Action":"dax:*","Resource":"` + daxOtherARN + `"}]}`
	daxDenyDoc    = daxPolicyHead + daxAllowAll + `,{"Effect":"Deny","Action":"dax:PutItem","Resource":"*"}]}`
	daxIPHead     = daxPolicyHead + `{"Effect":"Allow","Action":"dax:*","Resource":"*","Condition":{"IpAddress":` +
		`{"aws:SourceIp":"`
	daxLoopbackDoc = daxIPHead + `127.0.0.0/8"}}}]}`
	daxOtherNetDoc = daxIPHead + `10.0.0.0/8"}}}]}`
)

func newDAXAuthzApp(t *testing.T, enforce bool) (string, *iambackend.InMemoryBackend) {
	t.Helper()

	log := buildLogger("")
	cli := CLI{AccountID: "000000000000", Region: "us-east-1", EnforceIAM: enforce}
	cli.DAX = daxbackend.Settings{ListenAddr: "127.0.0.1:0"}
	cli.portAlloc = setupPortAllocatorWithReservations(t.Context(), log, cli)
	cli.faultStore = chaos.NewFaultStore()

	services, err := initializeServicesT(t, &service.AppContext{
		Logger: log, Config: &cli, JanitorCtx: t.Context(), PortAlloc: cli.portAlloc,
	})
	require.NoError(t, err)

	e := buildEchoServer(t.Context(), log, nil, services, cli)
	require.NoError(t, setupChaosAndRegistry(e, log, &cli, services))

	daxH, ok := serviceByName(services)["DAX"].(*daxbackend.Handler)
	require.True(t, ok)
	require.NoError(t, daxH.StartWorker(t.Context()))
	t.Cleanup(func() { daxH.Shutdown(context.Background()) })

	_, err = daxH.Backend.CreateCluster(daxbackend.CreateClusterInput{
		ClusterName: "wired", NodeType: "dax.r5.large", ReplicationFactor: 1,
		IamRoleArn: "arn:aws:iam::000000000000:role/DAXRole",
	})
	require.NoError(t, err)

	_, err = daxH.DataPlaneBackend().CreateTable(t.Context(), &v2dynamodb.CreateTableInput{
		TableName: aws.String(daxAuthzTable),
		KeySchema: []v2types.KeySchemaElement{{AttributeName: aws.String("pk"), KeyType: v2types.KeyTypeHash}},
		AttributeDefinitions: []v2types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: v2types.ScalarAttributeTypeS},
		},
		BillingMode: v2types.BillingModePayPerRequest,
	})
	require.NoError(t, err)

	iamBk, _ := findIAMBackend(services).(*iambackend.InMemoryBackend)
	require.NotNil(t, iamBk)

	return "dax://" + daxH.DataPlane.Addr().String(), iamBk
}

func daxUserKey(t *testing.T, bk *iambackend.InMemoryBackend, name, policy string) string {
	t.Helper()

	_, err := bk.CreateUser(name, "/", "")
	require.NoError(t, err)

	if policy != "" {
		require.NoError(t, bk.PutUserPolicy(name, "p", policy))
	}

	k, err := bk.CreateAccessKey(name)
	require.NoError(t, err)

	return k.AccessKeyID
}

func TestDAXDataPlaneEnforcesIAM(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		policy  string
		unknown bool
		off     bool
		wantGet bool
		wantPut bool
	}{
		{name: "unknown key passes like http", unknown: true, wantGet: true, wantPut: true},
		{name: "no policy denied"},
		{name: "policy on another cluster denied", policy: daxWrongDoc},
		{name: "get only", policy: daxGetOnlyDoc, wantGet: true},
		{name: "allow all", policy: daxAllowDoc, wantGet: true, wantPut: true},
		{name: "source ip in range", policy: daxLoopbackDoc, wantGet: true, wantPut: true},
		{name: "source ip out of range", policy: daxOtherNetDoc},
		{name: "explicit deny wins", policy: daxDenyDoc, wantGet: true},
		{name: "enforcement off ignores credentials", unknown: true, off: true, wantGet: true, wantPut: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			endpoint, iamBk := newDAXAuthzApp(t, !tt.off)

			key := "AKIAUNKNOWNKEY00000"
			if !tt.unknown {
				key = daxUserKey(t, iamBk, "caller", tt.policy)
			}

			cfg := daxv2.NewConfig(aws.Config{
				Region:      "us-east-1",
				Credentials: credentials.NewStaticCredentialsProvider(key, "secret", ""),
			}, endpoint)
			cfg.RequestTimeout = 5 * time.Second
			cfg.WriteRetries = 0
			cfg.ReadRetries = 0

			client, err := daxv2.New(cfg)
			require.NoError(t, err)
			t.Cleanup(func() { _ = client.Close() })

			item := map[string]v2types.AttributeValue{"pk": &v2types.AttributeValueMemberS{Value: "k"}}

			_, getErr := client.GetItem(
				t.Context(),
				&v2dynamodb.GetItemInput{TableName: aws.String(daxAuthzTable), Key: item},
			)
			_, putErr := client.PutItem(
				t.Context(),
				&v2dynamodb.PutItemInput{TableName: aws.String(daxAuthzTable), Item: item},
			)

			assertDAXAccess(t, getErr, tt.wantGet, "get")
			assertDAXAccess(t, putErr, tt.wantPut, "put")
		})
	}
}

func assertDAXAccess(t *testing.T, err error, want bool, op string) {
	t.Helper()

	if want {
		require.NoError(t, err, op)

		return
	}

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae, op)
	assert.Contains(t, ae.ErrorMessage()+ae.ErrorCode(), "AccessDeniedException", op)
}
