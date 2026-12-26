package blocks

import (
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
	p := &Plan{Slots: []Slot{}, Unused: unused(cands), MenuBoard: []MenuLine{}, Fixes: []string{}, ranked: rankedFiles(chosen)}
	var from, to *time.Time
	start := day[chosen[0].idx].at
	for _, c := range chosen {
		at := day[c.idx].at
		n := len(p.Slots) - 1
		if n < 0 || p.Slots[n].Kind != c.kind || len(p.Slots[n].Files) == VlogSlotPhotos || (at != nil && at.Sub(*to) > VlogGap) {
			p.Slots = append(p.Slots, Slot{Kind: c.kind})
			n, from = n+1, at
		}
		to = at
		s := &p.Slots[n]
		s.Files = append(s.Files, c.file)
		s.Shape = shape("", len(s.Files))
		s.Time = slotTime(start, from, to)
	}
	return p, ""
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
the order they come. A name the list does not have, and one more card than the list has places of
that name, go. In a draft a model wrote, the places it gave no card come at the end in the order
visited; a card the owner deleted stays deleted.
*/
func vlogPlaces(in []Block, c Context) []Block {
	taken := make([]bool, len(c.Places))
	at := map[int]int{}
	pair := func(same func(Block, Place) bool) {
		for i, b := range in {
			if _, ok := at[i]; ok || b.Type != TypePlace {
				continue
			}
			for k, p := range c.Places {
				if !taken[k] && squash(b.Name) == squash(p.Name) && same(b, p) {
					at[i], taken[k] = k, true
					break
				}
			}
		}
	}
	pair(func(b Block, p Place) bool { return b.Address != "" && squash(b.Address) == squash(p.Where()) })
	pair(func(Block, Place) bool { return true })
	out := make([]Block, 0, len(in)+len(c.Places))
	for i, b := range in {
		if b.Type != TypePlace {
			out = append(out, b)
		} else if k, ok := at[i]; ok {
			out = append(out, c.Places[k].Block())
		}
	}
	if !c.Edited {
		for k, p := range c.Places {
			if !taken[k] {
				out = append(out, p.Block())
			}
		}
	}
	return out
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
of the places, 일상 and 브이로그, the dishes, each region with those two, and the rest of vlogWords. Never one with 맛집.
*/
func vlogFillTags(f TagFacts) []string {
	regions := Regions(f)
	out := append([]string{CleanTag(f.StoreName)}, regions...)
	for _, p := range f.Places {
		out = append(out, CleanTag(p.Name))
	}
	out = append(append(out, vlogWords[:2]...), cleanAll(f.Menus)...)
	for _, r := range regions {
		out = append(out, r+"일상", r+"브이로그")
	}
	return CleanTags(append(out, vlogWords...))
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
