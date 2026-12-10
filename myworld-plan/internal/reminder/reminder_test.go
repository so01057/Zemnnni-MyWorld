package reminder

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
)

/* Ported from DueDateNotificationSchedulerTest and the NotificationWindow case of InviteCodesTest. */

const user = "01hqp15user000000000000000"

var kstToday = jtime.Day(2026, 10, 24)

type fake struct {
	todos     []Todo
	events    []Event
	assignees map[string][]string
	members   map[string][]string
	prefs     map[string]*Prefs
	logged    map[string]bool
	notes     []Note
	logs      []string
	asked     []time.Time
}

func (f *fake) OpenTodosDue(_ context.Context, days []time.Time) ([]Todo, error) {
	f.asked = days
	return f.todos, nil
}
func (f *fake) EventsStartingOn(_ context.Context, day time.Time) ([]Event, error) {
	f.asked = []time.Time{day}
	return f.events, nil
}
func (f *fake) EventAssignees(_ context.Context, id string) ([]string, error) {
	return f.assignees[id], nil
}
func (f *fake) CalendarMembers(_ context.Context, id string) ([]string, error) {
	return f.members[id], nil
}
func (f *fake) Prefs(_ context.Context, id string) (*Prefs, error) { return f.prefs[id], nil }
func (f *fake) TodoNotified(_ context.Context, todoID, userID string, day time.Time) (bool, error) {
	return f.logged[todoID+"|"+userID+"|"+jtime.FormatDate(day)], nil
}
func (f *fake) EventNotified(_ context.Context, eventID, userID string, day time.Time) (bool, error) {
	return f.logged[eventID+"|"+userID+"|"+jtime.FormatDate(day)], nil
}
func (f *fake) NotifyTodo(_ context.Context, n Note, todoID string, day time.Time) error {
	f.notes = append(f.notes, n)
	f.logs = append(f.logs, todoID+"|"+jtime.FormatDate(day))
	return nil
}
func (f *fake) NotifyEvent(_ context.Context, n Note, eventID string, day time.Time) error {
	f.notes = append(f.notes, n)
	f.logs = append(f.logs, eventID+"|"+jtime.FormatDate(day))
	return nil
}

func at(utc string) func() time.Time {
	t, err := time.Parse(time.RFC3339, utc)
	if err != nil {
		panic(err)
	}
	return func() time.Time { return t }
}

func todoDue(day time.Time) *fake {
	return &fake{
		todos:     []Todo{{ID: "todo1", EventID: "event1", Content: "보고서 제출", DueDate: day}},
		assignees: map[string][]string{"event1": {user}},
		prefs:     map[string]*Prefs{},
		logged:    map[string]bool{},
	}
}

func TestWindow(t *testing.T) {
	custom := &Prefs{NotificationTime: ptr(jtime.ClockOf(7, 30))}
	cases := []struct {
		p    *Prefs
		now  jtime.Clock
		want bool
	}{
		{nil, jtime.ClockOf(9, 0), true},
		{nil, jtime.ClockOf(9, 9), true},
		{nil, jtime.ClockOf(9, 10), false},
		{nil, jtime.ClockOf(8, 59), false},
		{custom, jtime.ClockOf(7, 35), true},
		{custom, jtime.ClockOf(9, 0), false},
	}
	for _, c := range cases {
		if got := Window(c.p, c.now); got != c.want {
			t.Fatalf("Window(%v, %v) = %v", c.p, c.now, got)
		}
	}
}

func TestDueTodayInsideDefaultWindow(t *testing.T) {
	f := todoDue(kstToday)
	/* UTC 00:05 is 09:05 in Korea */
	sent, err := New(f, at("2026-10-24T00:05:00Z")).DueDates(context.Background())
	if err != nil || sent != 1 {
		t.Fatalf("sent %d err %v", sent, err)
	}
	if !reflect.DeepEqual(f.asked, []time.Time{kstToday, kstToday.AddDate(0, 0, 1)}) {
		t.Fatalf("asked for %v", f.asked)
	}
	want := Note{UserID: user, Title: "마감 임박", Body: "오늘 마감: 보고서 제출", EventID: "event1"}
	if !reflect.DeepEqual(f.notes, []Note{want}) || !reflect.DeepEqual(f.logs, []string{"todo1|2026-10-24"}) {
		t.Fatalf("notes %v logs %v", f.notes, f.logs)
	}
}

func TestUsesKoreanDateAndWaitsForWindow(t *testing.T) {
	f := todoDue(kstToday.AddDate(0, 0, 1))
	/* UTC 23:55 on the 23rd is 08:55 on the 24th in Korea */
	sent, _ := New(f, at("2026-10-23T23:55:00Z")).DueDates(context.Background())
	if sent != 0 || !reflect.DeepEqual(f.asked, []time.Time{kstToday, kstToday.AddDate(0, 0, 1)}) {
		t.Fatalf("sent %d asked %v", sent, f.asked)
	}
}

func TestCustomTimeSaysTomorrow(t *testing.T) {
	f := todoDue(kstToday.AddDate(0, 0, 1))
	f.prefs[user] = &Prefs{NotificationTime: ptr(jtime.ClockOf(7, 30))}
	/* 07:35 in Korea */
	if sent, _ := New(f, at("2026-10-23T22:35:00Z")).DueDates(context.Background()); sent != 1 || f.notes[0].Body != "내일 마감: 보고서 제출" {
		t.Fatalf("sent %d notes %v", sent, f.notes)
	}
}

func TestSkipsAlreadySentAndTurnedOff(t *testing.T) {
	f := todoDue(kstToday)
	f.logged["todo1|"+user+"|2026-10-24"] = true
	if sent, _ := New(f, at("2026-10-24T00:05:00Z")).DueDates(context.Background()); sent != 0 || len(f.logs) != 0 {
		t.Fatalf("already sent: %d %v", sent, f.logs)
	}
	f = todoDue(kstToday)
	f.prefs[user] = &Prefs{DueDateYn: ptr("N")}
	if sent, _ := New(f, at("2026-10-24T00:05:00Z")).DueDates(context.Background()); sent != 0 {
		t.Fatalf("turned off: %d", sent)
	}
}

func TestTomorrowEventsGoToAssigneesOrEveryMember(t *testing.T) {
	f := &fake{
		events:    []Event{{ID: "e1", CalendarID: "c1", Title: "회의"}, {ID: "e2", CalendarID: "c1", Title: "점심"}},
		assignees: map[string][]string{"e1": {"u1"}},
		members:   map[string][]string{"c1": {"u1", "u2"}},
		prefs:     map[string]*Prefs{"u2": {NotificationTime: ptr(jtime.ClockOf(7, 30))}},
		logged:    map[string]bool{},
	}
	sent, err := New(f, at("2026-10-24T00:05:00Z")).TomorrowEvents(context.Background())
	if err != nil || sent != 2 {
		t.Fatalf("sent %d err %v notes %v", sent, err, f.notes)
	}
	if !f.asked[0].Equal(kstToday.AddDate(0, 0, 1)) {
		t.Fatalf("asked %v", f.asked)
	}
	/* u2 has a 07:30 window, so at 09:05 only u1 hears about both events. */
	for _, n := range f.notes {
		if n.UserID != "u1" || n.Title != "내일 일정" {
			t.Fatalf("note %v", n)
		}
	}
	if f.notes[1].Body != "내일 일정: 점심" {
		t.Fatalf("notes %v", f.notes)
	}
}

func ptr[T any](v T) *T { return &v }
