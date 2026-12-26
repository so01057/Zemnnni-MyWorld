package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
)

/* Made-up secrets. The checks below grep logs, responses and tables for them. */
const (
	itKey    = "sk-ant-it-made-up-key"
	itToken  = "it-test-oauth-token"
	itBlogID = "it-made-up-blog-id"
)

/*
TestMain lets the test binary stand in for the claude CLI: the CLI backend runs os.Args[0] with
-p first, which no go test run ever does. The fake answers like claude -p --output-format json:
JSON traits for a batch, markdown for the merge.
*/
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "-p" {
		os.Exit(fakeClaudeCLI())
	}
	os.Exit(m.Run())
}

func fakeClaudeCLI() int {
	in, _ := io.ReadAll(os.Stdin)
	system := ""
	for i, a := range os.Args {
		if a == "--system-prompt" && i+1 < len(os.Args) {
			system = os.Args[i+1]
		}
	}
	text := itGuide
	if strings.Contains(system, "JSON 객체") {
		text = `{"endings":["해요체"],"emoji":["문단 끝에 하나"]}`
	}
	if d, ok := draftAnswer(system + string(in)); ok {
		text = d
	}
	fmt.Printf(`{"type":"result","subtype":"success","is_error":false,"result":%q,"usage":{"input_tokens":100,"output_tokens":20}}`, text)
	return 0
}

const itGuide = "## 글 구성 순서\n- 인사\n## 자주 쓰는 표현과 종결어미\n- 해요체\n## 이모지와 줄바꿈 습관\n- 과하지 않은 수준까지만\n" +
	"## 사진 배치 패턴\n- 두 장씩\n## 정렬·강조 습관\n- 가운데\n## 쓰지 않는 표현\n- 반말\n"

/*
fakeClaudeAPI is a made-up Messages API. It answers with the status the test sets; a non-200
status answers the monthly spend cap, which goes to the CLI at once. failNext queues answers
(status, retry-after, body) the next calls get before the normal one, for the rate-limit rules.
*/
type fakeClaudeAPI struct {
	*httptest.Server
	status   atomic.Int64
	hits     atomic.Int64
	mu       sync.Mutex
	failNext []fakeFailure
	/* bodies are every request body the fake got, in order. */
	bodies []string
	/* photoAnswer, when set, answers the photo analysis; otherwise it answers no photo. */
	photoAnswer func(body string) string
}

func (f *fakeClaudeAPI) analysis(body string) string {
	f.mu.Lock()
	answer := f.photoAnswer
	f.mu.Unlock()
	if answer == nil {
		return `{"photos":[]}`
	}
	return answer(body)
}

func (f *fakeClaudeAPI) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.bodies...)
}

type fakeFailure struct {
	status     int
	retryAfter string
	body       string
}

var (
	rateLimited = fakeFailure{http.StatusTooManyRequests, "0",
		`{"type":"error","error":{"type":"rate_limit_error","message":"made-up per-minute rate limit"}}`}
	spendCapped = fakeFailure{http.StatusTooManyRequests, "",
		`{"type":"error","error":{"type":"rate_limit_error","message":"made-up spend cap","details":{"error_code":"enforced_spend_limit_reached"}}}`}
)

func (f *fakeClaudeAPI) queue(fs ...fakeFailure) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failNext = append(f.failNext, fs...)
}

func (f *fakeClaudeAPI) next() *fakeFailure {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.failNext) == 0 {
		return nil
	}
	x := f.failNext[0]
	f.failNext = f.failNext[1:]
	return &x
}

func newFakeClaudeAPI(t *testing.T) *fakeClaudeAPI {
	f := &fakeClaudeAPI{}
	f.status.Store(http.StatusOK)
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.bodies = append(f.bodies, string(body))
		f.mu.Unlock()
		if r.Header.Get("x-api-key") != itKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		/* The photo analysis before a draft (T-40bk) is answered at once, outside the queued failures. */
		if strings.Contains(string(body), "사진을 미리 살펴보는 도우미") {
			writeSSE(w, fmt.Sprintf(`{"model":"model-from-api","content":[{"type":"text","text":%q}],"stop_reason":"end_turn",`+
				`"usage":{"input_tokens":40,"output_tokens":5}}`, f.analysis(string(body))))
			return
		}
		if x := f.next(); x != nil {
			w.Header().Set("Content-Type", "application/json")
			if x.retryAfter != "" {
				w.Header().Set("retry-after", x.retryAfter)
			}
			w.WriteHeader(x.status)
			_, _ = w.Write([]byte(x.body))
			return
		}
		switch st := int(f.status.Load()); st {
		case http.StatusOK:
			text := itGuide
			if strings.Contains(string(body), "JSON 객체") {
				text = `{"endings":["해요체"]}`
			}
			if d, ok := draftAnswer(string(body)); ok {
				text = d
			}
			if strings.Contains(string(body), `"web_search_20260318"`) {
				/* One made-up search that returns itWebPage, then the answer after it. */
				writeSSE(w, fmt.Sprintf(`{"model":"model-from-api","content":[`+
					`{"type":"server_tool_use","id":"srvtoolu_it","name":"web_search","input":{"query":"지어낸 위치 가게 지어낸동"}},`+
					`{"type":"web_search_tool_result","tool_use_id":"srvtoolu_it","content":[{"type":"web_search_result","url":%q,"title":"지어낸 페이지"}]},`+
					`{"type":"text","text":%q}],"stop_reason":"end_turn",`+
					`"usage":{"input_tokens":500,"output_tokens":30,"server_tool_use":{"web_search_requests":1}}}`, itWebPage, text))
				return
			}
			writeSSE(w, fmt.Sprintf(`{"model":"model-from-api","content":[{"type":"text","text":%q}],"stop_reason":"end_turn",`+
				`"usage":{"input_tokens":50,"output_tokens":10}}`, text))
		default:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(st)
			_, _ = w.Write([]byte(spendCapped.body))
		}
	}))
	t.Cleanup(f.Close)
	return f
}

/*
writeSSE answers a whole made-up message the way the streaming Messages API does: message_start with
the input counts, each block started (text arrives as one text_delta), message_delta with stop_reason
and the output counts, then message_stop.
*/
func writeSSE(w http.ResponseWriter, message string) {
	var m struct {
		Model      string            `json:"model"`
		Content    []json.RawMessage `json:"content"`
		StopReason string            `json:"stop_reason"`
		Usage      map[string]any    `json:"usage"`
	}
	if err := json.Unmarshal([]byte(message), &m); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(v map[string]any) {
		raw, _ := json.Marshal(v)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", v["type"], raw)
	}
	in := map[string]any{}
	for k, v := range m.Usage {
		if k != "output_tokens" && k != "server_tool_use" {
			in[k] = v
		}
	}
	send(map[string]any{"type": "message_start", "message": map[string]any{
		"model": m.Model, "content": []any{}, "stop_reason": nil, "usage": in}})
	for i, raw := range m.Content {
		var block map[string]any
		_ = json.Unmarshal(raw, &block)
		text, isText := block["text"].(string)
		if block["type"] == "text" && isText {
			block["text"] = ""
		}
		send(map[string]any{"type": "content_block_start", "index": i, "content_block": block})
		if block["type"] == "text" && isText {
			send(map[string]any{"type": "content_block_delta", "index": i,
				"delta": map[string]any{"type": "text_delta", "text": text}})
		}
		send(map[string]any{"type": "content_block_stop", "index": i})
	}
	out := map[string]any{"output_tokens": m.Usage["output_tokens"]}
	if st, ok := m.Usage["server_tool_use"]; ok {
		out["server_tool_use"] = st
	}
	send(map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": m.StopReason}, "usage": out})
	send(map[string]any{"type": "message_stop"})
}

/* captureLogs sends slog to a buffer until the test ends and returns a reader of it. */
func captureLogs(t *testing.T) func() string {
	var mu sync.Mutex
	var b strings.Builder
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return b.Write(p)
	}), nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		return b.String()
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func mustNotLeak(t *testing.T, where, text string, secrets ...string) {
	t.Helper()
	for _, s := range secrets {
		if strings.Contains(text, s) {
			t.Fatalf("%s leaks %q:\n%s", where, s, text)
		}
	}
}

func tableText(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(row_to_json(x)::text, E'\n'), '') FROM `+table+` x`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

/*
styleGuideFlow runs after the collection flow, so the database holds the made-up posts: 1001 is
GEMINI, 1002 and 1004 are UNKNOWN, and the default filter picks those two. The limit is 6 calls.
*/
func styleGuideFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, svc Service, base string, api *fakeClaudeAPI) {
	logs := captureLogs(t)
	call := caller(t, base)
	usage := featureCaller(t, base, "/llm")

	call(http.MethodPost, "/admin/style-guides", nil, "USER", http.StatusForbidden)
	call(http.MethodGet, "/admin/style-guides", nil, "", http.StatusUnauthorized)
	usage(http.MethodGet, "/admin/usage", nil, "USER", http.StatusForbidden)
	call(http.MethodPost, "/admin/style-guides", map[string]any{"batchSize": 0, "maxPosts": 9999}, "ADMIN", http.StatusBadRequest)
	call(http.MethodPost, "/admin/style-guides", map[string]string{"from": "2030-01-01"}, "ADMIN", http.StatusBadRequest)

	/* The API hit the spend cap: every call goes to the API, fails, and is sent again to the CLI at once. */
	api.status.Store(http.StatusTooManyRequests)
	var started struct {
		Data struct {
			RunID  string `json:"runId"`
			Status string `json:"status"`
		} `json:"data"`
	}
	decode(t, call(http.MethodPost, "/admin/style-guides", nil, "ADMIN", http.StatusCreated), &started)
	if started.Data.Status != "RUNNING" {
		t.Fatalf("start = %+v", started.Data)
	}
	svc.StyleGuide.Wait()

	var runs struct {
		Data []struct {
			RunID        string  `json:"runId"`
			Status       string  `json:"status"`
			PostCount    int     `json:"postCount"`
			BatchCount   int     `json:"batchCount"`
			DoneBatches  int     `json:"doneBatches"`
			GuideVersion *int    `json:"guideVersion"`
			Error        *string `json:"error"`
		} `json:"data"`
	}
	decode(t, call(http.MethodGet, "/admin/style-guide-runs", nil, "ADMIN", http.StatusOK), &runs)
	if r := runs.Data[0]; r.RunID != started.Data.RunID || r.Status != "DONE" || r.PostCount != 2 || r.BatchCount != 1 ||
		r.DoneBatches != 1 || r.GuideVersion == nil || *r.GuideVersion != 1 {
		t.Fatalf("run = %+v (error %v)", r, r.Error)
	}

	type guide struct {
		Version          int     `json:"version"`
		Status           string  `json:"status"`
		Content          string  `json:"content"`
		BasedOnPostCount int     `json:"basedOnPostCount"`
		ApprovedAt       *string `json:"approvedAt"`
		BatchSummaries   []struct {
			Backend string         `json:"backend"`
			Model   string         `json:"model"`
			Summary map[string]any `json:"summary"`
		} `json:"batchSummaries"`
		PostFilter struct {
			Sources []string `json:"sources"`
		} `json:"postFilter"`
	}
	var one struct {
		Data guide `json:"data"`
	}
	decode(t, call(http.MethodGet, "/admin/style-guides/1", nil, "ADMIN", http.StatusOK), &one)
	g := one.Data
	if g.Status != "DRAFT" || g.BasedOnPostCount != 2 || len(g.BatchSummaries) != 1 || g.BatchSummaries[0].Backend != "CLI" ||
		g.BatchSummaries[0].Model != "model-small" || g.BatchSummaries[0].Summary["endings"] == nil ||
		!strings.Contains(g.Content, "## 정렬·강조 습관\n\n- 가운데") || !strings.Contains(g.Content, "## 수치 요약\n\n- 대상 글 2개") ||
		strings.Join(g.PostFilter.Sources, ",") != "ORIGINAL,PIPELINE,UNKNOWN" {
		t.Fatalf("guide 1 = %+v", g)
	}

	type usageBody struct {
		Data llm.Usage `json:"data"`
	}
	var u usageBody
	decode(t, usage(http.MethodGet, "/admin/usage", nil, "ADMIN", http.StatusOK), &u)
	if u.Data.Used != 4 || u.Data.Remaining != 2 || u.Data.Limit != 6 || u.Data.Backends[0].Calls != 2 || u.Data.Backends[0].Failed != 2 ||
		u.Data.Backends[1].Calls != 2 || u.Data.Backends[1].InputTokens != 200 || u.Data.Mode != "api-then-cli" || !u.Data.APIKeyConfigured {
		t.Fatalf("usage = %+v", u.Data)
	}

	/* The API answers again: two calls, both on the API, and today's limit is used up. */
	api.status.Store(http.StatusOK)
	call(http.MethodPost, "/admin/style-guides", map[string]any{"source": "unknown", "batchSize": 5}, "ADMIN", http.StatusCreated)
	svc.StyleGuide.Wait()
	decode(t, call(http.MethodGet, "/admin/style-guides/2", nil, "ADMIN", http.StatusOK), &one)
	if one.Data.BatchSummaries[0].Backend != "API" || one.Data.BatchSummaries[0].Model != "model-from-api" {
		t.Fatalf("guide 2 = %+v", one.Data)
	}
	if !strings.Contains(call(http.MethodPost, "/admin/style-guides", nil, "ADMIN", http.StatusTooManyRequests), "REVIEW008") {
		t.Fatal("a generation that needs more calls than are left must answer REVIEW008")
	}
	_, err := svc.LLM.Generate(ctx, llm.Request{Feature: "it", Prompt: "x"})
	if !errors.Is(err, llm.ErrDailyLimit) {
		t.Fatalf("seventh call = %v", err)
	}
	decode(t, usage(http.MethodGet, "/admin/usage", nil, "ADMIN", http.StatusOK), &u)
	if u.Data.Used != 6 || u.Data.Remaining != 0 {
		t.Fatalf("usage after = %+v", u.Data)
	}

	/* Edit a DRAFT, approve, approve another: one APPROVED, the old one SUPERSEDED with its approved_at. */
	call(http.MethodPut, "/admin/style-guides/1", map[string]string{"content": " "}, "ADMIN", http.StatusBadRequest)
	decode(t, call(http.MethodPut, "/admin/style-guides/1", map[string]string{"content": "## 글 구성 순서\n- 고침"}, "ADMIN", http.StatusOK), &one)
	if one.Data.Content != "## 글 구성 순서\n- 고침\n" {
		t.Fatalf("edit = %q", one.Data.Content)
	}
	decode(t, call(http.MethodPost, "/admin/style-guides/1/approve", nil, "ADMIN", http.StatusOK), &one)
	if one.Data.Status != "APPROVED" || one.Data.ApprovedAt == nil {
		t.Fatalf("approve 1 = %+v", one.Data)
	}
	firstApproved := *one.Data.ApprovedAt
	if !strings.Contains(call(http.MethodPut, "/admin/style-guides/1", map[string]string{"content": "x"}, "ADMIN", http.StatusConflict), "REVIEW007") {
		t.Fatal("an APPROVED guide must not be edited")
	}
	call(http.MethodPost, "/admin/style-guides/2/approve", nil, "ADMIN", http.StatusOK)
	call(http.MethodPost, "/admin/style-guides/2/approve", nil, "ADMIN", http.StatusOK)
	var list struct {
		Data []guide `json:"data"`
	}
	decode(t, call(http.MethodGet, "/admin/style-guides", nil, "ADMIN", http.StatusOK), &list)
	if len(list.Data) != 2 || list.Data[0].Version != 2 || list.Data[0].Status != "APPROVED" || list.Data[0].Content != "" ||
		list.Data[1].Status != "SUPERSEDED" || list.Data[1].ApprovedAt == nil || *list.Data[1].ApprovedAt != firstApproved {
		t.Fatalf("list = %+v", list.Data)
	}
	call(http.MethodGet, "/admin/style-guides/9", nil, "ADMIN", http.StatusNotFound)
	call(http.MethodPost, "/admin/style-guides/9/approve", nil, "ADMIN", http.StatusNotFound)
	call(http.MethodGet, "/admin/style-guides/abc", nil, "ADMIN", http.StatusNotFound)

	/* No secret anywhere: responses above, the logs, and the tables. */
	all := call(http.MethodGet, "/admin/style-guides/1", nil, "ADMIN", http.StatusOK) +
		usage(http.MethodGet, "/admin/usage", nil, "ADMIN", http.StatusOK) +
		call(http.MethodGet, "/admin/style-guide-runs", nil, "ADMIN", http.StatusOK)
	mustNotLeak(t, "responses", all, itKey, itToken)
	mustNotLeak(t, "logs", logs(), itKey, itToken)
	calls := tableText(t, ctx, pool, "yu_llm_call")
	mustNotLeak(t, "yu_llm_call", calls, itKey, itToken, "JSON 객체", "가상")
	if !strings.Contains(calls, "rate_limit_error/enforced_spend_limit_reached") {
		t.Fatalf("a failed API call keeps its reason:\n%s", calls)
	}
	mustNotLeak(t, "yu_review_style_guide", tableText(t, ctx, pool, "yu_review_style_guide"), itKey, itToken)

	/* A call a stopped process left RUNNING is closed when the next server takes over. */
	if _, err := pool.Exec(ctx, `INSERT INTO yu_llm_call (call_id, feature, backend, model, status, created_at)
		VALUES ('01JTESTLLMINTERRUPTED00000', 'it', 'CLI', 'm', 'RUNNING', now())`); err != nil {
		t.Fatal(err)
	}
	if err := CloseInterrupted(ctx, pool, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM yu_llm_call WHERE call_id = '01JTESTLLMINTERRUPTED00000'`).Scan(&status); err != nil || status != "FAILED" {
		t.Fatalf("interrupted call = %q, %v", status, err)
	}
}

/* blogIDStaysHidden fails a collection on an unreachable Naver: the URL in the error holds the id. */
func blogIDStaysHidden(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	logs := captureLogs(t)
	svc := New(ctx, pool, platform.Config{NaverBlogID: itBlogID, NaverBaseURL: "http://127.0.0.1:1"})
	srv := httptest.NewServer(svc.Handler)
	defer srv.Close()
	call := caller(t, srv.URL)
	call(http.MethodPost, "/admin/collect", nil, "ADMIN", http.StatusCreated)
	svc.Review.Wait()
	runs := call(http.MethodGet, "/admin/collect-runs", nil, "ADMIN", http.StatusOK)
	if !strings.Contains(runs, `blogId=***`) {
		t.Fatalf("the failed run must keep a redacted reason: %s", runs)
	}
	mustNotLeak(t, "collect-runs", runs, itBlogID)
	mustNotLeak(t, "logs", logs(), itBlogID)
	mustNotLeak(t, "yu_review_collect_run", tableText(t, ctx, pool, "yu_review_collect_run"), itBlogID)
}
