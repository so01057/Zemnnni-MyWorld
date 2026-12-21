package llm

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestPriceCostMatchesHandCalculation(t *testing.T) {
	sonnet, ok := PriceOf("claude-sonnet-5-5")
	if !ok {
		t.Fatal("claude-sonnet-5-5 has a price")
	}
	/* 1000×2 + 200×10 + 300×2.5 (5m writes) + 100×4 (1h writes) + 2000×0.10 = 5350 per million, + 1 search × 0.01 */
	if got := sonnet.Cost(1000, 200, 400, 100, 2000, 1); !near(got, 0.01535) {
		t.Fatalf("sonnet cost = %v", got)
	}
	opus, _ := PriceOf("claude-opus-5-5")
	/* 500×4 + 100×20 = 4000 per million */
	if got := opus.Cost(500, 100, 0, 0, 0, 0); !near(got, 0.004) {
		t.Fatalf("opus cost = %v", got)
	}
	haiku, _ := PriceOf("claude-haiku-5-5")
	/* up to 100,000 prompt tokens: 100000×0.10 = 0.01; over it the whole call is long: 99000×0.50 + 1001×0.05 */
	if got := haiku.Cost(100000, 0, 0, 0, 0, 0); !near(got, 0.01) {
		t.Fatalf("short haiku cost = %v", got)
	}
	if got := haiku.Cost(99000, 0, 0, 0, 1001, 0); !near(got, 0.04955005) {
		t.Fatalf("long haiku cost = %v", got)
	}
	if _, ok := PriceOf("claude-haiku-4-5-20251001"); !ok {
		t.Fatal("a dated model id uses its model's price")
	}
}

func TestUnknownModelHasNoCostAndAWarning(t *testing.T) {
	ctx, rec := WithRecorder(context.Background())
	Record(ctx, "step.a", BackendAPI, "claude-made-up-9", CallDone, Result{InputTokens: 10, OutputTokens: 5})
	Record(ctx, "step.b", BackendAPI, "claude-opus-5-5", CallDone, Result{InputTokens: 500, OutputTokens: 100})
	u := rec.Usage()
	c := u.Calls[0]
	if c.CostUSD != nil || c.APIEquivUSD != nil || c.Warning == "" {
		t.Fatalf("unpriced call = %+v", c)
	}
	if u.Total.UnpricedCalls != 1 || !near(u.Total.APIUSD, 0.004) || !near(u.Total.APIEquivUSD, 0.004) || u.Total.APICalls != 2 {
		t.Fatalf("total = %+v", u.Total)
	}
	b, _ := json.Marshal(c)
	if !strings.Contains(string(b), `"costUsd":null`) || !strings.Contains(string(b), `"apiEquivUsd":null`) {
		t.Fatalf("unpriced costs are null: %s", b)
	}
}

func TestRecordWithoutRecorderDoesNothing(t *testing.T) {
	Record(context.Background(), "step", BackendAPI, "claude-opus-5-5", CallDone, Result{})
}

/*
One draft's calls on api-then-cli: an API answer with cache tokens, an API answer cut at max_tokens
(failed, its tokens still spent), and an API call refused for billing that goes to the CLI, whose
JSON carries cache tokens and total_cost_usd.
*/
func TestRecorderSumsMixedAPIAndCLICalls(t *testing.T) {
	s := newSetup(t, ModeAPIThenCLI, testKey, "cached", 50)
	s.api.answers(
		`{"model":"claude-sonnet-5-5","content":[{"type":"text","text":"답"}],"stop_reason":"end_turn",
			"usage":{"input_tokens":100,"output_tokens":20,"cache_creation_input_tokens":200,"cache_read_input_tokens":1000}}`,
		`{"model":"claude-sonnet-5-5","content":[{"type":"text","text":"잘린"}],"stop_reason":"max_tokens",
			"usage":{"input_tokens":10,"output_tokens":30}}`)
	ctx, rec := WithRecorder(context.Background())
	if _, err := s.client.Generate(ctx, Request{Feature: "step.write", Prompt: "p"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.client.Generate(ctx, Request{Feature: "step.revise", Prompt: "p"}); err == nil {
		t.Fatal("a cut answer fails")
	}
	s.api.set(http.StatusPaymentRequired, errBody("billing_error", "payment problem"))
	res, err := s.client.Generate(ctx, Request{Feature: "step.review", Prompt: "p"})
	if err != nil || res.Backend != BackendCLI {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if res.InputTokens != 49 || res.CacheWriteTokens != 40 || res.CacheWrite1hTokens != 40 || res.CacheReadTokens != 2 ||
		res.CLICostUSD == nil || *res.CLICostUSD != 0.5 {
		t.Fatalf("the CLI's cache tokens and cost are read: %+v", res)
	}
	u := rec.Usage()
	if len(u.Calls) != 4 {
		t.Fatalf("calls = %+v", u.Calls)
	}
	first, cut, refused, cli := u.Calls[0], u.Calls[1], u.Calls[2], u.Calls[3]
	/* (100×2 + 20×10 + 200×2.5 + 1000×0.10) / 1e6 */
	if first.Backend != "api" || first.InputTokens != 100 || first.CacheWriteTokens != 200 || first.CacheReadTokens != 1000 ||
		first.CostUSD == nil || !near(*first.CostUSD, 0.001) || !near(*first.APIEquivUSD, 0.001) || first.Status != CallDone {
		t.Fatalf("first = %+v", first)
	}
	/* (10×2 + 30×10) / 1e6 */
	if cut.Status != CallFailed || cut.OutputTokens != 30 || cut.CostUSD == nil || !near(*cut.CostUSD, 0.00032) {
		t.Fatalf("cut = %+v", cut)
	}
	if refused.Status != CallFailed || refused.InputTokens != 0 || refused.CostUSD == nil || *refused.CostUSD != 0 {
		t.Fatalf("refused = %+v", refused)
	}
	/* (7×2 + 3×10 + 40×4 (1h writes) + 2×0.10) / 1e6 */
	if cli.Backend != "cli" || cli.CostUSD != nil || cli.APIEquivUSD == nil || !near(*cli.APIEquivUSD, 0.0002042) ||
		cli.CLIReportedUSD == nil || *cli.CLIReportedUSD != 0.5 || cli.CacheWriteTokens != 40 || cli.CacheReadTokens != 2 || cli.InputTokens != 7 {
		t.Fatalf("cli = %+v", cli)
	}
	tot := u.Total
	if tot.APICalls != 3 || tot.CLICalls != 1 || tot.FailedCalls != 2 || tot.InputTokens != 117 || tot.OutputTokens != 53 ||
		tot.CacheWriteTokens != 240 || tot.CacheReadTokens != 1002 || !near(tot.APIUSD, 0.00132) || !near(tot.APIEquivUSD, 0.0015242) ||
		tot.CLIReportedUSD == nil || *tot.CLIReportedUSD != 0.5 || tot.UnpricedCalls != 0 || u.PriceTableVersion != PriceTableVersion {
		t.Fatalf("total = %+v", tot)
	}
	calls := s.store.list()
	if calls[0].in != 1300 || calls[1].out != 30 {
		t.Fatalf("the call log keeps every input token and a failed call's tokens: %+v", calls)
	}
}

/* A CLI answer without cache_creation prices its cache writes as five-minute ones and says that is an estimate. */
func TestCLICacheWritesWithoutTheirLifetimeAreAnEstimate(t *testing.T) {
	for name, tc := range map[string]struct {
		usage     string
		estimated bool
		oneHour   int
	}{
		"split given":   {`{"input_tokens":7,"cache_creation_input_tokens":40,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":40}}`, false, 40},
		"split missing": {`{"input_tokens":7,"cache_creation_input_tokens":40}`, true, 0},
		"no writes":     {`{"input_tokens":7,"cache_read_input_tokens":2}`, false, 0},
	} {
		var o cliOutput
		if err := json.Unmarshal([]byte(`{"type":"result","usage":`+tc.usage+`}`), &o); err != nil {
			t.Fatal(err)
		}
		res := o.spent("claude-opus-5-5")
		c := callUsage("step", BackendCLI, "claude-opus-5-5", CallDone, res)
		if res.CacheTTLEstimated != tc.estimated || c.Estimated != tc.estimated || c.CacheWrite1hTokens != tc.oneHour {
			t.Errorf("%s: result %+v, usage %+v", name, res, c)
		}
		raw, _ := json.Marshal(c)
		if strings.Contains(string(raw), `"estimated":true`) != tc.estimated {
			t.Errorf("%s: %s", name, raw)
		}
	}
}
