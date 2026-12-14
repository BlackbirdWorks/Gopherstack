package acm_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	acmsdk "github.com/aws/aws-sdk-go-v2/service/acm"
	"github.com/aws/aws-sdk-go-v2/service/acm/types"
	"github.com/aws/smithy-go"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/awsmeta"
	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
	"github.com/blackbirdworks/gopherstack/services/acm"
)

const (
	acctMgmt     = "111111111111"
	acctAdmin    = "222222222222"
	acctMember   = "333333333333"
	acctOther    = "444444444444"
	acctInactive = "555555555555"
	acctStranger = "999999999999"
	homeRegion   = "us-east-1"
	ouMember     = "ou-aaaa-11111111"
	ouOther      = "ou-bbbb-22222222"
)

type fakeOrg struct {
	info acm.OrgInfo
	ok   bool
}

func (f fakeOrg) ACMOrganization() (acm.OrgInfo, bool) { return f.info, f.ok }

func newFakeOrg(trusted bool) fakeOrg {
	acct := func(id string, active bool, anc ...string) acm.OrgAccount {
		return acm.OrgAccount{ID: id, Active: active, Ancestors: anc}
	}

	return fakeOrg{ok: true, info: acm.OrgInfo{
		ManagementAccountID: acctMgmt,
		DelegatedAdmins:     []string{acctAdmin},
		TrustedAccess:       trusted,
		Accounts: map[string]acm.OrgAccount{
			acctMgmt:     acct(acctMgmt, true, "r-aaaa"),
			acctAdmin:    acct(acctAdmin, true, ouMember, "r-aaaa"),
			acctMember:   acct(acctMember, true, ouMember, "r-aaaa"),
			acctOther:    acct(acctOther, true, ouOther, "r-aaaa"),
			acctInactive: acct(acctInactive, false, ouOther, "r-aaaa"),
		},
	}}
}

type orgEnv struct {
	backend *acm.InMemoryBackend
	http    *http.Client
}

func newOrgEnv(t *testing.T, org acm.OrgReader, ca acm.PrivateCAAdmin) *orgEnv {
	t.Helper()

	backend := acm.NewInMemoryBackend(acctMgmt, homeRegion)
	if org != nil {
		backend.SetOrgReader(org)
	}

	if ca != nil {
		backend.SetPrivateCAAdmin(ca)
	}

	e := echo.New()
	registry := service.NewRegistry()
	require.NoError(t, registry.Register(acm.NewHandler(backend)))

	router := service.NewServiceRouter(registry).RouteHandler()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			c.SetRequest(req.WithContext(awsmeta.Set(req.Context(), awsmeta.FromRequest(req, homeRegion))))

			return next(c)
		}
	})
	e.Use(router)

	return &orgEnv{backend: backend, http: sdktest.HandlerClient(e)}
}

func (e *orgEnv) client(t *testing.T, account, region string) *acmsdk.Client {
	t.Helper()

	cfg, err := awscfg.LoadDefaultConfig(
		t.Context(),
		awscfg.WithRegion(region),
		awscfg.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(account, "secret", "")),
	)
	require.NoError(t, err)

	return acmsdk.NewFromConfig(cfg, func(o *acmsdk.Options) {
		o.BaseEndpoint = aws.String(sdktest.InMemoryEndpoint)
		o.HTTPClient = e.http
	})
}

func callCtx(account, region string) context.Context {
	ctx := awsmeta.Set(context.Background(), &awsmeta.Metadata{Account: account, Region: region})

	return acm.WithRegion(ctx, region)
}

func (e *orgEnv) cert(t *testing.T, account, region, domain string, sans ...string) *acm.Certificate {
	t.Helper()

	c, err := e.backend.RequestCertificate(callCtx(account, region), domain, "", "", "", "", "", "", sans)
	require.NoError(t, err)

	return c
}

func (e *orgEnv) putConfig(t *testing.T) {
	t.Helper()

	_, err := e.client(t, acctMgmt, homeRegion).PutInventoryConfiguration(t.Context(), basePut())
	require.NoError(t, err)
}

func basePut() *acmsdk.PutInventoryConfigurationInput {
	return &acmsdk.PutInventoryConfigurationInput{
		AccountScope:  &types.AccountScope{Mode: types.AccountScopeModeAllAccounts},
		RegionalScope: &types.RegionalScope{Mode: types.RegionalScopeModeAllRegions},
		Status:        types.InventoryStatusEnabled,
		InventoryTier: types.InventoryTierEssentials,
	}
}

func requireAPICode(t *testing.T, err error, code string) {
	t.Helper()

	require.Error(t, err)

	var ae smithy.APIError

	require.ErrorAs(t, err, &ae)
	assert.Equal(t, code, ae.ErrorCode())
}
