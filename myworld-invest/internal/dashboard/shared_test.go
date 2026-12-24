package dashboard

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
)

/* slowClient counts the balance calls and takes a while to answer, like a broker */
type slowClient struct {
	fakeClient
	calls atomic.Int32
	takes time.Duration
}

func (c *slowClient) FetchBalance(ctx context.Context, appKey, appSecret string, accountNo *string) (broker.Balance, error) {
	c.calls.Add(1)
	select {
	case <-time.After(c.takes):
	case <-ctx.Done():
		return broker.Balance{}, ctx.Err()
	}
	return c.fakeClient.FetchBalance(ctx, appKey, appSecret, accountNo)
}

func TestStreamsOfOneUserShareOneCollection(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		toss := &slowClient{fakeClient: fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}, takes: time.Second}
		svc := NewService(fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(toss))
		ctx := context.Background()
		start := time.Now()
		var wg sync.WaitGroup
		/* three tabs, each with its own 5 second round, for a minute */
		for range 3 {
			wg.Go(func() {
				for time.Since(start) < time.Minute {
					res, target, err := svc.Shared(ctx, "u1", broker.Toss)
					if err != nil || len(res.BrokerAssets) != 1 || target.AppKey == "" {
						t.Errorf("round: err %v assets %v", err, res.BrokerAssets)
					}
					time.Sleep(5 * time.Second)
				}
			})
		}
		wg.Wait()
		/* collections start at least CollectEvery apart: at most one per 15 seconds, and the last
		   may start right at the minute */
		if got := toss.calls.Load(); got < 4 || got > 5 {
			t.Fatalf("three streams collected %d times in a minute", got)
		}

		/* another user has a collection of their own */
		before := toss.calls.Load()
		if _, _, err := svc.Shared(ctx, "u2", broker.Toss); err != nil || toss.calls.Load() != before+1 {
			t.Fatalf("second user: err %v calls %d", err, toss.calls.Load()-before)
		}
		/* the one-off dashboard always collects */
		if _, err := svc.Build(ctx, "u2"); err != nil || toss.calls.Load() != before+2 {
			t.Fatalf("Build: err %v calls %d", err, toss.calls.Load()-before)
		}
	})
}

func TestSharedCollectionOutlivesTheStreamThatStartedIt(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		toss := &slowClient{fakeClient: fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}, takes: 2 * time.Second}
		svc := NewService(fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(toss))
		first, cancel := context.WithCancel(context.Background())
		gone := make(chan error, 1)
		go func() {
			_, _, err := svc.Shared(first, "u1", broker.Toss)
			gone <- err
		}()
		time.Sleep(time.Second)
		cancel()
		if err := <-gone; !errors.Is(err, context.Canceled) {
			t.Fatalf("the closed stream got %v", err)
		}
		/* a second tab that came meanwhile gets the collection the first one started */
		res, _, err := svc.Shared(context.Background(), "u1", broker.Toss)
		if err != nil || len(res.BrokerAssets) != 1 || toss.calls.Load() != 1 {
			t.Fatalf("second stream: err %v assets %v calls %d", err, res.BrokerAssets, toss.calls.Load())
		}
	})
}

/* a stream that opens starts from a new collection, unless one is running right now */
func TestRenewMakesTheNextRoundCollectAnew(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		toss := &slowClient{fakeClient: fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}, takes: time.Second}
		svc := NewService(fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(toss))
		ctx := context.Background()
		round := func() {
			t.Helper()
			if _, _, err := svc.Shared(ctx, "u1", broker.Toss); err != nil {
				t.Fatal(err)
			}
		}
		round()
		round()
		if got := toss.calls.Load(); got != 1 {
			t.Fatalf("two rounds collected %d times", got)
		}
		svc.Renew("u1")
		round()
		if got := toss.calls.Load(); got != 2 {
			t.Fatalf("after Renew: %d collections", got)
		}
		/* three tabs opening together: the first starts a collection, the others join it */
		time.Sleep(time.Minute)
		var wg sync.WaitGroup
		for range 3 {
			wg.Go(func() {
				svc.Renew("u1")
				round()
			})
			time.Sleep(100 * time.Millisecond)
		}
		wg.Wait()
		if got := toss.calls.Load(); got != 3 {
			t.Fatalf("three streams opening together: %d collections", got)
		}
	})
}

func TestFailedCollectionIsNotKept(t *testing.T) {
	keys := &splitKeys{err: errors.New("db down")}
	svc := NewService(keys, broker.NewClients())
	if _, _, err := svc.Shared(context.Background(), "u1", broker.Toss); err == nil {
		t.Fatal("want the error")
	}
	keys.err = nil
	if _, _, err := svc.Shared(context.Background(), "u1", broker.Toss); err != nil {
		t.Fatalf("the next round still fails: %v", err)
	}
}

func TestStaleBalanceMarksTheDashboard(t *testing.T) {
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}
	kis := &fakeClient{code: "KIS", bal: broker.Balance{TotalEvaluationAmount: n("500")}}
	svc := NewService(fakeKeys{key("k1", "TOSS", "토스", true), key("k2", "KIS", "", true)}, broker.NewClients(toss, kis))
	res, err := svc.Build(context.Background(), "u1")
	if err != nil || res.Stale {
		t.Fatalf("fresh: err %v stale %v", err, res.Stale)
	}
	if out := string(Event("dashboard", res)); !strings.Contains(out, `"stale":false`) {
		t.Fatalf("event = %s", out)
	}
	/* the Toss client hands back its last balance while its calls are rate limited */
	toss.bal.Stale = true
	res, err = svc.Build(context.Background(), "u1")
	if err != nil || !res.Stale || len(res.BrokerAssets) != 2 || len(res.FailedBrokers) != 0 || res.TotalEvaluation.String() != "1500" {
		t.Fatalf("stale: err %v stale %v assets %v failed %v total %s", err, res.Stale, res.BrokerAssets, res.FailedBrokers, res.TotalEvaluation)
	}
	if out := string(Event("dashboard", res)); !strings.Contains(out, `"stale":true`) {
		t.Fatalf("event = %s", out)
	}
}
