package live

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

/* The Redis transport against an in-process Redis: a payload reaches every listener, and a reconnect is reported. */
func TestRedisTransportDeliversAndReportsAReconnect(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()
	tr := NewRedisTransport(rdb)

	var mu sync.Mutex
	got := map[string][]string{}
	lost := map[string]int{}
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for _, name := range []string{"pod-1", "pod-2"} {
		wg.Go(func() {
			tr.Listen(ctx, func(p string) {
				mu.Lock()
				got[name] = append(got[name], p)
				mu.Unlock()
			}, func() {
				mu.Lock()
				lost[name]++
				mu.Unlock()
			})
		})
	}
	read := func(f func() bool) func() bool {
		return func() bool {
			mu.Lock()
			defer mu.Unlock()
			return f()
		}
	}
	waitFor(t, "both pods to subscribe", func() bool { return mr.PubSubNumSub(Channel)[Channel] == 2 })
	if err := tr.Publish(ctx, "one"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the payload on both pods", read(func() bool {
		return len(got["pod-1"]) == 1 && len(got["pod-2"]) == 1 && got["pod-1"][0] == "one" && got["pod-2"][0] == "one"
	}))
	if read(func() bool { return lost["pod-1"]+lost["pod-2"] != 0 })() {
		t.Fatal("the first subscription is not a reconnect")
	}

	/* Redis goes away and comes back: the listeners subscribe again by themselves and say that there was a gap. */
	mr.Close()
	if err := tr.Publish(ctx, "into the gap"); err == nil {
		t.Fatal("publishing while Redis is down must fail")
	}
	if err := mr.Restart(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for !read(func() bool { return lost["pod-1"] >= 1 && lost["pod-2"] >= 1 })() {
		if time.Now().After(deadline) {
			t.Fatalf("no reconnect reported: %v", lost)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := tr.Publish(ctx, "two"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a payload after the reconnect", read(func() bool {
		return len(got["pod-1"]) == 2 && len(got["pod-2"]) == 2 && got["pod-1"][1] == "two"
	}))

	cancel()
	wg.Wait()
}
