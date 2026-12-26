package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/*
transcript writes what a run sent to the models and what came of it: each feature's first request
and the second review, which holds the issues before it (a system prompt only the first time it is
seen), then the draft, the report and the tags.
*/
func transcript(out *strings.Builder, name string, seen *[]string, s *script, res Result, err error) {
	fmt.Fprintf(out, "===== %s\n", name)
	sent := map[string]int{}
	for i, r := range s.reqs {
		sent[r.Feature]++
		if n := sent[r.Feature]; n > 2 || (n == 2 && r.Feature != editor.FeatureReview) {
			continue
		}
		at := slices.Index(*seen, r.System)
		if at < 0 {
			at = len(*seen)
			*seen = append(*seen, r.System)
			fmt.Fprintf(out, "--- system %d\n%s\n", at+1, r.System)
		}
		fmt.Fprintf(out, "--- request %d: %s, system %d, web search %d, max tokens %d\n%s\n", i+1, r.Feature, at+1, r.WebSearch, r.MaxTokens, r.Prompt)
		for _, img := range r.Images {
			fmt.Fprintf(out, "image: %s\n", img.Label)
		}
	}
	raw, _ := json.MarshalIndent(res, "", " ")
	fmt.Fprintf(out, "--- result, error %v\n%s\n", err, raw)
}

/* golden compares got with testdata/name, or writes it when UPDATE_GOLDEN is set. */
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := "testdata/" + name
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	have := strings.Split(got, "\n")
	for i := range max(len(want), len(have)) {
		w, h := "(끝)", "(끝)"
		if i < len(want) {
			w = want[i]
		}
		if i < len(have) {
			h = have[i]
		}
		if w != h {
			t.Fatalf("%s line %d changed\nwas: %s\nnow: %s", name, i+1, w, h)
		}
	}
}

/*
TestTheReviewPromptsPlanAndChecksDoNotChange holds a store review to what it was before vlogs came
(T-128): testdata/review_golden.txt was written by the code before that change, from made-up
reviews. Every prompt word, the photo plan, the server checks and the report must stay the same. A
change meant for store reviews writes the file again with UPDATE_GOLDEN=1 and shows in the diff.
*/
func TestTheReviewPromptsPlanAndChecksDoNotChange(t *testing.T) {
	ctx := context.Background()
	var out strings.Builder
	var seen []string
	full := func() blocks.Brief {
		b := plannedBrief()
		b.Category, b.Location, b.MinChars = "국수", "가상역 2번 출구", 300
		b.SponsorCode = madeUpCode
		b.Place = &blocks.Place{Name: "지어낸 식당 본점", Category: "음식점>국수", Address: "지어낸시 지어낸구 지어낸동 123-4", RoadAddress: "지어낸시 지어낸구 지어낸로 12",
			Mapx: "1270000000", Mapy: "375000000"}
		b.ExtraRequest = "주차 되는지 찾아서 한 줄\n웨이팅 팁 강조"
		b.Examples = []string{"## 글 1\n지어낸 과거 글"}
		b.Photos[0].Menu, b.Photos[0].Caption = "지어낸 만두", "만두 한 접시"
		return b
	}
	messy := withTags(`{"title":"t","blocks":[{"type":"text","html":"<p>**가게** 앞은 지어낸로 12예요. 역에서 300m</p>"},{"type":"image","file":"03_c.jpg"},{"type":"place","name":"딴 곳"},`+
		`{"type":"text","html":"<p>지어낸 국수 12,345원</p>"},{"type":"imageGroup","files":["02_b.jpg","04_d.jpg"]}]}`, `["지어낸국수","가상역맛집"]`)

	s := &script{answers: map[string][]string{writer.FeatureWrite: {messy}, writer.FeatureRevise: {`{"edits":[]}`, `{"edits":[{"op":"delete","at":1}]}`},
		writer.FeatureMenus: {plannedDraft}, editor.FeatureReview: {inventedFact()}}}
	res, err := Run(ctx, writer.New(s, "m", 0), editor.New(s, "e", 0), full())
	transcript(&out, "everything given, a draft that breaks the rules", &seen, s, res, err)

	plain := brief(false)
	plain.Menus = []blocks.Menu{{Name: "지어낸 국수"}, {Name: "지어낸 전"}}
	plain.Photos[1].Menu = blocks.NoMenu
	s = &script{answers: map[string][]string{writer.FeatureWrite: {goodDraft}, writer.FeatureRevise: {missingPhotoDraft}, writer.FeatureMenus: {goodDraft},
		editor.FeatureReview: {pass()}}}
	res, err = Run(ctx, writer.New(s, "m", 0), editor.New(s, "e", 0), plain)
	transcript(&out, "no plan, no place, dishes left out", &seen, s, res, err)

	s = &script{answers: map[string][]string{writer.FeatureWrite: {goodDraft}, editor.FeatureReview: {pass()}}}
	res, err = Run(ctx, writer.New(s, "m", 0), editor.New(s, "e", 0), brief(false))
	transcript(&out, "the smallest review", &seen, s, res, err)

	base, err := writer.Parse(plannedDraft)
	if err != nil {
		t.Fatal(err)
	}
	s = &script{answers: map[string][]string{writer.FeatureFeedback: {strings.TrimSuffix(plannedDraft, "}") + `,"feedbackNote":"고침","menuBoardExclude":["지어낸 만두"]}`},
		writer.FeatureRevise: {`{"edits":[]}`}, editor.FeatureReview: {inventedFact(), pass()}}}
	res, err = RunFeedback(ctx, writer.New(s, "m", 0), editor.New(s, "e", 0), full(), base, Report{}, FeedbackRun{FromVersion: 2, LatestVersion: 3, Feedback: "만두는 목록에서 빼 줘",
		Earlier: []FeedbackLink{{Version: 2, Feedback: "국물 얘기 더"}}, Tags: []string{"지어낸국수"}})
	transcript(&out, "the owner's feedback", &seen, s, res, err)

	golden(t, "review_golden.txt", out.String())
}
