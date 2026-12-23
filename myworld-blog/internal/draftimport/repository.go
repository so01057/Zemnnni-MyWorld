package draftimport

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
)

// Record is one PR's row in bl_draft_import: the draft comment it last saw and what came of it.
type Record struct {
	PRNumber      int
	CommentID     int64
	CommentCreate time.Time
	CommentUpdate time.Time
	CommentBody   string
	Status        string
	Reason        string
	PostID        string
}

// ExistingPost is a post that already has the draft's slug or PR number.
type ExistingPost struct {
	PostID   string
	Creator  string
	PRNumber int
}

// Repository is the data layer over bl_draft_import, bl_draft_import_cursor and a read of bl_post.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const cursorKey = "issue-comments"

// Since is where the next read of the comment list starts. ok is false before the first run.
func (r *Repository) Since(ctx context.Context) (time.Time, bool, error) {
	var t time.Time
	err := r.pool.QueryRow(ctx, `SELECT since_dt FROM bl_draft_import_cursor WHERE cursor_key = $1`, cursorKey).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	return t, err == nil, err
}

func (r *Repository) SaveSince(ctx context.Context, t time.Time) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO bl_draft_import_cursor (cursor_key, since_dt, creator, create_dt)
		VALUES ($1, $2, $3, now() AT TIME ZONE 'UTC')
		ON CONFLICT (cursor_key) DO UPDATE SET since_dt = EXCLUDED.since_dt, modifier = $3, modify_dt = now() AT TIME ZONE 'UTC'`,
		cursorKey, t.UTC(), Actor)
	return err
}

const recordColumns = `pr_number, comment_id, comment_create_dt, comment_update_dt, comment_body, status_code,
	COALESCE(reason, ''), COALESCE(post_id, '')`

func scanRecord(row pgx.Row) (Record, error) {
	var x Record
	return x, row.Scan(&x.PRNumber, &x.CommentID, &x.CommentCreate, &x.CommentUpdate, &x.CommentBody, &x.Status, &x.Reason, &x.PostID)
}

func (r *Repository) Find(ctx context.Context, pr int) (Record, bool, error) {
	x, err := scanRecord(r.pool.QueryRow(ctx, `SELECT `+recordColumns+` FROM bl_draft_import WHERE pr_number = $1`, pr))
	if errors.Is(err, pgx.ErrNoRows) {
		return x, false, nil
	}
	return x, err == nil, err
}

// Insert adds a WAITING row. A row that is already there for the PR stays as it is.
func (r *Repository) Insert(ctx context.Context, x Record) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO bl_draft_import (draft_import_id, pr_number, comment_id, comment_create_dt,
		comment_update_dt, comment_body, status_code, creator, create_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now() AT TIME ZONE 'UTC') ON CONFLICT (pr_number) DO NOTHING`,
		ids.NewULID(), x.PRNumber, x.CommentID, x.CommentCreate.UTC(), x.CommentUpdate.UTC(), x.CommentBody, StatusWaiting, Actor)
	return err
}

// InsertTooLarge adds an INVALID row with x.Reason and no body for a comment that was skipped
// for its size. A row that is already there for the PR stays as it is.
func (r *Repository) InsertTooLarge(ctx context.Context, x Record) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO bl_draft_import (draft_import_id, pr_number, comment_id, comment_create_dt,
		comment_update_dt, comment_body, status_code, reason, creator, create_dt)
		VALUES ($1, $2, $3, $4, $5, '', $6, $7, $8, now() AT TIME ZONE 'UTC') ON CONFLICT (pr_number) DO NOTHING`,
		ids.NewULID(), x.PRNumber, x.CommentID, x.CommentCreate.UTC(), x.CommentUpdate.UTC(), StatusInvalid, x.Reason, Actor)
	return err
}

// ReplaceDraft keeps a newer comment for a PR that is still WAITING or INVALID and puts it
// back to WAITING. A PR that already ended (SAVED, EXISTS, CLOSED) is never touched.
func (r *Repository) ReplaceDraft(ctx context.Context, x Record) error {
	_, err := r.pool.Exec(ctx, `UPDATE bl_draft_import SET comment_id = $2, comment_create_dt = $3, comment_update_dt = $4,
		comment_body = $5, status_code = $6, reason = NULL, modifier = $7, modify_dt = now() AT TIME ZONE 'UTC'
		WHERE pr_number = $1 AND status_code IN ($6, $8)`,
		x.PRNumber, x.CommentID, x.CommentCreate.UTC(), x.CommentUpdate.UTC(), x.CommentBody, StatusWaiting, Actor, StatusInvalid)
	return err
}

// Waiting lists the PRs whose merge the importer still has to check, oldest PR first.
func (r *Repository) Waiting(ctx context.Context) ([]Record, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+recordColumns+` FROM bl_draft_import WHERE status_code = $1 ORDER BY pr_number`, StatusWaiting)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Record, error) { return scanRecord(row) })
}

// Finish records what came of a WAITING row. Only a WAITING row changes, so a finished PR
// stays finished.
func (r *Repository) Finish(ctx context.Context, pr int, status, reason, postID string) error {
	_, err := r.pool.Exec(ctx, `UPDATE bl_draft_import SET status_code = $2, reason = NULLIF($3, ''), post_id = NULLIF($4, ''),
		modifier = $5, modify_dt = now() AT TIME ZONE 'UTC' WHERE pr_number = $1 AND status_code = $6`,
		pr, status, reason, postID, Actor, StatusWaiting)
	return err
}

// FindPost returns a post of any status that has slug or one of prNumbers.
func (r *Repository) FindPost(ctx context.Context, slug string, prNumbers []int) (ExistingPost, bool, error) {
	var x ExistingPost
	err := r.pool.QueryRow(ctx, `SELECT post_id, COALESCE(creator, ''), COALESCE(pr_number, 0) FROM bl_post
		WHERE slug = $1 OR pr_number = ANY($2) ORDER BY (slug = $1) DESC, create_dt LIMIT 1`, slug, prNumbers).
		Scan(&x.PostID, &x.Creator, &x.PRNumber)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, false, nil
	}
	return x, err == nil, err
}
