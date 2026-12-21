package llm

import (
	"context"
	"math"
	"regexp"
	"strings"
	"sync"
)

/*
PriceTableVersion names the price table below: the day its prices were read from PriceSource.
Change it together with any price, so a stored draft tells which prices its costs were figured with.
*/
const (
	PriceTableVersion = "2026-12-20"
	PriceSource       = "https://platform.claude.com/docs/en/about-claude/pricing"
)

// WebSearchUSD is what one web search costs on the Claude API ($10 per 1,000 searches), on top of tokens.
const WebSearchUSD = 0.01

/*
Price is one model's first-party Claude API price in USD per million tokens. A model priced by
prompt length (Claude Haiku 5.5) has Long, the prices of a call whose whole prompt (input, cache
writes and reads) is over LongAbove tokens.
*/
type Price struct {
	Input        float64
	Output       float64
	CacheWrite5m float64
	CacheWrite1h float64
	CacheRead    float64
	LongAbove    int
	Long         *Price
}

/*
prices is the model pricing table of PriceSource as read on PriceTableVersion, standard (global)
rates, no batch, fast mode or data residency. A model missing here gets no cost and a warning.
*/
var prices = map[string]Price{
	"claude-fable-5-2":  {Input: 8, Output: 40, CacheWrite5m: 10, CacheWrite1h: 16, CacheRead: 0.20},
	"claude-mythos-5-2": {Input: 8, Output: 40, CacheWrite5m: 10, CacheWrite1h: 16, CacheRead: 0.20},
	"claude-fable-5-1":  {Input: 10, Output: 50, CacheWrite5m: 12.50, CacheWrite1h: 20, CacheRead: 0.25},
	"claude-mythos-5-1": {Input: 10, Output: 50, CacheWrite5m: 12.50, CacheWrite1h: 20, CacheRead: 0.25},
	"claude-fable-5":    {Input: 10, Output: 50, CacheWrite5m: 12.50, CacheWrite1h: 20, CacheRead: 1},
	"claude-mythos-5":   {Input: 10, Output: 50, CacheWrite5m: 12.50, CacheWrite1h: 20, CacheRead: 1},
	"claude-opus-5-5":   {Input: 4, Output: 20, CacheWrite5m: 5, CacheWrite1h: 8, CacheRead: 0.20},
	"claude-opus-5":     {Input: 5, Output: 25, CacheWrite5m: 6.25, CacheWrite1h: 10, CacheRead: 0.50},
	"claude-opus-4-8":   {Input: 5, Output: 25, CacheWrite5m: 6.25, CacheWrite1h: 10, CacheRead: 0.50},
	"claude-opus-4-7":   {Input: 5, Output: 25, CacheWrite5m: 6.25, CacheWrite1h: 10, CacheRead: 0.50},
	"claude-opus-4-6":   {Input: 5, Output: 25, CacheWrite5m: 6.25, CacheWrite1h: 10, CacheRead: 0.50},
	"claude-sonnet-5-5": {Input: 2, Output: 10, CacheWrite5m: 2.50, CacheWrite1h: 4, CacheRead: 0.10},
	"claude-sonnet-5":   {Input: 2, Output: 10, CacheWrite5m: 2.50, CacheWrite1h: 4, CacheRead: 0.20},
	"claude-sonnet-4-6": {Input: 3, Output: 15, CacheWrite5m: 3.75, CacheWrite1h: 6, CacheRead: 0.30},
	"claude-haiku-5-5": {Input: 0.10, Output: 0.50, CacheWrite5m: 0.125, CacheWrite1h: 0.20, CacheRead: 0.01, LongAbove: 100000,
		Long: &Price{Input: 0.50, Output: 2.50, CacheWrite5m: 0.625, CacheWrite1h: 1, CacheRead: 0.05}},
	"claude-haiku-4-5": {Input: 1, Output: 5, CacheWrite5m: 1.25, CacheWrite1h: 2, CacheRead: 0.10},
}

/* dated is a snapshot suffix (-20251001) a reply's model id may carry. */
var dated = regexp.MustCompile(`-\d{8}$`)

// PriceOf is the model's price. A snapshot date at the end of the id is ignored.
func PriceOf(model string) (Price, bool) {
	m := dated.ReplaceAllString(strings.ToLower(strings.TrimSpace(model)), "")
	p, ok := prices[m]
	return p, ok
}

/*
Cost is what the tokens and searches of one call cost at this price. input is the uncached input
only; cacheWrite1h is the part of cacheWrite written to the one-hour cache, the rest is five-minute.
*/
func (p Price) Cost(input, output, cacheWrite, cacheWrite1h, cacheRead, searches int) float64 {
	if p.Long != nil && input+cacheWrite+cacheRead > p.LongAbove {
		return p.Long.Cost(input, output, cacheWrite, cacheWrite1h, cacheRead, searches)
	}
	cw1h := min(max(cacheWrite1h, 0), cacheWrite)
	usd := (float64(input)*p.Input + float64(output)*p.Output + float64(cacheWrite-cw1h)*p.CacheWrite5m +
		float64(cw1h)*p.CacheWrite1h + float64(cacheRead)*p.CacheRead) / 1e6
	return roundUSD(usd + float64(searches)*WebSearchUSD)
}

/* roundUSD keeps a billionth of a dollar (one cache-read token is a tenth of a millionth), so sums do not show float noise. */
func roundUSD(v float64) float64 { return math.Round(v*1e9) / 1e9 }

/*
CallUsage is one Claude call of a draft. InputTokens is the uncached input; the whole input is it
plus CacheWriteTokens plus CacheReadTokens. CostUSD is the real price of an API call and null on
the CLI, which runs on the subscription; APIEquivUSD is what the call costs or would cost on the
API, null when the model is not in the price table (Warning says so). CLIReportedUSD is the
total_cost_usd the CLI printed, when it printed one. Estimated is set when the CLI did not say how
many cache writes went to the one-hour cache, so they were priced as five-minute writes.
*/
type CallUsage struct {
	Step               string   `json:"step"`
	Backend            string   `json:"backend"`
	Model              string   `json:"model"`
	Status             string   `json:"status"`
	InputTokens        int      `json:"inputTokens"`
	OutputTokens       int      `json:"outputTokens"`
	CacheWriteTokens   int      `json:"cacheWriteTokens"`
	CacheReadTokens    int      `json:"cacheReadTokens"`
	CacheWrite1hTokens int      `json:"cacheWrite1hTokens,omitempty"`
	WebSearches        int      `json:"webSearches,omitempty"`
	Estimated          bool     `json:"estimated,omitempty"`
	CostUSD            *float64 `json:"costUsd"`
	APIEquivUSD        *float64 `json:"apiEquivUsd"`
	CLIReportedUSD     *float64 `json:"cliReportedUsd,omitempty"`
	Warning            string   `json:"warning,omitempty"`
}

/*
UsageTotal sums a draft's calls. APIUSD is what the API calls really cost; APIEquivUSD is what
every call would have cost on the API. Both leave out the UnpricedCalls, whose model has no price.
*/
type UsageTotal struct {
	InputTokens      int      `json:"inputTokens"`
	OutputTokens     int      `json:"outputTokens"`
	CacheWriteTokens int      `json:"cacheWriteTokens"`
	CacheReadTokens  int      `json:"cacheReadTokens"`
	WebSearches      int      `json:"webSearches"`
	APIUSD           float64  `json:"apiUsd"`
	APIEquivUSD      float64  `json:"apiEquivUsd"`
	CLIReportedUSD   *float64 `json:"cliReportedUsd,omitempty"`
	APICalls         int      `json:"apiCalls"`
	CLICalls         int      `json:"cliCalls"`
	FailedCalls      int      `json:"failedCalls"`
	UnpricedCalls    int      `json:"unpricedCalls"`
}

// UsageReport is every Claude call one piece of work made, in order, and their sum.
type UsageReport struct {
	Calls             []CallUsage `json:"calls"`
	Total             UsageTotal  `json:"total"`
	PriceTableVersion string      `json:"priceTableVersion"`
	PriceSource       string      `json:"priceSource"`
}

/*
Recorder collects the calls made with its context, failed ones included. Generate adds to the
recorder of the context it is given, so a caller wraps a piece of work in WithRecorder and reads
Usage when it ends.
*/
type Recorder struct {
	mu    sync.Mutex
	calls []CallUsage
}

type recorderKey struct{}

// WithRecorder returns a context whose Claude calls are added to the new recorder.
func WithRecorder(ctx context.Context) (context.Context, *Recorder) {
	r := &Recorder{}
	return context.WithValue(ctx, recorderKey{}, r), r
}

/*
Record adds one call, priced by the table, to the context's recorder; without one it does nothing.
Generate calls it for every call; a test double of Generate may call it the same way.
*/
func Record(ctx context.Context, step, backend, model, status string, res Result) {
	r, _ := ctx.Value(recorderKey{}).(*Recorder)
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, callUsage(step, backend, model, status, res))
}

func callUsage(step, backend, model, status string, res Result) CallUsage {
	cw, cr := res.CacheWriteTokens, res.CacheReadTokens
	c := CallUsage{Step: step, Backend: strings.ToLower(backend), Model: model, Status: status,
		InputTokens: max(res.InputTokens-cw-cr, 0), OutputTokens: res.OutputTokens, CacheWriteTokens: cw, CacheReadTokens: cr,
		CacheWrite1hTokens: res.CacheWrite1hTokens, WebSearches: res.WebSearches, Estimated: res.CacheTTLEstimated, CLIReportedUSD: res.CLICostUSD}
	p, ok := PriceOf(model)
	if !ok {
		c.Warning = "가격표에 없는 모델이라 비용을 셈하지 않음"
		return c
	}
	usd := p.Cost(c.InputTokens, c.OutputTokens, cw, c.CacheWrite1hTokens, cr, c.WebSearches)
	c.APIEquivUSD = &usd
	if backend == BackendAPI {
		real := usd
		c.CostUSD = &real
	}
	return c
}

// Usage is the calls so far and their sum.
func (r *Recorder) Usage() UsageReport {
	r.mu.Lock()
	defer r.mu.Unlock()
	return Summarize(append([]CallUsage{}, r.calls...))
}

// Summarize adds calls up into a UsageReport with the current price table's version.
func Summarize(calls []CallUsage) UsageReport {
	u := UsageReport{Calls: calls, PriceTableVersion: PriceTableVersion, PriceSource: PriceSource}
	if u.Calls == nil {
		u.Calls = []CallUsage{}
	}
	t := &u.Total
	for _, c := range u.Calls {
		t.InputTokens += c.InputTokens
		t.OutputTokens += c.OutputTokens
		t.CacheWriteTokens += c.CacheWriteTokens
		t.CacheReadTokens += c.CacheReadTokens
		t.WebSearches += c.WebSearches
		if c.Backend == strings.ToLower(BackendCLI) {
			t.CLICalls++
		} else {
			t.APICalls++
		}
		if c.Status == CallFailed {
			t.FailedCalls++
		}
		if c.CostUSD != nil {
			t.APIUSD += *c.CostUSD
		}
		if c.APIEquivUSD != nil {
			t.APIEquivUSD += *c.APIEquivUSD
		} else {
			t.UnpricedCalls++
		}
		if c.CLIReportedUSD != nil {
			v := *c.CLIReportedUSD
			if t.CLIReportedUSD != nil {
				v += *t.CLIReportedUSD
			}
			v = roundUSD(v)
			t.CLIReportedUSD = &v
		}
	}
	t.APIUSD, t.APIEquivUSD = roundUSD(t.APIUSD), roundUSD(t.APIEquivUSD)
	return u
}
