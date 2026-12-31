package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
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

/* wantOver sends a report that must be refused with code, to be tried again after wait seconds. */
func (a reportAPI) wantOver(user string, body map[string]any, code, wait string) {
	a.t.Helper()
	status, text, header := a.do("POST", "", user, body)
	if status != 429 || !strings.Contains(text, `"code":"`+code+`"`) || header.Get("Retry-After") != wait {
		a.t.Fatalf("save as %s = %d, Retry-After %q, want %s after %s: %.300s", user, status, header.Get("Retry-After"), code, wait, text)
	}
}

/* How often a user may save, through the API with a clock the test moves. */
func TestIntegrationReportsUsageLimits(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_usage")
	/* Noon in Korea: 12 hours are left of the day. */
	now := time.Date(2027, 1, 5, 3, 0, 0, 0, time.UTC)
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	r.Route(BasePath, report.NewHandler(report.NewService(report.NewRepository(pool), func() time.Time { return now })).Routes)
	srv := httptest.NewServer(r)
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	const day = "2027-01-05"
	note := func(key string) map[string]any { return releaseBody(key, "plan", day) }
	quiet := func(key string) map[string]any { return plus(note(key), "notify", false) }

	/* New ones and changes count together in a minute. */
	const often = "01itreportoften00000000000"
	api.want(201, "POST", "", often, note("one"))
	for range 29 {
		api.want(200, "POST", "", often, note("one"))
	}
	now = now.Add(20 * time.Second)
	api.wantOver(often, note("one"), "COMMON429", "40")
	api.wantOver(often, note("two"), "COMMON429", "40")
	api.want(404, "GET", "/release/two", often, nil)
	api.want(201, "POST", "", reportOther, note("one"))
	now = now.Add(40 * time.Second)
	api.want(201, "POST", "", often, note("two"))

	/* Notified ones in a day. Deleting them gives nothing back. */
	for i := range 50 {
		if i%25 == 0 {
			now = now.Add(time.Minute)
		}
		key := fmt.Sprintf("n-%d", i)
		api.want(201, "POST", "", reportOwner, note(key))
		if i > 0 {
			api.want(200, "DELETE", "/release/"+key, reportOwner, nil)
		}
	}
	now = time.Date(2027, 1, 5, 14, 0, 0, 0, time.UTC)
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
	now = now.Add(time.Hour)
	api.want(201, "POST", "", reportOwner, note("last"))
	if n := count(t, ctx, pool, sent, reportOwner); n != 51 {
		t.Fatalf("notifications after midnight = %d", n)
	}
}

/* Through the real router: a user with all their slots taken waits, and someone else saves. */
func TestIntegrationReportsSlots(t *testing.T) {
	_, pool := reportDatabase(t, "myworld_blog_it_report_slots")
	srv := httptest.NewServer(Router(pool, platform.Config{}))
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for range report.MaxUserSaves {
		body, send := io.Pipe()
		req, err := http.NewRequestWithContext(ctx, "POST", srv.URL+reportsPath, body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-User-Id", reportOwner)
		go func() {
			if resp, err := http.DefaultClient.Do(req); err == nil {
				resp.Body.Close()
			}
		}()
		/* Returns once the transport has taken it. */
		if _, err := io.WriteString(send, "{"); err != nil {
			t.Fatal(err)
		}
	}
	/* Not a report, so it stores nothing while a slot is still free. */
	waitUntil(t, "every slot of the user is taken", func() bool {
		status, _ := api.call("POST", "", reportOwner, map[string]any{})
		return status == 429
	})
	api.wantOver(reportOwner, dailyBody(koreaDay(1)), "COMMON429", "3")
	api.want(201, "POST", "", reportOther, dailyBody(koreaDay(1)))
	cancel()
	waitUntil(t, "the slots are free again", func() bool {
		status, _ := api.call("POST", "", reportOwner, map[string]any{})
		return status == 400
	})
	api.want(201, "POST", "", reportOwner, dailyBody(koreaDay(1)))
}

/* A user's saves run one after another; another user's do not wait for them. */
func TestIntegrationReportsUserLock(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_lock")
	srv := httptest.NewServer(Router(pool, platform.Config{}))
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	/* Stands for a save of the owner that has not committed yet. */
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('bl_report:' || $1, 0))`, reportOwner); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		status, _ := api.call("POST", "", reportOwner, dailyBody(koreaDay(1)))
		done <- status
	}()
	waitUntil(t, "the second save waits for the first", func() bool {
		return count(t, ctx, pool, `SELECT count(*) FROM pg_locks l JOIN pg_database d ON d.oid = l.database
			WHERE d.datname = current_database() AND l.locktype = 'advisory' AND NOT l.granted`) == 1
	})
	api.want(201, "POST", "", reportOther, dailyBody(koreaDay(1)))
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if status := <-done; status != 201 {
		t.Fatalf("the save that waited = %d", status)
	}
}

/* What runs beside the server: a new report's notification goes out, and a withdrawal removes reports. */
func TestIntegrationReportsBackground(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_background")
	srv := httptest.NewServer(Router(pool, platform.Config{}))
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
