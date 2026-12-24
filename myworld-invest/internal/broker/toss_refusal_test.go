package broker

import (
	"context"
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
			`{"error":"access_denied","error_description":"BODY-SECRET-4 not allowed"}`,
			"application/json", "access_denied", failMessages[failForbidden]},
		{"403 html", 403, "text/html; charset=utf-8", `<html><body>BODY-SECRET-4 Forbidden</body></html>`,
			"text/html", "non-json", failMessages[failForbidden]},
		{"401 json", 401, "application/json",
			`{"error":"invalid_client","error_description":"Client authentication failed: BODY-SECRET-4"}`,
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
			wantLog(t, buf.String(), nil, []string{"BODY-SECRET-4", "error_description", "Forbidden", "<html", probeOne, probeTwo})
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
			_, _ = w.Write([]byte(`{"error":{"requestId":"REQ-SECRET-5","code":"ip-not-allowed","message":"BODY-SECRET-4"}}`))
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
	wantLog(t, buf.String(), nil, []string{"BODY-SECRET-4", "REQ-SECRET-5", "TOKEN-SECRET-3", probeOne, probeTwo, fullAcct})
}

func TestErrorCode(t *testing.T) {
	long := strings.Repeat("a", 80)
	cases := map[string]string{
		`{"error":"access_denied"}`:                         "access_denied",
		`{"error":{"code":"edge-blocked","message":"거절"}}`:  "edge-blocked",
		`{"code":"forbidden"}`:                              "forbidden",
		`{"errorCode":"E403"}`:                              "E403",
		`{"error_code":"EGW00103"}`:                         "EGW00103",
		`{"msg_cd":"EGW00123","msg1":"기간이 만료된 token 입니다."}`: "EGW00123",
		`{"error":"` + long + `"}`:                          long[:64],
		`{"error":"요청이 거절되었습니다"}`:                           "none",
		`{"error":"two words","code":"second"}`:             "second",
		`{"error":{"message":"no code"},"code":"outer"}`:    "outer",
		`{"message":"only text"}`:                           "none",
		`{"code":403}`:                                      "none",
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

func TestMediaType(t *testing.T) {
	cases := map[string]string{
		"application/json;charset=UTF-8": "application/json",
		"Text/HTML":                      "text/html",
		"application/problem+json":       "application/problem+json",
		"":                               "",
		"text/plain secret words":        "",
		strings.Repeat("a", 70):          "",
	}
	for in, want := range cases {
		if got := mediaType(in); got != want {
			t.Errorf("mediaType(%q) = %q, want %q", in, got, want)
		}
	}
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
		case "/api/v1/orders":
			_, _ = w.Write([]byte(`{"result":{"orders":[]}}`))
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
		"GET /api/v1/orders", "GET /api/v1/candles", "POST /oauth2/tokenP"} {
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
