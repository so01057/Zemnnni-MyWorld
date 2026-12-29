package notification

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/reminder"
)

// ReminderStore is reminder.Store on Postgres.
type ReminderStore struct{ svc *Service }

// Reminders returns the store the reminder schedulers use.
func (s *Service) Reminders() *ReminderStore { return &ReminderStore{svc: s} }

var _ reminder.Store = (*ReminderStore)(nil)

func (r *ReminderStore) EventsStartingOn(ctx context.Context, day time.Time) ([]reminder.Event, error) {
	rows, err := r.svc.pool.Query(ctx, `SELECT id, calendar_id, title FROM pl_events
		WHERE start_dt >= $1 AND start_dt < $2 ORDER BY start_dt, id`, day, day.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (reminder.Event, error) {
		var e reminder.Event
		err := row.Scan(&e.ID, &e.CalendarID, &e.Title)
		return e, err
	})
}

// EventAssignees leaves out assignees who are no longer members of the event's calendar.
func (r *ReminderStore) EventAssignees(ctx context.Context, eventID string) ([]string, error) {
	return platform.Strings(r.svc.pool.Query(ctx, `SELECT a.user_id FROM pl_event_assignees a
		JOIN pl_events e ON e.id = a.event_id
		JOIN pl_calendar_members m ON m.calendar_id = e.calendar_id AND m.user_id = a.user_id
		WHERE a.event_id = $1 ORDER BY a.create_dt, a.id`, eventID))
}

func (r *ReminderStore) CalendarMembers(ctx context.Context, calendarID string) ([]string, error) {
	return platform.Strings(r.svc.pool.Query(ctx, `SELECT user_id FROM pl_calendar_members WHERE calendar_id = $1 ORDER BY create_dt, id`, calendarID))
}

func (r *ReminderStore) Prefs(ctx context.Context, userID string) (*reminder.Prefs, error) {
	var t pgtype.Time
	err := r.svc.pool.QueryRow(ctx, `SELECT notification_time FROM pl_user_settings WHERE user_id = $1`, userID).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p := &reminder.Prefs{}
	if t.Valid {
		c := jtime.Clock(time.Duration(t.Microseconds) * time.Microsecond)
		p.NotificationTime = &c
	}
	return p, nil
}

func (r *ReminderStore) EventNotified(ctx context.Context, eventID, userID string, day time.Time) (bool, error) {
	return platform.Exists(ctx, r.svc.pool, `SELECT 1 FROM pl_event_notification_logs WHERE event_id = $1 AND user_id = $2 AND notified_date = $3`,
		eventID, userID, day)
}

func (r *ReminderStore) NotifyEvent(ctx context.Context, n reminder.Note, eventID string, day time.Time) error {
	return r.notifyAndLog(ctx, n, `INSERT INTO pl_event_notification_logs (id, event_id, user_id, notified_date, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, 'system', $5, 'system', $5) ON CONFLICT DO NOTHING`, eventID, day)
}

// The notification and its "sent today" record commit together, so a crash between them
// neither loses the record (a second notification) nor the notification. The record goes in
// first: when another server has it, this one waits for that commit and sends nothing.
func (r *ReminderStore) notifyAndLog(ctx context.Context, n reminder.Note, logSQL, itemID string, day time.Time) error {
	var pending Pending
	err := platform.InTx(ctx, r.svc.pool, func(tx platform.DB) error {
		logged, err := platform.Affected(ctx, tx, logSQL, platform.NewID(), itemID, n.UserID, day, platform.Now())
		if err != nil || logged == 0 {
			return err
		}
		return r.svc.Insert(ctx, tx, n, &pending)
	})
	if err != nil {
		return err
	}
	r.svc.Flush(pending)
	return nil
}
