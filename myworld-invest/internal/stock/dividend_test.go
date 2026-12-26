package stock

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

func TestOverseasDividendIsTheLastYearAddedUp(t *testing.T) {
	srv := fakeMarkets(t)
	defer srv.Close()
	svc := NewDetailService(masters{}, srv.URL, srv.URL)
	ctx := context.Background()
	d, err := svc.Detail(ctx, "AAPL")
	if err != nil {
		t.Fatal(err)
	}
	/* 0.26 + 0.25 on a price of 201.5 */
	if d.DividendPerShare == nil || d.DividendPerShare.String() != "0.51" || d.DividendYield == nil || d.DividendYield.String() != "0.253100" {
		t.Fatalf("dividend %v, yield %v", d.DividendPerShare, d.DividendYield)
	}
	/* a stock that paid none: null, not zero */
	if d, err = svc.Detail(ctx, "TSLA"); err != nil || d.CurrentPrice == nil || d.DividendPerShare != nil || d.DividendYield != nil {
		t.Fatalf("%+v, %v", d, err)
	}
}

func TestAnnualDividendTellsNoneFromNoAnswer(t *testing.T) {
	srv := fakeMarkets(t)
	defer srv.Close()
	m := masters{"005930": {StockCode: "005930", Country: p("KR")}, "000001": {StockCode: "000001", Country: p("KR")}}
	svc := NewDetailService(m, srv.URL, srv.URL)
	for code, want := range map[string]struct {
		perShare string
		ok       bool
	}{"005930": {"1444", true}, "AAPL": {"0.51", true}, "TSLA": {"", true}, "NOPE": {"", false}} {
		d, ok := svc.AnnualDividend(context.Background(), code)
		got := ""
		if d != nil {
			got = d.String()
		}
		if got != want.perShare || ok != want.ok {
			t.Errorf("%s = %q %v, want %q %v", code, got, ok, want.perShare, want.ok)
		}
	}
}

/* slowDividends answers after a second; fail and none are codes without an answer or a dividend */
type slowDividends struct {
	asked, running, peak atomic.Int32
}

func (s *slowDividends) AnnualDividend(_ context.Context, code string) (*jv.Decimal, bool) {
	s.asked.Add(1)
	s.peak.Store(max(s.peak.Load(), s.running.Add(1)))
	defer s.running.Add(-1)
	time.Sleep(time.Second)
	d := jv.FromInt(5)
	switch code {
	case "fail":
		return nil, false
	case "none":
		return nil, true
	}
	return &d, true
}

func TestDividendCacheNeverMakesTheDashboardWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ask := &slowDividends{}
		c := NewDividendCache(ask)
		codes := []string{"A", "fail", "none"}
		for i := range 5 {
			codes = append(codes, strconv.Itoa(i))
		}
		start := time.Now()
		if got := c.PerShare(codes); len(got) != 0 || time.Since(start) != 0 {
			t.Fatalf("first answer %v after %s", got, time.Since(start))
		}
		/* asked again while they are looked up: nothing is asked twice */
		c.PerShare(codes)
		time.Sleep(10 * time.Second)
		if got := c.PerShare(codes); len(got) != 6 || ask.asked.Load() != 8 || ask.peak.Load() != dividendAtOnce {
			t.Fatalf("%d known, %d asked, %d at once", len(got), ask.asked.Load(), ask.peak.Load())
		}
		time.Sleep(dividendRetry)
		c.PerShare(codes)
		synctest.Wait()
		if ask.asked.Load() != 9 {
			t.Fatalf("%d asked after %s, only the failed one is due", ask.asked.Load(), dividendRetry)
		}
		/* a value that ran out stands until the new one comes */
		time.Sleep(dividendFor)
		if got := c.PerShare([]string{"A"}); len(got) != 1 {
			t.Fatal("an old value was dropped before the new one came")
		}
		time.Sleep(10 * time.Second)
		if ask.asked.Load() != 10 {
			t.Fatalf("%d asked", ask.asked.Load())
		}
	})
}

func TestAwaitTakesALateAnswerForTheNextOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		ask := &slowDividends{}
		c := NewDividendCache(ask)
		start := time.Now()
		if got := c.Await(ctx, "A", 400*time.Millisecond); got != nil || time.Since(start) != 400*time.Millisecond {
			t.Fatalf("%v after %s", got, time.Since(start))
		}
		/* the same lookup answers 600 ms later; the dashboard has it too, and nobody asks again */
		if got := c.Await(ctx, "A", dividendWait); got == nil || got.String() != "5" || time.Since(start) != time.Second {
			t.Fatalf("%v after %s", got, time.Since(start))
		}
		if got := c.PerShare([]string{"A"}); len(got) != 1 || ask.asked.Load() != 1 {
			t.Fatalf("%v, %d asked", got, ask.asked.Load())
		}
		/* a stock without a dividend and one that failed are remembered as well: no wait the second time */
		for _, code := range []string{"none", "fail"} {
			c.Await(ctx, code, dividendWait)
			again := time.Now()
			if got := c.Await(ctx, code, dividendWait); got != nil || time.Since(again) != 0 {
				t.Fatalf("%s: %v after %s", code, got, time.Since(again))
			}
		}
		if ask.asked.Load() != 3 {
			t.Fatalf("%d asked", ask.asked.Load())
		}
	})
}

/* yahooTransport is a made-up Yahoo without a network, so synctest's clock can run */
type yahooTransport func(r *http.Request) *http.Response

func (f yahooTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

func TestDetailDoesNotWaitForASlowDividend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		asked := 0
		was := httpx.Outbound.Transport
		defer func() { httpx.Outbound.Transport = was }()
		httpx.Outbound.Transport = yahooTransport(func(r *http.Request) *http.Response {
			body := `{"chart":{"result":[{"meta":{"currency":"USD","regularMarketPrice":200,"chartPreviousClose":199}}]}}`
			if strings.Contains(r.URL.RawQuery, "events=div") {
				asked++
				time.Sleep(25 * time.Second)
				paid := strconv.FormatInt(time.Now().AddDate(0, 0, -10).Unix(), 10)
				body = `{"chart":{"result":[{"events":{"dividends":{"` + paid + `":{"amount":0.5,"date":` + paid + `}}}}]}}`
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
		})
		svc := NewDetailService(masters{}, "http://naver.test", "http://yahoo.test")
		detail := func() (Detail, time.Duration) {
			t.Helper()
			start := time.Now()
			d, err := svc.Detail(context.Background(), "TESTA")
			if err != nil || d.CurrentPrice == nil || d.PriceChange == nil {
				t.Fatalf("%+v, %v", d, err)
			}
			return d, time.Since(start)
		}
		if d, took := detail(); took != dividendWait || d.DividendPerShare != nil || d.DividendYield != nil {
			t.Fatalf("dividend %v, yield %v after %s", d.DividendPerShare, d.DividendYield, took)
		}
		time.Sleep(25 * time.Second)
		/* the answer that came late serves the next request and the dashboard */
		if d, took := detail(); took != 0 || d.DividendPerShare == nil || d.DividendPerShare.String() != "0.5" || d.DividendYield == nil {
			t.Fatalf("dividend %v, yield %v after %s", d.DividendPerShare, d.DividendYield, took)
		}
		if got := svc.Dividends().PerShare([]string{"TESTA"}); len(got) != 1 || asked != 1 {
			t.Fatalf("%v, asked %d times", got, asked)
		}
	})
}
