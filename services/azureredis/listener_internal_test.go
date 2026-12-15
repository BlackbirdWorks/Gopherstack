package azureredis

import (
	"net"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/portalloc/portalloctest"
)

func TestOpenFront_SkipsBusyPort(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		busy bool
	}{
		{name: "one port busy", busy: true},
		{name: "none busy", busy: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			alloc := portalloctest.New(t, 2)

			first, err := alloc.Acquire("probe")
			require.NoError(t, err)

			second, err := alloc.Acquire("probe")
			require.NoError(t, err)

			require.NoError(t, alloc.Release(first))
			require.NoError(t, alloc.Release(second))

			if tc.busy {
				ln, lerr := (&net.ListenConfig{}).Listen(t.Context(), "tcp",
					net.JoinHostPort("127.0.0.1", strconv.Itoa(first)))
				require.NoError(t, lerr)
				t.Cleanup(func() { _ = ln.Close() })
			}

			// Twice, so a round-robin cursor cannot dodge the busy port by luck.
			for range 2 {
				f, oerr := openFront(alloc, "t", "127.0.0.1:1", nil, nil)
				require.NoError(t, oerr)

				if tc.busy {
					assert.Equal(t, second, f.port)
				} else {
					assert.Contains(t, []int{first, second}, f.port)
				}

				f.close()
			}
		})
	}
}
