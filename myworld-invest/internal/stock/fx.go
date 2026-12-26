package stock

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

const (
	// rateFor is how long the rate is used before Yahoo is asked again, and how soon it is asked
	// again after it gave none.
	rateFor = time.Minute
	// rateLast is how long the last rate stands in while no new one comes.
	rateLast = 10 * time.Minute
	// rateWait is how long a caller waits, and rateLimit how long the call may take.
	rateWait  = 3 * time.Second
	rateLimit = 8 * time.Second
)

// KeylessRate is the USD→KRW rate for a user without a Toss key, from Yahoo (KRW=X), where the
// quotes of overseas stocks come from too. It is the same for everyone, so it is asked once at a
// time for all.
type KeylessRate struct {
	yahoo string

	mu     sync.Mutex
	rate   jv.Decimal
	at     time.Time
	asked  time.Time
	asking chan struct{}
}

func NewKeylessRate(yahooURL string) *KeylessRate { return &KeylessRate{yahoo: yahooURL} }

// UsdKrw is the rate, and when it came if it is an older one standing in (zero for one under
// rateFor old). False when there is none.
func (r *KeylessRate) UsdKrw(ctx context.Context) (rate jv.Decimal, staleAt time.Time, ok bool) {
	r.mu.Lock()
	done := r.asking
	if done == nil && time.Since(r.asked) >= rateFor {
		done = make(chan struct{})
		r.asking = done
		/* the rate is for everyone, so the call does not end with the request that started it */
		go r.ask(context.WithoutCancel(ctx), done)
	}
	r.mu.Unlock()
	if done != nil {
		t := time.NewTimer(rateWait)
		defer t.Stop()
		select {
		case <-done:
		case <-t.C:
		case <-ctx.Done():
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch age := time.Since(r.at); {
	case r.at.IsZero() || age >= rateLast:
		return jv.Zero(), time.Time{}, false
	case age >= rateFor+rateLimit:
		/* the call under way may have this one's place soon; before that it is not an old rate */
		return r.rate, r.at, true
	}
	return r.rate, time.Time{}, true
}

func (r *KeylessRate) ask(ctx context.Context, done chan struct{}) {
	ctx, cancel := context.WithTimeout(ctx, rateLimit)
	defer cancel()
	result, err := yahooResult(ctx, r.yahoo+jv.PathTemplate("/v8/finance/chart/KRW=X")+"?interval=1d&range=1d")
	rate := bdYahoo(result.Path("meta"), "regularMarketPrice")
	ok := err == nil && rate != nil && broker.SaneUsdKrw(*rate)
	if !ok {
		kind := "response"
		if err != nil {
			kind, _ = failKind(err)
		}
		slog.WarnContext(ctx, "[KeylessRate] Yahoo 환율 조회 실패", "kind", kind)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked, r.asking = time.Now(), nil
	if ok {
		r.rate, r.at = *rate, r.asked
	}
	close(done)
}
