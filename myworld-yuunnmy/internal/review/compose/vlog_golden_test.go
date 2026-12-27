package compose

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/*
TestTheVlogPromptsDoNotChange holds what a vlog sends to the models to what it was before the
server read short place names (T-128h): testdata/vlog_prompt_golden.txt was written by the code
before that change, from a made-up day whose places have brackets and a branch word. A change meant
for the prompts writes the file again with UPDATE_GOLDEN=1 and shows in the diff.
*/
func TestTheVlogPromptsDoNotChange(t *testing.T) {
	day := func() blocks.Brief {
		b := mixedBrief()
		b.Places = []blocks.Place{{Name: "지어낸 항구 (남쪽)", RoadAddress: "지어낸시 가상구 지어낸로 12"}, {Name: "가상 카페 본점", RoadAddress: "지어낸시 가상구 허구길 3"}}
		b.Location, b.ExtraRequest, b.Examples = "가상역", "바람 이야기를 더", []string{"## 글 1\n지어낸 과거 글"}
		return b
	}
	/* The writer names the places whole, so where the cards go is the same before and after. */
	draft := strings.NewReplacer(`"name":"지어낸 항구"`, `"name":"지어낸 항구 (남쪽)"`, `"name":"가상 카페"`, `"name":"가상 카페 본점"`).Replace(mixedDraft)
	var out strings.Builder
	sent := func(name string, s *script) {
		fmt.Fprintf(&out, "===== %s\n", name)
		var seen []string
		for i, r := range s.reqs {
			if !slices.Contains(seen, r.System) {
				seen = append(seen, r.System)
				fmt.Fprintf(&out, "--- system of request %d\n%s\n", i+1, r.System)
			}
			fmt.Fprintf(&out, "--- request %d: %s, web search %d\n%s\n", i+1, r.Feature, r.WebSearch, r.Prompt)
		}
	}

	s := &script{answers: map[string][]string{writer.FeatureWrite: {draft}, writer.FeatureRevise: {`{"edits":[]}`}, editor.FeatureReview: {inventedFact(), pass()}}}
	run(t, s, day())
	sent("a first draft and a fix", s)

	base, err := writer.Parse(draft)
	if err != nil {
		t.Fatal(err)
	}
	s = &script{answers: map[string][]string{writer.FeatureFeedback: {strings.TrimSuffix(draft, "}") + `,"feedbackNote":"고침"}`}, editor.FeatureReview: {pass()}}}
	if _, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "e", 0), day(), base, Report{},
		FeedbackRun{FromVersion: 1, LatestVersion: 1, Feedback: "바람 이야기를 더", Tags: []string{"지어낸항구일상"}}); err != nil {
		t.Fatal(err)
	}
	sent("the owner's feedback", s)

	golden(t, "vlog_prompt_golden.txt", out.String())
}
