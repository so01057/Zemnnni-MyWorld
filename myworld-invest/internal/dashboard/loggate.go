package dashboard

import (
	"sync"
	"time"
)

// failLogEvery is how often the same failure of the same account is logged. The stream builds
// the dashboard every few seconds, so without it a rejected key writes a line per round.
const failLogEvery = 60 * time.Second

// gateMax is the number of keys after which entries older than the window are dropped.
const gateMax = 1024

// logGate lets one failure line per key and kind through in failLogEvery and counts the ones it
// held back. A different kind, or a failure after a success, goes through right away. The zero
// value is ready to use.
type logGate struct {
	mu   sync.Mutex
	now  func() time.Time
	seen map[string]*gateEntry
}

type gateEntry struct {
	kind string
	at   time.Time
	held int
}

// fail reports whether this failure is to be logged, and how many failures of this key were
// held back since its last logged line.
func (g *logGate) fail(key, kind string) (log bool, repeated int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	if g.now != nil {
		now = g.now()
	}
	e := g.seen[key]
	if e != nil && e.kind == kind && now.Sub(e.at) < failLogEvery {
		e.held++
		return false, 0
	}
	if e != nil {
		repeated = e.held
	}
	if g.seen == nil {
		g.seen = map[string]*gateEntry{}
	}
	if len(g.seen) >= gateMax {
		for k, old := range g.seen {
			if now.Sub(old.at) >= failLogEvery {
				delete(g.seen, k)
			}
		}
	}
	g.seen[key] = &gateEntry{kind: kind, at: now}
	return true, repeated
}

// ok forgets the key, so its next failure is logged right away.
func (g *logGate) ok(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.seen, key)
}
