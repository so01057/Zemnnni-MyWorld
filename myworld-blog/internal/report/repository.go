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
// overwritten. For a new one it also drops the user's oldest reports of that kind past keep and
// stores event, when there is one and the new report is still there. A save over one of the
// user's limits fails with overLimit. All of it is one transaction, so a save that fails counts
// nothing.
//
// The lock makes a user's saves run one after another, so two at once cannot leave more than
// keep or pass a limit together. The limits go by the database's clock, read once the lock is
// held: servers can disagree about the time, and a save that waited would count at an old one.
func (r *Repository) Save(ctx context.Context, userID string, in row, event *notifyevent.Event, keep int) (bool, error) {
	created := false
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('bl_report:' || $1, 0))`, userID); err != nil {
			return err
		}
		/* Not now(): that is when the transaction began, before the wait for the lock. */
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return err
		}
		used, err := usageOf(ctx, tx, userID)
		if err != nil {
			return err
		}
		if err := used.addSave(now); err != nil {
			return err
		}
		id := ids.NewULID()
		/* xmax is 0 only on a row this statement inserted. */
		err = tx.QueryRow(ctx, `INSERT INTO bl_report
			(report_id, user_id, kind, report_key, service, report_date, title, summary, body_md, creator, create_dt)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, $2, now() AT TIME ZONE 'UTC')
			ON CONFLICT (user_id, kind, report_key) DO UPDATE SET service = EXCLUDED.service, report_date = EXCLUDED.report_date,
				title = EXCLUDED.title, summary = EXCLUDED.summary, body_md = EXCLUDED.body_md,
				modifier = EXCLUDED.user_id, modify_dt = now() AT TIME ZONE 'UTC'
			RETURNING xmax = 0`,
			id, userID, in.Kind, in.Key, in.Service, in.Date, in.Title, in.Summary, in.Body).Scan(&created)
		if err != nil {
			return err
		}
		if !created {
			return saveUsage(ctx, tx, userID, used)
		}
		if err := used.addCreate(now, event != nil); err != nil {
			return err
		}
		if err := saveUsage(ctx, tx, userID, used); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM bl_report WHERE report_id IN (
			SELECT report_id FROM bl_report WHERE user_id = $1 AND kind = $2
			ORDER BY report_date DESC, report_id DESC OFFSET $3)`, userID, in.Kind, keep); err != nil {
			return err
		}
		if event == nil {
			return nil
		}
		/* The oldest one may have been this one. Its notification would open a 404. */
		var kept bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM bl_report WHERE report_id = $1)`, id).Scan(&kept); err != nil || !kept {
			return err
		}
		_, err = notifyevent.Enqueue(ctx, tx, NotifyOutbox, *event)
		return err
	})
	return created && err == nil, err
}

/* usageOf reads what userID saved lately; the zero usage when there is nothing. */
func usageOf(ctx context.Context, tx pgx.Tx, userID string) (usage, error) {
	rows, err := tx.Query(ctx, `SELECT use_date, create_count, notify_count, window_dt, save_count FROM bl_report_usage WHERE user_id = $1`, userID)
	if err != nil {
		return usage{}, err
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[usage])
	if errors.Is(err, pgx.ErrNoRows) {
		return usage{}, nil
	}
	return u, err
}

func saveUsage(ctx context.Context, tx pgx.Tx, userID string, u usage) error {
	_, err := tx.Exec(ctx, `INSERT INTO bl_report_usage
		(user_id, use_date, create_count, notify_count, window_dt, save_count, creator, create_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $1, now() AT TIME ZONE 'UTC')
		ON CONFLICT (user_id) DO UPDATE SET use_date = EXCLUDED.use_date, create_count = EXCLUDED.create_count,
			notify_count = EXCLUDED.notify_count, window_dt = EXCLUDED.window_dt, save_count = EXCLUDED.save_count,
			modifier = EXCLUDED.user_id, modify_dt = now() AT TIME ZONE 'UTC'`,
		userID, u.Date, u.Creates, u.Notifies, u.WindowStart.UTC(), u.Saves)
	return err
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

// RemoveUser deletes a withdrawn user's reports, their counts and the notifications not sent yet.
// Running it again changes nothing.
func (r *Repository) RemoveUser(ctx context.Context, userID string) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM bl_report WHERE user_id = $1`, userID)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		if _, err := tx.Exec(ctx, `DELETE FROM bl_report_usage WHERE user_id = $1`, userID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM bl_notify_outbox WHERE user_id = $1`, userID)
		return err
	})
	return n, err
}
