package azureredis

import (
	"net"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/portalloc"
)

func TestOpenFront_SkipsBusyPort(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		busy int
	}{
		{name: "first port busy", busy: 1},
		{name: "none busy", busy: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			start := freeBlock(t, 4)

			for i := range tc.busy {
				ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp",
					net.JoinHostPort("127.0.0.1", strconv.Itoa(start+i)))
				require.NoError(t, err)
				t.Cleanup(func() { _ = ln.Close() })
			}

			alloc, err := portalloc.New(start, start+4)
			require.NoError(t, err)

			f, err := openFront(alloc, "t", "127.0.0.1:1", nil, nil)
			require.NoError(t, err)
			t.Cleanup(f.close)

			assert.Equal(t, start+tc.busy, f.port)
		})
	}
}

func freeBlock(t *testing.T, n int) int {
	t.Helper()

	for start := 20000; start < 60000; start += 101 {
		var held []net.Listener

		for i := range n {
			ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp",
				net.JoinHostPort("127.0.0.1", strconv.Itoa(start+i)))
			if err != nil {
				break
			}

			held = append(held, ln)
		}

		for _, ln := range held {
			_ = ln.Close()
		}

		if len(held) == n {
			return start
		}
	}

	t.Fatal("no free port block")

	return 0
}
