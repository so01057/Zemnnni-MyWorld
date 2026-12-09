package portfolio

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// querier is what a pool and a transaction share.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Repository is the data layer on Postgres: SQL in, plain rows out. Times are UTC wall clock
// in TIMESTAMP columns, like the rows the Java service wrote.
type Repository struct {
	pool *pgxpool.Pool
	q    querier
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool, q: pool} }

func (r *Repository) Tx(ctx context.Context, fn func(Store) error) error {
	if r.pool == nil {
		return fn(r)
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&Repository{q: tx})
	})
}

const portfolioColumns = `id, user_id, portfolio_name, subtitle, description, tech_stack, start_dt, end_dt, project_role, use_yn,
	COALESCE(creator, ''), create_dt, COALESCE(modifier, ''), modify_dt`

func scanPortfolio(row pgx.CollectableRow) (Portfolio, error) {
	var p Portfolio
	var created, modified *time.Time
	err := row.Scan(&p.ID, &p.UserID, &p.Name, &p.Subtitle, &p.Description, &p.TechStack, &p.StartDt, &p.EndDt, &p.ProjectRole,
		&p.UseYn, &p.Creator, &created, &p.Modifier, &modified)
	if created != nil {
		p.CreateDt = *created
	}
	if modified != nil {
		p.ModifyDt = *modified
	}
	return p, err
}

func (r *Repository) Find(ctx context.Context, id string) (*Portfolio, error) {
	rows, err := r.q.Query(ctx, `SELECT `+portfolioColumns+` FROM pf_portfolios WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	p, err := pgx.CollectOneRow(rows, scanPortfolio)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

// ListByUser returns the user's portfolios oldest first (ULID ids sort by creation time).
func (r *Repository) ListByUser(ctx context.Context, userID string) ([]Portfolio, error) {
	rows, err := r.q.Query(ctx, `SELECT `+portfolioColumns+` FROM pf_portfolios WHERE user_id = $1 ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanPortfolio)
}

func (r *Repository) LinksOf(ctx context.Context, portfolioIDs []string) ([]Link, error) {
	rows, err := r.q.Query(ctx, `SELECT id, portfolio_id, link_type, link_label, link_url, sort_order
		FROM pf_portfolio_link WHERE portfolio_id = ANY($1) ORDER BY sort_order, id`, portfolioIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Link, error) {
		var l Link
		err := row.Scan(&l.ID, &l.PortfolioID, &l.Type, &l.Label, &l.URL, &l.SortOrder)
		return l, err
	})
}

func (r *Repository) Insert(ctx context.Context, p Portfolio) error {
	_, err := r.q.Exec(ctx, `INSERT INTO pf_portfolios (id, user_id, portfolio_name, subtitle, description, tech_stack, start_dt, end_dt,
		project_role, use_yn, creator, create_dt, modifier, modify_dt) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		p.ID, p.UserID, p.Name, p.Subtitle, p.Description, p.TechStack, p.StartDt, p.EndDt, p.ProjectRole, p.UseYn,
		p.Creator, p.CreateDt, p.Modifier, p.ModifyDt)
	return err
}

func (r *Repository) Update(ctx context.Context, p Portfolio) error {
	_, err := r.q.Exec(ctx, `UPDATE pf_portfolios SET portfolio_name = $2, subtitle = $3, description = $4, tech_stack = $5, start_dt = $6,
		end_dt = $7, project_role = $8, use_yn = $9, modifier = $10, modify_dt = $11 WHERE id = $1`,
		p.ID, p.Name, p.Subtitle, p.Description, p.TechStack, p.StartDt, p.EndDt, p.ProjectRole, p.UseYn, p.Modifier, p.ModifyDt)
	return err
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	_, err := r.q.Exec(ctx, `DELETE FROM pf_portfolios WHERE id = $1`, id)
	return err
}

func (r *Repository) InsertLinks(ctx context.Context, links []Link) error {
	for _, l := range links {
		if _, err := r.q.Exec(ctx, `INSERT INTO pf_portfolio_link (id, portfolio_id, link_type, link_label, link_url, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6)`, l.ID, l.PortfolioID, l.Type, l.Label, l.URL, l.SortOrder); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) DeleteLinks(ctx context.Context, portfolioID string) error {
	_, err := r.q.Exec(ctx, `DELETE FROM pf_portfolio_link WHERE portfolio_id = $1`, portfolioID)
	return err
}

func (r *Repository) RemoveUser(ctx context.Context, userID string) (links, portfolios, members int64, err error) {
	for _, step := range []struct {
		sql string
		n   *int64
	}{
		{`DELETE FROM pf_portfolio_link WHERE portfolio_id IN (SELECT id FROM pf_portfolios WHERE user_id = $1)`, &links},
		{`DELETE FROM pf_portfolios WHERE user_id = $1`, &portfolios},
		{`DELETE FROM pf_service_member WHERE user_id = $1`, &members},
	} {
		tag, err := r.q.Exec(ctx, step.sql, userID)
		if err != nil {
			return 0, 0, 0, err
		}
		*step.n = tag.RowsAffected()
	}
	return links, portfolios, members, nil
}

// dataError turns a value the columns cannot hold into 400 instead of a server error.
func dataError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "22001" {
		return &response.Error{Status: response.ErrInvalidRequest.Status, Code: response.ErrInvalidRequest.Code,
			Detail: "입력한 값이 너무 깁니다."}
	}
	return err
}
