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

// sharedRound is one collection. done closes when res, target and err are set.
type sharedRound struct {
	started time.Time
	done    chan struct{}
	res     Response
	target  quote.Target
	err     error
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
func (s *Service) Shared(ctx context.Context, userID, feedBroker string) (Response, quote.Target, error) {
	g := &s.shared
	g.mu.Lock()
	every := g.every
	if every == 0 {
		every = CollectEvery
	}
	now := time.Now()
	r := g.m[userID]
	if r == nil || r.finished() && (r.err != nil || now.Sub(r.started) >= every) {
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
		r = &sharedRound{started: now, done: make(chan struct{})}
		g.m[userID] = r
		go func(r *sharedRound) {
			defer close(r.done)
			cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), collectLimit)
			defer cancel()
			r.res, r.target, r.err = s.Snapshot(cctx, userID, feedBroker)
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
