package blocks

import (
	"strings"
	"testing"
)

/* find is the finding with code. */
func find(fs []Finding, code string) Finding {
	for _, f := range fs {
		if f.Code == code {
			return f
		}
	}
	return Finding{}
}

func text(s string) Block { return Block{Type: TypeText, HTML: "<p>" + s + "</p>"} }

/* Made-up place: no real address. */
var madeUpPlace = &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 12 3층", Address: "지어낸시 지어낸구 지어낸동 123-4"}

const longEnough = "넓은 그릇에 담긴 국수가 하얀 김을 올리고 있었어요"

func TestNoAddress(t *testing.T) {
	c := Context{Place: madeUpPlace}
	for name, body := range map[string]string{
		"whole road address": "지어낸시 지어낸구 지어낸로 12 3층에 있어요",
		"spaces left out":    "지어낸시지어낸구 지어낸로12 3층",
		"street and number":  "지어낸로 12에 있는 가게예요",
		"lot address":        "지어낸동 123-4 골목 안쪽이에요",
		"number then space":  "지어낸로 12 3층이에요",
		"number at the end":  "지어낸로 12",
		"after a longer one": "지어낸로 120 말고 지어낸로 12에 있어요",
	} {
		d := Document{Title: "t", Blocks: []Block{text(longEnough), {Type: TypeImage, File: "01_a.jpg"}, text(body), madeUpPlace.Block()}}
		f := find(checked(d, c), CheckNoAddress)
		if f.Pass || len(f.Issues) != 1 || !strings.HasPrefix(f.Issues[0], "3번 블록에 장소 주소가 있습니다") {
			t.Fatalf("%s must fail: %+v", name, f)
		}
		if len(Blocking([]Finding{f})) != 0 {
			t.Fatalf("%s: an address never blocks a save", name)
		}
	}
	for name, body := range map[string]string{
		"station":           "지어낸역 2번 출구에서 가까워요",
		"neighbourhood":     "지어낸동 골목 안쪽에 있어요",
		"road, no number":   "지어낸로를 따라 걷다 보면 나와요",
		"longer number":     "지어낸로 120 앞을 지나요",
		"road with a lot":   "지어낸로 12-3 건너편이에요",
		"lot, first part":   "지어낸동 123 근처예요",
		"longer lot":        "지어낸동 123-45 골목이에요",
		"no spaces, longer": "버스는 지어낸로1234 정류장에 서요",
	} {
		d := Document{Title: "t", Blocks: []Block{text(body), madeUpPlace.Block()}}
		if f := find(checked(d, c), CheckNoAddress); !f.Pass {
			t.Fatalf("%s passes: %+v", name, f)
		}
	}
	sideRoad := &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로12길 34"}
	for _, tc := range []struct {
		name, body string
		place      *Place
		pass       bool
	}{
		{"side road named, not the number", "지어낸로12길에 있는 작은 가게예요", madeUpPlace, true},
		{"side road with spaces", "지어낸로 12길 골목으로 들어가요", madeUpPlace, true},
		{"numbered side road", "지어낸로 12번길 안쪽이에요", madeUpPlace, true},
		{"side road, space before 길", "지어낸로 12 길 골목이에요", madeUpPlace, true},
		{"side road, squashed number, space before 길", "지어낸로12 길 안쪽이에요", madeUpPlace, true},
		{"numbered side road, space before 번길", "지어낸로 12 번길 안쪽이에요", madeUpPlace, true},
		{"named street, no number", "가로수길 끝에 있어요", madeUpPlace, true},
		{"walk from a station", "지어낸역에서 걸어서 5분이에요", madeUpPlace, true},
		{"street number still caught", "지어낸로 12, 1층이에요", madeUpPlace, false},
		{"other side road with a number, spaced", "지어낸로 12 길 34에 있어요", madeUpPlace, false},
		{"other side road with a number", "지어낸로12번길 5 건물이에요", madeUpPlace, false},
		{"side road of the place", "지어낸로12길에 있어요", sideRoad, true},
		{"side road and number", "지어낸로12길 34에 있어요", sideRoad, false},
		{"side road and number, squashed", "지어낸로12길34 1층", sideRoad, false},
		{"side road, longer number", "지어낸로12길 345 건너편", sideRoad, true},
		{"side road of the place, spaced", "지어낸로 12 길 골목 안", sideRoad, true},
		{"side road and number, spaced", "지어낸로 12 길 34에 있어요", sideRoad, false},
		{"side road, then a floor", "지어낸로 12길 2층이에요", madeUpPlace, true},
		{"side road, then minutes", "지어낸로 12 길 1분 거리예요", madeUpPlace, true},
		{"side road, then an ordinal", "지어낸로 12길 3번째 집이에요", madeUpPlace, true},
		{"side road, then people", "지어낸로12길 5명이 줄 서 있어요", madeUpPlace, true},
		{"side road, then things", "지어낸로 12번길 2개 골목을 지나요", madeUpPlace, true},
		{"side road, then a subway line", "지어낸로 12길 3호선 쪽이에요", madeUpPlace, true},
		{"side road, then an exit", "지어낸로 12길 2번 출구 쪽이에요", madeUpPlace, true},
		{"side road of the place, then a floor", "지어낸로12길 2층이에요", sideRoad, true},
		{"side road number, then a floor", "지어낸로 12길 34 2층이에요", madeUpPlace, false},
		{"numbered side road, then a number", "지어낸로12번길 5에 있어요", madeUpPlace, false},
		{"side road, lot number", "지어낸로 12길 34-1이에요", madeUpPlace, false},
	} {
		d := Document{Title: "t", Blocks: []Block{text(tc.body), tc.place.Block()}}
		if f := find(checked(d, Context{Place: tc.place}), CheckNoAddress); f.Pass != tc.pass {
			t.Fatalf("%s: pass=%v, want %v: %+v", tc.name, f.Pass, tc.pass, f)
		}
	}
	d := Document{Title: "t", Blocks: []Block{text("지어낸시 지어낸구 지어낸로 12 3층에 있어요")}}
	if f := find(Check(d, Context{}, nil), CheckNoAddress); !f.Pass || f.Name == "" {
		t.Fatalf("a review without a place passes: %+v", f)
	}
}

/* checked is the server checks of d once normalized. */
func checked(d Document, c Context) []Finding {
	n, notes := Normalize(d, c)
	return Check(n, c, notes)
}

func TestPhotoTail(t *testing.T) {
	c := Context{Files: []string{"01_a.jpg", "02_b.jpg", "03_c.jpg"}, Place: madeUpPlace}
	img := func(f string) Block { return Block{Type: TypeImage, File: f} }
	cases := []struct {
		name   string
		blocks []Block
		pass   bool
		issue  string
	}{
		{"photos beside their paragraphs", []Block{text(longEnough), img("01_a.jpg"), text(longEnough), img("02_b.jpg"), text(longEnough), img("03_c.jpg"), text(longEnough)}, true, ""},
		{"a last photo after a long paragraph", []Block{img("01_a.jpg"), text(longEnough), img("02_b.jpg")}, true, ""},
		{"two photos after the last words", []Block{text(longEnough), img("01_a.jpg"), text(longEnough), img("02_b.jpg"), img("03_c.jpg")}, false, "사진 2장이 몰려"},
		{"a one-line note before the last photo", []Block{text(longEnough), img("01_a.jpg"), text(longEnough), text("사진 한 장 놓을게요"), img("02_b.jpg")}, false, "곁의 글이 11자"},
		{"no photo", []Block{text("짧아요")}, true, ""},
	}
	for _, x := range cases {
		f := find(checked(Document{Title: "t", Blocks: x.blocks}, c), CheckPhotoTail)
		if f.Pass != x.pass || (x.issue != "" && !strings.Contains(strings.Join(f.Issues, " "), x.issue)) {
			t.Fatalf("%s: %+v", x.name, f)
		}
	}
}

func TestMentionsDoesNotCountANameInsideALongerOne(t *testing.T) {
	menus := []Menu{{Name: "라떼"}, {Name: "바닐라 라떼"}}
	for _, tc := range []struct {
		text, menu string
		want       bool
	}{
		{"바닐라라떼 한 잔", "라떼", false},
		{"바닐라라떼 한 잔", "바닐라 라떼", true},
		{"라떼와 바닐라라떼", "라떼", true},
		{"LATTE", "latte", true},
		{"아무 메뉴 없음", "라떼", false},
		{"라떼", " ", false},
	} {
		if got := Mentions(tc.text, tc.menu, menus); got != tc.want {
			t.Fatalf("Mentions(%q, %q) = %v", tc.text, tc.menu, got)
		}
	}
	if !Mentions("바닐라라떼", "라떼", nil) {
		t.Fatal("without the longer name ordered, the part counts")
	}
}

func TestMissingMenusDoNotCountANameInsideALongerOne(t *testing.T) {
	c := Context{Menus: []Menu{{Name: "짬뽕"}, {Name: "해물 짬뽕탕"}, {Name: "지어낸 만두"}}}
	d := Document{Title: "t", Blocks: []Block{text("해물짬뽕탕이 커다란 그릇에 나왔어요")}}
	if got := strings.Join(MissingMenus(d, c), ","); got != "짬뽕,지어낸 만두" {
		t.Fatalf("missing = %s", got)
	}
	d.Blocks = append(d.Blocks, text("짬뽕도 따로 시켰고 지어낸만두도 나왔어요"))
	if got := MissingMenus(d, c); len(got) != 0 {
		t.Fatalf("missing = %v", got)
	}
	if got := MissingMenus(d, Context{}); got == nil || len(got) != 0 {
		t.Fatalf("no menus is an empty list: %#v", got)
	}
}
