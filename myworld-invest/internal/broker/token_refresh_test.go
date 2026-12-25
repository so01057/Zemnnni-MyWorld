package broker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// tokenServer issues T1, T2, ... on its token path and answers every other path with ok,
// unless reject says the bearer token is refused: 401 with no body, or rejectStatus and
// rejectBody when set.
type tokenServer struct {
	issued       atomic.Int32
	delay        time.Duration
	rejectStatus int
	rejectBody   string
}

func (s *tokenServer) handler(tokenPath, tokenJSON string, reject func(auth string) bool, ok string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			n := s.issued.Add(1)
			time.Sleep(s.delay)
			_, _ = fmt.Fprintf(w, tokenJSON, fmt.Sprintf("T%d", n))
			return
		}
		auth := r.Header.Get("Authorization")
		if auth == "" {
			auth = r.Header.Get("authorization")
		}
		if reject(auth) {
			if s.rejectStatus == 0 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(s.rejectStatus)
			_, _ = w.Write([]byte(s.rejectBody))
			return
		}
		_, _ = w.Write([]byte(ok))
	}
}

func tossTestClient(t *testing.T, s *tokenServer, reject func(string) bool) *TossClient {
	answer := s.handler("/oauth2/token", `{"access_token":"%s","expires_in":3600}`, reject,
		`{"result":{"marketValue":{"amount":{"krw":"1000","usd":"0"}},"items":[]}}`)
	accounts := s.handler("/oauth2/token", "%s", reject, `{"result":[{"accountSeq":7}]}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/accounts" {
			accounts(w, r)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	paths := &Paths{}
	paths.Load(DefaultConfigs)
	return NewTossClient(srv.URL, paths)
}

func wantAuthError(t *testing.T, err error, step string) {
	t.Helper()
	var api *APIError
	if !errors.As(err, &api) || api.Kind != FailAuth || api.Step != step {
		t.Fatalf("want AUTH error at %s, got %v", step, err)
	}
}

func TestTossRejectedTokenIsReissuedOnce(t *testing.T) {
	s := &tokenServer{}
	c := tossTestClient(t, s, func(auth string) bool { return auth == "Bearer T1" })
	acct := "7"
	b, err := c.FetchBalance(context.Background(), "ak", "as", &acct)
	if err != nil {
		t.Fatal(err)
	}
	if b.TotalEvaluationAmount.String() != "1000" || s.issued.Load() != 2 {
		t.Fatalf("balance %s after %d issues", b.TotalEvaluationAmount, s.issued.Load())
	}
	if _, err := c.FetchBalance(context.Background(), "ak", "as", &acct); err != nil || s.issued.Load() != 2 {
		t.Fatalf("the fresh token must stay cached: err %v, issues %d", err, s.issued.Load())
	}
}

func TestTossStillRejectedAfterReissueFails(t *testing.T) {
	s := &tokenServer{}
	c := tossTestClient(t, s, func(string) bool { return true })
	acct := "7"
	_, err := c.FetchBalance(context.Background(), "ak", "as", &acct)
	wantAuthError(t, err, stepAccounts)
	if s.issued.Load() != 2 {
		t.Fatalf("issues = %d, want one retry only", s.issued.Load())
	}
	var old *TradesNotNew
	if txs, err := c.FetchTransactions(context.Background(), "ak", "as", &acct); !errors.As(err, &old) || len(txs) != 0 {
		t.Fatalf("transactions stay lenient: %v %v", txs, err)
	}
	if s.issued.Load() != 3 {
		t.Fatalf("issues = %d after transactions", s.issued.Load())
	}
	/* both kinds of call are refused now: for a minute no token is issued for another try */
	_, _ = c.FetchBalance(context.Background(), "ak", "as", &acct)
	_, _ = c.FetchTransactions(context.Background(), "ak", "as", &acct)
	if s.issued.Load() != 3 {
		t.Fatalf("issues = %d during the pause", s.issued.Load())
	}
}

func TestTossCandlesRetryRejectedToken(t *testing.T) {
	s := &tokenServer{}
	srv := httptest.NewServer(s.handler("/oauth2/token", `{"access_token":"%s","expires_in":3600}`,
		func(auth string) bool { return auth == "Bearer T1" },
		`{"result":{"candles":[{"timestamp":"2026-12-10T10:00:00+09:00","closePrice":1}],"nextBefore":null}}`))
	defer srv.Close()
	paths := &Paths{}
	paths.Load(DefaultConfigs)
	got := NewTossClient(srv.URL, paths).FetchCandles(context.Background(), "ak", "as", "005930", "1d", 10, false, "KR")
	if len(got) != 1 || s.issued.Load() != 2 {
		t.Fatalf("candles %+v after %d issues", got, s.issued.Load())
	}
}

func TestKiwoomRejectedTokenIsReissuedOnce(t *testing.T) {
	s := &tokenServer{}
	srv := httptest.NewServer(s.handler("/oauth2/token", `{"token":"%s","expires_dt":"20991231235959"}`,
		func(auth string) bool { return auth == "Bearer T1" }, `{"tot_evlt_amt":"500"}`))
	defer srv.Close()
	b, err := NewKiwoomClient(srv.URL).FetchBalance(context.Background(), "wk", "ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.TotalEvaluationAmount.String() != "500" || s.issued.Load() != 2 {
		t.Fatalf("balance %s after %d issues", b.TotalEvaluationAmount, s.issued.Load())
	}
}

func TestKiwoomTokenMessageCountsAsRejected(t *testing.T) {
	var issued atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/token" {
			issued.Add(1)
			_, _ = w.Write([]byte(`{"token":"W","expires_dt":"20991231235959"}`))
			return
		}
		_, _ = w.Write([]byte(`{"return_code":3,"return_msg":"token이 유효하지 않습니다"}`))
	}))
	defer srv.Close()
	_, err := NewKiwoomClient(srv.URL).FetchBalance(context.Background(), "wk", "ws", nil)
	wantAuthError(t, err, stepBalance)
	if issued.Load() != 2 {
		t.Fatalf("issues = %d", issued.Load())
	}
}

func kisTestClient(t *testing.T, s *tokenServer, reject func(string) bool) *KISClient {
	srv := httptest.NewServer(s.handler("/oauth2/tokenP", `{"access_token":"%s","expires_in":86400}`, reject,
		`{"rt_cd":"0","output1":[],"output2":[{"scts_evlu_amt":"700"}]}`))
	t.Cleanup(srv.Close)
	return NewKISClient(srv.URL)
}

func TestKISDoesNotReissueWithinAMinute(t *testing.T) {
	s := &tokenServer{}
	c := kisTestClient(t, s, func(auth string) bool { return auth == "Bearer T1" })
	acct := "1234567801"
	_, err := c.FetchBalance(context.Background(), "ak", "as", &acct)
	wantAuthError(t, err, stepIssue)
	if s.issued.Load() != 1 {
		t.Fatalf("issues = %d, KIS allows one a minute", s.issued.Load())
	}
}

func TestKISReissuesAnOldRejectedToken(t *testing.T) {
	s := &tokenServer{}
	c := kisTestClient(t, s, func(auth string) bool { return auth == "Bearer T1" })
	c.tokens.put(pairOf("ak", "as"), "T1", time.Now().Add(time.Hour))
	s.issued.Store(1)
	acct := "1234567801"
	b, err := c.FetchBalance(context.Background(), "ak", "as", &acct)
	if err != nil {
		t.Fatal(err)
	}
	if b.TotalEvaluationAmount.String() != "700" || s.issued.Load() != 2 {
		t.Fatalf("balance %s after %d issues", b.TotalEvaluationAmount, s.issued.Load())
	}
}

func TestKISExpiredTokenOn500IsReissued(t *testing.T) {
	for _, code := range []string{"EGW00123", "EGW00121"} {
		t.Run(code, func(t *testing.T) {
			s := &tokenServer{rejectStatus: http.StatusInternalServerError,
				rejectBody: `{"rt_cd":"1","msg_cd":"` + code + `","msg1":"기간이 만료된 token 입니다."}`}
			c := kisTestClient(t, s, func(auth string) bool { return auth == "Bearer T1" })
			c.tokens.put(pairOf("ak", "as"), "T1", time.Now().Add(time.Hour))
			s.issued.Store(1)
			acct := "1234567801"
			b, err := c.FetchBalance(context.Background(), "ak", "as", &acct)
			if err != nil {
				t.Fatal(err)
			}
			if b.TotalEvaluationAmount.String() != "700" || s.issued.Load() != 2 {
				t.Fatalf("balance %s after %d issues", b.TotalEvaluationAmount, s.issued.Load())
			}
			if _, err := c.FetchBalance(context.Background(), "ak", "as", &acct); err != nil || s.issued.Load() != 2 {
				t.Fatalf("the fresh token must stay cached: err %v, issues %d", err, s.issued.Load())
			}
		})
	}
}

func TestKIS500WithoutTokenCodeIsNotReissued(t *testing.T) {
	for name, body := range map[string]string{
		"empty":    ``,
		"html":     `<html>`,
		"EGW00201": `{"rt_cd":"1","msg_cd":"EGW00201"}`,
	} {
		t.Run(name, func(t *testing.T) {
			s := &tokenServer{rejectStatus: http.StatusInternalServerError, rejectBody: body}
			c := kisTestClient(t, s, func(auth string) bool { return auth == "Bearer T1" })
			c.tokens.put(pairOf("ak", "as"), "T1", time.Now().Add(time.Hour))
			s.issued.Store(1)
			acct := "1234567801"
			_, err := c.FetchBalance(context.Background(), "ak", "as", &acct)
			var api *APIError
			if !errors.As(err, &api) || api.Kind != FailUnavailable {
				t.Fatalf("want UNAVAILABLE, got %v", err)
			}
			if s.issued.Load() != 1 {
				t.Fatalf("issues = %d, a 500 without a token code must not reissue", s.issued.Load())
			}
		})
	}
}

func TestKISExpiredTokenOn500WithinAMinute(t *testing.T) {
	s := &tokenServer{rejectStatus: http.StatusInternalServerError,
		rejectBody: `{"rt_cd":"1","msg_cd":"EGW00123","msg1":"기간이 만료된 token 입니다."}`}
	c := kisTestClient(t, s, func(auth string) bool { return auth == "Bearer T1" })
	acct := "1234567801"
	_, err := c.FetchBalance(context.Background(), "ak", "as", &acct)
	wantAuthError(t, err, stepIssue)
	if !strings.Contains(err.Error(), "재발급 최소 간격") {
		t.Fatalf("err = %v, want the reissue gap", err)
	}
	if s.issued.Load() != 1 {
		t.Fatalf("issues = %d, KIS allows one a minute", s.issued.Load())
	}
}

/*
noGaps takes the gaps between Toss calls away for a test that sends many at once over a real

	connection and is not about them
*/
func noGaps(t *testing.T) {
	t.Helper()
	old := tossEvery
	tossEvery = map[tossGroup]time.Duration{}
	for g := range old {
		tossEvery[g] = 0
	}
	t.Cleanup(func() { tossEvery = old })
}

func TestConcurrentRequestsShareOneIssue(t *testing.T) {
	noGaps(t)
	s := &tokenServer{delay: 50 * time.Millisecond}
	c := tossTestClient(t, s, func(auth string) bool { return auth == "Bearer T1" })
	c.tokens.put(pairOf("ak", "as"), "T1", time.Now().Add(time.Hour))
	s.issued.Store(1)
	acct := "7"
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.FetchBalance(context.Background(), "ak", "as", &acct)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if s.issued.Load() != 2 {
		t.Fatalf("issues = %d, 20 requests rejected together must share one new token", s.issued.Load())
	}
}

func TestInvalidateKeepsANewerToken(t *testing.T) {
	var c tokenCache
	k := pairOf("k", "s")
	c.put(k, "new", time.Now().Add(time.Hour))
	c.invalidate(k, "old")
	if got, ok := c.get(k); !ok || got != "new" {
		t.Fatalf("got %q %v", got, ok)
	}
	c.invalidate(k, "new")
	if _, ok := c.get(k); ok {
		t.Fatal("the rejected token must be gone")
	}
}

func TestConcurrentColdStartIssuesOnce(t *testing.T) {
	s := &tokenServer{delay: 50 * time.Millisecond}
	srv := httptest.NewServer(s.handler("/oauth2/token", `{"token":"%s","expires_dt":"20991231235959"}`,
		func(string) bool { return false }, `{}`))
	defer srv.Close()
	c := NewKiwoomClient(srv.URL)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.FetchBalance(context.Background(), "wk", "ws", nil); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if s.issued.Load() != 1 {
		t.Fatalf("issues = %d, want 1", s.issued.Load())
	}
}
