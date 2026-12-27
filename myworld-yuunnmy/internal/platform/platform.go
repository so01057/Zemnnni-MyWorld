// Package platform holds the wiring every feature of the service needs at startup: settings from
// the environment, the Postgres pool, and goose migrations.
package platform

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Config is read once at startup. Secrets have no defaults: a missing DB_PASSWORD stays empty,
// which only works against the local trust-auth Postgres.
type Config struct {
	Port       string
	DBURL      string
	DBUser     string
	DBPassword string
	// NaverBlogID is the blog the review feature collects. Empty means collection is off. It is
	// only ever read from the environment, never written in the repository.
	NaverBlogID string
	// NaverBaseURL is https://blog.naver.com, or a fake server in tests and local checks.
	NaverBaseURL string
	// Pauses between Naver requests. RequestDelay never goes below MinRequestDelay.
	RequestDelay  time.Duration
	RequestJitter time.Duration
	PageDelay     time.Duration
	// LLM is how the service calls Claude. See internal/llm.
	LLM LLMConfig
	// Storage holds the review photos. See internal/objectstore.
	Storage StorageConfig
	// DraftMinChars is the shortest draft body the MIN_LENGTH check accepts; zero turns it off.
	DraftMinChars int
	// NaverSearch is the Naver search API the review form's store search calls. See
	// internal/review/places.
	NaverSearch NaverSearchConfig
	// NaverMap is the Naver Maps API the review form's address search calls. Its keys are not the
	// search's.
	NaverMap NaverMapConfig
	// WriterMaxTokens and EditorMaxTokens are the output caps of the draft writer's calls (first
	// draft and fixes) and of the editor's review, each between MinMaxTokens and MaxMaxTokens.
	WriterMaxTokens int
	EditorMaxTokens int
	// PhotoAnalysisModel is the cheap multimodal model that reads every photo before the writer
	// (YUUNNMY_PHOTO_ANALYSIS_MODEL, default claude-haiku-5-5).
	PhotoAnalysisModel string
	// Notify is how draft results reach the notification service. See NotifyConfig.
	Notify NotifyConfig
	// WithdrawalEvery is how often the user-withdrawn stream is read (WITHDRAWAL_CONSUME_INTERVAL_MS,
	// the same name as the other services). It reads from the Redis in Notify, whether or not
	// notifications are on.
	WithdrawalEvery time.Duration
}

// DefaultWithdrawalEvery is WITHDRAWAL_CONSUME_INTERVAL_MS when it is not set or not above 0.
const DefaultWithdrawalEvery = 30 * time.Second

/*
NotifyConfig is the notification outbox. Enabled (YUUNNMY_NOTIFY_ENABLED=Y, default N) makes a
draft that ends or fails write a notification event to yu_notify_outbox, and the relay moves the
rows to Redis every RelayEvery. Off, nothing is written and nothing is sent. Redis has no default
host: without REDIS_HOST the rows stay in the outbox and the relay does not run. The password is a
secret: no default, never logged.
*/
type NotifyConfig struct {
	Enabled       bool
	RelayEvery    time.Duration
	RedisHost     string
	RedisPort     string
	RedisPassword string
}

// DefaultNotifyRelayEvery is YUUNNMY_NOTIFY_RELAY_INTERVAL_MS when it is not set or not above 0.
const DefaultNotifyRelayEvery = 2 * time.Second

// Output caps of the draft calls when YUUNNMY_WRITER_MAX_TOKENS and YUUNNMY_EDITOR_MAX_TOKENS are
// not set or not a whole number. A number below MinMaxTokens or above MaxMaxTokens becomes that
// end (rangeOrWarn). MaxMaxTokens is
// llm.MaxOutputTokens, the model's output maximum: the calls stream, so a long draft is not cut by
// a request timeout. The writer and the editor get the whole range by default (owner request
// 2026-12-22: no cap of ours cuts a draft); the two variables can lower it.
const (
	DefaultWriterMaxTokens = MaxMaxTokens
	DefaultEditorMaxTokens = MaxMaxTokens
	MinMaxTokens           = 1000
	MaxMaxTokens           = 128000
)

// NaverSearchConfig is the Naver search API (local search). The client id and secret are
// secrets: no defaults, read only from the environment, never logged. Without them only the store
// search is off.
type NaverSearchConfig struct {
	BaseURL      string
	ClientID     string
	ClientSecret string
}

// NaverMapConfig is the Naver Maps API (geocoding). The client id and secret are secrets as in
// NaverSearchConfig. Without them only the address search is off.
type NaverMapConfig struct {
	BaseURL      string
	ClientID     string
	ClientSecret string
}

// DefaultDraftMinChars is YUUNNMY_DRAFT_MIN_CHARS when it is not set or not a whole number from 0.
const DefaultDraftMinChars = 1000

// StorageConfig is where the review photos live. With Endpoint set it is S3-compatible object
// storage (MinIO in production) and the bucket is private; empty, the files go under LocalDir on
// local disk (empty: myworld-yuunnmy-storage in the system temp folder). The keys are secrets.
type StorageConfig struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	Region    string
	LocalDir  string
}

// DefaultBucket is the review photo bucket when STORAGE_BUCKET is not set.
const DefaultBucket = "yuunnmy-review"

// LLMConfig is the Claude call layer's settings. The API key and the CLI's OAuth token are
// secrets: no defaults, read only from the environment, never logged.
type LLMConfig struct {
	// Mode is api, cli or api-then-cli (the default).
	Mode       string
	APIKey     string
	APIBaseURL string
	// Model is the default model (batch summaries); ModelStrong is for the final merge.
	Model       string
	ModelStrong string
	CLIPath     string
	// CLIToken is CLAUDE_CODE_OAUTH_TOKEN, handed to the CLI process and nothing else.
	CLIToken   string
	DailyLimit int
}

// MinRequestDelay is the floor for the pause between post requests.
const MinRequestDelay = time.Second

// LoadConfig reads the environment, with local defaults for everything that is not secret.
func LoadConfig() Config {
	c := Config{
		Port:          env("PORT", "8086"),
		DBURL:         env("DB_URL", "postgres://localhost:55432/myworld_yuunnmy?sslmode=disable"),
		DBUser:        env("DB_USERNAME", "myworld_yuunnmy"),
		DBPassword:    os.Getenv("DB_PASSWORD"),
		NaverBlogID:   os.Getenv("YUUNNMY_NAVER_BLOG_ID"),
		NaverBaseURL:  env("YUUNNMY_NAVER_BASE_URL", "https://blog.naver.com"),
		RequestDelay:  millis("YUUNNMY_NAVER_REQUEST_DELAY_MS", 1500),
		RequestJitter: millis("YUUNNMY_NAVER_REQUEST_JITTER_MS", 1000),
		PageDelay:     millis("YUUNNMY_NAVER_PAGE_DELAY_MS", 800),
		LLM: LLMConfig{
			Mode:        env("YUUNNMY_LLM_MODE", "api-then-cli"),
			APIKey:      os.Getenv("YUUNNMY_ANTHROPIC_API_KEY"),
			APIBaseURL:  env("YUUNNMY_ANTHROPIC_BASE_URL", "https://api.anthropic.com"),
			Model:       env("YUUNNMY_CLAUDE_MODEL", "claude-sonnet-5-5"),
			ModelStrong: env("YUUNNMY_CLAUDE_MODEL_STRONG", "claude-opus-5-5"),
			CLIPath:     env("YUUNNMY_CLAUDE_CLI_PATH", "claude"),
			CLIToken:    os.Getenv("CLAUDE_CODE_OAUTH_TOKEN"),
			DailyLimit:  count("YUUNNMY_LLM_DAILY_LIMIT", 50),
		},
		DraftMinChars:      countOrWarn("YUUNNMY_DRAFT_MIN_CHARS", DefaultDraftMinChars),
		WriterMaxTokens:    rangeOrWarn("YUUNNMY_WRITER_MAX_TOKENS", DefaultWriterMaxTokens, MinMaxTokens, MaxMaxTokens),
		EditorMaxTokens:    rangeOrWarn("YUUNNMY_EDITOR_MAX_TOKENS", DefaultEditorMaxTokens, MinMaxTokens, MaxMaxTokens),
		PhotoAnalysisModel: env("YUUNNMY_PHOTO_ANALYSIS_MODEL", "claude-haiku-5-5"),
		NaverSearch: NaverSearchConfig{
			BaseURL:      env("YUUNNMY_NAVER_SEARCH_BASE_URL", "https://naverapihub.apigw.ntruss.com"),
			ClientID:     strings.TrimSpace(os.Getenv("YUUNNMY_NAVER_SEARCH_CLIENT_ID")),
			ClientSecret: strings.TrimSpace(os.Getenv("YUUNNMY_NAVER_SEARCH_CLIENT_SECRET")),
		},
		NaverMap: NaverMapConfig{
			BaseURL:      env("YUUNNMY_NAVER_MAP_BASE_URL", "https://maps.apigw.ntruss.com"),
			ClientID:     strings.TrimSpace(os.Getenv("YUUNNMY_NAVER_MAP_CLIENT_ID")),
			ClientSecret: strings.TrimSpace(os.Getenv("YUUNNMY_NAVER_MAP_CLIENT_SECRET")),
		},
		Storage: StorageConfig{
			Endpoint:  strings.TrimRight(strings.TrimSpace(os.Getenv("STORAGE_ENDPOINT")), "/"),
			AccessKey: strings.TrimSpace(os.Getenv("STORAGE_ACCESS_KEY")),
			SecretKey: strings.TrimSpace(os.Getenv("STORAGE_SECRET_KEY")),
			Bucket:    env("STORAGE_BUCKET", DefaultBucket),
			Region:    env("STORAGE_REGION", "us-east-1"),
			LocalDir:  strings.TrimSpace(os.Getenv("STORAGE_LOCAL_DIR")),
		},
		Notify: NotifyConfig{
			Enabled:       strings.TrimSpace(os.Getenv("YUUNNMY_NOTIFY_ENABLED")) == "Y",
			RelayEvery:    millis("YUUNNMY_NOTIFY_RELAY_INTERVAL_MS", int(DefaultNotifyRelayEvery/time.Millisecond)),
			RedisHost:     strings.TrimSpace(os.Getenv("REDIS_HOST")),
			RedisPort:     env("REDIS_PORT", "6379"),
			RedisPassword: os.Getenv("REDIS_PASSWORD"),
		},
		WithdrawalEvery: millis("WITHDRAWAL_CONSUME_INTERVAL_MS", int(DefaultWithdrawalEvery/time.Millisecond)),
	}
	if c.WithdrawalEvery <= 0 {
		c.WithdrawalEvery = DefaultWithdrawalEvery
	}
	if c.Notify.RelayEvery <= 0 {
		c.Notify.RelayEvery = DefaultNotifyRelayEvery
	}
	if c.RequestDelay < MinRequestDelay {
		slog.Warn("[platform] 요청 간격은 1초 아래로 내릴 수 없어 1초로 둔다", "requested", c.RequestDelay)
		c.RequestDelay = MinRequestDelay
	}
	return c
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func millis(key string, fallback int) time.Duration {
	n, err := strconv.Atoi(os.Getenv(key))
	if err != nil || n < 0 {
		n = fallback
	}
	return time.Duration(n) * time.Millisecond
}

func count(key string, fallback int) int {
	n, err := strconv.Atoi(os.Getenv(key))
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

/* countOrWarn is count, but a value that is set and is not a whole number from 0 is logged before the fallback is used. */
func countOrWarn(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		slog.Warn("[platform] 0 이상의 정수가 아니라 기본값을 쓴다", "key", key, "value", raw, "default", fallback)
		return fallback
	}
	return n
}

/*
rangeOrWarn reads a whole number from lo to hi. One below lo or above hi becomes that end, and one
that is not a whole number becomes the fallback; both are logged.
*/
func rangeOrWarn(key string, fallback, lo, hi int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	switch {
	case err != nil:
		slog.Warn("[platform] 정수가 아니라 기본값을 쓴다", "key", key, "value", raw, "default", fallback)
		return fallback
	case n < lo:
		slog.Warn("[platform] 하한보다 작아 하한을 쓴다", "key", key, "value", raw, "min", lo)
		return lo
	case n > hi:
		slog.Warn("[platform] 상한보다 커서 상한을 쓴다", "key", key, "value", raw, "max", hi)
		return hi
	}
	return n
}

// OpenPool connects to Postgres. DB_URL carries host, port, database and options; the user and
// password come from their own variables so the URL never holds a secret.
func OpenPool(ctx context.Context, c Config) (*pgxpool.Pool, error) {
	pc, err := pgxpool.ParseConfig(c.DBURL)
	if err != nil {
		return nil, fmt.Errorf("DB_URL: %w", err)
	}
	pc.ConnConfig.User = c.DBUser
	pc.ConnConfig.Password = c.DBPassword
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return pool, nil
}

// Migrate applies the embedded goose migrations. The version table is yu_goose_db_version so it
// sits with the service's other tables and never clashes with another service.
func Migrate(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS) error {
	db := stdlib.OpenDBFromPool(pool)
	defer func(db *sql.DB) {
		if err := db.Close(); err != nil {
			slog.Warn("[Migrate] close", "err", err)
		}
	}(db)
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations,
		goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		return err
	}
	results, err := p.Up(ctx)
	for _, r := range results {
		slog.Info("[Migrate] applied", "version", r.Source.Version, "file", r.Source.Path)
	}
	return err
}
