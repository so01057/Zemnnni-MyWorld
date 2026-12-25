package broker

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

/* refusingToss answers the token call with one fixed refusal and counts the calls */
type refusingToss struct {
	calls       atomic.Int32
	status      int
	contentType string
	body        string
}

func (s *refusingToss) client(t *testing.T) *TossClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.calls.Add(1)
		if s.contentType != "" {
			w.Header().Set("Content-Type", s.contentType)
		}
		w.WriteHeader(s.status)
		_, _ = w.Write([]byte(s.body))
	}))
	t.Cleanup(srv.Close)
	return NewTossClient(srv.URL, tossPaths())
}

/* logLines reads the captured JSON log and keeps the lines whose msg contains part */
func logLines(t *testing.T, log, part string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(log), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", line)
		}
		if msg, _ := m["msg"].(string); strings.Contains(msg, part) {
			out = append(out, m)
		}
	}
	return out
}

func TestTossTokenRefusalLogsTheReasonNotTheBody(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		contentType string
		body        string
		wantType    string
		wantCode    string
		wantMessage string
	}{
		{"403 json", 403, "application/json;charset=UTF-8",
			`{"error":"access_denied","error_description":"body secret #4 not allowed"}`,
			"application/json", "access_denied", failMessages[failForbidden]},
		{"403 html", 403, "text/html; charset=utf-8", `<html><body>body secret #4 Forbidden</body></html>`,
			"text/html", "non-json", failMessages[failForbidden]},
		{"401 json", 401, "application/json",
			`{"error":"invalid_client","error_description":"Client authentication failed: body secret #4"}`,
			"application/json", "invalid_client", failMessages[FailAuth]},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buf := captureLog(t)
			s := &refusingToss{status: tc.status, contentType: tc.contentType, body: tc.body}
			_, err := s.client(t).FetchBalance(context.Background(), probeOne, probeTwo, nil)
			wantFail(t, err, FailAuth)
			if got := UserMessage(err); got != tc.wantMessage {
				t.Fatalf("user message = %q, want %q", got, tc.wantMessage)
			}
			lines := logLines(t, buf.String(), "증권사 호출 실패")
			if len(lines) != 1 {
				t.Fatalf("failure lines = %d:\n%s", len(lines), buf.String())
			}
			l := lines[0]
			if l["kind"] != "AUTH" || l["status"] != float64(tc.status) || l["contentType"] != tc.wantType ||
				l["bodyLen"] != float64(len(tc.body)) || l["code"] != tc.wantCode {
				t.Fatalf("line = %v", l)
			}
			wantLog(t, buf.String(), nil, []string{"body secret #4", "error_description", "Forbidden", "<html", probeOne, probeTwo})
		})
	}
}

func TestTossDataCallRefusalLogsTheNestedCode(t *testing.T) {
	buf := captureLog(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/oauth2/token":
			_, _ = w.Write([]byte(tossToken.body))
		case "/api/v1/exchange-rate":
			_, _ = w.Write([]byte(tossRate.body))
		default:
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"requestId":"REQ-SECRET-5","code":"ip-not-allowed","message":"body secret #4"}}`))
		}
	}))
	defer srv.Close()
	acct := fullAcct
	_, err := NewTossClient(srv.URL, tossPaths()).FetchBalance(context.Background(), probeOne, probeTwo, &acct)
	wantFail(t, err, FailAuth)
	if UserMessage(err) != failMessages[failForbidden] {
		t.Fatalf("user message = %q", UserMessage(err))
	}
	lines := logLines(t, buf.String(), "증권사 호출 실패")
	if len(lines) == 0 || lines[0]["code"] != "ip-not-allowed" || lines[0]["status"] != float64(403) {
		t.Fatalf("lines = %v", lines)
	}
	wantLog(t, buf.String(), nil, []string{"body secret #4", "REQ-SECRET-5", "TOKEN-SECRET-3", probeOne, probeTwo, fullAcct})
}

func TestErrorCode(t *testing.T) {
	cases := map[string]string{
		`{"error":"access_denied"}`:                         "access_denied",
		`{"error":{"code":"edge-blocked","message":"거절"}}`:  "edge-blocked",
		`{"code":"forbidden"}`:                              "forbidden",
		`{"errorCode":"E403"}`:                              "E403",
		`{"error_code":"EGW00103"}`:                         "EGW00103",
		`{"msg_cd":"EGW00123","msg1":"기간이 만료된 token 입니다."}`: "EGW00123",
		`{"error":"요청이 거절되었습니다"}`:                           "none",
		`{"error":"two words","code":"second"}`:             "second",
		`{"error":{"message":"no code"},"code":"outer"}`:    "outer",
		`{"message":"only text"}`:                           "none",
		`{"code":403}`:                                      "none",
		`{"code":"403"}`:                                    "none",
		`{"code":"40300123","errorCode":"E403"}`:            "E403",
		`{"code":"12-34_56"}`:                               "none",
		`{}`:                                                "none",
		`["access_denied"]`:                                 "non-json",
		`null`:                                              "non-json",
		`<html>`:                                            "non-json",
		``:                                                  "non-json",
	}
	for body, want := range cases {
		if got := errorCode(body); got != want {
			t.Errorf("errorCode(%q) = %q, want %q", body, got, want)
		}
	}
}

/* a code is kept up to 40 characters, and from 32 on only when it reads as words */
func TestCodeLikeKeepsCodesAndDropsWhatCouldBeAToken(t *testing.T) {
	keep := []string{
		"a", "E403", "invalid_client", "ip-not-allowed", "EGW00123", "deadbeef",
		strings.Repeat("a", 31),
		"unsupported_grant_type_for_client",
		"INVALID_CLIENT_CREDENTIALS_REJECTED",
		"account-" + strings.Repeat("x", 32),
	}
	drop := []string{
		"", "403", "0000", "two words", "line\nbreak", "한글",
		strings.Repeat("a", 32),
		strings.Repeat("a", 41),
		"too_long_" + strings.Repeat("x", 32),
		"0123456789abcdef0123456789abcdef",
		"0123456789ABCDEF0123456789ABCDEF01234567",
		"01234567-89ab-cdef-0123-456789abcdef",
		"deadbeef_deadbeef_deadbeef_deadbeef",
		"dGhpcyBpcyBub3QgYSByZWFsIHRva2Vu",
		"Zm9vYmFy_Zm9vYmFy-Zm9vYmFyZm9vYmFy",
		"abcdefghijklmnopqrstuvwxyz0123456789",
		"MiXeD_case_words_that_are_long_enough",
	}
	for _, s := range keep {
		if len(s) > 40 || !codeLike(s) {
			t.Errorf("codeLike(%q) = false, want true", s)
		}
	}
	for _, s := range drop {
		if codeLike(s) {
			t.Errorf("codeLike(%q) = true, want false", s)
		}
		body, _ := json.Marshal(map[string]string{"error": s})
		if got := errorCode(string(body)); got != "none" {
			t.Errorf("errorCode(%s) = %q, want none", body, got)
		}
	}
}

func TestMediaType(t *testing.T) {
	cases := map[string]string{
		"application/json;charset=UTF-8":         "application/json",
		"Text/HTML":                              "text/html",
		" application/problem+json ; q=1":        "application/problem+json",
		"application/vnd.api-v1.error+json":      "application/vnd.api-v1.error+json",
		"":                                       "other",
		"json":                                   "other",
		"/json":                                  "other",
		"text/":                                  "other",
		"text/plain/extra":                       "other",
		"text/plain secret words":                "other",
		"1text/plain":                            "other",
		"text/-plain":                            "other",
		"text/pl@in":                             "other",
		"application/" + strings.Repeat("a", 60): "other",
		strings.Repeat("a", 70):                  "other",
	}
	for in, want := range cases {
		if got := mediaType(in); got != want {
			t.Errorf("mediaType(%q) = %q, want %q", in, got, want)
		}
	}
}

/* whatever the body holds, a failure line carries no value of it but a code that passes codeLike */
func TestTossRefusalLogNeverRepeatsBodyValues(t *testing.T) {
	/* made-up values shaped like a key and a token, built here so that no such literal is in the source */
	const text, digits = "body secret #4", "5550100200"
	hexVal := strings.Repeat("0123456789abcdef", 2)
	b64Val := base64.RawURLEncoding.EncodeToString([]byte("this is not a real token"))
	bodies := []string{
		`{"error":"` + text + `","code":"` + hexVal + `","errorCode":"` + b64Val + `","error_code":"` + digits + `","msg_cd":"` + text + `"}`,
		`{"error":{"code":"` + b64Val + `","message":"` + text + `"},"code":"` + digits + `","requestId":"` + hexVal + `"}`,
		`{"code":"` + hexVal + `","message":"` + text + `","detail":"` + b64Val + ` ` + digits + `"}`,
		text + " " + hexVal + " " + b64Val + " " + digits,
	}
	for _, body := range bodies {
		buf := captureLog(t)
		s := &refusingToss{status: 403, contentType: "application/json; boundary=" + hexVal, body: body}
		_, err := s.client(t).FetchBalance(context.Background(), probeOne, probeTwo, nil)
		wantFail(t, err, FailAuth)
		lines := logLines(t, buf.String(), "증권사 호출 실패")
		if len(lines) != 1 {
			t.Fatalf("failure lines = %d:\n%s", len(lines), buf.String())
		}
		if code := lines[0]["code"]; code != "none" && code != "non-json" {
			t.Fatalf("code = %v for body %s", code, body)
		}
		if lines[0]["contentType"] != "application/json" || lines[0]["bodyLen"] != float64(len(body)) {
			t.Fatalf("line = %v", lines[0])
		}
		wantLog(t, buf.String()+err.Error()+UserMessage(err), nil,
			[]string{text, "secret", hexVal, b64Val, digits, "requestId", "boundary", probeOne, probeTwo})
	}
}

/* a refusal longer than 64KB is read up to 64KB, so its JSON no longer parses and nothing of it is kept */
func TestTossLongRefusalBodyIsCutAt64KB(t *testing.T) {
	buf := captureLog(t)
	body := `{"error":"access_denied","error_description":"` + strings.Repeat("body secret #4 ", 20000) + `"}`
	s := &refusingToss{status: 403, contentType: "application/json", body: body}
	_, err := s.client(t).FetchBalance(context.Background(), probeOne, probeTwo, nil)
	wantFail(t, err, FailAuth)
	lines := logLines(t, buf.String(), "증권사 호출 실패")
	if len(lines) != 1 || lines[0]["bodyLen"] != float64(httpx.FailBodyMax) || lines[0]["code"] != "non-json" ||
		lines[0]["status"] != float64(403) {
		t.Fatalf("lines = %v", lines)
	}
	if len(buf.String()) > 2000 {
		t.Fatalf("log grew to %d bytes", len(buf.String()))
	}
	wantLog(t, buf.String(), nil, []string{"body secret", "error_description", probeOne, probeTwo})
}

func TestTossRefusedKeyIsNotAskedAgainForAMinute(t *testing.T) {
	buf := captureLog(t)
	s := &refusingToss{status: 403, contentType: "application/json", body: `{"error":"access_denied"}`}
	c := s.client(t)
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	c.refused.now = func() time.Time { return now }
	ctx := context.Background()

	_, first := c.FetchBalance(ctx, probeOne, probeTwo, nil)
	wantFail(t, first, FailAuth)
	for i := 0; i < 5; i++ {
		now = now.Add(10 * time.Second)
		_, err := c.FetchBalance(ctx, probeOne, probeTwo, nil)
		if err != first {
			t.Fatalf("paused failure = %v, want the first one %v", err, first)
		}
		if UserMessage(err) != failMessages[failForbidden] {
			t.Fatalf("user message = %q", UserMessage(err))
		}
	}
	if res, _ := c.PlaceOrder(ctx, probeOne, probeTwo, nil, nil, nil, nil, 1, nil); res.Message != failMessages[failForbidden] {
		t.Fatalf("order = %+v", res)
	}
	if got := s.calls.Load(); got != 1 {
		t.Fatalf("token calls within 50 seconds = %d, want 1", got)
	}
	if n := len(logLines(t, buf.String(), "증권사 호출 실패")); n != 1 {
		t.Fatalf("failure lines = %d, want 1:\n%s", n, buf.String())
	}

	/* another secret for the same key is a new try */
	if _, err := c.FetchBalance(ctx, probeOne, "ANOTHER-SECRET", nil); err == first {
		t.Fatal("a changed secret got the paused failure")
	}
	if got := s.calls.Load(); got != 2 {
		t.Fatalf("token calls after a changed secret = %d, want 2", got)
	}

	now = now.Add(10 * time.Second)
	if _, err := c.FetchBalance(ctx, probeOne, probeTwo, nil); err == first {
		t.Fatal("the pause did not end after 60 seconds")
	}
	if got := s.calls.Load(); got != 3 {
		t.Fatalf("token calls after 60 seconds = %d, want 3", got)
	}
}

func TestTossPauseIsOnlyForRefusals(t *testing.T) {
	s := &refusingToss{status: 503}
	c := s.client(t)
	for i := 0; i < 3; i++ {
		_, err := c.FetchBalance(context.Background(), probeOne, probeTwo, nil)
		wantFail(t, err, FailUnavailable)
	}
	if got := s.calls.Load(); got != 3 {
		t.Fatalf("token calls = %d, want 3 (an unavailable broker is asked again)", got)
	}
}

func TestTossConcurrentRefusalAsksOnce(t *testing.T) {
	s := &refusingToss{status: 401, contentType: "application/json", body: `{"error":"invalid_client"}`}
	c := s.client(t)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.FetchBalance(context.Background(), probeOne, probeTwo, nil)
		}()
	}
	wg.Wait()
	if got := s.calls.Load(); got != 1 {
		t.Fatalf("token calls = %d, want 1", got)
	}
}

func TestTossSuccessAfterPauseIsCached(t *testing.T) {
	refuse := atomic.Bool{}
	refuse.Store(true)
	var tokenCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth2/token":
			tokenCalls.Add(1)
			if refuse.Load() {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte(tossToken.body))
		case "/api/v1/exchange-rate":
			_, _ = w.Write([]byte(tossRate.body))
		case "/api/v1/accounts":
			_, _ = w.Write([]byte(tossAccount.body))
		default:
			_, _ = w.Write([]byte(`{"result":{"marketValue":{"amount":{"krw":"1000","usd":"0"}},"items":[]}}`))
		}
	}))
	defer srv.Close()
	c := NewTossClient(srv.URL, tossPaths())
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	c.refused.now = func() time.Time { return now }
	ctx := context.Background()
	if _, err := c.FetchBalance(ctx, probeOne, probeTwo, nil); err == nil {
		t.Fatal("want a refusal")
	}
	refuse.Store(false)
	if _, err := c.FetchBalance(ctx, probeOne, probeTwo, nil); err == nil {
		t.Fatal("the pause must hold while the owner fixes the allowed IP")
	}
	now = now.Add(tossRefusalPause)
	for i := 0; i < 2; i++ {
		if _, err := c.FetchBalance(ctx, probeOne, probeTwo, nil); err != nil {
			t.Fatalf("after the pause: %v", err)
		}
	}
	if got := tokenCalls.Load(); got != 2 {
		t.Fatalf("token calls = %d, want 2", got)
	}
}

/* every broker call names the service and asks for JSON; none goes out as Go-http-client */
func TestBrokerCallsCarryUserAgentAndAccept(t *testing.T) {
	var mu sync.Mutex
	seen := map[string][2]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		mu.Lock()
		seen[r.Method+" "+r.URL.Path] = [2]string{r.Header.Get("User-Agent"), r.Header.Get("Accept")}
		mu.Unlock()
		switch r.URL.Path {
		case "/oauth2/token":
			_, _ = w.Write([]byte(`{"access_token":"T1","token":"T1","expires_in":3600,"expires_dt":"20991231235959","return_code":0}`))
		case "/oauth2/tokenP":
			_, _ = w.Write([]byte(kisToken.body))
		case "/api/v1/exchange-rate":
			_, _ = w.Write([]byte(tossRate.body))
		case "/api/v1/accounts":
			_, _ = w.Write([]byte(tossAccount.body))
		case "/api/v1/holdings":
			_, _ = w.Write([]byte(`{"result":{"marketValue":{"amount":{"krw":"1000","usd":"0"}},"items":[]}}`))
		case "/api/v1/transactions":
			_, _ = w.Write([]byte(`{"result":{"transactions":[],"nextCursor":null,"hasNext":false}}`))
		case "/api/v1/candles":
			_, _ = w.Write([]byte(`{"result":{"candles":[]}}`))
		default:
			_, _ = w.Write([]byte(`{"rt_cd":"0","return_code":0,"output1":[],"output2":[]}`))
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	acct := fullAcct
	toss := NewTossClient(srv.URL, tossPaths())
	if _, err := toss.FetchBalance(ctx, probeOne, probeTwo, nil); err != nil {
		t.Fatal(err)
	}
	_, _ = toss.FetchTransactions(ctx, probeOne, probeTwo, nil)
	_ = toss.FetchCandles(ctx, probeOne, probeTwo, "005930", "1d", 10, false, "KR")
	_, _ = NewKISClient(srv.URL).FetchBalance(ctx, probeOne, probeTwo, &acct)
	_, _ = NewKiwoomClient(srv.URL).FetchBalance(ctx, probeOne, probeTwo, &acct)

	for _, call := range []string{"POST /oauth2/token", "GET /api/v1/exchange-rate", "GET /api/v1/accounts", "GET /api/v1/holdings",
		"GET /api/v1/transactions", "GET /api/v1/candles", "POST /oauth2/tokenP"} {
		if _, ok := seen[call]; !ok {
			t.Errorf("no %s call was made", call)
		}
	}
	if len(seen) < 9 {
		t.Errorf("calls = %d, want the KIS and Kiwoom balance calls too: %v", len(seen), seen)
	}
	for call, h := range seen {
		if h[0] != httpx.UserAgent || h[1] != "application/json" {
			t.Errorf("%s: User-Agent=%q Accept=%q", call, h[0], h[1])
		}
	}
	if httpx.UserAgent != "myworld-invest/1.0" || strings.Contains(httpx.UserAgent, "Mozilla") {
		t.Errorf("User-Agent = %q", httpx.UserAgent)
	}
}
