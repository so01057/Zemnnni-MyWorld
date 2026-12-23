// Package notifyevent is the notification contract every myworld service shares, and the
// outbox that publishes it.
//
// A service calls Enqueue inside the transaction that does its work, so the notification is
// stored if and only if that work commits. Relay later moves the stored rows to a Redis Stream,
// where the notification service reads them. The receiving side parses a message with Parse,
// which applies the same Validate the publishing side passed.
//
// Delivery is at least once. Relay deletes a row only after its XADD succeeded, so when Redis
// is down the rows stay and go out on a later round. If the process dies after an XADD and
// before the delete commits, that event is sent again. The receiver therefore keeps one
// notification per (userId, service, dedupeKey) and drops the repeats.
//
// Order is not guaranteed. With several relays, a transaction that commits late, or two events
// in the same millisecond, the stream order can differ from the order the rows were written
// in. The receiver must not depend on it and shows notifications by occurredAt.
//
// Relay does not validate what it reads. A row written straight into the outbox, without
// Enqueue, goes out as it is and the receiver's Parse refuses it. One bad row therefore never
// holds back the rows behind it.
//
// What may go in an event: title and body are kept unencrypted in Redis (its append-only file
// on disk) and in the notification database. Never put a token, password, verification code
// or API key in any field, nor a path whose address carries a secret. Put in only what the
// receiving user can already see on that service's screen, and no other person's email, phone
// number or user ID. Title and body are never logged: logs carry eventId, service and type only.
//
// The contract is written out for other languages in docs/reference/notification-events.md.
package notifyevent

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/oklog/ulid/v2"
)

// Stream contract. Every field is a string so Java (myworld-common) can publish the same message.
const (
	Stream = "myworld:events:notification"

	/* The contract version every message carries. Adding an optional field keeps it. Changing
	   what a field means, or removing one, raises it. A receiver drops versions it does not know. */
	Version = "1"

	FieldVersion    = "version"
	FieldEventID    = "eventId"
	FieldUserID     = "userId"
	FieldService    = "service"
	FieldType       = "type"
	FieldTitle      = "title"
	FieldBody       = "body"
	FieldPath       = "path"
	FieldLevel      = "level"
	FieldDedupeKey  = "dedupeKey"
	FieldOccurredAt = "occurredAt"
)

// Services that may publish. The screen picks the domain from this value, which is why Path
// holds a path only and never a full address.
const (
	ServicePlan      = "plan"
	ServiceInvest    = "invest"
	ServicePortfolio = "portfolio"
	ServiceBlog      = "blog"
	ServiceYuunnmy   = "yuunnmy"
	ServiceSystem    = "system"
)

// Levels. Important is for what the user should not miss; everything else is Info.
const (
	LevelInfo      = "info"
	LevelImportant = "important"
)

// Length limits, counted in characters. The outbox columns use the same numbers.
const (
	MaxUserID    = 50
	MaxType      = 60
	MaxTitle     = 200
	MaxBody      = 1000
	MaxPath      = 500
	MaxDedupeKey = 200
)

// ErrInvalid wraps every Validate and Parse failure, so a receiver can tell a message that
// will never become valid (drop it) from a failure worth retrying.
var ErrInvalid = errors.New("notifyevent: invalid event")

// ErrUnknownVersion is the ErrInvalid for a message whose version this code does not know.
// errors.Is matches both. The receiver drops such a message and logs eventId, service, type
// and version, so a publisher that moved ahead of the receiver shows up in the logs.
var ErrUnknownVersion = fmt.Errorf("%w: unknown version", ErrInvalid)

const (
	minYear = 1
	maxYear = 9999
)

var typePattern = regexp.MustCompile(`^[a-z0-9_.-]{1,60}$`)

// Event is one notification for one user.
type Event struct {
	/* Contract version. Enqueue fills it with Version when empty. */
	Version string
	/* ULID. Enqueue always makes a new one: leave it empty when publishing. */
	EventID string
	UserID  string
	Service string
	/* What happened, in the publishing service's own words: "calendar.invited". */
	Type  string
	Title string
	Body  string
	/* A path inside Service's own screen, or empty. Never a full address. */
	Path  string
	Level string
	/* The receiver keeps one notification per (UserID, Service, DedupeKey). */
	DedupeKey string
	/* Enqueue fills it with the current time when zero. */
	OccurredAt time.Time
}

// Validate applies the contract rules. Publisher and receiver both call it, so a message one
// side accepts is never refused by the other.
func (e Event) Validate() error {
	/* First, because the rules below are those of this version only. */
	if e.Version != Version {
		return fmt.Errorf("%w: %s: 이 코드는 %s만 안다", ErrUnknownVersion, FieldVersion, Version)
	}
	if _, err := ulid.ParseStrict(e.EventID); err != nil {
		return invalid(FieldEventID, "ULID가 아니다")
	}
	if err := line(FieldUserID, e.UserID, MaxUserID, true); err != nil {
		return err
	}
	switch e.Service {
	case ServicePlan, ServiceInvest, ServicePortfolio, ServiceBlog, ServiceYuunnmy, ServiceSystem:
	default:
		return invalid(FieldService, "plan, invest, portfolio, blog, yuunnmy, system 중 하나여야 한다")
	}
	if !typePattern.MatchString(e.Type) {
		return invalid(FieldType, "[a-z0-9_.-] 1~60자여야 한다")
	}
	if err := line(FieldTitle, e.Title, MaxTitle, true); err != nil {
		return err
	}
	if err := text(FieldBody, e.Body, MaxBody); err != nil {
		return err
	}
	if err := validatePath(e.Path); err != nil {
		return err
	}
	if e.Level != LevelInfo && e.Level != LevelImportant {
		return invalid(FieldLevel, "info 또는 important여야 한다")
	}
	if err := line(FieldDedupeKey, e.DedupeKey, MaxDedupeKey, true); err != nil {
		return err
	}
	if e.OccurredAt.IsZero() {
		return invalid(FieldOccurredAt, "비어 있다")
	}
	/* RFC3339 writes years 0000 to 9999 only. Outside that the value cannot go on the wire. */
	if y := e.OccurredAt.UTC().Year(); y < minYear || y > maxYear {
		return invalid(FieldOccurredAt, "1년부터 9999년 사이(UTC)여야 한다")
	}
	return nil
}

// Values returns the stream fields for XADD, in contract order.
func (e Event) Values() []any {
	return []any{
		FieldVersion, e.Version,
		FieldEventID, e.EventID,
		FieldUserID, e.UserID,
		FieldService, e.Service,
		FieldType, e.Type,
		FieldTitle, e.Title,
		FieldBody, e.Body,
		FieldPath, e.Path,
		FieldLevel, e.Level,
		FieldDedupeKey, e.DedupeKey,
		FieldOccurredAt, e.OccurredAt.UTC().Format(time.RFC3339),
	}
}

// Parse turns the fields of one stream message into an Event and validates it. A missing
// field reads as empty, so only the optional ones (body, path) may be left out.
//
// On an error the returned Event holds the fields as they were read, unchecked. Use it only to
// log eventId, service, type and version of the message being dropped.
func Parse(values map[string]any) (Event, error) {
	get := func(k string) string {
		s, _ := values[k].(string)
		return s
	}
	e := Event{
		Version: get(FieldVersion),
		EventID: get(FieldEventID), UserID: get(FieldUserID), Service: get(FieldService), Type: get(FieldType),
		Title: get(FieldTitle), Body: get(FieldBody), Path: get(FieldPath), Level: get(FieldLevel),
		DedupeKey: get(FieldDedupeKey),
	}
	if e.Version != Version {
		return e, e.Validate()
	}
	at, err := time.Parse(time.RFC3339, get(FieldOccurredAt))
	if err != nil {
		return e, invalid(FieldOccurredAt, "RFC3339 시각이 아니다")
	}
	e.OccurredAt = at.UTC()
	return e, e.Validate()
}

// validatePath keeps Path on the service's own domain. An open redirect needs a value the
// browser reads as another host: "//host", "/\host", or a control character the browser strips
// before reading. Requiring one leading slash and refusing those leaves only local paths.
func validatePath(p string) error {
	if p == "" {
		return nil
	}
	if err := line(FieldPath, p, MaxPath, false); err != nil {
		return err
	}
	if !strings.HasPrefix(p, "/") {
		return invalid(FieldPath, "빈 값이거나 /로 시작해야 한다")
	}
	if strings.HasPrefix(p, "//") {
		return invalid(FieldPath, "//로 시작할 수 없다")
	}
	if strings.Contains(p, `\`) {
		return invalid(FieldPath, "역슬래시를 쓸 수 없다")
	}
	return nil
}

// line checks a single-line value: no control characters at all.
func line(field, s string, limit int, required bool) error {
	if err := text(field, s, limit); err != nil {
		return err
	}
	if required && strings.TrimSpace(s) == "" {
		return invalid(field, "비어 있다")
	}
	if strings.ContainsFunc(s, unicode.IsControl) {
		return invalid(field, "제어 문자를 쓸 수 없다")
	}
	return nil
}

// text checks a value that may span lines. Postgres refuses NUL and broken UTF-8, so they are
// turned away here and not when the row is written. Direction overrides are refused because
// they make a title or a path read as something other than what it is.
func text(field, s string, limit int) error {
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return invalid(field, "UTF-8 문자열이 아니다")
	}
	if strings.ContainsFunc(s, isBidiControl) {
		return invalid(field, "방향 바꿈 문자를 쓸 수 없다")
	}
	if utf8.RuneCountInString(s) > limit {
		return invalid(field, fmt.Sprintf("%d자를 넘는다", limit))
	}
	return nil
}

// isBidiControl reports the embedding, override and isolate marks: U+202A to U+202E and
// U+2066 to U+2069.
func isBidiControl(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069)
}

func invalid(field, why string) error {
	return fmt.Errorf("%w: %s: %s", ErrInvalid, field, why)
}
