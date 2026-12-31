// Package platform holds the wiring every Go service needs at startup: settings from the
// environment, the Postgres pool, and goose migrations. Spring Boot does this through
// application.yml and auto-configuration; in Go it is a few explicit functions.
package platform

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Config is read once at startup. Secrets have no defaults: a missing DB_PASSWORD stays
// empty, which only works against the local trust-auth Postgres.
type Config struct {
	Port       string
	DBURL      string
	DBUser     string
	DBPassword string
	// Redis carries the user-withdrawn events. When it is down the consumer retries.
	RedisHost     string
	RedisPort     string
	RedisPassword string
	// IPHashSecret salts comment IP hashes. Empty means a random one per process.
	IPHashSecret string
	// BlogWebURL is the origin of the public blog web app, where readers open /posts/<slug>.
	// The admin API links each published post there.
	BlogWebURL string
	// BlogDraftRepo is the GitHub repository (owner/name) whose merged PRs' blog draft comments
	// the service saves as DRAFT posts. Empty turns the import off: local stack, CI and tests.
	BlogDraftRepo string
	// ReportUserIDs are the only users who may save work reports. Empty means nobody.
	ReportUserIDs []string
}

// LoadConfig reads the environment, with local defaults for everything that is not secret.
func LoadConfig() Config {
	return Config{
		Port:          env("PORT", "8085"),
		DBURL:         env("DB_URL", "postgres://localhost:55432/myworld_blog?sslmode=disable"),
		DBUser:        env("DB_USERNAME", "myworld_blog"),
		DBPassword:    os.Getenv("DB_PASSWORD"),
		RedisHost:     env("REDIS_HOST", "localhost"),
		RedisPort:     env("REDIS_PORT", "56379"),
		RedisPassword: os.Getenv("REDIS_PASSWORD"),
		IPHashSecret:  os.Getenv("IP_HASH_SECRET"),
		BlogWebURL:    env("BLOG_WEB_URL", "https://blog.zemnnni.com"),
		BlogDraftRepo: os.Getenv("BLOG_DRAFT_REPO"),
		ReportUserIDs: list(os.Getenv("REPORT_USER_IDS")),
	}
}

// list splits a comma-separated value, without the spaces around each part and the empty parts.
func list(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// OpenPool connects to Postgres. DB_URL carries host, port, database and options;
// the user and password come from their own variables so the URL never holds a secret.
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

// Migrate applies the embedded goose migrations. The version table is bl_goose_db_version
// so it sits with the service's other tables and never clashes with another service.
func Migrate(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS) error {
	db := stdlib.OpenDBFromPool(pool)
	defer func(db *sql.DB) {
		if err := db.Close(); err != nil {
			slog.Warn("[Migrate] close", "err", err)
		}
	}(db)
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations,
		goose.WithTableName("bl_goose_db_version"))
	if err != nil {
		return err
	}
	results, err := p.Up(ctx)
	for _, r := range results {
		slog.Info("[Migrate] applied", "version", r.Source.Version, "file", r.Source.Path)
	}
	return err
}
