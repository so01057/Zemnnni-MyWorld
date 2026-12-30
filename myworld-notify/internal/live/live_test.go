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
	"os"
	"runtime"
	"strconv"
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
	}, nil
}

func (f *fakeFeed) State(context.Context, string) ([]Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.evErr != nil {
		return nil, f.evErr
	}
	return []Event{{Name: "count", Data: map[string]int{"n": 1}}}, nil
}

/* pod is one Live behind an HTTP server, the way app mounts it. */
type pod struct {
	live *Live
	srv  *httptest.Server
	stop func()
}

/* fakeLogouts is the logout times by user, in Unix milliseconds. It records who each read asked for. */
type fakeLogouts struct {
	mu    sync.Mutex
	at    map[string]int64
	err   error
	reads [][]string
}

func (f *fakeLogouts) LoggedOutAt(_ context.Context, userIDs []string) (map[string]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads = append(f.reads, append([]string(nil), userIDs...))
	if f.err != nil {
		return nil, f.err
	}
	found := map[string]int64{}
	for _, id := range userIDs {
		if at, ok := f.at[id]; ok {
			found[id] = at
		}
	}
	return found, nil
}

func (f *fakeLogouts) set(userID string, at int64, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.at == nil {
		f.at = map[string]int64{}
	}
	if userID != "" {
		f.at[userID] = at
	}
	f.err = err
}

func (f *fakeLogouts) readCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reads)
}

/* lockedBuffer is a log sink that can be read while connections still write to it. */
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

/* captureLogs sends the default logger to a buffer for the rest of the test. */
func captureLogs(t *testing.T) *lockedBuffer {
	t.Helper()
	logs := &lockedBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return logs
}

func startPod(t *testing.T, bus *memBus, feed Feed, opts Options) *pod {
	t.Helper()
	return startPodWithLogouts(t, bus, feed, nil, opts)
}

func startPodWithLogouts(t *testing.T, bus *memBus, feed Feed, logouts Logouts, opts Options) *pod {
	t.Helper()
	l := New(bus, logouts, opts)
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
	return openWithToken(t, p, userID, lastID, 0, 0)
}

/* openWithToken opens a stream the way the gateway forwards it: with the token's iat and exp in Unix seconds. Zero leaves the header out. */
func openWithToken(t *testing.T, p *pod, userID, lastID string, iat, exp int64) *window {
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
	if iat != 0 {
		req.Header.Set(authheader.HeaderUserTokenIat, strconv.FormatInt(iat, 10))
	}
	if exp != 0 {
		req.Header.Set(authheader.HeaderUserTokenExp, strconv.FormatInt(exp, 10))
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
	publish(t, New(bus, nil, Options{}), Signal{Kind: "thing", UserID: userA, ID: "ID-1"})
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
	slow, _ := h.join(userA, 0)
	fast, _ := h.join(userA, 0)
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
	logs := captureLogs(t)
	bus, feed := newMemBus(), &fakeFeed{pad: strings.Repeat("x", 256<<10)}
	p := startPod(t, bus, feed, Options{Buffer: 1024, WriteTimeout: 200 * time.Millisecond, StateEvery: time.Millisecond})
	reading := open(t, p, userA, "")
	reading.next(t)
	/* The stalled window never reads its body. Its buffer is too large to fill here, so what ends it is a write that runs out of time. */
	stalled := dial(t, p.srv.Client(), p.srv.URL, userA, "")
	defer func() { _ = stalled.Body.Close() }()
	waitFor(t, "both connections", func() bool { return p.live.hub.count() == 2 })

	for i := 0; i < 400 && p.live.hub.count() == 2; i++ {
		publish(t, p.live, Signal{Kind: "thing", UserID: userA, ID: "ID"})
		reading.next(t)
		reading.next(t)
	}
	waitFor(t, "the stalled connection to be dropped", func() bool { return p.live.hub.count() == 1 })
	/* Whether its buffer filled up or a write ran out of time, it was too slow. Nothing failed to be written. */
	waitFor(t, "the reason in the log", func() bool { return strings.Contains(logs.String(), `"reason":"slow"`) })
	if out := logs.String(); strings.Contains(out, reasonWriteFailed) {
		t.Fatalf("a stalled connection must not be logged as write-failed: %s", out)
	}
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
	p := startPodWithLogouts(t, bus, feed, &fakeLogouts{}, Options{Heartbeat: 20 * time.Millisecond, LogoutCheck: 20 * time.Millisecond})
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
	if _, err := p.live.hub.join(userA, 0); !errors.Is(err, errClosing) {
		t.Fatalf("join after shutdown = %v, want COMMON503", err)
	}
	p.srv.Client().CloseIdleConnections()
	waitFor(t, "every goroutine to end", func() bool { return runtime.NumGoroutine() <= before })
}

func TestLogsNeverCarryEventData(t *testing.T) {
	logs := captureLogs(t)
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
	out := logs.String()
	if strings.Contains(out, "지어낸") || !strings.Contains(out, `"reason":"max-age"`) {
		t.Fatalf("logs = %s", out)
	}
	if strings.Contains(out, userA) {
		t.Fatalf("logs carry the user id: %s", out)
	}
}

func TestConnectionEndsWhenItsTokenExpires(t *testing.T) {
	logs := captureLogs(t)
	p := startPod(t, newMemBus(), &fakeFeed{}, Options{})
	exp := time.Now().Unix() + 2
	expiring := openWithToken(t, p, userA, "", exp-60, exp)
	/* No expiry header: only the max age bounds it. */
	unknown := open(t, p, userB, "")
	expiring.next(t)
	unknown.next(t)
	if n := p.live.hub.count(); n != 2 {
		t.Fatalf("%d connections before the expiry, want 2", n)
	}
	expiring.ended(t)
	if now := time.Now(); now.Before(time.Unix(exp, 0)) {
		t.Fatalf("ended %s before the token expired", time.Unix(exp, 0).Sub(now))
	}
	waitFor(t, "the expired connection to be forgotten", func() bool { return p.live.hub.count() == 1 })
	unknown.quiet(t, 100*time.Millisecond)
	waitFor(t, "the reason in the log", func() bool { return strings.Contains(logs.String(), `"reason":"token-expired"`) })
	if out := logs.String(); strings.Contains(out, userA) || strings.Contains(out, strconv.FormatInt(exp, 10)) {
		t.Fatalf("logs carry the user id or the token's time: %s", out)
	}
}

func TestMaxAgeEndsAConnectionWhoseTokenLivesLonger(t *testing.T) {
	logs := captureLogs(t)
	p := startPod(t, newMemBus(), &fakeFeed{}, Options{MaxAge: 150 * time.Millisecond})
	now := time.Now().Unix()
	w := openWithToken(t, p, userA, "", now, now+3600)
	w.next(t)
	w.ended(t)
	waitFor(t, "the reason in the log", func() bool { return strings.Contains(logs.String(), `"reason":"max-age"`) })
}

func TestATokenAlreadyExpiredEndsTheConnectionAtOnce(t *testing.T) {
	p := startPod(t, newMemBus(), &fakeFeed{}, Options{})
	now := time.Now().Unix()
	w := openWithToken(t, p, userA, "", now-120, now-60)
	w.ended(t)
	waitFor(t, "the connection to be forgotten", func() bool { return p.live.hub.count() == 0 })
}

func TestLogoutEndsConnectionsOfOlderTokensWithinOneCheck(t *testing.T) {
	logs := captureLogs(t)
	logouts := &fakeLogouts{}
	p := startPodWithLogouts(t, newMemBus(), &fakeFeed{}, logouts, Options{LogoutCheck: 50 * time.Millisecond})
	issued := time.Now().Unix() - 30
	exp := issued + 3600
	/* Two windows of the token from before the logout, one of a token issued a second later, one without the header, one of another user. */
	old1, old2 := openWithToken(t, p, userA, "", issued, exp), openWithToken(t, p, userA, "", issued, exp)
	fresh := openWithToken(t, p, userA, "", issued+1, exp)
	undated := open(t, p, userA, "")
	other := openWithToken(t, p, userB, "", issued, exp)
	for _, w := range []*window{old1, old2, fresh, undated, other} {
		w.next(t)
	}
	/* No logout yet: a few checks pass and every connection stays. */
	before := logouts.readCount()
	waitFor(t, "two checks", func() bool { return logouts.readCount() >= before+2 })
	if n := p.live.hub.count(); n != 5 {
		t.Fatalf("%d connections before the logout, want 5", n)
	}

	/* The gateway refuses iat <= logout, boundary included: a logout in the very second the token was issued ends it. */
	loggedOut := time.Now()
	logouts.set(userA, issued*1000, nil)
	old1.ended(t)
	old2.ended(t)
	if d := time.Since(loggedOut); d > time.Second {
		t.Fatalf("ended %s after the logout, want within a check or so", d)
	}
	waitFor(t, "the ended connections to be forgotten", func() bool { return p.live.hub.count() == 3 })
	/* More checks: the token issued after the logout, the undated one and the other user stay. */
	before = logouts.readCount()
	waitFor(t, "two more checks", func() bool { return logouts.readCount() >= before+2 })
	for _, w := range []*window{fresh, undated, other} {
		w.quiet(t, 50*time.Millisecond)
	}
	if n := p.live.hub.count(); n != 3 {
		t.Fatalf("%d connections after the logout, want 3", n)
	}

	/* One read asks for each user once, however many windows they hold. */
	logouts.mu.Lock()
	defer logouts.mu.Unlock()
	for _, users := range logouts.reads {
		seen := map[string]int{}
		for _, u := range users {
			seen[u]++
		}
		if len(users) > 2 || seen[userA] > 1 || seen[userB] > 1 {
			t.Fatalf("a read asked for %v", users)
		}
	}
	out := logs.String()
	if strings.Count(out, `"reason":"logged-out"`) != 2 || strings.Contains(out, userA) {
		t.Fatalf("logs = %s", out)
	}
}

func TestLogoutRuleMatchesTheGatewayAtTheBoundary(t *testing.T) {
	const issuedSeconds = 1_700_000_000
	for _, tc := range []struct {
		name      string
		issuedAt  int64
		loggedOut int64
		ends      bool
	}{
		{"logout a millisecond before the token was issued", issuedSeconds * 1000, issuedSeconds*1000 - 1, false},
		{"logout in the same millisecond", issuedSeconds * 1000, issuedSeconds * 1000, true},
		{"logout later in the token's second", issuedSeconds * 1000, issuedSeconds*1000 + 999, true},
		{"token issued the second after the logout", (issuedSeconds + 1) * 1000, issuedSeconds*1000 + 999, false},
		{"issue time unknown", 0, issuedSeconds * 1000, false},
	} {
		h := newHub(5, 2)
		c, _ := h.join(userA, tc.issuedAt)
		other, _ := h.join(userB, tc.issuedAt)
		n := h.endLoggedOut(userA, tc.loggedOut)
		if (n == 1) != tc.ends || (h.count() == 1) != tc.ends {
			t.Fatalf("%s: ended %d, %d connections left", tc.name, n, h.count())
		}
		if tc.ends && c.reason != reasonLoggedOut {
			t.Fatalf("%s: reason = %q", tc.name, c.reason)
		}
		select {
		case <-other.done:
			t.Fatalf("%s: another user's connection ended", tc.name)
		default:
		}
	}
}

func TestUnreadableLogoutsKeepConnectionsAndWarnOnce(t *testing.T) {
	logs := captureLogs(t)
	logouts := &fakeLogouts{}
	logouts.set("", 0, errors.New("redis down"))
	p := startPodWithLogouts(t, newMemBus(), &fakeFeed{}, logouts, Options{LogoutCheck: 20 * time.Millisecond})
	issued := time.Now().Unix() - 30
	w := openWithToken(t, p, userA, "", issued, issued+3600)
	w.next(t)
	before := logouts.readCount()
	waitFor(t, "several failed checks", func() bool { return logouts.readCount() >= before+5 })
	w.quiet(t, 50*time.Millisecond)
	if n := p.live.hub.count(); n != 1 {
		t.Fatalf("%d connections while the logout times cannot be read, want 1", n)
	}
	if out := logs.String(); strings.Count(out, `"level":"WARN"`) != 1 || !strings.Contains(out, "로그아웃 시각을 읽지 못해") {
		t.Fatalf("want one warning for the whole outage: %s", out)
	}

	/* Readable again: the logout that happened meanwhile ends the connection. */
	logouts.set(userA, issued*1000+500, nil)
	w.ended(t)
	waitFor(t, "the recovery in the log", func() bool { return strings.Contains(logs.String(), "로그아웃 시각을 다시 읽음") })
	if out := logs.String(); strings.Contains(out, userA) {
		t.Fatalf("logs carry the user id: %s", out)
	}
}

func TestNoConnectionWithAKnownTokenMeansNoRead(t *testing.T) {
	logouts := &fakeLogouts{}
	p := startPodWithLogouts(t, newMemBus(), &fakeFeed{}, logouts, Options{LogoutCheck: 10 * time.Millisecond})
	w := open(t, p, userA, "")
	w.next(t)
	w.quiet(t, 100*time.Millisecond)
	if n := logouts.readCount(); n != 0 {
		t.Fatalf("%d reads with no connection to check", n)
	}
}

/* streamWriter is a response that fails its writes with err once failing is set. */
type streamWriter struct {
	header  http.Header
	err     error
	failing bool
}

func (w *streamWriter) Header() http.Header { return w.header }
func (w *streamWriter) WriteHeader(int)     {}
func (w *streamWriter) Flush()              {}
func (w *streamWriter) Write(p []byte) (int, error) {
	if w.failing {
		return 0, w.err
	}
	return len(p), nil
}

/* timeoutError is what a write past its deadline returns on a real connection: a net.Error that timed out. */
type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func TestEveryEndHasItsOwnReason(t *testing.T) {
	for _, tc := range []struct {
		want string
		/* arrange makes the connection end; it runs once the opening was written. */
		arrange  func(h *hub, c *conn, w *streamWriter, cancel context.CancelFunc)
		lifetime time.Duration
		ending   string
	}{
		{want: reasonClientGone, arrange: func(_ *hub, _ *conn, _ *streamWriter, cancel context.CancelFunc) { cancel() }},
		{want: reasonMaxAge, lifetime: 30 * time.Millisecond, ending: reasonMaxAge},
		{want: reasonTokenExpired, lifetime: 30 * time.Millisecond, ending: reasonTokenExpired},
		{want: reasonLoggedOut, arrange: func(h *hub, c *conn, _ *streamWriter, _ context.CancelFunc) { h.endLoggedOut(userA, c.issuedAt) }},
		{want: reasonKicked, arrange: func(h *hub, _ *conn, _ *streamWriter, _ context.CancelFunc) { h.kick(userA) }},
		{want: reasonShutdown, arrange: func(h *hub, _ *conn, _ *streamWriter, _ context.CancelFunc) { h.close() }},
		/* Too slow, three ways: the buffer is full, a write ran out of time, a write ran out of time as the network says it. */
		{want: reasonSlow, arrange: func(h *hub, _ *conn, _ *streamWriter, _ context.CancelFunc) {
			for range 3 {
				h.send(userA, pingFrame)
			}
		}},
		{want: reasonSlow, arrange: func(h *hub, _ *conn, w *streamWriter, _ context.CancelFunc) {
			w.err, w.failing = os.ErrDeadlineExceeded, true
			h.send(userA, pingFrame)
		}},
		{want: reasonSlow, arrange: func(h *hub, _ *conn, w *streamWriter, _ context.CancelFunc) {
			w.err, w.failing = timeoutError{}, true
			h.send(userA, pingFrame)
		}},
		/* The other side had already closed: the write fails at once, and time has nothing to do with it. */
		{want: reasonWriteFailed, arrange: func(h *hub, _ *conn, w *streamWriter, _ context.CancelFunc) {
			w.err, w.failing = io.ErrClosedPipe, true
			h.send(userA, pingFrame)
		}},
	} {
		l := New(newMemBus(), nil, Options{Buffer: 2, Heartbeat: time.Hour})
		c, err := l.hub.join(userA, 1_700_000_000_000)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		w := &streamWriter{header: http.Header{}}
		if tc.lifetime == 0 {
			tc.lifetime, tc.ending = time.Hour, "never"
		}
		if tc.arrange != nil {
			/* The frames are queued before the pump starts, so a full buffer is full whatever the timing. */
			tc.arrange(l.hub, c, w, cancel)
		}
		got := make(chan string, 1)
		go func() { got <- l.pump(ctx, w, c, nil, tc.lifetime, tc.ending) }()
		select {
		case reason := <-got:
			if reason != tc.want {
				t.Fatalf("reason = %q, want %q", reason, tc.want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("the connection did not end with %q", tc.want)
		}
		cancel()
	}
}

func TestAFailedFirstWriteIsNamedToo(t *testing.T) {
	for want, err := range map[string]error{reasonSlow: os.ErrDeadlineExceeded, reasonWriteFailed: io.ErrClosedPipe} {
		l := New(newMemBus(), nil, Options{})
		c, _ := l.hub.join(userA, 0)
		w := &streamWriter{header: http.Header{}, err: err, failing: true}
		if got := l.pump(context.Background(), w, c, nil, time.Hour, reasonMaxAge); got != want {
			t.Fatalf("reason = %q, want %q", got, want)
		}
	}
}
