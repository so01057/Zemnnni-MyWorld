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
	priceTTL     = 10 * time.Second
	priceTimeout = 8 * time.Second
	priceWorkers = 4
	/* the cache drops what expired once it holds this many stocks */
	priceSweepAt = 2000
)

type cached struct {
	price Price
	until time.Time
}

// Prices asks quotes for many stocks at once: at most priceWorkers calls run at a time over
// all users, and each stock's answer, a missing price included, is kept for priceTTL.
type Prices struct {
	quotes Quoter
	now    func() time.Time
	slots  chan struct{}
	mu     sync.Mutex
	cache  map[string]cached
}

func NewPrices(quotes Quoter) *Prices {
	return &Prices{quotes: quotes, now: time.Now, slots: make(chan struct{}, priceWorkers), cache: map[string]cached{}}
}

// Get returns a price for every code. A stock whose quote failed has a nil Current.
func (p *Prices) Get(ctx context.Context, codes []string) map[string]Price {
	out := make(map[string]Price, len(codes))
	var missing []string
	now := p.now()
	p.mu.Lock()
	for _, code := range codes {
		if _, done := out[code]; done {
			continue
		}
		if c, ok := p.cache[code]; ok && now.Before(c.until) {
			out[code] = c.price
			continue
		}
		out[code] = Price{}
		missing = append(missing, code)
	}
	p.mu.Unlock()
	if len(missing) == 0 {
		return out
	}

	fetched := make([]Price, len(missing))
	asked := make([]bool, len(missing))
	var wg sync.WaitGroup
	for i, code := range missing {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case p.slots <- struct{}{}:
				defer func() { <-p.slots }()
			case <-ctx.Done():
				return
			}
			fetched[i], asked[i] = p.fetch(ctx, code)
		}()
	}
	wg.Wait()

	until := p.now().Add(priceTTL)
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.cache) >= priceSweepAt {
		for code, c := range p.cache {
			if !now.Before(c.until) {
				delete(p.cache, code)
			}
		}
	}
	for i, code := range missing {
		out[code] = fetched[i]
		if asked[i] {
			p.cache[code] = cached{price: fetched[i], until: until}
		}
	}
	return out
}

// fetch asks one quote. The second value is false when the caller went away before an answer,
// so a missing price is not kept for the next caller.
func (p *Prices) fetch(ctx context.Context, code string) (Price, bool) {
	qctx, cancel := context.WithTimeout(ctx, priceTimeout)
	defer cancel()
	q, err := p.quotes.Quote(qctx, code)
	if ctx.Err() != nil {
		return Price{}, false
	}
	if err != nil {
		slog.WarnContext(ctx, "[ManualHoldingPrices] 시세 조회 실패", "stockCode", code, "err", err)
		return Price{}, true
	}
	out := Price{Currency: q.Currency}
	if q.CurrentPrice != nil && q.CurrentPrice.Sign() > 0 {
		out.Current = q.CurrentPrice
	}
	return out, true
}
