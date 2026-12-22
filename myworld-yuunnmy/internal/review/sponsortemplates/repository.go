package sponsortemplates

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

/* now is Korea's wall clock, how the service stores times. */
func now() time.Time { return time.Now().In(post.KST) }

// Repository is the data layer of yu_review_sponsor_template.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const columns = `template_id, name, html, code_hint, use_yn, sort_order, create_dt, modify_dt`

func scan(row pgx.Row) (Template, error) {
	var t Template
	if err := row.Scan(&t.TemplateID, &t.Name, &t.HTML, &t.CodeHint, &t.UseYn, &t.SortOrder, &t.CreatedAt, &t.ModifiedAt); err != nil {
		return t, err
	}
	t.CreatedAt = *post.InKST(&t.CreatedAt)
	t.ModifiedAt = *post.InKST(&t.ModifiedAt)
	return t, nil
}

/* duplicate turns the live-name unique index's violation into errDuplicate. */
func duplicate(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return errDuplicate
	}
	return err
}

// List gives the live templates in their order, and with liveOnly false the turned-off ones after them.
func (r *Repository) List(ctx context.Context, liveOnly bool) ([]Template, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM yu_review_sponsor_template WHERE (NOT $1 OR use_yn = 'Y')
		ORDER BY CASE WHEN use_yn = 'Y' THEN 0 ELSE 1 END, sort_order, name, template_id`, liveOnly)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Template, error) { return scan(row) })
}

// Get is one template, or nil.
func (r *Repository) Get(ctx context.Context, id string) (*Template, error) {
	t, err := scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM yu_review_sponsor_template WHERE template_id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// Create adds a template. A name a live template has is errDuplicate.
func (r *Repository) Create(ctx context.Context, t Template, actor string) error {
	at := now()
	_, err := r.pool.Exec(ctx, `INSERT INTO yu_review_sponsor_template (template_id, name, html, code_hint, use_yn, sort_order,
			creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $7, $8)`, t.TemplateID, t.Name, t.HTML, t.CodeHint, t.UseYn, t.SortOrder, actor, at)
	return duplicate(err)
}

// Update replaces a template's name, HTML, hint and order; false for an unknown id.
func (r *Repository) Update(ctx context.Context, t Template, actor string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE yu_review_sponsor_template SET name = $2, html = $3, code_hint = $4, sort_order = $5,
			modifier = $6, modify_dt = $7
		WHERE template_id = $1`, t.TemplateID, t.Name, t.HTML, t.CodeHint, t.SortOrder, actor, now())
	if err != nil {
		return false, duplicate(err)
	}
	return tag.RowsAffected() == 1, nil
}

// Disable turns a template off; false for an unknown id.
func (r *Repository) Disable(ctx context.Context, id, actor string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE yu_review_sponsor_template SET use_yn = 'N', modifier = $2, modify_dt = $3 WHERE template_id = $1`,
		id, actor, now())
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
