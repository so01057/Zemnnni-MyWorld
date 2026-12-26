package llm

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// callActor is the creator of call rows.
const callActor = "llm-client"

// dailyLock is the advisory lock key that makes count-then-insert one step across connections.
const dailyLock = "yu_llm_call_daily"

// Repository is the data layer of the call log. Times are stored as Korea's wall clock, like the
// rest of the service, so the daily limit lines up with the Korean date.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// Reserve adds a RUNNING call unless today's calls already reach the limit.
func (r *Repository) Reserve(ctx context.Context, c Call, limit int, dayStart time.Time) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, dailyLock); err != nil {
		return false, err
	}
	var used int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM yu_llm_call WHERE created_at >= $1`, dayStart.In(KST)).Scan(&used); err != nil {
		return false, err
	}
	if used >= limit {
		return false, nil
	}
	at := c.CreatedAt.In(KST)
	if _, err := tx.Exec(ctx, `INSERT INTO yu_llm_call (call_id, feature, backend, model, status, created_at,
			creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, 'RUNNING', $5, $6, $5, $6, $5)`, c.ID, c.Feature, c.Backend, c.Model, at, callActor); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// Finish closes a call with its status, the model that answered, the token counts and the web searches.
func (r *Repository) Finish(ctx context.Context, id, status, model string, in, out, searches int, message *string) error {
	now := time.Now().In(KST)
	_, err := r.pool.Exec(ctx, `UPDATE yu_llm_call SET status = $2, model = $3, input_tokens = $4, output_tokens = $5,
		web_search_requests = $9, error_message = $6, finished_at = $7, modifier = $8, modify_dt = $7 WHERE call_id = $1`,
		id, status, model, in, out, message, now, callActor, searches)
	return err
}

// Usage sums today's calls per backend.
func (r *Repository) Usage(ctx context.Context, dayStart time.Time) ([]BackendUsage, error) {
	rows, err := r.pool.Query(ctx, `SELECT backend, count(*), count(*) FILTER (WHERE status = 'FAILED'),
			coalesce(sum(input_tokens), 0), coalesce(sum(output_tokens), 0), coalesce(sum(web_search_requests), 0)
		FROM yu_llm_call WHERE created_at >= $1 GROUP BY backend ORDER BY backend`, dayStart.In(KST))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (BackendUsage, error) {
		var u BackendUsage
		err := row.Scan(&u.Backend, &u.Calls, &u.Failed, &u.InputTokens, &u.OutputTokens, &u.WebSearches)
		return u, err
	})
}

// FailInterrupted closes calls a stopped process started before the given time and left RUNNING.
func (r *Repository) FailInterrupted(ctx context.Context, before time.Time) (int64, error) {
	now := time.Now().In(KST)
	tag, err := r.pool.Exec(ctx, `UPDATE yu_llm_call SET status = 'FAILED', finished_at = $1,
		error_message = '서버가 다시 시작되어 중단됨', modifier = $2, modify_dt = $1
		WHERE status = 'RUNNING' AND created_at < $3`, now, callActor, before.In(KST))
	return tag.RowsAffected(), err
}
