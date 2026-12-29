package dayphoto

import "testing"

/* A replace always moves the version up, and replaces from the same version get different ones. */
func TestNextVersion(t *testing.T) {
	const from = 7
	seen := map[int]bool{}
	for range 1000 {
		v := nextVersion(from)
		if v <= from || v > from+maxVersionStep {
			t.Fatalf("next version of %d is %d", from, v)
		}
		seen[v] = true
	}
	if len(seen) < 900 {
		t.Errorf("1000 replaces share %d versions", len(seen))
	}
}
