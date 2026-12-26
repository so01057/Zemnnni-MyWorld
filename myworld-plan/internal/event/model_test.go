package event

import (
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
)

func TestVirtualID(t *testing.T) {
	id := VirtualID("01jrule00000000000000000000", jtime.Day(2026, 12, 10))
	if id != "01jrule00000000000000000000~2026-12-10" || !IsVirtual(id) || IsVirtual("01jevent000000000000000000") {
		t.Fatalf("id %q", id)
	}
	rule, date, ok := ParseVirtualID(id)
	if !ok || rule != "01jrule00000000000000000000" || !date.Equal(jtime.Day(2026, 12, 10)) {
		t.Fatalf("parsed %q %v %v", rule, date, ok)
	}
	if _, _, ok := ParseVirtualID("rule~tomorrow"); ok {
		t.Fatal("a bad date must not parse")
	}
}

func TestEventIDDropsMalformedParts(t *testing.T) {
	const rule = "01jrule00000000000000000000"
	for _, c := range [][2]string{
		{rule, rule},
		{rule + "~2026-12-10", rule + "~2026-12-10"},
		{"a\x00~2026-12-10", "~2026-12-10"},
		{rule + "~\x00", ""},
		{"\x00", ""},
		{strings.Repeat("0", 27), ""},
		{"", ""},
	} {
		if got := eventID(c[0]); got != c[1] {
			t.Errorf("eventID(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

func TestNormalizeAssignees(t *testing.T) {
	a, b, blank := "a", "b", " "
	if got := normalizeAssignees(nil); got != nil {
		t.Fatalf("nil must stay nil: %v", got)
	}
	got := normalizeAssignees([]*string{&a, &blank, nil, &b, &a})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("got %v", got)
	}
	if got := normalizeAssignees([]*string{}); got == nil || len(got) != 0 {
		t.Fatalf("empty must stay empty, not nil: %v", got)
	}
}
