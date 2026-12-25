package holding

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/stock"
)

// Quoter gives the live quote of one stock (stock.DetailService: Naver for KR, Yahoo for the
// rest, no key needed).
type Quoter interface {
	Quote(ctx context.Context, code string) (stock.Quote, error)
}

// Price is what a quote said about one stock. Current is nil when no price came.
type Price struct {
	Current  *jv.Decimal
	Currency string
}

const (
	/* an answer, a missing price included, is not asked again for this long */
	priceTTL = 10 * time.Second
	/* the last price that came stands in this long when a newer one does not come */
	priceKeep = 3 * time.Minute
	/* one dashboard waits this long for all of its quotes together */
	priceWait = 5 * time.Second
	/* one quote call; it may outlive the dashboard that asked and still fills the cache */
	priceTimeout = 8 * time.Second
	/* quote calls one user runs at a time */
	priceWorkers = 4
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
// own user claims the flight and the others step aside.
type flight struct {
	done    chan struct{}
	claimed bool
	riders  map[string]bool
}

// slots is the quote calls one user may run at a time.
type slots struct {
	free    chan struct{}
	runners int
}

// Prices asks quotes for many stocks at once. Prices are not personal, so the cache and the
// calls under way are shared by all users: a stock is asked once however many hold it. Each
// user runs at most priceWorkers calls at a time, so a user with many slow stocks holds back
// only their own. A dashboard waits priceWait for all of its stocks together; what has not
// come by then shows the last price that came within priceKeep, or none, and the call goes on
// to fill the cache for the next round.
type Prices struct {
	quotes Quoter
	now    func() time.Time
	wait   time.Duration

	mu      sync.Mutex
	cache   map[string]known
	flights map[string]*flight
	users   map[string]*slots
}

func NewPrices(quotes Quoter) *Prices {
	return &Prices{quotes: quotes, now: time.Now, wait: priceWait, cache: map[string]known{}, flights: map[string]*flight{},
		users: map[string]*slots{}}
}

// Get returns a price for every code within priceWait. A stock without one has a nil Current.
func (p *Prices) Get(ctx context.Context, userID string, codes []string) map[string]Price {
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

	timer := time.NewTimer(p.wait)
	defer timer.Stop()
wait:
	for _, f := range waits {
		select {
		case <-f.done:
		case <-timer.C:
			break wait
		case <-ctx.Done():
			break wait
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

// board returns the flight for code, starting it when there is none, and queues a runner of
// this user for it unless one is queued or the call already runs. p.mu is held.
func (p *Prices) board(ctx context.Context, userID, code string) *flight {
	f := p.flights[code]
	if f == nil {
		f = &flight{done: make(chan struct{}), riders: map[string]bool{}}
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

// run waits for a slot of its user, then asks the quote unless another user's runner already
// took the flight.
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
	f.claimed = true
	p.mu.Unlock()

	price, ok := p.fetch(ctx, code)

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
	q, err := p.quotes.Quote(qctx, code)
	if err != nil {
		slog.WarnContext(ctx, "[ManualHoldingPrices] 시세 조회 실패", "stockCode", code, "err", err)
		return Price{}, false
	}
	if q.CurrentPrice == nil || q.CurrentPrice.Sign() <= 0 {
		return Price{}, false
	}
	return Price{Current: q.CurrentPrice, Currency: q.Currency}, true
}
