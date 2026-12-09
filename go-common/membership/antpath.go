package membership

import (
	"path"
	"strings"
)

// MatchPath reports whether p matches an Ant-style pattern, the syntax the access policy rows
// were written for (Spring AntPathMatcher): "**" matches zero or more path segments, "*" any
// characters inside one segment, "?" one character, and "{name}" one whole segment.
func MatchPath(pattern, p string) bool {
	return matchSegments(split(pattern), split(p))
}

func split(s string) []string {
	parts := strings.Split(s, "/")
	out := parts[:0]
	for _, x := range parts {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

func matchSegments(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			rest := pat[1:]
			for i := 0; i <= len(segs); i++ {
				if matchSegments(rest, segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 || !matchSegment(pat[0], segs[0]) {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}

func matchSegment(pat, seg string) bool {
	if strings.HasPrefix(pat, "{") && strings.HasSuffix(pat, "}") {
		return true
	}
	ok, err := path.Match(pat, seg)
	return err == nil && ok
}
