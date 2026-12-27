package broker_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

/*
marketToss answers the market data calls with answer, on the test's clock. Every code, price and
rate is made up. Each call is kept as "path?query".
*/
type marketToss struct {
	answer func(path string, q url.Values) (status int, body string)

	mu    sync.Mutex
	calls []string
}

func (m *marketToss) client() *broker.TossClient {
	paths := &broker.Paths{}
	paths.Load(broker.DefaultConfigs)
	c := broker.NewTossClient("http://toss.test", paths)
	c.SetSend(func(ctx context.Context, _, raw string, _ []byte, _ ...string) (map[string]any, error) {
		u, err := url.Parse(raw)
		if err != nil {
			return nil, err
		}
		status, body := 200, `{"access_token":"T1","expires_in":3600}`
		if u.Path != "/oauth2/token" {
			m.mu.Lock()
			m.calls = append(m.calls, u.Path+"?"+u.RawQuery)
			m.mu.Unlock()
			status, body = m.answer(u.Path, u.Query())
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if status != 200 {
			return nil, &httpx.StatusError{Status: status, Body: body}
		}
		dec := json.NewDecoder(strings.NewReader(body))
		dec.UseNumber()
		var out map[string]any
		return out, dec.Decode(&out)
	})
	return c
}

func (m *marketToss) seen() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.calls)
}

/* pricesOf answers /api/v1/prices for every symbol but unknown ones, which fail the whole call. */
func pricesOf(q url.Values, unknown ...string) (int, string) {
	var rows []string
	for _, s := range strings.Split(q.Get("symbols"), ",") {
		if slices.Contains(unknown, s) {
			return 404, `{"error":{"code":"stock-not-found"}}`
		}
		rows = append(rows, fmt.Sprintf(`{"symbol":"%s","timestamp":"2026-12-11T10:00:00.000+09:00","lastPrice":"1500","currency":"KRW"}`, s))
	}
	return 200, `{"result":[` + strings.Join(rows, ",") + `]}`
}

func TestTossPricesGoInBatchesAndAnUnknownStockFailsOnlyItself(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		m := &marketToss{}
		m.answer = func(_ string, q url.Values) (int, string) { return pricesOf(q, "GONE1") }
		c := m.client()
		ctx := context.Background()

		got, unpriced, err := c.Prices(ctx, testAppKey, testAppSecret, []string{"000001", "000002", "000001", "no such", "", "a/b", ".."})
		if err != nil || !slices.Equal(unpriced, []string{"no such", "", "a/b", ".."}) || len(got) != 2 || got["000001"].Price.String() != "1500" || got["000001"].Currency != "KRW" ||
			!got["000002"].At.Equal(time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)) {
			t.Fatalf("prices = %+v, %v", got, err)
		}
		if calls := m.seen(); len(calls) != 1 || calls[0] != "/api/v1/prices?symbols=000001,000002" {
			t.Fatalf("calls = %v, want one for both stocks", calls)
		}

		var many []string
		for i := range 450 {
			many = append(many, fmt.Sprintf("%06d", i))
		}
		if got, _, err = c.Prices(ctx, testAppKey, testAppSecret, many); err != nil || len(got) != 450 {
			t.Fatalf("%d prices, %v", len(got), err)
		}
		if calls := m.seen(); len(calls) != 4 {
			t.Fatalf("%d calls for 450 stocks, want 3", len(calls)-1)
		}

		got, unpriced, err = c.Prices(ctx, testAppKey, testAppSecret, []string{"000001", "GONE1", "000002", "000003"})
		if _, there := got["GONE1"]; err != nil || len(got) != 3 || there || !slices.Equal(unpriced, []string{"GONE1"}) {
			t.Fatalf("with an unknown stock: %+v, unpriced %v, %v", got, unpriced, err)
		}
	})
}

func TestTossPricesGiveWhatCameBeforeAFailure(t *testing.T) {
	buf := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		m := &marketToss{}
		m.answer = func(_ string, q url.Values) (int, string) {
			if strings.HasPrefix(q.Get("symbols"), "000200") {
				return 500, `{"error":{"message":"server text"}}`
			}
			return pricesOf(q)
		}
		var many []string
		for i := range 250 {
			many = append(many, fmt.Sprintf("%06d", i))
		}
		got, unpriced, err := m.client().Prices(context.Background(), testAppKey, testAppSecret, many)
		if err == nil || len(got) != 200 || len(unpriced) != 0 {
			t.Fatalf("%d prices, unpriced %v, %v; want the first batch and the error", len(got), unpriced, err)
		}
	})
	if strings.Contains(buf.String(), "server text") || strings.Contains(buf.String(), testAppKey) {
		t.Fatalf("the log has more than kind and detail: %s", buf)
	}
}

func TestTossWarnings(t *testing.T) {
	captureLog(t)
	m := &marketToss{}
	m.answer = func(path string, _ url.Values) (int, string) {
		switch path {
		case "/api/v1/stocks/000001/warnings":
			return 200, `{"result":[{"warningType":"OVERHEATED"},{"warningType":"VI_STATIC"},{"warningType":"OVERHEATED"},{"warningType":"NEW_KIND"}]}`
		case "/api/v1/stocks/000002/warnings":
			return 200, `{"result":[]}`
		case "/api/v1/stocks/000003/warnings":
			return 404, `{}`
		}
		return 500, `{}`
	}
	c, ctx := m.client(), context.Background()
	got, err := c.Warnings(ctx, testAppKey, testAppSecret, "000001")
	if err != nil || !slices.Equal(got, []string{"OVERHEATED", "VI_STATIC", "NEW_KIND"}) {
		t.Fatalf("warnings = %v, %v", got, err)
	}
	for _, code := range []string{"000002", "000003", "../accounts"} {
		if got, err := c.Warnings(ctx, testAppKey, testAppSecret, code); err != nil || len(got) != 0 {
			t.Errorf("%s: %v, %v", code, got, err)
		}
	}
	if _, err := c.Warnings(ctx, testAppKey, testAppSecret, "000004"); err == nil {
		t.Error("a failure is not an empty list")
	}
	if n := len(m.seen()); n != 4 {
		t.Errorf("%d calls, want 4: a code that is no symbol is not put in a path", n)
	}
}

func TestTossMarketSessions(t *testing.T) {
	captureLog(t)
	m := &marketToss{}
	m.answer = func(path string, _ url.Values) (int, string) {
		switch path {
		case "/api/v1/market-calendar/KR":
			/* today is a day off */
			return 200, `{"result":{"today":{"date":"2026-12-25","integrated":null},
				"previousBusinessDay":{"date":"2026-12-24","integrated":{
					"preMarket":{"startTime":"2026-12-24T08:00:00.000+09:00","endTime":"2026-12-24T08:50:00.000+09:00"},
					"regularMarket":{"startTime":"2026-12-24T09:00:00.000+09:00","endTime":"2026-12-24T15:30:00.000+09:00"},
					"afterMarket":null}},
				"nextBusinessDay":{"date":"2026-12-28","integrated":{
					"regularMarket":{"startTime":"2026-12-28T09:00:00.000+09:00","endTime":"2026-12-28T15:30:00.000+09:00"}}}}}`
		case "/api/v1/market-calendar/US":
			return 200, `{"result":{"today":{"date":"2026-12-24","dayMarket":{"startTime":"2026-12-24T10:00:00.000+09:00","endTime":"2026-12-24T17:50:00.000+09:00"},
				"regularMarket":{"startTime":"2026-12-24T23:30:00.000+09:00","endTime":"2026-12-25T03:00:00.000+09:00"},
				"afterMarket":{"startTime":"2026-12-25T03:00:00.000+09:00","endTime":"2026-12-25T07:00:00.000+09:00"}}}}`
		}
		return 500, `{}`
	}
	c, ctx := m.client(), context.Background()
	kr, err := c.MarketSessions(ctx, testAppKey, testAppSecret, "KR")
	if err != nil || len(kr) != 3 || kr[0].Name != broker.SessionPre || kr[1].Name != broker.SessionRegular || kr[2].Name != broker.SessionRegular {
		t.Fatalf("KR = %+v, %v", kr, err)
	}
	if !kr[2].Start.Equal(time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("KR next = %+v", kr[2])
	}
	us, err := c.MarketSessions(ctx, testAppKey, testAppSecret, "US")
	if err != nil || len(us) != 3 || us[0].Name != broker.SessionPre || us[1].Name != broker.SessionRegular || us[2].Name != broker.SessionPost {
		t.Fatalf("US = %+v, %v", us, err)
	}
	m.answer = func(string, url.Values) (int, string) { return 200, `{"result":{}}` }
	if _, err := c.MarketSessions(ctx, testAppKey, testAppSecret, "KR"); err == nil {
		t.Fatal("an answer without any session is not a calendar")
	}
}

func TestTossIndicatorsAndPastRate(t *testing.T) {
	captureLog(t)
	m := &marketToss{}
	m.answer = func(path string, q url.Values) (int, string) {
		switch path {
		case "/api/v1/market-indicators/prices":
			return 200, `{"result":[{"symbol":"KOSPI","timestamp":"2026-12-11T10:00:00.000+09:00","lastPrice":"2500.5"},{"symbol":"KOSDAQ","lastPrice":"0"}]}`
		case "/api/v1/market-indicators/KOSPI/candles":
			return 200, `{"result":{"candles":[{"timestamp":"2026-12-11T00:00:00.000+09:00","closePrice":"2500.5"},
				{"timestamp":"2026-12-10T00:00:00.000+09:00","closePrice":"2490"}],"nextBefore":null}}`
		case "/api/v1/exchange-rate":
			if q.Get("dateTime") == "2026-12-10T15:00:00Z" {
				return 200, `{"result":{"rate":"1390.5"}}`
			}
			return 200, `{"result":{"rate":"3"}}`
		}
		return 500, `{}`
	}
	c, ctx := m.client(), context.Background()
	got, err := c.IndicatorPrices(ctx, testAppKey, testAppSecret, []string{"KOSPI", "KOSDAQ"})
	if err != nil || len(got) != 1 || got["KOSPI"].Price.String() != "2500.5" {
		t.Fatalf("prices = %+v, %v; want no value for a zero", got, err)
	}
	days, err := c.IndicatorDays(ctx, testAppKey, testAppSecret, "KOSPI")
	if err != nil || len(days) != 2 || days[1].Day != "2026-12-10" || days[1].Close.String() != "2490" {
		t.Fatalf("days = %+v, %v", days, err)
	}
	midnight := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	if rate, err := c.UsdKrwAt(ctx, testAppKey, testAppSecret, midnight); err != nil || rate.String() != "1390.5" {
		t.Fatalf("rate = %s, %v", rate, err)
	}
	if _, err := c.UsdKrwAt(ctx, testAppKey, testAppSecret, midnight.Add(time.Hour)); err == nil {
		t.Fatal("a rate out of range was taken")
	}
	if _, has := c.LastUsdKrw(); has {
		t.Fatal("a past rate was kept as the current one")
	}
}

/*
weekToss has five trading days of minute candles for a Korean stock, 390 regular minutes and the
closing auction, and an hour before the opening that the chart leaves out. A page is 200 bars and
begins with the bar "before" names, as Toss does.
*/
func weekToss(t *testing.T, fail string) *marketToss {
	kst := time.FixedZone("KST", 9*3600)
	days := []string{"2026-12-11", "2026-12-10", "2026-12-09", "2026-12-08", "2026-12-07"}
	return &marketToss{answer: func(path string, q url.Values) (int, string) {
		if path != "/api/v1/candles" {
			return 500, `{}`
		}
		if q.Get("interval") == "1d" {
			var rows []string
			for _, d := range days {
				rows = append(rows, fmt.Sprintf(`{"timestamp":"%sT00:00:00.000+09:00","openPrice":"1","highPrice":"1","lowPrice":"1","closePrice":"1","volume":"1"}`, d))
			}
			return 200, `{"result":{"candles":[` + strings.Join(rows, ",") + `],"nextBefore":"2026-12-04T00:00:00.000+09:00"}}`
		}
		before, err := time.Parse(time.RFC3339, q.Get("before"))
		if err != nil {
			t.Errorf("before = %q", q.Get("before"))
			return 400, `{}`
		}
		before = before.In(kst)
		if before.Format(time.DateOnly) == fail {
			return 500, `{}`
		}
		var rows []string
		at := before
		for ; len(rows) < 200; at = at.Add(-time.Minute) {
			minute := at.Hour()*60 + at.Minute()
			if minute <= 8*60 {
				at = time.Date(at.Year(), at.Month(), at.Day()-1, 15, 31, 0, 0, kst).Add(time.Minute)
				continue
			}
			if minute > 15*60+31 {
				continue
			}
			rows = append(rows, fmt.Sprintf(`{"timestamp":"%s","openPrice":"%d","highPrice":"%d","lowPrice":"%d","closePrice":"%d","volume":"1"}`,
				at.Format("2006-01-02T15:04:05.000-07:00"), minute, minute+1, minute-1, minute))
		}
		return 200, `{"result":{"candles":[` + strings.Join(rows, ",") + `],"nextBefore":"` + at.Add(time.Minute).Format("2006-01-02T15:04:05.000-07:00") + `"}}`
	}}
}

func TestTossWeekIsFifteenMinuteBarsOfFiveDays(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		got := weekToss(t, "").client().FetchWeek(context.Background(), testAppKey, testAppSecret, "000001", "KR")
		if len(got) != 5*26 {
			t.Fatalf("%d bars, want 26 for each of five days", len(got))
		}
		first, second, last := got[0], got[1], got[len(got)-1]
		/* a minute bar is stamped with its end: 09:01 to 09:15 are the first quarter of an hour */
		if first.Date != "2026-12-07 09:00" || first.Open != 541 || first.Close != 555 || first.High != 556 || first.Low != 540 || first.Volume != 15 {
			t.Errorf("first = %+v", first)
		}
		if second.Date != "2026-12-07 09:15" || second.Open != 556 {
			t.Errorf("second = %+v", second)
		}
		/* with the closing auction in it */
		if last.Date != "2026-12-11 15:15" || last.Close != 931 || last.Volume != 16 {
			t.Errorf("last = %+v", last)
		}
		for i := 1; i < len(got); i++ {
			if got[i].Date <= got[i-1].Date || got[i].Extended {
				t.Fatalf("bar %d = %+v after %s", i, got[i], got[i-1].Date)
			}
		}
	})
}

func TestTossWeekWithAMissingDayGivesNothing(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		if got := weekToss(t, "2026-12-09").client().FetchWeek(context.Background(), testAppKey, testAppSecret, "000001", "KR"); len(got) != 0 {
			t.Fatalf("%d bars without the third day", len(got))
		}
	})
}

/* A page can begin with the bar the page before ended with. It is in the chart once. */
func TestTossCandlePagesDoNotRepeatABar(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
		m := &marketToss{answer: func(_ string, q url.Values) (int, string) {
			from := day
			if b := q.Get("before"); b != "" {
				from, _ = time.Parse(time.DateOnly, b[:10])
			}
			var count int
			_, _ = fmt.Sscan(q.Get("count"), &count)
			var rows []string
			for i := range count {
				rows = append(rows, fmt.Sprintf(`{"timestamp":"%sT00:00:00.000+09:00","closePrice":"%d"}`, from.AddDate(0, 0, -i).Format(time.DateOnly), i+1))
			}
			return 200, `{"result":{"candles":[` + strings.Join(rows, ",") + `],"nextBefore":"` + from.AddDate(0, 0, 1-count).Format(time.DateOnly) + `T00:00:00.000+09:00"}}`
		}}
		got := m.client().FetchCandles(context.Background(), testAppKey, testAppSecret, "000001", "1d", 260, false, "KR")
		if len(got) != 260 || got[259].Date != "2026-12-11" || got[0].Date != day.AddDate(0, 0, -259).Format(time.DateOnly) {
			t.Fatalf("%d candles from %s to %s", len(got), got[0].Date, got[len(got)-1].Date)
		}
		seen := map[string]bool{}
		for _, c := range got {
			if seen[c.Date] {
				t.Fatalf("%s twice", c.Date)
			}
			seen[c.Date] = true
		}
	})
}
