package blocks

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var distance = regexp.MustCompile(`(?i)\d+(?:[.,]\d+)?\s*(km|킬로미터|킬로|미터|m)`)

/*
noDistance fails every body block that gives a distance: a number with m, 미터, km or 킬로 ("200m",
"1.2 km", "300미터", "2킬로"). Food amounts in ml and mm do not count, and neither do weights or
energy (킬로그램, 킬로칼로리). The location is a station or a neighbourhood and a few minutes'
walk; the place card at the end carries the rest. In a vlog a distance the owner wrote (OwnerTexts)
passes, in whatever unit: how far they walked is part of the day. It sends the writer back to fix;
a save by hand or a confirm only reports it.
*/
func noDistance(d Document, c Context) Finding {
	f := Finding{Code: CheckNoDistance, Name: "본문에 미터 거리 없음", Pass: true, Issues: []string{}}
	issue := "%d번 블록에 거리 %q가 있습니다. 위치는 가까운 역이나 동네에서 걸어서 몇 분 정도로만 쓰고, 미터·킬로미터 거리는 쓰지 않습니다(맨 끝에 지도 카드가 있습니다)."
	owners := map[int64]bool{}
	if c.vlog() {
		issue = "%d번 블록에 주인이 적지 않은 거리 %q가 있습니다. 위치는 가까운 역이나 동네에서 걸어서 몇 분 정도로만 쓰고, 미터·킬로미터 거리는 주인이 적은 실제로 걸은 거리만 씁니다."
		for _, t := range c.OwnerTexts {
			for _, l := range lengths(t) {
				owners[l.Millimetres] = true
			}
		}
	}
	for i, b := range d.Blocks {
		if isSponsor(d, c, i) {
			continue
		}
		for _, l := range lengths(bodyText(b)) {
			if owners[l.Millimetres] {
				continue
			}
			f.Pass = false
			f.Issues = append(f.Issues, fmt.Sprintf(issue, i+1, l.Text))
			break
		}
	}
	return f
}

/* length is one distance in a text: the words as written and how long it is. */
type length struct {
	Text        string
	Millimetres int64
}

/* thousands is a number whose comma groups its digits ("1,200"); any other comma is a decimal one. */
var thousands = regexp.MustCompile(`^\d{1,3},\d{3}$`)

/* lengths are the distances in text (isDistance), in order. */
func lengths(text string) []length {
	var out []length
	for _, at := range distance.FindAllStringSubmatchIndex(text, -1) {
		unit := strings.ToLower(text[at[2]:at[3]])
		if !isDistance(unit, text[at[1]:]) {
			continue
		}
		number, comma := strings.TrimSpace(text[at[0]:at[2]]), "."
		if thousands.MatchString(number) {
			comma = ""
		}
		v, _ := strconv.ParseFloat(strings.Replace(number, ",", comma, 1), 64)
		if unit != "m" && unit != "미터" {
			v *= 1000
		}
		out = append(out, length{Text: strings.TrimSpace(text[at[0]:at[1]]), Millimetres: int64(math.Round(v * 1000))})
	}
	return out
}

/* isDistance reports whether unit, followed by rest, is a distance and not ml, mm or 킬로그램. */
func isDistance(unit, rest string) bool {
	switch unit {
	case "m", "km":
		r, _ := utf8.DecodeRuneInString(rest)
		return !(r < utf8.RuneSelf && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'))
	case "킬로":
		return !strings.HasPrefix(rest, "그") && !strings.HasPrefix(rest, "칼")
	}
	return true
}

/*
price is a won amount as people write it: "12,000원", "12000 원", "5천원", "1만원", "1.5만원",
"1만 2천원", "1만 2,000원". The groups are the 만, 천 and plain parts.
*/
var price = regexp.MustCompile(`(?:(\d[\d,]*(?:\.\d+)?)\s*만\s*)?(?:(\d[\d,]*(?:\.\d+)?)\s*천\s*)?(?:(\d[\d,]*)\s*)?원`)

/* won is one price in a text: the words as written and the value in won. */
type won struct {
	Text  string
	Value int64
}

/* prices are the amounts in text; a "원" with no number is not one. */
func prices(text string) []won {
	var out []won
	for _, m := range price.FindAllStringSubmatch(text, -1) {
		if m[1] == "" && m[2] == "" && m[3] == "" {
			continue
		}
		v := amount(m[1])*10000 + amount(m[2])*1000 + amount(m[3])
		out = append(out, won{Text: strings.TrimSpace(m[0]), Value: int64(math.Round(v))})
	}
	return out
}

/*
Won is the dish's price in won, with or without 원 ("12,000원", "12000", "1.2만", "15,000 (소)"), the
highest when it has several, and 0 when it has none or it is no amount ("시가", "시가 (2인)").
*/
func (m Menu) Won() int64 {
	if m.Price == nil {
		return 0
	}
	var top int64
	for _, p := range prices(strings.TrimSpace(*m.Price) + "원") {
		top = max(top, p.Value)
	}
	return max(top, bareWon(*m.Price))
}

/* bare is an amount without 원, its 만, 천 and plain parts; every part is optional, so it can be empty. */
var bare = regexp.MustCompile(`^(?:(\d[\d,]*(?:\.\d+)?)만\s*)?(?:(\d[\d,]*(?:\.\d+)?)천\s*)?(\d[\d,]*(?:\.\d+)?)?`)

/* notWon is what right after a number makes it a count or a weight ("2인", "300g"), or the next amount's 만 or 천. */
var notWon = regexp.MustCompile(`(?i)^(?:인|명|개|잔|병|판|접시|조각|피스|pcs|p|kg|g|ml|l|cc|cm|만|천)`)

/* bareWon is the highest amount in a menu price, read without needing 원, 0 when there is none. */
func bareWon(text string) int64 {
	var top int64
	for text != "" {
		at := bare.FindStringSubmatchIndex(text)
		part := func(i int) float64 {
			if at[2*i] < 0 {
				return 0
			}
			return amount(text[at[2*i]:at[2*i+1]])
		}
		v, plain, end := part(1)*10000+part(2)*1000, part(3), at[1]
		if at[6] >= 0 && notWon.MatchString(text[end:]) {
			plain = 0
			/* After a 만 or 천 part, read on from the number: it may start the next amount. */
			if at[6] > 0 {
				end = at[6]
			}
		}
		top = max(top, int64(math.Round(v+plain)))
		if end == 0 {
			_, end = utf8.DecodeRuneInString(text)
		}
		text = text[end:]
	}
	return top
}

func amount(s string) float64 {
	v, _ := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	return v
}

/* plainPrice is a price with spaces, commas and 원 left out, for comparing text that is not a won amount. */
func plainPrice(s string) string {
	return strings.NewReplacer(",", "", "원", "").Replace(strings.Join(strings.Fields(s), ""))
}

/*
priceSource fails every price in the body that is not an ordered dish's price or a price of the
menu list the server writes after the menu board (Plan.MenuBoard, T-40bl): the web is often wrong,
so the only prices a draft gives are the ones the owner wrote in the menu list and the ones read
off the board. Prices compare by value, so "12,000원", "12000 원" and "1만 2천원" are the same price; a menu
price that is not a won amount ("시가") compares as text with spaces, commas and 원 left out. A
review whose menus have no price may give none. It sends the writer back to fix; a save by hand
or a confirm only reports it.
*/
func priceSource(d Document, c Context) Finding {
	f := Finding{Code: CheckPriceSource, Name: "가격은 시킨 메뉴 가격만", Pass: true, Issues: []string{}}
	values, texts := map[int64]bool{}, map[string]bool{}
	if c.Plan != nil {
		for _, m := range c.Plan.MenuBoard {
			if m.Price != nil {
				f.Name = "가격은 시킨 메뉴·메뉴판 목록 가격만"
				values[int64(*m.Price)] = true
			}
		}
	}
	for _, m := range c.Menus {
		if m.Price == nil || strings.TrimSpace(*m.Price) == "" {
			continue
		}
		p := *m.Price
		if !strings.Contains(p, "원") {
			p += "원"
		}
		for _, x := range prices(p) {
			values[x.Value] = true
		}
		texts[plainPrice(*m.Price)] = true
	}
	for i, b := range d.Blocks {
		if isSponsor(d, c, i) {
			continue
		}
		for _, x := range prices(bodyText(b)) {
			if values[x.Value] || texts[plainPrice(x.Text)] {
				continue
			}
			f.Pass = false
			f.Issues = append(f.Issues, fmt.Sprintf("%d번 블록의 가격 %q는 시킨 메뉴 목록에도 서버가 넣은 메뉴판 목록에도 없는 가격입니다. 가격은 그 두 목록에 적힌 가격만 쓰고, 웹에서 본 가격은 쓰지 않습니다.", i+1, x.Text))
		}
	}
	return f
}
