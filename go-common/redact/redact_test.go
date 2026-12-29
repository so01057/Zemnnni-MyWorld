package redact

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A made-up value, the same one the Java test uses. Not a real token.
const fakeValue = "FAKE-token_0123456789abcdefXYZ"

// The rows of redactPathRules in GlobalExceptionHandlerTest (myworld-common), in the same
// order with the same expected output. Java's null row is the empty string here.
func TestPathMatchesJavaTable(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"/", "/"},
		{"/api/v1/users/42/grades/VIP", "/api/v1/users/42/grades/VIP"},
		{"/api/v1/items/abcdefghij123456789", "/api/v1/items/abcdefghij123456789"},
		{"/api/v1/items/abcdefghij1234567890", "/api/v1/items/{redacted}"},
		{"/a/" + fakeValue + "/b/" + fakeValue + "/", "/a/{redacted}/b/{redacted}/"},
		{"/a/b?token" + "=" + fakeValue, "/a/b"},
		{"/a/b#" + fakeValue, "/a/b"},
		{"/a/b;v=" + fakeValue + "/c", "/a/b/c"},
		{"/a/" + fakeValue + ";v=1", "/a/{redacted}"},
		{"/a/" + fakeValue + ".json", "/a/{redacted}"},
		{"/a/%46AKE-token_0123456789abcdefXYZ", "/a/{redacted}"},
		{"/a/%ED%95%9C%EA%B8%80", "/a/%ED%95%9C%EA%B8%80"},
	}
	for _, c := range cases {
		if got := Path(c.in); got != c.want {
			t.Errorf("Path(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The paths the Java handler tests send through MockMvc and read back from the log.
func TestPathMatchesJavaLoggedPaths(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/pending/" + fakeValue, "/pending/{redacted}"},
		{"/pending/" + fakeValue + "/confirm", "/pending/{redacted}/confirm"},
		{"/pending/" + fakeValue + "/missing", "/pending/{redacted}/missing"},
		{"/pending/" + fakeValue + "/boom", "/pending/{redacted}/boom"},
		{"/items/42?code=" + fakeValue + "&page=3", "/items/42"},
	}
	for _, c := range cases {
		if got := Path(c.in); got != c.want {
			t.Errorf("Path(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPathEdges(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"empty segments stay", "//a///b", "//a///b"},
		{"no leading slash", "a/" + fakeValue, "a/{redacted}"},
		{"a dot splits the run", "/a/abcdefghij.1234567890", "/a/abcdefghij.1234567890"},
		{"token inside a longer segment", "/a/v1." + fakeValue, "/a/{redacted}"},
		{"unencoded hangul stays", "/a/한글한글한글한글한글한글한글한글한글한글", "/a/한글한글한글한글한글한글한글한글한글한글"},
		{"query only", "?code=" + fakeValue, ""},
		{"19 with an encoded byte stays", "/a/abcdefghij12345678%41", "/a/abcdefghij12345678%41"},
		{"20 with an encoded byte", "/a/abcdefghij123456789%41", "/a/{redacted}"},
		{"a broken percent splits the run", "/a/abcdefghij%4G1234567890", "/a/abcdefghij%4G1234567890"},
	}
	for _, c := range cases {
		if got := Path(c.in); got != c.want {
			t.Errorf("%s: Path(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestRequestPath(t *testing.T) {
	cases := []struct{ name, target, want string }{
		{"plain", "/api/v1/items/42?page=3", "/api/v1/items/42"},
		{"token and query", "/pending/" + fakeValue + "/confirm?code=" + fakeValue, "/pending/{redacted}/confirm"},
		{"encoded slash keeps the segment whole", "/a/FAKE-token%2F0123456789abcdefXYZ/b", "/a/{redacted}/b"},
		{"encoded question mark does not cut", "/a/b%3Fc/" + fakeValue, "/a/b%3Fc/{redacted}"},
		{"path parameter", "/a/b;v=" + fakeValue + "/c", "/a/b/c"},
		{"encoded hangul stays", "/a/%ED%95%9C%EA%B8%80", "/a/%ED%95%9C%EA%B8%80"},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodGet, c.target, nil)
		if got := RequestPath(r); got != c.want {
			t.Errorf("%s: RequestPath(%q) = %q, want %q", c.name, c.target, got, c.want)
		}
	}
	if got := RequestPath(nil); got != "" {
		t.Errorf("RequestPath(nil) = %q, want empty", got)
	}
}

func TestRoute(t *testing.T) {
	cases := []struct{ name, pattern, target, want string }{
		{"route pattern", "/api/v1/invest/stocks/{code}", "/api/v1/invest/stocks/ZZTOP9", "GET /api/v1/invest/stocks/{code}"},
		{"pattern with its method", "GET /items/{id}", "/items/4242", "GET /items/{id}"},
		{"wildcard segment", "/files/{name...}", "/files/a/b", "GET /files/{name...}"},
		{"no pattern", "", "/api/v1/portfolios/4242", "GET /api/v1/portfolios/*"},
		{"mounted subtree", "/api/v1/plan/*", "/api/v1/plan/events/4242", "GET /api/v1/plan/*"},
		{"net/http subtree", "/api/", "/api/v1/plan/events/4242", "GET /api/v1/plan/*"},
		{"root catch-all", "/", "/api/v1/codes/ZZTOP9", "GET /api/v1/codes/*"},
		{"health stays", "", "/health", "GET /health"},
		{"health with a query", "", "/health?q=4242", "GET /health"},
		{"longer than health", "", "/health/4242", "GET /*"},
		{"root", "", "/", "GET /*"},
		{"one segment", "", "/zztop9", "GET /*"},
		{"two segments", "", "/api/4242", "GET /*"},
		{"not under /api/v1", "", "/pending/" + fakeValue + "/confirm", "GET /*"},
		{"another version", "", "/api/v2/codes", "GET /*"},
		{"three segments stay", "", "/api/v1/tech-stacks?q=4242", "GET /api/v1/tech-stacks"},
		{"trailing slash", "", "/api/v1/codes/", "GET /api/v1/codes"},
		{"four segments", "", "/api/v1/codes/ZZTOP9", "GET /api/v1/codes/*"},
		{"more than four segments", "", "/api/v1/codes/ZZTOP9/items/4242", "GET /api/v1/codes/*"},
		{"19 letter name", "", "/api/v1/abcdefghijklmnopqrs", "GET /api/v1/abcdefghijklmnopqrs"},
		{"20 letter name", "", "/api/v1/abcdefghijklmnopqrst", "GET /*"},
		{"digit in the name", "", "/api/v1/zztop9", "GET /*"},
		{"capital in the name", "", "/api/v1/ZZTOP/4242", "GET /*"},
		{"percent in the name", "", "/api/v1/cod%65s/4242", "GET /*"},
		{"encoded slash in the name", "", "/api/v1/codes%2Fzztop", "GET /*"},
		{"percent in the fourth segment", "", "/api/v1/codes/%5A%5A", "GET /api/v1/codes/*"},
		{"empty segments do not count", "", "//api//v1/codes/ZZTOP9", "GET /api/v1/codes/*"},
		{"empty segments before a value", "", "//zztop9//api", "GET /*"},
		{"path parameter on the name", "", "/api/v1/codes;v=4242", "GET /api/v1/codes"},
		{"path parameter and query", "", "/api/v1/codes;v=4242/ZZTOP9;w=1?q=4242", "GET /api/v1/codes/*"},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodGet, "http://example.com"+c.target, nil)
		r.Pattern = c.pattern
		if got := Route(r); got != c.want {
			t.Errorf("%s: Route = %q, want %q", c.name, got, c.want)
		}
	}
	if got := Route(nil); got != "" {
		t.Errorf("Route(nil) = %q, want empty", got)
	}
}
