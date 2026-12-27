package stock

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// yieldOf is the yearly dividend as a percentage of the price (6 decimals before ×100), nil when
// either is unknown.
func yieldOf(dividend, price *jv.Decimal) *jv.Decimal {
	if dividend == nil || price == nil || price.IsZero() {
		return nil
	}
	y := dividend.MustDiv(*price, 6).Mul(hundred)
	return &y
}

// yahooDividend adds up the dividends per share Yahoo lists for the last 365 days, by ex-date and
// in the stock's currency. Yahoo's chart answer has no yearly figure or yield of its own. Nil
// with true is a stock Yahoo knows that paid none; false is an answer that did not come.
func (s *DetailService) yahooDividend(ctx context.Context, code string) (*jv.Decimal, bool) {
	result, err := yahooResult(ctx, s.yahoo+jv.PathTemplate("/v8/finance/chart/"+yahooSymbol(code))+"?interval=1mo&range=1y&events=div")
	if err != nil {
		kind, _ := failKind(err)
		slog.DebugContext(ctx, "[StockDetailService] Yahoo 배당 조회 실패", "source", "yahoo", "country", CountryOf(code), "kind", kind)
		return nil, false
	}
	if result.Missing() {
		return nil, false
	}
	since := s.now().AddDate(0, 0, -365).Unix()
	sum := jv.Zero()
	for _, d := range result.Path("events").Path("dividends").Values() {
		if amount := bdYahoo(d, "amount"); amount != nil && amount.Sign() > 0 && d.Path("date").AsLong(0) > since {
			sum = sum.Add(*amount)
		}
	}
	if sum.IsZero() {
		return nil, true
	}
	return &sum, true
}

// AnnualDividend is Detail.DividendPerShare on its own: Naver's figure for a KR stock, the sum of
// yahooDividend for any other. Nil with true means the source knows none. A code the stock master
// does not have is asked about too: brokers hold KR preferred shares and ETFs, which it lacks.
func (s *DetailService) AnnualDividend(ctx context.Context, code string) (*jv.Decimal, bool) {
	_, country, _, err := lookup(ctx, s.masters, code)
	if err != nil {
		return nil, false
	}
	if !is(country, "KR") {
		return s.yahooDividend(ctx, code)
	}
	n := s.fetchNaver(ctx, code)
	return bd(n, "dv"), !n.Missing()
}

const (
	/* a dividend per share changes a few times a year */
	dividendFor = 12 * time.Hour
	/* a stock whose lookup failed is asked again after this long */
	dividendRetry = 10 * time.Minute
	/* one lookup: it runs beside whoever asked, so a slow answer is still worth waiting for */
	dividendTimeout = 30 * time.Second
	/* a stock's detail waits this long for its dividend, counted from the start of the request */
	dividendWait = 2 * time.Second
	/* lookups that ask at a time, over all users */
	dividendAtOnce = 2
	/* lookups under way, those that wait for their turn too, over all users */
	dividendAskingMax = 64
	/* entries that ran out are dropped once the cache holds this many stocks */
	dividendSweepAt = 4096
)

// DividendAsker looks up the yearly dividend per share of one stock (DetailService). ok is false
// when no answer came; nil with ok is a stock without a dividend.
type DividendAsker interface {
	AnnualDividend(ctx context.Context, code string) (perShare *jv.Decimal, ok bool)
}

type keptDividend struct {
	perShare *jv.Decimal
	until    time.Time
	/* asking closes when the lookup under way ends, nil when there is none */
	asking chan struct{}
}

// DividendCache remembers the yearly dividend per share of stocks for the dashboard, which must
// not wait for it, and the detail of overseas stocks, which waits a little (Await). PerShare
// answers what is known and looks the rest up beside the caller. A dividend per share is not
// personal, so all users share it. No lookup starts while dividendAskingMax are under way: the
// stock is not known yet then, and the next one who asks starts it. A stock is kept and asked
// about under the master's form of its code (masterCode), however the caller writes it.
type DividendCache struct {
	ask    DividendAsker
	now    func() time.Time
	places chan struct{}
	/* open ends with Close, and every lookup with it */
	open context.Context
	stop context.CancelFunc

	mu sync.Mutex
	m  map[string]*keptDividend
	/* asking counts the entries with a lookup under way */
	asking int
}

func NewDividendCache(ask DividendAsker) *DividendCache {
	c := &DividendCache{ask: ask, now: time.Now, places: make(chan struct{}, dividendAtOnce), m: map[string]*keptDividend{}}
	c.open, c.stop = context.WithCancel(context.Background())
	return c
}

// Close ends the lookups under way and starts no more. What is known is still given.
func (c *DividendCache) Close() { c.stop() }

// PerShare gives the yearly dividends per share known now, by code. A stock without one, or not
// looked up yet, is missing. A value that ran out is still given while it is looked up again.
func (c *DividendCache) PerShare(codes []string) map[string]jv.Decimal {
	out := map[string]jv.Decimal{}
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= dividendSweepAt {
		for code, k := range c.m {
			if k.asking == nil && !now.Before(k.until) {
				delete(c.m, code)
			}
		}
	}
	for _, code := range codes {
		if k := c.look(masterCode(code), now); k != nil && k.perShare != nil {
			out[code] = *k.perShare
		}
	}
	return out
}

// look gives the stock's entry and starts a lookup when it is due and there is room for one. Nil
// is a stock nothing is known of and no lookup was started for. c.mu is held.
func (c *DividendCache) look(code string, now time.Time) *keptDividend {
	k := c.m[code]
	if k != nil && (k.asking != nil || now.Before(k.until)) || c.asking >= dividendAskingMax || c.open.Err() != nil {
		return k
	}
	if k == nil {
		k = &keptDividend{}
		c.m[code] = k
	}
	k.asking = make(chan struct{})
	c.asking++
	go c.fill(code, k)
	return k
}

// Await is PerShare of one stock that waits up to wait for a lookup under way when nothing is
// known. The lookup goes on after that, for the next one who asks. Nil is a stock without a
// dividend, or one not known in time. Without a lookup under way it answers at once.
func (c *DividendCache) Await(ctx context.Context, code string, wait time.Duration) *jv.Decimal {
	c.mu.Lock()
	k := c.look(masterCode(code), c.now())
	if k == nil {
		c.mu.Unlock()
		return nil
	}
	known, asking := k.perShare, k.asking
	c.mu.Unlock()
	if known != nil || asking == nil {
		return known
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-asking:
	case <-t.C:
	case <-ctx.Done():
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return k.perShare
}

func (c *DividendCache) fill(code string, k *keptDividend) {
	perShare, ok := c.askInTurn(code)
	c.mu.Lock()
	defer c.mu.Unlock()
	close(k.asking)
	k.asking = nil
	c.asking--
	if !ok {
		k.until = c.now().Add(dividendRetry)
		return
	}
	k.perShare, k.until = perShare, c.now().Add(dividendFor)
}

// askInTurn asks once one of the places is free. ok is false when no answer came or c closed.
func (c *DividendCache) askInTurn(code string) (perShare *jv.Decimal, ok bool) {
	select {
	case c.places <- struct{}{}:
	case <-c.open.Done():
		return nil, false
	}
	defer func() { <-c.places }()
	ctx, cancel := context.WithTimeout(c.open, dividendTimeout)
	defer cancel()
	return c.ask.AnnualDividend(ctx, code)
}
