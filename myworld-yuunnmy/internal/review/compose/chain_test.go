package compose

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

const firstFact = "지어낸 첫 의견 사실: 가상 국수에 지어낸 곁들임을 얹어 줘"

/* longEarlier is six made-up earlier feedbacks of 1,500 characters each, over the old 4,000 limit; the first holds a fact. */
func longEarlier() []FeedbackLink {
	var out []FeedbackLink
	for i := range 6 {
		f := fmt.Sprintf("지어낸 의견%d ", i+1) + strings.Repeat("가", 1500)
		if i == 0 {
			f = firstFact + " " + strings.Repeat("가", 1500)
		}
		out = append(out, FeedbackLink{Version: i + 1, Feedback: f})
	}
	return out
}

/*
A chain over the old 4,000 characters keeps its first feedback: every call carries it, the report
trims nothing, and a fact only that feedback gave still stands in the draft after the fix and the
reviews, with the rule that facts of feedbacks no longer listed stay sources.
*/
func TestALongChainKeepsTheFirstFeedbackFact(t *testing.T) {
	draft := `{"title":"지어낸 식당 후기","blocks":[{"type":"image","file":"01_front.jpg"},` +
		`{"type":"text","html":"<p>가상 국수에 지어낸 곁들임을 얹었어요. 국물이 맑고 면이 가늘었어요</p>"},{"type":"image","file":"02_noodle.png"}],` +
		`"feedbackNote":"곁들임을 얹었어요."}`
	s := &script{answers: map[string][]string{writer.FeatureFeedback: {draft}, writer.FeatureRevise: {`{"edits":[]}`},
		editor.FeatureReview: {unsourcedFish(), passFeedback(true, "지어낸 판단")}}}
	res, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), brief(false), ownerEdit, Report{},
		FeedbackRun{FromVersion: 7, LatestVersion: 7, Feedback: "말투를 부드럽게", Earlier: longEarlier()})
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range s.reqs {
		if !strings.Contains(r.Prompt, "> "+firstFact) || !strings.Contains(r.Prompt, "> 말투를 부드럽게") {
			t.Fatalf("call %d (%s) lacks the first feedback", i, r.Feature)
		}
	}
	for _, i := range []int{0, 2} {
		if !strings.Contains(s.reqs[i].Prompt, "빠진 앞 의견의 사실") {
			t.Fatalf("call %d lacks the rule for facts of dropped feedbacks", i)
		}
	}
	if !strings.Contains(s.reqs[1].Prompt, editor.OwnerFeedbackRules) || !strings.Contains(s.reqs[1].Prompt, editor.ChainFeedbackRule) || !strings.Contains(editor.ChainFeedbackRule, "빠진 앞 의견의 사실") {
		t.Fatalf("the editor lacks the rule:\n%s", s.reqs[1].Prompt)
	}
	of := res.Report.OwnerFeedback
	if len(of.Chain) != 6 || of.ChainNote != "" {
		t.Fatalf("ownerFeedback chain = %d, note = %q", len(of.Chain), of.ChainNote)
	}
	if !strings.Contains(res.Doc.Blocks[1].HTML, "지어낸 곁들임") {
		t.Fatalf("the fact is gone: %+v", res.Doc.Blocks)
	}
}

/* ownerChainRunes is a chain over MaxFeedbackChain still drops the oldest and reports it. */
func TestAChainOverTheLimitStillReportsTheTrim(t *testing.T) {
	big := strings.Repeat("가", MaxFeedbackChain)
	_, kept, note := ownerChain([]FeedbackLink{{Version: 1, Feedback: big}, {Version: 2, Feedback: "지어낸 의견"}}, "지어낸 이번 의견")
	if len(kept) != 1 || kept[0].Version != 2 || note != fmt.Sprintf(FeedbackChainTrimmed, MaxFeedbackChain, 1) {
		t.Fatalf("kept = %+v, note = %q", kept, note)
	}
}

/*
The menu fill carries the whole chain and the rule that the owner's facts are sources, and after
it the draft still has the owner's fact. The menu board's list keeps the lines the feedback took out.
*/
func TestTheMenuFillCarriesTheFeedbackChain(t *testing.T) {
	b := brief(false)
	b.Menus = []blocks.Menu{{Name: "가상 국수"}, {Name: "지어낸 만두"}}
	b.Photos[1].Caption = "지어낸 만두 접시"
	noodles := strings.TrimSuffix(withDepth(noodleOnly, "가상 국수"), "}") + `,"feedbackNote":"지어낸 곁들임을 넣었어요."}`
	both := strings.Replace(withDepth(bothDishes, "가상 국수", "지어낸 만두"), "가상 국수는", "가상 국수에 지어낸 곁들임을 얹었고 가상 국수는", 1)
	s := &script{answers: map[string][]string{writer.FeatureFeedback: {strings.Replace(noodles, "가상 국수는", "가상 국수에 지어낸 곁들임을 얹었고 가상 국수는", 1)},
		writer.FeatureRevise: {strings.Replace(withDepth(noodleOnly, "가상 국수"), "가상 국수는", "가상 국수에 지어낸 곁들임을 얹었고 가상 국수는", 1)},
		writer.FeatureMenus:  {both}, editor.FeatureReview: {pass()}}}
	res, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), b, ownerEdit, Report{},
		FeedbackRun{FromVersion: 7, LatestVersion: 7, Feedback: "말투를 부드럽게", Earlier: longEarlier()})
	if err != nil {
		t.Fatal(err)
	}
	m := s.reqs[len(s.reqs)-1]
	if m.Feature != writer.FeatureMenus || !strings.Contains(m.Prompt, "> "+firstFact) || !strings.Contains(m.Prompt, "> 말투를 부드럽게") ||
		!strings.Contains(m.Prompt, writer.OwnerFeedbackFacts) || !strings.Contains(m.Prompt, "빠진 앞 의견의 사실") {
		t.Fatalf("the menu fill lacks the chain:\n%s", m.Prompt)
	}
	if r := res.Report; r.MenuFill == nil || !r.MenuFill.Applied || !strings.Contains(res.Doc.Blocks[1].HTML, "지어낸 곁들임") {
		t.Fatalf("report = %+v, doc = %+v", r.MenuFill, res.Doc.Blocks)
	}
}

/* The menu fill prompt shows the board's list without the lines the feedback took out. */
func TestTheMenuFillPromptKeepsTheBoardLinesOut(t *testing.T) {
	b := drinkBrief()
	b.Plan, _, _ = b.Plan.WithoutMenus([]string{"지어낸 술", "지어낸 맥주"})
	b.OwnerFeedback = []string{firstFact, "메뉴판 목록에서 술은 빼 줘"}
	doc, err := writer.Parse(plannedDraft)
	if err != nil {
		t.Fatal(err)
	}
	p, err := writer.MenusPrompt(b, doc, []string{"지어낸 만두"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p, "지어낸 술 5,000원") || !strings.Contains(p, "주인 의견으로 이 메뉴 목록에서 뺀 메뉴: 지어낸 술, 지어낸 맥주.") {
		t.Fatalf("the board lines are not kept out:\n%s", p)
	}
	if !strings.Contains(p, "> "+firstFact) || !strings.Contains(p, "> 메뉴판 목록에서 술은 빼 줘") {
		t.Fatalf("the chain is missing:\n%s", p)
	}
}

/* The editor is told a menu-board-list feedback is for the list only: body paragraphs naming the dish are no mismatch. */
func TestTheEditorReadsAListFeedbackAsListOnly(t *testing.T) {
	b := drinkBrief()
	b.OwnerFeedback = []string{"메뉴판 목록에서 술은 빼 줘"}
	doc, err := writer.Parse(plannedDraft)
	if err != nil {
		t.Fatal(err)
	}
	p, err := editor.Prompt(b, doc, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"그 의견은 목록 블록에만 적용된다", "본문 문단이 그 메뉴를 말하고 있어도", "applied도 그것 때문에 false로 하지 않는다"} {
		if !strings.Contains(p, want) {
			t.Fatalf("the editor prompt lacks %q", want)
		}
	}
}
