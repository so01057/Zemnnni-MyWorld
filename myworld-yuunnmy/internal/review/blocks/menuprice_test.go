package blocks

import "testing"

func TestAMenusPriceInWon(t *testing.T) {
	for text, want := range map[string]int64{"12,000원": 12000, "12000": 12000, " 9,000 ": 9000, "1만 2천원": 12000, "1.2만": 12000,
		"소 30,000원 / 대 50,000원": 50000, "시가": 0, "": 0, "0원": 0} {
		if got := (Menu{Name: "지어낸 국수", Price: &text}).Won(); got != want {
			t.Errorf("%q = %d, want %d", text, got, want)
		}
	}
	if (Menu{Name: "지어낸 국수"}).Won() != 0 {
		t.Error("no price is 0")
	}
}
