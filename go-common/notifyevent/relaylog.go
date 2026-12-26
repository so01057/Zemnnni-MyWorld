package notifyevent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"
)

// repeatEvery is how often a failure that goes on is logged again.
const repeatEvery = time.Minute

// Where a relay round failed. The step is part of what makes two failures "the same".
const (
	stepRead   = "read"
	stepSend   = "xadd"
	stepDelete = "delete"
)

// roundError is a failed relay round: the step it failed in and, for a failed send, the event
// that did not go out. It carries eventId, service and type only, never title or body.
type roundError struct {
	step    string
	eventID string
	service string
	kind    string
	err     error
}

func (e *roundError) Error() string { return e.err.Error() }
func (e *roundError) Unwrap() error { return e.err }

// failureLog keeps a failure that repeats every round from filling the log. The first failure
// is logged at once. While the same failure goes on it is logged once per repeatEvery, with the
// number of failures since the last line. A different failure is logged at once. The round that
// ends the failures logs how many rounds failed: see succeeded and emptyRound.
//
// It is used from the one goroutine that runs a Relay, so it has no lock.
type failureLog struct {
	table  string
	now    func() time.Time
	logger *slog.Logger

	key      string
	since    time.Time
	lastLine time.Time
	total    int
	unlogged int
	/* Whether any of the failures going on was past reading the table. */
	sendFailed bool
}

func newFailureLog(table OutboxTable) *failureLog {
	return &failureLog{table: string(table), now: time.Now}
}

func (f *failureLog) log() *slog.Logger {
	if f.logger != nil {
		return f.logger
	}
	return slog.Default()
}

// failed records one failed round.
func (f *failureLog) failed(err error) {
	now := f.now()
	key := failureKey(err)
	if stepOf(err) != stepRead {
		f.sendFailed = true
	}
	switch {
	case f.total == 0:
		f.since = now
		f.total = 1
		f.line(now, key, "[notifyevent.Relay] 발행 실패, 다음 주기에 다시 시도", err)
	case key != f.key:
		f.total++
		f.line(now, key, "[notifyevent.Relay] 발행 실패, 오류가 바뀜", err,
			"before", f.key, "failures", f.total, "for", now.Sub(f.since).Round(time.Second).String())
	default:
		f.total++
		f.unlogged++
		if now.Sub(f.lastLine) >= repeatEvery {
			f.line(now, key, "[notifyevent.Relay] 발행 실패가 이어짐", err,
				"failuresSinceLastLog", f.unlogged, "failures", f.total, "for", now.Sub(f.since).Round(time.Second).String())
		}
	}
}

// emptyRound records a round that ended without an error and sent nothing. It shows that the
// table can be read, so it ends failures that were all in reading. It does not show that
// sending works: the rows may be held by another replica.
func (f *failureLog) emptyRound() {
	if !f.sendFailed {
		f.succeeded()
	}
}

// succeeded ends the failures going on, after a round that sent at least one row without an error.
func (f *failureLog) succeeded() {
	if f.total == 0 {
		return
	}
	f.log().Info("[notifyevent.Relay] 발행이 다시 됨", "table", f.table,
		"failures", f.total, "for", f.now().Sub(f.since).Round(time.Second).String())
	f.key, f.total, f.unlogged, f.sendFailed = "", 0, 0, false
}

// line writes one line. It names the class of the error, never its text: a connection error
// spells out the host, the port and the user name.
func (f *failureLog) line(now time.Time, key, msg string, err error, more ...any) {
	args := []any{"table", f.table, "step", stepOf(err)}
	var re *roundError
	if errors.As(err, &re) && re.eventID != "" {
		args = append(args, "eventId", re.eventID, "service", re.service, "type", re.kind)
	}
	args = append(args, more...)
	class := errorClass(err)
	args = append(args, "error", class)
	if class == classOther {
		args = append(args, "errorType", causeType(err))
	}
	f.log().Warn(msg, args...)
	f.key, f.lastLine, f.unlogged = key, now, 0
}

func stepOf(err error) string {
	var re *roundError
	if errors.As(err, &re) {
		return re.step
	}
	return stepRead
}

// failureKey names the kind of a failure: the step and a coarse class of the error. The error
// text itself is not used, because the same outage gives a different text every round (a
// connection error carries the local port).
func failureKey(err error) string {
	return stepOf(err) + ":" + errorClass(err)
}

// classOther is an error errorClass has no class for. Its log line also has the Go type.
const classOther = "other"

/* A code in a Redis error reply. Anything else in its place is text we do not know. */
var redisCode = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

func errorClass(err error) string {
	var netErr net.Error
	var opErr *net.OpError
	var pgErr *pgconn.PgError
	var redisErr redis.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &netErr) && netErr.Timeout():
		return "timeout"
	case errors.As(err, &opErr):
		return "net." + opErr.Op
	case errors.As(err, &pgErr):
		return "pg." + pgErr.Code
	case errors.As(err, &redisErr):
		/* A Redis error reply starts with its code: READONLY, OOM, LOADING, NOAUTH. */
		word, _, _ := strings.Cut(redisErr.Error(), " ")
		if !redisCode.MatchString(word) {
			return "redis.other"
		}
		return "redis." + word
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "eof"
	default:
		return classOther
	}
}

// causeType is the Go type of the innermost error err wraps: the types around it are only the
// wrappers this package and the drivers add. Of several joined errors it follows the first.
func causeType(err error) string {
	for {
		var next error
		switch e := err.(type) {
		case interface{ Unwrap() error }:
			next = e.Unwrap()
		case interface{ Unwrap() []error }:
			if all := e.Unwrap(); len(all) > 0 {
				next = all[0]
			}
		}
		if next == nil {
			return fmt.Sprintf("%T", err)
		}
		err = next
	}
}
