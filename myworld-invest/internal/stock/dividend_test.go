package stock

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

/* overseasMasters has these codes as overseas stocks */
func overseasMasters(codes ...string) masters {
	m := masters{}
	for _, code := range codes {
		m[code] = &Master{StockCode: code, Country: p("US")}
	}
	return m
}

func TestOverseasDividendIsTheLastYearAddedUp(t *testing.T) {
	srv := fakeMarkets(t)
	defer srv.Close()
	svc := NewDetailService(overseasMasters("AAPL", "TSLA"), srv.URL, srv.URL)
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
	m := overseasMasters("AAPL", "TSLA", "NOPE")
	m["005930"] = &Master{StockCode: "005930", Country: p("KR")}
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

/* slowDividends answers after a second; FAIL and NONE are codes without an answer or a dividend */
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
	case "FAIL":
		return nil, false
	case "NONE":
		return nil, true
	}
	return &d, true
}

func TestDividendCacheNeverMakesTheDashboardWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ask := &slowDividends{}
		c := NewDividendCache(ask)
		codes := []string{"A", "FAIL", "NONE"}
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
		for _, code := range []string{"NONE", "FAIL"} {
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

/* heldDividends answers every lookup when open closes, or not at all once the lookup is given up */
type heldDividends struct {
	asked atomic.Int32
	open  chan struct{}
}

func (h *heldDividends) AnnualDividend(ctx context.Context, _ string) (*jv.Decimal, bool) {
	h.asked.Add(1)
	select {
	case <-h.open:
		d := jv.FromInt(5)
		return &d, true
	case <-ctx.Done():
		return nil, false
	}
}

func numbered(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = prefix + strconv.Itoa(i)
	}
	return out
}

func TestNoMoreThanSoManyDividendsAreLookedUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		ask := &heldDividends{open: make(chan struct{})}
		c := NewDividendCache(ask)
		start := time.Now()
		c.PerShare(numbered("S", dividendAskingMax+10))
		if got := c.Await(ctx, "LATE", dividendWait); got != nil || time.Since(start) != 0 {
			t.Fatalf("%v after %s, want nothing at once", got, time.Since(start))
		}
		if c.asking != dividendAskingMax || len(c.m) != dividendAskingMax {
			t.Fatalf("%d under way, %d remembered, want %d", c.asking, len(c.m), dividendAskingMax)
		}
		close(ask.open)
		synctest.Wait()
		if n := int(ask.asked.Load()); n != dividendAskingMax || c.asking != 0 {
			t.Fatalf("%d asked, %d still under way", n, c.asking)
		}
		/* the ones without room were not taken for failed or without a dividend: they are asked now */
		if got := c.Await(ctx, "LATE", dividendWait); got == nil || got.String() != "5" || time.Since(start) != 0 {
			t.Fatalf("%v after %s", got, time.Since(start))
		}
		c.PerShare(numbered("S", dividendAskingMax+10))
		synctest.Wait()
		if got := c.PerShare(numbered("S", dividendAskingMax+10)); len(got) != dividendAskingMax+10 {
			t.Fatalf("%d known", len(got))
		}
	})
}

func TestAnOldDividendStandsWhileThereIsNoRoom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ask := &heldDividends{open: make(chan struct{})}
		close(ask.open)
		c := NewDividendCache(ask)
		c.PerShare([]string{"A"})
		synctest.Wait()
		later := time.Now().Add(dividendFor)
		c.now = func() time.Time { return later }
		ask.open = make(chan struct{})
		c.PerShare(numbered("S", dividendAskingMax))
		if got := c.PerShare([]string{"A"}); len(got) != 1 || c.asking != dividendAskingMax {
			t.Fatalf("%v with %d under way", got, c.asking)
		}
		close(ask.open)
	})
}

func TestManyWhoOpenAStockShareOneLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ask := &heldDividends{open: make(chan struct{})}
		c := NewDividendCache(ask)
		var wg sync.WaitGroup
		for range 200 {
			wg.Go(func() {
				if got := c.Await(context.Background(), "A", dividendWait); got == nil || got.String() != "5" {
					t.Errorf("got %v", got)
				}
			})
		}
		synctest.Wait()
		if c.asking != 1 {
			t.Errorf("%d under way for one stock", c.asking)
		}
		close(ask.open)
		wg.Wait()
		if ask.asked.Load() != 1 {
			t.Errorf("%d asked", ask.asked.Load())
		}
	})
}

func TestCloseEndsEveryLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ask := &heldDividends{open: make(chan struct{})}
		c := NewDividendCache(ask)
		start := time.Now()
		c.PerShare(numbered("S", 10))
		synctest.Wait()
		c.Close()
		synctest.Wait()
		if c.asking != 0 || time.Since(start) != 0 {
			t.Fatalf("%d under way after Close", c.asking)
		}
		asked := ask.asked.Load()
		if got := c.Await(context.Background(), "NEW", dividendWait); got != nil || time.Since(start) != 0 || ask.asked.Load() != asked {
			t.Fatalf("%v, %d asked after Close", got, ask.asked.Load()-asked)
		}
	})
}

func TestDetailOfAnOverseasCodeTheMasterDoesNotHaveLooksUpNoDividend(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.RawQuery, "events=div") {
			asked.Add(1)
		}
		_, _ = w.Write([]byte(`{"chart":{"result":[{"meta":{"currency":"USD","regularMarketPrice":200}}]}}`))
	}))
	defer srv.Close()
	svc := NewDetailService(masters{}, srv.URL, srv.URL)
	d, err := svc.Detail(context.Background(), "TESTX")
	if err != nil || d.CurrentPrice == nil || d.DividendPerShare != nil || d.DividendYield != nil {
		t.Fatalf("%+v, %v", d, err)
	}
	if n := len(svc.Dividends().m); n != 0 {
		t.Errorf("%d stocks remembered", n)
	}
	if asked.Load() != 0 {
		t.Errorf("%d lookups", asked.Load())
	}
}

func TestDividendIsKeptOnceHoweverTheCodeIsWritten(t *testing.T) {
	srv, asked := askedMarkets(t)
	svc := NewDetailService(overseasMasters("BRK.B"), srv.URL, srv.URL)
	for _, code := range []string{"BRK.B", "brk.b", "BRK-B", "brk/b"} {
		d, err := svc.Detail(context.Background(), code)
		if err != nil || d.StockCode != code || d.DividendPerShare == nil || d.DividendPerShare.String() != "0.5" {
			t.Fatalf("%s: %+v, %v", code, d, err)
		}
	}
	/* one price for each detail, and one dividend for all of them */
	if n := len(asked()); n != 5 {
		t.Errorf("%d asked", n)
	}
	known := svc.Dividends()
	got := known.PerShare([]string{"brk-b", "BRK.B"})
	if len(got) != 2 || got["brk-b"].String() != "0.5" || got["BRK.B"].String() != "0.5" {
		t.Errorf("known = %v", got)
	}
	if len(known.m) != 1 || known.m["BRK.B"] == nil {
		t.Errorf("%d stocks remembered", len(known.m))
	}
}

func TestDividendOfALongerSuffixIsAskedAsWritten(t *testing.T) {
	srv, asked := askedMarkets(t)
	/* a broker's holding the master leaves out */
	for _, code := range []string{"BAC-PB", "FAKE-UN"} {
		known := NewDetailService(masters{}, srv.URL, srv.URL).Dividends()
		if got := known.Await(context.Background(), code, dividendWait); got == nil || got.String() != "0.5" {
			t.Fatalf("%s: dividend = %v", code, got)
		}
		if got := known.PerShare([]string{code}); len(got) != 1 || got[code].String() != "0.5" {
			t.Fatalf("%s: known = %v", code, got)
		}
		if got, want := asked(), []string{"/v8/finance/chart/" + code}; !slices.Equal(got, want) {
			t.Fatalf("asked %q, want %q", got, want)
		}
	}
}

/* yahooTransport is a made-up Yahoo or Naver without a network, so synctest's clock can run */
type yahooTransport func(r *http.Request) *http.Response

func (f yahooTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

func TestDashboardHasTheDividendOfAKoreanStockTheMasterDoesNotHave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		was := httpx.Outbound.Transport
		defer func() { httpx.Outbound.Transport = was }()
		httpx.Outbound.Transport = yahooTransport(func(r *http.Request) *http.Response {
			if r.URL.Host != "naver.test" || r.URL.RawQuery != "query=SERVICE_ITEM:000009" {
				t.Errorf("asked %s", r.URL)
			}
			body := `{"result":{"areas":[{"datas":[{"nv":50000,"sv":49900,"dv":1445}]}]}}`
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
		})
		/* the cache the dashboard reads (see app.go) */
		known := NewDetailService(masters{}, "http://naver.test", "http://yahoo.test").Dividends()
		known.PerShare([]string{"000009"})
		synctest.Wait()
		if got, ok := known.PerShare([]string{"000009"})["000009"]; !ok || got.String() != "1445" {
			t.Fatalf("%v, known %v", got, ok)
		}
	})
}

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
		svc := NewDetailService(overseasMasters("TESTA"), "http://naver.test", "http://yahoo.test")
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
