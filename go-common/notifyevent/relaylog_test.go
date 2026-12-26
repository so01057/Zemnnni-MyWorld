package notifyevent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type logLine struct {
	level slog.Level
	msg   string
	attrs map[string]string
}

type lineRecorder struct {
	mu    sync.Mutex
	lines []logLine
}

func (r *lineRecorder) Enabled(context.Context, slog.Level) bool { return true }
func (r *lineRecorder) WithAttrs([]slog.Attr) slog.Handler       { return r }
func (r *lineRecorder) WithGroup(string) slog.Handler            { return r }
func (r *lineRecorder) Handle(_ context.Context, rec slog.Record) error {
	l := logLine{level: rec.Level, msg: rec.Message, attrs: map[string]string{}}
	rec.Attrs(func(a slog.Attr) bool {
		l.attrs[a.Key] = a.Value.String()
		return true
	})
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, l)
	return nil
}

func (r *lineRecorder) all() []logLine {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]logLine(nil), r.lines...)
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

const (
	msgFirst   = "[notifyevent.Relay] 발행 실패, 다음 주기에 다시 시도"
	msgOngoing = "[notifyevent.Relay] 발행 실패가 이어짐"
	msgChanged = "[notifyevent.Relay] 발행 실패, 오류가 바뀜"
	msgBack    = "[notifyevent.Relay] 발행이 다시 됨"
)

func newTestFailureLog() (*failureLog, *lineRecorder, *fakeClock) {
	rec := &lineRecorder{}
	clock := &fakeClock{t: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	f := newFailureLog("it_notify_outbox")
	f.now = clock.now
	f.logger = slog.New(rec)
	return f, rec, clock
}

/* What a dead Redis gives: a dial error whose text changes every round (the local port). */
func redisDown(round int) error {
	return &roundError{step: stepSend, eventID: "01JZZZZZZZZZZZZZZZZZZZZZZZ", service: "plan", kind: "it.made",
		err: &net.OpError{Op: "dial", Net: "tcp", Err: fmt.Errorf("connect %d: connection refused", 50000+round)}}
}

func wantLines(t *testing.T, got []logLine, want ...string) {
	t.Helper()
	var msgs []string
	for _, l := range got {
		msgs = append(msgs, l.msg)
	}
	if strings.Join(msgs, "\n") != strings.Join(want, "\n") {
		t.Fatalf("log lines:\n%s\nwant:\n%s", strings.Join(msgs, "\n"), strings.Join(want, "\n"))
	}
}

func TestFailureLogWritesOneLineAMinuteWhileRedisIsDown(t *testing.T) {
	f, rec, clock := newTestFailureLog()

	/* Five minutes of a 2-second relay: 150 failed rounds at 0s, 2s, ... 298s. */
	for i := 0; i < 150; i++ {
		f.failed(redisDown(i))
		clock.advance(2 * time.Second)
	}
	lines := rec.all()
	wantLines(t, lines, msgFirst, msgOngoing, msgOngoing, msgOngoing, msgOngoing)
	for i, l := range lines {
		if l.level != slog.LevelWarn {
			t.Fatalf("line %d is %v, want WARN", i, l.level)
		}
		if l.attrs["table"] != "it_notify_outbox" || l.attrs["step"] != stepSend || l.attrs["eventId"] == "" ||
			l.attrs["service"] != "plan" || l.attrs["type"] != "it.made" || !strings.Contains(l.attrs["error"], "connection refused") {
			t.Fatalf("line %d lost a field: %v", i, l.attrs)
		}
	}
	/* The lines at 60s, 120s, 180s, 240s each stand for the 30 rounds since the line before. */
	for i, l := range lines[1:] {
		wantTotal := fmt.Sprint(1 + 30*(i+1))
		wantFor := (time.Duration(i+1) * time.Minute).String()
		if l.attrs["failuresSinceLastLog"] != "30" || l.attrs["failures"] != wantTotal || l.attrs["for"] != wantFor {
			t.Fatalf("ongoing line %d = %v, want 30 since the last line, %s in all, for %s", i, l.attrs, wantTotal, wantFor)
		}
	}

	f.succeeded()
	lines = rec.all()
	wantLines(t, lines, msgFirst, msgOngoing, msgOngoing, msgOngoing, msgOngoing, msgBack)
	back := lines[5]
	if back.level != slog.LevelInfo || back.attrs["failures"] != "150" || back.attrs["for"] != "5m0s" || back.attrs["table"] != "it_notify_outbox" {
		t.Fatalf("recovery line = %v %v", back.level, back.attrs)
	}

	/* Rounds that keep working say nothing, and the next outage starts over with a first line. */
	f.succeeded()
	f.succeeded()
	f.failed(redisDown(0))
	wantLines(t, rec.all(), msgFirst, msgOngoing, msgOngoing, msgOngoing, msgOngoing, msgBack, msgFirst)
}

func TestFailureLogSaysNothingWhenNothingFailed(t *testing.T) {
	f, rec, _ := newTestFailureLog()
	for i := 0; i < 10; i++ {
		f.succeeded()
	}
	if n := len(rec.all()); n != 0 {
		t.Fatalf("%d lines for rounds that worked", n)
	}
}

func TestFailureLogWritesADifferentFailureAtOnce(t *testing.T) {
	f, rec, clock := newTestFailureLog()
	dbDown := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}

	for i := 0; i < 5; i++ {
		f.failed(redisDown(i))
		clock.advance(2 * time.Second)
	}
	f.failed(dbDown)
	clock.advance(2 * time.Second)
	f.failed(dbDown)
	clock.advance(2 * time.Second)

	lines := rec.all()
	wantLines(t, lines, msgFirst, msgChanged)
	changed := lines[1]
	if changed.attrs["step"] != stepRead || changed.attrs["before"] != "xadd:net.dial" || changed.attrs["failures"] != "6" || changed.attrs["for"] != "10s" {
		t.Fatalf("changed line = %v", changed.attrs)
	}
	if _, ok := changed.attrs["eventId"]; ok {
		t.Fatalf("a read failure names no event: %v", changed.attrs)
	}

	/* The minute is counted from the changed line (10s), so the next line comes at 70s. */
	for clock.t.Sub(f.since) < 70*time.Second {
		f.failed(dbDown)
		clock.advance(2 * time.Second)
	}
	wantLines(t, rec.all(), msgFirst, msgChanged)
	f.failed(dbDown)
	lines = rec.all()
	wantLines(t, lines, msgFirst, msgChanged, msgOngoing)
	if got := lines[2].attrs["failuresSinceLastLog"]; got != "30" {
		t.Fatalf("failuresSinceLastLog = %s, want 30", got)
	}

	/* Back to the first failure: that is a change too. */
	f.failed(redisDown(0))
	wantLines(t, rec.all(), msgFirst, msgChanged, msgOngoing, msgChanged)
}

func TestFailureKey(t *testing.T) {
	dial := func(port int) error {
		return &net.OpError{Op: "dial", Net: "tcp", Err: fmt.Errorf("127.0.0.1:%d: connection refused", port)}
	}
	send := func(err error) error { return &roundError{step: stepSend, err: err} }
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"redis dial", send(dial(1)), "xadd:net.dial"},
		{"redis dial, another port", send(dial(2)), "xadd:net.dial"},
		{"redis read", send(&net.OpError{Op: "read", Net: "tcp", Err: errors.New("reset")}), "xadd:net.read"},
		{"redis timeout", send(context.DeadlineExceeded), "xadd:timeout"},
		{"redis reply", send(redisReply("READONLY You can't write against a read only replica.")), "xadd:redis.READONLY"},
		{"redis reply, another code", send(redisReply("OOM command not allowed")), "xadd:redis.OOM"},
		{"database dial", fmt.Errorf("failed to connect: %w", dial(3)), "read:net.dial"},
		{"database error", &pgconn.PgError{Code: "42P01", Message: "relation does not exist"}, "read:pg.42P01"},
		{"delete", &roundError{step: stepDelete, err: fmt.Errorf("notifyevent: 보낸 줄 삭제: %w", &pgconn.PgError{Code: "57014"})}, "delete:pg.57014"},
		{"unknown", errors.New("something else"), "read:other"},
	}
	for _, c := range cases {
		if got := failureKey(c.err); got != c.want {
			t.Errorf("%s: failureKey = %q, want %q", c.name, got, c.want)
		}
	}
}

type redisReply string

func (e redisReply) Error() string { return string(e) }
func (redisReply) RedisError()     {}

func TestRoundErrorKeepsTheCause(t *testing.T) {
	down := errors.New("redis down")
	err := error(&roundError{step: stepSend, eventID: "01JZZZZZZZZZZZZZZZZZZZZZZZ", err: down})
	if !errors.Is(err, down) || err.Error() != "redis down" {
		t.Fatalf("roundError hides its cause: %v", err)
	}
}

/*
The loop itself: a failed round is tried again on the next tick, a full batch goes on at

	once, a cancelled round is not a failure, and the log lines come from failureLog.
*/
func TestRelayLoopRetriesEveryTickAndLogsThroughFailureLog(t *testing.T) {
	f, rec, clock := newTestFailureLog()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const every = 5 * time.Millisecond
	const failing = 40
	var calls int
	var gaps []time.Duration
	last := time.Now()
	done := make(chan struct{})
	round := func(context.Context) (int, bool, error) {
		calls++
		gaps = append(gaps, time.Since(last))
		last = time.Now()
		switch {
		case calls <= failing:
			clock.advance(2 * time.Second)
			return 0, false, redisDown(calls)
		case calls == failing+1:
			return batch, true, nil
		case calls == failing+2:
			return 3, false, nil
		default:
			cancel()
			close(done)
			return 0, false, context.Canceled
		}
	}
	go relayLoop(ctx, "it_notify_outbox", every, round, f)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("relayLoop did not get through its rounds")
	}

	/* 40 failures 2s apart are 0s..78s: a first line, one more at 60s, then the recovery. */
	lines := rec.all()
	wantLines(t, lines, msgFirst, msgOngoing, msgBack)
	if lines[2].attrs["failures"] != fmt.Sprint(failing) {
		t.Fatalf("recovery line = %v, want %d failures", lines[2].attrs, failing)
	}
	/* Every round but the one after the full batch waited for a tick. */
	for i, gap := range gaps {
		if i == failing+1 {
			continue
		}
		if gap < every {
			t.Fatalf("round %d came %v after the one before, want at least %v", i+1, gap, every)
		}
	}
}

/* One round's answer, as relayOnce gives it. */
type roundResult struct {
	sent int
	err  error
}

/* Runs relayLoop over the given rounds, one after the other, and returns what it logged. */
func runRounds(t *testing.T, rounds ...roundResult) []logLine {
	t.Helper()
	f, rec, clock := newTestFailureLog()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var calls int
	done := make(chan struct{})
	round := func(context.Context) (int, bool, error) {
		if calls == len(rounds) {
			cancel()
			close(done)
			return 0, false, context.Canceled
		}
		r := rounds[calls]
		calls++
		clock.advance(2 * time.Second)
		return r.sent, false, r.err
	}
	go relayLoop(ctx, "it_notify_outbox", time.Millisecond, round, f)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("relayLoop did not get through its rounds")
	}
	return rec.all()
}

/*
With more than one Relay, one of them gets empty rounds while Redis is down, because
another holds the rows. Such a round says nothing about Redis, so it is not a recovery.
*/
func TestRelayLoopDoesNotCountAnEmptyRoundAsRecovery(t *testing.T) {
	lines := runRounds(t,
		roundResult{err: redisDown(1)},
		roundResult{},
		roundResult{err: redisDown(2)},
		roundResult{},
		roundResult{err: redisDown(3)},
	)
	wantLines(t, lines, msgFirst)
}

func TestRelayLoopLogsOneRecoveryWhenARowGoesOut(t *testing.T) {
	lines := runRounds(t,
		roundResult{err: redisDown(1)},
		roundResult{},
		roundResult{sent: 1},
		roundResult{sent: 1},
		roundResult{},
	)
	wantLines(t, lines, msgFirst, msgBack)
	if lines[1].attrs["failures"] != "1" {
		t.Fatalf("recovery line = %v, want 1 failure", lines[1].attrs)
	}
}

/* What a database that is away for a moment gives: an error with no step, logged as read. */
func dbDown() error {
	return &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
}

/* A Relay with nothing to send still reads the table, so an empty round ends a read failure. */
func TestRelayLoopCountsAnEmptyRoundAfterOnlyReadFailures(t *testing.T) {
	lines := runRounds(t,
		roundResult{err: dbDown()},
		roundResult{err: dbDown()},
		roundResult{},
		roundResult{err: dbDown()},
	)
	wantLines(t, lines, msgFirst, msgBack, msgFirst)
	if lines[1].attrs["failures"] != "2" {
		t.Fatalf("recovery line = %v, want 2 failures", lines[1].attrs)
	}
}

func TestRelayLoopNeedsARowOutOnceSendingFailed(t *testing.T) {
	for name, failed := range map[string]error{
		"send":   redisDown(1),
		"delete": &roundError{step: stepDelete, err: errors.New("delete failed")},
	} {
		t.Run(name, func(t *testing.T) {
			lines := runRounds(t,
				roundResult{err: failed},
				roundResult{err: dbDown()},
				roundResult{},
				roundResult{sent: 1},
			)
			wantLines(t, lines, msgFirst, msgChanged, msgBack)
			if lines[2].attrs["failures"] != "2" || lines[2].attrs["for"] != "6s" {
				t.Fatalf("recovery line = %v, want it from the round that sent", lines[2].attrs)
			}
		})
	}
}

func TestRelayLoopForgetsASendFailureOnceRecovered(t *testing.T) {
	lines := runRounds(t,
		roundResult{err: redisDown(1)},
		roundResult{sent: 1},
		roundResult{err: dbDown()},
		roundResult{},
	)
	wantLines(t, lines, msgFirst, msgBack, msgFirst, msgBack)
}
