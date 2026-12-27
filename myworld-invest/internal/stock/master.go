// Package stock is the stock master (search, weekly sync from KIND and Nasdaq) and the chart,
// detail and live quote of one stock from Toss, Yahoo and Naver.
//
// Java counterpart: com.zemnnni.invest.domain.stock.
package stock

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// Master is a row of inv_stock_master.
type Master struct {
	StockCode string
	NameKr    *string
	NameEn    *string
	Market    *string
	Country   *string
	StockType *string
	UseYn     string
	SyncDt    *time.Time
}

// displayName is nameKr, else nameEn (either may be null). The sync stores an empty string as the
// Korean name of a US stock, and it is given as it is: the screens then show the broker's name.
func (m *Master) displayName() *string {
	if m.NameKr != nil {
		return m.NameKr
	}
	return m.NameEn
}

// filledName is the first name that is not blank, nil without one.
func (m *Master) filledName() *string {
	for _, name := range []*string{m.NameKr, m.NameEn} {
		if !jv.BlankOrNil(name) {
			return name
		}
	}
	return nil
}

// SearchResult is StockSearchResult. A null stock type shows as STOCK.
type SearchResult struct {
	StockCode string  `json:"stockCode"`
	NameKr    *string `json:"nameKr"`
	NameEn    *string `json:"nameEn"`
	Market    *string `json:"market"`
	Country   *string `json:"country"`
	StockType string  `json:"stockType"`
}

func toSearchResult(m Master) SearchResult {
	t := "STOCK"
	if m.StockType != nil {
		t = *m.StockType
	}
	return SearchResult{StockCode: m.StockCode, NameKr: m.NameKr, NameEn: m.NameEn, Market: m.Market, Country: m.Country, StockType: t}
}

// A KRX code is six digits or letters that starts with a digit (005930, 0101N0). No US ticker
// starts with a digit.
var koreanCode = regexp.MustCompile(`^[0-9][0-9A-Za-z]{5}$`)

// classCode is a ticker with a one-letter share class (BRK.B), however the two are joined.
var classCode = regexp.MustCompile(`^([A-Z]+)[./-]([A-Z])$`)

func isKoreanCode(code string) bool { return koreanCode.MatchString(code) }

// CountryOf is KR for a KRX code, anything else a US ticker.
func CountryOf(code string) string {
	if isKoreanCode(code) {
		return "KR"
	}
	return "US"
}

// masterCode is the form the stock master stores: capital letters, and a dot before the one-letter
// share class of a US ticker. A longer suffix (BAC-PB) stays as it is written, for Yahoo is asked
// about dividends with this form. A KRX code only gets the capitals.
func masterCode(code string) string {
	return classCode.ReplaceAllString(strings.ToUpper(code), "$1.$2")
}

// yahooSymbol is the form Yahoo takes: capital letters, and a hyphen before the share class
// (BRK-B). The .KS and .KQ of a KRX code stay as they are.
func yahooSymbol(symbol string) string {
	return classCode.ReplaceAllString(strings.ToUpper(symbol), "$1-$2")
}

// Repository reads and writes inv_stock_master.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const masterColumns = `stock_code, name_kr, name_en, market, country, stock_type, use_yn, sync_dt`

func scanMaster(row pgx.CollectableRow) (Master, error) {
	var m Master
	err := row.Scan(&m.StockCode, &m.NameKr, &m.NameEn, &m.Market, &m.Country, &m.StockType, &m.UseYn, &m.SyncDt)
	return m, err
}

func (r *Repository) Find(ctx context.Context, code string) (*Master, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+masterColumns+` FROM inv_stock_master WHERE stock_code = $1`, code)
	if err != nil {
		return nil, err
	}
	m, err := pgx.CollectOneRow(rows, scanMaster)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &m, err
}

// searchMax is how many stocks a search gives at most.
const searchMax = 15

// Search is the native query of StockMasterRepository.search: exact code first, then code
// prefix, then KR before US, then by Korean name; searchMax rows at most.
func (r *Repository) Search(ctx context.Context, q string) ([]Master, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+masterColumns+` FROM inv_stock_master
		WHERE use_yn = 'Y'
		  AND (name_kr ILIKE '%' || $1 || '%'
		    OR name_en ILIKE '%' || $1 || '%'
		    OR stock_code ILIKE '%' || $1 || '%')
		ORDER BY
		  CASE WHEN UPPER(stock_code) = UPPER($1) THEN 0
		       WHEN stock_code ILIKE $1 || '%' THEN 1
		       ELSE 2 END,
		  CASE WHEN country = 'KR' THEN 0 ELSE 1 END,
		  name_kr
		LIMIT $2`, q, searchMax)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanMaster)
}

// Counts returns the number of rows and of KR rows.
func (r *Repository) Counts(ctx context.Context) (total, domestic int64, err error) {
	err = r.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE country = 'KR') FROM inv_stock_master`).Scan(&total, &domestic)
	return total, domestic, err
}

// SetStockType writes back the type Naver confirmed.
func (r *Repository) SetStockType(ctx context.Context, code, stockType string) error {
	_, err := r.pool.Exec(ctx, `UPDATE inv_stock_master SET stock_type = $2 WHERE stock_code = $1`, code, stockType)
	return err
}

// Row is one stock to upsert from a listing file.
type Row struct {
	Code, NameKr, NameEn, Market, Country, StockType string
}

const upsertSQL = `INSERT INTO inv_stock_master
		(stock_code, name_kr, name_en, market, country, stock_type, use_yn, sync_dt)
	VALUES ($1, $2, $3, $4, $5, $6, 'Y', $7)
	ON CONFLICT (stock_code) DO UPDATE SET
		name_en    = CASE WHEN EXCLUDED.name_en <> '' THEN EXCLUDED.name_en
		                  ELSE inv_stock_master.name_en END,
		name_kr    = CASE WHEN EXCLUDED.name_kr <> '' THEN EXCLUDED.name_kr
		                  ELSE inv_stock_master.name_kr END,
		market     = EXCLUDED.market,
		country    = EXCLUDED.country,
		stock_type = EXCLUDED.stock_type,
		use_yn     = 'Y',
		sync_dt    = EXCLUDED.sync_dt`

// Upsert writes the rows in batches of 500. Empty names keep the name already stored.
func (r *Repository) Upsert(ctx context.Context, rows []Row, now time.Time) error {
	for i := 0; i < len(rows); i += 500 {
		end := min(i+500, len(rows))
		b := &pgx.Batch{}
		for _, x := range rows[i:end] {
			b.Queue(upsertSQL, x.Code, x.NameKr, x.NameEn, x.Market, x.Country, x.StockType, now)
		}
		if err := r.pool.SendBatch(ctx, b).Close(); err != nil {
			return err
		}
	}
	return nil
}
