package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

/* publication is the review's row as Postgres would hold it. The caller holds mu. */
func (m *memStore) publication(id string) publication {
	r := m.reviews[id]
	return publication{standing: standing{r.Status, r.ScheduledAt, r.PublishedAt, r.PublishedBy}, claims: m.claims[id]}
}

func (m *memStore) keep(id string, p publication) {
	r := m.reviews[id]
	r.Status, r.ScheduledAt, r.PublishedAt, r.PublishedBy = p.status, p.scheduledAt, p.publishedAt, p.publishedBy
	m.claims[id] = p.claims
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

func (m *memStore) ClaimPublish(_ context.Context, id, claimID, _ string) (time.Time, error) {
	return m.change(id, func(p publication, at time.Time) (publication, error) { return p.claim(claimID, at) })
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
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dueAt = append(m.dueAt, now())
	return 0, nil
}

/* backdate moves the review's last claim to d ago. */
func (m *memStore) backdate(id string, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	claims := m.claims[id]
	claims[len(claims)-1].claimedAt = now().Add(-d)
}

var noon = time.Date(2026, 5, 17, 12, 0, 0, 0, post.KST)

func TestAScheduleIsPublishedFromItsTimeOn(t *testing.T) {
	p := publication{standing: standing{status: StatusScheduled, scheduledAt: &noon}}
	if got := p.at(noon.Add(-time.Second)); got.standing != p.standing {
		t.Fatalf("a second before = %+v", got)
	}
	for _, at := range []time.Time{noon, noon.Add(time.Hour)} {
		got := p.at(at)
		if got.status != StatusPublished || !got.publishedAt.Equal(noon) || *got.publishedBy != PublishedBySchedule {
			t.Fatalf("at %s = %+v", at, got)
		}
	}
}

/*
play is a review whose publishing state is moved one step after another, as time goes by. Each step
is checked to leave the state it started from alone, since the store compares the two.
*/
type play struct {
	t   *testing.T
	p   publication
	now time.Time
}

func newPlay(t *testing.T) *play {
	return &play{t: t, p: publication{standing: standing{status: StatusConfirmed}}, now: noon}
}

func (y *play) step(want error, f func(publication) (publication, error)) *play {
	y.t.Helper()
	before := slices.Clone(y.p.claims)
	p, err := f(y.p)
	if err != want {
		y.t.Fatalf("err = %v, want %v", err, want)
	}
	if !slices.Equal(before, y.p.claims) {
		y.t.Fatal("a change must not write into the state it was given")
	}
	if err == nil {
		y.p = p
	}
	return y
}

func (y *play) claim(id string) *play {
	y.t.Helper()
	return y.step(nil, func(p publication) (publication, error) { return p.claim(id, y.now) })
}

func (y *play) held() *play {
	y.t.Helper()
	return y.step(ErrPublishClaimed, func(p publication) (publication, error) { return p.claim("no", y.now) })
}

/* says reports result with the claim id, or with none when it is empty. A schedule is for an hour later. */
func (y *play) says(id, result string) *play {
	y.t.Helper()
	return y.saysOr(nil, id, result)
}

func (y *play) saysOr(want error, id, result string) *play {
	y.t.Helper()
	var claimID *string
	if id != "" {
		claimID = &id
	}
	var at *time.Time
	if result == ResultScheduled {
		at = new(y.now.Add(time.Hour))
	}
	return y.step(want, func(p publication) (publication, error) { return p.report(claimID, result, at, y.now) })
}

func (y *play) mark() *play {
	y.t.Helper()
	return y.step(nil, func(p publication) (publication, error) { return p.mark(y.now) })
}

func (y *play) unmark() *play {
	y.t.Helper()
	return y.step(nil, func(p publication) (publication, error) { return p.unmark(false, y.now) })
}

func (y *play) wait(d time.Duration) *play { y.now = y.now.Add(d); return y }

/* is checks the status, by whom it is published ("" for nobody) and whether the owner should look. */
func (y *play) is(status, by string, unknown bool) *play {
	y.t.Helper()
	p := y.p.at(y.now)
	got := ""
	if p.publishedBy != nil {
		got = *p.publishedBy
	}
	if p.status != status || got != by || p.publishUnknown(y.now) != unknown {
		y.t.Fatalf("status %s by %q, unknown %t; want %s by %q, %t", p.status, got, p.publishUnknown(y.now), status, by, unknown)
	}
	return y
}

func TestAClaimHoldsTenMinutes(t *testing.T) {
	y := newPlay(t).claim("a").is(StatusConfirmed, "", false).wait(PublishClaimFor-time.Second).held().is(StatusConfirmed, "", false)
	y.step(ErrPublishClaimed, func(p publication) (publication, error) { return p.unmark(false, y.now) })
	y.wait(time.Second).is(StatusConfirmed, "", true).claim("b").held().is(StatusConfirmed, "", true)
}

func TestAReportWithoutAClaimTouchesNone(t *testing.T) {
	newPlay(t).claim("a").says("", ResultFailed).held().says("", ResultSaved).held().
		wait(PublishClaimFor).is(StatusSaved, "", true).says("", ResultFailed).is(StatusSaved, "", true).
		says("", ResultSaved).is(StatusSaved, "", true)
	for _, result := range []string{ResultScheduled, ResultPublished} {
		newPlay(t).claim("a").saysOr(errClaim, "", result).saysOr(errClaim, "other", result).held()
	}
	newPlay(t).claim("a").saysOr(errClaim, "other", ResultFailed).saysOr(errClaim, "other", ResultSaved).held()
}

func TestAReportSettlesItsOwnClaimAlone(t *testing.T) {
	for _, late := range []bool{false, true} {
		wait := time.Duration(0)
		if late {
			wait = PublishClaimFor
		}
		newPlay(t).claim("a").wait(wait).says("a", ResultFailed).is(StatusConfirmed, "", false).claim("b")
		newPlay(t).claim("a").wait(wait).says("a", ResultSaved).is(StatusSaved, "", late)
		newPlay(t).claim("a").wait(wait).says("a", ResultPublished).is(StatusPublished, PublishedByApp, false)
		newPlay(t).claim("a").wait(wait).says("a", ResultScheduled).is(StatusScheduled, "", false)
	}

	/* The first app speaks after the second took the review: the second still holds it. */
	held := func() *play { return newPlay(t).claim("a").wait(PublishClaimFor).claim("b") }
	held().says("a", ResultFailed).held().is(StatusConfirmed, "", false).wait(PublishClaimFor).is(StatusConfirmed, "", true)
	held().says("b", ResultFailed).is(StatusConfirmed, "", true).says("a", ResultFailed).is(StatusConfirmed, "", false)
	for result, by := range map[string]string{ResultPublished: PublishedByApp, ResultScheduled: ""} {
		y := held().says("a", result).is(result, by, false)
		y.step(ErrPublishClaimed, func(p publication) (publication, error) { return p.unmark(false, y.now) })
		y.says("b", ResultFailed).is(result, by, false)
		held().says("a", result).wait(PublishClaimFor).is(result, by, true)
	}
}

func TestTheSameOutcomeAgainAndTheOrderOfOutcomes(t *testing.T) {
	for _, result := range []string{ResultFailed, ResultScheduled, ResultPublished} {
		y := newPlay(t).claim("a").says("a", result)
		first := y.p
		y.wait(time.Minute).says("a", result)
		if y.p.standing != first.standing || !slices.Equal(y.p.claims, first.claims) {
			t.Fatalf("%s again changed something: %+v", result, y.p)
		}
	}
	y := newPlay(t).claim("a").says("a", ResultFailed).says("a", ResultPublished).is(StatusPublished, PublishedByApp, false)
	y.says("a", ResultFailed).says("a", ResultScheduled).is(StatusPublished, PublishedByApp, false)
	if y.p.claims[0].result != ResultPublished {
		t.Fatalf("a post that went out stays so: %+v", y.p.claims)
	}
	newPlay(t).claim("a").says("a", ResultFailed).says("a", ResultScheduled).says("a", ResultFailed).is(StatusScheduled, "", false).
		says("a", ResultPublished).is(StatusPublished, PublishedByApp, false)
	/* Once the schedule's time has come it is published by it, and PUBLISHED adds nothing. */
	newPlay(t).claim("a").says("a", ResultScheduled).wait(time.Hour).says("a", ResultPublished).is(StatusPublished, PublishedBySchedule, false)
	for _, result := range []string{ResultFailed, ResultSaved} {
		newPlay(t).claim("a").says("a", ResultPublished).saysOr(ErrPublished, "", result)
	}
}

func TestTwoClaimsThatBothWentOut(t *testing.T) {
	for _, c := range []struct{ first, second, status, by string }{
		{ResultPublished, ResultPublished, StatusPublished, PublishedByApp},
		{ResultPublished, ResultScheduled, StatusPublished, PublishedByApp},
		{ResultScheduled, ResultPublished, StatusPublished, PublishedByApp},
		{ResultScheduled, ResultScheduled, StatusScheduled, ""},
	} {
		both := func() *play {
			return newPlay(t).claim("a").wait(PublishClaimFor).claim("b").says("b", c.first).is(c.first, map[bool]string{true: PublishedByApp}[c.first == ResultPublished], true).
				says("a", c.second).is(c.status, c.by, true)
		}
		both().says("a", c.second).says("b", ResultFailed).is(c.status, c.by, true)
		both().unmark().is(StatusConfirmed, "", false).claim("c").says("c", ResultPublished).is(StatusPublished, PublishedByApp, false)
		by := PublishedByApp
		if c.status == StatusScheduled {
			by = PublishedByManual
		}
		both().mark().is(StatusPublished, by, false).says("a", c.second).is(StatusPublished, by, false)
	}
	/* A mark settles what was known. A third post that turns up later is news again. */
	newPlay(t).claim("a").wait(PublishClaimFor).claim("b").wait(PublishClaimFor).claim("c").says("c", ResultPublished).
		says("b", ResultPublished).mark().is(StatusPublished, PublishedByApp, false).
		says("a", ResultPublished).is(StatusPublished, PublishedByApp, true)
}

func TestTheOwnersMarkAndAClaimThatHolds(t *testing.T) {
	marked := func() *play { return newPlay(t).claim("a").mark().is(StatusPublished, PublishedByManual, false) }
	undoRefused := func(y *play) *play {
		return y.step(ErrPublishClaimed, func(p publication) (publication, error) { return p.unmark(false, y.now) })
	}
	/* The mark leaves the claim alone, so nothing is taken back until it runs out. */
	undoRefused(marked().wait(PublishClaimFor-time.Second)).wait(time.Second).is(StatusPublished, PublishedByManual, false).
		unmark().is(StatusConfirmed, "", false).wait(time.Hour).is(StatusConfirmed, "", false).claim("b")
	/* The app tells what it did after the mark: the same post, and the owner's mark stays. */
	for _, wait := range []time.Duration{0, PublishClaimFor} {
		for _, result := range []string{ResultPublished, ResultScheduled} {
			y := marked().wait(wait).says("a", result).is(StatusPublished, PublishedByManual, false)
			if y.p.claims[0].result != result {
				t.Fatalf("%s after the mark is not kept: %+v", result, y.p.claims)
			}
			y.unmark().is(StatusConfirmed, "", false)
		}
		marked().wait(wait).says("a", ResultFailed).is(StatusPublished, PublishedByManual, false).unmark().claim("b")
	}
	/* A second post is not the marked one any more. */
	newPlay(t).claim("a").wait(PublishClaimFor).claim("b").mark().says("a", ResultPublished).is(StatusPublished, PublishedByManual, false).
		says("b", ResultPublished).is(StatusPublished, PublishedByManual, true)
	/* On a post an app reported, the mark is not the owner's own: another claim that runs out still counts. */
	newPlay(t).claim("a").wait(PublishClaimFor).claim("b").says("a", ResultPublished).mark().is(StatusPublished, PublishedByApp, false).
		wait(PublishClaimFor).is(StatusPublished, PublishedByApp, true).mark().is(StatusPublished, PublishedByApp, false)
}

func TestReportsAfterTheOwnerDecided(t *testing.T) {
	for name, decide := range map[string]func(*play) *play{"unmark": (*play).unmark,
		"mark and unmark": func(y *play) *play { return y.mark().unmark() }} {
		decided := func() *play {
			y := decide(newPlay(t).claim("a").wait(PublishClaimFor).is(StatusConfirmed, "", true)).is(StatusConfirmed, "", false)
			if y.p.claims[0].result != resultOwner {
				t.Fatalf("%s must close the claim as the owner's: %+v", name, y.p.claims)
			}
			return y
		}
		decided().says("a", ResultPublished).is(StatusPublished, PublishedByApp, false)
		decided().says("a", ResultScheduled).is(StatusScheduled, "", false)
		decided().says("a", ResultFailed).is(StatusConfirmed, "", false)
		decided().claim("b").says("a", ResultFailed).held().is(StatusConfirmed, "", false)
	}
	/* The post was taken back: the report of it once more does not bring it back, a new one counts alone. */
	y := newPlay(t).claim("a").says("a", ResultPublished).unmark().says("a", ResultPublished).is(StatusConfirmed, "", false)
	y.claim("b").says("b", ResultPublished).is(StatusPublished, PublishedByApp, false)
	newPlay(t).claim("a").says("a", ResultScheduled).unmark().says("a", ResultPublished).is(StatusPublished, PublishedByApp, false)
	newPlay(t).claim("a").says("a", ResultScheduled).unmark().claim("b").says("b", ResultPublished).
		says("a", ResultPublished).is(StatusPublished, PublishedByApp, true)
}

func TestNextPublishDueIsFourInTheMorningInKorea(t *testing.T) {
	due := time.Date(2026, 5, 17, 4, 0, 0, 0, post.KST)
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

/* TestTheServiceWritesPassedSchedulesDaily lets three made-up days pass over a service nobody calls. */
func TestTheServiceWritesPassedSchedulesDaily(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		base, stop := context.WithCancel(context.Background())
		defer stop()
		store := newMemStore()
		NewService(base, store, nil, nil, nil, "", DraftSettings{}, nil)
		first := nextPublishDue(now())
		time.Sleep(3 * 24 * time.Hour)
		synctest.Wait()
		stop()
		time.Sleep(3 * 24 * time.Hour)
		synctest.Wait()
		if len(store.dueAt) != 3 {
			t.Fatalf("written at %v, want once a day for three days and never after the end", store.dueAt)
		}
		for i, at := range store.dueAt {
			if !at.Equal(first.AddDate(0, 0, i)) || at.In(post.KST).Hour() != 4 {
				t.Fatalf("write %d at %s, want 04:00 in Korea", i, at)
			}
		}
	})
}

func scheduled(at time.Time) SaveResultInput {
	return SaveResultInput{DraftVersion: 1, Result: ResultScheduled, AppVersion: "0.2.0", ScheduledAt: new(at.Format(time.RFC3339))}
}

/* oldReport is a report as the apps up to 0.1.15 send it. */
func oldReport(result string) SaveResultInput {
	return SaveResultInput{DraftVersion: 1, Result: result, AppVersion: "0.1.15"}
}

var publishedReport = SaveResultInput{DraftVersion: 1, Result: ResultPublished, AppVersion: "0.2.0"}

/* with is the report with a claim. */
func (in SaveResultInput) with(claimID string) SaveResultInput {
	in.ClaimID = &claimID
	return in
}

/* take claims the review as a new app does and returns the claim's id. */
func take(t *testing.T, e env, id string) string {
	t.Helper()
	c, err := e.svc.ClaimPublish(context.Background(), owner, id)
	if err != nil || c.ClaimID == "" {
		t.Fatalf("claim = %+v, %v", c, err)
	}
	return c.ClaimID
}

/*
TestEveryWriteIsRefusedOnceConfirmed walks every write of the owner's API over every status from
CONFIRMED on: 409 REVIEW012 each time and the draft unchanged, while the review, its drafts and its
photos still open, the export goes only before the post is out, and the delete works.
*/
func TestEveryWriteIsRefusedOnceConfirmed(t *testing.T) {
	ctx := context.Background()
	report := func(in func() SaveResultInput) func(env, string) error {
		return func(e env, id string) error {
			r := in()
			if r.Result != ResultSaved {
				r = r.with(take(t, e, id))
			}
			_, err := e.svc.ReportSave(ctx, owner, id, r)
			return err
		}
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
	if _, err := report(open.ReviewID, scheduled(later).with("made-up")); code(t, err) != "REVIEW028" {
		t.Fatal("a review that is not confirmed takes no report")
	}

	r, p := confirmed(t, e, "N"), confirmed(t, e, "N")
	claim, other := take(t, e, r.ReviewID), take(t, e, p.ReviewID)
	for name, in := range map[string]SaveResultInput{"SCHEDULED, no claim": scheduled(later), "PUBLISHED, no claim": publishedReport,
		"SCHEDULED, another review's": scheduled(later).with(other), "PUBLISHED, another review's": publishedReport.with(other),
		"FAILED, another review's": oldReport(ResultFailed).with(other), "SAVED, made up": oldReport(ResultSaved).with("made-up"),
		"PUBLISHED, empty": publishedReport.with("")} {
		var re *response.Error
		if _, err := report(r.ReviewID, in); !errors.As(err, &re) || re.Status != http.StatusBadRequest || re.Fields["claimId"] == "" {
			t.Errorf("%s = %v, want 400 on claimId", name, err)
		}
	}
	if got, _ := e.svc.Get(ctx, owner, r.ReviewID); got.Status != StatusConfirmed || len(e.store.results) != 0 {
		t.Fatalf("a refused report leaves nothing: %+v, %d kept", got, len(e.store.results))
	}
	for i := range 2 {
		res, err := report(r.ReviewID, scheduled(later).with(claim))
		if err != nil || res.ReviewStatus != StatusScheduled || res.ScheduledAt == nil || res.ScheduledAt.Unix() != later.Unix() {
			t.Fatalf("schedule %d = %+v, %v", i, res, err)
		}
	}
	if _, err := report(r.ReviewID, oldReport(ResultFailed).with(claim)); err != nil {
		t.Fatalf("a FAILED after the post went out is taken and ignored: %v", err)
	}
	for name, in := range map[string]SaveResultInput{"old SAVED": oldReport(ResultSaved), "old FAILED": oldReport(ResultFailed)} {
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
	if res, err := report(r.ReviewID, scheduled(past).with(claim)); err != nil || res.ReviewStatus != StatusPublished {
		t.Fatalf("the same report after the time = %+v, %v", res, err)
	}

	for i := range 2 {
		if res, err := report(p.ReviewID, publishedReport.with(other)); err != nil || res.ReviewStatus != StatusPublished {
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
	for _, in := range []SaveResultInput{oldReport(ResultSaved), scheduled(time.Now().Add(time.Hour)).with(take(t, e, r.ReviewID))} {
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
		claim.Data.ReviewID != r.ReviewID || len(claim.Data.ClaimID) != 26 || claim.Data.ExpiresAt.Sub(claim.Data.ClaimedAt) != PublishClaimFor {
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
		`{"draftVersion":1,"result":"SCHEDULED","claimId":"`+claim.Data.ClaimID+`","scheduledAt":"`+time.Now().Add(time.Hour).UTC().Format(time.RFC3339)+`","appVersion":"0.2.0"}`, http.StatusOK)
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
