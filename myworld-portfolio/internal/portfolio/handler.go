package portfolio

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Handler serves /api/v1/portfolios. The access policy decides who may call it (service
// members by default); every route also needs a signed-in user.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/portfolios", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Post("/", h.create)
		r.Get("/", h.mine)
		r.Get("/{id}", h.get)
		r.Put("/{id}", h.update)
		r.Patch("/{id}/toggle-status", h.toggle)
		r.Delete("/{id}", h.delete)
	})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.Create(r.Context(), in, authheader.From(r.Context()))
	reply(w, r, out, err)
}

func (h *Handler) mine(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Mine(r.Context(), authheader.From(r.Context()).ID)
	reply(w, r, out, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Get(r.Context(), chi.URLParam(r, "id"), authheader.From(r.Context()))
	reply(w, r, out, err)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.Update(r.Context(), chi.URLParam(r, "id"), in, authheader.From(r.Context()))
	reply(w, r, out, err)
}

func (h *Handler) toggle(w http.ResponseWriter, r *http.Request) {
	reply(w, r, nil, h.svc.Toggle(r.Context(), chi.URLParam(r, "id"), authheader.From(r.Context())))
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	reply(w, r, nil, h.svc.Delete(r.Context(), chi.URLParam(r, "id"), authheader.From(r.Context())))
}

func reply(w http.ResponseWriter, r *http.Request, out any, err error) {
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, out)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return false
	}
	return true
}
