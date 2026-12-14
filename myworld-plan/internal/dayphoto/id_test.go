package dayphoto

import (
	"strings"
	"testing"
)

/* Thousands of IDs fall in the same millisecond; each must still sort after the one before. */
func TestIDsIncreaseWithinAMillisecond(t *testing.T) {
	prev := newID()
	for i := 0; i < 5000; i++ {
		id := newID()
		if id <= prev {
			t.Fatalf("id %d: %s does not sort after %s", i, id, prev)
		}
		if len(id) != 26 || strings.ToLower(id) != id {
			t.Fatalf("not a lowercase ULID: %q", id)
		}
		prev = id
	}
}
