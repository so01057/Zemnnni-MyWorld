package broker

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

/*
heldServer is a Toss over HTTP whose token and account answers a test sets. A nil handler
is the usual answer. left counts the requests the caller gave up on.
*/
type heldServer struct {
	token, accounts http.HandlerFunc
	tokens, lists   atomic.Int32
	left            atomic.Int32
}

func (s *heldServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h, usual := s.accounts, `{"result":[{"accountSeq":7,"accountType":"BROKERAGE","accountNo":"00000001234"}]}`
	if r.URL.Path == "/oauth2/token" {
		s.tokens.Add(1)
		h, usual = s.token, `{"access_token":"made-up-token","expires_in":3600}`
	} else {
		s.lists.Add(1)
	}
	if h != nil {
		h(w, r)
		return
	}
	_, _ = w.Write([]byte(usual))
}

/* silent never answers: it holds the request until the caller leaves */
func (s *heldServer) silent(_ http.ResponseWriter, r *http.Request) {
	/* the server notices a caller that left only once the body was read */
	_ = r.ParseForm()
	<-r.Context().Done()
	s.left.Add(1)
}

func status(code int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
}

func heldService(t *testing.T, s *heldServer) (*KeyService, *TossClient) {
	t.Helper()
	noGaps(t)
	captureLog(t)
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	cipher := testCipher(t)
	toss := NewTossClient(srv.URL, tossPaths())
	keys := map[string]Key{"k1": {ID: "k1", UserID: "u1", BrokerCode: Toss, AppKey: sealed(t, cipher, "made-up-app"),
		AppSecret: sealed(t, cipher, "made-up-secret"), UseYn: "Y"}}
	return NewKeyService(&rows{keys: keys}, cipher, NewClients(toss)), toss
}

func wantStatus(t *testing.T, err error, status int, code string) {
	t.Helper()
	var p *response.Error
	if !errors.As(err, &p) || p.Status != status || p.Code != code {
		t.Fatalf("err = %+v, want %d %s", err, status, code)
	}
}

func TestAccountsTellsARefusedKeyFromABrokerThatIsDown(t *testing.T) {
	for _, c := range []struct {
		name            string
		token, accounts http.HandlerFunc
		status          int
		code            string
	}{
		{"wrong app key or secret", status(401, `{"error":"invalid_client","error_description":"made up"}`), nil, 422, "INV025"},
		{"401 without a reason", status(401, `{}`), nil, 502, "INV017"},
		{"400 on the token", status(400, `{"error":"invalid_request"}`), nil, 502, "INV017"},
		{"403 for the address", status(403, `{"error":"access_denied"}`), nil, 502, "INV017"},
		{"429 on the token", status(429, `{}`), nil, 502, "INV017"},
		{"503 on the token", status(503, `{}`), nil, 502, "INV017"},
		{"every token refused", nil, status(401, `{"error":{"code":"invalid-token"}}`), 502, "INV017"},
		{"429 on the accounts", nil, status(429, `{}`), 502, "INV017"},
		{"503 on the accounts", nil, status(503, `{}`), 502, "INV017"},
		{"connection cut", nil, func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, 502, "INV017"},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, _ := heldService(t, &heldServer{token: c.token, accounts: c.accounts})
			svc.accountsWait = 2 * time.Second
			_, err := svc.Accounts(context.Background(), "u1", "k1")
			wantStatus(t, err, c.status, c.code)
			/* asked again within the minute the key rests, the answer is the same */
			_, err = svc.Accounts(context.Background(), "u1", "k1")
			wantStatus(t, err, c.status, c.code)
		})
	}
}

func TestAccountsAsksForANewTokenWhenTheKeptOneRanOut(t *testing.T) {
	s := &heldServer{}
	s.accounts = func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer made-up-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"result":[{"accountSeq":7}]}`))
	}
	svc, toss := heldService(t, s)
	toss.tokens.put(pairOf("made-up-app", "made-up-secret"), "old", time.Now().Add(time.Hour))
	list, err := svc.Accounts(context.Background(), "u1", "k1")
	if err != nil || len(list) != 1 || s.tokens.Load() != 1 || s.lists.Load() != 2 {
		t.Fatalf("%v %v, %d tokens, %d lists", list, err, s.tokens.Load(), s.lists.Load())
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(what)
		}
	}
}

func TestAccountsEndsInTimeAndLetsTossGo(t *testing.T) {
	if accountsMax != 10*time.Second {
		t.Fatalf("accountsMax = %s", accountsMax)
	}
	for _, step := range []string{"token", "accounts"} {
		t.Run(step+" without an answer", func(t *testing.T) {
			s := &heldServer{}
			if step == "token" {
				s.token = s.silent
			} else {
				s.accounts = s.silent
			}
			svc, _ := heldService(t, s)
			svc.accountsWait = 200 * time.Millisecond
			start := time.Now()
			_, err := svc.Accounts(context.Background(), "u1", "k1")
			wantStatus(t, err, 502, "INV017")
			if took := time.Since(start); took < 150*time.Millisecond || took > 3*time.Second {
				t.Fatalf("answered after %s", took)
			}
			eventually(t, "the call to Toss went on after the time ran out", func() bool { return s.left.Load() == 1 })
		})
		t.Run("browser leaves during "+step, func(t *testing.T) {
			s := &heldServer{}
			if step == "token" {
				s.token = s.silent
			} else {
				s.accounts = s.silent
			}
			svc, _ := heldService(t, s)
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { _, err := svc.Accounts(ctx, "u1", "k1"); done <- err }()
			eventually(t, "Toss was not asked", func() bool {
				return step == "token" && s.tokens.Load() == 1 || s.lists.Load() == 1
			})
			cancel()
			if err := <-done; err == nil {
				t.Fatal("no error after the browser left")
			}
			eventually(t, "the call to Toss went on after the browser left", func() bool { return s.left.Load() == 1 })
		})
	}
}

func TestOneRequestOutOfTimeLeavesTheSharedTokenToTheOthers(t *testing.T) {
	release := make(chan struct{})
	s := &heldServer{}
	s.token = func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		select {
		case <-release:
			_, _ = w.Write([]byte(`{"access_token":"made-up-token","expires_in":3600}`))
		case <-r.Context().Done():
			s.left.Add(1)
		}
	}
	svc, toss := heldService(t, s)
	svc.accountsWait = 100 * time.Millisecond

	/* the request with the time limit starts the issue; the dashboard's call joins it */
	var wg sync.WaitGroup
	var short, long error
	wg.Go(func() { _, short = svc.Accounts(context.Background(), "u1", "k1") })
	eventually(t, "the token was not asked for", func() bool { return s.tokens.Load() == 1 })
	wg.Go(func() { _, long = toss.Accounts(context.Background(), "made-up-app", "made-up-secret") })
	eventually(t, "the second request did not join", func() bool {
		toss.tokens.mu.Lock()
		defer toss.tokens.mu.Unlock()
		f := toss.tokens.issuing[pairOf("made-up-app", "made-up-secret")]
		return f != nil && f.waiting == 2 || short != nil
	})
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()
	wantStatus(t, short, 502, "INV017")
	if long != nil || s.tokens.Load() != 1 || s.left.Load() != 0 {
		t.Fatalf("the other request: %v, %d tokens, %d cut", long, s.tokens.Load(), s.left.Load())
	}
}
