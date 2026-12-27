package blocks

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

/* Made-up days only: no real place, address or picture. */

/* taken is a made-up analysed photo taken on 17 May at clock ("10:05"; "+1 00:20" is the day after), or with no time when empty. */
func taken(file, kind, clock string) Photo {
	p := at(file, kind, "", 4, 0.1, "장면 "+file)
	if clock == "" {
		return p
	}
	day := 17
	if c, ok := strings.CutPrefix(clock, "+1 "); ok {
		day, clock = 18, c
	}
	t, err := time.Parse("15:04", clock)
	if err != nil {
		panic(err)
	}
	when := time.Date(2026, 5, day, t.Hour(), t.Minute(), 0, 0, time.UTC)
	p.TakenAt = &when
	return p
}

func fileNames(ps []Photo) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.File)
	}
	return strings.Join(out, " ")
}

func TestVlogOrder(t *testing.T) {
	for name, c := range map[string]struct {
		in   []Photo
		want string
	}{
		"every time":            {[]Photo{taken("a", "", "12:00"), taken("b", "", "09:00"), taken("c", "", "10:00")}, "b c a"},
		"no time":               {[]Photo{taken("a", "", ""), taken("b", "", ""), taken("c", "", "")}, "a b c"},
		"beside the one before": {[]Photo{taken("a", "", "12:00"), taken("b", "", ""), taken("c", "", "09:00"), taken("d", "", "")}, "c d a b"},
		"none before":           {[]Photo{taken("a", "", ""), taken("b", "", "12:00"), taken("c", "", "09:00")}, "c a b"},
		"the same moment":       {[]Photo{taken("b", "", "09:00"), taken("a", "", "09:00")}, "b a"},
		"past midnight":         {[]Photo{taken("a", "", "+1 00:20"), taken("b", "", "23:50")}, "b a"},
		"one photo":             {[]Photo{taken("a", "", "09:00")}, "a"},
		"none":                  {nil, ""},
	} {
		got := VlogOrder(c.in)
		if fileNames(got) != c.want {
			t.Errorf("%s: %s, want %s", name, fileNames(got), c.want)
		}
		if again := VlogOrder(got); fileNames(again) != c.want {
			t.Errorf("%s: ordering twice moved photos: %s", name, fileNames(again))
		}
	}
}

/* planText is a plan as "time shape files" lines; a floating slot has ? for its time. */
func planText(p *Plan) string {
	var out []string
	for _, s := range p.Slots {
		if s.Floating {
			s.Time += "?"
		}
		out = append(out, strings.TrimSpace(s.Time+" "+s.Shape+" "+strings.Join(s.Files, ",")))
	}
	return strings.Join(out, "\n")
}

/* left is a photo the owner left out. */
func left(file, clock string) Photo {
	p := taken(file, KindOther, clock)
	p.Use = UseOut
	return p
}

func TestVlogPlanFollowsTheDay(t *testing.T) {
	for name, c := range map[string]struct {
		in   []Photo
		want string
	}{
		"gaps and kinds": {[]Photo{taken("a", KindExterior, "10:00"), taken("b", KindExterior, "10:30"), taken("c", KindExterior, "11:01"), taken("d", KindFood, "11:02")},
			"10:00~10:30 " + TypeImageGroup + " a,b\n11:01 " + TypeImage + " c\n11:02 " + TypeImage + " d"},
		"past midnight": {[]Photo{taken("a", KindOther, "23:50"), taken("b", KindOther, "+1 00:10"), taken("c", KindOther, "+1 09:00")},
			"23:50~다음 날 00:10 " + TypeImageGroup + " a,b\n다음 날 09:00 " + TypeImage + " c"},
		"no times": {[]Photo{taken("a", KindOther, ""), taken("b", KindOther, ""), taken("c", KindFood, "")},
			TypeImageGroup + " a,b\n" + TypeImage + " c"},
		"some times": {[]Photo{taken("a", KindOther, "12:00"), taken("b", KindOther, ""), taken("c", KindOther, "09:00")},
			"09:00 " + TypeImage + " c\n12:00 " + TypeImage + " a\n? " + TypeImage + " b"},
		"the first and the last have no time": {[]Photo{taken("a", KindOther, ""), taken("b", KindOther, "09:00"), taken("c", KindOther, "09:10"), taken("d", KindOther, "")},
			"? " + TypeImage + " a\n09:00~09:10 " + TypeImageGroup + " b,c\n? " + TypeImage + " d"},
		"one in the middle splits no slot": {[]Photo{taken("a", KindOther, "09:00"), taken("b", KindFood, ""), taken("c", KindOther, ""), taken("d", KindOther, "09:10")},
			"09:00~09:10 " + TypeImageGroup + " a,d\n? " + TypeImage + " b\n? " + TypeImage + " c"},
		"past midnight with one unknown": {[]Photo{taken("a", KindOther, "+1 00:20"), taken("b", KindOther, ""), taken("c", KindOther, "23:00")},
			"23:00 " + TypeImage + " c\n다음 날 00:20 " + TypeImage + " a\n? " + TypeImage + " b"},
		"only a left out photo has a time": {[]Photo{taken("a", KindOther, ""), left("x", "12:00"), taken("b", KindOther, ""), left("y", "09:00"), taken("c", KindOther, "")},
			TypeImageGroup + " a,b,c"},
		"five of one moment": {[]Photo{taken("a", KindOther, "09:00"), taken("b", KindOther, "09:00"), taken("c", KindOther, "09:00"), taken("d", KindOther, "09:00"), taken("e", KindOther, "09:00")},
			"09:00 " + TypeImageStrip + " a,b,c,d\n09:00 " + TypeImage + " e"},
		"one photo": {[]Photo{taken("a", KindMenuboard, "09:00")}, "09:00 " + TypeImage + " a"},
	} {
		p, note := BuildVlogPlan(c.in)
		if p == nil {
			t.Errorf("%s: no plan: %s", name, note)
			continue
		}
		if got := planText(p); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, c.want)
		}
		if len(p.MenuBoard) != 0 {
			t.Errorf("%s: a vlog lists no menu: %v", name, p.MenuBoard)
		}
	}
}

func TestVlogPlanPicksLikeAReview(t *testing.T) {
	low, out, in, twin := taken("low", KindOther, "09:01"), taken("out", KindOther, "09:02"), taken("in", KindOther, "09:03"), taken("twin", KindOther, "09:00")
	low.Seen.Score, in.Seen.Score = 1, 1
	out.Use, in.Use = "OUT", "IN"
	twin.Seen.Note = "장면 a"
	a := taken("a", KindOther, "09:00")
	p, _ := BuildVlogPlan([]Photo{a, twin, low, out, in})
	if got := planText(p); got != "09:00~09:03 "+TypeImageGroup+" a,in" {
		t.Fatalf("plan = %s, unused %+v", got, p.Unused)
	}
	var many []Photo
	for i := range 200 {
		many = append(many, taken(fmt.Sprintf("p%03d", i), KindOther, fmt.Sprintf("%02d:%02d", 6+i/12, i%12*5)))
	}
	p, _ = BuildVlogPlan(many)
	var got []string
	for _, s := range p.Slots {
		if len(s.Files) > VlogSlotPhotos {
			t.Fatalf("a slot of %d photos", len(s.Files))
		}
		got = append(got, s.Files...)
	}
	if len(got) != PlanMaxPhotos || len(p.Unused) != 200-PlanMaxPhotos || !slices.IsSorted(got) {
		t.Fatalf("%d photos, %d unused, in order %v", len(got), len(p.Unused), slices.IsSorted(got))
	}
	if p, note := BuildVlogPlan([]Photo{{File: "x"}}); p != nil || note == "" {
		t.Fatalf("an unanalysed photo gives no plan: %v %q", p, note)
	}
}

func img(file string) Block { return Block{Type: TypeImage, File: file} }

/* Made-up places; the two branches share a name. */
var (
	pier    = Place{Name: "허구 선착장", RoadAddress: "지어낸시 허구구 허구로 9"}
	harbor  = Place{Name: "지어낸 항구", RoadAddress: "지어낸시 가상구 지어낸로 12"}
	branchA = Place{Name: "가상 카페", RoadAddress: "지어낸시 가상구 허구길 3"}
	branchB = Place{Name: "가상 카페", Address: "지어낸시 허구구 가상동 7-1"}
)

func card(name string) Block { return Block{Type: TypePlace, Name: name} }

func layout(d Document) string {
	var out []string
	for _, b := range d.Blocks {
		if b.Type == TypePlace {
			out = append(out, "["+b.Name+" "+b.Address+"]")
		} else {
			out = append(out, b.Type)
		}
	}
	return strings.Join(out, " ")
}

func TestVlogPlaceCards(t *testing.T) {
	cardOf := func(p Place) string { return "[" + p.Name + " " + p.Where() + "]" }
	h, a, b := cardOf(harbor), cardOf(branchA), cardOf(branchB)
	three := []Place{harbor, branchA, branchB}
	for name, c := range map[string]struct {
		places []Place
		edited bool
		in     []Block
		want   string
	}{
		"where the writer put them":    {three, false, []Block{txt("1"), card("지어낸 항구"), txt("2"), card("가상 카페"), txt("3"), card("가상 카페")}, "text " + h + " text " + a + " text " + b},
		"left out ones at the end":     {three, false, []Block{txt("1"), card("가상 카페"), txt("2")}, "text " + a + " text " + h + " " + b},
		"a name not in the list":       {[]Place{harbor}, false, []Block{card("모르는 곳"), txt("1")}, "text " + h},
		"twice":                        {[]Place{harbor}, false, []Block{txt("1"), card("지어낸 항구"), txt("2"), card("지어낸 항구")}, "text " + h + " text"},
		"named in the middle":          {[]Place{harbor, branchA}, false, []Block{txt("지어낸 항구예요"), txt("지어낸항구 끝"), img("a"), img("b"), txt("2"), card("가상 카페"), txt("지어낸 항구 안녕")}, "text text image image " + h + " text " + a + " text"},
		"named only at the end":        {[]Place{harbor}, false, []Block{txt("1"), img("a"), txt("지어낸 항구 안녕")}, "text image text " + h},
		"named only in a heading":      {[]Place{harbor}, false, []Block{{Type: TypeHeading, Text: "지어낸 항구"}, txt("1")}, "heading text " + h},
		"both named, none placed":      {[]Place{harbor, branchA}, false, []Block{txt("지어낸 항구"), img("a"), txt("가상 카페"), txt("3")}, "text image " + h + " text " + a + " text"},
		"named before an earlier card": {[]Place{harbor, branchA, pier}, false, []Block{txt("지어낸 항구, 가상 카페"), card("지어낸 항구"), txt("2"), card("허구 선착장"), txt("3")}, "text " + h + " text " + a + " " + cardOf(pier) + " text"},
		"a longer name is not it":      {[]Place{branchA, {Name: "가상 카페 별관"}}, false, []Block{txt("가상 카페"), txt("가상 카페 별관"), txt("3")}, "text " + a + " text [가상 카페 별관 ] text"},
		"no place":                     {nil, false, []Block{txt("1"), card("지어낸 항구")}, "text"},
		"the owner moved the branches": {three, true, []Block{branchB.Block(), txt("1"), branchA.Block()}, b + " text " + a},
		"the owner deleted one":        {three, true, []Block{txt("1"), harbor.Block()}, "text " + h},
	} {
		d, _ := Normalize(Document{Title: "t", Blocks: c.in}, Context{PostType: PostVlog, Places: c.places, Edited: c.edited})
		if got := layout(d); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
		again, _ := Normalize(d, Context{PostType: PostVlog, Places: c.places, Edited: c.edited})
		if layout(again) != layout(d) {
			t.Errorf("%s: normalizing twice moved a card: %s", name, layout(again))
		}
	}
}

func TestVlogChecks(t *testing.T) {
	codes := func(fs []Finding) (out []string) {
		for _, f := range fs {
			out = append(out, f.Code)
		}
		return out
	}
	c := Context{PostType: PostVlog, Places: []Place{harbor, branchB}}
	d := Document{Title: "t", Blocks: []Block{txt("역에서 조금 걸었어요. 12,000원이었어요")}}
	fs := Check(d, c, nil)
	for _, f := range fs {
		if !f.Pass && f.Code != CheckAllPhotos {
			t.Errorf("%s fails on a plain day: %v", f.Code, f.Issues)
		}
	}
	for _, no := range []string{CheckMenus, CheckMenuDepth, CheckPriceSource} {
		if slices.Contains(codes(fs), no) {
			t.Errorf("%s is no check of a vlog without dishes: %v", no, codes(fs))
		}
	}
	c.Menus = []Menu{{Name: "가상 국수"}, {Name: "지어낸 전"}}
	d.Blocks = []Block{txt("가상 국수를 먹었어요")}
	if f := finding(Check(d, c, nil), CheckMenus); f.Pass || !strings.Contains(strings.Join(f.Issues, " "), "지어낸 전") {
		t.Errorf("a dish left out = %+v", f)
	}
	for _, addr := range []string{"지어낸로 12에 갔어요", "가상동 7-1 골목이에요"} {
		d.Blocks = []Block{txt(addr)}
		if f := finding(Check(d, c, nil), CheckNoAddress); f.Pass {
			t.Errorf("%q names an address of the places", addr)
		}
	}
}

/* A vlog's place is never given in metres; how far the owner says they walked is, in any unit. */
func TestVlogDistances(t *testing.T) {
	for _, tc := range []struct {
		owner, body string
		pass        bool
	}{
		{"바람이 셌다", "역에서 300m 떨어진 곳이에요", false},
		{"바람이 셌다", "역에서 1.2 킬로쯤이에요", false},
		{"바람이 셌다", "역에서 걸어서 5분쯤이에요", true},
		{"바람이 셌다", "라떼 300ml를 마셨어요", true},
		{"8km를 걸었다", "이날은 8km를 걸었어요", true},
		{"8km를 걸었다", "이날은 8킬로미터나 걸었어요", true},
		{"1,200m를 걸었다", "1.2km를 걸었어요", true},
		{"8km를 걸었다", "8km를 걸었어요. 역에서는 300미터예요", false},
		{"8km를 걸었다", "역에서 8m 거리예요", false},
	} {
		d := Document{Title: "t", Blocks: []Block{txt(tc.body)}}
		f := finding(Check(d, Context{PostType: PostVlog, OwnerTexts: []string{tc.owner}}, nil), CheckNoDistance)
		if f.Code == "" || f.Pass != tc.pass {
			t.Errorf("owner %q, body %q: %+v, want pass %v", tc.owner, tc.body, f, tc.pass)
		}
		if f := finding(Check(d, Context{OwnerTexts: []string{tc.owner}}, nil), CheckNoDistance); f.Pass != (len(lengths(tc.body)) == 0) {
			t.Errorf("a store review takes no distance from the owner's words: %q %+v", tc.body, f)
		}
	}
	b := Brief{PostType: PostVlog, StoreName: "1km 산책", Points: []string{"2km 걸음"}, ExtraRequest: "3km 이야기", OwnerFeedback: []string{"4km였어요"}, Photos: []Photo{{File: "a.jpg", Caption: "5km 지점"}}}
	d := Document{Title: "t", Blocks: []Block{txt("1km, 2km, 3km, 4km, 5km")}}
	if f := finding(Check(d, b.Context(), nil), CheckNoDistance); !f.Pass {
		t.Errorf("the owner's own words = %+v", f)
	}
}

func TestVlogTagsHaveNoMatjip(t *testing.T) {
	f := TagFacts{Vlog: true, StoreName: "가상 항구 나들이", Places: []Place{harbor, branchA}, Menus: []string{"가상 국수"}}
	got := SuggestTags([]string{"가상구맛집", "지어낸항구", "일상", "지어낸시맛집추천"}, f)
	if len(got) < MinTags || len(got) > MaxTags {
		t.Fatalf("%d tags: %v", len(got), got)
	}
	for _, x := range got {
		if strings.Contains(x, TagMatjip) {
			t.Errorf("%s: a vlog gets no 맛집 tag", x)
		}
	}
	for _, want := range []string{"가상항구나들이", "지어낸항구", "가상카페", "일상", "브이로그"} {
		if !slices.Contains(got, want) {
			t.Errorf("no %s in %v", want, got)
		}
	}
	bare := SuggestTags(nil, TagFacts{Vlog: true, StoreName: "집에서 보낸 하루"})
	if len(bare) < 5 || !slices.Contains(bare, "일상") {
		t.Errorf("a vlog with no place = %v", bare)
	}
}

/* mixedPlan is 1 fixed a,b · 2 floating c · 3 fixed d · 4 floating e · 5 floating f · 6 fixed g. */
func mixedPlan(t *testing.T) Context {
	t.Helper()
	in := []Photo{taken("a", KindOther, "09:00"), taken("b", KindOther, "09:10"), taken("c", KindOther, ""), taken("d", KindFood, "12:00"),
		taken("e", KindOther, ""), taken("f", KindOther, ""), taken("g", KindOther, "18:00")}
	p, note := BuildVlogPlan(in)
	if p == nil || len(p.Slots) != 6 {
		t.Fatalf("plan = %+v %s", p, note)
	}
	return Context{PostType: PostVlog, Plan: p, Files: p.Files()}
}

func photosOf(d Document) string {
	var out []string
	for _, b := range d.Blocks {
		if IsPhoto(b.Type) {
			out = append(out, strings.Join(PhotoFiles(b), ","))
		}
	}
	return strings.Join(out, " ")
}

/* The writer places the floating slots; the ones with a time keep their order, and every slot is there once. */
func TestArrangeLeavesFloatingSlotsWhereTheWriterPutThem(t *testing.T) {
	c := mixedPlan(t)
	slot := func(ns ...int) []Block {
		var out []Block
		for _, n := range ns {
			out = append(out, txt(fmt.Sprintf("글 %d", n)), c.Plan.Slots[n-1].Block())
		}
		return out
	}
	for name, tc := range map[string]struct {
		in    []Block
		want  string
		notes int
	}{
		"as planned":                   {slot(1, 2, 3, 4, 5, 6), "a,b c d e f g", 0},
		"floating ones moved":          {slot(5, 1, 3, 6, 4, 2), "f a,b d g e c", 0},
		"fixed ones swapped":           {slot(5, 6, 2, 1, 3, 4), "f a,b c d g e", 1},
		"a floating one left out":      {slot(1, 4, 2, 3, 6), "a,b e c d f g", 1},
		"two floating ones left out":   {slot(1, 2, 3, 6), "a,b c d e f g", 2},
		"a fixed one left out":         {slot(5, 1, 2, 4, 6), "f a,b d c e g", 1},
		"the first fixed one left out": {slot(2, 3, 4, 5, 6), "c a,b d e f g", 1},
		"a floating one twice":         {append(slot(1, 2, 3, 4, 5, 6), slot(2)...), "a,b c d e f g", 1},
		"a floating one in a collage":  {append(slot(3, 4, 5, 6), Block{Type: TypeImageGroup, Files: []string{"a", "c", "b"}}), "", 0},
		"nothing placed":               {[]Block{txt("글")}, "a,b c d e f g", 6},
	} {
		got, notes := Arrange(Document{Title: "t", Blocks: tc.in}, c, false)
		if tc.want != "" && (photosOf(got) != tc.want || len(notes) != tc.notes) {
			t.Errorf("%s: %s, want %s; notes %v", name, photosOf(got), tc.want, notes)
		}
		if f := finding(Check(got, c, nil), CheckPhotoPlanOrder); !f.Pass {
			t.Errorf("%s: %v", name, f.Issues)
		}
		again, more := Arrange(got, c, false)
		if photosOf(again) != photosOf(got) || len(more) != 0 {
			t.Errorf("%s: arranging twice gives %s, %v", name, photosOf(again), more)
		}
	}
	for name, bad := range map[string][]Block{
		"a floating one missing": slot(1, 3, 4, 5, 6),
		"a floating one twice":   slot(1, 2, 2, 3, 4, 5, 6),
		"fixed ones swapped":     slot(3, 2, 1, 4, 5, 6),
	} {
		if f := finding(Check(Document{Title: "t", Blocks: bad}, c, nil), CheckPhotoPlanOrder); f.Pass {
			t.Errorf("%s passes %s", name, CheckPhotoPlanOrder)
		}
	}
}

/* A plan saved before floating slots has none: every slot keeps the plan's order, with a time or without. */
func TestAPlanWithoutFloatingSlotsKeepsItsOrder(t *testing.T) {
	var p Plan
	if err := json.Unmarshal([]byte(`{"slots":[{"kind":"기타","shape":"imageGroup","files":["a","b"],"time":"09:00"},{"kind":"음식","shape":"image","files":["c"]},{"kind":"기타","shape":"image","files":["d"],"time":"12:00"}],"unused":[],"menuBoard":[],"fixes":[]}`), &p); err != nil {
		t.Fatal(err)
	}
	c := Context{PostType: PostVlog, Plan: &p, Files: p.Files()}
	in := Document{Title: "t", Blocks: []Block{p.Slots[2].Block(), txt("1"), p.Slots[1].Block(), txt("2")}}
	if f := finding(Check(in, c, nil), CheckPhotoPlanOrder); f.Pass {
		t.Error("another order passes")
	}
	got, notes := Arrange(in, c, false)
	if photosOf(got) != "a,b c d" || len(notes) != 2 {
		t.Errorf("photos = %s, notes %v", photosOf(got), notes)
	}
	if raw, _ := json.Marshal(p); strings.Contains(string(raw), "floating") {
		t.Errorf("a slot that does not float says so: %s", raw)
	}
}

func TestVlogTagsUseOneRegionAndOnePlace(t *testing.T) {
	two := []Place{{Name: "지어낸 항구", RoadAddress: "지어낸시 가상구 지어낸로 12"}, {Name: "가상 카페", RoadAddress: "지어낸시 허구구 허구길 3"}}
	dongs := []Place{{Name: "지어낸 항구", Address: "지어낸시 가상구 모래동 1-2"}, {Name: "가상 카페", Address: "지어낸시 허구구 바람동 3-4"}}
	for name, c := range map[string]struct {
		f    TagFacts
		want string
	}{
		"two gus":   {TagFacts{Places: two}, "가상구"},
		"two dongs": {TagFacts{Places: dongs}, "모래동"},
		"a station": {TagFacts{Location: "허구역", Places: dongs}, "허구역"},
		"a si only": {TagFacts{Places: []Place{{Name: "지어낸 항구", Address: "지어낸시"}}}, "지어낸"},
		"no region": {TagFacts{Places: []Place{{Name: "지어낸 항구"}}}, ""},
	} {
		c.f.Vlog, c.f.StoreName = true, "바람 부는 날"
		raw := []string{"지어낸항구가상카페", "가상카페지어낸항구나들이", "허구구일상", "바람동브이로그", "가상구일상", "모래동일상"}
		for from, got := range map[string][]string{"fill": FillTags(c.f), "answer": SuggestTags(raw, c.f), "nothing": SuggestTags(nil, c.f)} {
			for _, x := range got {
				base, daily := strings.CutSuffix(x, "일상")
				if !daily {
					base, daily = strings.CutSuffix(x, "브이로그")
				}
				if daily && slices.Contains(Regions(c.f), base) && base != c.want {
					t.Errorf("%s, %s: %s is not made of %q", name, from, x, c.want)
				}
				if len(c.f.Places) == 2 && strings.Contains(x, "항구") && strings.Contains(x, "카페") {
					t.Errorf("%s, %s: %s joins two places", name, from, x)
				}
			}
			if c.want != "" && from == "fill" && !slices.Contains(got, c.want+"일상") {
				t.Errorf("%s, %s: no %s일상 in %v", name, from, c.want, got)
			}
			if len(c.f.Places) == 2 && from != "fill" && len(got) < MinTags {
				t.Errorf("%s, %s: %d tags %v", name, from, len(got), got)
			}
		}
	}
	/* The owner's topic and a place whose own name holds two others are no join. */
	f := TagFacts{Vlog: true, StoreName: "지어낸 항구 가상 카페", Places: append(two, Place{Name: "모래 언덕"}, Place{Name: "바람 길"}, Place{Name: "모래 언덕 바람 길"})}
	got := SuggestTags([]string{"지어낸항구가상카페", "모래언덕바람길", "모래언덕지어낸항구"}, f)
	if !slices.Contains(got, "지어낸항구가상카페") || !slices.Contains(got, "모래언덕바람길") || slices.Contains(got, "모래언덕지어낸항구") {
		t.Errorf("tags = %v", got)
	}
}
