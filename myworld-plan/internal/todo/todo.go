// Package todo is the checklist of an event. Any member may edit any item, like the event's
// title and memo. Adding to, editing or deleting from a virtual occurrence stores it first.
//
// Java counterpart: com.zemnnni.plan.domain.todo (TodoService, TodoController).
package todo

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/event"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// Response matches the Java TodoResponse.
type Response struct {
	ID        string          `json:"id"`
	EventID   string          `json:"eventId"`
	Content   string          `json:"content"`
	DoneYn    string          `json:"doneYn"`
	SortOrder int             `json:"sortOrder"`
	DueDate   *jtime.Date     `json:"dueDate"`
	Creator   *string         `json:"creator"`
	CreateDt  *jtime.DateTime `json:"createDt"`
}

const columns = `id, event_id, content, done_yn, sort_order, due_date, creator, create_dt`

func scan(r pgx.CollectableRow) (Response, error) {
	var x Response
	var due, created *time.Time
	err := r.Scan(&x.ID, &x.EventID, &x.Content, &x.DoneYn, &x.SortOrder, &due, &x.Creator, &created)
	x.DueDate, x.CreateDt = jtime.DatePtr(due), jtime.DateTimePtr(created)
	return x, err
}

// Service holds the checklist rules.
type Service struct {
	pool   *pgxpool.Pool
	events *event.Service
}

func NewService(pool *pgxpool.Pool, events *event.Service) *Service {
	return &Service{pool: pool, events: events}
}

// List returns the items in order; a virtual occurrence has none.
func (s *Service) List(ctx context.Context, eventID, userID string) ([]Response, error) {
	e, err := s.events.FindStored(ctx, s.pool, eventID, userID)
	if err != nil || e == nil {
		return []Response{}, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM pl_event_todos WHERE event_id = $1 ORDER BY sort_order ASC, id`, e.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scan)
}

// CreateRequest matches the Java TodoCreateRequest.
type CreateRequest struct {
	Content *string     `json:"content"`
	DueDate *jtime.Date `json:"dueDate"`
}

// Create appends an item at the end of the list.
func (s *Service) Create(ctx context.Context, eventID string, in CreateRequest, userID string) (Response, error) {
	var out Response
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		e, err := s.events.Resolve(ctx, tx, eventID, userID)
		if err != nil {
			return err
		}
		next, err := platform.Count(ctx, tx, `SELECT count(*) FROM pl_event_todos WHERE event_id = $1`, e.ID)
		if err != nil {
			return err
		}
		now := platform.Now()
		due := in.DueDate.Value()
		out = Response{ID: platform.NewID(), EventID: e.ID, Content: platform.Deref(in.Content), DoneYn: "N", SortOrder: int(next),
			DueDate: jtime.DatePtr(due), Creator: &userID, CreateDt: jtime.DateTimePtr(&now)}
		_, err = tx.Exec(ctx, `INSERT INTO pl_event_todos (id, event_id, content, done_yn, sort_order, due_date, creator, create_dt, modifier, modify_dt)
			VALUES ($1, $2, $3, 'N', $4, $5, $6, $7, $6, $7)`, out.ID, e.ID, in.Content, out.SortOrder, due, userID, now)
		return err
	})
	return out, err
}

// UpdateRequest changes the content, the done flag, or both (nil leaves a field as it is).
type UpdateRequest struct {
	Content *string `json:"content"`
	DoneYn  *string `json:"doneYn"`
}

// Update edits one item.
func (s *Service) Update(ctx context.Context, eventID, todoID string, in UpdateRequest, userID string) (Response, error) {
	var out Response
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		e, err := s.events.Resolve(ctx, tx, eventID, userID)
		if err != nil {
			return err
		}
		if out, err = find(ctx, tx, todoID, e.ID); err != nil {
			return err
		}
		if in.Content != nil {
			out.Content = *in.Content
		}
		if in.DoneYn != nil {
			out.DoneYn = *in.DoneYn
		}
		_, err = tx.Exec(ctx, `UPDATE pl_event_todos SET content = $2, done_yn = $3, modifier = $4, modify_dt = $5 WHERE id = $1`,
			out.ID, out.Content, out.DoneYn, userID, platform.Now())
		return err
	})
	return out, err
}

// Delete removes one item.
func (s *Service) Delete(ctx context.Context, eventID, todoID, userID string) error {
	return platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		e, err := s.events.Resolve(ctx, tx, eventID, userID)
		if err != nil {
			return err
		}
		if _, err := find(ctx, tx, todoID, e.ID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM pl_event_todos WHERE id = $1`, todoID)
		return err
	})
}

func find(ctx context.Context, db platform.DB, todoID, eventID string) (Response, error) {
	rows, err := db.Query(ctx, `SELECT `+columns+` FROM pl_event_todos WHERE id = $1 AND event_id = $2`, todoID, eventID)
	if err != nil {
		return Response{}, err
	}
	x, err := pgx.CollectOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return Response{}, planerr.New(planerr.TodoNotFound)
	}
	return x, err
}

// Mount adds /{id}/todos under the events router.
func (s *Service) Mount(r chi.Router) {
	r.Route("/{id}/todos", func(r chi.Router) {
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			out, err := s.List(r.Context(), chi.URLParam(r, "id"), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Post("/", func(w http.ResponseWriter, r *http.Request) {
			var in CreateRequest
			if web.Decode(w, r, &in) {
				out, err := s.Create(r.Context(), chi.URLParam(r, "id"), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Put("/{todoId}", func(w http.ResponseWriter, r *http.Request) {
			var in UpdateRequest
			if web.Decode(w, r, &in) {
				out, err := s.Update(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "todoId"), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Delete("/{todoId}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, s.Delete(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "todoId"), web.UserID(r)))
		})
	})
}
