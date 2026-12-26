package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
)

/* clock is a time the test moves by hand */
type clock struct{ at time.Time }

func (c *clock) now() time.Time          { return c.at }
func (c *clock) forward(d time.Duration) { c.at = c.at.Add(d) }
func newClock() *clock                   { return &clock{at: time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)} }

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

/* logLines reads the captured JSON log and keeps the lines whose msg contains part */
func logLines(t *testing.T, log, part string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(log), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", line)
		}
		if msg, _ := m["msg"].(string); strings.Contains(msg, part) {
			out = append(out, m)
		}
	}
	return out
}

func TestLogGateLetsOneLineThroughAMinutePerKeyAndKind(t *testing.T) {
	c := newClock()
	g := &logGate{now: c.now}
	want := func(step string, key, kind string, log bool, repeated int) {
		t.Helper()
		if gotLog, gotRep := g.fail(key, kind); gotLog != log || gotRep != repeated {
			t.Fatalf("%s: fail(%s, %s) = %v, %d, want %v, %d", step, key, kind, gotLog, gotRep, log, repeated)
		}
	}
	want("first", "k1", "AUTH", true, 0)
	for i := 0; i < 11; i++ {
		c.forward(5 * time.Second)
		want("held", "k1", "AUTH", false, 0)
	}
	want("another key", "k2", "AUTH", true, 0)
	c.forward(4999 * time.Millisecond)
	want("just before the minute", "k1", "AUTH", false, 0)
	c.forward(time.Millisecond)
	want("at the minute", "k1", "AUTH", true, 12)
	want("held again", "k1", "AUTH", false, 0)
	want("another kind", "k1", "UNAVAILABLE", true, 1)
	want("same new kind", "k1", "UNAVAILABLE", false, 0)
	g.ok("k1")
	want("after a success", "k1", "UNAVAILABLE", true, 0)
	g.ok("never failed")
}

func TestLogGateForgetsOldKeysWhenItGrows(t *testing.T) {
	c := newClock()
	g := &logGate{now: c.now}
	for i := 0; i < gateMax; i++ {
		g.fail("old"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+time.Duration(i).String(), "AUTH")
	}
	c.forward(failLogEvery)
	g.fail("new", "AUTH")
	if len(g.seen) != 1 {
		t.Fatalf("kept %d keys", len(g.seen))
	}
}

func TestLogGateIsSafeFromManyGoroutines(t *testing.T) {
	g := &logGate{}
	var wg sync.WaitGroup
	var mu sync.Mutex
	logged, held := 0, 0
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			log, _ := g.fail("k1", "AUTH")
			mu.Lock()
			defer mu.Unlock()
			if log {
				logged++
			} else {
				held++
			}
		}()
	}
	wg.Wait()
	if logged != 1 || held != 49 {
		t.Fatalf("logged %d, held %d", logged, held)
	}
}

/* switchClient fails with err while it is set */
type switchClient struct {
	fakeClient
	fail error
}

func (c *switchClient) FetchBalance(context.Context, string, string, *string) (broker.Balance, error) {
	return c.bal, c.fail
}

func TestAccountFailureLineIsLoggedOnceAMinute(t *testing.T) {
	buf := captureLog(t)
	c := newClock()
	auth := &broker.APIError{Broker: "TOSS", Step: "토큰 발급", Kind: broker.FailAuth, Detail: "HTTP 403", Status: 403}
	down := &broker.APIError{Broker: "TOSS", Step: "잔고 조회", Kind: broker.FailUnavailable, Detail: "HTTP 503", Status: 503}
	toss := &switchClient{fakeClient: fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}, fail: auth}
	kis := &fakeClient{code: "KIS", err: auth}
	svc := NewService(fakeKeys{key("k1", "TOSS", "토스", true), key("k2", "KIS", "", false)}, broker.NewClients(toss, kis))
	svc.failLog.now = c.now
	build := func() {
		t.Helper()
		res, err := svc.Build(context.Background(), "u1")
		if err != nil {
			t.Fatal(err)
		}
		if toss.fail != nil && (len(res.FailedBrokers) != 2 || res.FailedBrokers[0].Message != apiFailed(key("k1", "TOSS", "토스", true), toss.fail).Message) {
			t.Fatalf("failedBrokers = %+v", res.FailedBrokers)
		}
	}
	lines := func() []map[string]any {
		t.Helper()
		out := logLines(t, buf.String(), "데이터 수집 실패")
		buf.Reset()
		return out
	}

	/* twelve rounds five seconds apart: one line per account, the screen still gets every failure */
	for i := 0; i < 12; i++ {
		build()
		c.forward(5 * time.Second)
	}
	got := lines()
	if len(got) != 2 || got[0]["keyId"] != "k1" || got[0]["kind"] != "AUTH" || got[0]["broker"] != "TOSS" ||
		got[1]["keyId"] != "k2" || got[0]["repeated"] != nil {
		t.Fatalf("first minute = %v", got)
	}

	/* the minute is over: the next line says how many were held back */
	build()
	got = lines()
	if len(got) != 2 || got[0]["keyId"] != "k1" || got[0]["repeated"] != float64(11) || got[1]["repeated"] != float64(11) {
		t.Fatalf("second minute = %v", got)
	}

	/* another kind is logged right away, for that account only */
	toss.fail = down
	build()
	build()
	got = lines()
	if len(got) != 1 || got[0]["keyId"] != "k1" || got[0]["kind"] != "UNAVAILABLE" || got[0]["repeated"] != nil {
		t.Fatalf("kind change = %v", got)
	}

	/* a success in between makes the same failure a new one */
	toss.fail = nil
	build()
	toss.fail = down
	build()
	got = lines()
	if len(got) != 1 || got[0]["keyId"] != "k1" || got[0]["kind"] != "UNAVAILABLE" || got[0]["repeated"] != nil {
		t.Fatalf("after success = %v", got)
	}

	/* an error that is not a broker.APIError has its own kind */
	toss.fail = errors.New("boom")
	build()
	got = lines()
	if len(got) != 1 || got[0]["kind"] != "OTHER" || got[0]["repeated"] != nil {
		t.Fatalf("other error = %v", got)
	}
}

func TestStreamAllFailedLineIsLoggedOnceAMinute(t *testing.T) {
	buf := captureLog(t)
	c := newClock()
	auth := &broker.APIError{Broker: "TOSS", Step: "토큰 발급", Kind: broker.FailAuth, Detail: "HTTP 403", Status: 403}
	toss := &switchClient{fakeClient: fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}, fail: auth}
	h := NewHandler(NewService(fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(toss)), nil, nil)
	h.allFailedLog.now = c.now
	/* every round collects anew, as rounds more than CollectEvery apart do */
	h.svc.shared.every = -1
	round := func(user string) {
		t.Helper()
		out := string(h.round(context.Background(), user).events)
		if failing := toss.fail != nil; strings.Contains(out, "event:error\ndata:{\"code\":\"ALL_BROKERS_FAILED\"") != failing {
			t.Fatalf("round = %q", out)
		}
	}
	lines := func() []map[string]any {
		t.Helper()
		out := logLines(t, buf.String(), "SSE 모든 계좌 실패")
		buf.Reset()
		return out
	}

	for i := 0; i < 12; i++ {
		round("u1")
		c.forward(5 * time.Second)
	}
	round("u2")
	got := lines()
	if len(got) != 2 || got[0]["userId"] != "u1" || got[0]["failed"] != float64(1) || got[0]["repeated"] != nil || got[1]["userId"] != "u2" {
		t.Fatalf("first minute = %v", got)
	}

	round("u1")
	got = lines()
	if len(got) != 1 || got[0]["userId"] != "u1" || got[0]["repeated"] != float64(11) {
		t.Fatalf("second minute = %v", got)
	}

	toss.fail = nil
	round("u1")
	toss.fail = auth
	round("u1")
	round("u1")
	got = lines()
	if len(got) != 1 || got[0]["repeated"] != nil {
		t.Fatalf("after success = %v", got)
	}
}
