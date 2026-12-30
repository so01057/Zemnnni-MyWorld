package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/live"
)

/* fakeAnnouncer records the signals, or fails. */
type fakeAnnouncer struct {
	signals []live.Signal
	err     error
	/* Runs before the signal is recorded. */
	onPublish func()
}

func (f *fakeAnnouncer) Publish(ctx context.Context, s live.Signal) error {
	if err := errors.Join(ctx.Err(), f.err); err != nil {
		return err
	}
	if f.onPublish != nil {
		f.onPublish()
	}
	f.signals = append(f.signals, s)
	return nil
}

func madeUp() notifyevent.Event {
	return notifyevent.Event{UserID: "u", Service: "plan", Type: "it.made", Title: "지어낸 제목", Body: "지어낸 본문",
		Level: notifyevent.LevelInfo, DedupeKey: "plan:1", OccurredAt: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)}
}

func TestOnlyStoredChangesAreAnnounced(t *testing.T) {
	ctx := context.Background()
	fs, out := &fakeStore{deleted: true}, &fakeAnnouncer{}
	s := NewService(fs, out, testKeep)

	if stored, err := s.Save(ctx, madeUp()); err != nil || !stored {
		t.Fatalf("save = %v, %v", stored, err)
	}
	if len(out.signals) != 1 || out.signals[0].Kind != KindNotification || out.signals[0].UserID != "u" || !isID(out.signals[0].ID) {
		t.Fatalf("after a save = %+v", out.signals)
	}
	if len(fs.trims) != 0 {
		t.Fatalf("a received event removed others: %v", fs.trims)
	}
	/* The signal is what crosses pods: it must not carry what the notification says. */
	if b, _ := json.Marshal(out.signals[0]); strings.Contains(string(b), "지어낸") {
		t.Fatalf("the signal carries content: %s", b)
	}

	/* A repeat and a failed insert stored nothing, so there is nothing to tell. */
	fs.notStored = true
	if stored, err := s.Save(ctx, madeUp()); err != nil || stored {
		t.Fatalf("repeat = %v, %v", stored, err)
	}
	fs.insertErr = errors.New("database down")
	if _, err := s.Save(ctx, madeUp()); err == nil {
		t.Fatal("a failed insert must fail the save")
	}
	if len(out.signals) != 1 {
		t.Fatalf("announced without storing: %+v", out.signals)
	}

	id := newID(time.Now(), time.Now())
	if _, err := s.Read(ctx, "u", "plan", id); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "u", id); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveUser(ctx, "u"); err != nil {
		t.Fatal(err)
	}
	want := []live.Signal{{Kind: KindUnread, UserID: "u"}, {Kind: KindUnread, UserID: "u"}, {Kind: live.KindKick, UserID: "u"}}
	if got := out.signals[1:]; len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("after read, delete, withdrawal = %+v", got)
	}

	/* Nothing was deleted: nothing to tell. */
	fs.deleted = false
	_ = s.Delete(ctx, "u", id)
	if len(out.signals) != 4 {
		t.Fatalf("announced a delete of nothing: %+v", out.signals)
	}
}

func TestAnnounceFailureNeverFailsTheChange(t *testing.T) {
	logs := captureLogs(t)
	s := NewService(&fakeStore{deleted: true}, &fakeAnnouncer{err: errors.New("redis down")}, testKeep)
	ctx := context.Background()
	if stored, err := s.Save(ctx, madeUp()); err != nil || !stored {
		t.Fatalf("save = %v, %v", stored, err)
	}
	if err := s.RemoveUser(ctx, "u"); err != nil {
		t.Fatalf("withdrawal = %v", err)
	}
	if out := logs.String(); strings.Contains(out, "지어낸") || !strings.Contains(out, "실시간 연결에 알리지 못함") {
		t.Fatalf("logs = %s", out)
	}
}

func TestLowerCaseIDsAreReadAsUpperCase(t *testing.T) {
	ctx := context.Background()
	fs := &fakeStore{deleted: true}
	s := NewService(fs, nil, testKeep)
	id := newID(time.Now(), time.Now())
	lower := strings.ToLower(id)
	if lower == id {
		t.Fatalf("the test id has no letter: %s", id)
	}
	if _, err := s.List(ctx, "u", "plan", lower, ""); err != nil || fs.before != id {
		t.Fatalf("before = %q, %v, want %q", fs.before, err, id)
	}
	if _, err := s.Read(ctx, "u", "plan", lower); err != nil || fs.upTo != id {
		t.Fatalf("upTo = %q, %v, want %q", fs.upTo, err, id)
	}
	if err := s.Delete(ctx, "u", lower); err != nil || fs.deletedID != id {
		t.Fatalf("delete = %q, %v, want %q", fs.deletedID, err, id)
	}
	if _, err := s.Opening(ctx, "u", lower); err != nil || fs.sinceID != id {
		t.Fatalf("Last-Event-ID = %q, %v, want %q", fs.sinceID, err, id)
	}
}

func names(events []live.Event) string {
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = e.Name
	}
	return strings.Join(out, ",")
}

func TestOpening(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2026, 12, 23, 1, 2, 3, 0, time.UTC)
	last := newID(at, at)
	fs := &fakeStore{unread: []RoomUnread{{Service: "invest", UnreadCount: 1}, {Service: "plan", UnreadCount: 2}}}
	s := NewService(fs, nil, testKeep)

	/* Nothing to continue from: the counts only. */
	events, err := s.Opening(ctx, "u", "")
	if err != nil || names(events) != "unread" || fs.sinceLimit != 0 {
		t.Fatalf("opening = %s, %v", names(events), err)
	}
	if b, _ := json.Marshal(events[0].Data); string(b) != `{"unreadCount":3,"rooms":[{"service":"invest","unreadCount":1},{"service":"plan","unreadCount":2}]}` ||
		events[0].ID != "" {
		t.Fatalf("unread = %s, id %q", b, events[0].ID)
	}

	/* Missed ones come first, oldest first, each with its id as the event id. */
	fs.missed = []Notification{
		{ID: "01", Service: "plan", Type: "it.made", Title: "제목 1", Body: "본문 1", Path: "/it/1", Level: "info", OccurredAt: at},
		{ID: "02", Service: "invest", Title: "제목 2", Level: "warn", OccurredAt: at},
	}
	events, err = s.Opening(ctx, "u", last)
	if err != nil || names(events) != "notification,notification,unread" || fs.sinceLimit != ReplayLimit+1 || fs.sinceOverlap != 10*time.Second {
		t.Fatalf("resume = %s, %v, limit %d, overlap %s", names(events), err, fs.sinceLimit, fs.sinceOverlap)
	}
	if b, _ := json.Marshal(events[0].Data); events[0].ID != "01" || events[1].ID != "02" ||
		string(b) != `{"id":"01","service":"plan","title":"제목 1","body":"본문 1","path":"/it/1","level":"info","occurredAt":"2026-12-23T01:02:03Z"}` {
		t.Fatalf("notification = %s, ids %q %q", b, events[0].ID, events[1].ID)
	}

	/* Exactly the limit is still replayed, one more is a reset. */
	fs.missed = make([]Notification, ReplayLimit)
	if events, err = s.Opening(ctx, "u", last); err != nil || len(events) != ReplayLimit+1 {
		t.Fatalf("at the limit = %d events, %v", len(events), err)
	}
	fs.missed = make([]Notification, ReplayLimit+1)
	if events, err = s.Opening(ctx, "u", last); err != nil || names(events) != "reset,unread" {
		t.Fatalf("past the limit = %s, %v", names(events), err)
	}

	/* The last one is gone (deleted, purged, or never the user's): a reset. */
	fs.missed, fs.lastGone = nil, true
	if events, err = s.Opening(ctx, "u", last); err != nil || names(events) != "reset,unread" {
		t.Fatalf("unknown last id = %s, %v", names(events), err)
	}

	if _, err = s.Opening(ctx, "u", "nope"); !errors.Is(err, response.ErrInvalidRequest) {
		t.Fatalf("a Last-Event-ID that is no ULID = %v, want COMMON400", err)
	}
	fs.unreadErr = errors.New("database down")
	if _, err = s.Opening(ctx, "u", ""); err == nil {
		t.Fatal("a failed read must fail the opening")
	}
}

func TestEventsAreTheNotificationAndStateIsTheCounts(t *testing.T) {
	ctx := context.Background()
	fs := &fakeStore{items: []Notification{{ID: "01", Service: "plan", Title: "제목"}}, unread: []RoomUnread{{Service: "plan", UnreadCount: 1}}}
	s := NewService(fs, nil, testKeep)
	events, err := s.Events(ctx, live.Signal{Kind: KindNotification, UserID: "u", ID: "01"})
	if err != nil || names(events) != "notification" || events[0].ID != "01" {
		t.Fatalf("stored = %s, %v", names(events), err)
	}
	/* Deleted before it could be read, and a signal that is about no notification. */
	for _, sig := range []live.Signal{{Kind: KindNotification, UserID: "u", ID: "02"}, {Kind: KindUnread, UserID: "u"}} {
		if events, err = s.Events(ctx, sig); err != nil || len(events) != 0 {
			t.Fatalf("%+v = %s, %v", sig, names(events), err)
		}
	}
	state := func(want string) {
		t.Helper()
		events, err := s.State(ctx, "u")
		if err != nil || names(events) != "unread" {
			t.Fatalf("state = %s, %v", names(events), err)
		}
		if b, _ := json.Marshal(events[0].Data); string(b) != want {
			t.Fatalf("state = %s, want %s", b, want)
		}
	}
	state(`{"unreadCount":1,"rooms":[{"service":"plan","unreadCount":1}]}`)
	/* No rooms is an empty list, not null. */
	fs.unread = nil
	state(`{"unreadCount":0,"rooms":[]}`)
	fs.unreadErr = errors.New("database down")
	if _, err := s.State(ctx, "u"); err == nil {
		t.Fatal("a failed read must fail the state")
	}
}
