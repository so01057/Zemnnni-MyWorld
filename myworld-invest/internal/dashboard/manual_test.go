package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

/* Every code, name, price and rate below is made up. */

type fakeManual struct {
	list []ManualPosition
	err  error
}

func (f fakeManual) Positions(context.Context, string) ([]ManualPosition, error) {
	return f.list, f.err
}

func hand(label, code, currency string, quantity int64, avg string, current *jv.Decimal) ManualPosition {
	return ManualPosition{AccountLabel: label, StockCode: code, StockName: s(code + " 이름"), Market: s("TEST"),
		Currency: currency, Quantity: jv.FromInt(quantity), AvgPrice: *n(avg), CurrentPrice: current}
}

func build(t *testing.T, keys Keys, clients ClientFor, list ...ManualPosition) Response {
	t.Helper()
	res, err := NewService(keys, clients).WithManual(fakeManual{list: list}).Build(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestUserWithoutKeysGetsDashboardOfDomesticManualHoldings(t *testing.T) {
	clients := &countingClients{Clients: broker.NewClients()}
	res := build(t, fakeKeys{}, clients,
		hand("키움", "000001", "KRW", 10, "1000", n("1500")),
		hand("키움", "000002", "KRW", 4, "2500", n("2000")),
		hand("연금", "000001", "KRW", 5, "1000", n("1500")))

	if res.HasKeys || !res.HasManual || res.ManualFxMissing || res.AllFailed() || clients.calls != 0 {
		t.Fatalf("hasKeys=%v hasManual=%v fxMissing=%v allFailed=%v calls=%d", res.HasKeys, res.HasManual, res.ManualFxMissing,
			res.AllFailed(), clients.calls)
	}
	amount(t, "totalEvaluation", "30500", res.TotalEvaluation)
	amount(t, "totalPurchase", "25000", res.TotalPurchase)
	amount(t, "totalProfit", "5500", res.TotalProfit)
	amount(t, "totalProfitRate", "22", res.TotalProfitRate)
	amount(t, "domesticEvaluationKrw", "30500", res.DomesticEvaluationKrw)
	amount(t, "domesticPurchaseKrw", "25000", res.DomesticPurchaseKrw)
	known(t, "foreignEvaluationKrw", "0", res.ForeignEvaluationKrw)
	if len(res.FailedBrokers) != 0 || len(res.Transactions) != 0 {
		t.Fatalf("failedBrokers=%+v transactions=%+v", res.FailedBrokers, res.Transactions)
	}

	if len(res.Positions) != 3 {
		t.Fatalf("positions = %+v", res.Positions)
	}
	top := res.Positions[0]
	if top.StockCode != "000001" || top.AccountNickname != "키움" || top.BrokerCode != ManualBroker ||
		top.KeyID != ManualKeyID("키움") || top.Currency != "KRW" || top.Quantity.String() != "10" {
		t.Fatalf("top = %+v", top)
	}
	amount(t, "avgPrice", "1000", *top.AvgPrice)
	amount(t, "currentPrice", "1500", *top.CurrentPrice)
	amount(t, "evaluationAmount", "15000", *top.EvaluationAmount)
	amount(t, "evaluationAmountKrw", "15000", *top.EvaluationAmountKrw)
	amount(t, "profitAmount", "5000", *top.ProfitAmount)
	amount(t, "profitRate", "50", *top.ProfitRate)
	amount(t, "weight", "49.18", top.Weight)
	/* a loss: 4 × 2000 against 4 × 2500 */
	loss := res.Positions[1]
	amount(t, "loss profitAmount", "-2000", *loss.ProfitAmount)
	amount(t, "loss profitRate", "-20", *loss.ProfitRate)

	/* one BrokerAsset per label, the same keyId for every row of the label */
	if len(res.BrokerAssets) != 2 {
		t.Fatalf("assets = %+v", res.BrokerAssets)
	}
	kiwoom, pension := res.BrokerAssets[0], res.BrokerAssets[1]
	if kiwoom.KeyID != ManualKeyID("키움") || kiwoom.AccountNickname != "키움" || kiwoom.BrokerCode != ManualBroker ||
		pension.KeyID != ManualKeyID("연금") || kiwoom.KeyID == pension.KeyID || res.Positions[1].KeyID != kiwoom.KeyID {
		t.Fatalf("assets = %+v", res.BrokerAssets)
	}
	amount(t, "asset 키움", "23000", kiwoom.EvaluationAmount)
	amount(t, "asset 연금", "7500", pension.EvaluationAmount)
	amount(t, "asset weight 키움", "75.41", kiwoom.Weight)
	amount(t, "asset weight 연금", "24.59", pension.Weight)

	raw, _ := json.Marshal(res)
	for _, want := range []string{`"hasKeys":false`, `"hasManual":true`, `"manualFxMissing":false`, `"brokerCode":"MANUAL"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s missing in %s", want, raw)
		}
	}
}

func TestForeignManualHoldingUsesTheRateABrokerAccountGave(t *testing.T) {
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{
		TotalEvaluationAmount: n("400000"), TotalPurchaseAmount: n("500000"), TotalProfitAmount: n("-100000"),
		ForeignEvaluationUsd: n("320"), ForeignEvaluationKrw: n("400000"), ForeignPurchaseKrw: n("500000"), UsdKrwRate: n("1250"),
		Positions: []broker.Position{{StockCode: "TESTA", Currency: s("USD"), Quantity: jv.FromInt(2), EvaluationAmount: n("320"),
			EvaluationAmountKrw: n("400000")}},
	}}
	res := build(t, fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(toss),
		hand("해외", "TESTB", "USD", 3, "100.5", n("120.25")),
		hand("해외", "000001", "KRW", 10, "1000", n("1500")))

	if !res.HasKeys || !res.HasManual || res.ManualFxMissing {
		t.Fatalf("hasKeys=%v hasManual=%v fxMissing=%v", res.HasKeys, res.HasManual, res.ManualFxMissing)
	}
	/* 3 × 120.25 = 360.75 USD → 450938 KRW (450937.5 half up); bought at 3 × 100.5 = 301.5 USD → 376875 KRW */
	known(t, "foreignEvaluationUsd", "680.75", res.ForeignEvaluationUsd)
	known(t, "foreignEvaluationKrw", "850938", res.ForeignEvaluationKrw)
	known(t, "foreignPurchaseKrw", "876875", res.ForeignPurchaseKrw)
	known(t, "foreignProfitKrw", "-25937", res.ForeignProfitKrw)
	amount(t, "domesticEvaluationKrw", "15000", res.DomesticEvaluationKrw)
	amount(t, "totalEvaluation", "865938", res.TotalEvaluation)
	amount(t, "totalPurchase", "886875", res.TotalPurchase)
	amount(t, "totalProfit", "-20937", res.TotalProfit)
	known(t, "usdKrwRate", "1250", res.UsdKrwRate)

	var usd Position
	for _, p := range res.Positions {
		if p.StockCode == "TESTB" {
			usd = p
		}
	}
	if usd.Currency != "USD" || usd.BrokerCode != ManualBroker {
		t.Fatalf("usd = %+v", usd)
	}
	amount(t, "usd evaluationAmount", "360.75", *usd.EvaluationAmount)
	amount(t, "usd evaluationAmountKrw", "450938", *usd.EvaluationAmountKrw)
	amount(t, "usd profitAmount", "59.25", *usd.ProfitAmount)
	amount(t, "usd profitRate", "19.65", *usd.ProfitRate)
	/* 450938 × 100 / 865938 = 52.075, half up */
	amount(t, "usd weight", "52.08", usd.Weight)

	if len(res.BrokerAssets) != 2 || res.BrokerAssets[0].KeyID != "k1" || res.BrokerAssets[1].KeyID != ManualKeyID("해외") {
		t.Fatalf("assets = %+v", res.BrokerAssets)
	}
	amount(t, "asset 해외", "465938", res.BrokerAssets[1].EvaluationAmount)
}

func TestForeignManualHoldingWithoutRateIsLeftOutAndFlagged(t *testing.T) {
	res := build(t, fakeKeys{}, broker.NewClients(),
		hand("해외", "TESTB", "USD", 3, "100", n("120")),
		hand("해외", "TESTC", "JPY", 1, "100", n("90")),
		hand("국내", "000001", "KRW", 10, "1000", n("1500")))

	if !res.ManualFxMissing || !res.HasManual {
		t.Fatalf("fxMissing=%v hasManual=%v", res.ManualFxMissing, res.HasManual)
	}
	amount(t, "totalEvaluation", "15000", res.TotalEvaluation)
	amount(t, "totalPurchase", "10000", res.TotalPurchase)
	known(t, "foreignEvaluationUsd", "360", res.ForeignEvaluationUsd)
	known(t, "foreignEvaluationKrw", "null", res.ForeignEvaluationKrw)
	known(t, "usdKrwRate", "null", res.UsdKrwRate)
	for _, p := range res.Positions {
		if p.Currency == "KRW" {
			amount(t, "krw weight", "100", p.Weight)
			continue
		}
		/* its own-currency figures still show; only the KRW ones are missing */
		if p.EvaluationAmountKrw != nil || p.EvaluationAmount == nil || p.ProfitRate == nil || !p.Weight.IsZero() {
			t.Fatalf("%s = %+v", p.StockCode, p)
		}
	}
	amount(t, "asset 해외", "0", res.BrokerAssets[0].EvaluationAmount)
	amount(t, "asset 국내", "15000", res.BrokerAssets[1].EvaluationAmount)
	raw, _ := json.Marshal(res)
	if !strings.Contains(string(raw), `"manualFxMissing":true`) {
		t.Errorf("json = %s", raw)
	}

	/* a broker rate of zero (Kiwoom, or Toss when its rate call failed) is no rate */
	kiwoom := &fakeClient{code: "KIWOOM", bal: broker.Balance{TotalEvaluationAmount: n("0"), UsdKrwRate: jv.Zero().Ptr()}}
	res = build(t, fakeKeys{key("k1", "KIWOOM", "", false)}, broker.NewClients(kiwoom), hand("해외", "TESTB", "USD", 3, "100", nil))
	if !res.ManualFxMissing {
		t.Fatal("a foreign holding without a rate is flagged even when its quote failed")
	}
}

func TestManualHoldingWithoutQuoteShowsNullPriceAndAddsNothing(t *testing.T) {
	res := build(t, fakeKeys{}, broker.NewClients(),
		hand("키움", "000001", "KRW", 10, "1000", n("1500")),
		hand("키움", "000002", "KRW", 7, "3000", nil))

	amount(t, "totalEvaluation", "15000", res.TotalEvaluation)
	amount(t, "totalPurchase", "10000", res.TotalPurchase)
	amount(t, "totalProfit", "5000", res.TotalProfit)
	if len(res.FailedBrokers) != 0 || res.ManualFxMissing || len(res.Positions) != 2 {
		t.Fatalf("failedBrokers=%+v fxMissing=%v positions=%+v", res.FailedBrokers, res.ManualFxMissing, res.Positions)
	}
	missing := res.Positions[1]
	if missing.StockCode != "000002" || missing.CurrentPrice != nil || missing.EvaluationAmount != nil ||
		missing.EvaluationAmountKrw != nil || missing.ProfitAmount != nil || missing.ProfitRate != nil || missing.Quantity.String() != "7" {
		t.Fatalf("missing = %+v", missing)
	}
	amount(t, "missing avgPrice", "3000", *missing.AvgPrice)
	amount(t, "missing weight", "0", missing.Weight)
	raw, _ := json.Marshal(missing)
	if !strings.Contains(string(raw), `"currentPrice":null`) || !strings.Contains(string(raw), `"evaluationAmountKrw":null`) {
		t.Errorf("json = %s", raw)
	}

	/* every quote failing still gives a dashboard with the label listed at zero */
	res = build(t, fakeKeys{}, broker.NewClients(), hand("키움", "000002", "KRW", 7, "3000", nil))
	if !res.HasManual || res.AllFailed() || len(res.BrokerAssets) != 1 {
		t.Fatalf("hasManual=%v assets=%+v", res.HasManual, res.BrokerAssets)
	}
	amount(t, "totalEvaluation", "0", res.TotalEvaluation)
	amount(t, "asset weight", "0", res.BrokerAssets[0].Weight)
}

func TestManualHoldingsKeepAllBrokersFailedAway(t *testing.T) {
	ctx := context.Background()
	kis := &fakeClient{code: "KIS", err: errors.New("timeout")}
	keys := splitKeys{ok: []broker.Key{key("k1", "KIS", "메인", true)}, skipped: []broker.Key{key("k2", "TOSS", "토스", true)}}
	clients := broker.NewClients(kis)
	manual := fakeManual{list: []ManualPosition{hand("키움", "000001", "KRW", 10, "1000", n("1500"))}}

	svc := NewService(keys, clients).WithManual(manual)
	res, err := svc.Build(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if !res.HasKeys || res.AllFailed() || len(res.FailedBrokers) != 2 {
		t.Fatalf("hasKeys=%v allFailed=%v failedBrokers=%+v", res.HasKeys, res.AllFailed(), res.FailedBrokers)
	}
	amount(t, "totalEvaluation", "15000", res.TotalEvaluation)
	got := string(NewHandler(svc, nil, nil).round(ctx, "u1").events)
	if !strings.HasPrefix(got, "event:dashboard\n") || strings.Contains(got, "event:error") ||
		!strings.Contains(got, `"reason":"DECRYPT_FAILED"`) || !strings.Contains(got, `"reason":"API_FAILED"`) {
		t.Fatalf("round = %q", got)
	}

	/* the same accounts without a hand-written holding do send it */
	got = string(NewHandler(NewService(keys, clients).WithManual(fakeManual{}), nil, nil).round(ctx, "u1").events)
	if !strings.Contains(got, `"code":"ALL_BROKERS_FAILED"`) {
		t.Fatalf("round without manual = %q", got)
	}

	/* keys that did not decrypt and nothing else: the dashboard is built from the holdings */
	res, err = NewService(splitKeys{skipped: keys.skipped}, clients).WithManual(manual).Build(ctx, "u1")
	if err != nil || !res.HasKeys || res.AllFailed() || len(res.Positions) != 1 || len(res.FailedBrokers) != 1 {
		t.Fatalf("err=%v %+v", err, res)
	}
}

func TestManualHoldingsThatCannotBeReadFailTheDashboard(t *testing.T) {
	_, err := NewService(fakeKeys{}, broker.NewClients()).WithManual(fakeManual{err: errors.New("db down")}).Build(context.Background(), "u1")
	if err == nil {
		t.Fatal("want the error")
	}
}

func TestSnapshotCountsAccountsWithoutManualGroups(t *testing.T) {
	ctx := context.Background()
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("100"), Positions: []broker.Position{
		{StockCode: "000001", Currency: s("KRW"), Quantity: jv.FromInt(1), EvaluationAmount: n("100")},
	}}}
	manual := fakeManual{list: []ManualPosition{
		hand("키움", "000002", "KRW", 10, "1000", n("1500")),
		hand("연금", "000003", "KRW", 5, "1000", n("1500")),
	}}

	/* one account and two hand-written groups: three BrokerAssets, yet every account is in */
	keys := fakeKeys{key("k1", "TOSS", "토스", true)}
	res, target, err := NewService(keys, broker.NewClients(toss)).WithManual(manual).Snapshot(ctx, "u1", broker.Toss)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.BrokerAssets) != 3 || !target.Complete || target.AppKey != keys[0].AppKey {
		t.Fatalf("assets=%d complete=%v credential=%+v", len(res.BrokerAssets), target.Complete, target.Credential)
	}

	/* a failed account is not made up for by a hand-written group */
	down := &fakeClient{code: "TOSS", err: errors.New("timeout")}
	one := fakeManual{list: manual.list[:1]}
	res, target, err = NewService(keys, broker.NewClients(down)).WithManual(one).Snapshot(ctx, "u1", broker.Toss)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.BrokerAssets) != 1 || target.Complete {
		t.Fatalf("assets=%d complete=%v, want an incomplete round", len(res.BrokerAssets), target.Complete)
	}
}
