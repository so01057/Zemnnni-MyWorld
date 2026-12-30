package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

/* itPacing makes a server under test look at the lock often, so the tests wait little. */
var itPacing = handoverPacing{try: 20 * time.Millisecond, check: 20 * time.Millisecond, timeout: 5 * time.Second,
	settle: 200 * time.Millisecond}

/* eventually waits until ok, checking often, and fails the test after 20 seconds. */
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s never happened", what)
		}
	}
}

/*
afterNow waits for the clock to move and gives the new time. The clock of Windows stands still for up
to some milliseconds, so work just started could otherwise carry the very time it is closed "before".
*/
func afterNow() time.Time {
	for was := time.Now(); ; time.Sleep(time.Millisecond) {
		if now := time.Now(); now.Sub(was) >= time.Millisecond {
			return now
		}
	}
}

/* aliveHolder is the backend pid of the session that holds aliveLock in this database, 0 when none does. */
func aliveHolder(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int {
	t.Helper()
	var pid int
	if err := pool.QueryRow(ctx, `SELECT coalesce(max(pid), 0) FROM pg_locks WHERE locktype = 'advisory' AND granted
		AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return pid
}

/*
TestHandoverIntegration starts a second server while a first one works, on a real Postgres with
made-up reviews and no Claude call. While the first lives, its draft and its collection run stay
open. When it ends its draft and goes, the owner hears only that the draft is ready, and the second
closes what the first left behind but not the draft it started itself. When a server dies, its
draft is closed with one failure notification. A server whose lock session breaks takes the lock
again. The server that dies here holds the lock exclusively, as servers did before T-131.
*/
func TestHandoverIntegration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_handover_it")
	if on, err := Prepare(ctx, pool, true); err != nil || !on {
		t.Fatalf("migrate: %v, %v", on, err)
	}
	const owner, finishing, own, orphan = "user-handover-test", "01JITHANDOVER0000000000001", "01JITHANDOVER0000000000002", "01JITHANDOVER0000000000003"
	repo := reviews.NewRepository(pool).Notifying(true)
	for _, id := range []string{finishing, own, orphan} {
		if _, err := repo.CreateReview(ctx, reviews.Review{ReviewID: id, OwnerUserID: owner, Status: reviews.StatusUploaded,
			StoreName: "지어낸 가게", SponsoredYn: "N"}, nil, "it"); err != nil {
			t.Fatal(err)
		}
	}
	start := func(id string) {
		t.Helper()
		if err := repo.StartDrafting(ctx, id, owner); err != nil {
			t.Fatal(err)
		}
	}
	drafting := func(id string) string {
		t.Helper()
		var yn string
		if err := pool.QueryRow(ctx, `SELECT drafting_yn FROM yu_review WHERE review_id = $1`, id).Scan(&yn); err != nil {
			t.Fatal(err)
		}
		return yn
	}
	run := func(want string) bool {
		t.Helper()
		var status string
		if err := pool.QueryRow(ctx, `SELECT status FROM yu_review_collect_run WHERE run_id = '01JITHANDOVERRUN0000000001'`).Scan(&status); err != nil {
			t.Fatal(err)
		}
		return status == want
	}

	/* The first server drafts and collects; the second waits. */
	first := takeOver(pool, true, itPacing)
	eventually(t, "the first server's lock", func() bool { return aliveHolder(t, ctx, pool) != 0 })
	start(finishing)
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review_collect_run (run_id, started_at, status) VALUES ('01JITHANDOVERRUN0000000001', $1, 'RUNNING')`, time.Now()); err != nil {
		t.Fatal(err)
	}
	logs := captureLogs(t)
	afterNow()
	second := takeOver(pool, true, itPacing)
	eventually(t, "the second server's wait", func() bool { return strings.Contains(logs(), "앞 서버가 아직 일하고 있어") })
	start(own)
	if drafting(finishing) != "Y" || !run("RUNNING") {
		t.Fatal("the work of a server that is still alive must stay open")
	}

	/* The first finishes its draft before it is told to stop, then goes: one "ready", and only what it left open is closed. */
	if _, err := repo.SaveDraft(ctx, reviews.Draft{ReviewID: finishing, Title: "지어낸 초안",
		Blocks: []blocks.Block{{Type: blocks.TypeText, HTML: "<p>지어낸 본문</p>"}}, Report: &compose.Report{}}, "it"); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishDrafting(ctx, finishing, nil); err != nil {
		t.Fatal(err)
	}
	first()
	eventually(t, "closing the first server's run", func() bool { return run("FAILED") })
	/* The Claude calls are closed last; the lock stays with the second server. */
	eventually(t, "the second server's lock", func() bool { return aliveHolder(t, ctx, pool) != 0 })
	if got := outboxRows(t, ctx, pool); len(got) != 1 || got[0].Type != "review.draft.done" || got[0].Path != "/reviews/"+finishing+"/drafts/1" {
		t.Fatalf("a draft finished during the handover = %+v", got)
	}

	/* The second server's session breaks: it takes the lock again and closes nothing it started. */
	before := aliveHolder(t, ctx, pool)
	if _, err := pool.Exec(ctx, `SELECT pg_terminate_backend($1)`, before); err != nil {
		t.Fatal(err)
	}
	eventually(t, "taking the lock again", func() bool { pid := aliveHolder(t, ctx, pool); return pid != 0 && pid != before })
	if drafting(own) != "Y" {
		t.Fatal("a server must not close the draft it started itself")
	}
	second()
	/* A release that cut off a query closes the connection in the background, so the lock goes a moment later. */
	eventually(t, "the ended server giving the lock back", func() bool { return aliveHolder(t, ctx, pool) == 0 })
	if err := repo.FinishDrafting(ctx, own, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM yu_notify_outbox`); err != nil {
		t.Fatal(err)
	}

	/* A server dies while drafting: its connection goes, and the next one tells the owner once. */
	dying, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	conn := dying.Hijack()
	var got bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtext($1))`, aliveLock).Scan(&got); err != nil || !got {
		t.Fatalf("lock = %v, %v", got, err)
	}
	start(orphan)
	logs = captureLogs(t)
	afterNow()
	third := takeOver(pool, true, itPacing)
	defer third()
	eventually(t, "the third server's wait", func() bool { return strings.Contains(logs(), "앞 서버가 아직 일하고 있어") })
	if drafting(orphan) != "Y" {
		t.Fatal("closed before the server was gone")
	}
	_ = conn.PgConn().Conn().Close()
	eventually(t, "closing the dead server's draft", func() bool { return drafting(orphan) == "N" })
	if got := outboxRows(t, ctx, pool); len(got) != 1 || got[0].Type != "review.draft.failed" || got[0].Path != "/reviews/"+orphan {
		t.Fatalf("a dead server's draft = %+v", got)
	}
}

/*
TestHandoverOfThreeIntegration: two older servers are alive when a third starts. One dies while drafting
and the other still works, so nothing is closed; when that one ends too, the dead server's draft is
closed with one failure notification.
*/
func TestHandoverOfThreeIntegration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_handover_three_it")
	if on, err := Prepare(ctx, pool, true); err != nil || !on {
		t.Fatalf("migrate: %v, %v", on, err)
	}
	const owner, orphan = "user-handover-test", "01JITHANDOVER0000000000011"
	repo := reviews.NewRepository(pool).Notifying(true)
	if _, err := repo.CreateReview(ctx, reviews.Review{ReviewID: orphan, OwnerUserID: owner, Status: reviews.StatusUploaded,
		StoreName: "지어낸 가게", SponsoredYn: "N"}, nil, "it"); err != nil {
		t.Fatal(err)
	}
	/* alive is another server's lock session; closing its socket is that server's death. */
	alive := func() (die func()) {
		t.Helper()
		c, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conn := c.Hijack()
		var got bool
		if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock_shared(hashtext($1))`, aliveLock).Scan(&got); err != nil || !got {
			t.Fatalf("lock = %v, %v", got, err)
		}
		return func() { _ = conn.PgConn().Conn().Close() }
	}
	drafting := func() string {
		t.Helper()
		var yn string
		if err := pool.QueryRow(ctx, `SELECT drafting_yn FROM yu_review WHERE review_id = $1`, orphan).Scan(&yn); err != nil {
			t.Fatal(err)
		}
		return yn
	}

	firstDies, secondEnds := alive(), alive()
	if err := repo.StartDrafting(ctx, orphan, owner); err != nil {
		t.Fatal(err)
	}
	afterNow()
	third := takeOver(pool, true, itPacing)
	defer third()
	firstDies()
	time.Sleep(4 * itPacing.settle)
	if drafting() != "Y" {
		t.Fatal("closed while an older server was still alive")
	}
	secondEnds()
	eventually(t, "closing the dead server's draft", func() bool { return drafting() == "N" })
	if got := outboxRows(t, ctx, pool); len(got) != 1 || got[0].Type != "review.draft.failed" || got[0].Path != "/reviews/"+orphan {
		t.Fatalf("a dead server's draft = %+v", got)
	}
}

/* queryHook is a pgx tracer that calls itself with each statement right before it is sent, on the goroutine that sends it. */
type queryHook func(sql string)

func (h queryHook) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	h(data.SQL)
	return ctx
}

func (queryHook) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

/*
TestHandoverLooksTwiceIntegration: a live server's lock session is broken when the next server first looks, and is
back before it looks again. The next server must not close the live server's draft. The lock comes
back right before the second look is sent, so the order holds on a slow machine too. When the live
server dies after all, its draft is closed with one failure notification.
*/
func TestHandoverLooksTwiceIntegration(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, itAdminURL(t), "myworld_yuunnmy_handover_twice_it")
	if on, err := Prepare(ctx, pool, true); err != nil || !on {
		t.Fatalf("migrate: %v, %v", on, err)
	}
	const owner, live = "user-handover-test", "01JITHANDOVER0000000000021"
	repo := reviews.NewRepository(pool).Notifying(true)
	if _, err := repo.CreateReview(ctx, reviews.Review{ReviewID: live, OwnerUserID: owner, Status: reviews.StatusUploaded,
		StoreName: "지어낸 가게", SponsoredYn: "N"}, nil, "it"); err != nil {
		t.Fatal(err)
	}
	if err := repo.StartDrafting(ctx, live, owner); err != nil {
		t.Fatal(err)
	}
	drafting := func() string {
		t.Helper()
		var yn string
		if err := pool.QueryRow(ctx, `SELECT drafting_yn FROM yu_review WHERE review_id = $1`, live).Scan(&yn); err != nil {
			t.Fatal(err)
		}
		return yn
	}

	/* back is the live server's new lock session; it holds nothing until the next server's second look. */
	c, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	back := c.Hijack()
	defer func() { _ = back.PgConn().Conn().Close() }()
	looks := 0
	watched := pool.Config()
	watched.ConnConfig.Tracer = queryHook(func(sql string) {
		if !strings.Contains(sql, "pg_try_advisory_lock(") {
			return
		}
		if looks++; looks != 2 {
			return
		}
		var got bool
		if err := back.QueryRow(ctx, `SELECT pg_try_advisory_lock_shared(hashtext($1))`, aliveLock).Scan(&got); err != nil || !got {
			t.Errorf("the live server's lock = %v, %v", got, err)
		}
	})
	own, err := pgxpool.NewWithConfig(ctx, watched)
	if err != nil {
		t.Fatal(err)
	}
	defer own.Close()

	logs := captureLogs(t)
	afterNow()
	next := takeOver(own, true, itPacing)
	defer next()
	eventually(t, "the next server's second look", func() bool {
		return strings.Contains(logs(), "앞 서버가 아직 일하고 있어") || drafting() == "N"
	})
	if drafting() != "Y" {
		t.Fatal("closed the draft of a live server that was only seen gone once")
	}
	if got := outboxRows(t, ctx, pool); len(got) != 0 {
		t.Fatalf("a live server's draft = %+v", got)
	}

	_ = back.PgConn().Conn().Close()
	eventually(t, "closing the dead server's draft", func() bool { return drafting() == "N" })
	if got := outboxRows(t, ctx, pool); len(got) != 1 || got[0].Type != "review.draft.failed" || got[0].Path != "/reviews/"+live {
		t.Fatalf("a dead server's draft = %+v", got)
	}
}
