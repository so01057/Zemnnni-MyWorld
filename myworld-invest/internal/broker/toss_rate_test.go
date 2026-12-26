package broker_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/dashboard"
)

/* accountsOfOneKey is n accounts opened by one app key */
func accountsOfOneKey(n int) someKeys {
	var out someKeys
	for i := range n {
		out = append(out, tossKey(fmt.Sprintf("k%d", i), testAppKey, fmt.Sprint(7+i)))
	}
	return out
}

/* foreignKrw is what the US stock of fakeToss adds to an account */
const foreignKrw = 14000

func total(res dashboard.Response) int64 { return res.TotalEvaluation.Int64() }

func TestManyAccountsShareOneRate(t *testing.T) {
	for _, c := range []struct {
		accounts, reloads int
		stream            bool
	}{{5, 2, false}, {3, 3, true}, {12, 1, false}, {1, 1, false}} {
		t.Run(fmt.Sprintf("%d accounts, %d reloads, stream %v", c.accounts, c.reloads, c.stream), func(t *testing.T) {
			captureLog(t)
			synctest.Test(t, func(t *testing.T) {
				f := newFakeToss()
				f.foreign = true
				svc := dashboard.NewService(accountsOfOneKey(c.accounts), broker.NewClients(f.client()))
				check := func(res dashboard.Response, err error) {
					if err != nil || res.Stale || res.ManualFxMissing || len(res.FailedBrokers) != 0 || len(res.BrokerAssets) != c.accounts ||
						total(res) < int64(c.accounts)*foreignKrw {
						t.Errorf("err %v, %+v", err, res)
					}
				}
				var wg sync.WaitGroup
				for range c.reloads {
					wg.Go(func() { check(svc.Screen(context.Background(), "u1")) })
				}
				if c.stream {
					wg.Go(func() {
						for range 6 {
							res, _, err := svc.Shared(context.Background(), "u1", broker.Toss)
							check(res, err)
							time.Sleep(5 * time.Second)
						}
					})
				}
				wg.Wait()
				if f.count("MARKET_INFO") != 1 || f.refused != 0 {
					t.Fatalf("%d rate calls, %d refused", f.count("MARKET_INFO"), f.refused)
				}
			})
		})
	}
}

func TestRateOutlivesTheRequestThatAskedForIt(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		f.foreign = true
		f.takes["MARKET_INFO"] = 3 * time.Second
		c := f.client()
		first, leave := context.WithCancel(context.Background())
		var wg sync.WaitGroup
		wg.Go(func() {
			if _, err := c.FetchBalance(first, testAppKey, testAppSecret, nil); err == nil {
				t.Error("the request that left has a balance")
			}
		})
		time.Sleep(time.Second)
		wg.Go(func() {
			b, err := c.FetchBalance(context.Background(), testAppKey, testAppSecret, nil)
			if err != nil || b.Stale || b.FxMissing || b.UsdKrwRate.String() != "1400" {
				t.Errorf("the request that stayed: %v %+v", err, b)
			}
		})
		time.Sleep(time.Second)
		leave()
		wg.Wait()
		if f.count("MARKET_INFO") != 1 || f.cut != 0 {
			t.Fatalf("%d rate calls, %d cut", f.count("MARKET_INFO"), f.cut)
		}
	})
}

func TestKeyWithoutARateHoldsBackNoOther(t *testing.T) {
	for name, stop := range map[string]func(f *fakeToss){
		/* the answers take a moment, so that both keys of the dashboard are asking when one is refused */
		"refused": func(f *fakeToss) {
			f.fail["MARKET_INFO"], f.failFor, f.takes["MARKET_INFO"] = 403, "app-one", 100*time.Millisecond
		},
		"limited": func(f *fakeToss) { f.fail["MARKET_INFO"], f.failFor = 429, "app-one" },
		"silent":  func(f *fakeToss) { f.takes["MARKET_INFO"], f.slowFor = never, "app-one" },
	} {
		t.Run(name, func(t *testing.T) {
			captureLog(t)
			synctest.Test(t, func(t *testing.T) {
				f := newFakeToss()
				f.foreign = true
				stop(f)
				/* the way of the dividends: one key after the other within 5 seconds */
				c := f.client()
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if _, ok := c.UsdKrw(ctx, "app-one", testAppSecret); ok {
					t.Error("app-one has a rate")
				}
				if rate, ok := c.UsdKrw(ctx, "app-two", testAppSecret); !ok || rate.String() != "1400" {
					t.Errorf("app-two: %s %v", rate, ok)
				}
				/* the dashboard: the account of app-one is converted with the rate of app-two */
				toss := f.client()
				svc := dashboard.NewService(someKeys{tossKey("k1", "app-one", "7"), tossKey("k2", "app-two", "7")}, broker.NewClients(toss))
				if res, _ := screen(t, svc); !fresh(res, 2) || res.ManualFxMissing || total(res) < 2*foreignKrw {
					t.Errorf("dashboard: %+v", res)
				}
				/* the asks of app-one go on without a request */
				c.WaitRates()
				toss.WaitRates()
			})
		})
	}
}

/* a refused key takes the rate another key is being asked for, within half of its time */
func TestRefusedKeyWaitsForTheRateOfAnother(t *testing.T) {
	for _, c := range []struct {
		name        string
		takes, want time.Duration
		ok          bool
	}{
		{"it comes", time.Second, time.Second, true},
		{"it does not come", never, 2500 * time.Millisecond, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			captureLog(t)
			synctest.Test(t, func(t *testing.T) {
				f := newFakeToss()
				f.fail["MARKET_INFO"], f.failFor = 403, "app-one"
				f.takes["MARKET_INFO"], f.slowFor = c.takes, "app-two"
				toss := f.client()
				var wg sync.WaitGroup
				wg.Go(func() { toss.UsdKrw(context.Background(), "app-two", testAppSecret) })
				synctest.Wait()
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				start := time.Now()
				rate, ok := toss.UsdKrw(ctx, "app-one", testAppSecret)
				if took := time.Since(start); ok != c.ok || ok && rate.String() != "1400" || took != c.want {
					t.Errorf("%s %v after %s", rate, ok, took)
				}
				wg.Wait()
				toss.WaitRates()
			})
		})
	}
}

/* a rate that cannot be is no rate: it is neither used nor kept, and the log does not repeat it */
func TestRateOutOfRangeIsNoRate(t *testing.T) {
	for _, wrong := range []string{"0.0007", "499.99", "5000.01", "14000000"} {
		t.Run(wrong, func(t *testing.T) {
			buf := captureLog(t)
			synctest.Test(t, func(t *testing.T) {
				f := newFakeToss()
				c := f.client()
				f.rate = wrong
				if rate, ok := c.UsdKrw(context.Background(), testAppKey, testAppSecret); ok {
					t.Errorf("used %s", rate)
				}
				if rate, ok := c.LastUsdKrw(); ok {
					t.Errorf("kept %s", rate)
				}
				lines := logLines(t, buf.String(), "환율 조회 실패")
				if len(lines) != 1 || lines[0]["detail"] != "범위 밖" || strings.Contains(buf.String(), wrong) {
					t.Errorf("log: %s", buf.String())
				}
				/* the ends of the range are rates, and a wrong one after them leaves them in place */
				for _, right := range []string{"500", "5000"} {
					f.rate = right
					if rate, ok := c.UsdKrw(context.Background(), testAppKey, testAppSecret); !ok || rate.String() != right {
						t.Errorf("%s: %s %v", right, rate, ok)
					}
					time.Sleep(time.Minute)
					f.rate = wrong
					if rate, ok := c.UsdKrw(context.Background(), testAppKey, testAppSecret); ok {
						t.Errorf("used %s after %s", rate, right)
					}
					if rate, ok := c.LastUsdKrw(); !ok || rate.String() != right {
						t.Errorf("last rate %s %v, want %s", rate, ok, right)
					}
				}
			})
		})
	}
}

/*
TestNoNewRate goes through what a foreign account shows while no rate comes: new holdings with the
last rate, the last balance, and the sums without the foreign part, which are never a last value.
*/
func TestNoNewRate(t *testing.T) {
	for name, stop := range map[string]func(f *fakeToss){
		"silent": func(f *fakeToss) { f.takes["MARKET_INFO"] = never },
		"500":    func(f *fakeToss) { f.fail["MARKET_INFO"] = 500 },
		"429":    func(f *fakeToss) { f.fail["MARKET_INFO"] = 429 },
	} {
		t.Run(name, func(t *testing.T) {
			captureLog(t)
			synctest.Test(t, func(t *testing.T) {
				f := newFakeToss()
				f.foreign = true
				toss := f.client()
				svc := dashboard.NewService(oneKey{}, broker.NewClients(toss))
				start := time.Now()
				until := func(at time.Duration) { time.Sleep(at - time.Since(start)) }
				look := func(what string, stale, missing bool) dashboard.Response {
					t.Helper()
					calls := f.count("ASSET")
					res, took := screen(t, svc)
					if res.Stale != stale || res.ManualFxMissing != missing || len(res.FailedBrokers) != 0 || len(res.BrokerAssets) != 1 ||
						took > 10*time.Second || f.count("ASSET") == calls {
						t.Fatalf("%s: after %s %+v", what, took, res)
					}
					if stale && (res.StaleAt == nil || !res.StaleAt.Equal(start)) {
						t.Fatalf("%s: staleAt %v, the rate came at %v", what, res.StaleAt, start)
					}
					return res
				}
				good := look("good round", false, false)
				stop(f)

				until(5 * time.Minute)
				a := look("(a) last rate", true, false)
				if total(a) <= total(good) || total(a) < foreignKrw {
					t.Fatalf("(a) the holdings are not new: %d, were %d", total(a), total(good))
				}
				until(11 * time.Minute)
				if b := look("(b) last balance", true, false); total(b) != total(a) {
					t.Fatalf("(b) total %d, last was %d", total(b), total(a))
				}
				until(16 * time.Minute)
				for range 3 {
					if c := look("(c) no rate", false, true); total(c) >= foreignKrw || c.StaleAt != nil {
						t.Fatalf("(c) %+v", c)
					}
					time.Sleep(15 * time.Second)
				}
				/* the sums without the foreign part do not stand in when the holdings fail */
				f.fail["ASSET"] = 500
				if res, _ := screen(t, svc); len(res.FailedBrokers) != 1 || res.Stale {
					t.Fatalf("holdings failed after (c): %+v", res)
				}
				/* a round that joins the ask of the last one gets no rate either: Toss is back after it */
				toss.WaitRates()
				clear(f.fail)
				clear(f.takes)
				if name == "429" {
					/* the longest rest of the group */
					time.Sleep(30 * time.Second)
				}
				if back := look("rate is back", false, false); total(back) < foreignKrw {
					t.Fatalf("back: %+v", back)
				}
			})
		})
	}
}

func TestDomesticAccountNeedsNoRate(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		svc := dashboard.NewService(accountsOfOneKey(2), broker.NewClients(f.client()))
		f.fail["MARKET_INFO"] = 500
		if res, _ := screen(t, svc); !fresh(res, 2) || res.ManualFxMissing {
			t.Fatalf("no rate at all: %+v", res)
		}
		clear(f.fail)
		if res, _ := screen(t, svc); !fresh(res, 2) {
			t.Fatalf("good round: %+v", res)
		}
		f.fail["MARKET_INFO"] = 500
		time.Sleep(5 * time.Minute)
		if res, _ := screen(t, svc); !fresh(res, 2) || res.ManualFxMissing {
			t.Fatalf("an older rate: %+v", res)
		}
		/* one account of the two has a foreign stock */
		time.Sleep(10 * time.Minute)
		f.foreign, f.domesticOnly = true, "8"
		svc = dashboard.NewService(accountsOfOneKey(2), broker.NewClients(f.client()))
		if res, _ := screen(t, svc); !fresh(res, 2) || !res.ManualFxMissing {
			t.Fatalf("one account without a rate: %+v", res)
		}
	})
}

/* 로그 줄을 줄임 */
func TestParsedLineIsShort(t *testing.T) {
	buf := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		f.foreign = true
		if _, err := f.client().FetchBalance(context.Background(), testAppKey, testAppSecret, nil); err != nil {
			t.Fatal(err)
		}
	})
	lines := logLines(t, buf.String(), "파싱 완료")
	if len(lines) != 1 || lines[0]["positions"] != float64(1) || lines[0]["hasRate"] != true || len(lines[0]) != 5 {
		t.Fatalf("lines = %v", lines)
	}
}
