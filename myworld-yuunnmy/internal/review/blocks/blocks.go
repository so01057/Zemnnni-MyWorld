// Package blocks is the draft format the writer produces, the owner edits and the desktop app
// will type into the editor: a title and an ordered list of blocks, each one editor action.
//
//	{"reviewId": "...", "title": "...", "blocks": [
//	  {"type": "text", "html": "<p style=\"text-align:center\"><b>...</b></p>"},
//	  {"type": "image", "file": "01_front.jpg"},
//	  {"type": "quote", "text": "..."}, {"type": "heading", "text": "..."}, {"type": "divider"},
//	  {"type": "place", "name": "...", "address": "...", "link": "...", "mapx": "...", "mapy": "..."}]}
//
// A review that carries the campaign's sponsor code is a sponsored review and opens with
// {"type": "sponsorBanner", "code": "<a ...><img ...></a>", "codeSummary": {"linkHost": "...", "links": 1, "images": 1}}.
// The disclosure is in the code's image, so there is no notice text (T-40bg).
//
// The package also holds the rules the server checks without a model: which HTML survives
// (Allowed), the sponsor code at the top, image blocks pointing only at the review's photos,
// every photo used, text next to every photo, no photos piled at the end, the body's length, the
// ordered dishes named and each written about in two or more blocks, no address or distance in
// the body, only the ordered dishes' prices, and
// photos the owner tagged introduced as their dish. A vlog (PostVlog) has its own plan, place cards
// and checks (vlog.go). Pure functions, no I/O.
package blocks

import (
	"fmt"
	"html"
	"slices"
	"strings"
	"unicode/utf8"
)

// Block types a model may write. place (TypePlace) is added by the server from the review's place,
// sponsorBanner (TypeSponsorBanner) from the review's sponsor code; sticker exists in the editor
// but is left for the owner to add by hand.
const (
	TypeText    = "text"
	TypeImage   = "image"
	TypeQuote   = "quote"
	TypeHeading = "heading"
	TypeDivider = "divider"
)

// TypeSponsorBanner is the review's sponsor code (Code). Only the server writes it, at the very top
// of a review that has a code. A draft stored before T-40bg may still hold one without a code (a
// sponsor's banner image): LegacyDropped takes those out when a draft is read.
const TypeSponsorBanner = "sponsorBanner"

// Types lists the block types the writer may write, in the order the prompts name them. A collage
// (TypeImageGroup) or a slide (TypeImageStrip) only where the photo plan has one.
var Types = []string{TypeText, TypeImage, TypeImageGroup, TypeImageStrip, TypeQuote, TypeHeading, TypeDivider}

// Bounds of a draft.
const (
	MaxTitle     = 200
	MaxBlocks    = 300
	MaxHTML      = 20000
	MaxShortText = 500
)

// DefaultMinChars is the shortest body a draft should have when the service sets nothing.
const DefaultMinChars = 1000

// Document is one draft.
type Document struct {
	ReviewID string  `json:"reviewId"`
	Title    string  `json:"title"`
	Blocks   []Block `json:"blocks"`
}

// Block is one editor action. Only the fields its Type uses are set: a place block has the name,
// address, link and coordinates of the review's place.
type Block struct {
	Type string `json:"type"`
	// Code is a sponsorBanner block's cleaned sponsor code (CleanSponsorCode), CodeSummary what it holds.
	Code        string       `json:"code,omitempty"`
	CodeSummary *CodeSummary `json:"codeSummary,omitempty"`
	HTML        string       `json:"html,omitempty"`
	File        string       `json:"file,omitempty"`
	// Files are the photos of a collage (imageGroup) or a slide (imageStrip), in order.
	Files   []string `json:"files,omitempty"`
	Text    string   `json:"text,omitempty"`
	Name    string   `json:"name,omitempty"`
	Address string   `json:"address,omitempty"`
	Link    string   `json:"link,omitempty"`
	Mapx    string   `json:"mapx,omitempty"`
	Mapy    string   `json:"mapy,omitempty"`
}

// Context is what the checks need to know about the review.
type Context struct {
	// PostType is PostVlog for a vlog; anything else is a store review. Places are a vlog's places in
	// the order visited; a vlog has no Place and a store review no Places.
	PostType string
	Places   []Place
	// SponsorCode is the review's cleaned sponsor code, empty when it has none. A review with one is
	// sponsored and opens with a sponsorBanner block that carries it.
	SponsorCode string
	// Files are the photos' export names (01_x.jpg, ...) in order.
	Files []string
	// MinChars is the shortest body the length check accepts. Zero turns the check off.
	MinChars int
	// Menus are the dishes the owner ordered; each name should show up in the body.
	Menus []Menu
	// PhotoMenus are the owner's photo tags by export name: a dish of Menus, or NoMenu. A photo
	// without a tag is not in it.
	PhotoMenus map[string]string
	// Place is the review's place, nil when it has none. Normalize puts it in a place block.
	Place *Place
	// Edited is set when the owner wrote the draft by hand: the place block stays where they left
	// it (or gone, if they deleted it) instead of going last, and their bold is kept as they set it.
	// The photo plan then only says which photos count as used and which prices the menu board gives.
	Edited bool
	// Plan is the photo plan, nil when there is none. It holds a generated draft (Arrange and the
	// PHOTO_PLAN_* checks) unless Edited or KeepPhotos is set.
	Plan       *Plan
	KeepPhotos bool
	// OwnerTexts are the owner's own words about a vlog (topic, points, captions, extra request,
	// feedback): the only source of a distance its body may give (noDistance).
	OwnerTexts []string
}

/* vlog reports whether the review is a vlog. */
func (c Context) vlog() bool { return c.PostType == PostVlog }

/* places are the places of the review, whichever its type. */
func (c Context) places() []Place {
	if c.vlog() {
		return c.Places
	}
	if c.Place != nil {
		return []Place{*c.Place}
	}
	return nil
}

/* sponsored reports whether the review is sponsored: it has a sponsor code. */
func (c Context) sponsored() bool { return c.SponsorCode != "" }

/*
SponsorTop is what a sponsored review opens with: one sponsorBanner block carrying the review's
sponsor code. It is empty for a review without a code.
*/
func SponsorTop(c Context) []Block {
	if !c.sponsored() {
		return nil
	}
	sum := SummarizeSponsorCode(c.SponsorCode)
	return []Block{{Type: TypeSponsorBanner, Code: c.SponsorCode, CodeSummary: &sum}}
}

/* TopCount is how many blocks of d, from the first, are the sponsor top SponsorTop gives. */
func TopCount(d Document, c Context) int {
	top := SponsorTop(c)
	for i, want := range top {
		if i >= len(d.Blocks) || d.Blocks[i].Type != want.Type || d.Blocks[i].Code != want.Code {
			return 0
		}
	}
	return len(top)
}

/*
LegacyDropped is a stored draft's blocks without the sponsorBanner blocks that carry no code: the
sponsor banners drafts got before T-40bg, when sponsors had banners. Nothing reads those any more,
so a draft read from the store loses them and shows the rest as it was.
*/
func LegacyDropped(bs []Block) []Block {
	out := bs[:0:0]
	for _, b := range bs {
		if b.Type == TypeSponsorBanner && b.Code == "" {
			continue
		}
		out = append(out, b)
	}
	return out
}

// Check codes of the server's own checks. Each maps to the editor checklist item it backs.
const (
	CheckSponsorTop   = "SPONSOR_TOP"
	CheckFormat       = "ALLOWED_FORMAT"
	CheckImageFiles   = "IMAGE_FILES"
	CheckAllPhotos    = "ALL_PHOTOS_USED"
	CheckBlockContent = "BLOCK_CONTENT"
	CheckPhotoText    = "PHOTO_TEXT"
	CheckMinLength    = "MIN_LENGTH"
	CheckMenus        = "MENUS_MENTIONED"
	CheckNoAddress    = "NO_ADDRESS"
	CheckPhotoTail    = "PHOTO_TAIL"
	CheckNoDistance   = "NO_DISTANCE"
	CheckPriceSource  = "PRICE_SOURCE"
	CheckPhotoMenuTag = "PHOTO_MENU_TAG"
	// The photo plan's checks (T-40bl).
	CheckPhotoPlanOrder = "PHOTO_PLAN_ORDER"
	CheckPhotoPlanText  = "PHOTO_PLAN_TEXT"
	CheckMenuBoardText  = "MENUBOARD_TEXT"
	CheckMenuDepth      = "MENU_DEPTH"
)

// MarkdownNote is what Normalize reports for a block whose markdown it cleared.
const MarkdownNote = "%d번 블록의 마크다운 기호(*, #, 줄 앞 -, 백틱)를 정리했습니다. 기호는 쓰지 않고, 강조는 굵게 서식으로만 씁니다."

// TailWords is the least length of the words next to the draft's last photo.
const TailWords = 20

// Finding is the result of one server check.
type Finding struct {
	Code   string   `json:"code"`
	Name   string   `json:"name"`
	Pass   bool     `json:"pass"`
	Issues []string `json:"issues"`
}

/*
Normalize makes a draft safe to store, whoever wrote it:
  - text HTML keeps only the Allowed tags and styles, and loses the markdown a model leaves
    (Unmark: **글** becomes bold, list and heading marks, stray *, # and backticks go); a
    text block left empty is dropped. In a writer's or editor's draft bold is kept sparse
    (capBold): the first MaxBoldPerBlock run of a text block and the first MaxBoldPerDraft of the
    draft stay bold, in order, and the rest lose the mark but keep their words, without a note.
    An owner's edit (c.Edited) keeps all its bold: they set it on purpose. A
    text block written with text instead of html gets it as one <p>. Formatting left out means
    its default (a <p> with no style is left aligned, text with no <span> keeps the editor's
    color, no <b> is not bold), so the writer leaves defaults out and nothing needs filling in
  - block types outside Types are dropped, short texts are trimmed to one line and lose their
    markdown too
  - a review with a sponsor code gets it first (SponsorTop: one sponsorBanner block). A
    sponsorBanner block anywhere else is dropped without a note: a model never writes one, and an
    owner who deletes or moves it gets it back on top (the sponsor rule)
  - a review with a place gets it as the last block of a written draft, and only that one (see
    placeBlocks for the owner's edits). A vlog's cards stand where the writer or the owner put them
    (vlogPlaces)

It returns what it changed, for the editor report. It never adds facts and never touches image
blocks: whether they point at real photos is for Check.
*/
func Normalize(d Document, c Context) (Document, []string) {
	var notes []string
	out := make([]Block, 0, len(d.Blocks)+1)
	bold := 0
	for i, b := range d.Blocks {
		n := i + 1
		switch b.Type {
		case TypeText:
			if strings.TrimSpace(b.HTML) == "" && strings.TrimSpace(b.Text) != "" {
				b.HTML = "<p>" + html.EscapeString(oneLine(b.Text)) + "</p>"
			}
			clean, removed := Sanitize(b.HTML)
			u, unmarked := Unmark(clean)
			if unmarked {
				clean = u
			}
			if len(removed) > 0 {
				notes = append(notes, fmt.Sprintf("%d번 블록에서 허용하지 않은 서식(%s)을 뺐습니다.", n, strings.Join(removed, ", ")))
			}
			if unmarked {
				notes = append(notes, fmt.Sprintf(MarkdownNote, n))
			}
			if strings.TrimSpace(PlainText(clean)) == "" && !strings.Contains(clean, "<br") {
				notes = append(notes, fmt.Sprintf("%d번 블록은 글이 없어 뺐습니다.", n))
				continue
			}
			if !c.Edited {
				var kept int
				clean, kept = capBold(clean, min(MaxBoldPerBlock, MaxBoldPerDraft-bold))
				bold += kept
			}
			out = append(out, Block{Type: TypeText, HTML: clean})
		case TypeImage:
			out = append(out, Block{Type: TypeImage, File: strings.TrimSpace(b.File)})
		case TypeImageGroup, TypeImageStrip:
			var files []string
			for _, f := range append(slices.Clone(b.Files), b.File) {
				if f = strings.TrimSpace(f); f != "" {
					files = append(files, f)
				}
			}
			if len(files) == 0 {
				notes = append(notes, fmt.Sprintf("%d번 블록은 사진이 없어 뺐습니다.", n))
				continue
			}
			out = append(out, Block{Type: b.Type, Files: files})
		case TypeQuote, TypeHeading:
			t := oneLine(b.Text)
			if u, ok := unmarkLine(t); ok {
				t = u
				notes = append(notes, fmt.Sprintf(MarkdownNote, n))
			}
			if t == "" {
				notes = append(notes, fmt.Sprintf("%d번 블록은 글이 없어 뺐습니다.", n))
				continue
			}
			out = append(out, Block{Type: b.Type, Text: t})
		case TypeDivider:
			out = append(out, Block{Type: TypeDivider})
		case TypePlace:
			/* The name and address only tell which of a vlog's places it is; placeBlocks fills the card from the review. */
			out = append(out, Block{Type: TypePlace, Name: oneLine(b.Name), Address: oneLine(b.Address)})
		case TypeSponsorBanner:
			continue
		default:
			notes = append(notes, fmt.Sprintf("%d번 블록 종류 %q는 쓸 수 없어 뺐습니다.", n, b.Type))
		}
	}
	out = placeBlocks(out, c)
	out = append(SponsorTop(c), out...)
	return Document{ReviewID: d.ReviewID, Title: oneLine(d.Title), Blocks: out}, notes
}

/*
Check runs the server's checks on a normalized draft. notes are what Normalize changed; they
make the format check fail so the writer sees them.
*/
func Check(d Document, c Context, notes []string) []Finding {
	sponsor := Finding{Code: CheckSponsorTop, Name: "협찬 코드가 맨 위", Pass: true, Issues: []string{}}
	if c.sponsored() && TopCount(d, c) == 0 {
		sponsor.Pass = false
		sponsor.Issues = append(sponsor.Issues, "첫 블록이 이 리뷰의 협찬 코드가 아닙니다.")
	}

	format := Finding{Code: CheckFormat, Name: "허용한 서식만", Pass: len(notes) == 0, Issues: append([]string{}, notes...)}

	known := map[string]bool{}
	for _, f := range c.Files {
		known[f] = true
	}
	images := Finding{Code: CheckImageFiles, Name: "사진 블록이 이 리뷰의 사진", Pass: true, Issues: []string{}}
	used := map[string]bool{}
	for i, b := range d.Blocks {
		for _, file := range PhotoFiles(b) {
			if !known[file] {
				images.Pass = false
				images.Issues = append(images.Issues, fmt.Sprintf("%d번 블록의 사진 %q는 이 리뷰에 없습니다.", i+1, file))
				continue
			}
			if used[file] {
				images.Pass = false
				images.Issues = append(images.Issues, fmt.Sprintf("%d번 블록의 사진 %q를 두 번 넣었습니다.", i+1, file))
			}
			used[file] = true
		}
	}

	all := Finding{Code: CheckAllPhotos, Name: "사진을 모두 씀", Pass: true, Issues: []string{}}
	want := c.Files
	if c.Plan != nil && len(c.Plan.Slots) > 0 {
		all.Name = "고른 사진을 모두 씀"
		want = c.Plan.Files()
	}
	for _, f := range want {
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
	if c.vlog() {
		return vlogChecks(d, c, []Finding{sponsor, format, images, all, content})
	}
	out := []Finding{sponsor, format, images, all, content, photoText(d, c), minLength(d, c), menusMentioned(d, c),
		noAddress(d, c), photoTail(d, c), noDistance(d, c), priceSource(d, c), menuDepth(d, c)}
	if c.Placing() {
		return append(out, photoPlanOrder(d, c), photoPlanText(d, c), menuBoardText(d, c))
	}
	return append(out, photoMenuTag(d, c))
}

/*
photoTail fails photos left at the end: two or more photos after the last words of the body (the
place block does not count), or a last photo whose words right before or after it are shorter
than TailWords characters, like a one-line "사진 한 장 놓을게요". Each photo belongs next to the
paragraph about what it shows.
*/
func photoTail(d Document, c Context) Finding {
	f := Finding{Code: CheckPhotoTail, Name: "맨 끝에 사진을 몰아 두지 않음", Pass: true, Issues: []string{}}
	lastPhoto, tail := -1, 0
	for i, b := range d.Blocks {
		switch {
		case IsPhoto(b.Type):
			lastPhoto = i
			tail++
		case isWords(d, c, i):
			tail = 0
		}
	}
	if lastPhoto < 0 {
		return f
	}
	if tail >= 2 {
		f.Pass = false
		f.Issues = append(f.Issues, fmt.Sprintf("마지막 글 뒤에 사진 %d장이 몰려 있습니다. 사진마다 그 사진이 보여 주는 메뉴나 장면을 말하는 문단 곁으로 옮겨 주세요.", tail))
	}
	near := 0
	for _, i := range []int{lastPhoto - 1, lastPhoto + 1} {
		if i >= 0 && i < len(d.Blocks) && isWords(d, c, i) {
			near = max(near, utf8.RuneCountInString(bodyText(d.Blocks[i])))
		}
	}
	if near < TailWords {
		f.Pass = false
		f.Issues = append(f.Issues, fmt.Sprintf("마지막 사진(%d번 블록, %s) 곁의 글이 %d자입니다. 그 사진이 보여 주는 메뉴나 장면을 %d자 이상 말하는 문단 곁에 두고, \"사진 한 장 놓을게요\" 같은 군말은 쓰지 않습니다.",
			lastPhoto+1, strings.Join(PhotoFiles(d.Blocks[lastPhoto]), ", "), near, TailWords))
	}
	return f
}

/*
photoText fails every photo whose neighbours on both sides are photos, dividers, the sponsor
code or nothing: a photo needs words about it right before or after it. Two photos in a row
pass when text stands before and after the pair; in a run of three the middle one fails. A collage
or a slide is one photo block: its words stand before or after it, never between its photos.
*/
func photoText(d Document, c Context) Finding {
	f := Finding{Code: CheckPhotoText, Name: "사진마다 설명 글", Pass: true, Issues: []string{}}
	n := 0
	for i, b := range d.Blocks {
		if !IsPhoto(b.Type) {
			continue
		}
		n++
		if (i > 0 && isWords(d, c, i-1)) || (i+1 < len(d.Blocks) && isWords(d, c, i+1)) {
			continue
		}
		f.Pass = false
		f.Issues = append(f.Issues, fmt.Sprintf("%d번째 사진(%d번 블록, %s) 앞뒤에 그 사진 이야기를 하는 글이 없습니다.", n, i+1, strings.Join(PhotoFiles(b), ", ")))
	}
	return f
}

func isWords(d Document, c Context, i int) bool {
	if isSponsor(d, c, i) {
		return false
	}
	return bodyText(d.Blocks[i]) != ""
}

/* isSponsor reports whether block i belongs to the sponsor top: the sponsor code. */
func isSponsor(d Document, c Context, i int) bool {
	return c.sponsored() && i < TopCount(d, c)
}

func bodyText(b Block) string {
	switch b.Type {
	case TypeText:
		return PlainText(b.HTML)
	case TypeQuote, TypeHeading:
		return oneLine(b.Text)
	}
	return ""
}

/*
Chars is the length of a draft's body: the characters of its text, quote and heading blocks
without tags, spaces counted, the sponsor top left out.
*/
func Chars(d Document, c Context) int {
	n := 0
	for i, b := range d.Blocks {
		if isSponsor(d, c, i) {
			continue
		}
		n += utf8.RuneCountInString(bodyText(b))
	}
	return n
}

func minLength(d Document, c Context) Finding {
	f := Finding{Code: CheckMinLength, Name: "본문 최소 글자 수", Pass: true, Issues: []string{}}
	if c.MinChars <= 0 {
		return f
	}
	if n := Chars(d, c); n < c.MinChars {
		f.Pass = false
		f.Issues = append(f.Issues, fmt.Sprintf("본문이 %d자입니다(공백 포함). %d자 이상으로 늘려 주세요. 사진에 보이는 것 묘사, 분위기, 포인트를 풀어 써서 채우고 사실을 지어내지 않습니다.", n, c.MinChars))
	}
	return f
}

/*
Bounds of MENU_DEPTH (the owner's call of 2026-12-22: the dishes they ordered matter most, so each
gets more than one block of words): MenuDepthBlocks text blocks about each ordered dish, together
at least MenuDepthChars characters.
*/
const (
	MenuDepthBlocks = 2
	MenuDepthChars  = 200
)

/*
menuDepth fails an ordered dish that has fewer than MenuDepthBlocks text blocks about it, or whose
blocks together are shorter than MenuDepthChars characters (spaces counted). A text block is about
a dish when it names it (Mentions) or, while the plan holds the draft, names no ordered dish and
stands right before or after a photo block of that dish's slots. The server's menu list after the menu board is no one's words.
A draft with no plan is judged on the names alone. It is for the report and the writer's fixes; it
never stops a save.
*/
func menuDepth(d Document, c Context) Finding {
	f := Finding{Code: CheckMenuDepth, Name: "시킨 메뉴 설명 2블록 이상", Pass: true, Issues: []string{}}
	var list Block
	slotAt := map[int]int{}
	if c.Placing() {
		list, _ = c.Plan.MenuBoardBlock()
		slotAt = slotsByBlock(d, c)
	}
	for _, m := range c.Menus {
		name := oneLine(m.Name)
		if squash(name) == "" {
			continue
		}
		n, chars := 0, 0
		for i, b := range d.Blocks {
			if b.Type != TypeText || !isWords(d, c, i) || (list.HTML != "" && b.HTML == list.HTML) {
				continue
			}
			text := bodyText(b)
			if !Mentions(text, name, c.Menus) && (len(namedMenus(text, c.Menus)) > 0 || !nextToDish(c, slotAt, i, name)) {
				continue
			}
			n++
			chars += utf8.RuneCountInString(text)
		}
		if n >= MenuDepthBlocks && chars >= MenuDepthChars {
			continue
		}
		f.Pass = false
		f.Issues = append(f.Issues, fmt.Sprintf("시킨 메뉴 %q 이야기가 글 블록 %d개, %d자입니다. 시킨 메뉴마다 글 블록 %d개 이상, 합쳐 %d자 이상 씁니다. 그 메뉴 사진 블록 앞뒤와 사이사이에 첫인상·생김새·담음새, 맛·식감·양·구성·가격처럼 자료와 사진에 있는 것을 나눠 쓰고, 근거 없는 맛은 지어내지 않습니다.",
			name, n, chars, MenuDepthBlocks, MenuDepthChars))
	}
	return f
}

/* nextToDish reports whether block i stands right before or after a photo block of menu's slots. */
func nextToDish(c Context, slotAt map[int]int, i int, menu string) bool {
	for _, j := range []int{i - 1, i + 1} {
		if k, ok := slotAt[j]; ok && c.Plan.Slots[k].Kind == KindFood && c.Plan.Slots[k].Menu == menu {
			return true
		}
	}
	return false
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
// that is not the review's photo, or a title or block out of bounds. Unused photos, removed
// formatting, photos without words or piled at the end, a short body, an ordered dish left
// unmentioned, an address or a distance in the body, a price that is not an ordered dish's and a
// tagged photo introduced as another dish are reported but do not block.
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
