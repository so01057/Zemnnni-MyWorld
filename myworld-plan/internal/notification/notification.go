// Package notification is the in-app notification center and the one entry point for sending:
// a notification row is always stored, and the push to the user's browsers goes out after the
// row is committed, so a rolled-back change never pushes and a slow push service never holds a
// transaction.
//
// Java counterpart: NotificationService, NotificationController, PushNotificationListener.
package notification

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/reminder"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// Pusher sends one push to every browser of a user.
type Pusher interface {
	SendToUser(ctx context.Context, userID, title, body string, eventID *string)
}

// Service stores and lists notifications.
type Service struct {
	pool   *pgxpool.Pool
	pusher Pusher
}

func NewService(pool *pgxpool.Pool, pusher Pusher) *Service {
	return &Service{pool: pool, pusher: pusher}
}

// SetPusher replaces the push sender (tests count pushes with it).
func (s *Service) SetPusher(p Pusher) { s.pusher = p }

// Response matches the Java NotificationResponse.
type Response struct {
	ID       string          `json:"id"`
	Title    string          `json:"title"`
	Body     string          `json:"body"`
	EventID  *string         `json:"eventId"`
	ReadYn   string          `json:"readYn"`
	CreateDt *jtime.DateTime `json:"createDt"`
}

// Pending holds notifications stored in a transaction whose pushes wait for the commit.
type Pending []reminder.Note

// Insert stores one notification with db (usually the caller's transaction) and remembers the
// push. Call Flush after the commit.
func (s *Service) Insert(ctx context.Context, db platform.DB, n reminder.Note, pending *Pending) error {
	now := platform.Now()
	var eventID *string
	if n.EventID != "" {
		eventID = &n.EventID
	}
	actor := n.Actor
	if actor == "" {
		actor = platform.SystemAuditor
	}
	_, err := db.Exec(ctx, `INSERT INTO pl_notifications (id, user_id, title, body, event_id, read_yn, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, 'N', $6, $7, $6, $7)`,
		platform.NewID(), n.UserID, n.Title, n.Body, eventID, actor, now)
	if err != nil {
		return err
	}
	if pending != nil {
		*pending = append(*pending, n)
	}
	slog.InfoContext(ctx, "[NotificationService] 알림 저장·푸시 예약 완료", "user", n.UserID, "title", n.Title)
	return nil
}

// Flush sends the pushes of committed notifications in the background. Failures are logged and
// never reach the request, which already succeeded.
func (s *Service) Flush(pending Pending) {
	if s.pusher == nil || len(pending) == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		for _, n := range pending {
			var eventID *string
			if n.EventID != "" {
				eventID = &n.EventID
			}
			s.pusher.SendToUser(ctx, n.UserID, n.Title, n.Body, eventID)
		}
	}()
}

// Notify stores one notification and pushes it after the commit.
func (s *Service) Notify(ctx context.Context, n reminder.Note) error {
	var pending Pending
	if err := platform.InTx(ctx, s.pool, func(tx platform.DB) error { return s.Insert(ctx, tx, n, &pending) }); err != nil {
		return err
	}
	s.Flush(pending)
	return nil
}

// List is the user's latest 30 notifications, newest first.
func (s *Service) List(ctx context.Context, userID string) ([]Response, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, title, body, event_id, read_yn, create_dt FROM pl_notifications
		WHERE user_id = $1 ORDER BY create_dt DESC NULLS LAST, id DESC LIMIT 30`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Response, error) {
		var x Response
		var created *time.Time
		err := r.Scan(&x.ID, &x.Title, &x.Body, &x.EventID, &x.ReadYn, &created)
		x.CreateDt = jtime.DateTimePtr(created)
		return x, err
	})
}

// UnreadCount counts the user's unread notifications.
func (s *Service) UnreadCount(ctx context.Context, userID string) (int64, error) {
	return platform.Count(ctx, s.pool, `SELECT count(*) FROM pl_notifications WHERE user_id = $1 AND read_yn = 'N'`, userID)
}

// MarkRead marks one of the user's notifications read (PLAN025 when it is not theirs).
func (s *Service) MarkRead(ctx context.Context, id, userID string) error {
	n, err := platform.Affected(ctx, s.pool, `UPDATE pl_notifications SET read_yn = 'Y', modifier = $3, modify_dt = $4
		WHERE id = $1 AND user_id = $2`, id, userID, userID, platform.Now())
	if err != nil {
		return err
	}
	if n == 0 {
		return planerr.New(planerr.NotificationNotFound)
	}
	return nil
}

// MarkAllRead marks every unread notification of the user read.
func (s *Service) MarkAllRead(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE pl_notifications SET read_yn = 'Y', modifier = $2, modify_dt = $3
		WHERE user_id = $1 AND read_yn = 'N'`, userID, userID, platform.Now())
	return err
}

// Handler serves /api/v1/plan/notifications.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/plan/notifications", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			out, err := h.svc.List(r.Context(), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Get("/unread-count", func(w http.ResponseWriter, r *http.Request) {
			n, err := h.svc.UnreadCount(r.Context(), web.UserID(r))
			web.Reply(w, r, map[string]int64{"count": n}, err)
		})
		r.Put("/{id}/read", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.MarkRead(r.Context(), chi.URLParam(r, "id"), web.UserID(r)))
		})
		r.Put("/read-all", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.MarkAllRead(r.Context(), web.UserID(r)))
		})
		/* Sends the user a sample right away, to see how a push arrives. */
		r.Post("/test", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.Notify(r.Context(), reminder.Note{Actor: web.UserID(r), UserID: web.UserID(r), Title: "테스트 알림", Body: "푸시 알림이 이렇게 도착해요 🔔"}))
		})
	})
}
