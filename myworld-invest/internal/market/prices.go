package market

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// PriceSource is the current price API (broker.TossClient).
type PriceSource interface {
	Prices(ctx context.Context, appKey, appSecret string, codes []string) (map[string]broker.MarketPrice, error)
}

const (
	// pricesFor is how long a price is used before Toss is asked again.
	pricesFor = 5 * time.Second
	// pricesLast is how old a price may be to be shown when Toss gave no newer one. Past it the
	// caller takes its other source.
	pricesLast = 10 * time.Second
	// PricesWait is how long Get waits for Toss. What comes later fills the cache.
	PricesWait = 2 * time.Second
	// pricesLimit is how long one ask may take.
	pricesLimit = 5 * time.Second
	// pricesRest is how long a user's key is not asked for prices after an ask that failed, a
	// refusal over the limit included.
	pricesRest = 10 * time.Second
	// unknownFor is how long a stock Toss gave no price for is not asked again.
	unknownFor = 10 * time.Minute
	// booksMax and bookMax are the number of users, and of stocks of one user, after which the ones
	// unused for bookIdle are dropped.
	booksMax = 256
	bookMax  = 500
	bookIdle = 10 * time.Minute
)

// Prices is the last prices Toss gave with the key of each user. They are for that user only: Get
// looks the key up every time, so a user without one gets none, and nothing here is shared between
// users. Everything that shows a user a price (dashboard, stock detail, live price) reads the same
// ones.
type Prices struct {
	keys Keys
	toss PriceSource

	mu    sync.Mutex
	users map[string]*book
	// forgot counts the calls of Forget, for Get to notice one that came while it read the key.
	forgot int
}

// book is the prices of one user, asked with the key keyID.
type book struct {
	keyID  string
	rows   map[string]row
	asking map[string]chan struct{}
	rest   time.Time
	used   time.Time
}

// row is what is known of one stock: the price and when it was asked, or until when it counts as a
// stock Toss has no price for.
type row struct {
	price   broker.MarketPrice
	at      time.Time
	unknown time.Time
}

func NewPrices(keys Keys, toss PriceSource) *Prices {
	return &Prices{keys: keys, toss: toss, users: map[string]*book{}}
}

// Get gives the price of each stock of want (stock code → the currency it trades in) Toss has,
// waiting PricesWait at most. A stock is left out when Toss gave no price, or one in another
// currency; the caller asks its other source for it. A nil Prices has none.
func (p *Prices) Get(ctx context.Context, userID string, want map[string]string) map[string]jv.Decimal {
	if p == nil || len(want) == 0 {
		return nil
	}
	b, key := p.open(ctx, userID)
	if b == nil {
		return nil
	}
	timer := time.NewTimer(PricesWait)
	defer timer.Stop()
	for _, done := range p.ask(ctx, b, key, want) {
		select {
		case <-done:
			continue
		case <-timer.C:
		case <-ctx.Done():
		}
		break
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	out := map[string]jv.Decimal{}
	for code, currency := range want {
		if r := b.rows[code]; r.price.Price.Sign() > 0 && r.price.Currency == currency && now.Sub(r.at) < pricesLast {
			out[code] = r.price.Price
		}
	}
	return out
}

// open reads the user's key and finds or starts their book, nil when they have no Toss key.
func (p *Prices) open(ctx context.Context, userID string) (*book, broker.Key) {
	for {
		p.mu.Lock()
		before := p.forgot
		p.mu.Unlock()
		key, ok := TossKey(ctx, p.keys, userID)
		if !ok {
			return nil, broker.Key{}
		}
		p.mu.Lock()
		if p.forgot != before && ctx.Err() == nil {
			/* a key changed since: it may be the one just read */
			p.mu.Unlock()
			continue
		}
		defer p.mu.Unlock()
		now := time.Now()
		b := p.users[userID]
		if b == nil || b.keyID != key.ID {
			if len(p.users) >= booksMax {
				for id, old := range p.users {
					if now.Sub(old.used) >= bookIdle {
						delete(p.users, id)
					}
				}
			}
			b = &book{keyID: key.ID, rows: map[string]row{}, asking: map[string]chan struct{}{}}
			p.users[userID] = b
		}
		b.used = now
		return b, key
	}
}

// ask starts one ask for the stocks of want that need a new price and are not being asked, and
// returns the asks to wait for.
func (p *Prices) ask(ctx context.Context, b *book, key broker.Key, want map[string]string) []<-chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	var waits []<-chan struct{}
	var codes []string
	for code := range want {
		r := b.rows[code]
		if now.Sub(r.at) < pricesFor || now.Before(r.unknown) {
			continue
		}
		if done := b.asking[code]; done != nil {
			waits = append(waits, done)
			continue
		}
		codes = append(codes, code)
	}
	if len(codes) == 0 || now.Before(b.rest) {
		return waits
	}
	slices.Sort(codes)
	done := make(chan struct{})
	for _, code := range codes {
		b.asking[code] = done
	}
	/* the ask fills the cache also for a caller who left */
	go func() {
		actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pricesLimit)
		defer cancel()
		got, err := p.toss.Prices(actx, key.AppKey, key.AppSecret, codes)
		p.mu.Lock()
		defer p.mu.Unlock()
		defer close(done)
		ended := time.Now()
		if err != nil {
			b.rest = ended.Add(pricesRest)
		}
		for _, code := range codes {
			delete(b.asking, code)
			price, ok := got[code]
			switch {
			case ok:
				b.put(code, price, now)
			case err == nil:
				r := b.rows[code]
				r.unknown = ended.Add(unknownFor)
				b.rows[code] = r
			}
		}
		if len(b.rows) > bookMax {
			for code, r := range b.rows {
				if ended.Sub(r.at) >= bookIdle && !ended.Before(r.unknown) {
					delete(b.rows, code)
				}
			}
		}
	}()
	return append(waits, done)
}

// put keeps a price asked at at unless a newer one is there.
func (b *book) put(code string, price broker.MarketPrice, at time.Time) {
	if price.Price.Sign() > 0 && !at.Before(b.rows[code].at) {
		b.rows[code] = row{price: price, at: at}
	}
}

// Note adds prices Toss gave the user another way, at at: in the balance of a Toss account or on
// the realtime connection. They are used when they are newer than the ones here. Only a user whose
// prices were asked for has somewhere to put them.
func (p *Prices) Note(userID string, at time.Time, prices map[string]broker.MarketPrice) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if b := p.users[userID]; b != nil {
		for code, price := range prices {
			b.put(code, price, at)
		}
	}
}

// Forget drops the user's prices after a key was registered, changed or deleted, or the user left.
func (p *Prices) Forget(userID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.forgot++
	delete(p.users, userID)
}
