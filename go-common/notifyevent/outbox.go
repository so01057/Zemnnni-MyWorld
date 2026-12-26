package notifyevent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
)

const (
	batch = 50
	/* The stream is capped so a receiver that stays down cannot fill Redis, which also holds
	   the sign-out records. Roughly: the oldest unread events are dropped past this many. */
	streamMaxLen = 10000
)

// How long a round waits for a database that is connected but does not answer. There is one
// limit per step and none for the whole round: cutting a round between the send and the delete
// would send the same events again. The send has the Redis client's own limits.
const (
	/* Beginning the transaction and claiming the rows. */
	readLimit = 5 * time.Second
	/* Deleting the sent rows and committing, together. Longer than the read, because giving up
	   here means the receiver gets the events twice. */
	deleteLimit = 10 * time.Second
	/* Giving the transaction back when the round ends early. */
	rollbackLimit = 5 * time.Second
)

// stepLimits holds the limits of one Relay, so that a test can use short ones.
type stepLimits struct{ read, del, rollback time.Duration }

var defaultLimits = stepLimits{read: readLimit, del: deleteLimit, rollback: rollbackLimit}

// OutboxTable is a service's outbox table name, <prefix>_notify_outbox. The type is a string
// whose values can only be written as constants in code:
//
//	const outbox = "pl_notify_outbox"
//	notifyevent.Enqueue(ctx, tx, outbox, e)
//
// A name read from a request or from configuration has type string and does not compile
// without a visible conversion, and the name is checked and quoted again before use.
type OutboxTable string

var outboxTablePattern = regexp.MustCompile(`^[a-z][a-z0-9]{0,19}_notify_outbox$`)

func (t OutboxTable) quoted() (string, error) {
	if !outboxTablePattern.MatchString(string(t)) {
		return "", fmt.Errorf("notifyevent: outbox 테이블 이름이 올바르지 않다: %q", string(t))
	}
	return pgx.Identifier{string(t)}.Sanitize(), nil
}

// ErrDuplicateEvent reports that the outbox already holds a row with the same eventId.
// PostgreSQL does not let a transaction go on after an error, so by the time the caller sees
// this its transaction can only be rolled back.
var ErrDuplicateEvent = errors.New("notifyevent: duplicate eventId")

const uniqueViolation = "23505"

// Enqueue stores e in the outbox inside the caller's transaction, so it is published only when
// that transaction commits. It returns the event as stored.
//
// Enqueue makes the eventId, a new one on every call, and fills an empty Version and a zero
// OccurredAt. An event that already carries an EventID is refused: a repeated eventId would
// break the primary key, and PostgreSQL then aborts the caller's whole transaction. To keep
// the same thing from being notified twice, use DedupeKey, not the eventId.
//
// A refused event (ErrInvalid) never reaches the database, so the caller's transaction is
// still usable. After any other error, ErrDuplicateEvent included, the transaction is aborted
// and must be rolled back.
func Enqueue(ctx context.Context, tx pgx.Tx, table OutboxTable, e Event) (Event, error) {
	name, err := table.quoted()
	if err != nil {
		return Event{}, err
	}
	if e.EventID != "" {
		return Event{}, invalid(FieldEventID, "Enqueue가 만든다. 비워서 넘긴다")
	}
	now := time.Now().UTC()
	e.EventID = ids.NewULID()
	if e.Version == "" {
		e.Version = Version
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = now
	}
	e.OccurredAt = e.OccurredAt.UTC().Truncate(time.Microsecond)
	if err := e.Validate(); err != nil {
		return Event{}, err
	}
	if err := insert(ctx, tx, name, e, now); err != nil {
		return Event{}, err
	}
	return e, nil
}

func insert(ctx context.Context, tx pgx.Tx, quotedTable string, e Event, now time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO `+quotedTable+`
		(event_id, version, user_id, service, type, title, body, path, level, dedupe_key, occurred_at, creator, create_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $4, $12)`,
		e.EventID, e.Version, e.UserID, e.Service, e.Type, e.Title, e.Body, e.Path, e.Level, e.DedupeKey, e.OccurredAt, now)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return fmt.Errorf("%w: %s", ErrDuplicateEvent, e.EventID)
	}
	if err != nil {
		return fmt.Errorf("notifyevent: outbox 저장: %w", err)
	}
	return nil
}

// Relay moves outbox rows to the stream until ctx ends, roughly oldest first, one round every `every`.
// Several replicas may run it on the same table: a row one of them holds is skipped by the
// others. See the package comment for what happens when Redis or the process fails.
//
// A round that fails is tried again on the next tick, but not logged every time: while the
// same failure goes on there is one WARN a minute, and one INFO when it works again. After a
// failed send or delete that takes a row going out.
//
// A database that is connected but does not answer is such a failure too: reading and deleting
// each have a time limit, after which the round fails and the next tick tries a new connection.
func Relay(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, table OutboxTable, every time.Duration) {
	if _, err := table.quoted(); err != nil {
		slog.Error("[notifyevent.Relay] 시작하지 않음, outbox 테이블 이름이 올바르지 않음", "table", string(table))
		return
	}
	slog.Info("[notifyevent.Relay] 알림 이벤트 발행 시작", "table", string(table), "every", every.String())
	send := func(ctx context.Context, e Event) error {
		return rdb.XAdd(ctx, &redis.XAddArgs{Stream: Stream, MaxLen: streamMaxLen, Approx: true, Values: e.Values()}).Err()
	}
	round := func(ctx context.Context) (int, bool, error) { return relayOnce(ctx, pool, table, send, defaultLimits) }
	relayLoop(ctx, table, every, round, newFailureLog(table))
}

// relayLoop runs one round every `every` until ctx ends, and goes on at once while a round
// sent a full batch. A failed round is left for the next tick. failures decides which of the
// failures are logged, and whether a round that worked ends them.
func relayLoop(ctx context.Context, table OutboxTable, every time.Duration, round func(context.Context) (sent int, more bool, err error), failures *failureLog) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
		for {
			sent, more, err := round(ctx)
			if sent > 0 {
				slog.Info("[notifyevent.Relay] 알림 이벤트 발행", "table", string(table), "count", sent)
			}
			switch {
			case errors.Is(err, context.Canceled):
			case err != nil:
				failures.failed(err)
			case sent > 0:
				failures.succeeded()
			default:
				failures.emptyRound()
			}
			if err != nil || !more {
				break
			}
		}
	}
}

// relayOnce takes up to one batch of rows no other relay holds, sends them in order and
// deletes the ones that were sent. It stops at the first failed send: the rest stay for a
// later round. It does not log a failure: the caller does, through failureLog. more reports
// that a full batch went out, so there may be rows left.
//
// Each database step ends within its own limit. A connection cut off by one is closed by pgx,
// never put back into the pool.
func relayOnce(ctx context.Context, pool *pgxpool.Pool, table OutboxTable, send func(context.Context, Event) error, limits stepLimits) (sent int, more bool, err error) {
	name, err := table.quoted()
	if err != nil {
		return 0, false, err
	}
	reading, endReading := context.WithTimeout(ctx, limits.read)
	defer endReading()
	tx, err := pool.Begin(reading)
	if err != nil {
		return 0, false, err
	}
	/* Rollback after a commit does nothing. On any early return it releases the row locks. */
	defer func() {
		ending, end := context.WithTimeout(context.WithoutCancel(ctx), limits.rollback)
		defer end()
		_ = tx.Rollback(ending)
	}()

	events, err := claim(reading, tx, name)
	if err != nil {
		return 0, false, err
	}
	var done []string
	var sendErr error
	for _, e := range events {
		if err := send(ctx, e); err != nil {
			sendErr = &roundError{step: stepSend, eventID: e.EventID, service: e.Service, kind: e.Type, err: err}
			break
		}
		done = append(done, e.EventID)
	}
	if len(done) > 0 {
		/* The events are already in the stream, so the delete must not be cut short by a
		   shutdown: finishing it here saves the receiver a round of duplicates. A database
		   that does not answer still ends it, and then those events go out again. */
		finish, end := context.WithTimeout(context.WithoutCancel(ctx), limits.del)
		defer end()
		if _, err := tx.Exec(finish, `DELETE FROM `+name+` WHERE event_id = ANY($1)`, done); err != nil {
			return 0, false, &roundError{step: stepDelete, err: fmt.Errorf("notifyevent: 보낸 줄 삭제: %w", err)}
		}
		if err := tx.Commit(finish); err != nil {
			return 0, false, &roundError{step: stepDelete, err: fmt.Errorf("notifyevent: 보낸 줄 삭제 커밋: %w", err)}
		}
	}
	return len(done), sendErr == nil && len(events) == batch, sendErr
}

// claim locks and returns the oldest rows that no other transaction holds. The locks last
// until tx ends. event_id is a ULID, so its order is roughly the order the events were made
// in: oldest first, but not an order the receiver can rely on (see the package comment).
// Rows are not validated here, so a bad row goes out and never blocks the ones behind it.
func claim(ctx context.Context, tx pgx.Tx, quotedTable string) ([]Event, error) {
	rows, err := tx.Query(ctx, `SELECT event_id, version, user_id, service, type, title, body, path, level, dedupe_key, occurred_at
		FROM `+quotedTable+` ORDER BY event_id LIMIT $1 FOR UPDATE SKIP LOCKED`, batch)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) {
		var e Event
		err := row.Scan(&e.EventID, &e.Version, &e.UserID, &e.Service, &e.Type, &e.Title, &e.Body, &e.Path, &e.Level, &e.DedupeKey, &e.OccurredAt)
		return e, err
	})
}
