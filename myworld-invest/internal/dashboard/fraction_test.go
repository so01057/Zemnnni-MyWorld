package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

/* Every code, name, price, rate and quantity below is made up. */

/* position finds the dashboard position of a stock */
func position(t *testing.T, res Response, code string) Position {
	t.Helper()
	for _, p := range res.Positions {
		if p.StockCode == code {
			return p
		}
	}
	t.Fatalf("no position of %s in %+v", code, res.Positions)
	return Position{}
}

func TestQuarterShareOfABrokerAccountKeepsItsQuantityAndWeight(t *testing.T) {
	/* the broker says a quarter of TESTA is worth 50 USD (62,500 won) and ten of 000001 187,500 */
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{
		TotalEvaluationAmount: n("250000"), TotalPurchaseAmount: n("200000"), TotalProfitAmount: n("50000"),
		DomesticEvaluationKrw: n("187500"), DomesticPurchaseKrw: n("150000"),
		ForeignEvaluationUsd: n("50"), ForeignEvaluationKrw: n("62500"), ForeignPurchaseKrw: n("50000"), UsdKrwRate: n("1250"),
		Positions: []broker.Position{
			{StockCode: "TESTA", Currency: s("USD"), Quantity: *n("0.25"), AvgPrice: n("160"), CurrentPrice: n("200"),
				EvaluationAmount: n("50"), EvaluationAmountKrw: n("62500"), ProfitAmount: n("10"), ProfitRate: n("25")},
			{StockCode: "000001", Currency: s("KRW"), Quantity: jv.FromInt(10), AvgPrice: n("15000"), CurrentPrice: n("18750"),
				EvaluationAmount: n("187500"), EvaluationAmountKrw: n("187500"), ProfitAmount: n("37500"), ProfitRate: n("25")},
		},
	}}
	res := build(t, fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(toss))

	quarter, whole := position(t, res, "TESTA"), position(t, res, "000001")
	if quarter.Quantity.String() != "0.25" || whole.Quantity.String() != "10" {
		t.Fatalf("quantities = %s and %s", quarter.Quantity, whole.Quantity)
	}
	amount(t, "evaluation of a quarter share", "50", *quarter.EvaluationAmount)
	amount(t, "evaluation of a quarter share in won", "62500", *quarter.EvaluationAmountKrw)
	amount(t, "profit of a quarter share", "10", *quarter.ProfitAmount)
	amount(t, "profit rate of a quarter share", "25", *quarter.ProfitRate)
	amount(t, "weight of a quarter share", "25", quarter.Weight)
	amount(t, "weight of the whole shares", "75", whole.Weight)
	amount(t, "totalEvaluation", "250000", res.TotalEvaluation)

	/* the JSON number is the quantity itself: a whole number of shares looks as it always did */
	raw, _ := json.Marshal(res)
	for _, want := range []string{`"stockCode":"TESTA","stockName":null,"market":null,"currency":"USD","quantity":0.25,`,
		`"stockCode":"000001","stockName":null,"market":null,"currency":"KRW","quantity":10,`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s missing in %s", want, raw)
		}
	}
}

func TestQuarterShareWrittenByHandIsWorthAQuarterOfThePrice(t *testing.T) {
	quarter := hand("직접", "000001", "KRW", 0, "60000", n("70000"))
	quarter.Quantity = *n("0.25")
	foreign := hand("직접", "TESTA", "USD", 0, "160", n("200"))
	foreign.Quantity = *n("1.5")
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("0"), UsdKrwRate: n("1250")}}
	res := build(t, fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(toss), quarter, foreign)

	/* 0.25 × 70,000 = 17,500 against 0.25 × 60,000 = 15,000 */
	kr := position(t, res, "000001")
	amount(t, "evaluation", "17500", *kr.EvaluationAmount)
	amount(t, "evaluation in won", "17500", *kr.EvaluationAmountKrw)
	amount(t, "profit", "2500", *kr.ProfitAmount)
	amount(t, "profit rate", "16.67", *kr.ProfitRate)
	/* 1.5 × 200 = 300 USD = 375,000 won against 1.5 × 160 = 240 USD = 300,000 won */
	us := position(t, res, "TESTA")
	amount(t, "foreign evaluation", "300", *us.EvaluationAmount)
	amount(t, "foreign evaluation in won", "375000", *us.EvaluationAmountKrw)
	amount(t, "foreign profit", "60", *us.ProfitAmount)
	amount(t, "foreign profit rate", "25", *us.ProfitRate)

	amount(t, "totalEvaluation", "392500", res.TotalEvaluation)
	amount(t, "totalPurchase", "315000", res.TotalPurchase)
	amount(t, "totalProfit", "77500", res.TotalProfit)
	amount(t, "domesticEvaluationKrw", "17500", res.DomesticEvaluationKrw)
	amount(t, "foreignEvaluationUsd", "300", res.ForeignEvaluationUsd)
	amount(t, "weight of the quarter share", "4.46", kr.Weight)
	amount(t, "weight of the foreign shares", "95.54", us.Weight)
	raw, _ := json.Marshal(res)
	if !strings.Contains(string(raw), `"quantity":0.25,`) || !strings.Contains(string(raw), `"quantity":1.5,`) {
		t.Fatalf("quantities in %s", raw)
	}

	/* whole shares written by hand: every number has the shape it had before fractions */
	before := build(t, fakeKeys{}, broker.NewClients(), hand("직접", "000001", "KRW", 3, "60000", n("70000")))
	raw, _ = json.Marshal(before.Positions[0])
	if want := `"currency":"KRW","quantity":3,"avgPrice":60000,"currentPrice":70000,"evaluationAmount":210000,` +
		`"evaluationAmountKrw":210000,"profitAmount":30000,"profitRate":16.67,"weight":100.00,`; !strings.Contains(string(raw), want) {
		t.Fatalf("whole shares = %s", raw)
	}
}

func TestTransactionQuantityIsTheExactOne(t *testing.T) {
	quarter := line("TESTA", "2026-12-01", false)
	quarter.Quantity, quarter.QuantityExact = 0, n("0.25")
	deposit := broker.Transaction{TradeDate: "2026-12-02", Type: broker.TxDeposit, Flow: broker.FlowIn, Amount: n("1000")}
	k := broker.Key{ID: "ka", BrokerCode: broker.Toss}
	raw, _ := json.Marshal([]Transaction{txItem(k, quarter), txItem(k, deposit), txItem(broker.Key{ID: "kb", BrokerCode: broker.KIS}, tx("2026-12-03", "000001"))})
	for _, want := range []string{`"quantity":0.25,`, `"quantityExact":0.25,`, `"quantity":0,`, `"quantityExact":null,`, `"quantity":1,`, `"quantityExact":1,`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s missing in %s", want, raw)
		}
	}
}

func TestAccountFallbackIsOnTheBrokerAssetOfItsKey(t *testing.T) {
	lost := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("100"), AccountFallback: true}}
	res := build(t, fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(lost), hand("직접", "000001", "KRW", 1, "1", n("1")))
	if len(res.BrokerAssets) != 2 {
		t.Fatalf("brokerAssets = %+v", res.BrokerAssets)
	}
	for _, a := range res.BrokerAssets {
		if a.AccountFallback != (a.KeyID == "k1") {
			t.Errorf("accountFallback of %s = %v", a.KeyID, a.AccountFallback)
		}
	}
	raw, _ := json.Marshal(res.BrokerAssets)
	if !strings.Contains(string(raw), `"keyId":"k1"`) || strings.Count(string(raw), `"accountFallback":true`) != 1 ||
		strings.Count(string(raw), `"accountFallback":false`) != 1 {
		t.Fatalf("brokerAssets = %s", raw)
	}

	found := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("100")}}
	if res := build(t, fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(found)); res.BrokerAssets[0].AccountFallback {
		t.Fatal("a key whose account was found says accountFallback")
	}
}

/* gatedClient is a paged broker whose pages wait for release; it counts the pages under way */
type gatedClient struct {
	fakeClient
	mu      sync.Mutex
	asked   int
	running atomic.Int32
	peak    atomic.Int32
	release chan struct{}
}

func (c *gatedClient) FetchTransactionPage(ctx context.Context, _, _ string, _ *string, q broker.TxQuery) (broker.TxPage, error) {
	now := c.running.Add(1)
	defer c.running.Add(-1)
	for {
		peak := c.peak.Load()
		if now <= peak || c.peak.CompareAndSwap(peak, now) {
			break
		}
	}
	c.mu.Lock()
	c.asked++
	c.mu.Unlock()
	if c.release != nil {
		select {
		case <-c.release:
		case <-ctx.Done():
			return broker.TxPage{}, ctx.Err()
		}
	}
	return broker.TxPage{Items: []broker.Transaction{line("A-"+q.From, "2026-12-01", false)}}, nil
}

func (c *gatedClient) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.asked
}

func tossKeys(users ...string) userKeys {
	keys := userKeys{}
	for _, u := range users {
		keys[u] = []broker.Key{{ID: "key-of-" + u, BrokerCode: broker.Toss, AppKey: "test-key-" + u}}
	}
	return keys
}

func TestTransactionPageIsAnsweredAgainWithoutTheBrokerForTenSeconds(t *testing.T) {
	toss := &gatedClient{fakeClient: fakeClient{code: broker.Toss}}
	keys := tossKeys("alice", "bob")
	svc := NewService(keys, broker.NewClients(toss))
	at := newClock()
	svc.txs.now = at.now
	ctx := context.Background()
	read := func(user string, f TxFilter) TxList {
		t.Helper()
		list, err := svc.Transactions(ctx, user, f, "")
		if err != nil {
			t.Fatal(err)
		}
		return list
	}

	first := read("alice", TxFilter{})
	if again := read("alice", TxFilter{}); toss.count() != 1 || len(again.Transactions) != 1 || again.Transactions[0] != first.Transactions[0] {
		t.Fatalf("the same page again: broker asked %d times, %+v", toss.count(), again)
	}
	/* another filter and another user are other pages: nobody gets what someone else read */
	read("alice", TxFilter{From: "2026-01-01"})
	if list := read("bob", TxFilter{}); toss.count() != 3 || list.Transactions[0].KeyID != "key-of-bob" {
		t.Fatalf("broker asked %d times, bob got %+v", toss.count(), list.Transactions)
	}
	at.forward(txKeepFor - time.Second)
	if read("alice", TxFilter{}); toss.count() != 3 {
		t.Fatalf("within %s the broker was asked again", txKeepFor)
	}
	at.forward(time.Second)
	if read("alice", TxFilter{}); toss.count() != 4 {
		t.Fatalf("after %s the broker was asked %d times, want 4", txKeepFor, toss.count())
	}

	/* a changed key drops what is kept, at once */
	keys["alice"] = nil
	svc.KeysChanged("alice")
	if list := read("alice", TxFilter{}); len(list.Transactions) != 0 || toss.count() != 4 {
		t.Fatalf("after the key was deleted: %+v, broker asked %d times", list, toss.count())
	}
	/* an error is not kept */
	toss.release = make(chan struct{})
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := svc.Transactions(gone, "bob", TxFilter{From: "2026-02-02"}, ""); err == nil {
		t.Fatal("a cancelled list gave no error")
	}
	close(toss.release)
	asked := toss.count()
	if read("bob", TxFilter{From: "2026-02-02"}); toss.count() != asked+1 {
		t.Fatal("a failed list was kept")
	}
	/* a page that ran out goes when its user comes again */
	at.forward(txKeepFor)
	read("bob", TxFilter{})
	if n := len(svc.txs.users["bob"].pages); n != 1 {
		t.Fatalf("bob has %d pages kept after the old ones ran out, want 1", n)
	}
}

func TestOneUserReadsTwoTransactionListsAtATime(t *testing.T) {
	toss := &gatedClient{fakeClient: fakeClient{code: broker.Toss}, release: make(chan struct{})}
	svc := NewService(tossKeys("alice", "bob"), broker.NewClients(toss))
	svc.txs.wait = 150 * time.Millisecond
	ctx := context.Background()

	/* alice asks five different pages at once: two go to the broker, the rest wait */
	var wg sync.WaitGroup
	errs := make([]error, 5)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = svc.Transactions(ctx, "alice", TxFilter{From: "2026-01-0" + string(rune('1'+i))}, "")
		}()
	}
	deadline := time.Now().Add(5 * time.Second)
	for toss.running.Load() < txAtOnce && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	/* bob is not held back by her: his list goes to the broker while hers wait */
	bobDone := make(chan error, 1)
	go func() {
		_, err := svc.Transactions(ctx, "bob", TxFilter{}, "")
		bobDone <- err
	}()
	for toss.running.Load() < txAtOnce+1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := toss.running.Load(); got != txAtOnce+1 {
		t.Fatalf("%d lists at the broker, want alice's %d and bob's one", got, txAtOnce)
	}
	/* the ones that found no place in time are INV024, without a call */
	time.Sleep(2 * svc.txs.wait)
	close(toss.release)
	wg.Wait()
	if err := <-bobDone; err != nil {
		t.Fatalf("bob: %v", err)
	}
	busy := 0
	for _, err := range errs {
		switch {
		case errors.Is(err, ErrTxBusy):
			busy++
		case err != nil:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if busy != len(errs)-txAtOnce || toss.count() != txAtOnce+1 || toss.peak.Load() != txAtOnce+1 {
		t.Fatalf("%d busy, broker asked %d times, %d at once", busy, toss.count(), toss.peak.Load())
	}
	if ErrTxBusy.Status != 429 || ErrTxBusy.Code != "INV024" {
		t.Fatalf("ErrTxBusy = %+v", ErrTxBusy)
	}

	/* a place that came free is taken by the next list, and nothing is left behind */
	if _, err := svc.Transactions(ctx, "alice", TxFilter{From: "2026-03-03"}, ""); err != nil {
		t.Fatalf("after the others ended: %v", err)
	}
	svc.KeysChanged("alice")
	svc.KeysChanged("bob")
	if len(svc.txs.users) != 0 || svc.txs.kept != 0 {
		t.Fatalf("left behind: %d users, %d pages", len(svc.txs.users), svc.txs.kept)
	}
}

func TestSameTransactionPageAskedTwiceAtOnceGoesToTheBrokerOnce(t *testing.T) {
	toss := &gatedClient{fakeClient: fakeClient{code: broker.Toss}, release: make(chan struct{})}
	svc := NewService(tossKeys("alice"), broker.NewClients(toss))
	ctx := context.Background()
	var wg sync.WaitGroup
	/* two other pages hold both places; the third and fourth ask one same page behind them */
	for _, from := range []string{"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-03"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.Transactions(ctx, "alice", TxFilter{From: from}, ""); err != nil {
				t.Errorf("%s: %v", from, err)
			}
		}()
		time.Sleep(30 * time.Millisecond)
	}
	close(toss.release)
	wg.Wait()
	if toss.count() != 3 {
		t.Fatalf("broker asked %d times, want 3", toss.count())
	}
}

func TestTransactionListsAskedAtOnceEndWithinTheWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		toss := &gatedClient{fakeClient: fakeClient{code: broker.Toss}, release: make(chan struct{})}
		svc := NewService(tossKeys("alice"), broker.NewClients(toss))
		start := time.Now()
		var wg sync.WaitGroup
		var busy, listed atomic.Int32
		/* five pages, and every page asked by two requests: the second waits for the first */
		for i := range 10 {
			wg.Go(func() {
				_, err := svc.Transactions(context.Background(), "alice", TxFilter{From: "2026-01-0" + string(rune('1'+i%5))}, "")
				switch took := time.Since(start); {
				case errors.Is(err, ErrTxBusy) && took == txWaitMax:
					busy.Add(1)
				case err == nil && took == 8*time.Second:
					/* already at the broker when the wait ran out: it is not cut */
					listed.Add(1)
				default:
					t.Errorf("request %d: %v after %s", i, err, took)
				}
			})
		}
		time.Sleep(8 * time.Second)
		close(toss.release)
		wg.Wait()
		if busy.Load() != 8 || listed.Load() != 2 || toss.count() != 2 {
			t.Fatalf("%d busy, %d listed, broker asked %d times", busy.Load(), listed.Load(), toss.count())
		}
	})
}

func TestTheWaitIsCountedFromTheArrivalOverEveryQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		toss := &gatedClient{fakeClient: fakeClient{code: broker.Toss}, release: make(chan struct{})}
		svc := NewService(tossKeys("alice"), broker.NewClients(toss))
		ask := func(from string) error {
			_, err := svc.Transactions(context.Background(), "alice", TxFilter{From: from}, "")
			return err
		}
		var wg sync.WaitGroup
		for _, from := range []string{"2026-01-01", "2026-01-02"} {
			wg.Go(func() { _ = ask(from) })
		}
		synctest.Wait()
		/* the first request for a page gives up at 5s; the same page asked at 4s then has one
		   second behind it and four left, not five new ones */
		wg.Go(func() { _ = ask("2026-01-03") })
		time.Sleep(4 * time.Second)
		start := time.Now()
		if err := ask("2026-01-03"); !errors.Is(err, ErrTxBusy) || time.Since(start) != txWaitMax {
			t.Errorf("%v after %s, want INV024 after %s", err, time.Since(start), txWaitMax)
		}
		close(toss.release)
		wg.Wait()
	})
}

func TestARequestThatLeftTakesNoPlace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		toss := &gatedClient{fakeClient: fakeClient{code: broker.Toss}, release: make(chan struct{})}
		svc := NewService(tossKeys("alice"), broker.NewClients(toss))
		var wg sync.WaitGroup
		for _, from := range []string{"2026-01-01", "2026-01-02"} {
			wg.Go(func() { _, _ = svc.Transactions(context.Background(), "alice", TxFilter{From: from}, "") })
		}
		synctest.Wait()
		ctx, cancel := context.WithCancel(context.Background())
		start := time.Now()
		wg.Go(func() {
			if _, err := svc.Transactions(ctx, "alice", TxFilter{From: "2026-01-03"}, ""); !errors.Is(err, context.Canceled) || time.Since(start) != time.Second {
				t.Errorf("%v after %s", err, time.Since(start))
			}
		})
		time.Sleep(time.Second)
		cancel()
		synctest.Wait()
		close(toss.release)
		wg.Wait()
		if toss.count() != 2 {
			t.Fatalf("broker asked %d times: the one that left took a place", toss.count())
		}
		if _, err := svc.Transactions(context.Background(), "alice", TxFilter{From: "2026-01-04"}, ""); err != nil {
			t.Fatalf("the places are free again: %v", err)
		}
	})
}
