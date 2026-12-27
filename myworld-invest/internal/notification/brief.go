package notification

import (
	"context"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/dashboard"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/stock"
)

// Dashboards builds a user's dashboard (the account-wide totals of the brief).
type Dashboards interface {
	Build(ctx context.Context, userID string) (dashboard.Response, error)
}

// Quotes gives the live price of one stock.
type Quotes interface {
	Quote(ctx context.Context, code string) (stock.Quote, error)
}

// BriefBuilder is MorningBriefService: the KakaoTalk text and the e-mail HTML of a brief. The
// totals cover every account; the stock lists only the stocks chosen for the setting.
type BriefBuilder struct {
	dash   Dashboards
	quotes Quotes
	// today is LocalDate.now() on the Java service: the UTC date.
	today func() time.Time
}

func NewBriefBuilder(dash Dashboards, quotes Quotes) *BriefBuilder {
	return &BriefBuilder{dash: dash, quotes: quotes, today: func() time.Time { return time.Now().UTC() }}
}

type briefData struct {
	totalAsset, totalProfit, totalProfitRate float64
	holdings, watches                        []summary
}

type summary struct {
	code, name, flag, price, high, low string
	changeRate                         float64
}

func (b *BriefBuilder) data(ctx context.Context, userID string, watchList []WatchStock) briefData {
	var d briefData
	selected := map[string]bool{}
	for _, w := range watchList {
		selected[codeOf(w)] = true
	}
	func() {
		dash, err := b.dash.Build(ctx, userID)
		if err != nil {
			slog.WarnContext(ctx, "[MorningBriefService] 포트폴리오 조회 실패", "userId", userID, "error", logsafe.Error(err))
			return
		}
		d.totalAsset, d.totalProfit, d.totalProfitRate = dash.TotalEvaluation.Float64(), dash.TotalProfit.Float64(), dash.TotalProfitRate.Float64()
		for _, p := range dash.Positions {
			if !selected[p.StockCode] {
				continue
			}
			s, err := b.summary(ctx, p.StockCode, p.StockName, p.Currency)
			if err != nil {
				slog.WarnContext(ctx, "[MorningBriefService] 포트폴리오 조회 실패", "userId", userID, "error", logsafe.Error(err))
				return
			}
			d.holdings = append(d.holdings, s)
		}
	}()
	held := map[string]bool{}
	for _, s := range d.holdings {
		held[s.code] = true
	}
	for _, w := range watchList {
		if held[codeOf(w)] {
			continue
		}
		currency := "KRW"
		if w.Country != nil && *w.Country == "US" {
			currency = "USD"
		}
		s, err := b.summary(ctx, codeOf(w), w.StockName, currency)
		if err != nil {
			slog.DebugContext(ctx, "[MorningBriefService] 관심 종목 조회 실패", "country", logsafe.Country(w.Country), "error", logsafe.Error(err))
			continue
		}
		d.watches = append(d.watches, s)
	}
	return d
}

func codeOf(w WatchStock) string {
	if w.StockCode == nil {
		return ""
	}
	return *w.StockCode
}

func (b *BriefBuilder) summary(ctx context.Context, code string, name *string, currency string) (summary, error) {
	q, err := b.quotes.Quote(ctx, code)
	if err != nil {
		return summary{}, err
	}
	f := func(p *jv.Decimal) float64 {
		if p == nil {
			return 0
		}
		return p.Float64()
	}
	isUS := currency == "USD"
	current, prev, high, low := f(q.CurrentPrice), f(q.PrevClosePrice), f(q.HighPrice), f(q.LowPrice)
	change := 0.0
	if prev > 0 {
		change = (current - prev) / prev * 100
	}
	if q.PriceChangeRate != nil {
		change = q.PriceChangeRate.Float64()
	}
	s := summary{code: code, name: code, changeRate: change, flag: "🇰🇷", price: formatPrice(current, isUS), high: "-", low: "-"}
	if name != nil {
		s.name = *name
	}
	if isUS {
		s.flag = "🇺🇸"
	}
	if high > 0 {
		s.high = formatPrice(high, isUS)
	}
	if low > 0 {
		s.low = formatPrice(low, isUS)
	}
	return s, nil
}

func formatPrice(v float64, isUS bool) string {
	if isUS {
		return "$" + jv.Fixed(v, 2, false, false)
	}
	return jv.Fixed(v, 0, true, false) + "원"
}

func formatKrw(v float64) string { return jv.Fixed(v, 0, true, false) }

func signStr(v float64) string {
	if v >= 0 {
		return "+"
	}
	return "-"
}

func pct(v float64) string { return jv.Fixed(v, 2, false, true) + "%" }

// byMove sorts by the size of the day's move, largest first, keeping ties in order.
func byMove(list []summary, limit int) []summary {
	out := append([]summary{}, list...)
	sort.SliceStable(out, func(i, j int) bool { return -math.Abs(out[i].changeRate) < -math.Abs(out[j].changeRate) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func arrow(v float64) string {
	if v >= 0 {
		return "▲"
	}
	return "▼"
}

// Brief is what one brief collected: the dashboard and the prices, asked once. Its KakaoTalk
// text and its e-mail HTML are written from the same numbers.
type Brief struct {
	d    briefData
	date string
}

// Collect asks the dashboard and the prices of one brief, once.
func (b *BriefBuilder) Collect(ctx context.Context, userID string, watchList []WatchStock) Brief {
	return Brief{d: b.data(ctx, userID, watchList), date: b.today().Format(time.DateOnly)}
}

// KakaoText collects a brief and writes its KakaoTalk text.
func (b *BriefBuilder) KakaoText(ctx context.Context, userID string, watchList []WatchStock) string {
	return b.Collect(ctx, userID, watchList).KakaoText()
}

// HTMLEmail collects a brief and writes its e-mail HTML.
func (b *BriefBuilder) HTMLEmail(ctx context.Context, userID string, watchList []WatchStock) string {
	return b.Collect(ctx, userID, watchList).HTMLEmail()
}

// KakaoText is buildKakaoText: summary, up to 8 holdings by size of move, then watched stocks.
func (br Brief) KakaoText() string {
	d := br.d
	var sb strings.Builder
	sb.WriteString("📊 모닝 브리핑 · " + br.date + "\n\n")
	sb.WriteString("▶ 포트폴리오 요약\n")
	sb.WriteString("  총 자산  " + formatKrw(d.totalAsset) + "원\n")
	sb.WriteString("  평가손익 " + signStr(d.totalProfit) + formatKrw(math.Abs(d.totalProfit)) + "원 (" + signStr(d.totalProfitRate) +
		jv.Fixed(math.Abs(d.totalProfitRate), 2, false, false) + "%)\n\n")
	line := func(s summary) {
		sb.WriteString("  " + arrow(s.changeRate) + " " + s.name + " (" + s.code + ") " + s.price + "  " + pct(s.changeRate) + "\n" +
			"      고 " + s.high + " · 저 " + s.low + "\n")
	}
	if len(d.holdings) > 0 {
		sb.WriteString("▶ 보유 종목\n")
		for _, s := range byMove(d.holdings, 8) {
			line(s)
		}
		sb.WriteString("\n")
	}
	if len(d.watches) > 0 {
		sb.WriteString("▶ 관심 종목\n")
		for _, s := range d.watches {
			line(s)
		}
	}
	return jv.Trim(sb.String())
}

const tableHead = "<table style='width:100%;border-collapse:collapse;font-size:13px;'>" +
	"<tr style='background:#F0F2F5;'><th style='padding:8px;text-align:left;'>종목</th>" +
	"<th style='padding:8px;text-align:right;'>현재가</th>" +
	"<th style='padding:8px;text-align:right;'>고가</th>" +
	"<th style='padding:8px;text-align:right;'>저가</th>" +
	"<th style='padding:8px;text-align:right;'>등락</th></tr>"

func color(v float64) string {
	if v >= 0 {
		return "#E03131"
	}
	return "#3172E0"
}

// HTMLEmail is buildHtmlEmail: the same brief as an HTML table, up to 10 holdings.
func (br Brief) HTMLEmail() string {
	d := br.d
	var sb strings.Builder
	sb.WriteString("<html><body style='font-family:sans-serif;max-width:600px;margin:0 auto;color:#1a1a1a;'>")
	sb.WriteString("<h2 style='color:#3172E0;border-bottom:2px solid #3172E0;padding-bottom:8px;'>📊 모닝 브리핑 · " +
		br.date + "</h2>")
	sb.WriteString("<div style='background:#F0F2F5;border-radius:8px;padding:16px;margin:16px 0;'>" +
		"<h3 style='margin:0 0 8px;font-size:14px;color:#666;'>포트폴리오 요약</h3>" +
		"<div style='font-size:20px;font-weight:700;'>" + formatKrw(d.totalAsset) + "원</div>" +
		"<div style='font-size:14px;color:" + color(d.totalProfit) + ";margin-top:4px;'>" +
		signStr(d.totalProfit) + formatKrw(math.Abs(d.totalProfit)) + "원 (" + signStr(d.totalProfitRate) +
		jv.Fixed(math.Abs(d.totalProfitRate), 2, false, false) + "%)</div></div>")
	row := func(s summary) {
		sb.WriteString("<tr style='border-bottom:1px solid #eee;'>" +
			"<td style='padding:8px;'>" + s.flag + " <b>" + s.name + "</b> <small style='color:#888;'>" + s.code + "</small></td>" +
			"<td style='padding:8px;text-align:right;font-family:monospace;'>" + s.price + "</td>" +
			"<td style='padding:8px;text-align:right;font-family:monospace;color:#888;'>" + s.high + "</td>" +
			"<td style='padding:8px;text-align:right;font-family:monospace;color:#888;'>" + s.low + "</td>" +
			"<td style='padding:8px;text-align:right;color:" + color(s.changeRate) + ";font-weight:700;'>" + pct(s.changeRate) + "</td>" +
			"</tr>")
	}
	if len(d.holdings) > 0 {
		sb.WriteString("<h3 style='color:#333;font-size:15px;'>보유 종목</h3>" + tableHead)
		for _, s := range byMove(d.holdings, 10) {
			row(s)
		}
		sb.WriteString("</table>")
	}
	if len(d.watches) > 0 {
		sb.WriteString("<h3 style='color:#333;font-size:15px;margin-top:20px;'>관심 종목</h3>" + tableHead)
		for _, s := range d.watches {
			row(s)
		}
		sb.WriteString("</table>")
	}
	sb.WriteString("<p style='color:#888;font-size:11px;margin-top:24px;'>myworld Invest · 자동 발송</p></body></html>")
	return sb.String()
}
