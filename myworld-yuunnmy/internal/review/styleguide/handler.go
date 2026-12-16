package styleguide

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Handler is the HTTP layer of the style guide API. Every route needs the ADMIN role.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

/* maxBody fits a full guide edit. */
const maxBody = 1 << 20

// Routes mounts the API under the feature path (…/review).
func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(authheader.RequireAdmin)
		r.Post("/admin/style-guides", h.start)
		r.Get("/admin/style-guides", h.list)
		r.Get("/admin/style-guide-runs", h.runs)
		r.Get("/admin/style-guides/{version}", h.get)
		r.Put("/admin/style-guides/{version}", h.update)
		r.Post("/admin/style-guides/{version}/approve", h.approve)
	})
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	var in StartInput
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	run, err := h.svc.Start(r.Context(), in, actor(r))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, run)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Guides(r.Context()))
}

func (h *Handler) runs(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Runs(r.Context()))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	v, ok := version(w, r)
	if !ok {
		return
	}
	reply(w, r)(h.svc.Guide(r.Context(), v))
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	v, ok := version(w, r)
	if !ok {
		return
	}
	var in ContentInput
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	reply(w, r)(h.svc.UpdateContent(r.Context(), v, in, actor(r)))
}

func (h *Handler) approve(w http.ResponseWriter, r *http.Request) {
	v, ok := version(w, r)
	if !ok {
		return
	}
	reply(w, r)(h.svc.Approve(r.Context(), v, actor(r)))
}

func version(w http.ResponseWriter, r *http.Request) (int, bool) {
	v, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || v < 1 {
		response.Fail(w, r, ErrGuideNotFound)
		return 0, false
	}
	return v, true
}

func actor(r *http.Request) string { return authheader.From(r.Context()).ID }

func reply(w http.ResponseWriter, r *http.Request) func(any, error) {
	return func(out any, err error) {
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		response.OK(w, out)
	}
}
