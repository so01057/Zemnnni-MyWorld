package inbox

import (
	"context"
	"errors"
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
service and dedupe key. It reports whether a row was written. ctx bounds only the wait for a
connection. Once there is one, write bounds the statement.
*/
func (r *Repository) Insert(ctx, write context.Context, id string, e notifyevent.Event, at time.Time) (bool, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Release()
	tag, err := conn.Exec(write, `INSERT INTO nt_notification (id, user_id, service, type, title, body, path, level,
			dedupe_key, occurred_at, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $11, $12)
		ON CONFLICT (user_id, service, dedupe_key) DO NOTHING`,
		id, e.UserID, e.Service, e.Type, e.Title, e.Body, e.Path, e.Level, e.DedupeKey, e.OccurredAt.UTC(), e.Service, at)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

/* IDByKey is the id of the user's notification with this service and dedupe key. It reports false when there is none. */
func (r *Repository) IDByKey(ctx context.Context, userID, service, dedupeKey string) (string, bool, error) {
	var id string
	err := r.pool.QueryRow(ctx, `SELECT id FROM nt_notification
		WHERE user_id = $1 AND service = $2 AND dedupe_key = $3`, userID, service, dedupeKey).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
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

const notificationColumns = `id, service, type, title, body, path, level, occurred_at, read_at`

func scanNotification(row pgx.CollectableRow) (Notification, error) {
	var x Notification
	err := row.Scan(&x.ID, &x.Service, &x.Type, &x.Title, &x.Body, &x.Path, &x.Level, &x.OccurredAt, &x.ReadAt)
	x.OccurredAt = x.OccurredAt.UTC()
	if x.ReadAt != nil {
		at := x.ReadAt.UTC()
		x.ReadAt = &at
	}
	return x, err
}

/* List is the user's notifications of one service, newest first, below before when it is given. */
func (r *Repository) List(ctx context.Context, userID, service, before string, limit int) ([]Notification, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+notificationColumns+`
		FROM nt_notification
		WHERE user_id = $1 AND service = $2 AND ($3 = '' OR id < $3)
		ORDER BY id DESC LIMIT $4`, userID, service, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanNotification)
}

/* One is a notification of the user. It reports false when the user has none with that id. */
func (r *Repository) One(ctx context.Context, userID, id string) (Notification, bool, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+notificationColumns+`
		FROM nt_notification WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return Notification{}, false, err
	}
	n, err := pgx.CollectExactlyOneRow(rows, scanNotification)
	if errors.Is(err, pgx.ErrNoRows) {
		return Notification{}, false, nil
	}
	return n, err == nil, err
}

/*
Since is the user's notifications received from overlap before the one with lastID on, without that
one, oldest first. Ones the caller already has come again: twice is safe, missing one is not. It
reports false when the user has no notification with lastID.
*/
func (r *Repository) Since(ctx context.Context, userID, lastID string, overlap time.Duration, limit int) ([]Notification, bool, error) {
	var at time.Time
	err := r.pool.QueryRow(ctx, `SELECT create_dt FROM nt_notification WHERE id = $1 AND user_id = $2`, lastID, userID).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	rows, err := r.pool.Query(ctx, `SELECT `+notificationColumns+`
		FROM nt_notification
		WHERE user_id = $1 AND create_dt >= $2 AND id <> $3
		ORDER BY create_dt, id LIMIT $4`, userID, at.Add(-overlap), lastID, limit)
	if err != nil {
		return nil, false, err
	}
	out, err := pgx.CollectRows(rows, scanNotification)
	return out, err == nil, err
}

/* UnreadByRoom is the unread count of every service the user has notifications from. */
func (r *Repository) UnreadByRoom(ctx context.Context, userID string) ([]RoomUnread, error) {
	rows, err := r.pool.Query(ctx, `SELECT service, count(*) FILTER (WHERE read_at IS NULL)
		FROM nt_notification WHERE user_id = $1 GROUP BY service ORDER BY service`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (RoomUnread, error) {
		var x RoomUnread
		err := row.Scan(&x.Service, &x.UnreadCount)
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

/*
TrimType keeps the user's newest notifications of one service and type, as many as keep, and
removes the older ones, read or not. Other types and other users are neither counted nor removed.
Both reads use an index that starts with user_id and service, so they touch only this room's rows.
*/
func (r *Repository) TrimType(ctx context.Context, userID, service, typ string, keep int) (int64, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM nt_notification
		WHERE user_id = $1 AND service = $2 AND type = $3 AND id <= (
			SELECT id FROM nt_notification
			WHERE user_id = $1 AND service = $2 AND type = $3
			ORDER BY id DESC OFFSET $4 LIMIT 1)`, userID, service, typ, keep)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *Repository) DeleteUser(ctx context.Context, userID string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM nt_notification WHERE user_id = $1`, userID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

/*
DeleteBefore removes what is older than cutoff. The age counts from occurred_at, or from the time
of receipt (create_dt) when occurred_at is ahead of it: the contract accepts any occurredAt, and
one in the far future would otherwise never be removed.
*/
func (r *Repository) DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM nt_notification WHERE LEAST(occurred_at, create_dt) < $1`, cutoff)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
