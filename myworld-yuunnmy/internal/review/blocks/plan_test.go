package blocks

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

/* Made-up photos only: no real shop, dish or picture. */

func at(file, kind, menu string, score int, sure float64, note string) Photo {
	return Photo{File: file, Seen: &PhotoInsight{Kind: kind, Menu: menu, Score: score, Confidence: sure, Note: note}}
}

func wonp(n int) *int { return &n }

var planMenus = []Menu{{Name: "지어낸 국수"}, {Name: "지어낸 만두"}}

type slotWant struct {
	kind, menu, shape string
	files             []string
}

func slotsOf(p *Plan) []slotWant {
	var out []slotWant
	for _, s := range p.Slots {
		out = append(out, slotWant{s.Kind, s.Menu, s.Shape, s.Files})
	}
	return out
}

func unusedOf(p *Plan) map[string]string {
	out := map[string]string{}
	for _, u := range p.Unused {
		out[u.File] = u.Reason
	}
	return out
}

func TestBuildPlanPlacesPicksAndShapes(t *testing.T) {
	board := func(file string, score int, items ...MenuLine) Photo {
		p := at(file, KindMenuboard, "", score, 0.9, "메뉴판 "+file)
		p.Seen.MenuRead, p.Seen.MenuItems = true, items
		return p
	}
	cases := []struct {
		name   string
		photos []Photo
		slots  []slotWant
		unused map[string]string
	}{
		{
			name: "flow order, one slot per dish in the owner's order, best first, shapes by count",
			photos: []Photo{
				at("01.jpg", KindFood, "지어낸 만두", 4, 0.9, "만두 하나"),
				at("02.jpg", KindFood, "지어낸 국수", 3, 0.9, "국수 위"),
				at("03.jpg", KindExterior, "", 4, 0.9, "간판"),
				at("04.jpg", KindFood, "지어낸 국수", 5, 0.9, "국수 옆"),
				at("05.jpg", KindOther, "", 4, 0.8, "물컵"),
				board("06.jpg", 4), board("07.jpg", 3),
				at("08.jpg", KindInterior, "", 4, 0.9, "창가"),
				at("09.jpg", KindFood, "", 4, 0.9, "작은 접시"),
				at("10.jpg", KindFood, "지어낸 국수", 4, 0.9, "국수 면"),
				at("11.jpg", KindFood, "지어낸 국수", 4, 0.95, "국수 국물"),
			},
			slots: []slotWant{
				{KindExterior, "", TypeImage, []string{"03.jpg"}},
				{KindInterior, "", TypeImage, []string{"08.jpg"}},
				{KindMenuboard, "", TypeImageStrip, []string{"06.jpg", "07.jpg"}},
				{KindFood, "지어낸 국수", TypeImage, []string{"04.jpg"}},
				{KindFood, "지어낸 국수", TypeImageGroup, []string{"11.jpg", "10.jpg", "02.jpg"}},
				{KindFood, "지어낸 만두", TypeImage, []string{"01.jpg"}},
				{KindFood, MenuUnknown, TypeImage, []string{"09.jpg"}},
				{KindOther, "", TypeImage, []string{"05.jpg"}},
			},
			unused: map[string]string{},
		},
		{
			name: "under the bar out, but each dish and the menu board keep their best, and IN always stays",
			photos: []Photo{
				at("01.jpg", KindFood, "지어낸 국수", 2, 0.9, "흐림"),
				at("02.jpg", KindFood, "지어낸 국수", 1, 0.9, "더 흐림"),
				at("03.jpg", KindInterior, "", 4, 0.4, "어두움"),
				board("04.jpg", 1),
				{File: "05.jpg", Use: UseIn, Seen: &PhotoInsight{Kind: KindOther, Score: 1, Confidence: 0.1}},
				at("06.jpg", KindExterior, "", 2, 0.9, "간판 반쪽"),
			},
			slots: []slotWant{
				{KindMenuboard, "", TypeImage, []string{"04.jpg"}},
				{KindFood, "지어낸 국수", TypeImage, []string{"01.jpg"}},
				{KindOther, "", TypeImage, []string{"05.jpg"}},
			},
			unused: map[string]string{
				"02.jpg": fmt.Sprintf(ReasonScore, 1, PlanMinScore),
				"03.jpg": fmt.Sprintf(ReasonSure, 0.4, PlanMinConfidence),
				"06.jpg": fmt.Sprintf(ReasonScore, 2, PlanMinScore),
			},
		},
		{
			name: "OUT goes even when best; the same cut next to another keeps the better; a kind the owner set is sure",
			photos: []Photo{
				{File: "01.jpg", Use: UseOut, Seen: &PhotoInsight{Kind: KindFood, Menu: "지어낸 국수", Score: 5, Confidence: 1}},
				at("02.jpg", KindFood, "지어낸 국수", 3, 0.9, "국수 위에서"),
				at("03.jpg", KindFood, "지어낸 국수", 4, 0.9, "국수  위에서"),
				at("04.jpg", KindFood, "지어낸 국수", 4, 0.9, "국수 옆"),
				{File: "05.jpg", Seen: &PhotoInsight{Kind: KindInterior, KindByOwner: true, Score: 3, Confidence: 0.2}},
			},
			slots: []slotWant{
				{KindInterior, "", TypeImage, []string{"05.jpg"}},
				{KindFood, "지어낸 국수", TypeImage, []string{"03.jpg"}},
				{KindFood, "지어낸 국수", TypeImage, []string{"04.jpg"}},
			},
			unused: map[string]string{"01.jpg": ReasonOut, "02.jpg": fmt.Sprintf(ReasonSame, "03.jpg")},
		},
		{
			name: "the photo the owner tagged with the dish comes first in its slot and is kept over better ones",
			photos: []Photo{
				at("01.jpg", KindFood, "지어낸 만두", 5, 0.9, "만두 위"),
				{File: "02.jpg", Menu: "지어낸 만두", Seen: &PhotoInsight{Kind: KindFood, KindByOwner: true, Menu: "지어낸 만두", MenuByOwner: true, Score: 2, Confidence: 0.3}},
			},
			slots:  []slotWant{{KindFood, "지어낸 만두", TypeImage, []string{"02.jpg"}}, {KindFood, "지어낸 만두", TypeImage, []string{"01.jpg"}}},
			unused: map[string]string{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, note := BuildPlan(c.photos, planMenus)
			if p == nil {
				t.Fatalf("no plan: %s", note)
			}
			if got := slotsOf(p); !reflect.DeepEqual(got, c.slots) {
				t.Fatalf("slots = %+v\nwant %+v", got, c.slots)
			}
			if got := unusedOf(p); !reflect.DeepEqual(got, c.unused) {
				t.Fatalf("unused = %+v\nwant %+v", got, c.unused)
			}
		})
	}
}

func TestBuildPlanKeepsFortyBestAndSendsTheBestAsImages(t *testing.T) {
	var photos []Photo
	for i := range 45 {
		score := 3 + i%3
		photos = append(photos, at(fmt.Sprintf("%02d.jpg", i+1), KindFood, "지어낸 국수", score, 0.9, fmt.Sprintf("컷 %d", i)))
	}
	photos = append(photos, Photo{File: "46.jpg", Use: UseIn, Seen: &PhotoInsight{Kind: KindOther, Score: 1, Confidence: 0.1}})
	p, _ := BuildPlan(photos, planMenus)
	if n := len(p.Files()); n != PlanMaxPhotos {
		t.Fatalf("used = %d, want %d", n, PlanMaxPhotos)
	}
	dropped := 0
	for _, u := range p.Unused {
		if u.Reason != fmt.Sprintf(ReasonTooMany, PlanMaxPhotos) || u.Score != 3 {
			t.Fatalf("unused = %+v", u)
		}
		dropped++
	}
	if dropped != 6 || !strings.Contains(strings.Join(p.Files(), ","), "46.jpg") {
		t.Fatalf("dropped %d, files %v", dropped, p.Files())
	}
	img := p.ImageFiles(20)
	if len(img) != 20 || img[0] != "03.jpg" || img[1] != "06.jpg" {
		t.Fatalf("images = %v", img)
	}
	if got := sizesAndShapes(p); got != "[낱1 슬10 슬10 슬10 슬8 낱1]" {
		t.Fatalf("slots = %s", got)
	}
}

func TestBuildPlanFallsBackWithoutAnalysis(t *testing.T) {
	photos := []Photo{at("01.jpg", KindFood, "지어낸 국수", 4, 0.9, "국수"), {File: "02.jpg"}, {File: "03.jpg", Use: UseOut}}
	if p, note := BuildPlan(photos, planMenus); p != nil || note != fmt.Sprintf(PlanNoAnalysis, 1) {
		t.Fatalf("plan = %+v, note = %q", p, note)
	}
	if p, note := BuildPlan([]Photo{{File: "01.jpg", Use: UseOut}}, planMenus); p != nil || note != PlanNoPhotos {
		t.Fatalf("plan = %+v, note = %q", p, note)
	}
}

func TestMenuBoardListMergesPagesInOrder(t *testing.T) {
	page := func(file string, score int, read bool, items ...MenuLine) Photo {
		p := at(file, KindMenuboard, "", score, 0.9, file)
		p.Seen.MenuRead, p.Seen.MenuItems = read, items
		return p
	}
	p, _ := BuildPlan([]Photo{
		page("01.jpg", 5, true, MenuLine{Name: "지어낸 국수", Price: wonp(9000)}, MenuLine{Name: "**지어낸 만두**", Price: wonp(12000)}),
		page("02.jpg", 4, true, MenuLine{Name: "지어낸  국수", Price: wonp(9500)}, MenuLine{Name: "지어낸 볶음 <특>"}, MenuLine{Name: "- 지어낸 차", Price: wonp(1500000)}),
	}, planMenus)
	b, ok := p.MenuBoardBlock()
	want := "<p style=\"text-align:center\">지어낸 국수 9,000원<br>지어낸 만두 12,000원<br>지어낸 볶음 &lt;특&gt;<br>지어낸 차 1,500,000원</p>"
	if !ok || b.Type != TypeText || b.HTML != want {
		t.Fatalf("block = %+v, %v\nwant %s", b, ok, want)
	}
	if again, _ := Normalize(Document{Title: "t", Blocks: []Block{b}}, Context{}); again.Blocks[0].HTML != b.HTML {
		t.Fatalf("the list must stay word for word through Normalize: %q", again.Blocks[0].HTML)
	}
	unread, _ := BuildPlan([]Photo{page("01.jpg", 4, false)}, planMenus)
	empty, _ := BuildPlan([]Photo{page("01.jpg", 4, true)}, planMenus)
	if _, ok := unread.MenuBoardBlock(); ok || unread.MenuBoardNote != MenuBoardUnread || empty.MenuBoardNote != MenuBoardEmpty {
		t.Fatalf("notes = %q / %q", unread.MenuBoardNote, empty.MenuBoardNote)
	}
}

/* planned is a made-up review with a plan of five slots: 외관, 메뉴판 (two pages), 지어낸 국수 (two photos, so two slots), 지어낸 만두. */
func planned() Context {
	photos := []Photo{
		at("01.jpg", KindExterior, "", 4, 0.9, "간판"),
		at("02.jpg", KindMenuboard, "", 4, 0.9, "메뉴판 앞"),
		at("03.jpg", KindMenuboard, "", 3, 0.9, "메뉴판 뒤"),
		at("04.jpg", KindFood, "지어낸 국수", 5, 0.9, "국수 위"),
		at("05.jpg", KindFood, "지어낸 국수", 4, 0.9, "국수 옆"),
		at("06.jpg", KindFood, "지어낸 만두", 4, 0.9, "만두"),
		at("07.jpg", KindOther, "", 1, 0.9, "흐린 컷"),
	}
	photos[1].Seen.MenuRead, photos[1].Seen.MenuItems = true, []MenuLine{{Name: "지어낸 국수", Price: wonp(9000)}, {Name: "지어낸 만두", Price: wonp(7000)}}
	p, _ := BuildPlan(photos, planMenus)
	b := Brief{Photos: photos, Menus: []Menu{{Name: "지어낸 국수", Price: strp("9,000원")}, {Name: "지어낸 만두"}}, Plan: p}
	return b.Context()
}

func strp(s string) *string { return &s }

func txt(s string) Block { return Block{Type: TypeText, HTML: "<p>" + s + "</p>"} }

/* good is a draft that keeps planned()'s plan, with words fit to each slot. */
func good(c Context) []Block {
	list, _ := c.Plan.MenuBoardBlock()
	return []Block{
		txt("가게 앞 간판이 크고 밝았어요"), {Type: TypeImage, File: "01.jpg"},
		txt("메뉴판은 두 장이었어요"), {Type: TypeImageStrip, Files: []string{"02.jpg", "03.jpg"}}, list,
		txt("지어낸 국수는 맑은 국물에 가는 면이었어요"), {Type: TypeImage, File: "04.jpg"}, txt("지어낸 국수 면은 가늘고 국물은 맑았어요"), {Type: TypeImage, File: "05.jpg"},
		txt("지어낸 만두는 주름이 촘촘했어요"), {Type: TypeImage, File: "06.jpg"}, txt("다음에 또 오고 싶어요"),
	}
}

func finding(fs []Finding, code string) Finding {
	for _, f := range fs {
		if f.Code == code {
			return f
		}
	}
	return Finding{Code: "missing " + code}
}

func TestArrangeLeavesADraftThatKeepsThePlan(t *testing.T) {
	c := planned()
	d := Document{Title: "t", Blocks: good(c)}
	got, notes := Arrange(d, c, false)
	if len(notes) != 0 || !reflect.DeepEqual(got.Blocks, d.Blocks) {
		t.Fatalf("notes = %v\nblocks = %+v", notes, got.Blocks)
	}
	fs := Check(got, c, nil)
	for _, code := range []string{CheckPhotoPlanOrder, CheckPhotoPlanText, CheckMenuBoardText, CheckAllPhotos, CheckPhotoText, CheckPriceSource, CheckImageFiles} {
		if f := finding(fs, code); !f.Pass {
			t.Fatalf("%s = %+v", code, f)
		}
	}
	if f := finding(fs, CheckPhotoMenuTag); f.Code != "missing "+CheckPhotoMenuTag {
		t.Fatalf("PHOTO_PLAN_TEXT replaces PHOTO_MENU_TAG while the plan holds: %+v", f)
	}
}

func TestArrangePutsThePhotosBackInThePlan(t *testing.T) {
	c := planned()
	want, _ := Arrange(Document{Title: "t", Blocks: good(c)}, c, false)
	cases := []struct {
		name   string
		blocks []Block
		first  bool
		notes  []string
		check  func(t *testing.T, got []Block)
	}{
		{
			name: "slots out of order go back in plan order where the photos stood; the first draft's list is the server's",
			blocks: []Block{
				txt("지어낸 만두는 주름이 촘촘했어요"), {Type: TypeImage, File: "06.jpg"},
				txt("가게 앞 간판이 크고 밝았어요"), {Type: TypeImage, File: "01.jpg"},
				txt("메뉴판은 두 장이었어요"), {Type: TypeImageStrip, Files: []string{"02.jpg", "03.jpg"}},
				txt("지어낸 국수는 맑은 국물에 가는 면이었어요"), {Type: TypeImage, File: "04.jpg"}, txt("지어낸 국수 면은 가늘고 국물은 맑았어요"), {Type: TypeImage, File: "05.jpg"},
			},
			first: true,
			notes: []string{fmt.Sprintf(FixOrder, "5→1→2→3→4")},
			check: func(t *testing.T, got []Block) {
				if got[0].HTML != "<p>지어낸 만두는 주름이 촘촘했어요</p>" || got[1].File != "01.jpg" || got[3].Type != TypeImageStrip ||
					got[4].HTML != want.Blocks[4].HTML || got[6].File != "04.jpg" || got[8].File != "05.jpg" || got[10].File != "06.jpg" {
					t.Fatalf("blocks = %+v", got)
				}
			},
		},
		{
			name: "a dish's slots swapped, a photo not picked and a missing slot",
			blocks: []Block{
				txt("가게 앞 간판이 크고 밝았어요"), {Type: TypeImage, File: "01.jpg"}, {Type: TypeImage, File: "07.jpg"},
				txt("메뉴판은 두 장이었어요"), {Type: TypeImageStrip, Files: []string{"02.jpg", "03.jpg"}}, want.Blocks[4],
				txt("지어낸 국수는 맑은 국물이었어요"), {Type: TypeImage, File: "05.jpg"}, txt("면이 가늘었어요"), {Type: TypeImage, File: "04.jpg"},
				txt("끝"), {Type: TypePlace},
			},
			notes: []string{fmt.Sprintf(FixOrder, "1→2→4→3"), fmt.Sprintf(FixMissing, "5번째 칸(음식 · 지어낸 만두)"), fmt.Sprintf(FixUnused, "07.jpg")},
			check: func(t *testing.T, got []Block) {
				var photos []string
				for _, b := range got {
					if IsPhoto(b.Type) {
						photos = append(photos, b.Type+":"+strings.Join(PhotoFiles(b), "+"))
					}
				}
				if strings.Join(photos, " ") != "image:01.jpg imageStrip:02.jpg+03.jpg image:04.jpg image:05.jpg image:06.jpg" {
					t.Fatalf("photos = %v", photos)
				}
			},
		},
		{
			name:   "a list the writer changed goes back word for word right after the menu board",
			blocks: append(append([]Block{}, want.Blocks[:4]...), append([]Block{txt("지어낸 국수 9,000원<br>지어낸 만두 6,000원")}, want.Blocks[5:]...)...),
			notes:  []string{FixBoardText},
			check: func(t *testing.T, got []Block) {
				if !reflect.DeepEqual(got, want.Blocks) {
					t.Fatalf("blocks = %+v", got)
				}
			},
		},
		{
			name:   "a fix that dropped the list gets it back and says so",
			blocks: append(append([]Block{}, want.Blocks[:4]...), want.Blocks[5:]...),
			notes:  []string{FixBoardGone},
		},
		{
			name:   "a list moved away from the menu board goes back after it",
			blocks: append(append(append([]Block{}, want.Blocks[:4]...), want.Blocks[5:]...), want.Blocks[4]),
			notes:  []string{FixBoardMove},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, notes := Arrange(Document{Title: "t", Blocks: tc.blocks}, c, tc.first)
			if !reflect.DeepEqual(notes, tc.notes) {
				t.Fatalf("notes = %q\nwant %q", notes, tc.notes)
			}
			if tc.check != nil {
				tc.check(t, got.Blocks)
			}
			fs := Check(got, c, nil)
			for _, code := range []string{CheckPhotoPlanOrder, CheckMenuBoardText, CheckAllPhotos, CheckImageFiles} {
				if f := finding(fs, code); !f.Pass {
					t.Fatalf("%s = %+v", code, f)
				}
			}
		})
	}
}

func TestArrangeKeepsStrangeFilesForImageFilesAndLeavesTheOwnersDraft(t *testing.T) {
	c := planned()
	blocks := append(good(c), Block{Type: TypeImage, File: "99_none.jpg"})
	got, _ := Arrange(Document{Title: "t", Blocks: blocks}, c, false)
	if f := finding(Check(got, c, nil), CheckImageFiles); f.Pass {
		t.Fatalf("a photo that is not the review's must stay for IMAGE_FILES: %+v", got.Blocks)
	}
	owner := c
	owner.Edited = true
	mine := []Block{txt("제가 고른 순서예요"), {Type: TypeImage, File: "07.jpg"}, txt("그리고 만두"), {Type: TypeImage, File: "06.jpg"}}
	got, notes := Arrange(Document{Title: "t", Blocks: mine}, owner, false)
	if notes != nil || !reflect.DeepEqual(got.Blocks, mine) {
		t.Fatalf("the owner's draft is left as it is: %v %+v", notes, got.Blocks)
	}
	fs := Check(got, owner, nil)
	if f := finding(fs, CheckImageFiles); !f.Pass {
		t.Fatalf("the owner may use a photo the plan left out: %+v", f)
	}
	if f := finding(fs, CheckAllPhotos); f.Pass || f.Name != "고른 사진을 모두 씀" || strings.Contains(strings.Join(f.Issues, " "), "07.jpg") {
		t.Fatalf("ALL_PHOTOS_USED counts the picked photos only: %+v", f)
	}
	if f := finding(fs, CheckPhotoMenuTag); f.Code != CheckPhotoMenuTag {
		t.Fatalf("an owner's draft keeps PHOTO_MENU_TAG: %+v", fs)
	}
}

func TestPhotoPlanTextHoldsEachSlotToItsWords(t *testing.T) {
	c := planned()
	cases := []struct {
		name  string
		at    int
		words Block
		want  string
	}{
		{"the dish slot's words name another dish", 5, txt("지어낸 만두가 먼저 나왔어요"), "3번째 칸(음식 · 지어낸 국수) 사진 곁의 글이 다른 메뉴(지어낸 만두)를 말합니다"},
		{"the dish slot's words name two dishes", 5, txt("지어낸 국수와 지어낸 만두를 시켰어요"), `"지어낸 국수" 말고 다른 메뉴(지어낸 만두)도 말합니다`},
		{"the dish slot's words name no dish", 5, txt("국물이 맑았어요"), "3번째 칸(음식 · 지어낸 국수) 사진 곁의 글이 그 메뉴를 말하지 않습니다"},
		{"words by the store front name a dish", 0, txt("지어낸 국수 맛집이에요"), "1번째 칸(외관) 사진 곁의 글이 메뉴(지어낸 국수, 지어낸 만두)를 소개합니다"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			blocks := good(c)
			blocks[tc.at] = tc.words
			if tc.at == 0 {
				blocks[2] = txt("메뉴판에서 지어낸 만두를 골랐어요")
			}
			if tc.at == 5 {
				blocks[7] = txt("면은 가늘었어요")
				blocks[9] = txt("다음은 주름이 촘촘한 지어낸 만두예요")
			}
			f := finding(Check(Document{Title: "t", Blocks: blocks}, c, nil), CheckPhotoPlanText)
			if f.Pass || !strings.Contains(strings.Join(f.Issues, "\n"), tc.want) {
				t.Fatalf("PHOTO_PLAN_TEXT = %+v", f)
			}
		})
	}
}

func TestPlanChecksLeaveDishesToTheirSlotsAndAllowTheBoardsPrices(t *testing.T) {
	c := planned()
	blocks := good(c)
	blocks[9] = txt("주름이 촘촘했어요")
	fs := Check(Document{Title: "t", Blocks: blocks}, c, nil)
	if f := finding(fs, CheckMenus); !f.Pass {
		t.Fatalf("a dish with a slot is PHOTO_PLAN_TEXT's, not MENUS_MENTIONED's: %+v", f)
	}
	if f := finding(fs, CheckPhotoPlanText); f.Pass {
		t.Fatalf("PHOTO_PLAN_TEXT = %+v", f)
	}
	blocks = good(c)
	blocks[9] = txt("지어낸 만두는 7,000원이었고 지어낸 국수는 9000원이에요. 옆 가게는 8,000원")
	f := finding(Check(Document{Title: "t", Blocks: blocks}, c, nil), CheckPriceSource)
	if f.Pass || len(f.Issues) != 1 || !strings.Contains(f.Issues[0], `"8,000원"`) || f.Name != "가격은 시킨 메뉴·메뉴판 목록 가격만" {
		t.Fatalf("PRICE_SOURCE = %+v", f)
	}
	noPlan := c
	noPlan.Plan = nil
	if f := finding(Check(Document{Title: "t", Blocks: blocks}, noPlan, nil), CheckPriceSource); f.Pass || len(f.Issues) != 3 {
		t.Fatalf("without the board's list 7,000원 is no source: %+v", f)
	}
}

func TestPhotoTextReadsACollageAsOnePhoto(t *testing.T) {
	d := Document{Title: "t", Blocks: []Block{txt("두 접시가 나란히 나왔어요"), {Type: TypeImageGroup, Files: []string{"a.jpg", "b.jpg"}},
		{Type: TypeImageStrip, Files: []string{"c.jpg", "d.jpg", "e.jpg", "f.jpg"}}, {Type: TypeImage, File: "g.jpg"}, txt("끝까지 맛있게 먹었어요 정말로 모두 다 좋았어요")}}
	f := photoText(d, Context{})
	if f.Pass || len(f.Issues) != 1 || !strings.Contains(f.Issues[0], "2번째 사진(3번 블록, c.jpg, d.jpg, e.jpg, f.jpg)") {
		t.Fatalf("PHOTO_TEXT = %+v", f)
	}
	n, _ := Normalize(Document{Title: "t", Blocks: []Block{{Type: TypeImageGroup, Files: []string{" a.jpg ", ""}, File: "b.jpg"}, {Type: TypeImageStrip}}}, Context{})
	if len(n.Blocks) != 1 || !reflect.DeepEqual(n.Blocks[0].Files, []string{"a.jpg", "b.jpg"}) {
		t.Fatalf("normalized = %+v", n.Blocks)
	}
}

func TestWon(t *testing.T) {
	for n, want := range map[int]string{0: "0원", 900: "900원", 9000: "9,000원", 12000: "12,000원", 1234567: "1,234,567원"} {
		if got := Won(n); got != want {
			t.Fatalf("Won(%d) = %q", n, got)
		}
	}
}

func TestArrangeKeepsTheWritersLinesThatStartWithADishOfAOneLineMenuBoard(t *testing.T) {
	c := planned()
	c.Plan.MenuBoard = c.Plan.MenuBoard[:1]
	list, _ := c.Plan.MenuBoardBlock()
	if list.HTML != "<p style=\"text-align:center\">지어낸 국수 9,000원</p>" {
		t.Fatalf("list = %q", list.HTML)
	}
	noodles := txt("지어낸 국수는 사진처럼 맑은 국물에 가는 면이었어요")
	cases := map[string][]Block{
		"right before the dish slot": {
			txt("가게 앞 간판이 크고 밝았어요"), {Type: TypeImage, File: "01.jpg"},
			txt("메뉴판은 두 장이었어요"), {Type: TypeImageStrip, Files: []string{"02.jpg", "03.jpg"}}, list,
			noodles, {Type: TypeImage, File: "04.jpg"}, txt("지어낸 국수 면은 가늘고 국물은 맑았어요"), {Type: TypeImage, File: "05.jpg"},
			txt("지어낸 만두는 주름이 촘촘했어요"), {Type: TypeImage, File: "06.jpg"}, txt("다음에 또 오고 싶어요"),
		},
		"right after the list": {
			txt("가게 앞 간판이 크고 밝았어요"), {Type: TypeImage, File: "01.jpg"},
			txt("메뉴판은 두 장이었어요"), {Type: TypeImageStrip, Files: []string{"02.jpg", "03.jpg"}}, list,
			noodles, {Type: TypeImage, File: "04.jpg"}, txt("지어낸 국수 면은 가늘고 국물은 맑았어요"), {Type: TypeImage, File: "05.jpg"},
			txt("지어낸 만두는 주름이 촘촘했어요"), {Type: TypeImage, File: "06.jpg"}, txt("지어낸 국수 또 먹으러 올게요"),
		},
	}
	for name, blocks := range cases {
		t.Run(name, func(t *testing.T) {
			got, notes := Arrange(Document{Title: "t", Blocks: blocks}, c, false)
			if len(notes) != 0 || !reflect.DeepEqual(got.Blocks, blocks) {
				t.Fatalf("notes = %q\nblocks = %+v", notes, got.Blocks)
			}
			fs := Check(got, c, nil)
			for _, code := range []string{CheckPhotoPlanText, CheckPhotoPlanOrder, CheckMenuBoardText} {
				if f := finding(fs, code); !f.Pass {
					t.Fatalf("%s = %+v", code, f)
				}
			}
		})
	}
	changed := append(append([]Block{}, cases["right before the dish slot"][:4]...), append([]Block{txt("- 지어낸 국수: 9000원")}, cases["right before the dish slot"][5:]...)...)
	got, notes := Arrange(Document{Title: "t", Blocks: changed}, c, false)
	if !reflect.DeepEqual(notes, []string{FixBoardText}) || !reflect.DeepEqual(got.Blocks, cases["right before the dish slot"]) {
		t.Fatalf("a one-line list the writer changed: notes = %q\nblocks = %+v", notes, got.Blocks)
	}
}

func TestArrangeRestoresAListCopyOfATwoLineMenuBoard(t *testing.T) {
	c := planned()
	list, _ := c.Plan.MenuBoardBlock()
	if list.HTML != "<p style=\"text-align:center\">지어낸 국수 9,000원<br>지어낸 만두 7,000원</p>" {
		t.Fatalf("list = %q", list.HTML)
	}
	want := []Block{
		txt("가게 앞 간판이 크고 밝았어요"), {Type: TypeImage, File: "01.jpg"},
		txt("메뉴판은 두 장이었어요"), {Type: TypeImageStrip, Files: []string{"02.jpg", "03.jpg"}}, list,
		txt("지어낸 국수는 사진처럼 맑은 국물에 가는 면이었어요"), {Type: TypeImage, File: "04.jpg"}, txt("지어낸 국수 면은 가늘고 국물은 맑았어요"), {Type: TypeImage, File: "05.jpg"},
		txt("지어낸 만두는 주름이 촘촘했어요"), {Type: TypeImage, File: "06.jpg"}, txt("다음에 또 오고 싶어요"),
	}
	for _, copied := range []string{
		"지어낸 국수 9,000 원!<br>지어낸 만두 7,000원",
		"지어낸 국수 9,000원!<br>지어낸 만두 7,000원!",
		"지어낸 국수 9,000원 (추천)<br>지어낸 만두 7,000원 (추천)",
		"지어낸 국수 9,000원<br>지어낸 만두 6,000원",
		"- 지어낸 국수: 9000원<br>- 지어낸 만두: 7000원",
	} {
		t.Run(copied, func(t *testing.T) {
			blocks := append([]Block{}, want...)
			blocks[4] = txt(copied)
			got, notes := Arrange(Document{Title: "t", Blocks: blocks}, c, false)
			if !reflect.DeepEqual(notes, []string{FixBoardText}) || !reflect.DeepEqual(got.Blocks, want) {
				t.Fatalf("notes = %q\nblocks = %+v", notes, got.Blocks)
			}
		})
	}
}

func TestArrangeKeepsTheWritersShortSentencesAfterAPrice(t *testing.T) {
	for _, lines := range []int{1, 2} {
		c := planned()
		c.Plan.MenuBoard = c.Plan.MenuBoard[:lines]
		list, _ := c.Plan.MenuBoardBlock()
		for _, said := range []string{
			"지어낸 국수 9,000원이라니!",
			"지어낸 국수 9,000원이었는데",
			"지어낸 국수 9,000원 최고였음",
			"지어낸 국수 9,000원 좋아요 ㅎㅎ",
		} {
			t.Run(fmt.Sprintf("%d line board/%s", lines, said), func(t *testing.T) {
				blocks := []Block{
					txt("가게 앞 간판이 크고 밝았어요"), {Type: TypeImage, File: "01.jpg"},
					txt("메뉴판은 두 장이었어요"), {Type: TypeImageStrip, Files: []string{"02.jpg", "03.jpg"}}, list,
					txt("지어낸 국수는 사진처럼 맑은 국물에 가는 면이었어요"), {Type: TypeImage, File: "04.jpg"}, txt("지어낸 국수 면은 가늘고 국물은 맑았어요"), {Type: TypeImage, File: "05.jpg"},
					txt(said),
					txt("지어낸 만두는 주름이 촘촘했어요"), {Type: TypeImage, File: "06.jpg"}, txt("다음에 또 오고 싶어요"),
				}
				got, notes := Arrange(Document{Title: "t", Blocks: blocks}, c, false)
				if len(notes) != 0 || !reflect.DeepEqual(got.Blocks, blocks) {
					t.Fatalf("notes = %q\nblocks = %+v", notes, got.Blocks)
				}
			})
		}
	}
}

func TestListLineTellsAListLineFromASentence(t *testing.T) {
	menu := []MenuLine{{Name: "지어낸 국수", Price: wonp(9000)}}
	cases := map[string]bool{
		"지어낸 국수":                  true,
		"지어낸 국수 9,000원":           true,
		"- 지어낸 국수: 9000원":         true,
		"· 지어낸 국수 (9,000원)":       true,
		"지어낸 국수 9,000 원!":         true,
		"지어낸 국수 9,000원~":          true,
		"지어낸 국수 9,000원 👍":         true,
		"지어낸 국수 9,000원 (추천)":      true,
		"지어낸 국수 9,000원 （추천）":      true,
		"지어낸 국수 9,000원 (강추)!":     true,
		"지어낸 국수 9,000원 (가성비완전최고)": false,
		"지어낸 국수 9,000원 !!!!!!!":   false,
		"지어낸 국수 9,000원이에요":        false,
		"지어낸 국수 9,000원이라니!":       false,
		"지어낸 국수 9,000원이었는데":       false,
		"지어낸 국수 9,000원 최고였음":      false,
		"지어낸 국수 9,000원 좋아요 ㅎㅎ":    false,
		"지어낸 국수 9,000원 최고":        false,
		"지어낸 국수 9,000원 강추!":       false,
		"지어낸 국수 9,000원 x2":        false,
		"지어낸 국수는 맑았어요":            false,
	}
	for l, want := range cases {
		if got := listLine(l, menu); got != want {
			t.Errorf("listLine(%q) = %v, want %v", l, got, want)
		}
	}
}

func TestListLikeTakesOnlyListLines(t *testing.T) {
	menu := []MenuLine{{Name: "지어낸 국수", Price: wonp(9000)}, {Name: "지어낸 만두", Price: wonp(7000)}}
	list := Block{Type: TypeText, HTML: "<p>지어낸 국수 9,000원<br>지어낸 만두 7,000원</p>"}
	cases := map[string]bool{
		"<p>지어낸 국수 9,000원<br>지어낸 만두 6,000원</p>":        true,
		"<p>- 지어낸 국수: 9000원<br>· 지어낸 만두 (7,000원)</p>":  true,
		"<p>지어낸 국수<br>지어낸 만두</p>":                      true,
		"<p>지어낸 국수 9,000원</p>":                         true,
		"<p>지어낸 국수는 맑았어요<br>지어낸 만두는 촘촘했어요</p>":         false,
		"<p>지어낸 국수 9,000원이에요</p>":                      false,
		"<p>지어낸 국수 9,000 원!<br>지어낸 만두 7,000원 (추천)</p>": true,
		"<p>지어낸 국수 9,000원이라 좋아요!</p>":                  false,
		"<p>지어낸 국수 9,000원 정말 맛있었다</p>":                 false,
		"<p>지어낸 국수 9,000원<br>국물이 맑았어요<br>면이 가늘었어요</p>": false,
	}
	for h, want := range cases {
		if got := listLike(Block{Type: TypeText, HTML: h}, list, menu); got != want {
			t.Errorf("listLike(%q) = %v, want %v", h, got, want)
		}
	}
}

func TestArrangeRemovesOnlyTheListLinesOfACopyWhateverFollows(t *testing.T) {
	c := planned()
	list, _ := c.Plan.MenuBoardBlock()
	base := func(copied Block) []Block {
		return []Block{
			txt("가게 앞 간판이 크고 밝았어요"), {Type: TypeImage, File: "01.jpg"},
			txt("메뉴판은 두 장이었어요"), {Type: TypeImageStrip, Files: []string{"02.jpg", "03.jpg"}}, list,
			copied,
			txt("지어낸 국수는 사진처럼 맑은 국물에 가는 면이었어요"), {Type: TypeImage, File: "04.jpg"}, txt("지어낸 국수 면은 가늘고 국물은 맑았어요"), {Type: TypeImage, File: "05.jpg"},
			txt("지어낸 만두는 주름이 촘촘했어요"), {Type: TypeImage, File: "06.jpg"}, txt("다음에 또 오고 싶어요"),
		}
	}
	tail30 := "국물이 맑고 진해서 한 그릇을 금방 비웠고 만두도 좋았어요"
	cases := map[string]struct {
		copied string
		kept   string
	}{
		"tail 0":              {"지어낸 국수 9,000원<br>지어낸 만두 7,000원", ""},
		"tail 6":              {"지어낸 국수 9,000원<br>지어낸 만두 7,000원<br>" + "맛있었어요!", "<p>맛있었어요!</p>"},
		"tail 30":             {"지어낸 국수 9,000원<br>지어낸 만두 7,000원<br>" + tail30, "<p>" + tail30 + "</p>"},
		"marks after price":   {"지어낸 국수 9,000원 !!!!!!!<br>지어낸 만두 7,000원 (진짜 맛있음)", ""},
		"lines reordered":     {"지어낸 만두 7,000원<br>지어낸 국수 9,000원<br>" + tail30, "<p>" + tail30 + "</p>"},
		"price written other": {"지어낸 국수 9000원<br>지어낸 만두 7,000 원<br>" + tail30, "<p>" + tail30 + "</p>"},
		"price in 만원":         {"지어낸 국수 0.9만원<br>지어낸 만두 7000원<br>" + tail30, "<p>" + tail30 + "</p>"},
		"price with ₩":        {"- 지어낸 국수: ₩9,000<br>· 지어낸 만두 (7,000원)<br>" + tail30, "<p>" + tail30 + "</p>"},
		"tail before":         {tail30 + "<br>지어낸 국수 9,000원<br>지어낸 만두 7,000원", "<p>" + tail30 + "</p>"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			want := base(txt("x"))
			want = append(want[:5], want[6:]...)
			if tc.kept != "" {
				want = slices.Insert(want, 5, Block{Type: TypeText, HTML: tc.kept})
			}
			got, _ := Arrange(Document{Title: "t", Blocks: base(txt(tc.copied))}, c, false)
			if !reflect.DeepEqual(got.Blocks, want) {
				t.Fatalf("blocks = %+v\nwant = %+v", got.Blocks, want)
			}
		})
	}
}

func TestArrangeKeepsTheWritersSentencesThatStartWithDishesOfTheList(t *testing.T) {
	c := planned()
	list, _ := c.Plan.MenuBoardBlock()
	for _, said := range []string{
		"지어낸 국수 9,000원이라니 국물이 맑고 진해서 놀랐어요<br>지어낸 만두는 주름이 촘촘했어요",
		"오늘은 지어낸 국수와 지어낸 만두를 시켰어요",
		"지어낸 국수 9,000원에 이 맛이면 괜찮죠<br>다음엔 지어낸 만두도 먹어 볼게요",
		"지어낸 국수 9,000원이었는데 양이 많았다<br>지어낸 만두 7,000원인데 주름이 촘촘했다",
		"지어낸 국수 9,000원은 양이 많았고<br>지어낸 만두 7,000원은 양이 적었다",
		"지어낸 국수 9,000원에 이 양이면 괜찮죠<br>지어낸 만두 7,000원도 아깝지 않았어요<br>다음에 또 올게요",
		"지어낸 국수 2그릇 시켰는데 금방 비웠다<br>지어낸 만두 1접시는 둘이 나눠 먹었다",
		"지어낸 국수 9,000원보다 지어낸 만두 7,000원이 더 끌렸다",
		"지어낸 국수 9,000원, 지어낸 만두 7,000원 둘 다 맛있었어요",
	} {
		t.Run(said, func(t *testing.T) {
			blocks := []Block{
				txt("가게 앞 간판이 크고 밝았어요"), {Type: TypeImage, File: "01.jpg"},
				txt("메뉴판은 두 장이었어요"), {Type: TypeImageStrip, Files: []string{"02.jpg", "03.jpg"}}, list,
				txt(said),
				txt("지어낸 국수는 사진처럼 맑은 국물에 가는 면이었어요"), {Type: TypeImage, File: "04.jpg"}, txt("지어낸 국수 면은 가늘고 국물은 맑았어요"), {Type: TypeImage, File: "05.jpg"},
				txt("지어낸 만두는 주름이 촘촘했어요"), {Type: TypeImage, File: "06.jpg"}, txt("다음에 또 오고 싶어요"),
			}
			got, notes := Arrange(Document{Title: "t", Blocks: blocks}, c, false)
			if len(notes) != 0 || !reflect.DeepEqual(got.Blocks, blocks) {
				t.Fatalf("notes = %q\nblocks = %+v", notes, got.Blocks)
			}
		})
	}
}

func TestACopiedLineWithADescriptionKeepsTheDescriptionUnderTheDishName(t *testing.T) {
	two := []MenuLine{{Name: "지어낸 국수", Price: wonp(9000)}, {Name: "지어낸 만두", Price: wonp(7000)}}
	three := append(append([]MenuLine{}, two...), MenuLine{Name: "지어낸 볶음밥", Price: wonp(8000)})
	cases := []struct {
		menu []MenuLine
		html string
		rest []string
	}{
		{two, "<p>지어낸 국수 9,000원 - 면이 쫄깃하고 국물이 진함<br>지어낸 만두 7,000원 - 피가 얇고 육즙이 많음</p>",
			[]string{"지어낸 국수 면이 쫄깃하고 국물이 진함", "지어낸 만두 피가 얇고 육즙이 많음"}},
		{two, "<p>지어낸 국수 9,000원: 면이 쫄깃함<br>지어낸 만두 7,000원 피가 얇음</p>",
			[]string{"지어낸 국수 면이 쫄깃함", "지어낸 만두 피가 얇음"}},
		{two, "<p>지어낸 국수 9,000원 최고<br>지어낸 만두 7,000원 강추!</p>", []string{"지어낸 국수 최고", "지어낸 만두 강추!"}},
		{two, "<p>지어낸 국수 9,000원 국물이 맑고 진해서 한 그릇을 금방 비웠어요<br>지어낸 만두 7,000원 주름이 촘촘했어요</p>",
			[]string{"지어낸 국수 국물이 맑고 진해서 한 그릇을 금방 비웠어요", "지어낸 만두 주름이 촘촘했어요"}},
		{two, "<p>- 지어낸국수 ₩9,000 (추천) 면이 쫄깃함<br>지어낸 만두 0.7만원 (진짜 맛있음)<br>다음에 또 올게요</p>",
			[]string{"지어낸 국수 면이 쫄깃함", "다음에 또 올게요"}},
		{three, "<p>지어낸 볶음밥 8,000원 - 불맛이 셈<br>지어낸 국수 9,000원 - 면이 쫄깃함<br>지어낸 만두 7,000원</p>",
			[]string{"지어낸 볶음밥 불맛이 셈", "지어낸 국수 면이 쫄깃함"}},
	}
	for _, tc := range cases {
		list := textLines([]string{"지어낸 국수 9,000원", "지어낸 만두 7,000원"})
		rest, copied := splitListCopy(Block{Type: TypeText, HTML: tc.html}, list, tc.menu)
		if !copied || !reflect.DeepEqual(rest, tc.rest) {
			t.Errorf("%q: copied = %v rest = %q, want %q", tc.html, copied, rest, tc.rest)
		}
	}
	for _, said := range []string{
		"<p>지어낸 국수 9,000원 - 면이 쫄깃함<br>지어낸 만두는 주름이 촘촘했어요</p>",
		"<p>지어낸 국수 9,000원이었는데 양이 많았다<br>지어낸 만두 7,000원인데 주름이 촘촘했다</p>",
		"<p>지어낸 국수 9,000원, 지어낸 만두 7,000원 둘 다 맛있었어요</p>",
	} {
		list := textLines([]string{"지어낸 국수 9,000원", "지어낸 만두 7,000원"})
		if rest, copied := splitListCopy(Block{Type: TypeText, HTML: said}, list, two); copied {
			t.Errorf("%q is the writer's: rest = %q", said, rest)
		}
	}
}

func TestArrangeShowsTheListOnceWhenACopyCarriesDescriptions(t *testing.T) {
	c := planned()
	list, _ := c.Plan.MenuBoardBlock()
	blocks := []Block{
		txt("가게 앞 간판이 크고 밝았어요"), {Type: TypeImage, File: "01.jpg"},
		txt("메뉴판은 두 장이었어요"), {Type: TypeImageStrip, Files: []string{"02.jpg", "03.jpg"}}, list,
		{Type: TypeText, HTML: "<p>지어낸 국수 9,000원 - 면이 쫄깃함<br>지어낸 만두 7,000원 - 피가 얇음</p>"},
		txt("지어낸 국수는 사진처럼 맑은 국물에 가는 면이었어요"), {Type: TypeImage, File: "04.jpg"}, txt("지어낸 국수 면은 가늘고 국물은 맑았어요"), {Type: TypeImage, File: "05.jpg"},
		txt("지어낸 만두는 주름이 촘촘했어요"), {Type: TypeImage, File: "06.jpg"}, txt("다음에 또 오고 싶어요"),
	}
	got, _ := Arrange(Document{Title: "t", Blocks: blocks}, c, false)
	lists := 0
	for _, b := range got.Blocks {
		if b.HTML == list.HTML {
			lists++
		}
	}
	want := Block{Type: TypeText, HTML: "<p>지어낸 국수 면이 쫄깃함<br>지어낸 만두 피가 얇음</p>"}
	if lists != 1 || !slices.ContainsFunc(got.Blocks, func(b Block) bool { return reflect.DeepEqual(b, want) }) {
		t.Fatalf("lists = %d, blocks = %+v", lists, got.Blocks)
	}
}

func TestSplitListCopyKeepsSentencesOnBiggerMenuBoards(t *testing.T) {
	names := []string{"지어낸 국수", "지어낸 만두", "지어낸 볶음밥", "지어낸 차"}
	board := func(n int) ([]MenuLine, Block) {
		var menu []MenuLine
		var ls []string
		for i, name := range names[:n] {
			menu = append(menu, MenuLine{Name: name, Price: wonp(9000 - 1000*i)})
			ls = append(ls, fmt.Sprintf("%s %d,000원", name, 9-i))
		}
		return menu, textLines(ls)
	}
	tail := "국물이 맑고 진해서 한 그릇을 금방 비웠어요"
	cases := []struct {
		dishes int
		html   string
		copied bool
		rest   []string
	}{
		{3, "<p>지어낸 국수 9,000원이었는데 양이 많았다<br>지어낸 만두 7,000원인데 주름이 촘촘했다</p>", false, nil},
		{4, "<p>지어낸 국수 9,000원이었는데 양이 많았다<br>지어낸 만두 7,000원인데 주름이 촘촘했다</p>", false, nil},
		{3, "<p>지어낸 국수 9,000원<br>" + tail + "</p>", false, nil},
		{3, "<p>지어낸 만두 8,000원<br>지어낸 국수 9000원<br>" + tail + "</p>", true, []string{tail}},
		{4, "<p>지어낸 볶음밥 7000원<br>지어낸 국수 0.9만원<br>" + tail + "</p>", true, []string{tail}},
		{4, "<p>지어낸 차 6,000원 👍<br>지어낸 만두 8,000원 (진짜 맛있음)<br>지어낸 국수 9,000원 !!!!!!!<br>" + tail + "</p>", true, []string{tail}},
	}
	for _, tc := range cases {
		menu, list := board(tc.dishes)
		rest, copied := splitListCopy(Block{Type: TypeText, HTML: tc.html}, list, menu)
		if copied != tc.copied || !reflect.DeepEqual(rest, tc.rest) {
			t.Errorf("%d dishes, %q: copied = %v rest = %q, want %v %q", tc.dishes, tc.html, copied, rest, tc.copied, tc.rest)
		}
	}
}

/* T-40cx: the list is centered like the body; a draft saved with the old left-aligned list is still read as the list. */
func TestMenuBoardListIsCenteredAndOldLeftAlignedCopyIsReplacedOnce(t *testing.T) {
	c := planned()
	list, _ := c.Plan.MenuBoardBlock()
	if !strings.HasPrefix(list.HTML, `<p style="text-align:center">`) {
		t.Fatalf("list not centered: %q", list.HTML)
	}
	if again, _ := Normalize(Document{Title: "t", Blocks: []Block{list}}, Context{}); again.Blocks[0].HTML != list.HTML {
		t.Fatalf("Normalize changed the list: %q", again.Blocks[0].HTML)
	}
	want := []Block{
		txt("가게 앞 간판이 크고 밝았어요"), {Type: TypeImage, File: "01.jpg"},
		txt("메뉴판은 두 장이었어요"), {Type: TypeImageStrip, Files: []string{"02.jpg", "03.jpg"}}, list,
		txt("지어낸 국수는 사진처럼 맑은 국물에 가는 면이었어요"), {Type: TypeImage, File: "04.jpg"}, txt("지어낸 국수 면은 가늘고 국물은 맑았어요"), {Type: TypeImage, File: "05.jpg"},
		txt("지어낸 만두는 주름이 촘촘했어요"), {Type: TypeImage, File: "06.jpg"}, txt("다음에 또 오고 싶어요"),
	}
	blocks := append([]Block{}, want...)
	blocks[4] = Block{Type: TypeText, HTML: "<p>지어낸 국수 9,000원<br>지어낸 만두 7,000원</p>"}
	got, _ := Arrange(Document{Title: "t", Blocks: blocks}, c, false)
	if !reflect.DeepEqual(got.Blocks, want) {
		t.Fatalf("old left-aligned list: blocks = %+v", got.Blocks)
	}
	n := 0
	for _, b := range got.Blocks {
		if strings.Contains(b.HTML, "9,000원") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("list appears %d times", n)
	}
	if f := menuBoardText(got, c); !f.Pass {
		t.Fatalf("MENUBOARD_TEXT: %+v", f)
	}
}
