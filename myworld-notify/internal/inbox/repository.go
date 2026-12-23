package inbox

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
)

// Repository is the data layer: SQL in, plain rows out. Every time is UTC.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

/*
Insert stores one notification, or does nothing when the user already has one with the same
service and dedupe key. It reports whether a row was written.
*/
func (r *Repository) Insert(ctx context.Context, id string, e notifyevent.Event, at time.Time) (bool, error) {
	tag, err := r.pool.Exec(ctx, `INSERT INTO nt_notification (id, user_id, service, type, title, body, path, level,
			dedupe_key, occurred_at, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $11, $12)
		ON CONFLICT (user_id, service, dedupe_key) DO NOTHING`,
		id, e.UserID, e.Service, e.Type, e.Title, e.Body, e.Path, e.Level, e.DedupeKey, e.OccurredAt.UTC(), e.Service, at)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

/* Rooms is one row per service the user has notifications from: its unread count and its newest notification. */
func (r *Repository) Rooms(ctx context.Context, userID string) ([]Room, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT ON (n.service) n.service, c.unread, n.id, n.title, n.occurred_at
		FROM nt_notification n
		JOIN (SELECT service, count(*) FILTER (WHERE read_at IS NULL) AS unread
		      FROM nt_notification WHERE user_id = $1 GROUP BY service) c ON c.service = n.service
		WHERE n.user_id = $1
		ORDER BY n.service, n.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Room, error) {
		var x Room
		err := row.Scan(&x.Service, &x.UnreadCount, &x.Last.ID, &x.Last.Title, &x.Last.OccurredAt)
		x.Last.OccurredAt = x.Last.OccurredAt.UTC()
		return x, err
	})
}

/* List is the user's notifications of one service, newest first, below before when it is given. */
func (r *Repository) List(ctx context.Context, userID, service, before string, limit int) ([]Notification, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, service, type, title, body, path, level, occurred_at, read_at
		FROM nt_notification
		WHERE user_id = $1 AND service = $2 AND ($3 = '' OR id < $3)
		ORDER BY id DESC LIMIT $4`, userID, service, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notification, error) {
		var x Notification
		err := row.Scan(&x.ID, &x.Service, &x.Type, &x.Title, &x.Body, &x.Path, &x.Level, &x.OccurredAt, &x.ReadAt)
		x.OccurredAt = x.OccurredAt.UTC()
		if x.ReadAt != nil {
			at := x.ReadAt.UTC()
			x.ReadAt = &at
		}
		return x, err
	})
}

/* MarkRead marks the user's unread notifications of one service read, up to and including upTo. Read ones keep their time. */
func (r *Repository) MarkRead(ctx context.Context, userID, service, upTo string, at time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE nt_notification SET read_at = $4, modifier = $1, modify_dt = $4
		WHERE user_id = $1 AND service = $2 AND id <= $3 AND read_at IS NULL`, userID, service, upTo, at)
	return err
}

func (r *Repository) Unread(ctx context.Context, userID, service string) (int64, error) {
	var n int64
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM nt_notification
		WHERE user_id = $1 AND service = $2 AND read_at IS NULL`, userID, service).Scan(&n)
	return n, err
}

/* Delete removes one notification only when it is the user's, and reports whether it did. */
func (r *Repository) Delete(ctx context.Context, userID, id string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM nt_notification WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Repository) DeleteUser(ctx context.Context, userID string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM nt_notification WHERE user_id = $1`, userID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *Repository) DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM nt_notification WHERE occurred_at < $1`, cutoff)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
