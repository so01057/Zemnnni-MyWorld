// Package setting is each user's calendar preferences: which layers to show, the period cycle
// overrides, and when reminders go out. One row per user; users without one get the defaults.
//
// Java counterpart: com.zemnnni.plan.domain.setting (UserSettingService, UserSettingController).
package setting

import (
	"context"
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
	DueDateYn           *string
}

// Response matches the Java UserSettingResponse.
type Response struct {
	ShowHolidaysYn        string      `json:"showHolidaysYn"`
	ShowAnniversariesYn   string      `json:"showAnniversariesYn"`
	ShowPeriodYn          string      `json:"showPeriodYn"`
	DefaultCycleLength    *int        `json:"defaultCycleLength"`
	HistoryCycleCount     *int        `json:"historyCycleCount"`
	NotificationTime      jtime.Clock `json:"notificationTime"`
	DueDateNotificationYn string      `json:"dueDateNotificationYn"`
}

func toResponse(s Setting) Response {
	out := Response{ShowHolidaysYn: s.ShowHolidaysYn, ShowAnniversariesYn: s.ShowAnniversariesYn, ShowPeriodYn: s.ShowPeriodYn,
		DefaultCycleLength: s.DefaultCycleLength, HistoryCycleCount: s.HistoryCycleCount, NotificationTime: reminder.DefaultTime,
		DueDateNotificationYn: "Y"}
	if s.NotificationTime != nil {
		out.NotificationTime = *s.NotificationTime
	}
	if s.DueDateYn != nil && *s.DueDateYn == "N" {
		out.DueDateNotificationYn = "N"
	}
	return out
}

// Defaults are what a user without a row sees: every layer on, automatic cycle, 09:00 reminders.
func Defaults() Response {
	return Response{ShowHolidaysYn: "Y", ShowAnniversariesYn: "Y", ShowPeriodYn: "Y", NotificationTime: reminder.DefaultTime, DueDateNotificationYn: "Y"}
}

// Find reads the user's row; nil when there is none.
func Find(ctx context.Context, db platform.DB, userID string) (*Setting, error) {
	var s Setting
	var t pgtype.Time
	err := db.QueryRow(ctx, `SELECT id, user_id, show_holidays_yn, show_anniversaries_yn, show_period_yn, default_cycle_length,
		history_cycle_count, notification_time, due_date_notification_yn FROM pl_user_settings WHERE user_id = $1`, userID).
		Scan(&s.ID, &s.UserID, &s.ShowHolidaysYn, &s.ShowAnniversariesYn, &s.ShowPeriodYn, &s.DefaultCycleLength, &s.HistoryCycleCount, &t, &s.DueDateYn)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if t.Valid {
		c := jtime.Clock(time.Duration(t.Microseconds) * time.Microsecond)
		s.NotificationTime = &c
	}
	return &s, nil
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
// history count to six cycles, a null time to 09:00, a null reminder flag to on.
type UpdateRequest struct {
	ShowHolidaysYn        *string `json:"showHolidaysYn"`
	ShowAnniversariesYn   *string `json:"showAnniversariesYn"`
	ShowPeriodYn          *string `json:"showPeriodYn"`
	DefaultCycleLength    *int    `json:"defaultCycleLength"`
	HistoryCycleCount     *int    `json:"historyCycleCount"`
	NotificationTime      *string `json:"notificationTime"`
	DueDateNotificationYn *string `json:"dueDateNotificationYn"`
}

/* Only an explicit "N" turns something off. */
func yn(v *string) string {
	if v != nil && *v == "N" {
		return "N"
	}
	return "Y"
}

// Update saves the settings, creating the row on first save.
func (s *Service) Update(ctx context.Context, in UpdateRequest, userID string) (Response, error) {
	if c := in.DefaultCycleLength; c != nil && (*c < MinCycleLength || *c > MaxCycleLength) {
		return Response{}, planerr.New(planerr.CycleLengthOutOfRange, MinCycleLength, MaxCycleLength)
	}
	if c := in.HistoryCycleCount; c != nil && (*c < MinHistoryCount || *c > MaxHistoryCount) {
		return Response{}, planerr.New(planerr.HistoryCycleCountOutOfRange, MinHistoryCount, MaxHistoryCount)
	}
	x := Setting{UserID: userID, ShowHolidaysYn: yn(in.ShowHolidaysYn), ShowAnniversariesYn: yn(in.ShowAnniversariesYn),
		ShowPeriodYn: yn(in.ShowPeriodYn), DefaultCycleLength: in.DefaultCycleLength, HistoryCycleCount: in.HistoryCycleCount,
		DueDateYn: platform.Ptr(yn(in.DueDateNotificationYn))}
	var t pgtype.Time
	if in.NotificationTime != nil && strings.TrimSpace(*in.NotificationTime) != "" {
		c, err := jtime.ParseClock(*in.NotificationTime)
		if err != nil {
			return Response{}, response.ErrInvalidRequest
		}
		x.NotificationTime = &c
		t = pgtype.Time{Microseconds: int64(time.Duration(c) / time.Microsecond), Valid: true}
	}
	now := platform.Now()
	_, err := s.pool.Exec(ctx, `INSERT INTO pl_user_settings (id, user_id, show_holidays_yn, show_anniversaries_yn, show_period_yn,
		default_cycle_length, history_cycle_count, notification_time, due_date_notification_yn, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $2, $10, $2, $10)
		ON CONFLICT (user_id) DO UPDATE SET show_holidays_yn = EXCLUDED.show_holidays_yn, show_anniversaries_yn = EXCLUDED.show_anniversaries_yn,
			show_period_yn = EXCLUDED.show_period_yn, default_cycle_length = EXCLUDED.default_cycle_length,
			history_cycle_count = EXCLUDED.history_cycle_count, notification_time = EXCLUDED.notification_time,
			due_date_notification_yn = EXCLUDED.due_date_notification_yn, modifier = EXCLUDED.modifier, modify_dt = EXCLUDED.modify_dt`,
		platform.NewID(), userID, x.ShowHolidaysYn, x.ShowAnniversariesYn, x.ShowPeriodYn, x.DefaultCycleLength, x.HistoryCycleCount,
		t, x.DueDateYn, now)
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[UserSettingService] 개인화 설정 저장 완료", "user", userID)
	return toResponse(x), nil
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
	})
}
