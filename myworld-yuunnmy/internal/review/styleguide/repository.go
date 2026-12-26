package styleguide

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

// generatorActor is the modifier of rows the background generation writes.
const generatorActor = "review-styleguide"

// errRunning is the unique index refusing a second RUNNING generation.
var errRunning = errors.New("a style guide run is already running")

// Repository is the data layer: SQL in, plain rows out. Times are Korea's wall clock.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func now() time.Time { return time.Now().In(post.KST) }

func kst(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.In(post.KST)
	return &v
}

// Posts picks the posts of a generation: in the date range and sources, ORIGINAL first, then
// the newest, at most MaxPosts.
func (r *Repository) Posts(ctx context.Context, f Filter) ([]post.Post, error) {
	rows, err := r.pool.Query(ctx, `SELECT log_no, title, published_at, editor, blocks, source FROM yu_review_post
		WHERE ($1::timestamp IS NULL OR published_at >= $1)
		  AND ($2::timestamp IS NULL OR published_at < $2)
		  AND source = ANY($3)
		ORDER BY (source = 'ORIGINAL') DESC, published_at DESC NULLS LAST, post_id DESC
		LIMIT $4`, kst(f.fromAt), kst(f.toAt), f.Sources, f.MaxPosts)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (post.Post, error) {
		var p post.Post
		var blocks []byte
		if err := row.Scan(&p.LogNo, &p.Title, &p.PublishedAt, &p.Editor, &blocks, &p.Source); err != nil {
			return p, err
		}
		p.PublishedAt = post.InKST(p.PublishedAt)
		return p, json.Unmarshal(blocks, &p.Blocks)
	})
}

// StartRun records a RUNNING generation, or returns errRunning when one is already running.
func (r *Repository) StartRun(ctx context.Context, id string, f Filter, actor string) (Run, error) {
	at := now()
	filter, err := json.Marshal(f)
	if err != nil {
		return Run{}, err
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO yu_review_style_guide_run (run_id, started_at, status, post_filter,
			creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, 'RUNNING', $3, $4, $2, $4, $2)`, id, at, filter, actor)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return Run{}, errRunning
	}
	if err != nil {
		return Run{}, err
	}
	return Run{RunID: id, Status: RunRunning, StartedAt: at, Filter: f}, nil
}

// UpdateRun saves a running generation's progress.
func (r *Repository) UpdateRun(ctx context.Context, id string, posts, batches, done int) error {
	_, err := r.pool.Exec(ctx, `UPDATE yu_review_style_guide_run SET post_count = $2, batch_count = $3, done_batches = $4,
		modifier = $5, modify_dt = $6 WHERE run_id = $1`, id, posts, batches, done, generatorActor, now())
	return err
}

// FinishRun closes a generation.
func (r *Repository) FinishRun(ctx context.Context, id, status string, version *int, message *string) error {
	at := now()
	_, err := r.pool.Exec(ctx, `UPDATE yu_review_style_guide_run SET status = $2, finished_at = $3, guide_version = $4,
		error_message = $5, modifier = $6, modify_dt = $3 WHERE run_id = $1`, id, status, at, version, message, generatorActor)
	return err
}

// FailInterrupted closes generations a stopped process started before the given time and left RUNNING.
func (r *Repository) FailInterrupted(ctx context.Context, before time.Time) (int64, error) {
	at := now()
	tag, err := r.pool.Exec(ctx, `UPDATE yu_review_style_guide_run SET status = 'FAILED', finished_at = $1,
		error_message = '서버가 다시 시작되어 중단됨', modifier = $2, modify_dt = $1
		WHERE status = 'RUNNING' AND started_at < $3`, at, generatorActor, before.In(post.KST))
	return tag.RowsAffected(), err
}

// Runs lists the latest generations, newest first.
func (r *Repository) Runs(ctx context.Context, limit int) ([]Run, error) {
	rows, err := r.pool.Query(ctx, `SELECT run_id, status, started_at, finished_at, post_filter, post_count, batch_count,
		done_batches, guide_version, error_message FROM yu_review_style_guide_run
		ORDER BY started_at DESC, run_id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Run, error) {
		var x Run
		var filter []byte
		if err := row.Scan(&x.RunID, &x.Status, &x.StartedAt, &x.FinishedAt, &filter, &x.PostCount, &x.BatchCount,
			&x.DoneBatches, &x.GuideVersion, &x.Error); err != nil {
			return x, err
		}
		x.StartedAt = *post.InKST(&x.StartedAt)
		x.FinishedAt = post.InKST(x.FinishedAt)
		return x, json.Unmarshal(filter, &x.Filter)
	})
}

// SaveGuide stores a new DRAFT as the next version and returns the version.
func (r *Repository) SaveGuide(ctx context.Context, g Guide, actor string) (int, error) {
	filter, err := json.Marshal(g.Filter)
	if err != nil {
		return 0, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	/* The table lock keeps max(version)+1 unique when two saves meet. */
	if _, err := tx.Exec(ctx, `LOCK TABLE yu_review_style_guide IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return 0, err
	}
	var version int
	if err := tx.QueryRow(ctx, `SELECT coalesce(max(version), 0) + 1 FROM yu_review_style_guide`).Scan(&version); err != nil {
		return 0, err
	}
	at := now()
	if _, err := tx.Exec(ctx, `INSERT INTO yu_review_style_guide (guide_id, version, status, content, batch_summaries,
			stats, based_on_post_count, post_filter, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $9, $10)`,
		ids.NewULID(), version, g.Status, g.Content, []byte(g.BatchSummaries), []byte(g.Stats), g.BasedOnPostCount, filter,
		actor, at); err != nil {
		return 0, err
	}
	return version, tx.Commit(ctx)
}

const listColumns = `version, status, based_on_post_count, post_filter, approved_at, create_dt, modify_dt`

func scanGuide(row pgx.Row, full bool) (Guide, error) {
	var g Guide
	var filter []byte
	dest := []any{&g.Version, &g.Status, &g.BasedOnPostCount, &filter, &g.ApprovedAt, &g.CreatedAt, &g.ModifiedAt}
	var summaries, stats []byte
	if full {
		dest = append(dest, &g.Content, &summaries, &stats)
	}
	if err := row.Scan(dest...); err != nil {
		return g, err
	}
	g.ApprovedAt = post.InKST(g.ApprovedAt)
	g.CreatedAt = *post.InKST(&g.CreatedAt)
	g.ModifiedAt = *post.InKST(&g.ModifiedAt)
	if full {
		g.BatchSummaries, g.Stats = summaries, stats
	}
	return g, json.Unmarshal(filter, &g.Filter)
}

// Guides lists every version without content, newest first.
func (r *Repository) Guides(ctx context.Context) ([]Guide, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+listColumns+` FROM yu_review_style_guide ORDER BY version DESC`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Guide, error) { return scanGuide(row, false) })
}

// Guide returns one version, or nil when there is none.
func (r *Repository) Guide(ctx context.Context, version int) (*Guide, error) {
	return r.guide(ctx, r.pool, version)
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (r *Repository) guide(ctx context.Context, q querier, version int) (*Guide, error) {
	g, err := scanGuide(q.QueryRow(ctx, `SELECT `+listColumns+`, content, batch_summaries, stats
		FROM yu_review_style_guide WHERE version = $1`, version), true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// UpdateContent replaces a DRAFT's content. Another status answers ErrNotDraft.
func (r *Repository) UpdateContent(ctx context.Context, version int, content, actor string) (*Guide, error) {
	var status string
	err := r.pool.QueryRow(ctx, `UPDATE yu_review_style_guide SET content = $2, modifier = $3, modify_dt = $4
		WHERE version = $1 AND status = 'DRAFT' RETURNING status`, version, content, actor, now()).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		g, gerr := r.Guide(ctx, version)
		if gerr != nil {
			return nil, gerr
		}
		if g == nil {
			return nil, ErrGuideNotFound
		}
		return nil, ErrNotDraft
	}
	if err != nil {
		return nil, err
	}
	return r.Guide(ctx, version)
}

// Approve makes version the one APPROVED guide in one transaction: the APPROVED one before it
// becomes SUPERSEDED (its approved_at stays), then version becomes APPROVED with approved_at now.
func (r *Repository) Approve(ctx context.Context, version int, actor string) (*Guide, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM yu_review_style_guide WHERE version = $1 FOR UPDATE`, version).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGuideNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != StatusApproved {
		at := now()
		if _, err := tx.Exec(ctx, `UPDATE yu_review_style_guide SET status = 'SUPERSEDED', modifier = $1, modify_dt = $2
			WHERE status = 'APPROVED'`, actor, at); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE yu_review_style_guide SET status = 'APPROVED', approved_at = $2, modifier = $3,
			modify_dt = $2 WHERE version = $1`, version, at, actor); err != nil {
			return nil, err
		}
	}
	g, err := r.guide(ctx, tx, version)
	if err != nil {
		return nil, err
	}
	return g, tx.Commit(ctx)
}
