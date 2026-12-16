package llm

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Handler is the admin API of the call layer: today's usage against the limit.
type Handler struct {
	client *Client
}

func NewHandler(client *Client) *Handler { return &Handler{client: client} }

// Routes mounts the API under …/llm. Every route needs the ADMIN role.
func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(authheader.RequireAdmin)
		r.Get("/admin/usage", h.usage)
	})
}

func (h *Handler) usage(w http.ResponseWriter, r *http.Request) {
	u, err := h.client.Usage(r.Context())
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, u)
}
