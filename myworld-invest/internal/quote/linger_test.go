package quote

import (
	"testing"
	"time"
)

func TestConnectionOutlivesTheLastStreamByLingerAndAStreamInTimeTakesItOver(t *testing.T) {
	feed := newFakeFeed()
	opt := fast()
	opt.Linger = 150 * time.Millisecond
	hub := NewHub(feed, opt)
	defer hub.Close()
	sub := hub.Open("u1")
	hub.Sync("u1", target(kr("005930")...))
	conn := got(t, feed.conns, "connection")
	got(t, conn.declared, "declare")

	/* a stream that comes back within Linger finds the connection, also after several rounds */
	for range 3 {
		sub.Close()
		sub.Close()
		none(t, conn.closed, 40*time.Millisecond, "close within Linger")
		sub = hub.Open("u1")
	}
	none(t, conn.closed, 250*time.Millisecond, "close by an old wait while a stream is open")
	conn.frames <- Frame{Quotes: []Quote{price("005930", "72000")}}
	if out := take(t, sub); out[0].StockCode != "005930" {
		t.Fatalf("quotes on the stream that took over = %+v", out)
	}
	if dials, open, _ := feed.counts(); dials != 1 || open != 1 {
		t.Fatalf("connections made %d, up %d, want 1 and 1", dials, open)
	}

	sub.Close()
	got(t, conn.closed, "close once Linger passed with no stream")
	eventually(t, "no connection left", func() bool { _, open, _ := feed.counts(); return open == 0 })
	if hub.Live("u1") {
		t.Fatal("live with no stream and no connection")
	}
}

func TestStreamsOpenedAndClosedOverAndOverNeverHoldTwoConnectionsOfAUser(t *testing.T) {
	const rounds = 150
	feed := newFakeFeed()
	/* nobody takes the connections here: room for one a round, or Connect would wait for ever */
	feed.conns = make(chan *fakeConn, rounds)
	/* closing takes a while, as a goodbye over the network does */
	feed.prepare = func(c *fakeConn) { c.closeDelay = 3 * time.Millisecond }
	opt := fast()
	opt.Linger = time.Millisecond
	hub := NewHub(feed, opt)
	defer hub.Close()
	for i := range rounds {
		a, b := hub.Open("u1"), hub.Open("u1")
		hub.Sync("u1", target(kr("005930")...))
		time.Sleep(time.Duration(i%5) * time.Millisecond)
		a.Close()
		b.Close()
		time.Sleep(time.Duration(i%3) * time.Millisecond)
	}
	eventually(t, "no connection left", func() bool { _, open, _ := feed.counts(); return open == 0 })
	dials, _, peak := feed.counts()
	if dials < 2 {
		t.Fatalf("%d connections made: the streams never outlived Linger, so nothing was tested", dials)
	}
	if peak != 1 {
		t.Fatalf("%d connections of one user were up at once, want 1", peak)
	}
}
