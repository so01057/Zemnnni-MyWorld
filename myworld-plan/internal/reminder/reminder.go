// Package reminder decides who gets a reminder now: to-do due dates (today and tomorrow) and
// events that start tomorrow. The schedulers wake every ten minutes and send to each person
// inside their own notification window, at most once per item a day. Storage sits behind
// Store so the rules can be tested without a database.
//
// Java counterpart: DueDateNotificationScheduler, EventDueNotificationScheduler and
// NotificationWindow.
package reminder

import (
	"context"
	"log/slog"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
)

// CheckInterval is the scheduler period. A window is this long.
const CheckInterval = 10 * time.Minute

// DefaultTime is the notification time of users who never set one.
var DefaultTime = jtime.ClockOf(9, 0)

// KST is the users' time zone. Korea keeps no daylight saving, so a fixed zone is exact and
// needs no zoneinfo in the container. The server runs in UTC; without this a user's "09:00"
// would fire at 18:00 Korean time.
var KST = time.FixedZone("KST", 9*60*60)

// Prefs are the per-user settings the reminders read. A user with no settings row has nil.
type Prefs struct {
	NotificationTime *jtime.Clock
	DueDateYn        *string
}

// Window reports whether now (Korean time of day, seconds dropped) is inside the user's
// window: from their notification time (09:00 by default) for one scheduler period.
func Window(p *Prefs, now jtime.Clock) bool {
	target := DefaultTime
	if p != nil && p.NotificationTime != nil {
		target = *p.NotificationTime
	}
	minutes := int64(time.Duration(now-target) / time.Minute)
	return minutes >= 0 && minutes < int64(CheckInterval/time.Minute)
}

// Todo is an open to-do with a due date.
type Todo struct {
	ID      string
	EventID string
	Content string
	DueDate time.Time
}

// Event is a stored event that starts tomorrow. Virtual occurrences of rules have no row and
// get no reminder.
type Event struct {
	ID         string
	CalendarID string
	Title      string
}

// Note is one notification to store and push. Actor is who caused it (the creator column);
// empty means a scheduler, recorded as "system".
type Note struct {
	Actor   string
	UserID  string
	Title   string
	Body    string
	EventID string
}

// Store is what the reminders read and write.
type Store interface {
	OpenTodosDue(ctx context.Context, days []time.Time) ([]Todo, error)
	EventsStartingOn(ctx context.Context, day time.Time) ([]Event, error)
	EventAssignees(ctx context.Context, eventID string) ([]string, error)
	CalendarMembers(ctx context.Context, calendarID string) ([]string, error)
	Prefs(ctx context.Context, userID string) (*Prefs, error)
	TodoNotified(ctx context.Context, todoID, userID string, day time.Time) (bool, error)
	EventNotified(ctx context.Context, eventID, userID string, day time.Time) (bool, error)
	// NotifyTodo stores the notification and the "sent today" record together.
	NotifyTodo(ctx context.Context, n Note, todoID string, day time.Time) error
	NotifyEvent(ctx context.Context, n Note, eventID string, day time.Time) error
}

// Scheduler runs both checks.
type Scheduler struct {
	store Store
	now   func() time.Time
}

// New builds a scheduler. now is the server clock; nil means time.Now.
func New(store Store, now func() time.Time) *Scheduler {
	if now == nil {
		now = time.Now
	}
	return &Scheduler{store: store, now: now}
}

func (s *Scheduler) clock() (today time.Time, now jtime.Clock) {
	k := s.now().In(KST)
	today = jtime.Day(k.Year(), k.Month(), k.Day())
	return today, jtime.ClockOf(k.Hour(), k.Minute())
}

type prefCache struct {
	store Store
	m     map[string]*Prefs
}

func (c *prefCache) get(ctx context.Context, userID string) (*Prefs, error) {
	if p, ok := c.m[userID]; ok {
		return p, nil
	}
	p, err := c.store.Prefs(ctx, userID)
	if err != nil {
		return nil, err
	}
	c.m[userID] = p
	return p, nil
}

// DueDates sends "due today" and "due tomorrow" to the to-dos' assignees. To-dos without an
// assignee get nothing, and users who turned due-date reminders off are skipped.
func (s *Scheduler) DueDates(ctx context.Context) (sent int, err error) {
	today, now := s.clock()
	tomorrow := today.AddDate(0, 0, 1)
	todos, err := s.store.OpenTodosDue(ctx, []time.Time{today, tomorrow})
	if err != nil || len(todos) == 0 {
		return 0, err
	}
	prefs := &prefCache{store: s.store, m: map[string]*Prefs{}}
	for _, todo := range todos {
		users, err := s.store.EventAssignees(ctx, todo.EventID)
		if err != nil {
			return sent, err
		}
		label := "내일"
		if todo.DueDate.Equal(today) {
			label = "오늘"
		}
		for _, userID := range users {
			done, err := s.store.TodoNotified(ctx, todo.ID, userID, today)
			if err != nil {
				return sent, err
			}
			if done {
				continue
			}
			p, err := prefs.get(ctx, userID)
			if err != nil {
				return sent, err
			}
			if (p != nil && p.DueDateYn != nil && *p.DueDateYn == "N") || !Window(p, now) {
				continue
			}
			note := Note{UserID: userID, Title: "마감 임박", Body: label + " 마감: " + todo.Content, EventID: todo.EventID}
			if err := s.store.NotifyTodo(ctx, note, todo.ID, today); err != nil {
				return sent, err
			}
			sent++
		}
	}
	if sent > 0 {
		slog.InfoContext(ctx, "[DueDateNotificationScheduler] 마감일 알림 발송 완료", "count", sent)
	}
	return sent, nil
}

// TomorrowEvents sends "tomorrow's event" for events starting tomorrow: to the assignees, or
// to every calendar member when the event has none.
func (s *Scheduler) TomorrowEvents(ctx context.Context) (sent int, err error) {
	today, now := s.clock()
	events, err := s.store.EventsStartingOn(ctx, today.AddDate(0, 0, 1))
	if err != nil || len(events) == 0 {
		return 0, err
	}
	prefs := &prefCache{store: s.store, m: map[string]*Prefs{}}
	for _, ev := range events {
		users, err := s.store.EventAssignees(ctx, ev.ID)
		if err != nil {
			return sent, err
		}
		if len(users) == 0 {
			if users, err = s.store.CalendarMembers(ctx, ev.CalendarID); err != nil {
				return sent, err
			}
		}
		for _, userID := range users {
			done, err := s.store.EventNotified(ctx, ev.ID, userID, today)
			if err != nil {
				return sent, err
			}
			if done {
				continue
			}
			p, err := prefs.get(ctx, userID)
			if err != nil {
				return sent, err
			}
			if !Window(p, now) {
				continue
			}
			note := Note{UserID: userID, Title: "내일 일정", Body: "내일 일정: " + ev.Title, EventID: ev.ID}
			if err := s.store.NotifyEvent(ctx, note, ev.ID, today); err != nil {
				return sent, err
			}
			sent++
		}
	}
	if sent > 0 {
		slog.InfoContext(ctx, "[EventDueNotificationScheduler] 일정 D-1 알림 발송 완료", "count", sent)
	}
	return sent, nil
}

// Run checks both every CheckInterval, on the ten-minute marks like the Java cron
// "0 */10 * * * *", until ctx ends. A failed round is logged and the next one runs as usual.
func (s *Scheduler) Run(ctx context.Context) {
	for {
		now := s.now()
		next := now.Truncate(CheckInterval).Add(CheckInterval)
		select {
		case <-ctx.Done():
			return
		case <-time.After(next.Sub(now)):
		}
		if _, err := s.DueDates(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "[DueDateNotificationScheduler] 마감일 알림 체크 실패", "error", err.Error())
		}
		if _, err := s.TomorrowEvents(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "[EventDueNotificationScheduler] 일정 D-1 알림 체크 실패", "error", err.Error())
		}
	}
}
