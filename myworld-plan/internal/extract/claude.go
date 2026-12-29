package extract

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// Why an extraction failed, as stored in fail_code and shown to the screen. None of them carries
// text from the material, the model or a server.
const (
	FailClaude      = "CLAUDE_FAILED"
	FailClaudeTime  = "CLAUDE_TIMEOUT"
	FailClaudeLimit = "CLAUDE_LIMIT"
	FailRefused     = "CLAUDE_REFUSED"
	FailAnswer      = "BAD_ANSWER"
	FailSTT         = "STT_FAILED"
	FailSTTTime     = "STT_TIMEOUT"
	FailAudioLong   = "AUDIO_TOO_LONG"
	FailSource      = "SOURCE_GONE"
	FailInterrupted = "INTERRUPTED"
)

/* failure is an error that is only its fail code: nothing a server said travels with it. */
type failure string

func (f failure) Error() string { return string(f) }

/* failCode is the fail code of err; other is for an error that has none. */
func failCode(err error, other string) string {
	if f, ok := errors.AsType[failure](err); ok {
		return string(f)
	}
	return other
}

const (
	/* apiVersion is the anthropic-version header, the one myworld-yuunnmy sends. */
	apiVersion = "2026-10-21"
	/* fallbackBeta lets the API rerun a request a safety classifier declined on another model. */
	fallbackBeta   = "server-side-fallback-2026-07-01"
	defaultBaseURL = "https://api.anthropic.com"
	// DefaultModel reads a photo or a note well and answers in seconds.
	DefaultModel = "claude-sonnet-5-6"
	/* maxTokens leaves room for thinking and for twenty candidates twice over. */
	maxTokens = 16000
	/* effort is set because the model's default may change; the dates need some reasoning. */
	effort = "medium"
	/* maxAnswerBytes bounds the response body read from the API. */
	maxAnswerBytes = 4 << 20
)

/*
claude asks the Messages API one question and reads one JSON answer. It is hand-built on net/http
like myworld-yuunnmy/internal/llm, because the service needs a single request shape: a system
prompt, one user message (an image and text, or text), a JSON schema for the answer. No tools, no
web search, no retry.
*/
type claude struct {
	baseURL string
	key     string
	model   string
	http    *http.Client
}

func newClaude(baseURL, key, model string) *claude {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	if model == "" {
		model = DefaultModel
	}
	return &claude{baseURL: strings.TrimRight(baseURL, "/"), key: key, model: model, http: &http.Client{}}
}

type claudeSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type claudeBlock struct {
	Type   string        `json:"type"`
	Text   string        `json:"text,omitempty"`
	Source *claudeSource `json:"source,omitempty"`
}

type claudeMessage struct {
	Role    string        `json:"role"`
	Content []claudeBlock `json:"content"`
}

type claudeFormat struct {
	Type   string          `json:"type"`
	Schema json.RawMessage `json:"schema"`
}

type claudeOutput struct {
	Effort string       `json:"effort"`
	Format claudeFormat `json:"format"`
}

type claudeRequest struct {
	Model        string          `json:"model"`
	MaxTokens    int             `json:"max_tokens"`
	System       string          `json:"system"`
	Messages     []claudeMessage `json:"messages"`
	OutputConfig claudeOutput    `json:"output_config"`
	Fallbacks    string          `json:"fallbacks,omitempty"`
}

type claudeResponse struct {
	StopReason string `json:"stop_reason"`
	Content    []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Usage struct {
		InputTokens              int `json:"input_tokens"`
		OutputTokens             int `json:"output_tokens"`
		CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
		CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	} `json:"usage"`
}

type claudeError struct {
	Error struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

/* answer is the JSON text the model returned and what the call used. */
type answer struct {
	Text         string
	InputTokens  int
	OutputTokens int
}

/* hasFallback: Haiku has no server-side refusal fallback, so a Haiku request goes without it. */
func hasFallback(model string) bool { return !strings.HasPrefix(model, "claude-haiku") }

/*
ask sends system and one user message: jpeg (nil for none) before text. It stops after limit. The
error is a failure whose code tells a refusal, the rate or spend limit, a timeout and an unusable
answer apart; what the API wrote in an error body is read for its type only and dropped.
*/
func (c *claude) ask(ctx context.Context, limit time.Duration, system string, jpeg []byte, text string) (answer, error) {
	var content []claudeBlock
	if jpeg != nil {
		content = append(content, claudeBlock{Type: "image", Source: &claudeSource{Type: "base64", MediaType: "image/jpeg",
			Data: base64.StdEncoding.EncodeToString(jpeg)}})
	}
	content = append(content, claudeBlock{Type: "text", Text: text})
	body := claudeRequest{Model: c.model, MaxTokens: maxTokens, System: system,
		Messages:     []claudeMessage{{Role: "user", Content: content}},
		OutputConfig: claudeOutput{Effort: effort, Format: claudeFormat{Type: "json_schema", Schema: json.RawMessage(answerSchema)}}}
	if hasFallback(c.model) {
		body.Fallbacks = "default"
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return answer{}, failure(FailClaude)
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/messages", bytes.NewReader(raw))
	if err != nil {
		return answer{}, failure(FailClaude)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.key)
	req.Header.Set("anthropic-version", apiVersion)
	if body.Fallbacks != "" {
		req.Header.Set("anthropic-beta", fallbackBeta)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return answer{}, callFailure(ctx, FailClaudeTime, FailClaude)
	}
	defer resp.Body.Close()
	got, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return answer{}, callFailure(ctx, FailClaudeTime, FailClaude)
	}
	if resp.StatusCode != http.StatusOK {
		return answer{}, statusFailure(resp.StatusCode, got)
	}
	var out claudeResponse
	if err := json.Unmarshal(got, &out); err != nil {
		return answer{}, failure(FailClaude)
	}
	a := answer{InputTokens: out.Usage.InputTokens + out.Usage.CacheCreationInputTokens + out.Usage.CacheReadInputTokens,
		OutputTokens: out.Usage.OutputTokens}
	switch out.StopReason {
	case "end_turn":
	case "refusal":
		return a, failure(FailRefused)
	default:
		/* max_tokens cut the JSON short; schema_enforcement_failed never matched the schema. */
		return a, failure(FailAnswer)
	}
	/* The answer is the last text block: thinking and fallback blocks come before it. */
	for i := len(out.Content) - 1; i >= 0; i-- {
		if out.Content[i].Type == "text" {
			a.Text = out.Content[i].Text
			return a, nil
		}
	}
	return a, failure(FailAnswer)
}

/* callFailure tells a call that ran out of time from one that broke another way. */
func callFailure(ctx context.Context, timedOut, other string) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return failure(timedOut)
	}
	return failure(other)
}

/*
statusFailure sorts an error status. A rate limit, the spend cap and an empty balance are
FailClaudeLimit: the person tries again later and nothing retries by itself. The API reports an
empty prepaid balance as a 400 whose message names the credit balance, so that message is read
for those two words and for nothing else.
*/
func statusFailure(status int, body []byte) error {
	var e claudeError
	_ = json.Unmarshal(body, &e)
	switch {
	case status == http.StatusTooManyRequests, status == http.StatusPaymentRequired, e.Error.Type == "billing_error":
		return failure(FailClaudeLimit)
	case status == http.StatusBadRequest && strings.Contains(strings.ToLower(e.Error.Message), "credit balance"):
		return failure(FailClaudeLimit)
	case status == http.StatusGatewayTimeout:
		return failure(FailClaudeTime)
	}
	return failure(FailClaude)
}
