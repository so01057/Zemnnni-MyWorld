// Package postadmin is the admin side of posts: writing, publishing and hiding posts, and
// managing categories and series. The public read side stays in package post.
package postadmin

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
)

// Repository is the data layer: SQL in, plain rows out.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// errDuplicate is a unique key violation: the slug or code is taken.
var errDuplicate = errors.New("duplicate")

func isDuplicate(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

type postRow struct {
	PostID       string
	Slug         string
	Title        string
	Summary      *string
	StatusCode   string
	StatusName   string
	CategoryCode string
	CategoryName string
	SeriesCode   *string
	SeriesTitle  *string
	SeriesOrder  *int
	PRNumber     *int
	PublishDate  *time.Time
	ModifyDt     *time.Time
	Body         string
}

const postColumns = `p.post_id, p.slug, p.title, p.summary, p.status_code, st.name, p.category_code, c.name,
	p.series_code, s.title, p.series_order, p.pr_number, p.publish_date, COALESCE(p.modify_dt, p.create_dt)`

const postFrom = ` FROM bl_post p
	JOIN bl_post_status st ON st.status_code = p.status_code
	JOIN bl_category c ON c.category_code = p.category_code
	LEFT JOIN bl_series s ON s.series_code = p.series_code`

func scanPost(r pgx.Row, withBody bool) (postRow, error) {
	var x postRow
	dst := []any{&x.PostID, &x.Slug, &x.Title, &x.Summary, &x.StatusCode, &x.StatusName, &x.CategoryCode,
		&x.CategoryName, &x.SeriesCode, &x.SeriesTitle, &x.SeriesOrder, &x.PRNumber, &x.PublishDate, &x.ModifyDt}
	if withBody {
		dst = append(dst, &x.Body)
	}
	return x, r.Scan(dst...)
}

// ListPosts returns one page of every post in any status, most recently changed first.
func (r *Repository) ListPosts(ctx context.Context, status string, page, size int) ([]postRow, int64, error) {
	const where = ` WHERE ($1 = '' OR p.status_code = $1)`
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM bl_post p`+where, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `SELECT `+postColumns+postFrom+where+`
		ORDER BY COALESCE(p.modify_dt, p.create_dt) DESC, p.post_id DESC LIMIT $2 OFFSET $3`, status, size, page*size)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (postRow, error) { return scanPost(r, false) })
	return list, total, err
}

// FindPost returns the post with its body, or ok=false.
func (r *Repository) FindPost(ctx context.Context, postID string) (postRow, bool, error) {
	x, err := scanPost(r.pool.QueryRow(ctx, `SELECT `+postColumns+`, p.body_source`+postFrom+` WHERE p.post_id = $1`, postID), true)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, false, nil
	}
	return x, err == nil, err
}

// PostFields is what an admin writes. Derived fields (plain body, hash, reading time) are
// computed by the service.
type PostFields struct {
	Slug           string
	Title          string
	Summary        *string
	BodySource     string
	BodyPlain      string
	BodyHash       string
	CategoryCode   string
	SeriesCode     *string
	SeriesOrder    *int
	PRNumber       *int
	ReadingMinutes int
	Tags           []string
}

// InsertPost stores a new draft and its tags in one transaction.
func (r *Repository) InsertPost(ctx context.Context, postID string, f PostFields, actor string) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO bl_post (post_id, slug, title, summary, body_source, body_plain, body_hash,
			category_code, series_code, series_order, pr_number, reading_minutes, status_code, creator, create_dt)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 'DRAFT', $13, now() AT TIME ZONE 'UTC')`,
			postID, f.Slug, f.Title, f.Summary, f.BodySource, f.BodyPlain, f.BodyHash, f.CategoryCode,
			f.SeriesCode, f.SeriesOrder, f.PRNumber, f.ReadingMinutes, actor)
		if err != nil {
			return err
		}
		return replaceTags(ctx, tx, postID, f.Tags, actor)
	})
}

// UpdatePost rewrites the post and its tags. ok is false when the post does not exist.
func (r *Repository) UpdatePost(ctx context.Context, postID string, f PostFields, actor string) (bool, error) {
	found := false
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE bl_post SET slug = $2, title = $3, summary = $4, body_source = $5,
			body_plain = $6, body_hash = $7, category_code = $8, series_code = $9, series_order = $10,
			pr_number = $11, reading_minutes = $12, modifier = $13, modify_dt = now() AT TIME ZONE 'UTC'
			WHERE post_id = $1`,
			postID, f.Slug, f.Title, f.Summary, f.BodySource, f.BodyPlain, f.BodyHash, f.CategoryCode,
			f.SeriesCode, f.SeriesOrder, f.PRNumber, f.ReadingMinutes, actor)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		found = true
		return replaceTags(ctx, tx, postID, f.Tags, actor)
	})
	return found, err
}

// SetStatus moves the post to status. publishDate, when set, replaces the stored date.
func (r *Repository) SetStatus(ctx context.Context, postID, status string, publishDate *time.Time, actor string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE bl_post SET status_code = $2, publish_date = COALESCE($3, publish_date),
		modifier = $4, modify_dt = now() AT TIME ZONE 'UTC' WHERE post_id = $1`, postID, status, publishDate, actor)
	return tag.RowsAffected() > 0, err
}

// replaceTags makes the post's tags exactly names, creating tags that do not exist yet.
func replaceTags(ctx context.Context, tx pgx.Tx, postID string, names []string, actor string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM bl_post_tag WHERE post_id = $1`, postID); err != nil {
		return err
	}
	for _, name := range names {
		var tagID string
		err := tx.QueryRow(ctx, `INSERT INTO bl_tag (tag_id, name, creator, create_dt)
			VALUES ($1, $2, $3, now() AT TIME ZONE 'UTC')
			ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name RETURNING tag_id`, ids.NewULID(), name, actor).Scan(&tagID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO bl_post_tag (post_id, tag_id) VALUES ($1, $2)`, postID, tagID); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, r.pool, fn)
	if isDuplicate(err) {
		return errDuplicate
	}
	return err
}

// TagsOf maps post IDs to their tag names, sorted by name.
func (r *Repository) TagsOf(ctx context.Context, postIDs []string) (map[string][]string, error) {
	out := map[string][]string{}
	rows, err := r.pool.Query(ctx, `SELECT pt.post_id, t.name FROM bl_post_tag pt
		JOIN bl_tag t ON t.tag_id = pt.tag_id WHERE pt.post_id = ANY($1) ORDER BY t.name`, postIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = append(out[id], name)
	}
	return out, rows.Err()
}

// CodeExists reports whether an in-use row with code is in table (bl_category, bl_series or
// bl_post_status). table is never user input.
func (r *Repository) CodeExists(ctx context.Context, table, column, code string) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE `+column+` = $1 AND use_yn = 'Y')`, code).Scan(&ok)
	return ok, err
}

type statusRow struct {
	Code string
	Name string
}

func (r *Repository) Statuses(ctx context.Context) ([]statusRow, error) {
	rows, err := r.pool.Query(ctx, `SELECT status_code, name FROM bl_post_status WHERE use_yn = 'Y' ORDER BY sort_order`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (statusRow, error) {
		var x statusRow
		return x, r.Scan(&x.Code, &x.Name)
	})
}

type categoryRow struct {
	Code      string
	Name      string
	SortOrder int
	UseYN     string
	PostCount int
}

// Categories lists every category, in use or not, with how many posts of any status use it.
func (r *Repository) Categories(ctx context.Context) ([]categoryRow, error) {
	rows, err := r.pool.Query(ctx, `SELECT c.category_code, c.name, c.sort_order, c.use_yn, count(p.post_id)
		FROM bl_category c LEFT JOIN bl_post p ON p.category_code = c.category_code
		GROUP BY c.category_code ORDER BY c.sort_order, c.category_code`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (categoryRow, error) {
		var x categoryRow
		return x, r.Scan(&x.Code, &x.Name, &x.SortOrder, &x.UseYN, &x.PostCount)
	})
}

func (r *Repository) InsertCategory(ctx context.Context, x categoryRow, actor string) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO bl_category (category_code, name, sort_order, use_yn, creator, create_dt)
		VALUES ($1, $2, $3, $4, $5, now() AT TIME ZONE 'UTC')`, x.Code, x.Name, x.SortOrder, x.UseYN, actor)
	if isDuplicate(err) {
		return errDuplicate
	}
	return err
}

func (r *Repository) UpdateCategory(ctx context.Context, x categoryRow, actor string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE bl_category SET name = $2, sort_order = $3, use_yn = $4, modifier = $5,
		modify_dt = now() AT TIME ZONE 'UTC' WHERE category_code = $1`, x.Code, x.Name, x.SortOrder, x.UseYN, actor)
	return tag.RowsAffected() > 0, err
}

type seriesRow struct {
	Code        string
	Title       string
	Description *string
	UseYN       string
	PostCount   int
}

// Series lists every series, in use or not, with how many posts of any status are in it.
func (r *Repository) Series(ctx context.Context) ([]seriesRow, error) {
	rows, err := r.pool.Query(ctx, `SELECT s.series_code, s.title, s.description, s.use_yn, count(p.post_id)
		FROM bl_series s LEFT JOIN bl_post p ON p.series_code = s.series_code
		GROUP BY s.series_code ORDER BY s.title`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (seriesRow, error) {
		var x seriesRow
		return x, r.Scan(&x.Code, &x.Title, &x.Description, &x.UseYN, &x.PostCount)
	})
}

func (r *Repository) InsertSeries(ctx context.Context, x seriesRow, actor string) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO bl_series (series_code, title, description, use_yn, creator, create_dt)
		VALUES ($1, $2, $3, $4, $5, now() AT TIME ZONE 'UTC')`, x.Code, x.Title, x.Description, x.UseYN, actor)
	if isDuplicate(err) {
		return errDuplicate
	}
	return err
}

func (r *Repository) UpdateSeries(ctx context.Context, x seriesRow, actor string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE bl_series SET title = $2, description = $3, use_yn = $4, modifier = $5,
		modify_dt = now() AT TIME ZONE 'UTC' WHERE series_code = $1`, x.Code, x.Title, x.Description, x.UseYN, actor)
	return tag.RowsAffected() > 0, err
}
