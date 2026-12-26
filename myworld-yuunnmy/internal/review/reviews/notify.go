package reviews

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

// NotifyOutbox is the outbox table the draft notifications are written to (migration 00020).
const NotifyOutbox notifyevent.OutboxTable = "yu_notify_outbox"

// The notifications a draft generation sends to the review's owner.
const (
	NotifyDraftDone   = "review.draft.done"
	NotifyDraftFailed = "review.draft.failed"
)

/*
Notifying turns the draft notifications on or off (YUUNNMY_NOTIFY_ENABLED) and returns r. Off, the
repository never writes to the outbox.
*/
func (r *Repository) Notifying(on bool) *Repository {
	r.notify = on
	return r
}

/* draftSubject is what a draft notification needs from the review row. */
type draftSubject struct {
	reviewID  string
	owner     string
	storeName string
	startedAt *time.Time
	postType  string
}

/* title is a draft notification's title in the words of the post: a vlog's names it so. */
func (s draftSubject) title(t string) string {
	if s.postType == blocks.PostVlog {
		return "vlog " + t
	}
	return t
}

/*
draftDoneEvent tells the owner that version of the review is ready and opens it. The body is the
store name (a vlog's topic) alone (storeBody), which the owner already sees on the review; nothing of the draft goes in.
*/
func draftDoneEvent(s draftSubject, version int) notifyevent.Event {
	return notifyevent.Event{UserID: s.owner, Service: notifyevent.ServiceYuunnmy, Type: NotifyDraftDone, Level: notifyevent.LevelInfo,
		Title: s.title("초안이 완성됐어요"), Body: storeBody(s.storeName),
		Path:      fmt.Sprintf("/reviews/%s/drafts/%d", url.PathEscape(s.reviewID), version),
		DedupeKey: fmt.Sprintf("%s:%s:%d", NotifyDraftDone, s.reviewID, version)}
}

/*
draftFailedEvent tells the owner a generation of the review failed and opens the review. The error
is not in it. The dedupe key names the attempt by the time it started (draft_started_at, set once
by StartDrafting), so one failure is one notification and the next attempt's failure is another.
*/
func draftFailedEvent(s draftSubject) notifyevent.Event {
	attempt := "0"
	if s.startedAt != nil {
		attempt = s.startedAt.Format("20060102T150405.000000")
	}
	return notifyevent.Event{UserID: s.owner, Service: notifyevent.ServiceYuunnmy, Type: NotifyDraftFailed, Level: notifyevent.LevelImportant,
		Title: s.title("초안을 만들지 못했어요"), Body: storeBody(s.storeName),
		Path:      "/reviews/" + url.PathEscape(s.reviewID),
		DedupeKey: fmt.Sprintf("%s:%s:%s", NotifyDraftFailed, s.reviewID, attempt)}
}

/*
storeBody is the store name as a notification body: the direction marks the contract refuses
(U+202A to U+202E, U+2066 to U+2069) and control characters are taken out, a line break or tab
becoming a space. What is left may be empty, and the notification then goes without a body.
*/
func storeBody(name string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case unicode.IsControl(r) || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069):
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, "")))
}

/*
enqueue writes e to the outbox inside a savepoint of tx, so it is sent only if tx commits and a
failed write undoes nothing else. The notification is a side effect of the draft result: when it
cannot be written, because the contract refuses it or the outbox table does, the failure is
logged without the title or the store name and tx goes on to commit the result.
*/
func enqueue(ctx context.Context, tx pgx.Tx, reviewID string, e notifyevent.Event) {
	err := pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
		_, err := notifyevent.Enqueue(ctx, sp, NotifyOutbox, e)
		if errors.Is(err, notifyevent.ErrInvalid) && e.Body != "" {
			e.Body = ""
			_, err = notifyevent.Enqueue(ctx, sp, NotifyOutbox, e)
		}
		return err
	})
	if err != nil {
		slog.WarnContext(ctx, "[Repository] 알림을 적지 못해 건너뜀. 초안 결과는 그대로 저장", "reviewId", reviewID, "type", e.Type, "kind", errorKind(err))
	}
}

/* errorKind names why a notification was not written without repeating any value of the event. */
func errorKind(err error) string {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, notifyevent.ErrInvalid):
		return "invalid"
	case errors.As(err, &pgErr):
		return "sqlstate " + pgErr.Code
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "context"
	}
	return fmt.Sprintf("%T", err)
}

/*
CheckNotifyOutbox reports whether the outbox table can take a notification: it is there and has
the columns Enqueue writes. Migration 00020 makes it so, so an error means the table was changed
by hand.
*/
func CheckNotifyOutbox(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `SELECT event_id, version, user_id, service, type, title, body, path, level, dedupe_key, occurred_at,
		creator, create_dt FROM `+pgx.Identifier{string(NotifyOutbox)}.Sanitize()+` LIMIT 0`)
	return err
}

/* subject reads what a draft notification needs from the review row, nil when the review is gone. */
func subject(ctx context.Context, tx pgx.Tx, reviewID string) (*draftSubject, string, error) {
	s := draftSubject{reviewID: reviewID}
	var drafting string
	err := tx.QueryRow(ctx, `SELECT owner_user_id, store_name, draft_started_at, drafting_yn, post_type FROM yu_review WHERE review_id = $1 FOR UPDATE`,
		reviewID).Scan(&s.owner, &s.storeName, &s.startedAt, &drafting, &s.postType)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	return &s, drafting, nil
}
