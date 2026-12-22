// Package llm is the one place the service calls Claude. Every feature goes through Generate,
// which picks a backend by mode, enforces the daily call limit, and records each call in
// yu_llm_call without the prompt, the reply, or any secret.
//
// Two backends: the Claude API over plain net/http, and the claude CLI run headless (claude -p)
// with the owner's subscription token. api-then-cli, the default mode, tries the API first and
// sends the same request to the CLI when the API refuses for the spend cap, credit or billing, or
// when no API key is set. A plain rate limit (429) waits retry-after once and asks the API again;
// only a second refusal goes to the CLI. Any other API error fails the call: retrying a bad
// request on the CLI would only spend twice.
package llm

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
)

// Modes.
const (
	ModeAPI        = "api"
	ModeCLI        = "cli"
	ModeAPIThenCLI = "api-then-cli"
)

// Backends, as stored in yu_llm_call.backend.
const (
	BackendAPI = "API"
	BackendCLI = "CLI"
)

// Call statuses.
const (
	CallRunning = "RUNNING"
	CallDone    = "DONE"
	CallFailed  = "FAILED"
)

// DefaultMaxTokens is the output cap when a request sets none. Features that need a long answer
// set their own cap, up to MaxOutputTokens.
const DefaultMaxTokens = 16000

/*
MaxOutputTokens is the model's own output maximum: claude-sonnet-5-5, claude-opus-5-5 and
claude-haiku-5-5 all take up to 128000 output tokens. The API needs a max_tokens on every call,
so "no limit of ours" means this value: our cap never cuts an answer before the model would.
API calls stream, so a long answer is bounded by the idle and total time of a stream
(apiIdleTimeout, apiTotalTimeout), not by one request timeout. Settings above it fall back to
their default. Owner request 2026-12-22: usage is read from the cost record, not limited here.
*/
const MaxOutputTokens = 128000

// maxMessage bounds the stored error message, the column's size.
const maxMessage = 1000

// KST is Korea time. The daily limit resets at midnight here.
var KST = time.FixedZone("KST", 9*60*60)

// Errors with the LLM codes.
var (
	ErrDailyLimit = &response.Error{Status: http.StatusTooManyRequests, Code: "LLM001",
		Detail: "오늘(한국 시간) 쓸 수 있는 Claude 호출을 다 썼어요. 내일 다시 해 보세요."}
	ErrNotConfigured = &response.Error{Status: http.StatusServiceUnavailable, Code: "LLM002",
		Detail: "Claude 호출 설정이 없습니다. YUUNNMY_LLM_MODE와 키·CLI 설정을 확인해 주세요."}
	ErrNoAPIKey = &response.Error{Status: http.StatusServiceUnavailable, Code: "LLM002",
		Detail: "YUUNNMY_LLM_MODE가 api인데 YUUNNMY_ANTHROPIC_API_KEY가 없습니다."}
	ErrNoCLI = &response.Error{Status: http.StatusServiceUnavailable, Code: "LLM002",
		Detail: "YUUNNMY_LLM_MODE가 cli인데 claude 실행 파일(YUUNNMY_CLAUDE_CLI_PATH)을 찾지 못했습니다."}
)

// ErrUnreadable marks an answer that came back but is not what the caller asked for (no JSON,
// missing fields). Callers wrap it with what they failed to read.
var ErrUnreadable = errors.New("답을 읽지 못함")

// Request is one call. Feature names the caller in the log (review.styleguide.batch, ...).
// Model empty means the default model. Images go before the prompt, each after its Label; at
// most MaxImages are sent and the rest are named in a note. WebSearch above 0 lets the API
// backend search the web up to that many times; the CLI backend never searches.
type Request struct {
	Feature   string
	System    string
	Prompt    string
	Model     string
	MaxTokens int
	Images    []Image
	WebSearch int
	/*
		NoFallback leaves the API's server-side refusal fallback off for this call (no fallbacks field,
		no anthropic-beta header). Off by default: the fallback is asked for whenever the model has one
		(HasFallback). A feature that does not want it, like the Haiku photo analysis, sets this.
	*/
	NoFallback bool
}

// Image is one JPEG the model looks at. Label is the text put right before it, so the model can
// tell which image is which (the order, the export name, the caption).
type Image struct {
	Label string
	JPEG  []byte
}

// MaxImages is the most images one call carries.
const MaxImages = 20

// Result is the reply text and what produced it. InputTokens is every input token, the cache
// writes and reads included; CacheWriteTokens (CacheWrite1hTokens of them to the one-hour cache)
// and CacheReadTokens tell those parts. CLICostUSD is the CLI's own total_cost_usd, when it gives
// one. WebSearches, Sources and Queries are what the API's web search did; they stay empty on the CLI.
// CacheTTLEstimated is set when the CLI wrote to the cache without saying how much went to the
// one-hour cache, so all of it counts as five-minute writes and the price is an estimate.
type Result struct {
	Text               string
	Backend            string
	Model              string
	InputTokens        int
	OutputTokens       int
	CacheWriteTokens   int
	CacheWrite1hTokens int
	CacheReadTokens    int
	CacheTTLEstimated  bool
	CLICostUSD         *float64
	WebSearches        int
	Sources            []Source
	Queries            []string
}

// Source is one page the web search returned.
type Source struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

/*
images is what a call sends: the first MaxImages, and a note naming the labels of the rest, so
the model knows they exist but are seen by name and caption only.
*/
func (r Request) images() ([]Image, string) {
	if len(r.Images) <= MaxImages {
		return r.Images, ""
	}
	rest := r.Images[MaxImages:]
	labels := make([]string, len(rest))
	for i, im := range rest {
		labels[i] = im.Label
	}
	return r.Images[:MaxImages], fmt.Sprintf("이미지는 앞의 %d장만 보낸다. 나머지 %d장(%s)은 이미지 없이 이름·캡션만 본다.",
		MaxImages, len(rest), strings.Join(labels, ", "))
}

// CallError is a backend that answered with a failure. Message never holds a key or a token.
type CallError struct {
	Backend string
	Status  int
	Type    string
	Message string
	// Fallback is true when the API refused for the spend cap, credit or billing: api-then-cli
	// sends the request to the CLI at once.
	Fallback bool
	// RateLimited is a 429 about request rates. api-then-cli waits RetryAfter, asks the API once
	// more, and sends the request to the CLI only if that is refused too.
	RateLimited bool
	RetryAfter  time.Duration
}

func (e *CallError) Error() string {
	var b strings.Builder
	b.WriteString(e.Backend)
	if e.Status != 0 {
		fmt.Fprintf(&b, " %d", e.Status)
	}
	if e.Type != "" {
		b.WriteString(" " + e.Type)
	}
	if e.Message != "" {
		b.WriteString(": " + e.Message)
	}
	return b.String()
}

// Call is the row a call starts with.
type Call struct {
	ID        string
	Feature   string
	Backend   string
	Model     string
	CreatedAt time.Time
}

// Store is the call log. Reserve counts today's calls and adds the new one in one step, so two
// callers can never both take the last call of the day.
type Store interface {
	Reserve(ctx context.Context, c Call, limit int, dayStart time.Time) (bool, error)
	Finish(ctx context.Context, id, status, model string, in, out, searches int, message *string) error
	Usage(ctx context.Context, dayStart time.Time) ([]BackendUsage, error)
}

type backend interface {
	call(ctx context.Context, req Request) (Result, error)
}

// Client is the Claude call layer.
type Client struct {
	mode        string
	api         backend
	cli         backend
	hasKey      bool
	hasToken    bool
	store       Store
	limit       int
	model       string
	modelStrong string
	secrets     []string
	cliPath     string
	now         func() time.Time
	/* sleep waits before the rate-limit retry. Tests replace it to skip the wait. */
	sleep func(ctx context.Context, d time.Duration) error
}

// New builds the client from settings. An unknown mode is treated as the default.
func New(cfg platform.LLMConfig, store Store) *Client {
	c := &Client{
		mode:        normalizeMode(cfg.Mode),
		api:         newAPI(cfg.APIBaseURL, cfg.APIKey),
		cli:         newCLI(cfg.CLIPath, cfg.CLIToken),
		hasKey:      cfg.APIKey != "",
		hasToken:    cfg.CLIToken != "",
		store:       store,
		limit:       cfg.DailyLimit,
		model:       cfg.Model,
		modelStrong: cfg.ModelStrong,
		secrets:     []string{cfg.APIKey, cfg.CLIToken},
		cliPath:     cfg.CLIPath,
		now:         time.Now,
		sleep:       sleepCtx,
	}
	if c.cliPath == "" {
		c.cliPath = "claude"
	}
	if c.model == "" {
		c.model = "claude-sonnet-5-5"
	}
	if c.modelStrong == "" {
		c.modelStrong = "claude-opus-5-5"
	}
	return c
}

func normalizeMode(m string) string {
	switch m = strings.ToLower(strings.TrimSpace(m)); m {
	case ModeAPI, ModeCLI, ModeAPIThenCLI:
		return m
	}
	if m != "" {
		slog.Warn("[Client] 모르는 YUUNNMY_LLM_MODE라 api-then-cli로 둔다", "mode", m)
	}
	return ModeAPIThenCLI
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

/*
Ready tells, before any work starts, whether the mode can call Claude at all: api needs a key,
cli needs the claude executable, api-then-cli needs one of the two. Features call it when a
request comes in, so a missing setting answers 503 LLM002 at once instead of a run that fails in
the background. It never calls Claude and reads no secret value.
*/
func (c *Client) Ready() error {
	switch c.mode {
	case ModeAPI:
		if !c.hasKey {
			return ErrNoAPIKey
		}
	case ModeCLI:
		if !c.hasCLI() {
			return ErrNoCLI
		}
	default:
		if !c.hasKey && !c.hasCLI() {
			return ErrNotConfigured
		}
	}
	return nil
}

/* hasCLI reports whether the claude executable is there: a path is checked as is, a bare name on PATH. */
func (c *Client) hasCLI() bool {
	_, err := exec.LookPath(c.cliPath)
	return err == nil
}

// Model is the default model, for many small calls.
func (c *Client) Model() string { return c.model }

// StrongModel is the model for the one call that matters most.
func (c *Client) StrongModel() string { return c.modelStrong }

// Generate sends one request to Claude by the client's mode. Every call it makes, failed ones
// included, is added to the context's Recorder when there is one (WithRecorder).
func (c *Client) Generate(ctx context.Context, req Request) (Result, error) {
	if strings.TrimSpace(req.Feature) == "" || strings.TrimSpace(req.Prompt) == "" {
		return Result{}, errors.New("llm: feature and prompt are required")
	}
	if req.Model == "" {
		req.Model = c.model
	}
	if req.MaxTokens <= 0 {
		req.MaxTokens = DefaultMaxTokens
	}
	switch c.mode {
	case ModeAPI:
		if !c.hasKey {
			return Result{}, ErrNoAPIKey
		}
		return c.run(ctx, BackendAPI, c.api, req)
	case ModeCLI:
		return c.run(ctx, BackendCLI, c.cli, req)
	}
	if !c.hasKey {
		slog.InfoContext(ctx, "[Client] API 키가 없어 CLI로 보냄", "feature", req.Feature)
		return c.run(ctx, BackendCLI, c.cli, req)
	}
	res, err := c.run(ctx, BackendAPI, c.api, req)
	var ce *CallError
	if err == nil || !errors.As(err, &ce) {
		return res, err
	}
	if ce.RateLimited {
		slog.WarnContext(ctx, "[Client] API 요청 속도 제한이라 기다린 뒤 API로 한 번 더 보냄", "feature", req.Feature,
			"wait", ce.RetryAfter.String())
		if werr := c.sleep(ctx, ce.RetryAfter); werr != nil {
			return Result{}, werr
		}
		res, err = c.run(ctx, BackendAPI, c.api, req)
		if err == nil || !errors.As(err, &ce) || !(ce.Fallback || ce.RateLimited) {
			return res, err
		}
	} else if !ce.Fallback {
		return res, err
	}
	slog.WarnContext(ctx, "[Client] API가 한도·잔액 부족이나 속도 제한으로 거절해 CLI로 다시 보냄", "feature", req.Feature,
		"status", ce.Status, "type", ce.Type)
	return c.run(ctx, BackendCLI, c.cli, req)
}

/* run takes one call out of today's limit, calls the backend, and records how it ended. */
func (c *Client) run(ctx context.Context, name string, b backend, req Request) (Result, error) {
	now := c.now().In(KST)
	call := Call{ID: ids.NewULID(), Feature: req.Feature, Backend: name, Model: req.Model, CreatedAt: now}
	ok, err := c.store.Reserve(ctx, call, c.limit, DayStart(now))
	if err != nil {
		return Result{}, err
	}
	if !ok {
		slog.WarnContext(ctx, "[Client] 하루 호출 한도를 넘어 거절", "feature", req.Feature, "limit", c.limit)
		return Result{}, ErrDailyLimit
	}
	res, err := b.call(ctx, req)
	if err != nil {
		err = c.scrub(err)
	}
	status, model := CallDone, res.Model
	if model == "" {
		model = req.Model
	}
	var message *string
	if err != nil {
		status = CallFailed
		m := truncate(err.Error(), maxMessage)
		message = &m
		slog.WarnContext(ctx, "[Client] Claude 호출 실패", "feature", req.Feature, "backend", name, "err", m)
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if ferr := c.store.Finish(finishCtx, call.ID, status, model, res.InputTokens, res.OutputTokens, res.WebSearches, message); ferr != nil {
		slog.ErrorContext(ctx, "[Client] 호출 기록 실패", "callId", call.ID, "err", ferr)
	}
	Record(ctx, req.Feature, name, model, status, res)
	if err != nil {
		return Result{}, err
	}
	res.Backend = name
	res.Model = model
	slog.InfoContext(ctx, "[Client] Claude 호출 끝", "feature", req.Feature, "backend", name, "model", model,
		"inputTokens", res.InputTokens, "outputTokens", res.OutputTokens, "cacheWriteTokens", res.CacheWriteTokens,
		"cacheReadTokens", res.CacheReadTokens, "images", min(len(req.Images), MaxImages),
		"webSearches", res.WebSearches)
	return res, nil
}

/* scrub removes any secret value from an error before it is stored, logged or returned. */
func (c *Client) scrub(err error) error {
	msg := Redact(err.Error(), c.secrets...)
	if msg == err.Error() {
		return err
	}
	var ce *CallError
	if errors.As(err, &ce) {
		cp := *ce
		cp.Message = Redact(ce.Message, c.secrets...)
		return &cp
	}
	return errors.New(msg)
}

// Redact replaces every secret in s with ***. Empty and very short secrets are skipped, so a
// one-letter value cannot shred a message.
func Redact(s string, secrets ...string) string {
	for _, v := range secrets {
		if len(v) >= 3 {
			s = strings.ReplaceAll(s, v, "***")
		}
	}
	return s
}

// DayStart is midnight, Korea time, of the day t falls on.
func DayStart(t time.Time) time.Time {
	k := t.In(KST)
	return time.Date(k.Year(), k.Month(), k.Day(), 0, 0, 0, 0, KST)
}

// BackendUsage is one backend's calls today.
type BackendUsage struct {
	Backend      string `json:"backend"`
	Calls        int    `json:"calls"`
	Failed       int    `json:"failed"`
	InputTokens  int64  `json:"inputTokens"`
	OutputTokens int64  `json:"outputTokens"`
	WebSearches  int64  `json:"webSearches"`
}

// Usage is today's calls against the limit. The booleans say whether each secret is set, never
// what it is.
type Usage struct {
	Date               string         `json:"date"`
	Mode               string         `json:"mode"`
	Limit              int            `json:"limit"`
	Used               int            `json:"used"`
	Remaining          int            `json:"remaining"`
	InputTokens        int64          `json:"inputTokens"`
	OutputTokens       int64          `json:"outputTokens"`
	WebSearches        int64          `json:"webSearches"`
	Backends           []BackendUsage `json:"backends"`
	Model              string         `json:"model"`
	ModelStrong        string         `json:"modelStrong"`
	APIKeyConfigured   bool           `json:"apiKeyConfigured"`
	CLITokenConfigured bool           `json:"cliTokenConfigured"`
}

// Usage reports today's calls.
func (c *Client) Usage(ctx context.Context) (Usage, error) {
	now := c.now().In(KST)
	rows, err := c.store.Usage(ctx, DayStart(now))
	if err != nil {
		return Usage{}, err
	}
	u := Usage{Date: now.Format("2006-01-02"), Mode: c.mode, Limit: c.limit, Backends: []BackendUsage{},
		Model: c.model, ModelStrong: c.modelStrong, APIKeyConfigured: c.hasKey, CLITokenConfigured: c.hasToken}
	for _, b := range []string{BackendAPI, BackendCLI} {
		x := BackendUsage{Backend: b}
		for _, r := range rows {
			if r.Backend == b {
				x = r
			}
		}
		u.Backends = append(u.Backends, x)
		u.Used += x.Calls
		u.InputTokens += x.InputTokens
		u.OutputTokens += x.OutputTokens
		u.WebSearches += x.WebSearches
	}
	u.Remaining = max(c.limit-u.Used, 0)
	return u, nil
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
