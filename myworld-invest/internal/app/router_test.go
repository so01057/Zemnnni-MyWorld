package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/platform"
)

// These requests are answered before any database access, so they run without Postgres.
// The full flow against a database is in app_integration_test.go.
func TestRoutesAnswerLikeSpring(t *testing.T) {
	cipher, err := crypto.New("myworld-local-encryption-key-32b")
	if err != nil {
		t.Fatal(err)
	}
	cfg := platform.Load()
	cfg.Kakao.AppKey = ""
	s := Build(nil, cfg, cipher, &broker.Paths{})
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	Public(r, s)
	Mount(r, context.Background(), s)
	srv := httptest.NewServer(r)
	defer srv.Close()

	call := func(user bool, method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if user {
			req.Header.Set(authheader.HeaderUserID, "01TESTUSER0000000000000000")
			req.Header.Set(authheader.HeaderUserRole, "USER")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	for _, c := range []struct {
		user         bool
		method, path string
		body         string
		status       int
		contains     []string
	}{
		{false, "GET", "/api/v1/invest/broker-keys", "", 401, []string{`"code":"COMMON401"`}},
		/* taken away: these paths only take other methods now */
		{true, "GET", "/api/v1/invest/broker-keys/supported-brokers", "", 405, nil},
		{true, "GET", "/api/v1/invest/notification/settings/01TESTSETTING0000000000000/watchlist", "", 405, nil},
		{false, "POST", "/api/v1/invest/stocks/sync", "", 401, []string{`"code":"COMMON401"`}},
		{true, "POST", "/api/v1/invest/stocks/sync", "", 403, []string{`"code":"COMMON403"`}},
		{true, "POST", "/api/v1/invest/broker-keys", `{"brokerCode":"EBEST","appKey":"k","appSecret":"s"}`, 400,
			[]string{`"code":"INV015"`, "지금은 토스증권 키만 등록할 수 있습니다. 다른 증권사 종목은 직접 입력해 주세요."}},
		{true, "POST", "/api/v1/invest/broker-keys", `{"brokerCode":"KIWOOM","appKey":"k","appSecret":"s"}`, 400, []string{`"code":"INV015"`}},
		{true, "POST", "/api/v1/invest/broker-keys", `{"appKey":"k","appSecret":"s"}`, 400, []string{`"code":"INV015"`}},
		{false, "GET", "/api/v1/invest/broker-keys/01TESTKEY00000000000000000/accounts", "", 401, []string{`"code":"COMMON401"`}},
		{true, "POST", "/api/v1/invest/broker-keys", `{"brokerCode":{}}`, 400, []string{"요청 본문을 읽을 수 없습니다."}},
		{true, "GET", "/api/v1/invest/stocks/search", "", 400, []string{`"code":"COMMON400"`, "필수 요청 값이 없습니다: q"}},
		{true, "GET", "/api/v1/invest/stocks/search?q=%20", "", 200, []string{`"data":[]`}},
		{true, "GET", "/api/v1/invest/dashboard/stream?interval=abc", "", 400, []string{"요청 값의 형식이 올바르지 않습니다."}},
		{true, "POST", "/api/v1/invest/orders", "not json", 400, []string{"요청 본문을 읽을 수 없습니다."}},
		{true, "POST", "/api/v1/invest/notification/settings", `{"notifyTime":"25:00","active":"true"}`, 400,
			[]string{`"code":"INV010"`, "알림 시각은 HH:mm 형식(00:00~23:59)이어야 합니다: 25:00"}},
		{true, "GET", "/api/v1/invest/notification/kakao/auth-url", "", 503, []string{`"code":"INV008"`}},
		{false, "GET", "/api/v1/invest/notification/kakao/callback", "", 400, []string{"필수 요청 값이 없습니다: code"}},
		{false, "GET", "/api/v1/invest/notification/kakao/auth-url", "", 401, []string{`"code":"COMMON401"`}},
		{false, "POST", "/api/v1/invest/notification/kakao/disconnect", "", 401, []string{`"code":"COMMON401"`}},
		{false, "GET", "/api/v1/invest/notification/settings", "", 401, []string{`"code":"COMMON401"`}},
		{false, "GET", "/api/v1/invest/dividends", "", 401, []string{`"code":"COMMON401"`}},
		{false, "GET", "/api/v1/invest/dividends/summary", "", 401, []string{`"code":"COMMON401"`}},
		{true, "GET", "/api/v1/invest/dividends/summary?year=x", "", 400, []string{`"code":"INV026"`}},
		{true, "GET", "/api/v1/invest/dividends?cursor=x", "", 400, []string{`"code":"INV027"`}},
		{false, "GET", "/api/v1/invest/market/indicators", "", 401, []string{`"code":"COMMON401"`}},
		{false, "GET", "/api/v1/invest/manual-holdings", "", 401, []string{`"code":"COMMON401"`}},
		{false, "POST", "/api/v1/invest/manual-holdings", `{}`, 401, []string{`"code":"COMMON401"`}},
		{true, "POST", "/api/v1/invest/manual-holdings", `{"accountLabel":"키움","stockCode":"000001","quantity":0,"avgPrice":0}`, 400,
			[]string{`"code":"COMMON400"`, `"errors":{"avgPrice":"`, `"quantity":"`}},
		{true, "POST", "/api/v1/invest/manual-holdings", `{"quantity":{}}`, 400, []string{"요청 본문을 읽을 수 없습니다."}},
		{true, "POST", "/api/v1/invest/manual-holdings", `{"accountLabel":"키\u0000움","stockCode":"000001","quantity":1,"avgPrice":1,"memo":"a\u0007"}`, 400,
			[]string{`"accountLabel":"계좌 묶음 이름에는 제어 문자를 쓸 수 없습니다."`, `"memo":"메모에는 줄바꿈 말고 다른 제어 문자를 쓸 수 없습니다."`}},
		{true, "PUT", "/api/v1/invest/manual-holdings/01TESTROW%00", `{}`, 400, []string{`"code":"COMMON400"`, `"id":`}},
		{true, "DELETE", "/api/v1/invest/manual-holdings/%0A", "", 400, []string{`"code":"COMMON400"`, `"id":`}},
	} {
		status, body := call(c.user, c.method, c.path, c.body)
		if status != c.status {
			t.Errorf("%s %s = %d, want %d: %s", c.method, c.path, status, c.status, body)
			continue
		}
		for _, want := range c.contains {
			if !strings.Contains(body, want) {
				t.Errorf("%s %s: %q missing in %s", c.method, c.path, want, body)
			}
		}
	}
}

func TestNextWeekly(t *testing.T) {
	at := func(s string) string {
		return NextWeekly(mustTime(t, s), 1, 1).Format("2006-01-02 15:04 Mon")
	}
	for in, want := range map[string]string{
		"2026-12-11T10:00:00Z":      "2026-12-14 01:00 Mon",
		"2026-12-14T00:59:59Z":      "2026-12-14 01:00 Mon",
		"2026-12-14T01:00:00Z":      "2026-12-21 01:00 Mon",
		"2026-12-14T09:00:00+09:00": "2026-12-14 01:00 Mon",
	} {
		if got := at(in); got != want {
			t.Errorf("%s → %s, want %s", in, got, want)
		}
	}
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
