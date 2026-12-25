package notification

import (
	"context"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/dashboard"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/stock"
)

type countingDash struct{ builds int }

func (d *countingDash) Build(context.Context, string) (dashboard.Response, error) {
	d.builds++
	name := "삼성전자"
	return dashboard.Response{TotalEvaluation: jv.ToDecimal("1500000"), TotalProfit: jv.ToDecimal("50000"), TotalProfitRate: jv.ToDecimal("3.45"),
		Positions: []dashboard.Position{{StockCode: "005930", StockName: &name, Currency: "KRW"}}}, nil
}

type countingQuotes struct{ asked int }

func (q *countingQuotes) Quote(context.Context, string) (stock.Quote, error) {
	q.asked++
	price := jv.ToDecimal("72000")
	return stock.Quote{CurrentPrice: &price}, nil
}

/*
one brief asks the dashboard (and so the brokers) and each price once; the e-mail and the

	KakaoTalk text are written from that one answer
*/
func TestBriefCollectsOnceForMailAndKakao(t *testing.T) {
	dash, quotes := &countingDash{}, &countingQuotes{}
	code := "005930"
	b := NewBriefBuilder(dash, quotes).Collect(context.Background(), "u1", []WatchStock{{StockCode: &code}})
	html, text := b.HTMLEmail(), b.KakaoText()
	if dash.builds != 1 || quotes.asked != 1 {
		t.Fatalf("dashboard built %d times, price asked %d times", dash.builds, quotes.asked)
	}
	for name, out := range map[string]string{"mail": html, "kakao": text} {
		if !strings.Contains(out, "1,500,000원") || !strings.Contains(out, "삼성전자") || !strings.Contains(out, "72,000원") {
			t.Errorf("%s = %s", name, out)
		}
	}
}
