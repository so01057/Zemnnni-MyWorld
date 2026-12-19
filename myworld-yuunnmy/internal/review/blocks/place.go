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
one the owner deleted stays deleted. A review without a place has none.
*/
func placeBlocks(in []Block, c Context) []Block {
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
menusMentioned checks that each ordered dish's name shows up in the body at least once. Spaces
and letter case do not count, so "김치 찌개" is found as "김치찌개". It is for the report and the
writer's fixes; it never stops a save.
*/
func menusMentioned(d Document, c Context) Finding {
	f := Finding{Code: CheckMenus, Name: "시킨 메뉴를 모두 말함", Pass: true, Issues: []string{}}
	if len(c.Menus) == 0 {
		return f
	}
	var body strings.Builder
	for _, b := range d.Blocks {
		body.WriteString(squash(bodyText(b)))
	}
	all := body.String()
	for _, m := range c.Menus {
		if name := squash(m.Name); name != "" && !strings.Contains(all, name) {
			f.Pass = false
			f.Issues = append(f.Issues, fmt.Sprintf("시킨 메뉴 %q가 본문에 없습니다. 목록의 이름 그대로 한 번 이상 써 주세요.", oneLine(m.Name)))
		}
	}
	return f
}

func squash(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}
