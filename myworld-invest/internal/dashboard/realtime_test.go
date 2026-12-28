package dashboard

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/quote"
)

/* feed is a quote.Feed with no network. Its key is a Toss key, as in production. */
type feed struct {
	conns chan *feedConn
	/* gate, when set, holds every Connect until it is closed */
	gate chan struct{}
}

func (f *feed) Broker() string { return broker.Toss }

func (f *feed) Connect(ctx context.Context, _ quote.Credential) (quote.Conn, error) {
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	c := &feedConn{declared: make(chan []quote.Stock, 16), frames: make(chan quote.Frame, 16), closed: make(chan struct{})}
	f.conns <- c
	return c, nil
}

type feedConn struct {
	declared chan []quote.Stock
	frames   chan quote.Frame
	closed   chan struct{}
}

func (c *feedConn) Declare(_ context.Context, stocks []quote.Stock) error {
	c.declared <- stocks
	return nil
}
func (c *feedConn) Ping(context.Context) error { return nil }
func (c *feedConn) Recv(ctx context.Context) (quote.Frame, error) {
	select {
	case f := <-c.frames:
		return f, nil
	case <-c.closed:
		return quote.Frame{}, errors.New("closed")
	case <-ctx.Done():
		return quote.Frame{}, ctx.Err()
	}
}
func (c *feedConn) Close() error {
	select {
	case <-c.closed:
	default:
		close(c.closed)
	}
	return nil
}

func within[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

/*
holdings is a user with a KIS account holding two domestic stocks (one twice over accounts),

	a Toss account holding a domestic and a US stock, and a Kiwoom account that fails.
*/
func holdings() (fakeKeys, *broker.Clients) {
	kis := &fakeClient{code: "KIS", bal: broker.Balance{TotalEvaluationAmount: n("300"), Positions: []broker.Position{
		{StockCode: "005930", Quantity: jv.FromInt(1), EvaluationAmount: n("100")},
		{StockCode: "0101N0", Quantity: jv.FromInt(1), EvaluationAmount: n("100")},
		{StockCode: "KR7005930003", Quantity: jv.FromInt(1), EvaluationAmount: n("100")},
	}}}
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("200"), Positions: []broker.Position{
		{StockCode: "005930", Currency: s("KRW"), Quantity: jv.FromInt(2), EvaluationAmount: n("100")},
		{StockCode: "AAPL", Currency: s("USD"), Quantity: jv.FromInt(1), EvaluationAmount: n("1"), EvaluationAmountKrw: n("100")},
	}}}
	kiwoom := &fakeClient{code: "KIWOOM", err: errors.New("timeout")}
	keys := fakeKeys{key("k1", "KIS", "", false), key("k2", "TOSS", "", false), key("k3", "KIWOOM", "", false), key("k4", "TOSS", "", false)}
	keys[1].AppKey, keys[1].AppSecret = "test-toss-key", "test-toss-secret"
	return keys, broker.NewClients(kis, toss, kiwoom)
}

func TestSnapshotTellsWhichKeyAndStocksToFollow(t *testing.T) {
	keys, clients := holdings()
	_, target, err := NewService(keys, clients).Snapshot(context.Background(), "u1", broker.Toss)
	if err != nil {
		t.Fatal(err)
	}
	if target.AppKey != "test-toss-key" || target.AppSecret != "test-toss-secret" {
		t.Fatalf("key = %+v, want the first Toss key", target.Credential)
	}
	/* k4 is a second Toss account with the same holdings; a code that is not a 6-character
	   Korean code is left to the periodic round */
	got := map[quote.Stock]bool{}
	for _, st := range target.Stocks {
		got[st] = true
	}
	want := []quote.Stock{{Market: quote.KR, Code: "005930"}, {Market: quote.KR, Code: "0101N0"}, {Market: quote.US, Code: "AAPL"}}
	if len(target.Stocks) != len(want) {
		t.Fatalf("stocks = %v", target.Stocks)
	}
	for _, st := range want {
		if !got[st] {
			t.Errorf("%v missing in %v", st, target.Stocks)
		}
	}
	if target.Complete {
		t.Error("a round with a failed account must not be complete")
	}

	/* no key of the feed's broker: nothing to connect with */
	_, none, err := NewService(keys, clients).Snapshot(context.Background(), "u1", "")
	if err != nil || none.AppKey != "" {
		t.Fatalf("without a feed: %+v %v", none.Credential, err)
	}
	only := fakeKeys{key("k1", "KIS", "", false)}
	_, all, _ := NewService(only, clients).Snapshot(context.Background(), "u1", broker.Toss)
	if all.AppKey != "" || !all.Complete || len(all.Stocks) != 2 {
		t.Fatalf("KIS only: %+v", all)
	}
}

func TestStreamSendsQuotesBetweenRoundsAndSaysRealtime(t *testing.T) {
	keys, clients := holdings()
	/* the connection waits until the first round is read: that round asks whether it is up, and
	   would say so if the dial happened to finish first */
	f := &feed{conns: make(chan *feedConn, 4), gate: make(chan struct{})}
	hub := quote.NewHub(f, quote.Options{Enabled: true, Linger: 20 * time.Millisecond})
	defer hub.Close()
	h := NewHandler(NewService(keys, clients), hub, nil)
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	h.Routes(r)
	srv := httptest.NewServer(r)
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/invest/dashboard/stream?interval=300", nil)
	req.Header.Set(authheader.HeaderUserID, "u1")
	req.Header.Set(authheader.HeaderUserRole, "USER")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	events := make(chan string, 8)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		var event []string
		for sc.Scan() {
			if sc.Text() == "" {
				events <- strings.Join(event, "\n")
				event = nil
				continue
			}
			if sc.Text() == ":" {
				/* a comment line and the empty one that ends it */
				sc.Scan()
				continue
			}
			event = append(event, sc.Text())
		}
	}()

	first := within(t, events, "the first round")
	if !strings.HasPrefix(first, "event:dashboard\n") || !strings.Contains(first, `"realtime":false`) {
		t.Fatalf("first round = %q", first)
	}
	close(f.gate)
	conn := within(t, f.conns, "the quote connection")
	if d := within(t, conn.declared, "the declaration"); len(d) != 3 {
		t.Fatalf("declared %v", d)
	}
	sent := time.Now().UnixMilli()
	conn.frames <- quote.Frame{Quotes: []quote.Quote{{Market: quote.KR, StockCode: "005930", CurrentPrice: jv.ToDecimal("72000"), Currency: "KRW", Time: "09:30:42"}}}
	e := within(t, events, "the quote")
	fields, at, _ := strings.Cut(e, `,"receivedAt":`)
	if fields != "event:quote\ndata:"+
		`{"stockCode":"005930","currentPrice":72000,"change":null,"changeRate":null,"currency":"KRW","time":"09:30:42"` {
		t.Fatalf("quote event = %q", e)
	}
	if ms, err := strconv.ParseInt(strings.TrimSuffix(at, "}"), 10, 64); err != nil || ms < sent || ms > time.Now().UnixMilli() {
		t.Fatalf("quote event = %q, sent at %d", e, sent)
	}

	/* the next round says realtime while the connection is up */
	deadline := time.Now().Add(3 * time.Second)
	for !hub.Live("u1") {
		if time.Now().After(deadline) {
			t.Fatal("the connection never came up")
		}
		time.Sleep(2 * time.Millisecond)
	}
	if round := string(h.round(context.Background(), "u1").events); !strings.Contains(round, `"realtime":true`) {
		t.Fatalf("round while live = %q", round)
	}
	/* the one-off GET never does */
	res, _ := h.svc.Build(context.Background(), "u1")
	if res.Realtime {
		t.Fatal("Build said realtime")
	}

	cancel()
	within(t, conn.closed, "the connection to close with the stream")
}

func TestStreamWithoutRealtimeStillSendsRounds(t *testing.T) {
	keys, clients := holdings()
	for name, hub := range map[string]*quote.Hub{"nil hub": nil, "disabled hub": quote.NewHub(&feed{conns: make(chan *feedConn, 1)}, quote.Options{})} {
		h := NewHandler(NewService(keys, clients), hub, nil)
		round := string(h.round(context.Background(), "u1").events)
		if !strings.HasPrefix(round, "event:dashboard\n") || !strings.Contains(round, `"realtime":false`) {
			t.Fatalf("%s: round = %q", name, round)
		}
		sub := hub.Open("u1")
		if out, _ := sub.Take(); len(out) != 0 {
			t.Fatalf("%s: quotes = %v", name, out)
		}
		sub.Close()
	}
	if got := fmt.Sprint(domestic("005930"), domestic("0101N0"), domestic("AAPL"), domestic("00593"), domestic("00593a")); got != "true true false false false" {
		t.Fatalf("domestic = %s", got)
	}
}
