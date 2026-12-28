// Package dashboard adds up every broker account of a user into one dashboard, once or as an
// SSE stream.
//
// Java counterpart: com.zemnnni.invest.domain.dashboard.
package dashboard

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/market"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/quote"
)

// Response is DashboardResponse. Amounts are KRW unless the name says USD.
type Response struct {
	TotalEvaluation       jv.Decimal `json:"totalEvaluation"`
	TotalPurchase         jv.Decimal `json:"totalPurchase"`
	TotalProfit           jv.Decimal `json:"totalProfit"`
	TotalProfitRate       jv.Decimal `json:"totalProfitRate"`
	DomesticEvaluationKrw jv.Decimal `json:"domesticEvaluationKrw"`
	DomesticPurchaseKrw   jv.Decimal `json:"domesticPurchaseKrw"`
	DomesticProfitKrw     jv.Decimal `json:"domesticProfitKrw"`
	DomesticProfitRate    jv.Decimal `json:"domesticProfitRate"`
	// ForeignEvaluationUsd is what is known of the foreign stocks in dollars, nil when there are
	// some and nothing is known of them.
	ForeignEvaluationUsd *jv.Decimal `json:"foreignEvaluationUsd"`
	// The foreign amounts in KRW, and the rate, are nil when foreign stocks are left out of the sums
	// for want of an exchange rate (see ManualFxMissing), and zero when there are no foreign stocks.
	// The totals then go without the foreign part.
	ForeignEvaluationKrw *jv.Decimal   `json:"foreignEvaluationKrw"`
	ForeignPurchaseKrw   *jv.Decimal   `json:"foreignPurchaseKrw"`
	ForeignProfitKrw     *jv.Decimal   `json:"foreignProfitKrw"`
	ForeignProfitRate    *jv.Decimal   `json:"foreignProfitRate"`
	UsdKrwRate           *jv.Decimal   `json:"usdKrwRate"`
	Positions            []Position    `json:"positions"`
	Transactions         []Transaction `json:"transactions"`
	BrokerAssets         []BrokerAsset `json:"brokerAssets"`
	HasKeys              bool          `json:"hasKeys"`
	// HasManual says the user has hand-written holdings (brokerCode MANUAL) in this dashboard.
	HasManual bool `json:"hasManual"`
	// ManualFxMissing says a holding in another currency, hand-written or of a Toss account, is
	// left out of the KRW sums because no exchange rate was at hand. (The name is from when only
	// hand-written ones could be.)
	ManualFxMissing bool `json:"manualFxMissing"`
	// FailedBrokers lists the accounts left out of this dashboard and why.
	FailedBrokers []FailedBroker `json:"failedBrokers"`
	// Realtime is true on a stream round sent while the user's realtime quote connection is
	// up, so "event:quote" may follow. The one-off GET always says false.
	Realtime bool `json:"realtime"`
	// Stale is true when an account in this dashboard shows the last values its broker gave
	// because the broker's calls are being rate limited or not answered, when foreign stocks are
	// converted with an older exchange rate, or when the trades of an account could not be read;
	// new values follow on a later round.
	Stale bool `json:"stale"`
	// StaleAt is when the oldest of those last values came from the broker (UTC, to the second).
	// Nil when nothing is stale, or when the stale part has no last value (trades left empty).
	StaleAt *time.Time `json:"staleAt"`
	// MarketState says whether the Korean and US markets are open as this is sent. Nil only for a
	// service without a calendar (see WithMarket).
	MarketState *market.States `json:"marketState"`
}

// AllFailed reports that the user has keys but not one account made it into the dashboard.
// Hand-written holdings count as an account, so a user who has any never gets this. A key of a
// broker that is no longer called (UNSUPPORTED_BROKER) did not fail: it is listed in
// FailedBrokers but does not count here, so a user with nothing but such keys never gets this.
func (r Response) AllFailed() bool {
	if !r.HasKeys || len(r.BrokerAssets) > 0 {
		return false
	}
	for _, f := range r.FailedBrokers {
		if f.Reason != ReasonUnsupportedBroker {
			return true
		}
	}
	return false
}

// Reasons an account is left out of the dashboard.
const (
	ReasonDecryptFailed     = "DECRYPT_FAILED"
	ReasonAPIFailed         = "API_FAILED"
	ReasonUnsupportedBroker = "UNSUPPORTED_BROKER"
)

var reasonMessages = map[string]string{
	ReasonDecryptFailed:     "저장된 키를 읽을 수 없습니다. 증권사 키를 다시 등록해 주세요.",
	ReasonAPIFailed:         "증권사에서 계좌 정보를 받아오지 못했습니다. 잠시 후 다시 시도됩니다.",
	ReasonUnsupportedBroker: "이 증권사는 더 지원하지 않습니다. 키를 지우고 종목을 직접 입력해 주세요.",
}

// FailedBroker is one account left out of the dashboard. Reason is a code (DECRYPT_FAILED,
// API_FAILED, UNSUPPORTED_BROKER) and Message is the text the screen shows as is.
type FailedBroker struct {
	KeyID           string `json:"keyId"`
	AccountNickname string `json:"accountNickname"`
	BrokerCode      string `json:"brokerCode"`
	Reason          string `json:"reason"`
	Message         string `json:"message"`
}

func failed(key broker.Key, reason string) FailedBroker {
	return FailedBroker{KeyID: key.ID, AccountNickname: accountName(key), BrokerCode: key.BrokerCode,
		Reason: reason, Message: reasonMessages[reason]}
}

// apiFailed is an API_FAILED entry whose message says what went wrong when the broker client
// told (a rejected key, a missing account, the broker being down), or the general text.
func apiFailed(key broker.Key, err error) FailedBroker {
	f := failed(key, ReasonAPIFailed)
	if msg := broker.UserMessage(err); msg != "" {
		f.Message = msg
	}
	return f
}

// accountName is the nickname, or the broker code when the nickname is blank.
func accountName(key broker.Key) string {
	if jv.BlankOrNil(key.Nickname) {
		return key.BrokerCode
	}
	return *key.Nickname
}

// Position is PositionItem: amounts in the stock's currency, EvaluationAmountKrw and Weight in KRW.
// EvaluationAmountKrw is nil for a foreign stock without an exchange rate.
// Quantity is a JSON number that keeps a fraction of a share: 3 shares are 3, a quarter is 0.25.
type Position struct {
	KeyID               string      `json:"keyId"`
	AccountNickname     string      `json:"accountNickname"`
	StockCode           string      `json:"stockCode"`
	StockName           *string     `json:"stockName"`
	Market              *string     `json:"market"`
	Currency            string      `json:"currency"`
	Quantity            jv.Decimal  `json:"quantity"`
	AvgPrice            *jv.Decimal `json:"avgPrice"`
	CurrentPrice        *jv.Decimal `json:"currentPrice"`
	EvaluationAmount    *jv.Decimal `json:"evaluationAmount"`
	EvaluationAmountKrw *jv.Decimal `json:"evaluationAmountKrw"`
	ProfitAmount        *jv.Decimal `json:"profitAmount"`
	ProfitRate          *jv.Decimal `json:"profitRate"`
	Weight              jv.Decimal  `json:"weight"`
	BrokerCode          string      `json:"brokerCode"`
	// DividendPerShare is the yearly dividend of one share: what the user wrote on a hand-written
	// holding, else what the market data says (see WithDividends). Nil when neither is known.
	DividendPerShare *jv.Decimal `json:"dividendPerShare"`
	// AnnualDividend is DividendPerShare × Quantity in the stock's currency, and AnnualDividendKrw
	// the same in KRW at today's rate, nil when there is no rate. Both are before tax.
	AnnualDividend    *jv.Decimal `json:"annualDividend"`
	AnnualDividendKrw *jv.Decimal `json:"annualDividendKrw"`
	// PriceReadAt is just before the request that brought CurrentPrice went out (UTC, in
	// milliseconds), also when the price is shown again later. A quote whose ReceivedAt is the same
	// or later is the newer price. Nil when CurrentPrice is nil or the time is not known.
	PriceReadAt *int64 `json:"priceReadAt"`
}

// readAt is Position.PriceReadAt of a price asked at at.
func readAt(price *jv.Decimal, at time.Time) *int64 {
	if price == nil || at.IsZero() {
		return nil
	}
	ms := at.UnixMilli()
	return &ms
}

// Transaction is TransactionItem: one line of an account's history. The fields up to BrokerCode
// are the ones the first screens read; see txItem for how each is filled.
type Transaction struct {
	KeyID           string `json:"keyId"`
	AccountNickname string `json:"accountNickname"`
	// TradeDate is the day the broker processed the line, or expects to settle it (yyyy-MM-dd).
	TradeDate string `json:"tradeDate"`
	// StockCode is "" for a line without a stock (a deposit, an exchange).
	StockCode string  `json:"stockCode"`
	StockName *string `json:"stockName"`
	// TradeType is BUY or SELL for a trade and "" for every other type.
	TradeType string `json:"tradeType"`
	Currency  string `json:"currency"`
	// Quantity is QuantityExact, or 0 for a line without a quantity: 3 shares are 3, a quarter
	// is 0.25.
	Quantity   jv.Decimal  `json:"quantity"`
	Price      *jv.Decimal `json:"price"`
	Amount     *jv.Decimal `json:"amount"`
	BrokerCode string      `json:"brokerCode"`
	// Type is BUY, SELL, DIVIDEND, INTEREST, DEPOSIT, WITHDRAWAL, EXCHANGE, FEE, TRANSFER_IN,
	// TRANSFER_OUT or OTHER (the broker.Tx values).
	Type string `json:"type"`
	// Flow is IN when the money came into the account, OUT when it left, and "" when none moved.
	// A cancelled line already has it turned around.
	Flow          string      `json:"flow"`
	QuantityExact *jv.Decimal `json:"quantityExact"`
	Fee           *jv.Decimal `json:"fee"`
	Tax           *jv.Decimal `json:"tax"`
	// NetAmount is the amount after fee and tax as the broker settled it.
	NetAmount *jv.Decimal `json:"netAmount"`
	// SettlementDate is the day the line settled or is expected to (yyyy-MM-dd), null when the
	// broker does not say.
	SettlementDate *string `json:"settlementDate"`
	// Settled is false for a trade that has not settled yet.
	Settled bool `json:"settled"`
	// Cancelled is a line that undoes an earlier one of the same Type.
	Cancelled bool `json:"cancelled"`
	// TransactionTime is when the broker processed the line, as it wrote it, offset included;
	// null for a line not settled yet and for a broker that gives none.
	TransactionTime *string `json:"transactionTime"`
	// ExchangeRate is the KRW per USD the broker gave for the line, null when it gave none.
	ExchangeRate *jv.Decimal `json:"exchangeRate"`
}

// BrokerAsset is BrokerAssetItem: one account's evaluation and its share of the total.
type BrokerAsset struct {
	KeyID            string     `json:"keyId"`
	AccountNickname  string     `json:"accountNickname"`
	BrokerCode       string     `json:"brokerCode"`
	EvaluationAmount jv.Decimal `json:"evaluationAmount"`
	Weight           jv.Decimal `json:"weight"`
	// AccountFallback is true when the key stores an account its broker does not list (any
	// more) and the first account of the key is shown instead. The screen asks the user to
	// choose the account again. False for a key that stores no account, and for hand-written
	// holdings.
	AccountFallback bool `json:"accountFallback"`
}

// Keys gives the user's active Toss keys with plain secrets (BrokerKeyService.getDecryptedKeys),
// and apart from them the keys that are not used: one of a broker that is no longer called
// (broker.Registrable), which nobody tried to decrypt, and a Toss key that did not decrypt.
type Keys interface {
	Decrypted(ctx context.Context, userID string) (keys []broker.Key, skipped []broker.Key, err error)
}

// ClientFor finds the client of a broker code (BrokerClientFactory.get).
type ClientFor interface {
	Get(code *string) (broker.Client, error)
}

type Service struct {
	keys    Keys
	clients ClientFor
	// manual is the hand-written holdings; nil leaves them out.
	manual Manual
	// failLog keeps a failing account from writing a line every round.
	failLog logGate
	// late is the accounts whose broker just ran out of time (see fetch).
	late lateKeys
	// shared is the collection the streams of one user share (see Shared).
	shared rounds
	// names fills the stock names of transactions; nil leaves the code as the name.
	names StockNames
	// named remembers the names it found.
	named nameCache
	// dividends knows the yearly dividend per share of stocks; nil leaves it out.
	dividends Dividends
	// live is the calendar, prices and exchange rate from outside the accounts (see WithMarket).
	live marketData
	// txs limits and remembers the lists of Transactions.
	txs txGate
}

// logFailure writes the failure line of one account: once a minute while the account keeps
// failing the same way (the kind of a broker.APIError, OTHER for anything else), with the count
// of the lines held back since the last one as "repeated".
func (s *Service) logFailure(ctx context.Context, key broker.Key, err error) {
	kind := "OTHER"
	var api *broker.APIError
	if errors.As(err, &api) {
		kind = string(api.Kind)
	}
	log, repeated := s.failLog.fail(key.ID, kind)
	if !log {
		return
	}
	attrs := []any{"keyId", key.ID, "broker", key.BrokerCode, "kind", kind, "error", logsafe.Error(err)}
	if repeated > 0 {
		attrs = append(attrs, "repeated", repeated)
	}
	slog.ErrorContext(ctx, "[DashboardService] 데이터 수집 실패", attrs...)
}

func NewService(keys Keys, clients ClientFor) *Service { return &Service{keys: keys, clients: clients} }

// Build is buildDashboard. An account whose key does not decrypt or whose broker call fails is
// logged (see logFailure), left out, and listed in FailedBrokers; the others still count. A key
// of a broker that is no longer called is listed as UNSUPPORTED_BROKER without a call or a log.
// Hand-written holdings (see sumManual) join the positions, sums, weights and BrokerAssets, with
// or without keys. It waits for a slow broker as long as unattended allows: for the morning brief,
// where nobody is looking. A screen asks for Screen.
func (s *Service) Build(ctx context.Context, userID string) (Response, error) {
	res, _, err := s.build(ctx, userID, unattended)
	return res, err
}

// Screen is Build for someone who is waiting: it gives a slow broker the time of onScreen only.
func (s *Service) Screen(ctx context.Context, userID string) (Response, error) {
	res, _, err := s.build(ctx, userID, onScreen)
	return res, err
}

// Snapshot is Screen plus what the realtime quote hub follows for this user after the round:
// the first key of feedBroker that decrypts and the stocks held in any account. Prices do not
// depend on the broker holding the stock, so one connection covers every account.
func (s *Service) Snapshot(ctx context.Context, userID, feedBroker string) (Response, quote.Target, error) {
	res, keys, err := s.build(ctx, userID, onScreen)
	if err != nil {
		return Response{}, quote.Target{}, err
	}
	t, feedKey := targetOf(res, refsOf(keys), feedBroker)
	for _, k := range keys {
		if k.ID == feedKey {
			t.Credential = quote.Credential{AppKey: k.AppKey, AppSecret: k.AppSecret}
		}
	}
	return res, t, nil
}

// keyRef names a key of a collection. The app key and secret are left out on purpose: a
// collection is kept between rounds, and what is kept must not hold them.
type keyRef struct {
	id, broker string
}

func refsOf(keys []broker.Key) []keyRef {
	out := make([]keyRef, 0, len(keys))
	for _, k := range keys {
		out = append(out, keyRef{id: k.ID, broker: k.BrokerCode})
	}
	return out
}

// targetOf is what the realtime quote hub follows for a dashboard built from keys, without the
// credential, and the id of the key whose credential the hub connects with ("" for none).
func targetOf(res Response, keys []keyRef, feedBroker string) (quote.Target, string) {
	/* a hand-written group (ManualBroker) is a BrokerAsset without a key, so it is not counted */
	fromKeys := 0
	for _, a := range res.BrokerAssets {
		if a.BrokerCode != ManualBroker {
			fromKeys++
		}
	}
	t := quote.Target{Complete: fromKeys == len(keys)}
	feedKey := ""
	for _, k := range keys {
		if k.broker == feedBroker {
			feedKey = k.id
			break
		}
	}
	seen := map[quote.Stock]bool{}
	for _, p := range res.Positions {
		st, ok := stockOf(p)
		if ok && !seen[st] {
			seen[st] = true
			t.Stocks = append(t.Stocks, st)
		}
	}
	return t, feedKey
}

// stockOf says where a position's price comes from: a KRW position with a Korean code is
// domestic, a USD one is a US ticker. Anything else is left to the periodic round.
func stockOf(p Position) (quote.Stock, bool) {
	switch {
	case p.Currency == broker.KRW && domestic(p.StockCode):
		return quote.Stock{Market: quote.KR, Code: p.StockCode}, true
	case p.Currency == broker.USD && p.StockCode != "":
		return quote.Stock{Market: quote.US, Code: p.StockCode}, true
	}
	return quote.Stock{}, false
}

// domestic reports a Korean stock code: six digits or capital letters ("005930", "0001A0").
func domestic(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, c := range code {
		if (c < '0' || c > '9') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return true
}

func (s *Service) build(ctx context.Context, userID string, p patience) (Response, []broker.Key, error) {
	got, manual, keys, err := s.gather(ctx, userID, p)
	if err != nil {
		return Response{}, nil, err
	}
	res := merge(s.withRate(ctx, got, manual), manual)
	s.fillDividends(&res)
	res.MarketState = s.marketState()
	return res, keys, nil
}

// gather collects from the brokers and reads the hand-written holdings side by side, since each
// may wait seconds for its own upstream.
func (s *Service) gather(ctx context.Context, userID string, p patience) (collected, []ManualPosition, []broker.Key, error) {
	mctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var manual []ManualPosition
	var manualErr error
	var reading sync.WaitGroup
	reading.Go(func() { manual, manualErr = s.manualPositions(mctx, userID) })
	got, keys, err := s.collect(ctx, userID, p)
	if err != nil {
		cancel()
	}
	reading.Wait()
	if err == nil {
		err = manualErr
	}
	if err != nil {
		return collected{}, nil, nil, err
	}
	return got, manual, keys, nil
}

// collected is what the keys and brokers of one user gave in one collection, before the
// hand-written holdings join (see merge). Nothing in it is changed after collect returns. It is
// kept between rounds, so it names the keys (keyRef) and never holds an app key or secret.
type collected struct {
	keys    []keyRef
	hasKeys bool
	fails   []FailedBroker
	// stale and staleAt are Response.Stale and the oldest time behind Response.StaleAt.
	stale   bool
	staleAt time.Time
	// fxMissing: an account has foreign stocks that are not in its KRW sums.
	fxMissing bool
	// rateStaleAt is when rate came, when it is an older one (broker.Balance.RateStaleAt).
	rateStaleAt time.Time
	positions   []Position
	txs         []Transaction
	assets      []BrokerAsset

	totalEval, totalPurchase, totalProfit                           jv.Decimal
	domEval, domPurchase, forEvalUsd, forEvalKrw, forPurchase, rate jv.Decimal
}

// collect reads the user's keys and asks the broker of each for its balance and newest
// trades (a line a broker gives that is no buy or sell is left out). The accounts are asked at the
// same time, each with its own limit (see fetch), so a slow one holds back no other; the broker
// client keeps the gaps between the calls of one key. They are added up in the order of the keys.
// The keys come back beside the collection for the caller to use and drop.
func (s *Service) collect(ctx context.Context, userID string, p patience) (collected, []broker.Key, error) {
	keys, skipped, err := s.keys.Decrypted(ctx, userID)
	if err != nil {
		return collected{}, nil, err
	}
	fails := make([]FailedBroker, 0, len(skipped))
	for _, k := range skipped {
		reason := ReasonDecryptFailed
		if !broker.Registrable(k.BrokerCode) {
			reason = ReasonUnsupportedBroker
		}
		fails = append(fails, failed(k, reason))
	}
	var positions []Position
	var txs []Transaction
	var assets []BrokerAsset
	stale, staleAt := false, time.Time{}
	fxMissing, rateStaleAt := false, time.Time{}
	/* notNew marks the dashboard stale; at is when the values shown came, zero when unknown */
	notNew := func(at time.Time) {
		stale = true
		if !at.IsZero() && (staleAt.IsZero() || at.Before(staleAt)) {
			staleAt = at
		}
	}
	totalEval, totalPurchase, totalProfit := jv.Zero(), jv.Zero(), jv.Zero()
	domEval, domPurchase, forEvalUsd, forEvalKrw, forPurchase, rate := jv.Zero(), jv.Zero(), jv.Zero(), jv.Zero(), jv.Zero(), jv.Zero()

	began := time.Now()
	answers := make([]answer, len(keys))
	var asking sync.WaitGroup
	for i, key := range keys {
		asking.Go(func() { answers[i] = s.fetch(ctx, key, p) })
	}
	asking.Wait()
	/* after the accounts: the trading hours share a rate limit with the exchange rate they need */
	if key, ok := market.FirstToss(keys); ok && s.live.calendar != nil {
		s.live.calendar.Refresh(ctx, key)
	}
	for i, key := range keys {
		code := key.BrokerCode
		bal, list, err := answers[i].bal, answers[i].txs, answers[i].err
		/* the balance came but the trades are old or missing: the account stays, marked stale */
		var old *broker.TradesNotNew
		if errors.As(err, &old) {
			notNew(old.At)
			err = nil
		}
		if err != nil {
			s.logFailure(ctx, key, err)
			fails = append(fails, apiFailed(key, err))
			continue
		}
		totalEval = totalEval.Add(jv.OrZero(bal.TotalEvaluationAmount))
		totalPurchase = totalPurchase.Add(jv.OrZero(bal.TotalPurchaseAmount))
		totalProfit = totalProfit.Add(jv.OrZero(bal.TotalProfitAmount))
		domEval = domEval.Add(jv.OrZero(bal.DomesticEvaluationKrw))
		domPurchase = domPurchase.Add(jv.OrZero(bal.DomesticPurchaseKrw))
		forEvalUsd = forEvalUsd.Add(jv.OrZero(bal.ForeignEvaluationUsd))
		forEvalKrw = forEvalKrw.Add(jv.OrZero(bal.ForeignEvaluationKrw))
		forPurchase = forPurchase.Add(jv.OrZero(bal.ForeignPurchaseKrw))
		if bal.UsdKrwRate != nil && bal.UsdKrwRate.Sign() > 0 {
			rate, rateStaleAt = *bal.UsdKrwRate, bal.RateStaleAt
		}
		fxMissing = fxMissing || bal.FxMissing
		s.failLog.ok(key.ID)
		if bal.Stale {
			notNew(bal.StaleAt)
		}
		s.notePrices(userID, code, bal, began)
		name := accountName(key)
		assets = append(assets, BrokerAsset{KeyID: key.ID, AccountNickname: name, BrokerCode: code,
			EvaluationAmount: jv.OrZero(bal.TotalEvaluationAmount), AccountFallback: bal.AccountFallback})
		for _, p := range bal.Positions {
			evalKrw := p.EvaluationAmountKrw
			cur := broker.KRW
			if p.Currency != nil {
				cur = *p.Currency
			}
			/* a foreign stock without a rate stays nil: its dollars are not won */
			if evalKrw == nil && cur == broker.KRW {
				evalKrw = p.EvaluationAmount
			}
			positions = append(positions, Position{KeyID: key.ID, AccountNickname: name, StockCode: p.StockCode,
				StockName: p.StockName, Market: p.Market, Currency: cur, Quantity: p.Quantity, AvgPrice: p.AvgPrice,
				CurrentPrice: p.CurrentPrice, PriceReadAt: readAt(p.CurrentPrice, bal.ReadAt), EvaluationAmount: p.EvaluationAmount, EvaluationAmountKrw: evalKrw,
				ProfitAmount: p.ProfitAmount, ProfitRate: p.ProfitRate, Weight: jv.Zero(), BrokerCode: code})
		}
		for _, t := range list {
			if x := txItem(key, t); isTrade(x) {
				txs = append(txs, x)
			}
		}
		slog.InfoContext(ctx, "[DashboardService] 데이터 수집 완료", "keyId", key.ID, "broker", code, "positions", len(bal.Positions))
	}
	s.nameTxs(ctx, txs, heldNames(positions))
	return collected{keys: refsOf(keys), hasKeys: len(keys)+len(skipped) > 0, fails: fails, stale: stale, staleAt: staleAt,
		fxMissing: fxMissing, rateStaleAt: rateStaleAt, positions: positions, txs: txs, assets: assets,
		totalEval: totalEval, totalPurchase: totalPurchase, totalProfit: totalProfit,
		domEval: domEval, domPurchase: domPurchase, forEvalUsd: forEvalUsd, forEvalKrw: forEvalKrw, forPurchase: forPurchase, rate: rate}, keys, nil
}

// merge adds the hand-written holdings to a collection and works out the sums, weights and
// order of the dashboard. It leaves c as it is, so one collection can be merged again when only
// the hand-written holdings changed.
func merge(c collected, manual []ManualPosition) Response {
	if len(c.keys) == 0 && len(manual) == 0 {
		out := empty(c.hasKeys)
		out.FailedBrokers = c.fails
		return out
	}
	positions, txs, assets := slices.Clone(c.positions), slices.Clone(c.txs), slices.Clone(c.assets)
	totalEval, totalPurchase, totalProfit := c.totalEval, c.totalPurchase, c.totalProfit
	domEval, domPurchase, forEvalUsd, forEvalKrw, forPurchase, rate := c.domEval, c.domPurchase, c.forEvalUsd, c.forEvalKrw, c.forPurchase, c.rate
	byHand := sumManual(manual, rate)
	stale, since := c.stale, c.staleAt
	/* hand-written foreign holdings converted with an older rate are not new values either */
	if !c.rateStaleAt.IsZero() && !byHand.forEvalUsd.IsZero() {
		stale = true
		if since.IsZero() || c.rateStaleAt.Before(since) {
			since = c.rateStaleAt
		}
	}
	var staleAt *time.Time
	if stale && !since.IsZero() {
		at := since.UTC().Truncate(time.Second)
		staleAt = &at
	}
	totalEval, totalPurchase, totalProfit = totalEval.Add(byHand.eval), totalPurchase.Add(byHand.purchase), totalProfit.Add(byHand.profit)
	domEval, domPurchase = domEval.Add(byHand.domEval), domPurchase.Add(byHand.domPurchase)
	forEvalUsd, forEvalKrw, forPurchase = forEvalUsd.Add(byHand.forEvalUsd), forEvalKrw.Add(byHand.forEvalKrw), forPurchase.Add(byHand.forPurch)
	positions, assets = append(positions, byHand.positions...), append(assets, byHand.assets...)

	hundred := jv.FromInt(100)
	share := func(part jv.Decimal) jv.Decimal {
		if totalEval.IsZero() {
			return jv.Zero()
		}
		return part.Mul(hundred).MustDiv(totalEval, 2)
	}
	for i := range positions {
		positions[i].Weight = share(jv.OrZero(positions[i].EvaluationAmountKrw))
	}
	sort.SliceStable(positions, func(i, j int) bool {
		return jv.OrZero(positions[i].EvaluationAmountKrw).Cmp(jv.OrZero(positions[j].EvaluationAmountKrw)) > 0
	})
	for i := range assets {
		assets[i].Weight = share(assets[i].EvaluationAmount)
	}
	sort.SliceStable(txs, func(i, j int) bool { return txBefore(txs[i], txs[j]) })
	if len(txs) > RecentTxs {
		txs = txs[:RecentTxs]
	}
	rateOf := func(profit, base jv.Decimal) jv.Decimal {
		if base.IsZero() {
			return jv.Zero()
		}
		return profit.Mul(hundred).MustDiv(base, 2)
	}
	domProfit := domEval.Sub(domPurchase)
	fxMissing := byHand.fxMissing || c.fxMissing
	var evalUsd, evalKrw, purchaseKrw, profitKrw, profitRate, usdKrw *jv.Decimal
	if !fxMissing || !forEvalUsd.IsZero() {
		evalUsd = &forEvalUsd
	}
	if !fxMissing || rate.Sign() > 0 {
		usdKrw = &rate
	}
	if !fxMissing {
		forProfit := forEvalKrw.Sub(forPurchase)
		r := rateOf(forProfit, forPurchase)
		evalKrw, purchaseKrw, profitKrw, profitRate = &forEvalKrw, &forPurchase, &forProfit, &r
	}
	return Response{
		HasKeys: c.hasKeys, HasManual: len(manual) > 0, ManualFxMissing: fxMissing, Stale: stale, StaleAt: staleAt,
		TotalEvaluation: totalEval, TotalPurchase: totalPurchase, TotalProfit: totalProfit,
		TotalProfitRate: rateOf(totalProfit, totalPurchase), DomesticEvaluationKrw: domEval, DomesticPurchaseKrw: domPurchase,
		DomesticProfitKrw: domProfit, DomesticProfitRate: rateOf(domProfit, domPurchase), ForeignEvaluationUsd: evalUsd,
		ForeignEvaluationKrw: evalKrw, ForeignPurchaseKrw: purchaseKrw, ForeignProfitKrw: profitKrw,
		ForeignProfitRate: profitRate, UsdKrwRate: usdKrw,
		Positions: nonNil(positions), Transactions: nonNil(txs), BrokerAssets: nonNil(assets), FailedBrokers: c.fails,
	}
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func empty(hasKeys bool) Response {
	z := jv.Zero()
	return Response{HasKeys: hasKeys, TotalEvaluation: z, TotalPurchase: z, TotalProfit: z, TotalProfitRate: z,
		DomesticEvaluationKrw: z, DomesticPurchaseKrw: z, DomesticProfitKrw: z, DomesticProfitRate: z,
		ForeignEvaluationUsd: &z, ForeignEvaluationKrw: &z, ForeignPurchaseKrw: &z, ForeignProfitKrw: &z, ForeignProfitRate: &z,
		UsdKrwRate: &z, Positions: []Position{}, Transactions: []Transaction{}, BrokerAssets: []BrokerAsset{},
		FailedBrokers: []FailedBroker{}}
}
