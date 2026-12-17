package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	apigwtypes "github.com/aws/aws-sdk-go-v2/service/apigateway/types"
	cwtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	elbtypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"
	"github.com/aws/aws-sdk-go-v2/service/wafv2"
	wafv2types "github.com/aws/aws-sdk-go-v2/service/wafv2/types"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cloudfrontbackend "github.com/blackbirdworks/gopherstack/services/cloudfront"
)

const (
	wafBlockStatus = http.StatusTeapot
	wafBlockPath   = "/blocked"
)

// createBlockACL creates a web ACL that blocks wafBlockPath with a custom response.
func createBlockACL(t *testing.T, fx *sfnFixture, name string, scope wafv2types.Scope) (*wafv2.Client, string) {
	t.Helper()

	waf := wafv2.NewFromConfig(fx.cfg)
	vis := func(metric string) *wafv2types.VisibilityConfig {
		return &wafv2types.VisibilityConfig{
			CloudWatchMetricsEnabled: true, SampledRequestsEnabled: true, MetricName: aws.String(metric),
		}
	}

	out, err := waf.CreateWebACL(t.Context(), &wafv2.CreateWebACLInput{
		Name: aws.String(name), Scope: scope,
		DefaultAction:    &wafv2types.DefaultAction{Allow: &wafv2types.AllowAction{}},
		VisibilityConfig: vis(name),
		CustomResponseBodies: map[string]wafv2types.CustomResponseBody{
			"nope": {ContentType: wafv2types.ResponseContentTypeTextPlain, Content: aws.String("blocked by waf")},
		},
		Rules: []wafv2types.Rule{{
			Name: aws.String("block-path"), Priority: 0, VisibilityConfig: vis("block-path"),
			Action: &wafv2types.RuleAction{Block: &wafv2types.BlockAction{CustomResponse: &wafv2types.CustomResponse{
				ResponseCode: aws.Int32(wafBlockStatus), CustomResponseBodyKey: aws.String("nope"),
				ResponseHeaders: []wafv2types.CustomHTTPHeader{{Name: aws.String("x-waf"), Value: aws.String("1")}},
			}}},
			Statement: &wafv2types.Statement{ByteMatchStatement: &wafv2types.ByteMatchStatement{
				FieldToMatch:         &wafv2types.FieldToMatch{UriPath: &wafv2types.UriPath{}},
				PositionalConstraint: wafv2types.PositionalConstraintStartsWith,
				SearchString:         []byte(wafBlockPath),
				TextTransformations: []wafv2types.TextTransformation{
					{Priority: 0, Type: wafv2types.TextTransformationTypeNone},
				},
			}},
		}},
	})
	require.NoError(t, err)

	return waf, aws.ToString(out.Summary.ARN)
}

func serve(t *testing.T, fx *sfnFixture, path string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	fx.handler.ServeHTTP(rec, req)

	return rec
}

func assertSampledBlock(t *testing.T, waf *wafv2.Client, aclARN, uri string, scope wafv2types.Scope) {
	t.Helper()

	now := time.Now()

	out, err := waf.GetSampledRequests(t.Context(), &wafv2.GetSampledRequestsInput{
		WebAclArn: aws.String(aclARN), RuleMetricName: aws.String("block-path"), Scope: scope,
		MaxItems: aws.Int64(10),
		TimeWindow: &wafv2types.TimeWindow{
			StartTime: aws.Time(now.Add(-time.Hour)), EndTime: aws.Time(now.Add(time.Hour)),
		},
	})
	require.NoError(t, err)
	require.Len(t, out.SampledRequests, 1)

	sr := out.SampledRequests[0]
	assert.Equal(t, "BLOCK", aws.ToString(sr.Action))
	assert.Equal(t, uri, aws.ToString(sr.Request.URI))
	assert.Equal(t, "GET", aws.ToString(sr.Request.Method))
	assert.Equal(t, "192.0.2.1", aws.ToString(sr.Request.ClientIP))
	assert.EqualValues(t, wafBlockStatus, aws.ToInt32(sr.ResponseCodeSent))
	assert.EqualValues(t, 1, sr.Weight)
	assert.NotNil(t, sr.Timestamp)
	assert.EqualValues(t, 1, out.PopulationSize)
}

func TestWAFEnforcement_APIGatewayStage(t *testing.T) {
	t.Parallel()

	fx := newSFNFixture(t)
	ag := apigateway.NewFromConfig(fx.cfg)

	api, err := ag.CreateRestApi(t.Context(), &apigateway.CreateRestApiInput{Name: aws.String("waf-api")})
	require.NoError(t, err)

	res, err := ag.CreateResource(t.Context(), &apigateway.CreateResourceInput{
		RestApiId: api.Id, ParentId: api.RootResourceId, PathPart: aws.String("pets"),
	})
	require.NoError(t, err)

	_, err = ag.PutMethod(t.Context(), &apigateway.PutMethodInput{
		RestApiId: api.Id, ResourceId: res.Id, HttpMethod: aws.String("GET"), AuthorizationType: aws.String("NONE"),
	})
	require.NoError(t, err)

	_, err = ag.PutIntegration(t.Context(), &apigateway.PutIntegrationInput{
		RestApiId: api.Id, ResourceId: res.Id, HttpMethod: aws.String("GET"), Type: apigwtypes.IntegrationTypeMock,
	})
	require.NoError(t, err)

	_, err = ag.CreateDeployment(t.Context(), &apigateway.CreateDeploymentInput{
		RestApiId: api.Id, StageName: aws.String("prod"),
	})
	require.NoError(t, err)

	waf, aclARN := createBlockACL(t, fx, "waf-apigw", wafv2types.ScopeRegional)
	base := "/restapis/" + aws.ToString(api.Id) + "/prod/_user_request_"

	assert.Equal(t, http.StatusOK, serve(t, fx, base+"/pets").Code)
	assert.Equal(
		t,
		http.StatusForbidden,
		serve(t, fx, base+wafBlockPath).Code,
		"unassociated: routed, not blocked by waf",
	)

	_, err = waf.AssociateWebACL(t.Context(), &wafv2.AssociateWebACLInput{
		WebACLArn: aws.String(aclARN),
		ResourceArn: aws.String(fmt.Sprintf("arn:aws:apigateway:us-east-1::/restapis/%s/stages/prod",
			aws.ToString(api.Id))),
	})
	require.NoError(t, err)

	assert.Equal(t, http.StatusOK, serve(t, fx, base+"/pets").Code)

	blocked := serve(t, fx, base+wafBlockPath+"/x")
	assert.Equal(t, wafBlockStatus, blocked.Code)
	assert.Equal(t, "blocked by waf", blocked.Body.String())
	assert.Equal(t, "1", blocked.Header().Get("X-Waf"))
	assert.Equal(t, "text/plain", blocked.Header().Get("Content-Type"))

	assertSampledBlock(t, waf, aclARN, wafBlockPath+"/x", wafv2types.ScopeRegional)

	assertMetricsEmitted(t, fx, []metricWant{
		{
			namespace: "AWS/WAFV2", name: "BlockedRequests", unit: cwtypes.StandardUnitCount, sum: 1,
			dims: map[string]string{"WebACL": "waf-apigw", "Rule": "block-path", "Region": "us-east-1"},
		},
		{
			namespace: "AWS/WAFV2", name: "AllowedRequests", unit: cwtypes.StandardUnitCount, sum: 1,
			dims: map[string]string{"WebACL": "waf-apigw", "Rule": "ALL", "Region": "us-east-1"},
		},
	})
}

func createFixedResponseALB(t *testing.T, fx *sfnFixture, name string) *elbtypes.LoadBalancer {
	t.Helper()

	elb := elasticloadbalancingv2.NewFromConfig(fx.cfg)

	lb, err := elb.CreateLoadBalancer(
		t.Context(),
		&elasticloadbalancingv2.CreateLoadBalancerInput{Name: aws.String(name)},
	)
	require.NoError(t, err)

	_, err = elb.CreateListener(t.Context(), &elasticloadbalancingv2.CreateListenerInput{
		LoadBalancerArn: lb.LoadBalancers[0].LoadBalancerArn, Protocol: elbtypes.ProtocolEnumHttp, Port: aws.Int32(80),
		DefaultActions: []elbtypes.Action{{
			Type: elbtypes.ActionTypeEnumFixedResponse,
			FixedResponseConfig: &elbtypes.FixedResponseActionConfig{
				StatusCode: aws.String(
					"200",
				), ContentType: aws.String("text/plain"), MessageBody: aws.String("hello-alb"),
			},
		}},
	})
	require.NoError(t, err)

	return &lb.LoadBalancers[0]
}

func TestWAFEnforcement_ApplicationLoadBalancer(t *testing.T) {
	t.Parallel()

	fx := newSFNFixture(t)
	lb := createFixedResponseALB(t, fx, "waf-alb")
	waf, aclARN := createBlockACL(t, fx, "waf-alb-acl", wafv2types.ScopeRegional)
	base := "/_gopherstack/elbv2/waf-alb"

	assert.Equal(t, "hello-alb", serve(t, fx, base+wafBlockPath).Body.String())

	_, err := waf.AssociateWebACL(t.Context(), &wafv2.AssociateWebACLInput{
		WebACLArn: aws.String(aclARN), ResourceArn: lb.LoadBalancerArn,
	})
	require.NoError(t, err)

	allowed := serve(t, fx, base+"/ok")
	assert.Equal(t, http.StatusOK, allowed.Code)
	assert.Equal(t, "hello-alb", allowed.Body.String())

	blocked := serve(t, fx, base+wafBlockPath)
	assert.Equal(t, wafBlockStatus, blocked.Code)
	assert.Equal(t, "blocked by waf", blocked.Body.String())

	assertSampledBlock(t, waf, aclARN, wafBlockPath, wafv2types.ScopeRegional)

	_, err = waf.DisassociateWebACL(t.Context(), &wafv2.DisassociateWebACLInput{ResourceArn: lb.LoadBalancerArn})
	require.NoError(t, err)
	assert.Equal(t, "hello-alb", serve(t, fx, base+wafBlockPath).Body.String(), "disassociated ACL stops enforcing")
}

func TestWAFEnforcement_CloudFrontDistribution(t *testing.T) {
	t.Parallel()

	fx := newSFNFixture(t)
	lb := createFixedResponseALB(t, fx, "waf-cf-alb")
	waf, aclARN := createBlockACL(t, fx, "waf-cf-acl", wafv2types.ScopeCloudfront)

	cfH, ok := serviceByName(fx.services)["CloudFront"].(*cloudfrontbackend.Handler)
	require.True(t, ok)

	raw := fmt.Sprintf(albDistributionConfig, aws.ToString(lb.DNSName))
	raw = raw[:len("<DistributionConfig>")] + "<WebACLId>" + aclARN + "</WebACLId>" + raw[len("<DistributionConfig>"):]

	dist, err := cfH.Backend.CreateDistribution("waf", "waf", true, []byte(raw))
	require.NoError(t, err)

	allowed := serveCF(t, cfH, dist.DomainName, "/hello")
	assert.Equal(t, http.StatusOK, allowed.Code)
	assert.Equal(t, "hello-alb", allowed.Body.String())

	blocked := serveCF(t, cfH, dist.DomainName, wafBlockPath+"/x")
	assert.Equal(t, wafBlockStatus, blocked.Code)
	assert.Equal(t, "blocked by waf", blocked.Body.String())

	assertSampledBlock(t, waf, aclARN, wafBlockPath+"/x", wafv2types.ScopeCloudfront)
}

func serveCF(t *testing.T, h *cloudfrontbackend.Handler, host, path string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	req.Host = host

	rec := httptest.NewRecorder()
	require.NoError(t, h.Handler()(echo.New().NewContext(req, rec)))

	return rec
}
