package reviews

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* A made-up site template: sponsor.example.test is no real site. */
const (
	madeUpTemplate = `<a href="https://sponsor.example.test/go/{{code}}"><img src="https://sponsor.example.test/t.php?code={{code}}&amp;v=1"></a>`
	madeUpMerged   = `<a href="https://sponsor.example.test/go/MADEUP-1" target="_blank" rel="noopener noreferrer">` +
		`<img src="https://sponsor.example.test/t.php?code=MADEUP-1&amp;v=1"></a>`
)

type refusingTransport struct{ n atomic.Int32 }

func (c *refusingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.n.Add(1)
	return nil, http.ErrNotSupported
}

/*
TestSponsorTemplateAndPaste: a review takes its sponsor code from a live template and a code value
or from a paste, never both; each way empties the other's fields; editing or turning off the
template keeps the review's code; and no HTTP request leaves.
*/
func TestSponsorTemplateAndPaste(t *testing.T) {
	rt := &refusingTransport{}
	old := http.DefaultTransport
	http.DefaultTransport = rt
	defer func() { http.DefaultTransport = old }()

	e := newEnv(t)
	ctx := context.Background()
	e.store.templates["tmpl-1"] = madeUpTemplate
	e.store.templateNames["tmpl-1"] = "지어낸 사이트"
	base := func() Input {
		return Input{StoreName: str("지어낸 국수"), Points: &[]string{"가상 국수"}, Menus: &[]blocks.Menu{{Name: "가상 국수"}}, ConceptID: str("concept-v2")}
	}
	with := func(in Input, tid, val, code string) Input {
		if tid != "" {
			in.SponsorTemplateID = raw(tid)
		}
		if val != "" {
			in.SponsorCodeValue = raw(val)
		}
		if code != "" {
			in.SponsorCode = raw(code)
		}
		return in
	}
	for name, in := range map[string]Input{
		"both ways":          with(base(), `"tmpl-1"`, `"MADEUP-1"`, string(jsonText(madeUpCode))),
		"id alone":           with(base(), `"tmpl-1"`, "", ""),
		"value alone":        with(base(), "", `"MADEUP-1"`, ""),
		"unknown template":   with(base(), `"tmpl-none"`, `"MADEUP-1"`, ""),
		"quote":              with(base(), `"tmpl-1"`, `"a\" onerror=\"x"`, ""),
		"angle":              with(base(), `"tmpl-1"`, `"<script>"`, ""),
		"ampersand":          with(base(), `"tmpl-1"`, `"a&v=2"`, ""),
		"javascript":         with(base(), `"tmpl-1"`, `"javascript:x"`, ""),
		"space inside":       with(base(), `"tmpl-1"`, `"a b"`, ""),
		"value not a string": with(base(), `"tmpl-1"`, `12`, ""),
	} {
		if _, err := e.svc.Create(ctx, owner, in); code(t, err) != "COMMON400" {
			t.Fatalf("%s: err = %v, want COMMON400", name, err)
		}
	}

	r, err := e.svc.Create(ctx, owner, with(base(), `"tmpl-1"`, `"MADEUP-1"`, ""))
	if err != nil || r.SponsorCode == nil || *r.SponsorCode != madeUpMerged || r.SponsoredYn != "Y" || r.SponsorTemplateID == nil ||
		*r.SponsorTemplateID != "tmpl-1" || r.SponsorCodeValue == nil || *r.SponsorCodeValue != "MADEUP-1" ||
		r.SponsorTemplateName == nil || *r.SponsorTemplateName != "지어낸 사이트" {
		t.Fatalf("template create = %+v %v", r, err)
	}

	/* The template is edited and turned off: the review keeps its merged code. */
	e.store.templates["tmpl-1"] = `<a href="https://sponsor.example.test/other/{{code}}">x</a>`
	delete(e.store.templates, "tmpl-1")
	got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{StoreName: str("새 이름")})
	if err != nil || *got.SponsorCode != madeUpMerged || *got.SponsorTemplateID != "tmpl-1" {
		t.Fatalf("an edit elsewhere keeps the code: %+v %v", got, err)
	}
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, with(Input{}, `"tmpl-1"`, `"MADEUP-2"`, "")); code(t, err) != "COMMON400" {
		t.Fatalf("a turned-off template cannot be picked again: %v", err)
	}

	/* A paste replaces it and empties the template fields; a template replaces the paste. */
	got, err = e.svc.Update(ctx, owner, r.ReviewID, with(Input{}, "", "", string(jsonText(madeUpCode))))
	if err != nil || *got.SponsorCode != madeUpClean || got.SponsorTemplateID != nil || got.SponsorCodeValue != nil || got.SponsorTemplateName != nil {
		t.Fatalf("paste = %+v %v", got, err)
	}
	e.store.templates["tmpl-1"] = madeUpTemplate
	got, err = e.svc.Update(ctx, owner, r.ReviewID, with(Input{SponsorCode: raw("null")}, `"tmpl-1"`, `"MADEUP-1"`, ""))
	if err != nil || *got.SponsorCode != madeUpMerged || *got.SponsorTemplateID != "tmpl-1" {
		t.Fatalf("template over paste = %+v %v", got, err)
	}

	/* Clearing either way clears the one code. */
	got, err = e.svc.Update(ctx, owner, r.ReviewID, with(Input{}, "null", "null", ""))
	if err != nil || got.SponsorCode != nil || got.SponsorTemplateID != nil || got.SponsorCodeValue != nil || got.SponsoredYn != "N" {
		t.Fatalf("template null clears = %+v %v", got, err)
	}
	if _, err = e.svc.Update(ctx, owner, r.ReviewID, with(Input{}, `"tmpl-1"`, `"MADEUP-1"`, "")); err != nil {
		t.Fatal(err)
	}
	got, err = e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorCode: raw(`""`)})
	if err != nil || got.SponsorCode != nil || got.SponsorTemplateID != nil || got.SponsorCodeValue != nil {
		t.Fatalf("sponsorCode empty clears = %+v %v", got, err)
	}
	if n := rt.n.Load(); n != 0 {
		t.Fatalf("%d HTTP requests, want none", n)
	}
}
