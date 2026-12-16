package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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
		return Result{}, apiError(resp.StatusCode, raw)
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
whether the CLI may take over. Only these do:
  - 429 rate_limit_error, which also covers the monthly spend cap (enforced_spend_limit_reached)
  - 402 billing_error
  - 400 invalid_request_error whose message is about the credit balance: the API reports an
    empty prepaid balance this way and gives it no error code of its own, so the message is the
    only sign

Everything else (bad request, auth, overload, server error) fails without a second try.
*/
func apiError(status int, raw []byte) error {
	var b apiErrorBody
	if err := json.Unmarshal(raw, &b); err != nil {
		return &CallError{Backend: BackendAPI, Status: status, Message: "알 수 없는 오류 응답"}
	}
	e := &CallError{Backend: BackendAPI, Status: status, Type: b.Error.Type, Message: b.Error.Message}
	if c := b.Error.Details.ErrorCode; c != "" {
		e.Type += "/" + c
	}
	switch {
	case status == http.StatusTooManyRequests:
		e.Fallback = true
	case status == http.StatusPaymentRequired || b.Error.Type == "billing_error":
		e.Fallback = true
	case status == http.StatusBadRequest && isCreditMessage(b.Error.Message):
		e.Fallback = true
	}
	return e
}

func isCreditMessage(m string) bool {
	m = strings.ToLower(m)
	return strings.Contains(m, "credit balance")
}

var errNoText = errors.New("빈 답")
