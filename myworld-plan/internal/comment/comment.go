// Package comment is the comment thread of an event. Commenting on a virtual occurrence stores
// it first; reading one that is not stored yet returns no comments and stores nothing.
//
// Java counterpart: com.zemnnni.plan.domain.comment (CommentService, CommentController).
package comment

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/event"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// MaxComments is how many comments one event shows; past that, the latest ones.
const MaxComments = 100

// Response matches the Java CommentResponse.
type Response struct {
	ID       string          `json:"id"`
	EventID  string          `json:"eventId"`
	Content  string          `json:"content"`
	Creator  *string         `json:"creator"`
	CreateDt *jtime.DateTime `json:"createDt"`
}

// Service holds the comment rules.
type Service struct {
	pool   *pgxpool.Pool
	events *event.Service
}

func NewService(pool *pgxpool.Pool, events *event.Service) *Service {
	return &Service{pool: pool, events: events}
}

// List returns the latest MaxComments comments, oldest first.
func (s *Service) List(ctx context.Context, eventID, userID string) ([]Response, error) {
	e, err := s.events.FindStored(ctx, s.pool, eventID, userID)
	if err != nil || e == nil {
		return []Response{}, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id, event_id, content, creator, create_dt FROM (
		SELECT id, event_id, content, creator, create_dt FROM pl_event_comments WHERE event_id = $1
		ORDER BY create_dt DESC NULLS LAST, id DESC LIMIT $2) latest ORDER BY create_dt ASC NULLS FIRST, id ASC`, e.ID, MaxComments)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Response, error) {
		var x Response
		var created *time.Time
		err := r.Scan(&x.ID, &x.EventID, &x.Content, &x.Creator, &created)
		x.CreateDt = jtime.DateTimePtr(created)
		return x, err
	})
}

// Create adds a comment, storing a virtual occurrence first.
func (s *Service) Create(ctx context.Context, eventID string, content *string, userID string) (Response, error) {
	var out Response
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		e, err := s.events.Resolve(ctx, tx, eventID, userID)
		if err != nil {
			return err
		}
		now := platform.Now()
		out = Response{ID: platform.NewID(), EventID: e.ID, Content: platform.Deref(content), Creator: &userID, CreateDt: jtime.DateTimePtr(&now)}
		_, err = tx.Exec(ctx, `INSERT INTO pl_event_comments (id, event_id, content, creator, create_dt, modifier, modify_dt)
			VALUES ($1, $2, $3, $4, $5, $4, $5)`, out.ID, e.ID, content, userID, now)
		return err
	})
	return out, err
}

// Delete removes the user's own comment (PLAN023 for someone else's).
func (s *Service) Delete(ctx context.Context, eventID, commentID, userID string) error {
	return platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		e, err := event.FindEvent(ctx, tx, eventID)
		if err != nil {
			return err
		}
		if _, err := calendar.RequireMembership(ctx, tx, e.CalendarID, userID); err != nil {
			return err
		}
		var creator *string
		err = tx.QueryRow(ctx, `SELECT creator FROM pl_event_comments WHERE id = $1 AND event_id = $2`, commentID, eventID).Scan(&creator)
		if errors.Is(err, pgx.ErrNoRows) {
			return planerr.New(planerr.CommentNotFound)
		}
		if err != nil {
			return err
		}
		if creator == nil || *creator != userID {
			return planerr.New(planerr.CommentAuthorOnly)
		}
		_, err = tx.Exec(ctx, `DELETE FROM pl_event_comments WHERE id = $1`, commentID)
		return err
	})
}

// Mount adds /{id}/comments under the events router.
func (s *Service) Mount(r chi.Router) {
	r.Route("/{id}/comments", func(r chi.Router) {
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			out, err := s.List(r.Context(), chi.URLParam(r, "id"), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Post("/", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Content *string `json:"content"`
			}
			if web.Decode(w, r, &in) {
				out, err := s.Create(r.Context(), chi.URLParam(r, "id"), in.Content, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Delete("/{commentId}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, s.Delete(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "commentId"), web.UserID(r)))
		})
	})
}
