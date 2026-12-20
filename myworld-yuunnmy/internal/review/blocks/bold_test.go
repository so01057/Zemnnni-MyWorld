package blocks

import (
	"fmt"
	"strings"
	"testing"
)

func textBlocks(d Document) []string {
	var out []string
	for _, b := range d.Blocks {
		if b.Type == TypeText {
			out = append(out, b.HTML)
		}
	}
	return out
}

func TestBoldPerBlock(t *testing.T) {
	d := Document{Title: "t", Blocks: []Block{
		{Type: TypeText, HTML: "<p><b>첫째</b> 국물이 진하고 <strong>둘째</strong> 면이 쫄깃해요</p>"},
		{Type: TypeText, HTML: "<p>**하나** 그리고 **둘** 모두 굵게</p>"},
	}}
	n, _ := Normalize(d, Context{})
	got := textBlocks(n)
	want := []string{
		"<p><b>첫째</b> 국물이 진하고 둘째 면이 쫄깃해요</p>",
		"<p><b>하나</b> 그리고 둘 모두 굵게</p>",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("one bold run per block, the first:\n got %q\nwant %q", got, want)
	}
}

func TestBoldPerDraft(t *testing.T) {
	var blocks []Block
	for i := 1; i <= MaxBoldPerDraft+1; i++ {
		blocks = append(blocks, Block{Type: TypeText, HTML: fmt.Sprintf("<p><b>강조%d</b> 지어낸 문장%d</p>", i, i)})
	}
	n, _ := Normalize(Document{Title: "t", Blocks: blocks}, Context{})
	got := textBlocks(n)
	if len(got) != MaxBoldPerDraft+1 {
		t.Fatalf("every block stays: %q", got)
	}
	for i, h := range got {
		bold := strings.Contains(h, "<b>")
		if bold != (i < MaxBoldPerDraft) {
			t.Fatalf("block %d bold=%v, the first %d keep it: %q", i+1, bold, MaxBoldPerDraft, got)
		}
		if !strings.Contains(h, fmt.Sprintf("강조%d", i+1)) {
			t.Fatalf("block %d keeps its words: %q", i+1, h)
		}
	}
}

func TestBoldOwnerEditKeepsAll(t *testing.T) {
	blocks := []Block{{Type: TypeText, HTML: "<p><b>첫째</b> 지어낸 국물 <strong>둘째</strong> 지어낸 면</p>"}}
	for i := 3; i <= MaxBoldPerDraft+1; i++ {
		blocks = append(blocks, Block{Type: TypeText, HTML: fmt.Sprintf("<p><b>강조%d</b> 지어낸 문장%d</p>", i, i)})
	}
	n, _ := Normalize(Document{Title: "t", Blocks: blocks}, Context{Edited: true})
	got := textBlocks(n)
	for i, h := range got {
		if h != blocks[i].HTML {
			t.Fatalf("an owner's bold stays as set, block %d: got %q, want %q", i+1, h, blocks[i].HTML)
		}
	}
	if b := strings.Count(strings.Join(got, ""), "<b>") + strings.Count(strings.Join(got, ""), "<strong>"); b != MaxBoldPerDraft+1 {
		t.Fatalf("bold runs = %d, want %d: %q", b, MaxBoldPerDraft+1, got)
	}
}

func TestBoldSponsorCodeNotCounted(t *testing.T) {
	var blocks []Block
	for i := 1; i <= MaxBoldPerDraft; i++ {
		blocks = append(blocks, Block{Type: TypeText, HTML: fmt.Sprintf("<p><b>강조%d</b></p>", i)})
	}
	n, _ := Normalize(Document{Title: "t", Blocks: blocks}, Context{SponsorCode: madeUpClean})
	got := textBlocks(n)
	for _, h := range got {
		if !strings.Contains(h, "<b>") {
			t.Fatalf("the server's sponsor code does not use up the draft's bold: %q", got)
		}
	}
}

func TestCapBold(t *testing.T) {
	for in, want := range map[string]string{
		"<p><b>a<b>b</b>c</b> <b>d</b></p>": "<p><b>abc</b> d</p>",
		"<p>x</b> <B>y</B> <b>z</b></p>":    "<p>x <B>y</B> z</p>",
		"<p>굵게 없음</p>":                      "<p>굵게 없음</p>",
	} {
		if got, _ := capBold(in, 1); got != want {
			t.Fatalf("capBold(%q) = %q, want %q", in, got, want)
		}
	}
	if got, kept := capBold("<p><b>a</b></p>", 0); got != "<p>a</p>" || kept != 0 {
		t.Fatalf("no room left unwraps all: %q %d", got, kept)
	}
}
