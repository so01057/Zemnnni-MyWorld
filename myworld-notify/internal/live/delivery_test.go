package live

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

/*
slowFeed is a Feed over things kept in memory. Its state is how many things the user has. Reads of
the users in slowEvents and slowState wait until release is closed or their ctx ends.
*/
type slowFeed struct {
	slowEvents, slowState map[string]bool
	release               chan struct{}

	mu            sync.Mutex
	stored        map[string]int
	stateReads    int
	reading, most int
	slowBegun     int
}

func newSlowFeed(slowEvents, slowState []string) *slowFeed {
	f := &slowFeed{slowEvents: map[string]bool{}, slowState: map[string]bool{}, release: make(chan struct{}), stored: map[string]int{}}
	for _, u := range slowEvents {
		f.slowEvents[u] = true
	}
	for _, u := range slowState {
		f.slowState[u] = true
	}
	return f
}

/* store keeps one more thing of the user and returns the signal about it. */
func (f *slowFeed) store(user string) Signal {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stored[user]++
	return Signal{Kind: "thing", UserID: user, ID: strconv.Itoa(f.stored[user])}
}

func (f *slowFeed) read(ctx context.Context, slow bool) error {
	f.mu.Lock()
	f.reading++
	f.most = max(f.most, f.reading)
	if slow {
		f.slowBegun++
	}
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.reading--
		f.mu.Unlock()
	}()
	if !slow {
		return nil
	}
	select {
	case <-f.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f *slowFeed) Opening(context.Context, string, string) ([]Event, error) {
	return []Event{{Name: "opening"}}, nil
}

func (f *slowFeed) Events(ctx context.Context, s Signal) ([]Event, error) {
	return []Event{{Name: "thing", ID: s.ID}}, f.read(ctx, f.slowEvents[s.UserID])
}

func (f *slowFeed) State(ctx context.Context, user string) ([]Event, error) {
	f.mu.Lock()
	f.stateReads++
	n := f.stored[user]
	f.mu.Unlock()
	return []Event{{Name: "state", Data: n}}, f.read(ctx, f.slowState[user])
}

func (f *slowFeed) get(field *int) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return *field
}

func things(n int) string { return fmt.Sprintf("event: thing\nid: %d\ndata: null\n", n) }
func state(n int) string  { return fmt.Sprintf("event: state\ndata: %d\n", n) }

/* twoPods opens a window of each user on each of two pods, past its opening. */
func twoPods(t *testing.T, feed Feed, opts Options, users ...string) (*pod, map[string][]*window) {
	t.Helper()
	bus := newMemBus()
	pods := []*pod{startPod(t, bus, feed, opts), startPod(t, bus, feed, opts)}
	windows := map[string][]*window{}
	for _, u := range users {
		for _, p := range pods {
			w := open(t, p, u, "")
			w.next(t)
			windows[u] = append(windows[u], w)
		}
	}
	return pods[0], windows
}

func TestABurstSendsEveryThingAndReadsTheStateAFewTimes(t *testing.T) {
	const burst = 60
	feed := newSlowFeed(nil, nil)
	p, windows := twoPods(t, feed, Options{}, userA)
	for range burst {
		publish(t, p.live, feed.store(userA))
	}
	for _, w := range windows[userA] {
		seen, last := 0, ""
		for seen < burst || last != state(burst) {
			last = w.next(t)
			if last == things(seen+1) {
				seen++
			} else if !strings.HasPrefix(last, "event: state\n") {
				t.Fatalf("after %d things = %q", seen, last)
			}
		}
		/* Nothing is left to tell after the last state. */
		w.quiet(t, 2*defaultStateEvery)
	}
	if n := feed.get(&feed.stateReads); n > burst/4 {
		t.Fatalf("the state was read %d times on two pods for %d signals", n, burst)
	}
}

/* A thing stored while the state is being read is not in that state, so another read must follow. */
func TestAThingStoredDuringAStateReadIsInTheLastState(t *testing.T) {
	feed := newSlowFeed(nil, []string{userA})
	p, windows := twoPods(t, feed, Options{StateEvery: time.Millisecond}, userA)
	publish(t, p.live, feed.store(userA))
	waitFor(t, "both pods to read the state", func() bool { return feed.get(&feed.slowBegun) == 2 })
	publish(t, p.live, feed.store(userA))
	close(feed.release)
	for _, w := range windows[userA] {
		for _, want := range []string{things(1), state(1), things(2), state(2)} {
			if got := w.next(t); got != want {
				t.Fatalf("event = %q, want %q", got, want)
			}
		}
	}
}

/* A signal without an ID is about the state only: nothing is asked about it. */
func TestASignalWithoutAnIDSendsTheStateOnly(t *testing.T) {
	feed := newSlowFeed(nil, nil)
	p, windows := twoPods(t, feed, Options{}, userA)
	publish(t, p.live, Signal{Kind: "changed", UserID: userA})
	for _, w := range windows[userA] {
		if got := w.next(t); got != state(0) {
			t.Fatalf("event = %q", got)
		}
		w.quiet(t, 50*time.Millisecond)
	}
}

func TestASlowReadHoldsBackOnlyItsUser(t *testing.T) {
	heavy := []string{"test-user-h1", "test-user-h2", "test-user-h3", "test-user-h4"}
	for name, c := range map[string]struct {
		feed *slowFeed
		slow []string
		/* Slow reads that must have begun on the two pods before B's thing is stored. */
		begun int
		/* Whether B's state arrives too while the slow reads last. */
		state bool
	}{
		"events of one user":    {newSlowFeed(heavy[:1], nil), heavy[:1], 2, true},
		"state of one user":     {newSlowFeed(nil, heavy[:1]), heavy[:1], 2, true},
		"state of many at once": {newSlowFeed(nil, heavy), heavy, 2 * maxStateLoads, false},
	} {
		t.Run(name, func(t *testing.T) {
			p, windows := twoPods(t, c.feed, Options{LoadTimeout: time.Minute}, append([]string{userB}, c.slow...)...)
			for _, u := range c.slow {
				publish(t, p.live, c.feed.store(u))
			}
			waitFor(t, "the slow reads to begin", func() bool { return c.feed.get(&c.feed.slowBegun) == c.begun })
			publish(t, p.live, c.feed.store(userB))
			for _, w := range windows[userB] {
				if got := w.next(t); got != things(1) {
					t.Fatalf("event = %q", got)
				}
				if !c.state {
					continue
				}
				if got := w.next(t); got != state(1) {
					t.Fatalf("event = %q", got)
				}
			}
			close(c.feed.release)
			for _, u := range c.slow {
				for _, w := range windows[u] {
					if a, b := w.next(t), w.next(t); a != things(1) || b != state(1) {
						t.Fatalf("the slow user got %q, %q", a, b)
					}
				}
			}
		})
	}
}

func TestReadsAtTheSameTimeAreCapped(t *testing.T) {
	var users []string
	for i := range 3 * maxLoads {
		users = append(users, fmt.Sprintf("test-user-%d", i))
	}
	feed := newSlowFeed(users, nil)
	bus := newMemBus()
	p := startPod(t, bus, feed, Options{LoadTimeout: time.Minute})
	var windows []*window
	for _, u := range users {
		w := open(t, p, u, "")
		w.next(t)
		windows = append(windows, w)
		publish(t, p.live, feed.store(u))
	}
	waitFor(t, "the slots to fill", func() bool { return feed.get(&feed.slowBegun) == maxLoads })
	time.Sleep(50 * time.Millisecond)
	if n := feed.get(&feed.reading); n != maxLoads {
		t.Fatalf("%d reads at the same time, want %d", n, maxLoads)
	}
	close(feed.release)
	for _, w := range windows {
		if a, b := w.next(t), w.next(t); a != things(1) || b != state(1) {
			t.Fatalf("got %q, %q", a, b)
		}
	}
	if n := feed.get(&feed.most); n > maxLoads {
		t.Fatalf("%d reads at the same time, want at most %d", n, maxLoads)
	}
}

func TestTooManyWaitingSignalsBecomeAReset(t *testing.T) {
	feed := newSlowFeed([]string{userA}, nil)
	p, windows := twoPods(t, feed, Options{LoadTimeout: time.Minute}, userA)
	publish(t, p.live, feed.store(userA))
	waitFor(t, "the slow reads to begin", func() bool { return feed.get(&feed.slowBegun) == 2 })
	for range maxWaiting + 1 {
		publish(t, p.live, feed.store(userA))
	}
	close(feed.release)
	last := maxWaiting + 2
	for _, w := range windows[userA] {
		want := []string{things(1), state(last), "event: reset\ndata: {}\n", things(last), state(last)}
		for _, e := range want {
			if got := w.next(t); got != e {
				t.Fatalf("event = %q, want %q", got, e)
			}
		}
	}
}

/* A quiet user costs nothing: no mailbox and no goroutine is kept. */
func TestAQuietUserIsForgotten(t *testing.T) {
	h := newHub(1, defaultBuffer)
	if _, err := h.join(userA, 0); err != nil {
		t.Fatal(err)
	}
	d := newDelivery(h, newSlowFeed(nil, nil), Options{StateEvery: 20 * time.Millisecond}.withDefaults())
	d.add(context.Background(), Signal{Kind: "thing", UserID: userA, ID: "1"})
	waitFor(t, "the mailbox to go", func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		return len(d.boxes) == 0
	})
	d.close()
	d.add(context.Background(), Signal{Kind: "thing", UserID: userA, ID: "2"})
	if len(d.boxes) != 0 {
		t.Fatal("a signal was taken after the close")
	}
}
