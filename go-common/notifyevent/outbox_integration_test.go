package notifyevent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// The integration tests run against a real Postgres, and the ones that publish also against a
// real Redis. They need NOTIFYEVENT_IT_ADMIN_URL (an admin connection to a throwaway Postgres)
// and NOTIFYEVENT_IT_REDIS_ADDR (host:port of a throwaway Redis without a password). Without
// them they are skipped, so plain `go test` stays fast and offline. With the local stack up:
//
//	NOTIFYEVENT_IT_ADMIN_URL="postgres://postgres@127.0.0.1:55432/postgres?sslmode=disable" \
//	NOTIFYEVENT_IT_REDIS_ADDR=127.0.0.1:56379 go test -count=1 -run Integration ./notifyevent/
const (
	itTable OutboxTable = "it_notify_outbox"
	/* The stream name is fixed by the contract, so the tests use a Redis database nothing else uses. */
	itRedisDB = 15
	/* The same columns as the DDL in docs/reference/notification-events.md. */
	itDDL = `CREATE TABLE it_notify_outbox (
    event_id    VARCHAR(26)   NOT NULL,
    version     VARCHAR(10)   NOT NULL,
    user_id     VARCHAR(50)   NOT NULL,
    service     VARCHAR(20)   NOT NULL,
    type        VARCHAR(60)   NOT NULL,
    title       VARCHAR(200)  NOT NULL,
    body        VARCHAR(1000) NOT NULL DEFAULT '',
    path        VARCHAR(500)  NOT NULL DEFAULT '',
    level       VARCHAR(10)   NOT NULL,
    dedupe_key  VARCHAR(200)  NOT NULL,
    occurred_at TIMESTAMP(6)  NOT NULL,
    creator     VARCHAR(50),
    create_dt   TIMESTAMP(6),
    modifier    VARCHAR(50),
    modify_dt   TIMESTAMP(6),
    CONSTRAINT pk_it_notify_outbox PRIMARY KEY (event_id)
)`
)

func itPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	adminURL := os.Getenv("NOTIFYEVENT_IT_ADMIN_URL")
	if adminURL == "" {
		t.Skip("NOTIFYEVENT_IT_ADMIN_URL not set")
	}
	const name = "myworld_notifyevent_it"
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
	if _, err := pool.Exec(ctx, itDDL); err != nil {
		t.Fatal(err)
	}
	return pool
}

func itRedis(t *testing.T, ctx context.Context) *redis.Client {
	t.Helper()
	addr := os.Getenv("NOTIFYEVENT_IT_REDIS_ADDR")
	if addr == "" {
		t.Skip("NOTIFYEVENT_IT_REDIS_ADDR not set")
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr, DB: itRedisDB})
	t.Cleanup(func() {
		_ = rdb.Del(context.Background(), Stream).Err()
		_ = rdb.Close()
	})
	if err := rdb.Del(ctx, Stream).Err(); err != nil {
		t.Fatal(err)
	}
	return rdb
}

func newEvent(n int) Event {
	return Event{
		UserID: "01ituser000000000000000000", Service: ServicePlan, Type: "it.sample",
		Title: fmt.Sprintf("제목 %d", n), Body: "본문\n둘째 줄", Path: "/events/1",
		Level: LevelImportant, DedupeKey: fmt.Sprintf("it:%d", n),
	}
}

// enqueue commits n events, one transaction each, and returns their IDs in the order Relay
// reads them, which is event_id order. That is not always the order they were made in: two
// ULIDs made in the same millisecond sort by their random part.
func enqueue(t *testing.T, ctx context.Context, pool *pgxpool.Pool, n int) []string {
	t.Helper()
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		e, err := Enqueue(ctx, tx, itTable, newEvent(i))
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		out = append(out, e.EventID)
	}
	sort.Strings(out)
	return out
}

func rowCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM it_notify_outbox`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

type recorder struct {
	mu    sync.Mutex
	seen  map[string]int
	delay time.Duration
}

func (r *recorder) send(_ context.Context, e Event) error {
	time.Sleep(r.delay)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seen == nil {
		r.seen = map[string]int{}
	}
	r.seen[e.EventID]++
	return nil
}

func TestIntegrationEnqueueFollowsTheTransaction(t *testing.T) {
	ctx := context.Background()
	pool := itPool(t, ctx)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Enqueue(ctx, tx, itTable, newEvent(1)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if n := rowCount(t, ctx, pool); n != 0 {
		t.Fatalf("rolled back, but %d rows stayed", n)
	}

	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	bad := newEvent(2)
	bad.Path = "//evil.example"
	if _, err := Enqueue(ctx, tx, itTable, bad); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid event: want ErrInvalid, got %v", err)
	}
	if _, err := Enqueue(ctx, tx, "it_other", newEvent(2)); err == nil {
		t.Fatal("a table that is not an outbox must be refused")
	}
	preset := newEvent(2)
	preset.EventID = "01JFZZZZZZZZZZZZZZZZZZZZZZ"
	if _, err := Enqueue(ctx, tx, itTable, preset); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an event that brings its own eventId: want ErrInvalid, got %v", err)
	}
	/* A refused event never reached the database, so the caller's transaction still works. */
	stored, err := Enqueue(ctx, tx, itTable, newEvent(3))
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if n := rowCount(t, ctx, pool); n != 1 {
		t.Fatalf("committed one event, found %d rows", n)
	}
	if stored.EventID == "" || stored.Version != Version || stored.OccurredAt.IsZero() || stored.Validate() != nil {
		t.Fatalf("stored event is not filled in: %+v", stored)
	}

	/* What the relay reads back is the event that was stored. */
	rec := map[string]Event{}
	sent, _, err := relayOnce(ctx, pool, itTable, func(_ context.Context, e Event) error {
		rec[e.EventID] = e
		return nil
	}, defaultLimits)
	if err != nil || sent != 1 {
		t.Fatalf("relayOnce = %d, %v", sent, err)
	}
	got := rec[stored.EventID]
	if !got.OccurredAt.Equal(stored.OccurredAt) {
		t.Fatalf("occurredAt = %v, want %v", got.OccurredAt, stored.OccurredAt)
	}
	got.OccurredAt = stored.OccurredAt
	if got != stored {
		t.Fatalf("read back %+v, want %+v", got, stored)
	}
}

// Enqueue never repeats an eventId, so the primary key can only be hit by a ULID collision or
// by code that writes the row itself. When it is, the caller gets a named error, and
// PostgreSQL has already aborted its transaction.
func TestIntegrationDuplicateEventIDIsNamedAndAbortsTheTransaction(t *testing.T) {
	ctx := context.Background()
	pool := itPool(t, ctx)
	quoted, _ := itTable.quoted()
	e := newEvent(1)
	e.Version, e.EventID, e.OccurredAt = Version, "01JFZZZZZZZZZZZZZZZZZZZZZZ", time.Now().UTC()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := insert(ctx, tx, quoted, e, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	err = insert(ctx, tx, quoted, e, time.Now().UTC())
	if !errors.Is(err, ErrDuplicateEvent) {
		t.Fatalf("second insert of the same eventId: want ErrDuplicateEvent, got %v", err)
	}
	if errors.Is(err, ErrInvalid) {
		t.Fatal("a duplicate is not an invalid event: the transaction is no longer usable")
	}
	if _, err := tx.Exec(ctx, `SELECT 1`); err == nil {
		t.Fatal("the transaction should be aborted after the duplicate")
	}
	if err := tx.Commit(ctx); err == nil {
		t.Fatal("commit after the duplicate must not succeed")
	}
	if n := rowCount(t, ctx, pool); n != 0 {
		t.Fatalf("the aborted transaction left %d rows", n)
	}
}

// A row that did not come through Enqueue and fails Validate is sent as it is: the relay does
// not check rows, so it cannot get stuck on one. The receiver's Parse refuses it.
func TestIntegrationBadRowDoesNotBlockTheRowsBehindIt(t *testing.T) {
	ctx := context.Background()
	pool := itPool(t, ctx)
	/* The lowest event_id, so the bad rows are first in line. */
	for i, bad := range []struct{ id, version, service, path string }{
		{"00000000000000000000000001", "1", "plan", "//evil.example"},
		{"00000000000000000000000002", "1", "nobody", "/x"},
		{"00000000000000000000000003", "9", "plan", "/x"},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO it_notify_outbox
			(event_id, version, user_id, service, type, title, path, level, dedupe_key, occurred_at)
			VALUES ($1, $2, 'u', $3, 'it.bad', 'bad', $4, 'info', $5, now())`,
			bad.id, bad.version, bad.service, bad.path, fmt.Sprintf("bad:%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	good := enqueue(t, ctx, pool, 4)

	var sent []Event
	n, _, err := relayOnce(ctx, pool, itTable, func(_ context.Context, e Event) error {
		sent = append(sent, e)
		return nil
	}, defaultLimits)
	if err != nil || n != 7 {
		t.Fatalf("relayOnce = %d, %v, want all 7 rows sent", n, err)
	}
	if left := rowCount(t, ctx, pool); left != 0 {
		t.Fatalf("%d rows left behind the bad ones", left)
	}
	refused, accepted := 0, map[string]bool{}
	for _, e := range sent {
		msg := map[string]any{}
		vals := e.Values()
		for i := 0; i < len(vals); i += 2 {
			msg[vals[i].(string)] = vals[i+1]
		}
		if got, err := Parse(msg); err != nil {
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("a bad row must be refused as ErrInvalid, got %v", err)
			}
			refused++
		} else {
			accepted[got.EventID] = true
		}
	}
	if refused != 3 || len(accepted) != 4 {
		t.Fatalf("receiver refused %d and accepted %d, want 3 and 4", refused, len(accepted))
	}
	for _, id := range good {
		if !accepted[id] {
			t.Fatalf("%s was held back by a bad row", id)
		}
	}
}

func TestIntegrationRelayDeletesOnlyWhatWasSent(t *testing.T) {
	ctx := context.Background()
	pool := itPool(t, ctx)
	idsInOrder := enqueue(t, ctx, pool, 5)

	var got []string
	down := errors.New("redis down")
	sent, more, err := relayOnce(ctx, pool, itTable, func(_ context.Context, e Event) error {
		if len(got) == 2 {
			return down
		}
		got = append(got, e.EventID)
		return nil
	}, defaultLimits)
	if !errors.Is(err, down) || sent != 2 || more {
		t.Fatalf("relayOnce = %d, %v, %v", sent, more, err)
	}
	if got[0] != idsInOrder[0] || got[1] != idsInOrder[1] {
		t.Fatalf("sent %v, want the two oldest of %v", got, idsInOrder)
	}
	if n := rowCount(t, ctx, pool); n != 3 {
		t.Fatalf("want the 3 unsent rows left, found %d", n)
	}

	rec := &recorder{}
	if sent, _, err := relayOnce(ctx, pool, itTable, rec.send, defaultLimits); err != nil || sent != 3 {
		t.Fatalf("second round = %d, %v", sent, err)
	}
	for _, id := range idsInOrder[:2] {
		if rec.seen[id] != 0 {
			t.Fatalf("%s was sent again after it was deleted", id)
		}
	}
	if n := rowCount(t, ctx, pool); n != 0 {
		t.Fatalf("%d rows left", n)
	}
}

func TestIntegrationTwoRelaysNeverTakeTheSameRow(t *testing.T) {
	ctx := context.Background()
	pool := itPool(t, ctx)
	const extra = 10
	all := enqueue(t, ctx, pool, batch+extra)

	/* One relay holds the oldest batch and has not finished. */
	holder, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	quoted, _ := itTable.quoted()
	held, err := claim(ctx, holder, quoted)
	if err != nil || len(held) != batch {
		t.Fatalf("claim = %d rows, %v", len(held), err)
	}

	/* The other one must skip those rows without waiting for them. */
	rec := &recorder{}
	short, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	sent, _, err := relayOnce(short, pool, itTable, rec.send, defaultLimits)
	if err != nil || sent != extra {
		t.Fatalf("while the batch is held: relayOnce = %d, %v, want %d", sent, err, extra)
	}
	for _, e := range held {
		if rec.seen[e.EventID] != 0 {
			t.Fatalf("%s is held by the other relay and was sent anyway", e.EventID)
		}
	}
	/* The holder dies without sending: its rows are free again. */
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	/* Then two relays drain the rest at the same time. */
	rec.delay = time.Millisecond
	more := enqueue(t, ctx, pool, 3*batch)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				sent, _, err := relayOnce(ctx, pool, itTable, rec.send, defaultLimits)
				if err != nil {
					errs <- err
					return
				}
				if sent == 0 {
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	/* A relay that found every row held returns 0 and stops, so sweep what is left. */
	for {
		sent, _, err := relayOnce(ctx, pool, itTable, rec.send, defaultLimits)
		if err != nil {
			t.Fatal(err)
		}
		if sent == 0 {
			break
		}
	}
	for _, id := range append(all, more...) {
		if rec.seen[id] != 1 {
			t.Fatalf("%s was sent %d times, want once", id, rec.seen[id])
		}
	}
	if n := rowCount(t, ctx, pool); n != 0 {
		t.Fatalf("%d rows left", n)
	}
}

func TestIntegrationRelaySendsAgainAfterRedisFailure(t *testing.T) {
	ctx := context.Background()
	rdb := itRedis(t, ctx)
	pool := itPool(t, ctx)
	const count = batch + 5
	want := enqueue(t, ctx, pool, count)

	/* Nothing listens on port 1: every XADD fails the way it does when Redis is down. */
	dead := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DB: itRedisDB, MaxRetries: -1, DialTimeout: 200 * time.Millisecond})
	defer func() { _ = dead.Close() }()
	runRelay(ctx, pool, dead, 700*time.Millisecond)
	if n := rowCount(t, ctx, pool); n != count {
		t.Fatalf("Redis is down, so every row must stay: %d of %d left", n, count)
	}

	stop := startRelay(ctx, pool, rdb)
	deadline := time.Now().Add(10 * time.Second)
	for rowCount(t, ctx, pool) > 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	if n := rowCount(t, ctx, pool); n != 0 {
		t.Fatalf("Redis is back, but %d rows were not sent", n)
	}

	msgs, err := rdb.XRange(ctx, Stream, "-", "+").Result()
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != count {
		t.Fatalf("stream holds %d messages, want %d", len(msgs), count)
	}
	for i, m := range msgs {
		e, err := Parse(m.Values)
		if err != nil {
			t.Fatalf("message %d does not pass the receiver's Parse: %v", i, err)
		}
		if e.EventID != want[i] {
			t.Fatalf("message %d is %s, want %s (oldest first)", i, e.EventID, want[i])
		}
		if e.Body != "본문\n둘째 줄" || e.Path != "/events/1" || e.Level != LevelImportant {
			t.Fatalf("message %d lost a field: %+v", i, e)
		}
	}
}

func startRelay(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		Relay(ctx, pool, rdb, itTable, 20*time.Millisecond)
	}()
	return func() {
		cancel()
		<-done
	}
}

func runRelay(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, d time.Duration) {
	stop := startRelay(ctx, pool, rdb)
	time.Sleep(d)
	stop()
}
