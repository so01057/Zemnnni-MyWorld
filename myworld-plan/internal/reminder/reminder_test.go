package reminder

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
)

/* Ported from the NotificationWindow case of InviteCodesTest and EventDueNotificationSchedulerTest. */

var kstToday = jtime.Day(2026, 10, 24)

type fake struct {
	events    []Event
	assignees map[string][]string
	members   map[string][]string
	prefs     map[string]*Prefs
	logged    map[string]bool
	notes     []Note
	logs      []string
	asked     []time.Time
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
func (f *fake) EventNotified(_ context.Context, eventID, userID string, day time.Time) (bool, error) {
	return f.logged[eventID+"|"+userID+"|"+jtime.FormatDate(day)], nil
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

func TestTomorrowEventsUseKoreanDateAndWaitForWindow(t *testing.T) {
	f := &fake{
		events:  []Event{{ID: "e1", CalendarID: "c1", Title: "회의"}},
		members: map[string][]string{"c1": {"u1"}},
		prefs:   map[string]*Prefs{},
		logged:  map[string]bool{},
	}
	/* UTC 23:55 on the 23rd is 08:55 on the 24th in Korea: tomorrow is the 25th, the window is not open. */
	sent, err := New(f, at("2026-10-23T23:55:00Z")).TomorrowEvents(context.Background())
	if err != nil || sent != 0 || !reflect.DeepEqual(f.asked, []time.Time{kstToday.AddDate(0, 0, 1)}) {
		t.Fatalf("sent %d err %v asked %v", sent, err, f.asked)
	}
	/* 09:05 in Korea */
	sent, err = New(f, at("2026-10-24T00:05:00Z")).TomorrowEvents(context.Background())
	want := Note{UserID: "u1", Title: "내일 일정", Body: "내일 일정: 회의", EventID: "e1"}
	if err != nil || sent != 1 || !reflect.DeepEqual(f.notes, []Note{want}) || !reflect.DeepEqual(f.logs, []string{"e1|2026-10-24"}) {
		t.Fatalf("sent %d err %v notes %v logs %v", sent, err, f.notes, f.logs)
	}
}

func TestTomorrowEventsSkipAlreadySent(t *testing.T) {
	f := &fake{
		events:  []Event{{ID: "e1", CalendarID: "c1", Title: "회의"}},
		members: map[string][]string{"c1": {"u1", "u2"}},
		prefs:   map[string]*Prefs{},
		logged:  map[string]bool{"e1|u1|2026-10-24": true},
	}
	sent, err := New(f, at("2026-10-24T00:05:00Z")).TomorrowEvents(context.Background())
	if err != nil || sent != 1 || f.notes[0].UserID != "u2" {
		t.Fatalf("sent %d err %v notes %v", sent, err, f.notes)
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
