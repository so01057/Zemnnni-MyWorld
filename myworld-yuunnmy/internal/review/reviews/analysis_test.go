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
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* withPhotos makes a review with n made-up JPEG photos and returns it with the photo ids in order. */
func withPhotos(t *testing.T, e env, n int) (Review, []string) {
	t.Helper()
	r := create(t, e, "N")
	var parts []Part
	for i := range n {
		parts = append(parts, part(fmt.Sprintf("p%02d.jpg", i+1), madeUpJPEG(1600, 1200)))
	}
	ps, err := e.svc.AddPhotos(context.Background(), owner, r.ReviewID, files(parts...))
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range ps {
		ids = append(ids, p.PhotoID)
	}
	return r, ids
}

/* answer is a made-up analysis answer: one food photo of the ordered dish per id. */
func answer(ids ...string) string {
	var xs []string
	for _, id := range ids {
		xs = append(xs, `{"id":"`+id+`","kind":"food","menu":"가상 국수","confidence":0.9,"score":4,"note":"면이 굵음"}`)
	}
	return `{"photos":[` + strings.Join(xs, ",") + `]}`
}

func draftOnce(t *testing.T, e env, id string) Draft {
	t.Helper()
	ctx := context.Background()
	if _, err := e.svc.StartDraft(ctx, owner, id); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	ds, err := e.svc.Drafts(ctx, owner, id)
	if err != nil || len(ds) == 0 {
		t.Fatalf("drafts = %v, %v", ds, err)
	}
	last := 0
	for _, x := range ds {
		last = max(last, x.Version)
	}
	d, err := e.svc.Draft(ctx, owner, id, last)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestADraftAnalysesThePhotosInBatchesFirstAndOnlyOnce(t *testing.T) {
	e := newEnv(t)
	r, ids := withPhotos(t, e, 10)
	ctx := context.Background()
	if _, err := e.svc.UpdatePhoto(ctx, owner, r.ReviewID, ids[1], PhotoInput{Menu: json.RawMessage(`"가상 국수"`)}); err != nil {
		t.Fatal(err)
	}
	/* Every photo but the last is answered; the last stays without analysis. */
	e.gen.analysis = answer(ids[:9]...)
	d := draftOnce(t, e, r.ReviewID)

	if n := e.gen.count(vision.FeatureAnalyze); n != 2 {
		t.Fatalf("analysis calls = %d, want ceil(10/8) = 2", n)
	}
	first := e.gen.first(vision.FeatureAnalyze)
	if len(first.Images) != vision.BatchSize || first.Model != vision.DefaultModel || !strings.HasPrefix(first.Images[0].Label, "사진 id "+ids[0]) ||
		!strings.Contains(first.Images[1].Label, "(사람이 지정한 메뉴: 가상 국수)") {
		t.Fatalf("first batch = %d images, model %s, labels %q", len(first.Images), first.Model, first.Images[1].Label)
	}
	if w, h := jpegSize(t, first.Images[0].JPEG); w != 640 || h != 480 {
		t.Fatalf("the analysis must look at the 640px thumbnail, got %dx%d", w, h)
	}
	a := d.Report.PhotoAnalysis
	if a == nil || a.Total != 10 || a.Analyzed != 9 || a.Reused != 0 || a.Missing != 1 || a.Calls != 2 || a.Note != fmt.Sprintf(AnalysisSkipped, 1) {
		t.Fatalf("report = %+v", a)
	}

	w := e.gen.first(writer.FeatureWrite)
	if !strings.Contains(w.Prompt, "1 (파일 이름 01_p01.jpg) 분석: 음식 · 가상 국수 · 점수 4 · 면이 굵음\n") ||
		!strings.Contains(w.Prompt, "2 (파일 이름 02_p02.jpg) 메뉴: 가상 국수(사람이 지정) 분석: 음식(사람 지정) · 가상 국수(사람 지정) · 점수 4 · 면이 굵음\n") ||
		!strings.Contains(w.Prompt, "10 (파일 이름 10_p10.jpg)\n") {
		t.Fatalf("the writer's photo list must carry the analysis:\n%s", w.Prompt)
	}
	if !strings.Contains(w.System, `"분석:"이 붙은 사진은 서버가 미리 살펴본 결과`) {
		t.Fatalf("writer system:\n%s", w.System)
	}
	plan := d.Report.PhotoPlan
	if len(plan) != 9 || plan[0].Source != "analysis" || plan[0].Score != 4 || *plan[0].Menu != "가상 국수" {
		t.Fatalf("photo plan = %+v", plan)
	}

	photos, _ := e.svc.Photos(ctx, owner, r.ReviewID)
	if photos[0].Analysis == nil || photos[0].AnalysisAt == nil || photos[9].Analysis != nil || *photos[0].Effective.Kind != vision.KindFood ||
		photos[0].Effective.MenuBy != vision.ByAnalysis || photos[1].Effective.MenuBy != vision.ByOwner {
		t.Fatalf("photos = %+v", photos[:2])
	}

	/* The second draft reads only the photo left without one. */
	e.gen.analysis = answer(ids[9])
	d = draftOnce(t, e, r.ReviewID)
	if n := e.gen.count(vision.FeatureAnalyze); n != 3 {
		t.Fatalf("analysis calls = %d, want one more for the last photo", n)
	}
	if a := d.Report.PhotoAnalysis; a.Reused != 9 || a.Analyzed != 1 || a.Missing != 0 || a.Calls != 1 || a.Note != "" {
		t.Fatalf("second report = %+v", a)
	}
}

func TestAFailedAnalysisLeavesTheDraftToTheWriter(t *testing.T) {
	e := newEnv(t)
	r, _ := withPhotos(t, e, 3)
	e.gen.fail = errors.New("made-up analysis failure")
	d := draftOnce(t, e, r.ReviewID)
	a := d.Report.PhotoAnalysis
	if a == nil || a.Analyzed != 0 || a.Missing != 3 || a.Calls != 1 || !strings.HasPrefix(a.Note, "사진 분석이 실패해 사진 3장은") {
		t.Fatalf("report = %+v", a)
	}
	if w := e.gen.first(writer.FeatureWrite); w.Prompt == "" || strings.Contains(w.Prompt, "분석:") {
		t.Fatalf("the writer must run without analysis:\n%s", w.Prompt)
	}
	if d.Status != DraftDraft {
		t.Fatalf("draft = %+v", d)
	}
}

func TestTheAnalysisLeavesTodaysCallsToTheDraft(t *testing.T) {
	e := newEnv(t)
	r, _ := withPhotos(t, e, 2)
	e.gen.remaining = compose.MaxCalls
	d := draftOnce(t, e, r.ReviewID)
	if n := e.gen.count(vision.FeatureAnalyze); n != 0 {
		t.Fatalf("analysis calls = %d, want none when only the draft's calls are left", n)
	}
	if a := d.Report.PhotoAnalysis; a.Missing != 2 || a.Note != fmt.Sprintf(AnalysisNoCalls, 2) {
		t.Fatalf("report = %+v", a)
	}
}

func TestMenuBoardsAreReadAtThePreviewSize(t *testing.T) {
	e := newEnv(t)
	r, ids := withPhotos(t, e, 2)
	e.gen.analysis = `{"photos":[{"id":"` + ids[0] + `","kind":"menuboard","menu":null,"confidence":0.95,"score":3,"note":"벽 메뉴판"},` +
		`{"id":"` + ids[1] + `","kind":"food","menu":"가상 국수","confidence":0.9,"score":5,"note":"김이 남"}]}`
	e.gen.menus = `{"photos":[{"id":"` + ids[0] + `","items":[{"name":"가상 국수","price":"9,000원"},{"name":"가상 전","price":"1.2만"},{"name":"가상 회","price":"시가"}],"unreadable":1}]}`
	d := draftOnce(t, e, r.ReviewID)
	m := e.gen.first(vision.FeatureMenuboard)
	if len(m.Images) != 1 || !strings.HasPrefix(m.Images[0].Label, "사진 id "+ids[0]) {
		t.Fatalf("menu board call = %+v", m.Images)
	}
	if w, h := jpegSize(t, m.Images[0].JPEG); w != 1280 || h != 960 {
		t.Fatalf("a menu board must be read at 1280px, got %dx%d", w, h)
	}
	if a := d.Report.PhotoAnalysis; a.MenuBoards != 1 || a.Calls != 2 || a.Analyzed != 2 {
		t.Fatalf("report = %+v", a)
	}
	photos, _ := e.svc.Photos(context.Background(), owner, r.ReviewID)
	got := photos[0].Analysis
	if !got.MenuRead || got.MenuUnreadable != 1 || len(got.MenuItems) != 3 || *got.MenuItems[0].Price != 9000 || *got.MenuItems[1].Price != 12000 ||
		got.MenuItems[2].Price != nil || got.MenuItems[2].Note != "시가" || photos[1].Analysis.MenuRead {
		t.Fatalf("board = %+v", got)
	}

	/* A board already read is not read again. */
	draftOnce(t, e, r.ReviewID)
	if n := e.gen.count(vision.FeatureMenuboard); n != 1 {
		t.Fatalf("menu board calls = %d", n)
	}
}

func TestAnalyzeAgainReadsEveryPhotoOnceMore(t *testing.T) {
	e := newEnv(t)
	r, ids := withPhotos(t, e, 3)
	ctx := context.Background()
	e.gen.analysis = answer(ids...)
	draftOnce(t, e, r.ReviewID)
	if n := e.gen.count(vision.FeatureAnalyze); n != 1 {
		t.Fatalf("calls = %d", n)
	}
	ps, err := e.svc.AnalyzePhotos(ctx, owner, r.ReviewID)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.Analysis != nil || p.AnalysisAt != nil {
			t.Fatalf("the answer must show the analyses cleared: %+v", p)
		}
	}
	e.svc.Wait()
	if n := e.gen.count(vision.FeatureAnalyze); n != 2 {
		t.Fatalf("calls = %d, want one more", n)
	}
	ps, _ = e.svc.Photos(ctx, owner, r.ReviewID)
	if ps[2].Analysis == nil {
		t.Fatalf("photos = %+v", ps)
	}

	if _, err := e.svc.AnalyzePhotos(ctx, stranger, r.ReviewID); code(t, err) != "REVIEW009" {
		t.Fatal("a stranger must not see the review")
	}
	e.gen.remaining = 0
	if _, err := e.svc.AnalyzePhotos(ctx, owner, r.ReviewID); code(t, err) != "REVIEW042" {
		t.Fatal("no calls left must answer REVIEW042")
	}
	e.gen.remaining = analysisCalls(len(ps)) + compose.MaxCalls - 1
	if _, err := e.svc.AnalyzePhotos(ctx, owner, r.ReviewID); code(t, err) != "REVIEW042" {
		t.Fatal("a reanalysis must leave a draft's calls (compose.MaxCalls) or answer REVIEW042")
	}
	e.gen.remaining = analysisCalls(len(ps)) + compose.MaxCalls
	if _, err := e.svc.AnalyzePhotos(ctx, owner, r.ReviewID); err != nil {
		t.Fatalf("enough for the reanalysis and a draft = %v", err)
	}
	e.svc.Wait()
	e.gen.remaining = 50
	e.store.reviews[r.ReviewID].DraftingYn = "Y"
	if _, err := e.svc.AnalyzePhotos(ctx, owner, r.ReviewID); code(t, err) != "REVIEW017" {
		t.Fatal("a drafting review must answer REVIEW017")
	}
	e.store.reviews[r.ReviewID].DraftingYn = "N"
	e.store.reviews[r.ReviewID].Status = StatusConfirmed
	if _, err := e.svc.AnalyzePhotos(ctx, owner, r.ReviewID); code(t, err) != "REVIEW012" {
		t.Fatal("a confirmed review must answer 409 REVIEW012")
	}
}

func TestPhotoPatchSetsTheOwnersKindAndUse(t *testing.T) {
	e := newEnv(t)
	r, ids := withPhotos(t, e, 1)
	ctx := context.Background()
	e.gen.analysis = answer(ids...)
	draftOnce(t, e, r.ReviewID)
	p, err := e.svc.UpdatePhoto(ctx, owner, r.ReviewID, ids[0], PhotoInput{Kind: json.RawMessage(`"interior"`), Use: json.RawMessage(`"OUT"`)})
	if err != nil {
		t.Fatal(err)
	}
	if *p.Kind != vision.KindInterior || *p.Use != UseOut || *p.Effective.Kind != vision.KindInterior || p.Effective.KindBy != vision.ByOwner ||
		p.Effective.Menu != nil {
		t.Fatalf("photo = %+v %+v", p, p.Effective)
	}
	p, err = e.svc.UpdatePhoto(ctx, owner, r.ReviewID, ids[0], PhotoInput{Kind: json.RawMessage(`null`)})
	if err != nil || p.Kind != nil || *p.Use != UseOut || *p.Effective.Kind != vision.KindFood || *p.Effective.Menu != "가상 국수" {
		t.Fatalf("null frees the kind, use stays: %+v %v", p, err)
	}
	for _, bad := range []PhotoInput{{Kind: json.RawMessage(`"dessert"`)}, {Kind: json.RawMessage(`3`)}, {Use: json.RawMessage(`"MAYBE"`)}} {
		if _, err := e.svc.UpdatePhoto(ctx, owner, r.ReviewID, ids[0], bad); code(t, err) != "COMMON400" {
			t.Fatalf("%+v must be 400", bad)
		}
	}

	/* Taking the dish off the menus takes it off the analysis too. */
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{Menus: &[]blocks.Menu{{Name: "가상 만두"}}}); err != nil {
		t.Fatal(err)
	}
	ps, _ := e.svc.Photos(ctx, owner, r.ReviewID)
	if ps[0].Analysis.Menu != nil || ps[0].Effective.Menu != nil {
		t.Fatalf("a dish gone from the menus must leave the analysis: %+v", ps[0].Analysis)
	}
}

/*
A first draft plans its photos from the analysis (T-40bl): the owner's OUT stays out, only the
planned photos go to the writer as images, the plan is in editorReport.plan, and the analysis call
is in the draft's usage with its step and in usageTotal.
*/
func TestADraftPlansItsPhotosAndCountsTheAnalysisInItsUsage(t *testing.T) {
	e := newEnv(t)
	r, ids := withPhotos(t, e, 3)
	ctx := context.Background()
	if _, err := e.svc.UpdatePhoto(ctx, owner, r.ReviewID, ids[2], PhotoInput{Use: json.RawMessage(`"OUT"`)}); err != nil {
		t.Fatal(err)
	}
	e.gen.analysis = `{"photos":[{"id":"` + ids[0] + `","kind":"food","menu":"가상 국수","confidence":0.9,"score":4,"note":"면이 굵음"},` +
		`{"id":"` + ids[1] + `","kind":"exterior","menu":null,"confidence":0.8,"score":5,"note":"간판"},` +
		`{"id":"` + ids[2] + `","kind":"food","menu":"가상 국수","confidence":0.9,"score":5,"note":"면 위"}]}`
	d := draftOnce(t, e, r.ReviewID)

	p := d.Report.Plan
	if p == nil || len(p.Slots) != 2 || p.Slots[0].Kind != blocks.KindExterior || p.Slots[0].Files[0] != "02_p02.jpg" ||
		p.Slots[1].Menu != "가상 국수" || len(p.Unused) != 1 || p.Unused[0].File != "03_p03.jpg" || p.Unused[0].Reason != blocks.ReasonOut {
		t.Fatalf("plan = %+v", p)
	}
	if w := e.gen.first(writer.FeatureWrite); len(w.Images) != 2 || strings.Contains(w.Prompt, "03_p03.jpg") {
		t.Fatalf("the writer gets the planned photos only: %d images\n%s", len(w.Images), w.Prompt)
	}
	u := d.Report.Usage
	if u == nil || u.Calls[0].Step != vision.FeatureAnalyze || u.Total.APICalls != len(e.gen.reqs) {
		t.Fatalf("usage = %+v", u)
	}
	got, err := e.svc.Draft(ctx, owner, r.ReviewID, d.Version)
	if err != nil || got.UsageTotal == nil || got.UsageTotal.APICalls != len(e.gen.reqs) || got.UsageTotal.InputTokens != 100*len(e.gen.reqs) {
		t.Fatalf("usageTotal = %+v, %v", got.UsageTotal, err)
	}
}
