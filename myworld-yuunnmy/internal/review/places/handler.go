package places

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

// Handler is GET …/review/places?query=: the store search of the review form.
type Handler struct {
	svc     *Service
	members reviews.Members
}

func NewHandler(svc *Service, members reviews.Members) *Handler {
	return &Handler{svc: svc, members: members}
}

// Routes mounts the search under the feature path (…/review). Like the reviews, it needs a
// signed-in yuunnmy member whatever the access policy rows say.
func (h *Handler) Routes(r chi.Router) {
	r.With(reviews.RequireMember(h.members)).Get("/places", h.search)
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Search(r.Context(), authheader.From(r.Context()).ID, r.URL.Query().Get("query"))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, out)
}
