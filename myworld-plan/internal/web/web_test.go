package web

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestID(t *testing.T) {
	for _, ok := range []string{strings.Repeat("0", 26), "nope", strings.Repeat("가", 26)} {
		if got := ID(ok); got != ok {
			t.Errorf("ID(%q) = %q", ok, got)
		}
	}
	for _, bad := range []string{"", "\x00", "a\x00", "a\nb", "a\x7f", "\xff", strings.Repeat("0", 27)} {
		if got := ID(bad); got != "" {
			t.Errorf("ID(%q) = %q, want empty", bad, got)
		}
	}
}

func TestDecodeRefusesNUL(t *testing.T) {
	decode := func(body string) (bool, *httptest.ResponseRecorder) {
		var in struct {
			Title string `json:"title"`
		}
		w := httptest.NewRecorder()
		return Decode(w, httptest.NewRequest("POST", "/", strings.NewReader(body)), &in), w
	}
	/* Line breaks, emoji, and a backslash followed by the characters u0000 are ordinary text. */
	for _, body := range []string{
		`{"title":"첫 줄\n둘째 줄 🎂"}`,
		`{"title":"\\u0000"}`,
		`{"title":"a","other":"\\\\u0000"}`,
	} {
		if ok, w := decode(body); !ok {
			t.Errorf("Decode(%s) refused: %s", body, w.Body)
		}
	}
	for _, body := range []string{
		`{"title":"a\u0000b"}`,
		`{"title":"\\\u0000"}`,
		`{"title":"a","list":["\u0000"]}`,
		`{"title":"a","x":{"\u0000":1}}`,
		`{"title":"a","x":[{"y":"\u0000"}]}`,
		`{"title":1}`,
		`{"title":`,
		``,
	} {
		if ok, w := decode(body); ok || w.Code != 400 || !strings.Contains(w.Body.String(), "COMMON400") {
			t.Errorf("Decode(%s) = %v, answered %d %s", body, ok, w.Code, w.Body)
		}
	}
}
