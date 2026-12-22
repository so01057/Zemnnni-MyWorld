package compose

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* noodleBrief is brief(false) with one made-up ordered dish. */
func noodleBrief() blocks.Brief {
	b := brief(false)
	b.Menus = []blocks.Menu{{Name: "가상 국수"}}
	return b
}

/* deepNoodles is inventedDraft with two long blocks about 가상 국수 (blocks 4 and 5), so MENU_DEPTH passes. */
var deepNoodles = withDepth(inventedDraft, "가상 국수", "가상 국수")

/* shortenDish is a fix answer that takes blocks 4 and 5 down to one short line each: MENU_DEPTH breaks. */
const shortenDish = `{"edits":[{"op":"replace","at":4,"block":{"type":"text","html":"<p>가상 국수가 나왔어요</p>"}},` +
	`{"op":"replace","at":5,"block":{"type":"text","html":"<p>가상 국수 좋았어요</p>"}}]}`

/*
A fix that cuts a dish's words under MENU_DEPTH (T-40cw, v9): the next review's issues lead with the
broken check marked BrokenByFixMark, the next fix reads it first, and when that fix puts the words
back the draft passes with no brokenByFix left.
*/
func TestAFixThatBreaksMenuDepthLeadsTheNextRound(t *testing.T) {
	restore := `{"edits":[{"op":"replace","at":4,"block":{"type":"text","html":"<p>` + deep("가상 국수") + `</p>"}}]}`
	s := &script{answers: map[string][]string{
		writer.FeatureWrite:  {deepNoodles},
		writer.FeatureRevise: {shortenDish, restore},
		editor.FeatureReview: {styleIssue(), styleIssue(), pass()},
	}}
	res := run(t, s, noodleBrief())
	r := res.Report
	if !r.Passed || r.BrokenByFix != nil || len(r.History) != 3 {
		t.Fatalf("report = %+v", r)
	}
	if h := r.History[0]; len(h.BrokenChecks) != 0 || len(h.FailedChecks) != 0 {
		t.Fatalf("the first draft broke nothing: %+v", h)
	}
	h := r.History[1]
	if strings.Join(h.BrokenChecks, ",") != blocks.CheckMenuDepth || len(h.Issues) != 2 ||
		!strings.HasPrefix(h.Issues[0], BrokenByFixMark+"[서버 검사: 시킨 메뉴 설명 2블록 이상]") {
		t.Fatalf("round 2 = %+v", h)
	}
	fix := s.reqs[4].Prompt
	list := fix[strings.Index(fix, "# 편집장 지적\n"):]
	if !strings.HasPrefix(list, "# 편집장 지적\n- "+BrokenByFixMark) {
		t.Fatalf("the second fix reads the broken check first:\n%s", list)
	}
	if !strings.Contains(fix, writer.ReviseKeepLength) {
		t.Fatal("every fix is told not to shorten the draft")
	}
}

/* A last fix that breaks a check that passed before keeps its draft, as before, and editor_report says which fix broke what. */
func TestALastFixThatBreaksACheckIsNamedInTheReport(t *testing.T) {
	s := &script{answers: map[string][]string{
		writer.FeatureWrite:  {deepNoodles},
		writer.FeatureRevise: {`{"edits":[]}`, `{"edits":[]}`, shortenDish},
		editor.FeatureReview: {styleIssue()},
	}}
	res := run(t, s, noodleBrief())
	r := res.Report
	if r.Passed || r.Rounds != MaxRounds || r.BrokenByFix == nil || r.BrokenByFix.Round != MaxRounds ||
		strings.Join(r.BrokenByFix.Checks, ",") != blocks.CheckMenuDepth {
		t.Fatalf("report = %+v, brokenByFix = %+v", r, r.BrokenByFix)
	}
	if !strings.HasPrefix(r.Remaining[0], BrokenByFixMark) || !strings.Contains(res.Doc.Blocks[4].HTML, "가상 국수 좋았어요") {
		t.Fatalf("remaining = %q, doc = %+v", r.Remaining, res.Doc.Blocks)
	}
	raw, _ := json.Marshal(r)
	if !strings.Contains(string(raw), `"brokenByFix":{"round":3,"checks":["MENU_DEPTH"]}`) {
		t.Fatalf("editor_report = %s", raw)
	}
}

/*
A fix answer the server cannot read is sent once more with ReviseFormatRetry and the server's reason,
and the retry's answer is used. The retry is one per generation: a later unreadable fix is thrown
away as before, without a second retry.
*/
func TestAnUnreadableFixIsRetriedOnceOnly(t *testing.T) {
	bad := `{"edits":[{"op":"delete","at":99}]}`
	s := &script{answers: map[string][]string{
		writer.FeatureWrite:  {inventedDraft},
		writer.FeatureRevise: {bad, missingPhotoDraft, bad},
		editor.FeatureReview: {inventedFact()},
	}}
	res := run(t, s, brief(false))
	want := "review.draft.write,review.draft.edit,review.draft.revise,review.draft.revise,review.draft.edit,review.draft.revise"
	if got := strings.Join(s.features(), ","); got != want {
		t.Fatalf("calls = %s", got)
	}
	again := s.reqs[3].Prompt
	if !strings.Contains(again, "# 앞 답의 형식이 틀렸다") || !strings.Contains(again, "99번 블록이 없음") || strings.Contains(s.reqs[2].Prompt, "# 앞 답의 형식이 틀렸다") {
		t.Fatalf("retry prompt:\n%s", again)
	}
	r := res.Report
	if r.FormatRetry == nil || *r.FormatRetry != 1 || r.Unapplied == nil || r.Unapplied.Round != 2 || r.Rounds != 1 || res.Doc.Title != "t" {
		t.Fatalf("report = %+v, unapplied = %+v", r, r.Unapplied)
	}
}

/* A fix with one edit that fits and one that does not keeps the one that fits, and the report names the other. */
func TestAFixKeepsTheEditsThatFit(t *testing.T) {
	part := `{"edits":[{"op":"replace","at":2,"block":{"type":"text","html":"<p>담백했어요. 국물이 맑고 면이 가늘었어요</p>"}},{"op":"delete","at":42}]}`
	s := &script{answers: map[string][]string{
		writer.FeatureWrite:  {inventedDraft},
		writer.FeatureRevise: {part},
		editor.FeatureReview: {inventedFact(), pass()},
	}}
	res := run(t, s, brief(false))
	r := res.Report
	if !r.Passed || r.Unapplied != nil || r.FormatRetry != nil || strings.Join(r.DroppedEdits, ",") != "[1번째 고침] 42번 블록이 없음(블록 3개)" {
		t.Fatalf("report = %+v", r)
	}
	if len(res.Doc.Blocks) != 3 || res.Doc.Blocks[1].HTML != "<p>담백했어요. 국물이 맑고 면이 가늘었어요</p>" {
		t.Fatalf("doc = %+v", res.Doc.Blocks)
	}
}
