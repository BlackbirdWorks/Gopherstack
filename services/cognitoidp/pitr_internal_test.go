package cognitoidp

import (
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func nonZeroValue(t *testing.T, typ reflect.Type) reflect.Value {
	t.Helper()

	v := reflect.New(typ).Elem()

	switch {
	case typ == reflect.TypeFor[time.Time]():
		v.Set(reflect.ValueOf(time.Unix(1_700_000_000, 0)))
	case typ.Kind() == reflect.String:
		v.SetString("x")
	case typ.Kind() == reflect.Bool:
		v.SetBool(true)
	case typ.Kind() == reflect.Map && typ.Elem().Kind() == reflect.String:
		v.Set(reflect.MakeMap(typ))
		v.SetMapIndex(reflect.ValueOf("k"), reflect.ValueOf("v"))
	case typ.Kind() == reflect.Slice:
		v.Set(reflect.MakeSlice(typ, 1, 1))

		if typ.Elem().Kind() == reflect.String {
			v.Index(0).SetString("x")
		} else {
			v.Index(0).Field(0).SetString("x")
		}
	default:
		t.Fatalf("unsupported User field type %s: teach userEqual and this test about it", typ)
	}

	return v
}

func TestUserEqualCoversEveryField(t *testing.T) {
	t.Parallel()

	typ := reflect.TypeFor[User]()

	for i := range typ.NumField() {
		t.Run(typ.Field(i).Name, func(t *testing.T) {
			t.Parallel()

			a, b := &User{}, &User{}
			reflect.ValueOf(b).Elem().Field(i).Set(nonZeroValue(t, typ.Field(i).Type))

			assert.False(t, userEqual(a, b), "userEqual ignores field %s", typ.Field(i).Name)
			assert.True(t, userEqual(b, cloneUser(b)))
		})
	}
}

func TestPitrHistoryStaysBounded(t *testing.T) {
	t.Parallel()

	tests := []struct {
		check func(t *testing.T, b *InMemoryBackend, h *poolHistory, now time.Time)
		name  string
		steps int
		step  time.Duration
	}{
		{
			name: "delta cap", steps: pitrMaxDeltasPerPool + 100, step: time.Second,
			check: func(t *testing.T, _ *InMemoryBackend, h *poolHistory, _ time.Time) {
				t.Helper()

				assert.LessOrEqual(t, len(h.Deltas), pitrMaxDeltasPerPool)
				assert.Greater(t, len(h.Deltas), pitrMaxDeltasPerPool-2, "only the overflow is folded")
			},
		},
		{
			name: "retention window", steps: 50, step: 2 * time.Hour,
			check: func(t *testing.T, _ *InMemoryBackend, h *poolHistory, now time.Time) {
				t.Helper()

				horizon := now.Add(-essentialsRecoveryWindow)
				assert.False(t, h.BaseAt.After(horizon), "the base image stays at or before the window start")

				for _, d := range h.Deltas {
					assert.True(t, d.At.After(horizon), "no delta older than the window survives")
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			b := NewInMemoryBackend("000000000000", "us-east-1", "http://localhost:8000")
			clock := time.Now()
			b.SetClock(func() time.Time { return clock })

			pool, err := b.CreateUserPool("p")
			require.NoError(t, err)
			_, err = b.AdminCreateUser(pool.ID, "alice", "", nil)
			require.NoError(t, err)

			for i := range tc.steps {
				clock = clock.Add(tc.step)
				require.NoError(t, b.AdminUpdateUserAttributes(pool.ID, "alice",
					map[string]string{"email": time.Duration(i).String()}))
			}

			b.mu.Lock("test")
			h := b.pitr.histories[pool.ID]
			b.mu.Unlock()

			require.NotNil(t, h)
			tc.check(t, b, h, clock)
		})
	}
}

func TestPitrJournalSkipsUnchangedAndDroppedPools(t *testing.T) {
	t.Parallel()

	b := NewInMemoryBackend("000000000000", "us-east-1", "http://localhost:8000")

	pool, err := b.CreateUserPool("p")
	require.NoError(t, err)
	_, err = b.AdminCreateUser(pool.ID, "alice", "", nil)
	require.NoError(t, err)

	deltas := func() int {
		b.mu.Lock("test")
		defer b.mu.Unlock()

		return len(b.pitr.histories[pool.ID].Deltas)
	}

	before := deltas()

	for range 5 {
		b.SetClock(nil)
		_, err = b.AdminGetUser(pool.ID, "alice")
		require.NoError(t, err)
	}

	assert.Equal(t, before, deltas(), "writes that change no user data add no delta")

	require.NoError(t, b.AdminUpdateUserAttributes(pool.ID, "alice", map[string]string{"email": "a@example.com"}))
	assert.Equal(t, before+1, deltas())

	require.NoError(t, b.DeleteUserPool(pool.ID))

	b.mu.Lock("test")
	_, kept := b.pitr.histories[pool.ID]
	b.mu.Unlock()

	assert.False(t, kept, "history is dropped with the pool")
}
