package blocks

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

/*
Tag bounds (T-40da): a draft suggests MinTags to MaxTags tags, each TagMinChars to TagMaxChars of
Hangul, Latin letters and digits. A draft keeps fewer than MinTags only when the review gives too
little to make more from; the owner's own list may have none.
*/
const (
	MinTags     = 10
	MaxTags     = 20
	TagMinChars = 2
	TagMaxChars = 20
)

// TagMatjip is the category word every region tag is also made with.
const TagMatjip = "맛집"

/*
TagFacts are what a draft's tags may be made from: the store, its category, where it is (the
owner's location and the map place) and the dishes ordered. Board are the dishes a menu board
showed, which a tag names only when they were ordered too.
*/
type TagFacts struct {
	StoreName string
	Category  string
	Location  string
	Place     *Place
	Menus     []string
	Board     []string
	// Vlog is set for a vlog: StoreName is its topic and Places its places, Place unused.
	Vlog   bool
	Places []Place
}

/* places are the places of the post, whichever its type. */
func (f TagFacts) places() []Place {
	if f.Vlog {
		return f.Places
	}
	if f.Place != nil {
		return []Place{*f.Place}
	}
	return nil
}

// TagFacts are the brief's facts for SuggestTags.
func (b Brief) TagFacts() TagFacts {
	f := TagFacts{StoreName: b.StoreName, Category: b.Category, Location: b.Location, Place: b.Place, Vlog: b.Vlog(), Places: b.Places}
	for _, m := range b.Menus {
		f.Menus = append(f.Menus, m.Name)
	}
	for _, p := range b.Photos {
		if p.Seen == nil {
			continue
		}
		for _, l := range p.Seen.MenuItems {
			f.Board = append(f.Board, l.Name)
		}
	}
	return f
}

/*
CleanTag is s as a tag: every rune that is not Hangul, a Latin letter or a digit goes, so # and
spaces and punctuation do. It is empty when nothing is left; the caller checks the length.
*/
func CleanTag(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Hangul, r) || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || ('0' <= r && r <= '9') {
			return r
		}
		return -1
	}, s)
}

// ValidTag reports whether t, already cleaned, is TagMinChars to TagMaxChars long.
func ValidTag(t string) bool {
	n := utf8.RuneCountInString(t)
	return t != "" && n >= TagMinChars && n <= TagMaxChars
}

/*
CleanTags cleans each tag (CleanTag), leaves out the ones that are then not ValidTag and the
repeats (case does not count, the first spelling stays), and keeps at most MaxTags. Never nil.
*/
func CleanTags(raw []string) []string { return cleanTags(raw, MaxTags) }

/* cleanTags is CleanTags keeping at most limit, every one when limit is 0. */
func cleanTags(raw []string, limit int) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, s := range raw {
		t := CleanTag(s)
		if !ValidTag(t) || seen[strings.ToLower(t)] || (limit > 0 && len(out) == limit) {
			continue
		}
		seen[strings.ToLower(t)] = true
		out = append(out, t)
	}
	return out
}

/*
SuggestTags are a draft's tags from the writer's raw ones: cleaned and each once, without the ones
naming a dish that was not ordered, a detailed address or an unfounded superlative, the ones about
the ordered dishes, the category and the region first (the writer's order kept inside each part),
then cut to MaxTags. The banned ones go before the cut, so a writer's 25 tags with 3 banned still
give MaxTags. A vlog also keeps only one tag of a place's name with 일상 and one with 브이로그, none
beside the first region's (onePlaceDaily). When fewer than MinTags are left it adds FillTags until
there are MinTags, and it never makes one up beyond what the facts give, so it may end with fewer.
Never nil.
*/
func SuggestTags(raw []string, f TagFacts) []string { return suggestTags(raw, nil, f) }

/*
SuggestRewrittenTags are SuggestTags for a rewrite by the owner's feedback, whose raw tags the
writer gave from before, the tags of the draft it started from. For a vlog, one of before that the
writer gave again is the owner's: two joined place names, 일상 or 브이로그 on another region and more
than one place's 일상 or 브이로그 all stay. One of before that the writer left out is not filled back
in. A store review's are SuggestTags.
*/
func SuggestRewrittenTags(raw, before []string, f TagFacts) []string {
	if !f.Vlog {
		before = nil
	}
	return suggestTags(raw, before, f)
}

func suggestTags(raw, before []string, f TagFacts) []string {
	k := newTagKnowledge(f)
	for _, t := range cleanTags(before, 0) {
		k.kept[strings.ToLower(t)] = true
	}
	var front, back []string
	allowed := slices.DeleteFunc(cleanTags(raw, 0), k.banned)
	for _, t := range k.onePlaceDaily(allowed) {
		switch {
		case k.about(t):
			front = append(front, t)
		default:
			back = append(back, t)
		}
	}
	tags := CleanTags(append(front, back...))
	if len(tags) >= MinTags {
		return tags
	}
	seen := map[string]bool{}
	for _, t := range tags {
		seen[strings.ToLower(t)] = true
	}
	for _, t := range FillTags(f) {
		if len(tags) == MinTags {
			break
		}
		if low := strings.ToLower(t); !seen[low] && !k.kept[low] && !k.banned(t) && !k.besidePlaceDaily(t, tags) {
			seen[strings.ToLower(t)] = true
			tags = append(tags, t)
		}
	}
	return tags
}

/*
FillTags are the tags the server can make from the facts alone, in this order: each region (the
station names, then the dong, gu and si of the place's address) with the category and with
TagMatjip, each region with each ordered dish, the store's name, and each ordered dish. Only
ValidTag ones, each once. A vlog has its own (vlogFillTags).
*/
func FillTags(f TagFacts) []string {
	if f.Vlog {
		return vlogFillTags(f)
	}
	regions := Regions(f)
	cats := tagCategories(f)
	menus := cleanAll(f.Menus)
	var out []string
	for _, r := range regions {
		for _, c := range cats {
			out = append(out, r+c)
		}
	}
	for _, r := range regions {
		for _, m := range menus {
			out = append(out, r+m)
		}
	}
	out = append(out, CleanTag(f.StoreName))
	if f.Place != nil {
		out = append(out, CleanTag(f.Place.Name))
	}
	out = append(out, menus...)
	return CleanTags(out)
}

/*
Regions are the place names a tag may carry, most precise first: the station names ("…역") in the
owner's location, then the dong, the gu and the si from the place's address and the location. A
si drops 시 and the 특별시-like endings (서울특별시 is 서울). A road, a lot number, a building or
a floor never is one.
*/
func Regions(f TagFacts) []string {
	var words []string
	words = append(words, strings.Fields(f.Location)...)
	for _, p := range f.places() {
		words = append(words, strings.Fields(p.Address)...)
		words = append(words, strings.Fields(p.RoadAddress)...)
	}
	var stations, dongs, gus, sis []string
	for _, w := range words {
		w = CleanTag(w)
		if !regionWord.MatchString(w) || notRegion[w] {
			continue
		}
		switch r, _ := utf8.DecodeLastRuneInString(w); r {
		case '역':
			stations = append(stations, w)
		case '동', '읍', '면':
			dongs = append(dongs, w)
		case '구', '군':
			gus = append(gus, w)
		case '시':
			sis = append(sis, siName(w))
		}
	}
	return CleanTags(append(append(append(stations, dongs...), gus...), sis...))
}

/* regionWord is a word of Hangul (a dong may carry its number, 역삼1동) that ends as a region does. */
var regionWord = regexp.MustCompile(`^\p{Hangul}[\p{Hangul}0-9]*(역|동|읍|면|구|군|시)$`)

/* notRegion are words that end like a region and are none. */
var notRegion = map[string]bool{"출구": true, "입구": true, "지역": true, "부근": true, "전역": true, "가구": true, "도시": true}

/* siName is a si without its ending: 서울특별시 is 서울, 수원시 is 수원; a si of one syllable before 시 stays whole. */
func siName(w string) string {
	for _, end := range []string{"특별자치시", "특별시", "광역시", "시"} {
		if base, ok := strings.CutSuffix(w, end); ok && utf8.RuneCountInString(base) >= TagMinChars {
			return base
		}
	}
	return w
}

/*
tagCategories are the category words region tags are made with: the review's category, the last
and most precise part of the place's own (음식점>국수 gives 국수) and TagMatjip.
*/
func tagCategories(f TagFacts) []string {
	raw := []string{f.Category}
	if f.Place != nil {
		if parts := strings.FieldsFunc(f.Place.Category, func(r rune) bool { return r == '>' || r == ',' || r == '/' }); len(parts) > 0 {
			raw = append(raw, parts[len(parts)-1])
		}
	}
	return CleanTags(append(raw, TagMatjip))
}

func cleanAll(in []string) []string {
	out := []string{}
	for _, s := range in {
		if t := CleanTag(s); ValidTag(t) {
			out = append(out, t)
		}
	}
	return out
}

/*
Superlatives are the words of a ranking a review has no ground for; a tag with one is left out.
They are compared without case.
*/
var Superlatives = []string{"1등", "1위", "일등", "일위", "최고", "최강", "넘버원", "no1", "best1", "끝판왕", "원탑", "유일"}

/* detailedAddress is a lot number, a road number, a building number or a floor inside a tag. */
var detailedAddress = regexp.MustCompile(`[0-9]+(번지|번길|길|호|층)|(로|길)[0-9]+`)

/* tagKnowledge is TagFacts read for judging one tag, every name cleaned and in lower case. */
type tagKnowledge struct {
	menus, board, topics, regions, roads []string
	/* noMatjip is set for a vlog: a tag with TagMatjip is not kept unless the owner's own words have it. */
	noMatjip bool
	/* topic, joined and others are a vlog's: its topic as a tag, vlogJoined and vlogOtherRegions. */
	topic          string
	joined, others []string
	/* daily is a vlog's vlogPlaceDaily. */
	daily []placeDaily
	/* kept are the tags of the draft a rewrite started from, in lower case (SuggestRewrittenTags). */
	kept map[string]bool
}

/* placeDaily is one of 일상 and 브이로그: the word on the first region and on each place's name. */
type placeDaily struct {
	region string
	places map[string]bool
}

/*
onePlaceDaily leaves one tag of a place's name with 일상, and one with 브이로그: none when the first
region's is there, else the first. The vlog's topic and the kept ones stay, and count as that one.
*/
func (k tagKnowledge) onePlaceDaily(tags []string) []string {
	for _, d := range k.daily {
		stays := func(t string) bool { return t == k.topic || k.kept[t] }
		have := slices.ContainsFunc(tags, func(t string) bool {
			t = strings.ToLower(t)
			return t == d.region || (d.places[t] && stays(t))
		})
		tags = slices.DeleteFunc(tags, func(t string) bool {
			t = strings.ToLower(t)
			if !d.places[t] || stays(t) {
				return false
			}
			drop := have
			have = true
			return drop
		})
	}
	return tags
}

/* besidePlaceDaily reports whether t is the first region's 일상 or 브이로그 and tags have a place's already. */
func (k tagKnowledge) besidePlaceDaily(t string, tags []string) bool {
	t = strings.ToLower(t)
	return slices.ContainsFunc(k.daily, func(d placeDaily) bool {
		return t == d.region && slices.ContainsFunc(tags, func(o string) bool { return d.places[strings.ToLower(o)] })
	})
}

func newTagKnowledge(f TagFacts) tagKnowledge {
	low := func(in []string) []string {
		out := make([]string, 0, len(in))
		for _, s := range in {
			out = append(out, strings.ToLower(s))
		}
		return out
	}
	k := tagKnowledge{menus: low(cleanAll(f.Menus)), kept: map[string]bool{}}
	for _, b := range low(cleanAll(f.Board)) {
		if !k.ordered(b) {
			k.board = append(k.board, b)
		}
	}
	k.regions = low(Regions(f))
	topics := tagCategories
	if f.Vlog {
		topics = vlogTopics
		k.noMatjip = !namesMatjip(f)
		k.topic, k.joined, k.others = strings.ToLower(CleanTag(f.StoreName)), vlogJoined(f), vlogOtherRegions(f)
		k.daily = vlogPlaceDaily(f)
	}
	k.topics = append(append(append([]string{}, k.menus...), low(topics(f))...), k.regions...)
	for _, p := range f.places() {
		for _, w := range append(strings.Fields(p.Address), strings.Fields(p.RoadAddress)...) {
			w = strings.ToLower(CleanTag(w))
			if regionWord.MatchString(w) {
				continue
			}
			if r, _ := utf8.DecodeLastRuneInString(w); (r == '로' || r == '길' || strings.ContainsAny(w, "0123456789")) && ValidTag(w) {
				k.roads = append(k.roads, w)
			}
		}
	}
	return k
}

/* ordered reports whether board dish b is one of the ordered dishes (one name inside the other). */
func (k tagKnowledge) ordered(b string) bool {
	for _, m := range k.menus {
		if strings.Contains(m, b) || strings.Contains(b, m) {
			return true
		}
	}
	return false
}

/*
banned reports whether tag t must not be kept: it names a menu board dish that was not ordered (and
no ordered one), it carries a detailed address (a road of the place's address, a number with a lot,
road or floor word; the regions are taken out first, so 종로3가역 is not one), or a superlative. In a
vlog also two place names joined and 일상 or 브이로그 on a region but the first; its topic, the owner's
own words, may name two places, and so may a kept tag.
*/
func (k tagKnowledge) banned(t string) bool {
	t = strings.ToLower(t)
	if k.noMatjip && strings.Contains(t, TagMatjip) {
		return true
	}
	for _, s := range Superlatives {
		if strings.Contains(t, s) {
			return true
		}
	}
	owners := t == k.topic || k.kept[t]
	if !owners && slices.Contains(k.others, t) {
		return true
	}
	if !owners && slices.ContainsFunc(k.joined, func(j string) bool { return strings.Contains(t, j) }) {
		return true
	}
	rest := t
	for _, r := range k.regions {
		rest = strings.ReplaceAll(rest, r, " ")
	}
	if detailedAddress.MatchString(rest) {
		return true
	}
	for _, r := range k.roads {
		if strings.Contains(rest, r) {
			return true
		}
	}
	for _, b := range k.board {
		if strings.Contains(t, b) && !k.containsMenu(t) {
			return true
		}
	}
	return false
}

func (k tagKnowledge) containsMenu(t string) bool {
	for _, m := range k.menus {
		if strings.Contains(t, m) {
			return true
		}
	}
	return false
}

/* about reports whether tag t names an ordered dish, the category or a region. */
func (k tagKnowledge) about(t string) bool {
	t = strings.ToLower(t)
	for _, a := range k.topics {
		if strings.Contains(t, a) {
			return true
		}
	}
	return false
}

/*
TagsBlock is the text block the export ends a draft with when it has tags: the tags as hashtags on
one centred line, which the blog editor turns into the post's tags. Nil when there are none.
*/
func TagsBlock(tags []string) *Block {
	if len(tags) == 0 {
		return nil
	}
	words := make([]string, len(tags))
	for i, t := range tags {
		words[i] = "#" + t
	}
	return &Block{Type: TypeText, HTML: `<p style="text-align:center">` + strings.Join(words, " ") + `</p>`}
}
