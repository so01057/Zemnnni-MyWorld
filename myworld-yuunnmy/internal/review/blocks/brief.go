package blocks

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Brief is everything the writer and the editor know about one review: the approved style
// guide, the posting concept, what the owner gave (store name, category, location, the store
// picked on the map, the dishes ordered, point lines, photos with captions, whether there is a sponsor code), similar past posts, and after the first draft the web
// facts the writer found with their source pages. Facts a photo cannot show come only from the
// points or a web source.
type Brief struct {
	// PostType is PostVlog for a vlog (T-128): StoreName is then its topic, Places the places visited
	// in order, and Place and Location stay unused. Anything else is a store review.
	PostType     string
	Places       []Place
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
	Points []string
	// SponsorCode is the review's cleaned sponsor code. The server puts it on top; prompts only
	// say that there is one and never carry it.
	SponsorCode string
	// ExtraRequest is the owner's extra request for this review (T-40bi), empty when none. It is
	// an instruction the writer follows inside its rules, not data, so prompts write it in its own
	// section after the data.
	ExtraRequest string
	// OwnerFeedback are the owner's feedbacks this version follows (T-40cs): the chain of the
	// version it was rewritten from and the feedback of this run last, oldest first. Empty on a
	// first draft. Like the extra request they are instructions, and a fact the owner wrote in them
	// is as good a source as a point, so every prompt of the run carries them.
	OwnerFeedback []string
	Photos        []Photo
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
	// Plan is the photo plan (BuildPlan): the photos the draft uses, in slots the writer keeps. Nil
	// when there is none (PlanNote says why); the writer then places every photo itself.
	Plan     *Plan
	PlanNote string
	// KeepPhotos leaves the photos where the draft has them: a rewrite of a draft the owner placed by hand.
	KeepPhotos bool
	// Tags are the tags of the draft a rewrite starts from (T-40da), which the writer changes only
	// when the feedback is about them. Empty on a first draft.
	Tags []string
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
	// TakenAt is when the photo was taken by the camera's own clock, nil when the file did not say.
	TakenAt *time.Time
	// Menu is the owner's tag: an ordered dish's name, NoMenu for a photo that is no dish, or empty
	// when the owner left it to the writer.
	Menu string
	// Use is the owner's UseIn or UseOut, empty when the plan decides.
	Use  string
	JPEG []byte
	// Seen is what the photo analysis saw, the owner's word already over it; nil when the photo
	// has no analysis and the writer reads it itself.
	Seen *PhotoInsight
}

/*
PhotoInsight is a photo's analysis as the models read it: Kind is one of 외관, 내부, 메뉴판, 밑반찬, 음식, 기타
(empty when unknown), Menu the ordered dish (empty when none or unknown), each marked when the
owner set it; Score is 1 to 5 and Note one line. A menu board read for names and prices has its lines.
*/
type PhotoInsight struct {
	Kind        string
	KindByOwner bool
	Menu        string
	MenuByOwner bool
	Score       int
	Note        string
	// Confidence is the analysis's 0 to 1 on the kind (and the dish).
	Confidence float64
	// MenuRead is set once a menu board was read; MenuItems are its lines.
	MenuRead  bool
	MenuItems []MenuLine
}

// KindFood is the PhotoInsight and PhotoNote kind of a dish.
const KindFood = "음식"

// PhotoNote sources.
const (
	NoteByAnalysis = "analysis"
	NoteByWriter   = "writer"
)

/*
PhotoNote is the writer's reading of one photo before it places it: Kind is one of 외관, 내부, 메뉴판, 밑반찬, 음식, 기타,
Menu the ordered dish it shows (MenuUnknown when the writer cannot tell), nil when it is no dish,
and Note one line about what stands out.
*/
type PhotoNote struct {
	File string  `json:"file"`
	Kind string  `json:"kind"`
	Menu *string `json:"menu"`
	Note string  `json:"note"`
	// Score is the analysis's 1 to 5, zero for a writer's note.
	Score int `json:"score,omitempty"`
	// Source is NoteByAnalysis or NoteByWriter.
	Source string `json:"source,omitempty"`
}

/*
PhotoPlan is the photo reading the editor and the fixes judge the draft against: the writer's
notes in its order, each replaced by the analysis when the photo has one, then the analysed photos
the writer left out in upload order. A writer's note never keeps a dish the owner overrode: a dish
tag becomes its menu (and the kind 음식), a NoMenu tag drops the menu (and 음식 becomes 기타). So the
saved report and the editor's section never show a dish other than the owner's.
*/
func PhotoPlan(photos []Photo, writer []PhotoNote) []PhotoNote {
	byFile := map[string]Photo{}
	for _, p := range photos {
		byFile[p.File] = p
	}
	out := []PhotoNote{}
	seen := map[string]bool{}
	for _, n := range writer {
		p, ok := byFile[n.File]
		if !ok || seen[n.File] {
			continue
		}
		seen[n.File] = true
		if p.Seen != nil {
			out = append(out, insightNote(p))
			continue
		}
		n.Source = NoteByWriter
		switch {
		case p.Menu == NoMenu:
			n.Menu = nil
			if n.Kind == KindFood {
				n.Kind = "기타"
			}
		case p.Menu != "":
			m := p.Menu
			n.Menu, n.Kind = &m, KindFood
		}
		out = append(out, n)
	}
	for _, p := range photos {
		if !seen[p.File] && p.Seen != nil {
			out = append(out, insightNote(p))
		}
	}
	return out
}

/* insightNote is the plan line of an analysed photo: an unknown dish of a food photo is MenuUnknown. */
func insightNote(p Photo) PhotoNote {
	s := p.Seen
	n := PhotoNote{File: p.File, Kind: s.Kind, Note: s.Note, Score: s.Score, Source: NoteByAnalysis}
	if n.Kind == "" {
		n.Kind = "기타"
	}
	if n.Kind == KindFood {
		m := s.Menu
		if m == "" {
			m = MenuUnknown
		}
		n.Menu = &m
	}
	return n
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
	texts := append([]string{b.StoreName, b.ExtraRequest}, b.Points...)
	texts = append(texts, b.OwnerFeedback...)
	for _, p := range b.Photos {
		texts = append(texts, p.Caption)
	}
	return Context{PostType: b.PostType, Places: b.Places, SponsorCode: b.SponsorCode, Files: files, MinChars: b.MinChars, Menus: b.Menus, Place: b.Place,
		PhotoMenus: tags, Plan: b.Plan, KeepPhotos: b.KeepPhotos, OwnerTexts: texts}
}

// Vlog reports whether the post is a vlog.
func (b Brief) Vlog() bool { return b.PostType == PostVlog }

// BuildPlan is the photo plan of the post: BuildVlogPlan for a vlog, else BuildPlan.
func (b Brief) BuildPlan() (*Plan, string) {
	if b.Vlog() {
		return BuildVlogPlan(b.Photos)
	}
	return BuildPlan(b.Photos, b.Menus)
}

// Searchable reports whether the writer has somewhere to look the store up: the owner's location
// or the place picked on the map. A vlog needs a place.
func (b Brief) Searchable() bool {
	if b.Vlog() {
		return len(b.Places) > 0
	}
	return strings.TrimSpace(b.Location) != "" || (b.Place != nil && strings.TrimSpace(b.Place.Name) != "")
}

// Sponsored reports whether the review is sponsored: it has a sponsor code.
func (b Brief) Sponsored() bool { return b.Context().sponsored() }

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
			v = codeMark{Type: x.Type, SponsorCode: "협찬 코드 있음(서버가 넣음)"}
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
	SponsorCode string `json:"sponsorCode"`
}

func compact(v any) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	return strings.TrimSpace(b.String()), err
}
