package dashboard

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
)

func TestTradesThatAreNotNewMarkTheDashboardStale(t *testing.T) {
	captureLog(t)
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}, txs: []broker.Transaction{tx("2026-01-02", "000001")}}
	svc := NewService(fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(toss))
	build := func() Response {
		t.Helper()
		res, err := svc.Build(context.Background(), "u1")
		/* the balance came, so the account stays in and is not a failed one */
		if err != nil || len(res.BrokerAssets) != 1 || len(res.FailedBrokers) != 0 {
			t.Fatalf("err %v assets %v failed %v", err, res.BrokerAssets, res.FailedBrokers)
		}
		return res
	}
	if res := build(); res.Stale || res.StaleAt != nil || !strings.Contains(string(Event("dashboard", res)), `"stale":false,"staleAt":null`) {
		t.Fatalf("fresh: %s", Event("dashboard", res))
	}
	/* the last trades stand in: stale, with the time they came */
	then := time.Date(2026, 1, 2, 3, 4, 5, 600, time.FixedZone("KST", 9*3600))
	toss.txErr = &broker.TradesNotNew{At: then}
	res := build()
	if !res.Stale || len(res.Transactions) != 1 || !strings.Contains(string(Event("dashboard", res)), `"stale":true,"staleAt":"2026-01-01T18:04:05Z"`) {
		t.Fatalf("old trades: %s", Event("dashboard", res))
	}
	/* a last balance that is older decides the time */
	toss.bal.Stale, toss.bal.StaleAt = true, then.Add(-time.Minute)
	if res = build(); !res.Stale || res.StaleAt == nil || !res.StaleAt.Equal(then.Add(-time.Minute).Truncate(time.Second)) {
		t.Fatalf("old balance and trades: staleAt %v", res.StaleAt)
	}
	/* no trades to stand in: still stale, without a time */
	toss.bal.Stale, toss.bal.StaleAt, toss.txs, toss.txErr = false, time.Time{}, []broker.Transaction{}, &broker.TradesNotNew{}
	if res = build(); !res.Stale || res.StaleAt != nil || len(res.Transactions) != 0 {
		t.Fatalf("no trades: stale %v at %v", res.Stale, res.StaleAt)
	}
}

/* changingManual is hand-written holdings a test changes between rounds; it counts the reads */
type changingManual struct {
	mu    sync.Mutex
	list  []ManualPosition
	reads int
}

func (m *changingManual) Positions(context.Context, string) ([]ManualPosition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reads++
	return m.list, nil
}

func (m *changingManual) set(list ...ManualPosition) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.list = list
}

func TestSavedKeyCollectsAnewAndSavedHoldingOnlyMergesAgain(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		toss := &slowClient{fakeClient: fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}, takes: time.Second}
		manual := &changingManual{}
		svc := NewService(fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(toss)).WithManual(manual)
		ctx := context.Background()
		round := func(wantCalls int32, wantTotal string) {
			t.Helper()
			res, target, err := svc.Shared(ctx, "u1", broker.Toss)
			if err != nil || toss.calls.Load() != wantCalls || res.TotalEvaluation.String() != wantTotal || !target.Complete {
				t.Fatalf("err %v, %d collections (want %d), total %s (want %s), complete %v", err, toss.calls.Load(), wantCalls,
					res.TotalEvaluation, wantTotal, target.Complete)
			}
		}
		round(1, "1000")
		/* a holding was saved: the next round has it, and the broker was not asked again */
		manual.set(hand("키움", "000001", broker.KRW, 2, "100", n("150")))
		round(1, "1000")
		svc.ManualChanged("u1")
		round(1, "1300")
		round(1, "1300")
		if manual.reads != 2 {
			t.Fatalf("the holdings were read %d times", manual.reads)
		}
		/* the merged round is as old as its collection: the next collection is not put off */
		time.Sleep(CollectEvery - time.Second)
		round(2, "1300")

		/* a key was saved: the next round collects anew */
		toss.bal.TotalEvaluationAmount = n("5000")
		round(2, "1300")
		svc.KeysChanged("u1")
		round(3, "5300")

		/* saved while a collection runs: that collection may have read the old values, so the
		   round after it reads again */
		wait := func(saved func()) {
			time.Sleep(CollectEvery)
			running := make(chan struct{})
			go func() {
				defer close(running)
				_, _, _ = svc.Shared(ctx, "u1", broker.Toss)
			}()
			time.Sleep(500 * time.Millisecond)
			saved()
			<-running
		}
		wait(func() { svc.KeysChanged("u1") })
		round(5, "5300")
		wait(func() {
			manual.set()
			svc.ManualChanged("u1")
		})
		round(6, "5000")

		/* another user's collection is left alone */
		if _, _, err := svc.Shared(ctx, "u2", broker.Toss); err != nil {
			t.Fatal(err)
		}
		svc.KeysChanged("u1")
		svc.ManualChanged("u1")
		before := toss.calls.Load()
		if _, _, err := svc.Shared(ctx, "u2", broker.Toss); err != nil || toss.calls.Load() != before {
			t.Fatalf("another user collected again: %v", err)
		}
	})
}
