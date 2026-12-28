package dashboard

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/quote"
)

/* made-up credentials, plain to see in anything that keeps them */
const (
	plainAppKey    = "test-plain-app-key"
	plainAppSecret = "test-plain-app-secret"
)

/* userKeys gives each user their own keys */
type userKeys map[string][]broker.Key

func (u userKeys) Decrypted(_ context.Context, userID string) ([]broker.Key, []broker.Key, error) {
	return u[userID], nil, nil
}

/* masterNames is a stock master of a few names that counts its lookups */
type masterNames struct {
	names map[string]string
	err   error
	asked []string
}

func (m *masterNames) StockName(_ context.Context, code string) (string, bool, error) {
	m.asked = append(m.asked, code)
	name, ok := m.names[code]
	return name, ok, m.err
}

/*
pagedClient is a broker that gives transactions in pages, as Toss does: pages holds the pages of

	each app key by cursor. It records what it was asked.
*/
type pagedClient struct {
	fakeClient
	mu      sync.Mutex
	pages   map[string]map[string]broker.TxPage
	asked   []string
	queries []broker.TxQuery
	pageErr error
}

func (c *pagedClient) FetchTransactionPage(_ context.Context, appKey, _ string, _ *string, q broker.TxQuery) (broker.TxPage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = append(c.asked, appKey+":"+q.Cursor)
	c.queries = append(c.queries, q)
	if c.pageErr != nil {
		return broker.TxPage{}, c.pageErr
	}
	page, ok := c.pages[appKey][q.Cursor]
	if !ok {
		return broker.TxPage{}, &broker.APIError{Broker: broker.Toss, Kind: broker.FailResponse, Status: http.StatusBadRequest}
	}
	return page, nil
}

/* line is one made-up transaction; its code tells it from every other */
func line(code, date string, pending bool) broker.Transaction {
	return broker.Transaction{StockCode: code, TradeDate: date, SettlementDate: date, Type: broker.TxBuy, TradeType: broker.TxBuy,
		Flow: broker.FlowOut, Pending: pending, Quantity: 1, Amount: n("1")}
}

func TestTransactionsGetTheirNameAndType(t *testing.T) {
	captureLog(t)
	toss := &fakeClient{code: broker.Toss,
		bal: broker.Balance{Positions: []broker.Position{{StockCode: "005930", StockName: s("가짜전자")}}},
		txs: []broker.Transaction{
			line("005930", "2026-12-05", false),
			line("AAPL", "2026-12-04", false),
			line("ZZZZ", "2026-12-03", false),
			{TradeDate: "2026-12-02", Type: broker.TxDeposit, Flow: broker.FlowIn, Amount: n("5000"), SettlementDate: "2026-12-02"},
			{TradeDate: "2026-12-01", StockCode: "AAPL", Type: broker.TxDividend, Flow: broker.FlowIn, Amount: n("1.5"), Tax: n("0.2"),
				Fee: n("0"), NetAmount: n("1.3"), SettlementDate: "2026-12-01", Currency: s(broker.USD)},
		}}
	kis := &fakeClient{code: "KIS", txs: []broker.Transaction{
		{TradeDate: "2026-11-30", StockCode: "000660", StockName: s("증권사가 준 이름"), TradeType: "SELL", Quantity: 2, Price: n("10"), Amount: n("20")},
	}}
	master := &masterNames{names: map[string]string{"AAPL": "가짜애플", "005930": "마스터 이름"}}
	svc := NewService(fakeKeys{key("k1", broker.Toss, "", false), key("k2", "KIS", "", false)}, broker.NewClients(toss, kis)).WithNames(master)

	res, err := svc.Build(context.Background(), "u1")
	if err != nil || len(res.Transactions) != 4 {
		t.Fatalf("dashboard = %+v %v", res.Transactions, err)
	}
	names := func(txs []Transaction) string {
		var out []string
		for _, x := range txs {
			if x.StockName == nil {
				out = append(out, "<nil>")
			} else {
				out = append(out, *x.StockName)
			}
		}
		return strings.Join(out, ",")
	}
	/* held position first, then the master, then the code; a broker's name stays */
	if got := names(res.Transactions); got != "가짜전자,가짜애플,ZZZZ,증권사가 준 이름" {
		t.Errorf("dashboard names = %s", got)
	}
	/* the list knows no positions: the master, then the code; no stock, no name */
	more, err := svc.Transactions(context.Background(), "u1", TxFilter{}, "")
	if err != nil || len(more.Transactions) != 6 {
		t.Fatalf("list = %+v %v", more.Transactions, err)
	}
	if got := names(more.Transactions); got != "마스터 이름,가짜애플,ZZZZ,<nil>,가짜애플,증권사가 준 이름" {
		t.Errorf("list names = %s", got)
	}
	deposit, dividend, sold := more.Transactions[3], more.Transactions[4], res.Transactions[3]
	if deposit.Type != broker.TxDeposit || deposit.TradeType != "" || deposit.Flow != broker.FlowIn || deposit.StockCode != "" ||
		deposit.QuantityExact != nil || !deposit.Settled || *deposit.SettlementDate != "2026-12-02" {
		t.Errorf("deposit = %+v", deposit)
	}
	if dividend.Type != broker.TxDividend || dividend.Currency != broker.USD || dividend.Tax.String() != "0.2" || dividend.NetAmount.String() != "1.3" {
		t.Errorf("dividend = %+v", dividend)
	}
	/* a broker that only knows trades: the type comes from tradeType, which stays as it was */
	if sold.Type != broker.TxSell || sold.TradeType != "SELL" || sold.Flow != broker.FlowIn || sold.QuantityExact.String() != "2" ||
		sold.SettlementDate != nil || !sold.Settled || sold.BrokerCode != "KIS" {
		t.Errorf("KIS trade = %+v", sold)
	}
	/* the first screens' fields are still there under their names */
	raw, _ := json.Marshal(res.Transactions[0])
	for _, field := range []string{`"keyId"`, `"accountNickname"`, `"tradeDate"`, `"stockCode"`, `"stockName"`, `"tradeType":"BUY"`,
		`"currency"`, `"quantity"`, `"price"`, `"amount"`, `"brokerCode"`, `"type":"BUY"`, `"settled":true`} {
		if !strings.Contains(string(raw), field) {
			t.Errorf("transaction JSON has no %s: %s", field, raw)
		}
	}

	/* a name is looked up once and remembered, a code without one too */
	if _, err := svc.Build(context.Background(), "u1"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(master.asked, ","); got != "AAPL,ZZZZ,005930" {
		t.Errorf("master lookups = %s, want AAPL,ZZZZ,005930 once each", got)
	}

	/* a master that fails leaves the code, and the dashboard still comes */
	failing := NewService(fakeKeys{key("k1", broker.Toss, "", false)}, broker.NewClients(toss)).WithNames(&masterNames{err: errors.New("down")})
	res, err = failing.Build(context.Background(), "u1")
	if err != nil || *res.Transactions[1].StockName != "AAPL" {
		t.Fatalf("failing master: %v %+v", err, res.Transactions)
	}
}

/*
The dashboard carries buys and sells only, whatever a broker mixes into its newest lines: the
screens that draw that list know no other type. Every other line is in the list of
GET /api/v1/invest/transactions, and only there.
*/
func TestDashboardCarriesTradesOnlyAndTheListCarriesTheRest(t *testing.T) {
	captureLog(t)
	other := func(typ, flow, date string, pending bool) broker.Transaction {
		return broker.Transaction{TradeDate: date, SettlementDate: date, Type: typ, Flow: flow, Pending: pending, Amount: n("10")}
	}
	sell := line("SOLD", "2026-12-07", false)
	sell.Type, sell.TradeType, sell.Flow = broker.TxSell, broker.TxSell, broker.FlowIn
	undone := line("UNDONE", "2026-12-03", false)
	undone.Cancelled = true
	mixed := []broker.Transaction{
		other(broker.TxDeposit, broker.FlowIn, "2026-12-11", true),
		line("BOUGHT", "2026-12-10", true),
		other(broker.TxDividend, broker.FlowIn, "2026-12-09", false),
		other(broker.TxInterest, broker.FlowIn, "2026-12-08", false),
		sell,
		other(broker.TxWithdrawal, broker.FlowOut, "2026-12-06", false),
		other(broker.TxExchange, broker.FlowOut, "2026-12-05", false),
		other(broker.TxFee, broker.FlowOut, "2026-12-04", false),
		undone,
		other(broker.TxTransferIn, "", "2026-12-02", false),
		other(broker.TxTransferOut, "", "2026-12-01", false),
		other(broker.TxOther, "", "2026-11-30", false),
	}
	/* a Toss that gives the same mixed lines to the dashboard's read and to the paged one */
	toss := &pagedClient{fakeClient: fakeClient{code: broker.Toss, txs: mixed},
		pages: map[string]map[string]broker.TxPage{"test-key-a": {"": {Items: mixed}}}}
	keys := userKeys{"u1": {{ID: "ka", BrokerCode: broker.Toss, AppKey: "test-key-a", AppSecret: plainAppSecret}}}
	svc := NewService(keys, broker.NewClients(toss))
	ctx := context.Background()

	res, err := svc.Build(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range res.Transactions {
		if (x.Type != broker.TxBuy && x.Type != broker.TxSell) || x.TradeType != x.Type {
			t.Errorf("the dashboard carries a line that is no trade: %+v", x)
		}
		got = append(got, x.StockCode)
	}
	if strings.Join(got, " ") != "BOUGHT SOLD UNDONE" {
		t.Fatalf("dashboard trades = %v", got)
	}
	raw, _ := json.Marshal(res)
	for _, typ := range []string{broker.TxDeposit, broker.TxDividend, broker.TxInterest, broker.TxWithdrawal, broker.TxExchange,
		broker.TxFee, broker.TxTransferIn, broker.TxTransferOut, broker.TxOther} {
		if strings.Contains(string(raw), `"type":"`+typ+`"`) {
			t.Errorf("the dashboard answer has a %s line", typ)
		}
	}

	list, err := svc.Transactions(ctx, "u1", TxFilter{}, "")
	if err != nil || len(list.Transactions) != len(mixed) || list.HasNext {
		t.Fatalf("list = %d lines, hasNext %v, %v", len(list.Transactions), list.HasNext, err)
	}
	for i, x := range list.Transactions {
		if x.Type != mixed[i].Type || x.TradeDate != mixed[i].TradeDate || x.Flow != mixed[i].Flow || x.Settled == mixed[i].Pending {
			t.Errorf("list line %d = %+v, want %+v", i, x, mixed[i])
		}
	}
}

func TestUnsettledTransactionsComeFirstThenTheNewest(t *testing.T) {
	captureLog(t)
	one := &fakeClient{code: broker.Toss, txs: []broker.Transaction{
		line("P-OLD", "2026-12-02", true), line("S-NEW", "2026-12-09", false), line("S-OLD", "2026-12-01", false)}}
	two := &fakeClient{code: "KIS", txs: []broker.Transaction{line("P-NEW", "2026-12-08", true), line("S-MID", "2026-12-05", false)}}
	svc := NewService(fakeKeys{key("k1", broker.Toss, "", false), key("k2", "KIS", "", false)}, broker.NewClients(one, two))
	res, err := svc.Build(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range res.Transactions {
		got = append(got, x.StockCode)
	}
	if strings.Join(got, " ") != "P-NEW P-OLD S-NEW S-MID S-OLD" {
		t.Fatalf("order = %v", got)
	}
	if res.Transactions[0].Settled || !res.Transactions[2].Settled {
		t.Fatalf("settled flags = %v %v", res.Transactions[0].Settled, res.Transactions[2].Settled)
	}
}

/* history is count settled lines of one account, newest first from day, in pages of size */
func history(account string, count, size int, day time.Time, pending int) map[string]broker.TxPage {
	pages := map[string]broker.TxPage{}
	cursor := ""
	for at := 0; at < count; at += size {
		var page broker.TxPage
		for i := at; i < min(at+size, count); i++ {
			date := day.AddDate(0, 0, -i).Format(time.DateOnly)
			page.Items = append(page.Items, line(fmt.Sprintf("%s-%03d", account, i), date, i < pending))
		}
		if at+size < count {
			page.Next = fmt.Sprintf("%s-after-%d", account, at+size)
		}
		pages[cursor] = page
		cursor = page.Next
	}
	return pages
}

func TestMoreTransactionsGoPageByPageOverEveryAccount(t *testing.T) {
	captureLog(t)
	day := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	toss := &pagedClient{fakeClient: fakeClient{code: broker.Toss}, pages: map[string]map[string]broker.TxPage{
		"test-key-a": history("A", 120, 50, day, 2),
		/* short pages, and one empty page that still has a next one */
		"test-key-b": history("B", 31, 7, day.AddDate(0, 0, -3), 1),
	}}
	toss.pages["test-key-b"][""] = broker.TxPage{Next: "B-first"}
	toss.pages["test-key-b"]["B-first"] = history("B", 31, 7, day.AddDate(0, 0, -3), 1)[""]
	kis := &fakeClient{code: "KIS"}
	for i := range 9 {
		kis.txs = append(kis.txs, broker.Transaction{StockCode: fmt.Sprintf("K-%03d", i), TradeType: "SELL", Quantity: 1,
			TradeDate: day.AddDate(0, 0, -10*i).Format(time.DateOnly)})
	}
	keys := userKeys{"u1": {
		{ID: "ka", BrokerCode: broker.Toss, AppKey: "test-key-a", AppSecret: plainAppSecret},
		{ID: "kb", BrokerCode: broker.Toss, AppKey: "test-key-b", AppSecret: plainAppSecret},
		{ID: "kk", BrokerCode: "KIS", AppKey: "test-key-k", AppSecret: plainAppSecret},
	}}
	svc := NewService(keys, broker.NewClients(toss, kis))
	ctx := context.Background()

	var all []Transaction
	cursor, pages := "", 0
	for {
		list, err := svc.Transactions(ctx, "u1", TxFilter{}, cursor)
		if err != nil {
			t.Fatalf("page %d: %v", pages+1, err)
		}
		pages++
		if len(list.Transactions) > RecentTxs {
			t.Fatalf("page %d has %d lines", pages, len(list.Transactions))
		}
		all = append(all, list.Transactions...)
		if list.HasNext != (list.NextCursor != nil) {
			t.Fatalf("page %d: hasNext %v, cursor %v", pages, list.HasNext, list.NextCursor)
		}
		if !list.HasNext {
			break
		}
		cursor = *list.NextCursor
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			t.Fatalf("cursor is not base64url: %v", err)
		}
		for _, secret := range []string{"test-key-a", "test-key-b", "test-key-k", plainAppSecret} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("cursor holds %q: %s", secret, raw)
			}
		}
		if pages > 20 {
			t.Fatal("the list does not end")
		}
	}

	if len(all) != 120+31+9 {
		t.Fatalf("%d lines over %d pages, want %d", len(all), pages, 120+31+9)
	}
	seen := map[string]bool{}
	for i, x := range all {
		if seen[x.StockCode] {
			t.Fatalf("line %s came twice", x.StockCode)
		}
		seen[x.StockCode] = true
		if i > 0 && txBefore(x, all[i-1]) {
			t.Fatalf("line %d (%s %s settled=%v) comes before the one ahead of it (%s %s settled=%v)", i, x.StockCode, x.TradeDate,
				x.Settled, all[i-1].StockCode, all[i-1].TradeDate, all[i-1].Settled)
		}
	}
	/* the three lines not settled yet lead, whichever account they are from */
	for i, x := range all {
		if x.Settled != (i >= 3) {
			t.Fatalf("line %d %s settled=%v", i, x.StockCode, x.Settled)
		}
	}
	/* each broker page was read as the list reached it, the first ones once per request */
	if pages < 4 {
		t.Fatalf("160 lines came in %d pages", pages)
	}
}

func TestMoreTransactionsKeepTheFilterOfTheFirstPage(t *testing.T) {
	captureLog(t)
	day := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	toss := &pagedClient{fakeClient: fakeClient{code: broker.Toss}, pages: map[string]map[string]broker.TxPage{"test-key-a": history("A", 120, 50, day, 0)}}
	kis := &fakeClient{code: "KIS", txs: []broker.Transaction{
		{StockCode: "K-IN", TradeType: "BUY", TradeDate: "2026-12-10"}, {StockCode: "K-SELL", TradeType: "SELL", TradeDate: "2026-12-10"},
		{StockCode: "K-EARLY", TradeType: "BUY", TradeDate: "2026-10-31"}, {StockCode: "K-LATE", TradeType: "BUY", TradeDate: "2027-01-01"},
	}}
	svc := NewService(userKeys{"u1": {{ID: "ka", BrokerCode: broker.Toss, AppKey: "test-key-a"}, {ID: "kk", BrokerCode: "KIS", AppKey: "test-key-k"}}},
		broker.NewClients(toss, kis))
	ctx := context.Background()
	filter := TxFilter{Types: []string{broker.TxBuy, broker.TxDividend}, From: "2026-11-01", To: "2026-12-31"}

	first, err := svc.Transactions(ctx, "u1", filter, "")
	if err != nil || !first.HasNext {
		t.Fatalf("first = %v %v", first, err)
	}
	/* the later pages are asked with another filter: the cursor's own is used */
	second, err := svc.Transactions(ctx, "u1", TxFilter{Types: []string{broker.TxFee}, From: "2020-01-01"}, *first.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	for i, q := range toss.queries {
		if strings.Join(q.Types, ",") != "BUY,DIVIDEND" || q.From != "2026-11-01" || q.To != "2026-12-31" || q.Limit != RecentTxs {
			t.Fatalf("query %d = %+v", i, q)
		}
	}
	/* a broker without pages is filtered here: by type and by trade date */
	kisLines := 0
	for _, x := range append(first.Transactions, second.Transactions...) {
		if x.BrokerCode == "KIS" {
			kisLines++
			if x.StockCode != "K-IN" {
				t.Fatalf("KIS line %s passed the filter", x.StockCode)
			}
		}
	}
	if kisLines != 1 {
		t.Fatalf("%d KIS lines, want K-IN once", kisLines)
	}

	for name, bad := range map[string]TxFilter{
		"OTHER":      {Types: []string{broker.TxOther}},
		"unknown":    {Types: []string{"NOPE"}},
		"bad date":   {From: "2026-13-01"},
		"not a date": {To: "yesterday"},
		"from after": {From: "2026-12-02", To: "2026-12-01"},
	} {
		before := len(toss.asked)
		if _, err := svc.Transactions(ctx, "u1", bad, ""); err != ErrTxFilter || len(toss.asked) != before {
			t.Errorf("%s: %v, broker asked %d times", name, err, len(toss.asked)-before)
		}
	}
}

func TestTransactionCursorOnlyReadsTheAccountsOfItsUser(t *testing.T) {
	captureLog(t)
	day := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	toss := &pagedClient{fakeClient: fakeClient{code: broker.Toss}, pages: map[string]map[string]broker.TxPage{
		"test-key-a": history("A", 120, 50, day, 0), "test-key-b": history("B", 120, 50, day, 0)}}
	keys := userKeys{
		"owner": {{ID: "ka", BrokerCode: broker.Toss, AppKey: "test-key-a"}},
		"other": {{ID: "kb", BrokerCode: broker.Toss, AppKey: "test-key-b"}},
	}
	svc := NewService(keys, broker.NewClients(toss))
	ctx := context.Background()
	first, err := svc.Transactions(ctx, "owner", TxFilter{}, "")
	if err != nil || !first.HasNext {
		t.Fatalf("first = %v %v", first, err)
	}
	cursor := *first.NextCursor

	/* someone else sends the owner's cursor: nothing is read, of either account */
	asked := len(toss.asked)
	if list, err := svc.Transactions(ctx, "other", TxFilter{}, cursor); err != ErrTxCursor || len(list.Transactions) != 0 || len(toss.asked) != asked {
		t.Fatalf("other user's try: %v %v, broker asked %d times", list, err, len(toss.asked)-asked)
	}
	forged := func(c txCursor) string { return c.encode() }
	for name, bad := range map[string]string{
		"not base64":     "!!!",
		"not JSON":       base64.RawURLEncoding.EncodeToString([]byte("nope")),
		"no accounts":    forged(txCursor{}),
		"someone's key":  forged(txCursor{Spots: []txSpot{{Key: "kb"}}}),
		"a key twice":    forged(txCursor{Spots: []txSpot{{Key: "ka"}, {Key: "ka", Cursor: "A-after-50"}}}),
		"negative skip":  forged(txCursor{Spots: []txSpot{{Key: "ka", Skip: -1}}}),
		"bad filter":     forged(txCursor{Types: []string{broker.TxOther}, Spots: []txSpot{{Key: "ka"}}}),
		"too long":       strings.Repeat("A", cursorMax+1),
		"broker refuses": forged(txCursor{Spots: []txSpot{{Key: "ka", Cursor: "made-up"}}}),
	} {
		if list, err := svc.Transactions(ctx, "owner", TxFilter{}, bad); err != ErrTxCursor || len(list.Transactions) != 0 {
			t.Errorf("%s: %v %v, want ErrTxCursor", name, list, err)
		}
	}
	/* a skip past the page gives no line of that page again */
	list, err := svc.Transactions(ctx, "owner", TxFilter{}, forged(txCursor{Spots: []txSpot{{Key: "ka", Skip: 5000}}}))
	if err != nil || list.Transactions[0].StockCode != "A-050" {
		t.Fatalf("large skip: %v %v", list.Transactions, err)
	}
	/* the owner's key is deleted: the cursor is over */
	keys["owner"] = nil
	svc.KeysChanged("owner")
	if _, err := svc.Transactions(ctx, "owner", TxFilter{}, cursor); err != ErrTxCursor {
		t.Fatalf("after the key was deleted: %v", err)
	}
	/* no keys, no cursor: an empty list */
	if list, err := svc.Transactions(ctx, "owner", TxFilter{}, ""); err != nil || len(list.Transactions) != 0 || list.HasNext || list.NextCursor != nil {
		t.Fatalf("no keys: %+v %v", list, err)
	}
}

func TestMoreTransactionsSayWhyABrokerDidNotAnswer(t *testing.T) {
	captureLog(t)
	toss := &pagedClient{fakeClient: fakeClient{code: broker.Toss}}
	svc := NewService(userKeys{"u1": {{ID: "ka", BrokerCode: broker.Toss, AppKey: "test-key-a"}}}, broker.NewClients(toss))
	for _, tc := range []struct {
		kind   broker.FailKind
		status int
	}{{broker.FailLimited, 503}, {broker.FailUnavailable, 503}, {broker.FailAuth, 502}, {broker.FailResponse, 502}} {
		toss.pageErr = &broker.APIError{Broker: broker.Toss, Kind: tc.kind}
		_, err := svc.Transactions(context.Background(), "u1", TxFilter{}, "")
		var re *response.Error
		if !errors.As(err, &re) || re.Status != tc.status || re.Code != "INV023" || re.Detail != broker.UserMessage(toss.pageErr) {
			t.Errorf("%s: %+v", tc.kind, err)
		}
	}
}

func TestTransactionsHandlerReadsItsQuery(t *testing.T) {
	captureLog(t)
	day := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	toss := &pagedClient{fakeClient: fakeClient{code: broker.Toss}, pages: map[string]map[string]broker.TxPage{"test-key-a": history("A", 60, 50, day, 0)}}
	svc := NewService(userKeys{"u1": {{ID: "ka", BrokerCode: broker.Toss, AppKey: "test-key-a"}}}, broker.NewClients(toss))
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	NewTxHandler(svc).Routes(r)
	call := func(user, query string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/invest/transactions"+query, nil)
		if user != "" {
			req.Header.Set(authheader.HeaderUserID, user)
			req.Header.Set(authheader.HeaderUserRole, "USER")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: body %q", query, rec.Body.String())
		}
		return rec.Code, body
	}

	if code, _ := call("", ""); code != http.StatusUnauthorized {
		t.Fatalf("without a user: %d", code)
	}
	code, body := call("u1", "?types=buy,%20dividend,BUY&from=2026-11-01&to=2026-12-31")
	if code != http.StatusOK {
		t.Fatalf("first page: %d %v", code, body)
	}
	if q := toss.queries[0]; strings.Join(q.Types, ",") != "BUY,DIVIDEND" || q.From != "2026-11-01" || q.To != "2026-12-31" {
		t.Fatalf("query = %+v", q)
	}
	data, _ := body["data"].(map[string]any)
	if data == nil {
		data = body
	}
	lines, _ := data["transactions"].([]any)
	next, _ := data["nextCursor"].(string)
	if len(lines) != 50 || next == "" || data["hasNext"] != true {
		t.Fatalf("first page: %d lines, cursor %q, hasNext %v", len(lines), next, data["hasNext"])
	}
	code, body = call("u1", "?cursor="+next)
	if data, _ = body["data"].(map[string]any); data == nil {
		data = body
	}
	if lines, _ = data["transactions"].([]any); code != http.StatusOK || len(lines) != 10 || data["hasNext"] != false || data["nextCursor"] != nil {
		t.Fatalf("second page: %d, %d lines, %v", code, len(lines), data)
	}
	if code, _ := call("u1", "?types=OTHER"); code != http.StatusBadRequest {
		t.Fatalf("OTHER filter: %d", code)
	}
	if code, _ := call("u1", "?cursor=nope"); code != http.StatusBadRequest {
		t.Fatalf("bad cursor: %d", code)
	}
}

/* credKeys is a key service: one Toss key that can be taken away, found by id too */
type credKeys struct {
	keys  []broker.Key
	finds int
}

func (c *credKeys) Decrypted(context.Context, string) ([]broker.Key, []broker.Key, error) {
	return c.keys, nil, nil
}

func (c *credKeys) DecryptedKey(_ context.Context, userID, keyID string) (broker.Key, bool, error) {
	c.finds++
	for _, k := range c.keys {
		if k.ID == keyID && k.UserID == userID {
			return k, true, nil
		}
	}
	return broker.Key{}, false, nil
}

func TestKeptCollectionHoldsNoAppKeyOrSecret(t *testing.T) {
	captureLog(t)
	for _, finder := range []bool{true, false} {
		t.Run(fmt.Sprintf("finder=%v", finder), func(t *testing.T) {
			own := &credKeys{keys: []broker.Key{{ID: "k1", UserID: "u1", BrokerCode: broker.Toss, AppKey: plainAppKey, AppSecret: plainAppSecret}}}
			var keys Keys = own
			if !finder {
				keys = userKeys{"u1": own.keys}
			}
			toss := &fakeClient{code: broker.Toss, bal: broker.Balance{Positions: []broker.Position{{StockCode: "005930", Currency: s(broker.KRW)}}},
				txs: []broker.Transaction{line("005930", "2026-12-01", false)}}
			svc := NewService(keys, broker.NewClients(toss))
			ctx := context.Background()
			want := quote.Credential{AppKey: plainAppKey, AppSecret: plainAppSecret}

			for round := range 3 {
				_, target, err := svc.Shared(ctx, "u1", broker.Toss)
				if err != nil || target.Credential != want || len(target.Stocks) != 1 || !target.Complete {
					t.Fatalf("round %d: target %+v %v", round, target, err)
				}
			}
			kept := svc.shared.m["u1"]
			if kept == nil || !kept.finished() {
				t.Fatal("no collection kept")
			}
			dump := fmt.Sprintf("%+v", *kept)
			for _, secret := range []string{plainAppKey, plainAppSecret} {
				if strings.Contains(dump, secret) {
					t.Fatalf("the kept collection holds %q: %s", secret, dump)
				}
			}
			if kept.target.Credential != (quote.Credential{}) || kept.feedKey != "k1" {
				t.Fatalf("kept target %+v, feed key %q", kept.target, kept.feedKey)
			}
			if finder && own.finds != 3 {
				t.Fatalf("the key was read %d times for 3 rounds", own.finds)
			}

			/* the key is gone before the next collection: the same round no longer gives a credential */
			if finder {
				own.keys = nil
			} else {
				keys.(userKeys)["u1"] = nil
			}
			_, target, err := svc.Shared(ctx, "u1", broker.Toss)
			if err != nil || target.Credential != (quote.Credential{}) {
				t.Fatalf("after the key went: %+v %v", target, err)
			}
			/* the one-off snapshot still names the key it used */
			if finder {
				own.keys = []broker.Key{{ID: "k1", UserID: "u1", BrokerCode: broker.Toss, AppKey: plainAppKey, AppSecret: plainAppSecret}}
				if _, target, err := svc.Snapshot(ctx, "u1", broker.Toss); err != nil || target.Credential != want {
					t.Fatalf("snapshot: %+v %v", target, err)
				}
			}
		})
	}
}

func TestCollectionOfChangedKeysIsDroppedWhenItEnds(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		slow := &slowClient{fakeClient: fakeClient{code: broker.Toss}, takes: 3 * time.Second}
		svc := NewService(fakeKeys{key("k1", broker.Toss, "", false)}, broker.NewClients(slow))
		ctx := context.Background()
		done := make(chan error, 1)
		go func() {
			_, _, err := svc.Shared(ctx, "u1", broker.Toss)
			done <- err
		}()
		time.Sleep(time.Second)
		/* the key is deleted, or the user leaves, while the brokers are being asked */
		svc.KeysChanged("u1")
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		svc.shared.mu.Lock()
		left := len(svc.shared.m)
		svc.shared.mu.Unlock()
		if left != 0 {
			t.Fatalf("%d collections kept after the keys changed", left)
		}
		/* without a change the collection stays for the next round */
		if _, _, err := svc.Shared(ctx, "u1", broker.Toss); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if len(svc.shared.m) != 1 || slow.calls.Load() != 2 {
			t.Fatalf("kept %d, balance calls %d", len(svc.shared.m), slow.calls.Load())
		}
	})
}
