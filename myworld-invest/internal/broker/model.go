// Package broker is the users' broker API keys (stored encrypted) and the clients that read
// balances and trades from Toss, KIS and Kiwoom with those keys.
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

// Broker codes (BrokerCode). EBEST exists as a code but has no client, so it is unsupported.
const (
	Toss   = "TOSS"
	KIS    = "KIS"
	Kiwoom = "KIWOOM"
)

// Registrable reports a broker whose keys are still registered and called: Toss only (decided
// 2026-12-25). The KIS and Kiwoom clients stay in the code, but a key of theirs is neither
// decrypted nor sent anywhere; the dashboard lists it as unsupported.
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
	// Stale says this is the last balance the broker gave, not a new one: its calls are being
	// rate limited right now (Toss only). StaleAt is when the broker gave it.
	Stale   bool
	StaleAt time.Time
}

// Position is BrokerPosition. Amounts are in the stock's own currency; EvaluationAmountKrw is
// nil when the broker did not convert (KIS).
type Position struct {
	StockCode           string
	StockName           *string
	Market              *string
	Currency            *string
	Quantity            int64
	AvgPrice            *jv.Decimal
	CurrentPrice        *jv.Decimal
	EvaluationAmount    *jv.Decimal
	EvaluationAmountKrw *jv.Decimal
	ProfitAmount        *jv.Decimal
	ProfitRate          *jv.Decimal
}

// Transaction is BrokerTransaction. TradeDate is a calendar date (yyyy-MM-dd).
type Transaction struct {
	TradeDate string
	StockCode string
	StockName *string
	TradeType string
	Currency  *string
	Quantity  int64
	Price     *jv.Decimal
	Amount    *jv.Decimal
	Fee       *jv.Decimal
}

// OrderResult is BrokerOrderResult. OrderID is nil when the broker call failed before an ID.
type OrderResult struct {
	OrderID *string
	Status  string
	Message string
}

// Client is BrokerClient. FetchBalance fails with an *APIError when the key is rejected, the
// account is missing, or the broker is down or answers something unreadable, so a failure is
// never shown as a zero account; the dashboard lists that account in failedBrokers.
// FetchTransactions logs and gives no trades (the Toss client with a *TradesNotNew, so that the
// dashboard is marked stale), and PlaceOrder gives a FAILED order.
type Client interface {
	Code() string
	FetchBalance(ctx context.Context, appKey, appSecret string, accountNo *string) (Balance, error)
	FetchTransactions(ctx context.Context, appKey, appSecret string, accountNo *string) ([]Transaction, error)
	PlaceOrder(ctx context.Context, appKey, appSecret string, accountNo, stockCode, orderType, priceType *string,
		quantity int64, price *jv.Decimal) (OrderResult, error)
}

// Clients is BrokerClientFactory.
type Clients struct {
	byCode map[string]Client
	order  []string
}

// errNullBroker is the NullPointerException Java threw on a null broker code (a 500).
var errNullBroker = errors.New("[broker] broker code is null")

// NewClients registers the clients. supported lists them in the order Java's HashMap gave
// (KIS, TOSS, KIWOOM). The key API no longer lists them: it offers Toss only (see Registrable).
func NewClients(clients ...Client) *Clients {
	c := &Clients{byCode: map[string]Client{}}
	for _, x := range clients {
		c.byCode[x.Code()] = x
	}
	for _, code := range []string{KIS, Toss, Kiwoom} {
		if _, ok := c.byCode[code]; ok {
			c.order = append(c.order, code)
		}
	}
	for _, x := range clients {
		if !contains(c.order, x.Code()) {
			c.order = append(c.order, x.Code())
		}
	}
	return c
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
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

// Supported lists the broker codes with a client, which is not what a key can be registered for.
func (c *Clients) Supported() []string { return append([]string{}, c.order...) }

// emptyBalance is the zero balance Toss and Kiwoom return on failure: every amount ZERO.
func emptyBalance() Balance {
	z := func() *jv.Decimal { return jv.Zero().Ptr() }
	return Balance{TotalEvaluationAmount: z(), TotalPurchaseAmount: z(), TotalProfitAmount: z(), TotalProfitRate: z(),
		DomesticEvaluationKrw: z(), DomesticPurchaseKrw: z(), ForeignEvaluationUsd: z(), ForeignEvaluationKrw: z(),
		ForeignPurchaseKrw: z(), UsdKrwRate: z(), Positions: []Position{}}
}

func str(s string) *string { return &s }

func dec(d jv.Decimal) *jv.Decimal { return &d }

// today is LocalDate.now() on the UTC JVM.
func today() time.Time { return time.Now().UTC() }
