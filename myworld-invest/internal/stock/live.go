package stock

import (
	"context"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/market"
)

// Warning is one buy warning of a stock: Toss's type code and what the screen calls it.
type Warning struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// warningNames are the warning types of the Toss OpenAPI document (1.2.32,
// /api/v1/stocks/{symbol}/warnings).
var warningNames = map[string]string{
	"LIQUIDATION_TRADING":   "정리매매",
	"OVERHEATED":            "단기과열종목",
	"INVESTMENT_WARNING":    "투자경고종목",
	"INVESTMENT_RISK":       "투자위험종목",
	"VI_STATIC_AND_DYNAMIC": "변동성 완화장치(정적·동적)",
	"VI_STATIC":             "변동성 완화장치(정적)",
	"VI_DYNAMIC":            "변동성 완화장치(동적)",
	"STOCK_WARRANTS":        "신주인수권",
}

// warningOther is the name of a type Toss added since.
const warningOther = "매수 유의 종목"

// warningsWait is how long the detail waits for the warnings.
const warningsWait = 3 * time.Second

// Warner is the buy warning API (broker.TossClient).
type Warner interface {
	Warnings(ctx context.Context, appKey, appSecret, code string) ([]string, error)
}

// LivePrices is the prices of the user's Toss key (market.Prices).
type LivePrices interface {
	Get(ctx context.Context, userID string, want map[string]string) map[string]jv.Decimal
}

// Sessions tells the session a market is in, when a Toss key told its trading hours
// (market.Calendar).
type Sessions interface {
	Session(country string) (string, bool)
}

// Live is what a user's Toss key adds to the detail and the price of a stock.
type Live struct {
	Keys     market.Keys
	Prices   LivePrices
	Warnings Warner
	Sessions Sessions
}

// WithLive makes DetailOf and QuoteOf use the user's Toss key. Detail and Quote stay without a
// user: the morning brief and the shared quotes of hand-written holdings read those.
func (s *DetailService) WithLive(l Live) *DetailService {
	s.live = l
	return s
}

// priceOf starts asking for the user's Toss price of a stock and returns how to wait for it. It
// gives nil when Toss has none for them.
func (s *DetailService) priceOf(ctx context.Context, userID, code, country string) func() *jv.Decimal {
	if s.live.Prices == nil {
		return func() *jv.Decimal { return nil }
	}
	currency := broker.USD
	if country == market.KR {
		currency = broker.KRW
	}
	var price *jv.Decimal
	var asking sync.WaitGroup
	asking.Go(func() {
		if p, ok := s.live.Prices.Get(ctx, userID, map[string]string{code: currency})[code]; ok {
			price = &p
		}
	})
	return func() *jv.Decimal {
		asking.Wait()
		return price
	}
}

// countryOf is KR for a Korean stock and US for the rest, as Quote and Detail tell them apart.
func (s *DetailService) countryOf(ctx context.Context, code string) (string, error) {
	_, country, _, err := lookup(ctx, s.masters, code)
	if err == nil && is(country, market.KR) {
		return market.KR, nil
	}
	return market.US, err
}

// QuoteOf is Quote for a user: the price comes from Toss when their key gives one, asked beside
// the source of Quote, which keeps the previous close and the day's range.
func (s *DetailService) QuoteOf(ctx context.Context, userID, code string) (Quote, error) {
	country, err := s.countryOf(ctx, code)
	if err != nil {
		return Quote{}, err
	}
	toss := s.priceOf(ctx, userID, code, country)
	q, err := s.Quote(ctx, code)
	price := toss()
	if err != nil {
		return Quote{}, err
	}
	if price != nil {
		q.CurrentPrice = price
		q.PriceChange, q.PriceChangeRate = change(q.CurrentPrice, q.PrevClosePrice)
	}
	if s.live.Sessions != nil {
		if state, ok := s.live.Sessions.Session(country); ok {
			q.MarketState = &state
		}
	}
	return q, nil
}

// DetailOf is Detail for a user: with a Toss key the price is Toss's, and Warnings are filled. The
// figures the old source works out from its own price (PER, PBR, market cap, dividend yield) stay
// as it gave them.
func (s *DetailService) DetailOf(ctx context.Context, userID, code string) (Detail, error) {
	country, err := s.countryOf(ctx, code)
	if err != nil {
		return Detail{}, err
	}
	toss := s.priceOf(ctx, userID, code, country)
	warnings := []Warning{}
	var asking sync.WaitGroup
	asking.Go(func() { warnings = s.warnings(ctx, userID, code) })
	d, err := s.Detail(ctx, code)
	price := toss()
	asking.Wait()
	if err != nil {
		return Detail{}, err
	}
	d.Warnings = warnings
	if price != nil {
		d.CurrentPrice = price
		d.PriceChange, d.PriceChangeRate = change(d.CurrentPrice, d.PrevClosePrice)
	}
	return d, nil
}

// warnings is the buy warnings with the user's Toss key, empty without one or when the call fails
// (the client logs why).
func (s *DetailService) warnings(ctx context.Context, userID, code string) []Warning {
	out := []Warning{}
	if s.live.Warnings == nil {
		return out
	}
	key, ok := market.TossKey(ctx, s.live.Keys, userID)
	if !ok {
		return out
	}
	wctx, cancel := context.WithTimeout(ctx, warningsWait)
	defer cancel()
	kinds, err := s.live.Warnings.Warnings(wctx, key.AppKey, key.AppSecret, code)
	if err != nil {
		return out
	}
	for _, kind := range kinds {
		name := warningNames[kind]
		if name == "" {
			name = warningOther
		}
		out = append(out, Warning{Code: kind, Name: name})
	}
	return out
}
