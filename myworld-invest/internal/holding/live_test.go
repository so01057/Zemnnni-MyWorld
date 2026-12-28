package holding

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/market"
)

/* tossOf gives alice the prices of her Toss key after takes. All values are made up. */
type tossOf struct {
	prices map[string]string
	takes  time.Duration
}

func (l tossOf) Read(ctx context.Context, userID string, want map[string]string) map[string]market.PriceRead {
	if userID != alice {
		return nil
	}
	at := time.Now()
	select {
	case <-time.After(l.takes):
	case <-ctx.Done():
	}
	out := map[string]market.PriceRead{}
	for code := range want {
		if v, ok := l.prices[code]; ok {
			p, _ := jv.Parse(v)
			out[code] = market.PriceRead{Price: p, At: at}
		}
	}
	return out
}

func shown(t *testing.T, who string, got map[string]Price, want map[string]string) {
	t.Helper()
	for code, v := range want {
		p, ok := got[code]
		if !ok || v == "" && p.Current != nil || v != "" && (p.Current == nil || p.Current.String() != v) {
			t.Errorf("%s: %s = %v, want %q", who, code, p.Current, v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%s: %v, want %v", who, got, want)
	}
}

func TestTossPricesGoToTheirUserOnlyAndTheRestIsAskedAtTheOldSource(t *testing.T) {
	q := &quotes{prices: map[string]string{"000001": "1500", "000002": "2500"}}
	p := NewPrices(q)
	p.live = tossOf{prices: map[string]string{"000001": "1999"}}
	ctx := context.Background()
	both := won([]string{"000001", "000002"})

	shown(t, "alice", p.Get(ctx, alice, both), map[string]string{"000001": "1999", "000002": "2500"})
	if q.count("000001") != 0 || q.count("000002") != 1 {
		t.Fatalf("the old source was asked %d and %d times, want the missing stock only", q.count("000001"), q.count("000002"))
	}
	/* bob holds the same stock: he gets the shared quote, and alice's price is not in the cache */
	shown(t, "bob", p.Get(ctx, bob, both), map[string]string{"000001": "1500", "000002": "2500"})
	shown(t, "alice", p.Get(ctx, alice, both), map[string]string{"000001": "1999", "000002": "2500"})
	if q.count("000001") != 1 {
		t.Fatal("bob's price did not come from the old source")
	}
}

func TestTossAndTheOldSourceShareTheFiveSeconds(t *testing.T) {
	for name, c := range map[string]struct {
		toss, quote time.Duration
		took        time.Duration
		want        string
	}{
		"both slow":         {toss: market.PricesWait, quote: time.Hour, took: priceWait, want: ""},
		"Toss slow":         {toss: market.PricesWait, quote: time.Second, took: market.PricesWait + time.Second, want: "1500"},
		"the old one alone": {toss: 0, quote: time.Hour, took: priceWait, want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := NewPrices(&quotes{hold: c.quote, prices: map[string]string{"000001": "1500"}})
				p.live = tossOf{takes: c.toss}
				at := time.Now()
				got := p.Get(context.Background(), alice, won([]string{"000001"}))
				if took := time.Since(at); took != c.took {
					t.Errorf("took %s, want %s", took, c.took)
				}
				shown(t, "alice", got, map[string]string{"000001": c.want})
				time.Sleep(priceTimeout)
			})
		})
	}
}
