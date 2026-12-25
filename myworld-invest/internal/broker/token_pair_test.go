package broker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
)

// pairServer is a fake broker that issues one token per token request and remembers the
// secret each token was issued for. Every other path answers with the secret of the bearer
// token it got, so a test can read whose token a call carried.
type pairServer struct {
	mu      sync.Mutex
	issued  []string
	secrets map[string]string
}

func (s *pairServer) issue(secret string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	token := fmt.Sprintf("T%d", len(s.issued)+1)
	s.issued = append(s.issued, secret)
	if s.secrets == nil {
		s.secrets = map[string]string{}
	}
	s.secrets[token] = secret
	return token
}

func (s *pairServer) issues() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.issued...)
}

func (s *pairServer) secretOf(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.secrets[strings.TrimPrefix(auth, "Bearer ")]
}

// tossPairClient answers a holdings overview whose one position is named after the secret
// the bearer token was issued for. The secret "wrong" is refused a token.
func tossPairClient(t *testing.T, s *pairServer) *TossClient {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/token" {
			_ = r.ParseForm()
			secret := r.PostForm.Get("client_secret")
			if secret == "wrong" {
				s.issue(secret)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = fmt.Fprintf(w, `{"access_token":"%s","expires_in":3600}`, s.issue(secret))
			return
		}
		owner := s.secretOf(r)
		if owner == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/v1/accounts" {
			_, _ = w.Write([]byte(`{"result":[{"accountNo":"00000000007","accountSeq":7,"accountType":"BROKERAGE"}]}`))
			return
		}
		_, _ = fmt.Fprintf(w, `{"result":{"marketValue":{"amount":{"krw":"1000","usd":"0"}},`+
			`"items":[{"symbol":"%s","currency":"KRW","quantity":1}]}}`, owner)
	}))
	t.Cleanup(srv.Close)
	return NewTossClient(srv.URL, tossPaths())
}

func heldSymbol(t *testing.T, b Balance) string {
	t.Helper()
	if len(b.Positions) != 1 {
		t.Fatalf("positions = %+v", b.Positions)
	}
	return b.Positions[0].StockCode
}

func TestTossTokenIsCachedPerKeyPair(t *testing.T) {
	s := &pairServer{}
	c := tossPairClient(t, s)
	acct := "7"
	ctx := context.Background()

	first, err := c.FetchBalance(ctx, "ak", "s1", &acct)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.FetchBalance(ctx, "ak", "s2", &acct)
	if err != nil {
		t.Fatal(err)
	}
	if heldSymbol(t, first) != "s1" || heldSymbol(t, second) != "s2" {
		t.Fatalf("each pair must use its own token: %s, %s", heldSymbol(t, first), heldSymbol(t, second))
	}
	if got := s.issues(); len(got) != 2 || got[0] != "s1" || got[1] != "s2" {
		t.Fatalf("token requests = %v, want one per pair", got)
	}

	again, err := c.FetchBalance(ctx, "ak", "s1", &acct)
	if err != nil {
		t.Fatal(err)
	}
	if heldSymbol(t, again) != "s1" || len(s.issues()) != 2 {
		t.Fatalf("the same pair must reuse its token: %s after %d token requests", heldSymbol(t, again), len(s.issues()))
	}
}

func TestTossPairWithoutATokenAsksToss(t *testing.T) {
	s := &pairServer{}
	c := tossPairClient(t, s)
	acct := "7"
	ctx := context.Background()

	if _, err := c.FetchBalance(ctx, "ak", "s1", &acct); err != nil {
		t.Fatal(err)
	}
	_, err := c.FetchBalance(ctx, "ak", "wrong", &acct)
	wantAuthError(t, err, stepIssue)
	if got := s.issues(); len(got) != 2 || got[1] != "wrong" {
		t.Fatalf("token requests = %v, want the second pair to ask for its own", got)
	}
	// A refused pair is not sent to Toss again for tossRefusalPause, so each later call here
	// starts after that pause has ended.
	now := time.Now()
	c.refused.now = func() time.Time { return now }
	now = now.Add(tossRefusalPause)
	if got := c.FetchCandles(ctx, "ak", "wrong", "005930", "1d", 10, false, "KR"); len(got) != 0 {
		t.Fatalf("candles = %+v", got)
	}
	now = now.Add(tossRefusalPause)
	if res, err := c.PlaceOrder(ctx, "ak", "wrong", &acct, nil, nil, nil, 1, nil); err != nil || res.Status != "FAILED" {
		t.Fatalf("order = %+v, %v", res, err)
	}
	if got := s.issues(); len(got) != 4 {
		t.Fatalf("token requests = %v, every call of the second pair asks for its own", got)
	}
}

func TestKISAndKiwoomTokensAreCachedPerKeyPair(t *testing.T) {
	type fetch func(secret string) (Balance, error)
	cases := map[string]struct {
		tokenPath, secretField, tokenJSON, ok string
		client                                func(url string) fetch
	}{
		KIS: {"/oauth2/tokenP", "appsecret", `{"access_token":"%s","expires_in":86400}`,
			`{"rt_cd":"0","output1":[{"pdno":"%s"}],"output2":[]}`,
			func(url string) fetch {
				c, acct := NewKISClient(url), "1234567801"
				return func(secret string) (Balance, error) {
					return c.FetchBalance(context.Background(), "ak", secret, &acct)
				}
			}},
		Kiwoom: {"/oauth2/token", "secretkey", `{"token":"%s","expires_dt":"20991231235959"}`,
			`{"acnt_evlt_remn_indv_tot":[{"stk_cd":"A%s"}]}`,
			func(url string) fetch {
				c := NewKiwoomClient(url)
				return func(secret string) (Balance, error) {
					return c.FetchBalance(context.Background(), "ak", secret, nil)
				}
			}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s := &pairServer{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == tc.tokenPath {
					body := map[string]string{}
					_ = json.NewDecoder(r.Body).Decode(&body)
					_, _ = fmt.Fprintf(w, tc.tokenJSON, s.issue(body[tc.secretField]))
					return
				}
				owner := s.secretOf(r)
				if owner == "" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				_, _ = fmt.Fprintf(w, tc.ok, owner)
			}))
			defer srv.Close()
			get := tc.client(srv.URL)
			for _, secret := range []string{"s1", "s2", "s1"} {
				b, err := get(secret)
				if err != nil {
					t.Fatal(err)
				}
				if heldSymbol(t, b) != secret {
					t.Fatalf("pair %s got the token of %s", secret, heldSymbol(t, b))
				}
			}
			if got := s.issues(); len(got) != 2 || got[0] != "s1" || got[1] != "s2" {
				t.Fatalf("token requests = %v, want one per pair", got)
			}
		})
	}
}

func TestTokenCacheForgetsOnePair(t *testing.T) {
	s := &pairServer{}
	c := tossPairClient(t, s)
	acct := "7"
	ctx := context.Background()
	for _, secret := range []string{"s1", "s2"} {
		if _, err := c.FetchBalance(ctx, "ak", secret, &acct); err != nil {
			t.Fatal(err)
		}
	}
	c.Forget("ak", "s1")
	if _, ok := c.tokens.get(pairOf("ak", "s1")); ok {
		t.Fatal("the forgotten pair still has a token")
	}
	if _, ok := c.tokens.get(pairOf("ak", "s2")); !ok {
		t.Fatal("the other pair lost its token")
	}
}

func TestPairIDSeparatesKeyAndSecret(t *testing.T) {
	if pairOf("ab", "c") == pairOf("a", "bc") {
		t.Fatal("pairs that join to the same text must differ")
	}
	if pairOf("ak", "s1") != pairOf("ak", "s1") {
		t.Fatal("one pair must give one id")
	}
}

// oneKey is a key store with a single row that Save replaces.
type oneKey struct{ k Key }

func (o *oneKey) ActiveKeys(context.Context, string) ([]Key, error) { return []Key{o.k}, nil }
func (o *oneKey) Find(context.Context, string) (*Key, error)        { k := o.k; return &k, nil }
func (o *oneKey) Insert(context.Context, Key) error                 { return nil }
func (o *oneKey) Save(_ context.Context, k Key) error               { o.k = k; return nil }

func TestChangedOrDeletedKeyDropsItsToken(t *testing.T) {
	cipher, err := crypto.New("test-cipher")
	if err != nil {
		t.Fatal(err)
	}
	text := func(s string) *string { return &s }
	cached := func(c *TossClient, secret string) bool {
		_, ok := c.tokens.get(pairOf("ak", secret))
		return ok
	}
	setup := func(t *testing.T) (*KeyService, *TossClient) {
		c := tossPairClient(t, &pairServer{})
		acct := "7"
		for _, secret := range []string{"s1", "s2"} {
			if _, err := c.FetchBalance(context.Background(), "ak", secret, &acct); err != nil {
				t.Fatal(err)
			}
		}
		store := &oneKey{k: Key{ID: "k1", UserID: "u1", BrokerCode: Toss, AppKey: sealed(t, cipher, "ak"),
			AppSecret: sealed(t, cipher, "s1"), UseYn: "Y"}}
		return NewKeyService(store, cipher, NewClients(c)), c
	}

	t.Run("new secret", func(t *testing.T) {
		svc, c := setup(t)
		if _, err := svc.Update(context.Background(), "u1", "k1", KeyInput{AppSecret: text("s3")}); err != nil {
			t.Fatal(err)
		}
		if cached(c, "s1") || !cached(c, "s2") {
			t.Fatalf("s1 cached %v, s2 cached %v", cached(c, "s1"), cached(c, "s2"))
		}
	})
	t.Run("nickname only", func(t *testing.T) {
		svc, c := setup(t)
		if _, err := svc.Update(context.Background(), "u1", "k1", KeyInput{Nickname: text("n")}); err != nil {
			t.Fatal(err)
		}
		if !cached(c, "s1") {
			t.Fatal("a key whose pair did not change keeps its token")
		}
	})
	t.Run("delete", func(t *testing.T) {
		svc, c := setup(t)
		if err := svc.Delete(context.Background(), "u1", "k1"); err != nil {
			t.Fatal(err)
		}
		if cached(c, "s1") || !cached(c, "s2") {
			t.Fatalf("s1 cached %v, s2 cached %v", cached(c, "s1"), cached(c, "s2"))
		}
	})
}
