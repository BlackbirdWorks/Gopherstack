package lambda_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	lambdasdk "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/portalloc/portalloctest"
	"github.com/blackbirdworks/gopherstack/services/lambda"
)

func TestPausedDurableInvokeHoldsOutcome(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		respond    func(t *testing.T, port int, requestID string)
		wantStatus types.ExecutionStatus
	}{
		{
			name: "success",
			respond: func(t *testing.T, port int, requestID string) {
				t.Helper()
				simulateContainerResponse(t, port, requestID, `{"ok":true}`)
			},
			wantStatus: types.ExecutionStatusSucceeded,
		},
		{
			name: "failure",
			respond: func(t *testing.T, port int, requestID string) {
				t.Helper()
				simulateContainerError(t, port, requestID, `{"errorMessage":"boom"}`)
			},
			wantStatus: types.ExecutionStatusFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pa := portalloctest.New(t, 50)
			bk := lambda.NewInMemoryBackend(
				newMockDockerClient(), pa, lambda.DefaultSettings(), "000000000000", "us-east-1",
			)
			closeBackend(t, bk)

			h := lambda.NewHandler(bk)
			h.DefaultRegion = "us-east-1"
			h.AccountID = "000000000000"

			client := newTestLambdaClient(t, h)
			ctx := t.Context()
			fn := "pause-" + tt.name

			_, err := client.CreateFunction(ctx, &lambdasdk.CreateFunctionInput{
				FunctionName:  aws.String(fn),
				PackageType:   types.PackageTypeImage,
				Code:          &types.FunctionCode{ImageUri: aws.String("myimage:latest")},
				Role:          aws.String("arn:aws:iam:::role/r"),
				DurableConfig: &types.DurableConfig{ExecutionTimeout: aws.Int32(3600)},
			})
			require.NoError(t, err)

			_, err = client.PutFunctionEventInvokeConfig(ctx, &lambdasdk.PutFunctionEventInvokeConfigInput{
				FunctionName: aws.String(fn), MaximumRetryAttempts: aws.Int32(0),
			})
			require.NoError(t, err)

			out, err := client.Invoke(ctx, &lambdasdk.InvokeInput{
				FunctionName:         aws.String(fn),
				Qualifier:            aws.String("$LATEST"),
				InvocationType:       types.InvocationTypeEvent,
				DurableExecutionName: aws.String("exec-" + tt.name),
				Payload:              []byte(`{}`),
			})
			require.NoError(t, err)

			arn := out.DurableExecutionArn
			require.NotEmpty(t, aws.ToString(arn))

			state := func() types.ExecutionStatus {
				got, getErr := client.GetDurableExecution(
					ctx,
					&lambdasdk.GetDurableExecutionInput{DurableExecutionArn: arn},
				)
				require.NoError(t, getErr)

				return got.Status
			}

			_, err = client.PauseDurableExecution(ctx, &lambdasdk.PauseDurableExecutionInput{DurableExecutionArn: arn})
			require.NoError(t, err)
			assert.Equal(t, types.ExecutionStatusPausing, state())

			httpClient := newHTTPClient(t, 200*time.Millisecond)

			var (
				port      int
				requestID string
			)

			require.Eventually(t, func() bool {
				for p := range pa.Allocated() {
					req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet,
						fmt.Sprintf("http://127.0.0.1:%d/2018-06-01/runtime/invocation/next", p), nil)
					if reqErr != nil {
						continue
					}

					resp, doErr := httpClient.Do(req)
					if doErr != nil || resp == nil {
						continue
					}

					id := resp.Header.Get("Lambda-Runtime-Aws-Request-Id")
					resp.Body.Close()

					if id != "" {
						port, requestID = p, id

						return true
					}
				}

				return false
			}, 4*time.Second, 50*time.Millisecond, "async invocation was never queued to a runtime")

			tt.respond(t, port, requestID)

			require.Eventually(t, func() bool { return state() == types.ExecutionStatusPaused },
				4*time.Second, 50*time.Millisecond, "execution never reached PAUSED")

			held, err := client.GetDurableExecution(ctx, &lambdasdk.GetDurableExecutionInput{DurableExecutionArn: arn})
			require.NoError(t, err)
			assert.Nil(t, held.EndTimestamp, "a paused execution must not complete")
			assert.Empty(t, aws.ToString(held.Result))

			_, err = client.ResumeDurableExecution(
				ctx,
				&lambdasdk.ResumeDurableExecutionInput{DurableExecutionArn: arn},
			)
			require.NoError(t, err)

			done, err := client.GetDurableExecution(ctx, &lambdasdk.GetDurableExecutionInput{DurableExecutionArn: arn})
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, done.Status)
			assert.NotNil(t, done.EndTimestamp)
		})
	}
}
