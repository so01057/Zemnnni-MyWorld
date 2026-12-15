package broker

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorded struct {
	mu    sync.Mutex
	calls []string
}

func (r *recorded) add(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, s)
}

func TestTossClientFlow(t *testing.T) {
	rec := &recorded{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		rec.add(r.Method + " " + r.URL.RequestURI() + " auth=" + r.Header.Get("Authorization") + " acct=" + r.Header.Get("X-Tossinvest-Account") +
			" ct=" + r.Header.Get("Content-Type") + " body=" + string(body))
		switch r.URL.Path {
		case "/oauth2/token":
			_, _ = w.Write([]byte(`{"access_token":"T1","token_type":"Bearer","expires_in":3600}`))
		case "/api/v1/exchange-rate":
			_, _ = w.Write([]byte(`{"result":{"baseCurrency":"USD","quoteCurrency":"KRW","rate":"1380.5"}}`))
		case "/api/v1/accounts":
			_, _ = w.Write([]byte(`{"result":[{"accountNo":"123","accountSeq":7,"accountType":"ISA"}]}`))
		case "/api/v1/holdings":
			_, _ = w.Write([]byte(`{"result":{"marketValue":{"amount":{"krw":"1000","usd":"1"}},"items":[]}}`))
		case "/api/v1/orders":
			_, _ = w.Write([]byte(`{"result":{"orders":[]}}`))
		case "/api/v1/candles":
			if r.URL.Query().Get("before") == "" {
				_, _ = w.Write([]byte(`{"result":{"candles":[{"timestamp":"2026-12-11T10:00:00+09:00","closePrice":"2","volume":"10.9"}],"nextBefore":"2026-12-10T15:30:00+09:00"}}`))
			} else {
				_, _ = w.Write([]byte(`{"result":{"candles":[{"timestamp":"2026-12-10T10:00:00+09:00","closePrice":1}],"nextBefore":null}}`))
			}
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	paths := &Paths{}
	paths.Load(DefaultConfigs)
	c := NewTossClient(srv.URL, paths)
	ctx := context.Background()
	b, err := c.FetchBalance(ctx, "app key+/", "sec ret", nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.TotalEvaluationAmount.String() != "2381" || b.UsdKrwRate.String() != "1380.5" {
		t.Fatalf("balance = %s rate %s", b.TotalEvaluationAmount, b.UsdKrwRate)
	}
	stored := "99"
	if _, err := c.FetchTransactions(ctx, "app key+/", "sec ret", &stored); err != nil {
		t.Fatal(err)
	}
	candles := c.FetchCandles(ctx, "app key+/", "sec ret", "005930", "1m", 400, true, "KR")
	if len(candles) != 2 || candles[0].Date != "2026-12-10 10:00" || candles[1].Date != "2026-12-11 10:00" || candles[1].Volume != 10 {
		t.Fatalf("candles = %+v", candles)
	}
	now := today()
	want := []string{
		"POST /oauth2/token auth= acct= ct=application/x-www-form-urlencoded body=grant_type=client_credentials&client_id=app+key%2B%2F&client_secret=sec+ret",
		"GET /api/v1/exchange-rate?baseCurrency=USD&quoteCurrency=KRW auth=Bearer T1 acct= ct=application/json body=",
		"GET /api/v1/accounts auth=Bearer T1 acct= ct=application/json body=",
		"GET /api/v1/holdings auth=Bearer T1 acct=7 ct=application/json body=",
		"GET /api/v1/orders?status=CLOSED&from=" + now.AddDate(0, 0, -30).Format(time.DateOnly) + "&to=" + now.Format(time.DateOnly) +
			"&limit=100 auth=Bearer T1 acct=99 ct=application/json body=",
		"GET /api/v1/candles?symbol=005930&interval=1m&count=200&adjusted=true auth=Bearer T1 acct= ct=application/json body=",
		"GET /api/v1/candles?symbol=005930&interval=1m&count=200&adjusted=true&before=2026-12-10T15:30:00+09:00 auth=Bearer T1 acct= ct=application/json body=",
	}
	if strings.Join(rec.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(rec.calls, "\n"), strings.Join(want, "\n"))
	}
}

func TestTossTokenFailureGivesEmptyResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer srv.Close()
	paths := &Paths{}
	paths.Load(DefaultConfigs)
	c := NewTossClient(srv.URL, paths)
	b, err := c.FetchBalance(context.Background(), "k", "s", nil)
	if err != nil || b.TotalEvaluationAmount.String() != "0" || b.ForeignPurchaseKrw.String() != "0" || len(b.Positions) != 0 {
		t.Fatalf("balance = %+v %v", b, err)
	}
	res, err := c.PlaceOrder(context.Background(), "k", "s", nil, nil, nil, nil, 1, nil)
	if err != nil || res.Status != "FAILED" || res.Message != "토큰 발급 실패" || res.OrderID != nil {
		t.Fatalf("order = %+v %v", res, err)
	}
	/* an unknown API path (a config row turned off) also ends in the empty result */
	empty := NewTossClient(srv.URL, &Paths{})
	if b, _ := empty.FetchBalance(context.Background(), "k", "s", nil); len(b.Positions) != 0 {
		t.Fatal("no paths")
	}
}

func TestKISAndKiwoomRequests(t *testing.T) {
	rec := &recorded{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		rec.add(r.Method + " " + r.URL.RequestURI() + " tr=" + r.Header.Get("tr_id") + r.Header.Get("api-id") + " ct=" + r.Header.Get("Content-Type") +
			" body=" + string(body))
		switch r.URL.Path {
		case "/oauth2/tokenP":
			_, _ = w.Write([]byte(`{"access_token":"K1"}`))
		case "/oauth2/token":
			_, _ = w.Write([]byte(`{"token":"W1","expires_dt":"20991231235959"}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	acct := "1234567801"
	if _, err := NewKISClient(srv.URL).FetchBalance(ctx, "ak", "as", &acct); err != nil {
		t.Fatal(err)
	}
	kiwoom := NewKiwoomClient(srv.URL)
	for i := 0; i < 2; i++ {
		if _, err := kiwoom.FetchBalance(ctx, "wk", "ws", nil); err != nil {
			t.Fatal(err)
		}
	}
	res, err := NewKISClient(srv.URL).PlaceOrder(ctx, "ak", "as", nil, nil, nil, nil, 1, nil)
	if err == nil {
		t.Fatalf("KIS order without account must fail like the Java NPE, got %+v", res)
	}
	want := []string{
		`POST /oauth2/tokenP tr= ct=application/json body={"appkey":"ak","appsecret":"as","grant_type":"client_credentials"}`,
		"GET /uapi/domestic-stock/v1/trading/inquire-balance?CANO=12345678&ACNT_PRDT_CD=01&AFHR_FLPR_YN=N&OFL_YN=&INQR_DVSN=02&UNPR_DVSN=01" +
			"&FUND_STTL_ICLD_YN=N&FNCG_AMT_AUTO_RDPT_YN=N&PRCS_DVSN=01&CTX_AREA_FK100=&CTX_AREA_NK100= tr=TTTC8434R ct=application/json body=",
		`POST /oauth2/token tr= ct=application/json;charset=UTF-8 body={"appkey":"wk","grant_type":"client_credentials","secretkey":"ws"}`,
		`POST /api/dostk/acnt tr=kt00018 ct=application/json;charset=UTF-8 body={"dmst_stex_tp":"KRX","qry_tp":"1"}`,
		`POST /api/dostk/acnt tr=kt00018 ct=application/json;charset=UTF-8 body={"dmst_stex_tp":"KRX","qry_tp":"1"}`,
		`POST /oauth2/tokenP tr= ct=application/json body={"appkey":"ak","appsecret":"as","grant_type":"client_credentials"}`,
	}
	if strings.Join(rec.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(rec.calls, "\n"), strings.Join(want, "\n"))
	}
}
