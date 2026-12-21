package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/*
Answers of the fake SSE server. dropped sends the start of an answer and closes the stream before
message_stop; overloaded answers 529 overloaded_error.
*/
const (
	dropped    = "!dropped"
	overloaded = "!overloaded"
)

/*
sseServer is a fake Messages API: it answers the requests in order from its queue, streaming text
as the API does. No real Claude is called.
*/
type sseServer struct {
	mu      sync.Mutex
	answers []string
	served  int
}

func (f *sseServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	if f.served >= len(f.answers) {
		f.mu.Unlock()
		http.Error(w, `{"type":"error","error":{"type":"invalid_request_error","message":"no answer left"}}`, http.StatusBadRequest)
		return
	}
	a := f.answers[f.served]
	f.served++
	f.mu.Unlock()
	if a == overloaded {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(529)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	text, done := a, true
	if a == dropped {
		text, done = `{"title":"끊긴`, false
	}
	events := []string{
		`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5","content":[],"stop_reason":null,"usage":{"input_tokens":100,"output_tokens":1}}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":%s}}`, quote(text)),
	}
	if done {
		events = append(events, `{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":300}}`,
			`{"type":"message_stop"}`)
	}
	for _, e := range events {
		var head struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal([]byte(e), &head)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", head.Type, e)
	}
}

func quote(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

/* memStore is the call log in memory; every call is allowed. */
type memStore struct {
	mu       sync.Mutex
	statuses []string
}

func (m *memStore) Reserve(context.Context, llm.Call, int, time.Time) (bool, error) { return true, nil }

func (m *memStore) Finish(_ context.Context, _, status, _ string, _, _, _ int, _ *string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.statuses = append(m.statuses, status)
	return nil
}

func (m *memStore) Usage(context.Context, time.Time) ([]llm.BackendUsage, error) { return nil, nil }

/* runSSE runs a generation against the fake server through the real llm client, with no wait before a retry. */
func runSSE(t *testing.T, answers ...string) (*sseServer, *memStore, *llm.Recorder, Result, error) {
	t.Helper()
	prev := reviseRetryWait
	reviseRetryWait = 0
	t.Cleanup(func() { reviseRetryWait = prev })
	f := &sseServer{answers: answers}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	store := &memStore{}
	client := llm.New(platform.LLMConfig{Mode: llm.ModeAPI, APIKey: "test-key-not-real", APIBaseURL: srv.URL, DailyLimit: 50}, store)
	ctx, rec := llm.WithRecorder(context.Background())
	res, err := Run(ctx, writer.New(client, "claude-sonnet-5-5", 0), editor.New(client, "claude-sonnet-5-5", 0), brief(false))
	return f, store, rec, res, err
}

func TestADroppedFixIsSentOnceMore(t *testing.T) {
	f, store, rec, res, err := runSSE(t, inventedDraft, inventedFact(), dropped, goodDraft, pass())
	if err != nil {
		t.Fatal(err)
	}
	r := res.Report
	if f.served != 5 || !r.Passed || r.Interrupted != nil || r.Rounds != 1 || len(r.Remaining) != 0 || strings.Contains(res.Doc.Blocks[1].HTML, "웨이팅") {
		t.Fatalf("served %d, report = %+v, doc = %+v", f.served, r, res.Doc)
	}
	if got := strings.Join(store.statuses, ","); got != "DONE,DONE,FAILED,DONE,DONE" {
		t.Fatalf("the dropped call is logged too: %s", got)
	}
	u := rec.Usage()
	if len(u.Calls) != 5 || u.Calls[2].Status != llm.CallFailed || u.Calls[2].Step != writer.FeatureRevise || u.Calls[2].InputTokens != 100 || u.Total.FailedCalls != 1 {
		t.Fatalf("the dropped call's tokens are counted: %+v", u)
	}
}

func TestAFixThatBreaksTwiceKeepsTheLastDraft(t *testing.T) {
	f, store, rec, res, err := runSSE(t, inventedDraft, inventedFact(), dropped, overloaded)
	if err != nil {
		t.Fatalf("a fix that breaks twice must not fail the draft: %v", err)
	}
	r := res.Report
	if f.served != 4 || r.Passed || r.Interrupted == nil || r.Interrupted.Round != 1 || r.Interrupted.Reason != ReasonInterrupted ||
		r.Truncated != nil || r.Unapplied != nil || r.Rounds != 0 {
		t.Fatalf("served %d, report = %+v, interrupted = %+v", f.served, r, r.Interrupted)
	}
	if len(r.Remaining) != 2 || !strings.Contains(r.Remaining[0], "웨이팅 30분") || !strings.HasPrefix(r.Remaining[1], "[작가 고침 끊김] 1번째 고치기 호출이 끊겨 멈춤") ||
		strings.Contains(r.Remaining[1], "출력 한도") {
		t.Fatalf("remaining = %q", r.Remaining)
	}
	if res.Doc.Title != "지어낸 식당 후기" || !strings.Contains(res.Doc.Blocks[1].HTML, "웨이팅") {
		t.Fatalf("the first draft is kept: %+v", res.Doc)
	}
	if got := strings.Join(store.statuses, ","); got != "DONE,DONE,FAILED,FAILED" {
		t.Fatalf("both failed calls are logged: %s", got)
	}
	if u := rec.Usage(); len(u.Calls) != 4 || u.Total.FailedCalls != 2 {
		t.Fatalf("usage = %+v", u)
	}
	raw, _ := json.Marshal(r)
	if !strings.Contains(string(raw), `"interrupted":{"round":1,"reason":"interrupted","maxTokens":128000}`) {
		t.Fatalf("editor_report = %s", raw)
	}
}

func TestADroppedFirstDraftFails(t *testing.T) {
	f, store, rec, _, err := runSSE(t, dropped, inventedDraft)
	if err == nil || f.served != 1 || Explain(err) != MsgFailed {
		t.Fatalf("served %d, err = %v", f.served, err)
	}
	if got := strings.Join(store.statuses, ","); got != "FAILED" || rec.Usage().Total.FailedCalls != 1 {
		t.Fatalf("calls = %s, usage = %+v", got, rec.Usage())
	}
}

func TestARefusedFixIsNotRetriedAndStillFails(t *testing.T) {
	s := &script{answers: map[string][]string{writer.FeatureWrite: {inventedDraft}, editor.FeatureReview: {inventedFact()}},
		fail: map[string]error{writer.FeatureRevise: &llm.CallError{Backend: llm.BackendAPI, Status: 200, Type: llm.TypeRefusal}}}
	_, err := Run(context.Background(), writer.New(s, "model-small", 0), editor.New(s, "model-strong", 0), brief(false))
	if err == nil || strings.Count(strings.Join(s.features(), ","), writer.FeatureRevise) != 1 {
		t.Fatalf("calls = %v, err = %v", s.features(), err)
	}
}
