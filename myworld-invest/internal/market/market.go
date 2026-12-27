// Package market is what a user's Toss key tells about the market: prices for that user, and for
// everyone whether the Korean and US markets are open and the index and exchange rate line.
//
// Prices stay with the user whose key they came with. Trading hours, indexes and the exchange
// rate are the same for everyone, so one user's key fills them for all; the indicator list is
// still only given to users with a key.
package market

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
)

// Keys gives the user's active keys with plain secrets (broker.KeyService).
type Keys interface {
	Decrypted(ctx context.Context, userID string) (keys []broker.Key, skipped []broker.Key, err error)
}

// TossKey is the user's first Toss key that decrypts, false when there is none.
func TossKey(ctx context.Context, keys Keys, userID string) (broker.Key, bool) {
	if keys == nil || userID == "" {
		return broker.Key{}, false
	}
	list, _, err := keys.Decrypted(ctx, userID)
	if err != nil {
		if ctx.Err() == nil {
			slog.WarnContext(ctx, "[MarketKeys] 토스 키 조회 실패", "userId", userID, "error", logsafe.Error(err))
		}
		return broker.Key{}, false
	}
	return FirstToss(list)
}

// FirstToss is the first Toss key of a list.
func FirstToss(list []broker.Key) (broker.Key, bool) {
	for _, k := range list {
		if k.BrokerCode == broker.Toss {
			return k, true
		}
	}
	return broker.Key{}, false
}

// asksMax is the number of keys after which the ones that asked long ago are forgotten.
const asksMax = 256

// kept is one value that is the same for everyone, and the asks for a new one under way. A key
// has one ask at a time, and starts the next one gap after the last at the soonest, so a key that
// gives nothing is not asked on every round while another key still can. The zero value is ready.
type kept[T any] struct {
	mu   sync.Mutex
	v    T
	at   time.Time
	asks map[string]*ask
}

type ask struct {
	began time.Time
	done  chan struct{}
}

// get is the value when it came less than younger ago.
func (k *kept[T]) get(younger time.Duration) (v T, ok bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.at.IsZero() || time.Since(k.at) >= younger {
		return v, false
	}
	return k.v, true
}

// last is the value however old it is.
func (k *kept[T]) last() (T, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.v, !k.at.IsZero()
}

// renew asks for a new value with the key named keyID unless its last ask is under way or began
// less than gap ago, and returns a channel closed when that ask has ended. The ask does not end
// with ctx, since the value is for everyone; it has limit. fetch reports false for no new value.
func (k *kept[T]) renew(ctx context.Context, keyID string, gap, limit time.Duration, fetch func(ctx context.Context) (T, bool)) <-chan struct{} {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now()
	if a := k.asks[keyID]; a != nil && (!over(a.done) || now.Sub(a.began) < gap) {
		return a.done
	}
	if k.asks == nil {
		k.asks = map[string]*ask{}
	}
	if len(k.asks) >= asksMax {
		for id, a := range k.asks {
			if over(a.done) && now.Sub(a.began) >= gap {
				delete(k.asks, id)
			}
		}
	}
	a := &ask{began: now, done: make(chan struct{})}
	k.asks[keyID] = a
	go func() {
		defer close(a.done)
		actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
		defer cancel()
		v, ok := fetch(actx)
		if !ok {
			return
		}
		k.mu.Lock()
		defer k.mu.Unlock()
		k.v, k.at = v, time.Now()
	}()
	return a.done
}

func over(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}
