package market

import (
	"context"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// Indicator is one item of the market line: an index or the exchange rate. Change is against the
// close of the business day before, for the rate against the rate at midnight in Korea, and
// ChangeRate is it in percent; both are null when that is not known. AsOf is when the value was so.
type Indicator struct {
	Code       string      `json:"code"`
	Name       string      `json:"name"`
	Value      jv.Decimal  `json:"value"`
	Change     *jv.Decimal `json:"change"`
	ChangeRate *jv.Decimal `json:"changeRate"`
	AsOf       time.Time   `json:"asOf"`
}

// usdKrw is the code of the exchange rate in the list.
const usdKrw = "USD_KRW"

// indexes are the indexes of the list. Toss has the Korean ones only (OpenAPI 1.2.32
// market-indicators); NASDAQ and S&P 500 are not in its catalog.
var indexes = []struct{ code, name string }{{"KOSPI", "코스피"}, {"KOSDAQ", "코스닥"}}

// IndicatorSource is the market indicator and exchange rate API (broker.TossClient).
type IndicatorSource interface {
	IndicatorPrices(ctx context.Context, appKey, appSecret string, symbols []string) (map[string]broker.MarketPrice, error)
	IndicatorDays(ctx context.Context, appKey, appSecret, symbol string) ([]broker.DayClose, error)
	UsdKrw(ctx context.Context, appKey, appSecret string) (jv.Decimal, bool)
	UsdKrwAt(ctx context.Context, appKey, appSecret string, at time.Time) (jv.Decimal, error)
}

const (
	// indicatorsFor is how long the list is used before it is asked again.
	indicatorsFor = 30 * time.Second
	// indicatorsLast is how long an item stands in while no newer one comes.
	indicatorsLast = 10 * time.Minute
	// indicatorsGap is how soon the same key asks again.
	indicatorsGap = 10 * time.Second
	// indicatorsWait is how long Get waits, and indicatorsLimit how long one ask may take.
	indicatorsWait  = 4 * time.Second
	indicatorsLimit = 8 * time.Second
	// daysFor is how long the daily candles of an index are used.
	daysFor = 10 * time.Minute
)

// Indicators is the index and exchange rate line. The values are the same for everyone and kept
// for indicatorsFor, but only a user with a Toss key gets them.
type Indicators struct {
	keys Keys
	toss IndicatorSource
	list kept[map[string]gotIndicator]

	mu sync.Mutex
	// days is the last daily candles of each index.
	days map[string]gotDays
	// midnight is the exchange rate at the start of the day midnightOf in Korea.
	midnight   jv.Decimal
	midnightOf string
}

type gotIndicator struct {
	Indicator
	at time.Time
}

type gotDays struct {
	list []broker.DayClose
	at   time.Time
}

func NewIndicators(keys Keys, toss IndicatorSource) *Indicators {
	return &Indicators{keys: keys, toss: toss, days: map[string]gotDays{}}
}

// Get is the list for the user, empty when they have no Toss key. What Toss does not give is left
// out.
func (i *Indicators) Get(ctx context.Context, userID string) []Indicator {
	out := []Indicator{}
	key, ok := TossKey(ctx, i.keys, userID)
	if !ok {
		return out
	}
	if _, fresh := i.list.get(indicatorsFor); !fresh {
		done := i.list.renew(ctx, key.ID, indicatorsGap, indicatorsLimit, func(ctx context.Context) (map[string]gotIndicator, bool) {
			return i.fetch(ctx, key)
		})
		t := time.NewTimer(indicatorsWait)
		defer t.Stop()
		select {
		case <-done:
		case <-t.C:
		case <-ctx.Done():
		}
	}
	got, _ := i.list.last()
	for _, code := range []string{indexes[0].code, indexes[1].code, usdKrw} {
		if x, ok := got[code]; ok && time.Since(x.at) < indicatorsLast {
			out = append(out, x.Indicator)
		}
	}
	return out
}

// fetch asks for the indexes and the rate side by side. An item that does not come keeps its last
// value and time. False when nothing came.
func (i *Indicators) fetch(ctx context.Context, key broker.Key) (map[string]gotIndicator, bool) {
	var asking sync.WaitGroup
	var prices map[string]broker.MarketPrice
	var rate *Indicator
	days := make([][]broker.DayClose, len(indexes))
	asking.Go(func() {
		symbols := make([]string, 0, len(indexes))
		for _, x := range indexes {
			symbols = append(symbols, x.code)
		}
		/* the client logs a failure, here as below */
		prices, _ = i.toss.IndicatorPrices(ctx, key.AppKey, key.AppSecret, symbols)
	})
	for n, x := range indexes {
		asking.Go(func() { days[n] = i.closes(ctx, key, x.code) })
	}
	asking.Go(func() { rate = i.usdKrw(ctx, key) })
	asking.Wait()

	now := time.Now()
	out := map[string]gotIndicator{}
	for n, x := range indexes {
		p, ok := prices[x.code]
		if !ok {
			continue
		}
		it := Indicator{Code: x.code, Name: x.name, Value: p.Price, AsOf: p.At.UTC()}
		of := day(p.At)
		if p.At.IsZero() {
			it.AsOf = now.UTC()
			if len(days[n]) > 0 {
				/* without a time it is the value of the newest day there is */
				of = days[n][0].Day
			}
		}
		it.against(closeBefore(days[n], of))
		out[x.code] = gotIndicator{it, now}
	}
	if rate != nil {
		out[usdKrw] = gotIndicator{*rate, now}
	}
	if len(out) == 0 {
		return nil, false
	}
	if old, ok := i.list.last(); ok {
		for code, x := range old {
			if _, has := out[code]; !has {
				out[code] = x
			}
		}
	}
	return out, true
}

// against sets Change and ChangeRate from the value before, when there is one.
func (x *Indicator) against(before *jv.Decimal) {
	if before == nil || before.Sign() <= 0 {
		return
	}
	c := x.Value.Sub(*before)
	r := c.Mul(jv.FromInt(100)).MustDiv(*before, 2)
	x.Change, x.ChangeRate = &c, &r
}

// closeBefore is the last close of a day before of (yyyy-MM-dd in Korea).
func closeBefore(days []broker.DayClose, of string) *jv.Decimal {
	for _, d := range days {
		if d.Day < of {
			return &d.Close
		}
	}
	return nil
}

// closes is the last two daily candles of an index, asked again once they are daysFor old or a day
// has begun since.
func (i *Indicators) closes(ctx context.Context, key broker.Key, code string) []broker.DayClose {
	now := time.Now()
	i.mu.Lock()
	got := i.days[code]
	i.mu.Unlock()
	if !got.at.IsZero() && now.Sub(got.at) < daysFor && day(now) == day(got.at) {
		return got.list
	}
	list, err := i.toss.IndicatorDays(ctx, key.AppKey, key.AppSecret, code)
	if err != nil || len(list) == 0 {
		return got.list
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.days[code] = gotDays{list: list, at: now}
	return list
}

func day(t time.Time) string { return t.In(seoul).Format(time.DateOnly) }

// usdKrw is the exchange rate item, nil when there is no rate.
func (i *Indicators) usdKrw(ctx context.Context, key broker.Key) *Indicator {
	rate, ok := i.toss.UsdKrw(ctx, key.AppKey, key.AppSecret)
	if !ok {
		return nil
	}
	now := time.Now()
	x := &Indicator{Code: usdKrw, Name: "달러 환율", Value: rate, AsOf: now.UTC()}
	x.against(i.rateAtMidnight(ctx, key, now))
	return x
}

func (i *Indicators) rateAtMidnight(ctx context.Context, key broker.Key, now time.Time) *jv.Decimal {
	today := day(now)
	i.mu.Lock()
	rate, of := i.midnight, i.midnightOf
	i.mu.Unlock()
	if of == today {
		return &rate
	}
	local := now.In(seoul)
	rate, err := i.toss.UsdKrwAt(ctx, key.AppKey, key.AppSecret, time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, seoul))
	if err != nil {
		return nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.midnight, i.midnightOf = rate, today
	return &rate
}
