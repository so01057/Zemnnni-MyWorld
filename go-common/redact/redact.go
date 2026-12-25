// Package redact hides one-time values in a request address before it is logged. The rule
// and its results match the Java side (GlobalExceptionHandler.redactPath in myworld-common).
package redact

import (
	"net/http"
	"regexp"
	"strings"
)

// Redacted replaces a path segment that holds a token-like value.
const Redacted = "{redacted}"

// tokenLike: 20 or more letters, digits, '-', '_' or percent-encoded bytes in a row.
var tokenLike = regexp.MustCompile(`(?:[A-Za-z0-9_-]|%[0-9A-Fa-f]{2}){20,}`)

// Path returns uri in the form that may be logged: the query string, the fragment and path
// parameters (after ';') are dropped, and a path segment holding a token-like value becomes
// {redacted} as a whole. Pass the address as the client sent it (still percent-encoded).
func Path(uri string) string {
	if end := strings.IndexAny(uri, "?#"); end >= 0 {
		uri = uri[:end]
	}
	segments := strings.Split(uri, "/")
	for i, segment := range segments {
		if params := strings.IndexByte(segment, ';'); params >= 0 {
			segment = segment[:params]
		}
		if tokenLike.MatchString(segment) {
			segment = Redacted
		}
		segments[i] = segment
	}
	return strings.Join(segments, "/")
}

// RequestPath is Path for a request. It reads the percent-encoded path, so an encoded '/',
// '?' or ';' inside a segment does not split or cut it.
func RequestPath(r *http.Request) string {
	if r == nil || r.URL == nil {
		return ""
	}
	return Path(r.URL.EscapedPath())
}
