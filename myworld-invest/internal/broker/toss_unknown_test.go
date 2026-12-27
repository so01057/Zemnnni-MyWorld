package broker_test

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/market"
)

/* These run the Toss client under market.Prices. Every key, code and price is made up. */

type keyOfEveryone struct{}

func (keyOfEveryone) Decrypted(_ context.Context, userID string) ([]broker.Key, []broker.Key, error) {
	return []broker.Key{{ID: "k-" + userID, BrokerCode: broker.Toss, AppKey: testAppKey + userID, AppSecret: testAppSecret}}, nil, nil
}

/*
manyStocks is 200 stocks in KRW of which every fifteenth is one Toss does not know (13 of them),
more than can be found in the time of one ask.
*/
func manyStocks() (want map[string]string, unknown []string) {
	want = map[string]string{}
	for i := range 200 {
		code := fmt.Sprintf("%06d", i)
		want[code] = "KRW"
		if i%15 == 7 {
			unknown = append(unknown, code)
		}
	}
	return want, unknown
}

func TestUnknownStocksAreRememberedAndNoSourceFlips(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		want, unknown := manyStocks()
		m := &marketToss{answer: func(_ string, q url.Values) (int, string) {
			time.Sleep(50 * time.Millisecond)
			return pricesOf(q, unknown...)
		}}
		prices, ctx := market.NewPrices(keyOfEveryone{}, m.client()), context.Background()

		/* rounds is n rounds of a screen that asks every 6 seconds: the Toss calls of each. */
		fromToss := map[string]bool{}
		rounds := func(n int) (calls []int) {
			for range n {
				before := len(m.seen())
				got := prices.Get(ctx, "u1", want)
				for code := range fromToss {
					if _, ok := got[code]; !ok {
						t.Fatalf("round %d: %s came from Toss before and not now", len(calls), code)
					}
				}
				for code := range got {
					fromToss[code] = true
				}
				time.Sleep(6 * time.Second)
				synctest.Wait()
				calls = append(calls, len(m.seen())-before)
			}
			return calls
		}
		calls := rounds(12)
		t.Logf("calls of each round: %v", calls)
		if len(fromToss) != len(want)-len(unknown) {
			t.Fatalf("%d stocks came from Toss, want all %d it knows", len(fromToss), len(want)-len(unknown))
		}
		if calls[0] < 20 || !slices.Equal(calls[8:], []int{1, 1, 1, 1}) {
			t.Fatalf("calls of each round = %v, want many first and one in the end", calls)
		}
		/* when the memory ends the unknown ones are asked again, and the others keep their source */
		calls = rounds(110)
		again := 0
		for _, n := range calls {
			if n > 1 {
				again++
			}
		}
		if again == 0 || calls[len(calls)-1] != 1 {
			t.Fatalf("calls of each round = %v, want the unknown stocks asked again once", calls)
		}
	})
}

func TestAFailedCallMakesNoStockUnknown(t *testing.T) {
	captureLog(t)
	for name, fail := range map[string]func() (int, string){
		"error":     func() (int, string) { return 500, `{}` },
		"limited":   func() (int, string) { return 429, `{}` },
		"timeout":   func() (int, string) { time.Sleep(20 * time.Second); return 200, `{"result":[]}` },
		"no result": func() (int, string) { return 200, `{}` },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				down := true
				m := &marketToss{}
				m.answer = func(_ string, q url.Values) (int, string) {
					/* the unknown stock is found before the call of the others fails */
					if down && !strings.HasPrefix(q.Get("symbols"), "000001") {
						return fail()
					}
					return pricesOf(q, "000001")
				}
				prices, ctx := market.NewPrices(keyOfEveryone{}, m.client()), context.Background()
				want := map[string]string{"000001": "KRW", "000002": "KRW"}
				if got := prices.Get(ctx, "u1", want); len(got) != 0 {
					t.Fatalf("prices = %v", got)
				}
				time.Sleep(time.Minute)
				synctest.Wait()
				down = false
				before := len(m.seen())
				if got := prices.Get(ctx, "u1", want); len(got) != 1 || got["000002"].String() != "1500" {
					t.Fatalf("prices after the failure = %v, want the stock whose call failed", got)
				}
				if calls := m.seen()[before:]; len(calls) != 1 || !strings.HasSuffix(calls[0], "symbols=000002") {
					t.Fatalf("calls = %v, want none for the stock found unknown", calls)
				}
				/* what is known of the stocks of one user is not used for another */
				before = len(m.seen())
				prices.Get(ctx, "u2", want)
				if calls := m.seen()[before:]; len(calls) == 0 || !strings.HasSuffix(calls[0], "symbols=000001,000002") {
					t.Fatalf("calls of another user = %v, want both stocks asked", calls)
				}
			})
		})
	}
}
