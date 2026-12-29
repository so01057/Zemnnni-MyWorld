package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

/* outboxRow is what the tests read back from yu_notify_outbox. */
type outboxRow struct {
	UserID, Service, Type, Title, Body, Path, Level, DedupeKey, Creator string
}

func outboxRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool) []outboxRow {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT user_id, service, type, title, body, path, level, dedupe_key, creator FROM yu_notify_outbox ORDER BY event_id`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[outboxRow])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

/*
The relay does not start when notifications are off or Redis is not configured; neither touches the
pool. Off is silent here: Prepare already said why, so a broken outbox is never reported as a
setting that is not Y.
*/
func TestBackgroundNeedsNotifyAndRedis(t *testing.T) {
	logs := captureLogs(t)
	if Background(context.Background(), nil, platform.Config{Notify: platform.NotifyConfig{RedisHost: "127.0.0.1", RedisPort: "1"}}) {
		t.Fatal("off: the relay must not start")
	}
	if got := logs(); got != "" {
		t.Fatalf("off must log nothing: %s", got)
	}
	if Background(context.Background(), nil, platform.Config{Notify: platform.NotifyConfig{Enabled: true}}) {
		t.Fatal("no REDIS_HOST: the relay must not start")
	}
	if got := logs(); !containsOnce(got, `"level":"WARN"`) || !containsOnce(got, "REDIS_HOST") {
		t.Fatalf("no REDIS_HOST must warn once: %s", got)
	}
}

func containsOnce(s, sub string) bool { return strings.Count(s, sub) == 1 }

/*
TestNotifyOutboxIntegration writes draft results on a real Postgres and reads the outbox: a saved
version and a failure each leave one row, a rolled back save leaves none, one failure is not
written twice, an interrupted draft is a failure, and with notifications off nothing is written. Made-up review and store name, no Claude call, no Redis.
*/
func TestNotifyOutboxIntegration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_notify_it")
	if _, err := Prepare(ctx, pool, true); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	const id, owner, store = "01JTESTREVIEWNOTIFY0000001", "user-notify-test", "지어낸 가게"
	on, off := reviews.NewRepository(pool).Notifying(true), reviews.NewRepository(pool)
	if _, err := on.CreateReview(ctx, reviews.Review{ReviewID: id, OwnerUserID: owner, Status: reviews.StatusUploaded,
		StoreName: store, SponsoredYn: "N"}, nil, "it"); err != nil {
		t.Fatal(err)
	}
	draft := reviews.Draft{ReviewID: id, Title: "지어낸 초안", Blocks: []blocks.Block{{Type: blocks.TypeText, HTML: "<p>지어낸 본문</p>"}},
		Report: &compose.Report{}}
	message := "지어낸 실패 안내"
	clear := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, `DELETE FROM yu_notify_outbox`); err != nil {
			t.Fatal(err)
		}
	}

	/* Off: a saved version, a failure and an interrupted draft write nothing. */
	if err := off.StartDrafting(ctx, id, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := off.SaveDraft(ctx, draft, "it"); err != nil {
		t.Fatal(err)
	}
	if err := off.FinishDrafting(ctx, id, &message); err != nil {
		t.Fatal(err)
	}
	if err := off.StartDrafting(ctx, id, owner); err != nil {
		t.Fatal(err)
	}
	if n, err := off.FailInterrupted(ctx, afterNow()); err != nil || n != 1 {
		t.Fatalf("interrupted = %d, %v", n, err)
	}
	if got := outboxRows(t, ctx, pool); len(got) != 0 {
		t.Fatalf("off must write nothing: %+v", got)
	}

	/* Done: one row for the new version, none for ending the run without an error. */
	if err := on.StartDrafting(ctx, id, owner); err != nil {
		t.Fatal(err)
	}
	version, err := on.SaveDraft(ctx, draft, "it")
	if err != nil || version != 2 {
		t.Fatalf("version = %d, %v", version, err)
	}
	if err := on.FinishDrafting(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	want := outboxRow{UserID: owner, Service: "yuunnmy", Type: "review.draft.done", Title: "초안이 완성됐어요", Body: store,
		Path: "/reviews/" + id + "/drafts/2", Level: "info", DedupeKey: "review.draft.done:" + id + ":2", Creator: "yuunnmy"}
	if got := outboxRows(t, ctx, pool); len(got) != 1 || got[0] != want {
		t.Fatalf("done = %+v", got)
	}
	clear()

	/* Failed: one row, and ending the same attempt again writes no second one. */
	if err := on.StartDrafting(ctx, id, owner); err != nil {
		t.Fatal(err)
	}
	if err := on.FinishDrafting(ctx, id, &message); err != nil {
		t.Fatal(err)
	}
	if err := on.FinishDrafting(ctx, id, &message); err != nil {
		t.Fatal(err)
	}
	if n, err := on.FailInterrupted(ctx, time.Now()); err != nil || n != 0 {
		t.Fatalf("nothing is drafting: %d, %v", n, err)
	}
	failed := outboxRows(t, ctx, pool)
	if len(failed) != 1 || failed[0].Type != "review.draft.failed" || failed[0].Level != "important" || failed[0].Title != "초안을 만들지 못했어요" ||
		failed[0].Body != store || failed[0].Path != "/reviews/"+id || failed[0].UserID != owner {
		t.Fatalf("failed = %+v", failed)
	}
	if got := failed[0].Body + failed[0].Title + failed[0].DedupeKey; strings.Contains(got, message) {
		t.Fatalf("the failure message must not be in the event: %+v", failed[0])
	}
	clear()

	/* The next attempt's failure is another notification; an interrupted draft is a failure too. */
	if err := on.StartDrafting(ctx, id, owner); err != nil {
		t.Fatal(err)
	}
	if n, err := on.FailInterrupted(ctx, afterNow()); err != nil || n != 1 {
		t.Fatalf("interrupted = %d, %v", n, err)
	}
	next := outboxRows(t, ctx, pool)
	if len(next) != 1 || next[0].Type != "review.draft.failed" || next[0].DedupeKey == failed[0].DedupeKey {
		t.Fatalf("next attempt = %+v, first key %s", next, failed[0].DedupeKey)
	}
	clear()

	/* Rolled back: the review cannot become DRAFTED, so neither the version nor its row stays. */
	const fresh = "01JTESTREVIEWNOTIFY0000002"
	if _, err := on.CreateReview(ctx, reviews.Review{ReviewID: fresh, OwnerUserID: owner, Status: reviews.StatusUploaded,
		StoreName: store, SponsoredYn: "N"}, nil, "it"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE FUNCTION it_refuse_drafted() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'made-up failure after the outbox row'; END $$ LANGUAGE plpgsql`,
		`CREATE TRIGGER it_refuse_drafted BEFORE UPDATE ON yu_review FOR EACH ROW WHEN (NEW.status = 'DRAFTED' AND OLD.status = 'UPLOADED')
			EXECUTE FUNCTION it_refuse_drafted()`} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	draft.ReviewID = fresh
	if _, err := on.SaveDraft(ctx, draft, "it"); err == nil {
		t.Fatal("the save must fail")
	}
	var drafts int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM yu_review_draft WHERE review_id = $1`, fresh).Scan(&drafts); err != nil {
		t.Fatal(err)
	}
	if got := outboxRows(t, ctx, pool); drafts != 0 || len(got) != 0 {
		t.Fatalf("rolled back save left %d drafts and %+v", drafts, got)
	}
}

/*
TestNotifyOutboxBrokenIntegration breaks the outbox table on a real Postgres (gone, then a column
gone) and writes a saved version, a failure and an interrupted draft: each must leave the review
as it would with notifications off, never stuck drafting, with one warning that names the review
and the type and not the store. Prepare on the broken table answers off with one error line. An
event the contract refuses takes the same path, and a store name with direction marks and control
characters goes out without them. Made-up reviews and store names, no Claude call, no Redis.
*/
func TestNotifyOutboxBrokenIntegration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_notify_broken_it")
	if on, err := Prepare(ctx, pool, true); err != nil || !on {
		t.Fatalf("prepare = %v, %v", on, err)
	}
	const id, owner, store, title = "01JTESTREVIEWNOTIFY0000011", "user-notify-test", "지어낸 가게", "지어낸 초안"
	repo := reviews.NewRepository(pool).Notifying(true)
	if _, err := repo.CreateReview(ctx, reviews.Review{ReviewID: id, OwnerUserID: owner, Status: reviews.StatusUploaded,
		StoreName: store, SponsoredYn: "N"}, nil, "it"); err != nil {
		t.Fatal(err)
	}
	draft := reviews.Draft{ReviewID: id, Title: title, Blocks: []blocks.Block{{Type: blocks.TypeText, HTML: "<p>지어낸 본문</p>"}},
		Report: &compose.Report{}}
	message := "지어낸 실패 안내"
	exec := func(q string) {
		t.Helper()
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	start := func(reviewID string) {
		t.Helper()
		if err := repo.StartDrafting(ctx, reviewID, owner); err != nil {
			t.Fatal(err)
		}
	}
	/* state is the review's status, drafting flag and error, and how many versions it has. */
	state := func(reviewID string) (status, drafting, draftError string, drafts int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT status, drafting_yn, coalesce(draft_error, ''),
			(SELECT count(*) FROM yu_review_draft d WHERE d.review_id = r.review_id) FROM yu_review r WHERE review_id = $1`,
			reviewID).Scan(&status, &drafting, &draftError, &drafts); err != nil {
			t.Fatal(err)
		}
		return
	}
	skipped := func(logs string, n int, kind string) {
		t.Helper()
		if strings.Count(logs, `"level":"WARN"`) != n || strings.Count(logs, "알림을 적지 못해 건너뜀") != n ||
			strings.Count(logs, `"kind":"`+kind) != n {
			t.Fatalf("want %d skipped notifications of kind %s: %s", n, kind, logs)
		}
		if strings.Contains(logs, store) || strings.Contains(logs, title) || strings.Contains(logs, message) || strings.Contains(logs, owner) {
			t.Fatalf("the log must not name the store, the title, the failure or the owner: %s", logs)
		}
	}

	versions := 0
	for _, broken := range []struct{ what, breakIt, mend, kind string }{
		{"the table is gone", `ALTER TABLE yu_notify_outbox RENAME TO it_notify_outbox_gone`,
			`ALTER TABLE it_notify_outbox_gone RENAME TO yu_notify_outbox`, "sqlstate 42P01"},
		{"a column is gone", `ALTER TABLE yu_notify_outbox RENAME COLUMN dedupe_key TO it_gone`,
			`ALTER TABLE yu_notify_outbox RENAME COLUMN it_gone TO dedupe_key`, "sqlstate 42703"},
	} {
		exec(broken.breakIt)

		/* Done: the version is saved and the run ends. */
		logs := captureLogs(t)
		start(id)
		version, err := repo.SaveDraft(ctx, draft, "it")
		versions++
		if err != nil || version != versions {
			t.Fatalf("%s: version = %d, %v", broken.what, version, err)
		}
		if err := repo.FinishDrafting(ctx, id, nil); err != nil {
			t.Fatal(err)
		}
		if status, drafting, draftError, drafts := state(id); status != reviews.StatusDrafted || drafting != "N" || draftError != "" || drafts != versions {
			t.Fatalf("%s: done left %s, drafting %s, error %q, %d drafts", broken.what, status, drafting, draftError, drafts)
		}
		skipped(logs(), 1, broken.kind)
		if got := logs(); !strings.Contains(got, id) || !strings.Contains(got, "review.draft.done") {
			t.Fatalf("%s: the warning must name the review and the type: %s", broken.what, got)
		}

		/* Failed: the reason is recorded. */
		logs = captureLogs(t)
		start(id)
		if err := repo.FinishDrafting(ctx, id, &message); err != nil {
			t.Fatalf("%s: failed: %v", broken.what, err)
		}
		if _, drafting, draftError, _ := state(id); drafting != "N" || draftError != message {
			t.Fatalf("%s: failed left drafting %s, error %q", broken.what, drafting, draftError)
		}
		if got := logs(); strings.Count(got, `"level":"WARN"`) != 1 || strings.Count(got, `"kind":"`+broken.kind) != 1 ||
			!strings.Contains(got, id) || !strings.Contains(got, "review.draft.failed") || strings.Contains(got, store) {
			t.Fatalf("%s: failed must warn once: %s", broken.what, got)
		}

		/* Interrupted: the generation is closed. */
		logs = captureLogs(t)
		start(id)
		if n, err := repo.FailInterrupted(ctx, afterNow()); err != nil || n != 1 {
			t.Fatalf("%s: interrupted = %d, %v", broken.what, n, err)
		}
		if _, drafting, draftError, _ := state(id); drafting != "N" || draftError == "" || draftError == message {
			t.Fatalf("%s: interrupted left drafting %s, error %q", broken.what, drafting, draftError)
		}
		skipped(logs(), 1, broken.kind)

		/* Starting on the broken table: the service comes up with notifications off and says so once. */
		logs = captureLogs(t)
		start(id)
		if on, err := Prepare(ctx, pool, true); err != nil || on {
			t.Fatalf("%s: prepare = %v, %v", broken.what, on, err)
		}
		if err := CloseInterrupted(ctx, pool, false, afterNow()); err != nil {
			t.Fatalf("%s: %v", broken.what, err)
		}
		if _, drafting, draftError, _ := state(id); drafting != "N" || draftError == "" {
			t.Fatalf("%s: prepare left drafting %s, error %q", broken.what, drafting, draftError)
		}
		if Background(ctx, pool, platform.Config{Notify: platform.NotifyConfig{Enabled: false, RedisHost: "127.0.0.1", RedisPort: "1"}}) {
			t.Fatalf("%s: the relay must not start on a broken outbox", broken.what)
		}
		if got := logs(); strings.Count(got, `"level":"ERROR"`) != 1 || !containsOnce(got, "yu_notify_outbox 를 쓸 수 없어") ||
			strings.Contains(got, "알림을 적지 못해") || strings.Contains(got, "YUUNNMY_NOTIFY_ENABLED") {
			t.Fatalf("%s: prepare must log one error, skip nothing and not blame the setting: %s", broken.what, got)
		}

		exec(broken.mend)
		if got := outboxRows(t, ctx, pool); len(got) != 0 {
			t.Fatalf("%s: nothing must have been written: %+v", broken.what, got)
		}
	}

	/* Mended: Prepare answers on again and a saved version writes its one row. */
	if on, err := Prepare(ctx, pool, true); err != nil || !on {
		t.Fatalf("mended prepare = %v, %v", on, err)
	}

	/* Turned off by the setting: that reason has its own line, and the outbox is not blamed. */
	offLogs := captureLogs(t)
	if on, err := Prepare(ctx, pool, false); err != nil || on {
		t.Fatalf("off prepare = %v, %v", on, err)
	}
	if got := offLogs(); !containsOnce(got, "YUUNNMY_NOTIFY_ENABLED 가 Y가 아니라") || strings.Contains(got, "yu_notify_outbox") {
		t.Fatalf("off must say the setting is not Y, once: %s", got)
	}
	start(id)
	if _, err := repo.SaveDraft(ctx, draft, "it"); err != nil {
		t.Fatal(err)
	}
	if got := outboxRows(t, ctx, pool); len(got) != 1 || got[0].Type != "review.draft.done" || got[0].Body != store {
		t.Fatalf("mended = %+v", got)
	}
	exec(`DELETE FROM yu_notify_outbox`)

	/* A store name with direction marks and control characters goes out without them, in the body. */
	const marked = "01JTESTREVIEWNOTIFY0000012"
	if _, err := repo.CreateReview(ctx, reviews.Review{ReviewID: marked, OwnerUserID: owner, Status: reviews.StatusUploaded,
		StoreName: "\u202e지어낸\u0007 \u2067가게\u2069", SponsoredYn: "N"}, nil, "it"); err != nil {
		t.Fatal(err)
	}
	start(marked)
	if err := repo.FinishDrafting(ctx, marked, &message); err != nil {
		t.Fatal(err)
	}
	if got := outboxRows(t, ctx, pool); len(got) != 1 || got[0].Type != "review.draft.failed" || got[0].Body != store {
		t.Fatalf("marked store name = %+v", got)
	}
	exec(`DELETE FROM yu_notify_outbox`)

	/* An event the contract refuses (an owner id with a control character) is skipped the same way. */
	const refused = "01JTESTREVIEWNOTIFY0000013"
	if _, err := repo.CreateReview(ctx, reviews.Review{ReviewID: refused, OwnerUserID: "user-notify\u0007test", Status: reviews.StatusUploaded,
		StoreName: store, SponsoredYn: "N"}, nil, "it"); err != nil {
		t.Fatal(err)
	}
	logs := captureLogs(t)
	start(refused)
	draft.ReviewID = refused
	if version, err := repo.SaveDraft(ctx, draft, "it"); err != nil || version != 1 {
		t.Fatalf("refused: version = %d, %v", version, err)
	}
	if err := repo.FinishDrafting(ctx, refused, nil); err != nil {
		t.Fatal(err)
	}
	start(refused)
	if err := repo.FinishDrafting(ctx, refused, &message); err != nil {
		t.Fatal(err)
	}
	if status, drafting, draftError, drafts := state(refused); status != reviews.StatusDrafted || drafting != "N" || draftError != message || drafts != 1 {
		t.Fatalf("refused left %s, drafting %s, error %q, %d drafts", status, drafting, draftError, drafts)
	}
	skipped(logs(), 2, "invalid")
	if got := outboxRows(t, ctx, pool); len(got) != 0 {
		t.Fatalf("a refused event must not be written: %+v", got)
	}
}
