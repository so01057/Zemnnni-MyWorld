package quote

import (
	"testing"
	"testing/synctest"
	"time"
)

/* follow opens a stream of a hub over a fake feed and gives its connection */
func follow(t *testing.T, opt Options) (*Subscription, *fakeConn, func()) {
	t.Helper()
	feed := newFakeFeed()
	hub := NewHub(feed, opt)
	sub := hub.Open("u1")
	hub.Sync("u1", target(kr("005930")...))
	conn := <-feed.conns
	<-conn.declared
	return sub, conn, func() {
		sub.Close()
		hub.Close()
	}
}

func TestQuoteHeldBackKeepsTheTimeItWasReceived(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		opt := fast()
		opt.Every = time.Second
		sub, conn, end := follow(t, opt)
		defer end()
		start := time.Now().UnixMilli()
		conn.frames <- Frame{Quotes: []Quote{price("005930", "70000")}}
		synctest.Wait()
		if out, _ := sub.Take(); len(out) != 1 || out[0].ReceivedAt != start {
			t.Fatalf("first = %+v, received at %d", out, start)
		}
		time.Sleep(300 * time.Millisecond)
		conn.frames <- Frame{Quotes: []Quote{price("005930", "70100")}}
		synctest.Wait()
		out, wait := sub.Take()
		if len(out) != 0 || wait != 700*time.Millisecond {
			t.Fatalf("within the second = %+v, wait %s", out, wait)
		}
		time.Sleep(wait)
		if out, _ = sub.Take(); len(out) != 1 || out[0].ReceivedAt != start+300 {
			t.Fatalf("after the second = %+v, received at %d", out, start+300)
		}
	})
}

func TestQuoteThatWaitedToBeHandledKeepsTheTimeItWasReceived(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		opt := fast()
		var told []int64
		/* handling a quote takes two seconds, so the second one waits */
		opt.OnQuote = func(_ string, q Quote) {
			told = append(told, q.ReceivedAt)
			time.Sleep(2 * time.Second)
		}
		_, conn, end := follow(t, opt)
		defer end()
		start := time.Now().UnixMilli()
		conn.frames <- Frame{Quotes: []Quote{price("005930", "70000")}}
		time.Sleep(time.Second)
		conn.frames <- Frame{Quotes: []Quote{price("005930", "70100")}}
		time.Sleep(4 * time.Second)
		synctest.Wait()
		if len(told) != 2 || told[0] != start || told[1] != start+1000 {
			t.Fatalf("told %v, received at %d and %d", told, start, start+1000)
		}
	})
}
