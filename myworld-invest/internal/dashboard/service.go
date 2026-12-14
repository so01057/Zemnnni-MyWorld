// Package dashboard adds up every broker account of a user into one dashboard, once or as an
// SSE stream.
//
// Java counterpart: com.zemnnni.invest.domain.dashboard.
package dashboard

import (
	"context"
	"log/slog"
	"sort"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// Response is DashboardResponse. Amounts are KRW unless the name says USD.
type Response struct {
	TotalEvaluation       jv.Decimal    `json:"totalEvaluation"`
	TotalPurchase         jv.Decimal    `json:"totalPurchase"`
	TotalProfit           jv.Decimal    `json:"totalProfit"`
	TotalProfitRate       jv.Decimal    `json:"totalProfitRate"`
	DomesticEvaluationKrw jv.Decimal    `json:"domesticEvaluationKrw"`
	DomesticPurchaseKrw   jv.Decimal    `json:"domesticPurchaseKrw"`
	DomesticProfitKrw     jv.Decimal    `json:"domesticProfitKrw"`
	DomesticProfitRate    jv.Decimal    `json:"domesticProfitRate"`
	ForeignEvaluationUsd  jv.Decimal    `json:"foreignEvaluationUsd"`
	ForeignEvaluationKrw  jv.Decimal    `json:"foreignEvaluationKrw"`
	ForeignPurchaseKrw    jv.Decimal    `json:"foreignPurchaseKrw"`
	ForeignProfitKrw      jv.Decimal    `json:"foreignProfitKrw"`
	ForeignProfitRate     jv.Decimal    `json:"foreignProfitRate"`
	UsdKrwRate            jv.Decimal    `json:"usdKrwRate"`
	Positions             []Position    `json:"positions"`
	Transactions          []Transaction `json:"transactions"`
	BrokerAssets          []BrokerAsset `json:"brokerAssets"`
	HasKeys               bool          `json:"hasKeys"`
}

// Position is PositionItem: amounts in the stock's currency, EvaluationAmountKrw and Weight in KRW.
type Position struct {
	KeyID               string      `json:"keyId"`
	AccountNickname     string      `json:"accountNickname"`
	StockCode           string      `json:"stockCode"`
	StockName           *string     `json:"stockName"`
	Market              *string     `json:"market"`
	Currency            string      `json:"currency"`
	Quantity            int64       `json:"quantity"`
	AvgPrice            *jv.Decimal `json:"avgPrice"`
	CurrentPrice        *jv.Decimal `json:"currentPrice"`
	EvaluationAmount    *jv.Decimal `json:"evaluationAmount"`
	EvaluationAmountKrw *jv.Decimal `json:"evaluationAmountKrw"`
	ProfitAmount        *jv.Decimal `json:"profitAmount"`
	ProfitRate          *jv.Decimal `json:"profitRate"`
	Weight              jv.Decimal  `json:"weight"`
	BrokerCode          string      `json:"brokerCode"`
}

// Transaction is TransactionItem.
type Transaction struct {
	KeyID           string      `json:"keyId"`
	AccountNickname string      `json:"accountNickname"`
	TradeDate       string      `json:"tradeDate"`
	StockCode       string      `json:"stockCode"`
	StockName       *string     `json:"stockName"`
	TradeType       string      `json:"tradeType"`
	Currency        string      `json:"currency"`
	Quantity        int64       `json:"quantity"`
	Price           *jv.Decimal `json:"price"`
	Amount          *jv.Decimal `json:"amount"`
	BrokerCode      string      `json:"brokerCode"`
}

// BrokerAsset is BrokerAssetItem: one account's evaluation and its share of the total.
type BrokerAsset struct {
	KeyID            string     `json:"keyId"`
	AccountNickname  string     `json:"accountNickname"`
	BrokerCode       string     `json:"brokerCode"`
	EvaluationAmount jv.Decimal `json:"evaluationAmount"`
	Weight           jv.Decimal `json:"weight"`
}

// Keys gives the user's active keys with plain secrets (BrokerKeyService.getDecryptedKeys).
type Keys interface {
	Decrypted(ctx context.Context, userID string) ([]broker.Key, error)
}

// ClientFor finds the client of a broker code (BrokerClientFactory.get).
type ClientFor interface {
	Get(code *string) (broker.Client, error)
}

type Service struct {
	keys    Keys
	clients ClientFor
}

func NewService(keys Keys, clients ClientFor) *Service { return &Service{keys: keys, clients: clients} }

// Build is buildDashboard. A broker that fails is logged and left out; the others still count.
func (s *Service) Build(ctx context.Context, userID string) (Response, error) {
	keys, err := s.keys.Decrypted(ctx, userID)
	if err != nil {
		return Response{}, err
	}
	if len(keys) == 0 {
		return empty(false), nil
	}
	var positions []Position
	var txs []Transaction
	var assets []BrokerAsset
	totalEval, totalPurchase, totalProfit := jv.Zero(), jv.Zero(), jv.Zero()
	domEval, domPurchase, forEvalUsd, forEvalKrw, forPurchase, rate := jv.Zero(), jv.Zero(), jv.Zero(), jv.Zero(), jv.Zero(), jv.Zero()

	for _, key := range keys {
		code := key.BrokerCode
		client, err := s.clients.Get(&code)
		if err != nil {
			slog.ErrorContext(ctx, "[DashboardService] 데이터 수집 실패", "broker", code, "err", err)
			continue
		}
		bal, err := client.FetchBalance(ctx, key.AppKey, key.AppSecret, key.AccountNo)
		if err != nil {
			slog.ErrorContext(ctx, "[DashboardService] 데이터 수집 실패", "broker", code, "err", err)
			continue
		}
		list, err := client.FetchTransactions(ctx, key.AppKey, key.AppSecret, key.AccountNo)
		if err != nil {
			slog.ErrorContext(ctx, "[DashboardService] 데이터 수집 실패", "broker", code, "err", err)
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
			rate = *bal.UsdKrwRate
		}
		name := code
		if !jv.BlankOrNil(key.Nickname) {
			name = *key.Nickname
		}
		assets = append(assets, BrokerAsset{KeyID: key.ID, AccountNickname: name, BrokerCode: code,
			EvaluationAmount: jv.OrZero(bal.TotalEvaluationAmount)})
		for _, p := range bal.Positions {
			evalKrw := p.EvaluationAmountKrw
			if evalKrw == nil {
				evalKrw = p.EvaluationAmount
			}
			cur := broker.KRW
			if p.Currency != nil {
				cur = *p.Currency
			}
			positions = append(positions, Position{KeyID: key.ID, AccountNickname: name, StockCode: p.StockCode,
				StockName: p.StockName, Market: p.Market, Currency: cur, Quantity: p.Quantity, AvgPrice: p.AvgPrice,
				CurrentPrice: p.CurrentPrice, EvaluationAmount: p.EvaluationAmount, EvaluationAmountKrw: evalKrw,
				ProfitAmount: p.ProfitAmount, ProfitRate: p.ProfitRate, Weight: jv.Zero(), BrokerCode: code})
		}
		for _, t := range list {
			cur := broker.KRW
			if t.Currency != nil {
				cur = *t.Currency
			}
			txs = append(txs, Transaction{KeyID: key.ID, AccountNickname: name, TradeDate: t.TradeDate, StockCode: t.StockCode,
				StockName: t.StockName, TradeType: t.TradeType, Currency: cur, Quantity: t.Quantity, Price: t.Price,
				Amount: t.Amount, BrokerCode: code})
		}
		slog.InfoContext(ctx, "[DashboardService] 데이터 수집 완료", "account", name, "broker", code, "positions", len(bal.Positions))
	}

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
	sort.SliceStable(txs, func(i, j int) bool { return txs[i].TradeDate > txs[j].TradeDate })
	if len(txs) > 50 {
		txs = txs[:50]
	}
	rateOf := func(profit, base jv.Decimal) jv.Decimal {
		if base.IsZero() {
			return jv.Zero()
		}
		return profit.Mul(hundred).MustDiv(base, 2)
	}
	domProfit := domEval.Sub(domPurchase)
	forProfit := forEvalKrw.Sub(forPurchase)
	return Response{
		HasKeys: true, TotalEvaluation: totalEval, TotalPurchase: totalPurchase, TotalProfit: totalProfit,
		TotalProfitRate: rateOf(totalProfit, totalPurchase), DomesticEvaluationKrw: domEval, DomesticPurchaseKrw: domPurchase,
		DomesticProfitKrw: domProfit, DomesticProfitRate: rateOf(domProfit, domPurchase), ForeignEvaluationUsd: forEvalUsd,
		ForeignEvaluationKrw: forEvalKrw, ForeignPurchaseKrw: forPurchase, ForeignProfitKrw: forProfit,
		ForeignProfitRate: rateOf(forProfit, forPurchase), UsdKrwRate: rate,
		Positions: nonNil(positions), Transactions: nonNil(txs), BrokerAssets: nonNil(assets),
	}, nil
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
		ForeignEvaluationUsd: z, ForeignEvaluationKrw: z, ForeignPurchaseKrw: z, ForeignProfitKrw: z, ForeignProfitRate: z,
		UsdKrwRate: z, Positions: []Position{}, Transactions: []Transaction{}, BrokerAssets: []BrokerAsset{}}
}
