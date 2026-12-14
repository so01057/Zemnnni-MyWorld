// Package comment holds post comments: anyone can write one, anonymous writers protect it
// with a password, and replies go one level deep.
package comment

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Status codes match bl_comment_status.
const (
	StatusShown  = "SHOWN"
	StatusHeld   = "HELD"
	StatusHidden = "HIDDEN"
)

// Repository is the data layer: SQL in, plain rows out.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

type row struct {
	CommentID    string
	PostID       string
	ParentID     *string
	AuthorUserID *string
	AuthorName   string
	PasswordHash *string
	Body         string
	StatusCode   string
	Deleted      bool
	CreateDt     time.Time
	ModifyDt     *time.Time
	ReplyCount   int
}

const rowColumns = `c.comment_id, c.post_id, c.parent_id, c.author_user_id, c.author_name, c.password_hash,
	c.body, c.status_code, c.deleted_yn = 'Y', c.create_dt, c.modify_dt,
	(SELECT count(*) FROM bl_comment r WHERE r.parent_id = c.comment_id)`

func scan(r pgx.Row) (row, error) {
	var x row
	err := r.Scan(&x.CommentID, &x.PostID, &x.ParentID, &x.AuthorUserID, &x.AuthorName, &x.PasswordHash,
		&x.Body, &x.StatusCode, &x.Deleted, &x.CreateDt, &x.ModifyDt, &x.ReplyCount)
	return x, err
}

// PostID finds a published post by slug. ok is false when there is none.
func (r *Repository) PostID(ctx context.Context, slug string) (string, bool, error) {
	var id string
	err := r.pool.QueryRow(ctx, `SELECT post_id FROM bl_post WHERE slug = $1 AND status_code = 'PUBLISHED'`, slug).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

// ListByPost returns every comment of a post, oldest first. The service decides what to show.
func (r *Repository) ListByPost(ctx context.Context, postID string) ([]row, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+rowColumns+` FROM bl_comment c WHERE c.post_id = $1 ORDER BY c.create_dt, c.comment_id`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		x, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Get returns one comment. ok is false when it does not exist.
func (r *Repository) Get(ctx context.Context, id string) (row, bool, error) {
	x, err := scan(r.pool.QueryRow(ctx, `SELECT `+rowColumns+` FROM bl_comment c WHERE c.comment_id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return row{}, false, nil
	}
	return x, err == nil, err
}

type newComment struct {
	ID           string
	PostID       string
	ParentID     *string
	AuthorUserID *string
	AuthorName   string
	PasswordHash *string
	IPHash       string
	Body         string
	Status       string
	Creator      string
}

func (r *Repository) Insert(ctx context.Context, c newComment) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO bl_comment
		(comment_id, post_id, parent_id, author_user_id, author_name, password_hash, ip_hash, body, status_code, creator, create_dt)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $10, now() AT TIME ZONE 'UTC')`,
		c.ID, c.PostID, c.ParentID, c.AuthorUserID, c.AuthorName, c.PasswordHash, c.IPHash, c.Body, c.Status, c.Creator)
	return err
}

// CountWithin counts comments written from one IP hash in the last d. Rate limits read it.
// Time math stays in SQL: create_dt is the database clock in UTC, never this process clock.
func (r *Repository) CountWithin(ctx context.Context, ipHash string, d time.Duration) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM bl_comment
		WHERE ip_hash = $1 AND create_dt >= (now() AT TIME ZONE 'UTC') - make_interval(secs => $2)`, ipHash, d.Seconds()).Scan(&n)
	return n, err
}

func (r *Repository) UpdateBody(ctx context.Context, id, body, modifier string) error {
	_, err := r.pool.Exec(ctx, `UPDATE bl_comment SET body = $2, modifier = $3, modify_dt = now() WHERE comment_id = $1`, id, body, modifier)
	return err
}

func (r *Repository) SetStatus(ctx context.Context, id, status, modifier string) error {
	_, err := r.pool.Exec(ctx, `UPDATE bl_comment SET status_code = $2, modifier = $3, modify_dt = now() WHERE comment_id = $1`, id, status, modifier)
	return err
}

// Remove deletes a comment the way the design asks: a comment with replies stays as a
// "deleted" placeholder with its body cleared; one without replies is removed, and a
// placeholder parent left with no replies goes with it. All in one transaction.
func (r *Repository) Remove(ctx context.Context, id, modifier string) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return removeTx(ctx, tx, id, modifier)
	})
}

func removeTx(ctx context.Context, tx pgx.Tx, id, modifier string) error {
	var parent *string
	var replies int
	err := tx.QueryRow(ctx, `SELECT parent_id, (SELECT count(*) FROM bl_comment r WHERE r.parent_id = c.comment_id)
		FROM bl_comment c WHERE comment_id = $1 FOR UPDATE`, id).Scan(&parent, &replies)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if replies > 0 {
		_, err = tx.Exec(ctx, `UPDATE bl_comment SET deleted_yn = 'Y', body = '', modifier = $2, modify_dt = now() WHERE comment_id = $1`, id, modifier)
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM bl_comment WHERE comment_id = $1`, id); err != nil {
		return err
	}
	if parent != nil {
		_, err = tx.Exec(ctx, `DELETE FROM bl_comment p WHERE p.comment_id = $1 AND p.deleted_yn = 'Y'
			AND NOT EXISTS (SELECT 1 FROM bl_comment r WHERE r.parent_id = p.comment_id)`, *parent)
	}
	return err
}

// RemoveByUser removes every comment a withdrawn user wrote, replies first.
func (r *Repository) RemoveByUser(ctx context.Context, userID string) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT comment_id FROM bl_comment WHERE author_user_id = $1 ORDER BY parent_id IS NULL, create_dt`, userID)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := removeTx(ctx, tx, id, "system-withdrawal"); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	return n, err
}

// ClearOldIPHashes forgets IP hashes older than the given number of days.
func (r *Repository) ClearOldIPHashes(ctx context.Context, days int) (int64, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE bl_comment SET ip_hash = NULL
		WHERE ip_hash IS NOT NULL AND create_dt < (now() AT TIME ZONE 'UTC') - make_interval(days => $1)`, days)
	return tag.RowsAffected(), err
}
