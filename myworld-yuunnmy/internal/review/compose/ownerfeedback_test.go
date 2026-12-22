package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* Made-up feedbacks, dishes and drafts for the owner's feedback chain (T-40cs): nothing real. */
const (
	fishFeedback  = "회는 지어낸 도미라고 써 줘"
	olderFeedback = "지어낸 앞 의견: 문단을 짧게"
	fishDraft     = `{"title":"지어낸 식당 후기","blocks":[{"type":"image","file":"01_front.jpg"},` +
		`{"type":"text","html":"<p>지어낸 도미 회가 두툼했어요. 국물이 맑고 면이 가늘었어요</p>"},{"type":"image","file":"02_noodle.png"}],` +
		`"feedbackNote":"회 이름을 지어낸 도미로 바꿨어요."}`
)

/* passFeedback is a passing review with the editor's verdict on the owner's feedbacks. */
func passFeedback(applied bool, note string) string {
	v, _ := json.Marshal(map[string]any{"applied": applied, "note": note})
	return strings.TrimSuffix(pass(), "}") + `,"ownerFeedback":` + string(v) + `}`
}

/* unsourcedFish is a review that calls the fact the owner wrote in the feedback unsourced. */
func unsourcedFish() string {
	return `{"items":[{"item":1,"pass":true,"issues":[]},{"item":2,"pass":false,"issues":["2번 블록: 사진 분석에 없는 '지어낸 도미'"]},` +
		`{"item":3,"pass":true,"issues":[]},{"item":4,"pass":true,"issues":[]},{"item":5,"pass":true,"issues":[]}]}`
}

func fishRun(s *script) (Result, error) {
	return RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), brief(false), ownerEdit, Report{},
		FeedbackRun{FromVersion: 3, LatestVersion: 3, Feedback: fishFeedback, Earlier: []FeedbackLink{{Version: 2, Feedback: olderFeedback}}})
}

/*
A fact the owner wrote in the feedback reaches every fix and review with the rule that it is a
source, so a fix keeps it, and appliedNote is the editor's last word on the saved draft. When a fix
put the analysis back anyway, the last verdict says the feedback did not hold.
*/
func TestAFactFromTheFeedbackHoldsThroughTheRounds(t *testing.T) {
	kept := `{"edits":[]}`
	reverted := `{"edits":[{"op":"replace","at":2,"block":{"type":"text","html":"<p>흰살 회가 두툼했어요. 국물이 맑고 면이 가늘었어요</p>"}}]}`
	for name, c := range map[string]struct {
		fix, verdict, note string
		applied, fish      bool
	}{
		"kept":     {fix: kept, verdict: passFeedback(true, "지어낸 도미가 끝까지 남았어요."), note: "지어낸 도미가 끝까지 남았어요.", applied: true, fish: true},
		"reverted": {fix: reverted, verdict: passFeedback(false, "고치기에서 회 이름이 되돌아갔어요."), note: "고치기에서 회 이름이 되돌아갔어요."},
	} {
		s := &script{answers: map[string][]string{writer.FeatureFeedback: {fishDraft}, writer.FeatureRevise: {c.fix},
			editor.FeatureReview: {unsourcedFish(), c.verdict}}}
		res, err := fishRun(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(s.features(), ","); got != "review.draft.feedback,review.draft.edit,review.draft.revise,review.draft.edit" {
			t.Fatalf("%s: calls = %s", name, got)
		}
		for i, r := range s.reqs {
			older, now := strings.Index(r.Prompt, "> "+olderFeedback), strings.Index(r.Prompt, "> "+fishFeedback)
			if older < 0 || now < older || !strings.Contains(r.Prompt, "# 주인 의견 (이 초안이 따라야 함") {
				t.Fatalf("%s: call %d (%s) carries the chain oldest first:\n%s", name, i, r.Feature, r.Prompt)
			}
		}
		for _, want := range []string{writer.FeedbackRules[:20], writer.OwnerFeedbackFacts} {
			if !strings.Contains(s.reqs[0].Prompt, want) {
				t.Fatalf("%s: the rewrite lacks %q", name, want)
			}
		}
		if !strings.Contains(s.reqs[2].Prompt, writer.ReviseFeedbackRule) || !strings.Contains(s.reqs[2].Prompt, "사진 분석에 없는 '지어낸 도미'") {
			t.Fatalf("%s: the fix knows an issue may not undo the feedback:\n%s", name, s.reqs[2].Prompt)
		}
		for _, e := range []string{s.reqs[1].Prompt, s.reqs[3].Prompt} {
			if !strings.Contains(e, editor.OwnerFeedbackRules) || !strings.HasSuffix(e, "체크리스트 다섯 항목과 ownerFeedback를 JSON으로 답해 주세요.") {
				t.Fatalf("%s: the editor judges against the feedbacks:\n%s", name, e)
			}
		}
		of := res.Report.OwnerFeedback
		if of.AppliedNote != c.note || of.Applied == nil || *of.Applied != c.applied || of.WriterNote != "회 이름을 지어낸 도미로 바꿨어요." ||
			len(of.Chain) != 1 || of.Chain[0] != (FeedbackLink{Version: 2, Feedback: olderFeedback}) || of.ChainNote != "" {
			t.Fatalf("%s: ownerFeedback = %+v", name, of)
		}
		if got := strings.Contains(res.Doc.Blocks[1].HTML, "지어낸 도미"); got != c.fish {
			t.Fatalf("%s: doc = %+v", name, res.Doc.Blocks)
		}
	}
}

/* Feedbacks over MaxFeedbackChain characters lose the oldest first; this run's always stays, and the report says so. */
func TestALongChainDropsTheOldestFeedbacks(t *testing.T) {
	var earlier []FeedbackLink
	for i := range 5 {
		earlier = append(earlier, FeedbackLink{Version: i + 1, Feedback: fmt.Sprintf("지어낸 의견%d ", i+1) + strings.Repeat("가", MaxFeedbackChain*3/10)})
	}
	all, kept, note := ownerChain(earlier, strings.Repeat("나", 500))
	if len(all) != 4 || len(kept) != 3 || kept[0].Version != 3 || all[3] != strings.Repeat("나", 500) ||
		note != fmt.Sprintf(FeedbackChainTrimmed, MaxFeedbackChain, 2) {
		t.Fatalf("chain = %d, kept = %+v, note = %q", len(all), kept, note)
	}
	all, kept, note = ownerChain(nil, "지어낸 의견")
	if !slices.Equal(all, []string{"지어낸 의견"}) || len(kept) != 0 || note != "" {
		t.Fatalf("one feedback: %v %v %q", all, kept, note)
	}
}

/* A first draft has no owner feedback: no prompt carries the section and the editor's answer asks only for the checklist. */
func TestAFirstDraftHasNoOwnerFeedback(t *testing.T) {
	s := &script{answers: map[string][]string{writer.FeatureWrite: {inventedDraft}, writer.FeatureRevise: {goodDraft},
		editor.FeatureReview: {inventedFact(), passFeedback(true, "지어낸 판단")}}}
	res := run(t, s, brief(false))
	for _, r := range s.reqs {
		if strings.Contains(r.Prompt, "# 주인 의견") || strings.Contains(r.Prompt, writer.ReviseFeedbackRule) || strings.Contains(r.Prompt, editor.OwnerFeedbackRules) {
			t.Fatalf("%s carries no owner feedback:\n%s", r.Feature, r.Prompt)
		}
	}
	if !strings.HasSuffix(s.reqs[1].Prompt, "체크리스트 다섯 항목을 JSON으로 답해 주세요.") || res.Report.OwnerFeedback != nil || !res.Report.Passed {
		t.Fatalf("report = %+v\n%s", res.Report, s.reqs[1].Prompt)
	}
	if _, err := writer.FeedbackPrompt(brief(false), ownerEdit); err == nil {
		t.Fatal("a feedback prompt without feedback is an error")
	}
}

/* drinkBrief is plannedBrief with two made-up drinks on the menu board. */
func drinkBrief() blocks.Brief {
	b := plannedBrief()
	b.Photos[4].Seen.MenuItems = append(b.Photos[4].Seen.MenuItems, blocks.MenuLine{Name: "지어낸 술", Price: intp(5000)},
		blocks.MenuLine{Name: "지어낸 맥주", Price: intp(4000)})
	b.Plan, b.PlanNote = blocks.BuildPlan(b.Photos, b.Menus)
	return b
}

const drinkListHTML = `<p style="text-align:center">지어낸 국수 9,000원<br>지어낸 만두 7,000원<br>지어낸 술 5,000원<br>지어낸 맥주 4,000원</p>`

/* boardList is the block right after the menu board photo in doc, empty when there is none. */
func boardList(t *testing.T, doc blocks.Document) string {
	t.Helper()
	for i, x := range doc.Blocks {
		if x.File == "05_e.jpg" && i+1 < len(doc.Blocks) {
			return doc.Blocks[i+1].HTML
		}
	}
	return ""
}

/*
The owner's feedback takes the drinks out of the menu board's list: the writer names them, the
server takes them out of the plan, and Arrange puts the list back without them after the feedback,
after the fix round, and in the next version even when its writer copies the whole list again. A
name not on the board is ignored and reported.
*/
func TestTheFeedbackTakesLinesOutOfTheMenuBoardList(t *testing.T) {
	b := drinkBrief()
	full := strings.ReplaceAll(plannedDraft, strings.ReplaceAll(listHTML, `"`, `\"`), strings.ReplaceAll(drinkListHTML, `"`, `\"`))
	base, err := writer.Parse(full)
	if err != nil {
		t.Fatal(err)
	}
	answer := strings.TrimSuffix(full, "}") + `,"feedbackNote":"술을 뺐어요.","menuBoardExclude":["지어낸 술"," 지어낸  맥주 ","없는 메뉴"]}`
	s := &script{answers: map[string][]string{writer.FeatureFeedback: {answer}, writer.FeatureRevise: {`{"edits":[]}`},
		editor.FeatureReview: {inventedFact(), passFeedback(true, "술이 빠졌어요.")}}}
	res, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), b, base, Report{},
		FeedbackRun{FromVersion: 1, LatestVersion: 1, Feedback: "메뉴판 목록에서 술은 빼 줘"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.reqs[0].Prompt, writer.FeedbackMenuBoard) || !strings.Contains(s.reqs[0].Prompt, "메뉴 목록 블록 "+drinkListHTML) {
		t.Fatalf("the rewrite sees the whole list and may name lines to take out:\n%s", s.reqs[0].Prompt)
	}
	for _, r := range s.reqs[1:] {
		if strings.Contains(r.Prompt, "지어낸 술 5,000원") || !strings.Contains(r.Prompt, "메뉴 목록 블록 "+listHTML) ||
			!strings.Contains(r.Prompt, "주인 의견으로 이 메뉴 목록에서 뺀 메뉴: 지어낸 술, 지어낸 맥주.") {
			t.Fatalf("%s sees the list without the drinks:\n%s", r.Feature, r.Prompt)
		}
	}
	if got := strings.Join(s.features(), ","); got != "review.draft.feedback,review.draft.edit,review.draft.revise,review.draft.edit" {
		t.Fatalf("calls = %s", got)
	}
	if got := boardList(t, res.Doc); got != listHTML {
		t.Fatalf("list after the rounds = %q", got)
	}
	of, p := res.Report.OwnerFeedback, res.Report.Plan
	if !slices.Equal(of.MenuBoardExclude, []string{"지어낸 술", "지어낸 맥주"}) || !slices.Equal(of.MenuBoardIgnored, []string{"없는 메뉴"}) ||
		of.MenuBoardNote != fmt.Sprintf(MenuBoardIgnoredNote, "없는 메뉴") {
		t.Fatalf("ownerFeedback = %+v", of)
	}
	if len(p.MenuBoard) != 2 || len(p.MenuBoardExcluded) != 2 ||
		!slices.Contains(p.Fixes, "[1번째 초안] "+fmt.Sprintf(blocks.FixBoardGoneLines, "지어낸 술, 지어낸 맥주")) {
		t.Fatalf("plan = %+v", p)
	}
	for _, f := range res.Report.Checks {
		if f.Code == blocks.CheckMenuBoardText && !f.Pass {
			t.Fatalf("the shorter list is the server's: %+v", f)
		}
	}

	next := drinkBrief()
	s = &script{answers: map[string][]string{writer.FeatureFeedback: {strings.TrimSuffix(full, "}") + `,"feedbackNote":"말투만 고침"}`},
		editor.FeatureReview: {passFeedback(true, "지어낸 판단")}}}
	again, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), next, res.Doc, res.Report,
		FeedbackRun{FromVersion: 2, LatestVersion: 2, Feedback: "말투를 부드럽게", Earlier: []FeedbackLink{{Version: 2, Feedback: "메뉴판 목록에서 술은 빼 줘"}},
			MenuBoardExclude: of.MenuBoardExclude})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(s.reqs[0].Prompt, "지어낸 술 5,000원") || !strings.Contains(s.reqs[0].Prompt, "> 메뉴판 목록에서 술은 빼 줘") {
		t.Fatalf("the next version starts without the drinks:\n%s", s.reqs[0].Prompt)
	}
	if got := boardList(t, again.Doc); got != listHTML {
		t.Fatalf("list in the next version = %q", got)
	}
	if of := again.Report.OwnerFeedback; !slices.Equal(of.MenuBoardExclude, []string{"지어낸 술", "지어낸 맥주"}) || len(of.MenuBoardIgnored) != 0 {
		t.Fatalf("the next version keeps the drinks out: %+v", of)
	}
}
