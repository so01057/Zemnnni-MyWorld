package compose

import (
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* twoDishBrief is a made-up review: the store front, 지어낸 국수 in three photos and 지어낸 만두 in two, all analysed. */
func twoDishBrief() blocks.Brief {
	b := brief(false)
	b.Menus = []blocks.Menu{{Name: "지어낸 국수"}, {Name: "지어낸 만두"}}
	seen := func(kind, menu string, score int, note string) *blocks.PhotoInsight {
		return &blocks.PhotoInsight{Kind: kind, Menu: menu, Score: score, Confidence: 0.9, Note: note}
	}
	b.Photos = []blocks.Photo{
		{File: "01_a.jpg", JPEG: []byte{1}, Seen: seen(blocks.KindExterior, "", 4, "밝은 간판")},
		{File: "02_b.jpg", JPEG: []byte{2}, Seen: seen(blocks.KindFood, "지어낸 국수", 5, "국수 위")},
		{File: "03_c.jpg", JPEG: []byte{3}, Seen: seen(blocks.KindFood, "지어낸 국수", 4, "국수 면")},
		{File: "04_d.jpg", JPEG: []byte{4}, Seen: seen(blocks.KindFood, "지어낸 국수", 4, "국수 국물")},
		{File: "05_e.jpg", JPEG: []byte{5}, Seen: seen(blocks.KindFood, "지어낸 만두", 5, "만두 위")},
		{File: "06_f.jpg", JPEG: []byte{6}, Seen: seen(blocks.KindFood, "지어낸 만두", 4, "만두 단면")},
	}
	b.Plan, b.PlanNote = blocks.BuildPlan(b.Photos, b.Menus)
	return b
}

func textBlock(s string) string { return `{"type":"text","html":"<p>` + s + `</p>"}` }

/*
The plan splits each ordered dish into its slots; a first draft that gives each dish one short block
is sent back by MENU_DEPTH, and the fix that writes words between the slots passes, each dish in two
or more blocks.
*/
func TestEachOrderedDishGetsTwoOrMoreBlocks(t *testing.T) {
	b := twoDishBrief()
	img := func(f string) string { return `{"type":"image","file":"` + f + `"}` }
	group := `{"type":"imageGroup","files":["03_c.jpg","04_d.jpg"]}`
	shallow := `{"title":"지어낸 식당 후기","blocks":[` + strings.Join([]string{
		textBlock("가게 앞 간판이 밝아서 멀리서도 보였어요"), img("01_a.jpg"),
		textBlock("지어낸 국수는 국물이 맑았어요"), img("02_b.jpg"), group,
		textBlock("지어낸 만두는 주름이 촘촘했어요"), img("05_e.jpg"), img("06_f.jpg"),
		textBlock("다음에도 또 오고 싶은 곳이었어요 정말 좋았어요"),
	}, ",") + `]}`
	deepened := `{"title":"지어낸 식당 후기","blocks":[` + strings.Join([]string{
		textBlock("가게 앞 간판이 밝아서 멀리서도 보였어요"), img("01_a.jpg"),
		textBlock("지어낸 국수가 먼저 나왔어요. 넓은 그릇에 맑은 국물이 담겨 있었어요"), img("02_b.jpg"),
		textBlock(deep("지어낸 국수")), group, textBlock("지어낸 국수 면은 가늘게 말려 있었어요"),
		textBlock("지어낸 만두는 접시에 가지런히 놓여 나왔어요"), img("05_e.jpg"), textBlock(deep("지어낸 만두")), img("06_f.jpg"),
		textBlock("다음에도 또 오고 싶은 곳이었어요 정말 좋았어요"),
	}, ",") + `]}`
	s := &script{answers: map[string][]string{writer.FeatureWrite: {shallow}, writer.FeatureRevise: {deepened}, editor.FeatureReview: {pass()}}}
	res := run(t, s, b)

	write := s.reqs[0]
	for _, want := range []string{
		`칸 2 음식 · 지어낸 국수 · 사진 블록 {"type":"image","file":"02_b.jpg"}`,
		`칸 3 음식 · 지어낸 국수 · 사진 블록 {"type":"imageGroup","files":["03_c.jpg","04_d.jpg"]}`,
		`칸 4 음식 · 지어낸 만두 · 사진 블록 {"type":"image","file":"05_e.jpg"}`,
		`칸 5 음식 · 지어낸 만두 · 사진 블록 {"type":"image","file":"06_f.jpg"}`,
		writer.MenuDepthRule, writer.PlanRule,
	} {
		if !strings.Contains(write.System+write.Prompt, want) {
			t.Fatalf("writer request lacks %q:\n%s", want, write.Prompt)
		}
	}
	if h := res.Report.History[0]; !strings.Contains(strings.Join(h.FailedChecks, ","), blocks.CheckMenuDepth) {
		t.Fatalf("history = %+v", res.Report.History)
	}
	rp := s.reqs[2].Prompt
	for _, want := range []string{`시킨 메뉴 "지어낸 국수" 이야기가 글 블록`, `시킨 메뉴 "지어낸 만두" 이야기가 글 블록`, "시킨 메뉴 설명을 늘릴 때는 그 메뉴 사진 블록 앞뒤와 사이사이에"} {
		if !strings.Contains(rp, want) {
			t.Fatalf("revise prompt lacks %q:\n%s", want, rp)
		}
	}
	if !res.Report.Passed || res.Report.Rounds != 1 || len(s.reqs) > MaxCalls {
		t.Fatalf("report = %+v", res.Report)
	}
	for _, m := range b.Menus {
		n := 0
		for _, x := range res.Doc.Blocks {
			if x.Type == blocks.TypeText && blocks.Mentions(blocks.PlainText(x.HTML), m.Name, b.Menus) {
				n++
			}
		}
		if n < blocks.MenuDepthBlocks {
			t.Fatalf("%s is in %d blocks: %+v", m.Name, n, res.Doc.Blocks)
		}
	}
	var photos []string
	for _, x := range res.Doc.Blocks {
		if blocks.IsPhoto(x.Type) {
			photos = append(photos, x.Type+":"+strings.Join(blocks.PhotoFiles(x), "+"))
		}
	}
	if strings.Join(photos, " ") != "image:01_a.jpg image:02_b.jpg imageGroup:03_c.jpg+04_d.jpg image:05_e.jpg image:06_f.jpg" {
		t.Fatalf("photos = %v", photos)
	}
}
