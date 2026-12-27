package blocks

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

/* A made-up template: sponsor.example.test is no real site. */
const madeUpTemplate = `<a href="https://sponsor.example.test/go/made-up" target="_blank" onclick="x()">` +
	`<img src="https://sponsor.example.test/traffic.php?code=MADEUP&amp;v=1"></a>`

/* countingTransport counts the requests that reach it, and answers none. */
type countingTransport struct{ n atomic.Int32 }

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.n.Add(1)
	return nil, http.ErrNotSupported
}

/*
TestCheckSponsorTemplate: a template is HTML CleanSponsorCode keeps a link or an image of, with no
{{code}} left anywhere, before or after filtering, and checking it makes no HTTP request for the
addresses in it.
*/
func TestCheckSponsorTemplate(t *testing.T) {
	ct := &countingTransport{}
	old := http.DefaultTransport
	http.DefaultTransport = ct
	defer func() { http.DefaultTransport = old }()
	for _, ok := range []string{
		madeUpTemplate,
		`<a href="https://sponsor.example.test/x">지어낸 국수</a>`,
		`<img src="https://sponsor.example.test/i.gif">`,
	} {
		if msg := CheckSponsorTemplate(ok); msg != "" {
			t.Fatalf("%s: %s", ok, msg)
		}
	}
	for name, bad := range map[string]string{
		"empty":            "",
		"no link or image": `<p>https://sponsor.example.test/x</p>`,
		"javascript":       `<a href="javascript:alert(1)">x</a>`,
		"only a script":    `<script src="https://sponsor.example.test/x.js"></script>`,
		"too long":         `<a href="https://sponsor.example.test/x">` + strings.Repeat("가", MaxSponsorCode) + `</a>`,
	} {
		if CheckSponsorTemplate(bad) == "" {
			t.Fatalf("%s: %s must be refused", name, bad)
		}
	}
	for name, bad := range map[string]string{
		"in an address": `<a href="https://sponsor.example.test/go/{{code}}">x</a>`,
		"in text":       `<a href="https://sponsor.example.test/x">{{code}}</a>`,
		"in a comment":  `<!-- {{code}} --><a href="https://sponsor.example.test/x">x</a>`,
		"in decimals":   `<a href="https://sponsor.example.test/go/&#123;&#123;code&#125;&#125;">x</a>`,
		"in hex":        `<img src="https://sponsor.example.test/t.php?c=&#x7b;&#x7B;code&#x7d;&#x7D;">`,
		"in names":      `<a href="https://sponsor.example.test/x">&lbrace;&lcub;code&rcub;&rbrace;</a>`,
		"split":         `<a href="https://sponsor.example.test/x">{{co<!-- x -->de}}</a>`,
	} {
		if msg := CheckSponsorTemplate(bad); msg != "{{code}} 없이 사이트에서 받은 HTML을 그대로 넣어 주세요." {
			t.Fatalf("%s: %q", name, msg)
		}
	}
	if n := ct.n.Load(); n != 0 {
		t.Fatalf("%d HTTP requests, want none", n)
	}
}
