package dashboard

import (
	"context"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// ManualBroker is the broker code of positions the user wrote down by hand.
const ManualBroker = "MANUAL"

// ManualKeyID is the keyId of every hand-written position under one label. It stands where a
// broker key id stands for an account, so the same label always gives the same value.
func ManualKeyID(label string) string { return ManualBroker + ":" + label }

// ManualPosition is one hand-written holding with the price a quote gave. CurrentPrice is nil
// when no quote came. Currency is the stock's own (KRW, USD, ...); AvgPrice is in it. Quantity
// may be a fraction of a share.
type ManualPosition struct {
	AccountLabel string
	StockCode    string
	StockName    *string
	Market       *string
	Currency     string
	Quantity     jv.Decimal
	AvgPrice     jv.Decimal
	CurrentPrice *jv.Decimal
	// PriceReadAt is when the request that brought CurrentPrice started, zero when not known.
	PriceReadAt time.Time
	// DividendPerShare is the yearly dividend of one share the user wrote, nil when none.
	DividendPerShare *jv.Decimal
}

// Manual gives the user's hand-written holdings, priced, grouped by label.
type Manual interface {
	Positions(ctx context.Context, userID string) ([]ManualPosition, error)
}

// WithManual adds hand-written holdings to every dashboard this service builds.
func (s *Service) WithManual(m Manual) *Service {
	s.manual = m
	return s
}

func (s *Service) manualPositions(ctx context.Context, userID string) ([]ManualPosition, error) {
	if s.manual == nil {
		return nil, nil
	}
	return s.manual.Positions(ctx, userID)
}

// manualSums is what the hand-written holdings add to a dashboard. Amounts are KRW but
// forEvalUsd.
type manualSums struct {
	eval, purchase, profit           jv.Decimal
	domEval, domPurchase             jv.Decimal
	forEvalUsd, forEvalKrw, forPurch jv.Decimal
	positions                        []Position
	assets                           []BrokerAsset
	// fxMissing: a holding in another currency was left out of the KRW sums for want of a rate.
	fxMissing bool
}

// sumManual turns the holdings into positions, one BrokerAsset per label, and the amounts
// they add. Evaluation and profit come from quantity, average price and current price, with the
// quantity as it is (0.25 shares are a quarter of the price, not zero). A
// holding without a price shows a null current price and adds nothing. A USD holding is
// converted with usdKrw (the rate a broker account gave, or the keyless one, see withRate) at
// today's rate on both sides; with no rate, or in a currency other than KRW and USD, it keeps its
// own-currency figures, adds nothing to the KRW sums and sets fxMissing. Its dollars count in
// forEvalUsd either way.
func sumManual(list []ManualPosition, usdKrw jv.Decimal) manualSums {
	z := jv.Zero()
	m := manualSums{eval: z, purchase: z, profit: z, domEval: z, domPurchase: z, forEvalUsd: z, forEvalKrw: z, forPurch: z}
	asset := map[string]int{}
	for _, h := range list {
		keyID := ManualKeyID(h.AccountLabel)
		at, ok := asset[keyID]
		if !ok {
			at = len(m.assets)
			asset[keyID] = at
			m.assets = append(m.assets, BrokerAsset{KeyID: keyID, AccountNickname: h.AccountLabel, BrokerCode: ManualBroker,
				EvaluationAmount: jv.Zero()})
		}
		avg := h.AvgPrice
		p := Position{KeyID: keyID, AccountNickname: h.AccountLabel, StockCode: h.StockCode, StockName: h.StockName,
			Market: h.Market, Currency: h.Currency, Quantity: h.Quantity, AvgPrice: &avg, Weight: jv.Zero(), BrokerCode: ManualBroker,
			DividendPerShare: h.DividendPerShare}
		domestic := h.Currency == broker.KRW
		convertible := domestic || (h.Currency == broker.USD && usdKrw.Sign() > 0)
		if !convertible {
			m.fxMissing = true
		}
		if h.CurrentPrice == nil {
			m.positions = append(m.positions, p)
			continue
		}
		purchase := h.Quantity.Mul(avg)
		eval := h.Quantity.Mul(*h.CurrentPrice)
		profit := eval.Sub(purchase)
		p.CurrentPrice, p.EvaluationAmount, p.ProfitAmount = h.CurrentPrice, &eval, &profit
		p.PriceReadAt = readAt(h.CurrentPrice, h.PriceReadAt)
		if !purchase.IsZero() {
			rate := profit.Mul(jv.FromInt(100)).MustDiv(purchase, 2)
			p.ProfitRate = &rate
		}
		if h.Currency == broker.USD {
			m.forEvalUsd = m.forEvalUsd.Add(eval)
		}
		if convertible {
			evalKrw, purchaseKrw := eval, purchase
			if domestic {
				m.domEval, m.domPurchase = m.domEval.Add(eval), m.domPurchase.Add(purchase)
			} else {
				evalKrw, purchaseKrw = eval.Mul(usdKrw).SetScale(0), purchase.Mul(usdKrw).SetScale(0)
				m.forEvalKrw, m.forPurch = m.forEvalKrw.Add(evalKrw), m.forPurch.Add(purchaseKrw)
			}
			p.EvaluationAmountKrw = &evalKrw
			m.eval, m.purchase = m.eval.Add(evalKrw), m.purchase.Add(purchaseKrw)
			m.profit = m.profit.Add(evalKrw.Sub(purchaseKrw))
			m.assets[at].EvaluationAmount = m.assets[at].EvaluationAmount.Add(evalKrw)
		}
		m.positions = append(m.positions, p)
	}
	return m
}
