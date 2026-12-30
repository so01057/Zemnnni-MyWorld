package app

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/oklog/ulid/v2"
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
	"github.com/so01057/Zemnnni-MyWorld/go-common/withdrawal"

	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/inbox"
	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/live"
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
	/* Only the logout step uses this one, so its logout time touches no other step. */
	userLogout = "it-user-logout"
	/* Only testSend uses this one. */
	userSend = "it-user-send"
	/* testSendKeep fills the first one's room; the second one is a bystander. */
	userFull  = "it-user-full"
	userOther = "it-user-other"
)

// TestIntegration runs against a real Postgres and a real Redis: migrations up and down, the
// consumer (repeats, bad messages, a database failure, a lost consumer group), the inbox API, a user's own notification (POST /send),
// the realtime connection over Redis Pub/Sub and its end on logout, withdrawal and retention. It needs NOTIFY_IT_ADMIN_URL, an admin connection to a throwaway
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

	cfg := platform.Config{ConsumeEvery: 100 * time.Millisecond, WithdrawalEvery: 100 * time.Millisecond, RetentionDays: 90,
		StreamLogoutCheck: 200 * time.Millisecond,
		SendDailyLimit:    platform.DefaultSendDailyLimit, SendKeep: platform.DefaultSendKeep}
	svc := New(pool, rdb, cfg)
	srv := httptest.NewServer(svc.Handler)
	/* Not deferred: it waits for open streams, and those are closed by cleanups registered later. */
	t.Cleanup(srv.Close)
	call := caller(t, srv.URL)
	background := Background(ctx, svc, rdb, cfg)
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
	/* A lower-case id is the same id: the second page again, not the first. */
	var lowered pageBody
	decode(t, call(http.MethodGet, "/rooms/plan/notifications?limit=2&before="+strings.ToLower(*first.Data.NextBefore), userA, nil, http.StatusOK), &lowered)
	if len(lowered.Data.Items) != 1 || lowered.Data.Items[0].ID != second.Data.Items[0].ID {
		t.Fatalf("page before a lower-case id = %+v", lowered.Data)
	}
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

	/* The realtime connection. Two windows of A and one of B; each starts with the counts. */
	call(http.MethodGet, "/stream", "", nil, http.StatusUnauthorized)
	call(http.MethodGet, "/stream?access_token=made-up", "", nil, http.StatusUnauthorized)
	a1, a2, b1 := openStream(t, srv.URL, userA, ""), openStream(t, srv.URL, userA, ""), openStream(t, srv.URL, userB, "")
	for _, s := range []*stream{a1, a2, b1} {
		if e := s.next(t); e.name != inbox.KindUnread {
			t.Fatalf("a connection must start with the counts: %+v", e)
		}
	}
	publish(t, ctx, rdb, event(userA, "plan", "실시간 알림", "plan:live-1", time.Now().UTC()))
	var liveID string
	for _, s := range []*stream{a1, a2} {
		e := s.next(t)
		var n inbox.Pushed
		decode(t, e.data, &n)
		if e.name != inbox.KindNotification || e.id == "" || n.ID != e.id || n.Service != "plan" || n.Title != "실시간 알림" ||
			n.Body != "지어낸 본문" || n.Path != "/it/plan:live-1" || n.Level != "info" {
			t.Fatalf("pushed notification = %+v", e)
		}
		liveID = e.id
		var u inbox.Unread
		if e = s.next(t); e.name != inbox.KindUnread {
			t.Fatalf("the counts must follow the notification: %+v", e)
		}
		decode(t, e.data, &u)
		if u.UnreadCount != 4 || len(u.Rooms) != 2 || u.Rooms[1].Service != "plan" || u.Rooms[1].UnreadCount != 3 {
			t.Fatalf("pushed counts = %+v", u)
		}
	}
	/* B hears nothing of A's. */
	b1.quiet(t, 500*time.Millisecond)
	b1.close()

	/* Reading in one window changes the counts in the others. */
	call(http.MethodPost, "/rooms/plan/read", userA, map[string]string{"upTo": liveID}, http.StatusOK)
	for _, s := range []*stream{a1, a2} {
		var u inbox.Unread
		e := s.next(t)
		decode(t, e.data, &u)
		if e.name != inbox.KindUnread || u.UnreadCount != 1 {
			t.Fatalf("counts after a read = %+v", e)
		}
	}

	/* A window that was away continues after the last event it got. The first of the two it missed
	   happened long ago, so its id sorts before liveID: it is still sent, because it was received after. */
	a2.close()
	publish(t, ctx, rdb, event(userA, "plan", "늦게 온 옛 알림", "plan:live-2", base.Add(-2*time.Hour)))
	if e := a1.next(t); e.name != inbox.KindNotification || e.id >= liveID {
		t.Fatalf("a late notification = %+v", e)
	}
	a1.next(t)
	publish(t, ctx, rdb, event(userA, "invest", "자리를 비운 사이의 알림", "invest:live-3", time.Now().UTC()))
	a1.next(t)
	a1.next(t)
	a2 = openStream(t, srv.URL, userA, strings.ToLower(liveID))
	/* Ones from shortly before liveID come again, ahead of the missed ones. */
	var titles []string
	for _, e := range a2.replay(t) {
		var n inbox.Pushed
		decode(t, e.data, &n)
		if e.name != inbox.KindNotification || e.id == liveID {
			t.Fatalf("replayed = %+v", e)
		}
		titles = append(titles, n.Title)
	}
	if len(titles) < 2 || !slices.Equal(titles[len(titles)-2:], []string{"늦게 온 옛 알림", "자리를 비운 사이의 알림"}) {
		t.Fatalf("replayed = %v", titles)
	}
	/* An id the user does not have: read the lists again. */
	gone := openStream(t, srv.URL, userA, ids.NewULID())
	if e := gone.next(t); e.name != live.EventReset {
		t.Fatalf("an unknown Last-Event-ID = %+v, want reset", e)
	}
	gone.close()
	a2.close()
	failed, err := http.NewRequest(http.MethodGet, srv.URL+BasePath+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	failed.Header.Set(authheader.HeaderUserID, userA)
	failed.Header.Set(live.HeaderLastEventID, "nope")
	if res, err := http.DefaultClient.Do(failed); err != nil || res.StatusCode != http.StatusBadRequest {
		t.Fatalf("a Last-Event-ID that is no ULID = %v, %v, want 400", res, err)
	} else {
		_ = res.Body.Close()
	}

	/* Logout: auth writes the time to Redis, and within a check the connections of tokens issued up to
	   then end. A token issued after it stays connected. The key and the value are what auth writes. */
	issued := time.Now().Unix() - 60
	logoutKey := "auth:logout:" + userLogout
	t.Cleanup(func() { _ = rdb.Del(context.Background(), logoutKey).Err() })
	before := openStreamWithToken(t, srv.URL, userLogout, "", issued)
	if e := before.next(t); e.name != inbox.KindUnread {
		t.Fatalf("first event = %+v, want unread", e)
	}
	if err := rdb.Set(ctx, logoutKey, strconv.FormatInt(issued*1000, 10), time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	before.ended(t)
	after := openStreamWithToken(t, srv.URL, userLogout, "", issued+1)
	if e := after.next(t); e.name != inbox.KindUnread {
		t.Fatalf("first event after the new login = %+v, want unread", e)
	}
	after.quiet(t, time.Second)
	after.close()

	testSend(t, ctx, pool, rdb, cfg, srv.URL)
	testSendKeep(t, ctx, pool, rdb, cfg, srv.URL)
	testRoomQueries(t, ctx, pool)
	testBurst(t, ctx, pool, rdb, cfg)
	testSlowUser(t, ctx, pool, rdb, cfg)
	testCallerLeaves(t, ctx, pool)
	testChangerLeaves(t, ctx, pool, srv.URL)
	testReplay(t, ctx, pool, srv.URL)

	/* Retention: older than 90 days goes, the rest stays. An occurredAt ahead of the time of receipt
	   counts from the time of receipt, so one from the far future goes too once it was kept 90 days. */
	publish(t, ctx, rdb, event(userB, "plan", "오래된 알림", "plan:old", time.Now().UTC().AddDate(0, 0, -91)))
	publish(t, ctx, rdb, event(userB, "plan", "아직 남는 알림", "plan:89", time.Now().UTC().AddDate(0, 0, -89)))
	publish(t, ctx, rdb, event(userB, "plan", "오래전에 받은 먼 미래의 알림", "plan:future-old", time.Now().UTC().AddDate(50, 0, 0)))
	publish(t, ctx, rdb, event(userB, "plan", "방금 받은 먼 미래의 알림", "plan:future-new", time.Now().UTC().AddDate(50, 0, 0)))
	waitDrained(t, ctx, rdb)
	exec(t, ctx, pool, `UPDATE nt_notification SET create_dt = create_dt - interval '91 days' WHERE dedupe_key = 'plan:future-old'`)
	purged, err := svc.Inbox.Purge(ctx, 90)
	if err != nil || purged != 2 {
		t.Fatalf("purge = %d, %v, want 2", purged, err)
	}
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1 AND dedupe_key IN ('plan:old', 'plan:future-old')`, userB); n != 0 {
		t.Fatalf("%d notifications past the retention are left", n)
	}
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1`, userB); n != 4 {
		t.Fatalf("B has %d notifications after the purge, want 4", n)
	}

	/* Withdrawal: A's notifications go, B's stay. */
	if err := rdb.XAdd(ctx, &redis.XAddArgs{Stream: withdrawal.Stream, Values: map[string]any{withdrawal.FieldUserID: userA}}).Err(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the withdrawn user's notifications to be deleted", func() bool {
		return count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1`, userA) == 0
	})
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1`, userB); n != 4 {
		t.Fatalf("B has %d notifications after A withdrew, want 4", n)
	}
	/* The withdrawn user's open connection is ended. */
	a1.ended(t)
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

/*
testSend is POST /send. It sends through a second instance and listens on the first, so the
realtime connection and the request count are both proven across pods.
*/
func testSend(t *testing.T, ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, cfg platform.Config, first string) {
	t.Helper()
	clean := cleanSendCounts(t, rdb, userSend, userB)
	other := httptest.NewServer(New(pool, rdb, cfg).Handler)
	defer other.Close()
	call, callOther := caller(t, first), caller(t, other.URL)
	type sentBody struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}

	call(http.MethodPost, "/send", "", map[string]string{"title": "제목"}, http.StatusUnauthorized)

	window := openStream(t, first, userSend, "")
	if e := window.next(t); e.name != inbox.KindUnread {
		t.Fatalf("first event = %+v, want unread", e)
	}
	var sent, repeat sentBody
	message := map[string]string{"title": "백업이 끝났다", "body": "첫 줄\n둘째 줄", "level": "important", "dedupeKey": "backup:1"}
	decode(t, callOther(http.MethodPost, "/send", userSend, message, http.StatusCreated), &sent)
	var n inbox.Pushed
	e := window.next(t)
	decode(t, e.data, &n)
	if e.name != inbox.KindNotification || n.ID != sent.Data.ID || n.Service != "system" || n.Title != "백업이 끝났다" ||
		n.Body != "첫 줄\n둘째 줄" || n.Path != "" || n.Level != "important" {
		t.Fatalf("pushed = %+v, sent id %s", e, sent.Data.ID)
	}
	var u inbox.Unread
	e = window.next(t)
	decode(t, e.data, &u)
	if e.name != inbox.KindUnread || u.UnreadCount != 1 || len(u.Rooms) != 1 || u.Rooms[0].Service != "system" {
		t.Fatalf("pushed counts = %+v", e)
	}

	/* The same key again: the earlier id, no second row, nothing pushed. */
	decode(t, call(http.MethodPost, "/send", userSend, message, http.StatusOK), &repeat)
	if repeat.Data.ID != sent.Data.ID {
		t.Fatalf("a repeat = %s, want the earlier %s", repeat.Data.ID, sent.Data.ID)
	}
	window.quiet(t, 300*time.Millisecond)
	window.close()
	var page pageBody
	decode(t, call(http.MethodGet, "/rooms/system/notifications", userSend, nil, http.StatusOK), &page)
	if len(page.Data.Items) != 1 || page.Data.Items[0].ID != sent.Data.ID || page.Data.Items[0].Type != "api.message" {
		t.Fatalf("system room = %+v", page.Data)
	}
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1 AND dedupe_key = 'api:backup:1'`, userSend); n != 1 {
		t.Fatalf("%d rows with the prefixed key, want 1", n)
	}
	/* Without a key every request is a new one. */
	for range 2 {
		call(http.MethodPost, "/send", userSend, map[string]string{"title": "키 없음"}, http.StatusCreated)
	}
	call(http.MethodPost, "/send", userSend, map[string]string{"title": " "}, http.StatusBadRequest)
	call(http.MethodPost, "/send", userSend, map[string]string{"title": "제목", "userId": userB}, http.StatusBadRequest)
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1`, userSend); n != 3 {
		t.Fatalf("%d notifications, want 3", n)
	}

	/* The 61st request of the window is refused whichever instance it reaches. */
	clean()
	for i := range inbox.SendLimit {
		to := call
		if i%2 == 1 {
			to = callOther
		}
		to(http.MethodPost, "/send", userSend, message, http.StatusOK)
	}
	for _, to := range []func(string, string, string, any, int) string{call, callOther} {
		if body := to(http.MethodPost, "/send", userSend, message, http.StatusTooManyRequests); code(t, body) != "COMMON429" {
			t.Fatalf("over the limit = %s", body)
		}
	}

	/* The 1001st request of the day too, with its own code. The count is moved up to the last one that passes. */
	clean()
	call(http.MethodPost, "/send", userSend, message, http.StatusOK)
	days, err := rdb.Keys(ctx, "myworld:notify:send-day:"+userSend+":*").Result()
	if err != nil || len(days) != 1 {
		t.Fatalf("the day's count = %v, %v", days, err)
	}
	if err := rdb.Set(ctx, days[0], cfg.SendDailyLimit-1, redis.KeepTTL).Err(); err != nil {
		t.Fatal(err)
	}
	callOther(http.MethodPost, "/send", userSend, message, http.StatusOK)
	for _, to := range []func(string, string, string, any, int) string{call, callOther} {
		if body := to(http.MethodPost, "/send", userSend, message, http.StatusTooManyRequests); code(t, body) != "NOTIFY001" {
			t.Fatalf("over the daily limit = %s", body)
		}
	}
	clean()

	/* Another user with the same key gets a notification of their own, and each repeat answers the caller's. */
	var sentB, repeatB sentBody
	decode(t, call(http.MethodPost, "/send", userB, message, http.StatusCreated), &sentB)
	decode(t, call(http.MethodPost, "/send", userB, message, http.StatusOK), &repeatB)
	decode(t, call(http.MethodPost, "/send", userSend, message, http.StatusOK), &repeat)
	if sentB.Data.ID == sent.Data.ID || repeatB.Data.ID != sentB.Data.ID || repeat.Data.ID != sent.Data.ID {
		t.Fatalf("the same key of two users: %s then %s, and %s then %s", sentB.Data.ID, repeatB.Data.ID, sent.Data.ID, repeat.Data.ID)
	}
	call(http.MethodDelete, "/notifications/"+sentB.Data.ID, userB, nil, http.StatusOK)

	/* No Redis, no count: refused, and nothing is stored. */
	deadRedis := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	defer func() { _ = deadRedis.Close() }()
	dead := httptest.NewServer(New(pool, deadRedis, cfg).Handler)
	defer dead.Close()
	if body := caller(t, dead.URL)(http.MethodPost, "/send", userSend, map[string]string{"title": "제목"}, http.StatusServiceUnavailable); code(t, body) != "COMMON503" {
		t.Fatalf("without Redis = %s", body)
	}
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1`, userSend); n != 3 {
		t.Fatalf("%d notifications after the refusals, want 3", n)
	}
}

/* cleanSendCounts forgets the users' request counts now, at the end of the test, and whenever the returned function is called. */
func cleanSendCounts(t *testing.T, rdb *redis.Client, users ...string) func() {
	clean := func() {
		ctx := context.Background()
		for _, u := range users {
			days, _ := rdb.Keys(ctx, "myworld:notify:send-day:"+u+":*").Result()
			_ = rdb.Del(ctx, append(days, "myworld:notify:send:"+u)...).Err()
		}
	}
	clean()
	t.Cleanup(clean)
	return clean
}

/* How long a notification may take to arrive at worst in testSendKeep. */
const slowestArrival = 500 * time.Millisecond

/*
testSendKeep is the number of kept notifications: the oldest of the user's own go, everything else
stays, and open connections get the right counts and arrivals.
*/
func testSendKeep(t *testing.T, ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, cfg platform.Config, first string) {
	t.Helper()
	clean := cleanSendCounts(t, rdb, userFull, userOther)
	other := httptest.NewServer(New(pool, rdb, cfg).Handler)
	defer other.Close()

	/* Older than all of them: one of another type in the same room, one of another room, and another user's own. */
	start := time.Now().UTC().Add(-time.Hour)
	seed(t, ctx, pool, userFull, "system", "it.made", 1, start.Add(-time.Minute))
	seed(t, ctx, pool, userFull, "plan", "it.made", 1, start.Add(-time.Minute))
	seed(t, ctx, pool, userOther, "system", inbox.SentType, 1, start.Add(-time.Minute))
	own := seed(t, ctx, pool, userFull, "system", inbox.SentType, cfg.SendKeep, start)
	exec(t, ctx, pool, `ANALYZE nt_notification`)

	window := openStream(t, first, userFull, "")
	unread := func(e streamEvent) int64 {
		t.Helper()
		var u inbox.Unread
		decode(t, e.data, &u)
		if e.name != inbox.KindUnread {
			t.Fatalf("event = %+v, want unread", e)
		}
		return u.UnreadCount
	}
	total := int64(cfg.SendKeep) + 2
	if n := unread(window.next(t)); n != total {
		t.Fatalf("unread = %d, want %d", n, total)
	}
	var sent struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	decode(t, caller(t, other.URL)(http.MethodPost, "/send", userFull, map[string]string{"title": "하나 더"}, http.StatusCreated), &sent)
	if e := window.next(t); e.name != inbox.KindNotification || e.id != sent.Data.ID {
		t.Fatalf("pushed = %+v, want %s", e, sent.Data.ID)
	}
	/* One came and the oldest, unread, went. */
	if n := unread(window.next(t)); n != total {
		t.Fatalf("unread after one more = %d, want %d", n, total)
	}
	ownLeft := func() int64 {
		return count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1 AND type = $2`, userFull, inbox.SentType)
	}
	if n := ownLeft(); n != int64(cfg.SendKeep) {
		t.Fatalf("%d of the user's own are kept, want %d", n, cfg.SendKeep)
	}
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE id = $1`, own[0]); n != 0 {
		t.Fatal("the oldest one is still there")
	}
	if n := count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE id = ANY($1)`, []string{own[1], sent.Data.ID}); n != 2 {
		t.Fatalf("%d of the second oldest and the newest are there, want both", n)
	}
	others := func() int64 {
		return count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE (user_id = $1 AND type = 'it.made') OR (user_id = $2 AND create_dt < $3)`,
			userFull, userOther, start)
	}
	if n := others(); n != 3 {
		t.Fatalf("%d of the others are left, want 3", n)
	}

	/* Arrival times of userOther, before and while userFull sends. */
	bystander := openStream(t, first, userOther, "")
	bystander.next(t)
	arrival := func() time.Duration {
		t.Helper()
		at := time.Now()
		if status, err := sendOnce(other.URL, userOther); err != nil || status != http.StatusCreated {
			t.Fatalf("send = %d, %v", status, err)
		}
		/* Counts are told at their own pace: any number of them may come before and after. */
		for {
			switch e := bystander.next(t); e.name {
			case inbox.KindNotification:
				return e.came.Sub(at)
			case inbox.KindUnread:
			default:
				t.Fatalf("event = %+v, want notification or unread", e)
			}
		}
	}
	/* The busy user's connections are opened first. Opening them all at once takes much longer than
	   any notification, and it would count as the arrival of the first one. */
	var opening sync.WaitGroup
	for range inbox.SendLimit {
		opening.Go(func() { _, _ = askOnce(http.MethodGet, other.URL+BasePath+"/rooms", userFull, "") })
	}
	opening.Wait()
	var alone, beside []time.Duration
	for range 30 {
		alone = append(alone, arrival())
	}
	for range 5 {
		clean()
		statuses := make(chan int, inbox.SendLimit)
		var burst sync.WaitGroup
		for range inbox.SendLimit {
			burst.Go(func() {
				status, _ := sendOnce(other.URL, userFull)
				statuses <- status
			})
		}
		for range 8 {
			beside = append(beside, arrival())
		}
		burst.Wait()
		close(statuses)
		for status := range statuses {
			if status != http.StatusCreated {
				t.Fatalf("a send of the busy user = %d", status)
			}
		}
	}
	slices.Sort(alone)
	slices.Sort(beside)
	/* The usual one is the same, and the slowest stays within its bound. */
	if usual := alone[len(alone)/2]; beside[len(beside)/2] > 10*usual || beside[len(beside)-1] > max(10*alone[len(alone)-1], slowestArrival) {
		t.Fatal("arrival times are out of bounds")
	}
	if n := ownLeft(); n != int64(cfg.SendKeep) {
		t.Fatalf("%d of the user's own are kept after many at once, want %d", n, cfg.SendKeep)
	}
	if n := others(); n != 3 {
		t.Fatalf("%d of the others are left after many at once, want 3", n)
	}
}

/* seed stores n unread notifications of the user, a second apart from start, and returns their ids, oldest first. */
func seed(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID, service, typ string, n int, start time.Time) []string {
	t.Helper()
	repo := inbox.NewRepository(pool)
	made := make([]string, n)
	for i := range made {
		at := start.Add(time.Duration(i) * time.Second)
		made[i] = ulid.MustNew(ulid.Timestamp(at), rand.Reader).String()
		e := event(userID, service, "미리 넣은 알림", "seed:"+made[i], at)
		e.Type = typ
		if stored, err := repo.Insert(ctx, ctx, made[i], e, at); err != nil || !stored {
			t.Fatalf("seed = %v, %v", stored, err)
		}
	}
	return made
}

/* manyAtOnce keeps its connections, so sends made at the same time do not each open a new one. */
var manyAtOnce = &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 2 * inbox.SendLimit}}

/* sendOnce is POST /send with a made-up title. */
func sendOnce(base, userID string) (int, error) {
	return askOnce(http.MethodPost, base+BasePath+"/send", userID, `{"title":"지어낸 제목"}`)
}

/* askOnce makes one request and returns its status. Unlike caller it never ends the test, so any goroutine may use it. */
func askOnce(method, url, userID, body string) (int, error) {
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set(authheader.HeaderUserID, userID)
	req.Header.Set(authheader.HeaderUserRole, authheader.RoleUser)
	res, err := manyAtOnce.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()
	_, err = io.Copy(io.Discard, res.Body)
	return res.StatusCode, err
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

/* stream is one open realtime connection, read event by event. */
type stream struct {
	res    *http.Response
	events chan streamEvent
}

type streamEvent struct {
	name, id, data string
	/* When it was read from the connection. */
	came time.Time
}

func openStream(t *testing.T, base, userID, lastID string) *stream {
	t.Helper()
	return openStreamWithToken(t, base, userID, lastID, 0)
}

/* openStreamWithToken sends the token's issue time (Unix seconds) the way the gateway does. Zero leaves it out. */
func openStreamWithToken(t *testing.T, base, userID, lastID string, iat int64) *stream {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, base+BasePath+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(authheader.HeaderUserID, userID)
	req.Header.Set(authheader.HeaderUserRole, authheader.RoleUser)
	if iat != 0 {
		req.Header.Set(authheader.HeaderUserTokenIat, strconv.FormatInt(iat, 10))
	}
	if lastID != "" {
		req.Header.Set(live.HeaderLastEventID, lastID)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("stream as %q = %d %s", userID, res.StatusCode, res.Header.Get("Content-Type"))
	}
	s := &stream{res: res, events: make(chan streamEvent, 256)}
	go func() {
		defer close(s.events)
		sc := bufio.NewScanner(res.Body)
		var e streamEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				/* A block of comment lines only (the heartbeat) is not an event. */
				if e.name != "" {
					e.came = time.Now()
					s.events <- e
				}
				e = streamEvent{}
			case strings.HasPrefix(line, "event: "):
				e.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "id: "):
				e.id = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "data: "):
				e.data = strings.TrimPrefix(line, "data: ")
			}
		}
	}()
	t.Cleanup(s.close)
	return s
}

func (s *stream) close() { _ = s.res.Body.Close() }

func (s *stream) next(t *testing.T) streamEvent {
	t.Helper()
	select {
	case e, ok := <-s.events:
		if !ok {
			t.Fatal("the stream ended")
		}
		return e
	case <-time.After(15 * time.Second):
		t.Fatal("no event in time")
	}
	return streamEvent{}
}

/* replay reads what a connection starts with, up to the counts, and returns what came before those. */
func (s *stream) replay(t *testing.T) []streamEvent {
	t.Helper()
	var out []streamEvent
	for {
		e := s.next(t)
		if e.name == inbox.KindUnread {
			return out
		}
		out = append(out, e)
	}
}

func (s *stream) quiet(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case e, ok := <-s.events:
		t.Fatalf("unexpected event (open %v): %+v", ok, e)
	case <-time.After(d):
	}
}

func (s *stream) ended(t *testing.T) {
	t.Helper()
	deadline := time.After(15 * time.Second)
	for {
		select {
		case _, ok := <-s.events:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("the stream did not end")
		}
	}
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
