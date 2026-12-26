package vision

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* recorder keeps the requests and answers no photo. */
type recorder struct{ reqs []llm.Request }

func (r *recorder) Generate(_ context.Context, q llm.Request) (llm.Result, error) {
	r.reqs = append(r.reqs, q)
	return llm.Result{Text: `{"photos":[]}`}, nil
}

/*
TestTheReviewAnalysisPromptsDoNotChange holds a store review's photo analysis to what it was before
vlogs came (T-128): testdata/review_golden.txt was written by the code before that change. A change
meant for store reviews writes the file again with UPDATE_GOLDEN=1.
*/
func TestTheReviewAnalysisPromptsDoNotChange(t *testing.T) {
	r := &recorder{}
	a := New(r, "")
	batch := []Input{{ID: "A", Caption: "가게 앞", Menu: blocks.NoMenu}, {ID: "B", Menu: "지어낸 국수", Kind: KindFood}}
	ctx := context.Background()
	for _, menus := range [][]blocks.Menu{nil, {{Name: "지어낸 국수"}, {Name: "지어낸 만두"}}} {
		if _, err := a.Analyze(ctx, batch, menus); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.ReadMenus(ctx, batch); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, q := range r.reqs {
		fmt.Fprintf(&out, "--- %s %s %d\n%s\n---\n%s\n", q.Feature, q.Model, q.MaxTokens, q.System, q.Prompt)
		for _, img := range q.Images {
			fmt.Fprintf(&out, "image: %s\n", img.Label)
		}
	}
	const path = "testdata/review_golden.txt"
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(want), "\r\n", "\n") != out.String() {
		t.Fatalf("the review's analysis prompts changed:\n%s", out.String())
	}
}

/* A vlog's photos are read as scenes of a day, and nobody in them is described; the answer keeps the five kinds and its post type. */
func TestAVlogAsksForTheScenesOfTheDay(t *testing.T) {
	r := &recorder{}
	got, err := New(r, "").AnalyzeFor(context.Background(), blocks.PostVlog, []Input{{ID: "A"}}, []blocks.Menu{{Name: "지어낸 국수"}})
	if err != nil {
		t.Fatal(err)
	}
	q := r.reqs[0]
	for _, want := range []string{"그날의 장면 한 줄", "날씨와 빛", "누구인지", "얼굴, 몸, 나이, 성별을 묘사하지 않는다", "exterior", "interior", "menuboard", "food", "other"} {
		if !strings.Contains(q.System, want) {
			t.Errorf("no %q in\n%s", want, q.System)
		}
	}
	if !strings.Contains(q.Prompt, "지어낸 국수") {
		t.Errorf("the dishes are matched as before:\n%s", q.Prompt)
	}
	for _, a := range got {
		if !a.For(blocks.PostVlog) || a.For(blocks.PostReview) || a.For("") {
			t.Errorf("made for %q", a.PostType)
		}
	}
}
