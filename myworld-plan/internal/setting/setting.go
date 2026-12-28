// Package setting is each user's calendar preferences: which layers to show, the period cycle
// overrides, and when reminders go out. One row per user; users without one get the defaults.
//
// Java counterpart: com.zemnnni.plan.domain.setting (UserSettingService, UserSettingController).
package setting

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/reminder"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

/*
A manual cycle length may be wider than the automatic clamp (21~45) for very irregular

	cycles. Averaging needs at least two cycles and stops at 24 (about two years).
*/
const (
	MinCycleLength  = 15
	MaxCycleLength  = 60
	MinHistoryCount = 2
	MaxHistoryCount = 24
)

// Setting is one pl_user_settings row.
type Setting struct {
	ID                  string
	UserID              string
	ShowHolidaysYn      string
	ShowAnniversariesYn string
	ShowPeriodYn        string
	DefaultCycleLength  *int
	HistoryCycleCount   *int
	NotificationTime    *jtime.Clock
}

// Response matches the Java UserSettingResponse.
type Response struct {
	ShowHolidaysYn      string      `json:"showHolidaysYn"`
	ShowAnniversariesYn string      `json:"showAnniversariesYn"`
	ShowPeriodYn        string      `json:"showPeriodYn"`
	DefaultCycleLength  *int        `json:"defaultCycleLength"`
	HistoryCycleCount   *int        `json:"historyCycleCount"`
	NotificationTime    jtime.Clock `json:"notificationTime"`
}

func toResponse(s Setting) Response {
	out := Response{ShowHolidaysYn: s.ShowHolidaysYn, ShowAnniversariesYn: s.ShowAnniversariesYn, ShowPeriodYn: s.ShowPeriodYn,
		DefaultCycleLength: s.DefaultCycleLength, HistoryCycleCount: s.HistoryCycleCount, NotificationTime: reminder.DefaultTime}
	if s.NotificationTime != nil {
		out.NotificationTime = *s.NotificationTime
	}
	return out
}

// Defaults are what a user without a row sees: every layer on, automatic cycle, 09:00 reminders.
func Defaults() Response {
	return Response{ShowHolidaysYn: "Y", ShowAnniversariesYn: "Y", ShowPeriodYn: "Y", NotificationTime: reminder.DefaultTime}
}

/* The columns scan reads, in its order. */
const columns = `id, user_id, show_holidays_yn, show_anniversaries_yn, show_period_yn, default_cycle_length, history_cycle_count, notification_time`

func scan(row pgx.Row) (*Setting, error) {
	var s Setting
	var t pgtype.Time
	if err := row.Scan(&s.ID, &s.UserID, &s.ShowHolidaysYn, &s.ShowAnniversariesYn, &s.ShowPeriodYn, &s.DefaultCycleLength, &s.HistoryCycleCount, &t); err != nil {
		return nil, err
	}
	if t.Valid {
		c := jtime.Clock(time.Duration(t.Microseconds) * time.Microsecond)
		s.NotificationTime = &c
	}
	return &s, nil
}

// Find reads the user's row; nil when there is none.
func Find(ctx context.Context, db platform.DB, userID string) (*Setting, error) {
	s, err := scan(db.QueryRow(ctx, `SELECT `+columns+` FROM pl_user_settings WHERE user_id = $1`, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

// Service reads and saves settings.
type Service struct{ pool *pgxpool.Pool }

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Get returns the user's settings or the defaults.
func (s *Service) Get(ctx context.Context, userID string) (Response, error) {
	x, err := Find(ctx, s.pool, userID)
	if err != nil || x == nil {
		return Defaults(), err
	}
	return toResponse(*x), nil
}

// UpdateRequest replaces every field. A null cycle length goes back to automatic, a null
// history count to six cycles, a null time to 09:00. A "dueDateNotificationYn" an older screen
// still sends is an unknown field and is ignored.
type UpdateRequest struct {
	ShowHolidaysYn      *string `json:"showHolidaysYn"`
	ShowAnniversariesYn *string `json:"showAnniversariesYn"`
	ShowPeriodYn        *string `json:"showPeriodYn"`
	DefaultCycleLength  *int    `json:"defaultCycleLength"`
	HistoryCycleCount   *int    `json:"historyCycleCount"`
	NotificationTime    *string `json:"notificationTime"`
}

/* Only an explicit "N" turns something off. */
func yn(v *string) string {
	if v != nil && *v == "N" {
		return "N"
	}
	return "Y"
}

/* checkCycle refuses a cycle length or history count outside its range; nil is always allowed. */
func checkCycle(length, count *int) error {
	if length != nil && (*length < MinCycleLength || *length > MaxCycleLength) {
		return planerr.New(planerr.CycleLengthOutOfRange, MinCycleLength, MaxCycleLength)
	}
	if count != nil && (*count < MinHistoryCount || *count > MaxHistoryCount) {
		return planerr.New(planerr.HistoryCycleCountOutOfRange, MinHistoryCount, MaxHistoryCount)
	}
	return nil
}

/* parseTime reads a reminder time; nil and a blank text are nil, the 09:00 default. */
func parseTime(v *string) (*jtime.Clock, error) {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil, nil
	}
	c, err := jtime.ParseClock(*v)
	if err != nil {
		return nil, response.ErrInvalidRequest
	}
	return &c, nil
}

func timeColumn(c *jtime.Clock) pgtype.Time {
	if c == nil {
		return pgtype.Time{}
	}
	return pgtype.Time{Microseconds: int64(time.Duration(*c) / time.Microsecond), Valid: true}
}

// Update saves the settings, creating the row on first save.
func (s *Service) Update(ctx context.Context, in UpdateRequest, userID string) (Response, error) {
	if err := checkCycle(in.DefaultCycleLength, in.HistoryCycleCount); err != nil {
		return Response{}, err
	}
	x := Setting{UserID: userID, ShowHolidaysYn: yn(in.ShowHolidaysYn), ShowAnniversariesYn: yn(in.ShowAnniversariesYn),
		ShowPeriodYn: yn(in.ShowPeriodYn), DefaultCycleLength: in.DefaultCycleLength, HistoryCycleCount: in.HistoryCycleCount}
	var err error
	if x.NotificationTime, err = parseTime(in.NotificationTime); err != nil {
		return Response{}, err
	}
	now := platform.Now()
	_, err = s.pool.Exec(ctx, `INSERT INTO pl_user_settings (id, user_id, show_holidays_yn, show_anniversaries_yn, show_period_yn,
		default_cycle_length, history_cycle_count, notification_time, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $2, $9, $2, $9)
		ON CONFLICT (user_id) DO UPDATE SET show_holidays_yn = EXCLUDED.show_holidays_yn, show_anniversaries_yn = EXCLUDED.show_anniversaries_yn,
			show_period_yn = EXCLUDED.show_period_yn, default_cycle_length = EXCLUDED.default_cycle_length,
			history_cycle_count = EXCLUDED.history_cycle_count, notification_time = EXCLUDED.notification_time,
			modifier = EXCLUDED.modifier, modify_dt = EXCLUDED.modify_dt`,
		platform.NewID(), userID, x.ShowHolidaysYn, x.ShowAnniversariesYn, x.ShowPeriodYn, x.DefaultCycleLength, x.HistoryCycleCount,
		timeColumn(x.NotificationTime), now)
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[UserSettingService] 개인화 설정 저장 완료", "user", userID)
	return toResponse(x), nil
}

// Field is one value of a PatchRequest. Sent is false when the body did not carry the field;
// a null that was sent is Sent with a nil Value.
type Field[T any] struct {
	Sent  bool
	Value *T
}

// UnmarshalJSON runs only for a field the body carries, null included.
func (f *Field[T]) UnmarshalJSON(b []byte) error {
	f.Sent, f.Value = true, nil
	return json.Unmarshal(b, &f.Value)
}

// PatchRequest changes only the fields the body carries. A null means the same as in
// UpdateRequest, but the ...Yn fields take "Y" or "N" and nothing else.
type PatchRequest struct {
	ShowHolidaysYn      Field[string] `json:"showHolidaysYn"`
	ShowAnniversariesYn Field[string] `json:"showAnniversariesYn"`
	ShowPeriodYn        Field[string] `json:"showPeriodYn"`
	DefaultCycleLength  Field[int]    `json:"defaultCycleLength"`
	HistoryCycleCount   Field[int]    `json:"historyCycleCount"`
	NotificationTime    Field[string] `json:"notificationTime"`
}

func (in PatchRequest) empty() bool {
	return !in.ShowHolidaysYn.Sent && !in.ShowAnniversariesYn.Sent && !in.ShowPeriodYn.Sent &&
		!in.DefaultCycleLength.Sent && !in.HistoryCycleCount.Sent && !in.NotificationTime.Sent
}

/* check validates every sent field, so one bad value saves nothing. It returns the parsed time. */
func (in PatchRequest) check() (*jtime.Clock, error) {
	for _, f := range []Field[string]{in.ShowHolidaysYn, in.ShowAnniversariesYn, in.ShowPeriodYn} {
		if f.Sent && (f.Value == nil || *f.Value != "Y" && *f.Value != "N") {
			return nil, response.ErrInvalidRequest
		}
	}
	if err := checkCycle(in.DefaultCycleLength.Value, in.HistoryCycleCount.Value); err != nil {
		return nil, err
	}
	return parseTime(in.NotificationTime.Value)
}

// Patch saves the sent fields and returns the whole settings as stored. It is one statement: a
// field that was not sent keeps what the row holds at that moment, so overlapping requests for
// different fields both stay. Reading first and writing the merge back would lose one of them.
func (s *Service) Patch(ctx context.Context, in PatchRequest, userID string) (Response, error) {
	clock, err := in.check()
	if err != nil {
		return Response{}, err
	}
	if in.empty() {
		return s.Get(ctx, userID)
	}
	/* A ...Yn value is never null when sent, so null stands for "not sent". The others need a flag. */
	x, err := scan(s.pool.QueryRow(ctx, `INSERT INTO pl_user_settings AS cur (id, user_id, show_holidays_yn, show_anniversaries_yn, show_period_yn,
		default_cycle_length, history_cycle_count, notification_time, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, COALESCE($3::varchar, 'Y'), COALESCE($4::varchar, 'Y'), COALESCE($5::varchar, 'Y'), $6, $7, $8, $2, $9, $2, $9)
		ON CONFLICT (user_id) DO UPDATE SET show_holidays_yn = COALESCE($3::varchar, cur.show_holidays_yn),
			show_anniversaries_yn = COALESCE($4::varchar, cur.show_anniversaries_yn),
			show_period_yn = COALESCE($5::varchar, cur.show_period_yn),
			default_cycle_length = CASE WHEN $10::boolean THEN EXCLUDED.default_cycle_length ELSE cur.default_cycle_length END,
			history_cycle_count = CASE WHEN $11::boolean THEN EXCLUDED.history_cycle_count ELSE cur.history_cycle_count END,
			notification_time = CASE WHEN $12::boolean THEN EXCLUDED.notification_time ELSE cur.notification_time END,
			modifier = EXCLUDED.modifier, modify_dt = EXCLUDED.modify_dt
		RETURNING `+columns,
		platform.NewID(), userID, in.ShowHolidaysYn.Value, in.ShowAnniversariesYn.Value, in.ShowPeriodYn.Value,
		in.DefaultCycleLength.Value, in.HistoryCycleCount.Value, timeColumn(clock), platform.Now(),
		in.DefaultCycleLength.Sent, in.HistoryCycleCount.Sent, in.NotificationTime.Sent))
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[UserSettingService] 개인화 설정 일부 저장 완료", "user", userID)
	return toResponse(*x), nil
}

// Handler serves /api/v1/plan/settings.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/plan/settings", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			out, err := h.svc.Get(r.Context(), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Put("/", func(w http.ResponseWriter, r *http.Request) {
			var in UpdateRequest
			if web.Decode(w, r, &in) {
				out, err := h.svc.Update(r.Context(), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Patch("/", func(w http.ResponseWriter, r *http.Request) {
			var in PatchRequest
			if web.Decode(w, r, &in) {
				out, err := h.svc.Patch(r.Context(), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
	})
}
