package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
	"github.com/so01057/Zemnnni-MyWorld/go-common/withdrawal"

	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/inbox"
	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/migrations"
)

/*
The stream names are fixed by the contracts, so the test uses a Redis database nothing else uses
(go-common/notifyevent's tests use 15).
*/
const itRedisDB = 14

/* Made-up users. */
const (
	userA = "it-user-a"
	userB = "it-user-b"
)

// TestIntegration runs against a real Postgres and a real Redis: migrations up and down, the
// consumer (repeats, bad messages, a database failure, a lost consumer group), the inbox API,
// withdrawal and retention. It needs NOTIFY_IT_ADMIN_URL, an admin connection to a throwaway
// Postgres, and without it the test is skipped so plain `go test` stays fast and offline. Redis is
// NOTIFY_IT_REDIS_ADDR, by default the local stack's 127.0.0.1:56379, without a password.
//
//	NOTIFY_IT_ADMIN_URL="postgres://postgres@127.0.0.1:55432/postgres?sslmode=disable" \
//	go test -count=1 -run TestIntegration ./internal/app/
func TestIntegration(t *testing.T) {
	adminURL := os.Getenv("NOTIFY_IT_ADMIN_URL")
	if adminURL == "" {
		t.Skip("NOTIFY_IT_ADMIN_URL not set")
	}
	ctx, cancel := context.WithCancel(context.Background())
	pool := freshDatabase(t, ctx, adminURL, "myworld_notify_it")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := Prepare(ctx, pool); err != nil {
		t.Fatalf("second migrate must be a no-op: %v", err)
	}
	rdb := itRedis(t, ctx)

	svc := New(pool)
	srv := httptest.NewServer(svc.Handler)
	defer srv.Close()
	call := caller(t, srv.URL)
	background := Background(ctx, svc, rdb, platform.Config{
		ConsumeEvery: 100 * time.Millisecond, WithdrawalEvery: 100 * time.Millisecond, RetentionDays: 90})
	/* Registered after the pool's and Redis's cleanups, so the readers stop before those close. */
	t.Cleanup(func() {
		cancel()
		background.Wait()
	})

	call(http.MethodGet, "/rooms", "", nil, http.StatusUnauthorized)
	call(http.MethodGet, "/rooms/plan/notifications", "", nil, http.StatusUnauthorized)
	call(http.MethodPost, "/rooms/plan/read", "", map[string]string{"upTo": ids.NewULID()}, http.StatusUnauthorized)
	call(http.MethodDelete, "/notifications/"+ids.NewULID(), "", nil, http.StatusUnauthorized)
	var empty roomsBody
	decode(t, call(http.MethodGet, "/rooms", userA, nil, http.StatusOK), &empty)
	if empty.Data.UnreadCount != 0 || empty.Data.Rooms == nil || len(empty.Data.Rooms) != 0 {
		t.Fatalf("a new user's rooms = %+v", empty.Data)
	}

	/* Published out of order: the list must follow occurredAt, not arrival. */
	base := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	publish(t, ctx, rdb, event(userA, "plan", "두 번째", "plan:2", base.Add(2*time.Minute)))
	publish(t, ctx, rdb, event(userA, "plan", "첫 번째", "plan:1", base.Add(1*time.Minute)))
	/* A message of an unknown version and one with a full address as path sit before good ones. */
	bad := event(userA, "plan", "버전이 다른 알림", "plan:bad-version", base)
	publishRaw(t, ctx, rdb, bad, func(v map[string]any) { v[notifyevent.FieldVersion] = "2" })
	publishRaw(t, ctx, rdb, event(userA, "plan", "밖으로 나가는 알림", "plan:bad-path", base),
		func(v map[string]any) { v[notifyevent.FieldPath] = "https://example.invalid/" })
	publishRaw(t, ctx, rdb, event(userA, "plan", "제목", "plan:no-user", base), func(v map[string]any) { delete(v, notifyevent.FieldUserID) })
	publish(t, ctx, rdb, event(userA, "plan", "세 번째", "plan:3", base.Add(3*time.Minute)))
	/* The same thing twice, as two events: one notification. */
	publish(t, ctx, rdb, event(userA, "plan", "세 번째", "plan:3", base.Add(3*time.Minute)))
	publish(t, ctx, rdb, event(userA, "invest", "투자 알림", "invest:1", base.Add(10*time.Minute)))
	/* Another user with the same dedupe key is another notification. */
	publish(t, ctx, rdb, event(userB, "plan", "B의 알림", "plan:1", base.Add(5*time.Minute)))
	waitDrained(t, ctx, rdb)
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification`); n != 5 {
		t.Fatalf("stored %d notifications, want 5", n)
	}
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE creator <> service OR create_dt IS NULL`); n != 0 {
		t.Fatalf("%d rows without the base columns", n)
	}

	var rooms roomsBody
	decode(t, call(http.MethodGet, "/rooms", userA, nil, http.StatusOK), &rooms)
	if rooms.Data.UnreadCount != 4 || len(rooms.Data.Rooms) != 2 {
		t.Fatalf("rooms = %+v", rooms.Data)
	}
	if r := rooms.Data.Rooms[0]; r.Service != "invest" || r.UnreadCount != 1 || r.Last.Title != "투자 알림" {
		t.Fatalf("newest room = %+v", r)
	}
	if r := rooms.Data.Rooms[1]; r.Service != "plan" || r.UnreadCount != 3 || r.Last.Title != "세 번째" ||
		r.Last.OccurredAt != base.Add(3*time.Minute).Format(time.RFC3339) {
		t.Fatalf("plan room = %+v", r)
	}

	var first, second pageBody
	decode(t, call(http.MethodGet, "/rooms/plan/notifications?limit=2", userA, nil, http.StatusOK), &first)
	if len(first.Data.Items) != 2 || first.Data.Items[0].Title != "세 번째" || first.Data.Items[1].Title != "두 번째" ||
		!first.Data.HasNext || first.Data.NextBefore == nil || *first.Data.NextBefore != first.Data.Items[1].ID {
		t.Fatalf("first page = %+v", first.Data)
	}
	if it := first.Data.Items[0]; it.Service != "plan" || it.Type != "it.made" || it.Body != "지어낸 본문" || it.Path != "/it/plan:3" ||
		it.Level != "info" || it.ReadYn != "N" || it.ReadAt != nil || it.ID != rooms.Data.Rooms[1].Last.ID {
		t.Fatalf("item = %+v", it)
	}
	decode(t, call(http.MethodGet, "/rooms/plan/notifications?limit=2&before="+*first.Data.NextBefore, userA, nil, http.StatusOK), &second)
	if len(second.Data.Items) != 1 || second.Data.Items[0].Title != "첫 번째" || second.Data.HasNext || second.Data.NextBefore != nil {
		t.Fatalf("second page = %+v", second.Data)
	}
	call(http.MethodGet, "/rooms/plan/notifications?limit=0", userA, nil, http.StatusBadRequest)
	call(http.MethodGet, "/rooms/plan/notifications?before=nope", userA, nil, http.StatusBadRequest)
	var none pageBody
	decode(t, call(http.MethodGet, "/rooms/blog/notifications", userA, nil, http.StatusOK), &none)
	if none.Data.Items == nil || len(none.Data.Items) != 0 {
		t.Fatalf("a room without notifications = %+v", none.Data)
	}

	/* User B sees only B's, and cannot read, mark or delete A's. */
	newestA, middleA, oldestA := first.Data.Items[0].ID, first.Data.Items[1].ID, second.Data.Items[0].ID
	var roomsB roomsBody
	decode(t, call(http.MethodGet, "/rooms", userB, nil, http.StatusOK), &roomsB)
	if roomsB.Data.UnreadCount != 1 || len(roomsB.Data.Rooms) != 1 || roomsB.Data.Rooms[0].Last.Title != "B의 알림" {
		t.Fatalf("B's rooms = %+v", roomsB.Data)
	}
	var listB pageBody
	decode(t, call(http.MethodGet, "/rooms/plan/notifications", userB, nil, http.StatusOK), &listB)
	if len(listB.Data.Items) != 1 || listB.Data.Items[0].Title != "B의 알림" {
		t.Fatalf("B's list = %+v", listB.Data)
	}
	call(http.MethodPost, "/rooms/plan/read", userB, map[string]string{"upTo": newestA}, http.StatusOK)
	foreign := call(http.MethodDelete, "/notifications/"+newestA, userB, nil, http.StatusNotFound)
	missing := call(http.MethodDelete, "/notifications/"+ids.NewULID(), userB, nil, http.StatusNotFound)
	if code(t, foreign) != "COMMON404" || code(t, missing) != "COMMON404" {
		t.Fatalf("someone else's and a missing notification must answer alike: %s / %s", foreign, missing)
	}
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1 AND read_at IS NULL`, userA); n != 4 {
		t.Fatalf("A has %d unread after B's calls, want 4", n)
	}

	/* Read up to the middle one, twice: the same result. */
	for range 2 {
		var read struct {
			Data struct {
				Service     string `json:"service"`
				UnreadCount int64  `json:"unreadCount"`
			} `json:"data"`
		}
		decode(t, call(http.MethodPost, "/rooms/plan/read", userA, map[string]string{"upTo": middleA}, http.StatusOK), &read)
		if read.Data.Service != "plan" || read.Data.UnreadCount != 1 {
			t.Fatalf("read = %+v", read.Data)
		}
	}
	if n := count(t, ctx, pool, `SELECT count(DISTINCT read_at) FROM nt_notification WHERE user_id = $1 AND read_at IS NOT NULL`, userA); n != 1 {
		t.Fatalf("a second read changed read_at: %d different times", n)
	}
	call(http.MethodPost, "/rooms/plan/read", userA, map[string]string{"upTo": ""}, http.StatusBadRequest)
	call(http.MethodPost, "/rooms/plan/read", userA, nil, http.StatusBadRequest)
	decode(t, call(http.MethodGet, "/rooms/plan/notifications", userA, nil, http.StatusOK), &first)
	if got := first.Data.Items; len(got) != 3 || got[0].ReadYn != "N" || got[1].ReadYn != "Y" || got[1].ReadAt == nil || got[2].ReadYn != "Y" {
		t.Fatalf("after read = %+v", got)
	}
	decode(t, call(http.MethodGet, "/rooms", userA, nil, http.StatusOK), &rooms)
	if rooms.Data.UnreadCount != 2 || rooms.Data.Rooms[1].UnreadCount != 1 {
		t.Fatalf("rooms after read = %+v", rooms.Data)
	}

	call(http.MethodDelete, "/notifications/"+oldestA, userA, nil, http.StatusOK)
	call(http.MethodDelete, "/notifications/"+oldestA, userA, nil, http.StatusNotFound)
	call(http.MethodDelete, "/notifications/not-an-id", userA, nil, http.StatusNotFound)

	/* The database fails: the message stays unacknowledged in the stream and is stored once it works again. */
	exec(t, ctx, pool, `ALTER TABLE nt_notification RENAME TO nt_notification_away`)
	publish(t, ctx, rdb, event(userA, "plan", "DB가 돌아온 뒤", "plan:after-failure", base.Add(20*time.Minute)))
	waitFor(t, "the message to be taken and left unacknowledged", func() bool {
		p, err := rdb.XPending(ctx, notifyevent.Stream, inbox.Group).Result()
		return err == nil && p.Count == 1
	})
	time.Sleep(300 * time.Millisecond)
	if n := rdb.XLen(ctx, notifyevent.Stream).Val(); n != 1 {
		t.Fatalf("stream holds %d messages while the database fails, want 1", n)
	}
	/* A bad message behind the failing one is still dropped. */
	publishRaw(t, ctx, rdb, event(userA, "plan", "제목", "plan:bad-level", base), func(v map[string]any) { v[notifyevent.FieldLevel] = "loud" })
	waitFor(t, "the bad message behind the failing one to be dropped", func() bool {
		return rdb.XLen(ctx, notifyevent.Stream).Val() == 1
	})
	exec(t, ctx, pool, `ALTER TABLE nt_notification_away RENAME TO nt_notification`)
	waitDrained(t, ctx, rdb)
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1 AND dedupe_key = 'plan:after-failure'`, userA); n != 1 {
		t.Fatalf("the message was stored %d times after the database came back", n)
	}

	/* Redis was emptied: the group is gone and is made again. */
	if err := rdb.Del(ctx, notifyevent.Stream).Err(); err != nil {
		t.Fatal(err)
	}
	publish(t, ctx, rdb, event(userB, "blog", "그룹이 다시 생긴 뒤", "blog:1", base.Add(30*time.Minute)))
	waitDrained(t, ctx, rdb)
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1 AND service = 'blog'`, userB); n != 1 {
		t.Fatalf("stored %d after the group was lost, want 1", n)
	}

	/* Retention: older than 90 days goes, the rest stays. */
	publish(t, ctx, rdb, event(userB, "plan", "오래된 알림", "plan:old", time.Now().UTC().AddDate(0, 0, -91)))
	publish(t, ctx, rdb, event(userB, "plan", "아직 남는 알림", "plan:89", time.Now().UTC().AddDate(0, 0, -89)))
	waitDrained(t, ctx, rdb)
	purged, err := svc.Inbox.Purge(ctx, 90)
	if err != nil || purged != 1 {
		t.Fatalf("purge = %d, %v, want 1", purged, err)
	}
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1`, userB); n != 3 {
		t.Fatalf("B has %d notifications after the purge, want 3", n)
	}

	/* Withdrawal: A's notifications go, B's stay. */
	if err := rdb.XAdd(ctx, &redis.XAddArgs{Stream: withdrawal.Stream, Values: map[string]any{withdrawal.FieldUserID: userA}}).Err(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the withdrawn user's notifications to be deleted", func() bool {
		return count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1`, userA) == 0
	})
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1`, userB); n != 3 {
		t.Fatalf("B has %d notifications after A withdrew, want 3", n)
	}
	decode(t, call(http.MethodGet, "/rooms", userA, nil, http.StatusOK), &empty)
	if empty.Data.UnreadCount != 0 || len(empty.Data.Rooms) != 0 {
		t.Fatalf("a withdrawn user's rooms = %+v", empty.Data)
	}

	/* Stop the readers before the tables go away, then take the migrations down and up again. */
	cancel()
	background.Wait()
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	bg := context.Background()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName(platform.GooseTable))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(bg, 0); err != nil {
		t.Fatalf("migrate down: %v", err)
	}
	if n := count(t, bg, pool, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name <> $1`, platform.GooseTable); n != 0 {
		t.Fatalf("%d tables left after down", n)
	}
	if err := Prepare(bg, pool); err != nil {
		t.Fatalf("migrate up after down: %v", err)
	}
	if n := count(t, bg, pool, `SELECT count(*) FROM nt_notification`); n != 0 {
		t.Fatalf("the table has %d rows after down and up", n)
	}
}

type roomsBody struct {
	Data struct {
		UnreadCount int64 `json:"unreadCount"`
		Rooms       []struct {
			Service     string `json:"service"`
			UnreadCount int64  `json:"unreadCount"`
			Last        struct {
				ID         string `json:"id"`
				Title      string `json:"title"`
				OccurredAt string `json:"occurredAt"`
			} `json:"last"`
		} `json:"rooms"`
	} `json:"data"`
}

type pageBody struct {
	Data struct {
		Items []struct {
			ID         string  `json:"id"`
			Service    string  `json:"service"`
			Type       string  `json:"type"`
			Title      string  `json:"title"`
			Body       string  `json:"body"`
			Path       string  `json:"path"`
			Level      string  `json:"level"`
			OccurredAt string  `json:"occurredAt"`
			ReadYn     string  `json:"readYn"`
			ReadAt     *string `json:"readAt"`
		} `json:"items"`
		HasNext    bool    `json:"hasNext"`
		NextBefore *string `json:"nextBefore"`
	} `json:"data"`
}

func event(userID, service, title, dedupe string, at time.Time) notifyevent.Event {
	return notifyevent.Event{Version: notifyevent.Version, EventID: ids.NewULID(), UserID: userID, Service: service,
		Type: "it.made", Title: title, Body: "지어낸 본문", Path: "/it/" + dedupe, Level: notifyevent.LevelInfo,
		DedupeKey: dedupe, OccurredAt: at}
}

func publish(t *testing.T, ctx context.Context, rdb *redis.Client, e notifyevent.Event) {
	t.Helper()
	if err := e.Validate(); err != nil {
		t.Fatalf("the test's own event is invalid: %v", err)
	}
	publishRaw(t, ctx, rdb, e, nil)
}

/* publishRaw adds the event's fields after change edited them, the way a publisher that skipped the checks would. */
func publishRaw(t *testing.T, ctx context.Context, rdb *redis.Client, e notifyevent.Event, change func(map[string]any)) {
	t.Helper()
	values := map[string]any{}
	kv := e.Values()
	for i := 0; i < len(kv); i += 2 {
		values[kv[i].(string)] = kv[i+1]
	}
	if change != nil {
		change(values)
	}
	if err := rdb.XAdd(ctx, &redis.XAddArgs{Stream: notifyevent.Stream, Values: values}).Err(); err != nil {
		t.Fatal(err)
	}
}

/* waitDrained waits until every published message was handled: nothing left in the stream, nothing unacknowledged. */
func waitDrained(t *testing.T, ctx context.Context, rdb *redis.Client) {
	t.Helper()
	waitFor(t, "the stream to be empty and acknowledged", func() bool {
		if rdb.XLen(ctx, notifyevent.Stream).Val() != 0 {
			return false
		}
		p, err := rdb.XPending(ctx, notifyevent.Stream, inbox.Group).Result()
		return err == nil && p.Count == 0
	})
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func itRedis(t *testing.T, ctx context.Context) *redis.Client {
	t.Helper()
	addr := os.Getenv("NOTIFY_IT_REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:56379"
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr, DB: itRedisDB})
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis %s: %v", addr, err)
	}
	clean := func() { _ = rdb.Del(context.Background(), notifyevent.Stream, withdrawal.Stream).Err() }
	clean()
	t.Cleanup(func() {
		clean()
		_ = rdb.Close()
	})
	return rdb
}

func freshDatabase(t *testing.T, ctx context.Context, adminURL, name string) *pgxpool.Pool {
	t.Helper()
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	for _, q := range []string{"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)", "CREATE DATABASE " + name} {
		if _, err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	pc, err := pgxpool.ParseConfig(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	pc.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func exec(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(ctx, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func count(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

/* caller sends one request under BasePath as userID (empty: not signed in) and returns the body after checking the status. */
func caller(t *testing.T, base string) func(method, path, userID string, body any, want int) string {
	return func(method, path, userID string, body any, want int) string {
		t.Helper()
		var rd io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			rd = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, base+BasePath+path, rd)
		if err != nil {
			t.Fatal(err)
		}
		if userID != "" {
			req.Header.Set(authheader.HeaderUserID, userID)
			req.Header.Set(authheader.HeaderUserRole, authheader.RoleUser)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		out, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Fatalf("%s %s as %q = %d, want %d: %s", method, path, userID, res.StatusCode, want, out)
		}
		return string(out)
	}
}

func decode(t *testing.T, body string, v any) {
	t.Helper()
	if err := json.NewDecoder(strings.NewReader(body)).Decode(v); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
}

func code(t *testing.T, body string) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	decode(t, body, &p)
	return p.Code
}
