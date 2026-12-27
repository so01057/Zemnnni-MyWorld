package holding

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

/* Every code and price below is made up. */

func TestSlowStockHoldsBackTheUserWhoAskedItFirstOnly(t *testing.T) {
	ctx := context.Background()
	q := &quotes{prices: map[string]string{"SLOW1": "10", "TESTA": "20"}, slow: map[string]time.Duration{"SLOW1": 600 * time.Millisecond}}
	p := NewPrices(q)
	p.wait, p.join = 400*time.Millisecond, 60*time.Millisecond

	/* alice asks the slow stock first: she waits her own deadline for it */
	started := time.Now()
	aliceDone := make(chan map[string]Price, 1)
	go func() { aliceDone <- p.Get(ctx, alice, won([]string{"SLOW1"})) }()
	time.Sleep(20 * time.Millisecond)

	/* bob has the same stock and one of his own: he is answered soon, with no price for the slow
	   one, and no second call is made for it */
	bobStarted := time.Now()
	got := p.Get(ctx, bob, won([]string{"SLOW1", "TESTA"}))
	if took := time.Since(bobStarted); took > 250*time.Millisecond {
		t.Fatalf("bob waited %s for a stock alice's call asks", took)
	}
	if got["SLOW1"].Current != nil || got["TESTA"].Current == nil || got["TESTA"].Current.String() != "20" {
		t.Fatalf("bob's prices = %+v", got)
	}
	first := <-aliceDone
	if took := time.Since(started); took < 350*time.Millisecond || first["SLOW1"].Current != nil {
		t.Fatalf("alice was answered after %s with %+v, her deadline is %s", took, first, p.wait)
	}

	/* the call went on and filled the cache: both have the price on a later round */
	deadline := time.Now().Add(5 * time.Second)
	for p.Get(ctx, bob, won([]string{"SLOW1"}))["SLOW1"].Current == nil {
		if time.Now().After(deadline) {
			t.Fatal("the slow price never came")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := p.Get(ctx, alice, won([]string{"SLOW1"})); got["SLOW1"].Current.String() != "10" || q.count("SLOW1") != 1 {
		t.Fatalf("alice's later round = %+v, the stock was asked %d times", got, q.count("SLOW1"))
	}
}

func TestSlowStockShowsItsLastPriceToTheOthersMeanwhile(t *testing.T) {
	ctx := context.Background()
	q := &quotes{prices: map[string]string{"SLOW1": "10"}, slow: map[string]time.Duration{}}
	p := NewPrices(q)
	p.wait, p.join = 400*time.Millisecond, 60*time.Millisecond
	var mu sync.Mutex
	now := time.Unix(1_800_000_000, 0)
	p.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	if got := p.Get(ctx, alice, won([]string{"SLOW1"})); got["SLOW1"].Current == nil {
		t.Fatalf("first price = %+v", got)
	}
	/* the price is due again, and this time the quote is slow */
	mu.Lock()
	now = now.Add(priceTTL)
	mu.Unlock()
	q.set("SLOW1", "11")
	q.slow["SLOW1"] = 500 * time.Millisecond
	go p.Get(ctx, alice, won([]string{"SLOW1"}))
	time.Sleep(20 * time.Millisecond)

	bobStarted := time.Now()
	got := p.Get(ctx, bob, won([]string{"SLOW1"}))
	if took := time.Since(bobStarted); took > 250*time.Millisecond || got["SLOW1"].Current == nil || got["SLOW1"].Current.String() != "10" {
		t.Fatalf("bob got %+v after %s, want the last price soon", got, took)
	}
}

func TestStockAnotherUserAsksIsWaitedForWhileItIsQuick(t *testing.T) {
	ctx := context.Background()
	q := &quotes{prices: map[string]string{"QUICK1": "30"}, hold: 40 * time.Millisecond}
	p := NewPrices(q)
	p.join = 2 * time.Second
	go p.Get(ctx, alice, won([]string{"QUICK1"}))
	time.Sleep(10 * time.Millisecond)
	if got := p.Get(ctx, bob, won([]string{"QUICK1"})); got["QUICK1"].Current == nil || q.count("QUICK1") != 1 {
		t.Fatalf("bob's price = %+v, asked %d times", got, q.count("QUICK1"))
	}
}

func TestQuotesOfAllUsersTogetherStayUnderTheCap(t *testing.T) {
	ctx := context.Background()
	q := &quotes{prices: map[string]string{}, hold: 60 * time.Millisecond}
	const users = 8
	var wg sync.WaitGroup
	p := NewPrices(q)
	held := map[string][]string{}
	for u := range users {
		user := fmt.Sprintf("01TESTUSER%016d", u)
		for i := range 2 * priceWorkers {
			code := fmt.Sprintf("U%02dS%02d", u, i)
			q.prices[code] = "10"
			held[user] = append(held[user], code)
		}
	}
	for user, codes := range held {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for code, price := range p.Get(ctx, user, won(codes)) {
				if price.Current == nil {
					t.Errorf("%s of %s has no price", code, user)
				}
			}
		}()
	}
	wg.Wait()
	/* eight users would run 32 at once on their own four each; together they run 16 */
	if peak := q.peak.Load(); peak > priceAtOnce || peak <= priceWorkers {
		t.Fatalf("%d quotes ran at once, want more than one user's %d and at most %d", peak, priceWorkers, priceAtOnce)
	}
	if len(p.atOnce) != 0 {
		t.Fatalf("%d places are still taken", len(p.atOnce))
	}
}

/* won is codes as Get wants them, each traded in KRW. */
func won(codes []string) map[string]string {
	out := map[string]string{}
	for _, c := range codes {
		out[c] = "KRW"
	}
	return out
}
