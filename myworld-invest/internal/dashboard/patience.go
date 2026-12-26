package dashboard

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
)

// patience is how long one account may take in a collection: the token, the turns in the broker's
// rate limits and every call together. An account that ran out of max gets late instead for the
// next lateFor.
type patience struct {
	max, late time.Duration
}

var (
	// onScreen is for a dashboard someone is waiting for.
	onScreen = patience{max: 10 * time.Second, late: 3 * time.Second}
	// unattended is for the morning brief.
	unattended = patience{max: 30 * time.Second, late: 30 * time.Second}
)

// lateFor is how long an account that ran out of time is asked with the short limit. Then it gets
// the full one again, so a broker that is slow but answers is not cut short for good.
const lateFor = 30 * time.Second

// answer is what the broker of one account gave. err may be a *broker.TradesNotNew beside a balance.
type answer struct {
	bal broker.Balance
	txs []broker.Transaction
	err error
}

// fetch asks the broker of one account for its balance and newest trades within p. When the time
// is up the broker client gives its last values or a failure.
func (s *Service) fetch(ctx context.Context, key broker.Key, p patience) answer {
	code := key.BrokerCode
	client, err := s.clients.Get(&code)
	if err != nil {
		return answer{err: err}
	}
	late := s.late.is(key.ID)
	limit := p.max
	if late {
		limit = p.late
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	var a answer
	if a.bal, a.err = client.FetchBalance(ctx, key.AppKey, key.AppSecret, key.AccountNo); a.err == nil {
		a.txs, a.err = client.FetchTransactions(ctx, key.AppKey, key.AppSecret, key.AccountNo)
	}
	switch over := ctx.Err(); {
	case over == nil:
		s.late.clear(key.ID)
	case errors.Is(over, context.DeadlineExceeded) && !late:
		s.late.mark(key.ID)
	}
	return a
}

// lateKeys remembers for lateFor the keys whose broker ran out of time. The zero value is ready
// to use.
type lateKeys struct {
	mu    sync.Mutex
	until map[string]time.Time
}

func (l *lateKeys) is(keyID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return time.Now().Before(l.until[keyID])
}

// mark also drops the keys whose time is over, so the map holds the late ones only.
func (l *lateKeys) mark(keyID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for id, until := range l.until {
		if !now.Before(until) {
			delete(l.until, id)
		}
	}
	if l.until == nil {
		l.until = map[string]time.Time{}
	}
	l.until[keyID] = now.Add(lateFor)
}

func (l *lateKeys) clear(keyID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.until, keyID)
}
