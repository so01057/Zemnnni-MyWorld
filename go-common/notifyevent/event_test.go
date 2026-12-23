package notifyevent

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func validEvent() Event {
	return Event{
		Version: Version,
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
		{"version empty", func(e *Event) { e.Version = "" }, false},
		{"version unknown", func(e *Event) { e.Version = "2" }, false},
		{"version with a space", func(e *Event) { e.Version = "1 " }, false},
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
		{"occurredAt first second after the zero time", func(e *Event) { e.OccurredAt = time.Date(1, 1, 1, 0, 0, 1, 0, time.UTC) }, true},
		{"occurredAt year 0", func(e *Event) { e.OccurredAt = time.Date(0, 12, 31, 23, 59, 59, 0, time.UTC) }, false},
		{"occurredAt before year 0", func(e *Event) { e.OccurredAt = time.Date(-1, 1, 1, 0, 0, 0, 0, time.UTC) }, false},
		{"occurredAt last second of 9999", func(e *Event) { e.OccurredAt = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC) }, true},
		{"occurredAt year 10000", func(e *Event) { e.OccurredAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) }, false},
		{"occurredAt 9999 here, 10000 in UTC", func(e *Event) {
			e.OccurredAt = time.Date(9999, 12, 31, 23, 59, 59, 0, time.FixedZone("west", -3600))
		}, false},
		{"title U+202A", func(e *Event) { e.Title = "a\u202ab" }, false},
		{"title U+202E", func(e *Event) { e.Title = "a\u202eb" }, false},
		{"title U+2066", func(e *Event) { e.Title = "a\u2066b" }, false},
		{"title U+2069", func(e *Event) { e.Title = "a\u2069b" }, false},
		{"title U+2029 and U+202F are not direction marks", func(e *Event) { e.Title = "a\u2029\u202fb" }, true},
		{"title U+2065 and U+206A are not direction marks", func(e *Event) { e.Title = "a\u2065\u206ab" }, true},
		{"body U+202E", func(e *Event) { e.Body = "a\u202eb" }, false},
		{"body U+2067", func(e *Event) { e.Body = "a\u2067b" }, false},
		{"path U+202E", func(e *Event) { e.Path = "/a\u202eb" }, false},
		{"path U+2068", func(e *Event) { e.Path = "/a\u2068b" }, false},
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
	if len(vals) != 22 || vals[0] != FieldVersion || vals[1] != Version {
		t.Fatalf("want 11 fields starting with the version, got %v", vals)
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
			FieldVersion: "1",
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

func TestParseUnknownVersion(t *testing.T) {
	msg := map[string]any{
		FieldVersion: "2", FieldEventID: "01JFZZZZZZZZZZZZZZZZZZZZZZ", FieldService: "blog", FieldType: "comment.added",
		FieldTitle: "새 댓글", "somethingNew": "x",
	}
	e, err := Parse(msg)
	if !errors.Is(err, ErrUnknownVersion) || !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrUnknownVersion that is also ErrInvalid, got %v", err)
	}
	/* The receiver logs these four when it drops the message. */
	if e.Version != "2" || e.EventID != "01JFZZZZZZZZZZZZZZZZZZZZZZ" || e.Service != "blog" || e.Type != "comment.added" {
		t.Fatalf("the dropped message cannot be named in a log: %+v", e)
	}

	delete(msg, FieldVersion)
	if _, err := Parse(msg); !errors.Is(err, ErrUnknownVersion) {
		t.Fatalf("a message without a version: want ErrUnknownVersion, got %v", err)
	}

	/* A known version that fails another rule is invalid, but not an unknown version. */
	msg[FieldVersion] = Version
	if _, err := Parse(msg); !errors.Is(err, ErrInvalid) || errors.Is(err, ErrUnknownVersion) {
		t.Fatalf("want a plain ErrInvalid, got %v", err)
	}
}

// Validate and Parse must agree: what the publisher may send, the receiver reads, and a time
// the wire format cannot carry is refused on both sides.
func TestOccurredAtValidateAndParseAgree(t *testing.T) {
	wire := func(e Event) map[string]any {
		m := map[string]any{}
		vals := e.Values()
		for i := 0; i < len(vals); i += 2 {
			m[vals[i].(string)] = vals[i+1]
		}
		return m
	}
	for _, at := range []time.Time{
		time.Date(-1, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(0, 12, 31, 23, 59, 59, 0, time.UTC),
		{},
		time.Date(1, 1, 1, 0, 0, 1, 0, time.UTC),
		time.Date(2026, 12, 23, 1, 2, 3, 0, time.UTC),
		time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC),
		time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(292277026596, 12, 4, 15, 30, 7, 0, time.UTC),
	} {
		e := validEvent()
		e.OccurredAt = at
		validateErr := e.Validate()
		_, parseErr := Parse(wire(e))
		if (validateErr == nil) != (parseErr == nil) {
			t.Fatalf("%v: Validate = %v, Parse = %v", at, validateErr, parseErr)
		}
	}
	/* Written by another publisher: the wire value itself is in range only in its own zone. */
	for raw, ok := range map[string]bool{
		"0000-12-31T23:59:59Z":      false,
		"0001-01-01T00:00:00Z":      false,
		"0001-01-01T00:00:01Z":      true,
		"0001-01-01T00:00:00-01:00": true,
		"0001-01-01T00:30:00+01:00": false,
		"9999-12-31T23:59:59Z":      true,
		"9999-12-31T23:59:59-01:00": false,
		"10000-01-01T00:00:00Z":     false,
	} {
		m := wire(validEvent())
		m[FieldOccurredAt] = raw
		e, err := Parse(m)
		if ok != (err == nil) {
			t.Fatalf("%s: Parse = %v, want ok=%v", raw, err, ok)
		}
		if ok && e.Validate() != nil {
			t.Fatalf("%s: Parse took it but Validate refuses it: %v", raw, e.Validate())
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
