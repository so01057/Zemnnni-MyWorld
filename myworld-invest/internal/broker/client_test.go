package broker

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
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
		case "/api/v1/transactions":
			_, _ = w.Write([]byte(`{"result":{"transactions":[],"nextCursor":null,"hasNext":false}}`))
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
	want := []string{
		"POST /oauth2/token auth= acct= ct=application/x-www-form-urlencoded body=grant_type=client_credentials&client_id=app+key%2B%2F&client_secret=sec+ret",
		"GET /api/v1/exchange-rate?baseCurrency=USD&quoteCurrency=KRW auth=Bearer T1 acct= ct=application/json body=",
		"GET /api/v1/accounts auth=Bearer T1 acct= ct=application/json body=",
		"GET /api/v1/holdings auth=Bearer T1 acct=7 ct=application/json body=",
		"GET /api/v1/transactions?limit=50&transactionTypes=BUY,SELL auth=Bearer T1 acct=7 ct=application/json body=",
		"GET /api/v1/candles?symbol=005930&interval=1m&count=200&adjusted=true auth=Bearer T1 acct= ct=application/json body=",
		"GET /api/v1/candles?symbol=005930&interval=1m&count=200&adjusted=true&before=2026-12-10T15:30:00%2B09:00 auth=Bearer T1 acct= ct=application/json body=",
	}
	if strings.Join(rec.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(rec.calls, "\n"), strings.Join(want, "\n"))
	}
}
