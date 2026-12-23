package live

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

/* Made-up users. */
const (
	userA = "test-user-a"
	userB = "test-user-b"
)

/* memBus is a Transport in memory. Every Live that listens on it is one pod. */
type memBus struct {
	mu        sync.Mutex
	listeners map[int]func(string)
	losts     map[int]func()
	next      int
	failing   bool
}

func newMemBus() *memBus {
	return &memBus{listeners: map[int]func(string){}, losts: map[int]func(){}}
}

func (b *memBus) Publish(_ context.Context, payload string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.failing {
		return errors.New("bus down")
	}
	for _, on := range b.listeners {
		on(payload)
	}
	return nil
}

func (b *memBus) Listen(ctx context.Context, on func(string), lost func()) {
	b.mu.Lock()
	id := b.next
	b.next++
	b.listeners[id] = on
	b.losts[id] = lost
	b.mu.Unlock()
	<-ctx.Done()
	b.mu.Lock()
	delete(b.listeners, id)
	delete(b.losts, id)
	b.mu.Unlock()
}

func (b *memBus) listening() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.listeners)
}

func (b *memBus) reconnect() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, lost := range b.losts {
		lost()
	}
}

/* fakeFeed answers with events that say what it was asked. */
type fakeFeed struct {
	mu      sync.Mutex
	lastIDs []string
	openErr error
	evErr   error
	pad     string
}

func (f *fakeFeed) Opening(_ context.Context, userID, lastID string) ([]Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastIDs = append(f.lastIDs, lastID)
	if f.openErr != nil {
		return nil, f.openErr
	}
	return []Event{{Name: "opening", Data: map[string]string{"user": userID, "last": lastID}}}, nil
}

func (f *fakeFeed) Events(_ context.Context, s Signal) ([]Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.evErr != nil {
		return nil, f.evErr
	}
	return []Event{
		{Name: "thing", ID: s.ID, Data: map[string]string{"user": s.UserID, "pad": f.pad}},
		{Name: "count", Data: map[string]int{"n": 1}},
	}, nil
}

/* pod is one Live behind an HTTP server, the way app mounts it. */
type pod struct {
	live *Live
	srv  *httptest.Server
	stop func()
}

func startPod(t *testing.T, bus *memBus, feed Feed, opts Options) *pod {
	t.Helper()
	l := New(bus, opts)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	before := bus.listening()
	go func() {
		l.Run(ctx, feed)
		close(done)
	}()
	waitFor(t, "the pod to listen", func() bool { return bus.listening() == before+1 })
	srv := httptest.NewServer(authheader.Optional(authheader.RequireUser(l.Handler(feed))))
	var once sync.Once
	p := &pod{live: l, srv: srv}
	p.stop = func() {
		once.Do(func() {
			cancel()
			<-done
			srv.Close()
		})
	}
	t.Cleanup(p.stop)
	return p
}

/* window is one open stream, read event by event. */
type window struct {
	res    *http.Response
	events chan string
	cancel context.CancelFunc
}

func dial(t *testing.T, client *http.Client, url, userID, lastID string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if userID != "" {
		req.Header.Set(authheader.HeaderUserID, userID)
	}
	if lastID != "" {
		req.Header.Set(HeaderLastEventID, lastID)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func open(t *testing.T, p *pod, userID, lastID string) *window {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(authheader.HeaderUserID, userID)
	if lastID != "" {
		req.Header.Set(HeaderLastEventID, lastID)
	}
	res, err := p.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("stream = %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	w := &window{res: res, events: make(chan string, 1024), cancel: cancel}
	go func() {
		defer close(w.events)
		rd := bufio.NewReader(res.Body)
		var block strings.Builder
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				return
			}
			if line != "\n" {
				block.WriteString(line)
				continue
			}
			w.events <- block.String()
			block.Reset()
		}
	}()
	t.Cleanup(w.close)
	return w
}

func (w *window) close() {
	w.cancel()
	_ = w.res.Body.Close()
}

/* next returns the next event or comment block, or fails after a while. */
func (w *window) next(t *testing.T) string {
	t.Helper()
	select {
	case e, ok := <-w.events:
		if !ok {
			t.Fatal("the stream ended")
		}
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("no event in time")
	}
	return ""
}

/* quiet fails when anything arrives within d. */
func (w *window) quiet(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case e, ok := <-w.events:
		if ok {
			t.Fatalf("unexpected event: %q", e)
		}
		t.Fatal("the stream ended")
	case <-time.After(d):
	}
}

/* ended waits until the server ended the stream. */
func (w *window) ended(t *testing.T) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case _, ok := <-w.events:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("the stream did not end")
		}
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func publish(t *testing.T, l *Live, s Signal) {
	t.Helper()
	if err := l.Publish(context.Background(), s); err != nil {
		t.Fatal(err)
	}
}

func TestEveryWindowOfTheUserGetsTheEventAndNoOneElse(t *testing.T) {
	bus, feed := newMemBus(), &fakeFeed{}
	one, two := startPod(t, bus, feed, Options{}), startPod(t, bus, feed, Options{})
	/* Two windows of A on different pods, one of B. */
	a1, a2, b := open(t, one, userA, ""), open(t, two, userA, ""), open(t, one, userB, "")
	for _, w := range []*window{a1, a2} {
		if got := w.next(t); got != "event: opening\ndata: {\"last\":\"\",\"user\":\""+userA+"\"}\n" {
			t.Fatalf("opening = %q", got)
		}
	}
	b.next(t)

	/* Stored on pod two: both pods deliver, and only to A. */
	publish(t, two.live, Signal{Kind: "thing", UserID: userA, ID: "ID-1"})
	for _, w := range []*window{a1, a2} {
		if got := w.next(t); got != "event: thing\nid: ID-1\ndata: {\"pad\":\"\",\"user\":\""+userA+"\"}\n" {
			t.Fatalf("event = %q", got)
		}
		if got := w.next(t); got != "event: count\ndata: {\"n\":1}\n" {
			t.Fatalf("second event = %q", got)
		}
	}
	b.quiet(t, 200*time.Millisecond)
}

func TestSignalCarriesIdsOnly(t *testing.T) {
	bus := newMemBus()
	var got string
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go bus.Listen(ctx, func(p string) { got = p }, func() {})
	waitFor(t, "the listener", func() bool { return bus.listening() == 1 })
	publish(t, New(bus, Options{}), Signal{Kind: "thing", UserID: userA, ID: "ID-1"})
	if got != `{"k":"thing","u":"`+userA+`","i":"ID-1"}` {
		t.Fatalf("payload = %s", got)
	}
}

func TestLastEventIDReachesTheFeedAndItsErrorIsTheAnswer(t *testing.T) {
	bus, feed := newMemBus(), &fakeFeed{}
	p := startPod(t, bus, feed, Options{})
	w := open(t, p, userA, "ID-7")
	if got := w.next(t); !strings.Contains(got, `"last":"ID-7"`) {
		t.Fatalf("opening = %q", got)
	}
	w.close()
	waitFor(t, "the connection to be forgotten", func() bool { return p.live.hub.count() == 0 })

	feed.openErr = response.ErrInvalidRequest
	res := dial(t, p.srv.Client(), p.srv.URL, userA, "nope")
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "COMMON400") {
		t.Fatalf("a refused opening = %d %s", res.StatusCode, body)
	}
	if n := p.live.hub.count(); n != 0 {
		t.Fatalf("%d connections left after a refused opening", n)
	}
}

func TestNotSignedInIs401(t *testing.T) {
	p := startPod(t, newMemBus(), &fakeFeed{}, Options{})
	res := dial(t, p.srv.Client(), p.srv.URL+"?access_token=made-up", "", "")
	_ = res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without X-User-Id = %d, want 401", res.StatusCode)
	}
}

func TestHeartbeatKeepsAQuietConnectionBusy(t *testing.T) {
	p := startPod(t, newMemBus(), &fakeFeed{}, Options{Heartbeat: 30 * time.Millisecond})
	w := open(t, p, userA, "")
	w.next(t)
	for range 3 {
		if got := w.next(t); got != ": ping\n" {
			t.Fatalf("heartbeat = %q", got)
		}
	}
}

func TestConnectionEndsAtMaxAge(t *testing.T) {
	p := startPod(t, newMemBus(), &fakeFeed{}, Options{MaxAge: 150 * time.Millisecond})
	started := time.Now()
	w := open(t, p, userA, "")
	w.next(t)
	w.ended(t)
	if d := time.Since(started); d < 150*time.Millisecond {
		t.Fatalf("ended after %s, before the max age", d)
	}
	waitFor(t, "the connection to be forgotten", func() bool { return p.live.hub.count() == 0 })
}

func TestConnectionsPerUserAreCapped(t *testing.T) {
	p := startPod(t, newMemBus(), &fakeFeed{}, Options{MaxPerUser: 2})
	first := open(t, p, userA, "")
	open(t, p, userA, "")
	res := dial(t, p.srv.Client(), p.srv.URL, userA, "")
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusTooManyRequests || !strings.Contains(string(body), "COMMON429") {
		t.Fatalf("a third connection = %d %s", res.StatusCode, body)
	}
	/* The cap is per user, and a closed window frees its place. */
	open(t, p, userB, "")
	first.close()
	waitFor(t, "the closed window's place", func() bool { return p.live.hub.count() == 2 })
	open(t, p, userA, "")
}

func TestAFullBufferEndsOnlyThatConnection(t *testing.T) {
	h := newHub(5, 2)
	slow, _ := h.join(userA)
	fast, _ := h.join(userA)
	for i := range 3 {
		h.send(userA, []byte{byte(i)})
		<-fast.out
	}
	select {
	case <-slow.done:
	default:
		t.Fatal("a connection with a full buffer must be ended")
	}
	if slow.reason != reasonSlow || h.count() != 1 {
		t.Fatalf("reason = %q, connections = %d", slow.reason, h.count())
	}
	select {
	case <-fast.done:
		t.Fatal("the connection that keeps up must stay")
	default:
	}
}

func TestAWindowThatStopsReadingIsDropped(t *testing.T) {
	bus, feed := newMemBus(), &fakeFeed{pad: strings.Repeat("x", 256<<10)}
	p := startPod(t, bus, feed, Options{Buffer: 4, WriteTimeout: 200 * time.Millisecond})
	reading := open(t, p, userA, "")
	reading.next(t)
	/* The stalled window never reads its body. */
	stalled := dial(t, p.srv.Client(), p.srv.URL, userA, "")
	defer func() { _ = stalled.Body.Close() }()
	waitFor(t, "both connections", func() bool { return p.live.hub.count() == 2 })

	for i := 0; i < 400 && p.live.hub.count() == 2; i++ {
		publish(t, p.live, Signal{Kind: "thing", UserID: userA, ID: "ID"})
		reading.next(t)
		reading.next(t)
	}
	waitFor(t, "the stalled connection to be dropped", func() bool { return p.live.hub.count() == 1 })
	/* The window that reads is still served. */
	publish(t, p.live, Signal{Kind: "thing", UserID: userA, ID: "ID-after"})
	if got := reading.next(t); !strings.HasPrefix(got, "event: thing\nid: ID-after\n") {
		t.Fatalf("after the drop = %.60q", got)
	}
}

func TestKickEndsTheUsersConnectionsOnEveryPod(t *testing.T) {
	bus, feed := newMemBus(), &fakeFeed{}
	one, two := startPod(t, bus, feed, Options{}), startPod(t, bus, feed, Options{})
	a1, a2, b := open(t, one, userA, ""), open(t, two, userA, ""), open(t, one, userB, "")
	a1.next(t)
	a2.next(t)
	b.next(t)
	publish(t, one.live, Signal{Kind: KindKick, UserID: userA})
	a1.ended(t)
	a2.ended(t)
	b.quiet(t, 100*time.Millisecond)
}

func TestReconnectedChannelAndFailedLoadTellScreensToReadAgain(t *testing.T) {
	bus, feed := newMemBus(), &fakeFeed{}
	p := startPod(t, bus, feed, Options{})
	a, b := open(t, p, userA, ""), open(t, p, userB, "")
	a.next(t)
	b.next(t)
	bus.reconnect()
	for _, w := range []*window{a, b} {
		if got := w.next(t); got != "event: reset\ndata: {}\n" {
			t.Fatalf("after a reconnect = %q", got)
		}
	}
	feed.mu.Lock()
	feed.evErr = errors.New("database down")
	feed.mu.Unlock()
	publish(t, p.live, Signal{Kind: "thing", UserID: userA, ID: "ID-1"})
	if got := a.next(t); got != "event: reset\ndata: {}\n" {
		t.Fatalf("after a failed load = %q", got)
	}
	b.quiet(t, 100*time.Millisecond)
}

func TestShutdownEndsConnectionsAndLeavesNoGoroutine(t *testing.T) {
	before := runtime.NumGoroutine()
	bus, feed := newMemBus(), &fakeFeed{}
	p := startPod(t, bus, feed, Options{Heartbeat: 20 * time.Millisecond})
	windows := []*window{open(t, p, userA, ""), open(t, p, userA, ""), open(t, p, userB, "")}
	for _, w := range windows {
		w.next(t)
	}
	/* One window goes away by itself, the others are ended by the shutdown. */
	windows[0].close()
	waitFor(t, "the closed window to be forgotten", func() bool { return p.live.hub.count() == 2 })
	publish(t, p.live, Signal{Kind: "thing", UserID: userA, ID: "ID-1"})

	p.stop()
	for _, w := range windows[1:] {
		w.ended(t)
		w.close()
	}
	if _, err := p.live.hub.join(userA); !errors.Is(err, errClosing) {
		t.Fatalf("join after shutdown = %v, want COMMON503", err)
	}
	p.srv.Client().CloseIdleConnections()
	waitFor(t, "every goroutine to end", func() bool { return runtime.NumGoroutine() <= before })
}

func TestLogsNeverCarryEventData(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	defer slog.SetDefault(old)

	bus, feed := newMemBus(), &fakeFeed{pad: "지어낸 제목과 본문"}
	p := startPod(t, bus, feed, Options{MaxAge: 200 * time.Millisecond})
	w := open(t, p, userA, "")
	w.next(t)
	publish(t, p.live, Signal{Kind: "thing", UserID: userA, ID: "ID-1"})
	if got := w.next(t); !strings.Contains(got, "지어낸 제목과 본문") {
		t.Fatalf("event = %q", got)
	}
	w.ended(t)
	p.stop()
	if out := logs.String(); strings.Contains(out, "지어낸") || !strings.Contains(out, `"reason":"max-age"`) {
		t.Fatalf("logs = %s", out)
	}
}
