package market

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

/* userKeys gives each user their own keys. Every key, code and price here is made up. */
type userKeys struct {
	mu   sync.Mutex
	keys map[string][]broker.Key
	/* reading, when set, runs while the keys are read */
	reading func()
}

func (k *userKeys) Decrypted(_ context.Context, userID string) ([]broker.Key, []broker.Key, error) {
	k.mu.Lock()
	list, reading := k.keys[userID], k.reading
	k.reading = nil
	k.mu.Unlock()
	if reading != nil {
		reading()
	}
	return list, nil, nil
}

func (k *userKeys) set(userID string, list ...broker.Key) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.keys == nil {
		k.keys = map[string][]broker.Key{}
	}
	k.keys[userID] = list
}

func tossKey(id string) broker.Key {
	return broker.Key{ID: id, BrokerCode: broker.Toss, AppKey: "test-app-" + id, AppSecret: "test-secret-" + id}
}

/* priceBook answers Prices. The price of a stock is prices[code], or byKey[app key][code]. */
type priceBook struct {
	mu     sync.Mutex
	prices map[string]string
	byKey  map[string]map[string]string
	err    error
	takes  time.Duration
	calls  []string
}

func (b *priceBook) Prices(ctx context.Context, appKey, _ string, codes []string) (map[string]broker.MarketPrice, []string, error) {
	b.mu.Lock()
	b.calls = append(b.calls, appKey+" "+strings.Join(codes, ","))
	takes := b.takes
	b.mu.Unlock()
	if takes > 0 {
		select {
		case <-time.After(takes):
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	list := b.prices
	if own := b.byKey[appKey]; own != nil {
		list = own
	}
	out := map[string]broker.MarketPrice{}
	var unpriced []string
	for _, code := range codes {
		if v, ok := list[code]; ok {
			p, _ := jv.Parse(v)
			out[code] = broker.MarketPrice{Price: p, Currency: "KRW"}
		} else if b.err == nil {
			unpriced = append(unpriced, code)
		}
	}
	return out, unpriced, b.err
}

func (b *priceBook) set(do func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	do()
}

func (b *priceBook) asked() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.calls)
}

func won(codes ...string) map[string]string {
	out := map[string]string{}
	for _, c := range codes {
		out[c] = "KRW"
	}
	return out
}

func expect(t *testing.T, when string, got map[string]jv.Decimal, want map[string]string) {
	t.Helper()
	same := len(got) == len(want)
	for code, v := range want {
		if p, ok := got[code]; !ok || p.String() != v {
			same = false
		}
	}
	if !same {
		t.Fatalf("%s: prices = %v, want %v", when, got, want)
	}
}

func TestPricesStayWithTheUserWhoseKeyTheyCameWith(t *testing.T) {
	keys, toss := &userKeys{}, &priceBook{byKey: map[string]map[string]string{"test-app-k1": {"000001": "1500"}, "test-app-k2": {"000001": "1600"}}}
	keys.set("alice", tossKey("k1"))
	keys.set("bob", tossKey("k2"))
	keys.set("dave", broker.Key{ID: "k3", BrokerCode: broker.KIS})
	p, ctx := NewPrices(keys, toss), context.Background()

	expect(t, "alice", p.Get(ctx, "alice", won("000001")), map[string]string{"000001": "1500"})
	expect(t, "bob", p.Get(ctx, "bob", won("000001")), map[string]string{"000001": "1600"})
	for _, user := range []string{"carol", "dave", ""} {
		expect(t, "no Toss key: "+user, p.Get(ctx, user, won("000001")), nil)
	}
	expect(t, "alice again", p.Get(ctx, "alice", won("000001")), map[string]string{"000001": "1500"})
	if got := toss.asked(); len(got) != 2 {
		t.Fatalf("calls = %v, want one for each key", got)
	}

	/* a user who removed the key gets none, also when nobody said so */
	keys.set("alice")
	expect(t, "key gone", p.Get(ctx, "alice", won("000001")), nil)
	/* another key does not get what the old one gave */
	toss.set(func() { toss.byKey["test-app-k4"] = map[string]string{} })
	keys.set("alice", tossKey("k4"))
	expect(t, "another key", p.Get(ctx, "alice", won("000001")), nil)
}

func TestPricesOfSeveralStocksAreOneCallAndKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, toss := &userKeys{}, &priceBook{prices: map[string]string{"000001": "1", "000002": "2", "000003": "3"}}
		keys.set("u1", tossKey("k1"))
		p, ctx := NewPrices(keys, toss), context.Background()
		all := map[string]string{"000001": "1", "000002": "2", "000003": "3"}
		expect(t, "first", p.Get(ctx, "u1", won("000003", "000001", "000002")), all)
		time.Sleep(pricesFor - time.Second)
		expect(t, "kept", p.Get(ctx, "u1", won("000001", "000002", "000003")), all)
		if got := toss.asked(); len(got) != 1 || got[0] != "test-app-k1 000001,000002,000003" {
			t.Fatalf("calls = %v, want one", got)
		}
		time.Sleep(time.Second)
		toss.set(func() { toss.prices["000001"] = "10" })
		expect(t, "asked again", p.Get(ctx, "u1", won("000001")), map[string]string{"000001": "10"})

		/* two requests at once wait for the same call */
		time.Sleep(pricesFor)
		toss.set(func() { toss.takes = time.Second })
		var both sync.WaitGroup
		for range 2 {
			both.Go(func() { expect(t, "at once", p.Get(ctx, "u1", won("000001")), map[string]string{"000001": "10"}) })
		}
		both.Wait()
		if got := toss.asked(); len(got) != 3 {
			t.Fatalf("calls = %v, want three", got)
		}
	})
}

func TestPricesTossDoesNotGiveAreLeftOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, toss := &userKeys{}, &priceBook{prices: map[string]string{"000001": "1500", "000002": "0", "000004": "-3"}}
		keys.set("u1", tossKey("k1"))
		p, ctx := NewPrices(keys, toss), context.Background()
		want := won("000001", "000002", "000003", "000004")
		expect(t, "zero, negative and unknown", p.Get(ctx, "u1", want), map[string]string{"000001": "1500"})
		/* the price is in KRW; this stock is stored as one in USD */
		expect(t, "another currency", p.Get(ctx, "u1", map[string]string{"000001": "USD"}), nil)

		/* the unknown stock is not asked with the others for a while */
		time.Sleep(pricesLast)
		p.Get(ctx, "u1", won("000001", "000003"))
		if got := toss.asked(); got[len(got)-1] != "test-app-k1 000001" {
			t.Fatalf("calls = %v", got)
		}
		time.Sleep(unknownFor)
		p.Get(ctx, "u1", won("000001", "000003"))
		/* asked again, but not in the call of the stock that has a price */
		got := toss.asked()
		last := got[len(got)-2:]
		slices.Sort(last)
		if !slices.Equal(last, []string{"test-app-k1 000001", "test-app-k1 000003"}) {
			t.Fatalf("calls = %v", got)
		}
	})
}

func TestPricesRestAfterAFailureAndKeepWhatCame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, toss := &userKeys{}, &priceBook{prices: map[string]string{"000001": "1500"}, err: errors.New("429")}
		keys.set("u1", tossKey("k1"))
		p, ctx := NewPrices(keys, toss), context.Background()
		expect(t, "part of a batch", p.Get(ctx, "u1", won("000001", "000002")), map[string]string{"000001": "1500"})
		/* limited: not called again, the caller goes to its other source at once */
		for range 9 {
			time.Sleep(time.Second)
			at := time.Now()
			p.Get(ctx, "u1", won("000001", "000002"))
			if took := time.Since(at); took != 0 {
				t.Fatalf("waited %s while resting", took)
			}
		}
		if got := toss.asked(); len(got) != 1 {
			t.Fatalf("%d calls while resting", len(got)-1)
		}
		time.Sleep(pricesRest)
		toss.set(func() { toss.err, toss.prices["000002"] = nil, "2" })
		/* 000002 failed with its batch: that did not make it an unknown stock */
		expect(t, "after the rest", p.Get(ctx, "u1", won("000001", "000002")), map[string]string{"000001": "1500", "000002": "2"})
	})
}

func TestPricesDoNotWaitForASlowToss(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, toss := &userKeys{}, &priceBook{prices: map[string]string{"000001": "1500"}, takes: 3 * time.Second}
		keys.set("u1", tossKey("k1"))
		p, ctx := NewPrices(keys, toss), context.Background()
		at := time.Now()
		expect(t, "slow", p.Get(ctx, "u1", won("000001")), nil)
		if took := time.Since(at); took != PricesWait {
			t.Fatalf("waited %s, want %s", took, PricesWait)
		}
		/* what came later serves the next request */
		time.Sleep(time.Second)
		synctest.Wait()
		expect(t, "came late", p.Get(ctx, "u1", won("000001")), map[string]string{"000001": "1500"})
		if len(toss.asked()) != 1 {
			t.Fatalf("calls = %v", toss.asked())
		}
	})
}

func TestNotedPricesAreUsedWhenNewer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, toss := &userKeys{}, &priceBook{prices: map[string]string{"000001": "1500"}}
		keys.set("u1", tossKey("k1"))
		p, ctx := NewPrices(keys, toss), context.Background()
		noted := func(at time.Time, price, currency string) {
			v, _ := jv.Parse(price)
			p.Note("u1", at, map[string]broker.MarketPrice{"000001": {Price: v, Currency: currency}})
			p.Note("u2", at, map[string]broker.MarketPrice{"000001": {Price: v, Currency: currency}})
		}
		noted(time.Now(), "1", "KRW")
		expect(t, "asked", p.Get(ctx, "u1", won("000001")), map[string]string{"000001": "1500"})
		noted(time.Now().Add(-time.Second), "1400", "KRW")
		expect(t, "an older one", p.Get(ctx, "u1", won("000001")), map[string]string{"000001": "1500"})
		time.Sleep(4 * time.Second)
		noted(time.Now(), "1700", "KRW")
		time.Sleep(4 * time.Second)
		expect(t, "a newer one", p.Get(ctx, "u1", won("000001")), map[string]string{"000001": "1700"})
		if got := toss.asked(); len(got) != 1 {
			t.Fatalf("calls = %v: a noted price is as good as an asked one", got)
		}
		if len(p.users) != 1 {
			t.Fatal("a price was kept for a user who has no key")
		}
	})
}

func TestForgetDropsTheUsersPrices(t *testing.T) {
	keys, toss := &userKeys{}, &priceBook{prices: map[string]string{"000001": "1500"}}
	keys.set("u1", tossKey("k1"))
	keys.set("u2", tossKey("k2"))
	p, ctx := NewPrices(keys, toss), context.Background()
	p.Get(ctx, "u1", won("000001"))
	p.Get(ctx, "u2", won("000001"))
	keys.set("u1")
	p.Forget("u1")
	if len(p.users) != 1 || p.users["u2"] == nil {
		t.Fatalf("kept %v, want u2 only", p.users)
	}

	/* the key is deleted while a request has just read it: nothing is asked or kept with it */
	calls := len(toss.asked())
	keys.set("u1", tossKey("k1"))
	keys.reading = func() {
		keys.set("u1")
		p.Forget("u1")
	}
	expect(t, "deleted meanwhile", p.Get(ctx, "u1", won("000001")), nil)
	if len(p.users) != 1 || len(toss.asked()) != calls {
		t.Fatalf("kept %v, calls %v", p.users, toss.asked())
	}
}

func TestUnknownStocksOfAUserAreLimited(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, toss := &userKeys{}, &priceBook{prices: map[string]string{"000001": "1500"}}
		keys.set("u1", tossKey("k1"))
		p, ctx := NewPrices(keys, toss), context.Background()
		p.Get(ctx, "u1", won("000001", "FIRST"))
		for i := range unknownMax {
			time.Sleep(time.Millisecond)
			p.Get(ctx, "u1", won(fmt.Sprintf("GONE%d", i)))
		}
		rows := p.users["u1"].rows
		if _, first := rows["FIRST"]; first || len(rows) != unknownMax+1 {
			t.Fatalf("%d rows, the oldest unknown one kept = %v; want %d unknown and the one with a price", len(rows), first, unknownMax)
		}
		expect(t, "the stock with a price", p.Get(ctx, "u1", won("000001")), map[string]string{"000001": "1500"})
	})
}
