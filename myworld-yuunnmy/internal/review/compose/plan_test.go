package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* plannedBrief is a made-up review whose photos are all analysed: 외관, 메뉴판, two dishes, and a blurred cut left out. */
func plannedBrief() blocks.Brief {
	b := brief(false)
	price := "9,000원"
	b.Menus = []blocks.Menu{{Name: "지어낸 국수", Price: &price}, {Name: "지어낸 만두"}}
	seen := func(kind, menu string, score int, note string) *blocks.PhotoInsight {
		return &blocks.PhotoInsight{Kind: kind, Menu: menu, Score: score, Confidence: 0.9, Note: note}
	}
	b.Photos = []blocks.Photo{
		{File: "01_a.jpg", JPEG: []byte{1}, Seen: seen(blocks.KindFood, "지어낸 만두", 4, "주름 촘촘")},
		{File: "02_b.jpg", JPEG: []byte{2}, Seen: seen(blocks.KindExterior, "", 4, "밝은 간판")},
		{File: "03_c.jpg", JPEG: []byte{3}, Seen: seen(blocks.KindFood, "지어낸 국수", 5, "맑은 국물")},
		{File: "04_d.jpg", Seen: seen(blocks.KindOther, "", 1, "흐린 컷")},
		{File: "05_e.jpg", JPEG: []byte{5}, Seen: seen(blocks.KindMenuboard, "", 4, "벽 메뉴판")},
	}
	b.Photos[4].Seen.MenuRead = true
	b.Photos[4].Seen.MenuItems = []blocks.MenuLine{{Name: "지어낸 국수", Price: intp(9000)}, {Name: "지어낸 만두", Price: intp(7000)}}
	b.Plan, b.PlanNote = blocks.BuildPlan(b.Photos, b.Menus)
	return b
}

func intp(n int) *int { return &n }

const listHTML = `<p style="text-align:center">지어낸 국수 9,000원<br>지어낸 만두 7,000원</p>`

/* plannedDraft is a made-up draft written by the plan of plannedBrief. */
var plannedDraft = `{"title":"지어낸 식당 후기","blocks":[{"type":"text","html":"<p>가게 앞 간판이 밝아서 멀리서도 보였어요</p>"},{"type":"image","file":"02_b.jpg"},` +
	`{"type":"text","html":"<p>메뉴판은 벽에 크게 붙어 있었어요</p>"},{"type":"image","file":"05_e.jpg"},{"type":"text","html":"` + strings.ReplaceAll(listHTML, `"`, `\"`) + `"},` +
	`{"type":"text","html":"<p>지어낸 국수는 9,000원이고 국물이 맑았어요</p>"},{"type":"image","file":"03_c.jpg"},` +
	`{"type":"text","html":"<p>` + deep("지어낸 국수") + `</p>"},` +
	`{"type":"text","html":"<p>지어낸 만두는 7,000원, 주름이 촘촘했어요</p>"},{"type":"image","file":"01_a.jpg"},` +
	`{"type":"text","html":"<p>` + deep("지어낸 만두") + `</p>"},` +
	`{"type":"text","html":"<p>다음에도 또 오고 싶은 곳이었어요 정말 좋았어요</p>"}]}`

/*
The writer gets the plan, not the left-out photo; it puts the dishes in the wrong order. The server
puts the photos back in the plan and the menu list after the menu board, PHOTO_PLAN_TEXT sends the
words that no longer fit back, and the fix that writes them by the slots passes.
*/
func TestTheServerHoldsTheDraftToThePhotoPlan(t *testing.T) {
	b := plannedBrief()
	swapped := `{"title":"지어낸 식당 후기","blocks":[{"type":"text","html":"<p>가게 앞 간판이 밝아서 멀리서도 보였어요</p>"},{"type":"image","file":"02_b.jpg"},` +
		`{"type":"text","html":"<p>메뉴판은 벽에 크게 붙어 있었어요</p>"},{"type":"image","file":"05_e.jpg"},` +
		`{"type":"text","html":"<p>지어낸 만두는 주름이 촘촘했어요</p>"},{"type":"image","file":"01_a.jpg"},` +
		`{"type":"text","html":"<p>지어낸 국수는 9,000원이고 국물이 맑았어요</p>"},{"type":"image","file":"03_c.jpg"},{"type":"image","file":"04_d.jpg"},` +
		`{"type":"text","html":"<p>다음에도 또 오고 싶은 곳이었어요 정말 좋았어요</p>"}]}`
	s := &script{answers: map[string][]string{writer.FeatureWrite: {withDepth(swapped, "지어낸 국수", "지어낸 만두")}, writer.FeatureRevise: {plannedDraft}, editor.FeatureReview: {pass()}}}
	res := run(t, s, b)

	write := s.reqs[0]
	for _, want := range []string{"## 사진 배치 계획", `칸 1 외관 · 사진 블록 {"type":"image","file":"02_b.jpg"}`, `칸 2 메뉴판 · 사진 블록 {"type":"image","file":"05_e.jpg"}`,
		"이 사진 블록 바로 뒤에 서버가 메뉴 목록 블록 " + listHTML, `칸 3 음식 · 지어낸 국수 · 사진 블록 {"type":"image","file":"03_c.jpg"}`,
		"  - 3 (파일 이름 03_c.jpg) 분석: 음식 · 지어낸 국수 · 점수 5 · 맑은 국물\n", writer.PlanRule, writer.MenuBoardRule} {
		if !strings.Contains(write.System+write.Prompt, want) {
			t.Fatalf("writer request lacks %q:\n%s", want, write.Prompt)
		}
	}
	if strings.Contains(write.Prompt, "04_d.jpg") || strings.Contains(write.Prompt, "## 사진 (업로드 순서") || len(write.Images) != 4 {
		t.Fatalf("the left-out photo is not the writer's (images %d):\n%s", len(write.Images), write.Prompt)
	}
	if h := res.Report.History[0]; strings.Join(h.FailedChecks, ",") != blocks.CheckPhotoPlanText {
		t.Fatalf("history = %+v", res.Report.History)
	}
	if !strings.Contains(s.reqs[2].Prompt, "4번째 칸(음식 · 지어낸 만두) 사진 곁의 글이 다른 메뉴(지어낸 국수)를 말합니다") {
		t.Fatalf("revise prompt:\n%s", s.reqs[2].Prompt)
	}
	if !strings.Contains(s.reqs[2].Prompt, "사진 배치 계획이 있으면 사진 블록은 그대로 두고 글을 그 칸에 맞게 고치거나 옮기고") {
		t.Fatalf("the fix moves words, not the planned photos:\n%s", s.reqs[2].Prompt)
	}
	if !res.Report.Passed || res.Report.Rounds != 1 {
		t.Fatalf("report = %+v", res.Report)
	}
	var photos []string
	for i, x := range res.Doc.Blocks {
		if blocks.IsPhoto(x.Type) {
			photos = append(photos, x.File)
		}
		if x.File == "05_e.jpg" && res.Doc.Blocks[i+1].HTML != listHTML {
			t.Fatalf("the menu list goes right after the menu board: %+v", res.Doc.Blocks)
		}
	}
	if strings.Join(photos, ",") != "02_b.jpg,05_e.jpg,03_c.jpg,01_a.jpg" {
		t.Fatalf("photos = %v", photos)
	}
	p := res.Report.Plan
	if p == nil || len(p.Slots) != 4 || len(p.Unused) != 1 || p.Unused[0].File != "04_d.jpg" || p.Unused[0].Reason != "점수 낮음(1점, 기준 3점)" {
		t.Fatalf("plan = %+v", p)
	}
	fixes := strings.Join(p.Fixes, "\n")
	if !strings.Contains(fixes, "[1번째 초안] 사진 칸 순서가 계획과 달라 계획 순서로 바로잡았습니다(작가 순서 1→2→4→3).") ||
		!strings.Contains(fixes, "[1번째 초안] 고르지 않은 사진(04_d.jpg)을 뺐습니다.") || strings.Contains(fixes, "메뉴판 목록") || strings.Contains(fixes, "[2번째 초안]") {
		t.Fatalf("fixes = %q", p.Fixes)
	}
	if res.Report.Images.Total != 4 || res.Report.PhotoOrder != nil {
		t.Fatalf("images = %+v, order = %+v", res.Report.Images, res.Report.PhotoOrder)
	}
	for _, f := range res.Report.Checks {
		if f.Code == blocks.CheckPhotoMenuTag {
			t.Fatalf("PHOTO_PLAN_TEXT replaces PHOTO_MENU_TAG: %+v", res.Report.Checks)
		}
	}

	edit := res.Doc
	edit.Blocks = append(edit.Blocks, blocks.Block{Type: blocks.TypeImage, File: "04_d.jpg"})
	c := b.Context()
	c.Plan, c.Edited = nil, true
	doc, notes := blocks.Normalize(edit, c)
	again := Recheck(res.Report, doc, c, notes)
	for _, f := range again.Checks {
		if (f.Code == blocks.CheckImageFiles || f.Code == blocks.CheckAllPhotos) && !f.Pass {
			t.Fatalf("the owner may add a photo the plan left out: %+v", f)
		}
		if f.Code == blocks.CheckPhotoPlanOrder {
			t.Fatalf("an owner's edit is not held to the plan: %+v", again.Checks)
		}
	}
}

/* A rewrite of a draft the owner placed by hand keeps their photos where they are. */
func TestAFeedbackRewriteOfAnOwnersDraftKeepsItsPhotos(t *testing.T) {
	b := plannedBrief()
	mine := `{"title":"t","blocks":[{"type":"text","html":"<p>지어낸 만두부터 먹었어요 주름이 촘촘했어요</p>"},{"type":"image","file":"01_a.jpg"},` +
		`{"type":"image","file":"04_d.jpg"},{"type":"text","html":"<p>지어낸 국수는 국물이 맑았어요 다음에도 오고 싶어요</p>"}],"feedbackNote":"말투만 고침"}`
	s := &script{answers: map[string][]string{writer.FeatureFeedback: {mine}, writer.FeatureRevise: {mine}, editor.FeatureReview: {pass()}}}
	base, _ := writer.Parse(mine)
	res, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), b, base, Report{EditedByOwner: true}, FeedbackRun{FromVersion: 1, Feedback: "말투를 부드럽게"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Report.PlanNote != PlanKept || len(res.Report.Plan.Fixes) != 0 {
		t.Fatalf("plan = %+v, note = %q", res.Report.Plan, res.Report.PlanNote)
	}
	if res.Doc.Blocks[1].File != "01_a.jpg" || res.Doc.Blocks[2].File != "04_d.jpg" {
		t.Fatalf("the owner's photos must stay: %+v", res.Doc.Blocks)
	}
	if !strings.Contains(s.reqs[0].Prompt, "## 사진 (업로드 순서") {
		t.Fatalf("the rewrite sees every photo:\n%s", s.reqs[0].Prompt)
	}
}

/* Without the analysis of every photo there is no plan: the writer places every photo as before, and the report says why. */
func TestNoPlanWithoutAnalysisFallsBackToTheWriter(t *testing.T) {
	b := plannedBrief()
	b.Photos[3].Seen = nil
	b.Plan, b.PlanNote = blocks.BuildPlan(b.Photos, b.Menus)
	s := &script{answers: map[string][]string{writer.FeatureWrite: {goodDraft}, writer.FeatureRevise: {goodDraft}, editor.FeatureReview: {pass()}}}
	res := run(t, s, b)
	if res.Report.Plan != nil || res.Report.PlanNote != "분석이 없는 사진(1장)이 있어 배치 계획 없이 작가가 사진을 모두 보고 배치했습니다." {
		t.Fatalf("plan = %+v, note = %q", res.Report.Plan, res.Report.PlanNote)
	}
	if !strings.Contains(s.reqs[0].Prompt, "## 사진 (업로드 순서") || strings.Contains(s.reqs[0].Prompt, "## 사진 배치 계획") {
		t.Fatalf("writer prompt:\n%s", s.reqs[0].Prompt)
	}
	for _, f := range res.Report.Checks {
		if f.Code == blocks.CheckAllPhotos && f.Name != "사진을 모두 씀" {
			t.Fatalf("all = %+v", f)
		}
	}
}

/*
The photo plan and the owner's extra request go together: the first draft and a rewrite by the
owner's feedback get both, the extra request outside the plan's data, and the report keeps both.
*/
func TestThePlanAndTheExtraRequestTogether(t *testing.T) {
	b := plannedBrief()
	b.Location = "지어낸동"
	b.ExtraRequest = madeUpRequest
	s := &script{answers: map[string][]string{writer.FeatureWrite: {plannedDraft}, editor.FeatureReview: {passWith(true, "지어낸 판단")}}}
	res := run(t, s, b)
	w, e := s.reqs[0].Prompt, s.reqs[1].Prompt
	if !strings.Contains(w, "## 사진 배치 계획") || !strings.Contains(w, "> 주차 되는지 찾아서 한 줄 넣어줘") ||
		strings.Index(w, "# 주인의 추가 요청") < strings.Index(w, "## 사진 배치 계획") || !strings.Contains(e, "# 주인의 추가 요청") {
		t.Fatalf("writer prompt:\n%s", w)
	}
	if !res.Report.Passed || res.Report.Plan == nil || len(res.Report.Plan.Fixes) != 0 || res.Report.ExtraRequest == nil || !res.Report.ExtraRequest.Applied {
		t.Fatalf("report = %+v, plan = %+v", res.Report, res.Report.Plan)
	}

	s = &script{answers: map[string][]string{writer.FeatureFeedback: {strings.TrimSuffix(plannedDraft, "}") + `,"feedbackNote":"말투만 고침"}`},
		editor.FeatureReview: {passWith(false, "지어낸 이유로 뺐어요.")}}}
	again, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), b, res.Doc, res.Report, FeedbackRun{FromVersion: 1, Feedback: "말투를 부드럽게"})
	if err != nil {
		t.Fatal(err)
	}
	f := s.reqs[0].Prompt
	if !strings.Contains(f, "## 사진 배치 계획") || !strings.Contains(f, "> 웨이팅 팁 강조") || strings.Index(f, "# 주인의 추가 요청") > strings.Index(f, "# 주인 의견") {
		t.Fatalf("feedback prompt:\n%s", f)
	}
	if again.Report.Plan == nil || again.Report.PlanNote != "" || again.Report.ExtraRequest == nil || again.Report.ExtraRequest.Applied ||
		again.Report.ExtraRequest.Note != "지어낸 이유로 뺐어요." {
		t.Fatalf("report = %+v, plan = %+v, extra = %+v", again.Report, again.Report.Plan, again.Report.ExtraRequest)
	}
	var photos []string
	for _, x := range again.Doc.Blocks {
		if blocks.IsPhoto(x.Type) {
			photos = append(photos, x.File)
		}
	}
	if strings.Join(photos, ",") != "02_b.jpg,05_e.jpg,03_c.jpg,01_a.jpg" {
		t.Fatalf("photos = %v", photos)
	}
}
