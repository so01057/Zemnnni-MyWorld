package setting

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Handler serves the shared admin settings contract:
// GET {base}/admin/settings and PUT {base}/admin/settings/{key} with {"value": "..."}.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.With(authheader.RequireAdmin).Get("/admin/settings", h.list)
	r.With(authheader.RequireAdmin).Put("/admin/settings/{key}", h.update)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.List(r.Context())
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, out)
}

type updateInput struct {
	Value string `json:"value"`
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in updateInput
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	out, err := h.svc.Update(r.Context(), chi.URLParam(r, "key"), in.Value, authheader.From(r.Context()).ID)
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, out)
}
