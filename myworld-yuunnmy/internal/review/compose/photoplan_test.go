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

/* draftOf is a draft that shows the photos in the given order, each beside words about it. */
func draftOf(plan string, files ...string) string {
	words := map[string]string{
		"05_e.jpg": "가게 앞 간판이 크고 밝아서 멀리서도 눈에 띄었어요",
		"04_d.jpg": "안쪽은 나무 탁자가 길게 놓여 있고 조명이 은은했어요",
		"01_a.jpg": "지어낸 국수는 맑은 국물에 가는 면이 담겨 나왔어요",
		"02_b.jpg": "지어낸 만두는 주름이 촘촘하고 노릇하게 구워져 나왔어요",
		"03_c.jpg": "마지막으로 나온 접시도 깔끔하게 담겨 있었어요",
	}
	var bs []string
	for _, f := range files {
		bs = append(bs, `{"type":"image","file":"`+f+`"}`, `{"type":"text","html":"<p>`+words[f]+`</p>"}`)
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
		"외관·간판 → 매장 내부·분위기 → 메뉴판 → 시킨 메뉴 순서대로 음식 → 디저트·마무리", "세 단계로 일한다", `알 수 없으면 "모름"`,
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
	if es := editor.System(blocks.Concept{}); !strings.Contains(es, "작가가 사진을 보고 파악한 것") || !strings.Contains(es, "업로드 순서로 되돌리라고 하지 않는다") {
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
	moved[0], moved[2] = moved[2], moved[0]
	c := fivePhotos().Context()
	if r := Recheck(res.Report, blocks.Document{Title: "t", Blocks: moved}, c, nil); r.PhotoOrder != nil || len(r.PhotoPlan) != 0 {
		t.Fatalf("an owner who reorders the photos clears the mark: %+v", r)
	}
	if r := Recheck(Report{}, res.Doc, c, nil); r.PhotoOrder == nil || r.PhotoPlan == nil {
		t.Fatalf("recheck marks upload order and keeps an empty plan a list: %+v", r)
	}
}
