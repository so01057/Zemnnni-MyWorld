package writer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* oneAnswer is a fake Claude that answers every call with text and keeps the last request. */
type oneAnswer struct {
	text string
	req  llm.Request
}

func (g *oneAnswer) Generate(_ context.Context, r llm.Request) (llm.Result, error) {
	g.req = r
	return llm.Result{Text: g.text, Model: "fake-model", Backend: llm.BackendAPI}, nil
}

func text(s string) blocks.Block {
	return blocks.Block{Type: blocks.TypeText, HTML: "<p>" + s + "</p>"}
}

func photo(f string) blocks.Block { return blocks.Block{Type: blocks.TypeImage, File: f} }

func htmls(d blocks.Document) string {
	var out []string
	for _, b := range d.Blocks {
		out = append(out, cmpOr(b.File, strings.TrimSuffix(strings.TrimPrefix(b.HTML, "<p>"), "</p>")))
	}
	return strings.Join(out, ",")
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func TestApplyEditsReadsEveryPositionAgainstTheDraftShown(t *testing.T) {
	doc := blocks.Document{Title: "t", Blocks: []blocks.Block{text("가"), photo("01_a.jpg"), text("나"), text("다")}}
	nb := text("새")
	for name, tc := range map[string]struct {
		edits []Edit
		want  string
	}{
		"none":         {nil, "가,01_a.jpg,나,다"},
		"replace":      {[]Edit{{Op: OpReplace, At: 3, Block: &nb}}, "가,01_a.jpg,새,다"},
		"delete":       {[]Edit{{Op: OpDelete, At: 1}}, "01_a.jpg,나,다"},
		"insert first": {[]Edit{{Op: OpInsert, After: 0, Block: &nb}}, "새,가,01_a.jpg,나,다"},
		"move a photo": {[]Edit{{Op: OpDelete, At: 2}, {Op: OpInsert, After: 4, Block: &blocks.Block{Type: blocks.TypeImage, File: "01_a.jpg"}}}, "가,나,다,01_a.jpg"},
		"order free":   {[]Edit{{Op: OpInsert, After: 3, Block: &nb}, {Op: OpDelete, At: 1}, {Op: OpReplace, At: 4, Block: &nb}}, "01_a.jpg,나,새,새"},
	} {
		got, err := ApplyEdits(doc, tc.edits)
		if err != nil || htmls(got) != tc.want || got.Title != "t" {
			t.Errorf("%s: %s, %v; want %s", name, htmls(got), err, tc.want)
		}
	}
	if htmls(doc) != "가,01_a.jpg,나,다" {
		t.Fatalf("the draft shown changed: %s", htmls(doc))
	}
	for name, bad := range map[string][]Edit{
		"past the end":   {{Op: OpReplace, At: 5, Block: &nb}},
		"zero":           {{Op: OpDelete, At: 0}},
		"twice":          {{Op: OpDelete, At: 2}, {Op: OpReplace, At: 2, Block: &nb}},
		"no block":       {{Op: OpReplace, At: 1}},
		"insert nowhere": {{Op: OpInsert, After: 9, Block: &nb}},
		"unknown":        {{Op: "move", At: 1}},
		"all gone":       {{Op: OpDelete, At: 1}, {Op: OpDelete, At: 2}, {Op: OpDelete, At: 3}, {Op: OpDelete, At: 4}},
	} {
		if _, err := ApplyEdits(doc, bad); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestReviseAsksForTheChangedBlocksOnlyAndAppliesThem(t *testing.T) {
	doc := blocks.Document{Title: "t", Blocks: []blocks.Block{text("가"), photo("01_a.jpg"), text("나")}}
	g := &oneAnswer{text: `고쳤습니다. {"title":"새 제목","edits":[{"op":"replace","at":3,"block":{"type":"text","html":"<p>고친 나</p>"}}]}`}
	out, err := New(g, "m", 0).Revise(context.Background(), blocks.Brief{}, doc, []string{"3번 블록 고치기"})
	if err != nil || htmls(out.Doc) != "가,01_a.jpg,고친 나" || out.Doc.Title != "새 제목" {
		t.Fatalf("revise = %s %q, %v", htmls(out.Doc), out.Doc.Title, err)
	}
	if g.req.Feature != FeatureRevise || g.req.MaxTokens != DefaultMaxTokens || !strings.Contains(g.req.Prompt, ReviseAnswer) ||
		strings.Contains(g.req.Prompt, Answer) {
		t.Fatalf("request = %s cap %d, prompt %s", g.req.Feature, g.req.MaxTokens, g.req.Prompt)
	}

	g.text = `{"title":"옛 모양","blocks":[{"type":"text","html":"<p>전체</p>"}]}`
	if out, err = New(g, "m", 0).Revise(context.Background(), blocks.Brief{}, doc, []string{"x"}); err != nil || htmls(out.Doc) != "전체" {
		t.Fatalf("a whole draft is still taken: %s, %v", htmls(out.Doc), err)
	}
	g.text = `{"edits":[]}`
	if out, err = New(g, "m", 0).Revise(context.Background(), blocks.Brief{}, doc, []string{"x"}); err != nil || htmls(out.Doc) != htmls(doc) || out.Doc.Title != "t" {
		t.Fatalf("no edits keeps the draft: %s, %v", htmls(out.Doc), err)
	}
	g.text = `{"edits":[{"op":"delete","at":7}]}`
	_, err = New(g, "m", 0).Revise(context.Background(), blocks.Brief{}, doc, []string{"x"})
	var cut *TruncatedError
	if !errors.As(err, &cut) || cut.Reason != ReasonUnreadable || !errors.Is(err, llm.ErrUnreadable) {
		t.Fatalf("an edit the server cannot place = %v", err)
	}
}

/*
A long made-up draft (20 photos, a paragraph by each, well over 1000 characters) fixed in two
blocks: the edits answer is a small part of the whole draft the old shape wrote out every round,
so the answer's size no longer grows with the draft.
*/
func TestALongDraftsFixAnswerStaysSmall(t *testing.T) {
	doc := blocks.Document{Title: "지어낸 긴 리뷰"}
	for i := 1; i <= 20; i++ {
		doc.Blocks = append(doc.Blocks, photo(fmt.Sprintf("%02d_지어낸_사진.jpg", i)),
			blocks.Block{Type: blocks.TypeText, HTML: `<p>` + strings.Repeat("지어낸 문장으로 채운 사진 설명 문단입니다. ", 4) + `<b><span style="color:#ff5a5a">강조</span></b></p>`})
	}
	whole, err := blocks.PromptJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	if blocks.Chars(doc, blocks.Context{}) < 1000 {
		t.Fatalf("the draft is too short to stand for a long one: %d", blocks.Chars(doc, blocks.Context{}))
	}
	nb := text("고친 문단입니다.")
	ans, err := json.Marshal(map[string]any{"edits": []Edit{{Op: OpReplace, At: 4, Block: &nb}, {Op: OpDelete, At: 40}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(ans)*10 > len(whole) {
		t.Fatalf("edits answer %d bytes against a whole draft of %d", len(ans), len(whole))
	}
	g := &oneAnswer{text: string(ans)}
	out, err := New(g, "m", 0).Revise(context.Background(), blocks.Brief{}, doc, []string{"x"})
	if err != nil || len(out.Doc.Blocks) != 39 || out.Doc.Blocks[3].HTML != "<p>고친 문단입니다.</p>" || out.Doc.Blocks[38].File != "20_지어낸_사진.jpg" {
		t.Fatalf("revise = %d blocks, %v", len(out.Doc.Blocks), err)
	}
}
