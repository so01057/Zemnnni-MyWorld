package broker_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/dashboard"
)

/* someKeys is the Toss accounts of one user */
type someKeys []broker.Key

func (k someKeys) Decrypted(context.Context, string) ([]broker.Key, []broker.Key, error) {
	return k, nil, nil
}

func tossKey(id, app, account string) broker.Key {
	return broker.Key{ID: id, UserID: "u1", BrokerCode: broker.Toss, AppKey: app, AppSecret: testAppSecret, AccountNo: &account}
}

var accountCalls = []string{"MARKET_INFO", "ACCOUNT", "ASSET", "TRANSACTION"}

/* screen is one dashboard and how long it took */
func screen(t *testing.T, svc *dashboard.Service) (dashboard.Response, time.Duration) {
	t.Helper()
	start := time.Now()
	res, err := svc.Screen(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	return res, time.Since(start)
}

func fresh(res dashboard.Response, accounts int) bool {
	return !res.Stale && res.StaleAt == nil && len(res.FailedBrokers) == 0 && len(res.BrokerAssets) == accounts
}

/*
TestSilentTossDoesNotHoldTheDashboard stops each call of a collection, and all of them after the
token, with and without last values. The clock is the test's, so the limits are the real ones.
*/
func TestSilentTossDoesNotHoldTheDashboard(t *testing.T) {
	for _, c := range []struct {
		name   string
		groups []string
		takes  time.Duration
		/* shown: the balance is there without a last one too */
		shown, stale bool
	}{
		{"token", []string{"AUTH"}, 10 * time.Second, false, false},
		{"accounts", []string{"ACCOUNT"}, 10 * time.Second, false, false},
		{"rate", []string{"MARKET_INFO"}, 5 * time.Second, true, false},
		{"holdings", []string{"ASSET"}, 10 * time.Second, false, false},
		{"trades", []string{"TRANSACTION"}, 10 * time.Second, true, true},
		{"everything after the token", accountCalls, 10 * time.Second, false, false},
	} {
		for _, had := range []bool{false, true} {
			name := c.name + " without last values"
			if had {
				name = c.name + " with last values"
			}
			t.Run(name, func(t *testing.T) {
				captureLog(t)
				synctest.Test(t, func(t *testing.T) {
					f := newFakeToss()
					f.foreign = true
					toss := f.client()
					svc := dashboard.NewService(oneKey{}, broker.NewClients(toss))
					var last dashboard.Response
					var at time.Time
					if had {
						/* the account list of the first round runs out after 10 minutes, the last
						   values are from the second and 5 minutes old then */
						for range 2 {
							if last, _ = screen(t, svc); !fresh(last, 1) {
								t.Fatalf("good round: %+v", last)
							}
							at = time.Now().UTC().Truncate(time.Second)
							time.Sleep(330 * time.Second)
						}
						/* the first token of the fake */
						toss.DropToken(testAppKey, testAppSecret, "token-1")
					}
					for _, g := range c.groups {
						f.takes[g] = never
					}
					res, took := screen(t, svc)
					if took != c.takes {
						t.Errorf("took %s, want %s", took, c.takes)
					}
					switch {
					case had:
						if !res.Stale || res.StaleAt == nil || !res.StaleAt.Equal(at) || len(res.FailedBrokers) != 0 || len(res.BrokerAssets) != 1 {
							t.Fatalf("want the last values of %s: %+v", at, res)
						}
						/* without a new rate the holdings are still new, converted with the last rate */
						if c.name != "trades" && c.name != "rate" && res.TotalEvaluation.String() != last.TotalEvaluation.String() {
							t.Fatalf("total %s, was %s", res.TotalEvaluation, last.TotalEvaluation)
						}
					case c.shown:
						if len(res.BrokerAssets) != 1 || res.Stale != c.stale || res.StaleAt != nil {
							t.Fatalf("want the balance: %+v", res)
						}
					default:
						if len(res.FailedBrokers) != 1 || res.FailedBrokers[0].Reason != dashboard.ReasonAPIFailed || res.Stale {
							t.Fatalf("want a failed account: %+v", res)
						}
						if msg := res.FailedBrokers[0].Message; !strings.Contains(msg, "응답하지 않습니다") {
							t.Fatalf("message = %q", msg)
						}
					}
					/* no call to Toss goes on for nobody */
					synctest.Wait()
					if f.cut == 0 {
						t.Fatal("the silent call was not ended")
					}
				})
			})
		}
	}
}

func TestOneSilentAccountHoldsBackNoOther(t *testing.T) {
	for _, had := range []bool{false, true} {
		captureLog(t)
		synctest.Test(t, func(t *testing.T) {
			f := newFakeToss()
			svc := dashboard.NewService(someKeys{tossKey("k1", "app-one", "7"), tossKey("k2", "app-two", "7")}, broker.NewClients(f.client()))
			if had {
				if res, _ := screen(t, svc); !fresh(res, 2) {
					t.Fatalf("good round: %+v", res)
				}
				time.Sleep(time.Minute)
			}
			for _, g := range accountCalls {
				f.takes[g] = never
			}
			f.slowFor = "app-one"
			before := f.count("ASSET")
			res, took := screen(t, svc)
			if took != 10*time.Second || f.count("ASSET") == before {
				t.Fatalf("took %s, %d holdings calls", took, f.count("ASSET")-before)
			}
			if had && (!res.Stale || res.StaleAt == nil || len(res.BrokerAssets) != 2 || len(res.FailedBrokers) != 0) {
				t.Fatalf("with last values: %+v", res)
			}
			if !had && (len(res.BrokerAssets) != 1 || res.BrokerAssets[0].KeyID != "k2" || len(res.FailedBrokers) != 1 || res.FailedBrokers[0].KeyID != "k1") {
				t.Fatalf("without last values: %+v", res)
			}
		})
	}
}

/* what a collection sends when all is well: one call per group, and for two accounts of one key one rate */
func TestDashboardSendsNoMoreCallsThanBefore(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		svc := dashboard.NewService(someKeys{tossKey("k1", testAppKey, "7"), tossKey("k2", testAppKey, "8")}, broker.NewClients(f.client()))
		res, _ := screen(t, svc)
		if !fresh(res, 2) || res.BrokerAssets[0].KeyID != "k1" || res.BrokerAssets[1].KeyID != "k2" {
			t.Fatalf("round: %+v", res)
		}
		for group, want := range map[string]int{"AUTH": 1, "ACCOUNT": 1, "MARKET_INFO": 1, "ASSET": 2, "TRANSACTION": 2} {
			if got := f.count(group); got != want {
				t.Errorf("%s: %d calls, want %d", group, got, want)
			}
		}
		if f.refused != 0 {
			t.Errorf("Toss answered 429 %d times", f.refused)
		}
	})
}

func TestLateAccountIsAskedShortlyUntilItAnswers(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		svc := dashboard.NewService(oneKey{}, broker.NewClients(f.client()))
		good, _ := screen(t, svc)
		expect := func(what string, want time.Duration, stale bool) dashboard.Response {
			t.Helper()
			res, took := screen(t, svc)
			if took != want || res.Stale != stale || len(res.BrokerAssets) != 1 {
				t.Fatalf("%s: took %s, want %s; %+v", what, took, want, res)
			}
			return res
		}
		time.Sleep(5 * time.Second)
		f.takes["ASSET"] = never
		expect("first silent round", 10*time.Second, true)
		expect("second", 3*time.Second, true)
		expect("third", 3*time.Second, true)

		/* Toss is back: the next round has the new value, and the full time again after it */
		delete(f.takes, "ASSET")
		if res := expect("back", 0, false); res.TotalEvaluation.String() == good.TotalEvaluation.String() {
			t.Fatalf("total is still %s", res.TotalEvaluation)
		}
		time.Sleep(5 * time.Second)
		f.takes["ASSET"] = never
		expect("silent again", 10*time.Second, true)

		/* a Toss that answers after 5 seconds is not cut short for good */
		f.takes["ASSET"] = 5 * time.Second
		expect("slow, asked shortly", 3*time.Second, true)
		time.Sleep(30 * time.Second)
		expect("slow, with the full time", 5*time.Second, false)
		time.Sleep(time.Second)
		expect("slow, not late any more", 5*time.Second, false)
	})
}

/* an answer about the key or the account is shown as it is, and its last values are gone for good */
func TestRefusedKeyShowsNoLastValues(t *testing.T) {
	for name, refuse := range map[string]func(f *fakeToss, c *broker.TossClient){
		"key refused": func(f *fakeToss, c *broker.TossClient) {
			c.DropToken(testAppKey, testAppSecret, "token-1")
			f.fail["AUTH"] = 401
		},
		"holdings refused": func(f *fakeToss, _ *broker.TossClient) { f.fail["ASSET"] = 403 },
		"no account":       func(f *fakeToss, _ *broker.TossClient) { f.noAccounts = true },
	} {
		t.Run(name, func(t *testing.T) {
			captureLog(t)
			synctest.Test(t, func(t *testing.T) {
				f := newFakeToss()
				toss := f.client()
				svc := dashboard.NewService(oneKey{}, broker.NewClients(toss))
				/* the account list runs out before the values of the second round do */
				for range 2 {
					if res, _ := screen(t, svc); !fresh(res, 1) {
						t.Fatalf("good round: %+v", res)
					}
					time.Sleep(330 * time.Second)
				}
				refuse(f, toss)
				res, _ := screen(t, svc)
				if len(res.FailedBrokers) != 1 || len(res.BrokerAssets) != 0 || res.Stale {
					t.Fatalf("refused: %+v", res)
				}
				/* Toss goes silent once the pause after a refusal is over */
				time.Sleep(61 * time.Second)
				for _, g := range append([]string{"AUTH"}, accountCalls...) {
					f.takes[g] = never
				}
				if res, _ = screen(t, svc); len(res.FailedBrokers) != 1 || len(res.BrokerAssets) != 0 || res.Stale {
					t.Fatalf("silent after the refusal: %+v", res)
				}
			})
		})
	}
}

func TestBriefWaitsThirtySecondsPerAccount(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		svc := dashboard.NewService(someKeys{tossKey("k1", "app-one", "7"), tossKey("k2", "app-two", "7")}, broker.NewClients(f.client()))
		f.takes["ACCOUNT"] = never
		start := time.Now()
		res, err := svc.Build(context.Background(), "u1")
		if took := time.Since(start); err != nil || took != 30*time.Second || len(res.FailedBrokers) != 2 {
			t.Fatalf("err %v failed %v after %s", err, res.FailedBrokers, took)
		}
		/* a short limit of the screens is not the brief's */
		f.takes["ACCOUNT"] = 20 * time.Second
		if res, err = svc.Build(context.Background(), "u1"); err != nil || !fresh(res, 2) {
			t.Fatalf("a Toss that takes 20 seconds: err %v %+v", err, res)
		}
	})
}

/* the first round of a stream has the same limit, and its log lines come once a minute */
func TestSilentTossOnAStream(t *testing.T) {
	buf := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		svc := dashboard.NewService(oneKey{}, broker.NewClients(f.client()))
		for _, g := range append([]string{"AUTH"}, accountCalls...) {
			f.takes[g] = never
		}
		start := time.Now()
		for first := true; time.Since(start) < 150*time.Second; first = false {
			at := time.Now()
			res, _, err := svc.Shared(context.Background(), "u1", broker.Toss)
			if err != nil || len(res.FailedBrokers) != 1 {
				t.Fatalf("round: err %v %+v", err, res)
			}
			if took := time.Since(at); first && took != 10*time.Second || took > 10*time.Second {
				t.Fatalf("round took %s", took)
			}
			time.Sleep(5 * time.Second)
		}
		synctest.Wait()
		lines := map[string]int{}
		for _, line := range logLines(t, buf.String(), "") {
			if line["level"] == "WARN" || line["level"] == "ERROR" {
				lines[line["msg"].(string)]++
			}
		}
		if len(lines) == 0 {
			t.Fatal("nothing was logged")
		}
		for msg, n := range lines {
			if n > 3 {
				t.Errorf("%q came %d times in 150 seconds", msg, n)
			}
		}
		for _, secret := range []string{testAppKey, testAppSecret} {
			if strings.Contains(buf.String(), secret) {
				t.Fatalf("log has %q", secret)
			}
		}
	})
}

/* a request that runs out of time leaves the account list to the others that wait for it */
func TestOneRequestOutOfTimeLeavesTheAccountListToTheOthers(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		c := f.client()
		f.takes["ACCOUNT"] = 5 * time.Second
		read := func(limit time.Duration) error {
			ctx, cancel := context.WithTimeout(context.Background(), limit)
			defer cancel()
			_, err := c.FetchBalance(ctx, testAppKey, testAppSecret, nil)
			return err
		}
		var wg sync.WaitGroup
		var short, long error
		wg.Go(func() { short = read(3 * time.Second) })
		time.Sleep(time.Second)
		wg.Go(func() { long = read(10 * time.Second) })
		wg.Wait()
		if short == nil || long != nil || f.count("ACCOUNT") != 1 || f.cut != 0 {
			t.Fatalf("short %v, long %v, %d account calls, %d cut", short, long, f.count("ACCOUNT"), f.cut)
		}
	})
}
