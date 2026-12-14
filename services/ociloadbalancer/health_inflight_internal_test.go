package ociloadbalancer

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errUnreachable = errors.New("unreachable")

func TestChooseWaitsForInflightProbe(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		b := NewInMemoryBackend()
		entered, release := make(chan struct{}), make(chan struct{})

		b.dp.dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
			close(entered)

			select {
			case <-release:
			case <-ctx.Done():
			}

			return nil, &net.OpError{Op: "dial", Err: errUnreachable}
		}

		bs := &BackendSet{
			Name: "bs", Policy: "ROUND_ROBIN",
			Backends:      []Backend{{Name: "192.0.2.1:80", IPAddress: "192.0.2.1", Port: 80, Weight: 1}},
			HealthChecker: HealthChecker{Protocol: protoTCP, TimeoutInMillis: 1000, IntervalInMillis: 1000},
		}
		lb := &LoadBalancer{ID: "lb", State: stateActive, BackendSets: map[string]*BackendSet{"bs": bs}}
		b.lbs[lb.ID] = lb

		go b.dp.runDueChecks(lb.ID, "bs")

		<-entered

		var status int

		reqDone := make(chan struct{})

		go func() {
			defer close(reqDone)

			b.dp.runDueChecks(lb.ID, "bs")

			_, status = b.dp.choose(lb, bs, netip.Addr{}, nil)
		}()

		synctest.Wait()

		select {
		case <-reqDone:
			require.Fail(t, "request chose a backend while its health probe was still in flight")
		default:
		}

		close(release)
		<-reqDone

		assert.Equal(t, http.StatusServiceUnavailable, status)
	})
}
