package live

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

/*
The database reads delivery makes at the same time on one pod, over all users. The pool holds at
least four connections, so requests always have one left. Fewer of them may be State reads: those
grow with what a user has stored, and slow ones must not hold back someone else's new thing.
*/
const (
	maxLoads      = 3
	maxStateLoads = 2
)

/* Signals of one user that may wait. Past it they are dropped and the screens read again, which costs less than telling each. */
const maxWaiting = 512

/*
delivery turns signals into frames for this pod's connections. Each user with something to deliver
has one goroutine, so a slow read for one user holds back only that user, and one user's events
keep their order. The events of a signal go out one by one. The state after them is read once for
all signals that came within Options.StateEvery, and always once more after the last one.
*/
type delivery struct {
	hub    *hub
	feed   Feed
	opts   Options
	loads  chan struct{}
	states chan struct{}

	mu     sync.Mutex
	boxes  map[string]*mailbox
	closed bool
	wg     sync.WaitGroup
}

/* mailbox is what waits for one user. delivery.mu guards it. wake holds a token when something was added. */
type mailbox struct {
	waiting  []Signal
	overflow bool
	wake     chan struct{}
}

func newDelivery(h *hub, feed Feed, opts Options) *delivery {
	return &delivery{hub: h, feed: feed, opts: opts, loads: make(chan struct{}, maxLoads),
		states: make(chan struct{}, maxStateLoads), boxes: map[string]*mailbox{}}
}

/* add never blocks: it runs on the goroutine that reads the channel for all users. */
func (d *delivery) add(ctx context.Context, s Signal) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return
	}
	box := d.boxes[s.UserID]
	if box == nil {
		box = &mailbox{wake: make(chan struct{}, 1)}
		d.boxes[s.UserID] = box
		d.wg.Go(func() { d.run(ctx, s.UserID, box) })
	}
	if len(box.waiting) >= maxWaiting {
		box.waiting, box.overflow = nil, true
	}
	box.waiting = append(box.waiting, s)
	select {
	case box.wake <- struct{}{}:
	default:
	}
}

/* close refuses new signals and waits for the goroutines, which end with their ctx. */
func (d *delivery) close() {
	d.mu.Lock()
	d.closed = true
	d.mu.Unlock()
	d.wg.Wait()
}

/* take removes the oldest waiting signal. overflow reports, once, that older ones were dropped. */
func (d *delivery) take(box *mailbox) (s Signal, found, overflow bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	overflow, box.overflow = box.overflow, false
	if len(box.waiting) == 0 {
		return Signal{}, false, overflow
	}
	s = box.waiting[0]
	box.waiting = box.waiting[1:]
	return s, true, overflow
}

/* retire forgets the mailbox when nothing waits in it. A signal after that starts a new goroutine. */
func (d *delivery) retire(user string, box *mailbox) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(box.waiting) > 0 {
		return false
	}
	delete(d.boxes, user)
	return true
}

func (d *delivery) run(ctx context.Context, user string, box *mailbox) {
	/* stale: a signal came after the last State read. nextState is when the next one may start. */
	var stale bool
	var nextState time.Time
	for ctx.Err() == nil {
		s, found, overflow := d.take(box)
		if overflow {
			slog.Warn("[live.delivery] 밀린 신호가 너무 많아 다시 읽기를 알림", "max", maxWaiting)
			d.hub.send(user, resetFrame)
		}
		if found {
			stale = true
		}
		if found && s.ID != "" {
			d.tell(ctx, user, s.Kind, s.ID, func(ctx context.Context) ([]Event, error) { return d.feed.Events(ctx, s) }, d.loads)
		}
		wait := time.Until(nextState)
		if stale && wait <= 0 {
			stale = false
			d.tell(ctx, user, "state", "", func(ctx context.Context) ([]Event, error) { return d.feed.State(ctx, user) }, d.states, d.loads)
			/* Counted from the end of the read, so a slow one does not follow itself at once. */
			nextState = time.Now().Add(d.opts.StateEvery)
			continue
		}
		if found {
			continue
		}
		/* The goroutine stays until the next read is allowed, so it alone keeps the pace. */
		if wait <= 0 {
			if d.retire(user, box) {
				return
			}
			continue
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-box.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

/*
tell reads events in one of the slots and queues them for the user's connections. LoadTimeout
starts with the read, not while waiting for a slot. A failed read becomes a reset.
*/
func (d *delivery) tell(ctx context.Context, user, kind, id string, read func(context.Context) ([]Event, error), slots ...chan struct{}) {
	if !d.hub.has(user) {
		return
	}
	for _, slot := range slots {
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		case <-ctx.Done():
			return
		}
	}
	loadCtx, cancel := context.WithTimeout(ctx, d.opts.LoadTimeout)
	defer cancel()
	events, err := read(loadCtx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("[live.delivery] 신호의 내용을 읽지 못해 다시 읽기를 알림", "kind", kind, "id", id, "error", err.Error())
			d.hub.send(user, resetFrame)
		}
		return
	}
	if frame := encode(events); len(frame) > 0 {
		d.hub.send(user, frame)
	}
}
