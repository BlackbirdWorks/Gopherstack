package integration_test

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	elbv2sdk "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	elbv2types "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"
	wafv2sdk "github.com/aws/aws-sdk-go-v2/service/wafv2"
	wafv2types "github.com/aws/aws-sdk-go-v2/service/wafv2/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const wafBlockedStatus = http.StatusTeapot

func createWafBlockPathACL(t *testing.T, client *wafv2sdk.Client, name string) string {
	t.Helper()

	vis := func(metric string) *wafv2types.VisibilityConfig {
		return &wafv2types.VisibilityConfig{
			CloudWatchMetricsEnabled: true, SampledRequestsEnabled: true, MetricName: aws.String(metric),
		}
	}

	out, err := client.CreateWebACL(t.Context(), &wafv2sdk.CreateWebACLInput{
		Name: aws.String(name), Scope: wafv2types.ScopeRegional,
		DefaultAction:    &wafv2types.DefaultAction{Allow: &wafv2types.AllowAction{}},
		VisibilityConfig: vis(name),
		Rules: []wafv2types.Rule{{
			Name: aws.String("block-path"), Priority: 0, VisibilityConfig: vis("block-path"),
			Action: &wafv2types.RuleAction{Block: &wafv2types.BlockAction{CustomResponse: &wafv2types.CustomResponse{
				ResponseCode: aws.Int32(wafBlockedStatus),
			}}},
			Statement: &wafv2types.Statement{ByteMatchStatement: &wafv2types.ByteMatchStatement{
				FieldToMatch:         &wafv2types.FieldToMatch{UriPath: &wafv2types.UriPath{}},
				PositionalConstraint: wafv2types.PositionalConstraintContains,
				SearchString:         []byte("/blocked"),
				TextTransformations: []wafv2types.TextTransformation{
					{Priority: 0, Type: wafv2types.TextTransformationTypeNone},
				},
			}},
		}},
	})
	require.NoError(t, err)

	return aws.ToString(out.Summary.ARN)
}

func assertWafSampledBlock(t *testing.T, client *wafv2sdk.Client, aclARN string) {
	t.Helper()

	now := time.Now()

	out, err := client.GetSampledRequests(t.Context(), &wafv2sdk.GetSampledRequestsInput{
		WebAclArn: aws.String(aclARN), RuleMetricName: aws.String("block-path"), Scope: wafv2types.ScopeRegional,
		MaxItems: aws.Int64(10),
		TimeWindow: &wafv2types.TimeWindow{
			StartTime: aws.Time(now.Add(-time.Hour)),
			EndTime:   aws.Time(now.Add(time.Hour)),
		},
	})
	require.NoError(t, err)
	require.NotEmpty(t, out.SampledRequests)
	assert.Equal(t, "BLOCK", aws.ToString(out.SampledRequests[0].Action))
	assert.Contains(t, aws.ToString(out.SampledRequests[0].Request.URI), "/blocked")
}

func TestIntegration_Wafv2_BlocksAPIGatewayStageRequests(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	client := createWafv2Client(t)
	aclARN := createWafBlockPathACL(t, client, "integ-waf-apigw-"+uuid.NewString()[:8])
	apiID, rootID := apigwSetupAPI(t, "waf-enforce-"+uuid.NewString()[:8])

	resp := apigwPost(t, "CreateResource", map[string]any{"restApiId": apiID, "parentId": rootID, "pathPart": "ping"})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	resID := apigwReadJSON(t, resp)["id"].(string)

	steps := []struct {
		body   map[string]any
		action string
	}{
		{action: "PutMethod", body: map[string]any{"httpMethod": "GET", "authorizationType": "NONE"}},
		{action: "PutIntegration", body: map[string]any{"httpMethod": "GET", "type": "MOCK"}},
	}
	for _, step := range steps {
		step.body["restApiId"], step.body["resourceId"] = apiID, resID

		resp = apigwPost(t, step.action, step.body)
		require.Equal(t, http.StatusCreated, resp.StatusCode)
		resp.Body.Close()
	}

	resp = apigwPost(t, "CreateDeployment", map[string]any{"restApiId": apiID, "stageName": "prod"})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	resp.Body.Close()

	_, err := client.AssociateWebACL(t.Context(), &wafv2sdk.AssociateWebACLInput{
		WebACLArn:   aws.String(aclARN),
		ResourceArn: aws.String("arn:aws:apigateway:us-east-1::/restapis/" + apiID + "/stages/prod"),
	})
	require.NoError(t, err)

	allowed := apigwDo(t, "/restapis/"+apiID+"/prod/_user_request_/ping")
	allowed.Body.Close()
	assert.Equal(t, http.StatusOK, allowed.StatusCode)

	blocked := apigwDo(t, "/restapis/"+apiID+"/prod/_user_request_/ping/blocked")
	blocked.Body.Close()
	assert.Equal(t, wafBlockedStatus, blocked.StatusCode)

	assertWafSampledBlock(t, client, aclARN)
}

func TestIntegration_Wafv2_BlocksApplicationLoadBalancerRequests(t *testing.T) {
	t.Parallel()
	dumpContainerLogsOnFailure(t)

	elb := createELBv2Client(t)
	waf := createWafv2Client(t)
	lbName := "it-waf-" + uuid.NewString()[:8]
	subnets, sgID := mustCreateELBv2NetworkPrereqs(t, "10.97", 2)

	lb, err := elb.CreateLoadBalancer(t.Context(), &elbv2sdk.CreateLoadBalancerInput{
		Name: aws.String(lbName), Type: elbv2types.LoadBalancerTypeEnumApplication,
		Subnets: subnets, SecurityGroups: []string{sgID},
	})
	require.NoError(t, err)

	lbARN := aws.ToString(lb.LoadBalancers[0].LoadBalancerArn)

	_, err = elb.CreateListener(t.Context(), &elbv2sdk.CreateListenerInput{
		LoadBalancerArn: aws.String(lbARN), Protocol: elbv2types.ProtocolEnumHttp, Port: aws.Int32(80),
		DefaultActions: []elbv2types.Action{{
			Type: elbv2types.ActionTypeEnumFixedResponse,
			FixedResponseConfig: &elbv2types.FixedResponseActionConfig{
				StatusCode: aws.String(
					"200",
				), ContentType: aws.String("text/plain"), MessageBody: aws.String("hello-alb"),
			},
		}},
	})
	require.NoError(t, err)

	aclARN := createWafBlockPathACL(t, waf, "integ-waf-alb-"+uuid.NewString()[:8])
	_, err = waf.AssociateWebACL(t.Context(), &wafv2sdk.AssociateWebACLInput{
		WebACLArn: aws.String(aclARN), ResourceArn: aws.String(lbARN),
	})
	require.NoError(t, err)

	status := func(path string) (int, string) {
		resp := apigwDo(t, "/_gopherstack/elbv2/"+lbName+path)
		defer resp.Body.Close()

		b, rerr := io.ReadAll(resp.Body)
		require.NoError(t, rerr)

		return resp.StatusCode, string(b)
	}

	code, body := status("/ok")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, "hello-alb", body)

	code, _ = status("/x/blocked")
	assert.Equal(t, wafBlockedStatus, code)

	assertWafSampledBlock(t, waf, aclARN)
}
