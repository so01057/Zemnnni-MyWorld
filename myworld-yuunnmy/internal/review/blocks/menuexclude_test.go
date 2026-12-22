package blocks

import (
	"reflect"
	"slices"
	"testing"
)

/* Made-up board lines: nothing real. */
func drinkBoard() *Plan {
	nine, seven, five := 9000, 7000, 5000
	return &Plan{Slots: []Slot{{Kind: KindMenuboard, Files: []string{"05_e.jpg"}, Shape: TypeImage}},
		MenuBoard: []MenuLine{{Name: "지어낸 국수", Price: &nine}, {Name: "지어낸 만두", Price: &seven}, {Name: "지어낸 술", Price: &five}}}
}

/* WithoutMenus takes the named lines out (spaces and case do not count), keeps the plan it was given, and reports the names it did not find. */
func TestWithoutMenusTakesTheNamedLinesOut(t *testing.T) {
	p := drinkBoard()
	out, applied, unknown := p.WithoutMenus([]string{" 지어낸  술 ", "없는 메뉴", "지어낸 술", ""})
	if len(p.MenuBoard) != 3 || len(p.MenuBoardExcluded) != 0 {
		t.Fatalf("the given plan stays: %+v", p)
	}
	if len(out.MenuBoard) != 2 || len(out.MenuBoardExcluded) != 1 || out.MenuBoardExcluded[0].Name != "지어낸 술" ||
		!slices.Equal(applied, []string{"지어낸 술"}) || !slices.Equal(unknown, []string{"없는 메뉴"}) {
		t.Fatalf("out = %+v, applied = %v, unknown = %v", out, applied, unknown)
	}
	again, applied, unknown := out.WithoutMenus([]string{"지어낸 술"})
	if len(again.MenuBoard) != 2 || len(again.MenuBoardExcluded) != 1 || !slices.Equal(applied, []string{"지어낸 술"}) || len(unknown) != 0 {
		t.Fatalf("a line already out counts as applied: %+v, %v, %v", again, applied, unknown)
	}
	if list, ok := out.MenuBoardBlock(); !ok || list.HTML != "<p style=\"text-align:center\">지어낸 국수 9,000원<br>지어낸 만두 7,000원</p>" {
		t.Fatalf("list = %q", list.HTML)
	}
	if none, _, unknown := (*Plan)(nil).WithoutMenus([]string{"지어낸 술"}); none != nil || !slices.Equal(unknown, []string{"지어낸 술"}) {
		t.Fatalf("no plan: %v, %v", none, unknown)
	}
}

/* A copy of the list that still holds a line taken out is a copy: that line goes whole, description too, and the writer's other lines stay. */
func TestACopyLosesTheLinesTakenOut(t *testing.T) {
	out, _, _ := drinkBoard().WithoutMenus([]string{"지어낸 술"})
	list, _ := out.MenuBoardBlock()
	for _, tc := range []struct {
		html string
		rest []string
		gone []string
	}{
		{"<p>지어낸 국수 9,000원<br>지어낸 만두 7,000원<br>지어낸 술 5,000원</p>", nil, []string{"지어낸 술"}},
		{"<p>지어낸 국수 9,000원 - 면이 쫄깃함<br>지어낸 만두 7,000원<br>지어낸 술 5,000원 - 달았어요<br>다음에 또 올게요</p>",
			[]string{"지어낸 국수 면이 쫄깃함", "다음에 또 올게요"}, []string{"지어낸 술"}},
		{list.HTML, nil, nil},
	} {
		rest, gone, copied := splitListCopyGone(Block{Type: TypeText, HTML: tc.html}, list, out.MenuBoard, out.MenuBoardExcluded)
		if !copied || !reflect.DeepEqual(rest, tc.rest) || !reflect.DeepEqual(gone, tc.gone) {
			t.Errorf("%q: copied = %v rest = %q gone = %q", tc.html, copied, rest, gone)
		}
	}
	all, _, _ := out.WithoutMenus([]string{"지어낸 국수", "지어낸 만두"})
	if _, ok := all.MenuBoardBlock(); ok {
		t.Fatal("no line left, no list")
	}
	rest, gone, copied := splitListCopyGone(Block{Type: TypeText, HTML: "<p>지어낸 국수 9,000원<br>지어낸 만두 7,000원<br>지어낸 술 5,000원</p>"},
		Block{}, all.MenuBoard, all.MenuBoardExcluded)
	if !copied || len(rest) != 0 || len(gone) != 3 {
		t.Fatalf("every line taken out: copied = %v rest = %q gone = %q", copied, rest, gone)
	}
}

/* Arrange drops the old list a rewrite kept and puts the shorter one after the menu board, with a note. */
func TestArrangePutsTheShorterListBack(t *testing.T) {
	out, _, _ := drinkBoard().WithoutMenus([]string{"지어낸 술"})
	c := Context{Files: []string{"05_e.jpg"}, Plan: out}
	d := Document{Blocks: []Block{{Type: TypeText, HTML: "<p>메뉴판이 컸어요</p>"}, {Type: TypeImage, File: "05_e.jpg"},
		{Type: TypeText, HTML: "<p>지어낸 국수 9,000원<br>지어낸 만두 7,000원<br>지어낸 술 5,000원</p>"}}}
	got, notes := Arrange(d, c, false)
	list, _ := out.MenuBoardBlock()
	if len(got.Blocks) != 3 || got.Blocks[2].HTML != list.HTML || !slices.Equal(notes, []string{"주인 의견으로 뺀 메뉴(지어낸 술)를 메뉴판 목록 블록에서 뺐습니다."}) {
		t.Fatalf("blocks = %+v, notes = %q", got.Blocks, notes)
	}
}
