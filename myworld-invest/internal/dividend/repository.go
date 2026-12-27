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

// Batch is what one collection of one account found: the lines settled since From (YYYY-MM-DD),
// or all of them when From is "". CollectedAt is when it started; Complete says it read to the
// end, so the next one may start from there and what it did not list is missing at Toss.
type Batch struct {
	KeyID       string
	UserID      string
	AccountRef  string
	From        string
	Rows        []Receipt
	CollectedAt time.Time
	Complete    bool
}

// Sum is the dividends of one month, stock and currency that count (cancel_yn and gone_yn N).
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

// Since is when this account was last read to the end with this key, and when it last was from
// the very start. Either is nil when it never was. missing says a row of the account may still
// come back: one that was missing but is not gone, or a gone one first missing at goneSince (UTC)
// or later.
func (r *Repository) Since(ctx context.Context, keyID, accountRef string, goneSince time.Time) (last, whole *time.Time, missing bool, err error) {
	err = r.pool.QueryRow(ctx, `SELECT s.collected_dt, s.whole_dt, EXISTS (SELECT 1 FROM inv_dividend_receipt d
			WHERE d.user_id = s.user_id AND d.account_ref = s.account_ref AND d.missed_dt IS NOT NULL
				AND (d.gone_yn = 'N' OR d.missed_dt >= $3))
		FROM inv_dividend_sync s WHERE s.broker_key_id = $1 AND s.account_ref = $2`,
		keyID, accountRef, goneSince).Scan(&last, &whole, &missing)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, false, nil
	}
	return last, whole, missing, err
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

// Stored counts how many of these keys the user's rows have.
func (r *Repository) Stored(ctx context.Context, userID string, txKeys []string) (n int, err error) {
	err = r.pool.QueryRow(ctx, `SELECT count(*) FROM inv_dividend_receipt WHERE user_id = $1 AND toss_tx_key = ANY($2::text[])`,
		userID, txKeys).Scan(&n)
	return n, err
}

// Save brings the stored rows of the account in line with what was read (see reconcile) and
// reports how many it added. All of it is one transaction that holds the key's row, so nothing is
// stored for a key that was deleted or a user who left (errKeyGone), and one user's collections
// store one after another. No row is deleted.
func (r *Repository) Save(ctx context.Context, b Batch) (added int, err error) {
	now := httpx.Now()
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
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
		stored, err := storedRows(ctx, tx, b)
		if err != nil {
			return err
		}
		p := reconcile(b, stored, now)
		added = len(p.add)
		for _, x := range p.add {
			if _, err := tx.Exec(ctx, `INSERT INTO inv_dividend_receipt (id, user_id, broker_code, broker_key_id, account_ref, toss_tx_key,
					stock_code, pay_date, currency, gross_amount, tax_amount, net_amount, cancel_yn, create_dt, seen_dt)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::text::numeric, $11::text::numeric, $12::text::numeric, $13, $14, $14)`,
				ids.NewULID(), b.UserID, x.BrokerCode, b.KeyID, b.AccountRef, x.TxKey, x.StockCode, x.PayDate, x.Currency,
				plain(x.Gross), plain(x.Tax), plain(x.Net), yn(x.Cancelled), now); err != nil {
				return err
			}
		}
		if len(p.seen) > 0 {
			if _, err := tx.Exec(ctx, `UPDATE inv_dividend_receipt SET seen_dt = $1 WHERE id = ANY($2::text[])`, now, p.seen); err != nil {
				return err
			}
		}
		for _, k := range p.changed {
			if _, err := tx.Exec(ctx, `UPDATE inv_dividend_receipt SET cancel_yn = $1, gone_yn = $2, missed_dt = $3 WHERE id = $4`,
				yn(k.Cancelled), yn(k.Gone), k.Missed, k.ID); err != nil {
				return err
			}
		}
		if !b.Complete {
			return nil
		}
		var whole *time.Time
		if b.From == "" {
			whole = &b.CollectedAt
		}
		_, err = tx.Exec(ctx, `INSERT INTO inv_dividend_sync AS s (broker_key_id, account_ref, user_id, collected_dt, whole_dt) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (broker_key_id, account_ref) DO UPDATE SET collected_dt = EXCLUDED.collected_dt,
				whole_dt = COALESCE(EXCLUDED.whole_dt, s.whole_dt)`,
			b.KeyID, b.AccountRef, b.UserID, b.CollectedAt, whole)
		return err
	})
	if err != nil {
		return 0, err
	}
	return added, nil
}

// storedRows is the rows reconcile compares b with.
func storedRows(ctx context.Context, tx pgx.Tx, b Batch) ([]kept, error) {
	keys := make([]string, 0, len(b.Rows))
	for _, x := range b.Rows {
		keys = append(keys, x.TxKey)
	}
	rows, err := tx.Query(ctx, `SELECT id, toss_tx_key, stock_code, pay_date, currency, gross_amount::text, net_amount::text,
			cancel_yn = 'Y', create_dt, COALESCE(seen_dt, create_dt), missed_dt, gone_yn = 'Y'
		FROM inv_dividend_receipt
		WHERE user_id = $1 AND account_ref = $2
			AND ($3::text = '' OR pay_date >= NULLIF($3::text, '')::date OR toss_tx_key = ANY($4::text[]))
		ORDER BY id`, b.UserID, b.AccountRef, b.From, keys)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (kept, error) {
		var k kept
		var gross, net *string
		err := row.Scan(&k.ID, &k.TxKey, &k.StockCode, &k.PayDate, &k.Currency, &gross, &net,
			&k.Cancelled, &k.Created, &k.Seen, &k.Missed, &k.Gone)
		if err != nil {
			return k, err
		}
		if k.Gross, err = parsed(gross); err != nil {
			return k, err
		}
		k.Net, err = parsed(net)
		return k, err
	})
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

// Sums adds up the user's dividends paid in year. Cancelled ones and those gone from
// Toss are left out.
func (r *Repository) Sums(ctx context.Context, userID string, year int) ([]Sum, error) {
	first := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	rows, err := r.pool.Query(ctx, `SELECT EXTRACT(MONTH FROM d.pay_date)::int, d.stock_code,
			COALESCE(NULLIF(max(m.name_kr), ''), NULLIF(max(m.name_en), '')), d.currency,
			COALESCE(sum(d.gross_amount), 0)::text, COALESCE(sum(d.tax_amount), 0)::text, COALESCE(sum(d.net_amount), 0)::text, count(*)
		FROM inv_dividend_receipt d LEFT JOIN inv_stock_master m ON m.stock_code = d.stock_code
		WHERE d.user_id = $1 AND d.pay_date >= $2 AND d.pay_date < $3 AND d.cancel_yn = 'N' AND d.gone_yn = 'N'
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
// after the row at after when there is one. Those gone from Toss are left out.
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
		WHERE d.user_id = $1 AND d.gone_yn = 'N' AND ($2::text = '' OR d.stock_code = $2::text)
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
