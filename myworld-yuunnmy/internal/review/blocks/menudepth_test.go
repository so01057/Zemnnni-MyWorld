package blocks

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

/* Made-up photos and words only: no real shop, dish or picture. */

func TestBuildPlanGivesAnOrderedDishsLeadPhotoASlotOfItsOwn(t *testing.T) {
	cases := []struct {
		n    int
		want string
	}{
		{1, "[낱1]"}, {2, "[낱1 낱1]"}, {3, "[낱1 콜2]"}, {4, "[낱1 콜3]"}, {5, "[낱1 슬4]"}, {11, "[낱1 슬10]"}, {12, "[낱1 슬10 낱1]"},
	}
	for _, tc := range cases {
		p, _ := BuildPlan(manyPhotos(KindFood, "지어낸 국수", tc.n), planMenus)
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
			if s.Kind != KindFood || s.Menu != "지어낸 국수" {
				t.Fatalf("slot = %+v", s)
			}
		}
	}
}

func TestBuildPlanLeavesSlotsThatAreNoOrderedDishAsTheyWere(t *testing.T) {
	cases := []struct {
		name   string
		photos []Photo
		want   string
	}{
		{"food of no known dish", manyPhotos(KindFood, "", 3), "[콜3]"},
		{"a dish nobody ordered is food of no known dish", manyPhotos(KindFood, "지어낸 볶음밥", 5), "[슬5]"},
		{"a menu board", manyPhotos(KindMenuboard, "", 3), "[슬3]"},
		{"the store front", manyPhotos(KindExterior, "", 2), "[콜2]"},
		{"the inside", manyPhotos(KindInterior, "", 5), "[슬5]"},
		{"other", manyPhotos(KindOther, "", 3), "[콜3]"},
	}
	for _, tc := range cases {
		p, _ := BuildPlan(tc.photos, planMenus)
		if got := sizesAndShapes(p); got != tc.want {
			t.Fatalf("%s = %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestTheLeadPhotoOfADishIsTheOneTheOwnerTaggedThenTheBest(t *testing.T) {
	tagged := Photo{File: "03.jpg", Menu: "지어낸 만두", Seen: &PhotoInsight{Kind: KindFood, Menu: "지어낸 만두", MenuByOwner: true, Score: 3, Confidence: 0.9, Note: "옆"}}
	p, _ := BuildPlan([]Photo{at("01.jpg", KindFood, "지어낸 만두", 5, 0.9, "위"), at("02.jpg", KindFood, "지어낸 만두", 4, 0.9, "단면"), tagged}, planMenus)
	want := []slotWant{
		{KindFood, "지어낸 만두", TypeImage, []string{"03.jpg"}},
		{KindFood, "지어낸 만두", TypeImageGroup, []string{"01.jpg", "02.jpg"}},
	}
	if got := slotsOf(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("slots = %+v\nwant %+v", got, want)
	}
	p, _ = BuildPlan([]Photo{at("01.jpg", KindFood, "지어낸 만두", 3, 0.9, "위"), at("02.jpg", KindFood, "지어낸 만두", 5, 0.9, "단면")}, planMenus)
	if got := slotsOf(p); got[0].files[0] != "02.jpg" || got[1].files[0] != "01.jpg" {
		t.Fatalf("without a tag the best photo leads: %+v", got)
	}
}

func TestArrangeSplitsADishTheWriterMergedBackIntoItsSlots(t *testing.T) {
	c := planned()
	blocks := good(c)
	merged := append(append(slices.Clone(blocks[:6]), Block{Type: TypeImageGroup, Files: []string{"04.jpg", "05.jpg"}}, txt("지어낸 국수 면은 가늘고 국물은 맑았어요")), blocks[9:]...)
	got, notes := Arrange(Document{Title: "t", Blocks: merged}, c, false)
	want := []string{fmt.Sprintf(FixShape, "3번째 칸(음식 · 지어낸 국수)", "낱장"), fmt.Sprintf(FixShape, "4번째 칸(음식 · 지어낸 국수)", "낱장")}
	if !reflect.DeepEqual(notes, want) {
		t.Fatalf("notes = %q\nwant %q", notes, want)
	}
	if got.Blocks[6].File != "04.jpg" || got.Blocks[7].File != "05.jpg" || got.Blocks[8].HTML != "<p>지어낸 국수 면은 가늘고 국물은 맑았어요</p>" {
		t.Fatalf("blocks = %+v", got.Blocks)
	}
	if f := finding(Check(got, c, nil), CheckPhotoPlanOrder); !f.Pass {
		t.Fatalf("PHOTO_PLAN_ORDER = %+v", f)
	}
	again, notes := Arrange(Document{Title: "t", Blocks: blocks}, c, false)
	if len(notes) != 0 || !reflect.DeepEqual(again.Blocks, blocks) {
		t.Fatalf("a draft that keeps the split stays: %q %+v", notes, again.Blocks)
	}
}

/* long is a made-up paragraph of over MenuDepthChars characters that names no dish. */
var long = strings.Repeat("가지런히 담긴 모양과 고명 색이 또렷했어요. ", 10)

func TestMenuDepthWantsTwoBlocksAndEnoughWordsPerOrderedDish(t *testing.T) {
	c := planned()
	f := finding(Check(Document{Title: "t", Blocks: good(c)}, c, nil), CheckMenuDepth)
	if f.Pass || len(f.Issues) != 2 || f.Name != "시킨 메뉴 설명 2블록 이상" ||
		!strings.HasPrefix(f.Issues[0], `시킨 메뉴 "지어낸 국수" 이야기가 글 블록 2개, `) || !strings.Contains(f.Issues[0], "200자 이상") ||
		!strings.HasPrefix(f.Issues[1], `시킨 메뉴 "지어낸 만두" 이야기가 글 블록 2개, `) {
		t.Fatalf("short words fail, the server's menu list is no one's words: %+v", f)
	}

	deep := good(c)
	deep[7] = txt("지어낸 국수 면은 가늘고 국물은 맑았어요. " + long)
	deep[11] = txt(long)
	fs := Check(Document{Title: "t", Blocks: deep}, c, nil)
	if f := finding(fs, CheckMenuDepth); !f.Pass {
		t.Fatalf("two blocks by the dish's slots, one long, pass; words right after a dish photo count without its name: %+v", f)
	}
	for _, code := range []string{CheckPhotoPlanText, CheckPhotoPlanOrder} {
		if f := finding(fs, code); !f.Pass {
			t.Fatalf("%s = %+v", code, f)
		}
	}
	if len(Blocking(fs)) != 0 {
		t.Fatalf("MENU_DEPTH never blocks: %+v", Blocking(fs))
	}

	noPlan := Context{Menus: planMenus}
	one := Document{Title: "t", Blocks: []Block{txt("지어낸 국수는 " + long), txt("지어낸 만두는 " + long), txt("지어낸 만두 " + long)}}
	f = finding(Check(one, noPlan, nil), CheckMenuDepth)
	if f.Pass || len(f.Issues) != 1 || !strings.HasPrefix(f.Issues[0], `시킨 메뉴 "지어낸 국수" 이야기가 글 블록 1개`) {
		t.Fatalf("without a plan one long block is still one block: %+v", f)
	}
	one.Blocks = append(one.Blocks, Block{Type: TypeHeading, Text: "지어낸 국수"})
	if f = finding(Check(one, noPlan, nil), CheckMenuDepth); f.Pass {
		t.Fatalf("a heading is no block of words about the dish: %+v", f)
	}
	one.Blocks = append(one.Blocks, txt("지어낸 국수 국물은 맑았어요"))
	if f = finding(Check(one, noPlan, nil), CheckMenuDepth); !f.Pass {
		t.Fatalf("two blocks naming each dish pass without a plan: %+v", f)
	}
	if f = finding(Check(Document{Title: "t", Blocks: []Block{txt("가")}}, Context{}, nil), CheckMenuDepth); !f.Pass {
		t.Fatalf("no ordered dish, nothing to check: %+v", f)
	}
}
