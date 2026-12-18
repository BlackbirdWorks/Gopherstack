package portalloc_test

import (
	"net"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/portalloc"
)

func TestAllocator_SkipsBusyPorts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		busy     []int
		wantPort int
		wantErr  bool
	}{
		{name: "first busy", busy: []int{100}, wantPort: 101},
		{name: "last free", busy: []int{100, 101}, wantPort: 102},
		{name: "all busy", busy: []int{100, 101, 102}, wantErr: true},
	}

	for _, tc := range tests {
		for _, mode := range []string{"acquire", "listen"} {
			t.Run(tc.name+" "+mode, func(t *testing.T) {
				t.Parallel()

				a, err := portalloc.New(100, 103, portalloc.WithListen(busyListen(tc.busy...)))
				require.NoError(t, err)

				var port int

				if mode == "acquire" {
					port, err = a.Acquire("t")
				} else {
					port, err = listenPort(t, a)
				}

				if tc.wantErr {
					require.ErrorIs(t, err, portalloc.ErrNoPortsAvailable)
					assert.Equal(t, 3, a.Available())

					return
				}

				require.NoError(t, err)
				assert.Equal(t, tc.wantPort, port)
				assert.True(t, a.IsAllocated(port))
			})
		}
	}
}

func listenPort(t *testing.T, a *portalloc.Allocator) (int, error) {
	t.Helper()

	ln, port, err := a.Listen(t.Context(), "t", "127.0.0.1")
	if err == nil {
		require.NotNil(t, ln)
	}

	return port, err
}

func TestAllocator_RealBusyPort(t *testing.T) {
	t.Parallel()

	held, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = held.Close() })

	port := held.Addr().(*net.TCPAddr).Port

	a, err := portalloc.New(port, port+1)
	require.NoError(t, err)

	_, _, err = a.Listen(t.Context(), "t", "127.0.0.1")
	require.ErrorIs(t, err, portalloc.ErrNoPortsAvailable, strconv.Itoa(port))
}

func TestListenFrom_Ephemeral(t *testing.T) {
	t.Parallel()

	ln, port, err := portalloc.ListenFrom(t.Context(), nil, "t", "127.0.0.1")
	require.NoError(t, err)

	defer ln.Close()
	defer portalloc.ReleaseTo(nil, port)

	assert.Positive(t, port)
}
