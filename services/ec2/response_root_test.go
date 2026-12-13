package ec2_test

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/sdktest"
	"github.com/blackbirdworks/gopherstack/pkgs/testclient"
	"github.com/blackbirdworks/gopherstack/services/ec2"
)

func TestResponseRootIsActionResponse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		query string
	}{
		{"import_key_pair", "Action=ImportKeyPair&KeyName=root-key&PublicKeyMaterial=c3NoLXJzYSBBQUFB"},
		{"describe_identity_id_format", "Action=DescribeIdentityIdFormat&PrincipalArn=arn:aws:iam::000000000000:root"},
		{
			"modify_default_credit_specification",
			"Action=ModifyDefaultCreditSpecification&InstanceFamily=t2&CpuCredits=standard",
		},
		{
			"modify_subnet_attribute",
			"Action=ModifySubnetAttribute&SubnetId=subnet-default&MapPublicIpOnLaunch.Value=true",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			u := sdktest.Serve(t, ec2.NewHandler(ec2.NewInMemoryBackend("000000000000", "us-east-1")))

			vals, err := url.ParseQuery(tt.query + "&Version=2016-11-15")
			require.NoError(t, err)

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, u, strings.NewReader(vals.Encode()))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

			resp, err := testclient.New(t).Do(req)
			require.NoError(t, err)

			defer resp.Body.Close()

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)

			action := vals.Get("Action")

			require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
			assert.Contains(t, string(body), "<"+action+"Response")
			assert.True(t, strings.HasSuffix(strings.TrimSpace(string(body)), "</"+action+"Response>"), string(body))
		})
	}
}
