// Package holiday is the special-day data every user sees in the background of the calendar
// (public holidays, national days, anniversaries), synced from data.go.kr every hour.
//
// Java counterpart: com.zemnnni.plan.domain.holiday and global.integration.datagokr.
package holiday

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/queryrange"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// Source is one data.go.kr operation, stored as source_type.
type Source struct {
	Type      string
	Operation string
}

// Sources are synced in this order.
var Sources = []Source{
	{"REST_DE", "getRestDeInfo"},
	{"HOLI_DE", "getHoliDeInfo"},
	{"ANNIVERSARY", "getAnniversaryInfo"},
}

// Response matches the Java HolidayResponse.
type Response struct {
	ID         string     `json:"id"`
	Locdate    jtime.Date `json:"locdate"`
	DateName   string     `json:"dateName"`
	SourceType string     `json:"sourceType"`
	IsHoliday  string     `json:"isHoliday"`
}

// Repository reads and writes pl_holidays.
type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// Days answers whether a date is a day off (recurrence.Holidays), reading through DB. In a
// transaction, DB is that transaction.
type Days struct{ DB platform.DB }

// IsHoliday reports whether date is a day off.
func (d Days) IsHoliday(ctx context.Context, date time.Time) (bool, error) {
	return platform.Exists(ctx, d.DB, `SELECT 1 FROM pl_holidays WHERE locdate = $1 AND is_holiday = 'Y' AND use_yn = 'Y'`, date)
}

// InRange lists the special days in [from, to] in date order.
func (r *Repository) InRange(ctx context.Context, from, to time.Time) ([]Response, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, locdate, date_name, source_type, is_holiday FROM pl_holidays
		WHERE locdate BETWEEN $1 AND $2 AND use_yn = 'Y' ORDER BY locdate ASC, id`, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Response, error) {
		var x Response
		var d time.Time
		err := row.Scan(&x.ID, &d, &x.DateName, &x.SourceType, &x.IsHoliday)
		x.Locdate = jtime.Date(d)
		return x, err
	})
}

// HolidayDates is the set of days off in [from, to], to compare before and after a sync.
func (r *Repository) HolidayDates(ctx context.Context, from, to time.Time) (map[time.Time]bool, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT locdate FROM pl_holidays
		WHERE locdate BETWEEN $1 AND $2 AND is_holiday = 'Y' AND use_yn = 'Y'`, from, to)
	if err != nil {
		return nil, err
	}
	dates, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
	if err != nil {
		return nil, err
	}
	out := map[time.Time]bool{}
	for _, d := range dates {
		out[jtime.DateOf(d)] = true
	}
	return out, nil
}

// Upsert inserts a special day, or updates is_holiday of the existing (date, source, name).
func (r *Repository) Upsert(ctx context.Context, source string, date time.Time, name, isHoliday string) error {
	now := platform.Now()
	_, err := r.pool.Exec(ctx, `INSERT INTO pl_holidays (id, locdate, date_name, source_type, is_holiday, use_yn, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, 'Y', 'system', $6, 'system', $6)
		ON CONFLICT (locdate, source_type, date_name) DO UPDATE SET is_holiday = EXCLUDED.is_holiday, modifier = 'system', modify_dt = EXCLUDED.modify_dt
		WHERE pl_holidays.is_holiday <> EXCLUDED.is_holiday`,
		platform.NewID(), date, name, source, isHoliday, now)
	return err
}

// Handler serves GET /api/v1/plan/holidays. The data belongs to no calendar; who may read it
// is up to the access policy (signed-in users by default).
type Handler struct{ repo *Repository }

func NewHandler(repo *Repository) *Handler { return &Handler{repo: repo} }

func (h *Handler) Routes(r chi.Router) {
	r.Get("/api/v1/plan/holidays", func(w http.ResponseWriter, r *http.Request) {
		from, ok1 := web.QueryDate(r, "from")
		to, ok2 := web.QueryDate(r, "to")
		if !ok1 || !ok2 {
			response.Fail(w, r, response.ErrInvalidRequest)
			return
		}
		if err := queryrange.Check(&from, &to); err != nil {
			response.Fail(w, r, err)
			return
		}
		out, err := h.repo.InRange(r.Context(), from, to)
		web.Reply(w, r, out, err)
	})
}
