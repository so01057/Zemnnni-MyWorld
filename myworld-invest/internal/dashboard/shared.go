package dashboard

import (
	"context"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/quote"
)

const (
	// CollectEvery is how often the streams of one user collect from the brokers. A stream
	// round that comes sooner sends the last collection again. Prices between collections come
	// from the realtime quote connection, so balances do not need the stream's 5 seconds.
	CollectEvery = 15 * time.Second
	// collectLimit is how long one shared collection may take.
	collectLimit = 30 * time.Second
	// roundsMax is the number of users after which finished collections older than CollectEvery
	// are dropped.
	roundsMax = 256
)

// rounds keeps one collection per user for the streams to share. The zero value is ready to use.
type rounds struct {
	mu sync.Mutex
	m  map[string]*sharedRound
	// every is CollectEvery when zero; a test sets it below zero to collect on every round.
	every time.Duration
}

// sharedRound is one collection. done closes when got, res, target and err are set. redo and
// remerge are read and written under rounds.mu.
type sharedRound struct {
	started time.Time
	done    chan struct{}
	got     collected
	res     Response
	target  quote.Target
	err     error
	// redo: the user's keys changed after this collection started, so it is not sent again.
	redo bool
	// remerge: the hand-written holdings changed after this collection started, so they are
	// read and merged into got again before it is sent again.
	remerge bool
}

func (r *sharedRound) finished() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

// Shared is Snapshot for a stream round: however many streams a user has open (several tabs),
// the brokers are asked once every CollectEvery and every stream gets that answer. A round that
// comes while a collection runs waits for it. A collection that failed is not kept. The
// collection does not end with the stream that started it, since others wait for it too; it has
// collectLimit. The slices of the Response are shared between streams and must not be changed.
// After KeysChanged the next round collects anew; after ManualChanged it reads the hand-written
// holdings again and merges them into the collection it has, without asking the brokers.
func (s *Service) Shared(ctx context.Context, userID, feedBroker string) (Response, quote.Target, error) {
	g := &s.shared
	g.mu.Lock()
	every := g.every
	if every == 0 {
		every = CollectEvery
	}
	now := time.Now()
	r := g.m[userID]
	anew := r == nil || r.finished() && (r.err != nil || r.redo || now.Sub(r.started) >= every)
	var from *collected
	if !anew && r.finished() && r.remerge {
		from = &r.got
	}
	if anew || from != nil {
		if g.m == nil {
			g.m = map[string]*sharedRound{}
		}
		if len(g.m) >= roundsMax {
			for id, old := range g.m {
				if old.finished() && now.Sub(old.started) >= every {
					delete(g.m, id)
				}
			}
		}
		next := &sharedRound{started: now, done: make(chan struct{})}
		if from != nil {
			/* the brokers' answers are as old as they were */
			next.started = r.started
		}
		r = next
		g.m[userID] = r
		go func(r *sharedRound) {
			defer close(r.done)
			cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), collectLimit)
			defer cancel()
			if from != nil {
				r.got = *from
			} else if r.got, r.err = s.collect(cctx, userID); r.err != nil {
				return
			}
			manual, err := s.manualPositions(cctx, userID)
			if err != nil {
				r.err = err
				return
			}
			r.res = merge(r.got, manual)
			r.target = targetOf(r.res, r.got.keys, feedBroker)
		}(r)
	}
	g.mu.Unlock()
	select {
	case <-r.done:
		return r.res, r.target, r.err
	case <-ctx.Done():
		return Response{}, quote.Target{}, ctx.Err()
	}
}

// Renew makes the user's next Shared collect anew instead of sending a finished collection
// again. A stream calls it when it opens, so a screen that was just loaded (after the user
// changed a key or a holding, say) starts from what is true now. A collection still running is
// kept: streams that open together share it.
func (s *Service) Renew(userID string) {
	g := &s.shared
	g.mu.Lock()
	defer g.mu.Unlock()
	if r := g.m[userID]; r != nil && r.finished() {
		delete(g.m, userID)
	}
}

// KeysChanged drops the user's collection after a broker key was registered, changed or
// deleted: the next stream round collects anew (through the same rate limits and caches of the
// broker clients). A collection still running may have read the old keys, so the round after it
// collects again.
func (s *Service) KeysChanged(userID string) {
	g := &s.shared
	g.mu.Lock()
	defer g.mu.Unlock()
	r := g.m[userID]
	switch {
	case r == nil:
	case r.finished():
		delete(g.m, userID)
	default:
		r.redo = true
	}
}

// ManualChanged makes the user's next stream round read the hand-written holdings again and
// merge them into the collection it has. The brokers are not asked again for that.
func (s *Service) ManualChanged(userID string) {
	g := &s.shared
	g.mu.Lock()
	defer g.mu.Unlock()
	if r := g.m[userID]; r != nil {
		r.remerge = true
	}
}
