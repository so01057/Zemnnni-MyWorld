package gifticon

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

func TestCursorRoundTrip(t *testing.T) {
	expire := jtime.Day(2026, 12, 31)
	usedDt := time.Date(2026, 12, 20, 1, 2, 3, 456789000, time.UTC)
	for name, g := range map[string]Gifticon{
		"with an expiry":    {ID: "a1", UsedYn: UsedNo, ExpireDate: &expire},
		"without an expiry": {ID: "b2", UsedYn: UsedNo},
		"used":              {ID: "c3", UsedYn: UsedYes, ExpireDate: &expire, UsedDt: &usedDt},
	} {
		want := cursorOf(g)
		got, err := ParseCursor(want.String())
		if err != nil || got.ID != g.ID || got.UsedYn != g.UsedYn || !got.UsedDt.Equal(want.UsedDt) || (got.ExpireDate == nil) != (want.ExpireDate == nil) {
			t.Fatalf("%s: got %+v, want %+v, %v", name, got, want, err)
		}
		if got.ExpireDate != nil && !got.ExpireDate.Equal(expire) {
			t.Fatalf("%s: expiry %v", name, got.ExpireDate)
		}
	}
}

func TestListQuery(t *testing.T) {
	encode := func(s string) *string { return platform.Ptr(base64.RawURLEncoding.EncodeToString([]byte(s))) }
	q, err := ParseListQuery(nil, platform.Ptr(""), nil)
	if err != nil || q.Used != UsedNo || q.Limit != DefaultLimit || q.After != nil {
		t.Fatalf("defaults %+v, %v", q, err)
	}
	q, err = ParseListQuery(platform.Ptr(UsedAll), encode("N||a1"), platform.Ptr("120"))
	if err != nil || q.Used != UsedAll || q.Limit != MaxLimit || q.After == nil || q.After.ID != "a1" {
		t.Fatalf("all %+v, %v", q, err)
	}
	for name, bad := range map[string][3]*string{
		"used":                {platform.Ptr("n"), nil, nil},
		"limit too small":     {nil, nil, platform.Ptr("0")},
		"limit too big":       {nil, nil, platform.Ptr("121")},
		"limit not a number":  {nil, nil, platform.Ptr("x")},
		"not base64":          {nil, platform.Ptr("*"), nil},
		"too few parts":       {nil, encode("N|a1"), nil},
		"no id":               {nil, encode("N||"), nil},
		"NUL in the id":       {nil, encode("N||\x00"), nil},
		"bad date":            {nil, encode("N|2026-13-01|a1"), nil},
		"unknown part":        {nil, encode("X||a1"), nil},
		"no time":             {platform.Ptr(UsedYes), encode("Y||a1"), nil},
		"cursor of used ones": {nil, encode("Y|2026-12-20T01:02:03.456789|a1"), nil},
	} {
		if q, err := ParseListQuery(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("%s: accepted as %+v", name, q)
		}
	}
}

func TestCutSaysWhetherMoreFollows(t *testing.T) {
	rows := []Gifticon{{ID: "a1", UsedYn: UsedNo}, {ID: "b2", UsedYn: UsedNo}}
	if got, next := cut(rows, 2); len(got) != 2 || next != nil {
		t.Fatalf("last page %v, %v", got, next)
	}
	got, next := cut(rows, 1)
	if len(got) != 1 || next == nil {
		t.Fatalf("first page %v, %v", got, next)
	}
	if c, err := ParseCursor(*next); err != nil || c.ID != "a1" {
		t.Fatalf("next %+v, %v", c, err)
	}
}

func TestNewDetails(t *testing.T) {
	longest := strings.Repeat("가", MaxTitleLength)
	if d, err := NewDetails(platform.Ptr(" "+longest+" "), nil); err != nil || *d.Title != longest {
		t.Fatalf("longest title: %v", err)
	}
	if _, err := NewDetails(platform.Ptr(longest+"가"), nil); err == nil {
		t.Fatal("a title over the limit was accepted")
	}
	for _, blank := range []*string{nil, platform.Ptr(""), platform.Ptr("  ")} {
		if d, err := NewDetails(blank, nil); err != nil || d.Title != nil {
			t.Fatalf("blank title %v, %v", d.Title, err)
		}
	}
}
