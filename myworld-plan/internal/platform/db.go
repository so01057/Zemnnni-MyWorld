package platform

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
)

// DB is what a pool and a transaction share. Repositories take it so the same SQL runs inside
// or outside a transaction, the way a Spring repository joined the caller's @Transactional.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// InTx runs fn in one transaction: committed when fn returns nil, rolled back otherwise.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(DB) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return fn(tx) })
}

// InTxRetry is InTx, run once more when Postgres ended the transaction to break a deadlock. fn
// may run twice, so it must not keep anything from a first run.
func InTxRetry(ctx context.Context, pool *pgxpool.Pool, fn func(DB) error) error {
	return retryDeadlock(ctx, func() error { return InTx(ctx, pool, fn) })
}

const deadlockDetected = "40P01"

func retryDeadlock(ctx context.Context, run func() error) error {
	err := run()
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || pe.Code != deadlockDetected {
		return err
	}
	slog.WarnContext(ctx, "[platform] deadlock 으로 되돌려진 트랜잭션을 한 번 다시 실행")
	return run()
}

// SystemAuditor is the creator/modifier of rows written without a signed-in user (schedulers,
// the withdrawal cleanup), the same value as the Java AuthUserAuditorAware.
const SystemAuditor = "system"

// Now is the audit time: UTC wall clock, the same as the Java services' system clock in the
// container. TIMESTAMP columns have no zone, so this is what create_dt and modify_dt hold.
func Now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

// NewID returns a new lowercase ULID, the form the Java UlidUtils.generate wrote.
func NewID() string { return strings.ToLower(ids.NewULID()) }

// Strings collects one text column.
func Strings(rows pgx.Rows, err error) ([]string, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Exists runs a SELECT EXISTS (...) query.
func Exists(ctx context.Context, db DB, sql string, args ...any) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (`+sql+`)`, args...).Scan(&ok)
	return ok, err
}

// Count runs a count query.
func Count(ctx context.Context, db DB, sql string, args ...any) (int64, error) {
	var n int64
	err := db.QueryRow(ctx, sql, args...).Scan(&n)
	return n, err
}

// Affected runs a statement and returns how many rows it changed.
func Affected(ctx context.Context, db DB, sql string, args ...any) (int64, error) {
	tag, err := db.Exec(ctx, sql, args...)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// Blank reports whether s is nil or only spaces, Java's `s == null || s.isBlank()`.
func Blank(s *string) bool { return s == nil || strings.TrimSpace(*s) == "" }

// Deref returns *s or "".
func Deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Ptr returns a pointer to v.
func Ptr[T any](v T) *T { return &v }

// NonNil turns a nil slice into an empty one, so JSON says [] where Java said List.of().
func NonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
