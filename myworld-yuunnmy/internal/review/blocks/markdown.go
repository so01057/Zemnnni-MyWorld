package blocks

import (
	"html"
	"regexp"
	"strings"
)

/* Sentinels that stand for <b> and </b> while the text is plain, swapped in after escaping. */
const (
	boldOpen  = "\uE000"
	boldClose = "\uE001"
)

var (
	tagToken   = regexp.MustCompile(`<[^>]*>`)
	lineMark   = regexp.MustCompile(`^\s*(?:[*\-•]|#{1,6})\s+`)
	boldStars  = regexp.MustCompile(`\*\*([^*\n]+?)\*\*`)
	boldUnders = regexp.MustCompile(`__([^_\n]+?)__`)
	strayHash  = regexp.MustCompile(`#+([^\p{L}\p{N}#]|$)`)
)

/*
Unmark clears the markdown a model leaves in a text block's sanitized HTML: **글** and __글__
become <b>글</b>, a list or heading mark at the start of a line ("* ", "- ", "• ", "# ") goes, and
so does every other *, every backtick and a # that does not start a word (a hashtag stays). A line
starts the text, a <p> or a <br>, or a newline inside the text. It reports whether anything changed.
*/
func Unmark(s string) (string, bool) {
	var b strings.Builder
	lineStart, changed := true, false
	text := func(seg string) {
		if seg == "" {
			return
		}
		raw := html.UnescapeString(seg)
		out := unmarkText(raw, lineStart)
		if strings.TrimSpace(raw) != "" {
			lineStart = false
		}
		if out == raw {
			b.WriteString(seg)
			return
		}
		changed = true
		esc := html.EscapeString(out)
		esc = strings.ReplaceAll(strings.ReplaceAll(esc, boldOpen, "<b>"), boldClose, "</b>")
		b.WriteString(esc)
	}
	last := 0
	for _, at := range tagToken.FindAllStringIndex(s, -1) {
		text(s[last:at[0]])
		tag := strings.ToLower(s[at[0]:at[1]])
		b.WriteString(s[at[0]:at[1]])
		if strings.HasPrefix(tag, "<p") || strings.HasPrefix(tag, "<br") || tag == "</p>" {
			lineStart = true
		}
		last = at[1]
	}
	text(s[last:])
	return b.String(), changed
}

/* unmarkLine is Unmark for a quote or heading: plain text, so bold marks only go. */
func unmarkLine(s string) (string, bool) {
	out := unmarkText(s, true)
	if out == s {
		return s, false
	}
	return oneLine(strings.ReplaceAll(strings.ReplaceAll(out, boldOpen, ""), boldClose, "")), true
}

func unmarkText(t string, lineStart bool) string {
	lines := strings.Split(t, "\n")
	for i, l := range lines {
		if i > 0 || lineStart {
			l = lineMark.ReplaceAllString(l, "")
		}
		l = boldStars.ReplaceAllString(l, boldOpen+"${1}"+boldClose)
		l = boldUnders.ReplaceAllString(l, boldOpen+"${1}"+boldClose)
		l = strings.ReplaceAll(l, "*", "")
		l = strings.ReplaceAll(l, "`", "")
		l = strayHash.ReplaceAllString(l, "${1}")
		lines[i] = l
	}
	return strings.Join(lines, "\n")
}
