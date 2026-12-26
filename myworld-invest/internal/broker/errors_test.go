package broker

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const (
	probeOne = "APPKEY-SECRET-1"
	probeTwo = "APPSECRET-SECRET-2"
	fullAcct = "9876543210"
)

/* reply answers each path with a status and body; a path left out is 404 */
type reply struct {
	status int
	body   string
}

func brokerServer(t *testing.T, routes map[string]reply) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rp, ok := routes[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(rp.status)
		_, _ = w.Write([]byte(rp.body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func tossPaths() *Paths {
	p := &Paths{}
	p.Load(DefaultConfigs)
	return p
}

var (
	tossToken   = reply{200, `{"access_token":"TOKEN-SECRET-3","expires_in":3600}`}
	tossRate    = reply{200, `{"result":{"rate":"1380"}}`}
	tossAccount = reply{200, `{"result":[{"accountSeq":7}]}`}
	kisToken    = reply{200, `{"access_token":"TOKEN-SECRET-3","expires_in":86400}`}
	kiwoomToken = reply{200, `{"token":"TOKEN-SECRET-3","expires_dt":"20991231235959","return_code":0}`}
)

func clientFor(code, base string) Client {
	switch code {
	case Toss:
		return NewTossClient(base, tossPaths())
	case KIS:
		return NewKISClient(base)
	default:
		return NewKiwoomClient(base)
	}
}

/* wantFail checks the error kind and that no key, token, account number, or body leaked into it */
func wantFail(t *testing.T, err error, kind FailKind) {
	t.Helper()
	var api *APIError
	if !errors.As(err, &api) {
		t.Fatalf("err = %v, want APIError %s", err, kind)
	}
	if api.Kind != kind {
		t.Fatalf("kind = %s (%v), want %s", api.Kind, err, kind)
	}
	if UserMessage(err) == "" {
		t.Fatalf("no user message for %v", err)
	}
	for _, secret := range []string{probeOne, probeTwo, "TOKEN-SECRET-3", fullAcct, "body secret #4"} {
		if strings.Contains(err.Error(), secret) || strings.Contains(UserMessage(err), secret) {
			t.Fatalf("error text leaks %q: %v", secret, err)
		}
	}
}

func TestBalanceFailuresAreErrorsNotZero(t *testing.T) {
	acct := fullAcct
	cases := []struct {
		name   string
		code   string
		routes map[string]reply
		kind   FailKind
	}{
		{"toss token 401", Toss, map[string]reply{"/oauth2/token": {401, `{"error":"body secret #4"}`}}, FailAuth},
		{"toss token 400", Toss, map[string]reply{"/oauth2/token": {400, `{"error":"invalid_client"}`}}, FailAuth},
		{"toss token without access_token", Toss, map[string]reply{"/oauth2/token": {200, `{}`}}, FailAuth},
		{"toss token 503", Toss, map[string]reply{"/oauth2/token": {503, ``}}, FailUnavailable},
		{"toss holdings 401", Toss, map[string]reply{"/oauth2/token": tossToken, "/api/v1/exchange-rate": tossRate,
			"/api/v1/accounts": tossAccount, "/api/v1/holdings": {401, ``}}, FailAuth},
		{"toss holdings 500", Toss, map[string]reply{"/oauth2/token": tossToken, "/api/v1/exchange-rate": tossRate,
			"/api/v1/accounts": tossAccount, "/api/v1/holdings": {500, `body secret #4`}}, FailUnavailable},
		{"toss holdings not json", Toss, map[string]reply{"/oauth2/token": tossToken, "/api/v1/exchange-rate": tossRate,
			"/api/v1/accounts": tossAccount, "/api/v1/holdings": {200, `<html>`}}, FailResponse},
		{"toss holdings without result", Toss, map[string]reply{"/oauth2/token": tossToken, "/api/v1/exchange-rate": tossRate,
			"/api/v1/accounts": tossAccount, "/api/v1/holdings": {200, `{}`}}, FailResponse},
		{"toss no account", Toss, map[string]reply{"/oauth2/token": tossToken, "/api/v1/exchange-rate": tossRate,
			"/api/v1/accounts": {200, `{"result":[]}`}}, FailAccount},
		{"kis token 403", KIS, map[string]reply{"/oauth2/tokenP": {403, `{"error_code":"EGW00103"}`}}, FailAuth},
		{"kis token rate limit", KIS, map[string]reply{"/oauth2/tokenP": {200, `{"rt_cd":"1","msg_cd":"EGW00133"}`}}, FailUnavailable},
		{"kis balance expired token", KIS, map[string]reply{"/oauth2/tokenP": kisToken,
			"/uapi/domestic-stock/v1/trading/inquire-balance": {200, `{"rt_cd":"1","msg_cd":"EGW00123","msg1":"기간이 만료된 token 입니다."}`}}, FailAuth},
		{"kis balance 500 expired token", KIS, map[string]reply{"/oauth2/tokenP": kisToken,
			"/uapi/domestic-stock/v1/trading/inquire-balance": {500, `{"rt_cd":"1","msg_cd":"EGW00123","msg1":"body secret #4"}`}}, FailAuth},
		{"kis balance 500", KIS, map[string]reply{"/oauth2/tokenP": kisToken,
			"/uapi/domestic-stock/v1/trading/inquire-balance": {500, ``}}, FailUnavailable},
		{"kis balance business error", KIS, map[string]reply{"/oauth2/tokenP": kisToken,
			"/uapi/domestic-stock/v1/trading/inquire-balance": {200, `{"rt_cd":"7","msg_cd":"OPSQ0002"}`}}, FailResponse},
		{"kiwoom token 401", Kiwoom, map[string]reply{"/oauth2/token": {401, ``}}, FailAuth},
		{"kiwoom token refused on 200", Kiwoom, map[string]reply{"/oauth2/token": {200, `{"return_code":3,"return_msg":"앱키 오류"}`}}, FailAuth},
		{"kiwoom balance invalid token", Kiwoom, map[string]reply{"/oauth2/token": kiwoomToken,
			"/api/dostk/acnt": {200, `{"return_code":3,"return_msg":"Token이 유효하지 않습니다"}`}}, FailAuth},
		{"kiwoom balance 500", Kiwoom, map[string]reply{"/oauth2/token": kiwoomToken, "/api/dostk/acnt": {500, ``}}, FailUnavailable},
		{"kiwoom balance empty body", Kiwoom, map[string]reply{"/oauth2/token": kiwoomToken, "/api/dostk/acnt": {200, ``}}, FailResponse},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := clientFor(tc.code, brokerServer(t, tc.routes))
			/* Toss looks the account up when none is stored */
			stored := &acct
			if tc.code == Toss {
				stored = nil
			}
			_, err := c.FetchBalance(context.Background(), probeOne, probeTwo, stored)
			wantFail(t, err, tc.kind)
		})
	}
}

func TestEmptyHoldingsAreAZeroBalance(t *testing.T) {
	acct := fullAcct
	cases := map[string]map[string]reply{
		Toss: {"/oauth2/token": tossToken, "/api/v1/exchange-rate": tossRate, "/api/v1/accounts": tossAccount,
			"/api/v1/holdings": {200, `{"result":{"totalPurchaseAmount":{"krw":"0"},"marketValue":{"amount":{"krw":"0"}},"items":[]}}`}},
		KIS: {"/oauth2/tokenP": kisToken, "/uapi/domestic-stock/v1/trading/inquire-balance": {200,
			`{"rt_cd":"0","msg_cd":"KIOK0510","output1":[],"output2":[{"scts_evlu_amt":"0","pchs_amt_smtl_amt":"0"}]}`}},
		Kiwoom: {"/oauth2/token": kiwoomToken, "/api/dostk/acnt": {200,
			`{"return_code":0,"return_msg":"조회 완료","tot_evlt_amt":"000000000000000","acnt_evlt_remn_indv_tot":[]}`}},
	}
	for code, routes := range cases {
		t.Run(code, func(t *testing.T) {
			b, err := clientFor(code, brokerServer(t, routes)).FetchBalance(context.Background(), probeOne, probeTwo, &acct)
			if err != nil {
				t.Fatalf("empty account failed: %v", err)
			}
			if b.TotalEvaluationAmount == nil || !b.TotalEvaluationAmount.IsZero() || len(b.Positions) != 0 {
				t.Fatalf("balance = %+v", b)
			}
		})
	}
}

func TestOrdersAndTransactionsStayLenient(t *testing.T) {
	acct := fullAcct
	for _, code := range []string{Toss, KIS, Kiwoom} {
		t.Run(code, func(t *testing.T) {
			c := clientFor(code, brokerServer(t, map[string]reply{
				"/oauth2/token": {401, ``}, "/oauth2/tokenP": {401, ``},
			}))
			txs, err := c.FetchTransactions(context.Background(), probeOne, probeTwo, &acct)
			/* Toss says with the error that the (empty) trades are not a new answer */
			var old *TradesNotNew
			if code == Toss && errors.As(err, &old) && old.At.IsZero() {
				err = nil
			}
			if err != nil || len(txs) != 0 {
				t.Fatalf("transactions = %v %v", txs, err)
			}
			res, err := c.PlaceOrder(context.Background(), probeOne, probeTwo, &acct, nil, nil, nil, 1, nil)
			if err != nil || res.Status != "FAILED" || res.Message != failMessages[FailAuth] || res.OrderID != nil {
				t.Fatalf("order = %+v %v", res, err)
			}
		})
	}
}

func TestTossCandlesFallBackOnTokenFailure(t *testing.T) {
	c := NewTossClient(brokerServer(t, map[string]reply{"/oauth2/token": {401, ``}}), tossPaths())
	if got := c.FetchCandles(context.Background(), probeOne, probeTwo, "005930", "1d", 10, false, "KR"); len(got) != 0 {
		t.Fatalf("candles = %v", got)
	}
}

func TestMissingConfigPathIsAConfigFailure(t *testing.T) {
	c := NewTossClient(brokerServer(t, nil), &Paths{})
	_, err := c.FetchBalance(context.Background(), probeOne, probeTwo, nil)
	wantFail(t, err, FailConfig)
}

func TestKISReusesItsToken(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/tokenP" {
			calls++
			_, _ = w.Write([]byte(kisToken.body))
			return
		}
		_, _ = w.Write([]byte(`{"rt_cd":"0","output1":[],"output2":[]}`))
	}))
	defer srv.Close()
	c := NewKISClient(srv.URL)
	acct := fullAcct
	for i := 0; i < 3; i++ {
		if _, err := c.FetchBalance(context.Background(), probeOne, probeTwo, &acct); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("token calls = %d, want 1", calls)
	}
}

/* captureLog sends the default logger to a buffer until the test ends */
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func wantLog(t *testing.T, log string, has, hasNot []string) {
	t.Helper()
	for _, s := range has {
		if !strings.Contains(log, s) {
			t.Fatalf("log lacks %q:\n%s", s, log)
		}
	}
	for _, s := range hasNot {
		if strings.Contains(log, s) {
			t.Fatalf("log leaks %q:\n%s", s, log)
		}
	}
}

func TestTossExchangeRateFailureLogsNoBody(t *testing.T) {
	buf := captureLog(t)
	acct := fullAcct
	c := NewTossClient(brokerServer(t, map[string]reply{"/oauth2/token": tossToken,
		"/api/v1/exchange-rate": {401, `{"error":{"code":"invalid-token","message":"body secret #4"}}`}, "/api/v1/accounts": tossAccount,
		"/api/v1/holdings": {200, `{"result":{"marketValue":{"amount":{"krw":"1000","usd":"0"}},"items":[]}}`}}), tossPaths())
	if _, err := c.FetchBalance(context.Background(), probeOne, probeTwo, &acct); err != nil {
		t.Fatalf("a rate failure must not fail the balance: %v", err)
	}
	wantLog(t, buf.String(), []string{"환율 조회 실패", "HTTP 401", `"code":"invalid-token"`},
		[]string{"body secret #4", "TOKEN-SECRET-3", probeOne, probeTwo, fullAcct})
}

func TestTossCandlesFailureLogsNoBody(t *testing.T) {
	buf := captureLog(t)
	c := NewTossClient(brokerServer(t, map[string]reply{"/oauth2/token": tossToken,
		"/api/v1/candles": {500, `body secret #4`}}), tossPaths())
	if got := c.FetchCandles(context.Background(), probeOne, probeTwo, "005930", "1d", 10, false, "KR"); len(got) != 0 {
		t.Fatalf("candles = %v", got)
	}
	wantLog(t, buf.String(), []string{"캔들 조회 실패"}, []string{"body secret #4"})
}

func TestConnectionCutBeforeAnAnswerIsUnavailable(t *testing.T) {
	cut := &url.Error{Op: "Get", URL: "http://toss.test", Err: io.EOF}
	if e := classify(Toss, stepBalance, cut); e.Kind != FailUnavailable {
		t.Errorf("no answer = %s", e.Kind)
	}
	if e := classify(Toss, stepBalance, io.ErrUnexpectedEOF); e.Kind != FailResponse {
		t.Errorf("half an answer = %s", e.Kind)
	}
}
