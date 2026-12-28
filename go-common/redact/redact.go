// Package redact keeps values in a request address out of the log. Path hides one-time values;
// its rule and results match the Java side (GlobalExceptionHandler.redactPath in myworld-common).
// Route, which has no Java counterpart, logs the route instead of the address.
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

// unknownRouteSegments is how much of an address Route keeps without a route: /api/v1/<service>.
// The segment after it is a value on some routes (/api/v1/portfolios/{id}, /api/v1/codes/{groupCode}).
const unknownRouteSegments = 3

// Route returns the method and route pattern of a request, such as
// "GET /api/v1/invest/stocks/{code}", for a log line that must not hold the values in the address.
//
// The route is unknown when r.Pattern is empty or covers a whole subtree (ending in '*' or '/',
// as a mounted router leaves it until the inner router matches). Then it returns the start of
// RequestPath, with "/*" in place of what was cut.
func Route(r *http.Request) string {
	if r == nil || r.URL == nil {
		return ""
	}
	pattern := r.Pattern
	/* A net/http pattern may carry its own method: "GET /path". */
	if _, rest, found := strings.Cut(pattern, " "); found {
		pattern = strings.TrimSpace(rest)
	}
	if pattern == "" || strings.HasSuffix(pattern, "*") || strings.HasSuffix(pattern, "/") {
		pattern = pathStart(RequestPath(r))
	}
	return r.Method + " " + pattern
}

func pathStart(path string) string {
	segments := strings.FieldsFunc(path, func(c rune) bool { return c == '/' })
	if len(segments) <= unknownRouteSegments {
		return path
	}
	return "/" + strings.Join(segments[:unknownRouteSegments], "/") + "/*"
}
