// Package period is a user's own period records (start and end markers), the predictions
// computed from them, and the periods of people who linked their records to this user.
//
// Java counterpart: com.zemnnni.plan.domain.period (PeriodService, PeriodController).
package period

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/authclient"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/cycle"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/queryrange"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/setting"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// MarkerResponse matches the Java PeriodMarkerResponse.
type MarkerResponse struct {
	ID   string     `json:"id"`
	Date jtime.Date `json:"date"`
	Type string     `json:"type"`
}

// DayResponse matches the Java PeriodDayResponse.
type DayResponse struct {
	Date       jtime.Date `json:"date"`
	Type       string     `json:"type"`
	Predicted  bool       `json:"predicted"`
	MarkerID   *string    `json:"markerId"`
	MarkerType *string    `json:"markerType"`
}

// SharedResponse matches the Java SharedPeriodResponse.
type SharedResponse struct {
	UserID    string     `json:"userId"`
	StartDate jtime.Date `json:"startDate"`
	EndDate   jtime.Date `json:"endDate"`
	Predicted bool       `json:"predicted"`
	Nickname  string     `json:"nickname"`
}

// MarkerRequest creates or moves a marker.
type MarkerRequest struct {
	Date *jtime.Date `json:"date"`
	Type *string     `json:"type"`
}

// Service holds the period rules.
type Service struct {
	pool *pgxpool.Pool
	auth *authclient.Client
}

func NewService(pool *pgxpool.Pool, auth *authclient.Client) *Service {
	return &Service{pool: pool, auth: auth}
}

// Markers lists the user's active markers by date (then creation, for a start and an end on
// the same day).
func Markers(ctx context.Context, db platform.DB, userID string) ([]cycle.Marker, error) {
	rows, err := db.Query(ctx, `SELECT id, date, type FROM pl_period_markers WHERE user_id = $1 AND use_yn = 'Y'
		ORDER BY date ASC, create_dt ASC, id ASC`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (cycle.Marker, error) {
		var m cycle.Marker
		err := r.Scan(&m.ID, &m.Date, &m.Type)
		return m, err
	})
}

func markerResponse(m cycle.Marker) MarkerResponse {
	return MarkerResponse{ID: m.ID, Date: jtime.Date(m.Date), Type: m.Type}
}

// List returns the user's markers.
func (s *Service) List(ctx context.Context, userID string) ([]MarkerResponse, error) {
	ms, err := Markers(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	out := []MarkerResponse{}
	for _, m := range ms {
		out = append(out, markerResponse(m))
	}
	return out, nil
}

func parseType(v *string) (string, error) {
	if v != nil && (*v == cycle.Start || *v == cycle.End) {
		return *v, nil
	}
	return "", planerr.New(planerr.PeriodMarkerTypeInvalid)
}

func duplicated(date time.Time, typ string) error {
	label := "종료"
	if typ == cycle.Start {
		label = "시작"
	}
	return planerr.New(planerr.PeriodMarkerDuplicated, jtime.FormatDate(date), label)
}

// Create records a start or end on a date (one of each kind per day).
func (s *Service) Create(ctx context.Context, in MarkerRequest, userID string) (MarkerResponse, error) {
	typ, err := parseType(in.Type)
	if err != nil {
		return MarkerResponse{}, err
	}
	date := in.Date.Value()
	if date == nil {
		return MarkerResponse{}, planerr.New(planerr.PeriodDateRequired)
	}
	m := cycle.Marker{ID: platform.NewID(), Date: *date, Type: typ}
	err = platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		dup, err := platform.Exists(ctx, tx, `SELECT 1 FROM pl_period_markers WHERE user_id = $1 AND date = $2 AND type = $3 AND use_yn = 'Y'`,
			userID, m.Date, typ)
		if err != nil {
			return err
		}
		if dup {
			return duplicated(m.Date, typ)
		}
		now := platform.Now()
		_, err = tx.Exec(ctx, `INSERT INTO pl_period_markers (id, user_id, date, type, use_yn, creator, create_dt, modifier, modify_dt)
			VALUES ($1, $2, $3, $4, 'Y', $2, $5, $2, $5)`, m.ID, userID, m.Date, typ, now)
		return err
	})
	if err != nil {
		return MarkerResponse{}, err
	}
	slog.InfoContext(ctx, "[PeriodService] 생리 마커 생성 완료", "id", m.ID, "type", typ, "user", userID)
	return markerResponse(m), nil
}

func owner(ctx context.Context, db platform.DB, id string) (string, error) {
	var userID string
	err := db.QueryRow(ctx, `SELECT user_id FROM pl_period_markers WHERE id = $1`, id).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", planerr.New(planerr.PeriodMarkerNotFound)
	}
	return userID, err
}

// Update moves the user's own marker to another date or kind.
func (s *Service) Update(ctx context.Context, id string, in MarkerRequest, userID string) (MarkerResponse, error) {
	var m cycle.Marker
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		ownerID, err := owner(ctx, tx, id)
		if err != nil {
			return err
		}
		if ownerID != userID {
			return planerr.New(planerr.PeriodMarkerUpdateOwnerOnly)
		}
		date := in.Date.Value()
		if date == nil {
			return planerr.New(planerr.PeriodDateRequired)
		}
		typ, err := parseType(in.Type)
		if err != nil {
			return err
		}
		dup, err := platform.Exists(ctx, tx, `SELECT 1 FROM pl_period_markers WHERE user_id = $1 AND date = $2 AND type = $3 AND use_yn = 'Y' AND id <> $4`,
			userID, *date, typ, id)
		if err != nil {
			return err
		}
		if dup {
			return duplicated(*date, typ)
		}
		m = cycle.Marker{ID: id, Date: *date, Type: typ}
		_, err = tx.Exec(ctx, `UPDATE pl_period_markers SET date = $2, type = $3, modifier = $4, modify_dt = $5 WHERE id = $1`,
			id, *date, typ, userID, platform.Now())
		return err
	})
	if err != nil {
		return MarkerResponse{}, err
	}
	slog.InfoContext(ctx, "[PeriodService] 생리 마커 수정 완료", "id", id, "user", userID)
	return markerResponse(m), nil
}

// Delete removes the user's own marker.
func (s *Service) Delete(ctx context.Context, id, userID string) error {
	return platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		ownerID, err := owner(ctx, tx, id)
		if err != nil {
			return err
		}
		if ownerID != userID {
			return planerr.New(planerr.PeriodMarkerDeleteOwnerOnly)
		}
		_, err = tx.Exec(ctx, `DELETE FROM pl_period_markers WHERE id = $1`, id)
		if err == nil {
			slog.InfoContext(ctx, "[PeriodService] 생리 마커 삭제 완료", "id", id, "user", userID)
		}
		return err
	})
}

func cycleSettings(ctx context.Context, db platform.DB, userID string) (cycle.Settings, error) {
	x, err := setting.Find(ctx, db, userID)
	if err != nil || x == nil {
		return cycle.Settings{}, err
	}
	return cycle.Settings{CycleLength: x.DefaultCycleLength, HistoryCount: x.HistoryCycleCount}, nil
}

// Predictions lists the period, ovulation and fertile days in [from, to].
func (s *Service) Predictions(ctx context.Context, userID string, from, to time.Time) ([]DayResponse, error) {
	if err := queryrange.Check(&from, &to); err != nil {
		return nil, err
	}
	markers, err := Markers(ctx, s.pool, userID)
	if err != nil || len(markers) == 0 {
		return []DayResponse{}, err
	}
	settings, err := cycleSettings(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	out := []DayResponse{}
	for _, d := range cycle.Predict(markers, settings, from, to) {
		out = append(out, DayResponse{Date: jtime.Date(d.Date), Type: d.Type, Predicted: d.Predicted, MarkerID: d.MarkerID, MarkerType: d.MarkerType})
	}
	return out, nil
}

// Shared lists, for every owner linked to this viewer by a share code, their confirmed periods
// and their next predicted one in [from, to], ordered by start. No marker IDs: viewers cannot
// edit them.
func (s *Service) Shared(ctx context.Context, viewerID string, from, to time.Time) ([]SharedResponse, error) {
	if err := queryrange.Check(&from, &to); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT owner_id, label FROM pl_period_shares WHERE viewer_id = $1 AND use_yn = 'Y' ORDER BY create_dt, id`, viewerID)
	if err != nil {
		return nil, err
	}
	type link struct {
		owner string
		label *string
	}
	links, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (link, error) {
		var l link
		err := r.Scan(&l.owner, &l.label)
		return l, err
	})
	if err != nil {
		return nil, err
	}
	out := []SharedResponse{}
	for _, l := range links {
		markers, err := Markers(ctx, s.pool, l.owner)
		if err != nil {
			return nil, err
		}
		if len(markers) == 0 {
			continue
		}
		name := ""
		if l.label != nil && strings.TrimSpace(*l.label) != "" {
			name = *l.label
		} else if n, ok := s.auth.Nickname(ctx, l.owner); ok {
			name = n
		} else {
			name = authclient.Fallback(l.owner)
		}
		settings, err := cycleSettings(ctx, s.pool, l.owner)
		if err != nil {
			return nil, err
		}
		for _, sp := range cycle.SharedSpans(markers, settings, from, to) {
			out = append(out, SharedResponse{UserID: l.owner, StartDate: jtime.Date(sp.Start), EndDate: jtime.Date(sp.End), Predicted: sp.Predicted, Nickname: name})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartDate.Time().Before(out[j].StartDate.Time()) })
	return out, nil
}

// Handler serves /api/v1/plan/period (markers, predictions, shared). Share links are under
// /api/v1/plan/period/shares in package periodshare.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Routes mounts the period routes and calls sub for the routes nested under them (shares).
func (h *Handler) Routes(r chi.Router, sub ...func(chi.Router)) {
	r.Route("/api/v1/plan/period", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/markers", func(w http.ResponseWriter, r *http.Request) {
			out, err := h.svc.List(r.Context(), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Post("/markers", func(w http.ResponseWriter, r *http.Request) {
			var in MarkerRequest
			if web.Decode(w, r, &in) {
				out, err := h.svc.Create(r.Context(), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Put("/markers/{id}", func(w http.ResponseWriter, r *http.Request) {
			var in MarkerRequest
			if web.Decode(w, r, &in) {
				out, err := h.svc.Update(r.Context(), chi.URLParam(r, "id"), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Delete("/markers/{id}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.Delete(r.Context(), chi.URLParam(r, "id"), web.UserID(r)))
		})
		r.Get("/predictions", ranged(h.svc.Predictions))
		r.Get("/shared", ranged(h.svc.Shared))
		for _, mount := range sub {
			mount(r)
		}
	})
}

func ranged[T any](fn func(context.Context, string, time.Time, time.Time) ([]T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		from, ok1 := web.QueryDate(r, "from")
		to, ok2 := web.QueryDate(r, "to")
		if !ok1 || !ok2 {
			response.Fail(w, r, response.ErrInvalidRequest)
			return
		}
		out, err := fn(r.Context(), web.UserID(r), from, to)
		web.Reply(w, r, out, err)
	}
}
