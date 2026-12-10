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
}

// Load reads the environment, with local-stack defaults for everything that is not secret.
func Load() Config {
	return Config{
		Port:            env("PORT", "8084"),
		DBURL:           env("DB_URL", "postgres://localhost:55432/myworld_plan?sslmode=disable"),
		DBUser:          env("DB_USERNAME", "myworld_plan"),
		DBPassword:      os.Getenv("DB_PASSWORD"),
		RedisHost:       env("REDIS_HOST", "localhost"),
		RedisPort:       env("REDIS_PORT", "56379"),
		RedisPassword:   os.Getenv("REDIS_PASSWORD"),
		WithdrawalEvery: millis("WITHDRAWAL_CONSUME_INTERVAL_MS", 30*time.Second),
		AuthServiceURL:  strings.TrimRight(env("AUTH_SERVICE_URL", "http://localhost:8081"), "/"),
		DataGoKrKey:     strings.TrimSpace(os.Getenv("DATA_GO_KR_API_KEY")),
		DataGoKrBaseURL: "https://apis.data.go.kr/B090041/openapi/service/SpcdeInfoService",
		VapidPublicKey:  strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")),
		VapidPrivateKey: strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY")),
		VapidSubject:    env("VAPID_SUBJECT", "mailto:admin@zemnnni.com"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func millis(key string, fallback time.Duration) time.Duration {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil && n > 0 {
		return time.Duration(n) * time.Millisecond
	}
	return fallback
}
