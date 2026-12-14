package portalloc_test

import (
	"net"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/portalloc"
)

func listenLoopback(t *testing.T, port int) (net.Listener, error) {
	t.Helper()

	return (&net.ListenConfig{}).Listen(t.Context(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

// freeBlock returns the start of n consecutive loopback ports that are free right now.
func freeBlock(t *testing.T, n int) int {
	t.Helper()

	for start := 20000; start < 60000; start += 101 {
		var held []net.Listener

		for i := range n {
			ln, err := listenLoopback(t, start+i)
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

func TestAllocator_SkipsBusyPorts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		busy    int
		size    int
		wantErr bool
	}{
		{name: "first busy", busy: 1, size: 3},
		{name: "last free", busy: 2, size: 3},
		{name: "all busy", busy: 3, size: 3, wantErr: true},
	}

	for _, tc := range tests {
		for _, mode := range []string{"acquire", "listen"} {
			t.Run(tc.name+" "+mode, func(t *testing.T) {
				t.Parallel()

				start := freeBlock(t, tc.size)

				for i := range tc.busy {
					ln, err := listenLoopback(t, start+i)
					require.NoError(t, err)
					t.Cleanup(func() { _ = ln.Close() })
				}

				a, err := portalloc.New(start, start+tc.size)
				require.NoError(t, err)

				var port int

				if mode == "acquire" {
					port, err = a.Acquire("t")
				} else {
					var ln net.Listener

					ln, port, err = a.Listen(t.Context(), "t", "127.0.0.1")
					if err == nil {
						defer ln.Close()

						_, bindErr := listenLoopback(t, port)
						require.Error(t, bindErr, "listener still holds the port")
					}
				}

				if tc.wantErr {
					require.ErrorIs(t, err, portalloc.ErrNoPortsAvailable)
					assert.Equal(t, tc.size, a.Available())

					return
				}

				require.NoError(t, err)
				assert.Equal(t, start+tc.busy, port)
				assert.True(t, a.IsAllocated(port))

				if mode == "acquire" {
					ln, bindErr := listenLoopback(t, port)
					require.NoError(t, bindErr, "acquired port is bindable")
					_ = ln.Close()
				}
			})
		}
	}
}

func TestListenFrom_Ephemeral(t *testing.T) {
	t.Parallel()

	ln, port, err := portalloc.ListenFrom(t.Context(), nil, "t", "127.0.0.1")
	require.NoError(t, err)

	defer ln.Close()
	defer portalloc.ReleaseTo(nil, port)

	assert.Positive(t, port)
}
