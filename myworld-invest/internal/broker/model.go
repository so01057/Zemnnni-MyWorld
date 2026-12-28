// Package broker is the users' broker API keys (stored encrypted) and the client that reads
// balances and trades from Toss with those keys.
//
// Java counterpart: com.zemnnni.invest.domain.broker and com.zemnnni.invest.global.integration.
package broker

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// Toss is the broker code of Toss, the only broker with a client. Stored keys may carry the code
// of another broker, from when more were taken.
const Toss = "TOSS"

// Registrable reports a broker whose keys are still registered and called: Toss only (decided
// 2026-12-25). A stored key of another broker is neither decrypted nor sent anywhere; the
// dashboard lists it as unsupported.
func Registrable(code string) bool { return strings.ToUpper(code) == Toss }

// Currencies and countries the clients put on positions.
const (
	KRW = "KRW"
	USD = "USD"
)

// Balance is BrokerBalance. A nil amount is a Java null; the dashboard reads it as zero.
type Balance struct {
	TotalEvaluationAmount *jv.Decimal
	TotalPurchaseAmount   *jv.Decimal
	TotalProfitAmount     *jv.Decimal
	TotalProfitRate       *jv.Decimal
	DomesticEvaluationKrw *jv.Decimal
	DomesticPurchaseKrw   *jv.Decimal
	ForeignEvaluationUsd  *jv.Decimal
	ForeignEvaluationKrw  *jv.Decimal
	ForeignPurchaseKrw    *jv.Decimal
	UsdKrwRate            *jv.Decimal
	Positions             []Position
	// ReadAt is just before the request that got this balance went out (the last one, when it was
	// sent again), so no price in it is older than that. A last balance shown again keeps its own.
	// Zero when the client does not say.
	ReadAt time.Time
	// Stale says this is the last balance the broker gave, not a new one: its calls are being
	// rate limited or not answered right now (Toss only). StaleAt is when the broker gave it.
	// A new balance whose foreign stocks were converted with an older rate is stale too, since
	// that rate came.
	Stale   bool
	StaleAt time.Time
	// FxMissing says the account has foreign stocks that are left out of the KRW sums because
	// there was no exchange rate (Toss only).
	FxMissing bool
	// RateStaleAt is when UsdKrwRate came, when it is an older one standing in for a new one. It
	// is set for an account without foreign stocks too, whose own sums are not stale.
	RateStaleAt time.Time
	// AccountFallback says the key stores an account the broker does not list (any more), so this
	// is the balance of the first account instead (Toss only). A key that stores none is not one.
	AccountFallback bool
}

// Position is BrokerPosition. Amounts are in the stock's own currency; EvaluationAmountKrw is
// nil when the broker did not convert. Quantity keeps a fraction of a share (0.25) and has
// no zeros at the end of its fraction, so a whole number of shares prints as it always did (3).
type Position struct {
	StockCode           string
	StockName           *string
	Market              *string
	Currency            *string
	Quantity            jv.Decimal
	AvgPrice            *jv.Decimal
	CurrentPrice        *jv.Decimal
	EvaluationAmount    *jv.Decimal
	EvaluationAmountKrw *jv.Decimal
	ProfitAmount        *jv.Decimal
	ProfitRate          *jv.Decimal
}

// Transaction is BrokerTransaction: one line of an account's history. TradeDate is a calendar
// date (yyyy-MM-dd). A client that only knows trades (TradeType BUY or SELL) leaves the
// fields from Type on zero; Toss fills them.
type Transaction struct {
	TradeDate string
	StockCode string
	StockName *string
	// TradeType is BUY or SELL for a trade and "" for anything else.
	TradeType string
	Currency  *string
	// Quantity is the whole part of QuantityExact.
	Quantity int64
	Price    *jv.Decimal
	Amount   *jv.Decimal
	Fee      *jv.Decimal
	// Type is one of the Tx values, "" when the client only knows trades.
	Type string
	// Flow says which way the money went: FlowIn, FlowOut, or "" when no money moved (a stock
	// transfer) or the type is unknown.
	Flow string
	// QuantityExact keeps a fraction of a share, without zeros at the end of the fraction; nil
	// when the line has no quantity.
	QuantityExact *jv.Decimal
	Tax           *jv.Decimal
	// NetAmount is the amount after fee and tax, as the broker settled it.
	NetAmount *jv.Decimal
	// SettlementDate is the day the line settled, or is expected to while Pending (yyyy-MM-dd).
	SettlementDate string
	// TransactionTime is when the broker processed the line, as it wrote the time, with its
	// offset ("2026-01-02T06:30:00+09:00"); "" when it gave none (a line not settled yet).
	TransactionTime string
	// ExchangeRate is the KRW per USD of the line as the broker wrote it, nil when it gave none.
	ExchangeRate *jv.Decimal
	// ISIN is the stock's ISIN at the time of the line, "" when there is none.
	ISIN string
	// Pending is a trade that has not settled yet.
	Pending bool
	// Cancelled is a line that undoes an earlier one: Type is the type of that earlier line and
	// Flow is already turned around.
	Cancelled bool
}

// Transaction types, the values of Transaction.Type.
const (
	TxBuy         = "BUY"
	TxSell        = "SELL"
	TxDividend    = "DIVIDEND"
	TxInterest    = "INTEREST"
	TxDeposit     = "DEPOSIT"
	TxWithdrawal  = "WITHDRAWAL"
	TxExchange    = "EXCHANGE"
	TxFee         = "FEE"
	TxTransferIn  = "TRANSFER_IN"
	TxTransferOut = "TRANSFER_OUT"
	TxOther       = "OTHER"
)

// Money directions, the values of Transaction.Flow.
const (
	FlowIn  = "IN"
	FlowOut = "OUT"
)

// TxQuery asks for one page of an account's transactions. Types are Tx values (none: every
// type), From and To are settlement dates (yyyy-MM-dd, "" for no bound), Cursor is TxPage.Next
// of the page before ("" for the first page), and Limit is the page size (0: TxPageSize).
type TxQuery struct {
	Types    []string
	From, To string
	Cursor   string
	Limit    int
}

// TxPageSize is the page size of a TxQuery without a Limit.
const TxPageSize = 50

// TxPage is one page of transactions. Next is the cursor of the following page, "" at the end.
type TxPage struct {
	Items []Transaction
	Next  string
	// Stopped says the broker gave the cursor of this very page as the next one. Reading on would
	// never end, so Next is "" though there may be more.
	Stopped bool
}

// TxPager is a client that reads transactions page by page (Toss). A page that failed is an
// *APIError.
type TxPager interface {
	FetchTransactionPage(ctx context.Context, appKey, appSecret string, accountNo *string, q TxQuery) (TxPage, error)
}

// Client is BrokerClient. FetchBalance fails with an *APIError when the key is rejected, the
// account is missing, or the broker is down or answers something unreadable, so a failure is
// never shown as a zero account; the dashboard lists that account in failedBrokers.
// FetchTransactions gives the newest trades (the dashboard drops a line that is no buy or sell); a failure
// logs and gives none (the Toss client with a *TradesNotNew, so that the dashboard is marked
// stale).
type Client interface {
	Code() string
	FetchBalance(ctx context.Context, appKey, appSecret string, accountNo *string) (Balance, error)
	FetchTransactions(ctx context.Context, appKey, appSecret string, accountNo *string) ([]Transaction, error)
}

// Clients is BrokerClientFactory.
type Clients struct {
	byCode map[string]Client
}

// errNullBroker is the NullPointerException Java threw on a null broker code (a 500).
var errNullBroker = errors.New("[broker] broker code is null")

// NewClients registers the clients.
func NewClients(clients ...Client) *Clients {
	c := &Clients{byCode: map[string]Client{}}
	for _, x := range clients {
		c.byCode[x.Code()] = x
	}
	return c
}

// Get returns the client for a code, case-insensitively. Unknown codes are INV003 with the
// code as sent.
func (c *Clients) Get(code *string) (Client, error) {
	if code == nil {
		return nil, errNullBroker
	}
	x, ok := c.byCode[strings.ToUpper(*code)]
	if !ok {
		return nil, httpx.ErrUnsupportedBroker(*code)
	}
	return x, nil
}

// forgetter is a client that caches per pair of app key and secret.
type forgetter interface {
	Forget(appKey, appSecret string)
}

// Forget drops what the broker's client cached for this pair of app key and secret.
func (c *Clients) Forget(code, appKey, appSecret string) {
	if x, ok := c.byCode[strings.ToUpper(code)].(forgetter); ok {
		x.Forget(appKey, appSecret)
	}
}

// emptyBalance is the balance of an answer without a result: every amount ZERO.
func emptyBalance() Balance {
	z := func() *jv.Decimal { return jv.Zero().Ptr() }
	return Balance{TotalEvaluationAmount: z(), TotalPurchaseAmount: z(), TotalProfitAmount: z(), TotalProfitRate: z(),
		DomesticEvaluationKrw: z(), DomesticPurchaseKrw: z(), ForeignEvaluationUsd: z(), ForeignEvaluationKrw: z(),
		ForeignPurchaseKrw: z(), UsdKrwRate: z(), Positions: []Position{}}
}

func str(s string) *string { return &s }

func dec(d jv.Decimal) *jv.Decimal { return &d }
