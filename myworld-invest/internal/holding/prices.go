package holding

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/market"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/stock"
)

// Quoter gives the live quote of one stock (stock.DetailService: Naver for KR, Yahoo for the
// rest, no key needed).
type Quoter interface {
	Quote(ctx context.Context, code string) (stock.Quote, error)
}

// Price is what a quote said about one stock. Current is nil when no price came. ReadAt is when
// the call that brought it started; a price from the cache keeps it.
type Price struct {
	Current  *jv.Decimal
	Currency string
	ReadAt   time.Time
}

const (
	/* an answer, a missing price included, is not asked again for this long */
	priceTTL = 10 * time.Second
	/* the last price that came stands in this long when a newer one does not come */
	priceKeep = 3 * time.Minute
	/* one dashboard waits this long for all of its quotes together, Toss's share included */
	priceWait = 5 * time.Second
	/* one quote call; it may outlive the dashboard that asked and still fills the cache */
	priceTimeout = 8 * time.Second
	/* quote calls one user runs at a time */
	priceWorkers = 4
	/* quote calls all users together run at a time */
	priceAtOnce = 16
	/* a dashboard waits this long, from the start of the call, for a quote another user's call
	   asks; then it shows the last price or none and the call goes on */
	priceJoinWait = time.Second
	/* the cache drops what is older than priceKeep once it holds this many stocks */
	priceSweepAt = 2000
)

// known is what the cache holds for one stock: the last price that came and when, and when
// the stock was last answered at all (with a price or without).
type known struct {
	price    Price
	pricedAt time.Time
	askedAt  time.Time
}

// at is the price to show at now: the last one that came while it is younger than priceKeep.
func (k known) at(now time.Time) Price {
	if k.price.Current == nil || now.Sub(k.pricedAt) >= priceKeep {
		return Price{}
	}
	return k.price
}

// flight is one quote call under way for a stock. Everyone who wants the stock waits on done.
// The users in riders each have a runner queued for it; the first runner to get a slot of its
// own user claims the flight and the others step aside. started closes when it is claimed; from
// then on owner is the user whose runner makes the call and began is when it took the flight.
type flight struct {
	done    chan struct{}
	started chan struct{}
	claimed bool
	owner   string
	began   time.Time
	riders  map[string]bool
}

// slots is the quote calls one user may run at a time.
type slots struct {
	free    chan struct{}
	runners int
}

// Prices asks quotes for many stocks at once. Prices are not personal, so the cache and the
// calls under way are shared by all users: a stock is asked once however many hold it. Each
// user runs at most priceWorkers calls at a time, and all users together share priceAtOnce
// places. While those are not all taken, a user with many slow stocks holds back only their own;
// once stocks that do not answer fill every place, the quotes of other users wait too, fast ones
// included. A dashboard waits priceWait
// for all of its stocks together; what has not come by then shows the last price that came
// within priceKeep, or none, and the call goes on to fill the cache for the next round. For a
// stock whose call another user's runner makes it waits priceJoinWait from the start of that
// call only: a slow stock holds back the user who asked it first, not everyone who has it too.
//
// What a user's own Toss key gives (live) goes to that user only and never into the cache here.
type Prices struct {
	quotes Quoter
	/* live is the prices of the user's Toss key, asked first; nil without */
	live LivePrices
	now  func() time.Time
	wait time.Duration
	join time.Duration
	/* one place per quote call under way, over all users */
	atOnce chan struct{}

	mu      sync.Mutex
	cache   map[string]known
	flights map[string]*flight
	users   map[string]*slots
}

func NewPrices(quotes Quoter) *Prices {
	return &Prices{quotes: quotes, now: time.Now, wait: priceWait, join: priceJoinWait, atOnce: make(chan struct{}, priceAtOnce),
		cache: map[string]known{}, flights: map[string]*flight{}, users: map[string]*slots{}}
}

// LivePrices is the prices the user's Toss key gives, by stock code → currency it trades in
// (market.Prices). It waits market.PricesWait at most.
type LivePrices interface {
	Read(ctx context.Context, userID string, want map[string]string) map[string]market.PriceRead
}

// Get returns a price for every stock of want (stock code → currency) within priceWait: the one of
// the user's Toss key, and for the stocks Toss gave none for the one of the shared quotes, in what
// is left of that time. A stock without one has a nil Current.
func (p *Prices) Get(ctx context.Context, userID string, want map[string]string) map[string]Price {
	timer := time.NewTimer(p.wait)
	defer timer.Stop()
	out := make(map[string]Price, len(want))
	if p.live != nil && len(want) > 0 {
		for code, price := range p.live.Read(ctx, userID, want) {
			out[code] = Price{Current: &price.Price, Currency: want[code], ReadAt: price.At}
		}
	}
	codes := make([]string, 0, len(want))
	for code := range want {
		if _, has := out[code]; !has {
			codes = append(codes, code)
		}
	}
	/* in one order always, so that the slots of the user go to the same stocks first */
	slices.Sort(codes)
	maps.Copy(out, p.shared(ctx, userID, codes, timer.C))
	return out
}

// shared is the prices from the quotes every user shares, waiting until deadline fires.
func (p *Prices) shared(ctx context.Context, userID string, codes []string, deadline <-chan time.Time) map[string]Price {
	out := make(map[string]Price, len(codes))
	var pending []string
	var waits []*flight
	now := p.now()
	p.mu.Lock()
	for _, code := range codes {
		if _, done := out[code]; done {
			continue
		}
		k, ok := p.cache[code]
		if ok && now.Sub(k.askedAt) < priceTTL {
			out[code] = k.at(now)
			continue
		}
		out[code] = Price{}
		pending = append(pending, code)
		waits = append(waits, p.board(ctx, userID, code))
	}
	p.mu.Unlock()
	if len(pending) == 0 {
		return out
	}

	for _, f := range waits {
		if !p.await(ctx, userID, f, deadline) {
			break
		}
	}

	now = p.now()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, code := range pending {
		out[code] = p.cache[code].at(now)
	}
	return out
}

// await waits for one flight. It is false when the dashboard's own wait (deadline) or ctx ended,
// so nothing more is waited for. A flight another user's runner took is given up priceJoinWait
// after that runner took it, with true: the stocks after it are still waited for.
func (p *Prices) await(ctx context.Context, userID string, f *flight, deadline <-chan time.Time) bool {
	select {
	case <-f.done:
		return true
	case <-f.started:
	case <-deadline:
		return false
	case <-ctx.Done():
		return false
	}
	p.mu.Lock()
	owner, began := f.owner, f.began
	p.mu.Unlock()
	var giveUp <-chan time.Time
	if owner != userID {
		t := time.NewTimer(p.join - time.Since(began))
		defer t.Stop()
		giveUp = t.C
	}
	select {
	case <-f.done:
		return true
	case <-giveUp:
		return true
	case <-deadline:
		return false
	case <-ctx.Done():
		return false
	}
}

// board returns the flight for code, starting it when there is none, and queues a runner of
// this user for it unless one is queued or the call already runs. p.mu is held.
func (p *Prices) board(ctx context.Context, userID, code string) *flight {
	f := p.flights[code]
	if f == nil {
		f = &flight{done: make(chan struct{}), started: make(chan struct{}), riders: map[string]bool{}}
		p.flights[code] = f
	}
	if f.claimed || f.riders[userID] {
		return f
	}
	f.riders[userID] = true
	s := p.users[userID]
	if s == nil {
		s = &slots{free: make(chan struct{}, priceWorkers)}
		p.users[userID] = s
	}
	s.runners++
	/* the call must not end with the request that happened to start it */
	go p.run(context.WithoutCancel(ctx), userID, code, f, s)
	return f
}

// run waits for a slot of its user, takes the flight unless another user's runner already did,
// then asks the quote once one of the priceAtOnce places of all users is free.
func (p *Prices) run(ctx context.Context, userID, code string, f *flight, s *slots) {
	defer p.leave(userID, s)
	select {
	case s.free <- struct{}{}:
		defer func() { <-s.free }()
	case <-f.done:
		return
	}
	p.mu.Lock()
	if f.claimed {
		p.mu.Unlock()
		return
	}
	f.claimed, f.owner, f.began = true, userID, time.Now()
	close(f.started)
	p.mu.Unlock()

	p.atOnce <- struct{}{}
	price, ok := p.fetch(ctx, code)
	<-p.atOnce

	now := p.now()
	p.mu.Lock()
	if len(p.cache) >= priceSweepAt {
		for c, k := range p.cache {
			if now.Sub(k.askedAt) >= priceKeep {
				delete(p.cache, c)
			}
		}
	}
	k := p.cache[code]
	k.askedAt = now
	if ok {
		k.price, k.pricedAt = price, now
	}
	p.cache[code] = k
	delete(p.flights, code)
	p.mu.Unlock()
	close(f.done)
}

// leave gives up the runner's place and drops the user's slots when no runner is left.
func (p *Prices) leave(userID string, s *slots) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s.runners--
	if s.runners == 0 && p.users[userID] == s {
		delete(p.users, userID)
	}
}

// fetch asks one quote. The second value is false when no price came.
func (p *Prices) fetch(ctx context.Context, code string) (Price, bool) {
	qctx, cancel := context.WithTimeout(ctx, priceTimeout)
	defer cancel()
	began := p.now()
	q, err := p.quotes.Quote(qctx, code)
	if err != nil {
		slog.WarnContext(ctx, "[ManualHoldingPrices] 시세 조회 실패", "country", stock.CountryOf(code), "error", logsafe.Error(err))
		return Price{}, false
	}
	if q.CurrentPrice == nil || q.CurrentPrice.Sign() <= 0 {
		return Price{}, false
	}
	return Price{Current: q.CurrentPrice, Currency: q.Currency, ReadAt: began}, true
}
