package draftimport

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/postadmin"
)

// This file is the Go side of e2e/blog-draft.mjs: ExtractDraft, ParsePost and ToForm give the
// same results as extractDraft, parsePost and toForm there, and Validate the same as validate in
// apps/myworld-blog-ui-web/src/admin/postEditor.js. Both sides run the examples in
// testdata/drafts.json, so a change on one side that the other misses fails a test.

// Marker is the first line of a PR comment that carries a blog draft.
const Marker = "<!-- myworld-blog-draft -->"

// jsSpace is what JavaScript's trim and \s treat as white space.
func jsSpace(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' || unicode.Is(unicode.Zs, r) }

func jsTrim(s string) string { return strings.TrimFunc(s, jsSpace) }

// HasMarker reports whether the comment starts with Marker, after leading white space.
func HasMarker(comment string) bool {
	return strings.HasPrefix(strings.TrimLeftFunc(comment, jsSpace), Marker)
}

var openFence = regexp.MustCompile("(?m)^(`{3,}|~{3,})markdown[ \\t]*$")

// ExtractDraft returns the markdown block under Marker, or "" and false when the comment has
// none. It reads to the last closing fence line so the body may hold fences of its own.
func ExtractDraft(comment string) (string, bool) {
	src := strings.ReplaceAll(comment, "\r\n", "\n")
	if !HasMarker(src) {
		return "", false
	}
	loc := openFence.FindStringSubmatchIndex(src)
	if loc == nil {
		return "", false
	}
	fence := src[loc[2]:loc[3]]
	start := loc[1] + 1
	if start > len(src) {
		start = len(src)
	}
	lines := strings.Split(src[start:], "\n")
	end := -1
	for i, l := range lines {
		if jsTrim(l) == fence {
			end = i
		}
	}
	if end < 0 {
		return "", false
	}
	return strings.Join(lines[:end], "\n") + "\n", true
}

// Meta is the frontmatter: each value is a string or a []string. Keys keeps their order.
type Meta struct {
	Keys   []string
	Values map[string]any
}

func (m *Meta) set(key string, v any) {
	if _, ok := m.Values[key]; !ok {
		m.Keys = append(m.Keys, key)
	}
	m.Values[key] = v
}

// Post is a draft split into frontmatter and body.
type Post struct {
	Meta Meta
	Body string
}

var (
	frontmatter = regexp.MustCompile(`(?s)^---\n(.*?)\n---\n?(.*)$`)
	listItem    = regexp.MustCompile(`^\s+-\s*(.*)$`)
	bareItem    = regexp.MustCompile(`^-\s*(.*)$`)
	keyValue    = regexp.MustCompile(`^([A-Za-z][\w-]*):\s*(.*)$`)
	inlineList  = regexp.MustCompile(`^\[.*\]$`)
	leadingNL   = regexp.MustCompile(`^\n+`)
)

// ParsePost splits a draft into frontmatter and body. It reads only the YAML a post uses:
// strings, numbers, [a, b] lists and "- a" lists.
func ParsePost(text string) (Post, error) {
	src := strings.ReplaceAll(strings.TrimPrefix(text, "\uFEFF"), "\r\n", "\n")
	m := frontmatter.FindStringSubmatch(src)
	if m == nil {
		return Post{}, errors.New("글 맨 위에 --- 로 감싼 frontmatter가 없다.")
	}
	meta := Meta{Values: map[string]any{}}
	listKey := ""
	for _, raw := range strings.Split(m[1], "\n") {
		line := strings.TrimRightFunc(stripComment(raw), jsSpace)
		if jsTrim(line) == "" {
			continue
		}
		item := listItem.FindStringSubmatch(line)
		if item == nil && listKey != "" {
			item = bareItem.FindStringSubmatch(line)
		}
		if item != nil && listKey != "" {
			v, err := unquote(item[1])
			if err != nil {
				return Post{}, err
			}
			meta.Values[listKey] = append(meta.Values[listKey].([]string), v)
			continue
		}
		kv := keyValue.FindStringSubmatch(line)
		if kv == nil {
			return Post{}, fmt.Errorf("frontmatter 줄을 읽지 못했다: %s", jsTrim(line))
		}
		key, value := kv[1], kv[2]
		listKey = ""
		switch {
		case value == "":
			meta.set(key, []string{})
			listKey = key
		case inlineList.MatchString(jsTrim(value)):
			v := jsTrim(value)
			items, err := splitList(v[1 : len(v)-1])
			if err != nil {
				return Post{}, err
			}
			meta.set(key, items)
		default:
			v, err := unquote(value)
			if err != nil {
				return Post{}, err
			}
			meta.set(key, v)
		}
	}
	return Post{Meta: meta, Body: leadingNL.ReplaceAllString(m[2], "")}, nil
}

func unquote(v string) (string, error) {
	s := jsTrim(v)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		if s[0] == '"' {
			var out string
			if err := json.Unmarshal([]byte(s), &out); err != nil {
				return "", fmt.Errorf("frontmatter 따옴표 값을 읽지 못했다: %s", s)
			}
			return out, nil
		}
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'"), nil
	}
	return s, nil
}

// stripComment drops a # comment outside quotes. A # counts only at the start or after space.
func stripComment(line string) string {
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#':
			if i == 0 {
				return ""
			}
			if r, _ := utf8.DecodeLastRuneInString(line[:i]); jsSpace(r) {
				return line[:i]
			}
		}
	}
	return line
}

func splitList(inner string) ([]string, error) {
	var raw []string
	var cur strings.Builder
	quote := rune(0)
	for _, c := range inner {
		switch {
		case quote != 0:
			cur.WriteRune(c)
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
			cur.WriteRune(c)
		case c == ',':
			raw = append(raw, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(c)
		}
	}
	raw = append(raw, cur.String())
	items := []string{}
	for _, r := range raw {
		v, err := unquote(r)
		if err != nil {
			return nil, err
		}
		if v != "" {
			items = append(items, v)
		}
	}
	return items, nil
}

// Form is the editor's input fields, all strings, like toForm's form.
type Form struct {
	Title        string `json:"title"`
	Slug         string `json:"slug"`
	Summary      string `json:"summary"`
	CategoryCode string `json:"categoryCode"`
	SeriesCode   string `json:"seriesCode"`
	SeriesOrder  string `json:"seriesOrder"`
	PRNumber     string `json:"prNumber"`
	Tags         string `json:"tags"`
	Body         string `json:"body"`
}

var known = map[string]bool{"title": true, "slug": true, "summary": true, "category": true, "series": true,
	"seriesOrder": true, "tags": true, "pr": true}

var ignored = map[string]string{"date": "발행일은 주인이 발행할 때 정한다"}

// ToForm turns the frontmatter into editor fields. Fields that block saving come back in
// errors (Validate), fields it drops in warnings.
func ToForm(p Post) (Form, map[string]string, []string) {
	warnings := []string{}
	for _, key := range p.Meta.Keys {
		if why, ok := ignored[key]; ok {
			warnings = append(warnings, fmt.Sprintf("%s는 쓰지 않는다(%s).", key, why))
		} else if !known[key] {
			warnings = append(warnings, fmt.Sprintf("%s는 모르는 칸이라 버린다.", key))
		}
	}
	text := func(key string) string {
		switch v := p.Meta.Values[key].(type) {
		case []string:
			return jsTrim(strings.Join(v, ", "))
		case string:
			return jsTrim(v)
		}
		return ""
	}
	var tags []string
	if list, ok := p.Meta.Values["tags"].([]string); ok {
		tags = list
	} else {
		tags = strings.Split(text("tags"), ",")
	}
	kept := []string{}
	for _, t := range tags {
		if t = jsTrim(t); t != "" {
			kept = append(kept, t)
		}
	}
	seriesOrder := ""
	switch v := p.Meta.Values["series"].(type) {
	case []string:
		seriesOrder = text("seriesOrder")
	case string:
		if v != "" {
			seriesOrder = text("seriesOrder")
		}
	}
	f := Form{
		Title:        text("title"),
		Slug:         text("slug"),
		Summary:      text("summary"),
		CategoryCode: text("category"),
		SeriesCode:   text("series"),
		SeriesOrder:  seriesOrder,
		PRNumber:     strings.TrimPrefix(text("pr"), "#"),
		Tags:         strings.Join(kept, ", "),
		Body:         p.Body,
	}
	return f, Validate(f), warnings
}

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	digits      = regexp.MustCompile(`^\d+$`)
)

func isWhole(v string) bool { v = jsTrim(v); return v == "" || digits.MatchString(v) }

func toNumber(v string) int {
	n, err := strconv.Atoi(jsTrim(v))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func splitTags(text string) []string {
	out := []string{}
	for _, t := range strings.Split(text, ",") {
		if t = jsTrim(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// Validate is the editor's check before saving. The server checks again in CreatePost.
func Validate(f Form) map[string]string {
	errs := map[string]string{}
	title, slug := jsTrim(f.Title), jsTrim(f.Slug)
	if title == "" || utf8.RuneCountInString(title) > 200 {
		errs["title"] = "제목은 1~200자로 써 주세요."
	}
	if !slugPattern.MatchString(slug) || len(slug) > 120 {
		errs["slug"] = "주소는 영문 소문자, 숫자, 하이픈으로 120자 안에서 써 주세요."
	}
	if f.CategoryCode == "" {
		errs["categoryCode"] = "카테고리를 골라 주세요."
	}
	if jsTrim(f.Body) == "" {
		errs["body"] = "본문을 써 주세요."
	}
	if !isWhole(f.PRNumber) {
		errs["prNumber"] = "PR 번호는 0 이상의 숫자로 써 주세요."
	}
	if f.SeriesCode != "" && (!isWhole(f.SeriesOrder) || toNumber(f.SeriesOrder) == 0) {
		errs["seriesOrder"] = "시리즈에 넣으려면 순서를 1 이상으로 정해 주세요."
	}
	tags := splitTags(f.Tags)
	if len(tags) > 10 {
		errs["tags"] = "태그는 10개까지 붙일 수 있습니다."
	} else {
		for _, t := range tags {
			if utf8.RuneCountInString(t) > 60 {
				errs["tags"] = "태그는 60자 안에서 써 주세요."
				break
			}
		}
	}
	return errs
}

// ToInput is toInput in postEditor.js: the body CreatePost takes. A draft without pr gets the
// number of the PR it came from.
func ToInput(f Form, prNumber int) postadmin.PostInput {
	series := jsTrim(f.SeriesCode)
	in := postadmin.PostInput{
		Slug:         jsTrim(f.Slug),
		Title:        jsTrim(f.Title),
		Summary:      jsTrim(f.Summary),
		Body:         f.Body,
		CategoryCode: f.CategoryCode,
		SeriesCode:   series,
		PRNumber:     toNumber(f.PRNumber),
		Tags:         splitTags(f.Tags),
	}
	if series != "" {
		in.SeriesOrder = toNumber(f.SeriesOrder)
	}
	if in.PRNumber == 0 {
		in.PRNumber = prNumber
	}
	return in
}
