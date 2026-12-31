package platform

import (
	"slices"
	"testing"
)

func TestReportUserIDs(t *testing.T) {
	for value, want := range map[string][]string{
		"":                nil,
		" , ,":            nil,
		"a":               {"a"},
		" a , b,,\tc\n, ": {"a", "b", "c"},
	} {
		t.Setenv("REPORT_USER_IDS", value)
		if got := LoadConfig().ReportUserIDs; !slices.Equal(got, want) {
			t.Errorf("%q = %q, want %q", value, got, want)
		}
	}
}
