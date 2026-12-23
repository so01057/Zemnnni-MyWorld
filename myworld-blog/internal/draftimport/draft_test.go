package draftimport

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

type sharedCase struct {
	Name       string            `json:"name"`
	Comment    string            `json:"comment"`
	Draft      *string           `json:"draft"`
	ParseError bool              `json:"parseError"`
	Form       Form              `json:"form"`
	Errors     map[string]string `json:"errors"`
	Warnings   []string          `json:"warnings"`
}

// TestSharedDrafts runs the examples e2e/blog-draft.mjs --self-test also runs, so the Go
// import and the owner's script read a draft the same way.
func TestSharedDrafts(t *testing.T) {
	b, err := os.ReadFile("testdata/drafts.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []sharedCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 10 {
		t.Fatalf("only %d shared cases", len(cases))
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			draft, ok := ExtractDraft(c.Comment)
			if c.Draft == nil {
				if ok {
					t.Fatalf("draft = %q, want none", draft)
				}
				return
			}
			if !ok || draft != *c.Draft {
				t.Fatalf("draft = %q (%v), want %q", draft, ok, *c.Draft)
			}
			p, err := ParsePost(draft)
			if c.ParseError {
				if err == nil {
					t.Fatalf("want a parse error, got %+v", p)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			form, errs, warnings := ToForm(p)
			if form != c.Form {
				t.Errorf("form = %+v\nwant   %+v", form, c.Form)
			}
			if !reflect.DeepEqual(errs, c.Errors) {
				t.Errorf("errors = %v, want %v", errs, c.Errors)
			}
			if !reflect.DeepEqual(warnings, c.Warnings) {
				t.Errorf("warnings = %v, want %v", warnings, c.Warnings)
			}
		})
	}
}

func TestToInput(t *testing.T) {
	in := ToInput(Form{Title: " t ", Slug: " s ", CategoryCode: "go-study", SeriesCode: "", SeriesOrder: "3", Tags: "a, ,b", Body: "x"}, 77)
	if in.Slug != "s" || in.Title != "t" || in.SeriesOrder != 0 || in.PRNumber != 77 || len(in.Tags) != 2 {
		t.Fatalf("input = %+v", in)
	}
	in = ToInput(Form{SeriesCode: "go-intro", SeriesOrder: "2", PRNumber: "31"}, 77)
	if in.SeriesOrder != 2 || in.PRNumber != 31 {
		t.Fatalf("a draft's own pr and series order win: %+v", in)
	}
}
