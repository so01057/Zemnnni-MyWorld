// Package holding is the stocks a user wrote down by hand (inv_manual_holding): the CRUD API
// and the priced positions the dashboard adds next to the broker accounts. No broker key is
// needed; prices come from the public quote of internal/stock.
package holding

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// Row is a row of inv_manual_holding with the name, market and country of its stock.
type Row struct {
	ID           string
	UserID       string
	AccountLabel string
	StockCode    string
	Quantity     jv.Decimal
	AvgPrice     jv.Decimal
	Memo         *string
	UseYn        string
	CreateDt     time.Time
	Creator      *string
	ModifyDt     *time.Time
	Modifier     *string
	StockName    *string
	Market       *string
	Country      *string
	// DividendPerShare is the yearly dividend of one share in the stock's currency, nil when the
	// user wrote none.
	DividendPerShare *jv.Decimal
}

// errDuplicate says a row in use of the same user, label and stock already exists.
var errDuplicate = errors.New("holding: duplicate user, label and stock")

// Repository reads and writes inv_manual_holding.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const selectRows = `SELECT h.id, h.user_id, h.account_label, h.stock_code, h.quantity::text, h.avg_price::text, h.memo, h.use_yn,
		h.create_dt, h.creator, h.modify_dt, h.modifier, COALESCE(NULLIF(m.name_kr, ''), NULLIF(m.name_en, '')), m.market, m.country, h.dividend_per_share::text
	FROM inv_manual_holding h LEFT JOIN inv_stock_master m ON m.stock_code = h.stock_code `

func scanRow(row pgx.CollectableRow) (Row, error) {
	var r Row
	var quantity, price string
	var dividend *string
	if err := row.Scan(&r.ID, &r.UserID, &r.AccountLabel, &r.StockCode, &quantity, &price, &r.Memo, &r.UseYn,
		&r.CreateDt, &r.Creator, &r.ModifyDt, &r.Modifier, &r.StockName, &r.Market, &r.Country, &dividend); err != nil {
		return r, err
	}
	var err error
	if r.Quantity, err = jv.Parse(trimScale(quantity)); err != nil {
		return r, err
	}
	if r.AvgPrice, err = jv.Parse(trimScale(price)); err != nil || dividend == nil {
		return r, err
	}
	d, err := jv.Parse(trimScale(*dividend))
	r.DividendPerShare = &d
	return r, err
}

// plain is the number as SQL text, nil for a null.
func plain(d *jv.Decimal) *string {
	if d == nil {
		return nil
	}
	s := d.PlainString()
	return &s
}

// trimScale drops the zeros numeric(24,8) pads a fraction with ("70000.50000000" → "70000.5",
// "3.00000000" → "3").
func trimScale(s string) string {
	if !strings.Contains(s, ".") {
		return s
	}
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

// Active is the user's rows in use, by label and then in the order they were written.
func (r *Repository) Active(ctx context.Context, userID string) ([]Row, error) {
	rows, err := r.pool.Query(ctx, selectRows+`WHERE h.user_id = $1 AND h.use_yn = 'Y' ORDER BY h.account_label, h.create_dt, h.id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanRow)
}

// Find is the user's row in use with this id. Nil when there is none: a row of someone else
// and a deleted row are not told apart from a row that never was.
func (r *Repository) Find(ctx context.Context, userID, id string) (*Row, error) {
	rows, err := r.pool.Query(ctx, selectRows+`WHERE h.id = $1 AND h.user_id = $2 AND h.use_yn = 'Y'`, id, userID)
	if err != nil {
		return nil, err
	}
	x, err := pgx.CollectOneRow(rows, scanRow)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &x, nil
}

// lockUser makes the transaction the only one writing this user's rows until it ends. The
// row limit is a count followed by an insert, which two requests at once would both pass.
const lockUser = `SELECT pg_advisory_xact_lock(hashtextextended('inv_manual_holding:' || $1::text, 0))`

// Insert writes a new row unless the user already has limit rows in use; it reports whether
// it wrote. The count and the insert run in one transaction under the user's lock, so requests
// at once cannot pass the limit together. A row in use of the same label and stock is
// errDuplicate.
func (r *Repository) Insert(ctx context.Context, x Row, limit int) (bool, error) {
	wrote := false
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockUser, x.UserID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO inv_manual_holding
				(id, user_id, account_label, stock_code, quantity, avg_price, memo, use_yn, create_dt, creator, dividend_per_share)
			SELECT $1::varchar, $2::varchar, $3::varchar, $4::varchar, $5::text::numeric, $6::text::numeric, $7::varchar, 'Y',
				$8::timestamp, $9::varchar, $11::text::numeric
			WHERE (SELECT count(*) FROM inv_manual_holding WHERE user_id = $2::varchar AND use_yn = 'Y') < $10::bigint`,
			x.ID, x.UserID, x.AccountLabel, x.StockCode, x.Quantity.PlainString(), x.AvgPrice.PlainString(), x.Memo, x.CreateDt, x.Creator, int64(limit),
			plain(x.DividendPerShare))
		if err != nil {
			return err
		}
		wrote = tag.RowsAffected() == 1
		return nil
	})
	if err != nil {
		return false, duplicate(err)
	}
	return wrote, nil
}

// Update rewrites what the user may change on their own row in use; it reports whether there
// was such a row.
func (r *Repository) Update(ctx context.Context, x Row) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE inv_manual_holding SET account_label = $2, stock_code = $3, quantity = $4::text::numeric,
		avg_price = $5::text::numeric, memo = $6, modify_dt = $7, modifier = $8, dividend_per_share = $10::text::numeric WHERE id = $1 AND user_id = $9 AND use_yn = 'Y'`,
		x.ID, x.AccountLabel, x.StockCode, x.Quantity.PlainString(), x.AvgPrice.PlainString(), x.Memo, x.ModifyDt, x.Modifier, x.UserID,
		plain(x.DividendPerShare))
	if err != nil {
		return false, duplicate(err)
	}
	return tag.RowsAffected() == 1, nil
}

// Retire marks the user's own row in use as no longer in use (use_yn N); it reports whether
// there was such a row. Deleted rows stay, but only the keep most recently deleted ones of the
// user: older ones are removed in the same transaction, under the user's lock.
func (r *Repository) Retire(ctx context.Context, userID, id string, now time.Time, keep int) (bool, error) {
	retired := false
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockUser, userID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE inv_manual_holding SET use_yn = 'N', modify_dt = $3, modifier = $2
			WHERE id = $1 AND user_id = $2 AND use_yn = 'Y'`, id, userID, now)
		if err != nil {
			return err
		}
		if retired = tag.RowsAffected() == 1; !retired {
			return nil
		}
		_, err = tx.Exec(ctx, `DELETE FROM inv_manual_holding WHERE id IN (
			SELECT id FROM inv_manual_holding WHERE user_id = $1 AND use_yn = 'N'
			ORDER BY modify_dt DESC NULLS LAST, id DESC OFFSET $2)`, userID, int64(keep))
		return err
	})
	return retired, err
}

func duplicate(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return errDuplicate
	}
	return err
}
