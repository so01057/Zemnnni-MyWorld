package blocks

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// Brief is everything the writer and the editor know about one review: the approved style
// guide, the posting concept, what the owner gave (store name, category, location, the store
// picked on the map, the dishes ordered, point lines, photos with captions, sponsor notice), similar past posts, and after the first draft the web
// facts the writer found with their source pages. Facts a photo cannot show come only from the
// points or a web source.
type Brief struct {
	GuideVersion int
	Guide        string
	Concept      Concept
	StoreName    string
	Category     string
	// Location is where the store is, as the owner wrote it. With no location and no place there
	// is no web search.
	Location string
	// Place is the store the owner picked from the map search, nil when none.
	Place *Place
	// Menus are the dishes the owner ordered, names as the owner wrote them.
	Menus []Menu
	// Points are the owner's lines, in the owner's order.
	Points      []string
	Sponsored   bool
	SponsorText string
	// Sponsor is the sponsor the review picked, nil when none; the server puts its banner on top.
	Sponsor *Sponsor
	// SponsorCode is the review's cleaned sponsor code. The server puts it on top; prompts only
	// say that there is one and never carry it.
	SponsorCode string
	Photos      []Photo
	// Examples are similar past posts, already written out as text.
	Examples []string
	// WebFacts are the facts from the web the first draft used, each with a page the search
	// really returned. Fixes and reviews take them as given; they never search again.
	WebFacts []WebFact
	// PhotoPlan is what the first draft's writer saw in each photo (kind, dish, a line), given to
	// the editor and the fixes so they judge the words beside a photo against it. Empty until then.
	PhotoPlan []PhotoNote
	// MinChars is the shortest body the drafts should have; zero turns the length check off.
	MinChars int
}

// Concept is the posting concept a draft is written in: a mood, never the owner's tone, which
// the style guide sets and which wins when the two disagree.
type Concept struct {
	ID           string
	Name         string
	WriterPrompt string
	EditorPrompt string
}

// Photo is one photo as the models see it. JPEG is its preview image for the writer to look
// at; empty when there is none, and the photo is then known by its name and caption only.
type Photo struct {
	File    string
	Caption string
	// Menu is the owner's tag: an ordered dish's name, NoMenu for a photo that is no dish, or empty
	// when the owner left it to the writer.
	Menu string
	JPEG []byte
}

/*
PhotoNote is the writer's reading of one photo before it places it: Kind is one of 외관, 내부, 메뉴판, 음식, 기타,
Menu the ordered dish it shows (MenuUnknown when the writer cannot tell), nil when it is no dish,
and Note one line about what stands out.
*/
type PhotoNote struct {
	File string  `json:"file"`
	Kind string  `json:"kind"`
	Menu *string `json:"menu"`
	Note string  `json:"note"`
}

// MenuUnknown is PhotoNote.Menu of a dish the writer could not match to an ordered one.
const MenuUnknown = "모름"

/*
CleanPhotoPlan keeps one note per photo of files, the first one, in the order the writer gave,
with its fields on one line; notes for other files go. An empty menu is nil.
*/
func CleanPhotoPlan(in []PhotoNote, files []string) []PhotoNote {
	known := map[string]bool{}
	for _, f := range files {
		known[f] = true
	}
	out := []PhotoNote{}
	seen := map[string]bool{}
	for _, n := range in {
		n.File, n.Kind, n.Note = strings.TrimSpace(n.File), oneLine(n.Kind), oneLine(n.Note)
		if !known[n.File] || seen[n.File] {
			continue
		}
		seen[n.File] = true
		if n.Menu != nil {
			m := oneLine(*n.Menu)
			n.Menu = &m
			if m == "" {
				n.Menu = nil
			}
		}
		out = append(out, n)
	}
	return out
}

// WebFact is one fact found on the web and the page it came from.
type WebFact struct {
	Fact string `json:"fact"`
	URL  string `json:"url"`
}

// Context is the part of the brief the server's checks use.
func (b Brief) Context() Context {
	files := make([]string, len(b.Photos))
	tags := map[string]string{}
	for i, p := range b.Photos {
		files[i] = p.File
		if p.Menu != "" {
			tags[p.File] = p.Menu
		}
	}
	return Context{Sponsored: b.Sponsored, SponsorText: b.SponsorText, Sponsor: b.Sponsor, SponsorCode: b.SponsorCode, Files: files, MinChars: b.MinChars, Menus: b.Menus, Place: b.Place,
		PhotoMenus: tags}
}

// Searchable reports whether the writer has somewhere to look the store up: the owner's location
// or the place picked on the map.
func (b Brief) Searchable() bool {
	return strings.TrimSpace(b.Location) != "" || (b.Place != nil && strings.TrimSpace(b.Place.Name) != "")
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

// PromptJSON writes a draft's title and blocks for a prompt: no indentation, one block per line
// so the model can count them, HTML left as written (encoding/json would turn < into \u003c, which
// the model then copies). The writer answers a fix in the same shape, so a compact draft here
// keeps its answer short too. A sponsorBanner block with a sponsor code goes as codeMark: the code
// itself never reaches a model.
func PromptJSON(d Document) (string, error) {
	var b strings.Builder
	title, err := compact(d.Title)
	if err != nil {
		return "", err
	}
	b.WriteString(`{"title":` + title + `,"blocks":[`)
	for i, x := range d.Blocks {
		var v any = x
		if x.Type == TypeSponsorBanner && x.Code != "" {
			v = codeMark{Type: x.Type, Name: x.Name, SponsorCode: "협찬 코드 있음(서버가 넣음)"}
		}
		line, err := compact(v)
		if err != nil {
			return "", err
		}
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString("\n" + line)
	}
	b.WriteString("\n]}")
	return b.String(), nil
}

/* codeMark is how a prompt shows a sponsorBanner block with a sponsor code. */
type codeMark struct {
	Type        string `json:"type"`
	Name        string `json:"name,omitempty"`
	SponsorCode string `json:"sponsorCode"`
}

func compact(v any) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	return strings.TrimSpace(b.String()), err
}
