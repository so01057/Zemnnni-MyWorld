package blocks

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Post types: what kind of post a review becomes (T-128). PostReview is a store review, PostVlog
// the story of a day told along its photos, with no store, one, or several.
const (
	PostReview = "REVIEW"
	PostVlog   = "VLOG"
)

// ValidPostType reports whether t is a post type.
func ValidPostType(t string) bool { return t == PostReview || t == PostVlog }

// Bounds of a vlog's photo plan: a photo taken more than VlogGap after the one before it opens a
// new slot, and a slot holds at most VlogSlotPhotos.
const (
	VlogGap        = 30 * time.Minute
	VlogSlotPhotos = 4
)

/*
VlogOrder is photos in the order they were taken. A photo without a time stays right after the one
uploaded before it (before the next timed one when nothing timed came before it), and photos taken
at the same moment keep their upload order. When none has a time the upload order stays. Ordering
an ordered list changes nothing.
*/
func VlogOrder(photos []Photo) []Photo {
	out := make([]Photo, 0, len(photos))
	for _, t := range timed(photos) {
		out = append(out, t.Photo)
	}
	return out
}

/* timedPhoto is a photo and when it counts as taken: its own time, or that of the photo it stays beside. */
type timedPhoto struct {
	Photo
	at *time.Time
}

func timed(photos []Photo) []timedPhoto {
	out := make([]timedPhoto, len(photos))
	var last *time.Time
	for i, p := range photos {
		if p.TakenAt != nil {
			last = p.TakenAt
		}
		out[i] = timedPhoto{Photo: p, at: last}
	}
	first := slices.IndexFunc(photos, func(p Photo) bool { return p.TakenAt != nil })
	if first < 0 {
		return out
	}
	for i := range first {
		out[i].at = photos[first].TakenAt
	}
	slices.SortStableFunc(out, func(a, b timedPhoto) int { return a.at.Compare(*b.at) })
	return out
}

/*
BuildVlogPlan picks and places a vlog's photos. The picking is BuildPlan's (the owner's IN and OUT,
the score, a photo that looks like the one before it, PlanMaxPhotos), except that how sure the
analysis is of a photo's kind does not count, and no dish or menu board keeps a photo in. The
places are the day itself: the photos in VlogOrder, a new slot where more than VlogGap passed, the
kind changes or VlogSlotPhotos are in it. One photo is an image, two or three a collage, four a
slide. There is never a menu list. Like BuildPlan it gives nil and a note when there is no plan.

A photo without a time among timed ones takes nobody's: it is a floating slot of its own with no
Time, first placed after the slot of the photo it stays beside in VlogOrder, and never splits one.
When no photo of the plan has a time, the photos keep their upload order (the owner may have set it
by hand) and are grouped and fixed like timed ones, with no Time.
*/
func BuildVlogPlan(photos []Photo) (*Plan, string) {
	day := timed(photos)
	ordered := make([]Photo, len(day))
	for i, p := range day {
		ordered[i] = p.Photo
	}
	cands, unanalysed := candidates(ordered)
	if unanalysed > 0 {
		return nil, fmt.Sprintf(PlanNoAnalysis, unanalysed)
	}
	live := usable(cands)
	for _, c := range live {
		if !c.forced && c.score < PlanMinScore {
			c.why = fmt.Sprintf(ReasonScore, c.score, PlanMinScore)
		}
	}
	dropSame(live)
	capPhotos(live)
	chosen := usable(live)
	if len(chosen) == 0 {
		return nil, PlanNoPhotos
	}
	return &Plan{Slots: vlogSlots(chosen, photos), Unused: unused(cands), MenuBoard: []MenuLine{}, Fixes: []string{}, ranked: rankedFiles(chosen)}, ""
}

/* vlogSlots are the slots of BuildVlogPlan: chosen in VlogOrder, photos in upload order. */
func vlogSlots(chosen []*candidate, photos []Photo) []Slot {
	uploaded := map[string]int{}
	for i, p := range photos {
		uploaded[p.File] = i
	}
	at := func(c *candidate) *time.Time { return photos[uploaded[c.file]].TakenAt }
	first := slices.IndexFunc(chosen, func(c *candidate) bool { return at(c) != nil })
	var start *time.Time
	if first >= 0 {
		start = at(chosen[first])
	} else {
		chosen = slices.Clone(chosen)
		slices.SortStableFunc(chosen, func(a, b *candidate) int { return cmp.Compare(uploaded[a.file], uploaded[b.file]) })
	}
	var fixed []Slot
	/* beside are the floating slots after each fixed one; those before the first are at 0. */
	beside := [][]Slot{nil}
	var from, to *time.Time
	for _, c := range chosen {
		t := at(c)
		n := len(fixed) - 1
		if start != nil && t == nil {
			beside[n+1] = append(beside[n+1], Slot{Kind: c.kind, Shape: TypeImage, Files: []string{c.file}, Floating: true})
			continue
		}
		if n < 0 || fixed[n].Kind != c.kind || len(fixed[n].Files) == VlogSlotPhotos || (t != nil && t.Sub(*to) > VlogGap) {
			fixed, beside = append(fixed, Slot{Kind: c.kind}), append(beside, nil)
			n, from = n+1, t
		}
		to = t
		s := &fixed[n]
		s.Files = append(s.Files, c.file)
		s.Shape = shape("", len(s.Files))
		s.Time = slotTime(start, from, to)
	}
	out := slices.Clone(beside[0])
	for i, s := range fixed {
		out = append(append(out, s), beside[i+1]...)
	}
	return out
}

/*
slotTime is when a slot's photos were taken, as the writer reads it: "10:05", "10:05~10:20", or on
a later day than the plan's first photo "다음 날 00:20" and "3일째 09:00". Empty without times.
*/
func slotTime(start, from, to *time.Time) string {
	if from == nil {
		return ""
	}
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	name := func(t time.Time) string {
		switch n := int(day(t).Sub(day(*start)).Hours() / 24); n {
		case 0:
			return ""
		case 1:
			return "다음 날 "
		default:
			return fmt.Sprintf("%d일째 ", n+1)
		}
	}
	a, b := name(*from)+from.Format("15:04"), name(*to)+to.Format("15:04")
	if a == b {
		return a
	}
	if name(*from) == name(*to) {
		b = to.Format("15:04")
	}
	return a + "~" + b
}

/*
vlogPlaces settles a vlog's place cards. Each place block takes the place it names out of the
review's list, filled again from the list: one with the same address first (the owner's edit and a
fix carry it), else the first of that name not taken yet, so two branches of one name pair up in
the order they come. A card a model wrote with a short name only one place has (usableShortNames)
is that place too; the card shows the whole name. A name the list does not have, and one more card
than the list has places of that name, go. In a draft a model wrote, each place it gave no card gets one where its story ends
(cardAt), in the order visited; a card the owner deleted stays deleted.
*/
func vlogPlaces(in []Block, c Context) []Block {
	taken := make([]bool, len(c.Places))
	at := map[int]int{}
	pair := func(same func(Block, int) bool) {
		for i, b := range in {
			if _, ok := at[i]; ok || b.Type != TypePlace {
				continue
			}
			for k := range c.Places {
				if !taken[k] && same(b, k) {
					at[i], taken[k] = k, true
					break
				}
			}
		}
	}
	named := func(b Block, k int) bool { return squash(b.Name) == squash(c.Places[k].Name) }
	pair(func(b Block, k int) bool {
		return named(b, k) && b.Address != "" && squash(b.Address) == squash(c.Places[k].Where())
	})
	pair(named)
	if !c.Edited {
		shorts := usableShortNames(c.Places)
		pair(func(b Block, k int) bool {
			return slices.ContainsFunc(shorts[k], func(s string) bool { return squash(b.Name) == squash(s) })
		})
	}
	out := make([]Block, 0, len(in)+len(c.Places))
	/* cards is the place of each block of out that is a card, -1 for the others. */
	cards := make([]int, 0, len(in)+len(c.Places))
	for i, b := range in {
		if b.Type != TypePlace {
			out, cards = append(out, b), append(cards, -1)
		} else if k, ok := at[i]; ok {
			out, cards = append(out, c.Places[k].Block()), append(cards, k)
		}
	}
	if !c.Edited {
		for k, p := range c.Places {
			if !taken[k] {
				pos := cardAt(out, cards, k, c.Places)
				out, cards = slices.Insert(out, pos, p.Block()), slices.Insert(cards, pos, k)
			}
		}
	}
	return out
}

/*
cardAt is where the card of place k goes in a draft that gave it none: after the last text block
before the next places' cards that says its name, and after the photos right behind that text. Its
short names (usableShortNames) count only when no text block of the draft says the whole name: a short
word said again later would draw the card there. A name inside a longer name of another place does
not count (Mentions). It goes at the end when no text says the name, when another place has the same name (nothing tells whose
story it is), or when the cards there are already out of order. It never goes before the card of a
place visited earlier: when the name was last said before that card, it goes right before the next
places' cards, or at the end without any.
*/
func cardAt(in []Block, cards []int, k int, places []Place) int {
	var others []Menu
	for i, p := range places {
		if i == k {
			continue
		}
		if squash(p.Name) == squash(places[k].Name) {
			return len(in)
		}
		for _, n := range append(shortNames(p.Name), p.Name) {
			others = append(others, Menu{Name: n})
		}
	}
	says := func(b Block, name string) bool { return b.Type == TypeText && Mentions(bodyText(b), name, others) }
	own := []string{places[k].Name}
	if !slices.ContainsFunc(in, func(b Block) bool { return says(b, places[k].Name) }) {
		own = append(own, usableShortNames(places)[k]...)
	}
	low, high := 0, len(in)
	for i, j := range cards {
		if j >= 0 && j < k {
			low = i + 1
		}
		if j > k {
			high = min(high, i)
		}
	}
	said := -1
	for i := range high {
		if slices.ContainsFunc(own, func(n string) bool { return says(in[i], n) }) {
			said = i
		}
	}
	switch {
	case said < 0 || low > high:
		return len(in)
	case said < low:
		return high
	}
	pos := said + 1
	for pos < high && IsPhoto(in[pos].Type) {
		pos++
	}
	return pos
}

/*
vlogChecks are Check's findings that fit a vlog. The ones about how a store review treats its
dishes (MENU_DEPTH, PRICE_SOURCE, PHOTO_MENU_TAG, PHOTO_PLAN_TEXT, MENUBOARD_TEXT) are left out.
NO_DISTANCE lets a distance the owner wrote pass: how far they walked is part of a day.
MENUS_MENTIONED is there only when the owner gave dishes.
*/
func vlogChecks(d Document, c Context, common []Finding) []Finding {
	out := append(common, photoText(d, c), minLength(d, c))
	if len(c.Menus) > 0 {
		out = append(out, menusMentioned(d, c))
	}
	out = append(out, noAddress(d, c), photoTail(d, c), noDistance(d, c))
	if c.Placing() {
		out = append(out, photoPlanOrder(d, c))
	}
	return out
}

/* vlogWords are the tags any vlog may carry. */
var vlogWords = []string{"일상", "브이로그", "일상브이로그", "일상기록", "일상블로그", "하루기록", "블로그일상", "소소한일상"}

/*
vlogFillTags are the tags the server can make of a vlog's facts: its topic, the regions, the names
of the places, 일상 and 브이로그, the dishes, the first region with those two, and the rest of vlogWords.
Regions gives the most precise first, so that one is a station or a dong, and a gu or a si only when
there is neither. Never one with 맛집.
*/
func vlogFillTags(f TagFacts) []string {
	regions := Regions(f)
	out := append([]string{CleanTag(f.StoreName)}, regions...)
	for _, p := range f.Places {
		out = append(out, CleanTag(p.Name))
	}
	out = append(append(out, vlogWords[:2]...), cleanAll(f.Menus)...)
	if len(regions) > 0 {
		out = append(out, regions[0]+vlogWords[0], regions[0]+vlogWords[1])
	}
	return CleanTags(append(out, vlogWords...))
}

/*
vlogJoined are the words no tag of a vlog may hold, in lower case: the names of two places written
one after the other, each whole or short. A join that is part of one place's own name is none.
*/
func vlogJoined(f TagFacts) []string {
	var whole, out []string
	names := make([][]string, len(f.Places))
	for i, p := range f.Places {
		names[i] = tagNames(p)
		whole = append(whole, strings.ToLower(CleanTag(p.Name)))
	}
	for i := range names {
		for j := range names {
			if i == j {
				continue
			}
			for _, a := range names[i] {
				for _, b := range names[j] {
					own := func(n string) bool { return strings.Contains(n, a+b) }
					if !slices.ContainsFunc(whole, own) {
						out = append(out, a+b)
					}
				}
			}
		}
	}
	return out
}

/* tagNames are a place's names, whole and short, as a tag would write them in lower case: the ValidTag ones. */
func tagNames(p Place) []string {
	var out []string
	for _, n := range append(shortNames(p.Name), p.Name) {
		if t := CleanTag(n); ValidTag(t) {
			out = append(out, strings.ToLower(t))
		}
	}
	return out
}

/* vlogPlaceDaily are, for 일상 and for 브이로그, the tags made of a place's name and that word, in lower case. */
func vlogPlaceDaily(f TagFacts) []placeDaily {
	out := make([]placeDaily, 0, 2)
	regions := Regions(f)
	for _, w := range vlogWords[:2] {
		d := placeDaily{places: map[string]bool{}}
		if len(regions) > 0 {
			d.region = strings.ToLower(regions[0]) + w
		}
		for _, p := range f.Places {
			for _, n := range tagNames(p) {
				if n+w != d.region {
					d.places[n+w] = true
				}
			}
		}
		out = append(out, d)
	}
	return out
}

/* vlogOtherRegions are 일상 and 브이로그 on each region but the first, in lower case: whole tags a vlog does not keep. */
func vlogOtherRegions(f TagFacts) []string {
	var out []string
	regions := Regions(f)
	for i, r := range regions {
		if i > 0 {
			out = append(out, strings.ToLower(r)+vlogWords[0], strings.ToLower(r)+vlogWords[1])
		}
	}
	return out
}

/* vlogTopics are the words a vlog's tags are about, beside its dishes and regions. */
func vlogTopics(f TagFacts) []string {
	raw := []string{f.StoreName, f.Category, "일상", "브이로그"}
	for _, p := range f.Places {
		raw = append(raw, p.Name)
	}
	return cleanAll(raw)
}

/* namesMatjip reports whether the owner's own words for the vlog are about a 맛집. */
func namesMatjip(f TagFacts) bool {
	return strings.Contains(CleanTag(f.StoreName), TagMatjip) || strings.Contains(CleanTag(f.Category), TagMatjip)
}
