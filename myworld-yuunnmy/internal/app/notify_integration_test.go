package app

import (
	"context"
	"strings"
	"testing"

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

/* The relay does not start when notifications are off or Redis is not configured; neither touches the pool. */
func TestBackgroundNeedsNotifyAndRedis(t *testing.T) {
	logs := captureLogs(t)
	if Background(context.Background(), nil, platform.Config{Notify: platform.NotifyConfig{RedisHost: "127.0.0.1", RedisPort: "1"}}) {
		t.Fatal("off: the relay must not start")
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
	if err := Prepare(ctx, pool, true); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	const id, owner, store = "01JTESTREVIEWNOTIFY0000001", "user-notify-test", "지어낸 가게"
	on, off := reviews.NewRepository(pool).Notifying(true), reviews.NewRepository(pool)
	if err := on.CreateReview(ctx, reviews.Review{ReviewID: id, OwnerUserID: owner, Status: reviews.StatusUploaded,
		StoreName: store, SponsoredYn: "N"}, "it"); err != nil {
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
	if n, err := off.FailInterrupted(ctx); err != nil || n != 1 {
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
	if n, err := on.FailInterrupted(ctx); err != nil || n != 0 {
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
	if n, err := on.FailInterrupted(ctx); err != nil || n != 1 {
		t.Fatalf("interrupted = %d, %v", n, err)
	}
	next := outboxRows(t, ctx, pool)
	if len(next) != 1 || next[0].Type != "review.draft.failed" || next[0].DedupeKey == failed[0].DedupeKey {
		t.Fatalf("next attempt = %+v, first key %s", next, failed[0].DedupeKey)
	}
	clear()

	/* Rolled back: the review cannot become DRAFTED, so neither the version nor its row stays. */
	const fresh = "01JTESTREVIEWNOTIFY0000002"
	if err := on.CreateReview(ctx, reviews.Review{ReviewID: fresh, OwnerUserID: owner, Status: reviews.StatusUploaded,
		StoreName: store, SponsoredYn: "N"}, "it"); err != nil {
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
