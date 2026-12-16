// Package analyze measures how the owner writes, from collected posts: sentence endings, emoji,
// paragraph lengths, lines between photos, styling, and block order. Everything here is a pure
// function of the posts, so the numbers are the same however often they are asked for. The
// numbers are the input of the style guide in the next step.
package analyze

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

// DefaultTopN is how many endings, emoji and font sizes a report lists.
const DefaultTopN = 20

// UnknownMonth groups posts without a date.
const UnknownMonth = "unknown"

// Count is one ranked value.
type Count struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// Bucket is one bar of a histogram. Max nil means no upper bound.
type Bucket struct {
	Label string `json:"label"`
	Min   int    `json:"min"`
	Max   *int   `json:"max"`
	Count int    `json:"count"`
}

func (b Bucket) holds(x int) bool { return x >= b.Min && (b.Max == nil || x <= *b.Max) }

func upTo(n int) *int { return &n }

// Distribution summarizes a list of whole numbers.
type Distribution struct {
	Samples int      `json:"samples"`
	Mean    float64  `json:"mean"`
	Median  float64  `json:"median"`
	P90     float64  `json:"p90"`
	Max     int      `json:"max"`
	Buckets []Bucket `json:"buckets"`
}

// Emoji counts emoji per post and per paragraph.
type Emoji struct {
	Total        int     `json:"total"`
	PerPost      float64 `json:"perPost"`
	PerParagraph float64 `json:"perParagraph"`
	Top          []Count `json:"top"`
}

// Style is the share of styled paragraphs among non-empty SmartEditor paragraphs.
type Style struct {
	Paragraphs int                `json:"paragraphs"`
	Align      map[string]float64 `json:"align"`
	Bold       float64            `json:"bold"`
	Colored    float64            `json:"colored"`
	Highlight  float64            `json:"highlight"`
	FontSizes  []Count            `json:"fontSizes"`
}

// Blocks describes the order of blocks.
type Blocks struct {
	Total           int     `json:"total"`
	FirstBlock      []Count `json:"firstBlock"`
	Types           []Count `json:"types"`
	ImageBlockRatio float64 `json:"imageBlockRatio"`
	ImagesPerPost   float64 `json:"imagesPerPost"`
}

// Stats is the full set of numbers for one group of posts.
type Stats struct {
	Posts              int          `json:"posts"`
	Paragraphs         int          `json:"paragraphs"`
	Sentences          int          `json:"sentences"`
	Endings2           []Count      `json:"endings2"`
	Endings3           []Count      `json:"endings3"`
	Emoji              Emoji        `json:"emoji"`
	ParagraphLength    Distribution `json:"paragraphLength"`
	LinesBetweenImages Distribution `json:"linesBetweenImages"`
	Style              Style        `json:"style"`
	Blocks             Blocks       `json:"blocks"`
}

// Month is Stats for posts published in one month (yyyy-MM, Korea time).
type Month struct {
	Month string `json:"month"`
	Stats
}

// Shift is the month where emoji per paragraph changed the most: the months before it against the
// months from it on. It hints when the owner started writing with Gemini.
type Shift struct {
	Month  string  `json:"month"`
	Before float64 `json:"before"`
	After  float64 `json:"after"`
}

// Report is the overall numbers, the same numbers per month, and the emoji shift.
type Report struct {
	Overall    Stats   `json:"overall"`
	Months     []Month `json:"months"`
	EmojiShift *Shift  `json:"emojiShift"`
}

// Analyze builds a Report. topN <= 0 means DefaultTopN.
func Analyze(posts []post.Post, topN int) Report {
	if topN <= 0 {
		topN = DefaultTopN
	}
	byMonth := map[string][]post.Post{}
	for _, p := range posts {
		byMonth[monthOf(p)] = append(byMonth[monthOf(p)], p)
	}
	keys := make([]string, 0, len(byMonth))
	for k := range byMonth {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	r := Report{Overall: statsOf(posts, topN), Months: make([]Month, 0, len(keys))}
	for _, k := range keys {
		r.Months = append(r.Months, Month{Month: k, Stats: statsOf(byMonth[k], topN)})
	}
	r.EmojiShift = emojiShift(r.Months)
	return r
}

func monthOf(p post.Post) string {
	if p.PublishedAt == nil {
		return UnknownMonth
	}
	return p.PublishedAt.In(post.KST).Format("2006-01")
}

/* line is one paragraph of text, with its styling when the editor kept it. */
type line struct {
	text   string
	styled *post.Paragraph
}

func linesOf(b post.Block) []line {
	switch b.Type {
	case post.BlockText:
		out := make([]line, 0, len(b.Paragraphs))
		for i := range b.Paragraphs {
			out = append(out, line{text: b.Paragraphs[i].Text, styled: &b.Paragraphs[i]})
		}
		return out
	case post.BlockLegacy, post.BlockQuotation, post.BlockHeading:
		var out []line
		for _, t := range strings.Split(b.Text, "\n") {
			out = append(out, line{text: strings.TrimSpace(t)})
		}
		return out
	}
	return nil
}

func statsOf(posts []post.Post, topN int) Stats {
	s := Stats{Posts: len(posts)}
	end2, end3, emoji, sizes, first, types := counter{}, counter{}, counter{}, counter{}, counter{}, counter{}
	align := counter{}
	var lengths, gaps []int
	var bold, colored, highlight, images, imageBlocks int
	for _, p := range posts {
		if len(p.Blocks) > 0 {
			first.add(p.Blocks[0].Type)
		}
		gap, seenImage := 0, false
		for _, b := range p.Blocks {
			s.Blocks.Total++
			types.add(b.Type)
			images += b.Images()
			if b.IsImage() {
				imageBlocks++
				if seenImage {
					gaps = append(gaps, gap)
				}
				seenImage, gap = true, 0
				continue
			}
			for _, l := range linesOf(b) {
				if l.text == "" {
					continue
				}
				gap++
				s.Paragraphs++
				lengths = append(lengths, utf8.RuneCountInString(l.text))
				for _, e := range emojiIn(l.text) {
					emoji.add(e)
					s.Emoji.Total++
				}
				for _, sentence := range sentences(l.text) {
					s.Sentences++
					if e := ending(sentence, 2); e != "" {
						end2.add(e)
					}
					if e := ending(sentence, 3); e != "" {
						end3.add(e)
					}
				}
				if st := l.styled; st != nil {
					s.Style.Paragraphs++
					a := st.Align
					if a == "" {
						a = "left"
					}
					align.add(a)
					if len(st.Bold) > 0 {
						bold++
					}
					if st.Colored {
						colored++
					}
					if st.Highlight {
						highlight++
					}
					for _, fs := range st.FontSizes {
						sizes.add(fs)
					}
				}
			}
		}
	}
	s.Endings2, s.Endings3 = end2.top(topN), end3.top(topN)
	s.Emoji.Top = emoji.top(topN)
	s.Emoji.PerPost = ratio(s.Emoji.Total, s.Posts)
	s.Emoji.PerParagraph = ratio(s.Emoji.Total, s.Paragraphs)
	s.ParagraphLength = distribution(lengths, paragraphBuckets)
	s.LinesBetweenImages = distribution(gaps, gapBuckets)
	s.Style.Align = map[string]float64{}
	for k, n := range align {
		s.Style.Align[k] = ratio(n, s.Style.Paragraphs)
	}
	s.Style.Bold = ratio(bold, s.Style.Paragraphs)
	s.Style.Colored = ratio(colored, s.Style.Paragraphs)
	s.Style.Highlight = ratio(highlight, s.Style.Paragraphs)
	s.Style.FontSizes = sizes.top(topN)
	s.Blocks.FirstBlock = first.top(topN)
	s.Blocks.Types = types.top(topN)
	s.Blocks.ImageBlockRatio = ratio(imageBlocks, s.Blocks.Total)
	s.Blocks.ImagesPerPost = ratio(images, s.Posts)
	return s
}

/*
emojiShift tries every month as a split point and keeps the one where emoji per paragraph of the
months before and of the months from it on differ the most. Months without a date and months
without paragraphs take no part. It needs at least two months.
*/
func emojiShift(months []Month) *Shift {
	var dated []Month
	for _, m := range months {
		if m.Month != UnknownMonth && m.Paragraphs > 0 {
			dated = append(dated, m)
		}
	}
	if len(dated) < 2 {
		return nil
	}
	var best *Shift
	bestDiff := -1.0
	for i := 1; i < len(dated); i++ {
		before, after := pooled(dated[:i]), pooled(dated[i:])
		if d := math.Abs(after - before); d > bestDiff {
			bestDiff = d
			best = &Shift{Month: dated[i].Month, Before: round(before), After: round(after)}
		}
	}
	return best
}

func pooled(ms []Month) float64 {
	e, p := 0, 0
	for _, m := range ms {
		e += m.Emoji.Total
		p += m.Paragraphs
	}
	return float64(e) / float64(p)
}

/*
sentences splits a paragraph at . ! ? ~ and the ellipsis. A dot between digits (3.5) stays, and a
piece with no letter (an emoji after the last mark) is not a sentence.
*/
func sentences(text string) []string {
	rs := []rune(text)
	var out []string
	start := 0
	for i, r := range rs {
		if !isTerminal(r) {
			continue
		}
		if r == '.' && i > 0 && i+1 < len(rs) && unicode.IsDigit(rs[i-1]) && unicode.IsDigit(rs[i+1]) {
			continue
		}
		if seg := strings.TrimSpace(string(rs[start:i])); hasWord(seg) {
			out = append(out, seg)
		}
		start = i + 1
	}
	if seg := strings.TrimSpace(string(rs[start:])); hasWord(seg) {
		out = append(out, seg)
	}
	return out
}

func hasWord(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0
}

func isTerminal(r rune) bool {
	return r == '.' || r == '!' || r == '?' || r == '~' || r == '…' || r == '。'
}

/* ending is the last n letters of a sentence after trailing emoji, symbols and spaces are dropped. */
func ending(sentence string, n int) string {
	rs := []rune(sentence)
	end := len(rs)
	for end > 0 && !unicode.IsLetter(rs[end-1]) && !unicode.IsDigit(rs[end-1]) {
		end--
	}
	if end < n {
		return ""
	}
	tail := rs[end-n : end]
	for _, r := range tail {
		if unicode.IsSpace(r) {
			return ""
		}
	}
	return string(tail)
}

/* emojiIn lists the emoji in text. Joiners, variation selectors and skin tones are not counted on their own. */
func emojiIn(text string) []string {
	var out []string
	for _, r := range text {
		if isEmoji(r) {
			out = append(out, string(r))
		}
	}
	return out
}

func isEmoji(r rune) bool {
	switch {
	case r >= 0x1F3FB && r <= 0x1F3FF:
		return false
	case r >= 0x1F000 && r <= 0x1FAFF:
		return true
	case r >= 0x2600 && r <= 0x27BF:
		return true
	case r == 0x2B50 || r == 0x2B55 || r == 0x2B06 || r == 0x2B07 || r == 0x2B05 || r == 0x2B1B || r == 0x2B1C:
		return true
	case r == 0x2764 || r == 0x203C || r == 0x2049:
		return true
	}
	return false
}

var paragraphBuckets = []Bucket{{Label: "1-10", Min: 1, Max: upTo(10)}, {Label: "11-20", Min: 11, Max: upTo(20)},
	{Label: "21-40", Min: 21, Max: upTo(40)}, {Label: "41-80", Min: 41, Max: upTo(80)}, {Label: "81+", Min: 81}}

var gapBuckets = []Bucket{{Label: "0", Min: 0, Max: upTo(0)}, {Label: "1", Min: 1, Max: upTo(1)}, {Label: "2", Min: 2, Max: upTo(2)},
	{Label: "3-5", Min: 3, Max: upTo(5)}, {Label: "6-10", Min: 6, Max: upTo(10)}, {Label: "11+", Min: 11}}

func distribution(xs []int, buckets []Bucket) Distribution {
	d := Distribution{Samples: len(xs), Buckets: make([]Bucket, len(buckets))}
	copy(d.Buckets, buckets)
	if len(xs) == 0 {
		return d
	}
	sorted := append([]int(nil), xs...)
	sort.Ints(sorted)
	sum := 0
	for _, x := range sorted {
		sum += x
		for i := range d.Buckets {
			b := &d.Buckets[i]
			if b.holds(x) {
				b.Count++
				break
			}
		}
	}
	d.Mean = round(float64(sum) / float64(len(sorted)))
	d.Median = round(percentile(sorted, 0.5))
	d.P90 = round(percentile(sorted, 0.9))
	d.Max = sorted[len(sorted)-1]
	return d
}

/* percentile interpolates between the closest ranks of a sorted list. */
func percentile(sorted []int, p float64) float64 {
	pos := p * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	return float64(sorted[lo]) + (float64(sorted[hi])-float64(sorted[lo]))*(pos-float64(lo))
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return round(float64(a) / float64(b))
}

func round(x float64) float64 { return math.Round(x*10000) / 10000 }

type counter map[string]int

func (c counter) add(k string) { c[k]++ }

/* top ranks by count, then by value so equal counts keep a stable order. */
func (c counter) top(n int) []Count {
	out := make([]Count, 0, len(c))
	for k, v := range c {
		out = append(out, Count{Value: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Value < out[j].Value
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}
