package dividend

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// errKeyGone says the key was deleted, or its user left, while its dividends were being read.
var errKeyGone = errors.New("dividend: the broker key is gone")

// Batch is what one collection of one account found. CollectedAt is when it started; Complete
// says it read to the end, so the next one may start from there.
type Batch struct {
	KeyID       string
	UserID      string
	AccountRef  string
	Rows        []Receipt
	CollectedAt time.Time
	Complete    bool
}

// Sum is the dividends of one month, stock and currency that count (cancel_yn N).
type Sum struct {
	Month     int
	StockCode string
	StockName *string
	Currency  string
	Gross     jv.Decimal
	Tax       jv.Decimal
	Net       jv.Decimal
	Count     int64
}

// Spot is the last row of a page of the list: the next page starts after it.
type Spot struct {
	Day time.Time
	ID  string
}

// Repository reads and writes inv_dividend_receipt and inv_dividend_sync.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// dueKeys is the Toss keys in use without a complete collection after $1. A key changed since
// its last collection (it may open another account now) is due too.
const dueKeys = ` FROM inv_user_broker_key k WHERE k.use_yn = 'Y' AND upper(k.broker_code) = '` + broker.Toss + `'
	AND NOT EXISTS (SELECT 1 FROM inv_dividend_sync s WHERE s.broker_key_id = k.id AND s.collected_dt > $1
		AND s.collected_dt >= COALESCE(k.modify_dt, k.create_dt))`

// Due is the ids of the user's keys not collected since before.
func (r *Repository) Due(ctx context.Context, userID string, before time.Time) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT k.id`+dueKeys+` AND k.user_id = $2 ORDER BY k.create_dt, k.id`, before, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// DueUsers is the users with a key not collected since before.
func (r *Repository) DueUsers(ctx context.Context, before time.Time) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT k.user_id`+dueKeys+` ORDER BY k.user_id`, before)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Since is when this account was last read to the end with this key, nil when it never was.
func (r *Repository) Since(ctx context.Context, keyID, accountRef string) (*time.Time, error) {
	var at time.Time
	err := r.pool.QueryRow(ctx, `SELECT collected_dt FROM inv_dividend_sync WHERE broker_key_id = $1 AND account_ref = $2`,
		keyID, accountRef).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &at, nil
}

// CollectedAt is the oldest of the last collections of the user's Toss keys in use: everything
// received before it is in. Nil when there is no key, or one that was never read to the end.
func (r *Repository) CollectedAt(ctx context.Context, userID string) (*time.Time, error) {
	var at *time.Time
	err := r.pool.QueryRow(ctx, `SELECT CASE WHEN count(*) = count(last) THEN min(last) END FROM (
			SELECT (SELECT max(s.collected_dt) FROM inv_dividend_sync s WHERE s.broker_key_id = k.id) AS last
			FROM inv_user_broker_key k WHERE k.user_id = $1 AND k.use_yn = 'Y' AND upper(k.broker_code) = '`+broker.Toss+`') x`,
		userID).Scan(&at)
	return at, err
}

// Save stores the rows that are not there yet and reports how many it added. All of it is one
// transaction that holds the key's row, so nothing is stored for a key that was deleted or a user
// who left (errKeyGone), and one user's collections store one after another.
//
// Toss drops a cancelled dividend from the history and shows only the cancellation. When a
// cancellation is new, the dividend it undoes may have been stored earlier: the newest one of the
// same account, stock and amounts that Toss no longer lists is marked cancelled.
func (r *Repository) Save(ctx context.Context, b Batch) (added int, err error) {
	present := make([]string, 0, len(b.Rows))
	for _, x := range b.Rows {
		present = append(present, x.TxKey)
	}
	now := httpx.Now()
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		added = 0
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('inv_dividend_receipt:' || $1::text, 0))`, b.UserID); err != nil {
			return err
		}
		var one int
		err := tx.QueryRow(ctx, `SELECT 1 FROM inv_user_broker_key WHERE id = $1 AND user_id = $2 AND use_yn = 'Y' FOR SHARE`,
			b.KeyID, b.UserID).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return errKeyGone
		}
		if err != nil {
			return err
		}
		for _, x := range b.Rows {
			tag, err := tx.Exec(ctx, `INSERT INTO inv_dividend_receipt (id, user_id, broker_code, broker_key_id, account_ref, toss_tx_key,
					stock_code, pay_date, currency, gross_amount, tax_amount, net_amount, cancel_yn, create_dt)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::text::numeric, $11::text::numeric, $12::text::numeric, $13, $14)
				ON CONFLICT (user_id, toss_tx_key) DO NOTHING`,
				ids.NewULID(), b.UserID, x.BrokerCode, b.KeyID, b.AccountRef, x.TxKey, x.StockCode, x.PayDate, x.Currency,
				plain(x.Gross), plain(x.Tax), plain(x.Net), yn(x.Cancelled), now)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				continue
			}
			added++
			if !x.Cancelled {
				continue
			}
			if _, err := tx.Exec(ctx, `UPDATE inv_dividend_receipt SET cancel_yn = 'Y' WHERE id = (
				SELECT id FROM inv_dividend_receipt WHERE user_id = $1 AND account_ref = $2 AND cancel_yn = 'N' AND stock_code = $3
					AND currency = $4 AND gross_amount IS NOT DISTINCT FROM $5::text::numeric
					AND net_amount IS NOT DISTINCT FROM $6::text::numeric AND pay_date <= $7 AND toss_tx_key <> ALL($8::text[])
				ORDER BY pay_date DESC, id DESC LIMIT 1)`,
				b.UserID, b.AccountRef, x.StockCode, x.Currency, plain(x.Gross), plain(x.Net), x.PayDate, present); err != nil {
				return err
			}
		}
		if !b.Complete {
			return nil
		}
		_, err = tx.Exec(ctx, `INSERT INTO inv_dividend_sync (broker_key_id, account_ref, user_id, collected_dt) VALUES ($1, $2, $3, $4)
			ON CONFLICT (broker_key_id, account_ref) DO UPDATE SET collected_dt = EXCLUDED.collected_dt`,
			b.KeyID, b.AccountRef, b.UserID, b.CollectedAt)
		return err
	})
	if err != nil {
		return 0, err
	}
	return added, nil
}

func yn(b bool) string {
	if b {
		return ids.Yes
	}
	return ids.No
}

func plain(d *jv.Decimal) *string {
	if d == nil {
		return nil
	}
	s := d.PlainString()
	return &s
}

// parsed reads a numeric column selected as text, without the zeros numeric(24,8) pads.
func parsed(s *string) (*jv.Decimal, error) {
	if s == nil {
		return nil, nil
	}
	d, err := jv.Parse(*s)
	if err != nil {
		return nil, err
	}
	d = d.Trimmed()
	return &d, nil
}

// Sums adds up the user's dividends paid in year. Cancelled ones are left out.
func (r *Repository) Sums(ctx context.Context, userID string, year int) ([]Sum, error) {
	first := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	rows, err := r.pool.Query(ctx, `SELECT EXTRACT(MONTH FROM d.pay_date)::int, d.stock_code,
			COALESCE(NULLIF(max(m.name_kr), ''), NULLIF(max(m.name_en), '')), d.currency,
			COALESCE(sum(d.gross_amount), 0)::text, COALESCE(sum(d.tax_amount), 0)::text, COALESCE(sum(d.net_amount), 0)::text, count(*)
		FROM inv_dividend_receipt d LEFT JOIN inv_stock_master m ON m.stock_code = d.stock_code
		WHERE d.user_id = $1 AND d.pay_date >= $2 AND d.pay_date < $3 AND d.cancel_yn = 'N'
		GROUP BY 1, d.stock_code, d.currency ORDER BY 1, d.stock_code, d.currency`, userID, first, first.AddDate(1, 0, 0))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Sum, error) {
		var s Sum
		var gross, tax, net *string
		if err := row.Scan(&s.Month, &s.StockCode, &s.StockName, &s.Currency, &gross, &tax, &net, &s.Count); err != nil {
			return s, err
		}
		for _, f := range []struct {
			text *string
			dst  *jv.Decimal
		}{{gross, &s.Gross}, {tax, &s.Tax}, {net, &s.Net}} {
			d, err := parsed(f.text)
			if err != nil {
				return s, err
			}
			*f.dst = *d
		}
		return s, nil
	})
}

// List is the user's dividends, the newest paid first, of one stock when stockCode is not "",
// after the row at after when there is one.
func (r *Repository) List(ctx context.Context, userID, stockCode string, after *Spot, limit int) ([]Receipt, error) {
	var day *time.Time
	id := ""
	if after != nil {
		day, id = &after.Day, after.ID
	}
	rows, err := r.pool.Query(ctx, `SELECT d.id, d.user_id, d.broker_code, d.broker_key_id, d.stock_code,
			COALESCE(NULLIF(m.name_kr, ''), NULLIF(m.name_en, '')), d.pay_date, d.currency,
			d.gross_amount::text, d.tax_amount::text, d.net_amount::text, d.cancel_yn = 'Y'
		FROM inv_dividend_receipt d LEFT JOIN inv_stock_master m ON m.stock_code = d.stock_code
		WHERE d.user_id = $1 AND ($2::text = '' OR d.stock_code = $2::text)
			AND ($3::date IS NULL OR (d.pay_date, d.id) < ($3::date, $4::varchar))
		ORDER BY d.pay_date DESC, d.id DESC LIMIT $5`, userID, stockCode, day, id, int64(limit))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Receipt, error) {
		var x Receipt
		var gross, tax, net *string
		err := row.Scan(&x.ID, &x.UserID, &x.BrokerCode, &x.BrokerKeyID, &x.StockCode, &x.StockName, &x.PayDate, &x.Currency,
			&gross, &tax, &net, &x.Cancelled)
		if err != nil {
			return x, err
		}
		if x.Gross, err = parsed(gross); err != nil {
			return x, err
		}
		if x.Tax, err = parsed(tax); err != nil {
			return x, err
		}
		x.Net, err = parsed(net)
		return x, err
	})
}
