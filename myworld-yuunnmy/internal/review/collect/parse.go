package collect

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

// ListItem is one row of the post list.
type ListItem struct {
	LogNo      string
	Title      string
	AddDate    string
	CategoryNo string
}

// ListPage is one page of the post list.
type ListPage struct {
	Items      []ListItem
	TotalCount int
}

/* Naver writes some numbers as strings and some as numbers, so every field reads either. */
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	if s := string(b); s != "null" {
		*f = flexString(s)
	}
	return nil
}

type listJSON struct {
	PostList []struct {
		LogNo      flexString `json:"logNo"`
		Title      flexString `json:"title"`
		AddDate    flexString `json:"addDate"`
		CategoryNo flexString `json:"categoryNo"`
	} `json:"postList"`
	TotalCount flexString `json:"totalCount"`
}

// ParseList reads a PostTitleListAsync response. The body is JSON except that it escapes single
// quotes as \' , which JSON does not allow, so those become plain quotes first. Titles come
// URL-encoded.
func ParseList(body []byte) (ListPage, error) {
	body = bytes.ReplaceAll(body, []byte(`\'`), []byte(`'`))
	var raw listJSON
	if err := json.Unmarshal(body, &raw); err != nil {
		return ListPage{}, fmt.Errorf("list json: %w", err)
	}
	page := ListPage{Items: make([]ListItem, 0, len(raw.PostList))}
	page.TotalCount, _ = strconv.Atoi(strings.TrimSpace(string(raw.TotalCount)))
	for _, p := range raw.PostList {
		logNo := strings.TrimSpace(string(p.LogNo))
		if logNo == "" {
			continue
		}
		title, err := url.QueryUnescape(string(p.Title))
		if err != nil {
			title = string(p.Title)
		}
		page.Items = append(page.Items, ListItem{
			LogNo:      logNo,
			Title:      clean(title),
			AddDate:    strings.TrimSpace(string(p.AddDate)),
			CategoryNo: strings.TrimSpace(string(p.CategoryNo)),
		})
	}
	return page, nil
}

var (
	absoluteDate = regexp.MustCompile(`(\d{4})\.\s*(\d{1,2})\.\s*(\d{1,2})\.?(?:\s*(\d{1,2}):(\d{2}))?`)
	relativeDate = regexp.MustCompile(`(\d+)\s*(분|시간)\s*전`)
)

// ParseDate reads the dates Naver shows: "2024. 3. 15. 12:30", "2024. 3. 15.", or for recent
// posts "3시간 전" and "방금 전", relative to now. Anything else is nil.
func ParseDate(s string, now time.Time) *time.Time {
	if m := absoluteDate.FindStringSubmatch(s); m != nil {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		h, mi := 0, 0
		if m[4] != "" {
			h, _ = strconv.Atoi(m[4])
			mi, _ = strconv.Atoi(m[5])
		}
		t := time.Date(y, time.Month(mo), d, h, mi, 0, 0, post.KST)
		return &t
	}
	if m := relativeDate.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		unit := time.Minute
		if m[2] == "시간" {
			unit = time.Hour
		}
		t := now.Add(-time.Duration(n) * unit).In(post.KST).Truncate(time.Minute)
		return &t
	}
	if strings.Contains(s, "방금") {
		t := now.In(post.KST).Truncate(time.Minute)
		return &t
	}
	return nil
}

// Parsed is what one PostView page gives.
type Parsed struct {
	Title       string
	PublishDate string
	Editor      string
	Blocks      []post.Block
}

// ParsePost reads a PostView page. ok is false when the page has no body: the post is private
// or for neighbors only, and the collector skips it.
func ParsePost(html []byte) (Parsed, bool, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(html))
	if err != nil {
		return Parsed{}, false, fmt.Errorf("post html: %w", err)
	}
	doc.Find("script, style").Remove()
	out := Parsed{
		Title:       clean(doc.Find(".se-title-text").First().Text()),
		PublishDate: clean(doc.Find(".se_publishDate").First().Text()),
	}
	if main := doc.Find(".se-main-container").First(); main.Length() > 0 {
		out.Editor = post.EditorSmartEditorOne
		main.Children().Filter(".se-component").Each(func(_ int, c *goquery.Selection) {
			if b, ok := parseComponent(c); ok {
				out.Blocks = append(out.Blocks, b)
			}
		})
		return out, true, nil
	}
	if area := doc.Find("#postViewArea").First(); area.Length() > 0 {
		out.Editor = post.EditorLegacy
		out.Blocks = []post.Block{{Type: post.BlockLegacy, Text: legacyText(area), ImageCount: area.Find("img").Length()}}
		if out.Title == "" {
			out.Title = clean(doc.Find(".pcol1 .htitle, .itemSubjectBoldfont").First().Text())
		}
		return out, true, nil
	}
	return Parsed{}, false, nil
}

func parseComponent(c *goquery.Selection) (post.Block, bool) {
	switch {
	case c.HasClass("se-documentTitle"):
		return post.Block{}, false
	case c.HasClass("se-text"):
		return post.Block{Type: post.BlockText, Paragraphs: paragraphs(c.Find(".se-text-paragraph"))}, true
	case c.HasClass("se-imageGroup"):
		return post.Block{Type: post.BlockImageGroup, Srcs: imageSrcs(c), Layout: layout(c), Caption: caption(c)}, true
	case c.HasClass("se-imageStrip"):
		return post.Block{Type: post.BlockImageStrip, Srcs: imageSrcs(c), Layout: layout(c), Caption: caption(c)}, true
	case c.HasClass("se-image"):
		return post.Block{Type: post.BlockImage, Src: imageSrc(c.Find("img").First()), Caption: caption(c)}, true
	case c.HasClass("se-quotation"):
		return post.Block{Type: post.BlockQuotation, Text: joinParagraphs(c.Find(".se-quote .se-text-paragraph, .se-quote").First()),
			Caption: clean(c.Find(".se-cite").Text()), Layout: layout(c)}, true
	case c.HasClass("se-sectionTitle"):
		return post.Block{Type: post.BlockHeading, Text: clean(c.Text())}, true
	case c.HasClass("se-horizontalLine"):
		return post.Block{Type: post.BlockDivider, Layout: layout(c)}, true
	case c.HasClass("se-placesMap"), c.HasClass("se-map"):
		return post.Block{Type: post.BlockPlace, Title: clean(c.Find(".se-map-title").First().Text()),
			Text: clean(c.Find(".se-map-address").First().Text())}, true
	case c.HasClass("se-sticker"):
		return post.Block{Type: post.BlockSticker, Src: imageSrc(c.Find("img").First())}, true
	case c.HasClass("se-oglink"):
		href, _ := c.Find("a[href]").First().Attr("href")
		return post.Block{Type: post.BlockLink, URL: href, Title: clean(c.Find(".se-oglink-title").First().Text()),
			Text: clean(c.Find(".se-oglink-summary").First().Text())}, true
	case c.HasClass("se-video"), c.HasClass("se-oembed"):
		src, _ := c.Find("iframe[src]").First().Attr("src")
		return post.Block{Type: post.BlockVideo, Src: src, Title: truncate(clean(c.Text()), 300)}, true
	}
	class, _ := c.Attr("class")
	return post.Block{Type: post.BlockOther, Class: strings.Join(strings.Fields(class), " "), Text: truncate(clean(c.Text()), 300)}, true
}

func paragraphs(ps *goquery.Selection) []post.Paragraph {
	out := make([]post.Paragraph, 0, ps.Length())
	ps.Each(func(_ int, p *goquery.Selection) {
		out = append(out, paragraph(p))
	})
	return out
}

func paragraph(p *goquery.Selection) post.Paragraph {
	par := post.Paragraph{Text: clean(p.Text())}
	for _, cls := range classes(p) {
		if a, ok := strings.CutPrefix(cls, "se-text-paragraph-align-"); ok {
			par.Align = a
		}
	}
	seen := map[string]bool{}
	all := p.Find("*").AddSelection(p)
	all.Each(func(_ int, e *goquery.Selection) {
		for _, cls := range classes(e) {
			if fs, ok := strings.CutPrefix(cls, "se-fs-"); ok && !seen[fs] {
				seen[fs] = true
				par.FontSizes = append(par.FontSizes, fs)
			}
			if strings.HasPrefix(cls, "se-highlight") {
				par.Highlight = true
			}
		}
		style, _ := e.Attr("style")
		for _, decl := range strings.Split(style, ";") {
			k, v, ok := strings.Cut(decl, ":")
			if !ok || strings.TrimSpace(v) == "" {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "color":
				par.Colored = true
			case "background-color", "background":
				par.Highlight = true
			case "font-weight":
				if w := strings.ToLower(strings.TrimSpace(v)); w == "bold" || w == "700" || w == "800" || w == "900" {
					if t := clean(e.Text()); t != "" {
						par.Bold = append(par.Bold, t)
					}
				}
			}
		}
	})
	p.Find("b, strong").Each(func(_ int, e *goquery.Selection) {
		if t := clean(e.Text()); t != "" {
			par.Bold = append(par.Bold, t)
		}
	})
	return par
}

func joinParagraphs(s *goquery.Selection) string {
	ps := s.Find(".se-text-paragraph")
	if ps.Length() == 0 {
		return clean(s.Text())
	}
	lines := make([]string, 0, ps.Length())
	ps.Each(func(_ int, p *goquery.Selection) {
		if t := clean(p.Text()); t != "" {
			lines = append(lines, t)
		}
	})
	return strings.Join(lines, "\n")
}

/* Lazy-loaded images keep the real address in data-lazy-src; src may be a placeholder. */
func imageSrc(img *goquery.Selection) string {
	if v, ok := img.Attr("data-lazy-src"); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	v, _ := img.Attr("src")
	return strings.TrimSpace(v)
}

func imageSrcs(c *goquery.Selection) []string {
	var out []string
	c.Find("img").Each(func(_ int, img *goquery.Selection) {
		if src := imageSrc(img); src != "" {
			out = append(out, src)
		}
	})
	return out
}

func caption(c *goquery.Selection) string {
	return clean(c.Find(".se-caption").First().Text())
}

/* The component's se-l-* class names its layout (default, fit, collage, ...). */
func layout(c *goquery.Selection) string {
	for _, cls := range classes(c) {
		if l, ok := strings.CutPrefix(cls, "se-l-"); ok {
			return l
		}
	}
	return ""
}

func classes(s *goquery.Selection) []string {
	v, _ := s.Attr("class")
	return strings.Fields(v)
}

/* The old editor keeps the body as loose HTML: line breaks become newlines, runs of blank lines one. */
func legacyText(area *goquery.Selection) string {
	area.Find("br").ReplaceWithHtml("\n")
	area.Find("p, div").Each(func(_ int, e *goquery.Selection) { e.AppendHtml("\n") })
	var lines []string
	blank := false
	for _, line := range strings.Split(area.Text(), "\n") {
		line = clean(line)
		if line == "" {
			if !blank && len(lines) > 0 {
				lines = append(lines, "")
			}
			blank = true
			continue
		}
		blank = false
		lines = append(lines, line)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

/* clean drops zero-width spaces, turns no-break spaces into spaces, and trims. */
func clean(s string) string {
	s = strings.ReplaceAll(s, "​", "")
	s = strings.ReplaceAll(s, " ", " ")
	return strings.TrimSpace(s)
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
