package stock

import (
	"context"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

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
