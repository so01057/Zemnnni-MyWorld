package quote

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestIdleLimitFollowsThePing(t *testing.T) {
	for ping, want := range map[time.Duration]time.Duration{0: 75 * time.Second, 30 * time.Second: 45 * time.Second} {
		if got := (Options{Ping: ping}).withDefaults(); got.Idle != want {
			t.Errorf("ping %s: idle %s, want %s", ping, got.Idle, want)
		}
	}
}

/*
	frozen passes the bytes of one connection on until freeze is closed, then lets nothing through:

a network that died without a word.
*/
func frozen(t *testing.T, backend string, freeze <-chan struct{}) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for first := true; ; first = false {
			in, err := l.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", backend)
			if err != nil {
				_ = in.Close()
				continue
			}
			t.Cleanup(func() { _, _ = in.Close(), out.Close() })
			stops := first
			pass := func(to io.Writer, from io.Reader) {
				buf := make([]byte, 4096)
				for {
					n, err := from.Read(buf)
					if err != nil {
						return
					}
					if stops {
						select {
						case <-freeze:
							continue
						default:
						}
					}
					if _, err := to.Write(buf[:n]); err != nil {
						return
					}
				}
			}
			go pass(out, in)
			go pass(in, out)
		}
	}()
	return l.Addr().String()
}

/*
The websocket library waits seconds for the other end to answer a goodbye. A connection that went
silent is dropped without that wait, so the prices are back at once.
*/
func TestSilentTossConnectionIsDroppedAtOnceAndMadeAgain(t *testing.T) {
	s := newTossServer(t)
	freeze := make(chan struct{})
	addr := frozen(t, strings.TrimPrefix(s.srv.URL, "http://"), freeze)
	opt := fast()
	opt.Ping, opt.Idle = 20*time.Millisecond, 200*time.Millisecond
	hub := NewHub(NewTossFeed(&fakeTokens{}, "ws://"+addr+"/ws/v1"), opt)
	t.Cleanup(hub.Close)
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(both...))
	peer := got(t, s.conns, "handshake")
	peer.declared(t)

	at := time.Now()
	close(freeze)
	again := got(t, s.conns, "a new connection")
	if took := time.Since(at); took > 2*time.Second {
		t.Fatalf("the new connection took %s", took)
	}
	if d := again.declared(t); d != declBoth {
		t.Fatalf("declared again %s", d)
	}
	again.send(t, krTrade)
	if out := take(t, sub); out[0].CurrentPrice.String() != "72000" {
		t.Fatalf("quotes = %+v", out)
	}
}

func TestTossFrameOverTheLimitDropsTheConnectionAndQuotesComeBack(t *testing.T) {
	s := newTossServer(t)
	hub := tossHub(t, s, &fakeTokens{}, fast())
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(both...))
	peer := got(t, s.conns, "handshake")
	peer.declared(t)
	/* a frame just inside the limit is read like any other */
	padded := strings.TrimSuffix(krTrade, "}") + `,"pad":"`
	peer.send(t, padded+strings.Repeat("x", tossReadLimit-len(padded)-2)+`"}`)
	if out := take(t, sub); out[0].CurrentPrice.String() != "72000" {
		t.Fatalf("quotes = %+v", out)
	}

	at := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	/* the client hangs up in the middle of it, so the write may fail */
	_ = peer.ws.Write(ctx, websocket.MessageText, []byte(strings.Repeat("x", tossReadLimit+1)))
	again := got(t, s.conns, "a new connection")
	if took := time.Since(at); took > 2*time.Second {
		t.Fatalf("the new connection took %s", took)
	}
	again.declared(t)
	again.send(t, usTrade)
	if out := take(t, sub); out[0].StockCode != "AAPL" {
		t.Fatalf("quotes = %+v", out)
	}
}

func TestQuotesAreToldBesideTheStreams(t *testing.T) {
	feed, told := newFakeFeed(), make(chan string, 4)
	opt := fast()
	opt.OnQuote = func(userID string, q Quote) { told <- userID + " " + q.StockCode + " " + q.CurrentPrice.String() }
	hub := NewHub(feed, opt)
	defer hub.Close()
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(kr("005930")...))
	conn := got(t, feed.conns, "connection")
	got(t, conn.declared, "declare")
	/* a stock that is not followed is told nobody */
	conn.frames <- Frame{Quotes: []Quote{price("000660", "1"), price("005930", "72000")}}
	if q := got(t, told, "the quote"); q != "u1 005930 72000" {
		t.Fatalf("told %q", q)
	}
}
