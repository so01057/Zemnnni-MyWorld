package llm

import (
	"bytes"
	"context"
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

// apiTimeout bounds one non-streaming Messages request.
const apiTimeout = 10 * time.Minute

/*
apiBackend calls the Messages API with net/http. The service needs one request shape (system +
one user message, text back), so a hand-built request keeps the dependency list unchanged.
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
	Content string `json:"content"`
}

type apiRequest struct {
	Model     string       `json:"model"`
	MaxTokens int          `json:"max_tokens"`
	System    string       `json:"system,omitempty"`
	Messages  []apiMessage `json:"messages"`
	Fallbacks string       `json:"fallbacks"`
}

type apiResponse struct {
	Model   string `json:"model"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StopReason string `json:"stop_reason"`
	Usage      struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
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

func (a *apiBackend) call(ctx context.Context, req Request) (Result, error) {
	body, err := json.Marshal(apiRequest{Model: req.Model, MaxTokens: req.MaxTokens, System: req.System,
		Messages: []apiMessage{{Role: "user", Content: req.Prompt}}, Fallbacks: "default"})
	if err != nil {
		return Result{}, err
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("x-api-key", a.key)
	hr.Header.Set("anthropic-version", APIVersion)
	hr.Header.Set("anthropic-beta", fallbackBeta)
	resp, err := a.http.Do(hr)
	if err != nil {
		/* A transport error names the URL, never the key, which only travels in a header. */
		return Result{}, &CallError{Backend: BackendAPI, Message: err.Error()}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return Result{}, &CallError{Backend: BackendAPI, Status: resp.StatusCode, Message: err.Error()}
	}
	if resp.StatusCode != http.StatusOK {
		return Result{}, apiError(resp.StatusCode, resp.Header, raw)
	}
	var out apiResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return Result{}, &CallError{Backend: BackendAPI, Status: resp.StatusCode, Message: "응답을 읽지 못함: " + err.Error()}
	}
	switch out.StopReason {
	case "refusal":
		return Result{}, &CallError{Backend: BackendAPI, Status: resp.StatusCode, Type: "refusal", Message: "모델이 요청을 거절함"}
	case "max_tokens":
		return Result{}, &CallError{Backend: BackendAPI, Status: resp.StatusCode, Type: "max_tokens",
			Message: fmt.Sprintf("max_tokens(%d)에 닿아 답이 잘림", req.MaxTokens)}
	}
	var text strings.Builder
	for _, b := range out.Content {
		if b.Type == "text" {
			text.WriteString(b.Text)
		}
	}
	return Result{Text: text.String(), Model: out.Model, InputTokens: out.Usage.InputTokens,
		OutputTokens: out.Usage.OutputTokens}, nil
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
