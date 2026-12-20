package blocks

import "strings"

/* How much bold a draft keeps: one bold run in a text block, five in the whole draft. */
const (
	MaxBoldPerBlock = 1
	MaxBoldPerDraft = 5
)

/*
capBold keeps the first room bold runs (<b> or <strong>) of a text block's sanitized HTML and unwraps
the rest: the marks go, the words stay. A bold run inside a kept one goes as well, since it shows
nothing new. It returns the HTML and how many runs it kept.
*/
func capBold(s string, room int) (string, int) {
	var b strings.Builder
	var open []bool
	kept, inside := 0, 0
	last := 0
	for _, at := range tagToken.FindAllStringIndex(s, -1) {
		b.WriteString(s[last:at[0]])
		last = at[1]
		tag := s[at[0]:at[1]]
		name, closing := tagName(tag)
		if name != "b" && name != "strong" {
			b.WriteString(tag)
			continue
		}
		if !closing {
			keep := inside == 0 && kept < room
			if keep {
				kept++
				inside++
				b.WriteString(tag)
			}
			open = append(open, keep)
			continue
		}
		if len(open) == 0 {
			continue
		}
		keep := open[len(open)-1]
		open = open[:len(open)-1]
		if keep {
			inside--
			b.WriteString(tag)
		}
	}
	b.WriteString(s[last:])
	return b.String(), kept
}

/* tagName is a tag's lower-case name and whether it closes, "<b>" → b, "</strong>" → strong, closing. */
func tagName(tag string) (string, bool) {
	t := strings.TrimSuffix(strings.TrimPrefix(tag, "<"), ">")
	closing := strings.HasPrefix(t, "/")
	t = strings.TrimPrefix(t, "/")
	if i := strings.IndexAny(t, " \t\n/"); i >= 0 {
		t = t[:i]
	}
	return strings.ToLower(t), closing
}
