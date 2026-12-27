package dashboard

import (
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// Dividends knows the yearly dividend per share of stocks (stock.DividendCache).
type Dividends interface {
	// PerShare gives the ones known now, by stock code, without waiting for the rest.
	PerShare(codes []string) map[string]jv.Decimal
}

// WithDividends fills the expected yearly dividend of the positions whose dividend per share the
// user did not write. Without it only hand-written ones are filled.
func (s *Service) WithDividends(d Dividends) *Service {
	s.dividends = d
	return s
}

// fillDividends sets the dividend fields of every position. A stock whose dividend is not known
// (yet) keeps nulls: the lookup runs beside the dashboard, and a later round shows it. Only
// stocks quoted in KRW on a Korean code or in USD are looked up (see stockOf).
func (s *Service) fillDividends(res *Response) {
	var known map[string]jv.Decimal
	if s.dividends != nil {
		var codes []string
		for _, p := range res.Positions {
			if st, ok := stockOf(p); ok && p.DividendPerShare == nil {
				codes = append(codes, st.Code)
			}
		}
		if len(codes) > 0 {
			known = s.dividends.PerShare(codes)
		}
	}
	for i := range res.Positions {
		p := &res.Positions[i]
		if p.DividendPerShare == nil {
			if _, ok := stockOf(*p); !ok {
				continue
			}
			d, ok := known[p.StockCode]
			if !ok {
				continue
			}
			p.DividendPerShare = &d
		}
		annual := p.DividendPerShare.Mul(p.Quantity).Trimmed()
		p.AnnualDividend = &annual
		switch {
		case p.Currency == broker.KRW:
			krw := annual.SetScale(0)
			p.AnnualDividendKrw = &krw
		case p.Currency == broker.USD && jv.OrZero(res.UsdKrwRate).Sign() > 0:
			krw := annual.Mul(*res.UsdKrwRate).SetScale(0)
			p.AnnualDividendKrw = &krw
		}
	}
}
