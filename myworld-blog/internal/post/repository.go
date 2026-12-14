package post

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository is the data layer: SQL in, plain rows out. It knows nothing about HTTP.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// Filter narrows the post list. Empty fields do not filter.
type Filter struct {
	Category string
	Tag      string
	Series   string
}

type row struct {
	PostID         string
	Slug           string
	Title          string
	Summary        *string
	CategoryCode   string
	CategoryName   string
	SeriesCode     *string
	SeriesTitle    *string
	SeriesOrder    *int
	PRNumber       *int
	ReadingMinutes int
	PublishDate    time.Time
}

const rowColumns = `p.post_id, p.slug, p.title, p.summary, p.category_code, c.name,
	p.series_code, s.title, p.series_order, p.pr_number, p.reading_minutes, p.publish_date`

const rowFrom = ` FROM bl_post p
	JOIN bl_category c ON c.category_code = p.category_code
	LEFT JOIN bl_series s ON s.series_code = p.series_code`

func scanRow(r pgx.Row) (row, error) {
	var x row
	err := r.Scan(&x.PostID, &x.Slug, &x.Title, &x.Summary, &x.CategoryCode, &x.CategoryName,
		&x.SeriesCode, &x.SeriesTitle, &x.SeriesOrder, &x.PRNumber, &x.ReadingMinutes, &x.PublishDate)
	return x, err
}

const filterWhere = ` WHERE p.status_code = 'PUBLISHED'
	AND ($1 = '' OR p.category_code = $1)
	AND ($2 = '' OR p.series_code = $2)
	AND ($3 = '' OR EXISTS (SELECT 1 FROM bl_post_tag pt JOIN bl_tag t ON t.tag_id = pt.tag_id
	                        WHERE pt.post_id = p.post_id AND t.name = $3))`

// List returns one page, newest first (series filter: in series order).
func (r *Repository) List(ctx context.Context, f Filter, page, size int) ([]row, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*)`+rowFrom+filterWhere,
		f.Category, f.Series, f.Tag).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := ` ORDER BY p.publish_date DESC, p.post_id DESC`
	if f.Series != "" {
		order = ` ORDER BY p.series_order NULLS LAST, p.publish_date`
	}
	rows, err := r.pool.Query(ctx, `SELECT `+rowColumns+rowFrom+filterWhere+order+` LIMIT $4 OFFSET $5`,
		f.Category, f.Series, f.Tag, size, page*size)
	if err != nil {
		return nil, 0, err
	}
	list, err := collect(rows)
	return list, total, err
}

func collect(rows pgx.Rows) ([]row, error) {
	defer rows.Close()
	var out []row
	for rows.Next() {
		x, err := scanRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Body is what only the detail page needs.
type Body struct {
	Source    string
	Plain     string
	SourceDir *string
}

// FindBySlug returns the post and its body, or ok=false.
func (r *Repository) FindBySlug(ctx context.Context, slug string) (row, Body, bool, error) {
	var b Body
	var x row
	err := r.pool.QueryRow(ctx, `SELECT `+rowColumns+`, p.body_source, p.body_plain, p.source_dir`+
		rowFrom+` WHERE p.status_code = 'PUBLISHED' AND p.slug = $1`, slug).Scan(
		&x.PostID, &x.Slug, &x.Title, &x.Summary, &x.CategoryCode, &x.CategoryName,
		&x.SeriesCode, &x.SeriesTitle, &x.SeriesOrder, &x.PRNumber, &x.ReadingMinutes, &x.PublishDate,
		&b.Source, &b.Plain, &b.SourceDir)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, b, false, nil
	}
	return x, b, err == nil, err
}

// SeriesNeighbors returns the posts just before and after order in the series.
func (r *Repository) SeriesNeighbors(ctx context.Context, series string, order int) (prev, next *row, err error) {
	find := func(cmp, dir string) (*row, error) {
		x, err := scanRow(r.pool.QueryRow(ctx, `SELECT `+rowColumns+rowFrom+
			` WHERE p.status_code = 'PUBLISHED' AND p.series_code = $1 AND p.series_order `+cmp+` $2
			  ORDER BY p.series_order `+dir+` LIMIT 1`, series, order))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return &x, err
	}
	if prev, err = find("<", "DESC"); err != nil {
		return nil, nil, err
	}
	next, err = find(">", "ASC")
	return prev, next, err
}

// Related returns up to limit other posts sharing the most tags.
func (r *Repository) Related(ctx context.Context, postID string, limit int) ([]row, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+rowColumns+rowFrom+`
		JOIN (SELECT other.post_id, count(*) AS shared
		        FROM bl_post_tag mine
		        JOIN bl_post_tag other ON other.tag_id = mine.tag_id AND other.post_id <> mine.post_id
		       WHERE mine.post_id = $1
		       GROUP BY other.post_id) rel ON rel.post_id = p.post_id
		WHERE p.status_code = 'PUBLISHED'
		ORDER BY rel.shared DESC, p.publish_date DESC LIMIT $2`, postID, limit)
	if err != nil {
		return nil, err
	}
	return collect(rows)
}

// TagsOf maps post IDs to their tag names, sorted by name.
func (r *Repository) TagsOf(ctx context.Context, postIDs []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(postIDs) == 0 {
		return out, nil
	}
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

// Group is a category, tag or series with how many visible posts it has.
type Group struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	PostCount   int     `json:"postCount"`
}

func (r *Repository) Categories(ctx context.Context) ([]Group, error) {
	return r.groups(ctx, `SELECT c.category_code, c.name, NULL::text, count(p.post_id)
		FROM bl_category c LEFT JOIN bl_post p ON p.category_code = c.category_code AND p.status_code = 'PUBLISHED'
		WHERE c.use_yn = 'Y' GROUP BY c.category_code, c.name, c.sort_order ORDER BY c.sort_order`)
}

func (r *Repository) Series(ctx context.Context) ([]Group, error) {
	return r.groups(ctx, `SELECT s.series_code, s.title, s.description, count(p.post_id)
		FROM bl_series s LEFT JOIN bl_post p ON p.series_code = s.series_code AND p.status_code = 'PUBLISHED'
		WHERE s.use_yn = 'Y' GROUP BY s.series_code, s.title, s.description ORDER BY s.title`)
}

// Tags lists only tags that have at least one visible post.
func (r *Repository) Tags(ctx context.Context) ([]Group, error) {
	return r.groups(ctx, `SELECT t.name, t.name, NULL::text, count(*)
		FROM bl_tag t JOIN bl_post_tag pt ON pt.tag_id = t.tag_id
		JOIN bl_post p ON p.post_id = pt.post_id AND p.status_code = 'PUBLISHED'
		GROUP BY t.name ORDER BY count(*) DESC, t.name`)
}

func (r *Repository) groups(ctx context.Context, sql string) ([]Group, error) {
	rows, err := r.pool.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Group{}
	for rows.Next() {
		var g Group
		if err := rows.Scan(&g.Code, &g.Name, &g.Description, &g.PostCount); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// All returns every visible post, newest first, for llms.txt.
func (r *Repository) All(ctx context.Context) ([]row, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+rowColumns+rowFrom+
		` WHERE p.status_code = 'PUBLISHED' ORDER BY p.publish_date DESC, p.post_id DESC`)
	if err != nil {
		return nil, err
	}
	return collect(rows)
}
