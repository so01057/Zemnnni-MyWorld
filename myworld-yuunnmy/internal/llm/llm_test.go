package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
)

/*
TestMain turns the test binary into a fake claude CLI when YUUNNMY_FAKE_CLAUDE is set: the CLI
backend runs os.Args[0] with that variable in its environment. The fake writes what it was given
(arguments, stdin, environment, working folder) to YUUNNMY_FAKE_CLAUDE_RECORD and answers by mode.
*/
func TestMain(m *testing.M) {
	if mode := os.Getenv("YUUNNMY_FAKE_CLAUDE"); mode != "" {
		os.Exit(fakeClaude(mode))
	}
	os.Exit(m.Run())
}

func fakeClaude(mode string) int {
	in, _ := io.ReadAll(os.Stdin)
	wd, _ := os.Getwd()
	if p := os.Getenv("YUUNNMY_FAKE_CLAUDE_RECORD"); p != "" {
		rec, _ := json.Marshal(map[string]any{"args": os.Args[1:], "stdin": string(in), "env": os.Environ(), "dir": wd})
		_ = os.WriteFile(p, rec, 0o600)
	}
	switch mode {
	case "ok":
		fmt.Print(`{"type":"result","subtype":"success","is_error":false,"result":"CLI 답","usage":{"input_tokens":7,"output_tokens":3,"cache_read_input_tokens":2}}`)
		return 0
	case "slow":
		if d := os.Getenv("YUUNNMY_FAKE_CLAUDE_SLEEP_MS"); d != "" {
			var ms int
			_, _ = fmt.Sscan(d, &ms)
			time.Sleep(time.Duration(ms) * time.Millisecond)
		}
		fmt.Print(`{"type":"result","subtype":"success","is_error":false,"result":"느린 답","usage":{"input_tokens":1,"output_tokens":1}}`)
		return 0
	case "error":
		fmt.Print(`{"type":"result","subtype":"error_during_execution","is_error":true,"result":"인증 실패 tok-test-cli"}`)
		return 1
	}
	fmt.Fprint(os.Stderr, "boom")
	return 2
}

/* memStore is the call log in memory with the same limit rule as the repository. */
type memStore struct {
	mu    sync.Mutex
	calls map[string]*memCall
	order []string
}

type memCall struct {
	Call
	status   string
	in, out  int
	message  *string
	finished bool
}

func newMemStore() *memStore { return &memStore{calls: map[string]*memCall{}} }

func (s *memStore) Reserve(_ context.Context, c Call, limit int, dayStart time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	used := 0
	for _, x := range s.calls {
		if !x.CreatedAt.Before(dayStart) {
			used++
		}
	}
	if used >= limit {
		return false, nil
	}
	s.calls[c.ID] = &memCall{Call: c, status: CallRunning}
	s.order = append(s.order, c.ID)
	return true, nil
}

func (s *memStore) Finish(_ context.Context, id, status, model string, in, out int, message *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	x := s.calls[id]
	x.status, x.Model, x.in, x.out, x.message, x.finished = status, model, in, out, message, true
	return nil
}

func (s *memStore) Usage(_ context.Context, dayStart time.Time) ([]BackendUsage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	by := map[string]*BackendUsage{}
	for _, x := range s.calls {
		if x.CreatedAt.Before(dayStart) {
			continue
		}
		u := by[x.Backend]
		if u == nil {
			u = &BackendUsage{Backend: x.Backend}
			by[x.Backend] = u
		}
		u.Calls++
		if x.status == CallFailed {
			u.Failed++
		}
		u.InputTokens += int64(x.in)
		u.OutputTokens += int64(x.out)
	}
	var out []BackendUsage
	for _, u := range by {
		out = append(out, *u)
	}
	return out, nil
}

func (s *memStore) list() []memCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]memCall, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, *s.calls[id])
	}
	return out
}

const (
	testKey   = "sk-ant-test-secret-key"
	testToken = "tok-test-cli"
)

/* fakeAnthropic answers /v1/messages with the status and body the test sets. */
type fakeAnthropic struct {
	*httptest.Server
	status atomic.Int64
	body   atomic.Value
	hits   atomic.Int64
	last   atomic.Value
	/* retryAfter is the retry-after header of non-200 answers; empty sends none. */
	retryAfter atomic.Value
	/* then, when set, answers every call after the first with 200: a rate limit that passes. */
	recoverAfterFirst atomic.Bool
}

func newFakeAnthropic(t *testing.T) *fakeAnthropic {
	f := &fakeAnthropic{}
	f.ok()
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != testKey || r.Header.Get("anthropic-version") == "" {
			http.Error(w, `{"type":"error","error":{"type":"authentication_error","message":"bad"}}`, http.StatusUnauthorized)
			return
		}
		b, _ := io.ReadAll(r.Body)
		f.last.Store(string(b))
		w.Header().Set("Content-Type", "application/json")
		status, body := int(f.status.Load()), f.body.Load().(string)
		if f.recoverAfterFirst.Load() && f.hits.Load() > 1 {
			status, body = http.StatusOK, okBody
		}
		if ra, _ := f.retryAfter.Load().(string); ra != "" && status != http.StatusOK {
			w.Header().Set("retry-after", ra)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(f.Close)
	return f
}

const okBody = `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5",
		"content":[{"type":"thinking","thinking":""},{"type":"text","text":"API 답"}],"stop_reason":"end_turn",
		"usage":{"input_tokens":11,"output_tokens":5}}`

func (f *fakeAnthropic) ok() {
	f.set(http.StatusOK, okBody)
}

func (f *fakeAnthropic) set(status int, body string) {
	f.status.Store(int64(status))
	f.body.Store(body)
}

func errBody(typ, msg string) string {
	return fmt.Sprintf(`{"type":"error","error":{"type":%q,"message":%q},"request_id":"req_1"}`, typ, msg)
}

type setup struct {
	client *Client
	store  *memStore
	api    *fakeAnthropic
	record string
	/* waits are the pauses the client asked for before a rate-limit retry. None really sleeps. */
	waits *[]time.Duration
}

func newSetup(t *testing.T, mode, key, cliMode string, limit int) setup {
	t.Helper()
	api := newFakeAnthropic(t)
	store := newMemStore()
	c := New(platform.LLMConfig{Mode: mode, APIKey: key, APIBaseURL: api.URL, CLIPath: os.Args[0], CLIToken: testToken,
		DailyLimit: limit}, store)
	record := filepath.Join(t.TempDir(), "record.json")
	c.cli.(*cliBackend).extraEnv = []string{"YUUNNMY_FAKE_CLAUDE=" + cliMode, "YUUNNMY_FAKE_CLAUDE_RECORD=" + record}
	waits := &[]time.Duration{}
	c.sleep = func(ctx context.Context, d time.Duration) error {
		*waits = append(*waits, d)
		return ctx.Err()
	}
	return setup{client: c, store: store, api: api, record: record, waits: waits}
}

func req() Request {
	return Request{Feature: "test.feature", System: "시스템 문구", Prompt: "프롬프트 본문"}
}

func TestAPIBackendAnswers(t *testing.T) {
	s := newSetup(t, ModeAPIThenCLI, testKey, "ok", 50)
	res, err := s.client.Generate(context.Background(), req())
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "API 답" || res.Backend != BackendAPI || res.Model != "claude-sonnet-5-5" || res.InputTokens != 11 || res.OutputTokens != 5 {
		t.Fatalf("result = %+v", res)
	}
	var sent map[string]any
	_ = json.Unmarshal([]byte(s.api.last.Load().(string)), &sent)
	if sent["model"] != "claude-sonnet-5-5" || sent["system"] != "시스템 문구" || sent["max_tokens"] != float64(DefaultMaxTokens) {
		t.Fatalf("sent = %v", sent)
	}
	calls := s.store.list()
	if len(calls) != 1 || calls[0].Backend != BackendAPI || calls[0].status != CallDone || calls[0].in != 11 || calls[0].Feature != "test.feature" {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestFallbackToCLIAtOnceOnlyForMoney(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		body     string
		fallback bool
	}{
		{"spend cap", http.StatusTooManyRequests, `{"type":"error","error":{"type":"rate_limit_error","message":"cap","details":{"error_code":"enforced_spend_limit_reached"}}}`, true},
		{"spend limit message", http.StatusTooManyRequests, errBody("rate_limit_error", "You have reached your specified API usage limits (spend limit)."), true},
		{"billing", http.StatusPaymentRequired, errBody("billing_error", "payment problem"), true},
		{"credit balance", http.StatusBadRequest, errBody("invalid_request_error", "Your credit balance is too low to access the Anthropic API."), true},
		{"bad request", http.StatusBadRequest, errBody("invalid_request_error", "messages: roles must alternate"), false},
		{"overloaded", 529, errBody("overloaded_error", "Overloaded"), false},
		{"server error", http.StatusInternalServerError, errBody("api_error", "oops"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSetup(t, ModeAPIThenCLI, testKey, "ok", 50)
			s.api.set(tc.status, tc.body)
			res, err := s.client.Generate(context.Background(), req())
			calls := s.store.list()
			if len(*s.waits) != 0 {
				t.Fatalf("only a rate limit waits: %v", *s.waits)
			}
			if !tc.fallback {
				var ce *CallError
				if !errors.As(err, &ce) || ce.Status != tc.status || len(calls) != 1 || calls[0].status != CallFailed {
					t.Fatalf("err = %v, calls = %+v", err, calls)
				}
				return
			}
			if err != nil || res.Backend != BackendCLI || res.Text != "CLI 답" || res.InputTokens != 9 || res.OutputTokens != 3 {
				t.Fatalf("res = %+v, err = %v", res, err)
			}
			if len(calls) != 2 || calls[0].Backend != BackendAPI || calls[0].status != CallFailed ||
				calls[1].Backend != BackendCLI || calls[1].status != CallDone {
				t.Fatalf("calls = %+v", calls)
			}
		})
	}
}

func TestRateLimitWaitsOnceThenFallsBack(t *testing.T) {
	rate := errBody("rate_limit_error", "Number of request tokens has exceeded your per-minute rate limit")
	cases := []struct {
		name       string
		retryAfter string
		recovers   bool
		wait       time.Duration
	}{
		{"retry-after seconds, still limited", "7", false, 7 * time.Second},
		{"no header waits the default", "", false, DefaultRetryAfter},
		{"a long retry-after is capped", "3600", false, MaxRetryAfter},
		{"the second API try answers", "1", true, time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSetup(t, ModeAPIThenCLI, testKey, "ok", 50)
			s.api.set(http.StatusTooManyRequests, rate)
			s.api.retryAfter.Store(tc.retryAfter)
			s.api.recoverAfterFirst.Store(tc.recovers)
			res, err := s.client.Generate(context.Background(), req())
			if err != nil {
				t.Fatal(err)
			}
			if len(*s.waits) != 1 || (*s.waits)[0] != tc.wait {
				t.Fatalf("waits = %v, want one of %v", *s.waits, tc.wait)
			}
			calls := s.store.list()
			if tc.recovers {
				if res.Backend != BackendAPI || len(calls) != 2 || calls[0].status != CallFailed || calls[1].Backend != BackendAPI ||
					calls[1].status != CallDone || s.api.hits.Load() != 2 {
					t.Fatalf("res = %+v, calls = %+v", res, calls)
				}
				return
			}
			if res.Backend != BackendCLI || len(calls) != 3 || calls[0].Backend != BackendAPI || calls[1].Backend != BackendAPI ||
				calls[2].Backend != BackendCLI || calls[2].status != CallDone {
				t.Fatalf("res = %+v, calls = %+v", res, calls)
			}
		})
	}
}

func TestRateLimitWaitStopsWithTheContext(t *testing.T) {
	s := newSetup(t, ModeAPIThenCLI, testKey, "ok", 50)
	s.client.sleep = sleepCtx
	s.api.set(http.StatusTooManyRequests, errBody("rate_limit_error", "slow down"))
	s.api.retryAfter.Store("30")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := s.client.Generate(ctx, req()); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Fatalf("err = %v after %v", err, time.Since(start))
	}
}

func TestRetryAfter(t *testing.T) {
	if d := retryAfter("0"); d != 0 {
		t.Fatalf("0 = %v", d)
	}
	if d := retryAfter("soon"); d != DefaultRetryAfter {
		t.Fatalf("unreadable = %v", d)
	}
	if d := retryAfter(time.Now().Add(20 * time.Second).UTC().Format(http.TimeFormat)); d < 15*time.Second || d > 21*time.Second {
		t.Fatalf("date = %v", d)
	}
}

func TestReadyRefusesAModeThatCannotCall(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-claude-here")
	cases := []struct {
		name, mode, key, cli string
		want                 error
	}{
		{"api without a key", ModeAPI, "", os.Args[0], ErrNoAPIKey},
		{"api with a key", ModeAPI, testKey, missing, nil},
		{"cli without the executable", ModeCLI, testKey, missing, ErrNoCLI},
		{"cli with the executable", ModeCLI, "", os.Args[0], nil},
		{"api-then-cli with neither", ModeAPIThenCLI, "", missing, ErrNotConfigured},
		{"api-then-cli with a key only", ModeAPIThenCLI, testKey, missing, nil},
		{"api-then-cli with the CLI only", ModeAPIThenCLI, "", os.Args[0], nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := New(platform.LLMConfig{Mode: tc.mode, APIKey: tc.key, CLIPath: tc.cli, DailyLimit: 5}, newMemStore())
			err := c.Ready()
			if !errors.Is(err, tc.want) {
				t.Fatalf("Ready = %v, want %v", err, tc.want)
			}
			var re *response.Error
			if tc.want != nil && (!errors.As(err, &re) || re.Status != http.StatusServiceUnavailable || re.Code != "LLM002") {
				t.Fatalf("Ready = %v", err)
			}
		})
	}
}

func TestNoKeyGoesStraightToCLI(t *testing.T) {
	s := newSetup(t, ModeAPIThenCLI, "", "ok", 50)
	res, err := s.client.Generate(context.Background(), req())
	if err != nil || res.Backend != BackendCLI || s.api.hits.Load() != 0 {
		t.Fatalf("res = %+v, err = %v, api hits %d", res, err, s.api.hits.Load())
	}
}

func TestModesUseOnlyTheirBackend(t *testing.T) {
	s := newSetup(t, ModeAPI, testKey, "ok", 50)
	s.api.set(http.StatusTooManyRequests, errBody("rate_limit_error", "slow down"))
	if _, err := s.client.Generate(context.Background(), req()); err == nil || len(s.store.list()) != 1 {
		t.Fatalf("api mode must not fall back: %v", err)
	}
	s = newSetup(t, ModeAPI, "", "ok", 50)
	if _, err := s.client.Generate(context.Background(), req()); !errors.Is(err, ErrNoAPIKey) {
		t.Fatalf("api mode without a key = %v", err)
	}
	s = newSetup(t, ModeCLI, testKey, "ok", 50)
	if res, err := s.client.Generate(context.Background(), req()); err != nil || res.Backend != BackendCLI || s.api.hits.Load() != 0 {
		t.Fatalf("cli mode = %+v, %v", res, err)
	}
}

func TestDailyLimitRefusesWithLLM001(t *testing.T) {
	s := newSetup(t, ModeAPIThenCLI, testKey, "ok", 2)
	for range 2 {
		if _, err := s.client.Generate(context.Background(), req()); err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.client.Generate(context.Background(), req())
	var re *response.Error
	if !errors.As(err, &re) || re.Code != "LLM001" || re.Status != http.StatusTooManyRequests || s.api.hits.Load() != 2 {
		t.Fatalf("third call = %v, api hits %d", err, s.api.hits.Load())
	}
	/* A new Korean day starts a new count. */
	s.client.now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	if _, err := s.client.Generate(context.Background(), req()); err != nil {
		t.Fatalf("next day = %v", err)
	}
	u, _ := s.client.Usage(context.Background())
	if u.Used != 1 || u.Remaining != 1 || u.Limit != 2 {
		t.Fatalf("usage next day = %+v", u)
	}
}

func TestFallbackCountsAgainstTheLimit(t *testing.T) {
	s := newSetup(t, ModeAPIThenCLI, testKey, "ok", 1)
	s.api.set(http.StatusPaymentRequired, errBody("billing_error", "payment problem"))
	_, err := s.client.Generate(context.Background(), req())
	if !errors.Is(err, ErrDailyLimit) {
		t.Fatalf("the CLI retry must need a call of its own: %v", err)
	}
}

func TestDayStartIsKoreanMidnight(t *testing.T) {
	/* 2026-12-16 15:30 UTC is 2026-12-17 00:30 in Korea. */
	got := DayStart(time.Date(2026, 12, 16, 15, 30, 0, 0, time.UTC))
	if want := time.Date(2026, 12, 17, 0, 0, 0, 0, KST); !got.Equal(want) {
		t.Fatalf("DayStart = %v, want %v", got, want)
	}
}

func TestUsageSumsBackends(t *testing.T) {
	s := newSetup(t, ModeAPIThenCLI, testKey, "ok", 10)
	_, _ = s.client.Generate(context.Background(), req())
	s.api.set(http.StatusPaymentRequired, errBody("billing_error", "payment problem"))
	_, _ = s.client.Generate(context.Background(), req())
	u, err := s.client.Usage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if u.Used != 3 || u.Remaining != 7 || u.InputTokens != 20 || u.OutputTokens != 8 || len(u.Backends) != 2 ||
		u.Backends[0].Calls != 2 || u.Backends[0].Failed != 1 || u.Backends[1].Calls != 1 || !u.APIKeyConfigured || !u.CLITokenConfigured {
		t.Fatalf("usage = %+v", u)
	}
	b, _ := json.Marshal(u)
	if strings.Contains(string(b), testKey) || strings.Contains(string(b), testToken) {
		t.Fatalf("usage leaks a secret: %s", b)
	}
}

func TestCLIRunsWithoutToolsInAnEmptyFolder(t *testing.T) {
	t.Setenv("YUUNNMY_ANTHROPIC_API_KEY", testKey)
	t.Setenv("ANTHROPIC_API_KEY", testKey)
	s := newSetup(t, ModeCLI, testKey, "ok", 50)
	if _, err := s.client.Generate(context.Background(), Request{Feature: "f", System: "sys", Prompt: "표준 입력으로", Model: "claude-opus-5-5"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(s.record)
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Args  []string `json:"args"`
		Stdin string   `json:"stdin"`
		Env   []string `json:"env"`
		Dir   string   `json:"dir"`
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	args := strings.Join(rec.Args, "\x00")
	for _, want := range []string{"-p", "--output-format\x00json", "--tools\x00\x00", "--strict-mcp-config", "--disable-slash-commands",
		"--permission-mode\x00dontAsk", "--permission-prompts\x00none", "--no-session-persistence", "--model\x00claude-opus-5-5",
		"--system-prompt\x00sys"} {
		if !strings.Contains(args+"\x00", want) {
			t.Fatalf("args %q miss %q", rec.Args, want)
		}
	}
	if rec.Stdin != "표준 입력으로" || strings.Contains(args, "표준 입력으로") {
		t.Fatalf("the prompt must go through stdin only: stdin %q args %q", rec.Stdin, rec.Args)
	}
	if !strings.Contains(filepath.Base(rec.Dir), "yuunnmy-claude-") {
		t.Fatalf("dir = %q", rec.Dir)
	}
	if _, err := os.Stat(rec.Dir); !os.IsNotExist(err) {
		t.Fatalf("the run folder must be removed: %v", err)
	}
	env := strings.Join(rec.Env, "\n")
	if strings.Contains(env, testKey) || !strings.Contains(env, "CLAUDE_CODE_OAUTH_TOKEN="+testToken) {
		t.Fatalf("CLI env must hold the OAuth token and never the API key:\n%s", env)
	}
}

func TestCLIErrorsAreRecordedWithoutTheToken(t *testing.T) {
	s := newSetup(t, ModeCLI, "", "error", 50)
	_, err := s.client.Generate(context.Background(), req())
	if err == nil || strings.Contains(err.Error(), testToken) {
		t.Fatalf("err = %v", err)
	}
	calls := s.store.list()
	if len(calls) != 1 || calls[0].status != CallFailed || calls[0].message == nil ||
		strings.Contains(*calls[0].message, testToken) || !strings.Contains(*calls[0].message, "***") {
		t.Fatalf("calls = %+v", calls)
	}
	s = newSetup(t, ModeCLI, "", "crash", 50)
	if _, err := s.client.Generate(context.Background(), req()); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("crash = %v", err)
	}
}

func TestCLITimesOut(t *testing.T) {
	s := newSetup(t, ModeCLI, "", "slow", 50)
	cli := s.client.cli.(*cliBackend)
	cli.extraEnv = append(cli.extraEnv, "YUUNNMY_FAKE_CLAUDE_SLEEP_MS=5000")
	cli.timeout = 300 * time.Millisecond
	_, err := s.client.Generate(context.Background(), req())
	var ce *CallError
	if !errors.As(err, &ce) || ce.Type != "timeout" {
		t.Fatalf("err = %v", err)
	}
}

func TestCLIRunsOneAtATime(t *testing.T) {
	s := newSetup(t, ModeCLI, "", "slow", 50)
	cli := s.client.cli.(*cliBackend)
	cli.extraEnv = append(cli.extraEnv, "YUUNNMY_FAKE_CLAUDE_SLEEP_MS=300")
	var wg sync.WaitGroup
	start := time.Now()
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.client.Generate(context.Background(), req()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	/* Three 300 ms runs in a row take at least 900 ms; in parallel they would take about 300. */
	if d := time.Since(start); d < 900*time.Millisecond {
		t.Fatalf("three CLI runs took %v: they ran at the same time", d)
	}
}

func TestAPIKeyNeverInStoredErrors(t *testing.T) {
	s := newSetup(t, ModeAPI, testKey, "ok", 50)
	s.api.set(http.StatusBadRequest, errBody("invalid_request_error", "echo "+testKey))
	_, err := s.client.Generate(context.Background(), req())
	if err == nil || strings.Contains(err.Error(), testKey) {
		t.Fatalf("err = %v", err)
	}
	calls := s.store.list()
	if calls[0].message == nil || strings.Contains(*calls[0].message, testKey) {
		t.Fatalf("stored = %v", calls[0].message)
	}
}

func TestRefusalAndTruncationFail(t *testing.T) {
	s := newSetup(t, ModeAPIThenCLI, testKey, "ok", 50)
	s.api.set(http.StatusOK, `{"model":"m","content":[],"stop_reason":"refusal","usage":{"input_tokens":1,"output_tokens":0}}`)
	if _, err := s.client.Generate(context.Background(), req()); err == nil || len(s.store.list()) != 1 {
		t.Fatalf("refusal = %v", err)
	}
	s.api.set(http.StatusOK, `{"model":"m","content":[{"type":"text","text":"잘"}],"stop_reason":"max_tokens","usage":{}}`)
	if _, err := s.client.Generate(context.Background(), req()); err == nil {
		t.Fatal("a cut reply must fail")
	}
}

func TestRedact(t *testing.T) {
	if got := Redact("a blog-id b blog-id", "blog-id", "", "x"); got != "a *** b ***" {
		t.Fatalf("Redact = %q", got)
	}
}
