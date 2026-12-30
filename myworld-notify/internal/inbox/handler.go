package inbox

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Handler is the HTTP layer of the inbox.
type Handler struct {
	svc   *Service
	limit sendLimiter
}

func NewHandler(svc *Service, limit sendLimiter) *Handler { return &Handler{svc: svc, limit: limit} }

const maxJSON = 4 << 10

// Routes mounts the API under the service's base path. Every signed-in user has an inbox:
// there is no membership to join, and the user is always the one in X-User-Id.
func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/rooms", h.rooms)
		r.Get("/rooms/{service}/notifications", h.list)
		r.Post("/rooms/{service}/read", h.read)
		r.Delete("/notifications/{id}", h.remove)
		r.Post("/send", h.send)
	})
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

func (h *Handler) rooms(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Rooms(r.Context(), authheader.From(r.Context()).ID))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	reply(w, r)(h.svc.List(r.Context(), authheader.From(r.Context()).ID, chi.URLParam(r, "service"), q.Get("before"), q.Get("limit")))
}

type readInput struct {
	UpTo string `json:"upTo"`
}

func (h *Handler) read(w http.ResponseWriter, r *http.Request) {
	var in readInput
	r.Body = http.MaxBytesReader(w, r.Body, maxJSON)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	reply(w, r)(h.svc.Read(r.Context(), authheader.From(r.Context()).ID, chi.URLParam(r, "service"), in.UpTo))
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(nil, h.svc.Delete(r.Context(), authheader.From(r.Context()).ID, chi.URLParam(r, "id")))
}
