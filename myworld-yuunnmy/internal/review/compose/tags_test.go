package compose

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* withTags is a writer answer with tags added before its closing brace. */
func withTags(answer, tags string) string {
	return strings.TrimSuffix(strings.TrimSpace(answer), "}") + `,"tags":` + tags + `}`
}

/*
The first draft's tags come from the writer's first answer, cleaned and filled up, and never become
a block. A fix round leaves them as they are, even when its answer names tags.
*/
func TestTheFirstAnswersTagsStayThroughTheFixes(t *testing.T) {
	b := brief(false)
	b.Category, b.Location = "국수", "가상역"
	fix := `{"edits":[{"op":"replace","at":2,"block":{"type":"text","html":"<p>국물이 맑고 면이 가늘었어요</p>"}}],"tags":["#고치기태그"]}`
	s := &script{answers: map[string][]string{writer.FeatureWrite: {withTags(inventedDraft, `["#지어낸 국수","가상역 맛집","데이트","국수1등"]`)},
		writer.FeatureRevise: {fix}, editor.FeatureReview: {inventedFact(), pass()}}}
	res, err := Run(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), b)
	if err != nil {
		t.Fatal(err)
	}
	want := blocks.SuggestTags([]string{"#지어낸 국수", "가상역 맛집", "데이트", "국수1등"}, b.TagFacts())
	if !slices.Equal(res.Tags, want) || slices.Contains(res.Tags, "고치기태그") || slices.Contains(res.Tags, "국수1등") {
		t.Fatalf("tags = %q, want %q", res.Tags, want)
	}
	if !slices.Contains(s.features(), writer.FeatureRevise) {
		t.Fatalf("calls = %v, want a fix round", s.features())
	}
	for _, x := range res.Doc.Blocks {
		if strings.Contains(x.HTML, "#") {
			t.Fatalf("a tag got into the blocks: %+v", res.Doc.Blocks)
		}
	}
	if !strings.Contains(s.reqs[0].System, writer.TagsRule) {
		t.Fatal("the writer is asked for tags")
	}
}

/* An answer without tags still gets the ones the facts give: tags are never nil. */
func TestAnAnswerWithoutTagsIsFilledFromTheFacts(t *testing.T) {
	b := brief(false)
	s := &script{answers: map[string][]string{writer.FeatureWrite: {goodDraft}, editor.FeatureReview: {pass()}}}
	res, err := Run(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), b)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"지어낸식당"}; !slices.Equal(res.Tags, want) {
		t.Fatalf("tags = %q, want %q", res.Tags, want)
	}
}

/*
A version made from feedback keeps the base version's tags when the feedback is not about them (the
answer gives none), and takes the answer's, cleaned, when it is. The writer sees the tags it starts from.
*/
func TestAFeedbackVersionInheritsTheTags(t *testing.T) {
	base := []string{"지어낸국수", "가상역맛집"}
	run := func(answer string) (Result, *script) {
		t.Helper()
		s := &script{answers: map[string][]string{writer.FeatureFeedback: {answer}, writer.FeatureRevise: {`{"edits":[]}`},
			editor.FeatureReview: {pass()}}}
		res, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), brief(false), ownerEdit, Report{},
			FeedbackRun{FromVersion: 1, LatestVersion: 1, Feedback: "국물 이야기를 더 해 줘", Tags: base})
		if err != nil {
			t.Fatal(err)
		}
		return res, s
	}
	res, s := run(feedbackDraft)
	if !slices.Equal(res.Tags, base) {
		t.Fatalf("no tags in the answer keeps the base's: %q", res.Tags)
	}
	p := s.reqs[0].Prompt
	if !strings.Contains(p, "# 지금 태그\n#지어낸국수 #가상역맛집\n") || !strings.Contains(p, writer.FeedbackTags) {
		t.Fatalf("the writer must see the tags it starts from:\n%s", p)
	}
	res, _ = run(withTags(feedbackDraft, `[]`))
	if !slices.Equal(res.Tags, base) {
		t.Fatalf("an empty tags list keeps the base's: %q", res.Tags)
	}
	res, _ = run(withTags(feedbackDraft, `["#새 태그","지어낸국수"]`))
	if want := blocks.SuggestTags([]string{"#새 태그", "지어낸국수"}, brief(false).TagFacts()); !slices.Equal(res.Tags, want) || res.Tags[0] != "새태그" {
		t.Fatalf("a feedback about tags changes them: %q, want %q", res.Tags, want)
	}
	res, _ = runNoBase(t)
	if res.Tags == nil || len(res.Tags) != 0 {
		t.Fatalf("an old version without tags gives none, not nil: %#v", res.Tags)
	}
}

func runNoBase(t *testing.T) (Result, error) {
	t.Helper()
	s := &script{answers: map[string][]string{writer.FeatureFeedback: {feedbackDraft}, writer.FeatureRevise: {`{"edits":[]}`},
		editor.FeatureReview: {pass()}}}
	return RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), brief(false), ownerEdit, Report{},
		FeedbackRun{FromVersion: 1, LatestVersion: 1, Feedback: "국물 이야기를 더 해 줘"})
}

/* The owner's tags a vlog's rules would leave out of a new draft stay in a rewrite that gives them again. */
func TestAVlogRewriteKeepsTheOwnersTags(t *testing.T) {
	b := vlogBrief()
	before := []string{"지어낸항구가상카페", "지어낸항구일상", "가상카페일상"}
	answer := withTags(vlogDraft, `["#지어낸항구가상카페","지어낸항구일상","가상카페일상"]`)
	s := &script{answers: map[string][]string{writer.FeatureWrite: {answer}, editor.FeatureReview: {pass()}}}
	first := run(t, s, b)
	if slices.Contains(first.Tags, before[0]) || slices.Contains(first.Tags, before[2]) || !slices.Contains(first.Tags, before[1]) {
		t.Errorf("a first draft = %v", first.Tags)
	}
	base, err := writer.Parse(vlogDraft)
	if err != nil {
		t.Fatal(err)
	}
	s = &script{answers: map[string][]string{writer.FeatureFeedback: {strings.TrimSuffix(answer, "}") + `,"feedbackNote":"고침"}`}, editor.FeatureReview: {pass()}}}
	res, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "e", 0), b, base, Report{},
		FeedbackRun{FromVersion: 1, LatestVersion: 1, Feedback: "태그를 다듬어 줘", Tags: before})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range before {
		if !slices.Contains(res.Tags, want) {
			t.Errorf("no %s in %v", want, res.Tags)
		}
	}
}

/* The first answer's main dish reaches the result, whatever a fix answers; a rewrite gives its own. */
func TestTheMainDishComesFromTheFirstAnswer(t *testing.T) {
	named := func(answer, menu string) string {
		return strings.TrimSuffix(strings.TrimSpace(answer), "}") + `,"mainMenu":"` + menu + `"}`
	}
	s := &script{answers: map[string][]string{writer.FeatureWrite: {named(inventedDraft, "지어낸 국수")}, writer.FeatureRevise: {named(inventedDraft, "지어낸 차")},
		editor.FeatureReview: {inventedFact(), pass()}}}
	res, err := Run(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), brief(false))
	if err != nil || res.MainMenu != "지어낸 국수" {
		t.Fatalf("main dish = %q, %v", res.MainMenu, err)
	}
	s = &script{answers: map[string][]string{writer.FeatureFeedback: {named(inventedDraft, "지어낸 전")}, editor.FeatureReview: {pass()}}}
	res, err = RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), brief(false), res.Doc, res.Report,
		FeedbackRun{FromVersion: 1, LatestVersion: 1, Feedback: "국물 얘기 더"})
	if err != nil || res.MainMenu != "지어낸 전" {
		t.Fatalf("a rewrite's main dish = %q, %v", res.MainMenu, err)
	}
}
