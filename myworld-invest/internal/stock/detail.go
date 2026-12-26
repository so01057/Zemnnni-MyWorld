package stock

import (
	"context"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// Detail is StockDetailResponse. Fundamentals (EPS, BPS, shares) are KR only. DividendPerShare is
// the yearly dividend of one share before tax (see dividend.go) and DividendYield its share of
// the current price in percent.
type Detail struct {
	StockCode         string      `json:"stockCode"`
	StockName         *string     `json:"stockName"`
	Market            *string     `json:"market"`
	Country           string      `json:"country"`
	StockType         string      `json:"stockType"`
	Currency          string      `json:"currency"`
	CurrentPrice      *jv.Decimal `json:"currentPrice"`
	PrevClosePrice    *jv.Decimal `json:"prevClosePrice"`
	PriceChange       *jv.Decimal `json:"priceChange"`
	PriceChangeRate   *jv.Decimal `json:"priceChangeRate"`
	OpenPrice         *jv.Decimal `json:"openPrice"`
	HighPrice         *jv.Decimal `json:"highPrice"`
	LowPrice          *jv.Decimal `json:"lowPrice"`
	WeekHigh52        *jv.Decimal `json:"weekHigh52"`
	WeekLow52         *jv.Decimal `json:"weekLow52"`
	Volume            *int64      `json:"volume"`
	TradingAmount     *jv.Decimal `json:"tradingAmount"`
	Eps               *jv.Decimal `json:"eps"`
	Bps               *jv.Decimal `json:"bps"`
	Per               *jv.Decimal `json:"per"`
	Pbr               *jv.Decimal `json:"pbr"`
	DividendPerShare  *jv.Decimal `json:"dividendPerShare"`
	DividendYield     *jv.Decimal `json:"dividendYield"`
	SharesOutstanding *int64      `json:"sharesOutstanding"`
	MarketCap         *jv.Decimal `json:"marketCap"`
}

// Quote is StockQuote, the light price polled every few seconds by the live chart.
type Quote struct {
	StockCode       string      `json:"stockCode"`
	Currency        string      `json:"currency"`
	CurrentPrice    *jv.Decimal `json:"currentPrice"`
	PrevClosePrice  *jv.Decimal `json:"prevClosePrice"`
	PriceChange     *jv.Decimal `json:"priceChange"`
	PriceChangeRate *jv.Decimal `json:"priceChangeRate"`
	HighPrice       *jv.Decimal `json:"highPrice"`
	LowPrice        *jv.Decimal `json:"lowPrice"`
	MarketState     *string     `json:"marketState"`
	AsOf            int64       `json:"asOf"`
}

// TypeWriter writes back a stock type Naver confirmed.
type TypeWriter interface {
	MasterFinder
	SetStockType(ctx context.Context, code, stockType string) error
}

// DetailService is StockDetailService: KR from Naver's realtime API (52-week range from
// Yahoo), US from Yahoo's chart meta.
type DetailService struct {
	masters TypeWriter
	naver   string
	yahoo   string
	now     func() time.Time
	// dividends is where the dividend of an overseas stock comes from.
	dividends *DividendCache
	// naverLog keeps a failing Naver from writing a line per stock and round.
	naverLog failLog
}

func NewDetailService(masters TypeWriter, naverURL, yahooURL string) *DetailService {
	s := &DetailService{masters: masters, naver: naverURL, yahoo: yahooURL, now: time.Now}
	s.dividends = NewDividendCache(s)
	return s
}

// Dividends is the cache Detail reads the dividend of overseas stocks from. The dashboard uses
// the same one, so what either looked up serves both.
func (s *DetailService) Dividends() *DividendCache { return s.dividends }

var hundred = jv.FromInt(100)

// change is current − prevClose and its percentage (6 decimals before ×100), nil when unknown.
func change(current, prev *jv.Decimal) (*jv.Decimal, *jv.Decimal) {
	if current == nil || prev == nil {
		return nil, nil
	}
	c := current.Sub(*prev)
	if prev.IsZero() {
		return &c, nil
	}
	r := c.MustDiv(*prev, 6).Mul(hundred)
	return &c, &r
}

func (s *DetailService) Quote(ctx context.Context, code string) (Quote, error) {
	_, country, _, err := lookup(ctx, s.masters, code)
	if err != nil {
		return Quote{}, err
	}
	q := Quote{StockCode: code}
	if is(country, "KR") {
		n := s.fetchNaver(ctx, code)
		q.CurrentPrice, q.PrevClosePrice, q.HighPrice, q.LowPrice = bd(n, "nv"), bd(n, "sv"), bd(n, "hv"), bd(n, "lv")
		q.Currency = "KRW"
		st := KrMarketState(s.now())
		q.MarketState = &st
	} else {
		y := s.yahooMeta(ctx, code)
		q.CurrentPrice, q.PrevClosePrice = bdYahoo(y, "regularMarketPrice"), bdYahoo(y, "chartPreviousClose")
		q.HighPrice, q.LowPrice = bdYahoo(y, "regularMarketDayHigh"), bdYahoo(y, "regularMarketDayLow")
		q.Currency = "USD"
		if !y.Missing() {
			q.Currency = y.Path("currency").AsTextDefault("USD")
			q.MarketState = y.Path("marketState").AsTextOr(nil)
		}
	}
	q.PriceChange, q.PriceChangeRate = change(q.CurrentPrice, q.PrevClosePrice)
	q.AsOf = time.Now().UnixMilli()
	return q, nil
}

// KrMarketState guesses the KRX session from KST: weekdays 09:00–15:30 are REGULAR.
func KrMarketState(now time.Time) string {
	t := now.In(seoul)
	if wd := t.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return "CLOSED"
	}
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, seoul)
	since := t.Sub(day)
	switch {
	case since < 9*time.Hour:
		return "PRE"
	case since > 15*time.Hour+30*time.Minute:
		return "POST"
	}
	return "REGULAR"
}

func (s *DetailService) Detail(ctx context.Context, code string) (Detail, error) {
	m, country, name, err := lookup(ctx, s.masters, code)
	if err != nil {
		return Detail{}, err
	}
	var market *string
	stockType := "STOCK"
	if m != nil {
		market = m.Market
		if m.StockType != nil {
			stockType = *m.StockType
		}
	}
	if !is(country, "KR") {
		return s.overseas(ctx, code, name, market, country, stockType, m != nil), nil
	}
	d := s.domestic(ctx, code, name, market, stockType)
	if m != nil && !is(m.StockType, d.StockType) {
		if err := s.masters.SetStockType(ctx, code, d.StockType); err != nil {
			return Detail{}, err
		}
	}
	return d, nil
}

func (s *DetailService) domestic(ctx context.Context, code string, name, market *string, stockType string) Detail {
	n := s.fetchNaver(ctx, code)
	current, prev := bd(n, "nv"), bd(n, "sv")
	eps, bps, div := bd(n, "eps"), bd(n, "bps"), bd(n, "dv")
	volume, shares := lng(n, "aq"), lng(n, "countOfListedStock")
	if !n.Missing() && n.HasNonNull("nav") {
		stockType = "ETF"
	}
	d := Detail{StockCode: code, Country: "KR", StockType: stockType, Currency: "KRW", CurrentPrice: current, PrevClosePrice: prev,
		OpenPrice: bd(n, "ov"), HighPrice: bd(n, "hv"), LowPrice: bd(n, "lv"), TradingAmount: bdd(n, "aa"),
		Eps: eps, Bps: bps, Per: ratio(current, eps), Pbr: ratio(current, bps), DividendPerShare: div}
	d.PriceChange, d.PriceChangeRate = change(current, prev)
	d.DividendYield = yieldOf(div, current)
	if current != nil && shares > 0 {
		c := current.Mul(jv.FromInt(shares))
		d.MarketCap = &c
	}
	if volume > 0 {
		d.Volume = &volume
	}
	if shares > 0 {
		d.SharesOutstanding = &shares
	}
	suffix := ".KS"
	if is(market, "KOSDAQ") {
		suffix = ".KQ"
	}
	y := s.yahooMeta(ctx, code+suffix)
	d.WeekHigh52, d.WeekLow52 = bdYahoo(y, "fiftyTwoWeekHigh"), bdYahoo(y, "fiftyTwoWeekLow")
	if name == nil || *name == code {
		if !y.Missing() {
			if yName := y.Path("longName").AsTextOr(nil); yName != nil {
				name = yName
			}
		}
	}
	d.StockName = name
	d.Market = market
	if market == nil && !y.Missing() {
		switch ex := y.Path("fullExchangeName").AsTextOr(nil); {
		case is(ex, "KSC") || is(ex, "KSE"):
			d.Market = str("KOSPI")
		case is(ex, "KOE"):
			d.Market = str("KOSDAQ")
		}
	}
	return d
}

// overseas has no dividend for a code the stock master does not have (listed false): the user can
// write any code here, so it is not looked up.
func (s *DetailService) overseas(ctx context.Context, code string, name, market, country *string, stockType string, listed bool) Detail {
	started := time.Now()
	if listed {
		/* starts the lookup beside the price, Await below takes what is left of its time */
		s.dividends.PerShare([]string{code})
	}
	y := s.yahooMeta(ctx, code)
	current, prev := bdYahoo(y, "regularMarketPrice"), bdYahoo(y, "chartPreviousClose")
	d := Detail{StockCode: code, Country: "US", StockType: stockType, Currency: "USD", CurrentPrice: current, PrevClosePrice: prev,
		OpenPrice: bdYahoo(y, "regularMarketOpen"), HighPrice: bdYahoo(y, "regularMarketDayHigh"),
		LowPrice: bdYahoo(y, "regularMarketDayLow"), WeekHigh52: bdYahoo(y, "fiftyTwoWeekHigh"), WeekLow52: bdYahoo(y, "fiftyTwoWeekLow")}
	if country != nil {
		d.Country = *country
	}
	d.PriceChange, d.PriceChangeRate = change(current, prev)
	if !y.Missing() {
		if v := y.Path("regularMarketVolume").AsLong(0); v > 0 {
			d.Volume = &v
		}
		if name == nil || *name == code {
			if yName := y.Path("longName").AsTextOr(nil); yName != nil {
				name = yName
			}
		}
		if market == nil {
			market = y.Path("fullExchangeName").AsTextOr(nil)
		}
		d.Currency = y.Path("currency").AsTextDefault("USD")
	}
	d.StockName, d.Market = name, market
	if listed {
		d.DividendPerShare = s.dividends.Await(ctx, code, dividendWait-time.Since(started))
		d.DividendYield = yieldOf(d.DividendPerShare, current)
	}
	return d
}

// fetchNaver returns result.areas[0].datas[0] of the realtime API, or a missing node.
func (s *DetailService) fetchNaver(ctx context.Context, code string) jv.Node {
	n, err := func() (jv.Node, error) {
		raw, err := httpx.Call(ctx, "GET", s.naver+"/api/realtime?query="+jv.QueryParam("SERVICE_ITEM:"+code), nil, "User-Agent", mozillaUA)
		if err != nil {
			return jv.Node{}, err
		}
		root, err := jv.Tree(raw)
		if err != nil {
			return jv.Node{}, err
		}
		areas := root.Path("result").Path("areas")
		first := areas.Index(0)
		if first.Missing() {
			return jv.Node{}, errNoArea
		}
		datas := first.Path("datas")
		if datas.IsArray() && datas.Len() > 0 {
			return datas.Index(0), nil
		}
		return jv.Node{}, nil
	}()
	if err != nil {
		s.logNaverFailure(ctx, code, err)
	}
	return n
}

// logNaverFailure writes the failure line with the kind and the HTTP status only, never what
// Naver answered (a StatusError's text carries the body). The same kind is logged once a minute,
// with the count of the lines held back since as "repeated".
func (s *DetailService) logNaverFailure(ctx context.Context, code string, err error) {
	kind, status := failKind(err)
	log, repeated := s.naverLog.pass(kind)
	if !log {
		return
	}
	attrs := []any{"stockCode", code, "kind", kind}
	if status != 0 {
		attrs = append(attrs, "status", status)
	}
	if repeated > 0 {
		attrs = append(attrs, "repeated", repeated)
	}
	slog.WarnContext(ctx, "[StockDetailService] Naver API 호출 실패", attrs...)
}

type noArea struct{}

func (noArea) Error() string { return "result.areas[0] is missing" }

var errNoArea = noArea{}

// yahooMeta is chart.result[0].meta; a .KS symbol that fails is retried as .KQ.
func (s *DetailService) yahooMeta(ctx context.Context, symbol string) jv.Node {
	meta := s.yahooMetaOnce(ctx, symbol)
	if meta.Missing() && strings.HasSuffix(symbol, ".KS") {
		meta = s.yahooMetaOnce(ctx, strings.ReplaceAll(symbol, ".KS", ".KQ"))
	}
	return meta
}

func (s *DetailService) yahooMetaOnce(ctx context.Context, symbol string) jv.Node {
	result, err := yahooResult(ctx, s.yahoo+jv.PathTemplate("/v8/finance/chart/"+symbol)+"?interval=1d&range=5d")
	if err != nil {
		kind, _ := failKind(err)
		slog.DebugContext(ctx, "[StockDetailService] Yahoo Finance 호출 실패", "symbol", symbol, "kind", kind)
		return jv.Node{}
	}
	if result.Missing() {
		return result
	}
	meta := result.Path("meta")
	if meta.Missing() {
		/* path() on a present result gives a MissingNode, which Java treated as a non-null meta */
		return emptyObject
	}
	return meta
}

var emptyObject, _ = jv.Tree([]byte(`{}`))

// bd is new BigDecimal(node.get(field).asText()), nil when absent, null or not a number.
func bd(n jv.Node, field string) *jv.Decimal {
	v := n.Path(field)
	if v.NullOrMissing() {
		return nil
	}
	d, err := jv.Parse(v.AsText())
	if err != nil {
		return nil
	}
	return &d
}

// bdd is BigDecimal.valueOf(asDouble) rounded to a whole number.
func bdd(n jv.Node, field string) *jv.Decimal {
	v := n.Path(field)
	if v.NullOrMissing() {
		return nil
	}
	f := v.AsDouble(math.NaN())
	if math.IsNaN(f) {
		return nil
	}
	d, err := jv.FromDouble(f)
	if err != nil {
		return nil
	}
	r := d.SetScale(0)
	return &r
}

func lng(n jv.Node, field string) int64 {
	v := n.Path(field)
	if v.NullOrMissing() {
		return 0
	}
	return v.AsLong(0)
}

// bdYahoo is BigDecimal.valueOf(double) of a numeric field.
func bdYahoo(n jv.Node, field string) *jv.Decimal {
	v := n.Path(field)
	if !v.IsNumber() {
		return nil
	}
	d, err := jv.FromDouble(v.AsDouble(0))
	if err != nil {
		return nil
	}
	return &d
}

func ratio(price, divisor *jv.Decimal) *jv.Decimal {
	if price == nil || divisor == nil || divisor.IsZero() {
		return nil
	}
	r := price.MustDiv(*divisor, 2)
	return &r
}

func str(s string) *string { return &s }
