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
	if other := DefaultURLs(); cfg.URLs.Yahoo != other.Yahoo || cfg.URLs.Naver != other.Naver {
		t.Fatal("only the Toss addresses may be overridden")
	}
}

func TestTossAPIURLIsHTTPSOrLocal(t *testing.T) {
	for url, ok := range map[string]bool{
		"https://openapi.tossinvest.com":         true,
		"https://toss.example.test":              true,
		"https://toss.example.test:8443/base":    true,
		"http://localhost:9001":                  true,
		"http://127.0.0.1:9001":                  true,
		"http://[::1]:9001":                      true,
		"http://toss.example.test":               false,
		"http://10.0.0.7:9001":                   false,
		"http://localhost.example.test":          false,
		"https://someone@toss.example.test":      false,
		"https://someone:word@toss.example.test": false,
		"http://someone@localhost:9001":          false,
		"wss://toss.example.test":                false,
		"ftp://toss.example.test":                false,
		"file:///tmp/toss":                       false,
		"toss.example.test":                      false,
		"//toss.example.test":                    false,
		"https://":                               false,
		"https://:8443":                          false,
		"http://":                                false,
		"::":                                     false,
	} {
		cfg := Config{URLs: URLs{Toss: url}}
		if err := cfg.Check(); (err == nil) != ok {
			t.Errorf("Check(%q) = %v", url, err)
		}
	}
	t.Setenv("TOSS_API_URL", "")
	if err := Load().Check(); err != nil {
		t.Fatalf("default: %v", err)
	}
	t.Setenv("TOSS_API_URL", "http://toss.example.test")
	if err := Load().Check(); err == nil {
		t.Fatal("a plain http address outside this machine must stop the start")
	}
}
