package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
	"github.com/so01057/Zemnnni-MyWorld/go-common/withdrawal"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/report"
)

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("still waiting: %s", what)
		}
	}
}

/* send saves body as user from a goroutine, where the test must not be failed: 0 is a request that failed. */
func (a reportAPI) send(user string, body map[string]any) (int, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequest("POST", a.base+reportsPath, bytes.NewReader(raw))
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-User-Id", user)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, err = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, err
}

/* wantOver sends a report that must be refused with code, to be tried again after wait seconds. */
func (a reportAPI) wantOver(user string, body map[string]any, code, wait string) {
	a.t.Helper()
	status, text, header := a.do("POST", "", user, body)
	if status != 429 || !strings.Contains(text, `"code":"`+code+`"`) || header.Get("Retry-After") != wait {
		a.t.Fatalf("save as %s = %d, Retry-After %q, want %s after %s: %.300s", user, status, header.Get("Retry-After"), code, wait, text)
	}
}

/*
databaseClock makes clock_timestamp() in this test's database say what the returned function was
last given. It works because public is put before pg_catalog in the search path.
*/
func databaseClock(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (set func(time.Time)) {
	t.Helper()
	for _, q := range []string{
		`CREATE TABLE it_clock (at TIMESTAMPTZ NOT NULL)`,
		`INSERT INTO it_clock VALUES (now())`,
		`CREATE FUNCTION public.clock_timestamp() RETURNS TIMESTAMPTZ LANGUAGE sql AS 'SELECT at FROM public.it_clock'`,
		`DO $$ BEGIN EXECUTE format('ALTER DATABASE %I SET search_path = public, pg_catalog', current_database()); END $$`,
	} {
		mustExec(t, ctx, pool, q)
	}
	/* The setting holds for new connections. */
	pool.Reset()
	return func(at time.Time) {
		t.Helper()
		mustExec(t, ctx, pool, `UPDATE it_clock SET at = $1`, at)
	}
}

/* How often a user may save, through the API with a database clock the test moves. */
func TestIntegrationReportsUsageLimits(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_usage")
	/* Noon in Korea: 12 hours are left of the day. */
	now := time.Date(2027, 1, 5, 3, 0, 0, 0, time.UTC)
	setClock := databaseClock(t, ctx, pool)
	setClock(now)
	pass := func(d time.Duration) {
		now = now.Add(d)
		setClock(now)
	}
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	r.Route(BasePath, report.NewHandler(report.NewService(report.NewRepository(pool), func() time.Time { return now }), reportConfig.ReportUserIDs).Routes)
	srv := httptest.NewServer(r)
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	const day = "2027-01-05"
	note := func(key string) map[string]any { return releaseBody(key, "plan", day) }
	quiet := func(key string) map[string]any { return plus(note(key), "notify", false) }

	/* New ones and changes count together in a minute. */
	const often = reportOften
	api.want(201, "POST", "", often, note("one"))
	for range 29 {
		api.want(200, "POST", "", often, note("one"))
	}
	pass(20 * time.Second)
	api.wantOver(often, note("one"), "COMMON429", "40")
	api.wantOver(often, note("two"), "COMMON429", "40")
	api.want(404, "GET", "/release/two", often, nil)
	api.want(201, "POST", "", reportOther, note("one"))
	pass(40 * time.Second)
	api.want(201, "POST", "", often, note("two"))

	/* Notified ones in a day. Deleting them gives nothing back. */
	for i := range 50 {
		if i%25 == 0 {
			pass(time.Minute)
		}
		key := fmt.Sprintf("n-%d", i)
		api.want(201, "POST", "", reportOwner, note(key))
		if i > 0 {
			api.want(200, "DELETE", "/release/"+key, reportOwner, nil)
		}
	}
	pass(time.Date(2027, 1, 5, 14, 0, 0, 0, time.UTC).Sub(now))
	api.wantOver(reportOwner, note("more"), "BLOG009", "3600")
	/* Refused, not stored without its notification. */
	api.want(404, "GET", "/release/more", reportOwner, nil)
	const sent = `SELECT count(*) FROM bl_notify_outbox WHERE user_id = $1`
	if n := count(t, ctx, pool, sent, reportOwner); n != 50 {
		t.Fatalf("notifications = %d", n)
	}
	api.want(200, "POST", "", reportOwner, note("n-0"))
	api.want(201, "POST", "", reportOwner, quiet("more"))

	/* All new ones in a day. */
	mustExec(t, ctx, pool, `UPDATE bl_report_usage SET create_count = 199 WHERE user_id = $1`, reportOwner)
	api.want(201, "POST", "", reportOwner, quiet("last"))
	api.want(200, "DELETE", "/release/last", reportOwner, nil)
	api.wantOver(reportOwner, quiet("last"), "BLOG008", "3600")
	api.want(200, "POST", "", reportOwner, note("n-0"))

	/* The day turns at midnight in Korea. */
	pass(time.Hour)
	api.want(201, "POST", "", reportOwner, note("last"))
	if n := count(t, ctx, pool, sent, reportOwner); n != 51 {
		t.Fatalf("notifications after midnight = %d", n)
	}
}

/* Two servers whose clocks disagree take one user's saves together: the limit is still one. */
func TestIntegrationReportsUsageOfTwoServers(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_servers")
	databaseClock(t, ctx, pool)(time.Now())
	var urls []string
	for _, off := range []time.Duration{0, -5 * time.Minute} {
		r := chi.NewRouter()
		r.Use(authheader.Optional)
		svc := report.NewService(report.NewRepository(pool), func() time.Time { return time.Now().Add(off) })
		r.Route(BasePath, report.NewHandler(svc, reportConfig.ReportUserIDs).Routes)
		srv := httptest.NewServer(r)
		defer srv.Close()
		urls = append(urls, srv.URL)
	}
	const perSender = 10
	status := make(chan int, len(urls)*report.MaxUserSaves*perSender)
	var wg sync.WaitGroup
	for _, url := range urls {
		/* As many senders as a user has slots, so only the limit refuses. */
		for range report.MaxUserSaves {
			wg.Go(func() {
				for range perSender {
					got, _ := (reportAPI{t, url}).send(reportOwner, dailyBody(koreaDay(1)))
					status <- got
				}
			})
		}
	}
	wg.Wait()
	close(status)
	got := map[int]int{}
	for s := range status {
		got[s]++
	}
	if got[201] != 1 || got[200] != 29 || got[429] != 30 {
		t.Fatalf("answers = %v, want 30 saves", got)
	}
}

/* A save that waited for the user's lock counts at the time it got it. */
func TestIntegrationReportsUsageAfterTheWait(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_wait")
	srv := httptest.NewServer(Router(pool, reportConfig))
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	began := time.Date(2027, 1, 5, 3, 0, 0, 0, time.UTC)
	setClock := databaseClock(t, ctx, pool)
	setClock(began)
	commit := lockUser(t, ctx, pool, reportOwner)
	done := make(chan int, 1)
	go func() {
		status, _ := api.send(reportOwner, dailyBody(koreaDay(1)))
		done <- status
	}()
	waitForLock(t, ctx, pool)
	setClock(began.Add(time.Minute))
	commit()
	if status := <-done; status != 201 {
		t.Fatalf("the save that waited = %d", status)
	}
	var counted time.Time
	if err := pool.QueryRow(ctx, `SELECT window_dt FROM bl_report_usage WHERE user_id = $1`, reportOwner).Scan(&counted); err != nil || !counted.Equal(began.Add(time.Minute)) {
		t.Fatalf("counted at %s, %v", counted, err)
	}
}

/* Through the real router: a user with all their slots taken waits, and someone else saves. */
func TestIntegrationReportsSlots(t *testing.T) {
	_, pool := reportDatabase(t, "myworld_blog_it_report_slots")
	srv := httptest.NewServer(Router(pool, reportConfig))
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	/* The client keeps the body back until the server asks for it, which it does once it holds a slot. */
	transport := &http.Transport{ExpectContinueTimeout: time.Minute}
	defer transport.CloseIdleConnections()
	reading, ended := make(chan struct{}, report.MaxUserSaves), make(chan error, report.MaxUserSaves)
	for range report.MaxUserSaves {
		body, _ := io.Pipe()
		traced := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{Got100Continue: func() { reading <- struct{}{} }})
		req, err := http.NewRequestWithContext(traced, "POST", srv.URL+reportsPath, body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-User-Id", reportOwner)
		req.Header.Set("Expect", "100-continue")
		go func() {
			resp, err := transport.RoundTrip(req)
			if err == nil {
				resp.Body.Close()
				err = fmt.Errorf("answered %d", resp.StatusCode)
			}
			ended <- err
		}()
	}
	for range report.MaxUserSaves {
		select {
		case <-reading:
		case err := <-ended:
			t.Fatalf("a save ended before its body was read: %v", err)
		case <-time.After(15 * time.Second):
			t.Fatal("still waiting for the server to read the bodies")
		}
	}
	api.wantOver(reportOwner, dailyBody(koreaDay(1)), "COMMON429", "3")
	api.want(201, "POST", "", reportOther, dailyBody(koreaDay(1)))
	cancel()
	/* Not a report, so it stores nothing. Each try ends before the next, so it never fills a slot itself. */
	waitUntil(t, "a slot is free again", func() bool {
		status, _ := api.call("POST", "", reportOwner, map[string]any{})
		return status == 400
	})
	api.want(201, "POST", "", reportOwner, dailyBody(koreaDay(1)))
}

/* Only the configured users save. Everyone else still reads and deletes what is theirs, and only that. */
func TestIntegrationReportsSavers(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_savers")
	serve := func(ids ...string) reportAPI {
		srv := httptest.NewServer(Router(pool, platform.Config{ReportUserIDs: ids}))
		t.Cleanup(srv.Close)
		return reportAPI{t, srv.URL}
	}
	day := koreaDay(1)
	before, after, nobody := serve(reportOwner, reportOther), serve(reportOwner), serve()
	before.want(201, "POST", "", reportOwner, dailyBody(day))
	before.want(201, "POST", "", reportOther, dailyBody(day))
	rows := func() int {
		return count(t, ctx, pool, `SELECT (SELECT count(*) FROM bl_report) + (SELECT count(*) FROM bl_notify_outbox) + (SELECT sum(save_count) FROM bl_report_usage)::int`)
	}
	stored := rows()
	refuse := func(api reportAPI, status int, code, user string) {
		t.Helper()
		for _, body := range []map[string]any{dailyBody(day), releaseBody("note", "plan", day), {}} {
			if text := api.want(status, "POST", "", user, body); !strings.Contains(text, `"code":"`+code+`"`) {
				t.Fatalf("save as %q = %s", user, text)
			}
		}
	}
	for _, user := range []string{reportOther, reportOther + " ADMIN", strings.ToUpper(reportOwner)} {
		refuse(after, 403, "COMMON403", user)
	}
	refuse(nobody, 403, "COMMON403", reportOwner)
	refuse(after, 401, "COMMON401", "")
	if n := rows(); n != stored {
		t.Fatalf("refused saves changed the rows: %d, want %d", n, stored)
	}
	after.want(200, "POST", "", reportOwner, dailyBody(day))
	after.want(201, "POST", "", reportOwner, releaseBody("note", "plan", day))

	/* No longer a saver: their own report is still theirs. */
	if got := after.list("", reportOther).keys(); got != day {
		t.Fatalf("list = %s", got)
	}
	after.want(200, "GET", "/daily/"+day, reportOther, nil)
	after.want(404, "GET", "/release/note", reportOther, nil)
	after.want(404, "DELETE", "/release/note", reportOther, nil)
	after.want(200, "DELETE", "/daily/"+day, reportOther, nil)
	after.want(404, "GET", "/daily/"+day, reportOther, nil)
	after.want(200, "GET", "/daily/"+day, reportOwner, nil)
}

/* lockUser stands for a save of user that has not committed yet. */
func lockUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, user string) (commit func()) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('bl_report:' || $1, 0))`, user); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func waitForLock(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	waitUntil(t, "the second save waits for the first", func() bool {
		return count(t, ctx, pool, `SELECT count(*) FROM pg_locks l JOIN pg_database d ON d.oid = l.database
			WHERE d.datname = current_database() AND l.locktype = 'advisory' AND NOT l.granted`) == 1
	})
}

/* A user's saves run one after another; another user's do not wait for them. */
func TestIntegrationReportsUserLock(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_lock")
	srv := httptest.NewServer(Router(pool, reportConfig))
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	commit := lockUser(t, ctx, pool, reportOwner)
	done := make(chan int, 1)
	go func() {
		status, _ := api.send(reportOwner, dailyBody(koreaDay(1)))
		done <- status
	}()
	waitForLock(t, ctx, pool)
	api.want(201, "POST", "", reportOther, dailyBody(koreaDay(1)))
	commit()
	if status := <-done; status != 201 {
		t.Fatalf("the save that waited = %d", status)
	}
}

/* What runs beside the server: a new report's notification goes out, and a withdrawal removes reports. */
func TestIntegrationReportsBackground(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_background")
	srv := httptest.NewServer(Router(pool, reportConfig))
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	day := koreaDay(1)
	api.want(201, "POST", "", reportOwner, plus(dailyBody(day), "notify", false))
	api.want(201, "POST", "", reportOther, dailyBody(day))
	if err := rdb.XAdd(ctx, &redis.XAddArgs{Stream: withdrawal.Stream, Values: map[string]any{withdrawal.FieldUserID: reportOwner}}).Err(); err != nil {
		t.Fatal(err)
	}
	running, stop := context.WithCancel(ctx)
	defer stop()
	Background(running, pool, platform.Config{RedisHost: mr.Host(), RedisPort: mr.Port()})

	waitUntil(t, "the withdrawn user's report is gone", func() bool {
		return count(t, ctx, pool, `SELECT count(*) FROM bl_report WHERE user_id = $1`, reportOwner) == 0
	})
	waitUntil(t, "the notification went out", func() bool { return len(outbox(t, ctx, pool)) == 0 })
	sent, err := rdb.XRange(ctx, notifyevent.Stream, "-", "+").Result()
	if err != nil || len(sent) != 1 || sent[0].Values["userId"] != reportOther || sent[0].Values["path"] != "/reports/daily/"+day {
		t.Fatalf("sent = %v, %v", sent, err)
	}
	api.want(200, "GET", "/daily/"+day, reportOther, nil)
}
