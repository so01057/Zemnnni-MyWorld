// Package platform holds the wiring every feature of the service needs at startup: settings from
// the environment, the Postgres pool, the Redis client and goose migrations.
package platform

import (
	"context"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"
)

// GooseTable is the goose version table. It sits with the service's other tables (nt_).
const GooseTable = "nt_goose_db_version"

// DefaultRetentionDays is NOTIFY_RETENTION_DAYS when it is not set or not a whole number from 1.
const DefaultRetentionDays = 90

// Config is read once at startup. Secrets have no defaults: a missing DB_PASSWORD stays empty,
// which only works against the local trust-auth Postgres.
type Config struct {
	Port          string
	DBURL         string
	DBUser        string
	DBPassword    string
	RedisHost     string
	RedisPort     string
	RedisPassword string
	// ConsumeEvery is how long one read waits for new notifications, and the pause after a
	// failed round.
	ConsumeEvery time.Duration
	// WithdrawalEvery is the pause between reads of the user-withdrawn stream.
	WithdrawalEvery time.Duration
	// RetentionDays is how long a notification is kept, counted from occurred_at.
	RetentionDays int
}

// LoadConfig reads the environment, with local-stack defaults for everything that is not secret.
func LoadConfig() Config {
	return Config{
		Port:            env("PORT", "8087"),
		DBURL:           env("DB_URL", "postgres://localhost:55432/myworld_notify?sslmode=disable"),
		DBUser:          env("DB_USERNAME", "myworld_notify"),
		DBPassword:      os.Getenv("DB_PASSWORD"),
		RedisHost:       env("REDIS_HOST", "localhost"),
		RedisPort:       env("REDIS_PORT", "56379"),
		RedisPassword:   os.Getenv("REDIS_PASSWORD"),
		ConsumeEvery:    millis("NOTIFY_CONSUME_INTERVAL_MS", 2*time.Second),
		WithdrawalEvery: millis("WITHDRAWAL_CONSUME_INTERVAL_MS", 30*time.Second),
		RetentionDays:   days("NOTIFY_RETENTION_DAYS", DefaultRetentionDays),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

/* millis reads a number of milliseconds above zero. Anything else that is set is logged and becomes the fallback. */
func millis(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		slog.Warn("[platform] 1 이상의 정수가 아니라 기본값을 쓴다", "key", key, "value", raw, "default", fallback.String())
		return fallback
	}
	return time.Duration(n) * time.Millisecond
}

/* days reads a whole number of days from 1. Zero would delete every notification on the first sweep, so it is refused too. */
func days(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		slog.Warn("[platform] 1 이상의 정수가 아니라 기본값을 쓴다", "key", key, "value", raw, "default", fallback)
		return fallback
	}
	return n
}

// OpenPool connects to Postgres. DB_URL carries host, port, database and options; the user and
// password come from their own variables so the URL never holds a secret.
func OpenPool(ctx context.Context, c Config) (*pgxpool.Pool, error) {
	return pgdb.OpenPool(ctx, c.DBURL, c.DBUser, c.DBPassword)
}

// OpenRedis builds the Redis client. It does not connect: Redis being down only delays the
// background readers, it never stops the API.
func OpenRedis(c Config) *redis.Client {
	return redis.NewClient(&redis.Options{Addr: net.JoinHostPort(c.RedisHost, c.RedisPort), Password: c.RedisPassword})
}

// Migrate applies the embedded goose migrations.
func Migrate(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS) error {
	return pgdb.Migrate(ctx, pool, migrations, GooseTable)
}
