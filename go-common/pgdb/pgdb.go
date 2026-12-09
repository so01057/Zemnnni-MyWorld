// Package pgdb is the Postgres wiring every Go service shares: the connection pool and goose
// migrations, plus the one-time hand-over from Flyway for services that moved from Java.
//
// Java counterpart: spring.datasource and spring.flyway in application.yml.
package pgdb

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
)

// OpenPool connects to Postgres. url carries host, port, database and options; the user and
// password come separately so the URL never holds a secret.
func OpenPool(ctx context.Context, url, user, password string) (*pgxpool.Pool, error) {
	pc, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("DB_URL: %w", err)
	}
	pc.ConnConfig.User = user
	pc.ConnConfig.Password = password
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

var tableName = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// Migrate applies the goose migrations in migrations. table is the service's version table
// (bl_goose_db_version, pf_goose_db_version, ...) so it sits with the service's other tables.
func Migrate(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS, table string) error {
	if !tableName.MatchString(table) {
		return fmt.Errorf("goose 버전 테이블 이름이 올바르지 않다: %q", table)
	}
	db := stdlib.OpenDBFromPool(pool)
	defer closeDB(db)
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations, goose.WithTableName(table))
	if err != nil {
		return err
	}
	results, err := p.Up(ctx)
	for _, r := range results {
		slog.Info("[Migrate] applied", "version", r.Source.Version, "file", r.Source.Path)
	}
	return err
}

// AdoptFlyway hands a database that Flyway managed over to goose, once. When the goose table
// does not exist yet and flyway_schema_history does, it creates the goose table and records
// every version Flyway applied successfully, up to lastFlyway, as applied. goose then runs
// only what is newer. On an empty database (local, CI) it does nothing and goose runs every
// file from 1. The goose files 1..lastFlyway must be the same SQL as Flyway's V1..V<lastFlyway>.
//
// flyway_schema_history is left in place: it is the record of how the schema got here.
func AdoptFlyway(ctx context.Context, pool *pgxpool.Pool, table string, lastFlyway int64) (adopted []int64, err error) {
	if !tableName.MatchString(table) {
		return nil, fmt.Errorf("goose 버전 테이블 이름이 올바르지 않다: %q", table)
	}
	db := stdlib.OpenDBFromPool(pool)
	defer closeDB(db)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	/* Two replicas starting together must not both adopt. The lock ends with the transaction. */
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, table); err != nil {
		return nil, err
	}
	var gooseExists, flywayExists bool
	if err = tx.QueryRowContext(ctx, `SELECT to_regclass($1) IS NOT NULL, to_regclass('flyway_schema_history') IS NOT NULL`,
		table).Scan(&gooseExists, &flywayExists); err != nil {
		return nil, err
	}
	if gooseExists || !flywayExists {
		return nil, tx.Commit()
	}
	adopted, err = flywayVersions(ctx, tx, lastFlyway)
	if err != nil {
		return nil, err
	}
	store, err := database.NewStore(database.DialectPostgres, table)
	if err != nil {
		return nil, err
	}
	if err = store.CreateVersionTable(ctx, tx); err != nil {
		return nil, err
	}
	for _, v := range append([]int64{0}, adopted...) {
		if err = store.Insert(ctx, tx, database.InsertRequest{Version: v}); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	slog.Info("[AdoptFlyway] Flyway 이력을 goose 로 옮겼다", "table", table, "versions", adopted)
	return adopted, nil
}

// flywayVersions lists the integer versions Flyway applied successfully, in order. A baseline
// row counts: Flyway recorded that version as already present.
func flywayVersions(ctx context.Context, tx *sql.Tx, last int64) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT version FROM flyway_schema_history
		WHERE success AND version IS NOT NULL ORDER BY installed_rank`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	seen := map[int64]bool{}
	var out []int64
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("flyway 버전 %q 는 정수가 아니라 goose 로 옮길 수 없다", s)
		}
		if v > last {
			return nil, fmt.Errorf("flyway 가 V%d 까지 적용했는데 goose 는 %d 까지만 안다. 마이그레이션 파일을 먼저 옮긴다", v, last)
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out, rows.Err()
}

func closeDB(db *sql.DB) {
	if err := db.Close(); err != nil {
		slog.Warn("[pgdb] close", "err", err)
	}
}
