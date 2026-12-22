package compose

import (
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* styleIssue is an editor answer with one item 3 issue in the {block, problem, fix} shape (T-40cu). */
func styleIssue() string {
	return `{"items":[{"item":1,"pass":true,"issues":[]},{"item":2,"pass":true,"issues":[]},` +
		`{"item":3,"pass":false,"issues":[{"block":"2번 블록","problem":"'면이 가늘었어요' 줄이 가이드 길이보다 김","fix":"가이드 줄 길이에 맞게 끊기"}]},` +
		`{"item":4,"pass":true,"issues":[]},{"item":5,"pass":true,"issues":[]}]}`
}

func TestThreeFixRoundsPassOnTheLastReview(t *testing.T) {
	s := &script{answers: map[string][]string{
		writer.FeatureWrite:  {inventedDraft},
		writer.FeatureRevise: {inventedDraft, inventedDraft, goodDraft},
		editor.FeatureReview: {inventedFact(), styleIssue(), styleIssue(), pass()},
	}}
	res := run(t, s, brief(false))
	want := "review.draft.write,review.draft.edit,review.draft.revise,review.draft.edit,review.draft.revise,review.draft.edit,review.draft.revise,review.draft.edit"
	if got := strings.Join(s.features(), ","); got != want || len(s.reqs) != MaxCalls-1-FormatRetries {
		t.Fatalf("calls = %s", got)
	}
	r := res.Report
	if !r.Passed || r.Rounds != 3 || len(r.History) != 4 || len(r.Remaining) != 0 {
		t.Fatalf("report = %+v", r)
	}
	if h := r.History[1].Issues; len(h) != 1 || h[0] != "[3. 말투 가이드·컨셉·글 구성과 어긋나는가] 2번 블록: '면이 가늘었어요' 줄이 가이드 길이보다 김"+editor.IssueFix+"가이드 줄 길이에 맞게 끊기" {
		t.Fatalf("round 2 issues = %q", h)
	}
	if strings.Contains(s.reqs[1].Prompt, "# 앞 검수에서 작가에게 고치라고 한 지적") {
		t.Fatal("the first review has no earlier issues")
	}
	second, last := s.reqs[3].Prompt, s.reqs[7].Prompt
	if !strings.Contains(second, "# 앞 검수에서 작가에게 고치라고 한 지적") || !strings.Contains(second, "웨이팅 30분") || !strings.Contains(second, editor.EarlierRule) {
		t.Fatalf("the second review must see what the fix was asked:\n%s", second)
	}
	if !strings.Contains(last, "고칠 방향: 가이드 줄 길이에 맞게 끊기") || strings.Contains(last, "웨이팅 30분") {
		t.Fatalf("the last review sees only the issues of the fix before it:\n%s", last)
	}
	if fix := s.reqs[6].Prompt; !strings.Contains(fix, writer.ReviseStyleRule) || !strings.Contains(fix, "고칠 방향: 가이드 줄 길이에 맞게 끊기") {
		t.Fatalf("the third fix prompt:\n%s", fix)
	}
}

func TestThreeFixRoundsAreCountedAndCosted(t *testing.T) {
	f, store, rec, res, err := runSSE(t, inventedDraft, inventedFact(), inventedDraft, inventedFact(), inventedDraft, inventedFact(), inventedDraft, inventedFact())
	if err != nil {
		t.Fatal(err)
	}
	r := res.Report
	if f.served != MaxCalls-1-FormatRetries || r.Passed || r.Rounds != MaxRounds || len(r.History) != MaxRounds+1 || len(r.Remaining) != 1 {
		t.Fatalf("served %d, report = %+v", f.served, r)
	}
	if got := strings.Join(store.statuses, ","); got != "DONE,DONE,DONE,DONE,DONE,DONE,DONE,DONE" {
		t.Fatalf("statuses = %s", got)
	}
	u := rec.Usage()
	steps := make([]string, 0, len(u.Calls))
	for _, c := range u.Calls {
		steps = append(steps, c.Step)
	}
	want := "review.draft.write,review.draft.edit,review.draft.revise,review.draft.edit,review.draft.revise,review.draft.edit,review.draft.revise,review.draft.edit"
	if strings.Join(steps, ",") != want || u.Total.InputTokens != 800 || u.Total.OutputTokens != 2400 || u.Total.APICalls != 8 || u.Total.FailedCalls != 0 {
		t.Fatalf("usage = %+v", u)
	}
	if u.Calls[6].Status == llm.CallFailed {
		t.Fatalf("the third fix is a done call: %+v", u.Calls[6])
	}
}
