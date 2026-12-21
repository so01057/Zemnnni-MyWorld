package vision

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* menus are made-up dishes. */
var menus = []blocks.Menu{{Name: "지어낸 짬뽕"}, {Name: "지어낸 짬뽕탕"}}

func batchOf(ids ...string) []Input {
	var out []Input
	for _, id := range ids {
		out = append(out, Input{ID: id, JPEG: []byte{0xFF, 0xD8, 0xFF}})
	}
	return out
}

func TestParseAnalysisMatchesAnswersToPhotoIDs(t *testing.T) {
	text := "분석 결과입니다.\n```json\n" + `{"photos":[` +
		`{"id":"P2","kind":"food","menu":"지어낸 짬뽕탕","confidence":0.92,"score":4,"note":" 새우가   큼 "},` +
		`{"id":"P1","kind":"Exterior","menu":"지어낸 짬뽕","confidence":"0.8","score":9,"note":"간판"},` +
		`{"id":"P2","kind":"other","menu":null,"confidence":0.1,"score":1,"note":"두 번째 답은 버림"},` +
		`{"id":"P9","kind":"food","menu":"지어낸 짬뽕","confidence":1,"score":5,"note":"없는 사진"},` +
		`{"id":"P3","kind":"dessert","menu":null,"confidence":1,"score":3,"note":"모르는 종류"},` +
		`{"id":"P4","kind":"food","menu":"지어낸 볶음밥","confidence":2,"score":0,"note":"` + strings.Repeat("가", 150) + `"}` +
		"]}\n```"
	got, err := ParseAnalysis(text, batchOf("P1", "P2", "P3", "P4", "P5"), menus)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("answers = %+v, want P1 P2 P4 only (P3 unknown kind, P5 left out, P9 not in the batch)", got)
	}
	p2 := got["P2"]
	if p2.Kind != KindFood || p2.Menu == nil || *p2.Menu != "지어낸 짬뽕탕" || p2.Confidence != 0.92 || p2.Score != 4 || p2.Note != "새우가 큼" {
		t.Fatalf("P2 = %+v, the first answer wins", p2)
	}
	p1 := got["P1"]
	if p1.Kind != KindExterior || p1.Menu != nil || p1.Confidence != 0.8 || p1.Score != 5 {
		t.Fatalf("P1 = %+v: kind is lowercased, a dish on a non-food photo goes, score is held to 5", p1)
	}
	p4 := got["P4"]
	if p4.Menu != nil || p4.Confidence != 1 || p4.Score != 1 || len([]rune(p4.Note)) != MaxNote {
		t.Fatalf("P4 = %+v: a dish not ordered goes, confidence and score are held, the note is cut", p4)
	}
	if _, err := ParseAnalysis("답을 못 하겠어요", batchOf("P1"), menus); err == nil {
		t.Fatal("an answer with no JSON must fail")
	}
}

func TestParsePriceTurnsWrittenPricesIntoWon(t *testing.T) {
	cases := []struct {
		in   string
		won  int
		note string
	}{
		{"12,000원", 12000, ""},
		{"12000", 12000, ""},
		{"₩ 8,500", 8500, ""},
		{"1.2만", 12000, ""},
		{"1.2만원", 12000, ""},
		{"1만 2천원", 12000, ""},
		{"2만", 20000, ""},
		{"9천", 9000, ""},
		{"시가", 0, "시가"},
		{"변동 가격", 0, "변동 가격"},
		{"1.25555만", 0, "1.25555만"},
		{"", 0, ""},
		{"0원", 0, "0원"},
	}
	for _, c := range cases {
		won, note := ParsePrice(c.in)
		switch {
		case c.won == 0 && won != nil:
			t.Errorf("%q = %d, want null", c.in, *won)
		case c.won != 0 && (won == nil || *won != c.won):
			t.Errorf("%q = %v, want %d", c.in, won, c.won)
		}
		if note != c.note {
			t.Errorf("%q note = %q, want %q", c.in, note, c.note)
		}
	}
}

func TestParseMenusKeepsNamesAsWrittenAndCountsTheUnreadable(t *testing.T) {
	text := `{"photos":[{"id":"B1","items":[{"name":" 지어낸  짬뽕 ","price":"12,000원"},{"name":"지어낸 탕","price":"1.2만"},` +
		`{"name":"지어낸 회","price":"시가"},{"name":"지어낸 밥","price":null},{"name":"지어낸 면","price":7000},{"name":" ","price":"5,000"}],"unreadable":2},` +
		`{"id":"X","items":[{"name":"없는 사진","price":"1,000"}]}]}`
	got, err := ParseMenus(text, batchOf("B1", "B2"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["B2"]; ok || len(got) != 1 {
		t.Fatalf("got = %+v, B2 was left out and X is not in the batch", got)
	}
	b := got["B1"]
	if len(b.Items) != 5 || b.Unreadable != 3 {
		t.Fatalf("B1 = %+v: an item with no name counts as unreadable", b)
	}
	want := []struct {
		name string
		won  int
		note string
	}{{"지어낸 짬뽕", 12000, ""}, {"지어낸 탕", 12000, ""}, {"지어낸 회", 0, "시가"}, {"지어낸 밥", 0, ""}, {"지어낸 면", 7000, ""}}
	for i, w := range want {
		it := b.Items[i]
		if it.Name != w.name || it.Note != w.note || (w.won == 0) != (it.Price == nil) || (it.Price != nil && *it.Price != w.won) {
			t.Fatalf("item %d = %+v, want %+v", i, it, w)
		}
	}
}

func TestResolvePutsTheOwnerFirst(t *testing.T) {
	food := &Analysis{Kind: KindFood, Menu: str("지어낸 짬뽕"), Confidence: 0.9, Score: 4}
	unsure := &Analysis{Kind: KindFood, Menu: str("지어낸 짬뽕"), Confidence: 0.3, Score: 2}
	board := &Analysis{Kind: KindMenuboard, Confidence: 0.9, Score: 3}
	cases := []struct {
		name               string
		a                  *Analysis
		kind, tag          *string
		wantKind, wantMenu string
		kindBy, menuBy     string
	}{
		{"analysis only", food, nil, nil, KindFood, "지어낸 짬뽕", ByAnalysis, ByAnalysis},
		{"an unsure dish is no dish", unsure, nil, nil, KindFood, "", ByAnalysis, ""},
		{"the owner's dish wins", food, nil, str("지어낸 짬뽕탕"), KindFood, "지어낸 짬뽕탕", ByOwner, ByOwner},
		{"no dish makes a food photo other", food, nil, str(blocks.NoMenu), KindOther, "", ByOwner, ByOwner},
		{"the owner's kind wins and drops the model's dish", food, str(KindInterior), nil, KindInterior, "", ByOwner, ""},
		{"a dish tag makes a board food", board, nil, str("지어낸 짬뽕"), KindFood, "지어낸 짬뽕", ByOwner, ByOwner},
		{"no analysis, a tag", nil, nil, str("지어낸 짬뽕"), KindFood, "지어낸 짬뽕", ByOwner, ByOwner},
		{"no analysis, no tag", nil, nil, nil, "", "", "", ""},
		{"no analysis, the owner's kind", nil, str(KindMenuboard), nil, KindMenuboard, "", ByOwner, ""},
	}
	for _, c := range cases {
		e := Resolve(c.a, c.kind, c.tag)
		if deref(e.Kind) != c.wantKind || deref(e.Menu) != c.wantMenu || e.KindBy != c.kindBy || e.MenuBy != c.menuBy {
			t.Errorf("%s: %+v (kind %q menu %q)", c.name, e, deref(e.Kind), deref(e.Menu))
		}
		if (c.a == nil) != (e.Score == nil) {
			t.Errorf("%s: score = %v", c.name, e.Score)
		}
	}
}

/* fakeGen answers every call with text, or fails with err. */
type fakeGen struct {
	reqs []llm.Request
	text string
	err  error
}

func (f *fakeGen) Generate(_ context.Context, r llm.Request) (llm.Result, error) {
	f.reqs = append(f.reqs, r)
	return llm.Result{Text: f.text, Model: r.Model}, f.err
}

func TestAnalyzeSendsOneCallPerBatchWithTheOwnersWord(t *testing.T) {
	gen := &fakeGen{text: `{"photos":[{"id":"P1","kind":"food","menu":"지어낸 짬뽕","confidence":0.9,"score":4,"note":"한 줄"}]}`}
	a := New(gen, "")
	batch := []Input{{ID: "P1", JPEG: []byte{1}, Menu: "지어낸 짬뽕탕", Caption: "지어낸 설명"}, {ID: "P2", JPEG: []byte{2}, Menu: blocks.NoMenu, Kind: KindInterior}}
	got, err := a.Analyze(context.Background(), batch, menus)
	if err != nil {
		t.Fatal(err)
	}
	r := gen.reqs[0]
	if len(gen.reqs) != 1 || r.Feature != FeatureAnalyze || r.Model != DefaultModel || r.MaxTokens != AnalyzeMaxTokens || len(r.Images) != 2 || !r.NoFallback {
		t.Fatalf("request = %+v", r)
	}
	if r.Images[0].Label != "사진 id P1 (사람이 지정한 메뉴: 지어낸 짬뽕탕) 설명: 지어낸 설명" ||
		r.Images[1].Label != "사진 id P2 (사람이 지정: 메뉴 아님) (사람이 지정한 종류: interior)" {
		t.Fatalf("labels = %q, %q", r.Images[0].Label, r.Images[1].Label)
	}
	if !strings.Contains(r.Prompt, "- 지어낸 짬뽕\n- 지어낸 짬뽕탕\n") || !strings.Contains(r.System, "사람이 지정한 메뉴나 종류가 있으면") ||
		!strings.Contains(r.System, "목록에 없는 이름을 만들지 않는다") {
		t.Fatalf("prompt = %s\nsystem = %s", r.Prompt, r.System)
	}
	if len(got) != 1 || got["P1"].Model != DefaultModel {
		t.Fatalf("got = %+v, P2 was left out of the answer", got)
	}

	gen.text = "모르겠어요"
	if _, err := a.Analyze(context.Background(), batch, menus); !errors.Is(err, llm.ErrUnreadable) {
		t.Fatalf("err = %v, want unreadable", err)
	}
	gen.err = errors.New("made-up failure")
	if _, err := a.Analyze(context.Background(), batch, menus); err == nil {
		t.Fatal("a failed call must fail")
	}
}

func TestReadMenusAsksForTheWrittenNamesAndPrices(t *testing.T) {
	gen := &fakeGen{text: `{"photos":[{"id":"B1","items":[{"name":"지어낸 짬뽕","price":"9,000원"}],"unreadable":0}]}`}
	got, err := New(gen, "model-x").ReadMenus(context.Background(), batchOf("B1"))
	if err != nil || len(got["B1"].Items) != 1 || *got["B1"].Items[0].Price != 9000 {
		t.Fatalf("got = %+v, %v", got, err)
	}
	r := gen.reqs[0]
	if r.Feature != FeatureMenuboard || r.Model != "model-x" || r.MaxTokens != MenuboardMaxTokens || !r.NoFallback || !strings.Contains(r.System, "고치거나 지어내지 않는다") ||
		!strings.Contains(r.System, "unreadable에 센다") {
		t.Fatalf("request = %+v", r)
	}
}

func str(s string) *string { return &s }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
