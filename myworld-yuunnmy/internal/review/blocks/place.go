package blocks

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TypePlace is the map block: the store the owner picked from the Naver local search. The writer
// never makes one; Normalize puts the review's place at the end of a written draft.
const TypePlace = "place"

// Bounds of a place, from what the Naver local search gives back.
const (
	MaxPlaceName     = 100
	MaxPlaceCategory = 100
	MaxPlaceAddress  = 200
	MaxPlaceLink     = 500
	MaxPlaceCoord    = 15
)

// Place is the store as the Naver local search found it. Mapx and Mapy are the search's own
// coordinate strings (WGS84 longitude and latitude), kept as text the way the search gives them:
// decimal degrees ("127.1054328") from NAVER API HUB, or whole numbers (degrees times 10^7,
// "1271054328") from the old developer center API and reviews saved before.
type Place struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Address     string `json:"address"`
	RoadAddress string `json:"roadAddress"`
	Mapx        string `json:"mapx"`
	Mapy        string `json:"mapy"`
	Link        string `json:"link"`
}

// Menu is one dish the owner ordered. Price is the owner's own text ("12,000원"), optional.
type Menu struct {
	Name  string  `json:"name"`
	Price *string `json:"price"`
}

// Where is the place's road address, or its lot address when it has none.
func (p Place) Where() string {
	if a := oneLine(p.RoadAddress); a != "" {
		return a
	}
	return oneLine(p.Address)
}

/*
Clean trims every field of a place and says what is wrong with it, field by field: the name is
1 to MaxPlaceName characters, the other texts fit their bounds, no field holds a line break or
another control character, the link is empty or an http(s) address, and each coordinate is
empty or a number of at most MaxPlaceCoord characters: an optional minus sign, digits, and an
optional decimal point followed by digits ("1270000000", "-37.5", "127.1054328"). The server takes nothing else from the place, since it only ends up as
map text.
*/
func (p Place) Clean() (Place, []string) {
	out := Place{Name: strings.TrimSpace(p.Name), Category: strings.TrimSpace(p.Category), Address: strings.TrimSpace(p.Address),
		RoadAddress: strings.TrimSpace(p.RoadAddress), Mapx: strings.TrimSpace(p.Mapx), Mapy: strings.TrimSpace(p.Mapy),
		Link: strings.TrimSpace(p.Link)}
	var bad []string
	text := func(name, v string, least, most int) {
		n := utf8.RuneCountInString(v)
		if n < least || n > most || !plainLine(v) {
			bad = append(bad, fmt.Sprintf("%s는 한 줄로 %d자부터 %d자까지 넣어 주세요.", name, least, most))
		}
	}
	text("name", out.Name, 1, MaxPlaceName)
	text("category", out.Category, 0, MaxPlaceCategory)
	text("address", out.Address, 0, MaxPlaceAddress)
	text("roadAddress", out.RoadAddress, 0, MaxPlaceAddress)
	text("link", out.Link, 0, MaxPlaceLink)
	if out.Link != "" && !webAddress(out.Link) {
		bad = append(bad, "link는 http나 https 주소여야 합니다.")
	}
	for _, c := range []struct{ name, v string }{{"mapx", out.Mapx}, {"mapy", out.Mapy}} {
		if c.v == "" {
			continue
		}
		if !coord.MatchString(c.v) || len(c.v) > MaxPlaceCoord {
			bad = append(bad, fmt.Sprintf("%s는 %d자까지의 정수나 소수 글자여야 합니다.", c.name, MaxPlaceCoord))
		}
	}
	return out, bad
}

// Block is the place as a draft block.
func (p Place) Block() Block {
	return Block{Type: TypePlace, Name: p.Name, Address: p.Where(), Link: p.Link, Mapx: p.Mapx, Mapy: p.Mapy}
}

var coord = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

func plainLine(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func webAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

/*
placeBlocks settles the draft's place blocks. A draft a model wrote loses every place block it
made and gets the review's place as the last block. A draft the owner edited keeps the first
place block where the owner left it, filled again from the review's place, and loses the rest;
one the owner deleted stays deleted. A review without a place has none. A vlog has its own way
(vlogPlaces).
*/
func placeBlocks(in []Block, c Context) []Block {
	if c.vlog() {
		return vlogPlaces(in, c)
	}
	out := make([]Block, 0, len(in)+1)
	kept := false
	for _, b := range in {
		if b.Type != TypePlace {
			out = append(out, b)
			continue
		}
		if c.Edited && c.Place != nil && !kept {
			out = append(out, c.Place.Block())
			kept = true
		}
	}
	if !c.Edited && c.Place != nil {
		out = append(out, c.Place.Block())
	}
	return out
}

/*
menusMentioned checks that each ordered dish's name shows up in the body at least once (see
MissingMenus). A missing dish the owner tagged photos with says which, so the fix puts its
paragraph next to them. A dish that has a slot in the photo plan holding the draft is left to
PHOTO_PLAN_TEXT, which names its slot. It is for the report and the writer's fixes; it never stops a save.
*/
func menusMentioned(d Document, c Context) Finding {
	f := Finding{Code: CheckMenus, Name: "시킨 메뉴를 모두 말함", Pass: true, Issues: []string{}}
	for _, m := range MissingMenus(d, c) {
		if slotted(c, m) {
			continue
		}
		f.Pass = false
		issue := fmt.Sprintf("시킨 메뉴 %q가 본문에 없습니다. 목록의 이름 그대로 한 번 이상 써 주세요.", m)
		if files := taggedFiles(c, m); len(files) > 0 {
			issue += fmt.Sprintf(" 사람이 이 메뉴로 지정한 사진(%s) 바로 곁에 그 메뉴 문단을 둡니다.", strings.Join(files, ", "))
		}
		f.Issues = append(f.Issues, issue)
	}
	return f
}

/*
MissingMenus are the ordered dishes whose name the body never says, in the owner's order (see
Mentions), so "김치 찌개" is found as "김치찌개" and, with "짬뽕" and "해물짬뽕탕" ordered, a body that
only says "해물짬뽕탕" still misses "짬뽕".
*/
func MissingMenus(d Document, c Context) []string {
	missing := []string{}
	if len(c.Menus) == 0 {
		return missing
	}
	var body strings.Builder
	for _, b := range d.Blocks {
		body.WriteString(squash(bodyText(b)) + "\n")
	}
	all := body.String()
	for _, m := range c.Menus {
		if squash(m.Name) != "" && !mentions(all, m.Name, c.Menus) {
			missing = append(missing, oneLine(m.Name))
		}
	}
	return missing
}

/*
Mentions reports whether text names the dish menu. Spaces and letter case do not count. A name
inside a longer name in menus does not count for itself: with "라떼" and "바닐라라떼" ordered, a text
that only says "바닐라라떼" does not name "라떼". The writer matches photo captions to dishes with it
too, so a "바닐라라떼" photo is never offered as the "라떼" photo.
*/
func Mentions(text, menu string, menus []Menu) bool {
	return mentions(squash(text), menu, menus)
}

/* mentions is Mentions on a text already squashed; a newline in it splits words that must not join. */
func mentions(text, menu string, menus []Menu) bool {
	name := squash(menu)
	if name == "" {
		return false
	}
	for _, o := range menus {
		if longer := squash(o.Name); len(longer) > len(name) && strings.Contains(longer, name) {
			text = strings.ReplaceAll(text, longer, "\n")
		}
	}
	return strings.Contains(text, name)
}

func squash(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}

/*
noAddress fails every body block that holds the place's address: the road or lot address whole,
or its street part, the road or neighbourhood name with the number after it ("지어낸로 12",
"지어낸동 123-4"). Spaces and letter case do not count, but the number must be whole: with "지어낸로
12" a body saying "지어낸로 120" or "지어낸로 12-3" passes, and with "지어낸동 123-4" so do "지어낸동
123" and "지어낸동 123-45". A side road named after the street ("지어낸로12길에 있는", "지어낸로 12번길")
is a road name, not a building number, so it passes too, even with a space before 길 ("지어낸로
12 길"), unless a building number follows ("지어낸로 12 길 34" is caught even when the place is on
the main road). A road named with no number at all ("가로수길") passes. A neighbourhood or a station named without a number passes, and so does
a review without a place: the place card at the end carries the address. An address with no building
or lot number at all ("지어낸시 지어낸구 지어낸동", an owner's own typing) is only a neighbourhood, so
nothing is looked for (see numberedPart). It sends the writer back to fix; a save by hand or a
confirm only reports it.
*/
func noAddress(d Document, c Context) Finding {
	f := Finding{Code: CheckNoAddress, Name: "본문에 상세 주소 없음", Pass: true, Issues: []string{}}
	var marks []*regexp.Regexp
	for _, p := range c.places() {
		marks = append(marks, addressMarks(p)...)
	}
	card := "맨 끝 장소 카드"
	if c.vlog() {
		card = "장소 카드"
	}
	for i, b := range d.Blocks {
		if isSponsor(d, c, i) {
			continue
		}
		text := bodyText(b)
		for _, m := range marks {
			if holdsAddress(text, m) {
				f.Pass = false
				f.Issues = append(f.Issues, fmt.Sprintf("%d번 블록에 장소 주소가 있습니다. 주소는 %s에 서버가 넣으니 본문에서 빼고, 위치는 동네나 가까운 역 이름 정도로만 써 주세요.", i+1, card))
				break
			}
		}
	}
	return f
}

/*
addressMarks are the patterns of a place's addresses noAddress looks for: each address whole and
its numbered part. An address without a building or lot number gives none.
*/
func addressMarks(p Place) []*regexp.Regexp {
	var marks []*regexp.Regexp
	for _, a := range []string{p.RoadAddress, p.Address} {
		if part := numberedPart(a); part != "" {
			marks = append(marks, addressPattern(squash(a)), addressPattern(part))
		}
	}
	return marks
}

/* addressPattern matches the squashed address mark with any spaces between its letters, any case. */
func addressPattern(mark string) *regexp.Regexp {
	parts := make([]string, 0, len(mark))
	for _, r := range mark {
		parts = append(parts, regexp.QuoteMeta(string(r)))
	}
	return regexp.MustCompile(`(?i)` + strings.Join(parts, `\s*`))
}

/*
holdsAddress reports whether text has the mark with its number whole: a match followed by another
digit, or by a hyphen and a digit, is a different number that only starts the same, and one followed
by 길 or 번길, spaces between or not, is the name of a side road ("지어낸로12길", "지어낸로 12번길",
"지어낸로 12 길") with no building number. A side road with a building number after it ("지어낸로
12 길 34", "지어낸로12번길 5") is a detailed address even when it is not the place's road, so it is
caught: the owner wants no street address in the body at all. A number with a counting unit right
after it ("지어낸로 12길 2층", "지어낸로 12 길 1분 거리", "지어낸로 12길 3번째 집") is not a building
number, so the side road alone still passes (see buildingNumber).
*/
func holdsAddress(text string, mark *regexp.Regexp) bool {
	for _, at := range mark.FindAllStringIndex(text, -1) {
		rest := text[at[1]:]
		if unitAfter(rest) {
			continue
		}
		if startsWithDigit(rest) || (strings.HasPrefix(rest, "-") && startsWithDigit(rest[1:])) {
			continue
		}
		if road := strings.TrimLeftFunc(rest, unicode.IsSpace); strings.HasPrefix(road, "길") || strings.HasPrefix(road, "번길") {
			_, after, _ := strings.Cut(road, "길")
			if buildingNumber(strings.TrimLeftFunc(after, unicode.IsSpace)) {
				return true
			}
			continue
		}
		return true
	}
	return false
}

func startsWithDigit(s string) bool { return s != "" && s[0] >= '0' && s[0] <= '9' }

var countUnit = regexp.MustCompile(`^(개월|주일|주간|년|주|일|회|층|분|초|시간|번째|째|명|인분|개|호선|번\s*출구|정거장|미터|m|km|킬로|f($|[^a-z]))`)

/*
spacedUnit is countUnit after a space. A unit that seldom starts a word counts as it is ("2 층에",
"3 번째", "0.3 킬로", "2 f층"); one that often does ("분위기", "개업", "명소", "초입", "menu")
counts only when no letter follows it ("1 분 거리") or a particle does ("1 분이면", "2 명이서",
"3 개만", unitParticle), so "분식집" and "명동" still start a word.
*/
var spacedUnit = regexp.MustCompile(`^(개월|주일|주간|층|번째|인분|호선|번\s*출구|정거장|미터|킬로|f층|(km|f|분|초|시간|째|명|개|m|년|주|일|회)(\P{L}|$|` + unitParticle + `))`)

/* unitParticle is the particles and counting words that may follow a unit right away. */
const unitParticle = `째|간|이|은|는|을|를|에|만|도|정도|쯤|짜리|동안|씩|부터|까지|가량|남짓`

/*
buildingNumber reports whether s starts with a building number: a number, with a hyphen and a
second number or not, that no counting unit follows. "34", "5에" and "34 2층" are building numbers;
"2층", "1분", "3번째", "5명", "2개" and "3호선" only count floors, minutes, houses, people, things
or subway lines, so a side road followed by them ("지어낸로 12길 2층") still has no building number.
*/
func buildingNumber(s string) bool {
	n := lotNumber.FindString(s)
	return n != "" && !unitAfter(s[len(n):])
}

var decimalTail = regexp.MustCompile(`^\.[0-9]+`)

/*
unitAfter reports whether s, the text right after a number, starts with a counting unit: spaces
before the unit do not count ("2 층", "3 번째"), a decimal part is skipped ("1.5km", "0.3 킬로"),
and an English floor letter counts when no letter follows it ("2F", "2f", not "2Fa"). After a
space only spacedUnit counts, so "12 분위기" or "123-4 명소" is still an address. The same test
reads the number after a side road and the end of a street address.
*/
func unitAfter(s string) bool {
	trimmed := strings.TrimLeftFunc(s, unicode.IsSpace)
	spaced := len(trimmed) < len(s)
	s = decimalTail.ReplaceAllString(trimmed, "")
	if t := strings.TrimLeftFunc(s, unicode.IsSpace); len(t) < len(s) {
		s, spaced = t, true
	}
	s = strings.ToLower(s)
	if spaced {
		return spacedUnit.MatchString(s) && !gluedWord(s)
	}
	return countUnit.MatchString(s) && !gluedWord(s)
}

var (
	periodWord = regexp.MustCompile(`^(개월|주일|주간)`)
	periodName = regexp.MustCompile(`^(드컵|식당|판)`)
)

var (
	ambiguousUnit = "분초명개째년주일회"
	unitTail      = regexp.MustCompile(`^(째|정도|동안|짜리|부터|까지|가량|남짓|거리|간|분|월|밖에|이|은|는|을|를|에|만|도|쯤|씩)`)
	unitEnding    = regexp.MustCompile(`^(면|며|서|라|요|야|다|니|네|예|에|도|만|은|는|을|를|이|가|와|과|로|씩)`)
)

/*
gluedWord reports whether s starts with a unit letter that is the start of a longer word, not a
unit: "초이스", "개만두", "개업", "초입", "명소". A unit letter that seldom ends a number and starts
words (분 초 명 개 째) counts as a unit only when a non-letter, a particle or a particle with an
ending ("분이면", "명이서", "개만") follows it. The period words 개월, 주일 and 주간 are periods
whatever follows them ("3개월간", "2주간의", "3개월전", "1주일뒤", "6개월된"), except for the few
names that start with one, listed in periodName: "12개월드컵", "12주일식당", "12주간판".
*/
func gluedWord(s string) bool {
	if period := periodWord.FindString(s); period != "" {
		return periodNamed(s[len(period):])
	}
	r, size := utf8.DecodeRuneInString(s)
	if !strings.ContainsRune(ambiguousUnit, r) {
		return false
	}
	rest := s[size:]
	if rest == "" || !unicode.IsLetter([]rune(rest)[0]) {
		return false
	}
	particle := unitTail.FindString(rest)
	if particle == "" {
		return true
	}
	tail := rest[len(particle):]
	if tail == "" || !unicode.IsLetter([]rune(tail)[0]) {
		return false
	}
	return !unitEnding.MatchString(tail)
}

/*
periodNamed reports whether rest, the text right after a period word, finishes one of the names in
periodName as a whole word: a non-letter or an ending follows it ("판 보고", "식당에"), so
"2주간판매" is still a period.
*/
func periodNamed(rest string) bool {
	name := periodName.FindString(rest)
	if name == "" {
		return false
	}
	tail := rest[len(name):]
	return tail == "" || !unicode.IsLetter([]rune(tail)[0]) || unitEnding.MatchString(tail)
}

var lotNumber = regexp.MustCompile(`^[0-9]+(-[0-9]+)?`)

/*
nameTail is what follows a number that belongs to a name instead of counting a building: the road
of "지어낸로 12길" and "지어낸로 12 번길", the neighbourhood of "지어낸동 2가" or "1동". A station named
after it ("3가역") is still the name; a longer word ("12가든") is not.
*/
var nameTail = regexp.MustCompile(`^(\s*번?길|가|동|로|읍|면|리)(역|\P{L}|$)`)

/*
gluedNumber is a number written onto the name before it: a building number on a road ("지어낸로12",
"지어낸로12길34", "지어낸로지하12"), or a lot number on a neighbourhood, with its hyphen
("지어낸동123-4") or on a hill ("지어낸리산12"). A plain number on a neighbourhood ("역삼1동",
"지어낸동2가") is part of its name. markedNumber is one written onto the 지하 or 산 that starts a word
of its own ("지어낸로 지하12", "지어낸리 산12-3").
*/
var (
	gluedNumber  = regexp.MustCompile(`^.*(?:로|길)(?:지하)?[0-9]+(?:-[0-9]+)?|^.*(?:동|리|가)(?:[0-9]+-[0-9]+|산[0-9]+(?:-[0-9]+)?)`)
	markedNumber = regexp.MustCompile(`^(?:지하|산)[0-9]+(?:-[0-9]+)?`)
	/* numberMark is a word that says nothing without the name before it: 지하 or 산, a number on it or not. */
	numberMark = regexp.MustCompile(`^(?:지하|산)(?:[0-9]|$)`)
	/* hillName is a neighbourhood called 산 and a number ("산2동") or a name that starts with one ("산2동로"), unlike the lot number "산12-3". */
	hillName = regexp.MustCompile(`^산[0-9]+동`)
)

/*
numberedPart is the first building or lot number of an address with the road or neighbourhood name
before it ("지어낸로 12", "지어낸동 123-4", "지어낸로12길 34", "지어낸로 지하12"), squashed, wherever it stands: the
owner may type "지어낸로 12" with no city or district before it. Empty when the address has no such
number. A number inside a name (nameTail) or one that counts floors, exits or subway lines
(unitAfter) is none.
*/
func numberedPart(a string) string {
	w := strings.Fields(a)
	for i, word := range w {
		for _, number := range []*regexp.Regexp{gluedNumber, markedNumber} {
			m := number.FindString(word)
			if m == "" || number == markedNumber && hillName.MatchString(word) {
				continue
			}
			after := strings.Join(append([]string{word[len(m):]}, w[i+1:]...), " ")
			if !nameTail.MatchString(after) && !unitAfter(after) {
				return named(w, i, m)
			}
		}
		if i+1 == len(w) {
			break
		}
		n := lotNumber.FindString(w[i+1])
		if n == "" {
			continue
		}
		after := strings.Join(w[i+1:], " ")[len(n):]
		if !nameTail.MatchString(after) && !unitAfter(after) {
			return named(w, i, word+n)
		}
	}
	return ""
}

/*
named is part, which starts at the i-th word of an address, squashed, with the words before it
while it does not start with a name yet: "12길 34" of "지어낸로 12길 34" and "지하12" of "지어낸로
지하12" say nothing without their road. "산2동 123-4" starts with a name (hillName).
*/
func named(w []string, i int, part string) string {
	for i > 0 && (startsWithDigit(w[i]) || w[i] == "길" || w[i] == "번길" || numberMark.MatchString(w[i]) && !hillName.MatchString(w[i])) {
		i--
		part = w[i] + part
	}
	return squash(part)
}
