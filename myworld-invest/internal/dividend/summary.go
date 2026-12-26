package dividend

import (
	"slices"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// FxCurrent is Summary.FxBasis: KRW figures use the exchange rate of now, not of the pay dates.
const FxCurrent = "CURRENT"

const fxNote = "원화 환산은 지금 환율로 계산한 값입니다. 배당을 받은 날의 환율이 아닙니다."

// Amounts is the dividends of one currency added up, in that currency.
type Amounts struct {
	Currency    string     `json:"currency"`
	GrossAmount jv.Decimal `json:"grossAmount"`
	TaxAmount   jv.Decimal `json:"taxAmount"`
	NetAmount   jv.Decimal `json:"netAmount"`
	Count       int64      `json:"count"`
}

// Total is dividends added up: each currency on its own, KRW first, and all of them in KRW. The
// KRW figures are null when one of the currencies has no exchange rate, so a sum that leaves
// something out never looks like the whole.
type Total struct {
	Currencies []Amounts   `json:"currencies"`
	GrossKrw   *jv.Decimal `json:"grossKrw"`
	TaxKrw     *jv.Decimal `json:"taxKrw"`
	NetKrw     *jv.Decimal `json:"netKrw"`
}

// MonthTotal is the dividends paid in one month (1 to 12).
type MonthTotal struct {
	Month int `json:"month"`
	Total
}

// StockTotal is the dividends of one stock.
type StockTotal struct {
	StockCode string  `json:"stockCode"`
	StockName *string `json:"stockName"`
	Total
}

// Summary is GET /dividends/summary: one year of received dividends.
type Summary struct {
	Year  int   `json:"year"`
	Total Total `json:"total"`
	// Months always has all twelve, a month without a dividend with zeros.
	Months []MonthTotal `json:"months"`
	// Stocks has the largest first (net amount in KRW), those without a KRW figure last.
	Stocks []StockTotal `json:"stocks"`
	// UsdKrwRate is the rate the KRW figures were converted with, null when there was nothing to
	// convert or no rate. FxBasis is CURRENT and FxNote says so for the screen.
	UsdKrwRate *jv.Decimal `json:"usdKrwRate"`
	FxBasis    string      `json:"fxBasis"`
	FxNote     string      `json:"fxNote"`
	// FxMissing says some KRW figures are null for want of a rate.
	FxMissing bool `json:"fxMissing"`
	Progress
}

// adder adds sums up by currency.
type adder map[string]*Amounts

func (a adder) add(s Sum) {
	x := a[s.Currency]
	if x == nil {
		x = &Amounts{Currency: s.Currency}
		a[s.Currency] = x
	}
	x.GrossAmount, x.TaxAmount, x.NetAmount = x.GrossAmount.Add(s.Gross), x.TaxAmount.Add(s.Tax), x.NetAmount.Add(s.Net)
	x.Count += s.Count
}

// total converts each currency's sum with rate and rounds it to whole won. A total is rounded
// from its own sum, so the months may add up to a few won more or less than the year.
func (a adder) total(rate *jv.Decimal) Total {
	t := Total{Currencies: make([]Amounts, 0, len(a))}
	for _, x := range a {
		t.Currencies = append(t.Currencies, *x)
	}
	slices.SortFunc(t.Currencies, func(x, y Amounts) int {
		if (x.Currency == broker.KRW) != (y.Currency == broker.KRW) {
			if x.Currency == broker.KRW {
				return -1
			}
			return 1
		}
		return strings.Compare(x.Currency, y.Currency)
	})
	gross, tax, net := jv.Zero(), jv.Zero(), jv.Zero()
	for _, x := range t.Currencies {
		by := jv.FromInt(1)
		switch {
		case x.Currency == broker.KRW:
		case x.Currency == broker.USD && rate != nil:
			by = *rate
		default:
			return t
		}
		gross = gross.Add(x.GrossAmount.Mul(by).SetScale(0))
		tax = tax.Add(x.TaxAmount.Mul(by).SetScale(0))
		net = net.Add(x.NetAmount.Mul(by).SetScale(0))
	}
	t.GrossKrw, t.TaxKrw, t.NetKrw = &gross, &tax, &net
	return t
}

// summarize adds the sums of a year up by month, by stock and in all. rate is USD→KRW of now,
// nil when there is none.
func summarize(year int, sums []Sum, rate *jv.Decimal) Summary {
	all := adder{}
	var months [12]adder
	for i := range months {
		months[i] = adder{}
	}
	stocks := map[string]adder{}
	names := map[string]*string{}
	for _, x := range sums {
		all.add(x)
		if x.Month >= 1 && x.Month <= 12 {
			months[x.Month-1].add(x)
		}
		if stocks[x.StockCode] == nil {
			stocks[x.StockCode] = adder{}
			names[x.StockCode] = nameOf(x.StockCode, x.StockName)
		}
		stocks[x.StockCode].add(x)
	}
	out := Summary{Year: year, Total: all.total(rate), Months: make([]MonthTotal, 0, 12), Stocks: make([]StockTotal, 0, len(stocks)),
		UsdKrwRate: rate, FxBasis: FxCurrent, FxNote: fxNote}
	out.FxMissing = out.Total.NetKrw == nil
	for i, m := range months {
		out.Months = append(out.Months, MonthTotal{Month: i + 1, Total: m.total(rate)})
	}
	for code, a := range stocks {
		out.Stocks = append(out.Stocks, StockTotal{StockCode: code, StockName: names[code], Total: a.total(rate)})
	}
	slices.SortFunc(out.Stocks, func(x, y StockTotal) int {
		if (x.NetKrw == nil) != (y.NetKrw == nil) {
			if x.NetKrw == nil {
				return 1
			}
			return -1
		}
		if x.NetKrw != nil {
			if c := y.NetKrw.Cmp(*x.NetKrw); c != 0 {
				return c
			}
		}
		return strings.Compare(x.StockCode, y.StockCode)
	})
	return out
}
