package quote

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

/* fakeFeed is a Feed with no network: each Connect hands out a fakeConn the test drives. */
type fakeFeed struct {
	conns chan *fakeConn
	/* fail, when set, decides the n-th Connect (from 0): a non-nil error fails it. */
	fail func(n int) error
	/* prepare, when set, sees each new connection before the hub does. */
	prepare func(*fakeConn)

	mu    sync.Mutex
	dials []time.Time
	creds []Credential
	/* open is how many connections are up now, and peak the most there were at once. */
	open, peak int
}

func newFakeFeed() *fakeFeed { return &fakeFeed{conns: make(chan *fakeConn, 64)} }

func (f *fakeFeed) Broker() string { return "FAKE" }

func (f *fakeFeed) Connect(_ context.Context, cred Credential) (Conn, error) {
	f.mu.Lock()
	n := len(f.dials)
	f.dials = append(f.dials, time.Now())
	f.creds = append(f.creds, cred)
	f.mu.Unlock()
	if f.fail != nil {
		if err := f.fail(n); err != nil {
			return nil, err
		}
	}
	c := &fakeConn{feed: f, declared: make(chan []Stock, 64), frames: make(chan Frame, 256), drop: make(chan error, 1), closed: make(chan struct{})}
	if f.prepare != nil {
		f.prepare(c)
	}
	f.mu.Lock()
	f.open++
	f.peak = max(f.peak, f.open)
	f.mu.Unlock()
	f.conns <- c
	return c, nil
}

/* counts is the connections made so far, how many are up now and the most that were up at once. */
func (f *fakeFeed) counts() (dials, open, peak int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.dials), f.open, f.peak
}

func (f *fakeFeed) dialTimes() []time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]time.Time(nil), f.dials...)
}

type fakeConn struct {
	feed     *fakeFeed
	declared chan []Stock
	frames   chan Frame
	drop     chan error
	closed   chan struct{}
	once     sync.Once
	pings    atomic.Int32
	/* onDeclare and onPing, when set, run inside the call, on the hub's goroutine. */
	onDeclare, onPing func()
	/* closeDelay is how long Close takes; the connection counts as up until it is over. */
	closeDelay time.Duration

	mu sync.Mutex
	/* declaredAt is when each Declare went out. */
	declaredAt []time.Time
}

func (c *fakeConn) Declare(_ context.Context, stocks []Stock) error {
	c.mu.Lock()
	c.declaredAt = append(c.declaredAt, time.Now())
	c.mu.Unlock()
	c.declared <- append([]Stock{}, stocks...)
	if c.onDeclare != nil {
		c.onDeclare()
	}
	return nil
}

func (c *fakeConn) Ping(context.Context) error {
	c.pings.Add(1)
	if c.onPing != nil {
		c.onPing()
	}
	return nil
}

func (c *fakeConn) Recv(ctx context.Context) (Frame, error) {
	select {
	case f := <-c.frames:
		return f, nil
	case err := <-c.drop:
		return Frame{}, err
	case <-c.closed:
		return Frame{}, errors.New("closed")
	case <-ctx.Done():
		return Frame{}, ctx.Err()
	}
}

func (c *fakeConn) Close() error {
	c.once.Do(func() {
		time.Sleep(c.closeDelay)
		c.feed.mu.Lock()
		c.feed.open--
		c.feed.mu.Unlock()
		close(c.closed)
	})
	return nil
}

func (c *fakeConn) isClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

const wait = 3 * time.Second

/* fast are hub settings short enough for tests. */
func fast() Options {
	return Options{Enabled: true, MinBackoff: 20 * time.Millisecond, MaxBackoff: 80 * time.Millisecond, Stable: time.Hour,
		Ping: time.Hour, Idle: time.Hour, Handshake: 2 * time.Second, Every: time.Millisecond, Declare: time.Millisecond,
		Linger: 20 * time.Millisecond}
}

func got[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(wait):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

func none[T any](t *testing.T, ch <-chan T, d time.Duration, what string) {
	t.Helper()
	select {
	case <-ch:
		t.Fatalf("unexpected %s", what)
	case <-time.After(d):
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func kr(codes ...string) []Stock {
	out := []Stock{}
	for _, c := range codes {
		out = append(out, Stock{Market: KR, Code: c})
	}
	return out
}

var someKey = Credential{AppKey: "test-key", AppSecret: "test-secret"}

func target(stocks ...Stock) Target {
	return Target{Credential: someKey, Stocks: stocks, Complete: true}
}

func price(code, p string) Quote {
	return Quote{Market: KR, StockCode: code, CurrentPrice: jv.ToDecimal(p), Currency: "KRW", Time: "09:00:00"}
}

/* take waits for the stream to have quotes ready and returns them. */
func take(t *testing.T, sub *Subscription) []Quote {
	t.Helper()
	deadline := time.After(wait)
	for {
		select {
		case <-sub.Ready():
			if out, _ := sub.Take(); len(out) > 0 {
				return out
			}
		case <-deadline:
			t.Fatal("timed out waiting for a quote")
		}
	}
}

func TestQuoteReachesEveryStreamOfTheUserOverOneConnection(t *testing.T) {
	feed := newFakeFeed()
	hub := NewHub(feed, fast())
	defer hub.Close()
	tab1, tab2 := hub.Open("u1"), hub.Open("u1")
	other := hub.Open("u2")
	hub.Sync("u1", target(kr("005930")...))

	conn := got(t, feed.conns, "connection")
	if d := got(t, conn.declared, "declare"); fmt.Sprint(d) != fmt.Sprint(kr("005930")) {
		t.Fatalf("declared %v", d)
	}
	eventually(t, "live", func() bool { return hub.Live("u1") })
	if hub.Live("u2") {
		t.Fatal("a user with no key must not be live")
	}
	conn.frames <- Frame{Quotes: []Quote{price("005930", "72000")}}
	for _, tab := range []*Subscription{tab1, tab2} {
		if out := take(t, tab); len(out) != 1 || out[0].StockCode != "005930" || out[0].CurrentPrice.String() != "72000" {
			t.Fatalf("quotes = %+v", out)
		}
	}
	none(t, other.Ready(), 30*time.Millisecond, "quote on another user's stream")
	none(t, feed.conns, 30*time.Millisecond, "second connection for the same user")

	tab1.Close()
	none(t, conn.closed, 30*time.Millisecond, "close while a stream is still open")
	tab2.Close()
	got(t, conn.closed, "close after the last stream")
	if hub.Live("u1") {
		t.Fatal("live after the last stream closed")
	}
}

func TestUserWithoutKeyNeverConnects(t *testing.T) {
	feed := newFakeFeed()
	hub := NewHub(feed, fast())
	defer hub.Close()
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", Target{Stocks: kr("005930"), Complete: true})
	none(t, feed.conns, 60*time.Millisecond, "connection without a key")
	if hub.Live("u1") {
		t.Fatal("live without a key")
	}
	/* the key arrives later (the user registered one): the connection starts */
	hub.Sync("u1", target(kr("005930")...))
	got(t, feed.conns, "connection once the key is there")
}

func TestDroppedConnectionReconnectsAndDeclaresAgain(t *testing.T) {
	feed := newFakeFeed()
	hub := NewHub(feed, fast())
	defer hub.Close()
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(kr("005930", "000660")...))

	first := got(t, feed.conns, "connection")
	got(t, first.declared, "declare")
	eventually(t, "live", func() bool { return hub.Live("u1") })
	first.drop <- errors.New("reset by peer")
	got(t, first.closed, "old connection closed before the new one")

	second := got(t, feed.conns, "reconnection")
	if d := got(t, second.declared, "declare again"); fmt.Sprint(d) != fmt.Sprint(kr("000660", "005930")) {
		t.Fatalf("declared again %v", d)
	}
	second.frames <- Frame{Quotes: []Quote{price("000660", "150000")}}
	if out := take(t, sub); out[0].StockCode != "000660" {
		t.Fatalf("quotes after reconnect = %+v", out)
	}
}

func TestRetryGapDoublesUpToTheLongest(t *testing.T) {
	feed := newFakeFeed()
	feed.fail = func(int) error { return errors.New("down") }
	opt := fast()
	hub := NewHub(feed, opt)
	defer hub.Close()
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target())

	eventually(t, "five attempts", func() bool { return len(feed.dialTimes()) >= 5 })
	at := feed.dialTimes()
	/* gaps: 20ms, 40ms, 80ms, 80ms, each with up to a fifth added and the scheduler's delay */
	for i, min := range []time.Duration{20, 40, 80, 80} {
		gap := at[i+1].Sub(at[i])
		if gap < min*time.Millisecond {
			t.Errorf("gap %d = %s, want at least %dms", i, gap, min)
		}
	}
	if last := at[4].Sub(at[3]); last > 80*time.Millisecond*6/5+200*time.Millisecond {
		t.Errorf("gap past the longest: %s", last)
	}
}

func TestHeldFailureWaitsTheLongestGapAtOnce(t *testing.T) {
	feed := newFakeFeed()
	feed.fail = func(int) error { return &Failure{Kind: "token", Hold: true} }
	opt := fast()
	opt.MaxBackoff = 400 * time.Millisecond
	hub := NewHub(feed, opt)
	defer hub.Close()
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target())

	eventually(t, "first attempt", func() bool { return len(feed.dialTimes()) >= 1 })
	time.Sleep(200 * time.Millisecond)
	if n := len(feed.dialTimes()); n != 1 {
		t.Fatalf("%d attempts within half the longest gap, want 1", n)
	}
	eventually(t, "second attempt", func() bool { return len(feed.dialTimes()) >= 2 })
}

func TestSilentConnectionIsReplacedAndPingsGoOut(t *testing.T) {
	feed := newFakeFeed()
	opt := fast()
	opt.Ping, opt.Idle = 15*time.Millisecond, 120*time.Millisecond
	hub := NewHub(feed, opt)
	defer hub.Close()
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(kr("005930")...))

	first := got(t, feed.conns, "connection")
	/* answered pings keep it: a frame every 30ms, well inside Idle */
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(30 * time.Millisecond):
				first.frames <- Frame{}
			}
		}
	}()
	none(t, feed.conns, 300*time.Millisecond, "reconnection while the server answers")
	if first.pings.Load() < 3 {
		t.Fatalf("pings = %d", first.pings.Load())
	}
	/* no answer any more: it counts as dead after Idle */
	close(stop)
	got(t, feed.conns, "reconnection after silence")
	if !first.isClosed() {
		t.Fatal("the silent connection was not closed")
	}
}

func TestHoldingsChangeDeclaresTheNewSet(t *testing.T) {
	feed := newFakeFeed()
	hub := NewHub(feed, fast())
	defer hub.Close()
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(kr("005930")...))
	conn := got(t, feed.conns, "connection")
	got(t, conn.declared, "first declare")

	hub.Sync("u1", target(kr("005930")...))
	none(t, conn.declared, 40*time.Millisecond, "declare with nothing changed")

	bought := append(kr("005930", "000660"), Stock{Market: US, Code: "AAPL"})
	hub.Sync("u1", target(bought...))
	want := append(kr("000660", "005930"), Stock{Market: US, Code: "AAPL"})
	if d := got(t, conn.declared, "declare after buying"); fmt.Sprint(d) != fmt.Sprint(want) {
		t.Fatalf("after buying %v", d)
	}

	/* a round with an account left out only adds: its stocks are unknown, not sold */
	hub.Sync("u1", Target{Credential: someKey, Stocks: kr("035420"), Complete: false})
	if d := got(t, conn.declared, "declare after an incomplete round"); len(d) != 4 {
		t.Fatalf("after an incomplete round %v", d)
	}

	hub.Sync("u1", target(kr("000660")...))
	if d := got(t, conn.declared, "declare after selling"); fmt.Sprint(d) != fmt.Sprint(kr("000660")) {
		t.Fatalf("after selling %v", d)
	}
	hub.Sync("u1", target())
	if d := got(t, conn.declared, "declare after selling everything"); len(d) != 0 {
		t.Fatalf("after selling everything %v", d)
	}
	none(t, feed.conns, 30*time.Millisecond, "reconnection for a change of holdings")
}

func TestFollowsAtMostMaxStocks(t *testing.T) {
	feed := newFakeFeed()
	hub := NewHub(feed, fast())
	defer hub.Close()
	sub := hub.Open("u1")
	defer sub.Close()
	var many []Stock
	for i := 0; i < MaxStocks+30; i++ {
		many = append(many, Stock{Market: KR, Code: fmt.Sprintf("%06d", i)})
	}
	hub.Sync("u1", target(many...))
	conn := got(t, feed.conns, "connection")
	d := got(t, conn.declared, "declare")
	if len(d) != MaxStocks || d[0].Code != "000000" || d[MaxStocks-1].Code != fmt.Sprintf("%06d", MaxStocks-1) {
		t.Fatalf("declared %d stocks, first %v last %v", len(d), d[0], d[len(d)-1])
	}
}

func TestChangedKeyReconnectsWithTheNewOne(t *testing.T) {
	feed := newFakeFeed()
	hub := NewHub(feed, fast())
	defer hub.Close()
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(kr("005930")...))
	first := got(t, feed.conns, "connection")
	got(t, first.declared, "declare")

	next := Credential{AppKey: "another-test-key", AppSecret: "x"}
	hub.Sync("u1", Target{Credential: next, Stocks: kr("005930"), Complete: true})
	got(t, first.closed, "old connection closed")
	got(t, feed.conns, "connection with the new key")
	feed.mu.Lock()
	defer feed.mu.Unlock()
	if feed.creds[len(feed.creds)-1] != next {
		t.Fatal("reconnected with the old key")
	}
}

func TestHubCloseEndsEveryConnection(t *testing.T) {
	feed := newFakeFeed()
	hub := NewHub(feed, fast())
	a, b := hub.Open("u1"), hub.Open("u2")
	hub.Sync("u1", target())
	hub.Sync("u2", target())
	c1, c2 := got(t, feed.conns, "connection"), got(t, feed.conns, "connection")
	hub.Close()
	if !c1.isClosed() || !c2.isClosed() {
		t.Fatal("Close returned with a connection still open")
	}
	/* streams that outlive the hub close without trouble, and new ones are inert */
	a.Close()
	b.Close()
	late := hub.Open("u3")
	hub.Sync("u3", target())
	late.Close()
	none(t, feed.conns, 30*time.Millisecond, "connection after Close")
}

func TestDisabledAndNilHubDoNothing(t *testing.T) {
	feed := newFakeFeed()
	opt := fast()
	opt.Enabled = false
	var missing *Hub
	for _, hub := range []*Hub{NewHub(feed, opt), NewHub(nil, fast()), missing} {
		sub := hub.Open("u1")
		hub.Sync("u1", target(kr("005930")...))
		if hub.Live("u1") || hub.Broker() != "" {
			t.Fatal("an off hub reports live or a broker")
		}
		if out, w := sub.Take(); out != nil || w != 0 {
			t.Fatalf("take on an off hub = %v %s", out, w)
		}
		sub.Close()
		hub.Close()
	}
	none(t, feed.conns, 30*time.Millisecond, "connection from an off hub")
}

/* clock is a time source the test moves by hand. */
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestStreamGetsOneQuoteAStockASecondAndTheLastValue(t *testing.T) {
	c := &clock{t: time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)}
	sub := &Subscription{every: time.Second, now: c.now, ready: make(chan struct{}, 1), pending: map[string]Quote{}, sent: map[string]time.Time{}}

	sub.offer(price("005930", "70000"))
	out, w := sub.Take()
	if len(out) != 1 || out[0].CurrentPrice.String() != "70000" || w != 0 {
		t.Fatalf("first = %+v wait %s", out, w)
	}

	c.t = c.t.Add(300 * time.Millisecond)
	sub.offer(price("005930", "70100"))
	sub.offer(price("005930", "70200"))
	sub.offer(price("000660", "150000"))
	out, w = sub.Take()
	if len(out) != 1 || out[0].StockCode != "000660" || w != 700*time.Millisecond {
		t.Fatalf("within the second = %+v wait %s", out, w)
	}

	c.t = c.t.Add(700 * time.Millisecond)
	out, w = sub.Take()
	if len(out) != 1 || out[0].StockCode != "005930" || out[0].CurrentPrice.String() != "70200" || w != 0 {
		t.Fatalf("after the second = %+v wait %s", out, w)
	}
	if out, w = sub.Take(); len(out) != 0 || w != 0 {
		t.Fatalf("nothing left = %+v wait %s", out, w)
	}
}

func TestSlowStreamKeepsOnlyTheNewestPriceOfEachStock(t *testing.T) {
	sub := &Subscription{every: time.Second, now: time.Now, ready: make(chan struct{}, 1), pending: map[string]Quote{}, sent: map[string]time.Time{}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		/* nobody reads the stream: offering must never block */
		for i := 0; i < 5000; i++ {
			sub.offer(price(fmt.Sprintf("%06d", i%(MaxStocks+50)), fmt.Sprint(1000+i)))
		}
	}()
	got(t, done, "offers to a stream nobody reads")
	out, _ := sub.Take()
	if len(out) != MaxStocks {
		t.Fatalf("kept %d quotes, want the cap %d", len(out), MaxStocks)
	}
	/* stock 000000 was last offered at i = 4950 */
	if out[0].StockCode != "000000" || out[0].CurrentPrice.String() != "5950" {
		t.Fatalf("kept an old price: %+v", out[0])
	}
}
