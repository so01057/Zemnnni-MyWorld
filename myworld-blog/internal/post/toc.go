package post

import (
	"strconv"
	"strings"
	"unicode"
)

// Heading is one ToC entry. The server builds the ToC so the viewer only renders it
// (zstack principle-thin-client). IDs follow github-slugger, which rehype-slug uses on the
// client, so the anchors line up.
type Heading struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	ID    string `json:"id"`
}

// TOC lists the ## and ### headings outside code fences.
func TOC(markdown string) []Heading {
	out := []Heading{}
	seen := map[string]int{}
	inFence := false
	for _, line := range strings.Split(markdown, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		level := 0
		switch {
		case strings.HasPrefix(line, "## "):
			level = 2
		case strings.HasPrefix(line, "### "):
			level = 3
		default:
			continue
		}
		text := strings.TrimSpace(strings.TrimRight(line[level+1:], "# "))
		text = stripInline(text)
		id := slug(text)
		if n, ok := seen[id]; ok {
			seen[id] = n + 1
			id = id + "-" + strconv.Itoa(n+1)
		} else {
			seen[id] = 0
		}
		out = append(out, Heading{Level: level, Text: text, ID: id})
	}
	return out
}

// stripInline drops the markdown marks a heading may carry (`code`, **bold**, *em*).
func stripInline(s string) string {
	return strings.NewReplacer("`", "", "**", "", "__", "").Replace(s)
}

// slug lowercases, keeps letters, digits, '-' and '_', and turns spaces into '-'.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return b.String()
}
