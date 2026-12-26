package broker

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// Steps of the market reads. Each is refused on its own (see tossWithToken), so a key without the
// permission for one of them keeps the others.
const (
	stepPrices        = "현재가 조회"
	stepWarnings      = "매수 유의 조회"
	stepCalendar      = "장 운영 시간 조회"
	stepIndicators    = "시장 지표 조회"
	stepIndicatorDays = "시장 지표 일봉 조회"
	stepPastRate      = "지난 환율 조회"
)

// tossPricesMax is how many stocks one call of GET /api/v1/prices takes.
const tossPricesMax = 200

// tossSplitSpare is the time left before the deadline at which a batch is not halved any more, so
// that the call under way still ends in time.
const tossSplitSpare = 2 * time.Second

// MarketPrice is the last price of a stock or an index. Currency is "" for an index. At is the
// time Toss gives for it, zero when it gives none.
type MarketPrice struct {
	Price    jv.Decimal
	Currency string
	At       time.Time
}

// tossSymbol reports a code Toss takes as a symbol: ASCII letters, digits, "." and "-", with a
// letter or digit in it. Anything else is not sent, since one such code fails a whole batch and a
// code may stand in a path.
func tossSymbol(code string) bool {
	return identifier(code, ".-") && strings.Trim(code, ".-") != ""
}

// read is one GET of market data with this pair's token. A failure is logged once a minute per
// step with its kind and detail only.
func (c *TossClient) read(ctx context.Context, appKey, appSecret, step string, group tossGroup, path string,
	query ...string) (map[string]any, error) {
	id := pairOf(appKey, appSecret)
	url := c.base + jv.PathTemplate(path)
	if len(query) > 0 {
		url += "?" + jv.Query(query...)
	}
	return tossWithToken(ctx, c, step, appKey, appSecret, func(token string) (map[string]any, error) {
		resp, err := c.call(ctx, id, group, get, url, nil, headers(tossJSON, bearer(token))...)
		if err != nil {
			return nil, c.marketFail(ctx, step, err)
		}
		return resp, nil
	})
}

func (c *TossClient) marketFail(ctx context.Context, step string, err error) *APIError {
	e := classify(Toss, step, err)
	if limited(e) || e.Status == http.StatusNotFound {
		return e
	}
	if log, repeated := c.limits.downDue(step); log {
		attrs := append([]any{"step", step}, failAttrs(e, err)...)
		if repeated > 0 {
			attrs = append(attrs, "repeated", repeated)
		}
		slog.WarnContext(ctx, "[TossInvestClient] 시장 정보 조회 실패", attrs...)
	}
	return e
}

// Prices is GET /api/v1/prices for any number of stocks, tossPricesMax at a time. A stock Toss
// answered about without a price above zero is in unpriced. When Toss does not know a stock of a
// batch (404), the batch is asked again in halves, so the others still get theirs; that ends
// tossSplitSpare before ctx's deadline. A stock that is neither in prices nor in unpriced was not
// answered about: its call failed, or the time for halves was over (no error then). What came
// before an error is given with it.
func (c *TossClient) Prices(ctx context.Context, appKey, appSecret string, codes []string) (
	prices map[string]MarketPrice, unpriced []string, err error) {
	got := &priceAnswer{prices: map[string]MarketPrice{}}
	var symbols []string
	for _, code := range codes {
		switch {
		case !tossSymbol(code):
			got.unpriced = append(got.unpriced, code)
		case !slices.Contains(symbols, code):
			symbols = append(symbols, code)
		}
	}
	for batch := range slices.Chunk(symbols, tossPricesMax) {
		if err := c.priceBatch(ctx, appKey, appSecret, batch, got); err != nil {
			return got.prices, got.unpriced, err
		}
	}
	return got.prices, got.unpriced, nil
}

// priceAnswer is what Toss told about the stocks asked so far.
type priceAnswer struct {
	prices   map[string]MarketPrice
	unpriced []string
}

func (c *TossClient) priceBatch(ctx context.Context, appKey, appSecret string, symbols []string, got *priceAnswer) error {
	resp, err := c.read(ctx, appKey, appSecret, stepPrices, groupMarketData, "/api/v1/prices", "symbols", strings.Join(symbols, ","))
	if statusOf(err) == http.StatusNotFound {
		if len(symbols) == 1 {
			got.unpriced = append(got.unpriced, symbols[0])
			return nil
		}
		half := len(symbols) / 2
		for _, part := range [][]string{symbols[:half], symbols[half:]} {
			if deadline, has := ctx.Deadline(); has && time.Until(deadline) < tossSplitSpare {
				return nil
			}
			if err := c.priceBatch(ctx, appKey, appSecret, part, got); err != nil {
				return err
			}
		}
		return nil
	}
	if err == nil && resp["result"] == nil {
		err = c.marketFail(ctx, stepPrices, errShape)
	}
	if err == nil {
		err = readPrices(resp, stepPrices, got.prices)
	}
	if err != nil {
		return err
	}
	for _, s := range symbols {
		if _, ok := got.prices[s]; !ok {
			got.unpriced = append(got.unpriced, s)
		}
	}
	return nil
}

// readPrices adds the {symbol, lastPrice, currency, timestamp} rows of an answer to out.
func readPrices(resp map[string]any, step string, out map[string]MarketPrice) error {
	rows, err := array(resp["result"])
	if err != nil {
		return classify(Toss, step, err)
	}
	for _, x := range rows {
		m, err := entry(x)
		if err != nil {
			return classify(Toss, step, err)
		}
		p := MarketPrice{Price: jv.ToDecimal(m["lastPrice"]), Currency: jv.Text(m["currency"])}
		p.At, _ = ParseTossInstant(jv.Text(m["timestamp"]))
		if symbol := jv.Text(m["symbol"]); symbol != "" && p.Price.Sign() > 0 {
			out[symbol] = p
		}
	}
	return nil
}

// Warnings is GET /api/v1/stocks/{symbol}/warnings: the types of the buy warnings in force on a
// stock, each once, newest first. A stock Toss does not know has none.
func (c *TossClient) Warnings(ctx context.Context, appKey, appSecret, code string) ([]string, error) {
	if !tossSymbol(code) {
		return nil, nil
	}
	resp, err := c.read(ctx, appKey, appSecret, stepWarnings, groupStock, "/api/v1/stocks/"+code+"/warnings")
	if statusOf(err) == http.StatusNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := array(resp["result"])
	if err != nil {
		return nil, classify(Toss, stepWarnings, err)
	}
	var out []string
	for _, x := range rows {
		m, _ := x.(map[string]any)
		if kind := jv.Text(m["warningType"]); kind != "" && !slices.Contains(out, kind) {
			out = append(out, kind)
		}
	}
	return out, nil
}

// Sessions of a trading day, the values of MarketSession.Name.
const (
	SessionPre     = "PRE"
	SessionRegular = "REGULAR"
	SessionPost    = "POST"
)

// MarketSession is one stretch of time a market trades in. The day market of the US counts as PRE.
type MarketSession struct {
	Name       string
	Start, End time.Time
}

var tossSessions = []struct{ field, name string }{
	{"dayMarket", SessionPre}, {"preMarket", SessionPre}, {"regularMarket", SessionRegular}, {"afterMarket", SessionPost},
}

// MarketSessions is GET /api/v1/market-calendar/{KR|US}: the sessions of the business day before,
// today and the next business day, in order of time. A day off has none. An answer without any
// session, or with a trading day whose regular hours cannot be read, is an error: without them an
// open market would look closed.
func (c *TossClient) MarketSessions(ctx context.Context, appKey, appSecret, country string) ([]MarketSession, error) {
	resp, err := c.read(ctx, appKey, appSecret, stepCalendar, groupMarketInfo, "/api/v1/market-calendar/"+country)
	if err != nil {
		return nil, err
	}
	result, _ := resp["result"].(map[string]any)
	var out []MarketSession
	for _, name := range []string{"previousBusinessDay", "today", "nextBusinessDay"} {
		day, _ := result[name].(map[string]any)
		if country == "KR" {
			day, _ = day["integrated"].(map[string]any)
		}
		trades, regular := false, false
		for _, s := range tossSessions {
			trades = trades || day[s.field] != nil
			m, _ := day[s.field].(map[string]any)
			start, okStart := ParseTossInstant(jv.Text(m["startTime"]))
			end, okEnd := ParseTossInstant(jv.Text(m["endTime"]))
			if okStart && okEnd && end.After(start) {
				out = append(out, MarketSession{Name: s.name, Start: start, End: end})
				regular = regular || s.name == SessionRegular
			}
		}
		if trades && !regular {
			return nil, c.marketFail(ctx, stepCalendar, errShape)
		}
	}
	if len(out) == 0 {
		return nil, c.marketFail(ctx, stepCalendar, errShape)
	}
	slices.SortStableFunc(out, func(a, b MarketSession) int { return a.Start.Compare(b.Start) })
	return out, nil
}

// IndicatorPrices is GET /api/v1/market-indicators/prices for symbols of Toss's catalog (KOSPI,
// KOSDAQ and Korean government bonds; there is no overseas index).
func (c *TossClient) IndicatorPrices(ctx context.Context, appKey, appSecret string, symbols []string) (map[string]MarketPrice, error) {
	resp, err := c.read(ctx, appKey, appSecret, stepIndicators, groupIndicator, "/api/v1/market-indicators/prices",
		"symbols", strings.Join(symbols, ","))
	if err != nil {
		return nil, err
	}
	out := map[string]MarketPrice{}
	return out, readPrices(resp, stepIndicators, out)
}

// DayClose is the closing value of one day, or the last one so far for the day under way.
type DayClose struct {
	Day   string
	Close jv.Decimal
}

// IndicatorDays is the last two daily candles of a market indicator, newest first. Day is a date in
// Korea (yyyy-MM-dd).
func (c *TossClient) IndicatorDays(ctx context.Context, appKey, appSecret, symbol string) ([]DayClose, error) {
	resp, err := c.read(ctx, appKey, appSecret, stepIndicatorDays, groupIndicatorChart,
		"/api/v1/market-indicators/"+symbol+"/candles", "interval", "1d", "count", "2")
	if err != nil {
		return nil, err
	}
	result, _ := resp["result"].(map[string]any)
	rows, err := array(result["candles"])
	if err != nil {
		return nil, classify(Toss, stepIndicatorDays, err)
	}
	var out []DayClose
	for _, x := range rows {
		m, _ := x.(map[string]any)
		at, ok := ParseTossInstant(jv.Text(m["timestamp"]))
		if v := jv.ToDecimal(m["closePrice"]); ok && v.Sign() > 0 {
			out = append(out, DayClose{Day: at.In(seoul).Format(time.DateOnly), Close: v})
		}
	}
	return out, nil
}

// UsdKrwAt is the USD→KRW rate Toss had at that time. It is not kept as the current rate.
func (c *TossClient) UsdKrwAt(ctx context.Context, appKey, appSecret string, at time.Time) (jv.Decimal, error) {
	resp, err := c.read(ctx, appKey, appSecret, stepPastRate, groupMarketInfo, "/api/v1/exchange-rate",
		"dateTime", at.UTC().Format(time.RFC3339), "baseCurrency", USD, "quoteCurrency", KRW)
	if err != nil {
		return jv.Zero(), err
	}
	result, _ := resp["result"].(map[string]any)
	rate := jv.ToDecimal(result["rate"])
	if !SaneUsdKrw(rate) {
		return jv.Zero(), apiError(Toss, stepPastRate, FailResponse, "범위 밖")
	}
	return rate, nil
}

// SaneUsdKrw reports a USD→KRW rate within rateMin and rateMax.
func SaneUsdKrw(rate jv.Decimal) bool {
	n := rate.Float64()
	return n >= rateMin && n <= rateMax
}
