package quote

import (
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

/*
The wait for the next Declare ends at the very moment the holdings change again, and they change
once more while that Declare is going out. Whichever the connection sees first, one Declare a
second goes out and the last holdings are the ones declared in the end. The clock is synctest's.
*/
func TestDeclareGoesOutOnceASecondWhenTheWaitAndAChangeComeTogether(t *testing.T) {
	for i := range 40 {
		synctest.Test(t, func(t *testing.T) {
			feed := newFakeFeed()
			var hub *Hub
			var once sync.Once
			feed.prepare = func(c *fakeConn) {
				/* the keep-alive holds the connection's goroutine from 0.9s to 1.1s, so the wait
				   (over at 1.0s) and the change (made at 1.0s) are both there when it looks again */
				c.onPing = func() { time.Sleep(200 * time.Millisecond) }
				c.onDeclare = func() {
					c.mu.Lock()
					second := len(c.declaredAt) == 2
					c.mu.Unlock()
					if second {
						once.Do(func() { hub.Sync("u1", target(kr("000004")...)) })
					}
				}
			}
			hub = NewHub(feed, Options{Enabled: true, Declare: time.Second, Ping: 900 * time.Millisecond, Idle: time.Hour})
			defer hub.Close()
			sub := hub.Open("u1")
			defer sub.Close()

			hub.Sync("u1", target(kr("000001")...))
			synctest.Wait()
			conn := <-feed.conns
			time.Sleep(400 * time.Millisecond)
			hub.Sync("u1", target(kr("000002")...))
			time.Sleep(600 * time.Millisecond)
			hub.Sync("u1", target(kr("000003")...))
			time.Sleep(5 * time.Second)
			synctest.Wait()

			conn.mu.Lock()
			at := append([]time.Time(nil), conn.declaredAt...)
			conn.mu.Unlock()
			for n := 1; n < len(at); n++ {
				if gap := at[n].Sub(at[n-1]); gap < time.Second {
					t.Fatalf("run %d: declares %d and %d are %s apart, want at least 1s", i, n-1, n, gap)
				}
			}
			var last []Stock
			for len(conn.declared) > 0 {
				last = <-conn.declared
			}
			if fmt.Sprint(last) != fmt.Sprint(kr("000004")) {
				t.Fatalf("run %d: last declared %v, want the newest holdings", i, last)
			}
		})
	}
}
