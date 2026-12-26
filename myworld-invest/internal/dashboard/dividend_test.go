package dashboard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

type knownDividends struct {
	perShare map[string]string
	asked    []string
}

func (k *knownDividends) PerShare(codes []string) map[string]jv.Decimal {
	k.asked = append(k.asked, codes...)
	out := map[string]jv.Decimal{}
	for _, c := range codes {
		if v, ok := k.perShare[c]; ok {
			out[c] = *n(v)
		}
	}
	return out
}

func TestPositionsCarryTheYearlyDividendThatIsKnown(t *testing.T) {
	own := hand("키움", "000003", "KRW", 4, "1000", n("1000"))
	own.DividendPerShare = n("0")
	half := hand("해외", "TESTA", "USD", 1, "100", n("100"))
	half.Quantity = *n("2.5")
	known := &knownDividends{perShare: map[string]string{"000001": "361.5", "000003": "999", "TESTA": "1.04"}}
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("0"), UsdKrwRate: n("1400")}}
	svc := NewService(fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(toss)).
		WithManual(fakeManual{list: []ManualPosition{hand("키움", "000001", "KRW", 3, "1000", n("1000")),
			hand("키움", "000002", "KRW", 3, "1000", nil), own, half}}).WithDividends(known)
	res, err := svc.Build(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	fields := func(code string) string {
		p := position(t, res, code)
		raw, _ := json.Marshal([]*jv.Decimal{p.DividendPerShare, p.AnnualDividend, p.AnnualDividendKrw})
		return string(raw)
	}
	for code, want := range map[string]string{
		"000001": `[361.5,1084.5,1085]`,
		"000002": `[null,null,null]`,
		/* what the user wrote wins over what is looked up, a zero too */
		"000003": `[0,0,0]`,
		"TESTA":  `[1.04,2.6,3640]`,
	} {
		if got := fields(code); got != want {
			t.Errorf("%s = %s, want %s", code, got, want)
		}
	}
	if slices.Contains(known.asked, "000003") {
		t.Error("a stock with a written dividend was looked up")
	}
}

func TestTransactionLinesCarryTimeAndRate(t *testing.T) {
	captureLog(t)
	same := line("000001", "2026-12-01", false)
	same.TransactionTime = "2026-12-01T10:00:00+09:00"
	first, second := line("TESTA", "2026-12-02", false), line("TESTA", "2026-12-02", false)
	first.TransactionTime, first.ExchangeRate = "2026-12-02T23:30:00+09:00", n("1400.10")
	second.TransactionTime, second.ExchangeRate = "2026-12-02T23:31:00+09:00", n("1401")
	toss := &pagedClient{fakeClient: fakeClient{code: broker.Toss}, pages: map[string]map[string]broker.TxPage{"test-key-a": {"": {Items: []broker.Transaction{
		line("000002", "", true), first, second, same, same}}}}}
	svc := NewService(userKeys{"u1": {{ID: "ka", BrokerCode: broker.Toss, AppKey: "test-key-a"}}}, broker.NewClients(toss))
	list, err := svc.Transactions(context.Background(), "u1", TxFilter{}, "")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(list)
	var got struct {
		Transactions []struct {
			StockCode       string
			TransactionTime *string
			ExchangeRate    *json.Number
		}
	}
	if err := json.Unmarshal(raw, &got); err != nil || len(got.Transactions) != 5 {
		t.Fatalf("%d lines, %v: %s", len(got.Transactions), err, raw)
	}
	seen := map[string]int{}
	for _, x := range got.Transactions {
		key := x.StockCode + " null null"
		if x.TransactionTime != nil {
			key = x.StockCode + " " + *x.TransactionTime + " null"
			if x.ExchangeRate != nil {
				key = x.StockCode + " " + *x.TransactionTime + " " + x.ExchangeRate.String()
			}
		}
		seen[key]++
	}
	for key, want := range map[string]int{
		"000002 null null":                        1,
		"TESTA 2026-12-02T23:30:00+09:00 1400.10": 1,
		"TESTA 2026-12-02T23:31:00+09:00 1401":    1,
		"000001 2026-12-01T10:00:00+09:00 null":   2,
	} {
		if seen[key] != want {
			t.Errorf("%q %d times, want %d (all: %v)", key, seen[key], want, seen)
		}
	}
}

func TestBusyTransactionListSaysWhenToComeBack(t *testing.T) {
	toss := &gatedClient{fakeClient: fakeClient{code: broker.Toss}, release: make(chan struct{})}
	svc := NewService(tossKeys("alice"), broker.NewClients(toss))
	svc.txs.wait = 50 * time.Millisecond
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	NewTxHandler(svc).Routes(r)
	get := func(from string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/invest/transactions?from="+from, nil)
		req.Header.Set(authheader.HeaderUserID, "alice")
		req.Header.Set(authheader.HeaderUserRole, "USER")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	done := make(chan struct{}, 2)
	for _, from := range []string{"2026-01-01", "2026-01-02"} {
		go func() { get(from); done <- struct{}{} }()
	}
	for end := time.Now().Add(5 * time.Second); toss.running.Load() < 2 && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	rec := get("2026-01-03")
	if rec.Code != 429 || rec.Header().Get("Retry-After") != "5" || !strings.Contains(rec.Body.String(), "INV024") {
		t.Errorf("%d, Retry-After %q, %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body)
	}
	close(toss.release)
	<-done
	<-done
}
