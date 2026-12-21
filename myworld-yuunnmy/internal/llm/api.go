package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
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

// apiTimeout bounds one non-streaming Messages request. The biggest cap a feature may set
// (MaxNonStreamingTokens) has to finish inside it.
const apiTimeout = 10 * time.Minute

// CallError types callers tell apart: an answer cut at max_tokens, a refusal, and a call that
// did not finish in time.
const (
	StopMaxTokens = "max_tokens"
	TypeRefusal   = "refusal"
	TypeTimeout   = "timeout"
)

// WebSearchTool is the server web search tool the API backend turns on (dynamic filtering,
// Claude 4.6 and later). Each search is billed on top of tokens.
const WebSearchTool = "web_search_20260318"

// maxResumes bounds how often one call continues a turn the server paused (pause_turn) while it
// was searching. Each resume is another HTTP request inside the same call.
const maxResumes = 3

/*
apiBackend calls the Messages API with net/http. The service needs one request shape (system +
one user message of images and text, optionally the server web search tool, text back), so a
hand-built request keeps the dependency list unchanged.
*/
type apiBackend struct {
	baseURL string
	key     string
	http    *http.Client
}

func newAPI(baseURL, key string) *apiBackend {
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	return &apiBackend{baseURL: strings.TrimRight(baseURL, "/"), key: key, http: &http.Client{Timeout: apiTimeout}}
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

type apiResponse struct {
	Model      string            `json:"model"`
	Content    []json.RawMessage `json:"content"`
	StopReason string            `json:"stop_reason"`
	Usage      struct {
		InputTokens              int           `json:"input_tokens"`
		OutputTokens             int           `json:"output_tokens"`
		CacheCreationInputTokens int           `json:"cache_creation_input_tokens"`
		CacheReadInputTokens     int           `json:"cache_read_input_tokens"`
		CacheCreation            cacheCreation `json:"cache_creation"`
		ServerToolUse            struct {
			WebSearchRequests int `json:"web_search_requests"`
		} `json:"server_tool_use"`
	} `json:"usage"`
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
		Messages: []apiMessage{{Role: "user", Content: userContent(req)}}}
	if HasFallback(req.Model) && !req.NoFallback {
		body.Fallbacks = "default"
	}
	if req.WebSearch > 0 {
		body.Tools = []apiTool{{Type: WebSearchTool, Name: "web_search", MaxUses: req.WebSearch}}
	}
	var res Result
	var content []json.RawMessage
	for resume := 0; ; resume++ {
		out, err := a.post(ctx, body)
		if err != nil {
			/* Tokens of earlier paused turns were spent; they go with the error. */
			return res, err
		}
		res.Model = out.Model
		u := out.Usage
		res.InputTokens += u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
		res.OutputTokens += u.OutputTokens
		res.CacheWriteTokens += u.CacheCreationInputTokens
		res.CacheWrite1hTokens += u.CacheCreation.Ephemeral1hInputTokens
		res.CacheReadTokens += u.CacheReadInputTokens
		res.WebSearches += u.ServerToolUse.WebSearchRequests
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

/* post sends one Messages request and reads a 200 answer. */
func (a *apiBackend) post(ctx context.Context, body apiRequest) (apiResponse, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return apiResponse{}, err
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/v1/messages", bytes.NewReader(raw))
	if err != nil {
		return apiResponse{}, err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("x-api-key", a.key)
	hr.Header.Set("anthropic-version", APIVersion)
	if body.Fallbacks != "" {
		hr.Header.Set("anthropic-beta", fallbackBeta)
	}
	resp, err := a.http.Do(hr)
	if err != nil {
		if ne, ok := errors.AsType[net.Error](err); ok && ne.Timeout() && ctx.Err() == nil {
			return apiResponse{}, &CallError{Backend: BackendAPI, Type: TypeTimeout, Message: "Claude API가 " + apiTimeout.String() + " 안에 끝나지 않음"}
		}
		/* A transport error names the URL, never the key, which only travels in a header. */
		return apiResponse{}, &CallError{Backend: BackendAPI, Message: err.Error()}
	}
	defer resp.Body.Close()
	got, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return apiResponse{}, &CallError{Backend: BackendAPI, Status: resp.StatusCode, Message: err.Error()}
	}
	if resp.StatusCode != http.StatusOK {
		return apiResponse{}, apiError(resp.StatusCode, resp.Header, got)
	}
	var out apiResponse
	if err := json.Unmarshal(got, &out); err != nil {
		return apiResponse{}, &CallError{Backend: BackendAPI, Status: resp.StatusCode, Message: "응답을 읽지 못함: " + err.Error()}
	}
	return out, nil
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
