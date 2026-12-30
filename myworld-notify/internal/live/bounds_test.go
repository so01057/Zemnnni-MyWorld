package live

import (
	"slices"
	"testing"
	"time"
)

/*
Events and states share the connections. The numbers are written out: three in all, two of them for
states, leave one of the pool's four (its smallest size) for requests.
*/
func TestAllReadsTogetherLeaveAConnectionFree(t *testing.T) {
	events := []string{"test-user-e1", "test-user-e2", "test-user-e3", "test-user-e4"}
	states := []string{"test-user-s1", "test-user-s2", "test-user-s3", "test-user-s4"}
	feed := newSlowFeed(events, states)
	p := startPod(t, newMemBus(), feed, Options{LoadTimeout: time.Minute})
	var windows []*window
	for _, u := range append(slices.Clone(states), events...) {
		w := open(t, p, u, "")
		w.next(t)
		windows = append(windows, w)
	}
	for _, step := range []struct {
		users []string
		begun int
	}{{states, 2}, {events, 3}} {
		for _, u := range step.users {
			publish(t, p.live, feed.store(u))
		}
		waitFor(t, "the slow reads to begin", func() bool { return feed.get(&feed.slowBegun) >= step.begun })
		time.Sleep(50 * time.Millisecond)
		if n := feed.get(&feed.reading); n != step.begun {
			t.Fatalf("%d reads at the same time, want %d", n, step.begun)
		}
	}
	close(feed.release)
	for _, w := range windows {
		if a, b := w.next(t), w.next(t); a != things(1) || b != state(1) {
			t.Fatalf("got %q, %q", a, b)
		}
	}
	if n := feed.get(&feed.most); n != 3 {
		t.Fatalf("%d reads at the same time, want 3", n)
	}
}

func TestAReadPastItsTimeLimitBecomesAReset(t *testing.T) {
	const reset = "event: reset\ndata: {}\n"
	for name, c := range map[string]struct {
		feed *slowFeed
		want []string
	}{
		"events": {newSlowFeed([]string{userA}, nil), []string{reset, state(1)}},
		"state":  {newSlowFeed(nil, []string{userA}), []string{things(1), reset}},
	} {
		t.Run(name, func(t *testing.T) {
			p, windows := twoPods(t, c.feed, Options{LoadTimeout: 50 * time.Millisecond}, userA)
			publish(t, p.live, c.feed.store(userA))
			for _, w := range windows[userA] {
				for _, want := range c.want {
					if got := w.next(t); got != want {
						t.Fatalf("event = %q, want %q", got, want)
					}
				}
			}
		})
	}
}

/* A signal that comes between the last look and the retiring must not be forgotten with the mailbox. */
func TestAMailboxWithSomethingWaitingStays(t *testing.T) {
	d := newDelivery(newHub(1, defaultBuffer), newSlowFeed(nil, nil), Options{}.withDefaults())
	box := &mailbox{waiting: []Signal{{Kind: "thing", UserID: userA, ID: "1"}}, wake: make(chan struct{}, 1)}
	d.boxes[userA] = box
	if d.retire(userA, box) || d.boxes[userA] != box {
		t.Fatal("a mailbox with a waiting signal was forgotten")
	}
	if s, found, _ := d.take(box); !found || s.ID != "1" {
		t.Fatalf("take = %+v, %v", s, found)
	}
	if !d.retire(userA, box) || len(d.boxes) != 0 {
		t.Fatal("an empty mailbox was kept")
	}
}
