package reviews

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/vision"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* Made-up feedback and rewrite: nothing real. */
const (
	feedback       = "둘째 문단 너무 길어, 국물 얘기 더 해줘"
	rewrittenDraft = `{"title":"다시 쓴 후기","blocks":[{"type":"image","file":"01_front.jpg"},` +
		`{"type":"text","html":"<p>가상 국수 국물이 맑고 그릇이 넓고 하얬어요</p>"}],"feedbackNote":"국물 이야기를 늘렸어요."}`
)

/* drafted is a review with one photo and its first generated draft. */
func drafted(t *testing.T, e env) Review {
	t.Helper()
	r := create(t, e, "N")
	ctx := context.Background()
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes))); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	return r
}

func TestFeedbackRewritesTheOwnerEditIntoTheNextVersion(t *testing.T) {
	e := newEnv(t)
	r := drafted(t, e)
	ctx := context.Background()
	edit := []blocks.Block{{Type: blocks.TypeImage, File: "01_front.jpg"}, {Type: blocks.TypeText, HTML: "<p>주인이 고친 지어낸 문단이에요</p>"}}
	if _, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: "주인이 고친 제목", Blocks: edit}); err != nil {
		t.Fatal(err)
	}
	v1, _ := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	e.gen.draft, e.gen.reqs = rewrittenDraft, nil
	got, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: "  " + feedback + "\n"})
	if err != nil || got.DraftingYn != "Y" {
		t.Fatalf("revise = %+v, %v", got, err)
	}
	e.svc.Wait()
	w := e.gen.reqs[0]
	if w.Feature != writer.FeatureFeedback || w.Model != "model-small" || !strings.Contains(w.Prompt, "> "+feedback+"\n") ||
		!strings.Contains(w.Prompt, "주인이 고친 지어낸 문단이에요") || !strings.Contains(w.Prompt, "주인이 고친 제목") || !strings.Contains(w.Prompt, "규칙이 이긴다") {
		t.Fatalf("feedback request %s %s:\n%s", w.Feature, w.Model, w.Prompt)
	}
	review, _ := e.svc.Get(ctx, owner, r.ReviewID)
	if review.DraftingYn != "N" || review.DraftError != nil || review.LatestDraft == nil || *review.LatestDraft != 2 {
		t.Fatalf("review = %+v", review)
	}
	v2, err := e.svc.Draft(ctx, owner, r.ReviewID, 2)
	if err != nil {
		t.Fatal(err)
	}
	of := v2.Report.OwnerFeedback
	if v2.Status != DraftDraft || v2.Title != "다시 쓴 후기" || v2.Report.EditedByOwner || of == nil || of.FromVersion != 1 || of.Feedback != feedback ||
		of.WriterNote != "국물 이야기를 늘렸어요." || len(of.Chain) != 0 || of.LatestVersion != 1 || of.Branched {
		t.Fatalf("v2 = %+v, ownerFeedback = %+v", v2, of)
	}
	if u := v2.Report.Usage; u == nil || len(u.Calls) == 0 || u.Calls[0].Step != writer.FeatureFeedback || u.Total.OutputTokens == 0 ||
		v2.UsageTotal == nil || v2.UsageTotal.OutputTokens != u.Total.OutputTokens {
		t.Fatalf("the feedback call must be in the version's usage and usageTotal: %+v, %+v", v2.Report.Usage, v2.UsageTotal)
	}
	list, _ := e.svc.Drafts(ctx, owner, r.ReviewID)
	if len(list) != 2 || list[1].OwnerFeedback == nil || list[1].OwnerFeedback.FromVersion != 1 || list[1].OwnerFeedback.Feedback != feedback ||
		list[0].OwnerFeedback != nil {
		t.Fatalf("the list must carry each version's feedback: %+v", list)
	}
	if s := feedbackSummary(&compose.OwnerFeedback{FromVersion: 2, Feedback: strings.Repeat("가", MaxFeedback)}); s.Feedback != strings.Repeat("가", FeedbackSummaryChars) {
		t.Fatalf("summary = %q", s.Feedback)
	}
	again, _ := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	a, _ := json.Marshal(again)
	b, _ := json.Marshal(v1)
	if string(a) != string(b) || again.Report.OwnerFeedback != nil {
		t.Fatalf("v1 must stay as it was:\n%s\n%s", a, b)
	}
}

/*
A feedback on a version made by feedback carries the feedbacks before it, oldest first, to the
writer and to the editor (T-40cs), and a feedback on an older version says it branched off and
carries only that version's chain. Made-up feedbacks only.
*/
func TestFeedbackCarriesTheChainAndMarksABranch(t *testing.T) {
	e := newEnv(t)
	r := drafted(t, e)
	ctx := context.Background()
	revise := func(version int, text string) Draft {
		t.Helper()
		e.gen.draft, e.gen.reqs = rewrittenDraft, nil
		if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, version, FeedbackInput{Feedback: text}); err != nil {
			t.Fatal(err)
		}
		e.svc.Wait()
		review, _ := e.svc.Get(ctx, owner, r.ReviewID)
		d, err := e.svc.Draft(ctx, owner, r.ReviewID, *review.LatestDraft)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	v2 := revise(1, "지어낸 첫 의견: 생선 이름은 지어낸 도미")
	v3 := revise(v2.Version, "지어낸 둘째 의견: 마무리를 짧게")
	var w llm.Request
	var rest []llm.Request
	for _, q := range e.gen.reqs {
		switch q.Feature {
		case writer.FeatureFeedback:
			w = q
		case writer.FeatureRevise, writer.FeatureMenus, editor.FeatureReview:
			rest = append(rest, q)
		}
	}
	first, second := strings.Index(w.Prompt, "> 지어낸 첫 의견"), strings.Index(w.Prompt, "> 지어낸 둘째 의견")
	if first < 0 || second < first || !strings.Contains(w.Prompt, "(이번 의견)") || !strings.Contains(w.Prompt, writer.OwnerFeedbackFacts) {
		t.Fatalf("the writer reads the chain oldest first:\n%s", w.Prompt)
	}
	if len(rest) == 0 {
		t.Fatal("the editor reviewed the rewrite")
	}
	for _, q := range rest {
		if !strings.Contains(q.Prompt, "> 지어낸 첫 의견") || !strings.Contains(q.Prompt, "> 지어낸 둘째 의견") {
			t.Fatalf("%s reads the chain too:\n%s", q.Feature, q.Prompt)
		}
	}
	of := v3.Report.OwnerFeedback
	if of.FromVersion != v2.Version || len(of.Chain) != 1 || of.Chain[0].Version != v2.Version || of.Chain[0].Feedback != "지어낸 첫 의견: 생선 이름은 지어낸 도미" ||
		of.Branched || of.LatestVersion != v2.Version {
		t.Fatalf("v3 ownerFeedback = %+v", of)
	}
	v4 := revise(1, "지어낸 셋째 의견")
	for _, q := range e.gen.reqs {
		if strings.Contains(q.Prompt, "지어낸 첫 의견") || strings.Contains(q.Prompt, "지어낸 둘째 의견") {
			t.Fatalf("a branch from v1 carries only v1's chain:\n%s", q.Prompt)
		}
	}
	of = v4.Report.OwnerFeedback
	if !of.Branched || of.LatestVersion != v3.Version || of.FromVersion != 1 || len(of.Chain) != 0 ||
		of.BranchNote != fmt.Sprintf(compose.BranchedNote, v3.Version, 1) {
		t.Fatalf("v4 ownerFeedback = %+v", of)
	}
}

func TestFeedbackRefusesLikeADraft(t *testing.T) {
	e := newEnv(t)
	r := drafted(t, e)
	ctx := context.Background()
	e.gen.reqs = nil
	for name, c := range map[string]struct {
		a       Actor
		version int
		text    string
		want    string
	}{
		"stranger":   {a: stranger, version: 1, text: feedback, want: "REVIEW009"},
		"empty":      {a: owner, version: 1, text: " \n ", want: "COMMON400"},
		"too long":   {a: owner, version: 1, text: strings.Repeat("가", MaxFeedback+1), want: "COMMON400"},
		"no version": {a: owner, version: 9, text: feedback, want: "REVIEW011"},
	} {
		if _, err := e.svc.ReviseDraft(ctx, c.a, r.ReviewID, c.version, FeedbackInput{Feedback: c.text}); code(t, err) != c.want {
			t.Fatalf("%s must answer %s", name, c.want)
		}
	}
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: strings.Repeat("가", MaxFeedback)}); err != nil {
		t.Fatalf("1000 characters are allowed: %v", err)
	}
	e.svc.Wait()

	e.gen.notReady = llm.ErrNoAPIKey
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); code(t, err) != "LLM002" {
		t.Fatal("not ready must answer LLM002")
	}
	e.gen.notReady = nil
	e.store.guide = nil
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); code(t, err) != "REVIEW016" {
		t.Fatal("no approved guide must answer REVIEW016")
	}
	e.store.guide = &Guide{Version: 2, Content: "가이드"}
	e.gen.remaining = compose.MaxCalls - 1
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); code(t, err) != "REVIEW018" {
		t.Fatal("too few calls must answer REVIEW018")
	}
	e.gen.remaining = 50
	e.gen.gate = make(chan struct{})
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); code(t, err) != "REVIEW017" {
		t.Fatal("a second run must answer REVIEW017")
	}
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); code(t, err) != "REVIEW017" {
		t.Fatal("a draft while feedback runs must answer REVIEW017")
	}
	close(e.gen.gate)
	e.svc.Wait()
	e.gen.gate = nil

	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); code(t, err) != "REVIEW012" {
		t.Fatal("a confirmed review must answer REVIEW012")
	}
}

func TestFeedbackOnANonDraftVersionIsRefused(t *testing.T) {
	e := newEnv(t)
	r := drafted(t, e)
	e.store.drafts[r.ReviewID][0].Status = DraftConfirmed
	if _, err := e.svc.ReviseDraft(context.Background(), owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); code(t, err) != "REVIEW012" {
		t.Fatal("a version that is not a DRAFT must answer REVIEW012")
	}
}

func TestFailedFeedbackMakesNoVersion(t *testing.T) {
	e := newEnv(t)
	r := drafted(t, e)
	ctx := context.Background()
	e.gen.draft = "JSON이 아닌 답"
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	got, _ := e.svc.Get(ctx, owner, r.ReviewID)
	if got.DraftingYn != "N" || got.DraftError == nil || *got.DraftError != compose.MsgUnreadable || len(e.store.drafts[r.ReviewID]) != 1 {
		t.Fatalf("review = %+v, versions = %d", got, len(e.store.drafts[r.ReviewID]))
	}
	if u := got.FailedUsage; u == nil || len(u.Calls) == 0 || u.Calls[len(u.Calls)-1].Step != writer.FeatureFeedback || u.Total.OutputTokens == 0 {
		t.Fatalf("the failed run's calls must be kept: %+v", got.FailedUsage)
	}
	e.gen.draft = rewrittenDraft
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	if got, _ = e.svc.Get(ctx, owner, r.ReviewID); got.DraftError != nil || got.FailedUsage != nil {
		t.Fatalf("a run that saved a version drops the failed one's calls: %+v", got.FailedUsage)
	}
	if _, err := e.files.Get(ctx, FailedUsageKey(r.ReviewID)); err == nil {
		t.Fatal("the failed run's file must be gone")
	}
}

func TestReviseRouteStartsTheRun(t *testing.T) {
	e := newEnv(t)
	r := drafted(t, e)
	e.gen.draft = rewrittenDraft
	router := chi.NewRouter()
	(&Handler{svc: e.svc, members: memberSet{owner.ID: true}}).Routes(router)
	srv := authheader.Optional(router)
	post := func(version, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/reviews/"+r.ReviewID+"/drafts/"+version+"/revise", strings.NewReader(body))
		req.Header.Set(authheader.HeaderUserID, owner.ID)
		req.Header.Set(authheader.HeaderUserRole, "USER")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	if rec := post("x", `{"feedback":"가"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("bad version = %d", rec.Code)
	}
	if rec := post("1", `{"feedback":""}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty feedback = %d", rec.Code)
	}
	rec := post("1", `{"feedback":"`+feedback+`"}`)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"draftingYn":"Y"`) {
		t.Fatalf("revise = %d %s", rec.Code, rec.Body)
	}
	e.svc.Wait()
	if len(e.store.drafts[r.ReviewID]) != 2 {
		t.Fatalf("versions = %d", len(e.store.drafts[r.ReviewID]))
	}
}

/*
A version rewritten from feedback analyses the photos still without one first, like a first draft:
the analysis goes to the writer, into photoAnalysis and into the version's usage, and the owner's
tag wins over the analysis in the saved photo plan.
*/
func TestFeedbackAnalysesThePhotosFirstAndTheOwnersTagWins(t *testing.T) {
	e := newEnv(t)
	r, ids := withPhotos(t, e, 2)
	ctx := context.Background()
	draftOnce(t, e, r.ReviewID)
	if _, err := e.svc.UpdatePhoto(ctx, owner, r.ReviewID, ids[1], PhotoInput{Menu: json.RawMessage(`"` + blocks.NoMenu + `"`)}); err != nil {
		t.Fatal(err)
	}
	e.gen.analysis, e.gen.draft, e.gen.reqs = answer(ids...), rewrittenDraft, nil
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	if n := e.gen.count(vision.FeatureAnalyze); n != 1 {
		t.Fatalf("analysis calls = %d, want 1 before the rewrite", n)
	}
	w := e.gen.first(writer.FeatureFeedback)
	if !strings.Contains(w.Prompt, "1 (파일 이름 01_p01.jpg) 분석: 음식 · 가상 국수 · 점수 4 · 면이 굵음\n") {
		t.Fatalf("the feedback writer must get the analysis:\n%s", w.Prompt)
	}
	v2, err := e.svc.Draft(ctx, owner, r.ReviewID, 2)
	if err != nil {
		t.Fatal(err)
	}
	rep := v2.Report
	if a := rep.PhotoAnalysis; a == nil || a.Analyzed != 2 || a.Calls != 1 || a.Missing != 0 {
		t.Fatalf("photoAnalysis = %+v", a)
	}
	if rep.Usage == nil || len(rep.Usage.Calls) == 0 || rep.Usage.Calls[0].Step != vision.FeatureAnalyze {
		t.Fatalf("usage must start with the analysis call: %+v", rep.Usage)
	}
	plan := rep.PhotoPlan
	if len(plan) != 2 || *plan[0].Menu != "가상 국수" || plan[1].File != "02_p02.jpg" || plan[1].Menu != nil {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestDraftJSONAlwaysHasOwnerFeedback(t *testing.T) {
	b, err := json.Marshal(Draft{ReviewID: "r", Version: 1})
	if err != nil || !strings.Contains(string(b), `"ownerFeedback":null`) {
		t.Fatalf("draft json = %s, err = %v", b, err)
	}
}
