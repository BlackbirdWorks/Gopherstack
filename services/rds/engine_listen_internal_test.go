package rds

import (
	"net"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/portalloc/portalloctest"
)

func TestFrontendListenSkipsBusyPort(t *testing.T) {
	t.Parallel()

	tests := []struct {
		start func(*InMemoryBackend, *liveDB) error
		port  func(*liveDB) int
		name  string
		kind  string
	}{
		{
			name:  "forwarder",
			kind:  engineMySQL,
			start: (*InMemoryBackend).startForwarder,
			port: func(lb *liveDB) int {
				if f := lb.fwd.Load(); f != nil {
					return f.port
				}

				return 0
			},
		},
		{
			name:  "proxy",
			kind:  enginePostgres,
			start: (*InMemoryBackend).startProxy,
			port: func(lb *liveDB) int {
				if p := lb.proxy.Load(); p != nil {
					return p.port
				}

				return 0
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			alloc := portalloctest.New(t, 2)

			first, err := alloc.Acquire("probe")
			require.NoError(t, err)

			second, err := alloc.Acquire("probe")
			require.NoError(t, err)

			require.NoError(t, alloc.Release(first))
			require.NoError(t, alloc.Release(second))

			busy, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp",
				net.JoinHostPort("127.0.0.1", strconv.Itoa(first)))
			require.NoError(t, err)
			t.Cleanup(func() { _ = busy.Close() })

			b := NewInMemoryBackend("123456789012", "us-east-1")
			b.EnableEngine(EngineConfig{Ports: alloc})
			t.Cleanup(b.Close)

			// Twice, so a round-robin cursor cannot dodge the busy port by luck.
			for range 2 {
				lb := &liveDB{
					gone: make(chan struct{}), kind: tt.kind, port: 1,
					key: unitInstancePrefix + "x", resourceID: "x",
				}

				require.NoError(t, tt.start(b, lb))
				assert.Equal(t, second, tt.port(lb))

				close(lb.gone)

				if f := lb.fwd.Load(); f != nil {
					f.close()
					f.wg.Wait()
				}

				if p := lb.proxy.Load(); p != nil {
					p.close()
					p.wg.Wait()
				}
			}
		})
	}
}
