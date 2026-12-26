package planerr

import (
	"fmt"
	"testing"
)

/*
Ported from PlanErrorCodeMessageTest: every code from PLAN001 to the last code has wording,

	except the two retired with the to-dos and the event status.
*/
func TestEveryCodeHasMessage(t *testing.T) {
	retired := map[int]bool{14: true, 24: true}
	if n := len(Codes()); n != 52 {
		t.Fatalf("codes = %d, want 52", n)
	}
	for i := 1; i <= 54; i++ {
		c := Code(fmt.Sprintf("PLAN%03d", i))
		if retired[i] {
			if _, ok := table[c]; ok {
				t.Fatalf("%s is retired and must stay unused", c)
			}
			continue
		}
		e := New(c)
		if e.Detail == "" || e.Status < 400 {
			t.Fatalf("%s: %+v", c, e)
		}
	}
}

func TestArgumentsFillPlaceholders(t *testing.T) {
	if got := New(PeriodMarkerDuplicated, "2026-12-10", "시작").Detail; got != "이미 2026-12-10에 같은 종류(시작) 기록이 있어요." {
		t.Fatalf("got %q", got)
	}
	if got := New(CycleLengthOutOfRange, 15, 60).Detail; got != "주기 길이는 15~60일 사이로 입력해주세요." {
		t.Fatalf("got %q", got)
	}
}
