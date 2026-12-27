package stock

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/market"
)

// Chart is StockChartResponse.
type Chart struct {
	StockCode string   `json:"stockCode"`
	StockName *string  `json:"stockName"`
	Currency  string   `json:"currency"`
	Candles   []Candle `json:"candles"`
}

// Candle is CandleItem. Prices are Java doubles, written as Double.toString would.
type Candle struct {
	Date     string     `json:"date"`
	Open     jv.JDouble `json:"open"`
	High     jv.JDouble `json:"high"`
	Low      jv.JDouble `json:"low"`
	Close    jv.JDouble `json:"close"`
	Volume   int64      `json:"volume"`
	Extended bool       `json:"extended"`
}

// MasterFinder looks a stock up in the master.
type MasterFinder interface {
	Find(ctx context.Context, code string) (*Master, error)
}

// Candles is the Toss candle API.
type Candles interface {
	// FetchWeek is the last five trading days in bars of 15 minutes.
	FetchWeek(ctx context.Context, appKey, appSecret, symbol, country string) []broker.Candle
	FetchCandles(ctx context.Context, appKey, appSecret, symbol, interval string, targetCount int, intraday bool, country string) []broker.Candle
}

// tossChartWait is how long a chart waits for Toss before it is asked at Yahoo.
const tossChartWait = 10 * time.Second

// ChartService is StockChartService: the user's Toss key first, Yahoo Finance otherwise or when
// Toss gave nothing.
type ChartService struct {
	masters MasterFinder
	keys    market.Keys
	toss    Candles
	yahoo   string
}

func NewChartService(masters MasterFinder, keys market.Keys, toss Candles, yahooURL string) *ChartService {
	return &ChartService{masters: masters, keys: keys, toss: toss, yahoo: yahooURL}
}

const mozillaUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36"

// lookup resolves country and name from the master, or from the code when it is unknown. The
// code is looked up as written first, then in the master's form (masterCode). A stock found only
// in the second form has a name that is never blank: the code when the master has none, which the
// callers replace with Yahoo's name.
func lookup(ctx context.Context, masters MasterFinder, code string) (*Master, *string, *string, error) {
	m, err := masters.Find(ctx, code)
	if err == nil && m == nil && masterCode(code) != code {
		m, err = masters.Find(ctx, masterCode(code))
		if err == nil && m != nil {
			name := m.filledName()
			if name == nil {
				name = &code
			}
			return m, m.Country, name, nil
		}
	}
	if err != nil {
		return nil, nil, nil, err
	}
	if m == nil {
		country := CountryOf(code)
		return nil, &country, &code, nil
	}
	return m, m.Country, m.displayName(), nil
}

// periodName is the period as a caller sent it, cut to the ones the chart knows: anything else is
// "other", since the caller can write anything there.
func periodName(period string) string {
	switch period {
	case "1D", "1W", "1M", "3M", "1Y":
		return period
	}
	return "other"
}

func is(p *string, v string) bool { return p != nil && *p == v }

func (s *ChartService) Get(ctx context.Context, userID, code, period string) (Chart, error) {
	_, country, name, err := lookup(ctx, s.masters, code)
	if err != nil {
		return Chart{}, err
	}
	currency := "USD"
	if is(country, "KR") {
		currency = "KRW"
	}
	if key, ok := market.TossKey(ctx, s.keys, userID); ok {
		if c := s.fromToss(ctx, key, code, period, country, name, currency); c != nil {
			return *c, nil
		}
		slog.InfoContext(ctx, "[StockChartService] 토스 캔들 비어있음 → Yahoo 폴백", "country", logsafe.Country(country), "period", periodName(period))
	}
	return s.fromYahoo(ctx, code, period, country, name, currency)
}

func (s *ChartService) fromToss(ctx context.Context, key broker.Key, code, period string, country, name *string, currency string) *Chart {
	intraday := period == "1D"
	interval := "1d"
	if intraday {
		interval = "1m"
	}
	count := map[string]int{"1D": 400, "1M": 25, "3M": 70, "1Y": 260}[period]
	if count == 0 {
		count = 25
	}
	ctry := ""
	if country != nil {
		ctry = *country
	}
	tctx, cancel := context.WithTimeout(ctx, tossChartWait)
	defer cancel()
	var got []broker.Candle
	if period == "1W" {
		got = s.toss.FetchWeek(tctx, key.AppKey, key.AppSecret, code, ctry)
	} else {
		got = s.toss.FetchCandles(tctx, key.AppKey, key.AppSecret, code, interval, count, intraday, ctry)
	}
	if len(got) == 0 {
		return nil
	}
	slog.InfoContext(ctx, "[StockChartService] 토스 공식 캔들 사용", "country", logsafe.Country(country), "period", periodName(period), "count", len(got))
	candles := make([]Candle, 0, len(got))
	for _, c := range got {
		candles = append(candles, Candle{Date: c.Date, Open: jv.JDouble(c.Open), High: jv.JDouble(c.High), Low: jv.JDouble(c.Low),
			Close: jv.JDouble(c.Close), Volume: c.Volume, Extended: c.Extended})
	}
	return &Chart{StockCode: code, StockName: name, Currency: currency, Candles: candles}
}

// errNoQuote is the NullPointerException Java hit when a Yahoo result had no indicators.quote[0].
var errNoQuote = errors.New("[StockChartService] Yahoo result has no quote")

func (s *ChartService) fromYahoo(ctx context.Context, code, period string, country, name *string, currency string) (Chart, error) {
	interval, rng, intraday := "1d", "1mo", false
	switch period {
	case "1D":
		interval, rng, intraday = "1m", "1d", true
	case "1W":
		interval, rng, intraday = "15m", "5d", true
	case "3M":
		rng = "3mo"
	case "1Y":
		rng = "1y"
	}
	slog.InfoContext(ctx, "[StockChartService] 차트 조회", "period", periodName(period), "country", logsafe.Country(country))
	symbol := code
	var result jv.Node
	if is(country, "KR") {
		symbol = code + ".KS"
		result = s.yahooChart(ctx, symbol, interval, rng, intraday)
		if result.Missing() {
			symbol = code + ".KQ"
			result = s.yahooChart(ctx, symbol, interval, rng, intraday)
		}
	} else {
		result = s.yahooChart(ctx, symbol, interval, rng, intraday)
	}
	if result.Missing() {
		slog.WarnContext(ctx, "[StockChartService] Yahoo Finance 차트 조회 실패", "source", "yahoo", "country", logsafe.Country(country))
		return Chart{StockCode: code, StockName: name, Currency: currency, Candles: []Candle{}}, nil
	}
	meta := result.Path("meta")
	if name == nil || *name == code {
		yName := meta.Path("longName").AsTextOr(nil)
		if yName == nil {
			yName = meta.Path("shortName").AsTextOr(nil)
		}
		if yName != nil {
			name = yName
		}
	}
	currency = meta.Path("currency").AsTextDefault(currency)
	zone := ResolveZone(meta.Path("exchangeTimezoneName").AsTextOr(nil))
	layout := time.DateOnly
	if intraday {
		layout = "2006-01-02 15:04"
	}
	open, closeAt := 9*60*60, 15*60*60+30*60
	if !is(country, "KR") {
		open, closeAt = 9*60*60+30*60, 16*60*60
	}
	var stamps []int64
	for _, n := range result.Path("timestamp").Elements() {
		stamps = append(stamps, n.AsLong(0))
	}
	quote := result.Path("indicators").Path("quote").Index(0)
	if quote.Missing() || quote.IsNull() {
		return Chart{}, errNoQuote
	}
	opens, highs, lows, closes, vols := quote.Path("open"), quote.Path("high"), quote.Path("low"), quote.Path("close"), quote.Path("volume")
	candles := []Candle{}
	for i, sec := range stamps {
		c := closes.Index(i)
		if c.NullOrMissing() {
			continue
		}
		ts := time.Unix(sec, 0).In(zone)
		extended := false
		if intraday {
			secs := ts.Hour()*3600 + ts.Minute()*60 + ts.Second()
			extended = secs < open || secs >= closeAt
		}
		candles = append(candles, Candle{Date: ts.Format(layout), Open: safeDouble(opens.Index(i)), High: safeDouble(highs.Index(i)),
			Low: safeDouble(lows.Index(i)), Close: safeDouble(c), Volume: safeLong(vols.Index(i)), Extended: extended})
	}
	return Chart{StockCode: code, StockName: name, Currency: currency, Candles: candles}, nil
}

// yahooChart returns chart.result[0], or a missing node when the call or the answer failed.
func (s *ChartService) yahooChart(ctx context.Context, symbol, interval, rng string, prePost bool) jv.Node {
	url := s.yahoo + jv.PathTemplate("/v8/finance/chart/"+yahooSymbol(symbol)) + "?interval=" + interval + "&range=" + rng
	if prePost {
		url += "&includePrePost=true"
	}
	result, err := yahooResult(ctx, url)
	if err != nil {
		slog.DebugContext(ctx, "[StockChartService] Yahoo Finance 호출 실패", "source", "yahoo", "error", logsafe.Error(err))
	}
	return result
}

func yahooResult(ctx context.Context, url string) (jv.Node, error) {
	raw, err := httpx.Call(ctx, "GET", url, nil, "User-Agent", mozillaUA)
	if err != nil {
		return jv.Node{}, err
	}
	root, err := jv.Tree(raw)
	if err != nil {
		return jv.Node{}, err
	}
	result := root.Path("chart").Path("result")
	if result.IsArray() && result.Len() > 0 {
		return result.Index(0), nil
	}
	return jv.Node{}, nil
}

var seoul = mustZone("Asia/Seoul")

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// ResolveZone is the exchange time zone Yahoo names, Asia/Seoul when it is missing or unknown.
func ResolveZone(tz *string) *time.Location {
	if jv.BlankOrNil(tz) || *tz == "Local" {
		return seoul
	}
	loc, err := time.LoadLocation(*tz)
	if err != nil {
		slog.Debug("[StockChartService] 거래소 타임존 해석 실패, 기본 시간대 사용", "tz", *tz)
		return seoul
	}
	return loc
}

func safeDouble(n jv.Node) jv.JDouble {
	if n.NullOrMissing() {
		return 0
	}
	return jv.JDouble(n.AsDouble(0))
}

func safeLong(n jv.Node) int64 {
	if n.NullOrMissing() {
		return 0
	}
	return n.AsLong(0)
}
