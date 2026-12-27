package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/platform"
)

/* Every stock code, name, nickname, account, address and number here is made up. */
const (
	logKR, logUS         = "918273", "ZQXVW"
	logDownKR, logDownUS = "827364", "ZQXVJ"
	logUnknown           = "564738"
	logName              = "로그시험전자"
	logNameEn            = "Zqxvw Probe Inc"
	logNick, logNickDown = "로그시험별명", "로그시험둘째"
	logNewNick           = "로그시험새별명"
	logBundle            = "로그시험묶음"
	logLabel             = "로그시험브리핑"
	logAccount           = "77700912345"
	logMail              = "zq-probe@example.com"
	logRefusedMail       = "zq-reject@example.com"
	logQuantity          = 73519246
	logPrice             = 48213776
)

/* lockedLog collects the log lines that the handlers and their background work write. */
type lockedLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

/*
logOutside is Toss, Naver and Yahoo in one server. down 1 answers every data call with a 500 that
repeats the address asked, down 2 drops the connection, so that the error holds the address.
*/
type logOutside struct{ down atomic.Int32 }

func (o *logOutside) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch path {
	case "/oauth2/token":
		_ = r.ParseForm()
		_, _ = io.WriteString(w, `{"access_token":"token-of-`+r.Form.Get("client_id")+`","expires_in":3600}`)
		return
	case "/api/v1/accounts":
		_, _ = io.WriteString(w, `{"result":[{"accountSeq":1,"accountType":"BROKERAGE","accountNo":"`+logAccount+`"}]}`)
		return
	}
	switch o.down.Load() {
	case 1:
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, "failed: "+r.URL.String()+" "+logName+" "+logNick)
		return
	case 2:
		panic(http.ErrAbortHandler)
	}
	quantity, price := strconv.Itoa(logQuantity), strconv.Itoa(logPrice)
	switch {
	case path == "/api/v1/holdings":
		_, _ = io.WriteString(w, `{"result":{"totalPurchaseAmount":{"krw":"`+price+`"},"marketValue":{"amount":{"krw":"`+price+`"}},
			"profitLoss":{"amount":{"krw":"0"},"rate":"0"},"items":[{"symbol":"`+logKR+`","name":"`+logName+`","marketCountry":"KR",
			"currency":"KRW","quantity":"`+quantity+`","averagePurchasePrice":"`+price+`","lastPrice":"`+price+`",
			"marketValue":{"amount":"`+price+`","purchaseAmount":"`+price+`"},"profitLoss":{"amount":"0","rate":"0"}}]}}`)
	case path == "/v2/api/talk/memo/default/send":
		_, _ = io.WriteString(w, `{"result_code":0}`)
	case path == "/api/v1/transactions":
		_, _ = io.WriteString(w, `{"result":{"transactions":[`+
			itDividend(logKR, "2025-04-20", "KRW", price, "0", price, false)+`],"nextCursor":null,"hasNext":false}}`)
	case path == "/api/v1/exchange-rate":
		_, _ = io.WriteString(w, `{"result":{"rate":"1400"}}`)
	case path == "/api/v1/prices":
		var rows []string
		for _, code := range strings.Split(r.URL.Query().Get("symbols"), ",") {
			rows = append(rows, `{"symbol":"`+code+`","timestamp":null,"lastPrice":"`+price+`","currency":"KRW"}`)
		}
		_, _ = io.WriteString(w, `{"result":[`+strings.Join(rows, ",")+`]}`)
	case path == "/api/v1/candles":
		_, _ = io.WriteString(w, `{"result":{"candles":[{"timestamp":"2026-12-01T10:00:00+09:00","openPrice":"1","highPrice":"1",
			"lowPrice":"1","closePrice":"1","volume":"1"}],"nextBefore":null}}`)
	case path == "/api/realtime":
		_, _ = io.WriteString(w, `{"result":{"areas":[{"datas":[{"nv":1500,"sv":1400}]}]}}`)
	case strings.HasPrefix(path, "/v8/finance/chart/"):
		_, _ = io.WriteString(w, `{"chart":{"result":[{"meta":{"currency":"USD","regularMarketPrice":10},"timestamp":[1780000000],
			"indicators":{"quote":[{"open":[1],"high":[1],"low":[1],"close":[1],"volume":[1]}]}}]}}`)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

/* logMailServer is an SMTP server that refuses one address and repeats it in the refusal. */
func logMailServer(t *testing.T) (host, port string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	serve := func(conn net.Conn) {
		defer conn.Close()
		in := textproto.NewReader(bufio.NewReader(conn))
		say := func(line string) { _, _ = io.WriteString(conn, line+"\r\n") }
		say("220 fake")
		for {
			line, err := in.ReadLine()
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "RCPT") && strings.Contains(line, logRefusedMail):
				say("550 " + logRefusedMail + " rejected")
			case strings.HasPrefix(line, "DATA"):
				say("354 go on")
				if _, err := in.ReadDotBytes(); err != nil {
					return
				}
				say("250 ok")
			case strings.HasPrefix(line, "QUIT"):
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go serve(conn)
		}
	}()
	host, port, err = net.SplitHostPort(l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return host, port
}

/*
TestIntegrationLogsNameNoStockOrAccount calls the dashboard, the stock pages, the chart, the
dividends, the transactions, the stock search, the hand-written holdings, the notifications, an
order and the two schedulers (morning brief, dividend collection), each with an answer and with a
failure, and reads every line logged, DEBUG too: none may hold a stock, a nickname, an
account, an address or an amount. A new line that breaks the rule fails here.
*/
func TestIntegrationLogsNameNoStockOrAccount(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_invest_it_logs")

	logs := &lockedLog{}
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug,
		/* the time of a line is digits that could look like a made-up number */
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		}})))
	t.Cleanup(func() { slog.SetDefault(before) })

	paths, err := Prepare(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.New(testKey)
	if err != nil {
		t.Fatal(err)
	}
	for code, country := range map[string]string{logKR: "KR", logDownKR: "KR", logUS: "US", logDownUS: "US"} {
		if _, err := pool.Exec(ctx, `INSERT INTO inv_stock_master (stock_code, name_kr, name_en, country, stock_type, use_yn)
			VALUES ($1, $2, $3, $4, 'STOCK', 'Y')`, code, logName, logNameEn, country); err != nil {
			t.Fatal(err)
		}
	}
	outside := &logOutside{}
	fake := httptest.NewServer(outside)
	defer fake.Close()
	mailHost, mailPort := logMailServer(t)
	cfg := platform.Config{URLs: platform.URLs{Toss: fake.URL, KIS: fake.URL, Kiwoom: fake.URL, Yahoo: fake.URL, Naver: fake.URL,
		KIND: fake.URL, Nasdaq: fake.URL, KakaoAuth: fake.URL, KakaoAPI: fake.URL},
		Mail: platform.Mail{Host: mailHost, Port: mailPort, From: "noreply@example.com"}}
	services := Build(pool, cfg, cipher, paths)
	srv := httptest.NewServer(Router(ctx, guard, services))
	defer srv.Close()

	const first, second = "01ITLOGFIRST00000000000000", "01ITLOGSECOND0000000000000"
	/* want 0 takes any status */
	call := func(userID, method, path string, body any, want int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, srv.URL+"/api/v1/invest"+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(authheader.HeaderUserID, userID)
		req.Header.Set(authheader.HeaderUserRole, authheader.RoleUser)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if want != 0 && resp.StatusCode != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, resp.StatusCode, want, raw)
		}
		var out struct{ Data any }
		_ = json.Unmarshal(raw, &out)
		data, _ := out.Data.(map[string]any)
		return data
	}
	register := func(userID, appKey, nickname string) string {
		t.Helper()
		return call(userID, "POST", "/broker-keys", map[string]any{"brokerCode": "TOSS", "appKey": appKey, "appSecret": "made-up",
			"accountNo": "1", "nickname": nickname}, 200)["id"].(string)
	}
	stockPages := func(userID, code string) {
		t.Helper()
		call(userID, "GET", "/stocks/"+code+"/detail", nil, 200)
		call(userID, "GET", "/stocks/"+code+"/price", nil, 200)
		for _, period := range []string{"1D", "1W", "3M"} {
			call(userID, "GET", "/stocks/"+code+"/chart?period="+period, nil, 0)
		}
	}
	notify := func(userID, address, code, country string) {
		t.Helper()
		id := call(userID, "POST", "/notification/settings", map[string]any{"notifyTime": "08:30", "active": true,
			"emailEnabled": true, "emailAddress": address, "label": logLabel}, 200)["id"].(string)
		watch := "/notification/settings/" + id + "/watchlist"
		call(userID, "POST", watch, map[string]any{"stockCode": code, "stockName": logName, "country": country, "include": true}, 200)
		call(userID, "POST", "/notification/settings/"+id+"/test", nil, 200)
		call(userID, "DELETE", watch+"/nope", nil, 404)
	}
	/* the minute the settings of notify are due */
	briefTime := time.Date(2026, 12, 1, 8, 30, 0, 0, time.FixedZone("KST", 9*60*60))
	/* a Kakao connection with that stored access token, turned on in the user's settings */
	connectKakao := func(userID, rowID, stored string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO inv_user_kakao_auth (id, create_dt, kakao_access_token, kakao_token_expires_at, user_id)
			VALUES ($1, now(), $2, now() + interval '1 day', $3)`, rowID, stored, userID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE inv_notification_setting SET kakao_yn = 'Y' WHERE user_id = $1`, userID); err != nil {
			t.Fatal(err)
		}
	}
	ended, end := context.WithCancel(ctx)
	end()
	for _, id := range []string{first, second} {
		call(id, "POST", "/membership/join", nil, 200)
	}

	/* everything answers */
	key := register(first, "log-app-first", logNick)
	call(first, "PATCH", "/broker-keys/"+key+"/nickname", map[string]any{"nickname": logNewNick}, 200)
	holding := map[string]any{"accountLabel": logBundle, "stockCode": logUS, "quantity": logQuantity, "avgPrice": logPrice}
	row := call(first, "POST", "/manual-holdings", holding, 200)["id"].(string)
	call(first, "PUT", "/manual-holdings/"+row, holding, 200)
	call(first, "GET", "/dashboard", nil, 200)
	streamRound(t, srv.URL, authheader.User{ID: first, Role: authheader.RoleUser}, 1)
	stockPages(first, logKR)
	stockPages(first, logUS)
	call(first, "GET", "/transactions", nil, 200)
	call(first, "GET", "/stocks/search?q="+logName, nil, 200)
	services.Dividends.CollectAll(ctx)
	call(first, "GET", "/dividends", nil, 200)
	call(first, "GET", "/dividends/summary", nil, 200)
	call(first, "GET", "/dividends?stockCode="+logKR, nil, 200)
	notify(first, logMail, logKR, "KR")
	token, err := cipher.Encrypt("made-up")
	if err != nil {
		t.Fatal(err)
	}
	connectKakao(first, "01ITLOGKAKAOFIRST000000000", token)
	services.Scheduler.Tick(ctx, briefTime)
	order := map[string]any{"brokerKeyId": key, "stockCode": logKR, "orderType": "BUY", "quantity": logQuantity, "price": logPrice}
	call(first, "POST", "/orders", order, 200)

	/* refusals */
	call(first, "POST", "/manual-holdings", holding, 409)
	call(first, "POST", "/manual-holdings", map[string]any{"accountLabel": logBundle, "stockCode": logUnknown, "quantity": 1, "avgPrice": 1}, 400)
	call(first, "DELETE", "/manual-holdings/"+row, nil, 200)
	order["brokerKeyId"] = "nope"
	call(first, "POST", "/orders", order, 404)
	/* the database refuses the NUL: an error nobody planned for, on an address with the stock in it */
	call(first, "GET", "/stocks/"+logKR+"%00/chart", nil, 500)
	call(first, "GET", "/stocks/"+logUS+"%00/detail", nil, 500)
	call(first, "GET", "/stocks/search?q="+logName+"%00"+logName, nil, 500)
	call(first, "POST", "/notification/settings/"+logKR+"%00/test", nil, 500)
	services.Scheduler.Tick(ended, briefTime)
	services.Dividends.CollectAll(ended)

	/* the other servers answer 500, then drop the connection; other stocks, so that nothing kept
	   from above answers for them */
	register(second, "log-app-second", logNickDown)
	for _, mode := range []int32{1, 2} {
		outside.down.Store(mode)
		call(second, "POST", "/manual-holdings", map[string]any{"accountLabel": logBundle + strconv.Itoa(int(mode)),
			"stockCode": logDownUS, "quantity": logQuantity, "avgPrice": logPrice}, 200)
		call(second, "GET", "/dashboard", nil, 200)
		stockPages(second, logDownKR)
		stockPages(second, logDownUS)
		call(second, "GET", "/transactions", nil, 0)
		services.Dividends.CollectAll(ctx)
		call(second, "GET", "/dividends", nil, 200)
		notify(second, logRefusedMail, logDownKR, "KR")
		if mode == 1 {
			/* a stored token that does not decrypt */
			connectKakao(second, "01ITLOGKAKAOSECOND00000000", "not-encrypted")
		}
		services.Scheduler.Tick(ctx, briefTime)
	}

	out := logs.String()
	/* the flows did run and did write their lines, so that an empty log cannot pass */
	for _, line := range []string{
		"[BrokerKeyService] 브로커 키 등록", "[BrokerKeyService] 브로커 키 명칭 변경",
		"[DashboardService] 데이터 수집 완료", "[DashboardService] 데이터 수집 실패",
		"[TossInvestClient] 캔들 조회 완료", "[TossInvestClient] 캔들 조회 실패",
		"[StockChartService] 토스 공식 캔들 사용", "[StockChartService] Yahoo Finance 차트 조회 실패",
		"[StockDetailService] Naver API 호출 실패", "[StockDetailService] Yahoo Finance 호출 실패",
		"[DividendService] 배당 모으기 완료", "[DividendService] 배당 모으기 실패",
		"[ManualHoldingService] 직접 입력 종목 추가", "[NotificationSettingService] 알림별 종목 저장",
		"[EmailNotificationService] 이메일 발송 완료", "[EmailNotificationService] 이메일 발송 실패",
		"[OrderService] 주문 요청", "[InvestController] 처리하지 못한 오류",
		"[TransactionController] 거래내역 조회", `"step":"거래내역 조회"`, `"route":"/api/v1/invest/stocks/search"`,
		"[MorningBriefScheduler] 브리핑 발송 시작", "[MorningBriefScheduler] 대상 조회 실패",
		"[KakaoNotificationService] 카카오톡 발송 완료", "[MorningBriefScheduler] 카카오 발송 실패", `"error":"decrypt"`,
		"[DividendService] 배당을 모을 사용자 조회 실패", "[NotificationController] 테스트 발송 실패",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("no line %q was logged", line)
		}
	}
	secrets := []string{logKR, logUS, logDownKR, logDownUS, logUnknown, logName, logNameEn, logNick, logNickDown, logNewNick,
		logBundle, logLabel, logAccount, logMail, logRefusedMail, strconv.Itoa(logQuantity), strconv.Itoa(logPrice)}
	for _, line := range strings.Split(out, "\n") {
		upper := strings.ToUpper(line)
		for _, secret := range secrets {
			if strings.Contains(upper, strings.ToUpper(secret)) {
				t.Errorf("a log line holds %q: %s", secret, line)
			}
		}
	}
}
