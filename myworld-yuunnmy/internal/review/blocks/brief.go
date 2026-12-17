package blocks

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// Brief is everything the writer and the editor know about one review: the approved style
// guide, the owner's memo, the photos as names and captions (never the images), the sponsor
// notice, and similar past posts. The memo is the only source of facts.
type Brief struct {
	GuideVersion int
	Guide        string
	StoreName    string
	// Memo is the owner's notes as labeled lines, in the order the owner sees them.
	Memo        []MemoLine
	Sponsored   bool
	SponsorText string
	Photos      []Photo
	// Examples are similar past posts, already written out as text.
	Examples []string
}

// MemoLine is one labeled note (메뉴, 가격, ...).
type MemoLine struct {
	Label string
	Value string
}

// Photo is one photo as the models see it.
type Photo struct {
	File    string
	Caption string
}

// Context is the part of the brief the server's checks use.
func (b Brief) Context() Context {
	files := make([]string, len(b.Photos))
	for i, p := range b.Photos {
		files[i] = p.File
	}
	return Context{Sponsored: b.Sponsored, SponsorText: b.SponsorText, Files: files}
}

// SponsorNotice is the notice text a sponsored review opens with.
func (b Brief) SponsorNotice() string { return b.Context().sponsorText() }

// ErrNoJSON is a model answer with no JSON object in it.
var ErrNoJSON = errors.New("답에 JSON 객체가 없음")

// ExtractJSON takes the JSON object out of a model answer: code fences and any words around the
// outermost braces are dropped.
func ExtractJSON(text string) ([]byte, error) {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end < start {
		return nil, ErrNoJSON
	}
	raw := []byte(text[start : end+1])
	if !json.Valid(raw) {
		return nil, ErrNoJSON
	}
	return raw, nil
}

// PromptJSON writes a draft's title and blocks for a prompt: indented, HTML left as written
// (encoding/json would turn < into \u003c, which the model then copies).
func PromptJSON(d Document) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(struct {
		Title  string  `json:"title"`
		Blocks []Block `json:"blocks"`
	}{d.Title, d.Blocks})
	return strings.TrimSpace(b.String()), err
}
