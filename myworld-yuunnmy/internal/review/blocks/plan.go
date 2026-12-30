package blocks

import (
	"cmp"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

/*
The photo plan (T-40bl): from the photo analysis the server picks the photos a draft uses and puts
them in slots, in a fixed order, each slot one photo block of a shape the server decides. The writer
writes the words around the slots and never moves them; Arrange puts a draft's photo blocks back in
the plan when the writer did not. Pure functions, no I/O.
*/

// Photo block types beside TypeImage: a collage of two or three photos and a slide of four or more
// (or of a menu board's pages). Their photos are in Files.
const (
	TypeImageGroup = "imageGroup"
	TypeImageStrip = "imageStrip"
)

// IsPhoto reports whether a block of type t places photos.
func IsPhoto(t string) bool { return t == TypeImage || t == TypeImageGroup || t == TypeImageStrip }

// PhotoFiles are the photos block b places, in order: its File for an image, its Files for a group
// or a strip (and a File one may carry, after them, as the posting app reads it).
func PhotoFiles(b Block) []string {
	switch b.Type {
	case TypeImage:
		return []string{b.File}
	case TypeImageGroup, TypeImageStrip:
		if b.File != "" {
			return append(slices.Clone(b.Files), b.File)
		}
		return b.Files
	}
	return nil
}

// Use values: the owner's word on whether a photo goes into the draft.
const (
	UseIn  = "IN"
	UseOut = "OUT"
)

// Kinds as the plan and the prompts name them.
const (
	KindExterior  = "외관"
	KindInterior  = "내부"
	KindMenuboard = "메뉴판"
	KindSide      = "밑반찬"
	KindOther     = "기타"
)

// Picking: a photo is used when its score is at least PlanMinScore and its kind's confidence at
// least PlanMinConfidence (a kind the owner set counts as sure), at most PlanMaxPhotos in a draft.
const (
	PlanMinScore      = 3
	PlanMinConfidence = 0.6
	PlanMaxPhotos     = 40
	/* MaxGroupPhotos is the most photos Naver puts in one collage or slide; a slot of more is split in order. */
	MaxGroupPhotos = 10
)

// MenuLine is one line read off a menu board: its name and its price in won, nil when the board gave none or no number.
type MenuLine struct {
	Name  string `json:"name"`
	Price *int   `json:"price,omitempty"`
}

/*
Slot is one place for photos in the plan: Kind (외관, 내부, 메뉴판, 밑반찬, 음식, 기타), Menu the ordered dish
of a dish slot (MenuUnknown for food whose dish is not known, empty otherwise), Shape the photo
block it becomes (TypeImage, TypeImageGroup or TypeImageStrip) and Files its photos in order.
*/
type Slot struct {
	Kind  string   `json:"kind"`
	Menu  string   `json:"menu,omitempty"`
	Shape string   `json:"shape"`
	Files []string `json:"files"`
	// Time is when a vlog's slot was photographed (slotTime), empty in a store review.
	Time string `json:"time,omitempty"`
	// Floating marks a vlog's photo nobody knows the time of among timed ones (BuildVlogPlan): the
	// writer may put its slot anywhere. Its place in the plan is only where it goes when left out.
	Floating bool `json:"floating,omitempty"`
}

// Block is the photo block the slot becomes.
func (s Slot) Block() Block {
	if s.Shape == TypeImage {
		return Block{Type: TypeImage, File: s.Files[0]}
	}
	return Block{Type: s.Shape, Files: append([]string{}, s.Files...)}
}

// label is how messages name a slot: 3번째 칸(음식 · 지어낸 국수).
func (s Slot) label(k int) string {
	if s.Menu != "" {
		return fmt.Sprintf("%d번째 칸(%s · %s)", k+1, s.Kind, s.Menu)
	}
	return fmt.Sprintf("%d번째 칸(%s)", k+1, s.Kind)
}

// Unused is a photo the plan left out and why.
type Unused struct {
	File   string `json:"file"`
	Kind   string `json:"kind"`
	Menu   string `json:"menu,omitempty"`
	Score  int    `json:"score"`
	Reason string `json:"reason"`
}

/*
Plan is the photo plan of one generation: the slots in order, the photos left out, the menu board's
names and prices the server writes after the menu board (MenuBoard, empty when none, MenuBoardNote
then says why when there is a menu board), and the fixes Arrange made to the drafts (Fixes).
*/
type Plan struct {
	Slots         []Slot     `json:"slots"`
	Unused        []Unused   `json:"unused"`
	MenuBoard     []MenuLine `json:"menuBoard"`
	MenuBoardNote string     `json:"menuBoardNote,omitempty"`
	// MenuBoardExcluded are the board's lines the owner's feedback took out (WithoutMenus): not in
	// MenuBoard any more, and taken out of a copy of the list a draft still holds.
	MenuBoardExcluded []MenuLine `json:"menuBoardExcluded,omitempty"`
	Fixes             []string   `json:"fixes"`
	/* ranked are the used photos best first, for the images the writer looks at. */
	ranked []string
}

// Files are the plan's photos in slot order.
func (p *Plan) Files() []string {
	var out []string
	for _, s := range p.Slots {
		out = append(out, s.Files...)
	}
	return out
}

// ImageFiles are the n best used photos (score, then confidence, then upload order): the ones the writer sees as images.
func (p *Plan) ImageFiles(n int) []string {
	return slices.Clone(p.ranked[:min(n, len(p.ranked))])
}

// Why the plan is missing. The writer then places every photo itself, as before T-40bl.
const (
	PlanNoAnalysis = "분석이 없는 사진(%d장)이 있어 배치 계획 없이 작가가 사진을 모두 보고 배치했습니다."
	PlanNoPhotos   = "넣을 사진이 없어 배치 계획이 없습니다."
)

// Reasons a photo is left out (Unused.Reason).
const (
	ReasonOut       = "사람이 뺌"
	ReasonScore     = "점수 낮음(%d점, 기준 %d점)"
	ReasonSure      = "종류 확신 낮음(%.2f, 기준 %.2f)"
	ReasonSame      = "같은 칸의 비슷한 사진(%s) 중 점수 높은 것만 씀"
	ReasonTooMany   = "%d장을 넘어 점수 낮은 것부터 뺌"
	MenuBoardUnread = "메뉴판을 아직 읽지 못해 메뉴 목록 블록을 넣지 않았습니다."
	MenuBoardEmpty  = "메뉴판에서 읽은 메뉴가 없어 메뉴 목록 블록을 넣지 않았습니다."
)

/* candidate is one photo as the plan weighs it. */
type candidate struct {
	idx    int
	file   string
	kind   string
	menu   string
	score  int
	sure   float64
	byHand bool
	forced bool
	keep   bool
	note   string
	items  []MenuLine
	read   bool
	why    string
}

/* better orders photos best first: score, then confidence, then upload order. */
func better(a, b *candidate) int {
	return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(b.sure, a.sure), cmp.Compare(a.idx, b.idx))
}

/*
BuildPlan picks and places the photos of a draft from their analysis (see the T-40bl section of
the service doc). It returns nil and a note when there is nothing to plan: no photo to use, or a
photo the owner did not leave out has no analysis; the writer then places every photo as before.
  - left out: the owner's OUT, a score under PlanMinScore, a kind less sure than PlanMinConfidence,
    a photo next to one of the same slot with the same note (the better one stays), and past
    PlanMaxPhotos the worst ones
  - always in: the owner's IN, the best photo of each ordered dish that has one (a photo the owner
    tagged with it first) and the best menu board
  - slots: 외관, 내부, 메뉴판, 밑반찬, then each ordered dish in the owner's order, food of no known dish,
    기타; empty slots go. In a slot the owner's tagged photos come first, then the better ones.
  - shapes: a menu board of two or more pages is a strip; any other slot is an image for one
    photo, a collage (imageGroup) for two or three and a strip for four or more. An ordered
    dish of two or more photos is several slots in a row: its lead photo alone, then the rest
    (split); a slot of more than MaxGroupPhotos is split in order
*/
func BuildPlan(photos []Photo, menus []Menu) (*Plan, string) {
	p := &Plan{Unused: []Unused{}, MenuBoard: []MenuLine{}, Fixes: []string{}}
	cands, unanalysed := candidates(photos)
	if unanalysed > 0 {
		return nil, fmt.Sprintf(PlanNoAnalysis, unanalysed)
	}
	order := slotOrder(menus)
	live := usable(cands)
	keepBest(live, order)
	for _, c := range live {
		switch {
		case c.forced || c.keep:
		case c.score < PlanMinScore:
			c.why = fmt.Sprintf(ReasonScore, c.score, PlanMinScore)
		case c.sure < PlanMinConfidence:
			c.why = fmt.Sprintf(ReasonSure, c.sure, PlanMinConfidence)
		}
	}
	dropSame(live)
	capPhotos(live)
	chosen := usable(live)
	if len(chosen) == 0 {
		p.Unused = unused(cands)
		return nil, PlanNoPhotos
	}
	p.Slots, p.MenuBoard, p.MenuBoardNote = slots(chosen, order)
	p.ranked = rankedFiles(chosen)
	p.Unused = unused(cands)
	return p, ""
}

/*
candidates are photos as a plan weighs them, the owner's OUT already left out, and how many the
owner did not leave out have no analysis: with any, there is no plan.
*/
func candidates(photos []Photo) (cands []*candidate, unanalysed int) {
	for i, ph := range photos {
		c := &candidate{idx: i, file: ph.File, forced: ph.Use == UseIn, kind: KindOther}
		if ph.Use == UseOut {
			c.why = ReasonOut
		} else if ph.Seen == nil {
			unanalysed++
			continue
		}
		if s := ph.Seen; s != nil {
			c.kind, c.score, c.sure, c.note, c.items, c.read = cmp.Or(s.Kind, KindOther), s.Score, s.Confidence, oneLine(s.Note), s.MenuItems, s.MenuRead
			if s.KindByOwner {
				c.sure = 1
			}
			if c.kind == KindFood {
				c.menu, c.byHand = cmp.Or(s.Menu, MenuUnknown), s.MenuByOwner && s.Menu != ""
			}
		}
		cands = append(cands, c)
	}
	return cands, unanalysed
}

/* usable are the candidates nothing left out yet, in the same order. */
func usable(cands []*candidate) []*candidate {
	return slices.DeleteFunc(slices.Clone(cands), func(c *candidate) bool { return c.why != "" })
}

/* rankedFiles are the chosen photos best first. */
func rankedFiles(chosen []*candidate) []string {
	ranked := slices.Clone(chosen)
	slices.SortStableFunc(ranked, better)
	out := make([]string, len(ranked))
	for i, c := range ranked {
		out[i] = c.file
	}
	return out
}

/* slotOrder is the place of each slot key in the plan: 외관, 내부, 메뉴판, 밑반찬 (T-40dp), the dishes, unknown food, 기타. */
func slotOrder(menus []Menu) map[string]int {
	o := map[string]int{KindExterior: 0, KindInterior: 1, KindMenuboard: 2, KindSide: 3}
	for i, m := range menus {
		if _, ok := o[key(KindFood, oneLine(m.Name))]; !ok {
			o[key(KindFood, oneLine(m.Name))] = 4 + i
		}
	}
	o[key(KindFood, MenuUnknown)] = 4 + len(menus)
	o[KindOther] = 5 + len(menus)
	return o
}

func key(kind, menu string) string {
	if kind == KindFood {
		return kind + "\x00" + menu
	}
	return kind
}

/* slotKey is the slot a candidate belongs to; a kind or dish the order does not know is 기타 or unknown food. */
func slotKey(c *candidate, order map[string]int) string {
	k := key(c.kind, c.menu)
	if _, ok := order[k]; ok {
		return k
	}
	if c.kind == KindFood {
		return key(KindFood, MenuUnknown)
	}
	return KindOther
}

/* keepBest marks the best photo of each ordered dish (the owner's tagged ones first) and the best menu board. */
func keepBest(live []*candidate, order map[string]int) {
	best := map[string]*candidate{}
	for _, c := range live {
		k := slotKey(c, order)
		if k != KindMenuboard && (c.kind != KindFood || k == key(KindFood, MenuUnknown)) {
			continue
		}
		b := best[k]
		if b == nil || (c.byHand && !b.byHand) || (c.byHand == b.byHand && better(c, b) < 0) {
			best[k] = c
		}
	}
	for _, c := range best {
		c.keep = true
	}
}

/*
dropSame leaves out a photo that follows, in upload order and in the same slot, one with the same
note: of the two the worse goes, unless the owner put it in or it is kept. Menu board pages are
never the same: each holds other lines.
*/
func dropSame(live []*candidate) {
	prev := map[string]*candidate{}
	for _, c := range live {
		if c.why != "" || c.kind == KindMenuboard || c.note == "" {
			continue
		}
		k := key(c.kind, c.menu)
		p := prev[k]
		prev[k] = c
		if p == nil || squash(p.note) != squash(c.note) {
			continue
		}
		worse, kept := c, p
		if better(c, p) < 0 {
			worse, kept = p, c
		}
		if worse.forced || worse.keep {
			continue
		}
		worse.why = fmt.Sprintf(ReasonSame, kept.file)
		prev[k] = kept
	}
}

/* capPhotos leaves out the worst photos past PlanMaxPhotos; the owner's IN and the kept ones stay. */
func capPhotos(live []*candidate) {
	var in, free []*candidate
	for _, c := range live {
		switch {
		case c.why != "":
		case c.forced || c.keep:
			in = append(in, c)
		default:
			free = append(free, c)
		}
	}
	over := len(in) + len(free) - PlanMaxPhotos
	if over <= 0 {
		return
	}
	slices.SortStableFunc(free, better)
	for _, c := range free[max(len(free)-over, 0):] {
		c.why = fmt.Sprintf(ReasonTooMany, PlanMaxPhotos)
	}
}

/* slots groups the chosen photos into slots, and merges the menu board slot's lines. */
func slots(chosen []*candidate, order map[string]int) ([]Slot, []MenuLine, string) {
	groups := map[string][]*candidate{}
	for _, c := range chosen {
		k := slotKey(c, order)
		groups[k] = append(groups[k], c)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int { return cmp.Compare(order[a], order[b]) })
	out := []Slot{}
	lines, note := []MenuLine{}, ""
	for _, k := range keys {
		g := groups[k]
		slices.SortStableFunc(g, func(a, b *candidate) int {
			if a.byHand != b.byHand {
				if a.byHand {
					return -1
				}
				return 1
			}
			return better(a, b)
		})
		kind, menu := k, ""
		if m, ok := strings.CutPrefix(k, KindFood+"\x00"); ok {
			kind, menu = KindFood, m
		}
		for _, part := range split(g, kind == KindFood && menu != MenuUnknown) {
			s := Slot{Kind: kind, Menu: menu, Shape: shape(kind, len(part))}
			for _, c := range part {
				s.Files = append(s.Files, c.file)
			}
			out = append(out, s)
		}
		if kind == KindMenuboard {
			lines, note = boardLines(g)
		}
	}
	return out, lines, note
}

/*
split cuts one slot's photos, best first, into the slots they become: at most MaxGroupPhotos each,
in order. An ordered dish's slot of two or more (dish) first gives its lead photo a slot of its own,
so the writer writes about the dish before and after more than one photo block (the owner's call
of 2026-12-22): 2 photos are 1+1, 3 are 1+2, 5 are 1+4, 12 are 1+10+1.
*/
func split(g []*candidate, dish bool) [][]*candidate {
	var out [][]*candidate
	rest := g
	if dish && len(g) >= 2 {
		out, rest = append(out, g[:1]), g[1:]
	}
	for len(rest) > 0 {
		n := min(len(rest), MaxGroupPhotos)
		out, rest = append(out, rest[:n]), rest[n:]
	}
	return out
}

/* shape is the photo block of a slot of n photos of kind. */
func shape(kind string, n int) string {
	switch {
	case n == 1:
		return TypeImage
	case kind == KindMenuboard || n >= 4:
		return TypeImageStrip
	}
	return TypeImageGroup
}

/* boardLines merges the menu board pages' lines in page order, one per name (spaces and case do not count). */
func boardLines(pages []*candidate) ([]MenuLine, string) {
	out := []MenuLine{}
	seen := map[string]bool{}
	read := false
	for _, c := range pages {
		read = read || c.read
		for _, it := range c.items {
			name := boardName(it.Name)
			if name == "" || seen[squash(name)] {
				continue
			}
			seen[squash(name)] = true
			out = append(out, MenuLine{Name: name, Price: it.Price})
		}
	}
	switch {
	case len(out) > 0:
		return out, ""
	case !read:
		return out, MenuBoardUnread
	}
	return out, MenuBoardEmpty
}

/* boardName is a name read off a board on one line, without the markdown marks a draft may not hold. */
func boardName(s string) string {
	return oneLine(strings.NewReplacer("*", " ", "#", " ", "`", " ").Replace(strings.TrimLeft(oneLine(s), "-• ")))
}

/* unused are the photos left out, in upload order. */
func unused(cands []*candidate) []Unused {
	out := []Unused{}
	for _, c := range cands {
		if c.why == "" {
			continue
		}
		u := Unused{File: c.file, Kind: c.kind, Score: c.score, Reason: c.why}
		if c.kind == KindFood {
			u.Menu = c.menu
		}
		out = append(out, u)
	}
	return out
}

/*
MenuBoardBlock is the text block the server puts right after the menu board: one line per name,
"이름 12,000원" or the name alone, no markdown, centered like the body. It is already as Normalize leaves a text block, so a
draft that keeps it keeps it word for word. ok is false when there is no line.
*/
func (p *Plan) MenuBoardBlock() (Block, bool) {
	if p == nil || len(p.MenuBoard) == 0 || p.boardSlot() < 0 {
		return Block{}, false
	}
	lines := make([]string, 0, len(p.MenuBoard))
	for _, m := range p.MenuBoard {
		l := html.EscapeString(m.Name)
		if m.Price != nil {
			l += " " + Won(*m.Price)
		}
		lines = append(lines, l)
	}
	clean, _ := Sanitize(`<p style="text-align:center">` + strings.Join(lines, "<br>") + "</p>")
	if u, ok := Unmark(clean); ok {
		clean = u
	}
	return Block{Type: TypeText, HTML: clean}, true
}

/*
WithoutMenus is p with the menu board lines named in names taken out of MenuBoard into
MenuBoardExcluded (T-40cs: the owner's feedback asked to leave them out of the list). Names compare
without spaces, case and marks, the way the list is read. applied are the names that matched a line,
as the board has them, a line already taken out included; unknown are the names that matched none.
p itself is not changed; a nil plan stays nil and every name is unknown.
*/
func (p *Plan) WithoutMenus(names []string) (out *Plan, applied, unknown []string) {
	applied, unknown = []string{}, []string{}
	if p == nil {
		for _, n := range names {
			if n = boardName(n); n != "" {
				unknown = append(unknown, n)
			}
		}
		return nil, applied, unknown
	}
	c := *p
	c.MenuBoard = slices.Clone(p.MenuBoard)
	c.MenuBoardExcluded = slices.Clone(p.MenuBoardExcluded)
	seen := map[string]bool{}
	for _, n := range names {
		key := squash(boardName(n))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		if i := slices.IndexFunc(c.MenuBoard, func(m MenuLine) bool { return squash(m.Name) == key }); i >= 0 {
			applied = append(applied, c.MenuBoard[i].Name)
			c.MenuBoardExcluded = append(c.MenuBoardExcluded, c.MenuBoard[i])
			c.MenuBoard = slices.Delete(c.MenuBoard, i, i+1)
			continue
		}
		if i := slices.IndexFunc(c.MenuBoardExcluded, func(m MenuLine) bool { return squash(m.Name) == key }); i >= 0 {
			applied = append(applied, c.MenuBoardExcluded[i].Name)
			continue
		}
		unknown = append(unknown, boardName(n))
	}
	return &c, applied, unknown
}

/* name is what a slot is called when the owner's feedback orders the slots: its dish, 메뉴 모름, or its kind. */
func (s Slot) name() string {
	switch {
	case s.Kind != KindFood || s.Menu == "":
		return s.Kind
	case s.Menu == MenuUnknown:
		return "메뉴 모름"
	}
	return s.Menu
}

// SlotNames are the names of the plan's slots in order, each once: a dish of several slots is one.
func (p *Plan) SlotNames() []string {
	var out []string
	if p != nil {
		for _, s := range p.Slots {
			out = appendNew(out, s.name())
		}
	}
	return out
}

/*
WithOrder is p with its slots in the order of names (SlotNames), which the owner's feedback asked for
(T-40dp): the slots of one name stay together in their order, and a name left out follows the one
planned before it. Names compare without spaces and case. ok is false, and p comes back as it is,
when names hold fewer than two of the plan's, which orders nothing.
*/
func (p *Plan) WithOrder(names []string) (out *Plan, ok bool) {
	planned := p.SlotNames()
	var order []string
	for _, n := range names {
		if i := slices.IndexFunc(planned, func(x string) bool { return squash(x) == squash(n) }); i >= 0 {
			order = appendNew(order, planned[i])
		}
	}
	if len(order) < 2 {
		return p, false
	}
	for i, n := range planned {
		if slices.Contains(order, n) {
			continue
		}
		at := 0
		if i > 0 {
			at = slices.Index(order, planned[i-1]) + 1
		}
		order = slices.Insert(order, at, n)
	}
	c := *p
	c.Slots = slices.Clone(p.Slots)
	slices.SortStableFunc(c.Slots, func(a, b Slot) int {
		return cmp.Compare(slices.Index(order, a.name()), slices.Index(order, b.name()))
	})
	return &c, true
}

/* boardSlot is the index of the last menu board slot (a board of over MaxGroupPhotos pages is several), -1 when none. */
func (p *Plan) boardSlot() int {
	at := -1
	for k, s := range p.Slots {
		if s.Kind == KindMenuboard {
			at = k
		}
	}
	return at
}

// Won writes an amount in won with thousands commas: 12000 is 12,000원.
func Won(n int) string {
	s := strconv.Itoa(max(n, -n))
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if n < 0 {
		s = "-" + s
	}
	return s + "원"
}

// Placing reports whether the plan holds the draft: there is one and nobody placed the photos by hand.
func (c Context) Placing() bool {
	return c.Plan != nil && len(c.Plan.Slots) > 0 && !c.Edited && !c.KeepPhotos
}

// Notes Arrange gives when it puts a draft back in the plan.
const (
	FixOrder          = "사진 칸 순서가 계획과 달라 계획 순서로 바로잡았습니다(작가 순서 %s)."
	FixMissing        = "%s 사진이 빠져 계획 자리에 넣었습니다."
	FixShape          = "%s 사진 블록을 계획한 모양(%s)으로 바로잡았습니다."
	FixUnused         = "고르지 않은 사진(%s)을 뺐습니다."
	FixBoardText      = "메뉴판 목록 블록의 글이 달라 서버 목록으로 되돌렸습니다."
	FixBoardGone      = "메뉴판 목록 블록이 빠져 서버 목록을 다시 넣었습니다."
	FixBoardMove      = "메뉴판 목록 블록을 메뉴판 사진 바로 뒤로 옮겼습니다."
	FixBoardGoneLines = "주인 의견으로 뺀 메뉴(%s)를 메뉴판 목록 블록에서 뺐습니다."
)

var shapeNames = map[string]string{TypeImage: "낱장", TypeImageGroup: "콜라주", TypeImageStrip: "슬라이드"}

/*
Arrange puts a normalized draft's photos back in the plan when the plan holds it (a generated
draft; never one the owner placed): each slot's photo block once, as the plan shapes it, in plan
order, where the writer put that slot's first photo (a missing slot goes right after the slot
before it). A floating slot stays wherever the writer put it, and only the other slots keep their
order among themselves (missingAt). Photos the plan left out go; photos that are not the review's stay for IMAGE_FILES to
report. Right after the menu board comes the server's menu list block (MenuBoardBlock), word for
word: a block that reads like it is taken out first. first is the writer's first answer, which
leaves the list to the server, so its missing list is no fix. The notes say what was fixed.
*/
func Arrange(d Document, c Context, first bool) (Document, []string) {
	if !c.Placing() {
		return d, nil
	}
	p := c.Plan
	known := map[string]bool{}
	for _, f := range c.Files {
		known[f] = true
	}
	slotOf := map[string]int{}
	for k, s := range p.Slots {
		for _, f := range s.Files {
			slotOf[f] = k
		}
	}
	list, hasList := p.MenuBoardBlock()
	board := p.boardSlot()
	const free = -1
	type item struct {
		b    Block
		slot int
	}
	var out []item
	var notes, dropped []string
	placed := map[int]int{}
	bad := map[int]bool{}
	listSeen, listOff, listMoved := false, false, false
	var goneSeen []string
	prevBoard := false
	for _, b := range d.Blocks {
		if IsPhoto(b.Type) {
			var strange []string
			var mine []int
			for _, f := range PhotoFiles(b) {
				k, ok := slotOf[f]
				switch {
				case !known[f]:
					strange = append(strange, f)
				case !ok:
					dropped = append(dropped, f)
				case !slices.Contains(mine, k):
					mine = append(mine, k)
				}
			}
			if len(strange) > 0 {
				out = append(out, item{b: photoBlock(b.Type, strange), slot: free})
			}
			for _, k := range mine {
				if placed[k] > 0 || len(mine) > 1 || !samePhotos(b, p.Slots[k].Block()) {
					bad[k] = true
				}
				placed[k]++
				if placed[k] == 1 {
					out = append(out, item{slot: k})
				}
			}
			prevBoard = slices.Contains(mine, board)
			continue
		}
		if rest, gone, copied := splitListCopyGone(b, list, p.MenuBoard, p.MenuBoardExcluded); (hasList || len(p.MenuBoardExcluded) > 0) && copied {
			listSeen = true
			goneSeen = append(goneSeen, gone...)
			listOff = listOff || (len(gone) == 0 && b.HTML != list.HTML)
			listMoved = listMoved || !prevBoard
			prevBoard = false
			if len(rest) > 0 {
				out = append(out, item{b: textLines(rest), slot: free})
			}
			continue
		}
		prevBoard = false
		out = append(out, item{b: b, slot: free})
	}
	var at, got []int
	for i, it := range out {
		if it.slot != free && !p.Slots[it.slot].Floating {
			at = append(at, i)
			got = append(got, it.slot)
		}
	}
	if !slices.IsSorted(got) {
		notes = append(notes, fmt.Sprintf(FixOrder, numbers(got)))
		want := slices.Sorted(slices.Values(got))
		for j, i := range at {
			out[i].slot = want[j]
		}
	}
	for k := range p.Slots {
		if placed[k] > 0 {
			continue
		}
		notes = append(notes, fmt.Sprintf(FixMissing, p.Slots[k].label(k)))
		laid := make([]int, len(out))
		for i, it := range out {
			laid[i] = it.slot
		}
		pos := p.missingAt(k, laid)
		if pos == len(out) {
			for pos > 0 && out[pos-1].b.Type == TypePlace {
				pos--
			}
		}
		out = slices.Insert(out, pos, item{slot: k})
	}
	for k := range p.Slots {
		if bad[k] && placed[k] > 0 {
			notes = append(notes, fmt.Sprintf(FixShape, p.Slots[k].label(k), shapeNames[p.Slots[k].Shape]))
		}
	}
	if len(dropped) > 0 {
		notes = append(notes, fmt.Sprintf(FixUnused, strings.Join(dropped, ", ")))
	}
	blocks := make([]Block, 0, len(out)+1)
	for _, it := range out {
		if it.slot == free {
			blocks = append(blocks, it.b)
			continue
		}
		blocks = append(blocks, p.Slots[it.slot].Block())
		if hasList && it.slot == board {
			blocks = append(blocks, list)
		}
	}
	if len(goneSeen) > 0 {
		notes = append(notes, fmt.Sprintf(FixBoardGoneLines, strings.Join(slices.Compact(goneSeen), ", ")))
	}
	switch {
	case !hasList:
	case listOff:
		notes = append(notes, FixBoardText)
	case !listSeen && !first:
		notes = append(notes, FixBoardGone)
	case listSeen && listMoved:
		notes = append(notes, FixBoardMove)
	}
	return Document{ReviewID: d.ReviewID, Title: d.Title, Blocks: blocks}, notes
}

/*
missingAt is where slot k goes in a draft that left it out. laid is the slot of each block, negative
for one that is none. It goes right after the last fixed slot planned before it and the floating ones
planned between the two that stand there, or before the first fixed slot when none is planned
before it. Floating slots elsewhere say nothing about the order. With no fixed slot laid
it is len(laid).
*/
func (p *Plan) missingAt(k int, laid []int) int {
	pos, prev, first := -1, -1, len(laid)
	for i, s := range laid {
		if s < 0 || p.Slots[s].Floating {
			continue
		}
		first = min(first, i)
		if s < k {
			pos, prev = i+1, s
		}
	}
	if pos < 0 {
		return first
	}
	for pos < len(laid) && laid[pos] > prev && laid[pos] < k {
		pos++
	}
	return pos
}

/* photoBlock is a block of type t holding files, an image when there is one. */
func photoBlock(t string, files []string) Block {
	if len(files) == 1 {
		return Block{Type: TypeImage, File: files[0]}
	}
	if t == TypeImage {
		t = TypeImageGroup
	}
	return Block{Type: t, Files: files}
}

func samePhotos(a, b Block) bool {
	return a.Type == b.Type && slices.Equal(PhotoFiles(a), PhotoFiles(b))
}

func numbers(slots []int) string {
	parts := make([]string, len(slots))
	for i, k := range slots {
		parts[i] = strconv.Itoa(k + 1)
	}
	return strings.Join(parts, "→")
}

var lineBreak = regexp.MustCompile(`(?i)<br\s*/?>|</p>`)

/* lines are a text block's lines without tags, empty ones left out. */
func lines(h string) []string {
	var out []string
	for _, part := range lineBreak.Split(h, -1) {
		if l := PlainText(part); l != "" {
			out = append(out, l)
		}
	}
	return out
}

/*
listLike reports whether b is the menu list block or a copy of it a writer changed: the list
itself, or a text block most of whose lines are list lines. A list line is a name of the list with
nothing after it but a price with at most a short tail ("지어낸 국수 9,000원", "- 지어낸 국수: 9000원",
"지어낸 국수 9,000 원!", "지어낸 국수 9,000원 (추천)") or nothing at all, so a
sentence that starts with a dish name ("지어낸 국수는 맑았어요", "지어낸 국수 9,000원이라니!") is the
writer's and stays, even when the list has only one dish.
*/
func listLike(b, list Block, menu []MenuLine) bool {
	if b.Type != TypeText {
		return false
	}
	if b.HTML == list.HTML {
		return true
	}
	ls := lines(b.HTML)
	n := 0
	for _, l := range ls {
		if listLine(l, menu) {
			n++
		}
	}
	return n > 0 && n*2 > len(ls)
}

/*
splitListCopy tells a copy of the menu list from the writer's words, and for a copy returns the lines
that are not the list's, which stay. A block is a copy when listLike says so, or when at least two dishes of
the list (and at least half of them) each start a copied line: the name, then a price in won
("9,000원", "9000원", "0.9만원", "₩9,000") that ends at a space, a mark or a bracket. After the
price may come nothing but marks, emoji and words in brackets ("지어낸 국수 9,000원 !!!!!!!", "지어낸
국수 9,000원 (진짜 맛있음)"): that line goes whole. Or a description outside brackets may come
("지어낸 국수 9,000원 - 면이 쫄깃함", "지어낸 국수 9,000원 양이 많았다"): only the name and price go,
and the description stays as one line that starts with the dish's name ("지어낸 국수 면이 쫄깃함"),
without what was in brackets. The other lines of the block are the writer's, whatever their length.
A price a word is glued to is a sentence and its line stays whole ("지어낸 국수 9,000원이었는데 양이
많았다", "지어낸 국수 9,000원보다 지어낸 만두가"), and so does a number that is not a price ("지어낸 국수
2그릇 시켰는데"), even when every dish of the list starts one.
*/
func splitListCopy(b, list Block, menu []MenuLine) ([]string, bool) {
	rest, _, ok := splitListCopyGone(b, list, menu, nil)
	return rest, ok
}

/*
splitListCopyGone is splitListCopy over the list as the board read it, menu and the lines the owner's
feedback took out (gone) together, so a copy that still holds a line taken out is still a copy. A line
of a gone dish goes whole, its description too; gone are those dishes' names, in the order found.
*/
func splitListCopyGone(b, list Block, menu, gone []MenuLine) ([]string, []string, bool) {
	if b.Type != TypeText {
		return nil, nil, false
	}
	if list.HTML != "" && b.HTML == list.HTML {
		return nil, nil, true
	}
	full := append(slices.Clone(menu), gone...)
	isGone := map[string]bool{}
	for _, m := range gone {
		isGone[squash(m.Name)] = true
	}
	var rest, out []string
	names := map[string]bool{}
	for _, l := range lines(b.HTML) {
		if name, keep, ok := copiedLine(l, full); ok {
			names[name] = true
			if isGone[name] {
				out = append(out, goneName(name, gone))
			} else if keep != "" {
				rest = append(rest, keep)
			}
			continue
		}
		if n := listLineName(l, full); n != "" {
			if isGone[n] {
				out = append(out, goneName(n, gone))
			}
			continue
		}
		rest = append(rest, l)
	}
	if !listLike(b, list, full) && (len(names) < 2 || len(names)*2 < len(full)) {
		return nil, nil, false
	}
	return rest, out, true
}

/* goneName is the board's name of the gone dish whose squashed name is key. */
func goneName(key string, gone []MenuLine) string {
	for _, m := range gone {
		if squash(m.Name) == key {
			return m.Name
		}
	}
	return key
}

/*
copiedLine reports the menu name l starts with when a price in won follows it and ends at a space,
a mark or a bracket. keep is the description after the price outside brackets, with the dish's name
put before it, and empty when there is none.
*/
func copiedLine(l string, menu []MenuLine) (string, string, bool) {
	s := listBulletRaw.ReplaceAllString(l, "")
	for _, m := range menu {
		name := squash(m.Name)
		if name == "" {
			continue
		}
		head := regexp.MustCompile(`(?i)^` + spacedName(name))
		at := head.FindStringIndex(s)
		if at == nil {
			continue
		}
		g := listWonRaw.FindStringSubmatch(s[at[1]:])
		if g == nil || !listPriceEnd.MatchString(g[1]) {
			continue
		}
		tail := strings.TrimLeftFunc(listAside.ReplaceAllString(g[1], " "), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
		if !listWord.MatchString(tail) {
			return name, "", true
		}
		return name, strings.TrimSpace(m.Name) + " " + strings.Join(strings.Fields(tail), " "), true
	}
	return "", "", false
}

/* spacedName is a pattern of a squashed name that allows spaces between its letters. */
func spacedName(name string) string {
	parts := make([]string, 0, len(name))
	for _, r := range name {
		parts = append(parts, regexp.QuoteMeta(string(r)))
	}
	return strings.Join(parts, `\s*`)
}

/* textLines is a text block of lines, one paragraph with a break between them. */
func textLines(ls []string) Block {
	esc := make([]string, len(ls))
	for i, l := range ls {
		esc[i] = html.EscapeString(l)
	}
	return Block{Type: TypeText, HTML: "<p>" + strings.Join(esc, "<br>") + "</p>"}
}

var (
	listWonRaw    = regexp.MustCompile(`^[\s:：·\-–—|/(]*(?:₩\s*\d[\d,.]*(?:\s*만?\s*원)?|\d[\d,.]*\s*만?\s*(?:원|₩))\)?(.*)$`)
	listPriceEnd  = regexp.MustCompile(`^(?:$|[^\p{L}\p{N},，])`)
	listBulletRaw = regexp.MustCompile(`^\s*[-*•·]+\s*`)
	listBullet    = regexp.MustCompile(`^[-*•·]+`)
	listPrice     = regexp.MustCompile(`^[:：·\-–—|/(]*(?:₩?\d[\d,.]*(?:원|₩)?\)?([^\d]{0,6}))?$`)
	listAside     = regexp.MustCompile(`\([^()]*\)|（[^（）]*）`)
	listWord      = regexp.MustCompile(`[\p{L}\p{N}]`)
)

/*
listLine reports whether l is a name of the menu list followed by nothing, or by a price and at
most six characters of tail. Outside brackets the tail holds no letter or digit, only marks and
emoji ("9,000 원!", "9,000원 👍"); words go in brackets ("9,000원 (추천)"). Any word outside
brackets makes the line the writer's sentence ("9,000원이에요", "9,000원이라니!", "9,000원 최고").
*/
func listLine(l string, menu []MenuLine) bool {
	return listLineName(l, menu) != ""
}

/* listLineName is the squashed name of the list line l is (listLine), empty when it is none. */
func listLineName(l string, menu []MenuLine) string {
	s := listBullet.ReplaceAllString(squash(l), "")
	for _, m := range menu {
		name := squash(m.Name)
		if name == "" || !strings.HasPrefix(s, name) {
			continue
		}
		if g := listPrice.FindStringSubmatch(s[len(name):]); g != nil && !listWord.MatchString(listAside.ReplaceAllString(g[1], "")) {
			return name
		}
	}
	return ""
}

/*
photoPlanOrder fails a draft whose photo blocks are not the plan's slots, each once, in order and
in the planned shape. A floating slot may stand anywhere, once and in its shape. Arrange fixes all of that, so in a generated draft it only fails when Arrange
did not run.
*/
func photoPlanOrder(d Document, c Context) Finding {
	f := Finding{Code: CheckPhotoPlanOrder, Name: "사진이 배치 계획대로", Pass: true, Issues: []string{}}
	if !c.Placing() {
		return f
	}
	var got []Block
	for _, b := range d.Blocks {
		if IsPhoto(b.Type) {
			got = append(got, b)
		}
	}
	left := len(got) - len(c.Plan.Slots)
	for k, s := range c.Plan.Slots {
		if !s.Floating {
			continue
		}
		i := slices.IndexFunc(got, func(b Block) bool { return samePhotos(b, s.Block()) })
		if i < 0 {
			f.Pass = false
			f.Issues = append(f.Issues, fmt.Sprintf("%s 사진 블록(%s %s)이 없습니다. 자리는 옮겨도 되지만 계획의 모양 그대로 한 번 둡니다.",
				s.label(k), shapeNames[s.Shape], strings.Join(s.Files, ", ")))
			return f
		}
		got = slices.Delete(got, i, i+1)
	}
	n := 0
	for k, s := range c.Plan.Slots {
		if s.Floating {
			continue
		}
		if n >= len(got) || !samePhotos(got[n], s.Block()) {
			f.Pass = false
			f.Issues = append(f.Issues, fmt.Sprintf("%s 사진 블록이 계획(%s %s)과 다릅니다. 사진 블록은 계획의 칸 순서와 모양 그대로 둡니다.",
				s.label(k), shapeNames[s.Shape], strings.Join(s.Files, ", ")))
			return f
		}
		n++
	}
	if left > 0 {
		f.Pass = false
		f.Issues = append(f.Issues, fmt.Sprintf("계획에 없는 사진 블록이 %d개 더 있습니다.", left))
	}
	return f
}

/*
menuBoardText fails a draft whose block right after the menu board is not the server's menu list,
word for word. Arrange puts it back, so the writer never gets a round for it.
*/
func menuBoardText(d Document, c Context) Finding {
	f := Finding{Code: CheckMenuBoardText, Name: "메뉴판 뒤 메뉴 목록", Pass: true, Issues: []string{}}
	if !c.Placing() {
		return f
	}
	list, ok := c.Plan.MenuBoardBlock()
	if !ok {
		return f
	}
	want := c.Plan.Slots[c.Plan.boardSlot()].Block()
	for i, b := range d.Blocks {
		if IsPhoto(b.Type) && samePhotos(b, want) {
			if i+1 < len(d.Blocks) && d.Blocks[i+1].Type == TypeText && d.Blocks[i+1].HTML == list.HTML {
				return f
			}
			break
		}
	}
	f.Pass = false
	f.Issues = append(f.Issues, "메뉴판 사진 바로 뒤에 서버가 넣은 메뉴 목록 블록이 없거나 글이 다릅니다.")
	return f
}

/*
photoPlanText holds the words next to each slot to the slot (the words right before and after its
photo block, as PHOTO_TEXT reads them):
  - a dish slot needs a neighbour that names its dish and no other ordered dish
  - a slot that is no dish (외관, 내부, 메뉴판, 기타) fails when every neighbour with words names a
    dish that no dish slot next to those words shows
  - a side dish slot (밑반찬) is held tighter (sideWords): no neighbour may introduce an ordered dish

The server's menu list after the menu board is no one's words here. Food of no known dish is left
alone. It replaces PHOTO_MENU_TAG while the plan holds the draft: a
photo the owner tagged sits in its dish's slot, a NoMenu one in a slot that is no dish.
*/
func photoPlanText(d Document, c Context) Finding {
	f := Finding{Code: CheckPhotoPlanText, Name: "칸마다 그 사진에 맞는 글", Pass: true, Issues: []string{}}
	if !c.Placing() {
		return f
	}
	slotAt := slotsByBlock(d, c)
	list, _ := c.Plan.MenuBoardBlock()
	for i := range d.Blocks {
		k, ok := slotAt[i]
		if !ok {
			continue
		}
		s := c.Plan.Slots[k]
		var near []int
		for _, j := range []int{i - 1, i + 1} {
			if j >= 0 && j < len(d.Blocks) && isWords(d, c, j) && !(list.HTML != "" && d.Blocks[j].HTML == list.HTML) {
				near = append(near, j)
			}
		}
		switch {
		case s.Kind == KindFood && s.Menu == MenuUnknown:
		case s.Kind == KindFood:
			if issue := dishWords(d, c, s, k, near); issue != "" {
				f.Pass = false
				f.Issues = append(f.Issues, issue)
			}
		case s.Kind == KindSide:
			if issue := sideWords(d, c, slotAt, i, near); issue != "" {
				f.Pass = false
				f.Issues = append(f.Issues, issue)
			}
		default:
			if claimed := slotClaims(d, c, slotAt, i, near); len(claimed) > 0 {
				f.Pass = false
				f.Issues = append(f.Issues, fmt.Sprintf("%s 사진 곁의 글이 메뉴(%s)를 소개합니다. 이 칸은 메뉴가 아니니 보이는 장면대로 쓰고, 메뉴 이야기는 그 메뉴 칸 곁에 씁니다.",
					s.label(k), strings.Join(claimed, ", ")))
			}
		}
	}
	return f
}

/* dishWords is the issue of a dish slot whose neighbours do not name its dish alone, empty when one does. */
func dishWords(d Document, c Context, s Slot, k int, near []int) string {
	var others []string
	said := false
	for _, j := range near {
		text := bodyText(d.Blocks[j])
		named := namedMenus(text, c.Menus)
		if !Mentions(text, s.Menu, c.Menus) {
			others = appendNew(others, named...)
			continue
		}
		said = true
		rest := slices.DeleteFunc(named, func(m string) bool { return m == oneLine(s.Menu) })
		if len(rest) == 0 {
			return ""
		}
		others = appendNew(others, rest...)
	}
	switch {
	case said:
		return fmt.Sprintf("%s 사진 곁의 글이 %q 말고 다른 메뉴(%s)도 말합니다. 이 칸 곁의 문단은 %q만 말하고, 다른 메뉴는 그 메뉴 칸 곁에 씁니다.",
			s.label(k), s.Menu, strings.Join(others, ", "), s.Menu)
	case len(others) > 0:
		return fmt.Sprintf("%s 사진 곁의 글이 다른 메뉴(%s)를 말합니다. 바로 앞이나 뒤 문단에서 목록 이름 그대로(%q) 이 사진의 메뉴를 소개해 주세요.",
			s.label(k), strings.Join(others, ", "), s.Menu)
	}
	return fmt.Sprintf("%s 사진 곁의 글이 그 메뉴를 말하지 않습니다. 바로 앞이나 뒤 문단에서 목록 이름 그대로(%q) 소개해 주세요.", s.label(k), s.Menu)
}

// SideMaxBlocks is the most text blocks right after a side dish photo that are about the side dishes.
const SideMaxBlocks = 2

/*
sideWords is the issue of the side dish slot at block i, empty when its words fit (T-40dp): a
neighbour names an ordered dish no dish slot beside those words shows, no neighbour is about the side
dishes (each names an ordered dish, or there is none), or more than SideMaxBlocks text blocks that
name no ordered dish follow the photo.
*/
func sideWords(d Document, c Context, slotAt map[int]int, i int, near []int) string {
	label := c.Plan.Slots[slotAt[i]].label(slotAt[i])
	own := false
	var stray []string
	for _, j := range near {
		own = own || len(namedMenus(bodyText(d.Blocks[j]), c.Menus)) == 0
		stray = appendNew(stray, strayDishes(d, c, slotAt, i, j)...)
	}
	after := 0
	for j := i + 1; j < len(d.Blocks) && isWords(d, c, j) && len(namedMenus(bodyText(d.Blocks[j]), c.Menus)) == 0; j++ {
		after++
	}
	rule := fmt.Sprintf("이 칸 곁에는 밑반찬 이야기만 글 블록 1~%d개로 짧게 쓰고, 메뉴 이야기는 그 메뉴 칸 곁에 씁니다.", SideMaxBlocks)
	switch {
	case len(stray) > 0:
		return fmt.Sprintf("%s 사진 곁의 글이 시킨 메뉴(%s)를 소개합니다. %s", label, strings.Join(stray, ", "), rule)
	case !own:
		return fmt.Sprintf("%s 사진 곁에 밑반찬 이야기가 없습니다. %s", label, rule)
	case after > SideMaxBlocks:
		return fmt.Sprintf("%s 사진 뒤 밑반찬 이야기가 글 블록 %d개입니다. %s", label, after, rule)
	}
	return ""
}

/* strayDishes are the ordered dishes block j names that no dish slot beside it, other than block i, shows. */
func strayDishes(d Document, c Context, slotAt map[int]int, i, j int) []string {
	var left []string
	for _, m := range namedMenus(bodyText(d.Blocks[j]), c.Menus) {
		shown := false
		for _, x := range []int{j - 1, j + 1} {
			if k, ok := slotAt[x]; ok && x != i && c.Plan.Slots[k].Kind == KindFood &&
				(c.Plan.Slots[k].Menu == MenuUnknown || c.Plan.Slots[k].Menu == m) {
				shown = true
			}
		}
		if !shown {
			left = append(left, m)
		}
	}
	return left
}

/* slotClaims are the dishes every neighbour of the slot that is no dish names and no dish slot beside it shows. */
func slotClaims(d Document, c Context, slotAt map[int]int, i int, near []int) []string {
	if len(near) == 0 {
		return nil
	}
	var out []string
	for _, j := range near {
		left := strayDishes(d, c, slotAt, i, j)
		if len(left) == 0 {
			return nil
		}
		out = appendNew(out, left...)
	}
	return out
}

/* slotsByBlock maps each photo block that is a slot of the plan, as planned, to that slot. */
func slotsByBlock(d Document, c Context) map[int]int {
	out := map[int]int{}
	for i, b := range d.Blocks {
		if !IsPhoto(b.Type) {
			continue
		}
		for k, s := range c.Plan.Slots {
			if samePhotos(b, s.Block()) {
				out[i] = k
				break
			}
		}
	}
	return out
}

/* slotted reports whether menu has a dish slot in the plan that holds the draft. */
func slotted(c Context, menu string) bool {
	if !c.Placing() {
		return false
	}
	for _, s := range c.Plan.Slots {
		if s.Kind == KindFood && s.Menu == oneLine(menu) {
			return true
		}
	}
	return false
}
