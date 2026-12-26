package stock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

/* aliceKey gives a Toss key to alice only. Every key, code and price here is made up. */
type aliceKey struct{}

func (aliceKey) Decrypted(_ context.Context, userID string) ([]broker.Key, []broker.Key, error) {
	if userID != "alice" {
		return nil, nil, nil
	}
	return []broker.Key{{ID: "k1", BrokerCode: broker.Toss, AppKey: "a", AppSecret: "s"}}, nil, nil
}

/* livePrices has the price of a stock for alice, in the currency it trades in. */
type livePrices map[string]string

func (l livePrices) Get(_ context.Context, userID string, want map[string]string) map[string]jv.Decimal {
	out := map[string]jv.Decimal{}
	for code, currency := range want {
		if v, ok := l[code+" "+currency]; ok && userID == "alice" {
			p, _ := jv.Parse(v)
			out[code] = p
		}
	}
	return out
}

type liveWarnings struct {
	kinds []string
	err   error
}

func (w liveWarnings) Warnings(context.Context, string, string, string) ([]string, error) {
	return w.kinds, w.err
}

type liveSessions map[string]string

func (l liveSessions) Session(country string) (string, bool) {
	s, ok := l[country]
	return s, ok
}

func TestDetailAndPriceUseTheUsersTossKey(t *testing.T) {
	srv := fakeMarkets(t)
	defer srv.Close()
	m := masters{"005930": {StockCode: "005930", NameKr: p("삼성전자"), Country: p("KR"), StockType: p("STOCK")}}
	live := Live{Keys: aliceKey{}, Prices: livePrices{"005930 KRW": "77700", "AAPL USD": "210"},
		Warnings: liveWarnings{kinds: []string{"OVERHEATED", "NEW_KIND"}}, Sessions: liveSessions{"US": "PRE"}}
	svc, ctx := NewDetailService(m, srv.URL, srv.URL).WithLive(live), context.Background()

	d, err := svc.DetailOf(ctx, "alice", "005930")
	if err != nil {
		t.Fatal(err)
	}
	/* the price and its change are Toss's; the figures around it stay with their source */
	if d.CurrentPrice.String() != "77700" || d.PriceChange.String() != "3700" || d.PriceChangeRate.String() != "5.000000" ||
		d.PrevClosePrice.String() != "74000" || d.Pbr.String() != "1.45" || d.MarketCap.String() != "450718582525000" || d.WeekHigh52 == nil {
		t.Fatalf("detail = %+v", d)
	}
	raw, _ := json.Marshal(d.Warnings)
	if string(raw) != `[{"code":"OVERHEATED","name":"단기과열종목"},{"code":"NEW_KIND","name":"매수 유의 종목"}]` {
		t.Fatalf("warnings = %s", raw)
	}
	d, err = svc.DetailOf(ctx, "bob", "005930")
	if err != nil || d.CurrentPrice.String() != "75500" || d.Warnings == nil || len(d.Warnings) != 0 {
		t.Fatalf("without a key: price %v warnings %v, %v", d.CurrentPrice, d.Warnings, err)
	}

	q, err := svc.QuoteOf(ctx, "alice", "AAPL")
	if err != nil || q.CurrentPrice.String() != "210" || q.PriceChange.String() != "10.0" || *q.MarketState != "PRE" || q.HighPrice == nil {
		t.Fatalf("price = %+v, %v", q, err)
	}
	q, err = svc.QuoteOf(ctx, "bob", "AAPL")
	if err != nil || q.CurrentPrice.String() != "201.5" || q.PriceChange.String() != "1.5" {
		t.Fatalf("price without a key = %+v, %v", q, err)
	}
	/* what is shared between users (hand-written holdings, the brief) never sees alice's price */
	if q, _ = svc.Quote(ctx, "AAPL"); q.CurrentPrice.String() != "201.5" {
		t.Fatalf("shared quote = %+v", q)
	}

	/* Toss fails: the old source alone, and the detail is still there */
	live.Prices, live.Warnings = livePrices{}, liveWarnings{err: errors.New("down")}
	d, err = svc.WithLive(live).DetailOf(ctx, "alice", "005930")
	raw, _ = json.Marshal(d)
	if err != nil || d.CurrentPrice.String() != "75500" || !strings.HasSuffix(string(raw), `"warnings":[]}`) {
		t.Fatalf("with Toss down: %s, %v", raw, err)
	}
}

/* tossCharts gives the candles in list and keeps what was asked. */
type tossCharts struct {
	list  []broker.Candle
	asked []string
	takes time.Duration
}

func (c *tossCharts) give(ctx context.Context) []broker.Candle {
	select {
	case <-time.After(c.takes):
		return c.list
	case <-ctx.Done():
		return nil
	}
}

func (c *tossCharts) FetchCandles(ctx context.Context, _, _, symbol, interval string, count int, intraday bool, country string) []broker.Candle {
	c.asked = append(c.asked, fmt.Sprint(symbol, " ", interval, " ", count, " ", intraday, " ", country))
	return c.give(ctx)
}

func (c *tossCharts) FetchWeek(ctx context.Context, _, _, symbol, country string) []broker.Candle {
	c.asked = append(c.asked, symbol+" week "+country)
	return c.give(ctx)
}

func TestEveryChartPeriodComesFromTossWithAKey(t *testing.T) {
	srv := fakeMarkets(t)
	defer srv.Close()
	toss := &tossCharts{list: []broker.Candle{{Date: "2026-12-11", Open: 1, High: 2, Low: 1, Close: 2, Volume: 3}}}
	svc, ctx := NewChartService(masters{}, aliceKey{}, toss, srv.URL), context.Background()
	for _, period := range []string{"1D", "1W", "1M", "3M", "1Y"} {
		c, err := svc.Get(ctx, "alice", "AAPL", period)
		if err != nil || len(c.Candles) != 1 || c.Candles[0].Date != "2026-12-11" || c.Currency != "USD" {
			t.Fatalf("%s = %+v, %v", period, c, err)
		}
	}
	want := []string{"AAPL 1m 400 true US", "AAPL week US", "AAPL 1d 25 false US", "AAPL 1d 70 false US", "AAPL 1d 260 false US"}
	if !slices.Equal(toss.asked, want) {
		t.Fatalf("asked %q, want %q", toss.asked, want)
	}

	/* without a key, and when Toss gives nothing, Yahoo answers as before */
	for user, list := range map[string][]broker.Candle{"bob": toss.list, "alice": nil} {
		toss.list = list
		c, err := svc.Get(ctx, user, "AAPL", "1W")
		if err != nil || len(c.Candles) != 2 || c.Candles[0].Date != "2025-12-11 09:30" {
			t.Fatalf("%s: %+v, %v", user, c, err)
		}
	}
}

func TestChartGivesUpOnASlowToss(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		toss := &tossCharts{takes: time.Hour}
		svc := NewChartService(masters{}, aliceKey{}, toss, "")
		key, _ := aliceKey{}.decrypted()
		at := time.Now()
		if c := svc.fromToss(context.Background(), key, "AAPL", "1M", p("US"), p("Apple"), "USD"); c != nil || time.Since(at) != tossChartWait {
			t.Fatalf("gave %v after %s, want nothing after %s", c, time.Since(at), tossChartWait)
		}
	})
}

func (k aliceKey) decrypted() (broker.Key, error) {
	list, _, err := k.Decrypted(context.Background(), "alice")
	return list[0], err
}

func TestKeylessRateComesFromYahooAndIsKept(t *testing.T) {
	var calls atomic.Int32
	var body atomic.Value
	body.Store(`{"chart":{"result":[{"meta":{"currency":"KRW","regularMarketPrice":1401.25}}]}}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v8/finance/chart/KRW=X" || r.Header.Get("User-Agent") == "" {
			t.Errorf("asked %s", r.URL)
		}
		_, _ = w.Write([]byte(body.Load().(string)))
	}))
	defer srv.Close()
	r, ctx := NewKeylessRate(srv.URL), context.Background()
	for range 3 {
		if rate, staleAt, ok := r.UsdKrw(ctx); !ok || rate.String() != "1401.25" || !staleAt.IsZero() {
			t.Fatalf("rate = %s %v %v", rate, staleAt, ok)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("%d calls within a minute", calls.Load())
	}

	/* no new one: the last stands in and says when it came, for ten minutes */
	body.Store(`{"chart":{"result":[]}}`)
	age := func(d time.Duration) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.at, r.asked = time.Now().Add(-d), time.Time{}
	}
	age(5 * time.Minute)
	if rate, staleAt, ok := r.UsdKrw(ctx); !ok || rate.String() != "1401.25" || staleAt.IsZero() {
		t.Fatalf("older rate = %s %v %v", rate, staleAt, ok)
	}
	age(rateLast)
	if _, _, ok := r.UsdKrw(ctx); ok {
		t.Fatal("a rate of ten minutes ago still stands in")
	}
	/* a rate that cannot be one is none */
	for _, bad := range []string{"0", "3", "99999", `"text"`, "null"} {
		body.Store(`{"chart":{"result":[{"meta":{"regularMarketPrice":` + bad + `}}]}}`)
		if _, _, ok := NewKeylessRate(srv.URL).UsdKrw(ctx); ok {
			t.Errorf("%s was taken as a rate", bad)
		}
	}
}
