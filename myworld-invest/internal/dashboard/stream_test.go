package dashboard

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/quote"
)

/*
tossFake is a fake Toss realtime server that counts the connections made to it. Every value in
these tests is made up; nothing here talks to Toss.
*/
type tossFake struct {
	srv *httptest.Server

	mu                sync.Mutex
	total, open, peak int
}

func newTossFake(t *testing.T) *tossFake {
	f := &tossFake{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		f.count(1)
		defer f.count(-1)
		for {
			if _, _, err := ws.Read(context.Background()); err != nil {
				return
			}
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *tossFake) count(d int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if d > 0 {
		f.total++
	}
	f.open += d
	f.peak = max(f.peak, f.open)
}

/* counts is the connections made so far, how many are up now and the most that were up at once. */
func (f *tossFake) counts() (total, open, peak int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.total, f.open, f.peak
}

func (f *tossFake) up() int {
	_, open, _ := f.counts()
	return open
}

/* oneToken is the Toss token source of the feed: always the same made-up token. */
type oneToken struct{}

func (oneToken) Token(context.Context, string, string) (string, error) { return "T1", nil }
func (oneToken) DropToken(string, string, string)                      {}

const linger = 40 * time.Millisecond

/* streams is the dashboard handler over a quote hub that connects to a fake Toss server. */
type streams struct {
	toss   *tossFake
	h      *Handler
	router http.Handler
}

func newStreams(t *testing.T) *streams {
	toss := newTossFake(t)
	url := "ws" + strings.TrimPrefix(toss.srv.URL, "http") + "/ws/v1"
	hub := quote.NewHub(quote.NewTossFeed(oneToken{}, url), quote.Options{Enabled: true, Linger: linger})
	t.Cleanup(hub.Close)
	keys, clients := holdings()
	h := NewHandler(NewService(keys, clients), hub, nil)
	h.beat = 5 * time.Millisecond
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	h.Routes(r)
	return &streams{toss: toss, h: h, router: r}
}

func streamRequest(ctx context.Context, base string) *http.Request {
	req := httptest.NewRequest("GET", base+"/api/v1/invest/dashboard/stream?interval=300", nil).WithContext(ctx)
	req.RequestURI = ""
	req.Header.Set(authheader.HeaderUserID, "u1")
	req.Header.Set(authheader.HeaderUserRole, "USER")
	return req
}

/* open runs one stream of user u1 into w and returns a channel closed when the stream ended. */
func (s *streams) open(ctx context.Context, w http.ResponseWriter) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.router.ServeHTTP(w, streamRequest(ctx, ""))
	}()
	return done
}

func soon(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

/* Modes of a client. */
const (
	reading = iota
	broken
	stuck
)

/*
client is the far end of a stream: it takes every write, or fails each one (broken), or lets
each one hang until its deadline (stuck).
*/
type client struct {
	header http.Header
	mode   atomic.Int32
	writes atomic.Int32
	gone   chan struct{}

	mu       sync.Mutex
	deadline time.Time
}

func newClient(t *testing.T) *client {
	c := &client{header: http.Header{}, gone: make(chan struct{})}
	t.Cleanup(func() { close(c.gone) })
	return c
}

func (c *client) Header() http.Header { return c.header }
func (c *client) WriteHeader(int)     {}
func (c *client) FlushError() error   { return nil }

func (c *client) SetWriteDeadline(at time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deadline = at
	return nil
}

func (c *client) Write(b []byte) (int, error) {
	c.writes.Add(1)
	switch c.mode.Load() {
	case broken:
		return 0, errors.New("broken pipe")
	case stuck:
		c.mu.Lock()
		at := c.deadline
		c.mu.Unlock()
		if at.IsZero() {
			<-c.gone
			return 0, errors.New("never written")
		}
		time.Sleep(time.Until(at))
		return 0, os.ErrDeadlineExceeded
	}
	return len(b), nil
}

func TestStreamThatCannotBeWrittenGivesItsQuoteConnectionBack(t *testing.T) {
	for name, mode := range map[string]int32{"the write fails": broken, "the write is not done in time": stuck} {
		t.Run(name, func(t *testing.T) {
			s := newStreams(t)
			s.h.writeLimit = 150 * time.Millisecond
			c := newClient(t)
			/* the request is never cancelled: only the write tells that the client is gone */
			done := s.open(context.Background(), c)
			soon(t, "the quote connection", func() bool { return s.toss.up() == 1 })

			c.mode.Store(mode)
			at := time.Now()
			within(t, done, "the stream to end")
			if took := time.Since(at); mode == stuck && took < 100*time.Millisecond {
				t.Fatalf("the stream ended after %s, before the write limit", took)
			}
			soon(t, "no quote connection left", func() bool { return s.toss.up() == 0 })
			if total, _, _ := s.toss.counts(); total != 1 {
				t.Fatalf("%d quote connections were made, want 1", total)
			}
		})
	}
}

func TestStreamEndsAtItsLifeAndTheQuoteConnectionCloses(t *testing.T) {
	s := newStreams(t)
	s.h.life = 400 * time.Millisecond
	srv := httptest.NewServer(s.router)
	defer srv.Close()

	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/invest/dashboard/stream?interval=300", nil)
	req.Header.Set(authheader.HeaderUserID, "u1")
	req.Header.Set(authheader.HeaderUserRole, "USER")
	at := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	/* the client stays and reads; the server ends the stream by itself */
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("the stream did not end cleanly: %v", err)
	}
	if took := time.Since(at); took < 300*time.Millisecond || took > 3*time.Second {
		t.Fatalf("the stream ended after %s, want about its life (400ms)", took)
	}
	text := string(body)
	if !strings.HasPrefix(text, ":\n\nevent:dashboard\n") && !strings.HasPrefix(text, ":\n\n:\n\n") {
		t.Fatalf("the stream did not start with a round: %.80q", text)
	}
	if !strings.Contains(text, "\n\n:\n\n") {
		t.Fatalf("no comment line between events: %.200q", text)
	}
	soon(t, "the quote connection to have been made", func() bool { total, _, _ := s.toss.counts(); return total == 1 })
	soon(t, "no quote connection left", func() bool { return s.toss.up() == 0 })
}

/*
countedFeed is a quote feed without a network that counts a connection from the moment the hub asks
for it until the hub's Close of it has returned, so it sees every moment the hub holds two. The
server at the other end cannot tell that: it notices a close some time after the client is done
with it, when the client may have connected again.
*/
type countedFeed struct {
	mu                sync.Mutex
	total, open, peak int
	/* leaving is how many connections are inside Close */
	leaving int
}

const (
	connecting = time.Millisecond
	closing    = 15 * time.Millisecond
)

func (f *countedFeed) Broker() string { return broker.Toss }

func (f *countedFeed) Connect(ctx context.Context, _ quote.Credential) (quote.Conn, error) {
	f.mu.Lock()
	f.total++
	f.open++
	f.peak = max(f.peak, f.open)
	f.mu.Unlock()
	c := &countedConn{feed: f, closed: make(chan struct{})}
	select {
	case <-time.After(connecting):
		return c, nil
	case <-ctx.Done():
		_ = c.Close()
		return nil, ctx.Err()
	}
}

func (f *countedFeed) counts() (total, open, peak int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.total, f.open, f.peak
}

type countedConn struct {
	feed   *countedFeed
	closed chan struct{}
	once   sync.Once
}

func (c *countedConn) Declare(context.Context, []quote.Stock) error { return nil }
func (c *countedConn) Ping(context.Context) error                   { return nil }

func (c *countedConn) Recv(ctx context.Context) (quote.Frame, error) {
	select {
	case <-c.closed:
	case <-ctx.Done():
	}
	return quote.Frame{}, errors.New("closed")
}

func (c *countedConn) Close() error {
	c.once.Do(func() {
		c.feed.mu.Lock()
		c.feed.leaving++
		c.feed.mu.Unlock()
		time.Sleep(closing)
		c.feed.mu.Lock()
		c.feed.leaving--
		c.feed.open--
		c.feed.mu.Unlock()
		close(c.closed)
	})
	return nil
}

/* countedStreams is newStreams over a countedFeed. */
func countedStreams(t *testing.T, linger time.Duration) (*streams, *countedFeed) {
	feed := &countedFeed{}
	hub := quote.NewHub(feed, quote.Options{Enabled: true, Linger: linger})
	t.Cleanup(hub.Close)
	keys, clients := holdings()
	s := &streams{h: NewHandler(NewService(keys, clients), hub, nil)}
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	s.h.Routes(r)
	s.router = r
	return s, feed
}

/*
Every wait here is for something to happen, or a pause whose length does not decide the result, so
a busy machine cannot fail it. (synctest would do too, but with Go 1.26.0 its fake timers crash the
race detector now and then.)
*/
func TestStreamsOfOneUserShareOneQuoteConnection(t *testing.T) {
	captureLog(t)
	type stream struct {
		w      *client
		cancel context.CancelFunc
		done   <-chan struct{}
	}
	opener := func(t *testing.T, s *streams) func() stream {
		return func() stream {
			ctx, cancel := context.WithCancel(context.Background())
			w := newClient(t)
			return stream{w: w, cancel: cancel, done: s.open(ctx, w)}
		}
	}
	closeAll := func(t *testing.T, list ...stream) {
		for _, x := range list {
			x.cancel()
			within(t, x.done, "the stream to end")
		}
	}
	up := func(feed *countedFeed, want int) func() bool {
		return func() bool { _, open, _ := feed.counts(); return open == want }
	}
	one := func(t *testing.T, feed *countedFeed, when string) {
		t.Helper()
		if total, open, _ := feed.counts(); total != 1 || open != 1 {
			t.Fatalf("%s: %d connections made, %d up, want 1 and 1", when, total, open)
		}
	}

	t.Run("one of three streams keeps it", func(t *testing.T) {
		s, feed := countedStreams(t, time.Millisecond)
		open := opener(t, s)
		tabs := []stream{open(), open(), open()}
		/* a stream writes its comment line, then joins the connection, and only then its first round */
		for _, x := range tabs {
			soon(t, "every stream to have joined", func() bool { return x.w.writes.Load() >= 2 })
		}
		soon(t, "the quote connection", up(feed, 1))
		closeAll(t, tabs[0], tabs[1])
		time.Sleep(30 * time.Millisecond)
		one(t, feed, "with one of three streams left")
		closeAll(t, tabs[2])
		soon(t, "no quote connection left", up(feed, 0))
	})

	t.Run("a screen that connects again right after its stream ended takes the same one", func(t *testing.T) {
		s, feed := countedStreams(t, time.Hour)
		open := opener(t, s)
		first := open()
		soon(t, "the quote connection", up(feed, 1))
		closeAll(t, first)
		again := open()
		time.Sleep(30 * time.Millisecond)
		one(t, feed, "after connecting again")
		closeAll(t, again)
	})

	t.Run("streams opened and closed over and over never hold two", func(t *testing.T) {
		s, feed := countedStreams(t, time.Millisecond)
		open := opener(t, s)
		for i := range 40 {
			a, b := open(), open()
			soon(t, "a quote connection", up(feed, 1))
			if i%4 > 0 {
				/* long enough for a connection of these streams, if they did not wait for the old one */
				time.Sleep(time.Duration(i%4) * 3 * time.Millisecond)
			}
			closeAll(t, a, b)
			if i%5 == 0 {
				soon(t, "no quote connection left", up(feed, 0))
				continue
			}
			/* the next streams come while the old connection is closing */
			soon(t, "the connection to close", func() bool {
				feed.mu.Lock()
				defer feed.mu.Unlock()
				return feed.leaving > 0 || feed.open == 0
			})
		}
		soon(t, "no quote connection left", up(feed, 0))
		total, _, peak := feed.counts()
		if total < 8 {
			t.Fatalf("%d connections made, want one at least after each time all were gone", total)
		}
		if peak != 1 {
			t.Fatalf("%d quote connections of one user were up at once, want 1", peak)
		}
	})
}

/* written keeps what a stream wrote and when. */
type written struct {
	client
	at     []time.Duration
	events []string
	start  time.Time
}

func (w *written) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.at = append(w.at, time.Since(w.start))
	w.events = append(w.events, string(b))
	return len(b), nil
}

func (w *written) all() ([]time.Duration, []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]time.Duration(nil), w.at...), append([]string(nil), w.events...)
}

/* slowKeys takes a while to give the keys the first time, like a database under load */
type slowKeys struct {
	fakeKeys
	takes time.Duration
	asked atomic.Bool
}

func (k *slowKeys) Decrypted(ctx context.Context, userID string) ([]broker.Key, []broker.Key, error) {
	if !k.asked.Swap(true) {
		time.Sleep(k.takes)
	}
	return k.fakeKeys.Decrypted(ctx, userID)
}

/*
A round whose collection is held up (here by the keys; a broker has the time of onScreen) takes
longer than StreamBeat and
StreamWriteLimit here. The comment lines still go out on time, the stream stays open, and the
round is sent when it is ready.
*/
func TestCommentLinesGoOutWhileARoundWaitsForItsCollection(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		const takes = 20 * time.Second
		toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}
		keys := &slowKeys{fakeKeys: fakeKeys{key("k1", "TOSS", "토스", true)}, takes: takes}
		h := NewHandler(NewService(keys, broker.NewClients(toss)), nil, nil)
		r := chi.NewRouter()
		r.Use(authheader.Optional)
		h.Routes(r)
		w := &written{client: client{header: http.Header{}}, start: time.Now()}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			r.ServeHTTP(w, streamRequest(ctx, ""))
		}()

		time.Sleep(takes - time.Second)
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("the stream ended while its round waited")
		default:
		}
		at, events := w.all()
		/* the opening write, then one comment line every StreamBeat and nothing else */
		want := int((takes-time.Second)/StreamBeat) + 1
		if len(at) != want {
			t.Fatalf("writes while the round waited: %d (%v), want %d", len(at), at, want)
		}
		for i := 1; i < len(at); i++ {
			if events[i] != string(heartbeat) || at[i] != time.Duration(i)*StreamBeat {
				t.Fatalf("write %d at %v is %q", i, at[i], events[i])
			}
		}

		time.Sleep(2 * time.Second)
		synctest.Wait()
		at, events = w.all()
		last := len(at) - 1
		if last != want || at[last] != takes || !strings.HasPrefix(events[last], "event:dashboard\n") {
			t.Fatalf("after the collection: %d writes, last at %v: %q", len(at), at[last], events[last])
		}
		select {
		case <-done:
			t.Fatal("the stream ended after a late round")
		default:
		}
		cancel()
		<-done
	})
}
