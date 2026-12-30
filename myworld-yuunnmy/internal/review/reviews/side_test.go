package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/vision"
)

/*
oldPhotos is a review whose photos were analysed before side dishes were told apart (T-40dp): food of
no known dish, an ordered dish, a store front, then three more of no known dish: one the owner
tagged with a dish, one whose kind the owner set, and one the owner left out.
*/
func oldPhotos(t *testing.T, e env) (Review, []string) {
	t.Helper()
	r, ids := withPhotos(t, e, 6)
	ctx := context.Background()
	dish := "가상 국수"
	for i, a := range []vision.Analysis{{Kind: "food"}, {Kind: "food", Menu: &dish}, {Kind: "exterior"}, {Kind: "food"}, {Kind: "food"}, {Kind: "food"}} {
		a.Confidence, a.Score, a.Note = 0.9, 4, fmt.Sprintf("옛 장면 %d", i+1)
		if err := e.store.SaveAnalysis(ctx, r.ReviewID, ids[i], a); err != nil {
			t.Fatal(err)
		}
	}
	for i, in := range map[int]PhotoInput{3: {Menu: json.RawMessage(`"가상 국수"`)}, 4: {Kind: json.RawMessage(`"food"`)}, 5: {Use: json.RawMessage(`"OUT"`)}} {
		if _, err := e.svc.UpdatePhoto(ctx, owner, r.ReviewID, ids[i], in); err != nil {
			t.Fatal(err)
		}
	}
	return r, ids
}

/* kindAnswer is a made-up analysis answer that calls every photo kind, with no dish. */
func kindAnswer(kind string, ids ...string) string {
	var xs []string
	for i, id := range ids {
		xs = append(xs, fmt.Sprintf(`{"id":"%s","kind":"%s","menu":null,"confidence":0.9,"score":4,"note":"나물 %d"}`, id, kind, i+1))
	}
	return `{"photos":[` + strings.Join(xs, ",") + `]}`
}

func slotNames(d Draft) string {
	if d.Report.Plan == nil {
		return "no plan: " + d.Report.PlanNote
	}
	return strings.Join(d.Report.Plan.SlotNames(), ",")
}

func TestOldFoodOfNoKnownDishIsReadOnceMore(t *testing.T) {
	e := newEnv(t)
	r, ids := oldPhotos(t, e)
	e.gen.analysis = kindAnswer("side", ids...)
	d := draftOnce(t, e, r.ReviewID)
	if n := e.gen.count(vision.FeatureAnalyze); n != 1 {
		t.Fatalf("analysis calls = %d, want 1", n)
	}
	var asked []string
	for _, im := range e.gen.first(vision.FeatureAnalyze).Images {
		for i, id := range ids {
			if strings.Contains(im.Label, id) {
				asked = append(asked, fmt.Sprint(i))
			}
		}
	}
	if got := strings.Join(asked, ","); got != "0,5" {
		t.Fatalf("asked again = %s, want only the unknown food whose kind and dish the owner did not set", got)
	}
	if got := slotNames(d); got != "외관,밑반찬,가상 국수,메뉴 모름" {
		t.Fatalf("slots = %s", got)
	}
	if u := d.Report.Plan.Unused; len(u) != 1 || u[0].Reason != blocks.ReasonOut {
		t.Fatalf("the owner's OUT stays: %+v", u)
	}
	if a := d.Report.PhotoAnalysis; a.Reused != 4 || a.Analyzed != 2 || a.Missing != 0 || a.Calls != 1 || a.Note != "" {
		t.Fatalf("report = %+v", a)
	}
	draftOnce(t, e, r.ReviewID)
	if n := e.gen.count(vision.FeatureAnalyze); n != 1 {
		t.Fatalf("a checked photo is not read again: %d calls", n)
	}
}

/* Food the model still cannot name after the second look is checked too: it is not asked a third time. */
func TestFoodStillUnknownIsNotAskedAgain(t *testing.T) {
	e := newEnv(t)
	r, ids := oldPhotos(t, e)
	e.gen.analysis = kindAnswer("food", ids...)
	for range 2 {
		if got := slotNames(draftOnce(t, e, r.ReviewID)); got != "외관,가상 국수,메뉴 모름" {
			t.Fatalf("slots = %s", got)
		}
	}
	if n := e.gen.count(vision.FeatureAnalyze); n != 1 {
		t.Fatalf("analysis calls = %d, want 1", n)
	}
}

/* A failed second look, or no call to spare for it, leaves the food unknown and the draft is made. */
func TestAFailedSecondLookLeavesTheDishUnknown(t *testing.T) {
	for name, c := range map[string]struct {
		set   func(*fakeLLM)
		calls int
	}{
		"failed":   {func(f *fakeLLM) { f.fail = errors.New("made-up failure") }, 1},
		"no calls": {func(f *fakeLLM) { f.remaining = compose.MaxCalls }, 0},
		"left out": {func(f *fakeLLM) { f.analysis = `{"photos":[]}` }, 1},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			r, _ := oldPhotos(t, e)
			c.set(e.gen)
			d := draftOnce(t, e, r.ReviewID)
			if got := slotNames(d); got != "외관,가상 국수,메뉴 모름" || d.Status != DraftDraft {
				t.Fatalf("slots = %s, status = %s", got, d.Status)
			}
			a := d.Report.PhotoAnalysis
			if a.Reused != 6 || a.Missing != 0 || a.Calls != c.calls || a.Note != fmt.Sprintf(AnalysisSides, 2) {
				t.Fatalf("report = %+v", a)
			}
		})
	}
}

func TestPhotoPatchTakesTheSideKind(t *testing.T) {
	e := newEnv(t)
	r, ids := oldPhotos(t, e)
	p, err := e.svc.UpdatePhoto(context.Background(), owner, r.ReviewID, ids[1], PhotoInput{Kind: json.RawMessage(`"side"`)})
	if err != nil || *p.Kind != vision.KindSide || *p.Effective.Kind != vision.KindSide || p.Effective.KindBy != vision.ByOwner || p.Effective.Menu != nil {
		t.Fatalf("photo = %+v, %v", p, err)
	}
}
