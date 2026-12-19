package sponsors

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

// Repository is the data layer of yu_review_sponsor.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const columns = `sponsor_id, name, link_url, sponsor_text, sort_order, active_yn, banner_object_key, banner_content_type, banner_size,
	create_dt, modify_dt`

func scan(row pgx.Row) (Sponsor, error) {
	var x Sponsor
	err := row.Scan(&x.SponsorID, &x.Name, &x.LinkURL, &x.SponsorText, &x.SortOrder, &x.ActiveYn, &x.BannerObjectKey, &x.BannerContentType,
		&x.BannerSize, &x.CreatedAt, &x.ModifiedAt)
	if err != nil {
		return x, err
	}
	x.CreatedAt = *post.InKST(&x.CreatedAt)
	x.ModifiedAt = *post.InKST(&x.ModifiedAt)
	return x, nil
}

// List gives the active sponsors in their order, and with activeOnly false the inactive ones after them.
func (r *Repository) List(ctx context.Context, activeOnly bool) ([]Sponsor, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM yu_review_sponsor WHERE (NOT $1 OR active_yn = 'Y')
		ORDER BY CASE WHEN active_yn = 'Y' THEN 0 ELSE 1 END, sort_order, name, sponsor_id`, activeOnly)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Sponsor, error) { return scan(row) })
}

// Get is one sponsor, or nil.
func (r *Repository) Get(ctx context.Context, id string) (*Sponsor, error) {
	x, err := scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM yu_review_sponsor WHERE sponsor_id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &x, nil
}

// Create adds a sponsor. A negative sort order puts it after the last one.
func (r *Repository) Create(ctx context.Context, x Sponsor, actor string) error {
	at := now()
	_, err := r.pool.Exec(ctx, `INSERT INTO yu_review_sponsor (sponsor_id, name, link_url, sponsor_text, sort_order, active_yn,
			creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, CASE WHEN $5::int < 0 THEN (SELECT coalesce(max(sort_order), 0) + 1 FROM yu_review_sponsor) ELSE $5::int END,
			$6, $7, $8, $7, $8)`,
		x.SponsorID, x.Name, x.LinkURL, x.SponsorText, x.SortOrder, x.ActiveYn, actor, at)
	return duplicateName(err)
}

// Update saves a sponsor's name, link, notice, order and active flag.
func (r *Repository) Update(ctx context.Context, x Sponsor, actor string) error {
	_, err := r.pool.Exec(ctx, `UPDATE yu_review_sponsor SET name = $2, link_url = $3, sponsor_text = $4, sort_order = $5, active_yn = $6,
		modifier = $7, modify_dt = $8 WHERE sponsor_id = $1`,
		x.SponsorID, x.Name, x.LinkURL, x.SponsorText, x.SortOrder, x.ActiveYn, actor, now())
	return duplicateName(err)
}

func duplicateName(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return errDuplicate
	}
	return err
}

// SetBanner points the sponsor at a banner (all nil: none) under the row lock and returns the key it had.
func (r *Repository) SetBanner(ctx context.Context, id string, key, contentType *string, size *int64, actor string) (*string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var old *string
	err = tx.QueryRow(ctx, `SELECT banner_object_key FROM yu_review_sponsor WHERE sponsor_id = $1 FOR UPDATE`, id).Scan(&old)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE yu_review_sponsor SET banner_object_key = $2, banner_content_type = $3, banner_size = $4,
		modifier = $5, modify_dt = $6 WHERE sponsor_id = $1`, id, key, contentType, size, actor, now()); err != nil {
		return nil, err
	}
	return old, tx.Commit(ctx)
}
