package web

import (
	"strings"
	"testing"
)

func TestID(t *testing.T) {
	for _, ok := range []string{strings.Repeat("0", 26), "nope", strings.Repeat("가", 26)} {
		if got := ID(ok); got != ok {
			t.Errorf("ID(%q) = %q", ok, got)
		}
	}
	for _, bad := range []string{"", "\x00", "a\x00", "a\nb", "a\x7f", "\xff", strings.Repeat("0", 27)} {
		if got := ID(bad); got != "" {
			t.Errorf("ID(%q) = %q, want empty", bad, got)
		}
	}
}
