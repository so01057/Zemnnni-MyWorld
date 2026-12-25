package dayphoto

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
)

func TestCursorRoundTrip(t *testing.T) {
	want := Cursor{Date: jtime.Day(2026, 12, 14), CreateDt: time.Date(2026, 12, 15, 3, 4, 5, 678901000, time.UTC), ID: newID()}
	got, err := ParseCursor(want.String())
	if err != nil || !got.Date.Equal(want.Date) || !got.CreateDt.Equal(want.CreateDt) || got.ID != want.ID {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestParseCursorRejectsOtherValues(t *testing.T) {
	for _, raw := range []string{"", "2026-12-14", "2026-13-14|2026-12-15T03:04:05.000000|a", "2026-12-14|어제|a",
		"2026-12-14|2026-12-15T03:04:05.000000|", "2026-12-14|2026-12-15T03:04:05.000000|a\x00", "2026-12-14|2026-12-15T03:04:05.000000|a|b"} {
		if _, err := ParseCursor(base64.RawURLEncoding.EncodeToString([]byte(raw))); code(err) != "COMMON400" {
			t.Errorf("%q: %v", raw, err)
		}
	}
	if _, err := ParseCursor("%%%"); code(err) != "COMMON400" {
		t.Errorf("not base64: %v", err)
	}
}

func TestParseLimit(t *testing.T) {
	if n, err := parseLimit(nil); n != DefaultAlbumLimit || err != nil {
		t.Fatalf("absent = %d, %v", n, err)
	}
	for in, want := range map[string]int{"1": 1, "120": 120, "0": 0, "121": 0, "-1": 0, "x": 0, "": 0} {
		if n, err := parseLimit(&in); n != want || (want == 0) != (code(err) == "COMMON400") {
			t.Errorf("%q = %d, %v", in, n, err)
		}
	}
}

func TestAlbumPageCutsTheExtraRow(t *testing.T) {
	at := time.Date(2026, 12, 14, 1, 2, 3, 0, time.UTC)
	rows := []Photo{}
	for i := range 3 {
		rows = append(rows, Photo{ID: fmt.Sprintf("p%d", i), Date: jtime.Day(2026, 12, 14), CreateDt: at, ImageVersion: 2, CoverYn: "N"})
	}
	page := albumPage(rows, 2)
	if len(page.Photos) != 2 || page.NextCursor == nil {
		t.Fatalf("page %+v", page)
	}
	if c, err := ParseCursor(*page.NextCursor); err != nil || c.ID != "p1" || !c.CreateDt.Equal(at) {
		t.Fatalf("the cursor must be the last photo shown: %+v %v", c, err)
	}
	if last := albumPage(rows, 3); len(last.Photos) != 3 || last.NextCursor != nil {
		t.Fatalf("exactly full last page %+v", last)
	}
	if empty := albumPage(nil, 3); empty.Photos == nil || empty.NextCursor != nil {
		t.Fatalf("empty album %+v", empty)
	}
}

func TestBulkIDs(t *testing.T) {
	if got, err := bulkIDs([]string{"b", "a", "b"}); err != nil || strings.Join(got, ",") != "b,a" {
		t.Fatalf("repeats: %v, %v", got, err)
	}
	many := make([]string, MaxBulkDelete+1)
	for i := range many {
		many[i] = fmt.Sprintf("p%d", i)
	}
	if got, err := bulkIDs(many[:MaxBulkDelete]); err != nil || len(got) != MaxBulkDelete {
		t.Fatalf("the most allowed: %d, %v", len(got), err)
	}
	for _, bad := range [][]string{nil, many, {""}, {"a", "../b"}} {
		if _, err := bulkIDs(bad); code(err) != "COMMON400" {
			t.Errorf("%d ids: %v", len(bad), err)
		}
	}
}

func TestDeletingSeveralPromotesTheOldestLeft(t *testing.T) {
	d := day("a", "a", "b", "c")
	if got := d.CoverAfterDelete("b", "a"); got != "c" {
		t.Fatalf("cover and next oldest deleted: %q, want c", got)
	}
	if got := d.CoverAfterDelete("b", "c"); got != "" {
		t.Fatalf("the cover stays, got %q", got)
	}
	if got := d.CoverAfterDelete("a", "b", "c"); got != "" {
		t.Fatalf("no photo left, got %q", got)
	}
}
