// Package report keeps a user's own work reports: the daily report and the release notes.
// Only their owner reads them. They are not posts: they have their own table and nothing of the
// public blog API touches it. Saving a new one also writes its notification to the outbox.
package report

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
)

// NotifyOutbox is the outbox table the report notifications are written to (migration 00008).
const NotifyOutbox notifyevent.OutboxTable = "bl_notify_outbox"

// Repository is the data layer over bl_report. Every method takes the owner's user id and
// reaches that user's rows only.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

type row struct {
	ReportID string
	Kind     string
	Key      string
	Service  string
	Date     time.Time
	Title    string
	Summary  string
	Body     string
}

// Save writes one report of userID and reports whether it is new; the same kind and key is
// overwritten. For a new one it also stores event, when there is one, and drops the user's
// oldest reports of that kind past keep. All of it is one transaction.
//
// The lock makes a user's saves run one after another, so two at once cannot leave more than keep.
func (r *Repository) Save(ctx context.Context, userID string, in row, event *notifyevent.Event, keep int) (bool, error) {
	created := false
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('bl_report:' || $1, 0))`, userID); err != nil {
			return err
		}
		/* xmax is 0 only on a row this statement inserted. */
		err := tx.QueryRow(ctx, `INSERT INTO bl_report
			(report_id, user_id, kind, report_key, service, report_date, title, summary, body_md, creator, create_dt)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, $2, now() AT TIME ZONE 'UTC')
			ON CONFLICT (user_id, kind, report_key) DO UPDATE SET service = EXCLUDED.service, report_date = EXCLUDED.report_date,
				title = EXCLUDED.title, summary = EXCLUDED.summary, body_md = EXCLUDED.body_md,
				modifier = EXCLUDED.user_id, modify_dt = now() AT TIME ZONE 'UTC'
			RETURNING xmax = 0`,
			ids.NewULID(), userID, in.Kind, in.Key, in.Service, in.Date, in.Title, in.Summary, in.Body).Scan(&created)
		if err != nil || !created {
			return err
		}
		if event != nil {
			if _, err := notifyevent.Enqueue(ctx, tx, NotifyOutbox, *event); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `DELETE FROM bl_report WHERE report_id IN (
			SELECT report_id FROM bl_report WHERE user_id = $1 AND kind = $2
			ORDER BY report_date DESC, report_id DESC OFFSET $3)`, userID, in.Kind, keep)
		return err
	})
	return created && err == nil, err
}

// filter narrows a list. Empty fields do not filter; a nil Before starts at the newest.
type filter struct {
	Kind    string
	Service string
	Before  *cursor
}

// List returns up to limit reports of userID, newest first, without their bodies.
func (r *Repository) List(ctx context.Context, userID string, f filter, limit int) ([]row, error) {
	var date *time.Time
	var id string
	if f.Before != nil {
		date, id = &f.Before.Date, f.Before.ID
	}
	rows, err := r.pool.Query(ctx, `SELECT report_id, kind, report_key, COALESCE(service, ''), report_date, title, summary, ''
		FROM bl_report
		WHERE user_id = $1 AND ($2 = '' OR kind = $2) AND ($3 = '' OR service = $3)
			AND ($4::date IS NULL OR (report_date, report_id) < ($4::date, $5))
		ORDER BY report_date DESC, report_id DESC LIMIT $6`, userID, f.Kind, f.Service, date, id, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[row])
}

// Get returns one report of userID. ok is false when that user has none by this kind and key.
func (r *Repository) Get(ctx context.Context, userID, kind, key string) (row, bool, error) {
	rows, err := r.pool.Query(ctx, `SELECT report_id, kind, report_key, COALESCE(service, ''), report_date, title, summary, body_md
		FROM bl_report WHERE user_id = $1 AND kind = $2 AND report_key = $3`, userID, kind, key)
	if err != nil {
		return row{}, false, err
	}
	x, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[row])
	if errors.Is(err, pgx.ErrNoRows) {
		return row{}, false, nil
	}
	return x, err == nil, err
}

// Delete removes one report of userID and reports whether there was one.
func (r *Repository) Delete(ctx context.Context, userID, kind, key string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM bl_report WHERE user_id = $1 AND kind = $2 AND report_key = $3`, userID, kind, key)
	return tag.RowsAffected() > 0, err
}

// RemoveUser deletes a withdrawn user's reports and the notifications not sent yet. Running it
// again changes nothing.
func (r *Repository) RemoveUser(ctx context.Context, userID string) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM bl_report WHERE user_id = $1`, userID)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		_, err = tx.Exec(ctx, `DELETE FROM bl_notify_outbox WHERE user_id = $1`, userID)
		return err
	})
	return n, err
}
