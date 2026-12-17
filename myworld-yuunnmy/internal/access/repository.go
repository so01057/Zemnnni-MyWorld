package access

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

// Repository is the data layer: SQL in, plain rows out. Times are Korea's wall clock.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const requestColumns = `request_id, user_id, note, status, decided_by, decided_at, create_dt, modify_dt`

func scanRequest(row pgx.Row) (*Request, error) {
	var x Request
	err := row.Scan(&x.RequestID, &x.UserID, &x.Note, &x.Status, &x.DecidedBy, &x.DecidedAt, &x.CreatedAt, &x.ModifiedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	x.DecidedAt, x.CreatedAt, x.ModifiedAt = post.InKST(x.DecidedAt), post.InKST(x.CreatedAt), post.InKST(x.ModifiedAt)
	return &x, nil
}

/*
Apply opens the user's request in one statement, so two calls at once cannot both win: a new row
starts PENDING, any row that is not APPROVED goes back to PENDING with the new note. An APPROVED row
is left alone and nil comes back.
*/
func (r *Repository) Apply(ctx context.Context, userID, note string, at time.Time) (*Request, error) {
	return scanRequest(r.pool.QueryRow(ctx, `INSERT INTO yu_access_request AS a (request_id, user_id, note, status,
			creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, 'PENDING', $2, $4, $2, $4)
		ON CONFLICT (user_id) DO UPDATE SET note = EXCLUDED.note, status = 'PENDING', decided_by = NULL,
			decided_at = NULL, modifier = EXCLUDED.modifier, modify_dt = EXCLUDED.modify_dt
		WHERE a.status <> 'APPROVED'
		RETURNING `+requestColumns, ids.NewULID(), userID, note, at))
}

func (r *Repository) FindByUser(ctx context.Context, userID string) (*Request, error) {
	return scanRequest(r.pool.QueryRow(ctx, `SELECT `+requestColumns+` FROM yu_access_request WHERE user_id = $1`, userID))
}

func (r *Repository) FindByID(ctx context.Context, requestID string) (*Request, error) {
	return scanRequest(r.pool.QueryRow(ctx, `SELECT `+requestColumns+` FROM yu_access_request WHERE request_id = $1`, requestID))
}

func (r *Repository) List(ctx context.Context, status string) ([]Request, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+requestColumns+` FROM yu_access_request WHERE status = $1
		ORDER BY modify_dt DESC, request_id DESC`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Request{}
	for rows.Next() {
		x, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *x)
	}
	return out, rows.Err()
}

/*
Decide moves one request to status only if it is still in one of from, so a decision never acts on
a row that changed since it was read. nil means the row is gone or no longer in from.
*/
func (r *Repository) Decide(ctx context.Context, requestID string, from []string, status, by string, at time.Time) (*Request, error) {
	return scanRequest(r.pool.QueryRow(ctx, `UPDATE yu_access_request SET status = $3, decided_by = $4, decided_at = $5,
			modifier = $4, modify_dt = $5
		WHERE request_id = $1 AND status = ANY($2)
		RETURNING `+requestColumns, requestID, from, status, by, at))
}

/*
Revoke marks the user REVOKED. A member who joined before requests existed has no row, so one is
made without a note.
*/
func (r *Repository) Revoke(ctx context.Context, userID, by string, at time.Time) (*Request, error) {
	return scanRequest(r.pool.QueryRow(ctx, `INSERT INTO yu_access_request AS a (request_id, user_id, status, decided_by,
			decided_at, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, 'REVOKED', $3, $4, $3, $4, $3, $4)
		ON CONFLICT (user_id) DO UPDATE SET status = 'REVOKED', decided_by = EXCLUDED.decided_by,
			decided_at = EXCLUDED.decided_at, modifier = EXCLUDED.modifier, modify_dt = EXCLUDED.modify_dt
		RETURNING `+requestColumns, ids.NewULID(), userID, by, at))
}

/* Members lists the active yuunnmy members with their request, if they have one. */
func (r *Repository) Members(ctx context.Context) ([]Member, error) {
	rows, err := r.pool.Query(ctx, `SELECT m.user_id, a.note, CASE WHEN a.status = 'APPROVED' THEN a.decided_at END
		FROM yu_service_member m LEFT JOIN yu_access_request a ON a.user_id = m.user_id
		WHERE m.status = 'Y'
		ORDER BY m.join_dt DESC, m.user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var x Member
		if err := rows.Scan(&x.UserID, &x.Note, &x.ApprovedAt); err != nil {
			return nil, err
		}
		x.ApprovedAt = post.InKST(x.ApprovedAt)
		out = append(out, x)
	}
	return out, rows.Err()
}
