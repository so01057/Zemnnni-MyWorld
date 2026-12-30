package vision

import (
	"context"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* A side dish is a kind of its own, but one named as an ordered dish is that dish (T-40dp). */
func TestParseAnalysisTellsSideDishesFromOrderedOnes(t *testing.T) {
	got, err := ParseAnalysis(`{"photos":[{"id":"P1","kind":"side","menu":null,"confidence":0.9,"score":4,"note":"나물"},`+
		`{"id":"P2","kind":"side","menu":"지어낸 짬뽕","confidence":0.9,"score":4,"note":"그릇"},`+
		`{"id":"P3","kind":"side","menu":"지어낸 단무지","confidence":0.9,"score":4,"note":"접시"}]}`, batchOf("P1", "P2", "P3"), menus)
	if err != nil {
		t.Fatal(err)
	}
	if a := got["P1"]; a.Kind != KindSide || a.Menu != nil {
		t.Errorf("P1 = %+v", a)
	}
	if a := got["P2"]; a.Kind != KindFood || deref(a.Menu) != "지어낸 짬뽕" {
		t.Errorf("P2 = %+v: an ordered dish is not a side dish", a)
	}
	if a := got["P3"]; a.Kind != KindSide || a.Menu != nil {
		t.Errorf("P3 = %+v: a dish not ordered goes", a)
	}
}

func TestOnlyAStoreAnalysisIsMarkedChecked(t *testing.T) {
	for postType, want := range map[string]bool{"": true, blocks.PostVlog: false} {
		g := &fakeGen{text: `{"photos":[{"id":"P1","kind":"food","menu":null,"confidence":0.9,"score":4,"note":"접시"}]}`}
		got, err := New(g, "m").AnalyzeFor(context.Background(), postType, batchOf("P1"), menus)
		if err != nil || got["P1"].SideChecked != want {
			t.Errorf("%q: %+v, %v", postType, got["P1"], err)
		}
	}
}
