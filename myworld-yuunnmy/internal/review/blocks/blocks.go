// Package blocks is the draft format the writer produces, the owner edits and the desktop app
// will type into the editor: a title and an ordered list of blocks, each one editor action.
//
//	{"reviewId": "...", "title": "...", "blocks": [
//	  {"type": "text", "html": "<p style=\"text-align:center\"><b>...</b></p>"},
//	  {"type": "image", "file": "01_front.jpg"},
//	  {"type": "quote", "text": "..."}, {"type": "heading", "text": "..."}, {"type": "divider"}]}
//
// The package also holds the rules the server checks without a model: which HTML survives
// (Allowed), the sponsor notice at the top, image blocks pointing only at the review's photos,
// and every photo used. Pure functions, no I/O.
package blocks

import (
	"fmt"
	"html"
	"strings"
	"unicode/utf8"
)

// Block types. place and sticker exist in the editor but are left for the owner to add by hand.
const (
	TypeText    = "text"
	TypeImage   = "image"
	TypeQuote   = "quote"
	TypeHeading = "heading"
	TypeDivider = "divider"
)

// Types lists the block types a draft may hold, in the order the prompts name them.
var Types = []string{TypeText, TypeImage, TypeQuote, TypeHeading, TypeDivider}

// Bounds of a draft.
const (
	MaxTitle     = 200
	MaxBlocks    = 300
	MaxHTML      = 20000
	MaxShortText = 500
)

// DefaultSponsorText is the notice a sponsored review opens with when the owner sets none. The
// wording follows the design document's example for the fair-trade disclosure rule.
const DefaultSponsorText = "업체로부터 무료 식사를 제공받아 작성한 후기입니다."

// Document is one draft.
type Document struct {
	ReviewID string  `json:"reviewId"`
	Title    string  `json:"title"`
	Blocks   []Block `json:"blocks"`
}

// Block is one editor action. Only the field its Type uses is set.
type Block struct {
	Type string `json:"type"`
	HTML string `json:"html,omitempty"`
	File string `json:"file,omitempty"`
	Text string `json:"text,omitempty"`
}

// Context is what the checks need to know about the review.
type Context struct {
	Sponsored   bool
	SponsorText string
	// Files are the photos' export names (01_x.jpg, ...) in order.
	Files []string
}

func (c Context) sponsorText() string {
	if t := strings.TrimSpace(c.SponsorText); t != "" {
		return t
	}
	return DefaultSponsorText
}

// SponsorBlock is the text block a sponsored review opens with: centered and bold.
func SponsorBlock(text string) Block {
	return Block{Type: TypeText, HTML: `<p style="text-align:center"><b>` + html.EscapeString(text) + `</b></p>`}
}

// Check codes of the server's own checks. Each maps to the editor checklist item it backs.
const (
	CheckSponsorTop   = "SPONSOR_TOP"
	CheckFormat       = "ALLOWED_FORMAT"
	CheckImageFiles   = "IMAGE_FILES"
	CheckAllPhotos    = "ALL_PHOTOS_USED"
	CheckBlockContent = "BLOCK_CONTENT"
)

// Finding is the result of one server check.
type Finding struct {
	Code   string   `json:"code"`
	Name   string   `json:"name"`
	Pass   bool     `json:"pass"`
	Issues []string `json:"issues"`
}

/*
Normalize makes a draft safe to store, whoever wrote it:
  - text HTML keeps only the Allowed tags and styles; a text block left empty is dropped
  - block types outside Types are dropped, short texts are trimmed to one line
  - a sponsored review gets the sponsor block first, and loses any copy of it further down,
    and any copy of the default notice too when the owner set their own, so one notice shows

It returns what it changed, for the editor report. It never adds facts and never touches image
blocks: whether they point at real photos is for Check.
*/
func Normalize(d Document, c Context) (Document, []string) {
	var notes []string
	out := make([]Block, 0, len(d.Blocks)+1)
	sponsor := c.sponsorText()
	for i, b := range d.Blocks {
		n := i + 1
		switch b.Type {
		case TypeText:
			clean, removed := Sanitize(b.HTML)
			if len(removed) > 0 {
				notes = append(notes, fmt.Sprintf("%d번 블록에서 허용하지 않은 서식(%s)을 뺐습니다.", n, strings.Join(removed, ", ")))
			}
			if strings.TrimSpace(PlainText(clean)) == "" && !strings.Contains(clean, "<br") {
				notes = append(notes, fmt.Sprintf("%d번 블록은 글이 없어 뺐습니다.", n))
				continue
			}
			if t := PlainText(clean); c.Sponsored && (t == sponsor || t == DefaultSponsorText) {
				continue
			}
			out = append(out, Block{Type: TypeText, HTML: clean})
		case TypeImage:
			out = append(out, Block{Type: TypeImage, File: strings.TrimSpace(b.File)})
		case TypeQuote, TypeHeading:
			t := oneLine(b.Text)
			if t == "" {
				notes = append(notes, fmt.Sprintf("%d번 블록은 글이 없어 뺐습니다.", n))
				continue
			}
			out = append(out, Block{Type: b.Type, Text: t})
		case TypeDivider:
			out = append(out, Block{Type: TypeDivider})
		default:
			notes = append(notes, fmt.Sprintf("%d번 블록 종류 %q는 쓸 수 없어 뺐습니다.", n, b.Type))
		}
	}
	if c.Sponsored {
		out = append([]Block{SponsorBlock(sponsor)}, out...)
	}
	return Document{ReviewID: d.ReviewID, Title: oneLine(d.Title), Blocks: out}, notes
}

/*
Check runs the server's checks on a normalized draft. notes are what Normalize changed; they
make the format check fail so the writer sees them.
*/
func Check(d Document, c Context, notes []string) []Finding {
	sponsor := Finding{Code: CheckSponsorTop, Name: "협찬 문구가 맨 위", Pass: true, Issues: []string{}}
	if c.Sponsored && (len(d.Blocks) == 0 || d.Blocks[0].Type != TypeText || PlainText(d.Blocks[0].HTML) != c.sponsorText()) {
		sponsor.Pass = false
		sponsor.Issues = append(sponsor.Issues, "첫 블록이 협찬 문구가 아닙니다.")
	}

	format := Finding{Code: CheckFormat, Name: "허용한 서식만", Pass: len(notes) == 0, Issues: append([]string{}, notes...)}

	known := map[string]bool{}
	for _, f := range c.Files {
		known[f] = true
	}
	images := Finding{Code: CheckImageFiles, Name: "사진 블록이 이 리뷰의 사진", Pass: true, Issues: []string{}}
	used := map[string]bool{}
	for i, b := range d.Blocks {
		if b.Type != TypeImage {
			continue
		}
		if !known[b.File] {
			images.Pass = false
			images.Issues = append(images.Issues, fmt.Sprintf("%d번 블록의 사진 %q는 이 리뷰에 없습니다.", i+1, b.File))
			continue
		}
		if used[b.File] {
			images.Pass = false
			images.Issues = append(images.Issues, fmt.Sprintf("%d번 블록의 사진 %q를 두 번 넣었습니다.", i+1, b.File))
		}
		used[b.File] = true
	}

	all := Finding{Code: CheckAllPhotos, Name: "사진을 모두 씀", Pass: true, Issues: []string{}}
	for _, f := range c.Files {
		if !used[f] {
			all.Pass = false
			all.Issues = append(all.Issues, fmt.Sprintf("사진 %q를 쓰지 않았습니다.", f))
		}
	}

	content := Finding{Code: CheckBlockContent, Name: "제목과 블록", Pass: true, Issues: []string{}}
	if d.Title == "" || utf8.RuneCountInString(d.Title) > MaxTitle {
		content.Pass = false
		content.Issues = append(content.Issues, fmt.Sprintf("제목은 1자부터 %d자 사이여야 합니다.", MaxTitle))
	}
	if len(d.Blocks) == 0 || len(d.Blocks) > MaxBlocks {
		content.Pass = false
		content.Issues = append(content.Issues, fmt.Sprintf("블록은 1개부터 %d개 사이여야 합니다.", MaxBlocks))
	}
	for i, b := range d.Blocks {
		if (b.Type == TypeText && utf8.RuneCountInString(b.HTML) > MaxHTML) ||
			((b.Type == TypeQuote || b.Type == TypeHeading) && utf8.RuneCountInString(b.Text) > MaxShortText) {
			content.Pass = false
			content.Issues = append(content.Issues, fmt.Sprintf("%d번 블록이 너무 깁니다.", i+1))
		}
	}
	return []Finding{sponsor, format, images, all, content}
}

// Passed reports whether every finding passed.
func Passed(fs []Finding) bool {
	for _, f := range fs {
		if !f.Pass {
			return false
		}
	}
	return true
}

// Blocking reports the findings that stop a draft from being saved by hand or confirmed: an image
// that is not the review's photo, or a title or block out of bounds. Unused photos and removed
// formatting are reported but do not block.
func Blocking(fs []Finding) []Finding {
	var out []Finding
	for _, f := range fs {
		if !f.Pass && (f.Code == CheckImageFiles || f.Code == CheckBlockContent || f.Code == CheckSponsorTop) {
			out = append(out, f)
		}
	}
	return out
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
