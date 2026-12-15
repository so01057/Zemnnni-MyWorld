// Package content turns a post body into the two outputs the design asks for: the source
// markdown (with directives, for the viewer) and plain markdown (directives unwrapped, for LLMs
// and the .md download). The posts live in bl_post; the admin API (postadmin) writes them.
package content

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Post is one markdown file with frontmatter, parsed by Parse.
type Post struct {
	Title          string
	Slug           string
	PublishDate    time.Time
	Category       string
	Tags           []string
	Series         string
	SeriesOrder    int
	Summary        string
	PRNumber       int
	BodySource     string // markdown with directives, frontmatter removed
	BodyPlain      string // plain markdown for LLMs
	BodyHash       string // sha256 of the whole file, to skip unchanged posts
	ReadingMinutes int
}

type frontmatter struct {
	Title       string   `yaml:"title"`
	Slug        string   `yaml:"slug"`
	Date        string   `yaml:"date"`
	Category    string   `yaml:"category"`
	Tags        []string `yaml:"tags"`
	Series      string   `yaml:"series"`
	SeriesOrder int      `yaml:"seriesOrder"`
	Summary     string   `yaml:"summary"`
	PR          int      `yaml:"pr"`
}

// Parse splits frontmatter from the body and builds both outputs.
func Parse(raw []byte) (Post, error) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return Post{}, errors.New("missing frontmatter")
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return Post{}, errors.New("frontmatter is not closed")
	}
	var fm frontmatter
	if err := yaml.Unmarshal([]byte(text[4:4+end]), &fm); err != nil {
		return Post{}, fmt.Errorf("frontmatter: %w", err)
	}
	if fm.Title == "" || fm.Slug == "" || fm.Date == "" || fm.Category == "" {
		return Post{}, errors.New("frontmatter needs title, slug, date, category")
	}
	date, err := time.Parse(time.DateOnly, fm.Date)
	if err != nil {
		return Post{}, fmt.Errorf("date: %w", err)
	}
	body := strings.TrimLeft(text[4+end+5:], "\n")
	sum := sha256.Sum256(raw)
	return Post{
		Title:          fm.Title,
		Slug:           fm.Slug,
		PublishDate:    date,
		Category:       fm.Category,
		Tags:           NormalizeTags(fm.Tags),
		Series:         fm.Series,
		SeriesOrder:    fm.SeriesOrder,
		Summary:        fm.Summary,
		PRNumber:       fm.PR,
		BodySource:     body,
		BodyPlain:      Plain(body),
		BodyHash:       hex.EncodeToString(sum[:]),
		ReadingMinutes: ReadingMinutes(body),
	}, nil
}

// NormalizeTags lowercases and trims tags, drops empty ones and keeps the first of duplicates.
func NormalizeTags(tags []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// ReadingMinutes assumes about 500 Korean characters a minute and never returns 0.
func ReadingMinutes(body string) int {
	n := utf8.RuneCountInString(body) / 500
	if n < 1 {
		return 1
	}
	return n
}

var (
	blockOpen   = regexp.MustCompile(`^(:{3,})([a-z-]+)(?:\{([^}]*)\})?\s*$`)
	blockClose  = regexp.MustCompile(`^:{3,}\s*$`)
	attr        = regexp.MustCompile(`([a-zA-Z]+)=(?:"([^"]*)"|'([^']*)'|([^\s"']+))`)
	inlineBadge = regexp.MustCompile(`:badge\[([^\]]*)\](?:\{[^}]*\})?`)
	fence       = regexp.MustCompile("^\\s*(```|~~~)")
)

var calloutLabels = map[string]string{
	"note":       "참고",
	"tip":        "팁",
	"warn":       "주의",
	"danger":     "위험",
	"java-vs-go": "Java와 비교",
}

// Plain unwraps the directive components into ordinary markdown, line by line:
//
//	:::callout{type=warn}  → "> **주의:** first line" and "> " before the rest
//	:::tab{label="Java"}   → "#### Java"
//	::::tabs, :::compare, :::steps and closing ::: lines → removed (their content stays)
//	:badge[Go 1.25]{...}   → **Go 1.25**
//
// Fenced code blocks pass through untouched, so ```mermaid stays readable as text.
func Plain(source string) string {
	var out bytes.Buffer
	type frame struct {
		name  string
		first bool
	}
	var stack []frame
	inFence := false
	inCallout := func() bool {
		for _, f := range stack {
			if f.name == "callout" {
				return true
			}
		}
		return false
	}
	for _, line := range strings.Split(source, "\n") {
		if fence.MatchString(line) {
			inFence = !inFence
		}
		if !inFence {
			if m := blockOpen.FindStringSubmatch(line); m != nil {
				attrs := parseAttrs(m[3])
				switch m[2] {
				case "callout":
					label := calloutLabels[attrs["type"]]
					if label == "" {
						label = "참고"
					}
					out.WriteString("> **" + label + ":**")
					stack = append(stack, frame{name: "callout", first: true})
				case "tab":
					out.WriteString("#### " + attrs["label"] + "\n")
					stack = append(stack, frame{name: "tab"})
				default:
					stack = append(stack, frame{name: m[2]})
				}
				continue
			}
			if blockClose.MatchString(line) && len(stack) > 0 {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if top.name == "callout" {
					out.WriteString("\n")
				}
				continue
			}
			line = inlineBadge.ReplaceAllString(line, "**$1**")
		}
		if inCallout() {
			top := &stack[len(stack)-1]
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].name == "callout" {
					top = &stack[i]
					break
				}
			}
			if top.first {
				out.WriteString(" " + line + "\n")
				top.first = false
			} else if strings.TrimSpace(line) == "" {
				out.WriteString(">\n")
			} else {
				out.WriteString("> " + line + "\n")
			}
			continue
		}
		out.WriteString(line + "\n")
	}
	return strings.TrimRight(collapseBlankLines(out.String()), "\n") + "\n"
}

func parseAttrs(s string) map[string]string {
	attrs := map[string]string{}
	for _, m := range attr.FindAllStringSubmatch(s, -1) {
		attrs[m[1]] = m[2] + m[3] + m[4]
	}
	return attrs
}

var blankRun = regexp.MustCompile(`\n{3,}`)

func collapseBlankLines(s string) string { return blankRun.ReplaceAllString(s, "\n\n") }

// Atoi is strconv.Atoi that returns 0 on bad input, for optional numeric query params.
func Atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
