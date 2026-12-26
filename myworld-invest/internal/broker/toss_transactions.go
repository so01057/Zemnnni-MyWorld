package broker

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// tossTradesFor is how long FetchTransactions reuses the newest transactions of an account. The
// dashboard collects every few seconds, and the history does not change that fast.
const tossTradesFor = 60 * time.Second

// tossPageMax is the largest page Toss gives (GET /api/v1/transactions, limit).
const tossPageMax = 100

// errTxType is a transaction type that Toss cannot filter by.
var errTxType = errors.New("거래 유형 필터를 쓸 수 없음")

// tossTx is what a Toss transactionType means here.
type tossTx struct {
	typ, flow string
}

// tossTxTypes maps the transactionType values of GET /api/v1/transactions (OpenAPI 1.2.32) to
// Transaction.Type and the way the money goes in a line that is not a cancellation. Toss asks
// clients to accept values it adds later: those are TxOther.
var tossTxTypes = map[string]tossTx{
	"BUY":                     {TxBuy, FlowOut},
	"SELL":                    {TxSell, FlowIn},
	"SECURITIES_TRANSFER_IN":  {TxTransferIn, ""},
	"SECURITIES_TRANSFER_OUT": {TxTransferOut, ""},
	"DEPOSIT":                 {TxDeposit, FlowIn},
	"WITHDRAWAL":              {TxWithdrawal, FlowOut},
	"EXCHANGE_IN":             {TxExchange, FlowIn},
	"EXCHANGE_OUT":            {TxExchange, FlowOut},
	"DIVIDEND":                {TxDividend, FlowIn},
	"INTEREST":                {TxInterest, FlowIn},
	"FEE":                     {TxFee, FlowOut},
}

// tossTxOrder is the order tossFilter writes the Toss values in.
var tossTxOrder = []string{"BUY", "SELL", "SECURITIES_TRANSFER_IN", "SECURITIES_TRANSFER_OUT", "DEPOSIT", "WITHDRAWAL",
	"EXCHANGE_IN", "EXCHANGE_OUT", "DIVIDEND", "INTEREST", "FEE"}

// TxFilterable reports a Tx value a TxQuery may filter by. TxOther is not one: it stands for
// the values Toss has no name for yet, and Toss filters by its own names only.
func TxFilterable(typ string) bool {
	for _, t := range tossTxTypes {
		if t.typ == typ {
			return true
		}
	}
	return false
}

// tossFilter is the transactionTypes value of a query for these Tx values: every Toss value
// that means one of them (TxExchange is both EXCHANGE_IN and EXCHANGE_OUT), comma separated.
func tossFilter(types []string) (string, error) {
	want := map[string]bool{}
	for _, t := range types {
		if !TxFilterable(t) {
			return "", errTxType
		}
		want[t] = true
	}
	var out []string
	for _, name := range tossTxOrder {
		if want[tossTxTypes[name].typ] {
			out = append(out, name)
		}
	}
	return strings.Join(out, ","), nil
}

// FetchTransactions gives the newest trades of the account (one page of TxPageSize buys and
// sells, the lines not settled yet first), read from Toss at most once in tossTradesFor per
// account. Everything else in the history is for FetchTransactionPage to give. It
// stays lenient: a failure logs and gives none, so the balance that came back still shows on
// the dashboard. While the calls of this key are rate limited, not answered before ctx ends, or
// answered 5xx (standsIn), the last ones (at most tossLastFor old) come back. Either way the error is a *TradesNotNew, so the dashboard can say
// that what it shows is not new. The slice is shared with later calls and must not be changed.
func (c *TossClient) FetchTransactions(ctx context.Context, appKey, appSecret string, accountNo *string) ([]Transaction, error) {
	k := lastOf(pairOf(appKey, appSecret), accountNo)
	last, at, ok := c.trades.get(k)
	if ok && time.Since(at) < tossTradesFor {
		return last, nil
	}
	page, err := c.FetchTransactionPage(ctx, appKey, appSecret, accountNo, TxQuery{Types: []string{TxBuy, TxSell}})
	if err != nil {
		if ok && standsIn(err) {
			return last, &TradesNotNew{At: at}
		}
		if disowned(err) {
			c.trades.forget(k.id)
		}
		return []Transaction{}, &TradesNotNew{}
	}
	c.trades.put(k, page.Items)
	return page.Items, nil
}

// FetchTransactionPage is GET TRANSACTIONS (/api/v1/transactions): one page of the account's
// history, trades and dividends, interest, deposits, withdrawals, exchanges, fees and stock
// transfers alike. Toss gives the lines not settled yet first and then the settled ones, each
// newest first, and filters From and To by settlement date. Nothing is cached here. A page whose
// next cursor is the one it was asked with ends the list (TxPage.Stopped).
func (c *TossClient) FetchTransactionPage(ctx context.Context, appKey, appSecret string, accountNo *string, q TxQuery) (TxPage, error) {
	id := pairOf(appKey, appSecret)
	return tossWithToken(ctx, c, stepTransactions, appKey, appSecret, func(token string) (TxPage, error) {
		return c.transactionPage(ctx, id, token, accountNo, q)
	})
}

func (c *TossClient) transactionPage(ctx context.Context, id pairID, token string, accountNo *string, q TxQuery) (TxPage, error) {
	seq, _, err := c.accountSeq(ctx, id, token, accountNo)
	if err != nil {
		return TxPage{}, err
	}
	page, err := func() (TxPage, error) {
		path, err := c.path("TRANSACTIONS")
		if err != nil {
			return TxPage{}, err
		}
		limit := q.Limit
		if limit <= 0 {
			limit = TxPageSize
		}
		params := []string{"limit", strconv.Itoa(min(limit, tossPageMax))}
		types, err := tossFilter(q.Types)
		if err != nil {
			return TxPage{}, err
		}
		for _, p := range [][2]string{{"transactionTypes", types}, {"from", q.From}, {"to", q.To}, {"cursor", q.Cursor}} {
			if p[1] != "" {
				params = append(params, p[0], p[1])
			}
		}
		resp, err := c.call(ctx, id, groupTransaction, get, c.base+jv.PathTemplate(path)+"?"+jv.Query(params...), nil,
			headers(tossJSON, bearer(token), []string{"X-Tossinvest-Account", seq})...)
		if err != nil {
			return TxPage{}, err
		}
		return ParseTossTransactionPage(resp)
	}()
	if err != nil {
		return TxPage{}, c.fail(ctx, stepTransactions, err)
	}
	if page.Next != "" && page.Next == q.Cursor {
		slog.WarnContext(ctx, "[TossInvestClient] 같은 cursor가 되돌아와 거래내역 읽기를 멈춤")
		page.Next, page.Stopped = "", true
	}
	return page, nil
}

// ParseTossTransactionPage reads a transactions answer. Exported for the parsing tests. Toss
// gives no stock name (StockName stays nil for the caller to fill) and no order or fill time:
// TradeDate is the day Toss processed the line (transactionTime, KST), or for a line not settled
// yet the day it is expected to settle. An answer without result.transactions is errShape, so a
// broken answer never reads as an empty history.
func ParseTossTransactionPage(raw map[string]any) (TxPage, error) {
	result, err := object(raw["result"])
	if err != nil || result == nil {
		return TxPage{}, errShape
	}
	list, err := array(result["transactions"])
	if err != nil || list == nil {
		return TxPage{}, errShape
	}
	page := TxPage{Items: make([]Transaction, 0, len(list))}
	for _, x := range list {
		o, err := entry(x)
		if err != nil {
			return TxPage{}, err
		}
		page.Items = append(page.Items, tossTransaction(o))
	}
	/* hasNext says whether there is more; a page may come with fewer lines than the limit */
	if more, _ := result["hasNext"].(bool); more {
		if next, ok := result["nextCursor"].(string); ok {
			page.Next = next
		}
	}
	return page, nil
}

func tossTransaction(o map[string]any) Transaction {
	kind, known := tossTxTypes[jv.Text(o["transactionType"])]
	if !known {
		kind = tossTx{typ: TxOther}
	}
	cancelled, _ := o["isCancellation"].(bool)
	if cancelled {
		/* a cancelled deposit keeps the type DEPOSIT, but the money leaves the account */
		switch kind.flow {
		case FlowIn:
			kind.flow = FlowOut
		case FlowOut:
			kind.flow = FlowIn
		}
	}
	cur := jv.Text(o["currency"])
	if cur == "" {
		cur = KRW
	}
	/* a bond has no symbol: its ISIN is the only name it has */
	code := jv.Text(o["symbol"])
	if code == "" {
		code = jv.Text(o["isinCode"])
	}
	settled, has := o["settled"].(bool)
	t := Transaction{
		StockCode: code, Currency: str(cur), Type: kind.typ, Flow: kind.flow, Cancelled: cancelled,
		QuantityExact: optDec(o["quantity"]), Price: optDec(o["filledPrice"]), Amount: optDec(o["amount"]),
		Fee: optDec(o["commission"]), Tax: optDec(o["tax"]), NetAmount: optDec(o["netAmount"]),
		SettlementDate: jv.Text(o["settlementDate"]), Pending: has && !settled,
		TransactionTime: tossTime(jv.Text(o["transactionTime"])), ExchangeRate: optDec(o["exchangeRate"]), ISIN: jv.Text(o["isinCode"]),
	}
	if kind.typ == TxBuy || kind.typ == TxSell {
		t.TradeType = kind.typ
	}
	if t.QuantityExact != nil {
		*t.QuantityExact = t.QuantityExact.Trimmed()
		t.Quantity = t.QuantityExact.Int64()
	}
	t.TradeDate = t.SettlementDate
	if at, ok := ParseTossInstant(jv.Text(o["transactionTime"])); ok {
		t.TradeDate = at.In(seoul).Format(time.DateOnly)
	}
	return t
}

// hasOffset is a time that says its offset: "...Z" or "...+09:00".
var hasOffset = regexp.MustCompile(`T.*(Z|[+-]\d{2}:?\d{2})$`)

// tossTime is a transactionTime as Toss wrote it. The OpenAPI document gives it in KST (+09:00),
// so a time that came without an offset gets that one.
func tossTime(s string) string {
	if s == "" || hasOffset.MatchString(s) {
		return s
	}
	return s + "+09:00"
}

// optDec is a decimal Toss sends as a string, nil when it is null, blank or not a number.
func optDec(v any) *jv.Decimal {
	s := jv.Text(v)
	if s == "" {
		return nil
	}
	d, err := jv.Parse(s)
	if err != nil {
		return nil
	}
	return &d
}
