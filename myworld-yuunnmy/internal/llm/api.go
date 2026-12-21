package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// APIVersion is the anthropic-version header the API backend sends.
const APIVersion = "2026-10-21"

// fallbackBeta turns on the API's server-side refusal fallback: when a safety classifier declines,
// the API reruns the same request on a fallback model inside the same call.
const fallbackBeta = "server-side-fallback-2026-07-01"

/*
Time limits of one streamed call. The answer streams (Server-Sent Events), so a long answer is
not cut by a fixed request timeout: a call fails when the API sends nothing at all, not even a
ping, for apiIdleTimeout, and every call, resumed turns included, ends after apiTotalTimeout.
The draft runs in the background, so no screen or gateway waits on either.
*/
const (
	apiIdleTimeout  = 2 * time.Minute
	apiTotalTimeout = 60 * time.Minute
)

/* maxStreamBytes bounds what one stream may send, and maxEventBytes one event of it. */
const (
	maxStreamBytes = 64 << 20
	maxEventBytes  = 16 << 20
)

// CallError types callers tell apart: an answer cut at max_tokens, a refusal, and a call that
// went silent or ran past its total time.
const (
	StopMaxTokens = "max_tokens"
	TypeRefusal   = "refusal"
	TypeTimeout   = "timeout"
)

/*
Transient reports whether err is a call that broke for a reason a second try may not meet: it went
silent or ran past its time (TypeTimeout), the API failed on its side (5xx, 529 overloaded, in the
status or in a stream's error event), or the API's connection dropped or its stream ended before
message_stop (no status other than 200, no type). A cut at max_tokens, a refusal, a bad request,
the daily limit and a caller that gave up are not transient.
*/
func Transient(err error) bool {
	ce, ok := errors.AsType[*CallError](err)
	if !ok {
		return false
	}
	switch {
	case ce.Type == TypeTimeout:
		return true
	case ce.Status >= http.StatusInternalServerError:
		return true
	case ce.Backend == BackendAPI && ce.Type == "" && (ce.Status == 0 || ce.Status == http.StatusOK):
		return true
	}
	return false
}

// WebSearchTool is the server web search tool the API backend turns on (dynamic filtering,
// Claude 4.6 and later). Each search is billed on top of tokens.
const WebSearchTool = "web_search_20260318"

// maxResumes bounds how often one call continues a turn the server paused (pause_turn) while it
// was searching. Each resume is another HTTP request inside the same call.
const maxResumes = 3

/*
apiBackend calls the Messages API with net/http and reads the answer as a stream. The service
needs one request shape (system + one user message of images and text, optionally the server web
search tool, text back), so a hand-built request keeps the dependency list unchanged.
*/
type apiBackend struct {
	baseURL string
	key     string
	http    *http.Client
	/* idle and total are apiIdleTimeout and apiTotalTimeout; tests shorten them. */
	idle  time.Duration
	total time.Duration
}

func newAPI(baseURL, key string) *apiBackend {
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	return &apiBackend{baseURL: strings.TrimRight(baseURL, "/"), key: key, http: &http.Client{},
		idle: apiIdleTimeout, total: apiTotalTimeout}
}

type apiMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type apiImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type apiBlock struct {
	Type   string          `json:"type"`
	Text   string          `json:"text,omitempty"`
	Source *apiImageSource `json:"source,omitempty"`
}

type apiTool struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	MaxUses int    `json:"max_uses,omitempty"`
}

type apiRequest struct {
	Model     string       `json:"model"`
	MaxTokens int          `json:"max_tokens"`
	System    string       `json:"system,omitempty"`
	Messages  []apiMessage `json:"messages"`
	Tools     []apiTool    `json:"tools,omitempty"`
	Fallbacks string       `json:"fallbacks,omitempty"`
	Stream    bool         `json:"stream"`
}

type apiCitation struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

type apiContent struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Citations []apiCitation   `json:"citations"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	Content   json.RawMessage `json:"content"`
}

/* apiResponse is the message a stream builds: the model, the content blocks, why it stopped, and its usage. */
type apiResponse struct {
	Model      string
	Content    []json.RawMessage
	StopReason string
	Usage      apiUsage
}

type apiUsage struct {
	InputTokens              int           `json:"input_tokens"`
	OutputTokens             int           `json:"output_tokens"`
	CacheCreationInputTokens int           `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int           `json:"cache_read_input_tokens"`
	CacheCreation            cacheCreation `json:"cache_creation"`
	ServerToolUse            struct {
		WebSearchRequests int `json:"web_search_requests"`
	} `json:"server_tool_use"`
}

/* cacheCreation splits cache writes by how long they live. Without it every write is five-minute. */
type cacheCreation struct {
	Ephemeral5mInputTokens int `json:"ephemeral_5m_input_tokens"`
	Ephemeral1hInputTokens int `json:"ephemeral_1h_input_tokens"`
}

type apiErrorBody struct {
	Error struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Details struct {
			ErrorCode string `json:"error_code"`
		} `json:"details"`
	} `json:"error"`
}

/* userContent is the one user message: each image after its label, the note on images left out, then the prompt. */
func userContent(req Request) []apiBlock {
	images, note := req.images()
	var out []apiBlock
	for _, im := range images {
		out = append(out, apiBlock{Type: "text", Text: im.Label},
			apiBlock{Type: "image", Source: &apiImageSource{Type: "base64", MediaType: "image/jpeg", Data: base64.StdEncoding.EncodeToString(im.JPEG)}})
	}
	if note != "" {
		out = append(out, apiBlock{Type: "text", Text: note})
	}
	return append(out, apiBlock{Type: "text", Text: req.Prompt})
}

/*
HasFallback reports whether the API's server-side refusal fallback may be asked for model. Haiku
has none (claude-api skill, 2026-12), so a Haiku call goes without "fallbacks" and a refusal is
only a refusal.
*/
func HasFallback(model string) bool { return !strings.HasPrefix(model, "claude-haiku") }

func (a *apiBackend) call(ctx context.Context, req Request) (Result, error) {
	body := apiRequest{Model: req.Model, MaxTokens: req.MaxTokens, System: req.System,
		Messages: []apiMessage{{Role: "user", Content: userContent(req)}}, Stream: true}
	if HasFallback(req.Model) && !req.NoFallback {
		body.Fallbacks = "default"
	}
	if req.WebSearch > 0 {
		body.Tools = []apiTool{{Type: WebSearchTool, Name: "web_search", MaxUses: req.WebSearch}}
	}
	parent := ctx
	ctx, cancel := context.WithTimeoutCause(ctx, a.total, errTotal)
	defer cancel()
	var res Result
	var content []json.RawMessage
	for resume := 0; ; resume++ {
		out, err := a.post(ctx, parent, body)
		res.add(out)
		if err != nil {
			/* Tokens of earlier paused turns, and of this one up to where it broke, were spent; they go with the error. */
			return res, err
		}
		content = append(content, out.Content...)
		switch out.StopReason {
		case "refusal":
			return res, &CallError{Backend: BackendAPI, Status: http.StatusOK, Type: TypeRefusal, Message: "모델이 요청을 거절함"}
		case StopMaxTokens:
			return res, &CallError{Backend: BackendAPI, Status: http.StatusOK, Type: StopMaxTokens,
				Message: fmt.Sprintf("max_tokens(%d)에 닿아 답이 잘림", req.MaxTokens)}
		case "pause_turn":
			if resume >= maxResumes {
				return res, &CallError{Backend: BackendAPI, Status: http.StatusOK, Type: "pause_turn",
					Message: fmt.Sprintf("웹 검색 중 멈춘 차례를 %d번 이어도 끝나지 않음", maxResumes)}
			}
			/* The paused answer goes back unchanged as the assistant turn; the server resumes it. */
			body.Messages = append(body.Messages, apiMessage{Role: "assistant", Content: out.Content})
			continue
		}
		break
	}
	read(content, &res)
	return res, nil
}

/* add counts one request's model and usage into the call's result. */
func (r *Result) add(out apiResponse) {
	if out.Model != "" {
		r.Model = out.Model
	}
	u := out.Usage
	r.InputTokens += u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
	r.OutputTokens += u.OutputTokens
	r.CacheWriteTokens += u.CacheCreationInputTokens
	r.CacheWrite1hTokens += u.CacheCreation.Ephemeral1hInputTokens
	r.CacheReadTokens += u.CacheReadInputTokens
	r.WebSearches += u.ServerToolUse.WebSearchRequests
}

// Why the service stopped a stream itself.
var (
	errIdle  = errors.New("stream idle")
	errTotal = errors.New("call total time")
)

/*
post sends one streamed Messages request and builds the message from its events. The idle timer
starts before the request and restarts on every line the API sends, so a request that gets no
headers and a stream that stops sending both end after a.idle. parent is the caller's context:
when it ends, the error is the caller's own and not a timeout. A stream that breaks returns what
it read so far, usage included, with the error.
*/
func (a *apiBackend) post(ctx, parent context.Context, body apiRequest) (apiResponse, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return apiResponse{}, err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	idle := time.AfterFunc(a.idle, func() { cancel(errIdle) })
	defer idle.Stop()
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/v1/messages", bytes.NewReader(raw))
	if err != nil {
		return apiResponse{}, err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Accept", "text/event-stream")
	hr.Header.Set("x-api-key", a.key)
	hr.Header.Set("anthropic-version", APIVersion)
	if body.Fallbacks != "" {
		hr.Header.Set("anthropic-beta", fallbackBeta)
	}
	resp, err := a.http.Do(hr)
	if err != nil {
		if te := a.timeout(ctx, parent); te != nil {
			return apiResponse{}, te
		}
		/* A transport error names the URL, never the key, which only travels in a header. */
		return apiResponse{}, &CallError{Backend: BackendAPI, Message: err.Error()}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		got, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return apiResponse{}, &CallError{Backend: BackendAPI, Status: resp.StatusCode, Message: err.Error()}
		}
		return apiResponse{}, apiError(resp.StatusCode, resp.Header, got)
	}
	var s stream
	err = s.read(io.LimitReader(resp.Body, maxStreamBytes), func() { idle.Reset(a.idle) })
	if err == nil {
		return s.out, nil
	}
	if te := a.timeout(ctx, parent); te != nil {
		return s.out, te
	}
	if ce, ok := errors.AsType[*CallError](err); ok {
		return s.out, ce
	}
	return s.out, &CallError{Backend: BackendAPI, Status: resp.StatusCode, Message: "응답 스트림이 끝나기 전에 끊김: " + err.Error()}
}

/* timeout is the CallError of a call the service stopped (silent too long, or past its total time), nil otherwise. */
func (a *apiBackend) timeout(ctx, parent context.Context) error {
	if parent.Err() != nil {
		return nil
	}
	switch context.Cause(ctx) {
	case errIdle:
		return &CallError{Backend: BackendAPI, Type: TypeTimeout, Message: "Claude API가 " + a.idle.String() + " 동안 아무것도 보내지 않음"}
	case errTotal:
		return &CallError{Backend: BackendAPI, Type: TypeTimeout, Message: "Claude API가 " + a.total.String() + " 안에 끝나지 않음"}
	}
	return nil
}

/*
stream builds a message from Messages API events (message_start, content_block_start, _delta,
_stop, message_delta, message_stop; ping is only a sign of life). Each block starts as the object
content_block_start sends, and its deltas fill in text, citations, thinking, the signature and a
tool's input, so the finished blocks are the ones a non-streamed answer has: read takes the answer
from them, and a paused turn goes back unchanged. message_start carries the model and the input
side of usage; message_delta carries the stop reason and usage counted so far, whose fields
replace the ones it names. A stream without message_stop is cut; an error event is the API's
error, typed the way the same error with its HTTP status would be.
*/
type stream struct {
	out    apiResponse
	blocks map[int]*streamBlock
	order  []int
	done   bool
}

type streamBlock struct {
	fields    map[string]json.RawMessage
	text      strings.Builder
	thinking  strings.Builder
	signature string
	input     strings.Builder
	citations []json.RawMessage
}

type streamEvent struct {
	Type    string `json:"type"`
	Message struct {
		Model string   `json:"model"`
		Usage apiUsage `json:"usage"`
	} `json:"message"`
	Index        int                        `json:"index"`
	ContentBlock map[string]json.RawMessage `json:"content_block"`
	Delta        struct {
		Type        string          `json:"type"`
		Text        string          `json:"text"`
		PartialJSON string          `json:"partial_json"`
		Thinking    string          `json:"thinking"`
		Signature   string          `json:"signature"`
		Citation    json.RawMessage `json:"citation"`
		StopReason  string          `json:"stop_reason"`
	} `json:"delta"`
	Usage json.RawMessage `json:"usage"`
}

/* read reads Server-Sent Events up to message_stop. alive is called on every line, pings included. */
func (s *stream) read(r io.Reader, alive func()) error {
	s.blocks = map[int]*streamBlock{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), maxEventBytes)
	var data strings.Builder
	for sc.Scan() {
		alive()
		line := sc.Text()
		if line != "" {
			if v, ok := strings.CutPrefix(line, "data:"); ok {
				if data.Len() > 0 {
					data.WriteByte('\n')
				}
				data.WriteString(strings.TrimPrefix(v, " "))
			}
			continue
		}
		if data.Len() == 0 {
			continue
		}
		err := s.event([]byte(data.String()))
		data.Reset()
		if err != nil {
			return err
		}
		if s.done {
			s.finish()
			return nil
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if data.Len() > 0 {
		if err := s.event([]byte(data.String())); err != nil {
			return err
		}
		if s.done {
			s.finish()
			return nil
		}
	}
	return errors.New("message_stop 없이 끝남")
}

func (s *stream) event(raw []byte) error {
	var e streamEvent
	if err := json.Unmarshal(raw, &e); err != nil {
		return fmt.Errorf("이벤트를 읽지 못함: %w", err)
	}
	switch e.Type {
	case "message_start":
		s.out.Model = e.Message.Model
		s.out.Usage = e.Message.Usage
	case "content_block_start":
		if e.ContentBlock == nil {
			e.ContentBlock = map[string]json.RawMessage{}
		}
		if _, seen := s.blocks[e.Index]; !seen {
			s.order = append(s.order, e.Index)
		}
		s.blocks[e.Index] = &streamBlock{fields: e.ContentBlock}
	case "content_block_delta":
		b := s.blocks[e.Index]
		if b == nil {
			return fmt.Errorf("시작하지 않은 블록 %d의 delta", e.Index)
		}
		switch e.Delta.Type {
		case "text_delta":
			b.text.WriteString(e.Delta.Text)
		case "input_json_delta":
			b.input.WriteString(e.Delta.PartialJSON)
		case "citations_delta":
			if len(e.Delta.Citation) > 0 {
				b.citations = append(b.citations, e.Delta.Citation)
			}
		case "thinking_delta":
			b.thinking.WriteString(e.Delta.Thinking)
		case "signature_delta":
			b.signature += e.Delta.Signature
		}
	case "message_delta":
		if e.Delta.StopReason != "" {
			s.out.StopReason = e.Delta.StopReason
		}
		if len(e.Usage) > 0 {
			/* Counts so far: a field the event names replaces the one message_start gave. */
			if err := json.Unmarshal(e.Usage, &s.out.Usage); err != nil {
				return fmt.Errorf("usage를 읽지 못함: %w", err)
			}
		}
	case "message_stop":
		s.done = true
	case "error":
		return streamError(raw)
	}
	return nil
}

/* finish turns the blocks, in the order they started, into the message's content. */
func (s *stream) finish() {
	for _, i := range s.order {
		b := s.blocks[i]
		f := b.fields
		set := func(k string, v any) {
			if raw, err := json.Marshal(v); err == nil {
				f[k] = raw
			}
		}
		var typ string
		_ = json.Unmarshal(f["type"], &typ)
		switch typ {
		case "text":
			var start string
			_ = json.Unmarshal(f["text"], &start)
			set("text", start+b.text.String())
			if len(b.citations) > 0 {
				set("citations", b.citations)
			}
		case "thinking":
			var start string
			_ = json.Unmarshal(f["thinking"], &start)
			set("thinking", start+b.thinking.String())
			if b.signature != "" {
				set("signature", b.signature)
			}
		}
		if in := strings.TrimSpace(b.input.String()); in != "" && json.Valid([]byte(in)) {
			f["input"] = json.RawMessage(in)
		}
		if raw, err := json.Marshal(f); err == nil {
			s.out.Content = append(s.out.Content, raw)
		}
	}
}

/*
streamError is the CallError of an error event in a stream that had already answered 200. It is
typed by apiError with the HTTP status the same error has outside a stream, so an overload stays
an overload and a rate limit is still RateLimited.
*/
func streamError(raw []byte) error {
	var b apiErrorBody
	_ = json.Unmarshal(raw, &b)
	status := map[string]int{
		"invalid_request_error": http.StatusBadRequest,
		"authentication_error":  http.StatusUnauthorized,
		"billing_error":         http.StatusPaymentRequired,
		"permission_error":      http.StatusForbidden,
		"not_found_error":       http.StatusNotFound,
		"request_too_large":     http.StatusRequestEntityTooLarge,
		"rate_limit_error":      http.StatusTooManyRequests,
		"api_error":             http.StatusInternalServerError,
		"timeout_error":         http.StatusGatewayTimeout,
		"overloaded_error":      529,
	}[b.Error.Type]
	if status == 0 {
		status = http.StatusInternalServerError
	}
	return apiError(status, nil, raw)
}

/*
read takes the answer out of the content blocks. The answer is the text after the last tool
block: words the model wrote before it searched are not part of it. Every page the search
returned or a citation names becomes a Source, and every query a server_tool_use sent is kept,
so the caller can show what was searched and check that facts point at pages really returned.
*/
func read(content []json.RawMessage, res *Result) {
	var text strings.Builder
	seen := map[string]bool{}
	add := func(url, title string) {
		if url = strings.TrimSpace(url); url != "" && !seen[url] {
			seen[url] = true
			res.Sources = append(res.Sources, Source{URL: url, Title: strings.TrimSpace(title)})
		}
	}
	for _, raw := range content {
		var b apiContent
		if json.Unmarshal(raw, &b) != nil {
			continue
		}
		switch b.Type {
		case "text":
			text.WriteString(b.Text)
			for _, c := range b.Citations {
				add(c.URL, c.Title)
			}
			continue
		case "thinking", "redacted_thinking":
			continue
		case "fallback":
			/*
				Another model took over (server-side fallback). In a stream it goes on from the text before
				this block, so that text stays part of the answer.
			*/
			continue
		case "server_tool_use":
			var in struct {
				Query string `json:"query"`
			}
			if b.Name == "web_search" && json.Unmarshal(b.Input, &in) == nil && strings.TrimSpace(in.Query) != "" {
				res.Queries = append(res.Queries, strings.TrimSpace(in.Query))
			}
		case "web_search_tool_result":
			/* A list of results on success, one error object otherwise. */
			var results []struct {
				URL   string `json:"url"`
				Title string `json:"title"`
			}
			if json.Unmarshal(b.Content, &results) == nil {
				for _, r := range results {
					add(r.URL, r.Title)
				}
			}
		}
		text.Reset()
	}
	res.Text = text.String()
}

/*
apiError reads the API's error body ({"type":"error","error":{"type","message"}}) and decides
whether the CLI may take over. These go to the CLI at once:
  - 429 whose error_code or message is about money: the monthly spend cap
    (enforced_spend_limit_reached), a spend limit, billing or the credit balance
  - 402 billing_error
  - 400 invalid_request_error whose message is about the credit balance: the API reports an
    empty prepaid balance this way and gives it no error code of its own, so the message is the
    only sign

Any other 429 is a rate limit that passes in seconds. It is marked RateLimited with the wait
retry-after asks for, so Generate waits once and asks the API again before it uses the CLI.
Everything else (bad request, auth, overload, server error) fails without a second try.
*/
func apiError(status int, header http.Header, raw []byte) error {
	var b apiErrorBody
	if err := json.Unmarshal(raw, &b); err != nil {
		return &CallError{Backend: BackendAPI, Status: status, Message: "알 수 없는 오류 응답"}
	}
	e := &CallError{Backend: BackendAPI, Status: status, Type: b.Error.Type, Message: b.Error.Message}
	code := b.Error.Details.ErrorCode
	if code != "" {
		e.Type += "/" + code
	}
	switch {
	case status == http.StatusTooManyRequests && isMoneyLimit(code, b.Error.Message):
		e.Fallback = true
	case status == http.StatusTooManyRequests:
		e.RateLimited = true
		e.RetryAfter = retryAfter(header.Get("retry-after"))
	case status == http.StatusPaymentRequired || b.Error.Type == "billing_error":
		e.Fallback = true
	case status == http.StatusBadRequest && isCreditMessage(b.Error.Message):
		e.Fallback = true
	}
	return e
}

/* isMoneyLimit tells a 429 about the spend cap or billing from one about request rates. */
func isMoneyLimit(code, message string) bool {
	if code == "enforced_spend_limit_reached" {
		return true
	}
	m := strings.ToLower(message)
	for _, w := range []string{"spend limit", "spending limit", "billing", "credit balance"} {
		if strings.Contains(m, w) {
			return true
		}
	}
	return false
}

// Waits before the one retry of a rate-limited API call.
const (
	DefaultRetryAfter = 5 * time.Second
	MaxRetryAfter     = 60 * time.Second
)

/* retryAfter reads the header (seconds or an HTTP date): missing or unreadable is the default, and no wait is longer than MaxRetryAfter. */
func retryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	d := DefaultRetryAfter
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		d = time.Duration(n) * time.Second
	} else if t, err := http.ParseTime(v); err == nil {
		d = max(time.Until(t), 0)
	}
	return min(d, MaxRetryAfter)
}

func isCreditMessage(m string) bool {
	m = strings.ToLower(m)
	return strings.Contains(m, "credit balance")
}

var errNoText = errors.New("빈 답")
