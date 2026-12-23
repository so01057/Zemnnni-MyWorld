package reviews

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
)

/* sendable fills what Enqueue fills, so Validate judges only what this package wrote. */
func sendable(e notifyevent.Event) notifyevent.Event {
	e.Version, e.EventID, e.OccurredAt = notifyevent.Version, ids.NewULID(), time.Now().UTC()
	return e
}

func TestDraftDoneEvent(t *testing.T) {
	s := draftSubject{reviewID: "01JTESTREVIEWNOTIFY0000001", owner: "user-test", storeName: "지어낸 가게"}
	e := draftDoneEvent(s, 3)
	want := notifyevent.Event{UserID: "user-test", Service: "yuunnmy", Type: "review.draft.done", Level: "info", Title: "초안이 완성됐어요",
		Body: "지어낸 가게", Path: "/reviews/01JTESTREVIEWNOTIFY0000001/drafts/3", DedupeKey: "review.draft.done:01JTESTREVIEWNOTIFY0000001:3"}
	if e != want {
		t.Fatalf("event = %+v", e)
	}
	if err := sendable(e).Validate(); err != nil {
		t.Fatalf("the contract refuses it: %v", err)
	}
	if again := draftDoneEvent(s, 3); again.DedupeKey != e.DedupeKey {
		t.Fatalf("the same version must give the same key: %q, %q", e.DedupeKey, again.DedupeKey)
	}
	if next := draftDoneEvent(s, 4); next.DedupeKey == e.DedupeKey {
		t.Fatal("another version must give another key")
	}
}

func TestDraftFailedEvent(t *testing.T) {
	first := time.Date(2026, 12, 23, 10, 0, 0, 123456000, time.UTC)
	s := draftSubject{reviewID: "01JTESTREVIEWNOTIFY0000001", owner: "user-test", storeName: "지어낸 가게", startedAt: &first}
	e := draftFailedEvent(s)
	want := notifyevent.Event{UserID: "user-test", Service: "yuunnmy", Type: "review.draft.failed", Level: "important", Title: "초안을 만들지 못했어요",
		Body: "지어낸 가게", Path: "/reviews/01JTESTREVIEWNOTIFY0000001",
		DedupeKey: "review.draft.failed:01JTESTREVIEWNOTIFY0000001:20261223T100000.123456"}
	if e != want {
		t.Fatalf("event = %+v", e)
	}
	if err := sendable(e).Validate(); err != nil {
		t.Fatalf("the contract refuses it: %v", err)
	}
	if again := draftFailedEvent(s); again.DedupeKey != e.DedupeKey {
		t.Fatal("the same attempt must give the same key")
	}
	second := first.Add(time.Minute)
	s.startedAt = &second
	if next := draftFailedEvent(s); next.DedupeKey == e.DedupeKey {
		t.Fatal("the next attempt must give another key")
	}
	s.startedAt = nil
	if err := sendable(draftFailedEvent(s)).Validate(); err != nil {
		t.Fatalf("a review without a start time must still give a valid event: %v", err)
	}
}

/* The events carry the store name and nothing else of the review: no error, prompt or draft text. */
func TestDraftEventsCarryOnlyTheStoreName(t *testing.T) {
	s := draftSubject{reviewID: "01JTESTREVIEWNOTIFY0000001", owner: "user-test", storeName: "지어낸 가게"}
	for _, e := range []notifyevent.Event{draftDoneEvent(s, 1), draftFailedEvent(s)} {
		if e.Body != s.storeName {
			t.Fatalf("%s body = %q", e.Type, e.Body)
		}
		if strings.Contains(e.Title+e.Path+e.DedupeKey, s.storeName) || strings.Contains(e.Path+e.DedupeKey, s.owner) {
			t.Fatalf("%s leaks into title, path or key: %+v", e.Type, e)
		}
	}
}

/* The body is the store name without direction marks and control characters; the contract takes what is left. */
func TestStoreBody(t *testing.T) {
	for name, want := range map[string]string{
		"지어낸 가게":                         "지어낸 가게",
		"\u202e지어낸 가게":                   "지어낸 가게",
		"지어낸\u202a\u202b\u202c\u202d 가게": "지어낸 가게",
		"\u2066지어낸\u2067 \u2068가게\u2069": "지어낸 가게",
		"지어낸\u0007 가게\u0000\u009f":       "지어낸 가게",
		"지어낸\n가게\t본점\r":                  "지어낸 가게 본점",
		"지어낸\xff 가게":                     "지어낸 가게",
		"\u202e\u2066\u0007":             "",
		" \n\t ":                         "",
		"":                               "",
	} {
		got := storeBody(name)
		if got != want {
			t.Errorf("storeBody(%q) = %q, want %q", name, got, want)
		}
		s := draftSubject{reviewID: "01JTESTREVIEWNOTIFY0000001", owner: "user-test", storeName: name}
		for _, e := range []notifyevent.Event{draftDoneEvent(s, 1), draftFailedEvent(s)} {
			if e.Body != want {
				t.Errorf("%s body for %q = %q, want %q", e.Type, name, e.Body, want)
			}
			if err := sendable(e).Validate(); err != nil {
				t.Errorf("the contract refuses %s for %q: %v", e.Type, name, err)
			}
		}
	}
}

func TestErrorKind(t *testing.T) {
	for want, err := range map[string]error{
		"invalid":             fmt.Errorf("wrapped: %w", notifyevent.ErrInvalid),
		"sqlstate 42P01":      fmt.Errorf("wrapped: %w", &pgconn.PgError{Code: "42P01", Message: "made-up message"}),
		"context":             context.DeadlineExceeded,
		"*errors.errorString": errors.New("made-up error"),
	} {
		if got := errorKind(err); got != want {
			t.Errorf("errorKind(%v) = %q, want %q", err, got, want)
		}
	}
}
