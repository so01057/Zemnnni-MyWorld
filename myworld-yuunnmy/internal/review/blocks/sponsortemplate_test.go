package blocks

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

/* A made-up template: sponsor.example.test is no real site. */
const madeUpTemplate = `<a href="https://sponsor.example.test/go/{{code}}" target="_blank" onclick="x()">` +
	`<img src="https://sponsor.example.test/traffic.php?code={{code}}&amp;v=1"></a>`

func TestCheckCodeValue(t *testing.T) {
	for _, ok := range []string{"MADEUP-0001", "a.b_c~d=e%2F+/f", strings.Repeat("a", MaxCodeValue)} {
		if msg := CheckCodeValue(ok); msg != "" {
			t.Fatalf("%q: %s", ok, msg)
		}
	}
	for _, bad := range []string{"", strings.Repeat("a", MaxCodeValue+1), `a"b`, "a'b", "a<b", "a>b", "a b", "a&b=1", "javascript:alert(1)",
		"a#b", "a?b", "지어낸", "a\nb", "a\\b", "a;b", "a@b"} {
		if CheckCodeValue(bad) == "" {
			t.Fatalf("%q must be refused", bad)
		}
	}
}

/* TestCheckSponsorTemplateInjection is the injection table: where a placeholder may and may not sit. */
func TestCheckSponsorTemplateInjection(t *testing.T) {
	for _, ok := range []string{
		madeUpTemplate,
		`<a href="https://sponsor.example.test/{{code}}">지어낸 국수</a>`,
		`<img src="https://sponsor.example.test:8443?c={{code}}">`,
		`<a href="https://sponsor.example.test/p/{{code}}/x?a=1&amp;b={{code}}"><img src="https://sponsor.example.test/i.gif"></a>`,
	} {
		if msg := CheckSponsorTemplate(ok); msg != "" {
			t.Fatalf("%s: %s", ok, msg)
		}
	}
	for name, bad := range map[string]string{
		"no placeholder":     `<a href="https://sponsor.example.test/x"><img src="https://sponsor.example.test/i.gif"></a>`,
		"in the host":        `<a href="https://{{code}}.example.test/x">x</a>`,
		"host end":           `<a href="https://sponsor.example.test{{code}}">x</a>`,
		"in the scheme":      `<a href="{{code}}://sponsor.example.test/x">x</a>`,
		"whole href":         `<a href="{{code}}">x</a>`,
		"javascript":         `<a href="javascript:{{code}}">x</a>`,
		"user part":          `<a href="https://{{code}}@sponsor.example.test/x">x</a>`,
		"query name":         `<a href="https://sponsor.example.test/x?{{code}}">x</a>`,
		"query name after &": `<a href="https://sponsor.example.test/x?a=1&amp;{{code}}=2">x</a>`,
		"fragment":           `<a href="https://sponsor.example.test/x#{{code}}">x</a>`,
		"in text":            `<a href="https://sponsor.example.test/x">{{code}}</a>`,
		"in a comment":       `<!-- {{code}} --><a href="https://sponsor.example.test/x">x</a>`,
		"in alt":             `<img src="https://sponsor.example.test/i.gif" alt="{{code}}">`,
		"in onclick":         `<a href="https://sponsor.example.test/x" onclick="{{code}}">x</a>`,
		"in style":           `<a href="https://sponsor.example.test/x" style="{{code}}">x</a>`,
		"outside quotes":     `<a href={{code}}>x</a>`,
		"attribute name":     `<a {{code}}="1" href="https://sponsor.example.test/x">x</a>`,
		"in a script src":    `<script src="https://sponsor.example.test/{{code}}"></script><img src="https://sponsor.example.test/i.gif">`,
		"entity placeholder": `<a href="https://sponsor.example.test/&#123;&#123;code}}">x</a><a href="https://sponsor.example.test/{{code}}">y</a>`,
		"backslash host":     `<a href="https://sponsor.example.test\@evil.example.test/{{code}}">x</a>`,
		"no link or image":   `<p>https://sponsor.example.test/{{code}}</p>`,
		"too long":           `<a href="https://sponsor.example.test/{{code}}">` + strings.Repeat("가", MaxSponsorCode) + `</a>`,
	} {
		if CheckSponsorTemplate(bad) == "" {
			t.Fatalf("%s: %s must be refused", name, bad)
		}
	}
}

/* countingTransport counts the requests that reach it, and answers none. */
type countingTransport struct{ n atomic.Int32 }

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.n.Add(1)
	return nil, http.ErrNotSupported
}

/* TestMergeSponsorTemplate merges and filters, and makes no HTTP request for the addresses in it. */
func TestMergeSponsorTemplate(t *testing.T) {
	ct := &countingTransport{}
	old := http.DefaultTransport
	http.DefaultTransport = ct
	defer func() { http.DefaultTransport = old }()
	if msg := CheckSponsorTemplate(madeUpTemplate); msg != "" {
		t.Fatal(msg)
	}
	clean, msg := MergeSponsorTemplate(madeUpTemplate, "MADEUP-0001")
	want := `<a href="https://sponsor.example.test/go/MADEUP-0001" target="_blank" rel="noopener noreferrer">` +
		`<img src="https://sponsor.example.test/traffic.php?code=MADEUP-0001&amp;v=1"></a>`
	if msg != "" || clean != want {
		t.Fatalf("merge = %q %q", clean, msg)
	}
	for _, bad := range []string{`x" onerror="y`, "<script>", "a&v=2", "javascript:x", "a b", ""} {
		if _, msg := MergeSponsorTemplate(madeUpTemplate, bad); msg == "" {
			t.Fatalf("%q must be refused", bad)
		}
	}
	if n := ct.n.Load(); n != 0 {
		t.Fatalf("%d HTTP requests, want none", n)
	}
}
