package blocks

import (
	"regexp"
	"sort"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

/*
Allowed is the one list of HTML a text block may carry: tag → the CSS properties its style may
hold (nil: no attribute at all). It is the candidate set of the design document (bold, centered,
colored, line break) until the paste test in the real editor settles it. Change it here only: the
sanitizer, the writer's prompt and the editor's checklist all read it.
*/
var Allowed = map[string][]string{
	"p":      {"text-align"},
	"b":      nil,
	"strong": nil,
	"br":     nil,
	"span":   {"color"},
}

// AllowedText describes Allowed for the prompts, e.g. "<b>, <br>, <p style="text-align:...">".
func AllowedText() string {
	tags := make([]string, 0, len(Allowed))
	for t := range Allowed {
		tags = append(tags, t)
	}
	sort.Strings(tags)
	parts := make([]string, 0, len(tags))
	for _, t := range tags {
		if props := Allowed[t]; len(props) > 0 {
			parts = append(parts, "<"+t+` style="`+strings.Join(props, ":…; ")+`:…">`)
			continue
		}
		parts = append(parts, "<"+t+">")
	}
	return strings.Join(parts, ", ")
}

/* Values a style property may take. Anything else is dropped with the property. */
var (
	alignValue = regexp.MustCompile(`^(left|center|right|justify)$`)
	colorValue = regexp.MustCompile(`^(#[0-9a-fA-F]{3}|#[0-9a-fA-F]{6}|rgb\(\s*\d{1,3}\s*,\s*\d{1,3}\s*,\s*\d{1,3}\s*\))$`)
)

func validStyle(prop, value string) bool {
	switch prop {
	case "text-align":
		return alignValue.MatchString(value)
	case "color":
		return colorValue.MatchString(value)
	}
	return false
}

/* dropWithContent are elements whose content is never text for the reader. */
var dropWithContent = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Iframe: true, atom.Object: true, atom.Embed: true,
	atom.Noscript: true, atom.Template: true, atom.Svg: true, atom.Math: true, atom.Head: true, atom.Title: true,
}

/*
Sanitize keeps only Allowed HTML. A tag that is not allowed is unwrapped (its text stays), except
script-like elements, which go with their content. Attributes other than an allowed style
property go, and so do style values that are not a plain alignment or color. Comments go. Text is
escaped again on output. removed names what was taken out, sorted, for the editor report.
*/
func Sanitize(in string) (string, []string) {
	nodes, err := html.ParseFragment(strings.NewReader(in), &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body})
	removed := map[string]bool{}
	if err != nil {
		removed["읽을 수 없는 HTML"] = true
		return html.EscapeString(in), keys(removed)
	}
	var b strings.Builder
	for _, n := range nodes {
		write(&b, n, removed)
	}
	return b.String(), keys(removed)
}

func write(b *strings.Builder, n *html.Node, removed map[string]bool) {
	switch n.Type {
	case html.TextNode:
		b.WriteString(html.EscapeString(n.Data))
		return
	case html.CommentNode:
		removed["주석"] = true
		return
	case html.ElementNode:
	default:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			write(b, c, removed)
		}
		return
	}
	tag := strings.ToLower(n.Data)
	props, ok := Allowed[tag]
	if !ok || n.Namespace != "" {
		removed["<"+tag+">"] = true
		if dropWithContent[n.DataAtom] {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			write(b, c, removed)
		}
		return
	}
	b.WriteString("<" + tag)
	for _, a := range n.Attr {
		if a.Key != "style" || len(props) == 0 {
			removed[tag+" "+a.Key] = true
			continue
		}
		style := cleanStyle(a.Val, props, removed)
		if style != "" {
			b.WriteString(` style="` + html.EscapeString(style) + `"`)
		}
	}
	b.WriteString(">")
	if tag == "br" {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		write(b, c, removed)
	}
	b.WriteString("</" + tag + ">")
}

func cleanStyle(v string, props []string, removed map[string]bool) string {
	var kept []string
	for _, decl := range strings.Split(v, ";") {
		name, value, ok := strings.Cut(decl, ":")
		name, value = strings.ToLower(strings.TrimSpace(name)), strings.TrimSpace(value)
		if !ok || name == "" {
			continue
		}
		allowed := false
		for _, p := range props {
			if p == name {
				allowed = true
			}
		}
		if !allowed || !validStyle(name, strings.ToLower(value)) {
			removed["style "+name] = true
			continue
		}
		kept = append(kept, name+":"+strings.ToLower(value))
	}
	return strings.Join(kept, ";")
}

// PlainText is the text a block shows, without tags, spaces folded.
func PlainText(s string) string {
	nodes, err := html.ParseFragment(strings.NewReader(s), &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return oneLine(s)
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		if n.Type == html.ElementNode && n.DataAtom == atom.Br {
			b.WriteString(" ")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	return oneLine(b.String())
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
