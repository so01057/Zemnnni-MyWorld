package compose

import (
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* fivePhotos is a made-up review of five photos uploaded dish first, the store front last. */
func fivePhotos() blocks.Brief {
	b := brief(false)
	b.Menus = []blocks.Menu{{Name: "지어낸 국수"}, {Name: "지어낸 만두"}}
	b.Photos = []blocks.Photo{{File: "01_a.jpg", JPEG: []byte{1}}, {File: "02_b.jpg", Menu: "지어낸 만두", JPEG: []byte{2}},
		{File: "03_c.jpg", JPEG: []byte{3}}, {File: "04_d.jpg", Menu: blocks.NoMenu, JPEG: []byte{4}}, {File: "05_e.jpg", JPEG: []byte{5}}}
	return b
}

/* draftOf is a draft that shows the photos in the given order, each beside words about it; a dish's photo gets a second, longer block (deep). */
func draftOf(plan string, files ...string) string {
	words := map[string]string{
		"05_e.jpg": "가게 앞 간판이 크고 밝아서 멀리서도 눈에 띄었어요",
		"04_d.jpg": "안쪽은 나무 탁자가 길게 놓여 있고 조명이 은은했어요",
		"01_a.jpg": "지어낸 국수는 맑은 국물에 가는 면이 담겨 나왔어요",
		"02_b.jpg": "지어낸 만두는 주름이 촘촘하고 노릇하게 구워져 나왔어요",
		"03_c.jpg": "마지막으로 나온 접시도 깔끔하게 담겨 있었어요",
	}
	dish := map[string]string{"01_a.jpg": "지어낸 국수", "02_b.jpg": "지어낸 만두"}
	var bs []string
	for _, f := range files {
		bs = append(bs, `{"type":"image","file":"`+f+`"}`, `{"type":"text","html":"<p>`+words[f]+`</p>"}`)
		if m, ok := dish[f]; ok {
			bs = append(bs, `{"type":"text","html":"<p>`+deep(m)+`</p>"}`)
		}
	}
	return `{"title":"지어낸 식당 후기",` + plan + `"blocks":[` + strings.Join(bs, ",") + `],"webFacts":[]}`
}

const madePlan = `"photoPlan":[{"file":"05_e.jpg","kind":"외관","menu":null,"note":"밝은 간판"},` +
	`{"file":"04_d.jpg","kind":"내부","menu":null,"note":"나무 탁자"},{"file":"01_a.jpg","kind":"음식","menu":"지어낸 국수","note":"맑은 국물"},` +
	`{"file":"02_b.jpg","kind":"음식","menu":"지어낸 만두","note":"노릇한 겉면"},{"file":"03_c.jpg","kind":"음식","menu":"모름","note":"작은 접시"},` +
	`{"file":"99_x.jpg","kind":"음식","menu":"지어낸 국수","note":"없는 사진"}],`

func pairIssue() string {
	return `{"items":[{"item":1,"pass":true,"issues":[]},{"item":2,"pass":true,"issues":[]},{"item":3,"pass":false,"issues":["6번 블록: 01_a.jpg 곁 글이 다른 메뉴 이야기"]},` +
		`{"item":4,"pass":true,"issues":[]},{"item":5,"pass":true,"issues":[]}]}`
}

func TestTheWriterPlacesPhotosByTheFlowAndTheFixesKeepItsOrder(t *testing.T) {
	flow := []string{"05_e.jpg", "04_d.jpg", "01_a.jpg", "02_b.jpg", "03_c.jpg"}
	s := &script{answers: map[string][]string{
		writer.FeatureWrite:  {draftOf(madePlan, flow...)},
		writer.FeatureRevise: {draftOf(`"photoPlan":[],`, flow...)},
		editor.FeatureReview: {pairIssue(), pass()},
	}}
	res := run(t, s, fivePhotos())
	if got := strings.Join(s.features(), ","); got != "review.draft.write,review.draft.edit,review.draft.revise,review.draft.edit" {
		t.Fatalf("calls = %s", got)
	}

	write := s.reqs[0]
	for _, want := range []string{"사진 목록의 순서는 업로드 순서일 뿐 의미가 없다", "글 흐름에 맞게 다시 배치한다",
		"외관·간판 → 매장 내부·분위기 → 메뉴판 → 밑반찬 → 시킨 메뉴 순서대로 음식 → 메뉴 모름 음식(디저트·음료 등) → 기타", "세 단계로 일한다", `알 수 없으면 "모름"`,
		"다른 메뉴 이야기를 그 사진 곁에 쓰지 않는다", "메뉴 이름을 지어 붙이지 않는다", "그 지정이 이긴다", `"photoPlan":[{"file":`,
		"사람이 메뉴를 지정한 사진은 그 메뉴 문단 곁에", `"메뉴 아님"으로 지정한 사진은 매장·분위기 쪽에 둔다`} {
		if !strings.Contains(write.System, want) {
			t.Fatalf("writer system lacks %q:\n%s", want, write.System)
		}
	}
	if strings.Contains(write.System, "주어진 순서대로") || strings.Contains(write.Prompt, "이 순서대로") ||
		!strings.Contains(write.Prompt, "## 사진 (업로드 순서, 배치는 작가가 글 흐름에 맞게 정함") {
		t.Fatalf("the writer must not be told to keep the upload order:\n%s", write.Prompt)
	}

	plan := "## 작가가 사진을 보고 파악한 것"
	review := s.reqs[1].Prompt
	if !strings.Contains(review, plan) || !strings.Contains(review, "- 05_e.jpg: 외관, 밝은 간판\n") ||
		!strings.Contains(review, "- 01_a.jpg: 음식, 메뉴 지어낸 국수, 맑은 국물\n") || !strings.Contains(review, "- 03_c.jpg: 음식, 메뉴 모름, 작은 접시\n") ||
		strings.Contains(review, "99_x.jpg") {
		t.Fatalf("the editor must read the writer's photo plan:\n%s", review)
	}
	if es := editor.System(blocks.Concept{}); !strings.Contains(es, "작가가 사진을 보고 파악한 것") || !strings.Contains(es, "순서를 바꾸라고 하지 않는다") {
		t.Fatalf("the editor checklist must judge words against the plan and keep the order:\n%s", es)
	}

	revise := s.reqs[2].Prompt
	if !strings.Contains(revise, plan) || !strings.Contains(revise, writer.KeepOrder) || !strings.Contains(revise, "그 사진 블록만 맞는 메뉴 문단 곁으로 옮기고") {
		t.Fatalf("the fix must keep the order and move only the mismatched photo:\n%s", revise)
	}

	r := res.Report
	if len(r.PhotoPlan) != 5 || r.PhotoPlan[0].File != "05_e.jpg" || r.PhotoPlan[0].Menu != nil || *r.PhotoPlan[4].Menu != blocks.MenuUnknown ||
		r.PhotoPlanNote != "" || r.PhotoOrder != nil {
		t.Fatalf("report = %+v", r)
	}
	var got []string
	for _, b := range res.Doc.Blocks {
		if b.Type == blocks.TypeImage {
			got = append(got, b.File)
		}
	}
	if strings.Join(got, ",") != strings.Join(flow, ",") {
		t.Fatalf("draft photos = %v, want the writer's order %v", got, flow)
	}
}

func TestMenuFillKeepsTheOrderToo(t *testing.T) {
	p, err := writer.MenusPrompt(fivePhotos(), blocks.Document{Title: "t", Blocks: []blocks.Block{{Type: blocks.TypeText, HTML: "<p>가</p>"}}}, []string{"지어낸 국수"})
	if err != nil || !strings.Contains(p, writer.KeepOrder) || !strings.Contains(p, "photoPlan과 webFacts는 빈 배열") {
		t.Fatalf("prompt = %s, %v", p, err)
	}
}

func TestADraftInUploadOrderIsMarkedButNotFailed(t *testing.T) {
	upload := []string{"01_a.jpg", "02_b.jpg", "03_c.jpg", "04_d.jpg", "05_e.jpg"}
	s := &script{answers: map[string][]string{writer.FeatureWrite: {draftOf("", upload...)}, editor.FeatureReview: {pass()}}}
	res := run(t, s, fivePhotos())
	r := res.Report
	if r.PhotoOrder == nil || !r.PhotoOrder.SameAsUpload || r.PhotoPlanNote != PhotoPlanMissing || r.PhotoPlan == nil || len(r.PhotoPlan) != 0 || !r.Passed {
		t.Fatalf("report = %+v", r)
	}

	b := fivePhotos()
	b.Photos = b.Photos[:4]
	s = &script{answers: map[string][]string{writer.FeatureWrite: {draftOf(`"photoPlan":"모름",`, upload[:4]...)}, editor.FeatureReview: {pass()}}}
	if r := run(t, s, b).Report; r.PhotoOrder != nil || r.PhotoPlanNote != PhotoPlanMissing {
		t.Fatalf("four photos in upload order, and a plan that is no list, only lose the plan: %+v", r)
	}

	moved := append([]blocks.Block{}, res.Doc.Blocks...)
	moved[0], moved[3] = moved[3], moved[0]
	c := fivePhotos().Context()
	if r := Recheck(res.Report, blocks.Document{Title: "t", Blocks: moved}, c, nil); r.PhotoOrder != nil || len(r.PhotoPlan) != 0 {
		t.Fatalf("an owner who reorders the photos clears the mark: %+v", r)
	}
	if r := Recheck(Report{}, res.Doc, c, nil); r.PhotoOrder == nil || r.PhotoPlan == nil {
		t.Fatalf("recheck marks upload order and keeps an empty plan a list: %+v", r)
	}
}

/*
A writer's photo plan that names a dish other than the owner's tag must not reach the saved report
or the editor: the tag wins, a NoMenu photo loses its dish, and an analysed photo is read from its
analysis instead of the writer's note.
*/
func TestTheOwnersTagAndTheAnalysisOverrideTheWritersPlan(t *testing.T) {
	b := fivePhotos()
	b.Photos[0].Seen = &blocks.PhotoInsight{Kind: "음식", Menu: "지어낸 국수", Score: 5, Note: "맑은 국물"}
	wrong := `"photoPlan":[{"file":"01_a.jpg","kind":"외관","menu":null,"note":"작가가 잘못 봄"},` +
		`{"file":"02_b.jpg","kind":"음식","menu":"지어낸 국수","note":"노릇한 겉면"},` +
		`{"file":"04_d.jpg","kind":"음식","menu":"지어낸 국수","note":"나무 탁자"},{"file":"03_c.jpg","kind":"음식","menu":"모름","note":"작은 접시"}],`
	flow := []string{"05_e.jpg", "04_d.jpg", "01_a.jpg", "02_b.jpg", "03_c.jpg"}
	s := &script{answers: map[string][]string{writer.FeatureWrite: {draftOf(wrong, flow...)}, editor.FeatureReview: {pass()}}}
	res := run(t, s, b)
	plan := res.Report.PhotoPlan
	if len(plan) != 4 {
		t.Fatalf("plan = %+v", plan)
	}
	a, tagged, none, unknown := plan[0], plan[1], plan[2], plan[3]
	if a.File != "01_a.jpg" || a.Source != blocks.NoteByAnalysis || a.Kind != "음식" || *a.Menu != "지어낸 국수" || a.Score != 5 || a.Note != "맑은 국물" {
		t.Fatalf("an analysed photo must come from its analysis: %+v", a)
	}
	if tagged.File != "02_b.jpg" || tagged.Source != blocks.NoteByWriter || *tagged.Menu != "지어낸 만두" || tagged.Kind != "음식" {
		t.Fatalf("the owner's dish must replace the writer's: %+v", tagged)
	}
	if none.File != "04_d.jpg" || none.Menu != nil || none.Kind != "기타" {
		t.Fatalf("a NoMenu photo must lose the writer's dish: %+v", none)
	}
	if unknown.File != "03_c.jpg" || *unknown.Menu != blocks.MenuUnknown {
		t.Fatalf("an untagged photo keeps the writer's note: %+v", unknown)
	}
	review := s.reqs[1].Prompt
	if !strings.Contains(review, "- 02_b.jpg: 음식, 메뉴 지어낸 만두, 노릇한 겉면\n") || !strings.Contains(review, "- 04_d.jpg: 기타, 나무 탁자\n") ||
		!strings.Contains(review, "- 01_a.jpg: 음식, 메뉴 지어낸 국수, 점수 5, 맑은 국물\n") || strings.Contains(review, "작가가 잘못 봄") ||
		strings.Contains(review, "- 02_b.jpg: 음식, 메뉴 지어낸 국수") {
		t.Fatalf("the editor must read the owner's dishes only:\n%s", review)
	}
	if !strings.Contains(s.reqs[0].Prompt, "1 (파일 이름 01_a.jpg) 분석: 음식 · 지어낸 국수 · 점수 5 · 맑은 국물") {
		t.Fatalf("writer prompt:\n%s", s.reqs[0].Prompt)
	}
}

func TestAnAnalysedPhotoTheWriterLeftOutStillGetsItsNote(t *testing.T) {
	b := fivePhotos()
	b.Photos[4].Seen = &blocks.PhotoInsight{Kind: "외관", Score: 3, Note: "밝은 간판"}
	b.Photos[2].Seen = &blocks.PhotoInsight{Kind: "음식", Score: 2}
	upload := []string{"01_a.jpg", "02_b.jpg", "03_c.jpg", "04_d.jpg", "05_e.jpg"}
	s := &script{answers: map[string][]string{writer.FeatureWrite: {draftOf(`"photoPlan":[],`, upload...)}, editor.FeatureReview: {pass()}}}
	r := run(t, s, b).Report
	if len(r.PhotoPlan) != 2 || r.PhotoPlan[0].File != "03_c.jpg" || *r.PhotoPlan[0].Menu != blocks.MenuUnknown || r.PhotoPlan[1].Menu != nil ||
		r.PhotoPlanNote != "" {
		t.Fatalf("plan = %+v, note %q", r.PhotoPlan, r.PhotoPlanNote)
	}
}

/*
A version rewritten from the owner's feedback carries the earlier version's plan, but the plan it
saves and gives the writer and the editor follows the photos now: the analysis of an analysed
photo, the owner's tag over a dish the earlier writer named, and an analysed photo the earlier
plan left out.
*/
func TestFeedbackPlanFollowsTheAnalysisAndTheOwnersTagNow(t *testing.T) {
	b := fivePhotos()
	b.Photos[0].Seen = &blocks.PhotoInsight{Kind: "음식", Menu: "지어낸 국수", Score: 4, Note: "맑은 국물"}
	b.Photos[4].Seen = &blocks.PhotoInsight{Kind: "외관", Score: 3, Note: "밝은 간판"}
	noodle := "지어낸 국수"
	prev := Report{PhotoPlan: []blocks.PhotoNote{{File: "01_a.jpg", Kind: "외관", Note: "앞 버전 작가가 잘못 봄", Source: blocks.NoteByWriter},
		{File: "02_b.jpg", Kind: "음식", Menu: &noodle, Note: "노릇한 겉면", Source: blocks.NoteByWriter},
		{File: "04_d.jpg", Kind: "음식", Menu: &noodle, Note: "나무 탁자", Source: blocks.NoteByWriter}}}
	answer := `{"title":"지어낸 식당 후기","blocks":[{"type":"image","file":"05_e.jpg"},{"type":"text","html":"<p>지어낸 문단이에요</p>"},` +
		`{"type":"image","file":"01_a.jpg"},{"type":"image","file":"02_b.jpg"},{"type":"image","file":"03_c.jpg"},{"type":"image","file":"04_d.jpg"}],` +
		`"webFacts":[],"feedbackNote":"지어낸 고친 설명"}`
	s := &script{answers: map[string][]string{writer.FeatureFeedback: {answer}, editor.FeatureReview: {pass(), pass(), pass()},
		writer.FeatureRevise: {answer, answer}, writer.FeatureMenus: {answer}}}
	res, err := runFeedback(s, b, prev)
	if err != nil {
		t.Fatal(err)
	}
	plan := res.Report.PhotoPlan
	if len(plan) != 4 {
		t.Fatalf("plan = %+v", plan)
	}
	a, tagged, none, front := plan[0], plan[1], plan[2], plan[3]
	if a.File != "01_a.jpg" || a.Source != blocks.NoteByAnalysis || a.Kind != "음식" || *a.Menu != "지어낸 국수" || a.Score != 4 {
		t.Fatalf("an analysed photo must come from its analysis now: %+v", a)
	}
	if tagged.File != "02_b.jpg" || *tagged.Menu != "지어낸 만두" || tagged.Kind != "음식" {
		t.Fatalf("the owner's dish must replace the earlier writer's: %+v", tagged)
	}
	if none.File != "04_d.jpg" || none.Menu != nil || none.Kind != "기타" {
		t.Fatalf("a NoMenu photo must lose the earlier writer's dish: %+v", none)
	}
	if front.File != "05_e.jpg" || front.Source != blocks.NoteByAnalysis || front.Note != "밝은 간판" {
		t.Fatalf("an analysed photo the earlier plan left out must be added: %+v", front)
	}
	for i, req := range s.reqs {
		if strings.Contains(req.Prompt, "앞 버전 작가가 잘못 봄") || strings.Contains(req.Prompt, "- 02_b.jpg: 음식, 메뉴 지어낸 국수") {
			t.Fatalf("request %d (%s) still carries the earlier writer's reading:\n%s", i, req.Feature, req.Prompt)
		}
	}
}
