package broker

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

/* Every symbol, quantity, price and amount below is made up. */

func TestTossHoldingKeepsAFractionOfAShare(t *testing.T) {
	var raw map[string]any
	if err := json.Unmarshal([]byte(`{"result":{
		"totalPurchaseAmount":{"krw":"210000","usd":"40"},
		"marketValue":{"amount":{"krw":"240000","usd":"50"}},
		"profitLoss":{"amount":{"krw":"30000","usd":"10"},"rate":"0.1429"},
		"items":[
			{"symbol":"TESTA","marketCountry":"US","currency":"USD","quantity":"0.25","averagePurchasePrice":"160","lastPrice":"200",
			 "marketValue":{"amount":"50","purchaseAmount":"40"},"profitLoss":{"amount":"10","rate":"0.25"}},
			{"symbol":"000001","marketCountry":"KR","currency":"KRW","quantity":"3","averagePurchasePrice":"70000","lastPrice":"80000",
			 "marketValue":{"amount":"240000","purchaseAmount":"210000"},"profitLoss":{"amount":"30000","rate":"0.1429"}},
			{"symbol":"000002","marketCountry":"KR","currency":"KRW","quantity":"2.000000","marketValue":{"amount":"0","purchaseAmount":"0"}},
			{"symbol":"000003","marketCountry":"KR","currency":"KRW","quantity":7,"marketValue":{"amount":"0","purchaseAmount":"0"}},
			{"symbol":"000004","marketCountry":"KR","currency":"KRW","quantity":"1,234.5","marketValue":{"amount":"0","purchaseAmount":"0"}},
			{"symbol":"000005","marketCountry":"KR","currency":"KRW","quantity":null,"marketValue":{"amount":"0","purchaseAmount":"0"}}
		]}}`), &raw); err != nil {
		t.Fatal(err)
	}
	b, err := ParseTossBalance(raw, *dec(must(jv.Parse("1250"))))
	if err != nil {
		t.Fatal(err)
	}
	/* a whole number of shares prints as before, whatever zeros Toss pads it with */
	want := []string{"0.25", "3", "2", "7", "1234.5", "0"}
	for i, p := range b.Positions {
		if p.Quantity.String() != want[i] {
			t.Errorf("quantity of %s = %s, want %s", p.StockCode, p.Quantity, want[i])
		}
		if out, _ := json.Marshal(p.Quantity); string(out) != want[i] {
			t.Errorf("JSON quantity of %s = %s, want %s", p.StockCode, out, want[i])
		}
	}
	/* the quarter share keeps what Toss says it is worth: 50 USD, 62,500 won at 1,250 */
	quarter := b.Positions[0]
	for name, got := range map[string][2]string{
		"evaluation":        {quarter.EvaluationAmount.String(), "50"},
		"evaluation in won": {quarter.EvaluationAmountKrw.String(), "62500"},
		"profit":            {quarter.ProfitAmount.String(), "10"},
		"profit rate":       {quarter.ProfitRate.String(), "25.00"},
		"total evaluation":  {b.TotalEvaluationAmount.String(), "302500"},
	} {
		if got[0] != got[1] {
			t.Errorf("%s = %s, want %s", name, got[0], got[1])
		}
	}
}

func TestTossTransactionQuantityHasNoPaddedZeros(t *testing.T) {
	for sent, want := range map[string]string{`"0.2500"`: "0.25", `"3.000"`: "3", `"3"`: "3"} {
		var o map[string]any
		if err := json.Unmarshal([]byte(`{"transactionType":"BUY","quantity":`+sent+`}`), &o); err != nil {
			t.Fatal(err)
		}
		if got := tossTransaction(o); got.QuantityExact == nil || got.QuantityExact.String() != want {
			t.Errorf("quantity %s = %v, want %s", sent, got.QuantityExact, want)
		}
	}
}

func TestBalanceSaysWhenTheStoredAccountIsNotListed(t *testing.T) {
	s := &accountsServer{accounts: twoAccounts}
	c := s.client(t)
	ctx := context.Background()
	/* 3 and 5 are the accounts Toss lists. A stored value that is neither falls back to the first;
	   a key that stores none uses the first without having lost anything */
	for _, tc := range []struct {
		stored   *string
		fallback bool
	}{{text("5"), false}, {text("3"), false}, {text("9"), true}, {text("00000002222"), true}, {text(""), false}, {text("  "), false}, {nil, false}} {
		b, err := c.FetchBalance(ctx, "ak", "as", tc.stored)
		if err != nil {
			t.Fatal(err)
		}
		if b.AccountFallback != tc.fallback {
			t.Errorf("stored %q: accountFallback = %v, want %v", strOr(tc.stored), b.AccountFallback, tc.fallback)
		}
	}
	if _, used := s.seen(); used != "5,3,3,3,3,3,3" {
		t.Fatalf("accounts used = %s", used)
	}
}

func TestDeletedKeyIsNotFoundWhenChanged(t *testing.T) {
	const owner = "01TESTOWNER000000000000000"
	store := &rows{keys: map[string]Key{}}
	svc := NewKeyService(store, testCipher(t), NewClients(NewTossClient("http://127.0.0.1:1", tossPaths())))
	ctx := context.Background()
	made, err := svc.Register(ctx, owner, KeyInput{BrokerCode: text(Toss), AppKey: text("ak"), AppSecret: text("as"),
		Nickname: text("처음")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, owner, made.ID, KeyInput{AccountNo: text("5")}); err != nil {
		t.Fatalf("update of a key in use: %v", err)
	}
	if err := svc.Delete(ctx, owner, made.ID); err != nil {
		t.Fatal(err)
	}
	saves, stored := store.saves, store.keys[made.ID]

	_, err = svc.Update(ctx, owner, made.ID, KeyInput{AccountNo: text("3"), Nickname: text("다시")})
	wantProblem(t, err, 404, "INV001", "등록된 증권사 키를 찾을 수 없습니다.")
	_, err = svc.Update(ctx, owner, made.ID, KeyInput{AppKey: text("ak2"), AppSecret: text("as2")})
	wantProblem(t, err, 404, "INV001", "")
	_, err = svc.Rename(ctx, owner, made.ID, text("다시"))
	wantProblem(t, err, 404, "INV001", "")
	_, err = svc.Accounts(ctx, owner, made.ID)
	wantProblem(t, err, 404, "INV001", "")
	/* someone else still learns nothing about the key: 403 as before, deleted or not */
	_, err = svc.Update(ctx, "01TESTSTRANGER00000000000", made.ID, KeyInput{Nickname: text("남")})
	wantProblem(t, err, 403, "COMMON403", "")

	if after := store.keys[made.ID]; store.saves != saves || after.UseYn != "N" || *after.AccountNo != "5" || *after.Nickname != "처음" ||
		after.AppKey != stored.AppKey || after.AppSecret != stored.AppSecret {
		t.Fatalf("the deleted key was written: saves %d → %d, %+v", saves, store.saves, after)
	}
}
