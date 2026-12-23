package inbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
)

/* fakeStream keeps the stream and this consumer's unfinished messages in memory, the way a Redis consumer group does. */
type fakeStream struct {
	fresh   []redis.XMessage
	pending []redis.XMessage
	doneErr error
}

func (f *fakeStream) EnsureGroup(context.Context) error { return nil }

func (f *fakeStream) Read(_ context.Context, start string, _ time.Duration) ([]redis.XMessage, error) {
	if start == ">" {
		out := f.fresh
		f.pending = append(f.pending, out...)
		f.fresh = nil
		return out, nil
	}
	var out []redis.XMessage
	for _, m := range f.pending {
		if m.ID > start && len(out) < batch {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *fakeStream) Done(_ context.Context, ids []string) error {
	if f.doneErr != nil {
		return f.doneErr
	}
	var left []redis.XMessage
	for _, m := range f.pending {
		keep := true
		for _, id := range ids {
			keep = keep && id != m.ID
		}
		if keep {
			left = append(left, m)
		}
	}
	f.pending = left
	return nil
}

/* fakeSaver keeps one notification per (user, service, dedupe key) and fails while down is set. */
type fakeSaver struct {
	down  bool
	saved map[string]notifyevent.Event
	calls int
}

func (f *fakeSaver) Save(_ context.Context, e notifyevent.Event) (bool, error) {
	f.calls++
	if f.down {
		return false, errors.New("db down")
	}
	if f.saved == nil {
		f.saved = map[string]notifyevent.Event{}
	}
	key := e.UserID + "|" + e.Service + "|" + e.DedupeKey
	if _, ok := f.saved[key]; ok {
		return false, nil
	}
	f.saved[key] = e
	return true, nil
}

const (
	secretTitle = "made-up-title-do-not-log"
	secretBody  = "made-up-body-do-not-log"
)

func message(id, eventID, dedupe string, change func(map[string]any)) redis.XMessage {
	e := notifyevent.Event{Version: notifyevent.Version, EventID: eventID, UserID: "user-a", Service: notifyevent.ServicePlan,
		Type: "calendar.invited", Title: secretTitle, Body: secretBody, Path: "/calendars/1", Level: notifyevent.LevelInfo,
		DedupeKey: dedupe, OccurredAt: time.Date(2026, 12, 23, 1, 2, 3, 0, time.UTC)}
	values := map[string]any{}
	kv := e.Values()
	for i := 0; i < len(kv); i += 2 {
		values[kv[i].(string)] = kv[i+1]
	}
	if change != nil {
		change(values)
	}
	return redis.XMessage{ID: id, Values: values}
}

const (
	eventA = "01JFQ4Z5T0000000000000000A"
	eventB = "01JFQ4Z5T0000000000000000B"
	eventC = "01JFQ4Z5T0000000000000000C"
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func TestConsumerStoresOncePerDedupeKey(t *testing.T) {
	logs := captureLogs(t)
	st := &fakeStream{fresh: []redis.XMessage{message("1-0", eventA, "invite:1", nil), message("2-0", eventB, "invite:1", nil)}}
	sv := &fakeSaver{}
	c := &Consumer{stream: st, saver: sv}
	failed, err := c.round(context.Background())
	if err != nil || failed != 0 {
		t.Fatalf("round = %d, %v", failed, err)
	}
	if len(sv.saved) != 1 || len(st.pending) != 0 {
		t.Fatalf("saved = %d, pending = %d: a repeat must be acknowledged and stored once", len(sv.saved), len(st.pending))
	}
	if s := logs.String(); strings.Contains(s, secretTitle) || strings.Contains(s, secretBody) {
		t.Fatalf("title or body reached the log: %s", s)
	}
}

func TestConsumerDropsInvalidAndKeepsGoing(t *testing.T) {
	logs := captureLogs(t)
	st := &fakeStream{fresh: []redis.XMessage{
		message("1-0", eventA, "k1", func(v map[string]any) { v[notifyevent.FieldVersion] = "2" }),
		message("2-0", eventB, "k2", func(v map[string]any) { v[notifyevent.FieldPath] = "https://example.invalid/x" }),
		{ID: "3-0"},
		message("4-0", eventC, "k3", nil),
	}}
	sv := &fakeSaver{}
	c := &Consumer{stream: st, saver: sv}
	failed, err := c.round(context.Background())
	if err != nil || failed != 0 {
		t.Fatalf("round = %d, %v", failed, err)
	}
	if len(sv.saved) != 1 || sv.calls != 1 || len(st.pending) != 0 {
		t.Fatalf("saved = %d, calls = %d, pending = %d: bad messages are dropped, the good one behind them is stored",
			len(sv.saved), sv.calls, len(st.pending))
	}
	s := logs.String()
	if !strings.Contains(s, eventA) || !strings.Contains(s, eventB) || !strings.Contains(s, `"version":"2"`) {
		t.Fatalf("a dropped message must log its eventId and version: %s", s)
	}
	if strings.Contains(s, secretTitle) || strings.Contains(s, secretBody) || strings.Contains(s, "example.invalid") {
		t.Fatalf("a dropped message's content reached the log: %s", s)
	}
}

func TestConsumerRetriesAfterStoreFailure(t *testing.T) {
	captureLogs(t)
	st := &fakeStream{fresh: []redis.XMessage{message("1-0", eventA, "k1", nil), message("2-0", eventB, "k2", nil)}}
	sv := &fakeSaver{down: true}
	c := &Consumer{stream: st, saver: sv}
	failed, err := c.round(context.Background())
	if err != nil || failed != 2 || len(st.pending) != 2 {
		t.Fatalf("round = %d, %v, pending = %d: nothing is acknowledged while the store fails", failed, err, len(st.pending))
	}
	/* Still down: the unfinished ones are tried again and a new message behind them is tried too. */
	st.fresh = []redis.XMessage{message("3-0", eventC, "k3", nil)}
	if failed, _ = c.round(context.Background()); failed != 3 || len(st.pending) != 3 {
		t.Fatalf("second round = %d, pending = %d", failed, len(st.pending))
	}
	sv.down = false
	if failed, err = c.round(context.Background()); err != nil || failed != 0 {
		t.Fatalf("third round = %d, %v", failed, err)
	}
	if len(sv.saved) != 3 || len(st.pending) != 0 {
		t.Fatalf("saved = %d, pending = %d after the store came back", len(sv.saved), len(st.pending))
	}
}

func TestConsumerRepeatsWhenAckFails(t *testing.T) {
	captureLogs(t)
	st := &fakeStream{fresh: []redis.XMessage{message("1-0", eventA, "k1", nil)}, doneErr: errors.New("redis down")}
	sv := &fakeSaver{}
	c := &Consumer{stream: st, saver: sv}
	if _, err := c.round(context.Background()); err == nil {
		t.Fatal("a failed acknowledge must end the round with its error")
	}
	st.doneErr = nil
	if failed, err := c.round(context.Background()); err != nil || failed != 0 {
		t.Fatalf("round = %d, %v", failed, err)
	}
	if len(sv.saved) != 1 || sv.calls != 2 || len(st.pending) != 0 {
		t.Fatalf("saved = %d, calls = %d, pending = %d: stored once, acknowledged on the repeat", len(sv.saved), sv.calls, len(st.pending))
	}
}

func TestConsumerStopsAfterAFullFailedBatch(t *testing.T) {
	captureLogs(t)
	st := &fakeStream{}
	for i := range batch + 10 {
		st.fresh = append(st.fresh, message(fmt.Sprintf("%03d-0", i), ids.NewULID(), fmt.Sprintf("k%d", i), nil))
	}
	sv := &fakeSaver{down: true}
	c := &Consumer{stream: st, saver: sv}
	if failed, _ := c.round(context.Background()); failed != batch+10 {
		t.Fatalf("first round failed %d", failed)
	}
	sv.calls = 0
	/* The database is still down: one batch is tried, not everything that is waiting. */
	if failed, err := c.round(context.Background()); err != nil || failed != batch || sv.calls != batch {
		t.Fatalf("round = %d, %v, calls = %d, want one batch", failed, err, sv.calls)
	}
	sv.down = false
	if failed, err := c.round(context.Background()); err != nil || failed != 0 || len(sv.saved) != batch+10 || len(st.pending) != 0 {
		t.Fatalf("round = %d, %v, saved = %d, pending = %d", failed, err, len(sv.saved), len(st.pending))
	}
}

func TestClip(t *testing.T) {
	if got := clip(strings.Repeat("가", 100)); len([]rune(got)) != clipLen {
		t.Fatalf("clip kept %d characters", len([]rune(got)))
	}
	if clip("short") != "short" {
		t.Fatal("a short value must stay as it is")
	}
}
