package shardlineage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/blackbirdworks/gopherstack/pkgs/shardlineage"
)

func TestReady(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		parents []string
		listed  []string
		done    []string
		want    bool
	}{
		{name: "root", want: true},
		{name: "parent pending", parents: []string{"a"}, listed: []string{"a"}, want: false},
		{name: "parent done", parents: []string{"a"}, listed: []string{"a"}, done: []string{"a"}, want: true},
		{name: "expired parent", parents: []string{"a"}, want: true},
		{
			name:    "merge one pending",
			parents: []string{"a", "b"},
			listed:  []string{"a", "b"},
			done:    []string{"a"},
			want:    false,
		},
		{
			name:    "merge both done",
			parents: []string{"a", "b"},
			listed:  []string{"a", "b"},
			done:    []string{"a", "b"},
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			done := shardlineage.Listed(tt.done)
			got := shardlineage.Ready(tt.parents, shardlineage.Listed(tt.listed), func(id string) bool {
				_, ok := done[id]

				return ok
			})
			assert.Equal(t, tt.want, got)
		})
	}
}
