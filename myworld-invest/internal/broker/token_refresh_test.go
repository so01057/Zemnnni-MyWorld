package broker

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

// tokenServer issues T1, T2, ... on its token path and answers every other path with ok,
// unless reject says the bearer token is refused: 401 with no body.
type tokenServer struct {
	issued atomic.Int32
	delay  time.Duration
}

func (s *tokenServer) handler(tokenPath, tokenJSON string, reject func(auth string) bool, ok string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			n := s.issued.Add(1)
			time.Sleep(s.delay)
			_, _ = fmt.Fprintf(w, tokenJSON, fmt.Sprintf("T%d", n))
			return
		}
		if reject(r.Header.Get("Authorization")) {
			w.WriteHeader(http.StatusUnauthorized)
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

/* voidingToss is a Toss where a new token voids the one before. At first only someone else's is good. */
type voidingToss struct {
	mu     sync.Mutex
	issued int
	latest string
}

func bearerOf(headers []string) string {
	for i := 0; i+1 < len(headers); i += 2 {
		if headers[i] == "Authorization" {
			return strings.TrimPrefix(headers[i+1], "Bearer ")
		}
	}
	return ""
}

func (v *voidingToss) send(_ context.Context, _, url string, _ []byte, headers ...string) (map[string]any, error) {
	time.Sleep(time.Duration(2+rand.IntN(10)) * time.Millisecond)
	v.mu.Lock()
	defer v.mu.Unlock()
	if strings.HasSuffix(url, "/oauth2/token") {
		v.issued++
		v.latest = fmt.Sprintf("T%d", v.issued+1)
		return map[string]any{"access_token": v.latest, "expires_in": "3600"}, nil
	}
	if bearerOf(headers) != v.latest {
		return nil, &httpx.StatusError{Status: http.StatusUnauthorized}
	}
	switch {
	case strings.Contains(url, "/api/v1/accounts"):
		return map[string]any{"result": []any{map[string]any{"accountSeq": "7"}}}, nil
	case strings.Contains(url, "/api/v1/exchange-rate"):
		return map[string]any{"result": map[string]any{"rate": "1400"}}, nil
	}
	return map[string]any{"result": map[string]any{
		"marketValue": map[string]any{"amount": map[string]any{"krw": "1000", "usd": "0"}}, "items": []any{}}}, nil
}

/*
TestVoidedTokenFailsNoRequest has requests at nearly the same time while the cached token is void
and the account list is not cached: some start with the old token and some with the new one
*/
func TestVoidedTokenFailsNoRequest(t *testing.T) {
	for _, c := range []struct {
		requests int
		gaps     bool
	}{{2, false}, {5, false}, {20, false}, {2, true}, {5, true}} {
		t.Run(fmt.Sprintf("%d requests, gaps %v", c.requests, c.gaps), func(t *testing.T) {
			captureLog(t)
			if !c.gaps {
				noGaps(t)
			}
			for range 60 {
				synctest.Test(t, func(t *testing.T) {
					v := &voidingToss{latest: "someone else's"}
					toss := NewTossClient("http://toss.test", tossPaths())
					toss.SetSend(v.send)
					toss.tokens.put(pairOf("ak", "as"), "T1", time.Now().Add(time.Hour))
					var wg sync.WaitGroup
					for range c.requests {
						wg.Go(func() {
							time.Sleep(time.Duration(rand.IntN(20)) * time.Millisecond)
							if _, err := toss.FetchBalance(context.Background(), "ak", "as", nil); err != nil {
								t.Error(err)
							}
						})
					}
					wg.Wait()
					if v.issued != 1 {
						t.Errorf("issues = %d, want 1", v.issued)
					}
				})
			}
		})
	}
}

func TestSharedAccountReadDropsOnlyItsOwnToken(t *testing.T) {
	for _, c := range []struct {
		name, reads, joins, good string
		calls                    int
		kept                     bool
	}{
		{"a new token waits for the read of an old one", "old", "new", "new", 2, true},
		{"an old token waits for the read of a new one", "new", "old", "neither", 1, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			captureLog(t)
			synctest.Test(t, func(t *testing.T) {
				toss, id, calls := NewTossClient("http://toss.test", tossPaths()), pairOf("ak", "as"), 0
				toss.SetSend(func(_ context.Context, _, _ string, _ []byte, headers ...string) (map[string]any, error) {
					calls++
					time.Sleep(time.Second)
					if bearerOf(headers) != c.good {
						return nil, &httpx.StatusError{Status: http.StatusUnauthorized}
					}
					return map[string]any{"result": []any{map[string]any{"accountSeq": "7"}}}, nil
				})
				toss.tokens.put(id, "new", time.Now().Add(time.Hour))
				var wg sync.WaitGroup
				var refused error
				wg.Go(func() { _, _, refused = toss.accountsOf(context.Background(), id, c.reads) })
				synctest.Wait()
				list, _, err := toss.accountsOf(context.Background(), id, c.joins)
				if c.kept && (err != nil || len(list) != 1) {
					t.Errorf("list %v, err %v", list, err)
				}
				if !c.kept {
					wantAuthError(t, err, stepAccounts)
				}
				wg.Wait()
				wantAuthError(t, refused, stepAccounts)
				if _, ok := toss.tokens.get(id); ok != c.kept || calls != c.calls {
					t.Errorf("the new token is cached: %v, %d reads", ok, calls)
				}
			})
		})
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

/* a server that runs for months sees many pairs; only the ones with a live token may stay */
func TestTokenCacheDropsExpiredTokens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var c tokenCache
		for i := range 500 {
			id, want := pairOf(fmt.Sprintf("app-%d", i), "s"), fmt.Sprintf("T%d", i)
			got, err := c.obtain(context.Background(), id, func(context.Context) (string, time.Time, error) {
				return want, time.Now().Add(time.Hour), nil
			})
			if err != nil || got != want {
				t.Fatalf("pair %d got %q, %v", i, got, err)
			}
			time.Sleep(time.Minute)
		}
		/* one pair a minute, each token good for an hour */
		if len(c.m) != 60 || len(c.issuing) != 0 {
			t.Fatalf("%d tokens and %d issues kept, want 60 and 0", len(c.m), len(c.issuing))
		}
		if _, ok := c.get(pairOf("app-499", "s")); !ok {
			t.Fatal("a live token must stay")
		}
	})
}

/* real time on purpose: this one is for go test -race, whose detector does not get on with fake timers */
func TestTokenCacheDropsExpiredTokensWhileOthersUseIt(t *testing.T) {
	var c tokenCache
	var wg sync.WaitGroup
	for w := range 8 {
		wg.Go(func() {
			for i := range 200 {
				/* two workers share each pair */
				name := fmt.Sprintf("app-%d-%d", w/2, i)
				id := pairOf(name, "s")
				got, err := c.obtain(context.Background(), id, func(context.Context) (string, time.Time, error) {
					return name, time.Now().Add(time.Millisecond), nil
				})
				if err != nil || got != name {
					t.Errorf("%s got %q, %v", name, got, err)
				}
				if kept, ok := c.get(id); ok && kept != name {
					t.Errorf("%s has the token of %s", name, kept)
				}
				if i%3 == 0 {
					c.invalidate(id, name)
				}
				if i%5 == 0 {
					c.forget(id)
				}
			}
		})
	}
	wg.Wait()
	time.Sleep(20 * time.Millisecond)
	c.put(pairOf("last", "s"), "last", time.Now().Add(time.Hour))
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) != 1 || len(c.issuing) != 0 {
		t.Fatalf("%d tokens and %d issues kept, want 1 and 0", len(c.m), len(c.issuing))
	}
}

func TestConcurrentColdStartIssuesOnce(t *testing.T) {
	noGaps(t)
	s := &tokenServer{delay: 50 * time.Millisecond}
	c := tossTestClient(t, s, func(string) bool { return false })
	acct := "7"
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.FetchBalance(context.Background(), "ak", "as", &acct); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if s.issued.Load() != 1 {
		t.Fatalf("issues = %d, want 1", s.issued.Load())
	}
}
