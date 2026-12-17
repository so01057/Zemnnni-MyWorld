package compose

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/*
script is a fake Claude: each feature answers from its own queue, the last answer repeating.
Every request is kept so the tests can read the prompts.
*/
type script struct {
	mu      sync.Mutex
	answers map[string][]string
	reqs    []llm.Request
}

func (s *script) Generate(_ context.Context, r llm.Request) (llm.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = append(s.reqs, r)
	q := s.answers[r.Feature]
	if len(q) == 0 {
		return llm.Result{}, errors.New("no answer for " + r.Feature)
	}
	a := q[0]
	if len(q) > 1 {
		s.answers[r.Feature] = q[1:]
	}
	return llm.Result{Text: a, Model: r.Model, Backend: llm.BackendAPI}, nil
}

func (s *script) features() []string {
	var out []string
	for _, r := range s.reqs {
		out = append(out, r.Feature)
	}
	return out
}

/* Made-up review: no real shop, memo or photo. */
func brief(sponsored bool) blocks.Brief {
	return blocks.Brief{GuideVersion: 3, Guide: "## 글 구성 순서\n- 지어낸 가이드", StoreName: "지어낸 식당",
		Memo:      []blocks.MemoLine{{Label: "메뉴", Value: "가상 국수"}, {Label: "맛", Value: "담백함"}},
		Sponsored: sponsored, Photos: []blocks.Photo{{File: "01_front.jpg", Caption: "가게 앞"}, {File: "02_noodle.png"}}}
}

const goodDraft = "```json\n" + `{"title":"지어낸 식당 후기","blocks":[{"type":"image","file":"01_front.jpg"},` +
	`{"type":"text","html":"<p>담백했어요</p>"},{"type":"image","file":"02_noodle.png"}]}` + "\n```"

const inventedDraft = `{"title":"지어낸 식당 후기","blocks":[{"type":"image","file":"01_front.jpg"},` +
	`{"type":"text","html":"<p>웨이팅 30분이었어요</p>"},{"type":"image","file":"02_noodle.png"}]}`

const missingPhotoDraft = `{"title":"t","blocks":[{"type":"image","file":"01_front.jpg"},{"type":"text","html":"<p onclick=\"x\">담백</p>"}]}`

func pass() string {
	return `{"items":[{"item":1,"pass":true,"issues":[]},{"item":2,"pass":true,"issues":[]},{"item":3,"pass":true,"issues":[]},` +
		`{"item":4,"pass":true,"issues":[]},{"item":5,"pass":true,"issues":[]}]}`
}

func inventedFact() string {
	return `좋아요. {"items":[{"item":1,"pass":true,"issues":[]},{"item":2,"pass":false,"issues":["2번 블록: 메모에 없는 '웨이팅 30분'"]},` +
		`{"item":3,"pass":true,"issues":[]},{"item":4,"pass":true,"issues":[]},{"item":5,"pass":true,"issues":[]}]}`
}

func run(t *testing.T, s *script, b blocks.Brief) Result {
	t.Helper()
	res, err := Run(context.Background(), writer.New(s, "model-small"), editor.New(s, "model-strong"), b)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestNoIssuesNeedsNoFix(t *testing.T) {
	s := &script{answers: map[string][]string{writer.FeatureWrite: {goodDraft}, editor.FeatureReview: {pass()}}}
	res := run(t, s, brief(false))
	if got := strings.Join(s.features(), ","); got != "review.draft.write,review.draft.edit" {
		t.Fatalf("calls = %s", got)
	}
	r := res.Report
	if !r.Passed || r.Rounds != 0 || len(r.Remaining) != 0 || len(r.History) != 1 || len(r.Checklist) != 5 || len(r.Checks) != 5 ||
		r.WriterModel != "model-small" || r.EditorModel != "model-strong" || res.Doc.Title != "지어낸 식당 후기" || len(res.Doc.Blocks) != 3 {
		t.Fatalf("result = %+v", res)
	}
	if s.reqs[0].Model != "model-small" || s.reqs[1].Model != "model-strong" {
		t.Fatalf("models = %s, %s", s.reqs[0].Model, s.reqs[1].Model)
	}
}

func TestOneFixThenPass(t *testing.T) {
	s := &script{answers: map[string][]string{
		writer.FeatureWrite:  {inventedDraft},
		writer.FeatureRevise: {goodDraft},
		editor.FeatureReview: {inventedFact(), pass()},
	}}
	res := run(t, s, brief(false))
	if got := strings.Join(s.features(), ","); got != "review.draft.write,review.draft.edit,review.draft.revise,review.draft.edit" {
		t.Fatalf("calls = %s", got)
	}
	if !res.Report.Passed || res.Report.Rounds != 1 || len(res.Report.History) != 2 || len(res.Report.History[0].Issues) != 1 {
		t.Fatalf("report = %+v", res.Report)
	}
	revise := s.reqs[2].Prompt
	if !strings.Contains(revise, "웨이팅 30분") || !strings.Contains(revise, "지적된 부분만 고치고") || !strings.Contains(revise, `"html": "<p>웨이팅 30분이었어요</p>"`) {
		t.Fatalf("revise prompt:\n%s", revise)
	}
	if strings.Contains(blocks.PlainText(res.Doc.Blocks[1].HTML), "웨이팅") {
		t.Fatalf("the fixed draft must be kept: %+v", res.Doc)
	}
}

func TestIssuesLeftAfterTwoRoundsStayInTheReport(t *testing.T) {
	s := &script{answers: map[string][]string{
		writer.FeatureWrite:  {inventedDraft},
		writer.FeatureRevise: {inventedDraft},
		editor.FeatureReview: {inventedFact()},
	}}
	res := run(t, s, brief(false))
	if len(s.reqs) != MaxCalls || MaxCalls != 6 {
		t.Fatalf("calls = %v", s.features())
	}
	r := res.Report
	if r.Passed || r.Rounds != 2 || len(r.History) != 3 || len(r.Remaining) != 1 || !strings.Contains(r.Remaining[0], "웨이팅") ||
		r.Checklist[1].Pass || r.Checklist[1].Name != editor.Checklist[1] {
		t.Fatalf("report = %+v", r)
	}
}

func TestServerChecksAreFixedLikeEditorIssues(t *testing.T) {
	s := &script{answers: map[string][]string{
		writer.FeatureWrite:  {missingPhotoDraft},
		writer.FeatureRevise: {goodDraft},
		editor.FeatureReview: {pass()},
	}}
	res := run(t, s, brief(true))
	first := s.reqs[1].Prompt
	if !strings.Contains(first, "사진을 모두 씀: 문제") || !strings.Contains(first, "허용한 서식만: 문제") || !strings.Contains(first, "협찬 문구가 맨 위: 통과") {
		t.Fatalf("the editor must see the server checks:\n%s", first)
	}
	if h := res.Report.History[0]; strings.Join(h.FailedChecks, ",") != "ALLOWED_FORMAT,ALL_PHOTOS_USED" {
		t.Fatalf("history = %+v", res.Report.History)
	}
	if !strings.Contains(s.reqs[2].Prompt, "02_noodle.png") || !strings.Contains(s.reqs[2].Prompt, "서버 검사") {
		t.Fatalf("revise prompt:\n%s", s.reqs[2].Prompt)
	}
	if !res.Report.Passed || res.Doc.Blocks[0] != blocks.SponsorBlock(blocks.DefaultSponsorText) || len(res.Doc.Blocks) != 4 {
		t.Fatalf("result = %+v", res)
	}
}

func TestPromptsForbidInventedFacts(t *testing.T) {
	b := brief(true)
	for name, p := range map[string]string{"writer system": writer.System(), "editor system": editor.System()} {
		if !strings.Contains(p, "메모에 없는") || !strings.Contains(p, "<b>") {
			t.Fatalf("%s must forbid facts outside the memo and list the allowed HTML:\n%s", name, p)
		}
	}
	p := writer.Prompt(b)
	if !strings.Contains(p, "- 메뉴: 가상 국수") || !strings.Contains(p, "1. 01_front.jpg — 설명: 가게 앞") || !strings.Contains(p, blocks.DefaultSponsorText) {
		t.Fatalf("writer prompt:\n%s", p)
	}
}

func TestUnreadableAnswersFail(t *testing.T) {
	s := &script{answers: map[string][]string{writer.FeatureWrite: {"초안을 못 썼어요"}}}
	if _, err := Run(context.Background(), writer.New(s, "m"), editor.New(s, "m"), brief(false)); err == nil {
		t.Fatal("a writer answer without JSON must fail")
	}
	s = &script{answers: map[string][]string{writer.FeatureWrite: {goodDraft}, editor.FeatureReview: {`{"items":[{"item":1,"pass":true}]}`}}}
	if _, err := Run(context.Background(), writer.New(s, "m"), editor.New(s, "m"), brief(false)); err == nil || !strings.Contains(err.Error(), "2번") {
		t.Fatalf("an editor answer missing items must fail: %v", err)
	}
}

func TestRecheckAfterAnOwnerEdit(t *testing.T) {
	prev := Report{Rounds: 1, Checklist: []editor.Item{{Item: 2, Name: "x", Issues: []string{"옛 지적"}}}}
	doc := blocks.Document{Title: "t", Blocks: []blocks.Block{{Type: blocks.TypeImage, File: "01_front.jpg"}}}
	r := Recheck(prev, doc, brief(false).Context(), nil)
	if !r.EditedByOwner || r.Passed || len(r.Remaining) != 1 || !strings.Contains(r.Remaining[0], "02_noodle.png") || r.Rounds != 1 {
		t.Fatalf("recheck = %+v", r)
	}
}
