package blocks

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

/*
A sponsor code is the campaign's "blog traffic check" HTML a sponsor site gives for one review: a
link around a tracking image, sometimes with a line of text. It is kept on the review, so a later
change to the site's template (CheckSponsorTemplate) never touches a review's code. The server only filters and stores it: it never fetches the image, so its own
requests never count as the post's traffic.
*/

// MaxSponsorCode is the longest sponsor code, before and after filtering, in characters. The
// column's CHECK (00012) holds the same bound.
const MaxSponsorCode = 8000

// SponsorCodeFile is the sponsor code's export name: 00_ puts it before every photo in the zip.
const SponsorCodeFile = "00_협찬코드.html"

// SponsorCodeType is the content type of SponsorCodeFile.
const SponsorCodeType = "text/html; charset=utf-8"

/* codeText are the tags a sponsor code may keep for its line of text, without attributes. */
var codeText = map[string]bool{"br": true, "p": true, "div": true, "span": true, "b": true, "strong": true}

/* codeDropWithContent adds forms and media to dropWithContent: their content is never the code's text. */
var codeDropWithContent = map[atom.Atom]bool{
	atom.Form: true, atom.Button: true, atom.Select: true, atom.Textarea: true, atom.Input: true, atom.Link: true,
	atom.Meta: true, atom.Base: true, atom.Frame: true, atom.Frameset: true, atom.Applet: true, atom.Video: true,
	atom.Audio: true, atom.Source: true, atom.Track: true, atom.Canvas: true, atom.Picture: true, atom.Map: true,
}

/* codeSize is a width or height: up to four digits, or a percentage. */
var codeSize = regexp.MustCompile(`^[0-9]{1,4}%?$`)

/* maxAlt bounds an image's alt text. */
const maxAlt = 200

// CodeSummary is what a sponsor code holds, for people to read: the host of its first link (or
// of its first image when it has no link) and how many links and images it has.
type CodeSummary struct {
	LinkHost string `json:"linkHost"`
	Links    int    `json:"links"`
	Images   int    `json:"images"`
}

/*
CleanSponsorCode keeps only the HTML a sponsor code needs:
  - a with an http or https href; target and rel are the server's, _blank and noopener
    noreferrer. An a whose href is anything else is unwrapped (its content stays)
  - img with an http or https src, kept as given, query and all (it is the campaign's tracking
    address), and alt, width and height. An img with any other src (data:, javascript:, none) goes
  - br, p, div, span, b and strong for the line of text, with no attribute
  - everything else goes: style, on* and every other attribute; script, style, iframe, form and
    the like with their content; other tags are unwrapped; comments go

msg is why the code cannot be kept, empty when it can: too long, before or after filtering, or no
link and no image left (something that is not a sponsor code was pasted). removed names what was
taken out, sorted.
*/
func CleanSponsorCode(in string) (clean string, removed []string, msg string) {
	if utf8.RuneCountInString(in) > MaxSponsorCode {
		return "", nil, "협찬 코드는 8000자까지 넣을 수 있습니다."
	}
	nodes, err := html.ParseFragment(strings.NewReader(in), &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return "", nil, "협찬 코드를 HTML로 읽을 수 없습니다."
	}
	w := codeWriter{removed: map[string]bool{}}
	for _, n := range nodes {
		w.write(n)
	}
	clean = strings.TrimSpace(w.b.String())
	removed = keys(w.removed)
	switch {
	case w.links+w.images == 0:
		return "", removed, "협찬 사이트가 준 HTML 코드(http·https 링크나 이미지가 든 코드)를 붙여 주세요."
	case utf8.RuneCountInString(clean) > MaxSponsorCode:
		return "", removed, "거른 협찬 코드가 8000자를 넘습니다."
	}
	return clean, removed, ""
}

type codeWriter struct {
	b             strings.Builder
	removed       map[string]bool
	links, images int
}

func (w *codeWriter) write(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		w.b.WriteString(html.EscapeString(n.Data))
		return
	case html.CommentNode:
		w.removed["주석"] = true
		return
	case html.ElementNode:
	default:
		w.children(n)
		return
	}
	tag := strings.ToLower(n.Data)
	if n.Namespace != "" || dropWithContent[n.DataAtom] || codeDropWithContent[n.DataAtom] {
		w.removed["<"+tag+">"] = true
		return
	}
	switch {
	case tag == "a":
		w.link(n)
	case tag == "img":
		w.image(n)
	case codeText[tag]:
		for _, a := range n.Attr {
			w.removed[tag+" "+a.Key] = true
		}
		w.b.WriteString("<" + tag + ">")
		if tag == "br" {
			return
		}
		w.children(n)
		w.b.WriteString("</" + tag + ">")
	default:
		w.removed["<"+tag+">"] = true
		w.children(n)
	}
}

func (w *codeWriter) children(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.write(c)
	}
}

func (w *codeWriter) link(n *html.Node) {
	href := ""
	for _, a := range n.Attr {
		switch k := strings.ToLower(a.Key); {
		case k == "href" && webURL(a.Val):
			href = strings.TrimSpace(a.Val)
		case k == "href":
			w.removed["a href(http·https 아님)"] = true
		case k == "target" || k == "rel":
		default:
			w.removed["a "+k] = true
		}
	}
	if href == "" {
		w.removed["<a>"] = true
		w.children(n)
		return
	}
	w.links++
	w.b.WriteString(`<a href="` + html.EscapeString(href) + `" target="_blank" rel="noopener noreferrer">`)
	w.children(n)
	w.b.WriteString("</a>")
}

func (w *codeWriter) image(n *html.Node) {
	var src, alt, width, height string
	for _, a := range n.Attr {
		v := strings.TrimSpace(a.Val)
		switch k := strings.ToLower(a.Key); {
		case k == "src" && webURL(a.Val):
			src = v
		case k == "src":
			w.removed["img src(http·https 아님)"] = true
		case k == "alt":
			alt = oneLine(v)
			if utf8.RuneCountInString(alt) > maxAlt {
				alt = string([]rune(alt)[:maxAlt])
			}
		case (k == "width" || k == "height") && codeSize.MatchString(v):
			if k == "width" {
				width = v
			} else {
				height = v
			}
		default:
			w.removed["img "+k] = true
		}
	}
	if src == "" {
		w.removed["<img>"] = true
		return
	}
	w.images++
	w.b.WriteString(`<img src="` + html.EscapeString(src) + `"`)
	if alt != "" {
		w.b.WriteString(` alt="` + html.EscapeString(alt) + `"`)
	}
	if width != "" {
		w.b.WriteString(` width="` + width + `"`)
	}
	if height != "" {
		w.b.WriteString(` height="` + height + `"`)
	}
	w.b.WriteString(">")
}

/*
webURL reports whether v is an absolute http or https address with a host and nothing that
browsers strip before reading the scheme (spaces inside, control characters). The parser has
already decoded entities, so javascript&#58; arrives as javascript: and fails here.
*/
func webURL(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" || strings.IndexFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return false
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" {
		return false
	}
	s := strings.ToLower(u.Scheme)
	return s == "http" || s == "https"
}

/* SummarizeSponsorCode reads a cleaned sponsor code for the draft's sponsorBanner block. */
func SummarizeSponsorCode(code string) CodeSummary {
	var out CodeSummary
	nodes, err := html.ParseFragment(strings.NewReader(code), &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return out
	}
	imageHost := ""
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				switch {
				case n.DataAtom == atom.A && a.Key == "href":
					out.Links++
					if out.LinkHost == "" {
						out.LinkHost = host(a.Val)
					}
				case n.DataAtom == atom.Img && a.Key == "src":
					out.Images++
					if imageHost == "" {
						imageHost = host(a.Val)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	if out.LinkHost == "" {
		out.LinkHost = imageHost
	}
	return out
}

func host(v string) string {
	u, err := url.Parse(strings.TrimSpace(v))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// CodePlaceholder is where a sponsor template took the campaign's code value until T-139a. A
// template that still holds it would put a broken link in a review.
const CodePlaceholder = "{{code}}"

/*
CheckSponsorTemplate is why tmpl cannot be a sponsor template, empty when it can. A template is a
site's sponsor code HTML, the same for every campaign, so CleanSponsorCode keeps a link or an image
of it and it holds no CodePlaceholder, neither as given nor after filtering: braces written as
character references, or a comment inside the placeholder, only become one there.
*/
func CheckSponsorTemplate(tmpl string) string {
	const placeholderLeft = CodePlaceholder + " 없이 사이트에서 받은 HTML을 그대로 넣어 주세요."
	if strings.Contains(tmpl, CodePlaceholder) {
		return placeholderLeft
	}
	clean, _, msg := CleanSponsorCode(tmpl)
	if msg == "" && strings.Contains(clean, CodePlaceholder) {
		return placeholderLeft
	}
	return msg
}
