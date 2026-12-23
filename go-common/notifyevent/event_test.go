package notifyevent

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func validEvent() Event {
	return Event{
		EventID: "01JFZZZZZZZZZZZZZZZZZZZZZZ", UserID: "01ituser000000000000000000", Service: ServicePlan,
		Type: "calendar.invited", Title: "새 초대", Body: "달력에 초대받았다", Path: "/calendars/1",
		Level: LevelInfo, DedupeKey: "calendar.invited:1",
		OccurredAt: time.Date(2026, 12, 23, 1, 2, 3, 0, time.UTC),
	}
}

func TestValidate(t *testing.T) {
	han := func(n int) string { return strings.Repeat("가", n) }
	cases := []struct {
		name string
		edit func(*Event)
		ok   bool
	}{
		{"valid", func(*Event) {}, true},
		{"eventId empty", func(e *Event) { e.EventID = "" }, false},
		{"eventId not a ULID", func(e *Event) { e.EventID = "not-a-ulid" }, false},
		{"userId empty", func(e *Event) { e.UserID = " " }, false},
		{"userId 50", func(e *Event) { e.UserID = strings.Repeat("u", 50) }, true},
		{"userId 51", func(e *Event) { e.UserID = strings.Repeat("u", 51) }, false},
		{"every service", func(e *Event) { e.Service = ServiceSystem }, true},
		{"unknown service", func(e *Event) { e.Service = "auth" }, false},
		{"service is case sensitive", func(e *Event) { e.Service = "Plan" }, false},
		{"type empty", func(e *Event) { e.Type = "" }, false},
		{"type 60", func(e *Event) { e.Type = strings.Repeat("a", 60) }, true},
		{"type 61", func(e *Event) { e.Type = strings.Repeat("a", 61) }, false},
		{"type allowed marks", func(e *Event) { e.Type = "a_b.c-9" }, true},
		{"type upper case", func(e *Event) { e.Type = "Calendar" }, false},
		{"type with a space", func(e *Event) { e.Type = "a b" }, false},
		{"type with a newline at the end", func(e *Event) { e.Type = "abc\n" }, false},
		{"title empty", func(e *Event) { e.Title = "" }, false},
		{"title blank", func(e *Event) { e.Title = "   " }, false},
		{"title 200 Korean characters", func(e *Event) { e.Title = han(200) }, true},
		{"title 201", func(e *Event) { e.Title = han(201) }, false},
		{"title with a newline", func(e *Event) { e.Title = "a\nb" }, false},
		{"body empty", func(e *Event) { e.Body = "" }, true},
		{"body 1000", func(e *Event) { e.Body = han(1000) }, true},
		{"body 1001", func(e *Event) { e.Body = han(1001) }, false},
		{"body with newlines", func(e *Event) { e.Body = "a\nb" }, true},
		{"body with NUL", func(e *Event) { e.Body = "a\x00b" }, false},
		{"body broken UTF-8", func(e *Event) { e.Body = "a\xffb" }, false},
		{"dedupeKey empty", func(e *Event) { e.DedupeKey = "" }, false},
		{"dedupeKey 200", func(e *Event) { e.DedupeKey = strings.Repeat("k", 200) }, true},
		{"dedupeKey 201", func(e *Event) { e.DedupeKey = strings.Repeat("k", 201) }, false},
		{"level important", func(e *Event) { e.Level = LevelImportant }, true},
		{"level empty", func(e *Event) { e.Level = "" }, false},
		{"level unknown", func(e *Event) { e.Level = "urgent" }, false},
		{"path empty", func(e *Event) { e.Path = "" }, true},
		{"path root", func(e *Event) { e.Path = "/" }, true},
		{"path with query", func(e *Event) { e.Path = "/events/1?tab=comments#c2" }, true},
		{"path 500", func(e *Event) { e.Path = "/" + strings.Repeat("a", 499) }, true},
		{"path 501", func(e *Event) { e.Path = "/" + strings.Repeat("a", 500) }, false},
		{"path without a leading slash", func(e *Event) { e.Path = "events/1" }, false},
		{"path protocol-relative", func(e *Event) { e.Path = "//evil.example/x" }, false},
		{"path full address", func(e *Event) { e.Path = "https://evil.example/x" }, false},
		{"path javascript", func(e *Event) { e.Path = "javascript:alert(1)" }, false},
		{"path backslash host", func(e *Event) { e.Path = `/\evil.example` }, false},
		{"path backslash inside", func(e *Event) { e.Path = `/a\b` }, false},
		{"path with a tab", func(e *Event) { e.Path = "/\t/evil.example" }, false},
		{"path with a newline", func(e *Event) { e.Path = "/a\nb" }, false},
		{"path with DEL", func(e *Event) { e.Path = "/a\x7f" }, false},
		{"occurredAt zero", func(e *Event) { e.OccurredAt = time.Time{} }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := validEvent()
			c.edit(&e)
			err := e.Validate()
			if c.ok && err != nil {
				t.Fatalf("want valid, got %v", err)
			}
			if !c.ok && !errors.Is(err, ErrInvalid) {
				t.Fatalf("want ErrInvalid, got %v", err)
			}
		})
	}
}

func TestValidateErrorHidesContent(t *testing.T) {
	e := validEvent()
	e.Title = "비밀 제목" + strings.Repeat("가", 200)
	e.Body = "비밀 본문"
	if msg := e.Validate().Error(); strings.Contains(msg, "비밀") {
		t.Fatalf("error carries the content: %s", msg)
	}
}

func TestValuesParseRoundTrip(t *testing.T) {
	e := validEvent()
	/* Another zone on the way in: the wire value is always UTC. */
	e.OccurredAt = e.OccurredAt.In(time.FixedZone("KST", 9*3600))
	vals := e.Values()
	if len(vals) != 20 {
		t.Fatalf("want 10 fields, got %d values", len(vals))
	}
	msg := map[string]any{}
	for i := 0; i < len(vals); i += 2 {
		s, ok := vals[i+1].(string)
		if !ok {
			t.Fatalf("field %v is not a string: %T", vals[i], vals[i+1])
		}
		msg[vals[i].(string)] = s
	}
	if msg[FieldOccurredAt] != "2026-12-23T01:02:03Z" {
		t.Fatalf("occurredAt = %v", msg[FieldOccurredAt])
	}
	got, err := Parse(msg)
	if err != nil {
		t.Fatal(err)
	}
	want := validEvent()
	if !got.OccurredAt.Equal(want.OccurredAt) {
		t.Fatalf("occurredAt = %v, want %v", got.OccurredAt, want.OccurredAt)
	}
	got.OccurredAt = want.OccurredAt
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParse(t *testing.T) {
	base := func() map[string]any {
		return map[string]any{
			FieldEventID: "01JFZZZZZZZZZZZZZZZZZZZZZZ", FieldUserID: "01ituser000000000000000000", FieldService: "blog",
			FieldType: "comment.added", FieldTitle: "새 댓글", FieldLevel: "info", FieldDedupeKey: "c:1",
			FieldOccurredAt: "2026-12-23T10:02:03.123+09:00",
		}
	}
	e, err := Parse(base())
	if err != nil {
		t.Fatalf("body and path may be left out, and a Java Instant with fractions must parse: %v", err)
	}
	if e.Body != "" || e.Path != "" || e.OccurredAt.Location() != time.UTC || e.OccurredAt.Hour() != 1 {
		t.Fatalf("parsed %+v", e)
	}
	for name, edit := range map[string]func(map[string]any){
		"occurredAt missing":     func(m map[string]any) { delete(m, FieldOccurredAt) },
		"occurredAt not RFC3339": func(m map[string]any) { m[FieldOccurredAt] = "2026-12-23 01:02:03" },
		"title missing":          func(m map[string]any) { delete(m, FieldTitle) },
		"title not a string":     func(m map[string]any) { m[FieldTitle] = 7 },
		"path leaves the site":   func(m map[string]any) { m[FieldPath] = "//evil.example" },
	} {
		m := base()
		edit(m)
		if _, err := Parse(m); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

func TestOutboxTableName(t *testing.T) {
	for _, ok := range []OutboxTable{"pl_notify_outbox", "inv_notify_outbox", "it2_notify_outbox"} {
		q, err := ok.quoted()
		if err != nil || q != `"`+string(ok)+`"` {
			t.Fatalf("%s: quoted = %q, %v", ok, q, err)
		}
	}
	for _, bad := range []OutboxTable{"", "notify_outbox", "_notify_outbox", "pl_events", "PL_notify_outbox",
		`pl_notify_outbox"; DROP TABLE x; --`, "public.pl_notify_outbox", "pl_x_notify_outbox", "pl_notify_outbox "} {
		if _, err := bad.quoted(); err == nil {
			t.Fatalf("%q must be refused", bad)
		}
	}
}
