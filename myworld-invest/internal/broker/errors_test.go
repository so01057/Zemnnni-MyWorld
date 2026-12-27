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
)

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
	cases := []struct {
		name   string
		routes map[string]reply
		kind   FailKind
	}{
		{"toss token 401", map[string]reply{"/oauth2/token": {401, `{"error":"body secret #4"}`}}, FailAuth},
		{"toss token 400", map[string]reply{"/oauth2/token": {400, `{"error":"invalid_client"}`}}, FailAuth},
		{"toss token without access_token", map[string]reply{"/oauth2/token": {200, `{}`}}, FailAuth},
		{"toss token 503", map[string]reply{"/oauth2/token": {503, ``}}, FailUnavailable},
		{"toss holdings 401", map[string]reply{"/oauth2/token": tossToken, "/api/v1/exchange-rate": tossRate,
			"/api/v1/accounts": tossAccount, "/api/v1/holdings": {401, ``}}, FailAuth},
		{"toss holdings 500", map[string]reply{"/oauth2/token": tossToken, "/api/v1/exchange-rate": tossRate,
			"/api/v1/accounts": tossAccount, "/api/v1/holdings": {500, `body secret #4`}}, FailUnavailable},
		{"toss holdings not json", map[string]reply{"/oauth2/token": tossToken, "/api/v1/exchange-rate": tossRate,
			"/api/v1/accounts": tossAccount, "/api/v1/holdings": {200, `<html>`}}, FailResponse},
		{"toss holdings without result", map[string]reply{"/oauth2/token": tossToken, "/api/v1/exchange-rate": tossRate,
			"/api/v1/accounts": tossAccount, "/api/v1/holdings": {200, `{}`}}, FailResponse},
		{"toss no account", map[string]reply{"/oauth2/token": tossToken, "/api/v1/exchange-rate": tossRate,
			"/api/v1/accounts": {200, `{"result":[]}`}}, FailAccount},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := NewTossClient(brokerServer(t, tc.routes), tossPaths())
			_, err := c.FetchBalance(context.Background(), probeOne, probeTwo, nil)
			wantFail(t, err, tc.kind)
		})
	}
}

func TestEmptyHoldingsAreAZeroBalance(t *testing.T) {
	acct := fullAcct
	c := NewTossClient(brokerServer(t, map[string]reply{"/oauth2/token": tossToken, "/api/v1/exchange-rate": tossRate,
		"/api/v1/accounts": tossAccount,
		"/api/v1/holdings": {200, `{"result":{"totalPurchaseAmount":{"krw":"0"},"marketValue":{"amount":{"krw":"0"}},"items":[]}}`}}), tossPaths())
	b, err := c.FetchBalance(context.Background(), probeOne, probeTwo, &acct)
	if err != nil {
		t.Fatalf("empty account failed: %v", err)
	}
	if b.TotalEvaluationAmount == nil || !b.TotalEvaluationAmount.IsZero() || len(b.Positions) != 0 {
		t.Fatalf("balance = %+v", b)
	}
}

/* the error only says that the (empty) trades are not a new answer */
func TestTransactionsStayLenient(t *testing.T) {
	acct := fullAcct
	c := NewTossClient(brokerServer(t, map[string]reply{"/oauth2/token": {401, ``}}), tossPaths())
	txs, err := c.FetchTransactions(context.Background(), probeOne, probeTwo, &acct)
	var old *TradesNotNew
	if !errors.As(err, &old) || !old.At.IsZero() || len(txs) != 0 {
		t.Fatalf("transactions = %v %v", txs, err)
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
