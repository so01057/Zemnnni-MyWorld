package notifyevent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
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

// Enqueue stores e in the outbox inside the caller's transaction, so it is published only when
// that transaction commits. An empty EventID and a zero OccurredAt are filled in. It returns
// the event as stored.
func Enqueue(ctx context.Context, tx pgx.Tx, table OutboxTable, e Event) (Event, error) {
	name, err := table.quoted()
	if err != nil {
		return Event{}, err
	}
	now := time.Now().UTC()
	if e.EventID == "" {
		e.EventID = ids.NewULID()
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = now
	}
	e.OccurredAt = e.OccurredAt.UTC().Truncate(time.Microsecond)
	if err := e.Validate(); err != nil {
		return Event{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO `+name+`
		(event_id, user_id, service, type, title, body, path, level, dedupe_key, occurred_at, creator, create_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $3, $11)`,
		e.EventID, e.UserID, e.Service, e.Type, e.Title, e.Body, e.Path, e.Level, e.DedupeKey, e.OccurredAt, now)
	if err != nil {
		return Event{}, fmt.Errorf("notifyevent: outbox 저장: %w", err)
	}
	return e, nil
}

// Relay moves outbox rows to the stream until ctx ends, oldest first, one round every `every`.
// Several replicas may run it on the same table: a row one of them holds is skipped by the
// others. See the package comment for what happens when Redis or the process fails.
func Relay(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, table OutboxTable, every time.Duration) {
	if _, err := table.quoted(); err != nil {
		slog.Error("[notifyevent.Relay] 시작하지 않음", "table", string(table), "error", err.Error())
		return
	}
	slog.Info("[notifyevent.Relay] 알림 이벤트 발행 시작", "table", string(table), "every", every.String())
	send := func(ctx context.Context, e Event) error {
		return rdb.XAdd(ctx, &redis.XAddArgs{Stream: Stream, MaxLen: streamMaxLen, Approx: true, Values: e.Values()}).Err()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
		for {
			sent, more, err := relayOnce(ctx, pool, table, send)
			if sent > 0 {
				slog.Info("[notifyevent.Relay] 알림 이벤트 발행", "table", string(table), "count", sent)
			}
			if err != nil && !errors.Is(err, context.Canceled) {
				slog.Warn("[notifyevent.Relay] 발행 실패, 다음 주기에 다시 시도", "table", string(table), "error", err.Error())
			}
			if err != nil || !more {
				break
			}
		}
	}
}

// relayOnce takes up to one batch of rows no other relay holds, sends them in order and
// deletes the ones that were sent. It stops at the first failed send: the rest stay for a
// later round. more reports that a full batch went out, so there may be rows left.
func relayOnce(ctx context.Context, pool *pgxpool.Pool, table OutboxTable, send func(context.Context, Event) error) (sent int, more bool, err error) {
	name, err := table.quoted()
	if err != nil {
		return 0, false, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, false, err
	}
	/* Rollback after a commit does nothing. On any early return it releases the row locks. */
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	events, err := claim(ctx, tx, name)
	if err != nil {
		return 0, false, err
	}
	var done []string
	var sendErr error
	for _, e := range events {
		if sendErr = send(ctx, e); sendErr != nil {
			slog.Warn("[notifyevent.Relay] XADD 실패", "eventId", e.EventID, "service", e.Service, "type", e.Type, "error", sendErr.Error())
			break
		}
		done = append(done, e.EventID)
	}
	if len(done) > 0 {
		/* The events are already in the stream, so the delete must not be cut short by a
		   shutdown: finishing it here saves the receiver a round of duplicates. */
		finish := context.WithoutCancel(ctx)
		if _, err := tx.Exec(finish, `DELETE FROM `+name+` WHERE event_id = ANY($1)`, done); err != nil {
			return 0, false, fmt.Errorf("notifyevent: 보낸 줄 삭제: %w", err)
		}
		if err := tx.Commit(finish); err != nil {
			return 0, false, fmt.Errorf("notifyevent: 보낸 줄 삭제 커밋: %w", err)
		}
	}
	return len(done), sendErr == nil && len(events) == batch, sendErr
}

// claim locks and returns the oldest rows that no other transaction holds. The locks last
// until tx ends. event_id is a ULID, so its order is the order the events were stored in.
func claim(ctx context.Context, tx pgx.Tx, quotedTable string) ([]Event, error) {
	rows, err := tx.Query(ctx, `SELECT event_id, user_id, service, type, title, body, path, level, dedupe_key, occurred_at
		FROM `+quotedTable+` ORDER BY event_id LIMIT $1 FOR UPDATE SKIP LOCKED`, batch)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) {
		var e Event
		err := row.Scan(&e.EventID, &e.UserID, &e.Service, &e.Type, &e.Title, &e.Body, &e.Path, &e.Level, &e.DedupeKey, &e.OccurredAt)
		return e, err
	})
}
