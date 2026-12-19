package concepts

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/membership"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Members tells whether a user is an active yuunnmy member. *membership.Guard is the real one.
type Members interface {
	IsMember(ctx context.Context, userID string) (bool, error)
}

// Handler is the HTTP layer of the concepts.
type Handler struct {
	svc     *Service
	members Members
}

func NewHandler(svc *Service, members Members) *Handler { return &Handler{svc: svc, members: members} }

const maxBody = 64 << 10

/*
Routes mounts the API under the feature path (…/review). The list members pick from needs a
signed-in member, checked here as well as by the policy row; everything under /admin needs the
ADMIN role, checked here as well as by the guard's /admin rule.
*/
func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(h.requireMember)
		r.Get("/concepts", h.choices)
	})
	r.Group(func(r chi.Router) {
		r.Use(authheader.RequireAdmin)
		r.Get("/admin/concepts", h.list)
		r.Post("/admin/concepts", h.create)
		r.Put("/admin/concepts/order", h.reorder)
		r.Put("/admin/concepts/{id}", h.update)
		r.Post("/admin/concepts/{id}/archive", h.archive)
	})
}

func (h *Handler) requireMember(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := authheader.From(r.Context())
		if !u.SignedIn() {
			response.Fail(w, r, response.ErrUnauthorized)
			return
		}
		ok, err := h.members.IsMember(r.Context(), u.ID)
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		if !ok {
			response.Fail(w, r, membership.ErrMemberRequired)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func actor(r *http.Request) string { return authheader.From(r.Context()).ID }

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return false
	}
	return true
}

func reply(w http.ResponseWriter, r *http.Request) func(any, error) {
	return func(out any, err error) {
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		response.OK(w, out)
	}
}

func (h *Handler) choices(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Choices(r.Context()))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.List(r.Context()))
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !readJSON(w, r, &in) {
		return
	}
	out, err := h.svc.Create(r.Context(), in, actor(r))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !readJSON(w, r, &in) {
		return
	}
	reply(w, r)(h.svc.Update(r.Context(), chi.URLParam(r, "id"), in, actor(r)))
}

func (h *Handler) archive(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Archive(r.Context(), chi.URLParam(r, "id"), actor(r)))
}

func (h *Handler) reorder(w http.ResponseWriter, r *http.Request) {
	var in OrderInput
	if !readJSON(w, r, &in) {
		return
	}
	reply(w, r)(h.svc.Reorder(r.Context(), in, actor(r)))
}
