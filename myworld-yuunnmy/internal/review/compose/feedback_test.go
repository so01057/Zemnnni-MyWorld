package compose

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* Made-up owner edit and feedback: nothing real. */
var ownerEdit = blocks.Document{Title: "주인이 고친 제목", Blocks: []blocks.Block{{Type: blocks.TypeImage, File: "01_front.jpg"},
	{Type: blocks.TypeText, HTML: "<p>주인이 직접 고친 지어낸 문단이에요</p>"}, {Type: blocks.TypeImage, File: "02_noodle.png"}}}

const feedbackDraft = `{"title":"지어낸 식당 후기","blocks":[{"type":"image","file":"01_front.jpg"},` +
	`{"type":"text","html":"<p>담백했어요. 국물이 맑고 면이 가늘었어요</p>"},{"type":"image","file":"02_noodle.png"}],` +
	`"webFacts":[{"fact":"지어낸 주차 안내","url":"https://example.com/b"}],"feedbackNote":"국물 이야기를 늘렸고 주소는 규칙대로 쓰지 않았어요."}`

func runFeedback(s *script, b blocks.Brief, prev Report) (Result, error) {
	return RunFeedback(context.Background(), writer.New(s, "model-small", 0), editor.New(s, "model-strong", 0), b, ownerEdit, prev,
		FeedbackRun{FromVersion: 2, LatestVersion: 2, Feedback: "둘째 문단 너무 길어\n국물 얘기 더 해줘"})
}

func TestFeedbackRewritesTheGivenDraftAndKeepsTheRecord(t *testing.T) {
	s := &script{answers: map[string][]string{writer.FeatureFeedback: {feedbackDraft}, editor.FeatureReview: {pass()}},
		web: llm.Result{WebSearches: 1, Sources: []llm.Source{{URL: "https://example.com/b"}}, Queries: []string{"지어낸 식당"}}}
	b := brief(false)
	b.Location = "지어낸동"
	menu := "모름"
	prev := Report{PhotoPlan: []blocks.PhotoNote{{File: "01_front.jpg", Kind: "외관", Note: "지어낸 간판"}, {File: "09_gone.jpg", Kind: "음식", Menu: &menu}},
		Web: WebReport{Facts: []blocks.WebFact{{Fact: "지어낸 영업시간", URL: "https://example.com/a"}}}}
	res, err := runFeedback(s, b, prev)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.features(), ","); got != "review.draft.feedback,review.draft.edit" {
		t.Fatalf("calls = %s", got)
	}
	w := s.reqs[0]
	for _, want := range []string{"# 주인 의견", "> 둘째 문단 너무 길어\n> 국물 얘기 더 해줘\n", "주인이 직접 고친 지어낸 문단이에요", "주인이 고친 제목",
		"규칙이 이긴다", "상세 주소", "마크다운 기호", "시킨 메뉴 목록에 없는 가격", "협찬 문구·협찬 코드를 맨 위가 아닌 자리", "사람이 메뉴를 지정한 사진",
		"- 01_front.jpg: 외관, 지어낸 간판", "- 지어낸 영업시간 (출처: https://example.com/a)", "3번까지 찾아본다", "feedbackNote"} {
		if !strings.Contains(w.Prompt, want) {
			t.Fatalf("feedback prompt lacks %q:\n%s", want, w.Prompt)
		}
	}
	if strings.Contains(w.Prompt, "09_gone.jpg") {
		t.Fatalf("a photo no longer in the review is not in the plan:\n%s", w.Prompt)
	}
	if w.Model != "model-small" || w.WebSearch != writer.WebSearches || len(w.Images) != 1 {
		t.Fatalf("feedback request = model %s, search %d, images %d", w.Model, w.WebSearch, len(w.Images))
	}
	of := res.Report.OwnerFeedback
	if of == nil || of.FromVersion != 2 || of.Feedback != "둘째 문단 너무 길어\n국물 얘기 더 해줘" || of.WriterNote != "국물 이야기를 늘렸고 주소는 규칙대로 쓰지 않았어요." ||
		of.AppliedNote != of.WriterNote+" "+FeedbackVerdictMissing || of.Applied != nil || of.LatestVersion != 2 || of.Branched {
		t.Fatalf("ownerFeedback = %+v", of)
	}
	r := res.Report
	if !r.Passed || r.EditedByOwner || len(r.Web.Facts) != 2 || r.Web.Facts[0].URL != "https://example.com/a" || r.Web.Facts[1].URL != "https://example.com/b" ||
		len(r.PhotoPlan) != 1 || r.Web.Searches != 1 {
		t.Fatalf("report = %+v", r)
	}
	if !strings.Contains(s.reqs[1].Prompt, "지어낸 주차 안내") {
		t.Fatalf("the editor judges the new web fact against the same list:\n%s", s.reqs[1].Prompt)
	}
}

func TestFeedbackGoesThroughTheSameRounds(t *testing.T) {
	s := &script{answers: map[string][]string{writer.FeatureFeedback: {inventedDraft}, writer.FeatureRevise: {goodDraft},
		editor.FeatureReview: {inventedFact(), pass()}}}
	res, err := runFeedback(s, brief(false), Report{})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.features(), ","); got != "review.draft.feedback,review.draft.edit,review.draft.revise,review.draft.edit" {
		t.Fatalf("calls = %s", got)
	}
	if s.reqs[0].WebSearch != 0 || !strings.Contains(s.reqs[0].Prompt, writer.FeedbackNoSearch) {
		t.Fatalf("no location, no search: %d", s.reqs[0].WebSearch)
	}
	r := res.Report
	if !r.Passed || r.Rounds != 1 || r.OwnerFeedback.WriterNote != FeedbackNoteMissing || r.PhotoPlanNote != PhotoPlanMissing || r.PhotoPlan == nil {
		t.Fatalf("report = %+v", r)
	}
}

func TestFailedFeedbackMakesNoVersion(t *testing.T) {
	for name, c := range map[string]struct {
		answer string
		want   string
	}{
		"cut":        {answer: cutAnswer, want: MsgTooLong},
		"unreadable": {answer: "JSON이 아닌 답", want: MsgUnreadable},
	} {
		s := &script{answers: map[string][]string{writer.FeatureFeedback: {c.answer}, editor.FeatureReview: {pass()}}}
		_, err := runFeedback(s, brief(false), Report{})
		if err == nil || Explain(err) != c.want {
			t.Fatalf("%s: err = %v, draftError = %q", name, err, Explain(err))
		}
		if got := strings.Join(s.features(), ","); got != "review.draft.feedback" {
			t.Fatalf("%s: a failed rewrite stops before the editor: %s", name, got)
		}
	}
}

/*
A feedback answer that echoes the saved top (the review's code and a banner from before T-40bg)
still comes back with only the review's code on top: the feedback run adds no sponsor line and
no second banner, and a review without a code gets no banner at all.
*/
func TestFeedbackKeepsOnlyTheCodeOnTop(t *testing.T) {
	code, _ := json.Marshal(madeUpCode)
	echoed := `{"title":"지어낸 식당 후기","blocks":[{"type":"sponsorBanner","code":` + string(code) + `},{"type":"sponsorBanner"},` +
		`{"type":"image","file":"01_front.jpg"},{"type":"text","html":"<p>담백했어요. 국물이 맑고 면이 가늘었어요</p>"},` +
		`{"type":"image","file":"02_noodle.png"}],"feedbackNote":"국물 이야기를 늘렸어요."}`
	for _, sponsored := range []bool{true, false} {
		s := &script{answers: map[string][]string{writer.FeatureFeedback: {echoed}, editor.FeatureReview: {pass()}}}
		res, err := runFeedback(s, brief(sponsored), Report{})
		if err != nil {
			t.Fatal(err)
		}
		banners := 0
		for _, b := range res.Doc.Blocks {
			if b.Type == blocks.TypeSponsorBanner {
				banners++
			}
			if strings.Contains(b.HTML+b.Text, "협찬") {
				t.Fatalf("sponsored %v: no sponsor line is added: %+v", sponsored, res.Doc.Blocks)
			}
		}
		if sponsored && (banners != 1 || res.Doc.Blocks[0].Code != madeUpCode || res.Doc.Blocks[0].CodeSummary == nil || len(res.Doc.Blocks) != 4) {
			t.Fatalf("sponsored: the code alone stays first: %+v", res.Doc.Blocks)
		}
		if !sponsored && (banners != 0 || len(res.Doc.Blocks) != 3) {
			t.Fatalf("no code, no banner: %+v", res.Doc.Blocks)
		}
		if !res.Report.Passed {
			t.Fatalf("sponsored %v: report = %+v", sponsored, res.Report)
		}
	}
}
