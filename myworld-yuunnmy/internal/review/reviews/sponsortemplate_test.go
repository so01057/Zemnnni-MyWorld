package reviews

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* A made-up site template and the code it makes: sponsor.example.test is no real site. */
const (
	madeUpTemplate = `<a href="https://sponsor.example.test/go/x" onclick="x()"><img src="https://sponsor.example.test/t.php?code=MADEUP-1&amp;v=1"></a>`
	madeUpFiltered = `<a href="https://sponsor.example.test/go/x" target="_blank" rel="noopener noreferrer">` +
		`<img src="https://sponsor.example.test/t.php?code=MADEUP-1&amp;v=1"></a>`
)

type refusingTransport struct{ n atomic.Int32 }

func (c *refusingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.n.Add(1)
	return nil, http.ErrNotSupported
}

/*
TestSponsorTemplateAndPaste: a review takes its sponsor code from a live template or from a
paste, never both; a code value next to a template is ignored and alone is refused; each way empties
the other's fields; editing or turning off the template keeps the review's code; and no HTTP request
leaves.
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
		"both ways":             with(base(), `"tmpl-1"`, "", string(jsonText(madeUpCode))),
		"value alone":           with(base(), "", `"MADEUP-1"`, ""),
		"value, null template":  with(base(), "null", `"MADEUP-1"`, ""),
		"value and a paste":     with(base(), "", `"MADEUP-1"`, string(jsonText(madeUpCode))),
		"unknown template":      with(base(), `"tmpl-none"`, "", ""),
		"template not a string": with(base(), `12`, "", ""),
	} {
		if _, _, err := e.svc.Create(ctx, owner, in); code(t, err) != "COMMON400" {
			t.Fatalf("%s: err = %v, want COMMON400", name, err)
		}
	}

	r, _, err := e.svc.Create(ctx, owner, with(base(), `"tmpl-1"`, "", ""))
	if err != nil || r.SponsorCode == nil || *r.SponsorCode != madeUpFiltered || r.SponsoredYn != "Y" || r.SponsorTemplateID == nil ||
		*r.SponsorTemplateID != "tmpl-1" || r.SponsorCodeValue != nil ||
		r.SponsorTemplateName == nil || *r.SponsorTemplateName != "지어낸 사이트" {
		t.Fatalf("template create = %+v %v", r, err)
	}
	/* The old screens still send a code value: whatever it holds, it is ignored and not kept. */
	for _, val := range []string{`"MADEUP-2"`, `"<script>"`, `12`, "null"} {
		old, _, err := e.svc.Create(ctx, owner, with(base(), `"tmpl-1"`, val, ""))
		if err != nil || old.SponsorCode == nil || *old.SponsorCode != madeUpFiltered || old.SponsorCodeValue != nil {
			t.Fatalf("value %s next to a template = %+v %v", val, old, err)
		}
	}

	/* The template is edited and turned off: the review keeps its code. */
	e.store.templates["tmpl-1"] = `<a href="https://sponsor.example.test/other">x</a>`
	got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{StoreName: str("고친 이름")})
	if err != nil || *got.SponsorCode != madeUpFiltered {
		t.Fatalf("an edited template keeps the code: %+v %v", got, err)
	}
	delete(e.store.templates, "tmpl-1")
	got, err = e.svc.Update(ctx, owner, r.ReviewID, Input{StoreName: str("새 이름")})
	if err != nil || *got.SponsorCode != madeUpFiltered || *got.SponsorTemplateID != "tmpl-1" {
		t.Fatalf("an edit elsewhere keeps the code: %+v %v", got, err)
	}
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, with(Input{}, `"tmpl-1"`, "", "")); code(t, err) != "COMMON400" {
		t.Fatalf("a turned-off template cannot be picked again: %v", err)
	}

	/* A paste replaces it and empties the template fields; a template replaces the paste. */
	got, err = e.svc.Update(ctx, owner, r.ReviewID, with(Input{}, "", "", string(jsonText(madeUpCode))))
	if err != nil || *got.SponsorCode != madeUpClean || got.SponsorTemplateID != nil || got.SponsorCodeValue != nil || got.SponsorTemplateName != nil {
		t.Fatalf("paste = %+v %v", got, err)
	}
	e.store.templates["tmpl-1"] = madeUpTemplate
	got, err = e.svc.Update(ctx, owner, r.ReviewID, with(Input{SponsorCode: raw("null")}, `"tmpl-1"`, "", ""))
	if err != nil || *got.SponsorCode != madeUpFiltered || *got.SponsorTemplateID != "tmpl-1" {
		t.Fatalf("template over paste = %+v %v", got, err)
	}

	/* Clearing either way clears the one code. */
	got, err = e.svc.Update(ctx, owner, r.ReviewID, with(Input{}, "null", "", ""))
	if err != nil || got.SponsorCode != nil || got.SponsorTemplateID != nil || got.SponsorCodeValue != nil || got.SponsoredYn != "N" {
		t.Fatalf("template null clears = %+v %v", got, err)
	}
	if _, err = e.svc.Update(ctx, owner, r.ReviewID, with(Input{}, `"tmpl-1"`, "", "")); err != nil {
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

/*
TestSponsorTemplateWithPlaceholder: a live template that still holds {{code}} once it is filtered is
400 on sponsorTemplateId when it is picked, in a create and in a PATCH, and the PATCH leaves the
review's code as it was.
*/
func TestSponsorTemplateWithPlaceholder(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	body := func(code, tid string) Input {
		in := Input{StoreName: str("지어낸 국수"), Points: &[]string{"가상 국수"}, Menus: &[]blocks.Menu{{Name: "가상 국수"}}, ConceptID: str("concept-v2")}
		if code != "" {
			in.SponsorCode = raw(string(jsonText(code)))
		}
		if tid != "" {
			in.SponsorTemplateID = raw(tid)
		}
		return in
	}
	r, _, err := e.svc.Create(ctx, owner, body(madeUpCode, ""))
	if err != nil {
		t.Fatal(err)
	}
	for _, html := range []string{
		`<a href="https://sponsor.example.test/go/{{code}}">x</a>`,
		`<a href="https://sponsor.example.test/go/&#123;&#123;code&#125;&#125;">x</a>`,
	} {
		e.store.templates["tmpl-old"] = html
		refused := func(what string, err error) {
			t.Helper()
			var re *response.Error
			if !errors.As(err, &re) || re.Code != "COMMON400" || !strings.Contains(re.Fields["sponsorTemplateId"], "{{code}}") {
				t.Fatalf("%s with %s = %v", what, html, err)
			}
		}
		_, _, err := e.svc.Create(ctx, owner, body("", `"tmpl-old"`))
		refused("create", err)
		_, err = e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorTemplateID: raw(`"tmpl-old"`)})
		refused("PATCH", err)
		got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{StoreName: str("새 이름")})
		if err != nil || got.SponsorCode == nil || *got.SponsorCode != madeUpClean || got.SponsorTemplateID != nil {
			t.Fatalf("the review after a refused PATCH = %+v %v", got, err)
		}
	}
}
