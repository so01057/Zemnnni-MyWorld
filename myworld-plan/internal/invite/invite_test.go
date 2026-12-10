package invite

import (
	"regexp"
	"testing"
)

/* Ported from InviteCodesTest. */

func TestFormat(t *testing.T) {
	re := regexp.MustCompile(`^[A-HJ-NP-Z2-9]{8}$`)
	for i := 0; i < 200; i++ {
		if c := Random(); !re.MatchString(c) {
			t.Fatalf("code %q", c)
		}
	}
}

func TestUniqueRetriesWhileInUse(t *testing.T) {
	calls := 0
	code, err := Unique(func(string) (bool, error) {
		calls++
		return calls < 3, nil
	})
	if err != nil || calls != 3 || len(code) != Length {
		t.Fatalf("code %q calls %d err %v", code, calls, err)
	}
}
