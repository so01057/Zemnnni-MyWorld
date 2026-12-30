package live

import (
	"context"
	"fmt"
	"math"
	"net"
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

/* The logout times against an in-process Redis, in the key and the value form auth writes and the gateway reads. */
func TestRedisLogoutsReadsWhatAuthWrote(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()
	logouts := NewRedisLogouts(rdb)
	ctx := context.Background()

	/* More users than one MGET takes, so the batches are joined. Two of them logged out, one in each batch. */
	users := []string{userA, userB, "test-user-broken"}
	for i := range logoutBatch + 10 {
		users = append(users, fmt.Sprintf("test-user-%04d", i))
	}
	last := users[len(users)-1]
	for key, value := range map[string]string{
		"auth:logout:" + userA:            "1700000000123",
		"auth:logout:" + last:             "1700000000456",
		"auth:logout:test-user-broken":    "not-a-number",
		"auth:logout:test-user-not-asked": "1700000000789",
	} {
		if err := mr.Set(key, value); err != nil {
			t.Fatal(err)
		}
	}
	got, err := logouts.LoggedOutAt(ctx, users)
	if err != nil {
		t.Fatal(err)
	}
	/* A value that is not a number: the gateway cannot pass that user either, so it counts as logged out. */
	want := map[string]int64{userA: 1700000000123, last: 1700000000456, "test-user-broken": math.MaxInt64}
	if len(got) != len(want) {
		t.Fatalf("logouts = %v", got)
	}
	for user, at := range want {
		if got[user] != at {
			t.Fatalf("%s = %d, want %d", user, got[user], at)
		}
	}

	if got, err := logouts.LoggedOutAt(ctx, nil); err != nil || len(got) != 0 {
		t.Fatalf("no users = %v, %v", got, err)
	}
	mr.Close()
	if _, err := logouts.LoggedOutAt(ctx, users); err == nil {
		t.Fatal("Redis down must be an error, not an empty answer")
	}
}

/* Redis takes the connection and never answers: publishing ends with its ctx, not with the client's read timeout. */
func TestPublishingToASilentRedisEndsWithItsContext(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	rdb := redis.NewClient(&redis.Options{Addr: ln.Addr().String()})
	defer func() { _ = rdb.Close() }()
	const limit = 200 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	start := time.Now()
	if err := NewRedisTransport(rdb).Publish(ctx, "x"); err == nil {
		t.Fatal("a silent Redis must be an error")
	}
	if took := time.Since(start); took > limit+time.Second {
		t.Fatalf("gave up after %s", took)
	}
	if rdb.Options().ContextTimeoutEnabled {
		t.Fatal("the shared client was changed")
	}
}
