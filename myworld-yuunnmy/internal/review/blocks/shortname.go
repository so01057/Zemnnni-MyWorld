package blocks

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

/* minShortName is the fewest characters, spaces aside, a short name of a place has. */
const minShortName = 2

/* bracketed is a closed pair of brackets with no other bracket inside, and its words. */
var bracketed = regexp.MustCompile(`\([^()]*\)|（[^（）]*）`)

/*
shortNames are what a place is also called beside its whole name: the name without its brackets
and their words ("가상역 (고속철도)" is 가상역), and that without a last word naming a branch ("본점",
"무슨점"). A name of one word keeps it ("편의점"), an unclosed bracket stays, and a name shorter than
minShortName is none. Empty when the name has nothing to leave out.
*/
func shortNames(name string) []string {
	bare := name
	for next := bracketed.ReplaceAllString(bare, " "); next != bare; next = bracketed.ReplaceAllString(bare, " ") {
		bare = next
	}
	words := strings.Fields(bare)
	forms := []string{strings.Join(words, " ")}
	if n := len(words); n > 1 && strings.HasSuffix(words[n-1], "점") && utf8.RuneCountInString(words[n-1]) > 1 {
		forms = append(forms, strings.Join(words[:n-1], " "))
	}
	return slices.DeleteFunc(forms, func(s string) bool {
		return utf8.RuneCountInString(squash(s)) < minShortName || squash(s) == squash(name)
	})
}

/*
usableShortNames are the short names that tell each place apart, in the order of places: one that
is also the whole or a short name of another place is left to neither.
*/
func usableShortNames(places []Place) [][]string {
	all := make([][]string, len(places))
	for i, p := range places {
		all[i] = shortNames(p.Name)
	}
	out := make([][]string, len(places))
	for i := range places {
		for _, s := range all[i] {
			same := func(o string) bool { return squash(o) == squash(s) }
			shared := false
			for j, p := range places {
				shared = shared || (i != j && (same(p.Name) || slices.ContainsFunc(all[j], same)))
			}
			if !shared {
				out[i] = append(out[i], s)
			}
		}
	}
	return out
}
