package stock

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"golang.org/x/text/encoding/korean"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
)

// Java: StockMasterSyncServiceTest
func TestIsKrEtfName(t *testing.T) {
	for _, name := range []string{"KODEX 200", "TIGER 미국S&P500", "ACE 미국나스닥100", "SOL 미국배당다우존스", "파워 코스피100", "히어로즈 TDF2050액티브"} {
		if !IsKrEtfName(name) {
			t.Errorf("%s is an ETF", name)
		}
	}
	for _, name := range []string{"삼성전자", "파워로직스", "파워넷", "마이티안전", "히어로즈캐피탈"} {
		if IsKrEtfName(name) {
			t.Errorf("%s is not an ETF", name)
		}
	}
}

// Java: ExternalValuesTest.countryOfStockCode
func TestCountryOf(t *testing.T) {
	for code, want := range map[string]string{"005930": "KR", "0101N0": "KR", "0101n0": "KR", "AAPL": "US", "BRK.B": "US",
		"ABCDEF": "US", "0101.0": "US", "": "US", "0059301": "US", "٠٠٥٩٣٠": "US"} {
		if got := CountryOf(code); got != want {
			t.Errorf("CountryOf(%q) = %s", code, got)
		}
	}
}

func TestParseKind(t *testing.T) {
	html := `<table><tr><th>회사명</th><th>시장구분</th><th>종목코드</th></tr>
<TR class="x"><td>삼성전자</td><td>유가증권</td><td style="mso-number-format:'\@'">005930</td></TR>
<tr><td> <a href="#">KODEX 200</a> </td><td>유가증권</td><td>069500</td></tr>
<tr><td>카카오게임즈</td><td>코스닥</td><td>293490</td></tr>
<tr><td>스팩</td><td>코스닥</td><td>12345</td></tr>
<tr><td></td><td>코스닥</td><td>000001</td></tr>
<tr><td>KODEX 가짜</td><td>유가증권</td><td>0101n0</td></tr>
<tr><td>글자로 시작</td><td>코스닥</td><td>A01010</td></tr>
<tr><td>짧음</td><td>코스닥</td></tr></table>`
	raw, err := korean.EUCKR.NewEncoder().Bytes([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ParseKind(raw)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, strings.Join([]string{r.Code, r.NameKr, r.NameEn, r.Market, r.Country, r.StockType}, "/"))
	}
	want := "005930/삼성전자//KOSPI/KR/STOCK,069500/KODEX 200//KOSPI/KR/ETF,293490/카카오게임즈//KOSDAQ/KR/STOCK,0101N0/KODEX 가짜//KOSPI/KR/ETF"
	if strings.Join(got, ",") != want {
		t.Fatalf("rows = %v", got)
	}
}

func TestParseNasdaq(t *testing.T) {
	nasdaq := "Symbol|Security Name|Market Category|Test Issue|Financial Status|Round Lot Size|ETF|NextShares\n" +
		"AAPL|Apple Inc. - Common Stock|Q|N|N|100|N|N\n" +
		"QQQ|Invesco QQQ Trust|G|N|N|100|Y|N\n" +
		"ZZZT|Test Co|Q|Y|N|100|N|N\n" +
		"BRK.A|Berkshire|Q|N|N|100|N|N\n" +
		"SHORT|x|y\n" +
		"File Creation Time: 1211202602:00|||||||\n\n"
	other := "ACT Symbol|Security Name|Exchange|CQS Symbol|ETF|Round Lot Size|Test Issue|NASDAQ Symbol\r\n" +
		"IBM|International Business Machines|N|IBM|N|100|N|IBM\r\n" +
		"SPY|SPDR S&P 500|P|SPY|Y|100|N|SPY\r\n" +
		"XYZ|Odd|Z|XYZ|N|100|N|XYZ\r\n" +
		"TST|Test|A|TST|N|100|Y|TST\r\n" +
		"BRK.B|Fake Class B|N|BRK.B|N|100|N|BRK.B\r\n" +
		"FAKE.U|Fake Units|N|FAKE.U|N|100|N|FAKE=\r\n" +
		"FAKE.W|Fake Warrant|N|FAKE.W|N|100|N|FAKE+\r\n" +
		"FAKE.WS|Fake Warrants|N|FAKE.WS|N|100|N|FAKE+\r\n" +
		"FAKE.R|Fake Right|N|FAKE.R|N|100|N|FAKE^\r\n" +
		"FAKE$A|Fake Preferred|N|FAKEpA|N|100|N|FAKE-A\r\n" +
		"FAKE.A|Fake Tranche Warrants|N|FAKE.WS.A|N|100|N|FAKE+A\r\n" +
		"FAKE.B|Fake Class Units|N|FAKE.U|N|100|N|FAKE=\r\n" +
		"FAKX|Fake Rights|N|FAKXr|N|100|N|FAKX^\r\n" +
		"FAKY|Fake Rights When Issued|N|FAKYrw|N|100|N|FAKY^#\r\n" +
		"FAKE.C|Fake Class C|N|FAKE.C|N|100|N|FAKE.C\r\n"
	var got []string
	for _, r := range append(ParseNasdaq(nasdaq, true), ParseNasdaq(other, false)...) {
		got = append(got, strings.Join([]string{r.Code, r.NameEn, r.Market, r.StockType}, "/"))
	}
	want := "AAPL/Apple Inc. - Common Stock/NASDAQ/STOCK,QQQ/Invesco QQQ Trust/NASDAQ/ETF,BRK.A/Berkshire/NASDAQ/STOCK," +
		"IBM/International Business Machines/NYSE/STOCK,SPY/SPDR S&P 500/NYSE ARCA/ETF,XYZ/Odd/US/STOCK,BRK.B/Fake Class B/NYSE/STOCK," +
		"FAKE.C/Fake Class C/NYSE/STOCK"
	if strings.Join(got, ",") != want {
		t.Fatalf("rows = %v", got)
	}
}

type masters map[string]*Master

func (m masters) Find(_ context.Context, code string) (*Master, error) { return m[code], nil }
func (m masters) SetStockType(_ context.Context, code, t string) error {
	m[code].StockType = &t
	return nil
}

type noKeys struct{}

func (noKeys) Decrypted(context.Context, string) ([]broker.Key, []broker.Key, error) {
	return nil, nil, nil
}

type noCandles struct{}

func (noCandles) FetchCandles(context.Context, string, string, string, string, int, bool, string) []broker.Candle {
	return nil
}

func (noCandles) FetchWeek(context.Context, string, string, string, string) []broker.Candle {
	return nil
}

func p(s string) *string { return &s }

func fakeMarkets(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("User-Agent missing")
		}
		switch {
		case r.URL.Path == "/v8/finance/chart/005930.KS":
			w.WriteHeader(404)
		case r.URL.Path == "/v8/finance/chart/005930.KQ":
			_, _ = w.Write([]byte(`{"chart":{"result":[{"meta":{"currency":"KRW","exchangeTimezoneName":"Asia/Seoul","fiftyTwoWeekHigh":88800,
				"fiftyTwoWeekLow":49900.5,"longName":"Samsung Electronics","fullExchangeName":"KOE"},
				"timestamp":[1765411200,1765497600,1765530000],
				"indicators":{"quote":[{"open":[100.5,null,7],"high":[101,null,8],"low":[99,null,6],"close":[100,null,7.25],"volume":[1000,null,null]}]}}]}}`))
		case r.URL.Path == "/v8/finance/chart/AAPL" && r.URL.RawQuery == "interval=1mo&range=1y&events=div":
			/* the third is older than 365 days */
			ago := func(days int) int64 { return time.Now().AddDate(0, 0, -days).Unix() }
			_, _ = fmt.Fprintf(w, `{"chart":{"result":[{"meta":{"currency":"USD"},"events":{"dividends":{"%[1]d":{"amount":0.26,"date":%[1]d},
				"%[2]d":{"amount":0.25,"date":%[2]d},"%[3]d":{"amount":9,"date":%[3]d}}}}]}}`, ago(10), ago(100), ago(366))
		case r.URL.Path == "/v8/finance/chart/TSLA":
			_, _ = w.Write([]byte(`{"chart":{"result":[{"meta":{"currency":"USD","regularMarketPrice":100}}]}}`))
		case r.URL.Path == "/v8/finance/chart/AAPL":
			if r.URL.RawQuery != "interval=15m&range=5d&includePrePost=true" && r.URL.RawQuery != "interval=1d&range=5d" {
				t.Errorf("query = %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"chart":{"result":[{"meta":{"currency":"USD","exchangeTimezoneName":"America/New_York","regularMarketPrice":201.5,
				"chartPreviousClose":200,"regularMarketDayHigh":202,"regularMarketDayLow":199.25,"regularMarketVolume":12345,
				"marketState":"POST","shortName":"Apple","fullExchangeName":"NasdaqGS"},
				"timestamp":[1765463400,1765486800],"indicators":{"quote":[{"open":[1,2],"high":[1,2],"low":[1,2],"close":[1,2],"volume":[5,6]}]}}]}}`))
		case r.URL.Path == "/api/realtime":
			if r.URL.RawQuery != "query=SERVICE_ITEM:005930" {
				t.Errorf("naver query = %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"result":{"areas":[{"datas":[{"nv":75500,"sv":74000,"ov":74500,"hv":76000,"lv":74100,"eps":"4,950",
				"bps":52000.5,"dv":1444,"aq":1234567,"aa":93212345678.6,"countOfListedStock":5969782550,"nav":null}]}]}}`))
		default:
			w.WriteHeader(404)
		}
	}))
}

func TestChartFromYahoo(t *testing.T) {
	srv := fakeMarkets(t)
	defer srv.Close()
	svc := NewChartService(masters{}, noKeys{}, noCandles{}, srv.URL)
	c, err := svc.Get(context.Background(), "u1", "005930", "3M")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(c)
	want := `{"stockCode":"005930","stockName":"Samsung Electronics","currency":"KRW","candles":[` +
		`{"date":"2025-12-11","open":100.5,"high":101.0,"low":99.0,"close":100.0,"volume":1000,"extended":false},` +
		`{"date":"2025-12-12","open":7.0,"high":8.0,"low":6.0,"close":7.25,"volume":0,"extended":false}]}`
	if string(raw) != want {
		t.Fatalf("chart =\n%s\nwant\n%s", raw, want)
	}
	us, err := svc.Get(context.Background(), "u1", "AAPL", "1W")
	if err != nil {
		t.Fatal(err)
	}
	/* 09:30 and 16:00 New York: the first is regular, the second is after hours */
	if len(us.Candles) != 2 || us.Candles[0].Date != "2025-12-11 09:30" || us.Candles[0].Extended || !us.Candles[1].Extended {
		t.Fatalf("us = %+v", us.Candles)
	}
	if *us.StockName != "Apple" || us.Currency != "USD" {
		t.Fatalf("us meta = %s %s", *us.StockName, us.Currency)
	}
	missing, err := svc.Get(context.Background(), "u1", "NOPE", "1M")
	if err != nil || len(missing.Candles) != 0 || *missing.StockName != "NOPE" || missing.Currency != "USD" {
		t.Fatalf("missing = %+v %v", missing, err)
	}
}

func TestDetailAndQuote(t *testing.T) {
	srv := fakeMarkets(t)
	defer srv.Close()
	m := masters{"005930": {StockCode: "005930", NameKr: p("삼성전자"), Country: p("KR"), StockType: p("ETF")}}
	svc := NewDetailService(m, srv.URL, srv.URL)
	d, err := svc.Detail(context.Background(), "005930")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(d)
	want := `{"stockCode":"005930","stockName":"삼성전자","market":"KOSDAQ","country":"KR","stockType":"ETF","currency":"KRW",` +
		`"currentPrice":75500,"prevClosePrice":74000,"priceChange":1500,"priceChangeRate":2.027000,"openPrice":74500,` +
		`"highPrice":76000,"lowPrice":74100,"weekHigh52":88800.0,"weekLow52":49900.5,"volume":1234567,"tradingAmount":93212345679,` +
		`"eps":null,"bps":52000.5,"per":null,"pbr":1.45,"dividendPerShare":1444,"dividendYield":1.912600,` +
		`"sharesOutstanding":5969782550,"marketCap":450718582525000,"warnings":[]}`
	if string(raw) != want {
		t.Fatalf("detail =\n%s\nwant\n%s", raw, want)
	}
	/* nav is null, so Naver does not confirm an ETF: the master's ETF stays and is not rewritten */
	if *m["005930"].StockType != "ETF" {
		t.Fatal("stock type changed")
	}
	q, err := svc.Quote(context.Background(), "AAPL")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(q)
	if !strings.HasPrefix(string(raw), `{"stockCode":"AAPL","currency":"USD","currentPrice":201.5,"prevClosePrice":200.0,"priceChange":1.5,`+
		`"priceChangeRate":0.750000,"highPrice":202.0,"lowPrice":199.25,"marketState":"POST","asOf":`) {
		t.Fatalf("quote = %s", raw)
	}
}

func TestCodeForms(t *testing.T) {
	for _, c := range []struct{ code, master, yahoo string }{
		{"005930", "005930", "005930"},
		{"0101n0", "0101N0", "0101N0"},
		{"0101N0.KS", "0101N0.KS", "0101N0.KS"},
		{"AAPL", "AAPL", "AAPL"},
		{"aapl", "AAPL", "AAPL"},
		{"BRK.B", "BRK.B", "BRK-B"},
		{"brk-b", "BRK.B", "BRK-B"},
		{"brk/b", "BRK.B", "BRK-B"},
		{"KRW=X", "KRW=X", "KRW=X"},
		/* a longer suffix (preferred shares, units, warrants) is no share class: it stays as written */
		{"ABC.WS", "ABC.WS", "ABC.WS"},
		{"BAC-PB", "BAC-PB", "BAC-PB"},
		{"bac-pb", "BAC-PB", "BAC-PB"},
		{"FAKE-UN", "FAKE-UN", "FAKE-UN"},
		{"FAKE-WS", "FAKE-WS", "FAKE-WS"},
	} {
		if got := masterCode(c.code); got != c.master {
			t.Errorf("masterCode(%q) = %q", c.code, got)
		}
		if got := yahooSymbol(c.code); got != c.yahoo {
			t.Errorf("yahooSymbol(%q) = %q", c.code, got)
		}
	}
}

/* askedMarkets is a made-up Yahoo and Naver that keeps what was asked. */
func askedMarkets(t *testing.T) (*httptest.Server, func() []string) {
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		what := r.URL.Path
		if what == "/api/realtime" {
			what += "?" + r.URL.RawQuery
		}
		mu.Lock()
		asked = append(asked, what)
		mu.Unlock()
		if r.URL.Path == "/api/realtime" {
			_, _ = w.Write([]byte(`{"result":{"areas":[{"datas":[{"nv":10000,"sv":9900,"dv":120}]}]}}`))
			return
		}
		paid := time.Now().AddDate(0, 0, -10).Unix()
		_, _ = fmt.Fprintf(w, `{"chart":{"result":[{"meta":{"regularMarketPrice":100,"chartPreviousClose":99},
			"events":{"dividends":{"%[1]d":{"amount":0.5,"date":%[1]d}}},
			"timestamp":[1765411200],"indicators":{"quote":[{"open":[1],"high":[1],"low":[1],"close":[1],"volume":[1]}]}}]}}`, paid)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := slices.Clone(asked)
		asked = nil
		return out
	}
}

func TestClassShareIsFoundHoweverItIsWritten(t *testing.T) {
	srv, asked := askedMarkets(t)
	m := masters{"BRK.B": {StockCode: "BRK.B", NameEn: p("Fake Class B"), Country: p("US"), StockType: p("STOCK")}}
	ctx := context.Background()
	for _, code := range []string{"BRK.B", "brk.b", "BRK-B", "brk/b"} {
		svc := NewDetailService(m, srv.URL, srv.URL)
		d, err := svc.Detail(ctx, code)
		if err != nil || d.StockCode != code || *d.StockName != "Fake Class B" || d.Currency != "USD" ||
			d.DividendPerShare == nil || d.DividendPerShare.String() != "0.5" {
			t.Fatalf("%s: detail = %+v, %v", code, d, err)
		}
		q, err := svc.Quote(ctx, code)
		if err != nil || q.StockCode != code || q.CurrentPrice == nil {
			t.Fatalf("%s: quote = %+v, %v", code, q, err)
		}
		c, err := NewChartService(m, noKeys{}, noCandles{}, srv.URL).Get(ctx, "u1", code, "1M")
		if err != nil || c.StockCode != code || *c.StockName != "Fake Class B" || len(c.Candles) != 1 {
			t.Fatalf("%s: chart = %+v, %v", code, c, err)
		}
		got := asked()
		if len(got) != 4 || slices.ContainsFunc(got, func(s string) bool { return s != "/v8/finance/chart/BRK-B" }) {
			t.Fatalf("%s: asked %q", code, got)
		}
	}
}

func TestKoreanCodeWithLettersTheMasterLacksIsAskedInKorea(t *testing.T) {
	srv, asked := askedMarkets(t)
	ctx := context.Background()
	const naver, yahoo = "/api/realtime?query=SERVICE_ITEM:0101N0", "/v8/finance/chart/0101N0.KS"
	for _, code := range []string{"0101N0", "0101n0"} {
		svc := NewDetailService(masters{}, srv.URL, srv.URL)
		d, err := svc.Detail(ctx, code)
		if err != nil || d.StockCode != code || d.Country != "KR" || d.Currency != "KRW" ||
			d.CurrentPrice == nil || d.DividendPerShare == nil || d.DividendPerShare.String() != "120" {
			t.Fatalf("%s: detail = %+v, %v", code, d, err)
		}
		q, err := svc.Quote(ctx, code)
		if err != nil || q.Currency != "KRW" || q.CurrentPrice == nil {
			t.Fatalf("%s: quote = %+v, %v", code, q, err)
		}
		if got, ok := svc.AnnualDividend(ctx, code); !ok || got == nil || got.String() != "120" {
			t.Fatalf("%s: dividend = %v, %v", code, got, ok)
		}
		c, err := NewChartService(masters{}, noKeys{}, noCandles{}, srv.URL).Get(ctx, "u1", code, "1M")
		if err != nil || c.Currency != "KRW" || len(c.Candles) != 1 {
			t.Fatalf("%s: chart = %+v, %v", code, c, err)
		}
		if got, want := asked(), []string{naver, yahoo, naver, naver, yahoo}; !slices.Equal(got, want) {
			t.Fatalf("%s: asked %q, want %q", code, got, want)
		}
	}
}

func TestBlankNameIsKeptOnlyForTheStoredCode(t *testing.T) {
	srv, _ := askedMarkets(t)
	ctx := context.Background()
	m := masters{
		"AAPL":  {StockCode: "AAPL", NameKr: p(""), NameEn: p("Fake Apple"), Country: p("US"), StockType: p("STOCK")},
		"BRK.B": {StockCode: "BRK.B", NameKr: p("  "), NameEn: p("Fake Class B"), Country: p("US"), StockType: p("STOCK")},
	}
	/* the stored code keeps the blank name: the screen shows the broker's name of the holding then */
	for code, want := range map[string]string{"AAPL": "", "BRK.B": "  ", "aapl": "Fake Apple", "brk-b": "Fake Class B"} {
		d, err := NewDetailService(m, srv.URL, srv.URL).Detail(ctx, code)
		if err != nil || d.StockName == nil || *d.StockName != want {
			t.Fatalf("%s: detail = %+v, %v", code, d, err)
		}
		c, err := NewChartService(m, noKeys{}, noCandles{}, srv.URL).Get(ctx, "u1", code, "1M")
		if err != nil || c.StockName == nil || *c.StockName != want {
			t.Fatalf("%s: chart = %+v, %v", code, c, err)
		}
	}
	/* no name at all: Yahoo's is taken */
	yahoo := fakeMarkets(t)
	defer yahoo.Close()
	nameless := masters{"AAPL": {StockCode: "AAPL", NameKr: p(""), NameEn: p(" "), Country: p("US")}}
	c, err := NewChartService(nameless, noKeys{}, noCandles{}, yahoo.URL).Get(ctx, "u1", "aapl", "1W")
	if err != nil || c.StockName == nil || *c.StockName != "Apple" {
		t.Fatalf("nameless chart = %+v, %v", c, err)
	}
	/* and the code when Yahoo has none either */
	d, err := NewDetailService(nameless, srv.URL, srv.URL).Detail(ctx, "aapl")
	if err != nil || d.StockName == nil || *d.StockName != "aapl" {
		t.Fatalf("nameless detail = %+v, %v", d, err)
	}
}

func TestTheCodeAsWrittenIsLookedUpFirst(t *testing.T) {
	m := masters{
		"ABC-D": {StockCode: "ABC-D", NameEn: p("As written")},
		"ABC.D": {StockCode: "ABC.D", NameEn: p("Master form")},
	}
	got, _, _, err := lookup(context.Background(), m, "ABC-D")
	if err != nil || got != m["ABC-D"] {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestConfirmedStockTypeIsWrittenUnderTheMastersCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/realtime" {
			w.WriteHeader(404)
			return
		}
		_, _ = w.Write([]byte(`{"result":{"areas":[{"datas":[{"nv":10000,"sv":9900,"nav":10010}]}]}}`))
	}))
	defer srv.Close()
	m := masters{"0101N0": {StockCode: "0101N0", Country: p("KR"), StockType: p("STOCK")}}
	if _, err := NewDetailService(m, srv.URL, srv.URL).Detail(context.Background(), "0101n0"); err != nil {
		t.Fatal(err)
	}
	if got := *m["0101N0"].StockType; got != "ETF" {
		t.Fatalf("stock type = %s", got)
	}
}

func TestResolveZone(t *testing.T) {
	for in, want := range map[string]string{"": "Asia/Seoul", "Local": "Asia/Seoul", "Nowhere/City": "Asia/Seoul", "America/New_York": "America/New_York"} {
		v := in
		if got := ResolveZone(&v).String(); got != want {
			t.Errorf("%q = %s", in, got)
		}
	}
	if ResolveZone(nil).String() != "Asia/Seoul" {
		t.Error("nil")
	}
}

func TestManualSyncIsForAdmins(t *testing.T) {
	asked := make(chan string, 6)
	lists := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- r.URL.Path
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer lists.Close()
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	NewHandler(context.Background(), NewSyncer(nil, lists.URL, lists.URL), nil, nil).Routes(r)
	post := func(role string) (int, string) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/invest/stocks/sync", nil)
		if role != "" {
			req.Header.Set(authheader.HeaderUserID, "01TESTUSER0000000000000000")
			req.Header.Set(authheader.HeaderUserRole, role)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	if code, body := post(""); code != http.StatusUnauthorized || !strings.Contains(body, `"COMMON401"`) {
		t.Fatalf("anonymous: %d %s", code, body)
	}
	if code, body := post(authheader.RoleUser); code != http.StatusForbidden || !strings.Contains(body, `"COMMON403"`) {
		t.Fatalf("user: %d %s", code, body)
	}
	if code, body := post(authheader.RoleAdmin); code != http.StatusOK {
		t.Fatalf("admin: %d %s", code, body)
	}
	/* the admin's request asks for the three lists */
	for range 3 {
		select {
		case <-asked:
		case <-time.After(10 * time.Second):
			t.Fatal("the sync did not ask for its lists")
		}
	}
}

func TestSearchAddsTheStoredFormAfterWhatWasTyped(t *testing.T) {
	codes := func(list []Master) string {
		var out []string
		for _, m := range list {
			out = append(out, m.StockCode)
		}
		return strings.Join(out, " ")
	}
	rows := func(codes ...string) (out []Master) {
		for _, c := range codes {
			out = append(out, Master{StockCode: c})
		}
		return out
	}
	if got := codes(addNew(rows("ZZZ", "FAKE.B"), rows("FAKE.B", "FAKE.BA"))); got != "ZZZ FAKE.B FAKE.BA" {
		t.Errorf("got %s", got)
	}
	if got := codes(addNew(nil, rows("FAKE.B"))); got != "FAKE.B" {
		t.Errorf("got %s", got)
	}
	full := make([]Master, searchMax)
	if got := addNew(full, rows("FAKE.B")); len(got) != searchMax {
		t.Errorf("%d rows, want %d at most", len(got), searchMax)
	}
}

func TestSearchTakesUpTo150Characters(t *testing.T) {
	/* a Korean letter is three bytes: characters are counted */
	korean, latin := strings.Repeat("가", 150), strings.Repeat("a", 150)
	for _, q := range []string{korean, latin, "  " + korean + " ", "a"} {
		if got, err := searchText(q); err != nil || got != strings.TrimSpace(q) {
			t.Errorf("%q: %q, %v", q, got, err)
		}
	}
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	/* no repository: a query that is too long must not get that far, and a blank one never did */
	NewHandler(context.Background(), NewSyncer(nil, "", ""), nil, nil).Routes(r)
	for _, c := range []struct {
		q, body string
		status  int
	}{
		{korean + "가", "검색어는 150자까지 적을 수 있어요.", http.StatusBadRequest},
		{latin + "a", "검색어는 150자까지 적을 수 있어요.", http.StatusBadRequest},
		{strings.Repeat(" ", 160), `[]`, http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/invest/stocks/search?q="+url.QueryEscape(c.q), nil)
		req.Header.Set(authheader.HeaderUserID, "01TESTUSER0000000000000000")
		req.Header.Set(authheader.HeaderUserRole, authheader.RoleUser)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.body) || c.status != http.StatusOK && !strings.Contains(w.Body.String(), "COMMON400") {
			t.Errorf("%d characters: %d %s", len([]rune(c.q)), w.Code, w.Body)
		}
	}
}

func TestRefusedManualSyncAsksForNothing(t *testing.T) {
	asked := make(chan string, 6)
	lists := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- r.URL.Path
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer lists.Close()
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	NewHandler(context.Background(), NewSyncer(nil, lists.URL, lists.URL), nil, nil).Routes(r)
	for role, want := range map[string]int{"": http.StatusUnauthorized, authheader.RoleUser: http.StatusForbidden} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/invest/stocks/sync", nil)
		if role != "" {
			req.Header.Set(authheader.HeaderUserID, "01TESTUSER0000000000000000")
			req.Header.Set(authheader.HeaderUserRole, role)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("role %q: %d, want %d", role, w.Code, want)
		}
	}
	/* a sync runs behind the answer, so give one that should not be there time to ask */
	select {
	case path := <-asked:
		t.Fatalf("a refused request asked for %s", path)
	case <-time.After(500 * time.Millisecond):
	}
}
