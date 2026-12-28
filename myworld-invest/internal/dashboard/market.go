package dashboard

import (
	"context"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/market"
)

// Calendar tells whether the markets are open (market.Calendar). Refresh asks for the trading hours
// with a Toss key beside the caller when they are old.
type Calendar interface {
	Refresh(ctx context.Context, key broker.Key)
	States() market.States
}

// PriceNotes takes the prices a Toss account came with, for the user's other screens
// (market.Prices).
type PriceNotes interface {
	Note(userID string, at time.Time, prices map[string]broker.MarketPrice)
}

// Rate is the USD→KRW rate for a user whose accounts gave none (stock.KeylessRate). staleAt is
// when it came, for an older one.
type Rate interface {
	UsdKrw(ctx context.Context) (rate jv.Decimal, staleAt time.Time, ok bool)
}

type marketData struct {
	calendar Calendar
	prices   PriceNotes
	rate     Rate
}

// WithMarket adds the market state to every dashboard and slows the streams while both markets
// are closed, hands the prices of Toss accounts to prices, and converts hand-written holdings with
// rate when no account gave one. Without it none of these happen.
func (s *Service) WithMarket(calendar Calendar, prices PriceNotes, rate Rate) *Service {
	s.live = marketData{calendar: calendar, prices: prices, rate: rate}
	return s
}

// marketState is read as a dashboard is sent, not with its collection: a collection is sent again
// while the market opens or closes.
func (s *Service) marketState() *market.States {
	if s.live.calendar == nil {
		return nil
	}
	st := s.live.calendar.States()
	return &st
}

// closedEvery is the shortest gap between two rounds of a stream while both markets are closed.
const closedEvery = 60 * time.Second

// pace is how long a stream waits for its next round: every (what the screen asked for), or
// closedEvery while both markets are closed, cut short at the time one opens. A closed market
// without its next opening is a guess, made before the trading hours came: a stream does not slow
// down on that, so the screen has the real state soon after they do. It asks the brokers no more
// than while a market is open: once every CollectEvery.
func (s *Service) pace(every time.Duration) time.Duration {
	st := s.marketState()
	if st == nil || !st.BothClosed() || st.KR.NextOpen == nil || st.US.NextOpen == nil {
		return every
	}
	return max(every, min(closedEvery, time.Until(*st.KR.NextOpen), time.Until(*st.US.NextOpen)))
}

// notePrices hands on the prices of the stocks in a Toss account, asked at at at the soonest. The
// last values of an account that did not answer are no news.
func (s *Service) notePrices(userID, brokerCode string, bal broker.Balance, at time.Time) {
	if s.live.prices == nil || brokerCode != broker.Toss || bal.Stale {
		return
	}
	prices := make(map[string]broker.MarketPrice, len(bal.Positions))
	for _, p := range bal.Positions {
		if p.CurrentPrice != nil && p.Currency != nil {
			prices[p.StockCode] = broker.MarketPrice{Price: *p.CurrentPrice, Currency: *p.Currency}
		}
	}
	s.live.prices.Note(userID, at, prices)
}

// withRate is c with the keyless exchange rate when no account gave a rate and a hand-written
// holding needs one. An account whose own foreign stocks are left out for want of a rate keeps
// the whole dashboard without: one part converted and another not would look like a full sum.
func (s *Service) withRate(ctx context.Context, c collected, manual []ManualPosition) collected {
	if s.live.rate == nil || c.rate.Sign() > 0 || c.fxMissing {
		return c
	}
	for _, h := range manual {
		if h.Currency == broker.USD {
			if rate, staleAt, ok := s.live.rate.UsdKrw(ctx); ok {
				c.rate, c.rateStaleAt = rate, staleAt
			}
			break
		}
	}
	return c
}
