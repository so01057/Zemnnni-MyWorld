package platform

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestLoadConfigDefaults(t *testing.T) {
	t.Setenv("YUUNNMY_NAVER_BLOG_ID", "")
	t.Setenv("YUUNNMY_NAVER_REQUEST_DELAY_MS", "")
	c := LoadConfig()
	if c.Port != "8086" || c.NaverBlogID != "" || c.NaverBaseURL != "https://blog.naver.com" ||
		c.RequestDelay != 1500*time.Millisecond || c.RequestJitter != time.Second || c.PageDelay != 800*time.Millisecond {
		t.Fatalf("defaults = %+v", c)
	}
}

func TestLoadConfigKeepsTheRequestDelayFloor(t *testing.T) {
	t.Setenv("YUUNNMY_NAVER_REQUEST_DELAY_MS", "200")
	if c := LoadConfig(); c.RequestDelay != MinRequestDelay {
		t.Fatalf("delay = %v, want %v", c.RequestDelay, MinRequestDelay)
	}
	t.Setenv("YUUNNMY_NAVER_REQUEST_DELAY_MS", "3000")
	if c := LoadConfig(); c.RequestDelay != 3*time.Second {
		t.Fatalf("delay = %v", c.RequestDelay)
	}
}

func TestLoadConfigLLMDefaults(t *testing.T) {
	for _, k := range []string{"YUUNNMY_LLM_MODE", "YUUNNMY_ANTHROPIC_API_KEY", "YUUNNMY_CLAUDE_MODEL", "YUUNNMY_CLAUDE_MODEL_STRONG",
		"YUUNNMY_CLAUDE_CLI_PATH", "CLAUDE_CODE_OAUTH_TOKEN", "YUUNNMY_LLM_DAILY_LIMIT", "YUUNNMY_ANTHROPIC_BASE_URL"} {
		t.Setenv(k, "")
	}
	l := LoadConfig().LLM
	if l.Mode != "api-then-cli" || l.APIKey != "" || l.CLIToken != "" || l.Model != "claude-sonnet-5-5" ||
		l.ModelStrong != "claude-opus-5-5" || l.CLIPath != "claude" || l.DailyLimit != 50 || l.APIBaseURL != "https://api.anthropic.com" {
		t.Fatalf("llm defaults = %+v", l)
	}
	t.Setenv("YUUNNMY_LLM_DAILY_LIMIT", "0")
	if l := LoadConfig().LLM; l.DailyLimit != 0 {
		t.Fatalf("limit 0 must stay 0: %+v", l)
	}
}

func TestLoadConfigStorageDefaults(t *testing.T) {
	for _, k := range []string{"STORAGE_ENDPOINT", "STORAGE_ACCESS_KEY", "STORAGE_SECRET_KEY", "STORAGE_BUCKET", "STORAGE_REGION", "STORAGE_LOCAL_DIR"} {
		t.Setenv(k, "")
	}
	s := LoadConfig().Storage
	if s.Endpoint != "" || s.Bucket != "yuunnmy-review" || s.Region != "us-east-1" || s.AccessKey != "" {
		t.Fatalf("storage defaults = %+v", s)
	}
	t.Setenv("STORAGE_ENDPOINT", "http://minio.test:9000/")
	t.Setenv("STORAGE_BUCKET", "other")
	if s := LoadConfig().Storage; s.Endpoint != "http://minio.test:9000" || s.Bucket != "other" {
		t.Fatalf("storage = %+v", s)
	}
}

func TestDraftMinCharsFallsBackWithAWarning(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	for _, v := range []string{"-1", "many"} {
		logs.Reset()
		t.Setenv("YUUNNMY_DRAFT_MIN_CHARS", v)
		if c := LoadConfig(); c.DraftMinChars != DefaultDraftMinChars || !strings.Contains(logs.String(), "YUUNNMY_DRAFT_MIN_CHARS") {
			t.Fatalf("%q: min = %d, log = %q", v, c.DraftMinChars, logs.String())
		}
	}
	logs.Reset()
	t.Setenv("YUUNNMY_DRAFT_MIN_CHARS", "0")
	if c := LoadConfig(); c.DraftMinChars != 0 || logs.Len() != 0 {
		t.Fatalf("0 turns the check off without a warning: %d, %q", c.DraftMinChars, logs.String())
	}
}

func TestLoadConfigNaverSearch(t *testing.T) {
	for _, k := range []string{"YUUNNMY_NAVER_SEARCH_BASE_URL", "YUUNNMY_NAVER_SEARCH_CLIENT_ID", "YUUNNMY_NAVER_SEARCH_CLIENT_SECRET"} {
		t.Setenv(k, "")
	}
	if n := LoadConfig().NaverSearch; n.BaseURL != "https://naverapihub.apigw.ntruss.com" || n.ClientID != "" || n.ClientSecret != "" {
		t.Fatalf("search defaults = %+v", n)
	}
	t.Setenv("YUUNNMY_NAVER_SEARCH_CLIENT_ID", " test-id ")
	if n := LoadConfig().NaverSearch; n.ClientID != "test-id" {
		t.Fatalf("search = %+v", n)
	}
}

func TestLoadConfigNaverMap(t *testing.T) {
	for _, k := range []string{"YUUNNMY_NAVER_MAP_BASE_URL", "YUUNNMY_NAVER_MAP_CLIENT_ID", "YUUNNMY_NAVER_MAP_CLIENT_SECRET"} {
		t.Setenv(k, "")
	}
	t.Setenv("YUUNNMY_NAVER_SEARCH_CLIENT_ID", "search-id")
	if n := LoadConfig().NaverMap; n.BaseURL != "https://maps.apigw.ntruss.com" || n.ClientID != "" || n.ClientSecret != "" {
		t.Fatalf("map defaults must not take the search keys: %+v", n)
	}
	t.Setenv("YUUNNMY_NAVER_MAP_BASE_URL", "http://127.0.0.1:1")
	t.Setenv("YUUNNMY_NAVER_MAP_CLIENT_ID", " map-id ")
	t.Setenv("YUUNNMY_NAVER_MAP_CLIENT_SECRET", " map-word ")
	if n := LoadConfig().NaverMap; n.BaseURL != "http://127.0.0.1:1" || n.ClientID != "map-id" || n.ClientSecret != "map-word" {
		t.Fatalf("map = %+v", n)
	}
}

func TestDraftOutputCaps(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	t.Setenv("YUUNNMY_WRITER_MAX_TOKENS", "")
	t.Setenv("YUUNNMY_EDITOR_MAX_TOKENS", "")
	if c := LoadConfig(); c.WriterMaxTokens != 128000 || c.EditorMaxTokens != 128000 || logs.Len() != 0 {
		t.Fatalf("defaults = %d, %d, %q", c.WriterMaxTokens, c.EditorMaxTokens, logs.String())
	}
	t.Setenv("YUUNNMY_WRITER_MAX_TOKENS", "20000")
	t.Setenv("YUUNNMY_EDITOR_MAX_TOKENS", " 6000 ")
	if c := LoadConfig(); c.WriterMaxTokens != 20000 || c.EditorMaxTokens != 6000 {
		t.Fatalf("set = %d, %d", c.WriterMaxTokens, c.EditorMaxTokens)
	}
	t.Setenv("YUUNNMY_WRITER_MAX_TOKENS", "128000")
	t.Setenv("YUUNNMY_EDITOR_MAX_TOKENS", "128000")
	if c := LoadConfig(); c.WriterMaxTokens != 128000 || c.EditorMaxTokens != 128000 {
		t.Fatalf("the cap itself = %d, %d", c.WriterMaxTokens, c.EditorMaxTokens)
	}
	for _, tc := range []struct {
		value          string
		writer, editor int
	}{
		{"500", MinMaxTokens, MinMaxTokens},
		{"-5", MinMaxTokens, MinMaxTokens},
		{"999", MinMaxTokens, MinMaxTokens},
		{"200000", MaxMaxTokens, MaxMaxTokens},
		{"128001", MaxMaxTokens, MaxMaxTokens},
		{"abc", DefaultWriterMaxTokens, DefaultEditorMaxTokens},
		{"1.5", DefaultWriterMaxTokens, DefaultEditorMaxTokens},
	} {
		logs.Reset()
		t.Setenv("YUUNNMY_WRITER_MAX_TOKENS", tc.value)
		t.Setenv("YUUNNMY_EDITOR_MAX_TOKENS", tc.value)
		c := LoadConfig()
		if c.WriterMaxTokens != tc.writer || c.EditorMaxTokens != tc.editor ||
			!strings.Contains(logs.String(), "YUUNNMY_WRITER_MAX_TOKENS") || !strings.Contains(logs.String(), "YUUNNMY_EDITOR_MAX_TOKENS") {
			t.Fatalf("%q: writer = %d, editor = %d, log = %q", tc.value, c.WriterMaxTokens, c.EditorMaxTokens, logs.String())
		}
	}
}

func TestLoadConfigNotify(t *testing.T) {
	for _, k := range []string{"YUUNNMY_NOTIFY_ENABLED", "YUUNNMY_NOTIFY_RELAY_INTERVAL_MS", "REDIS_HOST", "REDIS_PORT", "REDIS_PASSWORD"} {
		t.Setenv(k, "")
	}
	if n := LoadConfig().Notify; n.Enabled || n.RelayEvery != 2*time.Second || n.RedisHost != "" || n.RedisPort != "6379" || n.RedisPassword != "" {
		t.Fatalf("defaults = %+v", n)
	}
	for _, v := range []string{"N", "y", "true", "1"} {
		t.Setenv("YUUNNMY_NOTIFY_ENABLED", v)
		if LoadConfig().Notify.Enabled {
			t.Fatalf("%q must not turn notifications on, only Y does", v)
		}
	}
	t.Setenv("YUUNNMY_NOTIFY_ENABLED", "Y")
	t.Setenv("YUUNNMY_NOTIFY_RELAY_INTERVAL_MS", "500")
	t.Setenv("REDIS_HOST", "redis.example")
	t.Setenv("REDIS_PORT", "6380")
	if n := LoadConfig().Notify; !n.Enabled || n.RelayEvery != 500*time.Millisecond || n.RedisHost != "redis.example" || n.RedisPort != "6380" {
		t.Fatalf("set = %+v", n)
	}
	for _, v := range []string{"0", "-5", "soon"} {
		t.Setenv("YUUNNMY_NOTIFY_RELAY_INTERVAL_MS", v)
		if n := LoadConfig().Notify; n.RelayEvery != DefaultNotifyRelayEvery {
			t.Fatalf("%q must fall back to the default, got %v", v, n.RelayEvery)
		}
	}
}

func TestLoadConfigWithdrawalEvery(t *testing.T) {
	for v, want := range map[string]time.Duration{"": DefaultWithdrawalEvery, "0": DefaultWithdrawalEvery, "-1": DefaultWithdrawalEvery,
		"soon": DefaultWithdrawalEvery, "500": 500 * time.Millisecond} {
		t.Setenv("WITHDRAWAL_CONSUME_INTERVAL_MS", v)
		if got := LoadConfig().WithdrawalEvery; got != want {
			t.Fatalf("WITHDRAWAL_CONSUME_INTERVAL_MS=%q: %v, want %v", v, got, want)
		}
	}
}
