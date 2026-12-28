// Package quote keeps one realtime price connection per user who has a dashboard stream open
// and hands the trade prices of that user's holdings to those streams.
//
// A user has at most one connection, however many streams (tabs) are open: they share it. It
// stays up while a stream is open and for a short while after the last one closed (Linger), so a
// stream that comes right back finds it. The dashboard's periodic round stays the source of
// balances, and tells the hub which stocks to follow (Sync). When the connection cannot be made or drops, the hub retries on its own and
// the streams keep running on the periodic round alone.
//
// The broker sits behind Feed and Conn; TossFeed is the one in use.
package quote

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// MaxStocks is how many stocks one connection follows (Toss allows 100 subscriptions on a
// connection). Holdings past it are left to the periodic round.
const MaxStocks = 100

// Markets a stock trades in.
const (
	KR = "kr"
	US = "us"
)

// maxPrice is the highest price of one share a quote may carry, in the market's own currency
// (won, dollars). It sits far above any listed share; a quote over it is dropped.
var maxPrice = map[string]jv.Decimal{
	KR: jv.FromInt(100_000_000),
	US: jv.FromInt(10_000_000),
}

// maxPriceScale bounds the exponent of a price either way, so a number written to be huge or
// endlessly fine is refused before anything is computed with it.
const maxPriceScale = 9

// plausible reports a price a share of that market can have: above zero, at most maxPrice.
func plausible(q Quote) bool {
	top, ok := maxPrice[q.Market]
	p := q.CurrentPrice
	if !ok || p.Scale() > maxPriceScale || p.Scale() < -maxPriceScale {
		return false
	}
	return p.Sign() > 0 && p.Cmp(top) <= 0
}

// Stock is a stock to follow: its market and the code the dashboard shows for it.
type Stock struct {
	Market string
	Code   string
}

// Quote is the data of one "event:quote": the last trade of a stock. Change and ChangeRate
// (percent, against the previous close) are null when the feed does not send them, as Toss does
// not. Time is the trade time in Korea as HH:mm:ss ("" when unreadable).
type Quote struct {
	// Market is where the stock trades (KR, US). The hub reads it; it is not sent.
	Market       string      `json:"-"`
	StockCode    string      `json:"stockCode"`
	CurrentPrice jv.Decimal  `json:"currentPrice"`
	Change       *jv.Decimal `json:"change"`
	ChangeRate   *jv.Decimal `json:"changeRate"`
	Currency     string      `json:"currency"`
	Time         string      `json:"time"`
	// ReceivedAt is when the frame with this trade was read off the connection (UTC, in
	// milliseconds), however long the quote then waits for its turn on a stream. The hub sets it.
	ReceivedAt int64 `json:"receivedAt"`
}

// Credential is the broker key a feed connects with.
type Credential struct {
	AppKey, AppSecret string
}

// Feed is one broker's realtime price source. The hub does not know the broker's protocol: a
// Feed logs in and a Conn subscribes and reads prices.
type Feed interface {
	// Broker is the code of the broker whose key the feed connects with (broker.Toss, ...).
	Broker() string
	// Connect opens a connection and logs in. ctx bounds only this call; the Conn lives on
	// after it. A token the broker refuses is the feed's to renew, once.
	Connect(ctx context.Context, cred Credential) (Conn, error)
}

// Conn is a logged-in feed connection. Declare, Ping and Close are called from one goroutine
// and Recv from another.
type Conn interface {
	// Declare makes stocks the whole set followed on this connection, replacing the last one.
	Declare(ctx context.Context, stocks []Stock) error
	// Ping sends the keep-alive the broker expects from its clients, if any.
	Ping(ctx context.Context) error
	// Recv waits for the next frame. An error means the connection is over.
	Recv(ctx context.Context) (Frame, error)
	// Close says goodbye and frees the connection. It may be called after an error and twice.
	Close() error
}

// Frame is one frame a Conn read. Every frame shows the connection is alive, also an empty one.
type Frame struct {
	Quotes []Quote
	// Rejected counts the stocks the broker refused to follow in answer to a Declare.
	Rejected int
}

// Failure is why a feed could not connect or a connection ended. Kind is a fixed word and the
// only part of a feed error the hub logs, so it must never carry a token, a key or a message
// body. Hold asks for the longest retry gap right away: the cause will not go away by itself
// (a refused key, an address not allowed).
type Failure struct {
	Kind string
	Hold bool
}

func (f *Failure) Error() string { return "quote feed: " + f.Kind }

func failure(err error, fallback string) *Failure {
	var f *Failure
	if errors.As(err, &f) {
		return f
	}
	return &Failure{Kind: fallback}
}

// Options are the hub settings. Zero durations take the production defaults; tests shorten them.
type Options struct {
	// Enabled off means no connection is ever made and streams run on the periodic round.
	Enabled bool
	// MinBackoff doubles after each failed connection up to MaxBackoff, and starts over once a
	// connection stayed up for Stable.
	MinBackoff, MaxBackoff, Stable time.Duration
	// Ping is how often the keep-alive goes out, and Idle how long the connection may stay
	// silent (no answer to it, no data) before it counts as dead. The broker answers a keep-alive
	// at once, so Idle needs to be only a little longer than Ping: by default idleAfterPing.
	Ping, Idle time.Duration
	// Handshake bounds one Connect, and each Declare and Ping after that.
	Handshake time.Duration
	// Every is the shortest gap between two quotes of one stock on one stream.
	Every time.Duration
	// Declare is the shortest gap between two Declares on one connection. Changes that come
	// sooner wait and go out as one, with the stocks wanted at that moment.
	Declare time.Duration
	// Linger is how long a user's connection stays up after their last stream closed. A stream
	// opened within it takes the connection over.
	Linger time.Duration
	// OnQuote, when set, is told every quote of a user's connection before their streams are. It
	// must not block.
	OnQuote func(userID string, q Quote)
}

// idleAfterPing is how long the answer to a keep-alive may take.
const idleAfterPing = 15 * time.Second

func (o Options) withDefaults() Options {
	def := func(d *time.Duration, v time.Duration) {
		if *d <= 0 {
			*d = v
		}
	}
	def(&o.MinBackoff, time.Second)
	def(&o.MaxBackoff, 60*time.Second)
	def(&o.Stable, 60*time.Second)
	def(&o.Ping, 60*time.Second)
	def(&o.Idle, o.Ping+idleAfterPing)
	def(&o.Handshake, 10*time.Second)
	def(&o.Every, time.Second)
	def(&o.Declare, time.Second)
	def(&o.Linger, 30*time.Second)
	return o
}

// Target is what a dashboard round tells the hub about a user: the key of the feed's broker
// (blank when the user has none that decrypts) and the stocks held now.
// Complete false means some account was left out of the round, so its stocks are unknown: the
// hub then only adds stocks and removes none.
type Target struct {
	Credential
	Stocks   []Stock
	Complete bool
}

// Hub owns the per-user connections. A nil Hub and a disabled one accept every call and do nothing.
type Hub struct {
	opt    Options
	feed   Feed
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu       sync.Mutex
	sessions map[string]*session
	// closing is, by user, the retired session whose connection is not closed yet. The user's
	// next session waits for it.
	closing map[string]*session
}

// NewHub makes a hub over feed. A nil feed is a disabled hub.
func NewHub(feed Feed, opt Options) *Hub {
	ctx, cancel := context.WithCancel(context.Background())
	return &Hub{opt: opt.withDefaults(), feed: feed, ctx: ctx, cancel: cancel, sessions: map[string]*session{}, closing: map[string]*session{}}
}

func (h *Hub) off() bool {
	return h == nil || !h.opt.Enabled || h.feed == nil || h.ctx.Err() != nil
}

// Broker is the broker whose key Sync wants in its Target, or "" when the hub is off.
func (h *Hub) Broker() string {
	if h.off() {
		return ""
	}
	return h.feed.Broker()
}

// Open registers one dashboard stream of the user. The first stream starts the user's
// connection and the others share it; Linger after Close on the last one, it ends.
func (h *Hub) Open(userID string) *Subscription {
	sub := &Subscription{ready: make(chan struct{}, 1), now: time.Now, pending: map[string]Quote{}, sent: map[string]time.Time{}}
	if h.off() {
		return sub
	}
	sub.every = h.opt.Every
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.sessions[userID]
	if s == nil {
		ctx, cancel := context.WithCancel(h.ctx)
		s = &session{hub: h, userID: userID, cancel: cancel, wake: make(chan struct{}, 1), done: make(chan struct{}),
			subs: map[*Subscription]struct{}{}, want: map[Stock]struct{}{}}
		if old := h.closing[userID]; old != nil {
			s.after = old.done
		}
		h.sessions[userID] = s
		h.wg.Add(1)
		go s.run(ctx)
	}
	s.mu.Lock()
	s.subs[sub] = struct{}{}
	s.mu.Unlock()
	sub.session = s
	return sub
}

func (h *Hub) session(userID string) *session {
	if h.off() {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sessions[userID]
}

// Sync sets the key and the stocks of a user with an open stream. Without one it does nothing.
func (h *Hub) Sync(userID string, t Target) {
	if s := h.session(userID); s != nil {
		s.sync(t)
	}
}

// Live reports that the user's connection is up right now.
func (h *Hub) Live(userID string) bool {
	s := h.session(userID)
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.live
}

// Close ends every connection and waits for them; the service calls it when it shuts down.
func (h *Hub) Close() {
	if h == nil {
		return
	}
	h.cancel()
	h.wg.Wait()
}

// Subscription is one stream's side of the hub: the newest quote of each stock not sent yet.
// It never grows past the stocks the user follows, so a client that reads slowly only loses the
// older prices of a stock, and the connection never waits for it.
type Subscription struct {
	session *session
	every   time.Duration
	now     func() time.Time
	ready   chan struct{}

	mu      sync.Mutex
	pending map[string]Quote
	sent    map[string]time.Time
}

// Ready fires when Take may have something to send.
func (s *Subscription) Ready() <-chan struct{} { return s.ready }

func (s *Subscription) offer(q Quote) {
	s.mu.Lock()
	if _, ok := s.pending[q.StockCode]; ok || len(s.pending) < MaxStocks {
		s.pending[q.StockCode] = q
	}
	s.mu.Unlock()
	select {
	case s.ready <- struct{}{}:
	default:
	}
}

// Take returns the quotes that may go out now, ordered by stock code: one per stock, and none
// for a stock sent less than Every ago. wait is when to call Take again for the ones held back
// (zero when nothing is).
func (s *Subscription) Take() (out []Quote, wait time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for code, q := range s.pending {
		if at, ok := s.sent[code]; ok {
			if left := s.every - now.Sub(at); left > 0 {
				if wait == 0 || left < wait {
					wait = left
				}
				continue
			}
		}
		out = append(out, q)
		delete(s.pending, code)
		s.sent[code] = now
	}
	for code, at := range s.sent {
		if _, held := s.pending[code]; !held && now.Sub(at) >= s.every {
			delete(s.sent, code)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StockCode < out[j].StockCode })
	return out, wait
}

// Close takes the stream out. When it was the user's last, the connection is closed Linger
// later unless a stream was opened by then. Closing twice is the same as once.
func (s *Subscription) Close() {
	x := s.session
	if x == nil {
		return
	}
	h := x.hub
	h.mu.Lock()
	defer h.mu.Unlock()
	x.mu.Lock()
	_, open := x.subs[s]
	delete(x.subs, s)
	last := open && len(x.subs) == 0
	x.mu.Unlock()
	if last && h.sessions[x.userID] == x {
		x.emptied++
		n := x.emptied
		time.AfterFunc(h.opt.Linger, func() { h.retire(x, n) })
	}
}

// retire ends a session that has had no stream since it was emptied for the n-th time.
func (h *Hub) retire(x *session, n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	x.mu.Lock()
	streams := len(x.subs)
	x.mu.Unlock()
	if h.sessions[x.userID] != x || x.emptied != n || streams > 0 {
		return
	}
	delete(h.sessions, x.userID)
	h.closing[x.userID] = x
	x.cancel()
}

// ended is called by a session when its connection is closed and it will make no other.
func (h *Hub) ended(x *session) {
	h.mu.Lock()
	if h.closing[x.userID] == x {
		delete(h.closing, x.userID)
	}
	h.mu.Unlock()
	close(x.done)
}

// session is one user's connection and the streams reading from it.
type session struct {
	hub    *Hub
	userID string
	cancel context.CancelFunc
	// wake tells the connection that the key or the stocks changed.
	wake chan struct{}
	// done is closed when the session has closed its connection for good. after is the done of
	// the user's session before this one, when that one was still closing.
	done  chan struct{}
	after <-chan struct{}
	// emptied counts the times the last stream closed. The hub's mu guards it.
	emptied int

	mu   sync.Mutex
	subs map[*Subscription]struct{}
	cred Credential
	want map[Stock]struct{}
	live bool
}

func (s *session) sync(t Target) {
	s.mu.Lock()
	next := map[Stock]struct{}{}
	if !t.Complete {
		for c := range s.want {
			next[c] = struct{}{}
		}
	}
	stocks := append([]Stock(nil), t.Stocks...)
	sortStocks(stocks)
	over := 0
	for _, c := range stocks {
		if _, ok := next[c]; ok {
			continue
		}
		if len(next) >= MaxStocks {
			over++
			continue
		}
		next[c] = struct{}{}
	}
	changed := t.Credential != s.cred || !same(next, s.want)
	s.cred, s.want = t.Credential, next
	s.mu.Unlock()
	if !changed {
		return
	}
	if over > 0 {
		slog.Info("[QuoteHub] 구독 상한을 넘은 종목은 주기 조회에 맡김", "userId", s.userID, "limit", MaxStocks, "over", over)
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func sortStocks(list []Stock) {
	sort.Slice(list, func(i, j int) bool {
		if list[i].Market != list[j].Market {
			return list[i].Market < list[j].Market
		}
		return list[i].Code < list[j].Code
	})
}

func same(a, b map[Stock]struct{}) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			return false
		}
	}
	return true
}

func (s *session) credential() Credential {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cred
}

// wanted is the stocks to follow, sorted.
func (s *session) wanted() []Stock {
	s.mu.Lock()
	out := make([]Stock, 0, len(s.want))
	for c := range s.want {
		out = append(out, c)
	}
	s.mu.Unlock()
	sortStocks(out)
	return out
}

func (s *session) setLive(v bool) {
	s.mu.Lock()
	s.live = v
	s.mu.Unlock()
}

// publish hands a quote to every stream of the user.
func (s *session) publish(q Quote) {
	if s.hub.opt.OnQuote != nil {
		s.hub.opt.OnQuote(s.userID, q)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for sub := range s.subs {
		sub.offer(q)
	}
}
