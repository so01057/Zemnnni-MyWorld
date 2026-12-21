package blocks

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

/* Made-up photos only: no real shop, dish or picture. */

func manyPhotos(kind, menu string, n int) []Photo {
	var out []Photo
	for i := 1; i <= n; i++ {
		out = append(out, at(fmt.Sprintf("%02d.jpg", i), kind, menu, 4, 0.9, fmt.Sprintf("지어낸 장면 %d", i)))
	}
	return out
}

func sizesAndShapes(p *Plan) string {
	var out []string
	for _, s := range p.Slots {
		out = append(out, fmt.Sprintf("%s%d", map[string]string{TypeImage: "낱", TypeImageGroup: "콜", TypeImageStrip: "슬"}[s.Shape], len(s.Files)))
	}
	return fmt.Sprint(out)
}

func TestBuildPlanSplitsASlotOverTenPhotosInOrder(t *testing.T) {
	cases := []struct {
		n    int
		want string
	}{
		{1, "[낱1]"}, {2, "[콜2]"}, {4, "[슬4]"}, {10, "[슬10]"},
		{11, "[슬10 낱1]"}, {12, "[슬10 콜2]"}, {13, "[슬10 콜3]"}, {14, "[슬10 슬4]"}, {21, "[슬10 슬10 낱1]"},
	}
	for _, tc := range cases {
		p, _ := BuildPlan(manyPhotos(KindInterior, "", tc.n), nil)
		if got := sizesAndShapes(p); got != tc.want {
			t.Fatalf("%d photos = %s, want %s", tc.n, got, tc.want)
		}
		var names []string
		for i := 1; i <= tc.n; i++ {
			names = append(names, fmt.Sprintf("%02d.jpg", i))
		}
		if got := p.Files(); !slices.Equal(got, names) {
			t.Fatalf("%d photos: files in plan order = %v", tc.n, got)
		}
		for _, s := range p.Slots {
			if s.Kind != KindInterior || len(s.Files) > MaxGroupPhotos {
				t.Fatalf("slot = %+v", s)
			}
		}
	}
}

func TestBuildPlanSplitsAMenuBoardOfTwelvePagesAndKeepsItsListAfterTheLastPage(t *testing.T) {
	photos := manyPhotos(KindMenuboard, "", 12)
	photos[0].Seen.MenuRead, photos[0].Seen.MenuItems = true, []MenuLine{{Name: "지어낸 국수", Price: wonp(9000)}}
	p, _ := BuildPlan(photos, planMenus)
	if got := sizesAndShapes(p); got != "[슬10 슬2]" {
		t.Fatalf("board of 12 = %s", got)
	}
	if p.boardSlot() != 1 {
		t.Fatalf("the list follows the last board slot, got %d", p.boardSlot())
	}
	if len(p.MenuBoard) != 1 {
		t.Fatalf("menu board lines = %+v", p.MenuBoard)
	}
	list, ok := p.MenuBoardBlock()
	if !ok {
		t.Fatal("no list block")
	}
	c := Brief{Photos: photos, Menus: planMenus, Plan: p}.Context()
	d := Document{Title: "t", Blocks: []Block{txt("지어낸 글"), p.Slots[0].Block(), p.Slots[1].Block(), list, txt("끝")}}
	got, notes := Arrange(d, c, false)
	if len(notes) != 0 || !reflect.DeepEqual(got.Blocks, d.Blocks) {
		t.Fatalf("notes = %v\nblocks = %+v", notes, got.Blocks)
	}
	if f := finding(Check(got, c, nil), CheckMenuBoardText); !f.Pass {
		t.Fatalf("%+v", f)
	}
}

func TestArrangeKeepsSplitSlotsInPlanOrderAndPutsBackAMissingOne(t *testing.T) {
	photos := manyPhotos(KindInterior, "", 14)
	p, _ := BuildPlan(photos, nil)
	c := Brief{Photos: photos, Plan: p}.Context()
	d := Document{Title: "t", Blocks: []Block{txt("앞"), {Type: TypeImageStrip, Files: slices.Clone(p.Slots[1].Files)}, txt("뒤")}}
	got, notes := Arrange(d, c, false)
	if len(notes) == 0 {
		t.Fatal("a writer's one big block or a missing first slot must be fixed")
	}
	var shown []Block
	for _, b := range got.Blocks {
		if IsPhoto(b.Type) {
			shown = append(shown, b)
		}
	}
	if len(shown) != 2 || !samePhotos(shown[0], p.Slots[0].Block()) || !samePhotos(shown[1], p.Slots[1].Block()) {
		t.Fatalf("blocks = %+v", got.Blocks)
	}
}

/* The zip and the copied text number a photo by where it first shows, reading the blocks from the top: the split slots' order. */
func TestSplitSlotsNumberPhotosLikeTheZip(t *testing.T) {
	photos := manyPhotos(KindInterior, "", 14)
	p, _ := BuildPlan(photos, nil)
	var number []string
	seen := map[string]bool{}
	for _, s := range p.Slots {
		for _, f := range PhotoFiles(s.Block()) {
			if !seen[f] {
				seen[f] = true
				number = append(number, f)
			}
		}
	}
	if len(number) != 14 || !slices.Equal(number, p.Files()) || number[0] != "01.jpg" || number[10] != "11.jpg" {
		t.Fatalf("numbering = %v", number)
	}
}
