package broker_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/dashboard"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

/* asked is when the n-th call of a group from the end reached the fake, in milliseconds */
func (f *fakeToss) asked(group string, fromEnd int) int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits[group][len(f.hits[group])-1-fromEnd].UnixMilli()
}

/* readAts is the priceReadAt of every position, by key, 0 for none */
func readAts(res dashboard.Response) map[string]int64 {
	out := map[string]int64{}
	for _, p := range res.Positions {
		out[p.KeyID] = 0
		if p.PriceReadAt != nil {
			out[p.KeyID] = *p.PriceReadAt
		}
	}
	return out
}

func only(t *testing.T, what string, res dashboard.Response, want int64) {
	t.Helper()
	got := readAts(res)
	if len(got) != 1 {
		t.Fatalf("%s: positions %+v", what, res.Positions)
	}
	for _, at := range got {
		if at != want {
			t.Fatalf("%s: priceReadAt %d, want %d", what, at, want)
		}
	}
}

func TestPriceReadAtIsBeforeTheHoldingsCall(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		f.foreign = true
		f.takes["ASSET"], f.takes["TRANSACTION"] = 3*time.Second, 4*time.Second
		svc := dashboard.NewService(oneKey{}, broker.NewClients(f.client()))
		res, took := screen(t, svc)
		if took < 7*time.Second || !fresh(res, 1) {
			t.Fatalf("after %s: %+v", took, res)
		}
		sent := f.asked("ASSET", 0)
		only(t, "slow holdings and trades", res, sent)
		if out := string(dashboard.Event("dashboard", res)); !strings.Contains(out, fmt.Sprintf(`"priceReadAt":%d`, sent)) {
			t.Fatalf("event = %s", out)
		}
	})
}

func TestPriceReadAtIsOfTheRequestSentAgainAfterA429(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		f.foreign = true
		f.takes["ASSET"], f.refuse["ASSET"] = time.Second, 1
		svc := dashboard.NewService(oneKey{}, broker.NewClients(f.client()))
		res, _ := screen(t, svc)
		if !fresh(res, 1) || f.count("ASSET") != 2 {
			t.Fatalf("%d holdings calls: %+v", f.count("ASSET"), res)
		}
		/* the first took a second to be refused, and the group rested a second */
		sent := f.asked("ASSET", 0)
		if gap := sent - f.asked("ASSET", 1); gap < 2000 {
			t.Fatalf("sent again after %d ms", gap)
		}
		only(t, "sent again after a 429", res, sent)

		/* a round refused twice shows the last balance with the time of the request that got it */
		f.fail["ASSET"] = 429
		time.Sleep(time.Minute)
		res, _ = screen(t, svc)
		if !res.Stale || f.count("ASSET") != 4 {
			t.Fatalf("%d holdings calls, want the last balance: %+v", f.count("ASSET"), res)
		}
		only(t, "last balance", res, sent)
	})
}

func TestPriceReadAtIsOfTheRequestSentAgainWithANewToken(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		f.foreign = true
		f.takes["ASSET"], f.takes["AUTH"] = time.Second, 2*time.Second
		f.fail["ASSET"] = http.StatusUnauthorized
		toss := f.client()
		/* only the first token is refused */
		toss.SetSend(func(ctx context.Context, method, url string, body []byte, headers ...string) (map[string]any, error) {
			resp, err := f.send(ctx, method, url, body, headers...)
			var st *httpx.StatusError
			if errors.As(err, &st) && st.Status == http.StatusUnauthorized {
				f.set(func() { delete(f.fail, "ASSET") })
			}
			return resp, err
		})
		res, _ := screen(t, dashboard.NewService(oneKey{}, broker.NewClients(toss)))
		if !fresh(res, 1) || f.count("ASSET") != 2 || f.count("AUTH") != 2 {
			t.Fatalf("%d holdings calls, %d tokens: %+v", f.count("ASSET"), f.count("AUTH"), res)
		}
		sent := f.asked("ASSET", 0)
		if gap := sent - f.asked("ASSET", 1); gap < 3000 {
			t.Fatalf("sent again after %d ms", gap)
		}
		only(t, "sent again with a new token", res, sent)
	})
}

func TestPriceReadAtIsAfterTheWaitForATurn(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		f.foreign = true
		/* two accounts of one key share the turns of the holdings calls */
		svc := dashboard.NewService(accountsOfOneKey(2), broker.NewClients(f.client()))
		res, _ := screen(t, svc)
		if !fresh(res, 2) || f.count("ASSET") != 2 {
			t.Fatalf("%d holdings calls: %+v", f.count("ASSET"), res)
		}
		got, first, second := readAts(res), f.asked("ASSET", 1), f.asked("ASSET", 0)
		if second-first < 250 {
			t.Fatalf("asked at %d and %d, want a wait between them", first, second)
		}
		/* either account may have had the first turn */
		if len(got) != 2 || min(got["k0"], got["k1"]) != first || max(got["k0"], got["k1"]) != second {
			t.Fatalf("priceReadAt %v, asked at %d and %d", got, first, second)
		}
	})
}

func TestLastBalanceKeepsTheTimeItWasRead(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		f.foreign = true
		f.takes["ASSET"] = 2 * time.Second
		svc := dashboard.NewService(oneKey{}, broker.NewClients(f.client()))
		screen(t, svc)
		sent := f.asked("ASSET", 0)
		f.fail["ASSET"] = 500
		for i := range 2 {
			time.Sleep(time.Minute)
			res, _ := screen(t, svc)
			if !res.Stale || res.StaleAt == nil || res.StaleAt.UnixMilli() <= sent {
				t.Fatalf("round %d: want the last balance, received after it was asked: %+v", i, res)
			}
			only(t, "last balance", res, sent)
		}
		clear(f.fail)
		time.Sleep(time.Minute)
		res, _ := screen(t, svc)
		only(t, "a new balance", res, f.asked("ASSET", 0))
	})
}

func TestOlderRateLeavesTheTimeOfTheNewBalance(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		f.foreign = true
		svc := dashboard.NewService(oneKey{}, broker.NewClients(f.client()))
		start := time.Now()
		screen(t, svc)
		f.fail["MARKET_INFO"] = 500
		time.Sleep(5 * time.Minute)
		res, _ := screen(t, svc)
		if !res.Stale || res.StaleAt == nil || !res.StaleAt.Equal(start) {
			t.Fatalf("want a new balance with the rate of %s: %+v", start, res)
		}
		sent := f.asked("ASSET", 0)
		if sent < start.Add(5*time.Minute).UnixMilli() {
			t.Fatalf("the holdings were asked at %d", sent)
		}
		only(t, "older rate", res, sent)
	})
}

func TestEveryAccountHasItsOwnPriceReadAt(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		f.foreign = true
		/* the account list of one key is slow, so its holdings are asked later */
		f.takes["ACCOUNT"], f.slowFor = 2*time.Second, "app-two"
		svc := dashboard.NewService(someKeys{tossKey("k1", "app-one", "7"), tossKey("k2", "app-two", "7")}, broker.NewClients(f.client()))
		first, _, err := svc.Shared(context.Background(), "u1", broker.Toss)
		if err != nil || !fresh(first, 2) {
			t.Fatalf("err %v, %+v", err, first)
		}
		got, early, late := readAts(first), f.asked("ASSET", 1), f.asked("ASSET", 0)
		if got["k1"] != early || got["k2"] != late || late-early < 1000 {
			t.Fatalf("priceReadAt %v, asked at %d and %d", got, early, late)
		}

		/* the next round of a stream sends the same collection again */
		time.Sleep(5 * time.Second)
		again, _, err := svc.Shared(context.Background(), "u1", broker.Toss)
		if err != nil || f.count("ASSET") != 2 {
			t.Fatalf("err %v, %d holdings calls", err, f.count("ASSET"))
		}
		if a, b := string(dashboard.Event("dashboard", first)), string(dashboard.Event("dashboard", again)); a != b {
			t.Fatalf("sent again as\n%s\nwas\n%s", b, a)
		}
	})
}
