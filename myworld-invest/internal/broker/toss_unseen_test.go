package broker_test

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/dashboard"
)

/*
TestFailedTossAccountCallNeverLooksLikeAFreshDashboard goes through every call of a collection
that needs the account (the token, the account list, the holdings, the transactions), failing it with
a 429 or a 500, with and without an earlier answer to stand in. The dashboard then lists the key
in failedBrokers or is marked stale: it never looks like a new answer.
*/
func TestFailedTossAccountCallNeverLooksLikeAFreshDashboard(t *testing.T) {
	for _, group := range []string{"AUTH", "ACCOUNT", "ASSET", "TRANSACTION"} {
		for _, status := range []int{429, 500} {
			for _, had := range []bool{false, true} {
				if group == "AUTH" && had {
					/* the token is cached for an hour: no token call to fail */
					continue
				}
				t.Run(fmt.Sprintf("%s %d had=%v", group, status, had), func(t *testing.T) {
					captureLog(t)
					synctest.Test(t, func(t *testing.T) {
						f := newFakeToss()
						svc := dashboard.NewService(oneKey{}, broker.NewClients(f.client()))
						ctx := context.Background()
						var last time.Time
						if had {
							/* two good rounds: the account list is from the first and runs out after
							   10 minutes, the last answers are from the second, 5 minutes old then */
							for range 2 {
								res, err := svc.Build(ctx, "u1")
								if err != nil || res.Stale || res.StaleAt != nil || len(res.FailedBrokers) != 0 || len(res.BrokerAssets) != 1 {
									t.Fatalf("good round: err %v %+v", err, res)
								}
								last = time.Now().UTC().Truncate(time.Second)
								time.Sleep(330 * time.Second)
							}
						}
						f.fail[group] = status
						res, err := svc.Build(ctx, "u1")
						if err != nil {
							t.Fatal(err)
						}
						listed := len(res.FailedBrokers) == 1 && res.FailedBrokers[0].KeyID == "k1" && res.FailedBrokers[0].Message != ""
						if !listed && !res.Stale {
							t.Fatalf("a failed %s call left no mark: %+v", group, res)
						}
						/* which of the two: the balance is shown only when it is new or a last one
						   stands in for a rate limit; failed trades never drop a balance */
						wantStale := group == "TRANSACTION" || had && status == 429
						if res.Stale != wantStale || listed == wantStale || (len(res.BrokerAssets) == 1) != wantStale {
							t.Fatalf("stale %v listed %v assets %d, want stale %v", res.Stale, listed, len(res.BrokerAssets), wantStale)
						}
						/* the time of the last values is there whenever last values are shown */
						wantAt := had && status == 429
						if wantAt != (res.StaleAt != nil) || wantAt && !res.StaleAt.Equal(last) {
							t.Fatalf("staleAt = %v, want one %v (%v)", res.StaleAt, wantAt, last)
						}
					})
				})
			}
		}
	}
}

/*
TestAccountList429IsLoggedOnceAMinute is the production case: the account list answers 429 on
every round of a 5 second stream. Each kind of line comes once a minute and says how many it
held back.
*/
func TestAccountList429IsLoggedOnceAMinute(t *testing.T) {
	buf := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		svc := dashboard.NewService(oneKey{}, broker.NewClients(f.client()))
		f.fail["ACCOUNT"] = 429
		start := time.Now()
		rounds := 0
		for time.Since(start) < 150*time.Second {
			res, err := svc.Build(context.Background(), "u1")
			if err != nil || len(res.FailedBrokers) != 1 {
				t.Fatalf("round: err %v failed %v", err, res.FailedBrokers)
			}
			rounds++
			time.Sleep(5 * time.Second)
		}
		byMsg := map[string][]map[string]any{}
		for _, line := range logLines(t, buf.String(), "") {
			if line["level"] == "WARN" || line["level"] == "ERROR" {
				msg := line["msg"].(string)
				byMsg[msg] = append(byMsg[msg], line)
			}
		}
		if len(byMsg["[TossInvestClient] 호출 한도 초과(429), 묶음을 쉼"]) == 0 || len(byMsg["[DashboardService] 데이터 수집 실패"]) == 0 {
			t.Fatalf("lines = %v", byMsg)
		}
		for msg, lines := range byMsg {
			/* 150 seconds: a line at the start and one for each full minute after it */
			if len(lines) > 3 {
				t.Errorf("%d rounds wrote %q %d times", rounds, msg, len(lines))
			}
			if len(lines) > 1 {
				if n, _ := lines[1]["repeated"].(float64); n < 1 {
					t.Errorf("second %q line has no repeated count: %v", msg, lines[1])
				}
			}
		}
		if n := len(byMsg["[TossInvestClient] 증권사 호출 실패"]); n != 0 {
			t.Errorf("the general failure line came %d times", n)
		}
	})
}
