package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/oklog/ulid/v2"
	"github.com/redis/go-redis/v9"

	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/inbox"
	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/live"
	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/platform"
)

/* Made-up users of the steps in this file. */
const (
	userBusy   = "it-user-busy"
	userSlow   = "it-user-slow"
	userBeside = "it-user-beside"
	userLeaver = "it-user-leaver"
	userRooms  = "it-user-rooms"
	userRooms2 = "it-user-rooms-2"
)

/* countTracer counts the reads of the unread counts, and holds back those of slowUser until hold is closed, once holding is set. */
type countTracer struct {
	reads    atomic.Int64
	held     atomic.Int64
	slowUser string
	hold     chan struct{}
	holding  atomic.Bool
}

func (c *countTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if !strings.HasPrefix(q.SQL, "SELECT service, count(*)") {
		return ctx
	}
	c.reads.Add(1)
	if c.holding.Load() && len(q.Args) > 0 && q.Args[0] == c.slowUser {
		c.held.Add(1)
		select {
		case <-c.hold:
		case <-ctx.Done():
		}
	}
	return ctx
}

func (c *countTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

/* instance is one more notify on the same database and Redis, with its realtime delivery only. */
func instance(t *testing.T, pool *pgxpool.Pool, rdb *redis.Client, cfg platform.Config, tracer *countTracer) string {
	t.Helper()
	pc := pool.Config()
	pc.ConnConfig.Tracer = tracer
	own, err := pgxpool.NewWithConfig(context.Background(), pc)
	if err != nil {
		t.Fatal(err)
	}
	svc := New(own, rdb, cfg)
	srv := httptest.NewServer(svc.Handler)
	ctx, stop := context.WithCancel(context.Background())
	var delivery sync.WaitGroup
	delivery.Go(func() { svc.Live.Run(ctx, svc.Inbox) })
	t.Cleanup(func() {
		stop()
		delivery.Wait()
		srv.Close()
		own.Close()
	})
	return srv.URL
}

/* listening waits until n more instances than before hear the signals. */
func listening(t *testing.T, ctx context.Context, rdb *redis.Client, n int64) {
	t.Helper()
	waitFor(t, "the instances to listen", func() bool {
		return rdb.PubSubNumSub(ctx, live.Channel).Val()[live.Channel] == n
	})
}

func unreadOf(t *testing.T, e streamEvent) int64 {
	t.Helper()
	var u inbox.Unread
	decode(t, e.data, &u)
	return u.UnreadCount
}

/* testBurst sends many at once and listens on two instances: everything arrives, the counts are read far fewer times, and the last ones are right. */
func testBurst(t *testing.T, ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, cfg platform.Config) {
	t.Helper()
	cleanSendCounts(t, rdb, userBusy)
	before := rdb.PubSubNumSub(ctx, live.Channel).Val()[live.Channel]
	tracers := []*countTracer{{}, {}}
	var urls []string
	var windows []*stream
	for _, tr := range tracers {
		urls = append(urls, instance(t, pool, rdb, cfg, tr))
	}
	listening(t, ctx, rdb, before+2)
	for i, url := range urls {
		w := openStream(t, url, userBusy, "")
		w.next(t)
		windows = append(windows, w)
		tracers[i].reads.Store(0)
	}
	var burst sync.WaitGroup
	var failed atomic.Int64
	for i := range inbox.SendLimit {
		burst.Go(func() {
			if status, err := sendOnce(urls[i%2], userBusy); err != nil || status != http.StatusCreated {
				failed.Add(1)
			}
		})
	}
	burst.Wait()
	if n := failed.Load(); n != 0 {
		t.Fatalf("%d sends failed", n)
	}
	for i, w := range windows {
		seen := map[string]bool{}
		var last int64
		for len(seen) < inbox.SendLimit || last != inbox.SendLimit {
			e := w.next(t)
			switch e.name {
			case inbox.KindNotification:
				seen[e.id] = true
			case inbox.KindUnread:
				last = unreadOf(t, e)
			default:
				t.Fatalf("event = %+v", e)
			}
		}
		if n := tracers[i].reads.Load(); n > inbox.SendLimit/3 {
			t.Fatalf("instance %d read the counts too often", i)
		}
	}
}

/* testSlowUser holds back one user's counts on both instances. Another user's notifications and counts still arrive. */
func testSlowUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, cfg platform.Config) {
	t.Helper()
	cleanSendCounts(t, rdb, userSlow, userBeside)
	before := rdb.PubSubNumSub(ctx, live.Channel).Val()[live.Channel]
	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	var urls []string
	var slow, beside []*stream
	tracers := []*countTracer{{slowUser: userSlow, hold: hold}, {slowUser: userSlow, hold: hold}}
	for _, tr := range tracers {
		urls = append(urls, instance(t, pool, rdb, cfg, tr))
	}
	listening(t, ctx, rdb, before+2)
	for _, url := range urls {
		s, b := openStream(t, url, userSlow, ""), openStream(t, url, userBeside, "")
		s.next(t)
		b.next(t)
		slow, beside = append(slow, s), append(beside, b)
	}
	/* Set only now, so the openings were not held. Nothing reads the counts in between. */
	for _, tr := range tracers {
		tr.holding.Store(true)
	}
	/* Registered after the instances' cleanups, so it runs before them. */
	t.Cleanup(release)
	if status, err := sendOnce(urls[0], userSlow); err != nil || status != http.StatusCreated {
		t.Fatalf("send = %d, %v", status, err)
	}
	waitFor(t, "both instances to be held", func() bool { return tracers[0].held.Load() == 1 && tracers[1].held.Load() == 1 })
	at := time.Now()
	if status, err := sendOnce(urls[0], userBeside); err != nil || status != http.StatusCreated {
		t.Fatalf("send = %d, %v", status, err)
	}
	for _, w := range beside {
		if e := w.next(t); e.name != inbox.KindNotification {
			t.Fatalf("event = %+v, want notification", e)
		}
		if e := w.next(t); e.name != inbox.KindUnread || unreadOf(t, e) != 1 {
			t.Fatalf("event = %+v, want unread 1", e)
		}
	}
	/* The held reads end by themselves only after live's load timeout. */
	if time.Since(at) > slowestArrival {
		t.Fatal("arrival time is out of bounds")
	}
	release()
	for _, w := range slow {
		if e := w.next(t); e.name != inbox.KindNotification {
			t.Fatalf("event = %+v, want notification", e)
		}
		if e := w.next(t); e.name != inbox.KindUnread || unreadOf(t, e) != 1 {
			t.Fatalf("event = %+v, want unread 1", e)
		}
	}
}

/* locked holds back every write to the notifications until unlock. blocked reports whether one waits. */
func locked(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (blocked func() bool, unlock func()) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `LOCK TABLE nt_notification IN SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	return func() bool {
		return count(t, ctx, pool, `SELECT count(*) FROM pg_locks l JOIN pg_database d ON d.oid = l.database
			WHERE NOT l.granted AND d.datname = current_database()`) > 0
	}, func() { _ = tx.Rollback(context.Background()) }
}

/* testCallerLeaves is a save whose caller goes away: with no connection yet it stops, in the write it gets a little longer. */
func testCallerLeaves(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	pc := pool.Config()
	pc.MaxConns = 1
	own, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatal(err)
	}
	defer own.Close()
	repo := inbox.NewRepository(own)
	svc := inbox.NewService(repo, nil, 1000)
	/* save starts one, waits for ready, and leaves. It returns how long the save took after that. */
	save := func(key string, ready func() bool, afterLeaving func()) (time.Duration, error) {
		t.Helper()
		callCtx, leave := context.WithCancel(ctx)
		defer leave()
		done := make(chan error, 1)
		go func() {
			_, err := svc.Save(callCtx, event(userLeaver, "plan", "지어낸 제목", key, time.Now().UTC()))
			done <- err
		}()
		waitFor(t, "the save to wait", ready)
		at := time.Now()
		leave()
		afterLeaving()
		err := <-done
		return time.Since(at), err
	}
	stored := func(key string) int64 {
		return count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE user_id = $1 AND dedupe_key = $2`, userLeaver, key)
	}

	/* The only connection is taken. */
	taken, err := own.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	waiting := own.Stat().EmptyAcquireCount()
	took, err := save("plan:left-waiting", func() bool {
		/* No counter shows a waiting Acquire, so give it a moment to get there. */
		time.Sleep(100 * time.Millisecond)
		return own.Stat().EmptyAcquireCount() == waiting
	}, func() {})
	taken.Release()
	if err == nil || took > time.Second || stored("plan:left-waiting") != 0 {
		t.Fatalf("left while waiting for a connection = %v, ended late %v", err, took > time.Second)
	}

	blocked, unlock := locked(t, ctx, pool)
	_, err = save("plan:left-writing", blocked, func() {
		time.Sleep(200 * time.Millisecond)
		unlock()
	})
	if err != nil || stored("plan:left-writing") != 1 {
		t.Fatalf("left while writing = %v, stored %d", err, stored("plan:left-writing"))
	}
	blocked, unlock = locked(t, ctx, pool)
	took, err = save("plan:left-stuck", blocked, func() {})
	unlock()
	if err == nil || took < 2*time.Second || took > 5*time.Second {
		t.Fatalf("left in a write that hangs = %v, within its bounds %v", err, took >= 2*time.Second && took <= 5*time.Second)
	}
}

/* testRoomQueries checks that what works on one room and type leaves the others alone, whatever is newer or older. */
func testRoomQueries(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	repo := inbox.NewRepository(pool)
	start := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	const keep = 3
	/* Another type in the room, the same type in another room, and another user, all both older and newer than the user's own. */
	type kind struct{ user, service, typ string }
	bystanders := []kind{{userRooms, "system", "it.made"}, {userRooms, "plan", inbox.SentType}, {userRooms2, "system", inbox.SentType}}
	var others []string
	for _, at := range []time.Time{start.Add(-time.Minute), start.Add(time.Minute)} {
		for _, k := range bystanders {
			others = append(others, seed(t, ctx, pool, k.user, k.service, k.typ, keep+2, at)...)
		}
	}
	own := seed(t, ctx, pool, userRooms, "system", inbox.SentType, keep+2, start)
	if n, err := repo.TrimType(ctx, userRooms, "system", inbox.SentType, keep); err != nil || n != 2 {
		t.Fatalf("removed %d, %v, want 2", n, err)
	}
	left := func(ids []string) int64 {
		return count(t, ctx, pool, `SELECT count(*) FROM nt_notification WHERE id = ANY($1)`, ids)
	}
	if left(own[:2]) != 0 || left(own[2:]) != keep || left(others) != int64(len(others)) {
		t.Fatalf("left: %d of the oldest, %d of the newest, %d of the %d others", left(own[:2]), left(own[2:]), left(others), len(others))
	}

	/* The same dedupe key in two rooms and for two users is three notifications. */
	ids := map[kind]string{}
	at := start
	for _, k := range []kind{{userRooms, "system", ""}, {userRooms, "plan", ""}, {userRooms2, "system", ""}} {
		at = at.Add(time.Second)
		id := ulid.MustNew(ulid.Timestamp(at), ulid.DefaultEntropy()).String()
		if stored, err := repo.Insert(ctx, ctx, id, event(k.user, k.service, "지어낸 제목", "same-key", at), at); err != nil || !stored {
			t.Fatalf("insert = %v, %v", stored, err)
		}
		ids[k] = id
	}
	for k, want := range ids {
		if id, found, err := repo.IDByKey(ctx, k.user, k.service, "same-key"); err != nil || !found || id != want {
			t.Fatalf("%s %s = %q, %v, %v, want %q", k.user, k.service, id, found, err, want)
		}
	}
	if _, found, err := repo.IDByKey(ctx, userRooms, "invest", "same-key"); err != nil || found {
		t.Fatalf("a room without the key = %v, %v", found, err)
	}
	if !slices.IsSorted(own) {
		t.Fatal("the seeded ids are not in order, so this step proves nothing")
	}
}
