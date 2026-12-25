package quote

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

func TestQuoteOfAStockNotDeclaredIsDropped(t *testing.T) {
	feed := newFakeFeed()
	hub := NewHub(feed, fast())
	defer hub.Close()
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(kr("005930", "000660")...))
	conn := got(t, feed.conns, "connection")
	got(t, conn.declared, "declare")

	us := price("005930", "71000")
	us.Market = US
	conn.frames <- Frame{Quotes: []Quote{price("035420", "210000"), us, price("", "100"), price("005930", "72000")}}
	if out := take(t, sub); len(out) != 1 || out[0].StockCode != "005930" || out[0].CurrentPrice.String() != "72000" {
		t.Fatalf("quotes = %+v", out)
	}

	/* a stock sold is no longer declared, so its late quotes are dropped too */
	hub.Sync("u1", target(kr("000660")...))
	got(t, conn.declared, "declare after selling")
	conn.frames <- Frame{Quotes: []Quote{price("005930", "73000"), price("000660", "190000")}}
	if out := take(t, sub); len(out) != 1 || out[0].StockCode != "000660" {
		t.Fatalf("quotes after selling = %+v", out)
	}
}

func TestQuoteWithAnImpossiblePriceIsDropped(t *testing.T) {
	for _, c := range []struct {
		market, price string
		ok            bool
	}{
		{KR, "72000", true},
		{KR, "7.2e4", true},
		{KR, "100000000", true},
		{US, "243.26", true},
		{US, "0.0001", true},
		{US, "10000000", true},
		{KR, "100000001", false},
		{KR, "100000000.01", false},
		{US, "10000000.01", false},
		{KR, "0", false},
		{KR, "0.00", false},
		{KR, "-72000", false},
		{KR, "1e9", false},
		{KR, "1e10", false},
		{KR, "1e2000000000", false},
		{US, "1e-2000000000", false},
		{US, "0.00000000001", false},
		{KR, "NaN", false},
		{KR, "Infinity", false},
		{KR, "", false},
		{"jp", "72000", false},
		{"", "72000", false},
	} {
		q := Quote{Market: c.market, StockCode: "005930", CurrentPrice: jv.ToDecimal(c.price)}
		if plausible(q) != c.ok {
			t.Errorf("plausible(%s %q) = %v", c.market, c.price, !c.ok)
		}
	}

	feed := newFakeFeed()
	hub := NewHub(feed, fast())
	defer hub.Close()
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(kr("005930", "000660")...))
	conn := got(t, feed.conns, "connection")
	got(t, conn.declared, "declare")
	conn.frames <- Frame{Quotes: []Quote{price("005930", "100000001"), price("005930", "-1"), price("005930", "1e2000000000"), price("000660", "190000")}}
	if out := take(t, sub); len(out) != 1 || out[0].StockCode != "000660" {
		t.Fatalf("quotes = %+v", out)
	}
}

func TestDeclaresAreSpacedAndCarryTheLastSet(t *testing.T) {
	const gap = 200 * time.Millisecond
	feed := newFakeFeed()
	opt := fast()
	opt.Declare = gap
	hub := NewHub(feed, opt)
	defer hub.Close()
	for range 3 {
		defer hub.Open("u1").Close()
	}
	hub.Sync("u1", target(kr("005930")...))
	conn := got(t, feed.conns, "connection")
	got(t, conn.declared, "first declare")
	first := time.Now()

	/* holdings that change many times within the gap go out once, as they stand at the end */
	for i := range 20 {
		hub.Sync("u1", target(kr("005930", fmt.Sprintf("%06d", i))...))
		time.Sleep(2 * time.Millisecond)
	}
	hub.Sync("u1", target(kr("000660", "035420")...))
	d := got(t, conn.declared, "declare after the gap")
	if since := time.Since(first); since < gap-20*time.Millisecond {
		t.Fatalf("second declare came %v after the first, under the gap %v", since, gap)
	}
	if fmt.Sprint(d) != fmt.Sprint(kr("000660", "035420")) {
		t.Fatalf("declared %v, not the last set", d)
	}
	none(t, conn.declared, gap+50*time.Millisecond, "declare with nothing left to say")

	/* a steady stream of changes stays at one Declare a gap */
	start, sent := time.Now(), 0
	for i := 0; time.Since(start) < 3*gap; i++ {
		hub.Sync("u1", target(kr(fmt.Sprintf("%06d", i))...))
		time.Sleep(5 * time.Millisecond)
		for len(conn.declared) > 0 {
			<-conn.declared
			sent++
		}
	}
	if sent > 4 {
		t.Fatalf("%d declares in %v with a gap of %v", sent, 3*gap, gap)
	}
	none(t, feed.conns, 30*time.Millisecond, "reconnection")
}

func TestTossHandshakeFollowsNoRedirect(t *testing.T) {
	elsewhere := newTossServer(t)
	var asked atomic.Int32
	here := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		http.Redirect(w, r, elsewhere.srv.URL+"/ws/v1", http.StatusFound)
	}))
	t.Cleanup(here.Close)

	feed := NewTossFeed(&fakeTokens{}, "ws"+strings.TrimPrefix(here.URL, "http")+"/ws/v1")
	_, err := feed.Connect(context.Background(), someKey)
	if f := failure(err, ""); err == nil || f.Kind != kindDial || f.Hold {
		t.Fatalf("err = %v", err)
	}

	/* the hub treats it as any failed connection: it retries, and the stream stays not live */
	hub := NewHub(feed, fast())
	t.Cleanup(hub.Close)
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(both...))
	eventually(t, "retries", func() bool { return asked.Load() >= 3 })
	if hub.Live("u1") {
		t.Fatal("live on a redirect")
	}
	if n := len(elsewhere.handshakes()); n != 0 {
		t.Fatalf("%d handshakes reached the redirect target", n)
	}
}

func TestTossTradeOutsideTheDeclarationOrOverTheCapIsDropped(t *testing.T) {
	s := newTossServer(t)
	hub := tossHub(t, s, &fakeTokens{}, fast())
	sub := hub.Open("u1")
	defer sub.Close()
	hub.Sync("u1", target(both...))
	peer := got(t, s.conns, "handshake")
	peer.declared(t)
	peer.send(t, `{"type":"message","topic":"trade:kr:000660","data":{"price":"190000","currency":"KRW"}}`)
	peer.send(t, `{"type":"message","topic":"trade:us:005930","data":{"price":"50","currency":"USD"}}`)
	peer.send(t, `{"type":"message","topic":"trade:kr:005930","data":{"price":"1e2000000000","currency":"KRW"}}`)
	peer.send(t, `{"type":"message","topic":"trade:kr:005930","data":{"price":"100000001","currency":"KRW"}}`)
	peer.send(t, `{"type":"message","topic":"trade:kr:005930","data":{"price":-72000,"currency":"KRW"}}`)
	peer.send(t, `{"type":"message","topic":"trade:us:AAPL","data":{"price":"10000000.01","currency":"USD"}}`)
	peer.send(t, usTrade)
	if out := take(t, sub); len(out) != 1 || out[0].StockCode != "AAPL" || out[0].CurrentPrice.String() != "243.26" {
		t.Fatalf("quotes = %+v", out)
	}
	none(t, sub.Ready(), 50*time.Millisecond, "another quote")
}
