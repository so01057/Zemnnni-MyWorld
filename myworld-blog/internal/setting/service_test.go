package setting

import "testing"

func ptr(n int) *int { return &n }

func TestCheckInt(t *testing.T) {
	x := row{ValueType: TypeInt, MinValue: ptr(1), MaxValue: ptr(60)}
	if v, msg := check(x, " 05 "); msg != "" || v != "5" {
		t.Fatalf("5 should pass as 5, got %q %q", v, msg)
	}
	for _, bad := range []string{"0", "61", "abc", ""} {
		if _, msg := check(x, bad); msg != "1~60 사이 숫자로 써 주세요." {
			t.Fatalf("%q should fail with the range message, got %q", bad, msg)
		}
	}
}

func TestCheckYN(t *testing.T) {
	x := row{ValueType: TypeYN}
	if _, msg := check(x, "N"); msg != "" {
		t.Fatalf("N should pass, got %q", msg)
	}
	if _, msg := check(x, "yes"); msg == "" {
		t.Fatal("yes should fail")
	}
}

func TestRulesFromKeepsDefaultsForBadValues(t *testing.T) {
	r := rulesFrom([]row{
		{Key: KeyCommentEnabled, Value: "N"},
		{Key: KeyCommentPerMinute, Value: "5"},
		{Key: KeyCommentPerDay, Value: "lots"},
	})
	if r.Enabled || r.PerMinute != 5 || r.PerDay != DefaultCommentRules.PerDay || r.HoldLinksOver != 3 {
		t.Fatalf("unexpected rules %+v", r)
	}
}
