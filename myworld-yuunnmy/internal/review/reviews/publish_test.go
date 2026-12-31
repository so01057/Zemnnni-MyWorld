package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

/* publication is the review's row as Postgres would hold it. The caller holds mu. */
func (m *memStore) publication(id string) publication {
	r, p := m.reviews[id], m.claims[id]
	p.status, p.scheduledAt, p.publishedAt, p.publishedBy = r.Status, r.ScheduledAt, r.PublishedAt, r.PublishedBy
	return p
}

func (m *memStore) keep(id string, p publication) {
	r := m.reviews[id]
	r.Status, r.ScheduledAt, r.PublishedAt, r.PublishedBy = p.status, p.scheduledAt, p.publishedAt, p.publishedBy
	m.claims[id] = p
}

/* settled is a copy of the review as a read gives it. */
func (m *memStore) settled(id string) Review {
	r := *m.reviews[id]
	r.setPublication(m.publication(id), now())
	return r
}

func (m *memStore) change(id string, f func(publication, time.Time) (publication, error)) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	at := now()
	p, err := f(m.publication(id), at)
	if err == nil {
		m.keep(id, p)
	}
	return at, err
}

func (m *memStore) ClaimPublish(_ context.Context, id, _ string) (time.Time, error) {
	return m.change(id, publication.claim)
}

func (m *memStore) MarkPublished(_ context.Context, id, _ string) error {
	_, err := m.change(id, publication.mark)
	return err
}

func (m *memStore) UnmarkPublished(_ context.Context, id, _ string) error {
	_, err := m.change(id, func(p publication, at time.Time) (publication, error) {
		saved := false
		for _, r := range m.results {
			saved = saved || (r.ReviewID == id && r.Result == ResultSaved)
		}
		return p.unmark(saved, at)
	})
	return err
}

func (m *memStore) PublishDue(context.Context) (int64, error) {
	return 0, errors.New("the daily write is tested against Postgres")
}

/* backdate moves the review's claim to d ago. */
func (m *memStore) backdate(id string, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.publication(id)
	p.claimedAt = new(now().Add(-d))
	m.keep(id, p)
}

var noon = time.Date(2026, 5, 17, 12, 0, 0, 0, post.KST)

func TestAScheduleIsPublishedFromItsTimeOn(t *testing.T) {
	p := publication{status: StatusScheduled, scheduledAt: &noon}
	if got := p.at(noon.Add(-time.Second)); got != p {
		t.Fatalf("a second before = %+v", got)
	}
	for _, at := range []time.Time{noon, noon.Add(time.Hour)} {
		got := p.at(at)
		if got.status != StatusPublished || !got.publishedAt.Equal(noon) || *got.publishedBy != PublishedBySchedule {
			t.Fatalf("at %s = %+v", at, got)
		}
	}
}

func TestAClaimHoldsTenMinutesAndItsLossIsRemembered(t *testing.T) {
	p, err := publication{status: StatusSaved}.claim(noon)
	if err != nil || p.status != StatusSaved || p.publishUnknown(noon) {
		t.Fatalf("claim = %+v, %v", p, err)
	}
	last := noon.Add(PublishClaimFor - time.Second)
	if _, err := p.claim(last); err != ErrPublishClaimed || p.publishUnknown(last) {
		t.Fatalf("a second before it runs out: %v", err)
	}
	if _, err := p.unmark(false, last); err != ErrPublishClaimed {
		t.Fatalf("nothing is taken back while an app publishes: %v", err)
	}
	out := noon.Add(PublishClaimFor)
	if !p.publishUnknown(out) {
		t.Fatal("a claim that ran out without a word leaves the outcome unknown")
	}
	again, err := p.claim(out)
	if err != nil || !again.publishUnknown(out) {
		t.Fatalf("the next claim is given and the first one's outcome stays unknown: %+v, %v", again, err)
	}
	if failed, err := again.report(ResultFailed, nil, out); err != nil || failed.claimedAt != nil || !failed.publishUnknown(out) {
		t.Fatalf("a failed second try says nothing of the first: %+v, %v", failed, err)
	}
	if failed, err := p.report(ResultFailed, nil, out); err != nil || failed.publishUnknown(out) {
		t.Fatalf("a late FAILED of the only try settles it: %+v, %v", failed, err)
	}
	if saved, err := p.report(ResultSaved, nil, noon); err != nil || !saved.claimed(noon) {
		t.Fatalf("SAVED is no outcome of a publish, the claim stays: %+v, %v", saved, err)
	}
	for name, f := range map[string]func() (publication, error){
		"PUBLISHED": func() (publication, error) { return again.report(ResultPublished, nil, out) },
		"SCHEDULED": func() (publication, error) { return again.report(ResultScheduled, new(out.Add(time.Hour)), out) },
		"mark":      func() (publication, error) { return again.mark(out) },
		"unmark":    func() (publication, error) { return again.unmark(true, out.Add(PublishClaimFor)) },
	} {
		if got, err := f(); err != nil || got.publishUnknown(out.Add(time.Hour)) || got.claimedAt != nil {
			t.Fatalf("%s settles it: %+v, %v", name, got, err)
		}
	}
}

func TestNextPublishDueIsOncePerDay(t *testing.T) {
	due := time.Date(2026, 5, 17, publishDueHour, 0, 0, 0, post.KST)
	for at, want := range map[time.Time]time.Time{
		due.Add(-time.Minute): due,
		due:                   due.AddDate(0, 0, 1),
		due.Add(time.Minute):  due.AddDate(0, 0, 1),
		/* 20:00 UTC on the 16th is already 05:00 on the 17th in Korea. */
		time.Date(2026, 5, 16, 20, 0, 0, 0, time.UTC): due.AddDate(0, 0, 1),
	} {
		if got := nextPublishDue(at); !got.Equal(want) {
			t.Errorf("after %s = %s, want %s", at, got, want)
		}
	}
}

func scheduled(at time.Time) SaveResultInput {
	return SaveResultInput{DraftVersion: 1, Result: ResultScheduled, AppVersion: "0.2.0", ScheduledAt: new(at.Format(time.RFC3339))}
}

/* oldReport is a report as the apps up to 0.1.15 send it. */
func oldReport(result string) SaveResultInput {
	return SaveResultInput{DraftVersion: 1, Result: result, AppVersion: "0.1.15"}
}

var publishedReport = SaveResultInput{DraftVersion: 1, Result: ResultPublished, AppVersion: "0.2.0"}

/*
TestEveryWriteIsRefusedOnceConfirmed walks every write of the owner's API over every status from
CONFIRMED on: 409 REVIEW012 each time and the draft unchanged, while the review, its drafts and its
photos still open, the export goes only before the post is out, and the delete works.
*/
func TestEveryWriteIsRefusedOnceConfirmed(t *testing.T) {
	ctx := context.Background()
	report := func(in func() SaveResultInput) func(env, string) error {
		return func(e env, id string) error { _, err := e.svc.ReportSave(ctx, owner, id, in()); return err }
	}
	for name, c := range map[string]struct {
		status, export string
		put            func(e env, id string) error
	}{
		"confirmed": {StatusConfirmed, "", func(env, string) error { return nil }},
		"saved":     {StatusSaved, "", report(func() SaveResultInput { return oldReport(ResultSaved) })},
		"scheduled": {StatusScheduled, "REVIEW028", report(func() SaveResultInput { return scheduled(time.Now().Add(time.Hour)) })},
		"schedule passed": {StatusPublished, "REVIEW028",
			report(func() SaveResultInput { return scheduled(time.Now().Add(-time.Hour)) })},
		"published": {StatusPublished, "REVIEW028", report(func() SaveResultInput { return publishedReport })},
		"marked": {StatusPublished, "REVIEW028",
			func(e env, id string) error { _, err := e.svc.MarkPublished(ctx, owner, id); return err }},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			id := confirmed(t, e, "N").ReviewID
			/* A second version, still a DRAFT, so a refusal is the review's and not the version's. */
			d := e.store.drafts[id][0]
			d.Version, d.Status = 2, DraftDraft
			e.store.drafts[id] = append(e.store.drafts[id], d)
			if err := c.put(e, id); err != nil {
				t.Fatal(err)
			}
			got, err := e.svc.Get(ctx, owner, id)
			if err != nil || got.Status != c.status || len(got.Photos) != 2 {
				t.Fatalf("review = %+v, %v", got, err)
			}
			before, _ := json.Marshal(e.store.drafts[id])
			photo := got.Photos[0].PhotoID
			points := Input{Points: &[]string{"x"}}
			for write, f := range map[string]func() (any, error){
				"input":       func() (any, error) { return e.svc.Update(ctx, owner, id, points) },
				"admin input": func() (any, error) { return e.svc.Update(ctx, admin, id, points) },
				"add photo":   func() (any, error) { return e.svc.AddPhotos(ctx, owner, id, files(part("a.jpg", jpegBytes))) },
				"order":       func() (any, error) { return e.svc.Reorder(ctx, owner, id, []string{photo}) },
				"photo":       func() (any, error) { return e.svc.UpdatePhoto(ctx, owner, id, photo, PhotoInput{Use: []byte(`"OUT"`)}) },
				"analyze":     func() (any, error) { return e.svc.AnalyzePhotos(ctx, owner, id) },
				"drop photo":  func() (any, error) { return nil, e.svc.DeletePhoto(ctx, owner, id, photo) },
				"new draft":   func() (any, error) { return e.svc.StartDraft(ctx, owner, id) },
				"edit draft":  func() (any, error) { return e.svc.UpdateDraft(ctx, owner, id, 2, DraftInput{Title: "x"}) },
				"revise":      func() (any, error) { return e.svc.ReviseDraft(ctx, owner, id, 2, FeedbackInput{Feedback: "짧게"}) },
				"confirm":     func() (any, error) { return e.svc.Confirm(ctx, owner, id, 2) },
				"drop draft":  func() (any, error) { return e.svc.DeleteDraft(ctx, owner, id, 2) },
			} {
				if _, err := f(); err == nil || code(t, err) != "REVIEW012" {
					t.Errorf("%s = %v, want REVIEW012", write, err)
				}
			}
			if after, _ := json.Marshal(e.store.drafts[id]); string(after) != string(before) || len(e.store.photos[id]) != 2 {
				t.Fatal("the drafts and the photos must be as they were")
			}
			if _, err := e.svc.Draft(ctx, owner, id, 1); err != nil {
				t.Fatalf("the draft still opens: %v", err)
			}
			if _, _, err := e.svc.PhotoData(ctx, owner, id, photo); err != nil {
				t.Fatalf("the photo still opens: %v", err)
			}
			if _, err := e.svc.Export(ctx, owner, id); (c.export == "") != (err == nil) || (err != nil && code(t, err) != c.export) {
				t.Fatalf("export = %v, want %q", err, c.export)
			}
			if _, err := e.svc.DeleteReview(ctx, owner, id); err != nil {
				t.Fatalf("the review can be deleted: %v", err)
			}
		})
	}
}

func TestReportsOfAScheduleAndAPublish(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	report := func(id string, in SaveResultInput) (SaveResult, error) { return e.svc.ReportSave(ctx, owner, id, in) }
	later := time.Now().Add(48 * time.Hour)
	timed := func(result, at string) SaveResultInput {
		return SaveResultInput{DraftVersion: 1, Result: result, AppVersion: "0.2.0", ScheduledAt: &at}
	}

	open := create(t, e, "N")
	for name, in := range map[string]SaveResultInput{
		"no time":        oldReport(ResultScheduled),
		"no offset":      timed(ResultScheduled, "2026-05-17T09:00:00"),
		"far off":        scheduled(time.Now().Add(maxScheduleAhead + time.Hour)),
		"time on SAVED":  timed(ResultSaved, later.Format(time.RFC3339)),
		"time on FAILED": timed(ResultFailed, later.Format(time.RFC3339)),
	} {
		var re *response.Error
		if _, err := report(open.ReviewID, in); !errors.As(err, &re) || re.Status != http.StatusBadRequest || re.Fields["scheduledAt"] == "" {
			t.Errorf("%s = %v, want 400 on scheduledAt", name, err)
		}
	}
	if _, err := report(open.ReviewID, scheduled(later)); code(t, err) != "REVIEW028" {
		t.Fatal("a review that is not confirmed takes no report")
	}

	r := confirmed(t, e, "N")
	for i := range 2 {
		res, err := report(r.ReviewID, scheduled(later))
		if err != nil || res.ReviewStatus != StatusScheduled || res.ScheduledAt == nil || res.ScheduledAt.Unix() != later.Unix() {
			t.Fatalf("schedule %d = %+v, %v", i, res, err)
		}
	}
	for name, in := range map[string]SaveResultInput{"other time": scheduled(later.Add(time.Hour)), "PUBLISHED": publishedReport,
		"old SAVED": oldReport(ResultSaved), "old FAILED": oldReport(ResultFailed)} {
		if _, err := report(r.ReviewID, in); err == nil || code(t, err) != "REVIEW028" {
			t.Fatalf("%s on a scheduled review = %v", name, err)
		}
	}
	got, _ := e.svc.Get(ctx, owner, r.ReviewID)
	if got.Status != StatusScheduled || got.ScheduledAt.Unix() != later.Unix() || got.PublishedAt != nil || got.PublishedBy != nil {
		t.Fatalf("scheduled = %+v", got)
	}

	/* The schedule passes: it reads as published by it, and lists under the new status only. */
	past := now().Add(-time.Minute).Truncate(time.Second)
	e.store.reviews[r.ReviewID].ScheduledAt = &past
	got, _ = e.svc.Get(ctx, owner, r.ReviewID)
	if got.Status != StatusPublished || !got.PublishedAt.Equal(past) || *got.PublishedBy != PublishedBySchedule || !got.ScheduledAt.Equal(past) {
		t.Fatalf("passed = %+v", got)
	}
	if res, err := report(r.ReviewID, scheduled(past)); err != nil || res.ReviewStatus != StatusPublished {
		t.Fatalf("the same report after the time = %+v, %v", res, err)
	}

	p := confirmed(t, e, "N")
	for i := range 2 {
		if res, err := report(p.ReviewID, publishedReport); err != nil || res.ReviewStatus != StatusPublished {
			t.Fatalf("publish %d = %+v, %v", i, res, err)
		}
	}
	first := *e.store.reviews[p.ReviewID].PublishedAt
	if _, err := e.svc.MarkPublished(ctx, owner, p.ReviewID); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.svc.Get(ctx, owner, p.ReviewID); *got.PublishedBy != PublishedByApp || !got.PublishedAt.Equal(first) || got.ScheduledAt != nil {
		t.Fatalf("a repeat or a mark leaves the app's publish as it is: %+v", got)
	}
}

func TestMarkAndUnmark(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	open := create(t, e, "N")
	for name, f := range map[string]func(context.Context, Actor, string) (Review, error){"mark": e.svc.MarkPublished, "unmark": e.svc.UnmarkPublished} {
		if _, err := f(ctx, owner, open.ReviewID); err == nil || code(t, err) != "REVIEW028" {
			t.Fatalf("%s before the confirm = %v", name, err)
		}
		if _, err := f(ctx, stranger, open.ReviewID); err == nil || code(t, err) != "REVIEW009" {
			t.Fatalf("%s of someone else's = %v", name, err)
		}
	}
	r := confirmed(t, e, "N")
	got, err := e.svc.MarkPublished(ctx, owner, r.ReviewID)
	if err != nil || got.Status != StatusPublished || *got.PublishedBy != PublishedByManual || got.PublishedAt == nil {
		t.Fatalf("mark = %+v, %v", got, err)
	}
	for range 2 {
		if got, err = e.svc.UnmarkPublished(ctx, owner, r.ReviewID); err != nil || got.Status != StatusConfirmed || got.PublishedAt != nil || got.PublishedBy != nil {
			t.Fatalf("never saved goes back to CONFIRMED: %+v, %v", got, err)
		}
	}
	for _, in := range []SaveResultInput{oldReport(ResultSaved), scheduled(time.Now().Add(time.Hour))} {
		if _, err := e.svc.ReportSave(ctx, owner, r.ReviewID, in); err != nil {
			t.Fatal(err)
		}
	}
	if got, err = e.svc.UnmarkPublished(ctx, owner, r.ReviewID); err != nil || got.Status != StatusSaved || got.ScheduledAt != nil {
		t.Fatalf("a saved one goes back to SAVED: %+v, %v", got, err)
	}
	if x, err := e.svc.Export(ctx, owner, r.ReviewID); err != nil || x.Status != StatusSaved {
		t.Fatalf("and exports again: %+v, %v", x, err)
	}
}

func TestPublishEndpoints(t *testing.T) {
	e := newEnv(t)
	r := confirmed(t, e, "N")
	router := chi.NewRouter()
	NewHandler(e.svc, memberSet{owner.ID: true, stranger.ID: true}).Routes(router)
	srv := authheader.Optional(router)
	do := func(user, method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set(authheader.HeaderUserID, user)
		req.Header.Set(authheader.HeaderUserRole, "USER")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body, want)
		}
		return rec.Body.String()
	}
	base := "/reviews/" + r.ReviewID
	list := func(want ...string) {
		t.Helper()
		body := do(owner.ID, http.MethodGet, "/reviews?status=CONFIRMED,SAVED,SCHEDULED,PUBLISHED", "", http.StatusOK)
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Fatalf("list = %s, want %s", body, w)
			}
		}
	}
	list(`"status":"CONFIRMED"`, `"scheduledAt":null`, `"publishedAt":null`, `"publishedBy":null`, `"publishUnknownYn":"N"`)

	do("nobody", http.MethodPost, base+"/publish-claims", "", http.StatusForbidden)
	do(stranger.ID, http.MethodPost, base+"/publish-claims", "", http.StatusNotFound)
	var claim struct{ Data PublishClaim }
	if err := json.Unmarshal([]byte(do(owner.ID, http.MethodPost, base+"/publish-claims", "", http.StatusCreated)), &claim); err != nil ||
		claim.Data.ReviewID != r.ReviewID || claim.Data.ExpiresAt.Sub(claim.Data.ClaimedAt) != PublishClaimFor {
		t.Fatalf("claim = %+v, %v", claim, err)
	}
	if body := do(owner.ID, http.MethodPost, base+"/publish-claims", "", http.StatusConflict); !strings.Contains(body, "REVIEW050") {
		t.Fatalf("a held review = %s", body)
	}
	list(`"publishUnknownYn":"N"`)
	e.store.backdate(r.ReviewID, PublishClaimFor)
	list(`"status":"CONFIRMED"`, `"publishUnknownYn":"Y"`)
	do(owner.ID, http.MethodDelete, base+"/published", "", http.StatusOK)
	list(`"publishUnknownYn":"N"`)

	do(owner.ID, http.MethodPost, base+"/save-results",
		`{"draftVersion":1,"result":"SCHEDULED","scheduledAt":"`+time.Now().Add(time.Hour).UTC().Format(time.RFC3339)+`","appVersion":"0.2.0"}`, http.StatusOK)
	list(`"status":"SCHEDULED"`, `+09:00","publishedAt":null`)
	if body := do(owner.ID, http.MethodPost, base+"/publish-claims", "", http.StatusConflict); !strings.Contains(body, "REVIEW028") {
		t.Fatalf("a scheduled review = %s", body)
	}
	if body := do(owner.ID, http.MethodPost, base+"/published", "", http.StatusOK); !strings.Contains(body, `"publishedBy":"MANUAL"`) {
		t.Fatalf("mark = %s", body)
	}
	list(`"status":"PUBLISHED"`)
}

func TestOneOfManyClaimsWins(t *testing.T) {
	e := newEnv(t)
	r := confirmed(t, e, "N")
	var wg sync.WaitGroup
	errs := make([]error, 20)
	for i := range errs {
		wg.Go(func() { _, errs[i] = e.svc.ClaimPublish(context.Background(), owner, r.ReviewID) })
	}
	wg.Wait()
	won := 0
	for _, err := range errs {
		if err == nil {
			won++
		} else if code(t, err) != "REVIEW050" {
			t.Fatal(err)
		}
	}
	if won != 1 {
		t.Fatalf("%d claims were given", won)
	}
}
