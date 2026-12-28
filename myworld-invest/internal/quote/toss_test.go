package quote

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

	"github.com/coder/websocket"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

/*
tossServer is a fake Toss realtime server. Every value in these tests is made up; nothing

	here talks to Toss.
*/
type tossServer struct {
	srv   *httptest.Server
	conns chan *tossPeer
	/* refuse, when set, answers a handshake with an HTTP status instead of accepting it. */
	refuse func(auth string) int

	mu    sync.Mutex
	auths []string
}

/* tossPeer is the server's end of one accepted connection. */
type tossPeer struct {
	ws   *websocket.Conn
	auth string
	ua   string
	/* texts are the frames the client sent; it is closed when the client is gone. */
	texts chan string
}

func newTossServer(t *testing.T) *tossServer {
	s := &tossServer{conns: make(chan *tossPeer, 16)}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		s.mu.Lock()
		s.auths = append(s.auths, auth)
		refuse := s.refuse
		s.mu.Unlock()
		if refuse != nil {
			if status := refuse(auth); status != 0 {
				w.WriteHeader(status)
				return
			}
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		p := &tossPeer{ws: ws, auth: auth, ua: r.Header.Get("User-Agent"), texts: make(chan string, 64)}
		s.conns <- p
		defer close(p.texts)
		for {
			_, b, err := ws.Read(context.Background())
			if err != nil {
				return
			}
			p.texts <- string(b)
		}
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *tossServer) url() string { return "ws" + strings.TrimPrefix(s.srv.URL, "http") + "/ws/v1" }

func (s *tossServer) handshakes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.auths...)
}

func (p *tossPeer) send(t *testing.T, frame string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	if err := p.ws.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
		t.Fatalf("server write: %v", err)
	}
}

/* declared waits for the next subscription array the client sent, skipping PINGs. */
func (p *tossPeer) declared(t *testing.T) string {
	t.Helper()
	for {
		text, ok := <-withTimeout(t, p.texts)
		if !ok {
			t.Fatal("client went away before declaring")
		}
		if text != "PING" {
			return text
		}
	}
}

func withTimeout(t *testing.T, ch <-chan string) <-chan string {
	t.Helper()
	out := make(chan string, 1)
	select {
	case v, ok := <-ch:
		if ok {
			out <- v
		} else {
			close(out)
		}
	case <-time.After(wait):
		t.Fatal("timed out waiting for a client frame")
	}
	return out
}

/* gone waits until the client closed this connection. */
func (p *tossPeer) gone(t *testing.T) {
	t.Helper()
	deadline := time.After(wait)
	for {
		select {
		case _, ok := <-p.texts:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("the client did not close the connection")
		}
	}
}

/* fakeTokens issues T1, T2, ... like the broker client's cache: one token until it is dropped. */
type fakeTokens struct {
	mu      sync.Mutex
	issued  int
	current string
	dropped []string
	err     error
}

func (f *fakeTokens) Token(context.Context, string, string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		f.issued++
		return "", f.err
	}
	if f.current == "" {
		f.issued++
		f.current = fmt.Sprintf("T%d", f.issued)
	}
	return f.current, nil
}

func (f *fakeTokens) DropToken(_, _, token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dropped = append(f.dropped, token)
	if f.current == token {
		f.current = ""
	}
}

func (f *fakeTokens) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.issued
}

func tossHub(t *testing.T, s *tossServer, tokens *fakeTokens, opt Options) *Hub {
	hub := NewHub(NewTossFeed(tokens, s.url()), opt)
	t.Cleanup(hub.Close)
	return hub
}

const (
	ackAll   = `{"type":"subscriptions","subscribed":["trade:kr:005930","trade:us:AAPL"],"rejected":[]}`
	krTrade  = `{"type":"message","topic":"trade:kr:005930","data":{"price":"72000","volume":"120","timestamp":"2026-03-25T09:30:42.000+09:00","currency":"KRW"}}`
	usTrade  = `{"type":"message","topic":"trade:us:AAPL","data":{"price":"243.26","volume":"8","timestamp":"2026-06-18T14:30:00.000Z","currency":"USD"}}`
	declBoth = `[{"type":"trade:kr","codes":["005930"]},{"type":"trade:us","codes":["AAPL"]}]`
)

var both = []Stock{{Market: KR, Code: "005930"}, {Market: US, Code: "AAPL"}}

func TestTossTradeBecomesAQuoteOnTheStream(t *testing.T) {
	s := newTossServer(t)
	hub := tossHub(t, s, &fakeTokens{}, fast())
	sub := hub.Open("u1")
	defer sub.Close()
	if hub.Broker() != broker.Toss {
		t.Fatalf("broker = %q", hub.Broker())
	}
	hub.Sync("u1", target(both...))

	peer := got(t, s.conns, "handshake")
	if peer.auth != "Bearer T1" {
		t.Fatalf("handshake Authorization = %q", peer.auth)
	}
	if peer.ua != httpx.UserAgent {
		t.Fatalf("handshake User-Agent = %q", peer.ua)
	}
	if d := peer.declared(t); d != declBoth {
		t.Fatalf("declared %s", d)
	}
	eventually(t, "live", func() bool { return hub.Live("u1") })
	peer.send(t, ackAll)
	peer.send(t, `{"type":"pong"}`)
	peer.send(t, `{"type":"message","topic":"orderbook:kr:005930","data":{"price":"1"}}`)
	peer.send(t, `{"type":"message","topic":"trade:kr:005930","data":{"price":"","currency":"KRW"}}`)
	peer.send(t, `not json`)
	sent := time.Now().UnixMilli()
	peer.send(t, krTrade)
	peer.send(t, usTrade)

	var out []Quote
	for len(out) < 2 {
		out = append(out, take(t, sub)...)
	}
	for i, q := range out {
		/* the time of the frame, not the trade time Toss wrote in it */
		if q.ReceivedAt < sent || q.ReceivedAt > time.Now().UnixMilli() {
			t.Fatalf("received at %d, sent at %d", q.ReceivedAt, sent)
		}
		out[i].ReceivedAt = 1
	}
	raw, _ := json.Marshal(out)
	want := `[{"stockCode":"005930","currentPrice":72000,"change":null,"changeRate":null,"currency":"KRW","time":"09:30:42","receivedAt":1},` +
		`{"stockCode":"AAPL","currentPrice":243.26,"change":null,"changeRate":null,"currency":"USD","time":"23:30:00","receivedAt":1}]`
	if string(raw) != want {
		t.Fatalf("quotes = %s", raw)
	}
}

func TestTossPingKeepsTheConnectionAndSilenceReplacesIt(t *testing.T) {
	s := newTossServer(t)
	opt := fast()
	opt.Ping, opt.Idle = 20*time.Millisecond, 150*time.Millisecond
	hub := tossHub(t, s, &fakeTokens{}, opt)
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(both...))

	peer := got(t, s.conns, "handshake")
	peer.declared(t)
	/* three PINGs answered with pong: the connection outlives Idle several times over */
	deadline := time.Now().Add(450 * time.Millisecond)
	pings := 0
	for time.Now().Before(deadline) {
		select {
		case text := <-peer.texts:
			if text == "PING" {
				pings++
				peer.send(t, `{"type":"pong"}`)
			}
		case <-s.conns:
			t.Fatal("reconnected although every PING was answered")
		case <-time.After(time.Until(deadline)):
		}
	}
	if pings < 3 {
		t.Fatalf("pings = %d", pings)
	}
	/* the server stops answering: the client closes this connection and opens another */
	again := got(t, s.conns, "reconnection after unanswered PINGs")
	peer.gone(t)
	if d := again.declared(t); d != declBoth {
		t.Fatalf("declared again %s", d)
	}
}

func TestTossDropReconnectsDeclaresAndReceivesAgain(t *testing.T) {
	s := newTossServer(t)
	tokens := &fakeTokens{}
	hub := tossHub(t, s, tokens, fast())
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(both...))

	peer := got(t, s.conns, "handshake")
	peer.declared(t)
	peer.send(t, krTrade)
	take(t, sub)
	_ = peer.ws.CloseNow()

	again := got(t, s.conns, "reconnection")
	if d := again.declared(t); d != declBoth {
		t.Fatalf("declared again %s", d)
	}
	again.send(t, usTrade)
	if out := take(t, sub); out[0].StockCode != "AAPL" {
		t.Fatalf("after reconnect = %+v", out)
	}
	if tokens.count() != 1 || again.auth != "Bearer T1" {
		t.Fatalf("a drop must reuse the cached token: issued %d, auth %q", tokens.count(), again.auth)
	}
}

func TestTossServerShutdownFrameReconnects(t *testing.T) {
	s := newTossServer(t)
	hub := tossHub(t, s, &fakeTokens{}, fast())
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(both...))
	peer := got(t, s.conns, "handshake")
	peer.declared(t)
	peer.send(t, `{"type":"error","error":{"code":"server-shutdown","message":"made up"}}`)
	peer.gone(t)
	got(t, s.conns, "reconnection after server-shutdown").declared(t)
}

func TestTossHoldingsChangeReplacesTheWholeDeclaration(t *testing.T) {
	s := newTossServer(t)
	hub := tossHub(t, s, &fakeTokens{}, fast())
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(kr("005930")...))
	peer := got(t, s.conns, "handshake")
	if d := peer.declared(t); d != `[{"type":"trade:kr","codes":["005930"]}]` {
		t.Fatalf("declared %s", d)
	}
	hub.Sync("u1", target(append(kr("005930", "000660"), Stock{Market: US, Code: "AAPL"})...))
	if d := peer.declared(t); d != `[{"type":"trade:kr","codes":["000660","005930"]},{"type":"trade:us","codes":["AAPL"]}]` {
		t.Fatalf("after buying %s", d)
	}
	/* Toss refused one: it is left out of the next declaration */
	peer.send(t, `{"type":"subscriptions","subscribed":["trade:kr:005930","trade:us:AAPL"],"rejected":[{"target":"trade:kr:000660","code":"stock-not-found","message":"made up"}]}`)
	time.Sleep(30 * time.Millisecond)
	hub.Sync("u1", target(append(kr("000660"), Stock{Market: US, Code: "AAPL"})...))
	if d := peer.declared(t); d != `[{"type":"trade:us","codes":["AAPL"]}]` {
		t.Fatalf("after selling %s", d)
	}
	hub.Sync("u1", target())
	if d := peer.declared(t); d != `[]` {
		t.Fatalf("after selling everything %s", d)
	}
}

func TestTossConnectionClosesWithTheLastStream(t *testing.T) {
	s := newTossServer(t)
	hub := tossHub(t, s, &fakeTokens{}, fast())
	tab1, tab2 := hub.Open("u1"), hub.Open("u1")
	hub.Sync("u1", target(both...))
	peer := got(t, s.conns, "handshake")
	peer.declared(t)

	tab1.Close()
	none(t, peer.texts, 60*time.Millisecond, "frame or close while a stream is open")
	tab2.Close()
	peer.gone(t)
	none(t, s.conns, 60*time.Millisecond, "reconnection after the last stream closed")
	if len(s.handshakes()) != 1 {
		t.Fatalf("handshakes = %d", len(s.handshakes()))
	}
}

func TestTossRejectedTokenIsReissuedOnce(t *testing.T) {
	s := newTossServer(t)
	s.refuse = func(auth string) int {
		if auth == "Bearer T1" {
			return http.StatusUnauthorized
		}
		return 0
	}
	tokens := &fakeTokens{}
	hub := tossHub(t, s, tokens, fast())
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(both...))

	peer := got(t, s.conns, "handshake with the new token")
	if peer.auth != "Bearer T2" || tokens.count() != 2 || fmt.Sprint(tokens.dropped) != "[T1]" {
		t.Fatalf("auth %q, issued %d, dropped %v", peer.auth, tokens.count(), tokens.dropped)
	}
}

func TestTossTokenRefusedTwiceWaitsTheLongestGap(t *testing.T) {
	s := newTossServer(t)
	s.refuse = func(string) int { return http.StatusUnauthorized }
	tokens := &fakeTokens{}
	opt := fast()
	opt.MaxBackoff = 400 * time.Millisecond
	hub := tossHub(t, s, tokens, opt)
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(both...))

	eventually(t, "two handshakes", func() bool { return len(s.handshakes()) >= 2 })
	time.Sleep(200 * time.Millisecond)
	if n := len(s.handshakes()); n != 2 {
		t.Fatalf("%d handshakes within half the longest gap, want 2 (one reissue only)", n)
	}
	if hub.Live("u1") {
		t.Fatal("live without a connection")
	}
}

func TestTossAuthRevokedDropsTheTokenAndReconnectsWithANewOne(t *testing.T) {
	s := newTossServer(t)
	tokens := &fakeTokens{}
	hub := tossHub(t, s, tokens, fast())
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(both...))
	peer := got(t, s.conns, "handshake")
	peer.declared(t)
	peer.send(t, `{"type":"error","error":{"code":"auth-revoked","message":"token is no longer valid"}}`)
	_ = peer.ws.CloseNow()

	again := got(t, s.conns, "reconnection with a new token")
	if again.auth != "Bearer T2" || fmt.Sprint(tokens.dropped) != "[T1]" {
		t.Fatalf("auth %q, dropped %v", again.auth, tokens.dropped)
	}
	if d := again.declared(t); d != declBoth {
		t.Fatalf("declared again %s", d)
	}
}

func TestTossRefusedKeyRetriesOnlyAtTheLongestGap(t *testing.T) {
	s := newTossServer(t)
	tokens := &fakeTokens{err: &broker.APIError{Broker: broker.Toss, Step: "토큰 발급", Kind: broker.FailAuth, Detail: "HTTP 403"}}
	opt := fast()
	opt.MaxBackoff = 400 * time.Millisecond
	hub := tossHub(t, s, tokens, opt)
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(both...))

	eventually(t, "first token request", func() bool { return tokens.count() >= 1 })
	time.Sleep(200 * time.Millisecond)
	if n := tokens.count(); n != 1 {
		t.Fatalf("%d token requests within half the longest gap, want 1", n)
	}
	if len(s.handshakes()) != 0 || hub.Live("u1") {
		t.Fatal("dialed or live without a token")
	}
	eventually(t, "second token request", func() bool { return tokens.count() >= 2 })
}

func TestTossForbiddenAddressIsHeld(t *testing.T) {
	s := newTossServer(t)
	s.refuse = func(string) int { return http.StatusForbidden }
	tokens := &fakeTokens{}
	_, err := NewTossFeed(tokens, s.url()).Connect(context.Background(), someKey)
	if f := failure(err, ""); err == nil || f.Kind != kindForbidden || !f.Hold || len(tokens.dropped) != 0 {
		t.Fatalf("err = %v, dropped %v", err, tokens.dropped)
	}
}

func TestTossTokenNeverGoesOutInTheClear(t *testing.T) {
	for url, ok := range map[string]bool{
		"wss://openapi-ws.tossinvest.com/ws/v1":         true,
		"ws://localhost:9000/ws/v1":                     true,
		"ws://127.0.0.1:9000/ws/v1":                     true,
		"ws://[::1]:9000/ws/v1":                         true,
		"ws://openapi-ws.tossinvest.com/ws/v1":          false,
		"ws://10.0.0.7:9000/ws/v1":                      false,
		"wss://someone@openapi-ws.tossinvest.com/ws/v1": false,
		"ws://someone:word@localhost:9000/ws/v1":        false,
		"http://localhost:9000/ws/v1":                   false,
		"":                                              false,
		"::":                                            false,
	} {
		if secure(url) != ok {
			t.Errorf("secure(%q) = %v", url, !ok)
		}
	}
	tokens := &fakeTokens{}
	_, err := NewTossFeed(tokens, "ws://example.invalid/ws/v1").Connect(context.Background(), someKey)
	if f := failure(err, ""); err == nil || f.Kind != kindInsecureURL || !f.Hold || tokens.count() != 0 {
		t.Fatalf("err = %v, token requests %d", err, tokens.count())
	}
}

func TestTossFailureKindsCarryNoServerText(t *testing.T) {
	s := newTossServer(t)
	feed := NewTossFeed(&fakeTokens{}, s.url())
	conn, err := feed.Connect(context.Background(), someKey)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	peer := got(t, s.conns, "handshake")
	peer.send(t, `{"type":"error","error":{"code":"made-up-secret-looking-code","message":"Bearer T1"}}`)
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	_, err = conn.Recv(ctx)
	if err == nil || err.Error() != "quote feed: "+kindServerError {
		t.Fatalf("err = %v", err)
	}
}

/*
A refused key is held by the token cache for its pause (broker.TossClient). The quote connection
retries through that same cache, so its retries inside the pause never reach Toss again.
*/
func TestTossRefusedKeyRetriesStayInsideTheTokenPause(t *testing.T) {
	var mu sync.Mutex
	issues := 0
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		issues++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"access_denied"}`))
	}))
	t.Cleanup(api.Close)
	paths := &broker.Paths{}
	paths.Load(broker.DefaultConfigs)
	client := broker.NewTossClient(api.URL, paths)

	s := newTossServer(t)
	feed := NewTossFeed(client, s.url())
	for i := 0; i < 3; i++ {
		_, err := feed.Connect(context.Background(), someKey)
		if f := failure(err, ""); f.Kind != kindToken || !f.Hold {
			t.Fatalf("connect %d = %+v, want a held token failure", i, f)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if issues != 1 || len(s.handshakes()) != 0 {
		t.Fatalf("%d token requests and %d handshakes, want 1 and 0", issues, len(s.handshakes()))
	}
}
