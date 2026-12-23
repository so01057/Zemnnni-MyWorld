package reviews

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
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
}

/*
draftDoneEvent tells the owner that version of the review is ready and opens it. The body is the
store name alone, which the owner already sees on the review; nothing of the draft goes in.
*/
func draftDoneEvent(s draftSubject, version int) notifyevent.Event {
	return notifyevent.Event{UserID: s.owner, Service: notifyevent.ServiceYuunnmy, Type: NotifyDraftDone, Level: notifyevent.LevelInfo,
		Title: "초안이 완성됐어요", Body: s.storeName,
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
		Title: "초안을 만들지 못했어요", Body: s.storeName,
		Path:      "/reviews/" + url.PathEscape(s.reviewID),
		DedupeKey: fmt.Sprintf("%s:%s:%s", NotifyDraftFailed, s.reviewID, attempt)}
}

/*
enqueue writes e to the outbox in tx, so it is sent only if tx commits. A store name the contract
refuses (a direction override character, say) is left out and the notification goes without a
body; an event still refused is logged and skipped, since the draft result matters more than its
notification. Any other error has aborted tx and is returned.
*/
func enqueue(ctx context.Context, tx pgx.Tx, e notifyevent.Event) error {
	_, err := notifyevent.Enqueue(ctx, tx, NotifyOutbox, e)
	if errors.Is(err, notifyevent.ErrInvalid) && e.Body != "" {
		e.Body = ""
		_, err = notifyevent.Enqueue(ctx, tx, NotifyOutbox, e)
	}
	if errors.Is(err, notifyevent.ErrInvalid) {
		slog.WarnContext(ctx, "[Repository] 알림 이벤트가 계약에 맞지 않아 보내지 않음", "type", e.Type, "dedupeKey", e.DedupeKey, "err", err)
		return nil
	}
	return err
}

/* subject reads what a draft notification needs from the review row, nil when the review is gone. */
func subject(ctx context.Context, tx pgx.Tx, reviewID string) (*draftSubject, string, error) {
	s := draftSubject{reviewID: reviewID}
	var drafting string
	err := tx.QueryRow(ctx, `SELECT owner_user_id, store_name, draft_started_at, drafting_yn FROM yu_review WHERE review_id = $1 FOR UPDATE`,
		reviewID).Scan(&s.owner, &s.storeName, &s.startedAt, &drafting)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	return &s, drafting, nil
}
