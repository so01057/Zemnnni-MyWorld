package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

type fakeKeys []broker.Key

func (f fakeKeys) Decrypted(context.Context, string) ([]broker.Key, []broker.Key, error) {
	return f, nil, nil
}

// splitKeys gives usable keys, keys that did not decrypt, or an error.
type splitKeys struct {
	ok, skipped []broker.Key
	err         error
}

func (f splitKeys) Decrypted(context.Context, string) ([]broker.Key, []broker.Key, error) {
	return f.ok, f.skipped, f.err
}

type fakeClient struct {
	code string
	bal  broker.Balance
	txs  []broker.Transaction
	err  error
	// balanceCalls counts FetchBalance.
	balanceCalls int32
	/* txErr is what FetchTransactions answers with */
	txErr error
}

func (c *fakeClient) Code() string { return c.code }
func (c *fakeClient) FetchBalance(context.Context, string, string, *string) (broker.Balance, error) {
	atomic.AddInt32(&c.balanceCalls, 1)
	return c.bal, c.err
}
func (c *fakeClient) FetchTransactions(context.Context, string, string, *string) ([]broker.Transaction, error) {
	return c.txs, c.txErr
}
func (c *fakeClient) PlaceOrder(context.Context, string, string, *string, *string, *string, *string, int64, *jv.Decimal) (broker.OrderResult, error) {
	return broker.OrderResult{}, nil
}

// countingClients fails the test if it is asked for a client.
type countingClients struct {
	*broker.Clients
	calls int32
}

func (c *countingClients) Get(code *string) (broker.Client, error) {
	atomic.AddInt32(&c.calls, 1)
	return c.Clients.Get(code)
}

func n(s string) *jv.Decimal {
	d, err := jv.Parse(s)
	if err != nil {
		panic(err)
	}
	return &d
}

func s(v string) *string { return &v }

func key(id, broker_, nickname string, nick bool) broker.Key {
	k := broker.Key{ID: id, BrokerCode: broker_, AppKey: "k", AppSecret: "s", AccountNo: s("a")}
	if nick {
		k.Nickname = &nickname
	}
	return k
}

func tx(date, code string) broker.Transaction {
	return broker.Transaction{TradeDate: date, StockCode: code, TradeType: "BUY", Quantity: 1, Price: n("1"), Amount: n("1")}
}

func amount(t *testing.T, name, want string, got jv.Decimal) {
	t.Helper()
	if n(want).Cmp(got) != 0 {
		t.Errorf("%s = %s, want %s", name, got, want)
	}
}

/* known is amount for a figure that may be null, written "null". */
func known(t *testing.T, name, want string, got *jv.Decimal) {
	t.Helper()
	if got == nil || want == "null" {
		if got != nil || want != "null" {
			t.Errorf("%s = %v, want %s", name, got, want)
		}
		return
	}
	amount(t, name, want, *got)
}

// Java: DashboardServiceTest.noKeys
func TestNoKeysGivesEmptyDashboardWithoutCallingBrokers(t *testing.T) {
	clients := &countingClients{Clients: broker.NewClients()}
	res, err := NewService(fakeKeys{}, clients).Build(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if res.HasKeys || clients.calls != 0 {
		t.Fatalf("hasKeys=%v calls=%d", res.HasKeys, clients.calls)
	}
	raw, _ := json.Marshal(res)
	for _, want := range []string{`"totalEvaluation":0`, `"positions":[]`, `"hasKeys":false`, `"usdKrwRate":0`, `"failedBrokers":[]`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s missing in %s", want, raw)
		}
	}
}

// Java: DashboardServiceTest.aggregatesBrokers
func TestAggregatesBrokersAndSkipsFailingOne(t *testing.T) {
	kis := &fakeClient{code: "KIS", bal: broker.Balance{
		TotalEvaluationAmount: n("600000"), TotalPurchaseAmount: n("500000"), TotalProfitAmount: n("100000"),
		DomesticEvaluationKrw: n("600000"), DomesticPurchaseKrw: n("500000"),
		Positions: []broker.Position{{StockCode: "005930", Market: s("KR"), Quantity: jv.FromInt(10), EvaluationAmount: n("600000")}},
	}, txs: []broker.Transaction{tx("2026-11-01", "005930"), tx("2026-11-20", "005930")}}
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{
		TotalEvaluationAmount: n("400000"), TotalPurchaseAmount: n("500000"), TotalProfitAmount: n("-100000"),
		ForeignEvaluationUsd: n("300"), ForeignEvaluationKrw: n("400000"), ForeignPurchaseKrw: n("500000"), UsdKrwRate: n("1333.33"),
		Positions: []broker.Position{{StockCode: "AAPL", Market: s("US"), Currency: s("USD"), Quantity: jv.FromInt(2),
			EvaluationAmount: n("300"), EvaluationAmountKrw: n("400000")}},
	}, txs: []broker.Transaction{tx("2026-11-10", "AAPL")}}
	kiwoom := &fakeClient{code: "KIWOOM", err: errors.New("timeout")}
	keys := fakeKeys{key("k1", "KIS", "메인", true), key("k2", "TOSS", " ", true), key("k3", "KIWOOM", "", false)}

	res, err := NewService(keys, broker.NewClients(kis, toss, kiwoom)).Build(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if !res.HasKeys || res.AllFailed() {
		t.Fatal("hasKeys")
	}
	if len(res.FailedBrokers) != 1 || res.FailedBrokers[0] != (FailedBroker{KeyID: "k3", AccountNickname: "KIWOOM",
		BrokerCode: "KIWOOM", Reason: ReasonAPIFailed, Message: reasonMessages[ReasonAPIFailed]}) {
		t.Fatalf("failedBrokers = %+v", res.FailedBrokers)
	}
	amount(t, "totalEvaluation", "1000000", res.TotalEvaluation)
	amount(t, "totalPurchase", "1000000", res.TotalPurchase)
	amount(t, "totalProfitRate", "0", res.TotalProfitRate)
	amount(t, "domesticProfitKrw", "100000", res.DomesticProfitKrw)
	amount(t, "domesticProfitRate", "20", res.DomesticProfitRate)
	known(t, "foreignProfitKrw", "-100000", res.ForeignProfitKrw)
	known(t, "foreignProfitRate", "-20", res.ForeignProfitRate)
	known(t, "usdKrwRate", "1333.33", res.UsdKrwRate)

	if len(res.Positions) != 2 || res.Positions[0].StockCode != "005930" || res.Positions[1].StockCode != "AAPL" {
		t.Fatalf("positions = %+v", res.Positions)
	}
	amount(t, "weight[0]", "60", res.Positions[0].Weight)
	amount(t, "weight[1]", "40", res.Positions[1].Weight)
	amount(t, "evalKrw[0]", "600000", *res.Positions[0].EvaluationAmountKrw)
	if res.Positions[0].Currency != "KRW" {
		t.Errorf("currency = %s", res.Positions[0].Currency)
	}
	if len(res.BrokerAssets) != 2 || res.BrokerAssets[0].AccountNickname != "메인" || res.BrokerAssets[1].AccountNickname != "TOSS" {
		t.Fatalf("assets = %+v", res.BrokerAssets)
	}
	amount(t, "asset weight[0]", "60", res.BrokerAssets[0].Weight)
	amount(t, "asset weight[1]", "40", res.BrokerAssets[1].Weight)
	var dates []string
	for _, x := range res.Transactions {
		dates = append(dates, x.TradeDate)
	}
	if strings.Join(dates, ",") != "2026-11-20,2026-11-10,2026-11-01" {
		t.Fatalf("dates = %v", dates)
	}
	/* Java scales: 100000×100/500000 at scale 2 is "20.00" */
	if res.DomesticProfitRate.String() != "20.00" || res.Positions[0].Weight.String() != "60.00" {
		t.Errorf("scales: %s %s", res.DomesticProfitRate, res.Positions[0].Weight)
	}
}

// Java: DashboardServiceTest.limitsTransactionsAndHandlesZeroTotal
func TestKeepsLatest50TransactionsAndZeroWeights(t *testing.T) {
	var many []broker.Transaction
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 60; i++ {
		many = append(many, tx(start.AddDate(0, 0, i).Format(time.DateOnly), "X"))
	}
	kis := &fakeClient{code: "KIS", bal: broker.Balance{TotalEvaluationAmount: jv.Zero().Ptr(),
		Positions: []broker.Position{{StockCode: "X", EvaluationAmount: jv.Zero().Ptr()}}}, txs: many}
	res, err := NewService(fakeKeys{key("k1", "KIS", "메인", true)}, broker.NewClients(kis)).Build(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Transactions) != 50 || res.Transactions[0].TradeDate != "2026-03-01" || res.Transactions[49].TradeDate != "2026-01-11" {
		t.Fatalf("transactions: %d %s %s", len(res.Transactions), res.Transactions[0].TradeDate, res.Transactions[49].TradeDate)
	}
	amount(t, "weight", "0", res.Positions[0].Weight)
	amount(t, "asset weight", "0", res.BrokerAssets[0].Weight)
	amount(t, "totalProfitRate", "0", res.TotalProfitRate)
}

func TestAccountWithoutARateFlagsTheDashboard(t *testing.T) {
	left := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000"), FxMissing: true}}
	whole := &fakeClient{code: "KIS", bal: broker.Balance{TotalEvaluationAmount: n("2000"), UsdKrwRate: n("1400")}}
	keys := fakeKeys{key("k1", "TOSS", "", false), key("k2", "KIS", "", false)}
	res := build(t, keys, broker.NewClients(left, whole))
	if !res.ManualFxMissing || res.HasManual || res.Stale || len(res.FailedBrokers) != 0 {
		t.Fatalf("one account without a rate: %+v", res)
	}
	left.bal.FxMissing = false
	if res = build(t, keys, broker.NewClients(left, whole)); res.ManualFxMissing {
		t.Fatal("flagged with every account converted")
	}
}

func TestOlderRateMarksHandWrittenForeignHoldingsStale(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000"), UsdKrwRate: n("1400"), RateStaleAt: at}}
	keys, clients := fakeKeys{key("k1", "TOSS", "", false)}, broker.NewClients(toss)
	res := build(t, keys, clients, hand("해외", "TESTB", "USD", 1, "8", n("10")))
	if !res.Stale || res.StaleAt == nil || !res.StaleAt.Equal(at) || res.ManualFxMissing {
		t.Fatalf("foreign: %+v", res)
	}
	amount(t, "total", "15000", res.TotalEvaluation)
	if res = build(t, keys, clients, hand("국내", "000001", "KRW", 1, "8", n("10"))); res.Stale || res.StaleAt != nil {
		t.Fatalf("domestic: %+v", res)
	}
}

func TestEventFormatAndInterval(t *testing.T) {
	got := string(Event("dashboard", map[string]any{"a": "<b>", "n": n("1.50")}))
	if got != "event:dashboard\ndata:{\"a\":\"<b>\",\"n\":1.50}\n\n" {
		t.Fatalf("event = %q", got)
	}
	for in, want := range map[int]time.Duration{1: 5 * time.Second, 5: 5 * time.Second, 30: 30 * time.Second, 9999: 300 * time.Second} {
		if Interval(in) != want {
			t.Errorf("Interval(%d) = %s", in, Interval(in))
		}
	}
}

func TestKeyThatDoesNotDecryptIsListedAndOthersStillCount(t *testing.T) {
	kis := &fakeClient{code: "KIS", bal: broker.Balance{TotalEvaluationAmount: n("1000"), TotalPurchaseAmount: n("800"),
		TotalProfitAmount: n("200")}}
	keys := splitKeys{ok: []broker.Key{key("k1", "KIS", "메인", true)}, skipped: []broker.Key{key("k2", "TOSS", "토스", true)}}

	res, err := NewService(keys, broker.NewClients(kis)).Build(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	amount(t, "totalEvaluation", "1000", res.TotalEvaluation)
	if len(res.BrokerAssets) != 1 || res.AllFailed() {
		t.Fatalf("assets = %+v", res.BrokerAssets)
	}
	want := FailedBroker{KeyID: "k2", AccountNickname: "토스", BrokerCode: "TOSS", Reason: ReasonDecryptFailed,
		Message: reasonMessages[ReasonDecryptFailed]}
	if len(res.FailedBrokers) != 1 || res.FailedBrokers[0] != want {
		t.Fatalf("failedBrokers = %+v", res.FailedBrokers)
	}
	raw, _ := json.Marshal(res)
	if !strings.Contains(string(raw), `"failedBrokers":[{"keyId":"k2","accountNickname":"토스","brokerCode":"TOSS","reason":"DECRYPT_FAILED","message":`) {
		t.Errorf("json = %s", raw)
	}
}

func TestEveryKeyFailingGivesEmptyDashboardWithFailures(t *testing.T) {
	clients := &countingClients{Clients: broker.NewClients()}
	keys := splitKeys{skipped: []broker.Key{key("k1", "TOSS", "", false), key("k2", "TOSS", "토스", true)}}

	res, err := NewService(keys, clients).Build(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if !res.HasKeys || !res.AllFailed() || clients.calls != 0 {
		t.Fatalf("hasKeys=%v allFailed=%v calls=%d", res.HasKeys, res.AllFailed(), clients.calls)
	}
	if len(res.FailedBrokers) != 2 || res.FailedBrokers[0].AccountNickname != "TOSS" || res.FailedBrokers[1].Reason != ReasonDecryptFailed {
		t.Fatalf("failedBrokers = %+v", res.FailedBrokers)
	}
	amount(t, "totalEvaluation", "0", res.TotalEvaluation)

	apiOnly := &fakeClient{code: "KIS", err: errors.New("timeout")}
	res, err = NewService(fakeKeys{key("k1", "KIS", "", false)}, broker.NewClients(apiOnly)).Build(context.Background(), "u1")
	if err != nil || !res.AllFailed() || res.FailedBrokers[0].Reason != ReasonAPIFailed {
		t.Fatalf("api-only: err=%v %+v", err, res.FailedBrokers)
	}
}

func TestStreamRoundSendsErrorEvents(t *testing.T) {
	ctx := context.Background()
	kis := &fakeClient{code: "KIS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}
	ok := NewHandler(NewService(fakeKeys{key("k1", "KIS", "메인", true)}, broker.NewClients(kis)), nil, nil).round(ctx, "u1").events
	if got := string(ok); !strings.HasPrefix(got, "event:dashboard\ndata:{") || strings.Contains(got, "event:error") {
		t.Fatalf("ok round = %q", got)
	}

	allFailed := splitKeys{skipped: []broker.Key{key("k1", "TOSS", "", false)}}
	got := string(NewHandler(NewService(allFailed, broker.NewClients()), nil, nil).round(ctx, "u1").events)
	parts := strings.SplitAfter(got, "\n\n")
	if len(parts) != 3 || !strings.HasPrefix(parts[0], "event:dashboard\n") || !strings.Contains(parts[0], `"reason":"DECRYPT_FAILED"`) ||
		parts[1] != "event:error\ndata:{\"code\":\"ALL_BROKERS_FAILED\",\"message\":\""+allBrokersFailed.Message+"\"}\n\n" {
		t.Fatalf("all failed round = %q", got)
	}

	broken := splitKeys{err: errors.New("db down")}
	got = string(NewHandler(NewService(broken, broker.NewClients()), nil, nil).round(ctx, "u1").events)
	if got != "event:error\ndata:{\"code\":\"DASHBOARD_FAILED\",\"message\":\""+dashboardFailed.Message+"\"}\n\n" {
		t.Fatalf("failed round = %q", got)
	}

	gone, cancel := context.WithCancel(ctx)
	cancel()
	if out := NewHandler(NewService(broken, broker.NewClients()), nil, nil).round(gone, "u1").events; out != nil {
		t.Fatalf("gone round = %q", out)
	}
}

func TestBrokerAuthFailureShowsItsOwnMessage(t *testing.T) {
	authErr := &broker.APIError{Broker: "TOSS", Step: "토큰 발급", Kind: broker.FailAuth, Detail: "HTTP 401"}
	toss := &fakeClient{code: "TOSS", err: authErr}
	kis := &fakeClient{code: "KIS", bal: broker.Balance{TotalEvaluationAmount: n("0"), Positions: []broker.Position{}}}
	keys := fakeKeys{key("k1", "TOSS", "토스", true), key("k2", "KIS", "", false)}
	res, err := NewService(keys, broker.NewClients(toss, kis)).Build(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.FailedBrokers) != 1 || res.FailedBrokers[0] != (FailedBroker{KeyID: "k1", AccountNickname: "토스",
		BrokerCode: "TOSS", Reason: ReasonAPIFailed, Message: authErr.UserMessage()}) {
		t.Fatalf("failedBrokers = %+v", res.FailedBrokers)
	}
	if !strings.Contains(res.FailedBrokers[0].Message, "증권사 키") {
		t.Fatalf("message = %q", res.FailedBrokers[0].Message)
	}
	/* the real zero account still counts as an account */
	if len(res.BrokerAssets) != 1 || res.BrokerAssets[0].KeyID != "k2" || res.AllFailed() {
		t.Fatalf("assets = %+v", res.BrokerAssets)
	}
}
