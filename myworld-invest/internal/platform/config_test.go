package platform

import "testing"

func TestRealtimeQuotesAreOnAndPointAtTossUnlessTold(t *testing.T) {
	for _, k := range []string{"INVEST_QUOTE_REALTIME", "TOSS_WS_URL", "TOSS_API_URL"} {
		t.Setenv(k, "")
	}
	cfg := Load()
	if !cfg.QuoteRealtime || cfg.URLs.TossWS != "wss://openapi-ws.tossinvest.com/ws/v1" || cfg.URLs.Toss != "https://openapi.tossinvest.com" {
		t.Fatalf("defaults: realtime %v, ws %q, api %q", cfg.QuoteRealtime, cfg.URLs.TossWS, cfg.URLs.Toss)
	}

	t.Setenv("INVEST_QUOTE_REALTIME", "False")
	t.Setenv("TOSS_WS_URL", "ws://localhost:9000/ws/v1")
	t.Setenv("TOSS_API_URL", "http://localhost:9001")
	cfg = Load()
	if cfg.QuoteRealtime || cfg.URLs.TossWS != "ws://localhost:9000/ws/v1" || cfg.URLs.Toss != "http://localhost:9001" {
		t.Fatalf("overridden: realtime %v, ws %q, api %q", cfg.QuoteRealtime, cfg.URLs.TossWS, cfg.URLs.Toss)
	}
	if other := DefaultURLs(); cfg.URLs.KIS != other.KIS || cfg.URLs.Kiwoom != other.Kiwoom {
		t.Fatal("only the Toss addresses may be overridden")
	}
}
