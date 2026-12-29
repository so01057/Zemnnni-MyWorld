// Package platform reads the service settings from the environment and holds the database
// helpers every plan package shares. Spring Boot read the settings through application.yml;
// here it is one struct read once at startup.
package platform

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds every setting. Secrets have no defaults: a missing DB_PASSWORD stays empty,
// which only works against the local trust-auth Postgres.
type Config struct {
	Port       string
	DBURL      string
	DBUser     string
	DBPassword string
	// Redis carries the user-withdrawn events. When it is down the consumer retries.
	RedisHost     string
	RedisPort     string
	RedisPassword string
	// WithdrawalEvery is how often the user-withdrawn stream is read.
	WithdrawalEvery time.Duration
	// AuthServiceURL is myworld-auth inside the cluster, called for account nicknames without
	// going through the gateway.
	AuthServiceURL string
	// DataGoKrKey is the data.go.kr "Decoding" service key. Empty skips the holiday sync.
	DataGoKrKey     string
	DataGoKrBaseURL string
	// VAPID keys sign web pushes. Either key empty turns sending off quietly.
	VapidPublicKey  string
	VapidPrivateKey string
	VapidSubject    string
	// WebPushExtraOrigins are push origins accepted next to the browsers' push services, for a
	// fake push server in local tests (comma-separated scheme://host:port). Empty in production.
	WebPushExtraOrigins []string
	// Storage holds the day photos and gifticons. With StorageEndpoint set it is S3-compatible object storage
	// (MinIO in production); empty, the files go under StorageLocalDir on local disk (empty:
	// myworld-plan-storage in the system temp folder).
	StorageEndpoint  string
	StorageAccessKey string
	StorageSecretKey string
	StorageBucket    string
	StorageRegion    string
	StorageLocalDir  string
	// Event extraction (internal/extract) reads event candidates out of a photo, a voice memo or
	// text. ExtractUserIDs are the only users who have it. Without AnthropicAPIKey nobody has it.
	// AnthropicBaseURL points tests at a fake API; empty is the real one. Without STTURL, the
	// address of the transcription endpoint inside the cluster, voice memos are off.
	ExtractUserIDs    []string
	AnthropicAPIKey   string
	AnthropicBaseURL  string
	ExtractModel      string
	STTURL            string
	ExtractDailyLimit int
}

// Load reads the environment, with local-stack defaults for everything that is not secret.
func Load() Config {
	return Config{
		Port:                env("PORT", "8084"),
		DBURL:               env("DB_URL", "postgres://localhost:55432/myworld_plan?sslmode=disable"),
		DBUser:              env("DB_USERNAME", "myworld_plan"),
		DBPassword:          os.Getenv("DB_PASSWORD"),
		RedisHost:           env("REDIS_HOST", "localhost"),
		RedisPort:           env("REDIS_PORT", "56379"),
		RedisPassword:       os.Getenv("REDIS_PASSWORD"),
		WithdrawalEvery:     millis("WITHDRAWAL_CONSUME_INTERVAL_MS", 30*time.Second),
		AuthServiceURL:      strings.TrimRight(env("AUTH_SERVICE_URL", "http://localhost:8081"), "/"),
		DataGoKrKey:         strings.TrimSpace(os.Getenv("DATA_GO_KR_API_KEY")),
		DataGoKrBaseURL:     "https://apis.data.go.kr/B090041/openapi/service/SpcdeInfoService",
		VapidPublicKey:      strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")),
		VapidPrivateKey:     strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY")),
		VapidSubject:        env("VAPID_SUBJECT", "mailto:admin@zemnnni.com"),
		WebPushExtraOrigins: list("WEB_PUSH_EXTRA_ORIGINS"),
		StorageEndpoint:     strings.TrimRight(strings.TrimSpace(os.Getenv("STORAGE_ENDPOINT")), "/"),
		StorageAccessKey:    strings.TrimSpace(os.Getenv("STORAGE_ACCESS_KEY")),
		StorageSecretKey:    strings.TrimSpace(os.Getenv("STORAGE_SECRET_KEY")),
		StorageBucket:       strings.TrimSpace(os.Getenv("STORAGE_BUCKET")),
		StorageRegion:       env("STORAGE_REGION", "us-east-1"),
		StorageLocalDir:     strings.TrimSpace(os.Getenv("STORAGE_LOCAL_DIR")),
		ExtractUserIDs:      list("PLAN_EXTRACT_USER_IDS"),
		AnthropicAPIKey:     strings.TrimSpace(os.Getenv("PLAN_ANTHROPIC_API_KEY")),
		AnthropicBaseURL:    strings.TrimSpace(os.Getenv("PLAN_ANTHROPIC_BASE_URL")),
		ExtractModel:        strings.TrimSpace(os.Getenv("PLAN_EXTRACT_MODEL")),
		STTURL:              strings.TrimSpace(os.Getenv("PLAN_STT_URL")),
		ExtractDailyLimit:   count("PLAN_EXTRACT_DAILY_LIMIT"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

/* list reads a comma-separated value, without blanks. */
func list(key string) []string {
	var out []string
	for _, v := range strings.Split(os.Getenv(key), ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

/* count reads a positive whole number; 0 when it is missing or not one, which takes the default. */
func count(key string) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key))); err == nil && n > 0 {
		return n
	}
	return 0
}

func millis(key string, fallback time.Duration) time.Duration {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil && n > 0 {
		return time.Duration(n) * time.Millisecond
	}
	return fallback
}
