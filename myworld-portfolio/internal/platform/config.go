// Package platform reads the service settings from the environment. Spring Boot did this
// through application.yml; here it is one struct read once at startup.
package platform

import (
	"os"
	"strconv"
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
}

// Load reads the environment, with local-stack defaults for everything that is not secret.
func Load() Config {
	return Config{
		Port:            env("PORT", "8082"),
		DBURL:           env("DB_URL", "postgres://localhost:55432/myworld_portfolio?sslmode=disable"),
		DBUser:          env("DB_USERNAME", "myworld_portfolio"),
		DBPassword:      os.Getenv("DB_PASSWORD"),
		RedisHost:       env("REDIS_HOST", "localhost"),
		RedisPort:       env("REDIS_PORT", "56379"),
		RedisPassword:   os.Getenv("REDIS_PASSWORD"),
		WithdrawalEvery: millis("WITHDRAWAL_CONSUME_INTERVAL_MS", 30*time.Second),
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
