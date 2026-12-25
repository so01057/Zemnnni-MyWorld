// Package cleanup removes a withdrawn user's yuunnmy data when auth publishes the withdrawal
// (go-common withdrawal, consumer group "yuunnmy"). It gives the same result when run twice.
//
// What goes: the user's membership and access request, every review they own with its photos,
// drafts and save results, the bucket folder of each of those reviews, and the notifications still
// waiting for them in the outbox. What stays is everything not tied to one user: collected posts,
// style guides, concepts, sponsor templates, desktop releases, grades, policies and the Claude
// call log, which has no user in it.
package cleanup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

// reviewTimeout is how long one review may take: its bucket folder and its rows.
const reviewTimeout = time.Minute

/*
userIDPattern is the shape of a MyWorld user id: a ULID, 26 lower-case letters and digits, the
pattern of myworld-common UlidUtils.isValidUlid. auth makes and stores ids in lower case and the
deletes below match the case exactly, so an id in upper or mixed case names nobody here. The value
is not trimmed either: the stream is trusted for who withdrew, not for the shape.
*/
var userIDPattern = regexp.MustCompile(`^[0-9a-z]{26}$`)

// Service removes one user's data from the database and the bucket.
type Service struct {
	pool  *pgxpool.Pool
	files objectstore.Store
}

func NewService(pool *pgxpool.Pool, files objectstore.Store) *Service {
	return &Service{pool: pool, files: files}
}

// Removed counts what one RemoveUser call took away. A second call for the same user counts zeros.
type Removed struct {
	Members, Requests, Reviews, Photos, Drafts, SaveResults, Notifications int64
}

/* reviewTables are the tables keyed by review_id, children first: no foreign key deletes for us. */
var reviewTables = []struct {
	table string
	count func(*Removed) *int64
}{
	{"yu_review_save_result", func(r *Removed) *int64 { return &r.SaveResults }},
	{"yu_review_draft", func(r *Removed) *int64 { return &r.Drafts }},
	{"yu_review_photo", func(r *Removed) *int64 { return &r.Photos }},
	{"yu_review", func(r *Removed) *int64 { return &r.Reviews }},
}

/*
RemoveUser is the withdrawal.Handler of the "yuunnmy" consumer group. In order:

 1. The membership and the access request go, so the user can start nothing new.
 2. The reviews go one at a time, each in its own transaction (removeReview). A review whose draft
    is being made goes too; the generation finds no row when it ends and clears up after itself
    (reviews.Service.generate).
 3. The notifications waiting in the outbox go last: with no review left none can be added.

Any failure returns an error, so the message is not acknowledged and the next round goes on from
what is left. The log has the user id and the counts, never a store name or a text.

A userID that is not a user id (userIDPattern) names nobody: nothing is removed and nil is returned,
so the message is acknowledged and not read again. Its log has the length only, never the value.
*/
func (s *Service) RemoveUser(ctx context.Context, userID string) error {
	if !userIDPattern.MatchString(userID) {
		slog.WarnContext(ctx, "[Service] userId 모양이 아닌 탈퇴 이벤트를 지우지 않고 넘김", "length", len(userID))
		return nil
	}
	var n Removed
	err := s.remove(ctx, userID, &n)
	attrs := []any{"userId", userID, "members", n.Members, "requests", n.Requests, "reviews", n.Reviews, "photos", n.Photos,
		"drafts", n.Drafts, "saveResults", n.SaveResults, "notifications", n.Notifications}
	if err != nil {
		slog.WarnContext(ctx, "[Service] 탈퇴 회원 데이터를 다 지우지 못함, 다음 주기에 이어서 지움", append(attrs, "err", err)...)
		return err
	}
	slog.InfoContext(ctx, "[Service] 탈퇴 회원 데이터 삭제", attrs...)
	return nil
}

func (s *Service) remove(ctx context.Context, userID string, n *Removed) error {
	for _, d := range []struct {
		sql   string
		count *int64
	}{
		{`DELETE FROM yu_access_request WHERE user_id = $1`, &n.Requests},
		{`DELETE FROM yu_service_member WHERE user_id = $1`, &n.Members},
	} {
		tag, err := s.pool.Exec(ctx, d.sql, userID)
		if err != nil {
			return err
		}
		*d.count = tag.RowsAffected()
	}
	for {
		more, err := s.removeReview(ctx, userID, n)
		if err != nil {
			return err
		}
		if !more {
			break
		}
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM `+pgx.Identifier{string(reviews.NotifyOutbox)}.Sanitize()+` WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}
	n.Notifications = tag.RowsAffected()
	return nil
}

/*
removeReview removes one review of the user and reports whether there was one. The row is locked
first, so no photo is added and no draft saved meanwhile: they wait, then find no review. With the
row held the bucket folder is cleared, and only then the rows go. A bucket failure rolls back: the
rows, and with them the folder's name, are still there for the next round, and the files already
removed stay removed.
*/
func (s *Service) removeReview(ctx context.Context, userID string, n *Removed) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var id string
	err = tx.QueryRow(ctx, `SELECT review_id FROM yu_review WHERE owner_user_id = $1 ORDER BY review_id LIMIT 1 FOR UPDATE`,
		userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := s.files.DeletePrefix(ctx, reviews.Prefix(id)); err != nil {
		return false, fmt.Errorf("bucket folder of review %s: %w", id, err)
	}
	var got Removed
	for _, t := range reviewTables {
		tag, err := tx.Exec(ctx, `DELETE FROM `+t.table+` WHERE review_id = $1`, id)
		if err != nil {
			return false, err
		}
		*t.count(&got) = tag.RowsAffected()
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	n.Reviews += got.Reviews
	n.Photos += got.Photos
	n.Drafts += got.Drafts
	n.SaveResults += got.SaveResults
	return true, nil
}
