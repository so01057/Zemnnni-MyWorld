// Package admin is the admin API of the blog review feature: start a collection, see the runs,
// browse the collected posts, tag how each post was written, and read the writing numbers.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

// Run statuses.
const (
	RunRunning = "RUNNING"
	RunDone    = "DONE"
	RunFailed  = "FAILED"
)

// collectorActor is the creator of rows the collector writes.
const collectorActor = "review-collector"

// Repository is the data layer: SQL in, plain rows out.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// errRunning is the unique index refusing a second RUNNING run.
var errRunning = errors.New("a run is already running")

type runRow struct {
	RunID      string
	StartedAt  time.Time
	FinishedAt *time.Time
	Status     string
	Limit      *int
	New        int
	Skipped    int
	Failed     int
	Error      *string
}

type postRow struct {
	LogNo       string
	Title       string
	PublishedAt *time.Time
	CategoryNo  *string
	Editor      string
	Blocks      []post.Block
	ImageCount  int
	Source      string
	EditRatio   *float64
	CollectedAt time.Time
}

// KnownLogNos lists every stored logNo, so the collector skips them.
func (r *Repository) KnownLogNos(ctx context.Context) (map[string]bool, error) {
	rows, err := r.pool.Query(ctx, `SELECT log_no FROM yu_review_post`)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(list))
	for _, l := range list {
		out[l] = true
	}
	return out, nil
}

// SavePost stores a new post. A logNo that is already there is left alone.
func (r *Repository) SavePost(ctx context.Context, p post.Post) error {
	blocks := p.Blocks
	if blocks == nil {
		blocks = []post.Block{}
	}
	body, err := json.Marshal(blocks)
	if err != nil {
		return err
	}
	now := time.Now()
	var category *string
	if p.CategoryNo != "" {
		category = &p.CategoryNo
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO yu_review_post (post_id, log_no, title, published_at, category_no, editor,
			blocks, image_count, source, collected_at, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $10, $11, $10)
		ON CONFLICT (log_no) DO NOTHING`,
		ids.NewULID(), p.LogNo, p.Title, kstWall(p.PublishedAt), category, p.Editor, body, post.ImageCount(p.Blocks),
		p.Source, now, collectorActor)
	return err
}

// StartRun records a RUNNING run, or returns errRunning when one is already running.
func (r *Repository) StartRun(ctx context.Context, id string, limit *int, actor string) (runRow, error) {
	now := time.Now()
	_, err := r.pool.Exec(ctx, `INSERT INTO yu_review_collect_run (run_id, started_at, status, limit_count,
			creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, 'RUNNING', $3, $4, $2, $4, $2)`, id, now, limit, actor)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return runRow{}, errRunning
	}
	if err != nil {
		return runRow{}, err
	}
	return runRow{RunID: id, StartedAt: now, Status: RunRunning, Limit: limit}, nil
}

// UpdateRunCounts saves a running run's counts so the runs list shows progress.
func (r *Repository) UpdateRunCounts(ctx context.Context, id string, n, skipped, failed int) error {
	_, err := r.pool.Exec(ctx, `UPDATE yu_review_collect_run SET new_count = $2, skipped_count = $3, failed_count = $4,
		modifier = $5, modify_dt = $6 WHERE run_id = $1`, id, n, skipped, failed, collectorActor, time.Now())
	return err
}

// FinishRun closes a run with its final status and counts.
func (r *Repository) FinishRun(ctx context.Context, id, status string, n, skipped, failed int, message *string) error {
	now := time.Now()
	_, err := r.pool.Exec(ctx, `UPDATE yu_review_collect_run SET status = $2, finished_at = $3, new_count = $4,
		skipped_count = $5, failed_count = $6, error_message = $7, modifier = $8, modify_dt = $3 WHERE run_id = $1`,
		id, status, now, n, skipped, failed, message, collectorActor)
	return err
}

// FailInterrupted closes runs a stopped process started before the given time and left RUNNING, so
// a new run can start.
func (r *Repository) FailInterrupted(ctx context.Context, before time.Time) (int64, error) {
	now := time.Now()
	tag, err := r.pool.Exec(ctx, `UPDATE yu_review_collect_run SET status = 'FAILED', finished_at = $1,
		error_message = '서버가 다시 시작되어 중단됨', modifier = $2, modify_dt = $1
		WHERE status = 'RUNNING' AND started_at < $3`, now, collectorActor, before.Local())
	return tag.RowsAffected(), err
}

// Runs lists the latest runs, newest first.
func (r *Repository) Runs(ctx context.Context, limit int) ([]runRow, error) {
	rows, err := r.pool.Query(ctx, `SELECT run_id, started_at, finished_at, status, limit_count, new_count,
		skipped_count, failed_count, error_message FROM yu_review_collect_run ORDER BY started_at DESC, run_id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (runRow, error) {
		var x runRow
		err := row.Scan(&x.RunID, &x.StartedAt, &x.FinishedAt, &x.Status, &x.Limit, &x.New, &x.Skipped, &x.Failed, &x.Error)
		return x, err
	})
}

const postColumns = `log_no, title, published_at, category_no, editor, blocks, image_count, source, edit_ratio::float8, collected_at`

func scanPost(row pgx.Row) (postRow, error) {
	var x postRow
	var blocks []byte
	if err := row.Scan(&x.LogNo, &x.Title, &x.PublishedAt, &x.CategoryNo, &x.Editor, &blocks, &x.ImageCount,
		&x.Source, &x.EditRatio, &x.CollectedAt); err != nil {
		return x, err
	}
	x.PublishedAt = post.InKST(x.PublishedAt)
	return x, json.Unmarshal(blocks, &x.Blocks)
}

/* kstWall turns a date into KST so the TIMESTAMP column keeps Korea's wall clock. */
func kstWall(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.In(post.KST)
	return &v
}

// Posts returns one page of posts, newest first, and the total.
func (r *Repository) Posts(ctx context.Context, page, size int) ([]postRow, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM yu_review_post`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `SELECT `+postColumns+` FROM yu_review_post
		ORDER BY published_at DESC NULLS LAST, post_id DESC LIMIT $1 OFFSET $2`, size, page*size)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (postRow, error) { return scanPost(row) })
	return list, total, err
}

// Post returns one post, or nil when the logNo is not stored.
func (r *Repository) Post(ctx context.Context, logNo string) (*postRow, error) {
	x, err := scanPost(r.pool.QueryRow(ctx, `SELECT `+postColumns+` FROM yu_review_post WHERE log_no = $1`, logNo))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &x, nil
}

// SetSource changes how a post was written. It reports false when the logNo is not stored.
func (r *Repository) SetSource(ctx context.Context, logNo, source, actor string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE yu_review_post SET source = $2, modifier = $3, modify_dt = $4 WHERE log_no = $1`,
		logNo, source, actor, time.Now())
	return tag.RowsAffected() == 1, err
}

// PostsFor returns the posts the stats read: published in [from, to) when given, of one source
// when given.
func (r *Repository) PostsFor(ctx context.Context, from, to *time.Time, source string) ([]postRow, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+postColumns+` FROM yu_review_post
		WHERE ($1::timestamp IS NULL OR published_at >= $1)
		  AND ($2::timestamp IS NULL OR published_at < $2)
		  AND ($3 = '' OR source = $3)
		ORDER BY published_at NULLS LAST, post_id`, kstWall(from), kstWall(to), source)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (postRow, error) { return scanPost(row) })
}
