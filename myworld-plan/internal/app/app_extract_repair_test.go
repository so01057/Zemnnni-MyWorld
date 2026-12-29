package app

import (
	"context"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/extract"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

/* status sends a request without a body and returns its status, 0 when there was no answer. It may run beside the test. */
func (w *extractWorld) status(u authheader.User, method, path string) int {
	req, _ := http.NewRequest(method, w.url+path, nil)
	req.Header.Set(authheader.HeaderUserID, u.ID)
	req.Header.Set(authheader.HeaderUserRole, u.Role)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

/* lockedFirst refuses a statement that changes or deletes candidates while an open one is not locked by its transaction. */
const lockedFirst = `
CREATE FUNCTION it_locked_first() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF EXISTS (SELECT 1 FROM pl_event_extraction_items WHERE status = 'OPEN' AND xmax <> pg_current_xact_id()::xid) THEN
		RAISE EXCEPTION 'candidates are not locked first';
	END IF;
	RETURN NULL;
END $$;
CREATE TRIGGER it_locked_first BEFORE UPDATE OR DELETE ON pl_event_extraction_items FOR EACH STATEMENT EXECUTE FUNCTION it_locked_first()`

// TestIntegrationExtractionMeetsCalendar: discarding an extraction, or deleting an old one, at the
// moment its calendar is deleted or left. Both lock the candidates by id before they touch them, so
// they end as if they had come one after the other, and neither has to run again.
func TestIntegrationExtractionMeetsCalendar(t *testing.T) {
	w := newExtractWorld(t, "myworld_plan_it_extract_meets", nil)
	friend := authheader.User{ID: "01itxwfr000000000000000000", Role: authheader.RoleUser}
	w.call(friend, "POST", "/api/v1/plan/membership/join", nil, 200)
	w.exec(lockedFirst)
	logs := &logBuffer{}
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	defer slog.SetDefault(before)

	const calendars = "/api/v1/plan/calendars"
	/*
		round makes an extraction whose three candidates are in a new calendar of by, holds the one with
		the lowest id until both sides wait for it, and returns their statuses. That one is neither the
		first by seq nor the first stored, so a side that goes by either has locked another by then.
	*/
	round := func(t *testing.T, by authheader.User, discard func(id string) int, leave func(calID string) int) (string, int, int) {
		t.Helper()
		w := w.in(t)
		cal := data(w.call(by, "POST", calendars, map[string]any{"calendarName": "지어낸 모임방"}, 200))
		calID := cal["id"].(string)
		if by.ID != w.owner.ID {
			w.call(w.owner, "POST", calendars+"/join", map[string]any{"inviteCode": cal["inviteCode"]}, 200)
		}
		w.claude.answer(200, claudeSays(found(map[string]any{"title": "하나", "calendar": 2}), found(map[string]any{"title": "둘", "calendar": 2}),
			found(map[string]any{"title": "셋", "calendar": 2})))
		id := w.text()
		for _, i := range itemsOf(w.settled(w.owner, id)) {
			if i["calendarId"] != calID {
				t.Fatalf("candidate %v is not in the new calendar", i)
			}
		}
		lowest := "00" + platform.NewID()[2:]
		if err := platform.InTx(w.ctx, w.pool, func(tx platform.DB) error {
			if _, err := tx.Exec(w.ctx, `SELECT id FROM pl_event_extraction_items WHERE extraction_id = $1 FOR UPDATE`, id); err != nil {
				return err
			}
			_, err := tx.Exec(w.ctx, `UPDATE pl_event_extraction_items SET id = $2 WHERE extraction_id = $1 AND seq = 2`, id, lowest)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		hold, err := w.pool.Begin(w.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = hold.Rollback(w.ctx) }()
		if _, err := hold.Exec(w.ctx, `SELECT id FROM pl_event_extraction_items WHERE id = $1 FOR UPDATE`, lowest); err != nil {
			t.Fatal(err)
		}
		var one, two int
		var wg sync.WaitGroup
		wg.Go(func() { one = discard(id) })
		wg.Go(func() { two = leave(calID) })
		waitFor(t, func() bool { return lockWaiters(w.ctx, w.pool) == 2 }, "both sides wait for the candidate")
		free, err := platform.Strings(hold.Query(w.ctx, `SELECT id FROM pl_event_extraction_items
			WHERE extraction_id = $1 AND id <> $2 FOR UPDATE SKIP LOCKED`, id, lowest))
		if err != nil || len(free) != 2 {
			t.Errorf("a side locked another candidate first: %d are free, %v", len(free), err)
		}
		if err := hold.Commit(w.ctx); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		return id, one, two
	}
	discard := func(id string) int { return w.status(w.owner, "DELETE", w.path(id)) }
	remove := func(calID string) int { return w.status(w.owner, "DELETE", calendars+"/"+calID) }
	leave := func(calID string) int {
		return w.status(w.owner, "DELETE", calendars+"/"+calID+"/members/"+w.owner.ID)
	}
	purge := func(id string) int {
		if _, err := w.pool.Exec(w.ctx, `UPDATE pl_event_extractions SET create_dt = create_dt - interval '31 days' WHERE id = $1`, id); err != nil {
			return 0
		}
		if n, err := w.services.Extract.Purge(w.ctx); err != nil || n != 1 {
			return 0
		}
		return 200
	}
	for _, tc := range []struct {
		name    string
		rounds  int
		by      authheader.User
		discard func(string) int
		leave   func(string) int
	}{
		{"discard, calendar deleted", 25, w.owner, discard, remove},
		{"discard, calendar left", 25, friend, discard, leave},
		{"thirty days, calendar deleted", 5, w.owner, purge, remove},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := w.in(t)
			again := strings.Count(logs.String(), "deadlock")
			for i := range tc.rounds {
				id, one, two := round(t, tc.by, tc.discard, tc.leave)
				if one != 200 || two != 200 {
					t.Errorf("round %d: extraction %d, calendar %d", i, one, two)
				}
				if w.count(`SELECT count(*) FROM pl_event_extraction_items WHERE extraction_id = $1`, id) != 0 || w.files() != 0 {
					t.Fatalf("round %d: candidates or the source stay", i)
				}
			}
			if n := strings.Count(logs.String(), "deadlock") - again; n != 0 {
				t.Errorf("%d transactions ran again", n)
			}
		})
	}
}

// TestIntegrationExtractionAbandoned: a try whose server stopped keeps its user from uploading only
// as long as a try can take. One that still waits for its turn is not abandoned, however long.
func TestIntegrationExtractionAbandoned(t *testing.T) {
	others := []authheader.User{{ID: "01itxwqa000000000000000000", Role: authheader.RoleUser}, {ID: "01itxwqb000000000000000000", Role: authheader.RoleUser}}
	w := newExtractWorld(t, "myworld_plan_it_extract_abandoned", func(s *extract.Settings) {
		for _, u := range others {
			s.UserIDs = append(s.UserIDs, u.ID)
		}
	})
	/* A row no work here belongs to, as a stopped server leaves it. */
	w.claude.answer(500, `{}`)
	dead := w.text()
	w.settled(w.owner, dead)
	w.services.Extract.Wait()
	const began = `UPDATE pl_event_extractions SET status = 'PENDING', fail_code = NULL, started_dt = (now() AT TIME ZONE 'UTC') - $2::interval WHERE id = $1`
	w.exec(began, dead, "3 minutes 50 seconds")
	if n, err := w.services.Extract.FailStale(w.ctx); err != nil || n != 0 {
		t.Fatalf("a try may still run after 3:50: %d, %v", n, err)
	}
	if out := w.submit(w.owner, "text", nil, "지어낸 글", "", 409); out["code"] != "PLAN057" {
		t.Errorf("while the try may still run: %v", out)
	}
	w.exec(began, dead, "4 minutes 10 seconds")
	if n, err := w.services.Extract.FailStale(w.ctx); err != nil || n != 1 {
		t.Fatalf("after 4:10 it is abandoned: %d, %v", n, err)
	}
	if got := data(w.call(w.owner, "GET", w.path(dead), nil, 200)); got["status"] != "FAILED" || got["failCode"] != "INTERRUPTED" || got["retryYn"] != "Y" {
		t.Errorf("abandoned: %v", got)
	}
	w.claude.answer(200, claudeSays())
	w.settled(w.owner, w.text())
	w.call(w.owner, "POST", w.path(dead, "retry"), nil, 202)
	w.settled(w.owner, dead)

	/* Both places are taken, so the third waits. */
	reply, open := gate(claudeSays())
	defer open()
	w.claude.set(reply)
	calls := w.claude.count()
	for i, u := range others {
		w.call(u, "POST", "/api/v1/plan/membership/join", nil, 200)
		w.submit(u, "text", nil, "지어낸 글", "", 202)
		waitFor(t, func() bool { return w.claude.count() == calls+i+1 }, "a place is taken")
	}
	waiting := w.text()
	w.exec(`UPDATE pl_event_extractions SET started_dt = started_dt - interval '1 hour' WHERE id = $1`, waiting)
	if n, err := w.services.Extract.FailStale(w.ctx); err != nil || n != 0 {
		t.Errorf("one that waits for its turn was failed: %d, %v", n, err)
	}
	open()
	if got := w.settled(w.owner, waiting); got["status"] != "READY" {
		t.Errorf("after its turn came: %v", got)
	}
}

// TestIntegrationExtractionOrphans: a stored source without a row goes once it is a day old. One
// with a row, a fresh one, and every other folder stay.
func TestIntegrationExtractionOrphans(t *testing.T) {
	w := newExtractWorld(t, "myworld_plan_it_extract_orphans", nil)
	made := func(ago time.Duration) string {
		return strings.ToLower(ulid.MustNew(ulid.Timestamp(time.Now().Add(-ago)), ulid.DefaultEntropy()).String())
	}
	put := func(key string) string {
		t.Helper()
		if err := w.store.Put(w.ctx, key, "text/plain", []byte("지어낸 원본")); err != nil {
			t.Fatal(err)
		}
		return key
	}
	kept := func(key string) bool {
		_, err := w.store.Get(w.ctx, key)
		return err == nil
	}
	const day = 24 * time.Hour
	source := func(id string) string { return "plan/extractions/" + w.owner.ID + "/" + id + "/source" }

	/* An old extraction that failed keeps its row and source. */
	w.claude.answer(500, `{}`)
	recent := w.text()
	w.settled(w.owner, recent)
	withRow := made(3 * day)
	w.exec(`UPDATE pl_event_extractions SET id = $2 WHERE id = $1`, recent, withRow)
	old := made(day + time.Minute)
	gone := []string{put(source(old)), put("plan/extractions/01itxwgone000000000000000/" + made(40*day) + "/source")}
	stay := []string{put(source(withRow)), put(source(made(day - time.Minute))), put(source(recent)),
		put("plan/extractions/" + w.owner.ID + "/not-an-id/source"),
		put("plan/day-photos/" + w.calendarID + "/2026-12-01/" + old + "/original"),
		put("plan/gifticons/" + w.calendarID + "/" + old + "/original")}
	if n, err := w.services.Extract.PurgeOrphans(w.ctx); err != nil || n != len(gone) {
		t.Fatalf("removed %d, %v", n, err)
	}
	for _, key := range gone {
		if kept(key) {
			t.Errorf("%s stays", key)
		}
	}
	for _, key := range stay {
		if !kept(key) {
			t.Errorf("%s went", key)
		}
	}

	/* An upload whose file is stored and whose row is not written yet is never taken for one. */
	tx, err := w.pool.Begin(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(w.ctx)) }()
	locked := make(chan error, 1)
	w.store.beforeNext(func() { locked <- w.services.Extract.LockUser(w.ctx, tx, w.owner.ID) })
	rows, files := w.count(`SELECT count(*) FROM pl_event_extractions`), w.files()
	w.claude.answer(200, claudeSays(found(nil)))
	done := make(chan []posted, 1)
	go func() {
		done <- w.together(1, func(_ int, mw *multipart.Writer) {
			_ = mw.WriteField("kind", "text")
			_ = mw.WriteField("text", "지어낸 글")
		})
	}()
	if err := <-locked; err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return lockWaiters(w.ctx, w.pool) == 1 }, "the upload waits to write its row")
	if w.count(`SELECT count(*) FROM pl_event_extractions`) != rows || w.files() != files+1 {
		t.Fatal("the file is stored and the row is not")
	}
	if n, err := w.services.Extract.PurgeOrphans(w.ctx); err != nil || n != 0 {
		t.Errorf("removed %d while an upload was stored, %v", n, err)
	}
	if err := tx.Commit(w.ctx); err != nil {
		t.Fatal(err)
	}
	upload := (<-done)[0]
	if upload.status != 202 {
		t.Fatalf("the upload after the search: %+v", upload)
	}
	id := upload.id
	if got := w.settled(w.owner, id); got["status"] != "READY" || !kept(source(id)) {
		t.Errorf("the upload after the search: %v", got)
	}
	if n := len(itemsOf(data(w.call(w.owner, "GET", w.path(id), nil, 200)))); n != 1 {
		t.Errorf("%d candidates", n)
	}
	if m, _ := filepath.Glob(filepath.Join(w.dir, "plan", "extractions", w.owner.ID, old)); len(m) != 0 {
		t.Error("the folder of an orphan stays")
	}
}
