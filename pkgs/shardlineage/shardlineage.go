// Package shardlineage gates stream-shard polling so a child shard is read only after every parent finished.
package shardlineage

// Listed returns the set of shard IDs currently reported by the stream.
func Listed(shardIDs []string) map[string]struct{} {
	out := make(map[string]struct{}, len(shardIDs))
	for _, id := range shardIDs {
		out[id] = struct{}{}
	}

	return out
}

// Ready reports whether every listed parent is done; a parent no longer listed has expired and counts as done.
func Ready(parents []string, listed map[string]struct{}, done func(shardID string) bool) bool {
	for _, parent := range parents {
		if _, ok := listed[parent]; ok && !done(parent) {
			return false
		}
	}

	return true
}
