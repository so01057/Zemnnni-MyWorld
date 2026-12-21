package blocks

import (
	"reflect"
	"strings"
	"testing"
)

/* A made-up place: no real store, address or coordinates. */
func place() *Place {
	return &Place{Name: "지어낸 식당", Category: "한식", Address: "지어낸시 지어낸동 1", RoadAddress: "지어낸시 지어낸로 2",
		Mapx: "1270000000", Mapy: "375000000", Link: "https://example.com/shop"}
}

func TestPlaceGoesLastOnceInAWrittenDraft(t *testing.T) {
	d := Document{Title: "t", Blocks: []Block{
		{Type: TypePlace, Name: "모델이 지어낸 곳"},
		{Type: TypeText, HTML: "<p>글</p>"},
		{Type: TypePlace, Name: "또 하나"},
	}}
	c := ctx(true)
	c.Place = place()
	got, notes := Normalize(d, c)
	want := []Block{codeBlock(), {Type: TypeText, HTML: "<p>글</p>"},
		{Type: TypePlace, Name: "지어낸 식당", Address: "지어낸시 지어낸로 2", Link: "https://example.com/shop", Mapx: "1270000000", Mapy: "375000000"}}
	if len(got.Blocks) != len(want) || len(notes) != 0 {
		t.Fatalf("blocks = %+v, notes = %q", got.Blocks, notes)
	}
	for i := range want {
		if !sameBlock(got.Blocks[i], want[i]) {
			t.Fatalf("block %d = %+v, want %+v", i, got.Blocks[i], want[i])
		}
	}
	again, _ := Normalize(got, c)
	if len(again.Blocks) != 3 || again.Blocks[2].Type != TypePlace {
		t.Fatalf("normalizing twice must keep one place: %+v", again.Blocks)
	}
	none, _ := Normalize(d, ctx(false))
	if len(none.Blocks) != 1 || none.Blocks[0].Type != TypeText {
		t.Fatalf("a review without a place has no place block: %+v", none.Blocks)
	}
}

func TestOwnerMayMoveOrDeleteThePlace(t *testing.T) {
	c := ctx(false)
	c.Place, c.Edited = place(), true
	moved := Document{Title: "t", Blocks: []Block{
		{Type: TypeText, HTML: "<p>위</p>"},
		{Type: TypePlace, Name: "손으로 바꾼 이름", Link: "javascript:alert(1)"},
		{Type: TypeText, HTML: "<p>아래</p>"},
		{Type: TypePlace},
	}}
	got, _ := Normalize(moved, c)
	if len(got.Blocks) != 3 || !reflect.DeepEqual(got.Blocks[1], place().Block()) {
		t.Fatalf("the owner's place stays where it is, filled from the review, once: %+v", got.Blocks)
	}
	deleted, _ := Normalize(Document{Title: "t", Blocks: []Block{{Type: TypeText, HTML: "<p>글</p>"}}}, c)
	if len(deleted.Blocks) != 1 {
		t.Fatalf("a deleted place stays deleted: %+v", deleted.Blocks)
	}
	c.Place = nil
	cleared, _ := Normalize(moved, c)
	if len(cleared.Blocks) != 2 {
		t.Fatalf("a review whose place was cleared loses the block: %+v", cleared.Blocks)
	}
	if fs := Check(got, c, nil); !Passed(fs) || Chars(got, c) != 3 {
		t.Fatalf("a place block is neither words nor a problem: %+v", fs)
	}
}

func TestPlaceClean(t *testing.T) {
	p, bad := Place{Name: "  지어낸 식당 ", Mapx: " 1270000000", Mapy: "-375000000"}.Clean()
	if len(bad) != 0 || p.Name != "지어낸 식당" || p.Mapx != "1270000000" {
		t.Fatalf("place = %+v, bad = %q", p, bad)
	}
	for _, c := range [][2]string{{"127.1054328", "37.3595963"}, {"-0.5", "12"}, {"127", "37.12345678901"}} {
		if p, bad := (Place{Name: "a", Mapx: " " + c[0], Mapy: c[1] + " "}).Clean(); len(bad) != 0 || p.Mapx != c[0] || p.Mapy != c[1] {
			t.Errorf("decimal coordinates %q must pass: %+v, %q", c, p, bad)
		}
	}
	for name, x := range map[string]Place{
		"no name":      {},
		"long name":    {Name: strings.Repeat("가", MaxPlaceName+1)},
		"line break":   {Name: "a\nb"},
		"control":      {Name: "a", Address: "x\u0007"},
		"script link":  {Name: "a", Link: "javascript:alert(1)"},
		"bare link":    {Name: "a", Link: "example.com"},
		"word coord":   {Name: "a", Mapx: "east"},
		"plus coord":   {Name: "a", Mapx: "+127.1"},
		"bare dot":     {Name: "a", Mapx: "127."},
		"leading dot":  {Name: "a", Mapy: ".5"},
		"two dots":     {Name: "a", Mapy: "37.5.1"},
		"exponent":     {Name: "a", Mapx: "1e7"},
		"comma":        {Name: "a", Mapx: "127,1"},
		"inner space":  {Name: "a", Mapx: "127 1"},
		"long decimal": {Name: "a", Mapx: "127.123456789012"},
		"long coord":   {Name: "a", Mapy: strings.Repeat("1", MaxPlaceCoord+1)},
		"long address": {Name: "a", RoadAddress: strings.Repeat("가", MaxPlaceAddress+1)},
	} {
		if _, bad := x.Clean(); len(bad) == 0 {
			t.Errorf("%s must be refused", name)
		}
	}
	if w := (Place{Address: "지번"}).Where(); w != "지번" {
		t.Fatalf("where falls back to the lot address: %q", w)
	}
}

func TestMenusMentioned(t *testing.T) {
	price := "9,000원"
	c := Context{Menus: []Menu{{Name: "김치 찌개", Price: &price}, {Name: "Ice Tea"}}}
	d := Document{Title: "t", Blocks: []Block{{Type: TypeText, HTML: "<p>김치찌개가 나왔어요</p>"}, {Type: TypeHeading, Text: "ice tea"}}}
	fs := Check(d, c, nil)
	m := find(fs, CheckMenus)
	if m.Code != CheckMenus || !m.Pass {
		t.Fatalf("spaces and case do not count: %+v", m)
	}
	d.Blocks = d.Blocks[:1]
	fs = Check(d, c, nil)
	if m = find(fs, CheckMenus); m.Pass || len(m.Issues) != 1 || !strings.Contains(m.Issues[0], "Ice Tea") {
		t.Fatalf("an unmentioned dish fails: %+v", m)
	}
	if len(Blocking(fs)) != 0 {
		t.Fatal("an unmentioned dish never blocks a save")
	}
	if fs := Check(d, Context{}, nil); !find(fs, CheckMenus).Pass {
		t.Fatal("a review without menus passes")
	}
}
