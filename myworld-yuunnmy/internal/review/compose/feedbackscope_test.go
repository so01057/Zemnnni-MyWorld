package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* drinkInBody is a review whose item 3 says a made-up drink is still in the body although a feedback asked to take it out. */
func drinkInBody() string {
	return `{"items":[{"item":1,"pass":true,"issues":[]},{"item":2,"pass":true,"issues":[]},` +
		`{"item":3,"pass":false,"issues":[{"block":"2번 블록","problem":"의견과 달리 '지어낸 술' 언급이 남음","fix":"술 이야기를 맛 묘사로 바꿔 쓰기"}]},` +
		`{"item":4,"pass":true,"issues":[]},{"item":5,"pass":true,"issues":[]}],"ownerFeedback":{"applied":false,"note":"지어낸 판단"}}`
}

/*
A chain with a list-only feedback and a feedback on the whole body (T-40cw, #279 verifier note 1):
the editor reads that the list's exemption covers only the dishes the list feedback named in the
body, never what another feedback asks of the body, and the item 3 issue it raises goes to the fix.
*/
func TestAListFeedbackDoesNotExemptABodyFeedback(t *testing.T) {
	s := &script{answers: map[string][]string{writer.FeatureFeedback: {feedbackDraft}, writer.FeatureRevise: {`{"edits":[]}`},
		editor.FeatureReview: {drinkInBody(), passFeedback(true, "지어낸 판단")}}}
	_, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), brief(false), ownerEdit, Report{},
		FeedbackRun{FromVersion: 2, LatestVersion: 2, Feedback: "글에서 지어낸 술 이야기를 모두 빼 줘",
			Earlier: []FeedbackLink{{Version: 1, Feedback: "메뉴판 목록에서 지어낸 술 빼 줘"}}})
	if err != nil {
		t.Fatal(err)
	}
	review := s.reqs[1].Prompt
	for _, want := range []string{"> 메뉴판 목록에서 지어낸 술 빼 줘", "> 글에서 지어낸 술 이야기를 모두 빼 줘", "그 의견은 목록 블록에만 적용된다",
		"이 면제는 목록 빼기 의견이 이름을 댄 메뉴의 본문 언급에만 해당한다", "다른 의견이 본문에서도 그 메뉴나 그 종류 이야기를 빼거나 바꾸라고 했으면 그 의견대로 3번 항목에서 짚고"} {
		if !strings.Contains(review, want) {
			t.Fatalf("the editor prompt lacks %q", want)
		}
	}
	if fix := s.reqs[2]; fix.Feature != writer.FeatureRevise || !strings.Contains(fix.Prompt, "'지어낸 술' 언급이 남음") {
		t.Fatalf("the body issue goes to the fix: %s\n%s", fix.Feature, fix.Prompt)
	}
}

/*
The line on facts of feedbacks left out for length goes only to a run with earlier feedbacks
(T-40cw, #279 verifier note 2); a run of one feedback still gets the rule that its facts are sources.
*/
func TestTheDroppedFeedbackLineNeedsAChain(t *testing.T) {
	for _, tc := range []struct {
		name    string
		earlier []FeedbackLink
		gone    bool
	}{{"one feedback", nil, true}, {"a chain", []FeedbackLink{{Version: 1, Feedback: olderFeedback}}, false}} {
		s := &script{answers: map[string][]string{writer.FeatureFeedback: {fishDraft}, writer.FeatureRevise: {`{"edits":[]}`},
			editor.FeatureReview: {unsourcedFish(), passFeedback(true, "지어낸 판단")}}}
		if _, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), brief(false), ownerEdit, Report{},
			FeedbackRun{FromVersion: 2, LatestVersion: 2, Feedback: fishFeedback, Earlier: tc.earlier}); err != nil {
			t.Fatal(err)
		}
		for _, r := range s.reqs {
			if !strings.Contains(r.Prompt, writer.OwnerFeedbackFacts) && !strings.Contains(r.Prompt, editor.OwnerFeedbackRules) {
				t.Fatalf("%s: %s lacks the rule that feedback facts are sources", tc.name, r.Feature)
			}
			gone := !strings.Contains(r.Prompt, "빠진 앞 의견의 사실")
			if gone != tc.gone {
				t.Fatalf("%s: %s has the dropped feedback line = %v", tc.name, r.Feature, !gone)
			}
		}
	}
}
