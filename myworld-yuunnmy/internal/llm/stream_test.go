package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

/* sse writes events as the API does: each "event:" line, one "data:" line, a blank line. */
func sse(events ...string) string {
	var b strings.Builder
	for _, e := range events {
		name := e[strings.Index(e, `"type":"`)+8:]
		name = name[:strings.Index(name, `"`)]
		fmt.Fprintf(&b, "event: %s\ndata: %s\n\n", name, e)
	}
	return b.String()
}

const (
	evStart = `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5","content":[],"stop_reason":null,` +
		`"usage":{"input_tokens":100,"cache_creation_input_tokens":20,"cache_read_input_tokens":50,"cache_creation":{"ephemeral_5m_input_tokens":15,"ephemeral_1h_input_tokens":5},"output_tokens":1}}}`
	evPing     = `{"type":"ping"}`
	evTextOpen = `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`
	evStop0    = `{"type":"content_block_stop","index":0}`
	evMsgStop  = `{"type":"message_stop"}`
)

func evText(i int, s string) string {
	return fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"text_delta","text":%q}}`, i, s)
}

func evEnd(stop string, out int) string {
	return fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q,"stop_sequence":null},"usage":{"output_tokens":%d}}`, stop, out)
}

func TestStreamBuildsTheAnswerAndItsUsage(t *testing.T) {
	s := newSetup(t, ModeAPI, testKey, "ok", 50)
	s.api.answers(sse(evStart, evPing, evTextOpen, evText(0, "긴 "), evPing, evText(0, "초안"), evStop0, evEnd("end_turn", 700), evMsgStop))
	res, err := s.client.Generate(context.Background(), req())
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "긴 초안" || res.Model != "claude-sonnet-5-5" {
		t.Fatalf("result = %+v", res)
	}
	if res.InputTokens != 170 || res.OutputTokens != 700 || res.CacheWriteTokens != 20 || res.CacheWrite1hTokens != 5 || res.CacheReadTokens != 50 {
		t.Fatalf("usage must be message_start's input side and message_delta's output: %+v", res)
	}
	calls := s.store.list()
	if len(calls) != 1 || calls[0].in != 170 || calls[0].out != 700 || calls[0].status != CallDone {
		t.Fatalf("calls = %+v", calls)
	}
	sent := s.api.requests()[0]
	if !strings.Contains(sent, `"stream":true`) {
		t.Fatalf("the request must ask for a stream: %s", sent)
	}
}

func TestStreamStopsAtMaxTokensAndKeepsItsUsage(t *testing.T) {
	s := newSetup(t, ModeAPI, testKey, "ok", 50)
	s.api.answers(sse(evStart, evTextOpen, evText(0, "잘"), evStop0, evEnd("max_tokens", 100000), evMsgStop))
	r := req()
	r.MaxTokens = MaxOutputTokens
	_, err := s.client.Generate(context.Background(), r)
	ce, ok := errors.AsType[*CallError](err)
	if !ok || ce.Type != StopMaxTokens || !strings.Contains(ce.Message, "max_tokens(100000)") {
		t.Fatalf("err = %v", err)
	}
	calls := s.store.list()
	if len(calls) != 1 || calls[0].status != CallFailed || calls[0].in != 170 || calls[0].out != 100000 {
		t.Fatalf("a cut call is billed and recorded: %+v", calls)
	}
	if !strings.Contains(s.api.requests()[0], `"max_tokens":100000`) {
		t.Fatalf("sent = %s", s.api.requests()[0])
	}
}

func TestStreamRefusalFailsAfterPartialText(t *testing.T) {
	s := newSetup(t, ModeAPI, testKey, "ok", 50)
	s.api.answers(sse(evStart, evTextOpen, evText(0, "쓰다 만"), evStop0, evEnd("refusal", 30), evMsgStop))
	_, err := s.client.Generate(context.Background(), req())
	if ce, ok := errors.AsType[*CallError](err); !ok || ce.Type != TypeRefusal || ce.Fallback {
		t.Fatalf("err = %v", err)
	}
	if calls := s.store.list(); len(calls) != 1 || calls[0].out != 30 {
		t.Fatalf("calls = %+v", calls)
	}
}

/*
A server-side fallback in a stream keeps the text before it: the fallback model goes on from that
text, so the answer is both parts, and the model is the one message_start names.
*/
func TestStreamServerSideFallbackGoesOnFromThePartialText(t *testing.T) {
	s := newSetup(t, ModeAPI, testKey, "ok", 50)
	s.api.answers(sse(
		strings.Replace(evStart, "claude-sonnet-5-5", "claude-sonnet-5", 1),
		evTextOpen, evText(0, `{"title":`), evStop0,
		`{"type":"content_block_start","index":1,"content_block":{"type":"fallback","from":{"model":"claude-sonnet-5-5"},"to":{"model":"claude-sonnet-5"}}}`,
		`{"type":"content_block_stop","index":1}`,
		`{"type":"content_block_start","index":2,"content_block":{"type":"text","text":""}}`, evText(2, `"t"}`),
		`{"type":"content_block_stop","index":2}`,
		evEnd("end_turn", 40), evMsgStop))
	res, err := s.client.Generate(context.Background(), req())
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != `{"title":"t"}` || res.Model != "claude-sonnet-5" {
		t.Fatalf("result = %+v", res)
	}
	if s.api.beta.Load().(string) != fallbackBeta || !strings.Contains(s.api.requests()[0], `"fallbacks":"default"`) {
		t.Fatalf("the fallback beta stays on: %q", s.api.beta.Load())
	}
}

func TestStreamErrorEventIsTypedLikeItsStatus(t *testing.T) {
	cases := []struct {
		typ         string
		status      int
		rateLimited bool
		fallback    bool
	}{
		{"overloaded_error", 529, false, false},
		{"api_error", http.StatusInternalServerError, false, false},
		{"rate_limit_error", http.StatusTooManyRequests, true, false},
		{"billing_error", http.StatusPaymentRequired, false, true},
	}
	for _, c := range cases {
		a := newAPI("", testKey)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(sse(evStart, evTextOpen, evText(0, "중간"),
				fmt.Sprintf(`{"type":"error","error":{"type":%q,"message":"stream broke"}}`, c.typ))))
		}))
		a.baseURL = srv.URL
		res, err := a.call(context.Background(), req())
		srv.Close()
		ce, ok := errors.AsType[*CallError](err)
		if !ok || ce.Status != c.status || ce.Type != c.typ || ce.RateLimited != c.rateLimited || ce.Fallback != c.fallback {
			t.Fatalf("%s: err = %#v", c.typ, err)
		}
		if res.InputTokens != 170 {
			t.Fatalf("%s: tokens read before the error go with it: %+v", c.typ, res)
		}
	}
}

func TestStreamThatEndsWithoutMessageStopIsCut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(sse(evStart, evTextOpen, evText(0, "중간"))))
	}))
	defer srv.Close()
	_, err := newAPI(srv.URL, testKey).call(context.Background(), req())
	ce, ok := errors.AsType[*CallError](err)
	if !ok || ce.Type != "" || !strings.Contains(ce.Message, "끊김") || ce.Fallback || ce.RateLimited {
		t.Fatalf("err = %#v", err)
	}
}

/* slowStream sends message_start, then pings every gap until it has run for long, then finishes unless stall. */
func slowStream(gap, long time.Duration, stall bool) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		_, _ = w.Write([]byte(sse(evStart, evTextOpen)))
		fl.Flush()
		end := time.Now().Add(long)
		for time.Now().Before(end) {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(gap):
			}
			_, _ = w.Write([]byte(sse(evPing, evText(0, "."))))
			fl.Flush()
		}
		if stall {
			<-r.Context().Done()
			return
		}
		_, _ = w.Write([]byte(sse(evStop0, evEnd("end_turn", 9), evMsgStop)))
	}))
}

func TestAStreamThatKeepsSendingIsNotCutByTheIdleLimit(t *testing.T) {
	srv := slowStream(20*time.Millisecond, 300*time.Millisecond, false)
	defer srv.Close()
	a := newAPI(srv.URL, testKey)
	a.idle = 150 * time.Millisecond
	res, err := a.call(context.Background(), req())
	if err != nil || !strings.HasPrefix(res.Text, "..") || res.OutputTokens != 9 {
		t.Fatalf("a stream longer than the idle limit that keeps sending must finish: %+v, %v", res, err)
	}
}

func TestAStreamThatGoesSilentIsATimeout(t *testing.T) {
	srv := slowStream(10*time.Millisecond, 30*time.Millisecond, true)
	defer srv.Close()
	a := newAPI(srv.URL, testKey)
	a.idle = 100 * time.Millisecond
	res, err := a.call(context.Background(), req())
	ce, ok := errors.AsType[*CallError](err)
	if !ok || ce.Type != TypeTimeout || ce.Message != "Claude API가 100ms 동안 아무것도 보내지 않음" {
		t.Fatalf("err = %#v", err)
	}
	if res.InputTokens != 170 {
		t.Fatalf("tokens read before it went silent go with the error: %+v", res)
	}
}

func TestAStreamPastTheTotalTimeIsATimeout(t *testing.T) {
	srv := slowStream(10*time.Millisecond, 5*time.Second, false)
	defer srv.Close()
	a := newAPI(srv.URL, testKey)
	a.idle, a.total = time.Second, 150*time.Millisecond
	_, err := a.call(context.Background(), req())
	ce, ok := errors.AsType[*CallError](err)
	if !ok || ce.Type != TypeTimeout || ce.Message != "Claude API가 150ms 안에 끝나지 않음" {
		t.Fatalf("err = %#v", err)
	}
}

func TestACallerThatStopsWaitingIsNotATimeout(t *testing.T) {
	srv := slowStream(10*time.Millisecond, 5*time.Second, false)
	defer srv.Close()
	a := newAPI(srv.URL, testKey)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := a.call(ctx, req())
	if ce, ok := errors.AsType[*CallError](err); !ok || ce.Type == TypeTimeout {
		t.Fatalf("err = %#v", err)
	}
}

func TestTransientIsABreakNotAnAnswer(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"idle", &CallError{Backend: BackendAPI, Type: TypeTimeout}, true},
		{"cli timeout", &CallError{Backend: BackendCLI, Type: TypeTimeout}, true},
		{"overloaded", apiError(529, nil, []byte(`{"type":"error","error":{"type":"overloaded_error","message":"x"}}`)), true},
		{"server error", apiError(500, nil, []byte(`{"type":"error","error":{"type":"api_error","message":"x"}}`)), true},
		{"stream error event", streamError([]byte(`{"type":"error","error":{"type":"overloaded_error","message":"x"}}`)), true},
		{"dropped stream", &CallError{Backend: BackendAPI, Status: http.StatusOK, Message: "응답 스트림이 끝나기 전에 끊김"}, true},
		{"connection", fmt.Errorf("wrapped: %w", &CallError{Backend: BackendAPI, Message: "connection reset"}), true},
		{"max_tokens", &CallError{Backend: BackendAPI, Status: http.StatusOK, Type: StopMaxTokens}, false},
		{"refusal", &CallError{Backend: BackendAPI, Status: http.StatusOK, Type: TypeRefusal}, false},
		{"bad request", apiError(400, nil, []byte(`{"type":"error","error":{"type":"invalid_request_error","message":"x"}}`)), false},
		{"rate limit", apiError(429, http.Header{}, []byte(`{"type":"error","error":{"type":"rate_limit_error","message":"x"}}`)), false},
		{"cli failure", &CallError{Backend: BackendCLI, Message: "exit 1"}, false},
		{"daily limit", ErrDailyLimit, false},
		{"nil", nil, false},
	} {
		if got := Transient(tc.err); got != tc.want {
			t.Errorf("%s: Transient = %v", tc.name, got)
		}
	}
}

func TestADroppedStreamIsTransient(t *testing.T) {
	s := newSetup(t, ModeAPI, testKey, "ok", 50)
	s.api.answers(sse(evStart, evTextOpen, evText(0, "끊긴")))
	_, err := s.client.Generate(context.Background(), req())
	if !Transient(err) {
		t.Fatalf("err = %v", err)
	}
}
